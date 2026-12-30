package apiv2

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	mediarequests "github.com/Silo-Server/silo-server/internal/requests"
)

type upcomingQueue struct{ monitoredRequestQueue }

func (q upcomingQueue) ListAdmin(ctx context.Context, v mediarequests.Viewer, filter mediarequests.ListFilter) ([]*mediarequests.Request, error) {
	rows, err := q.fakeAdminRequests.ListAdmin(ctx, v, filter)
	for _, r := range rows {
		r.QueueRelease = &mediarequests.QueueRelease{Kind: "home_tbd", Waiting: true, AsOfDay: "2027-01-01"}
	}
	return rows, err
}

func TestUpcomingAdminCursor(t *testing.T) {
	f := fixtureAdminRequests()
	deps := requestDeps(fixtureRequests())
	deps.AdminRequests = upcomingQueue{monitoredRequestQueue{f}}
	h := NewHandler(deps)
	path := Prefix + "/admin/requests"
	get := func(s string) string {
		t.Helper()
		rec := do(t, h, "GET", path+s, "", actingRequestAdmin)
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	if body := get("/counts"); !strings.Contains(body, `"upcoming":0`) || !strings.Contains(body, `"actionable":0`) {
		t.Fatal(body)
	}
	if !strings.Contains(get("/capabilities"), `"upcoming_requests":true`) {
		t.Fatal("missing capability")
	}
	if strings.Contains(get("?view=in_progress"), "queue_release") {
		t.Fatal("metadata in legacy view")
	}
	body := get("?view=upcoming&limit=1")
	var result struct {
		Page struct {
			Next string `json:"next_cursor"`
		} `json:"page"`
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil || result.Page.Next == "" || !strings.Contains(body, "queue_release") {
		t.Fatal(body, err)
	}
	cursor := "&cursor=" + url.QueryEscape(result.Page.Next)
	get("?view=upcoming&limit=1" + cursor)
	if f.filter.Before == nil || !f.filter.Before.Undated {
		t.Fatal("lost undated position")
	}
	for _, filter := range []string{"?view=in_progress", "?view=actionable", "?view=upcoming&q=other", "?view=upcoming&media_type=series"} {
		requireProblem(t, do(t, h, "GET", path+filter+cursor, "", actingRequestAdmin), TypeInvalidCursor)
	}
}
