package playback

import "testing"

func TestPolicyInheritance(t *testing.T) {
	layers := [3]PolicyLayer{{1, PolicyRule{Network: "disabled", HEVC: "override", DecoderKbps: 120000}}, {2, PolicyRule{HEVC: "reported"}}, {3, PolicyRule{Network: "automatic", LevelKbps: 80000}}}
	v, err := ResolvePolicy(layers, 2, true)
	if err != nil || v.Effective.IgnoresEstimates() || v.Effective.DecoderKbps != 0 || v.Effective.HEVC != "reported" || (HasBandwidthPolicy && (v.Effective.NetworkScope != "device" || v.Inherited.Network != "disabled")) || (HasHEVCPolicy && v.Effective.LevelKbps != 80000) || v.Local.Rule != layers[2].Rule.Visible() {
		t.Fatalf("%+v %v", v, err)
	}
	for _, bad := range []PolicyRule{{Network: "off"}, {HEVC: "unlimited", DecoderKbps: 500}, {HEVC: "override"}, {HEVC: "override", DecoderKbps: -1}, {HEVC: "override", DecoderKbps: 1000001}, {LevelKbps: 99}} {
		if bad.Valid(true) {
			t.Fatalf("invalid %+v", bad)
		}
	}
	if layers[2].Rule.Valid(false) {
		t.Fatal("level override allowed outside device")
	}
}
