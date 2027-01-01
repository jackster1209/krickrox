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
func (h *PlaybackHandler) versionAllowed(ctx context.Context, account int, req *playbackInfoRequest) (func(catalog.FileVersion) bool, error) {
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
	if cap := p.PolicyCap(); cap > 0 {
		req.engineBudget = true
		if req.serverBitrateCapKbps <= 0 || cap < req.serverBitrateCapKbps {
			req.serverBitrateCapKbps = cap
		}
	}
	// Only the dimension and codec vetoes remove entire versions. Hand
	// bitrate to the adapter's AAC-aware planner for bounded transcoding.
	return func(v catalog.FileVersion) bool {
		return !p.RestrictsVideoFormat(&models.MediaFile{VideoTracks: v.VideoTracks, CodecVideo: v.CodecVideo})
	}, nil
}

func allowVersion(catalog.FileVersion) bool { return true }

func (s PlaybackMediaSource) engineAllowsCopy(file *models.MediaFile) bool {
	return s.EngineBudgetKbps == 0 || file != nil && playback.FitsMediaBudget(file.Bitrate, file.VideoTracks, file.AudioTracks, s.EngineBudgetKbps)
}

// A caller can construct a manifest URL even when negotiation offered
// only a static file. Check the pinned route before starting an executor.
func (s PlaybackMediaSource) engineAllowsHLS() bool {
	if s.EngineBudgetKbps == 0 {
		return true
	}
	if !s.SupportsTranscoding {
		return false
	}
	if compatHLSCopiesVideo(s) {
		return !s.TranscodeAudio && playback.FitsMediaBudget(s.Version.Bitrate, s.Version.VideoTracks, s.Version.AudioTracks, s.EngineBudgetKbps)
	}
	_, aac := playback.ResolveAACOutputV3(s.TargetAudioChannels, 0)
	return s.TargetBitrateKbps > 0 && s.TargetBitrateKbps <= s.EngineBudgetKbps-aac
}
