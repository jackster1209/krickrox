package jellycompat

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Silo-Server/silo-server/internal/catalog"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

func TestEngineCompat(t *testing.T) {
	c := engine.Config{Enabled: true, Objects: []engine.Object{{ID: "v", Enabled: true, Settings: []engine.Value{{Key: engine.VC1, Mode: "enabled"}}, Conditions: []engine.Condition{{Field: "account", Include: []string{"5"}}}}}, Scopes: []engine.Branch{{Links: []engine.Link{{Object: "v", ID: "l", Enabled: true, Order: 1}}}}}
	h := PlaybackHandler{engineState: func(context.Context, bool) (engine.Config, error) { return c, nil }}
	allow, err := h.versionAllowed(t.Context(), 5)
	if err != nil || allow(catalog.FileVersion{CodecVideo: "wvc1"}) || !allow(catalog.FileVersion{CodecVideo: "h264"}) {
		t.Fatal(err)
	}
	other, err := h.versionAllowed(t.Context(), 6)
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
