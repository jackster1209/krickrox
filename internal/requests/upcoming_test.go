package requests

import (
	"testing"
	"time"

	"github.com/Silo-Server/silo-server/internal/metadata/tmdb"
)

func TestUpcomingEvidence(t *testing.T) {
	day := "2027-01-02"
	movie := &tmdb.MediaDetail{Releases: []tmdb.Release{
		{Country: "CA", Type: 4, Date: "2026-12-01"}, {Country: "US", Type: 4, Date: "2027-01-03T00:00:00.000Z"}, {Country: "US", Type: 5, Date: "2027-02-01"},
	}}
	film := Request{MediaType: MediaTypeMovie}
	check := func(r Request, d *tmdb.MediaDetail, counts map[int]SeasonCounts, want releaseEvidence) {
		t.Helper()
		if got := resolveRelease(r, d, counts, "US", day); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	check(film, movie, nil, releaseEvidence{Kind: "digital", Date: "2027-01-03"})
	movie.Releases[2].Date = "2027-01-01"
	check(film, movie, nil, releaseEvidence{Kind: "physical", Date: "2027-01-01"})
	movie.Releases = []tmdb.Release{{Country: "US", Type: 3, Date: "2027-02-01"}}
	check(film, movie, nil, releaseEvidence{Kind: "home_tbd", Until: "2027-02-01"})
	movie.Releases[0].Date = day
	check(film, movie, nil, releaseEvidence{})
	movie.Releases[0].Date = "2027-02-31"
	check(film, movie, nil, releaseEvidence{})
	series := Request{MediaType: MediaTypeSeries}
	detail := &tmdb.MediaDetail{FirstAirDate: "2021-01-01", Seasons: []tmdb.SeasonSummary{{Number: 2, AirDate: "2025-01-02"}, {Number: 3, AirDate: "2027-02-01"}}}
	check(series, detail, nil, releaseEvidence{Kind: "series", Date: "2021-01-01"})
	series.Seasons = []int{2, 3}
	counts := map[int]SeasonCounts{2: {Aired: 8, Have: 7}}
	check(series, detail, counts, releaseEvidence{Kind: "season", Season: 2, Date: "2025-01-02"})
	counts[2] = SeasonCounts{Aired: 8, Have: 8}
	check(series, detail, counts, releaseEvidence{Kind: "season", Season: 3, Date: "2027-02-01"})
	counts[3] = SeasonCounts{Have: 1, Upcoming: 7}
	check(series, detail, counts, releaseEvidence{})
	delete(counts, 3)
	detail.Seasons = nil
	check(series, detail, counts, releaseEvidence{})
}

func TestUpcomingCalendar(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 3, 15, 3, 59, 0, 0, time.UTC)
	if releaseDay(at, zone) != "2027-03-14" || releaseDay(at.Add(time.Minute), zone) != "2027-03-15" {
		t.Fatal("DST calendar rollover")
	}
}

func TestUpcomingRetryWindow(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	for failures, minimum := range map[int]time.Duration{1: 5 * time.Minute, 2: 10 * time.Minute, 20: 6 * time.Hour} {
		first := nextReleaseCheck(now, releaseEvidence{}, failures, "fixture")
		if delay := first.Sub(now); delay < minimum || delay >= minimum+2*time.Minute {
			t.Fatalf("retry %d: %s", failures, delay)
		}
		if !first.Equal(nextReleaseCheck(now, releaseEvidence{}, failures, "fixture")) {
			t.Fatal("retry changed across nodes")
		}
	}
}
