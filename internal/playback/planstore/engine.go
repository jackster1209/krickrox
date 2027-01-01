package planstore

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
)

// A bounded document is the unit of publication. No reader can observe a
// partial reorder or objects and links from different generations.
const stateQuery = "SELECT enabled,generation,CASE WHEN enabled OR $1 THEN document ELSE '{}'::jsonb END FROM playback_engine WHERE singleton"

type document struct {
	Objects []engine.Object `json:"objects,omitempty"`
	Scopes  []engine.Branch `json:"scopes,omitempty"`
}

func readEngine(row pgx.Row) (engine.Config, error) {
	var c engine.Config
	var raw []byte
	if err := row.Scan(&c.Enabled, &c.Generation, &raw); err != nil {
		return c, err
	}
	var d document
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		c.Invalid = true
		return c, err
	}
	c.Objects, c.Scopes = d.Objects, d.Scopes
	if err := c.Validate(); err != nil {
		c.Objects, c.Scopes, c.Invalid = nil, nil, true
		return c, err
	}
	return c, nil
}

func (s *Postgres) Engine(ctx context.Context, activeOnly bool) (engine.Config, error) {
	return readEngine(s.db.QueryRow(ctx, stateQuery, !activeOnly))
}

func (s *Postgres) EditEngine(ctx context.Context, actor int, e engine.Edit) (engine.Config, error) {
	var c engine.Config
	if actor <= 0 {
		return c, engine.ErrInvalid
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return c, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Even a damaged object must not prevent emergency deactivation.
	off := e.Action == "toggle" && e.Enabled != nil && !*e.Enabled
	if off {
		err = tx.QueryRow(ctx, "SELECT generation FROM playback_engine WHERE singleton FOR UPDATE").Scan(&c.Generation)
	} else {
		c, err = readEngine(tx.QueryRow(ctx, stateQuery+" FOR UPDATE", true))
	}
	if err != nil {
		return c, err
	}
	if c.Generation != e.Generation {
		return c, playback.ErrPolicyConflict
	}
	if err = c.Apply(e); err != nil {
		return c, err
	}
	if b := e.Branch; b != nil && b.Scope.Device != "" && (len(b.Links) > 0 || b.Blocked) {
		var live bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auth_sessions WHERE user_id=$1 AND device_id=$2 AND revoked_at IS NULL AND expires_at>now() AND (absolute_expires_at IS NULL OR absolute_expires_at>now()))`, b.Scope.Account, b.Scope.Device).Scan(&live)
		if err != nil {
			return c, err
		}
		if !live {
			return c, engine.ErrInvalid
		}
	}
	c.Generation++
	data, _ := json.Marshal(document{c.Objects, c.Scopes})
	if len(data) == 0 || len(data) > 512*1024 {
		return c, engine.ErrInvalid
	}
	_, err = tx.Exec(ctx, `UPDATE playback_engine SET enabled=$1, generation=$2, document=CASE WHEN $3 THEN document ELSE $4::jsonb END WHERE singleton`, c.Enabled, c.Generation, off, data)
	if err != nil {
		return c, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO playback_engine_edits(generation,actor_id,action) VALUES($1,$2,$3)", c.Generation, actor, e.Action)
	if err != nil {
		return c, err
	}
	return c, tx.Commit(ctx)
}

type EngineRow struct {
	Account      int
	Name, Device string
	Rule         playback.PolicyRule
	Registered   bool
	Facts        engine.Facts
	Observed     *time.Time
}

// Page local fields before looking up session and last-observed facts.
func (s *Postgres) EngineRows(ctx context.Context, offset int) ([]EngineRow, error) {
	rows, err := s.db.Query(ctx, `WITH local AS (
 SELECT DISTINCT ON (account_id,device_id) account_id,device_id,rule
 FROM playback_policy_revisions WHERE device_id<>''
 ORDER BY account_id,device_id,revision DESC
 ), page AS (
 SELECT * FROM local WHERE coalesce(rule->>'network','')<>'' OR coalesce(rule->>'hevc','')<>'' OR coalesce((rule->>'level_kbps')::int,0)>0
 ORDER BY account_id,device_id LIMIT 51 OFFSET $1)
 SELECT p.account_id,u.username,p.device_id,p.rule,
 EXISTS(SELECT 1 FROM auth_sessions WHERE user_id=p.account_id AND device_id=p.device_id AND revoked_at IS NULL AND expires_at>now() AND (absolute_expires_at IS NULL OR absolute_expires_at>now())),
 coalesce(a.facts,'{}'::jsonb),a.created_at
 FROM page p JOIN users u ON u.id=p.account_id
 LEFT JOIN LATERAL (SELECT policy_decision#>'{policy,engine,trace,facts}' AS facts,created_at FROM playback_v3_attempts
 WHERE user_id=p.account_id AND policy_decision#>>'{policy,engine,trace,facts,device}'=p.device_id
 ORDER BY created_at DESC LIMIT 1) a ON true
 ORDER BY p.account_id,p.device_id`, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[EngineRow])
}
func (s *Postgres) EngineDecision(ctx context.Context, id string) (playback.PolicyDecision, error) {
	var d playback.PolicyDecision
	var session *uuid.UUID
	if u, err := uuid.Parse(id); err == nil {
		session = &u
	}
	err := s.db.QueryRow(ctx, `SELECT policy_decision FROM playback_v3_attempts WHERE playback_attempt_id=$1 OR session_id=$2 ORDER BY (playback_attempt_id=$1) DESC, created_at DESC LIMIT 1`, id, session).Scan(&d)
	return d, err
}

// EngineReceiver is used only by pre-start advice for this login.
func (s *Postgres) EngineReceiver(ctx context.Context, user int, session string) (string, error) {
	if session == "" {
		return "", nil
	}
	var id string
	err := s.db.QueryRow(ctx, `SELECT coalesce((SELECT device_id FROM auth_sessions WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL AND expires_at>now() AND (absolute_expires_at IS NULL OR absolute_expires_at>now())),'')`, session, user).Scan(&id)
	return id, err
}
