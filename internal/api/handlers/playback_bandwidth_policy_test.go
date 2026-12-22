package handlers

import (
	"errors"
	"testing"

	"github.com/Silo-Server/silo-server/internal/playback"
)

func policySDRFixture(t *testing.T, mode string) (*PlaybackHandler, playback.StartRequestV3, *testPolicyReader) {
	t.Helper()
	file := v3HandlerFixtureFile(t)
	file.Bitrate, file.VideoTracks[0].Bitrate = 9800, 9800
	h := newKeyedPlaybackHandler(playback.NewSessionManager(0, 0), testPlaybackFileResolver{file: file})
	h.InstallationID = serviceInstallation
	h.PlaybackConfig = playbackTestConfig(writePlaybackTestFFmpeg(t), t.TempDir())
	h.SettingsRepo = &mutablePlaybackSettingsV3{values: map[string]string{"transcode_enabled": "true"}}
	presetLocalRegistryV3(h, playback.NewTransformationRegistryV3([]playback.TransformationSpecV3{
		{Name: playback.TransformationAudioToAACV3, RecipeVersion: playback.TransformationAudioToAACRecipeVersionV3, Available: true},
		{Name: playback.TransformationVideoToH264V3, RecipeVersion: "2", Available: true},
	}))
	h.ItemAccess = allowAllPlaybackItemAccess{}
	reader := &testPolicyReader{policy: playback.AdminPolicy{PolicyRule: playback.PolicyRule{Network: mode}}}
	h.PolicyReader = reader
	req := v3HandlerStartRequest()
	req.QualityPreference = "auto"
	req.Capabilities.Containers = []string{"mp4", "hls"}
	req.BandwidthEstimateKbps = new(100)
	req.ClientPlaybackContext.Deliveries[playback.DeliveryClassHLSV3] = playback.DeliveryCapabilityV3{Enabled: true, SupportedOnDevice: true}
	return h, req, reader
}

func TestPlaybackPolicyRokuEstimate(t *testing.T) {
	for _, mode := range []string{"automatic", "advisory", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			h, req, reader := policySDRFixture(t, mode)
			req.ClientPlaybackContext.Device.Platform = "roku"
			resp, err := h.startPlaybackV2ForTest(t, req)
			if err != nil || resp.PlaybackPlan == nil {
				t.Fatalf("start %v %+v", err, resp.Terminal)
			}
			defer h.tm.CloseTranscodeSession(resp.SessionID, "")
			rec, err := h.PlanStoreV3.GetAttempt(t.Context(), resp.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			if got := rec.PolicyDecision.VideoCopied; got != (mode != "automatic") || rec.PolicyDecision.RawEstimateKbps != 100 || rec.PolicyDecision.Policy.Network != mode {
				t.Fatalf("decision %+v, recipe %s", rec.PolicyDecision, rec.FrozenRecipe.TargetVideoCodec)
			}
			if _, err = h.startPlaybackV2ForTest(t, req); err != nil || reader.reads != 1 {
				t.Fatalf("replay %v, reads %d", err, reader.reads)
			}
		})
	}
}

