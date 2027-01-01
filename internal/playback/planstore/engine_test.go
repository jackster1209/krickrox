package planstore

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

func TestEngineGenerationDB(t *testing.T) {
	pool, user, _ := seedAttemptFile(t)
	ctx := t.Context()
	schema := "engine_" + uuid.NewString()
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	config := pool.Config()
	config.ConnConfig.RuntimeParams["search_path"] = quoted + ",public"
	sandbox, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer sandbox.Close()
	if _, err = sandbox.Exec(ctx, "CREATE TABLE playback_engine (LIKE public.playback_engine INCLUDING ALL); CREATE TABLE playback_engine_edits (LIKE public.playback_engine_edits INCLUDING ALL); INSERT INTO playback_engine DEFAULT VALUES"); err != nil {
		t.Fatal(err)
	}
	s := NewPostgres(sandbox)
	if _, err = s.EngineRows(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = s.EngineDecision(ctx, uuid.NewString()); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	original, err := s.Engine(ctx, false)
	if err != nil || original.Enabled || len(original.Objects) != 0 {
		t.Fatal(original, err)
	}
	obj := engine.Object{Name: "Phone", Settings: []engine.Value{{Key: engine.Dimensions, Mode: "720p"}}}
	save := engine.Edit{Action: "object", Generation: original.Generation, Object: &obj}
	c, err := s.EditEngine(ctx, user, save)
	if err != nil || c.Enabled || len(c.Objects) != 1 || c.Objects[0].Enabled {
		t.Fatal(c, err)
	}
	bad := engine.Edit{Action: "scope", Generation: c.Generation, Branch: &engine.Branch{Links: []engine.Link{{Object: c.Objects[0].ID, Order: 2, Enabled: true}}}}
	if _, err = s.EditEngine(ctx, user, bad); !errors.Is(err, engine.ErrInvalid) {
		t.Fatal(err)
	}
	bad.Branch.Links[0].Order = 1
	var wg sync.WaitGroup
	out := make(chan error, 2)
	for range 2 {
		wg.Go(func() { _, err := s.EditEngine(ctx, user, bad); out <- err })
	}
	wg.Wait()
	a, b := <-out, <-out
	if (a == nil) == (b == nil) || !errors.Is(errors.Join(a, b), playback.ErrPolicyConflict) {
		t.Fatal(a, b)
	}
	cfg, err := s.Engine(ctx, false)
	if err != nil || cfg.Enabled || len(cfg.Scopes) != 1 || cfg.Generation != c.Generation+1 {
		t.Fatal(cfg, err)
	}
	if _, err = s.EditEngine(ctx, user, engine.Edit{Action: "delete", ID: c.Objects[0].ID, Generation: cfg.Generation}); !errors.Is(err, engine.ErrInvalid) {
		t.Fatal(err)
	}
	on := true
	cfg, err = s.EditEngine(ctx, user, engine.Edit{Generation: cfg.Generation, Action: "toggle", Enabled: &on})
	if err != nil || !cfg.Enabled {
		t.Fatal(cfg, err)
	}
	if _, err = sandbox.Exec(ctx, `UPDATE playback_engine SET document='{"unexpected":1}'`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Engine(ctx, true); err == nil {
		t.Fatal("enabled corrupt configuration failed open")
	}
	on = false
	if _, err = s.EditEngine(ctx, user, engine.Edit{Generation: cfg.Generation, Action: "toggle", Enabled: &on}); err != nil {
		t.Fatal(err)
	}
	if off, err := s.Engine(ctx, true); err != nil || off.Enabled {
		t.Fatal(off, err)
	}
}
