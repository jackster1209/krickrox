package requests

import (
	"strconv"
	"time"
)

// QueueRelease describes a server-day estimate, never a lifecycle transition.
type QueueRelease struct {
	Kind         string `json:"kind" doc:"digital, physical, series, season, home_tbd, series_tbd, season_tbd or unknown"`
	EligibleOn   string `json:"eligible_on,omitempty" format:"date"`
	AsOfDay      string `json:"as_of_day" format:"date"`
	DaysUntil    *int   `json:"days_until,omitempty"`
	SeasonNumber int    `json:"season_number,omitempty"`
	Waiting      bool   `json:"waiting"`
}

// The projection is one-to-one. A stale observation or a changed scope
// behaves exactly like an absent row. A live transfer wins even if the
// request aggregate has not caught up. Never join the individual targets.
const queueRows = ` FROM (
 SELECT m.*, p.eligible_on, p.season_number, COALESCE(p.kind,'unknown') AS release_kind,
        $1::text::date AS server_day, p.checked_at AS evidence_time,
        COALESCE(m.status IN ('approved','queued') AND
          (p.eligible_on > $1::text::date OR p.kind IN ('home_tbd','series_tbd','season_tbd'))
          AND NOT EXISTS (
            SELECT 1 FROM media_request_targets t WHERE t.request_id=m.id
             AND (t.status='downloading' OR (t.status='queued' AND t.download_phase IS NOT NULL))
          ), false) AS waiting
 FROM media_requests m
 LEFT JOIN krickrox_request_release p ON p.request_id=m.id AND p.region=$2
   AND p.scope=m.seasons AND p.tmdb_id=m.tmdb_id AND p.media_type=m.media_type
   AND p.fresh_until>$3 AND (p.tbd_until IS NULL OR p.tbd_until>$1::text::date)
) AS queue `

const queueColumns = `, jsonb_strip_nulls(jsonb_build_object(
 'kind',release_kind,'eligible_on',eligible_on,'season_number',season_number,
 'as_of_day',server_day,'days_until',eligible_on-server_day,'waiting',waiting))`

func queueArgs(now time.Time) []any {
	return []any{releaseDay(now, time.Local), releaseRegion, now}
}

// The undated bucket follows every dated row and has its own seek position.
func upcomingSeek(key RequestPageKey, args []any) (string, []any) {
	args = append(args, key.CreatedAt, key.ID)
	older := "(created_at,id) < ($" + strconv.Itoa(len(args)-1) + ",$" + strconv.Itoa(len(args)) + ")"
	if key.Undated {
		return "(eligible_on IS NULL AND " + older + ")", args
	}
	args = append(args, key.EligibleOn)
	day := "$" + strconv.Itoa(len(args)) + "::text::date"
	return "(eligible_on IS NULL OR eligible_on > " + day + " OR (eligible_on = " + day + " AND " + older + "))", args
}
