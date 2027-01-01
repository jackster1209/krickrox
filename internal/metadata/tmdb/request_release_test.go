package tmdb

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestUpcomingMovieDetailClone(t *testing.T) {
	d := normalizeMovieDetail(&movieDetailResponse{ReleaseDates: &releaseDatesResponse{Results: []releaseDatesCountryEntry{
		{ISO3166: "US", ReleaseDates: []releaseDateEntry{{Type: 3, Certification: "PG"}, {Type: 4, ReleaseDate: "2027-01-04"}}},
	}}})
	if len(d.Releases) != 2 || d.USCertification != "PG" {
		t.Fatal("missing release evidence or rating")
	}
	cloneMediaDetail(d).Releases[1].Date = "changed"
	if d.Releases[1].Date != "2027-01-04" {
		t.Fatal("shared cached evidence")
	}
}

type releaseLimiter struct{ started, stopped chan struct{} }

func (l releaseLimiter) Wait(ctx context.Context) error {
	close(l.started)
	<-ctx.Done()
	close(l.stopped)
	return ctx.Err()
}

func TestUpcomingCancellation(t *testing.T) {
	limiter := releaseLimiter{make(chan struct{}), make(chan struct{})}
	c := NewClientWithLimiter("fixture", limiter)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := c.GetReleaseDetail(ctx, "movie", 12); done <- err }()
	select {
	case <-limiter.started:
	case <-time.After(3 * time.Second):
		t.Fatal("missing lookup")
	}
	cancel()
	select {
	case <-limiter.stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("lookup outlived worker")
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
