package requests

import (
	"context"
	"encoding/json"
	"errors"
	"hash/crc32"
	"log/slog"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/Silo-Server/silo-server/internal/database/pglock"
	"github.com/Silo-Server/silo-server/internal/metadata/tmdb"
)

// This lock is independent of submission, target writes and download polling.
// The task invokes us only after releasing its reconciliation locks.
const requestReleaseLock int64 = 0x4b5252454c454153

type releaseJob struct {
	Request
	Failures int
	Expired  bool
}

// Alternate missing rows with overdue checks. Limit the result before making
// provider calls, and release the query connection before starting either worker.
func (r *Repository) releaseJobs(ctx context.Context, now time.Time) ([]releaseJob, error) {
	rows, err := r.pool.Query(ctx, `
 SELECT m.id,m.media_type,m.tmdb_id,m.seasons,m.imdb_id,m.tvdb_id,
        COALESCE(p.failures,0),COALESCE(p.fresh_until <= $1,false)
 FROM media_requests m
 LEFT JOIN krickrox_request_release p ON m.id=p.request_id
 WHERE m.outcome='active' AND m.status IN ('approved','queued')
   AND (p.request_id IS NULL OR p.next_check_at <= $1 OR p.region<>$2
        OR p.scope<>m.seasons OR p.media_type<>m.media_type OR p.tmdb_id<>m.tmdb_id)
 ORDER BY row_number() OVER (PARTITION BY p.request_id IS NULL ORDER BY p.next_check_at,m.created_at,m.id),
          p.request_id IS NULL DESC
 LIMIT 25`, now, releaseRegion)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []releaseJob
	for rows.Next() {
		var j releaseJob
		if err := rows.Scan(&j.ID, &j.MediaType, &j.TMDBID, &j.Seasons, &j.IMDbID, &j.TVDBID, &j.Failures, &j.Expired); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

func (s *Service) RefreshRequestReleases(ctx context.Context) {
	r, ok := s.store.(*Repository)
	if !ok || s.tmdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	lock, held, err := pglock.TryAcquire(ctx, r.pool, requestReleaseLock)
	if err != nil {
		slog.WarnContext(ctx, "Request release lock unavailable")
		return
	}
	if !held {
		return
	}
	defer func() {
		if err := lock.Release(context.WithoutCancel(ctx)); err != nil {
			slog.WarnContext(ctx, "Request release lock cleanup failed")
		}
	}()
	now := s.now()
	jobs, err := r.releaseJobs(ctx, now)
	if err != nil {
		slog.WarnContext(ctx, "Cannot read due request releases")
		return
	}
	var checked, failed, expired, unknown atomic.Int32
	var group errgroup.Group
	group.SetLimit(2)
	for _, job := range jobs {
		if ctx.Err() != nil {
			break
		}
		group.Go(func() error {
			if job.Expired {
				expired.Add(1)
			}
			evidence, progress, err := s.releaseLookup(ctx, job, now)
			if err == nil && evidence.Kind == "" {
				unknown.Add(1)
			}
			if saveErr := r.saveRelease(ctx, job, evidence, progress, now, err != nil); saveErr != nil || err != nil {
				failed.Add(1)
			} else {
				checked.Add(1)
			}
			return nil
		})
	}
	_ = group.Wait()
	if len(jobs) > 0 {
		slog.InfoContext(ctx, "Request release refresh", "checked", checked.Load(), "failed", failed.Load(), "expired", expired.Load(), "unknown", unknown.Load())
	}
}

func (s *Service) releaseLookup(ctx context.Context, j releaseJob, now time.Time) (releaseEvidence, []SeasonProgress, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var counts map[int]SeasonCounts
	if j.MediaType == MediaTypeSeries {
		if s.presence == nil {
			return releaseEvidence{}, nil, errors.New("missing presence resolver")
		}
		matches, err := s.lookupPresence(ctx, j.MediaType, []PresenceCandidate{requestPresenceCandidate(j.Request)})
		if err != nil {
			return releaseEvidence{}, nil, err
		}
		match := matches[j.TMDBID]
		if match.Available && len(j.Seasons) == 0 {
			return releaseEvidence{}, nil, nil
		}
		counts, err = s.seasonCounts(ctx, match)
		if err != nil {
			return releaseEvidence{}, nil, err
		}
		if match.Available && counts == nil {
			return releaseEvidence{}, nil, errors.New("missing season availability")
		}
	}
	progress := seasonProgress(j.Seasons, counts)
	getDetail := s.tmdb.GetMediaDetail
	if client, ok := s.tmdb.(*tmdb.Client); ok {
		getDetail = client.GetReleaseDetail
	}
	d, err := getDetail(ctx, tmdbMediaType(j.MediaType), j.TMDBID)
	if err != nil {
		return releaseEvidence{}, progress, err
	}
	return resolveRelease(j.Request, d, counts, releaseRegion, releaseDay(now, time.Local)), progress, nil
}

func nextReleaseCheck(now time.Time, e releaseEvidence, failures int, requestID string) time.Time {
	if failures > 0 {
		backoff := min(6*time.Hour, (5*time.Minute)<<min(failures-1, 7))
		// Spread retries over two minutes, consistently across nodes.
		jitter := crc32.ChecksumIEEE([]byte(requestID)) % 120
		return now.Add(backoff + time.Duration(jitter)*time.Second)
	}
	next := now.Add(24 * time.Hour)
	for _, d := range []string{e.Date, e.Until} {
		if at, err := time.ParseInLocation(time.DateOnly, d, time.Local); err == nil && at.After(now) && at.Sub(now) <= 48*time.Hour {
			next = now.Add(6 * time.Hour)
			if at.Before(next) {
				next = at
			}
		}
	}
	return next
}

func (r *Repository) saveRelease(ctx context.Context, j releaseJob, e releaseEvidence, progress []SeasonProgress, now time.Time, failed bool) error {
	failures := 0
	if failed {
		failures = j.Failures + 1
	}
	if e.Kind == "" {
		e.Kind = "unknown"
	}
	// A brief outage may extend the retry schedule, never the evidence
	// lifetime. A different scope or missing presence must fail open.
	next := nextReleaseCheck(now, e, failures, j.ID)
	snapshot, _ := json.Marshal(progress) // SeasonProgress contains only integers.
	if failed && progress != nil {
		result, err := r.pool.Exec(ctx, `
   UPDATE krickrox_request_release
   SET next_check_at=$2,failures=$3
   WHERE request_id=$1 AND region=$4 AND tmdb_id=$5 AND media_type=$6
     AND scope=$7 AND presence=$8::jsonb AND checked_at<=$9`,
			j.ID, next, failures, releaseRegion, j.TMDBID, j.MediaType, j.Seasons, snapshot, now)
		if err != nil || result.RowsAffected() > 0 {
			return err
		}
	}
	_, err := r.pool.Exec(ctx, `
 INSERT INTO krickrox_request_release AS old
 (request_id,region,tmdb_id,media_type,scope,presence,kind,eligible_on,tbd_until,season_number,checked_at,next_check_at,fresh_until,failures)
 SELECT id,$2,tmdb_id,media_type,seasons,$6::jsonb,$7,NULLIF($8,'')::date,NULLIF($9,'')::date,NULLIF($10::integer,0),
        $11,$12,$13,$14
 FROM media_requests WHERE id=$1 AND tmdb_id=$3 AND media_type=$4 AND seasons=$5
 AND outcome='active' AND status IN ('approved','queued')
 ON CONFLICT(request_id) DO UPDATE SET
  (region,tmdb_id,media_type,scope,presence,next_check_at,failures)=
  (excluded.region,excluded.tmdb_id,excluded.media_type,excluded.scope,excluded.presence,excluded.next_check_at,excluded.failures),
  (kind,eligible_on,tbd_until,season_number,checked_at,fresh_until)=
  (excluded.kind,excluded.eligible_on,excluded.tbd_until,excluded.season_number,excluded.checked_at,excluded.fresh_until)
 WHERE old.checked_at<=excluded.checked_at`, j.ID, releaseRegion, j.TMDBID, j.MediaType, j.Seasons, snapshot, e.Kind, e.Date, e.Until, e.Season, now, next, now.Add(72*time.Hour), failures)
	return err
}

// Advance checked_at as a write barrier. A provider call that began before
// this import must not make its older season snapshot fresh again.
func (r *Repository) invalidateSeasonEvidence(ctx context.Context, observed map[string][]SeasonProgress) {
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	_, err := r.pool.Exec(ctx, `
 UPDATE krickrox_request_release p SET checked_at=clock_timestamp(),fresh_until=now(),next_check_at=now()
 FROM jsonb_each($1::jsonb) AS seen(id,counts)
 WHERE p.request_id=seen.id AND p.presence<>seen.counts AND p.fresh_until>now()`, observed)
	if err != nil {
		slog.WarnContext(ctx, "Cannot invalidate changed season evidence")
	}
}
