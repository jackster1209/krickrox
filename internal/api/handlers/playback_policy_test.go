package handlers

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	apimw "github.com/Silo-Server/silo-server/internal/api/middleware"
	"github.com/Silo-Server/silo-server/internal/auth"
	"github.com/Silo-Server/silo-server/internal/directconn"
	"github.com/Silo-Server/silo-server/internal/models"
	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/planstore"
	"github.com/Silo-Server/silo-server/internal/userstore"
)

type testPolicyReader struct {
	policy playback.AdminPolicy
	reads  int
}

func (p *testPolicyReader) PlaybackPolicy(context.Context, int, string, string) (playback.AdminPolicy, error) {
	p.reads++
	return p.policy, nil
}

type policyDevices struct {
	userstore.UserStore
	userstore.DeviceRegistry
	entries []userstore.DeviceEntry
}

func (p *policyDevices) ListDevices(context.Context) ([]userstore.DeviceEntry, error) {
	return p.entries, nil
}

func TestPlaybackPolicyIdentityDB(t *testing.T) {
	pool := connectionTestPool(t)
	ctx := t.Context()
	users := [2]int{}
	for i := range users {
		if err := pool.QueryRow(ctx, "INSERT INTO users(username,role) VALUES($1,'user') RETURNING id", uuid.NewString()).Scan(&users[i]); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.WithoutCancel(ctx), "DELETE FROM users WHERE id=$1", users[i]) })
	}
	login := uuid.NewString()
	if _, err := pool.Exec(ctx, "INSERT INTO auth_sessions(id,user_id,device_id,expires_at) VALUES($1,$2,'receiver',now()+interval '1 hour')", login, users[0]); err != nil {
		t.Fatal(err)
	}
	store := planstore.NewPostgres(pool)
	rule := playback.PolicyLayer{Rule: playback.PolicyRule{Network: "disabled", HEVC: "override", DecoderKbps: 80000}}
	rule.Rule = rule.Rule.Visible()
	v, err := store.AdminPlaybackPolicy(ctx, users[0], "receiver", users[0], &rule)
	if err != nil {
		t.Fatal(err)
	}
	registry := &policyDevices{}
	h := PlaybackHandler{PolicyReader: store, StoreProvider: testUserStoreProvider{store: registry}}
	check := func(user int, header string, allow bool) {
		t.Helper()
		c := apimw.SetClaims(ctx, &auth.Claims{UserID: user, SessionID: login, TokenType: auth.TokenTypeAccess})
		p, err := h.ViewerPlaybackPolicy(c, header)
		if err != nil || (allow && ((playback.HasBandwidthPolicy && p.Network != "disabled") || (playback.HasHEVCPolicy && p.DecoderKbps != 80000))) || (!allow && (p.Network != "automatic" || p.HEVC != "reported")) {
			t.Fatalf("scope resolved to %+v %v", p, err)
		}
	}
	check(users[0], "receiver", false)
	registry.entries = []userstore.DeviceEntry{{DeviceID: "receiver"}}
	check(users[0], "receiver", true)
	check(users[1], "receiver", false)
	check(users[0], "another", false)
	oldLogin := login
	if _, err = pool.Exec(ctx, "UPDATE auth_sessions SET revoked_at=now() WHERE id=$1", oldLogin); err != nil {
		t.Fatal(err)
	}
	check(users[0], "receiver", false)
	login = uuid.NewString()
	if _, err = pool.Exec(ctx, "INSERT INTO auth_sessions(id,user_id,device_id,expires_at) VALUES($1,$2,'receiver',now()+interval '1 hour')", login, users[0]); err != nil {
		t.Fatal(err)
	}
	check(users[0], "receiver", true)
	registry.entries = nil
	check(users[0], "receiver", false)
	if _, err = store.AdminPlaybackPolicy(ctx, users[0], "receiver", users[0], &playback.PolicyLayer{Revision: v.Local.Revision}); err != nil {
		t.Fatal(err)
	}
	registry.entries = []userstore.DeviceEntry{{DeviceID: "receiver"}}
	check(users[0], "receiver", false)
}

