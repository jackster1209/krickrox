package handlers

import (
	"context"
	"testing"

	"github.com/google/uuid"

	apimw "github.com/Silo-Server/silo-server/internal/api/middleware"
	"github.com/Silo-Server/silo-server/internal/auth"
	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/planstore"
	"github.com/Silo-Server/silo-server/internal/userstore"
)

type testPolicyReader struct {
	policy playback.AdminPolicy
	reads  int
}

func (p *testPolicyReader) PlaybackPolicy(context.Context, int, string, string) (playback.AdminPolicy, error) {
	p.reads++
	return p.policy, nil
}

type policyDevices struct {
	userstore.UserStore
	userstore.DeviceRegistry
	entries []userstore.DeviceEntry
}

func (p *policyDevices) ListDevices(context.Context) ([]userstore.DeviceEntry, error) {
	return p.entries, nil
}

func TestPlaybackPolicyIdentityDB(t *testing.T) {
	pool := connectionTestPool(t)
	ctx := t.Context()
	users := [2]int{}
	for i := range users {
		if err := pool.QueryRow(ctx, "INSERT INTO users(username,role) VALUES($1,'user') RETURNING id", uuid.NewString()).Scan(&users[i]); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.WithoutCancel(ctx), "DELETE FROM users WHERE id=$1", users[i]) })
	}
	login := uuid.NewString()
	if _, err := pool.Exec(ctx, "INSERT INTO auth_sessions(id,user_id,device_id,expires_at) VALUES($1,$2,'receiver',now()+interval '1 hour')", login, users[0]); err != nil {
		t.Fatal(err)
	}
	store := planstore.NewPostgres(pool)
	rule := playback.PolicyLayer{Rule: playback.PolicyRule{Network: "disabled", HEVC: "override", DecoderKbps: 80000}}
	rule.Rule = rule.Rule.Visible()
	v, err := store.AdminPlaybackPolicy(ctx, users[0], "receiver", users[0], &rule)
	if err != nil {
		t.Fatal(err)
	}
	registry := &policyDevices{}
	h := PlaybackHandler{PolicyReader: store, StoreProvider: testUserStoreProvider{store: registry}}
	check := func(user int, header string, allow bool) {
		t.Helper()
		c := apimw.SetClaims(ctx, &auth.Claims{UserID: user, SessionID: login, TokenType: auth.TokenTypeAccess})
		p, err := h.ViewerPlaybackPolicy(c, header)
		if err != nil || (allow && ((playback.HasBandwidthPolicy && p.Network != "disabled") || (playback.HasHEVCPolicy && p.DecoderKbps != 80000))) || (!allow && (p.Network != "automatic" || p.HEVC != "reported")) {
			t.Fatalf("scope resolved to %+v %v", p, err)
		}
	}
	check(users[0], "receiver", false)
	registry.entries = []userstore.DeviceEntry{{DeviceID: "receiver"}}
	check(users[0], "receiver", true)
	check(users[1], "receiver", false)
	check(users[0], "another", false)
	oldLogin := login
	if _, err = pool.Exec(ctx, "UPDATE auth_sessions SET revoked_at=now() WHERE id=$1", oldLogin); err != nil {
		t.Fatal(err)
	}
	check(users[0], "receiver", false)
	login = uuid.NewString()
	if _, err = pool.Exec(ctx, "INSERT INTO auth_sessions(id,user_id,device_id,expires_at) VALUES($1,$2,'receiver',now()+interval '1 hour')", login, users[0]); err != nil {
		t.Fatal(err)
	}
	check(users[0], "receiver", true)
	registry.entries = nil
	check(users[0], "receiver", false)
	if _, err = store.AdminPlaybackPolicy(ctx, users[0], "receiver", users[0], &playback.PolicyLayer{Revision: v.Local.Revision}); err != nil {
		t.Fatal(err)
	}
	registry.entries = []userstore.DeviceEntry{{DeviceID: "receiver"}}
	check(users[0], "receiver", false)
}
