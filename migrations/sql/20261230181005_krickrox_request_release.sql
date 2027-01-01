-- +goose Up
-- Disposable evidence only. Missing rows are visible and due for refresh.
CREATE TABLE public.krickrox_request_release (
    request_id text PRIMARY KEY REFERENCES public.media_requests(id) ON DELETE CASCADE,
    region text NOT NULL CHECK (region ~ '^[A-Z]{2}$'),
    tmdb_id integer NOT NULL,
    media_type text NOT NULL,
    scope integer[] NOT NULL,
    presence jsonb NOT NULL,
    kind text NOT NULL CHECK (kind IN ('unknown','digital','physical','home_tbd','series','series_tbd','season','season_tbd')),
    eligible_on date,
    season_number integer CHECK (season_number > 0),
    tbd_until date,
    checked_at timestamptz NOT NULL,
    next_check_at timestamptz NOT NULL,
    fresh_until timestamptz NOT NULL,
    failures integer NOT NULL DEFAULT 0 CHECK (failures >= 0),
    CHECK ((kind IN ('digital','physical','series','season')) = (eligible_on IS NOT NULL)),
    CHECK ((kind IN ('season','season_tbd')) = (season_number IS NOT NULL)),
    CHECK (kind = 'home_tbd' OR tbd_until IS NULL),
    CHECK (eligible_on IS NULL OR isfinite(eligible_on)),
    CHECK (tbd_until IS NULL OR isfinite(tbd_until))
);
CREATE INDEX krickrox_request_release_due ON public.krickrox_request_release(next_check_at,request_id);

-- +goose Down
DROP TABLE public.krickrox_request_release;
