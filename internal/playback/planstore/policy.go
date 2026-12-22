package planstore

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Silo-Server/silo-server/internal/playback"
)

type policyQuery interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// Resolve all three scopes under one statement snapshot. The device comes
// from the authenticated login, never from the playback header alone.
// Administrators may inspect and clear stale entries after device sign-out.
func readPolicy(ctx context.Context, db policyQuery, user int, device, session string, admin bool) (playback.PolicyView, error) {
	rows, err := db.Query(ctx, `
 WITH target AS (
 SELECT COALESCE((SELECT device_id FROM auth_sessions
    WHERE user_id=$1 AND device_id<>'' AND revoked_at IS NULL AND expires_at>now()
    AND (absolute_expires_at IS NULL OR absolute_expires_at>now())
    AND CASE WHEN $4 THEN device_id=$2 ELSE id=$3 AND ($2='' OR device_id=$2) END
    LIMIT 1),'') AS registered
 WHERE $1=0 OR EXISTS (SELECT 1 FROM users WHERE id=$1)
 ), scopes AS (
 SELECT i, registered, CASE WHEN i>0 THEN $1::integer END AS account,
 CASE WHEN i=2 THEN CASE WHEN $4 THEN $2 ELSE registered END ELSE '' END AS device
 FROM target CROSS JOIN generate_series(0,2) i
 )
 SELECT i, registered<>'', COALESCE(p.revision,0), COALESCE(p.rule,'{}'::jsonb)
 FROM scopes s LEFT JOIN LATERAL (
 SELECT revision,rule FROM playback_policy_revisions
 WHERE account_id IS NOT DISTINCT FROM s.account AND device_id=s.device
 ORDER BY revision DESC LIMIT 1) p ON true`, user, device, session, admin)
	if err != nil {
		return playback.PolicyView{}, err
	}
	defer rows.Close()
	var layers [3]playback.PolicyLayer
	var registered, found bool
	for rows.Next() {
		var i int
		var layer playback.PolicyLayer
		if err := rows.Scan(&i, &registered, &layer.Revision, &layer.Rule); err != nil {
			return playback.PolicyView{}, err
		}
		layers[i] = layer
		found = true
	}
	if err := rows.Err(); err != nil {
		return playback.PolicyView{}, err
	}
	if !found {
		return playback.PolicyView{}, playback.ErrPolicyInvalid
	}
	depth := 0
	if user > 0 {
		depth = 1
	}
	if registered || admin && device != "" {
		depth = 2
	}
	return playback.ResolvePolicy(layers, depth, registered)
}

func (s *Postgres) PlaybackPolicy(ctx context.Context, user int, device, session string) (playback.AdminPolicy, error) {
	view, err := readPolicy(ctx, s.db, user, device, session, false)
	p := view.Effective
	if !p.Registered {
		p.HEVC, p.DecoderKbps, p.LevelKbps, p.DecoderScope = "reported", 0, 0, "unregistered"
	}
	return p, err
}

func (s *Postgres) AdminPlaybackPolicy(ctx context.Context, user int, device string, actor int, edit *playback.PolicyLayer) (playback.PolicyView, error) {
	if user < 0 || user == 0 && device != "" || len(device) > 128 || actor <= 0 {
		return playback.PolicyView{}, playback.ErrPolicyInvalid
	}
	if edit == nil {
		return readPolicy(ctx, s.db, user, device, "", true)
	}
	if edit.Rule.Visible() != edit.Rule || !edit.Rule.Valid(device != "") {
		return playback.PolicyView{}, playback.ErrPolicyInvalid
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return playback.PolicyView{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Serialize infrequent admin edits, including concurrent first writes.
	// Ordinary playback SELECTs do not conflict with this lock.
	if _, err = tx.Exec(ctx, "LOCK TABLE playback_policy_revisions IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return playback.PolicyView{}, err
	}
	v, err := readPolicy(ctx, tx, user, device, "", true)
	if err != nil {
		return playback.PolicyView{}, err
	}
	if v.Local.Revision != edit.Revision {
		return playback.PolicyView{}, playback.ErrPolicyConflict
	}
	if device != "" && !v.Registered && (edit.Rule != (playback.PolicyRule{})) {
		return playback.PolicyView{}, playback.ErrPolicyInvalid
	}
	// Preserve dormant fields, even when the administrator resets the
	// visible fields. The table lock and revision check protect this merge.
	rule := edit.Rule
	if !playback.HasHEVCPolicy || !playback.HasBandwidthPolicy {
		var previous playback.PolicyRule
		if v.Local.Revision != 0 {
			if err := tx.QueryRow(ctx, "SELECT rule FROM playback_policy_revisions WHERE revision=$1", v.Local.Revision).Scan(&previous); err != nil {
				return playback.PolicyView{}, err
			}
		}
		if !playback.HasBandwidthPolicy {
			rule.Network = previous.Network
		}
		if !playback.HasHEVCPolicy {
			rule.HEVC, rule.DecoderKbps, rule.LevelKbps = previous.HEVC, previous.DecoderKbps, previous.LevelKbps
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO playback_policy_revisions(account_id,device_id,rule,actor_id) VALUES(NULLIF($1::integer,0),$2,$3,$4)`, user, device, rule, actor); err != nil {
		return playback.PolicyView{}, err
	}
	v, err = readPolicy(ctx, tx, user, device, "", true)
	if err != nil {
		return playback.PolicyView{}, err
	}
	return v, tx.Commit(ctx)
}
