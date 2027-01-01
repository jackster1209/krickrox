package playback

import (
	"strings"

	"github.com/Silo-Server/silo-server/internal/models"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

func (p AdminPolicy) box() (int, int) {
	if p.Engine != nil {
		switch p.Engine.Trace.Get(engine.Dimensions).Mode {
		case "720p":
			return 1280, 720
		case "1080p":
			return 1920, 1080
		}
	}
	return 0, 0
}
func (p AdminPolicy) vetoVC1() bool {
	return p.Engine != nil && p.Engine.Trace.Get(engine.VC1).Mode == "enabled"
}
func vc1Codec(codec string) bool {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "vc1", "vc-1", "vc_1", "wvc1", "wmva", "smpte421m":
		return true
	}
	return false
}

// Never infer the missing edge from the library resolution label.
func (p AdminPolicy) RestrictsCopy(file *models.MediaFile) bool {
	if p.Engine == nil || file == nil || file.IsAudioOnly() {
		return false
	}
	if !FitsMediaBudget(file.Bitrate, file.VideoTracks, file.AudioTracks, p.MediaBudget()) {
		return true
	}
	return p.RestrictsVideoFormat(file)
}

// RestrictsVideoFormat is shared with compatibility version selection.
func (p AdminPolicy) RestrictsVideoFormat(file *models.MediaFile) bool {
	long, short := p.box()
	if long != 0 && len(file.VideoTracks) == 0 {
		return true
	}
	if p.vetoVC1() && vc1Codec(file.CodecVideo) {
		return true
	}
	for _, track := range file.VideoTracks {
		if p.vetoVC1() && vc1Codec(track.Codec) {
			return true
		}
		if long != 0 && (min(track.Width, track.Height) <= 0 || max(track.Width, track.Height) > long || min(track.Width, track.Height) > short) {
			return true
		}
	}
	return false
}

// Compare ratios against the largest even width within the bound. This
// also covers executors rounding up and older builds with a different scaler.
func fitsBothOrientations(width, height, target, long int) bool {
	if min(width, height, target) < 2 || target > min(width, height) {
		return false
	}
	fits := func(w, h int) bool {
		return int64(w)*int64(target) <= int64(min(long, w)&^1)*int64(h)
	}
	return fits(width, height) && fits(height, width)
}

// Both the nominal output and the FFmpeg scaler's rounded width must
// fit. Scaling uses the same even-height label as the executor.
func (p AdminPolicy) boundFrame(q *QualityResultV3, s SourceDescriptorV3) bool {
	long, short := p.box()
	if long == 0 {
		return true
	}
	if s.Width < 2 || s.Height < 2 {
		return false
	}
	// Software filters can see FFmpeg's autorotated frame. Hardware
	// filters can see coded dimensions instead. A rotation tag isn't
	// available in the planner, so size for both interpretations.
	h := min(short, s.Height, s.Width)
	if q.Height > 0 {
		h = min(h, q.Height)
	}
	for h &= ^1; h >= 2 && !fitsBothOrientations(s.Width, s.Height, h, long); h -= 2 {
	}
	if h < 2 {
		return false
	}
	width := scaledEvenWidth(s.Width, s.Height, h)
	if width < 2 || width > min(long, s.Width) {
		return false
	}
	if width != q.Width || h != q.Height {
		q.PreservesSource = false
		q.Width, q.Height, q.Label, q.Class = width, h, heightLabel(h), ladderClassForSize(width, h)
	}
	return true
}

// Validate again before issuing any direct, relay, remux or transcode
// grant. A changed source or reconstructed recipe must still fit.
func (p AdminPolicy) AllowsDelivery(file *models.MediaFile, r PlannerResultV3) bool {
	long, short := p.box()
	if long == 0 && !p.vetoVC1() && p.MediaBudget() == 0 {
		return true
	}
	if file == nil || r.Plan == nil {
		return false
	}
	if file.IsAudioOnly() {
		return true
	}
	if !p.fitsRecipe(file, r) {
		return false
	}
	plan := r.Plan
	if plan.Delivery != DeliveryTranscodeHLSV3 || r.PlayMethod != PlayTranscode || (r.TargetVideoCodec != "h264" && r.TargetVideoCodec != "hevc") {
		return !p.RestrictsCopy(file)
	}
	if long == 0 {
		return true
	}
	q := plan.EffectiveRecipe
	if len(file.VideoTracks) == 0 || q.Height == nil || q.Width == nil {
		return false
	}
	track := file.VideoTracks[0]
	w, h := *q.Width, *q.Height
	if track.Width < 2 || track.Height < 2 || h < 2 || w < 2 || h > track.Height || w > track.Width || r.TargetResolution != heightLabel(h) {
		return false
	}
	return h <= short && w <= long && fitsBothOrientations(track.Width, track.Height, h, long)
}
