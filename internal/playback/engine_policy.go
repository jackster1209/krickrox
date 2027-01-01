package playback

import "github.com/Silo-Server/silo-server/internal/playback/engine"

// Immutable after resolution. Retaining the pre-overlay sources separately
// keeps the attempt readable after an object is renamed, disabled or removed.
type EngineSnapshot struct {
	Baseline      PolicyRule    `json:"baseline"`
	NetworkSource string        `json:"network_source"`
	DecoderSource string        `json:"decoder_source"`
	Trace         *engine.Trace `json:"trace"`
}

func (p AdminPolicy) ApplyEngine(c engine.Config, f engine.Facts) AdminPolicy {
	if !c.Enabled {
		return p
	}
	if !p.Registered {
		f.Device = ""
	}
	t := engine.Resolve(c, f)
	p.Engine = &EngineSnapshot{p.PolicyRule, p.NetworkScope, p.DecoderScope, t}
	for _, w := range t.Winners {
		v := w.Value
		switch v.Key {
		case engine.Network:
			p.Network, p.NetworkScope = v.Mode, "object"
		case engine.Decoder:
			if p.Registered || v.Mode == "reported" {
				p.HEVC, p.DecoderKbps, p.DecoderScope = v.Mode, v.Kbps, "object"
			}
		case engine.Level:
			if p.Registered {
				p.LevelKbps = v.Kbps
			}
		}
	}
	return p
}

func (r PolicyRule) LocalValues() []engine.Value {
	var values []engine.Value
	if r.Network != "" {
		values = append(values, engine.Value{Key: engine.Network, Mode: r.Network})
	}
	if r.HEVC != "" {
		values = append(values, engine.Value{Key: engine.Decoder, Mode: r.HEVC, Kbps: r.DecoderKbps})
	}
	if r.LevelKbps > 0 {
		values = append(values, engine.Value{Key: engine.Level, Mode: "override", Kbps: r.LevelKbps})
	}
	return values
}
