package apiv2

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Silo-Server/silo-server/internal/playback"
)

type policyFixture struct {
	fakePlaybackService
	layer playback.PolicyLayer
}

func (f *policyFixture) AdminPlaybackPolicy(_ context.Context, user int, device string, actor int, edit *playback.PolicyLayer) (playback.PolicyView, error) {
	if edit != nil {
		if !edit.Rule.Valid(device != "") {
			return playback.PolicyView{}, playback.ErrPolicyInvalid
		}
		if edit.Revision != f.layer.Revision {
			return playback.PolicyView{}, playback.ErrPolicyConflict
		}
		f.layer = *edit
		f.layer.Revision++
	}
	return playback.ResolvePolicy([3]playback.PolicyLayer{f.layer}, 0, false)
}
func (f *policyFixture) AdminPlaybackDecision(context.Context, string) (playback.PolicyDecision, error) {
	return playback.PolicyDecision{Policy: playback.AdminPolicy{PolicyRule: f.layer.Rule}, VideoCopied: true}, nil
}
func TestAdminPlaybackPolicy(t *testing.T) {
	deps, _, _, _ := adminHouseholdDeps()
	svc := &policyFixture{}
	deps.Playback = svc
	h := NewHandler(deps)
	path := Prefix + "/admin/playback-policy"
	body := `{"revision":0,"rule":{"network":"advisory","hevc":"","decoder_kbps":0,"level_kbps":0}}`
	requireProblem(t, do(t, h, http.MethodPut, path, body, bearer(memberToken)), TypePermissionDenied)
	requireProblem(t, do(t, h, http.MethodGet, path+"/sessions/"+playbackTestInstallation, "", bearer(memberToken)), TypePermissionDenied)
	if svc.layer.Revision != 0 {
		t.Fatal("unauthorized write")
	}
	for _, bad := range []string{strings.Replace(body, `"network"`, `"network":"automatic","network"`, 1), strings.Replace(body, "0,", "1.2,", 1), strings.Replace(body, "advisory", "force", 1), strings.Replace(body, `"level_kbps":0`, `"level_kbps":100`, 1)} {
		if res := do(t, h, http.MethodPut, path, bad, bearer(adminToken)); res.Code != 422 && res.Code != 400 {
			t.Fatalf("bad rule %d %s", res.Code, res.Body.String())
		}
	}
	if !playback.HasBandwidthPolicy {
		res := do(t, h, http.MethodPut, path, body, bearer(adminToken))
		if res.Code != 422 && res.Code != 400 {
			t.Fatalf("unsupported edit: %d", res.Code)
		}
		return
	}
	if res := do(t, h, http.MethodPut, path, body, bearer(adminToken)); res.Code != 200 {
		t.Fatalf("save %d %s", res.Code, res.Body.String())
	}
	requireProblem(t, do(t, h, http.MethodPut, path, body, bearer(adminToken)), TypeConflict)
	if res := do(t, h, http.MethodGet, path, "", bearer(adminToken)); res.Code != 200 || !strings.Contains(res.Body.String(), `"network":"advisory"`) {
		t.Fatalf("read %d %s", res.Code, res.Body.String())
	}
}

func (f *policyFixture) ViewerPlaybackPolicy(context.Context, string) (playback.AdminPolicy, error) {
	return playback.AdminPolicy{PolicyRule: f.layer.Rule}, nil
}

func TestPlaybackPolicySetting(t *testing.T) {
	svc := &policyFixture{}
	deps, _, _, _ := adminHouseholdDeps()
	deps.Playback = svc
	reg := Registry{deps: deps}
	for _, mode := range []string{"automatic", "advisory", "disabled"} {
		svc.layer.Rule.Network = mode
		items := []EffectiveSettingValue{{Key: "playback.buffering_quality_mode", Value: JSONValue(`"auto"`)}}
		if p := reg.playbackSetting(t.Context(), "")(items); p != nil {
			t.Fatal(p)
		}
		got := items[0]
		if mode == "automatic" {
			if got.Constrained || string(got.Value) != `"auto"` {
				t.Fatal(got)
			}
		} else if !got.Constrained || string(got.Value) != `"never"` || string(got.StoredValue) != `"auto"` {
			t.Fatal(got)
		}
	}
}

// Even when automatic probes are disabled, all four reads in a viewer's
// manual test must keep the same group and their individual byte bounds.
func TestPlaybackPolicyManualProbeGroup(t *testing.T) {
	for _, mode := range []string{"automatic", "advisory", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			deps := parityDeps(false)
			deps.Playback = &policyFixture{layer: playback.PolicyLayer{Rule: playback.PolicyRule{Network: mode}}}
			handler := NewHandler(deps)
			const group = "69f30349-92c7-4d52-ae5d-b117f38cd603"
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() {
					headers := bearer(memberToken)
					headers["Silo-Probe-Group"] = group
					got := do(t, handler, http.MethodGet, Prefix+"/playback/bandwidth-probe?size=100", "", headers)
					if got.Code != http.StatusOK || got.Body.Len() != 100 || got.Header().Get("Silo-Probe-Group") != group {
						t.Errorf("group response: %d, %d bytes", got.Code, got.Body.Len())
					}
				})
			}
			wg.Wait()
		})
	}
}
