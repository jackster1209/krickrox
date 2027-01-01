package jellycompat

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Silo-Server/silo-server/internal/models"
	"testing"
	"time"

	"github.com/Silo-Server/silo-server/internal/catalog"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

func TestEngineCompat(t *testing.T) {
	c := engine.Config{Enabled: true, Objects: []engine.Object{{ID: "v", Enabled: true, Settings: []engine.Value{{Key: engine.VC1, Mode: "enabled"}}, Conditions: []engine.Condition{{Field: "account", Include: []string{"5"}}}}}, Scopes: []engine.Branch{{Links: []engine.Link{{Object: "v", ID: "l", Enabled: true, Order: 1}}}}}
	h := PlaybackHandler{engineState: func(context.Context, bool) (engine.Config, error) { return c, nil }}
	allow, err := h.versionAllowed(t.Context(), 5, &playbackInfoRequest{})
	if err != nil || allow(catalog.FileVersion{CodecVideo: "wvc1"}) || !allow(catalog.FileVersion{CodecVideo: "h264"}) {
		t.Fatal(err)
	}
	other, err := h.versionAllowed(t.Context(), 6, &playbackInfoRequest{})
	if err != nil || !other(catalog.FileVersion{CodecVideo: "wvc1"}) {
		t.Fatal(err)
	}
}

func TestEngineStatic(t *testing.T) {
	codec := NewResourceIDCodec()
	c := engine.Config{Enabled: true, Objects: []engine.Object{{ID: "v", Enabled: true, Settings: []engine.Value{{Key: engine.VC1, Mode: "enabled"}}}}, Scopes: []engine.Branch{{Links: []engine.Link{{Object: "v", ID: "l", Enabled: true, Order: 1}}}}}
	h := PlaybackHandler{codec: codec, engineState: func(context.Context, bool) (engine.Config, error) { return c, nil },
		content:       &stubContentService{detail: &upstreamItemDetail{ContentID: "movie-1", Type: "movie", Versions: []catalog.FileVersion{{FileID: 42, CodecVideo: "h264", Container: "mkv"}, {FileID: 43, CodecVideo: "wvc1", Container: "mkv"}}}},
		playbackStore: NewPlaybackSessionStore(time.Hour, nil), sessionMgr: &testCompatSessionManager{}}
	item := codec.EncodeStringID(EncodedIDItem, "movie-1")
	s := &Session{StreamAppUserID: 1}
	play, source, err := h.createStaticPlaySession(t.Context(), s, item, "", "")
	if err != nil || source == nil || source.Version.FileID != 42 || len(play.MediaSources) != 1 {
		t.Fatal(source, err)
	}
	if _, _, err = h.createStaticPlaySession(t.Context(), s, item, codec.EncodeIntID(EncodedIDMediaSource, 43), ""); !errors.Is(err, errEngineRestricted) {
		t.Fatal("explicit VC-1 static grant", err)
	}
}

func TestEngineCompatBudget(t *testing.T) {
	c := engine.Config{Enabled: true, Objects: []engine.Object{{ID: "v", Enabled: true, Settings: []engine.Value{{Key: engine.Bitrate, Mode: "limit", Kbps: 5000}}}}, Scopes: []engine.Branch{{Links: []engine.Link{{Object: "v", ID: "link", Enabled: true, Order: 1}}}}}
	h := PlaybackHandler{codec: NewResourceIDCodec(), engineState: func(context.Context, bool) (engine.Config, error) { return c, nil }}
	req := playbackInfoRequest{serverBitrateCapKbps: 5000}
	if _, err := h.versionAllowed(t.Context(), 1, &req); err != nil || !req.engineBudget {
		t.Fatal(err)
	}
	version := catalog.FileVersion{FileID: 42, Container: "mkv", CodecVideo: "h264", CodecAudio: "aac", Bitrate: 4900, VideoTracks: []models.VideoTrack{{Codec: "h264", Width: 1920, Height: 1080, Bitrate: 4900}}, AudioTracks: []models.AudioTrack{{Codec: "aac", Channels: 2, Bitrate: 300}}}
	profile := DeviceProfile{DirectPlayProfiles: []DirectPlayProfile{{Type: "Video", Container: "mkv", VideoCodec: "h264", AudioCodec: "aac"}}, TranscodingProfiles: []TranscodingProfile{{Type: "Video", Container: "ts", Protocol: "hls", VideoCodec: "h264", AudioCodec: "aac"}}}
	source := h.buildPlaybackSource("item", "play", version, profile, req, true)
	if source.SupportsDirectPlay || source.SupportsDirectStream || !source.engineAllowsHLS() || source.TargetBitrateKbps+192 > 4750 {
		t.Fatal(source)
	}
	data, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	var frozen PlaybackMediaSource
	if json.Unmarshal(data, &frozen) != nil || frozen.EngineBudgetKbps != 5000 || frozen.engineAllowsCopy(&models.MediaFile{Bitrate: 5001}) {
		t.Fatal("lost budget")
	}
	frozen.TargetBitrateKbps = 0
	if frozen.engineAllowsHLS() {
		t.Fatal("unbounded manifest")
	}
	frozen.TargetBitrateKbps = 4900
	if frozen.engineAllowsHLS() {
		t.Fatal("AAC not reserved")
	}
	frozen.SupportsTranscoding = false
	frozen.TargetBitrateKbps = 2000
	if frozen.engineAllowsHLS() {
		t.Fatal("unoffered manifest")
	}
}
