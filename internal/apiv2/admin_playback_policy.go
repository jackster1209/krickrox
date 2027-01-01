package apiv2

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/settingscontract"
)

type adminPlaybackPolicyService interface {
	AdminPlaybackPolicy(context.Context, int, string, int, *playback.PolicyLayer) (playback.PolicyView, error)
	AdminPlaybackDecision(context.Context, string) (playback.PolicyDecision, error)
}

type PlaybackPolicyTarget struct {
	UserID ID     `query:"user_id" doc:"Omit for global defaults."`
	Device string `query:"device_id" maxLength:"128" doc:"Registered device on the target account."`
}
type PlaybackPolicyWrite struct {
	PlaybackPolicyTarget
	RawBody []byte
	Body    playback.PolicyLayer
}
type PlaybackPolicyOutput struct{ Body playback.PolicyView }
type PlaybackDecisionTarget struct {
	Session string `path:"session_id" format:"uuid"`
}
type PlaybackPolicyDecisionOutput struct{ Body playback.PolicyDecision }

func registerAdminPlaybackPolicy(reg *Registry) {
	registerPlaybackEngine(reg)
	op := func(method, path, id, summary string) Operation {
		return Operation{Operation: humaOp(method, Prefix+"/admin/playback-policy"+path, id, "admin", summary), Class: ClassActingAdmin, ServiceBacked: true}
	}
	Register(reg, op(http.MethodGet, "", "getAdminPlaybackPolicy", "Read playback policy for a global, account or device scope."), func(ctx context.Context, in *PlaybackPolicyTarget) (*PlaybackPolicyOutput, error) {
		return reg.playbackPolicy(ctx, *in, nil)
	})
	put := op(http.MethodPut, "", "updateAdminPlaybackPolicy", "Replace one scope at its current revision. Empty modes inherit. Zero disables the separate device level exception.")
	put.RetrySafety = RetrySafetyNonRetryable
	Register(reg, put, func(ctx context.Context, in *PlaybackPolicyWrite) (*PlaybackPolicyOutput, error) {
		if err := settingscontract.RejectDuplicateKeys(in.RawBody); err != nil {
			return nil, validationProblem("body", "invalid", "Use unique playback policy fields.")
		}
		return reg.playbackPolicy(ctx, in.PlaybackPolicyTarget, &in.Body)
	})
	Register(reg, op(http.MethodGet, "/sessions/{session_id}", "getAdminPlaybackDecision", "Read the latest pinned playback policy and video recipe decision. Zero measurements indicate absent evidence."), func(ctx context.Context, in *PlaybackDecisionTarget) (*PlaybackPolicyDecisionOutput, error) {
		svc, ok := reg.deps.Playback.(adminPlaybackPolicyService)
		if !ok {
			return nil, unavailable("playback policy")
		}
		d, err := svc.AdminPlaybackDecision(ctx, in.Session)
		if errors.Is(err, playback.ErrSessionNotFound) {
			return nil, NewProblem(TypeNotFound, "Playback decision not found.")
		}
		if err != nil {
			return nil, serviceProblem(err)
		}
		return &PlaybackPolicyDecisionOutput{Body: d}, nil
	})
}

func (reg *Registry) playbackPolicy(ctx context.Context, in PlaybackPolicyTarget, edit *playback.PolicyLayer) (*PlaybackPolicyOutput, error) {
	svc, ok := reg.deps.Playback.(adminPlaybackPolicyService)
	if !ok {
		return nil, unavailable("playback policy")
	}
	if edit != nil && (edit.Rule.Visible() != edit.Rule || (!playback.HasHEVCPolicy && !playback.HasBandwidthPolicy)) {
		return nil, validationProblem("body.rule", "invalid", "Playback module unavailable.")
	}
	user := 0
	if in.UserID != "" {
		target, p := reg.adminTargetAccount(ctx, in.UserID, edit != nil)
		if p != nil {
			return nil, p
		}
		user = target.User.ID
	} else if in.Device != "" {
		return nil, validationProblem("query.user_id", "invalid", "A device requires an account.")
	}
	if in.Device != "" && edit != nil && edit.Rule != (playback.PolicyRule{}) {
		if reg.deps.AdminDevices == nil {
			return nil, unavailable("administrator devices")
		}
		view, err := reg.deps.AdminDevices.ReadAdminDevice(ctx, string(in.UserID), in.Device)
		if err != nil {
			return nil, serviceProblem(err)
		}
		if view == nil || view.UserID != user || view.DeviceID != in.Device {
			return nil, NewProblem(TypeNotFound, "Device not registered.")
		}
	}
	view, err := svc.AdminPlaybackPolicy(ctx, user, in.Device, claimsFrom(ctx).UserID, edit)
	if errors.Is(err, playback.ErrPolicyConflict) {
		return nil, NewProblem(TypeConflict, "Playback policy changed. Reload before editing.")
	}
	if errors.Is(err, playback.ErrPolicyInvalid) {
		return nil, validationProblem("body.rule", "invalid", "Check the policy mode, registered device and bitrate bounds.")
	}
	if err != nil {
		return nil, serviceProblem(err)
	}
	return &PlaybackPolicyOutput{Body: view}, nil
}

// Project Never only on effective viewer reads. Leave authored values, edit
// APIs, administrator inspection and the settings revision untouched.
func (reg *Registry) playbackSetting(ctx context.Context, device string) func([]EffectiveSettingValue) *Problem {
	svc, ok := reg.deps.Playback.(interface {
		ViewerPlaybackPolicy(context.Context, string) (playback.AdminPolicy, error)
	})
	read := sync.OnceValues(func() (playback.AdminPolicy, error) {
		return svc.ViewerPlaybackPolicy(ctx, device)
	})
	return func(items []EffectiveSettingValue) *Problem {
		if !ok {
			return nil
		}
		for i := range items {
			v := &items[i]
			if v.Key != "playback.buffering_quality_mode" {
				continue
			}
			p, err := read()
			if err != nil {
				return serviceProblem(err)
			}
			if p.IgnoresEstimates() && string(v.Value) != `"never"` {
				if len(v.StoredValue) == 0 {
					v.StoredValue = v.Value
				}
				v.RequestedValue = v.Value
				v.Value = JSONValue(`"never"`)
				v.Constrained = true
				v.ConstraintKind = "allowlist"
				v.PermittedValues = []JSONValue{v.Value}
			}
		}
		return nil
	}
}