func TestPlaybackPolicyLostPinnedProxy(t *testing.T) {
	device := directconn.DeviceDirect{Policy: "automatic", APIReady: true, ConnectionKey: "direct:path-1", PathGeneration: 3}
	f := newDirectStartV3(t, &directStateV3{enrolled: true, device: device}, 1)
	reader := &testPolicyReader{policy: playback.AdminPolicy{Revision: 7, Registered: true, PolicyRule: playback.PolicyRule{Network: "automatic", HEVC: "reported"}}}
	f.handler.PolicyReader = reader

	// Both previews succeed. Losing the pinned proxy at commit forces
	// the same start to retry without a connection key.
	f.planner.proxyLostAfter = 2
	response, err := f.handler.StartPlaybackV2(newAuthorizedPlaybackContext(), f.caller, f.request)
	if err != nil || response.PlaybackPlan == nil || !strings.HasPrefix(response.PlaybackPlan.Stream.URL, "/") {
		t.Fatalf("expected fallback to API host, got %v, terminal %v", err, response.Terminal)
	}
	f.planner.mu.Lock()
	selections := f.planner.proxyPlans
	f.planner.mu.Unlock()
	if selections != 4 {
		t.Fatalf("got %d proxy selections, want two previews, pinned commit and retry", selections)
	}
	record, err := f.handler.PlanStoreV3.GetAttempt(t.Context(), response.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if reader.reads != 1 || record.PolicyDecision.Policy != reader.policy {
		t.Fatalf("lost proxy: %d policy reads, saved policy %+v, want one read of %+v", reader.reads, record.PolicyDecision.Policy, reader.policy)
	}
}

// The optional modules both need an HDR original and a lower-bitrate SDR sibling.
func policyMultiVersionFixture(t *testing.T) (*PlaybackHandler, *models.MediaFile, *models.MediaFile, playback.StartRequestV3) {
	t.Helper()
	source := v3HandlerFixtureFile(t)
	source.Container = "mkv"
	source.FilePath = writePlaybackTestMediaFile(t, "movie-4k.mkv")
	source.CodecVideo = "hevc"
	source.Resolution = "2160p"
	source.Bitrate = 64_000
	source.VideoTracks = []models.VideoTrack{{
		Codec: "hevc", Profile: "main 10", Level: 153, Width: 3840, Height: 2160,
		FrameRate: "24000/1001", Bitrate: 64_000, BitDepth: 10,
		VideoRange: "HDR10", VideoRangeType: "HDR10",
	}}

	alternateValue := *source
	alternate := &alternateValue
	alternate.ID = 84
	alternate.FilePath = writePlaybackTestMediaFile(t, "movie-1080p.mkv")
	alternate.CodecVideo = "h264"
	alternate.Resolution = "1080p"
	alternate.Bitrate = 8_000
	alternate.VideoTracks = []models.VideoTrack{{
		Codec: "h264", Profile: "high", Level: 41, Width: 1920, Height: 1080,
		FrameRate: "24000/1001", Bitrate: 8_000, BitDepth: 8,
		VideoRange: "SDR", VideoRangeType: "SDR",
	}}

	files := map[int]*models.MediaFile{source.ID: source, alternate.ID: alternate}
	handler := newKeyedPlaybackHandler(playback.NewSessionManager(0, 0), mapPlaybackFileResolver{files: files})
	handler.FileVersionFetcher = testPlaybackFileVersionFetcher{byContent: map[string][]*models.MediaFile{
		source.ContentID: {source, alternate},
	}}
	handler.SettingsRepo = &mutablePlaybackSettingsV3{values: map[string]string{"transcode_enabled": "true", "allow_4k_transcode": "true"}}
	handler.PlaybackConfig = playbackTestConfig(writePlaybackTestFFmpeg(t), t.TempDir())
	presetLocalRegistryV3(handler, playback.NewTransformationRegistryV3([]playback.TransformationSpecV3{
		{Name: playback.TransformationAudioToAACV3, RecipeVersion: playback.TransformationAudioToAACRecipeVersionV3, Available: true},
		{Name: playback.TransformationVideoToH264V3, RecipeVersion: "2", Available: true},
	}))
	handler.ItemAccess = allowAllPlaybackItemAccess{}

	startRequest := v3HandlerStartRequest()
	startRequest.QualityPreference = "auto"
	startRequest.Capabilities.CodecsVideo = []string{"hevc", "h264"}
	startRequest.Capabilities.CodecsVideoHardware = []string{"hevc", "h264"}
	startRequest.Capabilities.Containers = []string{"mkv", "hls"}
	startRequest.Capabilities.MaxResolution = "2160p"
	startRequest.Capabilities.VideoDecode = []playback.VideoDecodeCapabilityV3{{
		Codec: "hevc", Profiles: []string{"main 10"}, Levels: []int{153}, BitDepths: []int{10},
		MaxWidth: 3840, MaxHeight: 2160, MaxFrameRate: 60, MaxBitrateKbps: 80_000, Hardware: true,
	}}
	hdr := &playback.HDRCapabilitiesV3{HDR10: true}
	startRequest.Capabilities.HDRDetails = hdr
	startRequest.ClientPlaybackContext.Output.HDRDetails = hdr
	startRequest.ClientPlaybackContext.Deliveries = map[string]playback.DeliveryCapabilityV3{
		playback.DeliveryClassOriginalHTTPV3: {
			Enabled: true, SupportedOnDevice: true, Containers: []string{"mkv"},
			VideoCodecs: []string{"hevc", "h264"}, AudioDecodeCodecs: []string{"aac"},
		},
		playback.DeliveryClassHLSV3: {
			Enabled: true, SupportedOnDevice: true, Containers: []string{"hls"},
			VideoCodecs: []string{"h264"}, AudioDecodeCodecs: []string{"aac"},
		},
	}
	handler.InstallationID = serviceInstallation
	startRequest.Capabilities.VideoDecode = append(startRequest.Capabilities.VideoDecode, v3HandlerStartRequest().Capabilities.VideoDecode[0])
	return handler, source, alternate, startRequest
}
