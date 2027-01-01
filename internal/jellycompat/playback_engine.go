package jellycompat

import (
	"context"
	"errors"

	"github.com/Silo-Server/silo-server/internal/catalog"
	"github.com/Silo-Server/silo-server/internal/models"
	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
	"github.com/Silo-Server/silo-server/internal/streamlocation"
)

var errEngineUnavailable = errors.New("playback policy unavailable")
var errEngineRestricted = errors.New("playback policy prohibits this version")

// A compatibility device ID is not a native registered receiver. Resolve
// only known facts and pin the admissible sources in the playback session.
// This adapter cannot guarantee a bounded encode for a prohibited source.
func (h *PlaybackHandler) versionAllowed(ctx context.Context, account int) (func(catalog.FileVersion) bool, error) {
	if h.engineState == nil {
		return allowVersion, nil
	}
	c, err := h.engineState(ctx, true)
	if err != nil {
		return nil, errEngineUnavailable
	}
	if !c.Enabled {
		return allowVersion, nil
	}
	p := playback.AdminPolicy{}.ApplyEngine(c, engine.Normalize(account, "", "", "", string(streamlocation.FromContext(ctx))))
	return func(v catalog.FileVersion) bool {
		return !p.RestrictsCopy(&models.MediaFile{VideoTracks: v.VideoTracks, CodecVideo: v.CodecVideo})
	}, nil
}

func allowVersion(catalog.FileVersion) bool { return true }
