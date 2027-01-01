package playback

import "errors"

var (
	ErrPolicyConflict = errors.New("playback policy revision changed")
	ErrPolicyInvalid  = errors.New("invalid playback policy or scope")
)

// Empty fields inherit. Each bitrate and its mode form a single value.
type PolicyRule struct {
	Network     string `json:"network" enum:",automatic,advisory,disabled"`
	HEVC        string `json:"hevc" enum:",reported,override,unlimited"`
	DecoderKbps int    `json:"decoder_kbps" minimum:"0" maximum:"1000000"`
	LevelKbps   int    `json:"level_kbps" minimum:"0" maximum:"1000000"`
}

func (r PolicyRule) Valid(device bool) bool {
	valid := func(k int) bool { return k >= 100 && k <= 1000000 }
	switch r.Network {
	case "", "automatic", "advisory", "disabled":
	default:
		return false
	}
	if r.LevelKbps != 0 && (!device || !valid(r.LevelKbps)) {
		return false
	}
	switch r.HEVC {
	case "", "reported", "unlimited":
		return r.DecoderKbps == 0
	case "override":
		return valid(r.DecoderKbps)
	}
	return false
}

type PolicyLayer struct {
	Revision int64      `json:"revision"`
	Rule     PolicyRule `json:"rule"`
}

type PolicyView struct {
	HEVCAvailable      bool        `json:"hevc_available"`
	BandwidthAvailable bool        `json:"bandwidth_available"`
	Local              PolicyLayer `json:"local"`
	Inherited          AdminPolicy `json:"inherited"`
	Effective          AdminPolicy `json:"effective"`
	Registered         bool        `json:"registered"`
}

// AdminPolicy is resolved on the server and never part of a native request.
// Value fields make attempt copies independent, including in the memory store.
type AdminPolicy struct {
	budgetKbps int             // Derived from the pinned trace and request, never from the client policy.
	Engine     *EngineSnapshot `json:"engine,omitempty"`
	PolicyRule
	Revision     int64  `json:"revision"`
	NetworkScope string `json:"network_scope"`
	DecoderScope string `json:"decoder_scope"`
	Registered   bool   `json:"registered"`
}

func (p AdminPolicy) IgnoresEstimates() bool {
	return HasBandwidthPolicy && (p.Network == "advisory" || p.Network == "disabled")
}

func ResolvePolicy(layers [3]PolicyLayer, depth int, registered bool) (PolicyView, error) {
	p := AdminPolicy{PolicyRule: PolicyRule{Network: "automatic", HEVC: "reported"}, NetworkScope: "upstream", DecoderScope: "upstream", Registered: registered}
	var v PolicyView
	for i, scope := range []string{"global", "account", "device"} {
		if i > depth {
			break
		}
		layer := layers[i]
		rule := layer.Rule
		if !rule.Valid(i == 2) {
			return PolicyView{}, ErrPolicyInvalid
		}
		layer.Rule = rule.Visible()
		rule = layer.Rule
		v = PolicyView{HEVCAvailable: HasHEVCPolicy, BandwidthAvailable: HasBandwidthPolicy, Local: layer, Inherited: p, Registered: registered}
		p.Revision = max(p.Revision, layer.Revision)
		if rule.Network != "" {
			p.Network, p.NetworkScope = rule.Network, scope
		}
		if rule.HEVC != "" {
			p.HEVC, p.DecoderKbps, p.DecoderScope = rule.HEVC, rule.DecoderKbps, scope
		}
		if i == 2 {
			p.LevelKbps = rule.LevelKbps
		}
	}
	v.Effective = p
	return v, nil
}

// PolicyDecision contains only bounded planning facts for acting administrators.
// Numeric measurement fields use zero for absent or unknown evidence.
type PolicyDecision struct {
	Policy                AdminPolicy `json:"policy"`
	Operation             string      `json:"operation"`
	Failure               string      `json:"failure"`
	RawEstimateKbps       int         `json:"raw_estimate_kbps"`
	RawSource             string      `json:"raw_source"`
	ObservedKbps          int         `json:"observed_kbps"`
	ProbeKbps             int         `json:"probe_kbps"`
	SampleKbps            int         `json:"sample_kbps"`
	LearnedKbps           int         `json:"learned_kbps"`
	LearnedUntil          string      `json:"learned_until"`
	EffectiveEstimateKbps int         `json:"effective_estimate_kbps"`
	AutoBudgetKbps        int         `json:"auto_budget_kbps"`
	PolicyCapKbps         int         `json:"policy_cap_kbps,omitempty"`
	EffectiveCapKbps      int         `json:"effective_cap_kbps,omitempty"`
	BudgetReason          string      `json:"budget_reason,omitempty"`
	ViewerCapKbps         int         `json:"viewer_cap_kbps"`
	ServerCapKbps         int         `json:"server_cap_kbps"`
	Quality               string      `json:"quality"`
	RequestedFile         int         `json:"requested_file"`
	EffectiveFile         int         `json:"effective_file"`
	SourceCodec           string      `json:"source_codec"`
	SourceKbps            int         `json:"source_kbps"`
	SourceLevel           int         `json:"source_level"`
	ReportedDecoderKbps   int         `json:"reported_decoder_kbps"`
	EffectiveDecoderKbps  int         `json:"effective_decoder_kbps"`
	DecoderLevel          int         `json:"decoder_level"`
	ReportedLevelKbps     int         `json:"reported_level_kbps"`
	EffectiveLevelKbps    int         `json:"effective_level_kbps"`
	DecoderEvidence       string      `json:"decoder_evidence"`
	HDR10Kbps             int         `json:"hdr10_kbps"`
	Decision              string      `json:"decision"`
	Delivery              string      `json:"delivery"`
	VideoCopied           bool        `json:"video_copied"`
	Adaptation            string      `json:"adaptation"`
}

// Visible filters authored fields. A missing module must never turn an
// inherited value into an explicit override.
func (r PolicyRule) Visible() PolicyRule {
	if !HasBandwidthPolicy {
		r.Network = ""
	}
	if !HasHEVCPolicy {
		r.HEVC, r.DecoderKbps, r.LevelKbps = "", 0, 0
	}
	return r
}

// Active also applies to snapshots saved before a module was retired.
// The original decision remains available for historical inspection.
func (p AdminPolicy) Active() AdminPolicy {
	if !HasBandwidthPolicy && p.Network != "" {
		p.Network, p.NetworkScope = "automatic", "upstream"
	}
	if !HasHEVCPolicy && (p.HEVC != "" || p.LevelKbps != 0) {
		p.HEVC, p.DecoderScope, p.DecoderKbps, p.LevelKbps = "reported", "upstream", 0, 0
	}
	return p
}
