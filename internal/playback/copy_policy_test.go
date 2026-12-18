package playback

import "testing"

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
