package playback

import "testing"

// Explicit resets own their field. An unrelated device rule must not erase them.
func TestEngineLegacy(t *testing.T) {
	layers := [3]PolicyLayer{
		{Revision: 3, Rule: PolicyRule{Network: "disabled", HEVC: "override", DecoderKbps: 80000}},
		{Revision: 8, Rule: PolicyRule{Network: "automatic", HEVC: "reported"}},
		{Revision: 6, Rule: PolicyRule{Network: "advisory"}},
	}
	v, err := ResolvePolicy(layers, 2, true)
	if err != nil || v.Effective.Revision != 8 || v.Effective.NetworkScope != "device" || !v.Effective.IgnoresEstimates() || v.Effective.HEVC != "reported" || v.Effective.DecoderKbps != 0 || v.Effective.DecoderScope != "account" {
		t.Fatal(v, err)
	}
	for mode, ignored := range map[string]bool{"automatic": false, "advisory": true, "disabled": true} {
		p := v.Effective
		p.Network = mode
		if p.IgnoresEstimates() != ignored {
			t.Fatal(mode)
		}
	}
}
