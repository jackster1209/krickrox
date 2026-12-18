package handlers

import (
	"github.com/Silo-Server/silo-server/internal/playback"
	"testing"
)

func TestPlaybackPolicyCopyAndCaps(t *testing.T) {
	for _, tc := range []struct {
		name, network, mode                          string
		rate, level, custom, advanced, estimate, cap int
		copy, sibling                                bool
	}{
		{"device 80 Mbps", "automatic", "override", 40300, 153, 80000, 0, 0, 0, true, false},
		{"over device limit", "automatic", "override", 80001, 153, 80000, 0, 0, 0, false, false},
		{"upstream", "", "", 40300, 153, 0, 0, 0, 0, false, false},
		{"override", "advisory", "override", 40300, 153, 80000, 0, 12000, 0, true, false},
		{"disabled", "disabled", "override", 40300, 153, 80000, 0, 12000, 0, true, false},
		{"automatic", "automatic", "override", 40300, 153, 80000, 0, 12000, 0, true, true},
		{"cap", "advisory", "unlimited", 40300, 153, 0, 0, 12000, 10000, true, true},
		{"level", "advisory", "unlimited", 40300, 156, 0, 0, 0, 0, false, false},
		{"exception", "advisory", "override", 40300, 156, 80000, 80000, 0, 0, true, false},
		{"level cap", "advisory", "override", 40300, 156, 80000, 40000, 0, 0, false, false},
		{"different family", "disabled", "unlimited", 40300, 180, 0, 150000, 0, 0, false, false},
		{"high", "disabled", "override", 100000, 153, 150000, 0, 0, 0, true, false},
		{"over", "disabled", "override", 150001, 153, 150000, 0, 0, 0, false, false},
		{"viewer cap", "disabled", "override", 40300, 153, 80000, 0, 0, 3000, false, false},
	} {
		if !playback.HasBandwidthPolicy && tc.estimate > 0 && tc.network != "automatic" {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			h, source, alt, req := cellularMultiVersionFixtureV3(t)
			source.Bitrate, source.VideoTracks[0].Bitrate, source.VideoTracks[0].Level = tc.rate, tc.rate, tc.level
			req.Capabilities.VideoDecode[0].MaxBitrateKbps = 40000
			// Pin single-source cases. Otherwise upstream may legitimately
			// copy an unrelated compatible sibling after rejecting HEVC.
			if tc.estimate == 0 {
				req.AllowAlternateVersions = new(false)
			}
			if tc.estimate > 0 {
				req.BandwidthEstimateKbps = &tc.estimate
			}
			if tc.cap > 0 {
				req.BandwidthCapKbps = &tc.cap
			}
			if tc.network != "" {
				h.PolicyReader = &testPolicyReader{policy: playback.AdminPolicy{Registered: true, PolicyRule: playback.PolicyRule{Network: tc.network, HEVC: tc.mode, DecoderKbps: tc.custom, LevelKbps: tc.advanced}}}
			}
			started, err := h.startPlaybackV2ForTest(t, req)
			if err != nil {
				t.Fatal(err)
			}
			if started.PlaybackPlan == nil {
				if tc.copy {
					t.Fatalf("unexpected refusal %+v", started.Terminal)
				}
				return
			}
			defer h.tm.CloseTranscodeSession(started.SessionID, "")
			rec, err := h.PlanStoreV3.GetAttempt(t.Context(), started.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			if rec.PolicyDecision.VideoCopied != tc.copy || (rec.EffectiveMediaFileID == alt.ID) != tc.sibling || rec.NormalizedRequest.Capabilities.VideoDecode[0].MaxBitrateKbps != 40000 {
				t.Fatalf("decision %+v recipe %s", rec.PolicyDecision, rec.FrozenRecipe.TargetVideoCodec)
			}
			if tc.copy && rec.FrozenRecipe.PlayMethod != playback.PlayDirect && rec.FrozenRecipe.TargetVideoCodec != "copy" {
				t.Fatalf("unexpected video recipe %s", rec.FrozenRecipe.TargetVideoCodec)
			}
		})
	}
}

func TestPlaybackPolicyRetainsHDRRefusal(t *testing.T) {
	h, _, _, req := cellularMultiVersionFixtureV3(t)
	h.PolicyReader = &testPolicyReader{policy: playback.AdminPolicy{PolicyRule: playback.PolicyRule{Network: "advisory"}}}
	req.QualityPreference = "480p"
	req.AllowAlternateVersions = new(false)
	started, err := h.startPlaybackV2ForTest(t, req)
	if err != nil || started.Terminal == nil || started.Terminal.Reason != "hdr_transcode_unsupported" {
		t.Fatalf("missing HDR safety refusal %v %+v", err, started.Terminal)
	}
}
