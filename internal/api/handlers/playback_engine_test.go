package handlers

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	apimw "github.com/Silo-Server/silo-server/internal/api/middleware"
	"github.com/Silo-Server/silo-server/internal/auth"
	"github.com/Silo-Server/silo-server/internal/config"
	"github.com/Silo-Server/silo-server/internal/directconn"
	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
	"github.com/Silo-Server/silo-server/internal/userstore"
)

type engineReader struct {
	engineStore
	testPolicyReader
	config engine.Config
	count  int
	err    error
}

func (s *engineReader) Engine(context.Context, bool) (engine.Config, error) {
	s.count++
	return s.config, s.err
}

func testEngine(key, mode string) *engineReader {
	return &engineReader{config: engine.Config{Generation: 4, Enabled: true, Objects: []engine.Object{{Name: "Fixture", ID: "o", Enabled: true, Settings: []engine.Value{{Key: key, Mode: mode}}}}, Scopes: []engine.Branch{{Links: []engine.Link{{ID: "l", Object: "o", Order: 1, Enabled: true}}}}}}
}

func TestEnginePinnedProxy(t *testing.T) {
	device := directconn.DeviceDirect{Policy: "automatic", APIReady: true, ConnectionKey: "direct:path-1", PathGeneration: 3}
	f := newDirectStartV3(t, &directStateV3{enrolled: true, device: device}, 1)
	reader := testEngine(engine.Network, "disabled")
	reader.config.Objects[0].Settings = append(reader.config.Objects[0].Settings, engine.Value{Key: engine.Bitrate, Mode: "limit", Kbps: 80000})
	f.handler.PolicyReader = reader
	f.planner.proxyLostAfter = 2
	response, err := f.handler.StartPlaybackV2(newAuthorizedPlaybackContext(), f.caller, f.request)
	if err != nil || response.PlaybackPlan == nil || !strings.HasPrefix(response.PlaybackPlan.Stream.URL, "/") {
		t.Fatalf("expected fallback %v %+v", err, response.Terminal)
	}
	reader.config.Enabled = false
	reader.config.Objects[0].Name = "Renamed"
	record, err := f.handler.PlanStoreV3.GetAttempt(t.Context(), response.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	p := record.PolicyDecision.Policy
	if record.PolicyDecision.PolicyCapKbps != 80000 || reader.count != 1 || reader.reads != 1 || p.Network != "disabled" || p.Engine.Trace.Generation != 4 || p.Engine.Trace.Winners[0].Name != "Fixture" {
		t.Fatalf("%d/%d %+v", reader.count, reader.reads, p)
	}
}

func TestEngineDelivery(t *testing.T) {
	h, source, alt, req := policyMultiVersionFixture(t)
	reader := testEngine(engine.Dimensions, "1080p")
	h.PolicyReader = reader
	r := httptest.NewRequest("GET", "/", nil)
	p := playback.AdminPolicy{}.ApplyEngine(reader.config, engine.Facts{})
	r = r.WithContext(context.WithValue(r.Context(), policyKey{}, &playback.PolicyDecision{Policy: p}))
	for _, kind := range []playback.DeliveryV3{playback.DeliveryOriginalHTTPV3, playback.DeliveryRemuxProgressiveV3, playback.DeliveryRemuxHLSV3} {
		result := playback.PlannerResultV3{Plan: &playback.PlanV3{Delivery: kind}, PlayMethod: playback.PlayDirect}
		if _, failure := h.prepareTransportWithPolicyAndExclusionsV3(r, nil, source, result, mediaAuthModeV3{}, config.PlaybackRoutingPolicy{}, nil); failure == nil || !strings.Contains(failure.message, "policy") {
			t.Fatal("unsafe grant", kind)
		}
	}
	response, err := h.startPlaybackV2ForTest(t, req)
	if err != nil || response.PlaybackPlan == nil {
		t.Fatalf("alternate: %v %+v", err, response.Terminal)
	}
	rec, err := h.PlanStoreV3.GetAttempt(t.Context(), response.SessionID)
	if err != nil || rec.EffectiveMediaFileID != alt.ID || !rec.PolicyDecision.VideoCopied {
		t.Fatalf("expected authorized HD copy: %v %+v", err, rec.PolicyDecision)
	}
}
func TestEngineUnavailable(t *testing.T) {
	reader := testEngine(engine.VC1, "enabled")
	reader.err = errors.New("unavailable")
	h, _, _, req := policyMultiVersionFixture(t)
	h.PolicyReader = reader
	if _, err := h.startPlaybackV2ForTest(t, req); err == nil {
		t.Fatal("started without configuration")
	}
}

func (*engineReader) EngineReceiver(_ context.Context, user int, session string) (string, error) {
	if user == 7 && session == "active" {
		return "screen", nil
	}
	return "", nil
}
func TestEngineReceiverAdvice(t *testing.T) {
	reader := testEngine(engine.Network, "disabled")
	reader.config.Objects[0].Settings = append(reader.config.Objects[0].Settings, engine.Value{Key: engine.Bitrate, Mode: "limit", Kbps: 80000})
	reader.policy = playback.AdminPolicy{Registered: true, PolicyRule: playback.PolicyRule{Network: "automatic"}}
	reader.config.Scopes[0].Scope = engine.Scope{Account: 7, Device: "screen"}
	registry := &policyDevices{entries: []userstore.DeviceEntry{{DeviceID: "screen"}}}
	h := PlaybackHandler{PolicyReader: reader, StoreProvider: testUserStoreProvider{store: registry}}
	check := func(account int, login, mode string) {
		t.Helper()
		ctx := apimw.SetClaims(t.Context(), &auth.Claims{UserID: account, SessionID: login, TokenType: auth.TokenTypeAccess})
		p, err := h.ViewerPlaybackPolicy(ctx, "")
		if err != nil || p.Network != mode {
			t.Fatalf("account %d: %+v %v", account, p, err)
		}
	}
	check(7, "active", "disabled")
	check(8, "active", "automatic")
	check(7, "revoked", "automatic")
	registry.entries = nil
	check(7, "active", "automatic")
}
func TestEnginePinnedSelection(t *testing.T) {
	for _, differentEdition := range []bool{false, true} {
		h, _, alt, req := policyMultiVersionFixture(t)
		h.PolicyReader = testEngine(engine.Dimensions, "1080p")
		req.AllowAlternateVersions = new(differentEdition)
		if differentEdition {
			alt.EditionKey = "other"
		}
		res, err := h.startPlaybackV2ForTest(t, req)
		if err != nil {
			t.Fatal(err)
		}
		if res.PlaybackPlan != nil {
			rec, err := h.PlanStoreV3.GetAttempt(t.Context(), res.SessionID)
			if err != nil || rec.EffectiveMediaFileID == alt.ID || rec.PolicyDecision.VideoCopied {
				t.Fatal(err, rec)
			}
			h.tm.CloseTranscodeSession(res.SessionID, "")
		}
	}
}

func TestEngineBudgetSelection(t *testing.T) {
	h, source, alt, req := policyMultiVersionFixture(t)
	reader := testEngine(engine.Bitrate, "limit")
	reader.config.Objects[0].Settings[0].Kbps = 5000
	h.PolicyReader = reader
	alt.Bitrate, alt.VideoTracks[0].Bitrate = 4000, 3750
	res, err := h.startPlaybackV2ForTest(t, req)
	if err != nil || res.PlaybackPlan == nil {
		t.Fatalf("%v %+v", err, res.Terminal)
	}
	rec, err := h.PlanStoreV3.GetAttempt(t.Context(), res.SessionID)
	if err != nil || rec.EffectiveMediaFileID != alt.ID || !rec.PolicyDecision.VideoCopied {
		t.Fatalf("alternate %v %+v", err, rec)
	}
	d := rec.PolicyDecision
	if d.PolicyCapKbps != 5000 || d.EffectiveCapKbps != 5000 || d.ServerCapKbps != 0 {
		t.Fatal(d)
	}
	if err := reader.config.Apply(engine.Edit{Action: "unlink_delete", ID: "o"}); err != nil {
		t.Fatal(err)
	}
	if d.Policy.Engine.Trace.Winners[0].Name != "Fixture" || engine.Resolve(reader.config, engine.Facts{}).Get(engine.Bitrate).Kbps != 0 {
		t.Fatal("unpinned")
	}
	r := httptest.NewRequest("GET", "/", nil)
	r = r.WithContext(context.WithValue(r.Context(), policyKey{}, &d))
	for _, kind := range []playback.DeliveryV3{playback.DeliveryOriginalHTTPV3, playback.DeliveryRemuxProgressiveV3, playback.DeliveryRemuxHLSV3} {
		result := playback.PlannerResultV3{Plan: &playback.PlanV3{Delivery: kind}, PlayMethod: playback.PlayDirect}
		if _, failure := h.prepareTransportWithPolicyAndExclusionsV3(r, nil, source, result, mediaAuthModeV3{}, config.PlaybackRoutingPolicy{}, nil); failure == nil || !strings.Contains(failure.message, "policy") {
			t.Fatal("unsafe grant", kind)
		}
	}
}

func TestEngineBudgetAfterDelete(t *testing.T) {
	reader := testEngine(engine.Bitrate, "limit")
	reader.config.Objects[0].Settings[0].Kbps = 50000
	f := newVersionChangeFixtureV3(t, func(f *versionChangeFixtureV3) {
		f.handler.PolicyReader = reader
		f.startRequest.SubtitleTrackID, f.startRequest.SubtitleTrackIndex = "", nil
	})
	if err := reader.config.Apply(engine.Edit{Action: "unlink_delete", ID: "o"}); err != nil {
		t.Fatal(err)
	}
	next := f.replan(t, f.started, "policy-quality", playback.ReplanOperationQualityChangeV3, "original", f.started.PlaybackPlan.SelectedTracks)
	record, err := f.handler.PlanStoreV3.GetAttempt(t.Context(), next.SessionID)
	if err != nil || record.PolicyDecision.PolicyCapKbps != 50000 || record.PolicyDecision.EffectiveCapKbps != 50000 || reader.count != 1 {
		t.Fatal("replan did not retain the original budget", err, reader.count)
	}
}
