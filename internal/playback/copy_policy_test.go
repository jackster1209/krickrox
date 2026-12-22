package playback

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/Silo-Server/silo-server/internal/models"
)

func TestCopyPolicyKeepsOtherDecoderConstraints(t *testing.T) {
	p := AdminPolicy{Registered: true, PolicyRule: PolicyRule{HEVC: "unlimited", LevelKbps: 150000}}
	r := validStartRequestV3()
	r.Capabilities.VideoEvidence = EvidenceExactV3
	c := VideoDecodeCapabilityV3{Codec: "hevc", Hardware: true, Profiles: []string{"main 10"}, Levels: []int{153}, BitDepths: []int{10}, MaxWidth: 3840, MaxHeight: 2160, MaxFrameRate: 60, MaxBitrateKbps: 40000}
	r.Capabilities.VideoDecode = []VideoDecodeCapabilityV3{c}
	s := SourceDescriptorV3{VideoCodec: "hevc", VideoProfile: "main 10", VideoLevel: 156, BitDepth: 10, BitrateKbps: 40300, Width: 3840, Height: 2160, FrameRate: 24, DynamicRange: "sdr"}
	if ok, _ := videoCopyEligibleV3(s, r, p); !ok {
		t.Fatal("positive control")
	}
	if ok, _ := videoEligibleV3(s, r); ok || r.Capabilities.VideoDecode[0].MaxBitrateKbps != 40000 {
		t.Fatal("shared encode/offline helper or evidence changed")
	}
	for _, change := range []func(*SourceDescriptorV3){
		func(s *SourceDescriptorV3) { s.VideoProfile = "main 12" },
		func(s *SourceDescriptorV3) { s.VideoLevel = 180 },
		func(s *SourceDescriptorV3) { s.VideoLevel = 157 },
		func(s *SourceDescriptorV3) { s.Width = 4096 },
		func(s *SourceDescriptorV3) { s.Height = 2400 },
		func(s *SourceDescriptorV3) { s.BitDepth = 12 },
		func(s *SourceDescriptorV3) { s.FrameRate = 120 },
		func(s *SourceDescriptorV3) { s.VideoCodec = "av1" },
		func(s *SourceDescriptorV3) { s.BitrateKbps = 0 },
	} {
		bad := s
		change(&bad)
		if ok, _ := videoCopyEligibleV3(bad, r, p); ok {
			t.Fatalf("incompatible source %+v", bad)
		}
	}
	// A decoder exception cannot raise an independent output HDR10 ceiling.
	s.DynamicRange = "hdr10"
	r.ClientPlaybackContext.Output.Display = nil
	r.ClientPlaybackContext.Output.HDRDetails = &HDRCapabilitiesV3{HDR10: true, HDR10MaxBitrateKbps: 40000}
	if ok, _ := videoCopyEligibleV3(s, r, p); !ok {
		t.Fatal("expected decoder bitrate exception")
	}
	if ok, _ := outputRangeEligibleV3(s, r); ok {
		t.Fatal("decoder exception changed output HDR10 limit")
	}
	r.ClientPlaybackContext.Output.HDRDetails.HDR10MaxBitrateKbps = 41000
	if ok, _ := outputRangeEligibleV3(s, r); !ok {
		t.Fatal("HDR10 fixture did not admit compatible output")
	}
	s.DynamicRange = "sdr"
	r.Capabilities.VideoDecode[0].Hardware = false
	if ok, _ := videoCopyEligibleV3(s, r, p); ok {
		t.Fatal("software inherited hardware level exception")
	}
}

func TestCopyPolicyHEVCLevelEvidence(t *testing.T) {
	req := validStartRequestV3()
	req.Capabilities.VideoEvidence = EvidenceExactV3
	req.Capabilities.VideoDecode = hevcMain10DecodeV3()
	entry := &req.Capabilities.VideoDecode[0]
	// Let the level decide the picture and sample-rate bounds.
	entry.MaxWidth, entry.MaxHeight, entry.MaxFrameRate, entry.MaxBitrateKbps = 0, 0, 0, 40_000
	decoder := AdminPolicy{Registered: true, PolicyRule: PolicyRule{HEVC: "override", DecoderKbps: 80_000}}
	both := decoder
	both.LevelKbps = 80_000
	unregistered := both
	unregistered.Registered = false
	// Standalone fork bases before Silo #6058 cannot prove cross-family fits.
	_, measured := reflect.TypeFor[models.VideoTrack]().FieldByName("MaxDecPicBuffering")
	for _, tc := range []struct {
		name                  string
		level, height, buffer int
		fps                   float64
		fits                  bool
	}{
		{"same family", 156, 2160, 0, 24, true},
		{"five pictures", 186, 2160, 5, 24, measured},
		{"six pictures", 186, 2160, 6, 24, measured},
		{"seven pictures", 186, 2160, 7, 24, false},
		{"missing buffer", 186, 2160, 0, 24, false},
		{"coded buffer", 186, 1740, 7, 24, false},
		{"coded dimensions", 186, 2320, 6, 24, false},
		{"coded sample rate", 186, 2160, 5, 64.25, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var track models.VideoTrack
			if err := json.Unmarshal(fmt.Appendf(nil, `{"max_dec_pic_buffering":%d}`, tc.buffer), &track); err != nil {
				t.Fatal(err)
			}
			track.Codec, track.Profile, track.Level, track.BitDepth = "hevc", "main 10", tc.level, 10
			track.Width, track.Height, track.FrameRate, track.Bitrate = 3840, tc.height, fmt.Sprint(tc.fps), 40_000
			s := SourceDescriptorFromFileV3(&models.MediaFile{CodecVideo: "hevc", VideoTracks: []models.VideoTrack{track}}, 0)
			fits, _ := videoEligibleV3(s, req)
			if fits != tc.fits {
				t.Fatalf("stock eligibility %v, want %v", fits, tc.fits)
			}
			for _, p := range []AdminPolicy{{}, {Registered: true, PolicyRule: PolicyRule{HEVC: "reported"}}, unregistered} {
				if got, _ := videoCopyEligibleV3(s, req, p); got != fits {
					t.Fatalf("policy %+v changed upstream eligibility %v", p, fits)
				}
			}
			s.BitrateKbps = 40_300
			// A higher reported decoder cap must not mask an unregistered
			// device incorrectly receiving the level exception in diagnostics.
			entry.MaxBitrateKbps = 80_000
			d := PolicyDecision{Policy: unregistered}
			d.DescribeDecoder(s, req)
			if ok, _ := videoCopyEligibleV3(s, req, unregistered); ok || d.DecoderEvidence != "entry_rejected" {
				t.Fatal("unregistered device received a level exception")
			}
			entry.MaxBitrateKbps = 40_000
			if ok, _ := videoEligibleV3(s, req); ok {
				t.Fatal("stock offline or encode path accepted the over-limit stream")
			}
			for _, p := range []AdminPolicy{{}, unregistered, decoder, both} {
				// Only raising both limits may restore the stock 40 Mbps verdict.
				want := p == both && fits
				got, _ := videoCopyEligibleV3(s, req, p)
				d := PolicyDecision{Policy: p}
				d.DescribeDecoder(s, req)
				if got != want || (d.DecoderEvidence == "entry_fits") != want {
					t.Fatalf("policy %+v: eligible %v, evidence %s, want %v", p, got, d.DecoderEvidence, want)
				}
			}
		})
	}
}
