package requests

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Silo-Server/silo-server/internal/database/pglock"
	"github.com/Silo-Server/silo-server/internal/metadata/tmdb"
)

func TestUpcomingPartitionDB(t *testing.T) {
	pool, prefix, account, _, _ := newRequestRowsDB(t)
	ctx := t.Context()
	repo := NewRepository(pool, nil)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO media_requests(id,media_type,tmdb_id,title,status,requested_by_user_id,source)
 SELECT $1::text||i,'movie',1800000000+i,$1::text||i,'queued',$2,CASE WHEN i%2=0 THEN 'watchlist' ELSE 'direct' END
 FROM generate_series(1,125) i`, prefix, account)
	exec(`INSERT INTO krickrox_request_release(request_id,region,tmdb_id,media_type,scope,presence,kind,eligible_on,checked_at,next_check_at,fresh_until)
 SELECT id,'US',tmdb_id,media_type,seasons,'[]',CASE WHEN tmdb_id<=1800000050 THEN 'digital' ELSE 'home_tbd' END,
 CASE WHEN tmdb_id<=1800000050 THEN date '9999-01-01'+(tmdb_id%2) END,now(),now(),now()+interval '1 day'
 FROM media_requests WHERE requested_by_user_id=$1 AND tmdb_id<1800000125`, account)
	exec(`INSERT INTO media_request_targets(request_id,quality,status,download_phase)
 VALUES ($1,'1080p','queued','paused'),($1,'2160p','queued',NULL),($2,'1080p','failed','stalled'),($3,'1080p','downloading',NULL),($4,'1080p','queued','import_blocked')`, prefix+"1", prefix+"2", prefix+"3", prefix+"4")
	exec(`UPDATE krickrox_request_release SET fresh_until=now() WHERE request_id=$1`, prefix+"5")
	exec(`UPDATE krickrox_request_release SET eligible_on=$2::text::date WHERE request_id=$1`, prefix+"6", releaseDay(time.Now(), time.Local))
	exec(`UPDATE media_requests SET status='downloading' WHERE id=$1`, prefix+"7")
	counts, err := repo.CountAdminViews(ctx)
	if err != nil || calendarDate(counts.AsOfDay) == "" || counts.Actionable+counts.Upcoming != counts.InProgress {
		t.Fatalf("global partition %+v %v", counts, err)
	}
	seen := map[string]AdminView{}
	var prev string
	for _, view := range []AdminView{AdminViewUpcoming, AdminViewActionable} {
		filter := ListFilter{View: view, Query: prefix, MediaType: MediaTypeMovie, RequestedByUserID: account, Limit: 11}
		for {
			rows, err := repo.ListAdmin(ctx, filter)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				if seen[row.ID] != "" || row.QueueRelease == nil || row.QueueRelease.Waiting != (view == AdminViewUpcoming) {
					t.Fatalf("bad partition for %s", row.ID)
				}
				seen[row.ID] = view
				if view == AdminViewUpcoming {
					date := row.QueueRelease.EligibleOn
					if date == "" {
						date = "undated"
					}
					if date < prev {
						t.Fatal("release order", date, prev)
					}
					prev = date
				}
			}
			if len(rows) < filter.Limit {
				break
			}
			last := rows[len(rows)-1]
			key := &RequestPageKey{CreatedAt: last.CreatedAt, ID: last.ID}
			if view == AdminViewUpcoming {
				key.EligibleOn = last.QueueRelease.EligibleOn
				key.Undated = key.EligibleOn == ""
			}
			filter.Before = key
		}
	}
	for i := 1; i <= 125; i++ {
		want := AdminViewUpcoming
		if i == 1 || (i >= 3 && i <= 7) || i == 125 {
			want = AdminViewActionable
		}
		if got := seen[fmt.Sprint(prefix, i)]; got != want {
			t.Fatalf("row %d: %q want %q", i, got, want)
		}
	}
	rows, err := repo.ListAdmin(ctx, ListFilter{View: AdminViewInProgress, Query: "1800000002", RequestedByUserID: account})
	if err != nil || len(rows) != 1 || rows[0].QueueRelease != nil {
		t.Fatal("legacy list", err, len(rows))
	}
}

type releaseFixture struct {
	TMDBClient
	calls int
	date  string
}

func (f *releaseFixture) GetMediaDetail(context.Context, string, int) (*tmdb.MediaDetail, error) {
	f.calls++
	if f.date == "" {
		return nil, errors.New("unavailable")
	}
	return &tmdb.MediaDetail{Releases: []tmdb.Release{{Country: "US", Type: 4, Date: f.date}}}, nil
}

func TestUpcomingRefreshDB(t *testing.T) {
	pool, prefix, account, _, _ := newRequestRowsDB(t)
	ctx := t.Context()
	repo := NewRepository(pool, nil)
	fixture := &releaseFixture{date: "2099-01-02"}
	s := NewService(repo, fixture, nil)
	var stamp time.Time
	if err := pool.QueryRow(ctx, `INSERT INTO media_requests(id,media_type,tmdb_id,title,status,requested_by_user_id)
 VALUES ($1,'movie',1799999999,$1,'pending',$2) RETURNING updated_at`, prefix, account).Scan(&stamp); err != nil {
		t.Fatal(err)
	}
	viewer := Viewer{IsAdmin: true, UserID: account}
	check := func(view AdminView, want int) {
		t.Helper()
		calls := fixture.calls
		rows, err := s.ListAdmin(ctx, viewer, ListFilter{View: view, RequestedByUserID: account})
		if err != nil || len(rows) != want {
			t.Fatalf("%s: %d %v", view, len(rows), err)
		}
		if _, err := s.CountAdminViews(ctx, viewer); err != nil || fixture.calls != calls {
			t.Fatal("provider read on queue GET", err)
		}
	}
	check(AdminViewNeedsApproval, 1)
	exec := func(sql string) {
		if _, err := pool.Exec(ctx, sql, prefix); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE media_requests SET status='approved' WHERE id=$1")
	// A second node must not start a provider lookup while the lease is held.
	lock, held, err := pglock.TryAcquire(ctx, pool, requestReleaseLock)
	if err != nil || !held {
		t.Fatal("release lease", err)
	}
	s.RefreshRequestReleases(ctx)
	if err := lock.Release(ctx); err != nil || fixture.calls != 0 {
		t.Fatal("second worker", err)
	}
	jobs, err := repo.releaseJobs(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var job releaseJob
	for _, j := range jobs {
		if j.ID == prefix {
			job = j
		}
	}
	if job.ID == "" {
		t.Fatal("not due")
	}
	now := time.Now()
	for _, date := range []string{"2099-01-02", "2099-04-01", "2099-01-01", ""} {
		fixture.date = date
		e, progress, err := s.releaseLookup(ctx, job, now)
		if err := repo.saveRelease(ctx, job, e, progress, now, err != nil); err != nil {
			t.Fatal(err)
		}
		check(AdminViewUpcoming, 1)
		var stored string
		if err := pool.QueryRow(ctx, "SELECT eligible_on::text FROM krickrox_request_release WHERE request_id=$1", prefix).Scan(&stored); err != nil || date != "" && stored != date {
			t.Fatal(stored, err)
		}
		now = now.Add(time.Minute)
	}
	// Reconciliation on a second node notices a partial import while
	// the first node is still waiting on a slow metadata response.
	started := time.Now().Add(-time.Second)
	exec("UPDATE krickrox_request_release SET checked_at=now()-interval '1 hour' WHERE request_id=$1")
	repo.invalidateSeasonEvidence(ctx, map[string][]SeasonProgress{prefix: {{Season: 2, SeasonCounts: SeasonCounts{Have: 1}}}})
	e := releaseEvidence{Kind: "digital", Date: "2099-01-01"}
	if err := repo.saveRelease(ctx, job, e, []SeasonProgress{}, started, false); err != nil {
		t.Fatal(err)
	}
	check(AdminViewActionable, 1)
	if err := repo.saveRelease(ctx, job, e, []SeasonProgress{}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	check(AdminViewUpcoming, 1)
	exec("UPDATE media_requests SET outcome='failed' WHERE id=$1")
	check(AdminViewFailed, 1)
	exec("UPDATE media_requests SET outcome='active',status='queued' WHERE id=$1")
	check(AdminViewUpcoming, 1)
	exec("UPDATE media_requests SET outcome='cancelled' WHERE id=$1")
	check(AdminViewDone, 1)
	exec("UPDATE media_requests SET outcome='active',status='completed' WHERE id=$1")
	check(AdminViewDone, 1)
	var clean bool
	if err := pool.QueryRow(ctx, `SELECT updated_at=$2 AND NOT EXISTS(SELECT 1 FROM media_request_events WHERE request_id=$1)
 FROM media_requests WHERE id=$1`, prefix, stamp).Scan(&clean); err != nil || !clean {
		t.Fatal("lifecycle changed", err)
	}
}
