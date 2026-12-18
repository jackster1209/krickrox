package planstore

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Silo-Server/silo-server/internal/playback"
)

func TestPlaybackPolicyDB(t *testing.T) {
	pool, user, file := seedAttemptFile(t)
	ctx := t.Context()
	store := NewPostgres(pool)
	login := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO auth_sessions(id,user_id,device_id,expires_at) VALUES($1,$2,'tv',now()+interval '1 day')`, login, user); err != nil {
		t.Fatal(err)
	}
	edit := playback.PolicyLayer{Rule: playback.PolicyRule{Network: "advisory", HEVC: "override", DecoderKbps: 80000}}
	if edit.Rule != edit.Rule.Visible() {
		if _, err := store.AdminPlaybackPolicy(ctx, user, "", user, &edit); !errors.Is(err, playback.ErrPolicyInvalid) {
			t.Fatalf("unsupported edit: %v", err)
		}
	}
	edit.Rule = edit.Rule.Visible()
	if _, err := store.AdminPlaybackPolicy(ctx, user, "", user, &edit); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AdminPlaybackPolicy(ctx, user, "", user, &edit); !errors.Is(err, playback.ErrPolicyConflict) {
		t.Fatalf("stale edit: %v", err)
	}
	edit.Rule = playback.PolicyRule{Network: "disabled", LevelKbps: 90000}.Visible()
	view, err := store.AdminPlaybackPolicy(ctx, user, "tv", user, &edit)
	if err != nil || (playback.HasBandwidthPolicy && view.Inherited.Network != "advisory") || (playback.HasHEVCPolicy && view.Effective.DecoderKbps != 80000) {
		t.Fatalf("inherited %+v: %v", view, err)
	}
	if edit.Rule != (playback.PolicyRule{}) {
		if _, err := store.AdminPlaybackPolicy(ctx, user, "unknown", user, &edit); !errors.Is(err, playback.ErrPolicyInvalid) {
			t.Fatalf("unknown device %v", err)
		}
	}
	for _, pair := range [][2]string{{"tv", uuid.NewString()}, {"forged", login}} {
		p, err := store.PlaybackPolicy(ctx, user, pair[0], pair[1])
		if err != nil || (playback.HasBandwidthPolicy && p.Network != "advisory") || p.HEVC != "reported" || p.Registered || p.LevelKbps != 0 {
			t.Fatalf("spoof %+v %v", p, err)
		}
	}
	p, err := store.PlaybackPolicy(ctx, user, "tv", login)
	if err != nil || p != view.Effective {
		t.Fatalf("policy %+v: %v", p, err)
	}
	id := uuid.NewString()
	rec := playback.AttemptRecordV3{PlaybackAttemptID: uuid.NewString(), SessionID: id, UserID: user, ProfileID: "profile-1", RequestedMediaFileID: file, EffectiveMediaFileID: file, CurrentPlanID: "first", RequestDigest: "digest", ExpiresAt: time.Now().Add(time.Hour), PolicyDecision: playback.PolicyDecision{Policy: p}}
	if err := store.SaveAttempt(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AdminPlaybackPolicy(ctx, user, "tv", user, &playback.PolicyLayer{Revision: view.Local.Revision}); err != nil {
		t.Fatal(err)
	}
	store = NewPostgres(pool)
	got, err := store.GetAttempt(ctx, id)
	if err != nil || got.PolicyDecision.Policy != p {
		t.Fatalf("snapshot %v %v", got, err)
	}
	lease, err := store.BeginReplan(ctx, id, "change", "one", "", time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	got.CurrentReplanRequestID = "change"
	got.PolicyDecision.RawEstimateKbps = 100
	if err := store.CompleteReplan(ctx, id, "change", lease.LeaseToken, "", []byte("{}"), *got); err != nil {
		t.Fatal(err)
	}
	reread, err := NewPostgres(pool).GetAttempt(ctx, id)
	if err != nil || reread.PolicyDecision != got.PolicyDecision {
		t.Fatalf("replan %+v %v", reread, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE playback_v3_attempts SET policy_decision='{}' WHERE session_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	old, err := store.GetAttempt(ctx, id)
	if err != nil || old.PolicyDecision.Policy.IgnoresEstimates() || old.PolicyDecision.Policy.Registered {
		t.Fatalf("old attempt %+v %v", old, err)
	}
}

func TestPlaybackPolicyDormantFieldsDB(t *testing.T) {
	pool, user, _ := seedAttemptFile(t)
	ctx := t.Context()
	store := NewPostgres(pool)
	prior := playback.PolicyRule{Network: "disabled", HEVC: "override", DecoderKbps: 80000}
	if _, err := pool.Exec(ctx, `INSERT INTO playback_policy_revisions(account_id,actor_id,rule) VALUES ($1,$1,$2)`, user, prior); err != nil {
		t.Fatal(err)
	}
	view, err := store.AdminPlaybackPolicy(ctx, user, "", user, nil)
	if err != nil || view.Local.Rule != prior.Visible() || view.Effective.IgnoresEstimates() != playback.HasBandwidthPolicy || (view.Effective.DecoderKbps > 0) != playback.HasHEVCPolicy {
		t.Fatalf("active modules: %+v %v", view, err)
	}
	reset, err := store.AdminPlaybackPolicy(ctx, user, "", user, &playback.PolicyLayer{Revision: view.Local.Revision})
	if err != nil {
		t.Fatal(err)
	}
	var got playback.PolicyRule
	if err := pool.QueryRow(ctx, "SELECT rule FROM playback_policy_revisions WHERE revision=$1", reset.Local.Revision).Scan(&got); err != nil {
		t.Fatal(err)
	}
	want := prior
	if playback.HasBandwidthPolicy {
		want.Network = ""
	}
	if playback.HasHEVCPolicy {
		want.HEVC = ""
		want.DecoderKbps = 0
	}
	if got != want {
		t.Fatalf("reset lost dormant values, got %+v want %+v", got, want)
	}
}
