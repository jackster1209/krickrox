package planstore

import (
	"errors"
	"strconv"
	"strings"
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
	testDirectory(t, s, sandbox, user)
	on := true
	cfg, err = s.EditEngine(ctx, user, engine.Edit{Generation: cfg.Generation, Action: "toggle", Enabled: &on})
	if err != nil || !cfg.Enabled {
		t.Fatal(cfg, err)
	}
	del := engine.Edit{ID: cfg.Objects[0].ID, Action: "unlink_delete", Generation: cfg.Generation}
	if _, err = sandbox.Exec(ctx, `ALTER TABLE playback_engine_edits ADD CONSTRAINT reject_test CHECK (generation<4)`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.EditEngine(ctx, user, del); err == nil {
		t.Fatal("expected audit failure")
	}
	after, err := s.Engine(ctx, false)
	if err != nil || after.Generation != cfg.Generation || len(after.Scopes) != 1 || len(after.Objects) != 1 {
		t.Fatal(after, err)
	}
	if _, err = sandbox.Exec(ctx, `ALTER TABLE playback_engine_edits DROP CONSTRAINT reject_test`); err != nil {
		t.Fatal(err)
	}
	change := bad
	change.Generation = cfg.Generation
	// Race deletion against a real link edit. Exactly one commits.
	var delErr, linkErr error
	wg.Go(func() { _, delErr = s.EditEngine(ctx, user, del) })
	wg.Go(func() { _, linkErr = s.EditEngine(ctx, user, change) })
	wg.Wait()
	if (delErr == nil) == (linkErr == nil) || !errors.Is(errors.Join(delErr, linkErr), playback.ErrPolicyConflict) {
		t.Fatal(delErr, linkErr)
	}
	if delErr != nil {
		del.Generation++
		if _, err = s.EditEngine(ctx, user, del); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.EditEngine(ctx, user, del); !errors.Is(err, playback.ErrPolicyConflict) {
		t.Fatal(err)
	}
	cfg, err = s.Engine(ctx, false)
	if err != nil || !cfg.Enabled || cfg.Generation != del.Generation+1 || len(cfg.Scopes) != 0 || len(cfg.Objects) != 0 {
		t.Fatal(cfg, err)
	}
	var ok bool
	err = sandbox.QueryRow(ctx, `SELECT actor_id=$1 AND action::jsonb->>'name'='Phone' AND action::jsonb#>>'{removed,0,link,object}'=$2 AND changed_at IS NOT NULL AND (SELECT count(*) FROM playback_engine_edits)=$3 FROM playback_engine_edits WHERE generation=$3`, user, del.ID, cfg.Generation).Scan(&ok)
	if err != nil || !ok {
		t.Fatal(ok, err)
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

func testDirectory(t *testing.T, s *Postgres, db *pgxpool.Pool, user int) {
	t.Helper()
	ctx := t.Context()
	if _, err := db.Exec(ctx, `CREATE TABLE users(id int,username text);CREATE TABLE user_devices(user_id int,profile_id text,device_id text,device_name text,custom_name text,last_seen_at timestamptz);
 INSERT INTO users SELECT n,'Example' FROM generate_series(1,75) n;
 INSERT INTO user_devices VALUES (1,'a','same','TV','Lounge',now()),(1,'b','same','TV',null,now()-interval '1 day'),(2,'a','same','Tablet',null,now())`); err != nil {
		t.Fatal(err)
	}
	q := engine.Lookup{Field: "account", Selected: []string{"75"}}
	page, err := s.PlaybackOptions(ctx, q)
	if err != nil || !page.More || len(page.Rows) != 50 || len(page.Selected) != 1 || page.Selected[0].Value != "75" {
		t.Fatal(page, err)
	}
	q.Offset = 50
	page, err = s.PlaybackOptions(ctx, q)
	if err != nil || page.More || len(page.Rows) != 25 {
		t.Fatal(page, err)
	}
	q = engine.Lookup{Field: "receiver", Query: "lounge", Selected: []string{"2:same", strconv.Itoa(user+100) + ":gone"}}
	page, err = s.PlaybackOptions(ctx, q)
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Value != "1:same" || len(page.Selected) != 1 || page.Selected[0].Value != "2:same" {
		t.Fatal(page, err)
	}
	if _, err = db.Exec(ctx, `UPDATE users SET username='Renamed' WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	page, err = s.PlaybackOptions(ctx, q)
	if err != nil || len(page.Selected) != 1 || !strings.Contains(page.Selected[0].Label, "Renamed") {
		t.Fatal(page, err)
	}
}
