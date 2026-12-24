package playback

import (
	"slices"
	"strings"
)

// An entry is a value copy. Its slices, the request and the HEVC table
// remain untouched, including during concurrent alternate comparisons.
func (p AdminPolicy) copyDecoder(c VideoDecodeCapabilityV3) VideoDecodeCapabilityV3 {
	if !p.Registered || !strings.EqualFold(c.Codec, transcodeCodecHEVC) {
		return c
	}
	switch p.HEVC {
	case "override":
		c.MaxBitrateKbps = p.DecoderKbps
	case "unlimited":
		c.MaxBitrateKbps = 0
	}
	return c
}

// DescribeDecoder records the first matching entry that admits this source,
// or the final rejection when no eligible decoder did.
func (d *PolicyDecision) DescribeDecoder(s SourceDescriptorV3, r StartRequestV3) {
	if hdr := nativeOutputHDRV3(r); hdr != nil {
		d.HDR10Kbps = hdr.HDR10MaxBitrateKbps
	}
	if !strings.EqualFold(s.VideoCodec, transcodeCodecHEVC) {
		d.DecoderEvidence = "not_hevc"
		return
	}
	d.DecoderEvidence = "no_eligible_entry"
	for _, raw := range r.Capabilities.VideoDecode {
		if !strings.EqualFold(raw.Codec, s.VideoCodec) {
			continue
		}
		exact := r.Capabilities.VideoEvidence == EvidenceExactV3
		declared := r.Capabilities.VideoEvidence == EvidenceDeclaredV3
		if !declared && !raw.Hardware && !HasFeatureV3(r.ClientFeatures, FeatureSoftwareVideoDecodeV3) {
			continue
		}
		entry := d.Policy.copyDecoder(raw)
		d.ReportedDecoderKbps, d.EffectiveDecoderKbps = raw.MaxBitrateKbps, entry.MaxBitrateKbps
		d.DecoderLevel, d.ReportedLevelKbps, d.EffectiveLevelKbps = 0, 0, 0
		if len(raw.Levels) > 0 {
			d.DecoderLevel = slices.Max(raw.Levels)
			if exact && raw.Hardware && s.VideoLevel > d.DecoderLevel {
				d.ReportedLevelKbps = hevcLevelLimitsV3[d.DecoderLevel].maxBRKbps
				d.EffectiveLevelKbps = d.ReportedLevelKbps
				if d.Policy.LevelKbps > 0 && d.Policy.Registered && d.ReportedLevelKbps > 0 {
					d.EffectiveLevelKbps = d.Policy.LevelKbps
				}
			}
		}
		d.DecoderEvidence = "entry_rejected"
		s.copyLevelKbps = d.EffectiveLevelKbps
		if videoDecodeTakesSourceV3(entry, s, r.Capabilities.VideoEvidence == EvidencePlatformAttestedV3 && raw.Hardware, exact && s.FrameRate <= maxTradedFrameRateV3+0.01, exact && raw.Hardware) {
			d.DecoderEvidence = "entry_fits"
			return
		}
	}
}
