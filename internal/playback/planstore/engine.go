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
	action := engineAudit(c, e)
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
	_, err = tx.Exec(ctx, "INSERT INTO playback_engine_edits(generation,actor_id,action) VALUES($1,$2,$3)", c.Generation, actor, action)
	if err != nil {
		return c, err
	}
	return c, tx.Commit(ctx)
}

// Snapshot the authoritative impact before Apply compacts the ordered links.
// Older edits remain plain action names in the existing text column.
func engineAudit(c engine.Config, e engine.Edit) string {
	if e.Action != "delete" && e.Action != "unlink_delete" {
		return e.Action
	}
	type removed struct {
		Scope engine.Scope `json:"scope"`
		Link  engine.Link  `json:"link"`
	}
	event := struct {
		Action  string    `json:"action"`
		ID      string    `json:"id"`
		Name    string    `json:"name"`
		Removed []removed `json:"removed,omitempty"`
	}{Action: e.Action, ID: e.ID}
	for _, o := range c.Objects {
		if o.ID == e.ID {
			event.Name = o.Name
		}
	}
	for _, b := range c.Scopes {
		for _, l := range b.Links {
			if l.Object == e.ID {
				event.Removed = append(event.Removed, removed{b.Scope, l})
			}
		}
	}
	raw, _ := json.Marshal(event)
	return string(raw)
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

// Resolve saved identifiers separately from the current search window.
// Registration spans profiles, but the same receiver ID can have several owners.
func (s *Postgres) PlaybackOptions(ctx context.Context, q engine.Lookup) (engine.Options, error) {
	options := engine.Options{Rows: []engine.Option{}, Selected: []engine.Option{}}
	inventory := `SELECT id::text AS value, username || ' (#' || id || ')' AS label FROM users`
	switch q.Field {
	case "account":
	case "receiver":
		inventory = `SELECT DISTINCT ON (d.user_id,d.device_id) d.user_id::text || ':' || d.device_id AS value,
 coalesce(nullif(d.custom_name,''),nullif(d.device_name,''),d.device_id) || ' · ' || u.username || ' (#' || d.user_id || ') · ' || d.device_id AS label
 FROM user_devices d JOIN users u ON u.id=d.user_id
 WHERE octet_length(d.device_id) BETWEEN 1 AND 128
 ORDER BY d.user_id,d.device_id,d.last_seen_at DESC,d.profile_id`
	default:
		return options, engine.ErrInvalid
	}
	rows, err := s.db.Query(ctx, `WITH directory AS (`+inventory+`)
 (SELECT value,label,false FROM directory WHERE strpos(lower(label),lower($1))>0 OR strpos(value,$1)>0
 ORDER BY value LIMIT 51 OFFSET $2)
 UNION ALL SELECT value,label,true FROM directory WHERE value=ANY($3::text[])
 ORDER BY 3,1`, q.Query, q.Offset, q.Selected)
	if err != nil {
		return options, err
	}
	defer rows.Close()
	for rows.Next() {
		var item engine.Option
		var saved bool
		if err = rows.Scan(&item.Value, &item.Label, &saved); err != nil {
			return options, err
		}
		switch {
		case saved:
			options.Selected = append(options.Selected, item)
		case len(options.Rows) == 50:
			options.More = true
		default:
			options.Rows = append(options.Rows, item)
		}
	}
	return options, rows.Err()
}
