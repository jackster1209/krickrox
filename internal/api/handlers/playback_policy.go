package handlers

import (
	"context"
	"net/http"
	"strings"

	apimw "github.com/Silo-Server/silo-server/internal/api/middleware"
	"github.com/Silo-Server/silo-server/internal/models"
	"github.com/Silo-Server/silo-server/internal/playback"
)

// PolicyReader takes the authenticated account, presented device and login
// session. A missing reader is used by standalone handlers without a DB.
type PolicyReader interface {
	PlaybackPolicy(context.Context, int, string, string) (playback.AdminPolicy, error)
}

func (h *PlaybackHandler) ViewerPlaybackPolicy(ctx context.Context, device string) (playback.AdminPolicy, error) {
	p, err := h.legacyPlaybackPolicy(ctx, device)
	if err != nil {
		return p, err
	}
	return h.overlayPolicy(ctx, p, device, "", "", true)
}
func (h *PlaybackHandler) legacyPlaybackPolicy(ctx context.Context, device string) (playback.AdminPolicy, error) {
	if h.PolicyReader == nil {
		return playback.AdminPolicy{}, nil
	}
	user := apimw.GetUserID(ctx)
	p, err := h.PolicyReader.PlaybackPolicy(ctx, user, device, apimw.LoginSessionID(ctx))
	// Check the account's device registry as well before using a scoped
	// exception. A forgotten device may still have a live login session.
	if err != nil || !p.Registered || device == "" || h.StoreProvider == nil ||
		(p.NetworkScope != "device" && p.DecoderScope != "device" && p.HEVC == "reported" && p.LevelKbps == 0) {
		return p, err
	}
	store, err := h.StoreProvider.ForUser(ctx, user)
	if err != nil {
		return playback.AdminPolicy{}, err
	}
	entries, err := listRegisteredDevices(ctx, store)
	if err != nil {
		return playback.AdminPolicy{}, err
	}
	for _, entry := range entries {
		if entry.DeviceID == device {
			return p, nil
		}
	}
	return h.PolicyReader.PlaybackPolicy(ctx, user, device, "")
}

type policyKey struct{}

func policyDecision(ctx context.Context) *playback.PolicyDecision {
	d, _ := ctx.Value(policyKey{}).(*playback.PolicyDecision)
	if d == nil {
		return &playback.PolicyDecision{}
	}
	return d
}

func (h *PlaybackHandler) startPolicy(r *http.Request, req playback.StartRequestV3, video bool) (*http.Request, error) {
	retry := keyRetryFromContext(r.Context())
	if retry == nil {
		retry = &keyRetryV3{}
	}
	if retry.policy == nil {
		device, _ := r.Context().Value(playbackConnectionDeviceContextKey{}).(string)
		ctx := r.Context()
		var p playback.AdminPolicy
		var err error
		if device == "" && h.PolicyReader != nil {
			// Unlike the capabilities endpoint, a start needs the playback
			// device identity. Never infer the receiver from a sender's login.
			p, err = h.PolicyReader.PlaybackPolicy(ctx, apimw.GetUserID(ctx), "", "")
		} else {
			p, err = h.legacyPlaybackPolicy(ctx, device)
		}
		if err == nil && video {
			facts := req.ClientPlaybackContext
			p, err = h.overlayPolicy(ctx, p, device, facts.FormFactor, facts.Device.Platform, false)
		}
		if err != nil {
			return r, playbackOperationError(http.StatusServiceUnavailable, "internal_error", "Playback policy unavailable")
		}
		p = p.Active()
		retry.policy = &p
	}
	d := &playback.PolicyDecision{Policy: retry.policy.WithBudget(intOrZeroHandlerV3(req.BandwidthCapKbps), serverBitrateCapV3(r.Context())), Operation: "start", RawEstimateKbps: intOrZeroHandlerV3(req.BandwidthEstimateKbps), RawSource: req.BandwidthEstimateSource, ObservedKbps: intOrZeroHandlerV3(req.ObservedThroughputKbps)}
	return r.WithContext(context.WithValue(r.Context(), policyKey{}, d)), nil
}

func policyRecord(ctx context.Context, rec *playback.AttemptRecordV3, file *models.MediaFile) {
	d := *policyDecision(ctx)
	req, plan, recipe := rec.NormalizedRequest, rec.CurrentPlan, rec.FrozenRecipe
	d.ViewerCapKbps, d.ServerCapKbps = intOrZeroHandlerV3(req.BandwidthCapKbps), rec.ServerBitrateCapKbps
	d.EffectiveEstimateKbps = intOrZeroHandlerV3(req.BandwidthEstimateKbps)
	if req.QualityPreference == playback.QualityAutoV3 && d.EffectiveEstimateKbps > 0 {
		d.AutoBudgetKbps = playback.StreamBudgetKbpsV3(d.EffectiveEstimateKbps)
	}
	d.Quality = req.QualityPreference
	d.RequestedFile, d.EffectiveFile = rec.RequestedMediaFileID, rec.EffectiveMediaFileID
	d.SourceCodec, d.SourceKbps, d.SourceLevel = plan.Source.VideoCodec, plan.Source.BitrateKbps, plan.Source.VideoLevel
	d.Decision, d.Delivery = plan.DecisionReason, string(plan.Delivery)
	d.VideoCopied = d.SourceCodec != "" && (recipe.PlayMethod == playback.PlayDirect || playback.ResolvePlannedOutputV3(plan, recipe.PlayMethod, recipe.SourceVideoCodec, recipe.TargetVideoCodec, "").ClearsVideoTarget)
	d.Adaptation = strings.Join(recipe.AdaptationReasons, ", ")
	d.PolicyCapKbps = d.Policy.PolicyCap()
	if d.PolicyCapKbps > 0 {
		d.EffectiveCapKbps = d.Policy.MediaBudget()
		switch {
		case d.ViewerCapKbps == d.EffectiveCapKbps && d.ViewerCapKbps < d.PolicyCapKbps:
			d.BudgetReason = "viewer"
		case d.ServerCapKbps == d.EffectiveCapKbps && d.ServerCapKbps < d.PolicyCapKbps:
			d.BudgetReason = "server"
		case recipe.PlayMethod == playback.PlayTranscode && file != nil && !playback.FitsMediaBudget(file.Bitrate, file.VideoTracks, file.AudioTracks, d.PolicyCapKbps):
			d.BudgetReason = "policy_encode"
		default:
			d.BudgetReason = "policy"
		}
	}
	d.DescribeDecoder(plan.Source, req)
	rec.PolicyDecision = d
}

type policyAdminStore interface {
	AdminPlaybackPolicy(context.Context, int, string, int, *playback.PolicyLayer) (playback.PolicyView, error)
}

func (h *PlaybackHandler) AdminPlaybackPolicy(ctx context.Context, user int, device string, actor int, edit *playback.PolicyLayer) (playback.PolicyView, error) {
	store, ok := h.PolicyReader.(policyAdminStore)
	if !ok {
		return playback.PolicyView{}, playbackOperationError(http.StatusServiceUnavailable, "internal_error", "Playback policy unavailable")
	}
	return store.AdminPlaybackPolicy(ctx, user, device, actor, edit)
}

func (h *PlaybackHandler) AdminPlaybackDecision(ctx context.Context, id string) (playback.PolicyDecision, error) {
	record, err := h.PlanStoreV3.GetAttempt(ctx, id)
	if err != nil {
		return playback.PolicyDecision{}, err
	}
	return record.PolicyDecision, nil
}