func TestPlaybackPolicyManualResolution(t *testing.T) {
	h, req, _ := policySDRFixture(t, "advisory")
	req.QualityPreference = "480p"
	req.BandwidthEstimateKbps = nil
	started, err := h.startPlaybackV2ForTest(t, req)
	if err != nil || started.PlaybackPlan == nil {
		t.Fatalf("manual resolution %v %+v", err, started.Terminal)
	}
	defer h.tm.CloseTranscodeSession(started.SessionID, "")
	rec, err := h.PlanStoreV3.GetAttempt(t.Context(), started.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.PolicyDecision.VideoCopied || rec.NormalizedRequest.QualityPreference != "480p" || rec.FrozenRecipe.TargetResolution != "480p" {
		t.Fatalf("manual resolution %+v target %q", rec.PolicyDecision, rec.FrozenRecipe.TargetResolution)
	}
}

func TestPlaybackPolicyPinnedReplan(t *testing.T) {
	for _, failure := range []bool{false, true} {
		h, source, _, req := cellularMultiVersionFixtureV3(t)
		if playback.HasHEVCPolicy {
			req.Capabilities.VideoDecode[0].MaxBitrateKbps = 40000
		}
		reader := &testPolicyReader{policy: playback.AdminPolicy{Revision: 9, Registered: true, PolicyRule: playback.PolicyRule{Network: "advisory", HEVC: "override", DecoderKbps: 80000}}}
		h.PolicyReader = reader
		resp, err := h.startPlaybackV2ForTest(t, req)
		if err != nil || resp.PlaybackPlan == nil || resp.PlaybackPlan.Delivery != playback.DeliveryOriginalHTTPV3 {
			t.Fatalf("start %v %+v", err, resp.Terminal)
		}
		t.Cleanup(func() { h.tm.CloseTranscodeSession(resp.SessionID, "") })
		reader.policy = playback.AdminPolicy{}
		plan := resp.PlaybackPlan
		if playback.HasHEVCPolicy {
			req.Capabilities.VideoDecode[0].MaxBitrateKbps = 30000
		}
		r := playback.ReplanRequestV3{ProtocolVersion: 3, Operation: playback.ReplanOperationQualityChangeV3, PlaybackAttemptID: req.PlaybackAttemptID, ReplanRequestID: "quality-request-0001", FailedPlanID: plan.PlanID, PlanAttemptID: "quality-attempt-0001", PlanAttemptKey: plan.PlanAttemptKey, AttemptCount: 1, PositionSeconds: 30, QualityPreference: "auto", SelectedTracks: plan.SelectedTracks, Capabilities: req.Capabilities, ClientPlaybackContext: req.ClientPlaybackContext, ClientFeatures: req.ClientFeatures, BandwidthEstimateKbps: new(12000)}
		send := func() (playback.DecisionResponseV3, error) {
			return h.ReplanPlaybackV2(newAuthorizedPlaybackContext(), PlaybackCaller{UserID: 1, ProfileID: "profile-1", InstallationID: serviceInstallation}, resp.SessionID, PlaybackReplanCommand{Request: r})
		}
		if failure {
			r.Operation = playback.ReplanOperationFailureRecoveryV3
			r.AttemptedPlanKeys = []string{plan.PlanAttemptKey}
			r.Failure.Classification = "decoder_failure"
			next, err := send()
			if err != nil || next.Terminal == nil && (next.PlaybackPlan == nil || next.PlaybackPlan.PlanAttemptKey == plan.PlanAttemptKey) {
				t.Fatalf("failed route repeated %+v %v", next, err)
			}
			continue
		}
		for range 2 {
			_, err = send()
			var op *PlaybackOperationError
			if !errors.As(err, &op) || op.Status != 400 {
				t.Fatalf("estimate-only replan %v", err)
			}
		}
		pinned, err := h.PlanStoreV3.GetAttempt(t.Context(), resp.SessionID)
		if err != nil || pinned.CurrentPlanID != plan.PlanID || pinned.EffectiveMediaFileID != source.ID {
			t.Fatalf("ignored estimate replaced plan %v", err)
		}
		r.ReplanRequestID = "manual-quality-0002"
		r.BandwidthCapKbps = new(3000)
		next, err := send()
		if err != nil || next.PlaybackPlan == nil {
			t.Fatalf("manual replan %v %+v", err, next.Terminal)
		}
		updated, err := h.PlanStoreV3.GetAttempt(t.Context(), resp.SessionID)
		if err != nil || updated.PolicyDecision.Policy.Revision != 9 || updated.PolicyDecision.VideoCopied || updated.PolicyDecision.EffectiveEstimateKbps != 0 || updated.PolicyDecision.ViewerCapKbps != 3000 || reader.reads != 1 {
			t.Fatalf("manual %+v %v", updated.PolicyDecision, err)
		}
	}
}

func TestPlaybackPolicyProbeRecommendation(t *testing.T) {
	for _, mode := range []string{"automatic", "advisory", "disabled"} {
		h, _, _ := policySDRFixture(t, mode)
		view, err := h.PlaybackCapabilities(newAuthorizedPlaybackContext(), 1, "profile-1")
		if err != nil || view.BandwidthProbeAutomatic != (mode != "disabled") {
			t.Fatalf("%s recommendation=%v err=%v", mode, view.BandwidthProbeAutomatic, err)
		}
	}
}
