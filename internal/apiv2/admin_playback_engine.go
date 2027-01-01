package apiv2

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/Silo-Server/silo-server/internal/api/handlers"
	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
	"github.com/Silo-Server/silo-server/internal/settingscontract"
)

type engineService interface {
	PlaybackEngine(context.Context, int, *engine.Edit) (engine.Config, error)
	PlaybackCoverage(context.Context, int) (handlers.EngineCoverage, error)
	PlaybackEngineResult(context.Context, string) (playback.PolicyDecision, error)
}
type EngineOutput struct{ Body EngineState }
type EngineState struct {
	Config    engine.Config     `json:"config"`
	Templates []engine.Template `json:"templates"`
}
type EngineWrite struct {
	RawBody []byte
	Body    engine.Edit
}
type CoverageInput struct {
	Offset int `query:"offset" minimum:"0" maximum:"1000000"`
}
type CoverageOutput struct{ Body handlers.EngineCoverage }
type EngineResultInput struct {
	Attempt string `query:"attempt" required:"true" minLength:"1" maxLength:"256"`
}

func registerPlaybackEngine(reg *Registry) {
	op := func(method, path, id, summary string) Operation {
		return Operation{Operation: humaOp(method, Prefix+"/admin/playback-policy/engine"+path, id, "admin", summary), Class: ClassActingAdmin, ServiceBacked: true}
	}
	read := func(ctx context.Context, e *engine.Edit) (*EngineOutput, error) {
		svc, ok := reg.deps.Playback.(engineService)
		if !ok {
			return nil, unavailable("playback engine")
		}
		config, err := svc.PlaybackEngine(ctx, claimsFrom(ctx).UserID, e)
		switch {
		case errors.Is(err, playback.ErrPolicyConflict):
			return nil, NewProblem(TypeConflict, "Playback policy changed. Reload before editing.")
		case errors.Is(err, engine.ErrInvalid):
			return nil, validationProblem("body", "invalid", "Check settings, constraints, receiver and link order.")
		case err != nil:
			return nil, serviceProblem(err)
		}
		return &EngineOutput{Body: EngineState{config, engine.Templates()}}, nil
	}
	Register(reg, op(http.MethodGet, "", "getPlaybackEngine", "Read the engine switch, templates, policy objects and ordered scopes."), func(ctx context.Context, _ *struct{}) (*EngineOutput, error) { return read(ctx, nil) })
	put := op(http.MethodPut, "", "editPlaybackEngine", "Commit one edit at the current generation. Reload after a successful toggle.")
	put.RetrySafety = RetrySafetyNonRetryable
	put.DemoRestricted = true
	Register(reg, put, func(ctx context.Context, in *EngineWrite) (*EngineOutput, error) {
		if err := settingscontract.RejectDuplicateKeys(in.RawBody); err != nil {
			return nil, validationProblem("body", "invalid", "Use unique fields.")
		}
		if b := in.Body.Branch; b != nil && b.Scope.Device != "" && (len(b.Links) > 0 || b.Blocked) {
			if reg.deps.AdminDevices == nil {
				return nil, unavailable("administrator devices")
			}
			id := strconv.Itoa(b.Scope.Account)
			if _, p := reg.adminTargetAccount(ctx, ID(id), true); p != nil {
				return nil, p
			}
			v, err := reg.deps.AdminDevices.ReadAdminDevice(ctx, id, b.Scope.Device)
			if err != nil {
				return nil, serviceProblem(err)
			}
			if v == nil || v.UserID != b.Scope.Account || v.DeviceID != b.Scope.Device {
				return nil, NewProblem(TypeNotFound, "Device not registered.")
			}
		}
		return read(ctx, &in.Body)
	})
	Register(reg, op(http.MethodGet, "/coverage", "getPlaybackCoverage", "Compare up to 50 existing receiver policies with current decisions."), func(ctx context.Context, in *CoverageInput) (*CoverageOutput, error) {
		svc, ok := reg.deps.Playback.(engineService)
		if !ok {
			return nil, unavailable("playback engine")
		}
		page, err := svc.PlaybackCoverage(ctx, in.Offset)
		if err != nil {
			return nil, serviceProblem(err)
		}
		return &CoverageOutput{page}, nil
	})
	Register(reg, op(http.MethodGet, "/result", "getPlaybackEngineResult", "Read a captured decision by playback attempt or session ID."), func(ctx context.Context, in *EngineResultInput) (*PlaybackPolicyDecisionOutput, error) {
		svc, ok := reg.deps.Playback.(engineService)
		if !ok {
			return nil, unavailable("playback engine")
		}
		d, err := svc.PlaybackEngineResult(ctx, in.Attempt)
		if errors.Is(err, playback.ErrSessionNotFound) {
			return nil, NewProblem(TypeNotFound, "Playback attempt not found.")
		}
		if err != nil {
			return nil, serviceProblem(err)
		}
		return &PlaybackPolicyDecisionOutput{Body: d}, nil
	})
}
