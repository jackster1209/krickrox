package handlers

import (
	"context"
	"fmt"
	"testing"
	"time"

	apimw "github.com/Silo-Server/silo-server/internal/api/middleware"
	"github.com/Silo-Server/silo-server/internal/auth"
	"github.com/Silo-Server/silo-server/internal/clientip"
	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/connectionstore"
)

func TestPlaybackPolicyObservationsDB(t *testing.T) {
	pool := connectionTestPool(t)
	ctx := t.Context()
	var user int
	if err := pool.QueryRow(ctx, `INSERT INTO users(username,role) VALUES($1,'user') RETURNING id`, fmt.Sprintf("policy-%d", time.Now().UnixNano())).Scan(&user); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM users WHERE id=$1`, user) })
	ctx = apimw.SetProfileID(apimw.SetClaims(ctx, &auth.Claims{UserID: user, Role: "user", TokenType: auth.TokenTypeAccess}), "profile-1")
	ctx = clientip.SetContext(ctx, "192.168.1.10")
	for _, network := range []string{"advisory", "disabled"} {
		for _, kind := range []string{"probe", "sample", "learned", "rebuffer"} {
			t.Run(network+"/"+kind, func(t *testing.T) {
				h, source, _, req := policyMultiVersionFixture(t)
				h.PolicyReader = &testPolicyReader{policy: playback.AdminPolicy{PolicyRule: playback.PolicyRule{Network: network}}}
				h.Connections = &connectionstore.Store{Pool: pool}
				req.ClientFeatures = append(req.ClientFeatures, playback.FeatureBufferingQualityV1)
				device := network + kind
				caller := PlaybackCaller{UserID: user, ProfileID: "profile-1", InstallationID: serviceInstallation, ConnectionDeviceID: device}
				key, _ := connectionstore.Key(ctx, h.JWTSecret, connectionstore.ClassRegular, "")
				var err error
				switch kind {
				case "probe":
					err = h.Connections.ReportProbe(ctx, user, device, key, connectionstore.ProbeResult{Kbps: 12000, Bytes: 1500000, DurationMS: 1000, Transport: "wifi"}, 0)
				case "sample":
					err = h.Connections.ReportSample(ctx, user, device, key, 12000, time.Hour, time.Now())
				case "learned":
					err = h.Connections.Observe(ctx, user, device, key, 12000)
				case "rebuffer":
					req.BandwidthEstimateKbps = new(20000)
					req.BandwidthEstimateSource = playback.BandwidthEstimateObservedRebufferV3
					req.ObservedThroughputKbps = new(12000)
				}
				if err != nil {
					t.Fatal(err)
				}
				started, err := h.StartPlaybackV2(ctx, caller, req)
				if err != nil || started.PlaybackPlan == nil || started.PlaybackPlan.EffectiveMediaFileID != source.ID || started.PlaybackPlan.BandwidthLimit != nil {
					t.Fatalf("start %v %+v", err, started)
				}
				defer h.tm.CloseTranscodeSession(started.SessionID, "")
				rec, err := h.PlanStoreV3.GetAttempt(ctx, started.SessionID)
				if err != nil || rec.NormalizedRequest.BandwidthEstimateKbps != nil || rec.NormalizedRequest.ObservedThroughputKbps != nil || !rec.PolicyDecision.VideoCopied {
					t.Fatalf("effective plan %v %+v", err, rec.PolicyDecision)
				}
				row, err := h.Connections.Connection(ctx, user, device, key)
				if err != nil {
					t.Fatal(err)
				}
				if kind == "probe" && (row == nil || row.Probe == nil || rec.PolicyDecision.ProbeKbps != 12000) {
					t.Fatal("missing probe")
				}
				if kind == "sample" && (row == nil || row.PlaybackSample == nil || rec.PolicyDecision.SampleKbps != 12000) {
					t.Fatal("missing sample")
				}
				wantLimit := kind == "learned" || kind == "rebuffer" && network == "advisory"
				if (row != nil && row.LearnedLimit != nil) != wantLimit {
					t.Fatalf("unexpected learning %+v", row)
				}
				if wantLimit {
					if row.LearnedLimit.Kbps != 12000 {
						t.Fatalf("limit %+v", row.LearnedLimit)
					}
					if kind == "learned" {
						// The stored observation is dormant, not deleted.
						h.PolicyReader = &testPolicyReader{policy: playback.AdminPolicy{PolicyRule: playback.PolicyRule{Network: "automatic"}}}
						req.PlaybackAttemptID = "automatic-attempt-0001"
						resumed, err := h.StartPlaybackV2(ctx, caller, req)
						if err != nil || resumed.PlaybackPlan == nil || resumed.PlaybackPlan.EffectiveMediaFileID == source.ID || resumed.PlaybackPlan.BandwidthLimit == nil {
							t.Fatalf("return to Automatic failed to enforce the saved restriction: %v %+v", err, resumed.PlaybackPlan)
						}
						defer h.tm.CloseTranscodeSession(resumed.SessionID, "")
						h.PolicyReader = &testPolicyReader{policy: playback.AdminPolicy{PolicyRule: playback.PolicyRule{Network: network}}}
					}
					req.PlaybackAttemptID = "clear-attempt-0001"
					req.BandwidthEstimateKbps, req.BandwidthEstimateSource, req.ObservedThroughputKbps = nil, "", nil
					req.LearnedLimit = playback.LearnedLimitClearV3
					reset, err := h.StartPlaybackV2(ctx, caller, req)
					if err != nil {
						t.Fatal(err)
					}
					defer h.tm.CloseTranscodeSession(reset.SessionID, "")
					if remaining, err := h.Connections.Get(ctx, user, device, key); err != nil || remaining != nil {
						t.Fatalf("clear %+v %v", remaining, err)
					}
				}
			})
		}
	}
}
