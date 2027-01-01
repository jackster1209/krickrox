package playback

import (
	"testing"

	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

func TestEngineOwnership(t *testing.T) {
	baseline := AdminPolicy{PolicyRule: PolicyRule{Network: "advisory", HEVC: "override", DecoderKbps: 80000}, Registered: true, Revision: 7}
	facts := engine.Normalize(4, "tv", "tv", "android", "remote")
	cfg := engine.Config{Generation: 2, Objects: []engine.Object{{ID: "o", Name: "Test", Enabled: true, Settings: []engine.Value{{Key: engine.Decoder, Mode: "reported"}}}}, Scopes: []engine.Branch{{Links: []engine.Link{{ID: "l", Object: "o", Order: 1, Enabled: true}}}}}
	if p := baseline.ApplyEngine(cfg, facts); p != baseline {
		t.Fatal(p)
	}
	cfg.Enabled = true
	p := baseline.ApplyEngine(cfg, facts)
	if p.HEVC != "reported" || p.DecoderKbps != 0 || p.Network != "advisory" || p.Engine.Baseline != baseline.PolicyRule {
		t.Fatal(p)
	}
	cfg.Objects[0].Name = "After"
	cfg.Scopes = nil
	if q := baseline.ApplyEngine(cfg, facts); q.PolicyRule != baseline.PolicyRule || p.Engine.Trace.Winners[0].Name != "Test" {
		t.Fatal(q)
	}
}
