package handlers

import (
	"context"
	"time"

	"github.com/Silo-Server/silo-server/internal/playback"
)

// Ignore only estimate changes. An explicit return to Auto without an
// estimate, a cap change or a learned-limit reset retains upstream semantics.
func ignoredEstimateIntent(p playback.AdminPolicy, req playback.ReplanRequestV3, start playback.StartRequestV3) bool {
	quality, _ := playback.NormalizeQualityV3(req.QualityPreference)
	return p.IgnoresEstimates() && req.BandwidthEstimateKbps != nil && quality == playback.QualityAutoV3 &&
		start.QualityPreference == quality && optionalPositiveIntV3(req.BandwidthCapKbps) == optionalPositiveIntV3(start.BandwidthCapKbps) && req.LearnedLimit != playback.LearnedLimitClearV3
}

func rememberLimit(ctx context.Context, kbps int, until time.Time) {
	d := policyDecision(ctx)
	d.LearnedKbps, d.LearnedUntil = kbps, until.UTC().Format(time.RFC3339)
}
