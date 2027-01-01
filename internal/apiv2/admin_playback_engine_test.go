package apiv2

import (
	"context"
	"net/http"
	"testing"

	"github.com/Silo-Server/silo-server/internal/api/handlers"
	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

type engineFixture struct {
	fakePlaybackService
	state engine.Config
}

func (f *engineFixture) PlaybackEngine(_ context.Context, actor int, edit *engine.Edit) (engine.Config, error) {
	if actor <= 0 {
		return engine.Config{}, engine.ErrInvalid
	}
	c := f.state
	if edit != nil {
		if c.Generation != edit.Generation {
			return c, playback.ErrPolicyConflict
		}
		if err := c.Apply(*edit); err != nil {
			return c, err
		}
		c.Generation++
		f.state = c
	}
	return c, nil
}
func (*engineFixture) PlaybackCoverage(context.Context, int) (handlers.EngineCoverage, error) {
	return handlers.EngineCoverage{Rows: []handlers.EngineCoverageRow{}}, nil
}
func (*engineFixture) PlaybackEngineResult(context.Context, string) (playback.PolicyDecision, error) {
	return playback.PolicyDecision{}, nil
}

func TestEngineAdmin(t *testing.T) {
	deps, _, _, _ := adminHouseholdDeps()
	f := &engineFixture{}
	deps.Playback = f
	h := NewHandler(deps)
	path := Prefix + "/admin/playback-policy/engine"
	for _, suffix := range []string{"", "/coverage", "/result?attempt=example"} {
		requireProblem(t, do(t, h, http.MethodGet, path+suffix, "", bearer(memberToken)), TypePermissionDenied)
		if res := do(t, h, http.MethodGet, path+suffix, "", bearer(adminToken)); res.Code != 200 {
			t.Fatalf("%s %d %s", suffix, res.Code, res.Body.String())
		}
	}
	save := `{"generation":0,"action":"object","object":{"name":"Phone","enabled":false,"settings":[{"key":"dimensions","mode":"720p"}]}}`
	requireProblem(t, do(t, h, http.MethodPut, path, save, bearer(memberToken)), TypePermissionDenied)
	for _, bad := range []string{
		`{"generation":0,"action":"toggle","enabled":true,"enabled":false}`,
		`{"generation":0,"action":"object","object":{"name":"Invalid","enabled":false,"settings":[{"key":"decoder","mode":"reported","kbps":80000}]}}`,
		`{"generation":0,"action":"object","object":{"name":"Invalid","enabled":false,"settings":[{"key":"custom","mode":"enabled"}]}}`,
	} {
		if res := do(t, h, http.MethodPut, path, bad, bearer(adminToken)); res.Code != 422 && res.Code != 400 {
			t.Fatal(res.Code, res.Body.String())
		}
	}
	if f.state.Generation != 0 {
		t.Fatal("write committed")
	}
	if res := do(t, h, http.MethodPut, path, save, bearer(adminToken)); res.Code != 200 {
		t.Fatal(res.Code, res.Body.String())
	}
	if f.state.Enabled || f.state.Generation != 1 || len(f.state.Objects) != 1 {
		t.Fatal(f.state)
	}
	requireProblem(t, do(t, h, http.MethodPut, path, save, bearer(adminToken)), TypeConflict)
}
