package playback

import (
	"github.com/Silo-Server/silo-server/internal/models"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

// The immutable winning value and the two outside limits have distinct
// provenance. Only the planner receives the folded ceiling.
func (p AdminPolicy) PolicyCap() int {
	if p.Engine == nil {
		return 0
	}
	return p.Engine.Trace.Get(engine.Bitrate).Kbps
}

func (p AdminPolicy) WithBudget(viewer, server int) AdminPolicy {
	if cap := p.PolicyCap(); cap > 0 {
		p.budgetKbps = minPositiveV3(cap, minPositiveV3(viewer, server))
	}
	return p
}

func (p AdminPolicy) MediaBudget() int {
	return minPositiveV3(p.PolicyCap(), p.budgetKbps)
}

// File bitrate includes audio. Never add the soundtrack to that number.
// Check contradictory stream metadata independently, including switchable
// tracks in a direct file. A missing aggregate cannot verify the whole file.
func FitsMediaBudget(total int, video []models.VideoTrack, audio []models.AudioTrack, limit int) bool {
	if limit <= 0 {
		return true
	}
	if total <= 0 || normalizeBitrateKbpsV3(total) > limit {
		return false
	}
	v, a := 0, 0
	for _, track := range video {
		v = max(v, normalizeBitrateKbpsV3(track.Bitrate))
	}
	for _, track := range audio {
		a = max(a, normalizeBitrateKbpsV3(track.Bitrate))
	}
	return v <= limit && a <= limit-v
}

func (p AdminPolicy) fitsRecipe(file *models.MediaFile, r PlannerResultV3) bool {
	limit := p.MediaBudget()
	if limit <= 0 {
		return true
	}
	if r.PlayMethod == PlayTranscode {
		if r.Plan.Delivery != DeliveryTranscodeHLSV3 || (r.TargetVideoCodec != "h264" && r.TargetVideoCodec != "hevc") ||
			!r.TranscodeAudio || r.TargetAudioCodec != audioCodecAACV3 || r.TargetBitrateKbps <= 0 || r.TargetAudioBitrateKbps <= 0 {
			return false
		}
		return r.TargetBitrateKbps <= limit-r.TargetAudioBitrateKbps
	}
	if r.TranscodeAudio {
		_, audio := ResolveAACOutputV3(r.TargetAudioChannels, r.TargetAudioBitrateKbps)
		// Match the server's conservative remux reserve for replaced audio.
		if audio >= limit || !FitsMediaBudget(file.Bitrate, file.VideoTracks, nil, limit-audio) {
			return false
		}
	}
	return FitsMediaBudget(file.Bitrate, file.VideoTracks, file.AudioTracks, limit)
}

// Keep the original quality intent (it may require a bounded encode).
// Only offer fixed rungs that fit with the planner's audio reserve.
func budgetQualities(entries []AvailableQualityV3, req StartRequestV3, source SourceDescriptorV3, limit int) []AvailableQualityV3 {
	channels := aacOutputChannelsV3(req, DeliveryClassHLSV3, source.AudioChannels, true)
	_, audio := ResolveAACOutputV3(channels, 0)
	budget := limit * 95 / 100
	video := budget - min(audio, max(64, budget/4))
	out := entries[:0]
	for _, q := range entries {
		if q.PreservesSource || q.BitrateKbps <= video {
			out = append(out, q)
		}
	}
	return out
}
