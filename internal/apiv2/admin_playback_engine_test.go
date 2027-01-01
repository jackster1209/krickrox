package apiv2

import (
	"context"
	"encoding/json"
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
	lookup := `{"field":"receiver","selected":["1:same"]}`
	requireProblem(t, do(t, h, http.MethodPost, path+"/options", lookup, bearer(memberToken)), TypePermissionDenied)
	if r := do(t, h, http.MethodPost, path+"/options", lookup, bearer(adminToken)); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	requireProblem(t, do(t, h, http.MethodPut, path, `{"generation":0,"action":"unlink_delete","id":"x"}`, bearer(memberToken)), TypePermissionDenied)
	for _, value := range []string{`"kbps":0`, `"kbps":1000001`, `"kbps":1.5`, `"kbps":"5000"`, `"kbps":5000,"kbps":100`} {
		body := `{"generation":0,"action":"object","object":{"name":"Invalid","enabled":false,"settings":[{"key":"max_playback_bitrate","mode":"limit",` + value + `}]}}`
		if res := do(t, h, http.MethodPut, path, body, bearer(adminToken)); res.Code != 422 && res.Code != 400 {
			t.Fatal(res.Code, res.Body.String())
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

func (*engineFixture) PlaybackOptions(context.Context, engine.Lookup) (engine.Options, error) {
	return engine.Options{Rows: []engine.Option{}, Selected: []engine.Option{}}, nil
}

func TestEngineAllSettingsRoundTrip(t *testing.T) {
	deps, _, _, _ := adminHouseholdDeps()
	f := &engineFixture{}
	deps.Playback = f
	h := NewHandler(deps)
	path := Prefix + "/admin/playback-policy/engine"
	const settings = `[{"key":"network","mode":"automatic"},{"key":"decoder","mode":"reported"},{"key":"level","mode":"override","kbps":80000},{"key":"vc1","mode":"enabled"},{"key":"dimensions","mode":"1080p"}]`
	const save = `{"generation":0,"action":"object","object":{"name":"Receiver","enabled":false,"settings":` + settings + `,"additional_setting":`
	for _, bad := range []string{`{"key":"network","mode":"automatic"}`, `{"key":"max_playback_bitrate","mode":"limit","kbps":99}`} {
		r := do(t, h, http.MethodPut, path, save+bad+"}}", bearer(adminToken))
		if r.Code != 422 && r.Code != 400 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	for _, m := range []string{http.MethodPut, http.MethodGet} {
		body := ""
		if m == http.MethodPut {
			body = save + `{"key":"max_playback_bitrate","mode":"limit","kbps":2501}}}`
		}
		r := do(t, h, m, path, body, bearer(adminToken))
		var state EngineState
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &state) != nil || len(state.Config.Objects) != 1 {
			t.Fatal(m, r.Code, r.Body.String())
		}
		o := state.Config.Objects[0]
		if len(o.Settings) != 5 || o.Additional == nil || o.Additional.Key != engine.Bitrate || o.Additional.Kbps != 2501 {
			t.Fatal(o)
		}
		stored := f.state.Objects[0]
		if len(stored.Settings) != 6 || stored.Additional != nil || stored.Settings[5] != *o.Additional || f.state.Generation != 1 {
			t.Fatal(stored)
		}
	}
}
