package handlers

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	apimw "github.com/Silo-Server/silo-server/internal/api/middleware"
	"github.com/Silo-Server/silo-server/internal/playback"
	"github.com/Silo-Server/silo-server/internal/playback/engine"
	"github.com/Silo-Server/silo-server/internal/playback/planstore"
	"github.com/Silo-Server/silo-server/internal/streamlocation"
)

type engineStore interface {
	EngineReceiver(context.Context, int, string) (string, error)
	Engine(context.Context, bool) (engine.Config, error)
	EditEngine(context.Context, int, engine.Edit) (engine.Config, error)
	EngineDecision(context.Context, string) (playback.PolicyDecision, error)
	EngineRows(context.Context, int) ([]planstore.EngineRow, error)
}

var errNoEngine = errors.New("playback engine unavailable")

func (h *PlaybackHandler) PlaybackEngine(ctx context.Context, actor int, edit *engine.Edit) (engine.Config, error) {
	store, ok := h.PolicyReader.(engineStore)
	if !ok {
		return engine.Config{}, errNoEngine
	}
	if edit == nil {
		c, err := store.Engine(ctx, false)
		// Administrators still need the generation for emergency deactivation.
		if c.Invalid {
			return c, nil
		}
		return c, err
	}
	return store.EditEngine(ctx, actor, *edit)
}

func (h *PlaybackHandler) PlaybackEngineResult(ctx context.Context, id string) (playback.PolicyDecision, error) {
	store, ok := h.PolicyReader.(engineStore)
	if !ok {
		return playback.PolicyDecision{}, errNoEngine
	}
	d, err := store.EngineDecision(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, playback.ErrSessionNotFound
	}
	return d, err
}

type EngineCoverageRow struct {
	Account  int            `json:"account"`
	Name     string         `json:"name"`
	Receiver string         `json:"receiver"`
	Device   string         `json:"device"`
	Active   bool           `json:"active"`
	Facts    engine.Facts   `json:"facts"`
	Observed *time.Time     `json:"observed,omitempty"`
	Fields   []engine.Field `json:"fields"`
}
type EngineCoverage struct {
	Rows       []EngineCoverageRow `json:"rows"`
	More       bool                `json:"more"`
	Generation int64               `json:"generation"`
	Enabled    bool                `json:"enabled"`
}

func (h *PlaybackHandler) registeredReceivers(ctx context.Context, user int) (map[string]string, error) {
	if h.StoreProvider == nil {
		return nil, nil
	}
	store, err := h.StoreProvider.ForUser(ctx, user)
	if err != nil {
		return nil, err
	}
	entries, err := listRegisteredDevices(ctx, store)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string)
	for _, e := range entries {
		names[e.DeviceID] = e.DeviceName
	}
	return names, nil
}

func (h *PlaybackHandler) PlaybackCoverage(ctx context.Context, offset int) (EngineCoverage, error) {
	store, ok := h.PolicyReader.(engineStore)
	if !ok {
		return EngineCoverage{}, errNoEngine
	}
	c, err := store.Engine(ctx, false)
	if err != nil {
		return EngineCoverage{}, err
	}
	rows, err := store.EngineRows(ctx, offset)
	if err != nil {
		return EngineCoverage{}, err
	}
	out := EngineCoverage{Generation: c.Generation, Enabled: c.Enabled, More: len(rows) > 50, Rows: []EngineCoverageRow{}}
	var account int
	var inventory map[string]string
	for _, row := range rows[:min(len(rows), 50)] {
		if account != row.Account {
			account = row.Account
			inventory, err = h.registeredReceivers(ctx, account)
			if err != nil {
				return EngineCoverage{}, err
			}
		}
		name, enrolled := inventory[row.Device]
		active := row.Registered && enrolled
		facts := engine.Normalize(account, row.Device, row.Facts.Type, row.Facts.Platform, "")
		fields := engine.Coverage(c, facts, row.Rule.LocalValues(), active)
		out.Rows = append(out.Rows, EngineCoverageRow{account, row.Name, name, row.Device, active, facts, row.Observed, fields})
	}
	return out, nil
}

// Pre-start reads never infer form factor or platform from a previous
// session. A receiver exception requires both login and inventory evidence.
func (h *PlaybackHandler) overlayPolicy(ctx context.Context, p playback.AdminPolicy, device, form, platform string, advice bool) (playback.AdminPolicy, error) {
	store, ok := h.PolicyReader.(engineStore)
	if !ok {
		return p, nil
	}
	c, err := store.Engine(ctx, true)
	if err != nil || !c.Enabled {
		return p, err
	}
	user := apimw.GetUserID(ctx)
	if advice && device == "" && p.Registered {
		device, err = store.EngineReceiver(ctx, user, apimw.LoginSessionID(ctx))
		if err != nil {
			return p, err
		}
	}
	if device != "" && p.Registered {
		inventory, err := h.registeredReceivers(ctx, user)
		if err != nil {
			return p, err
		}
		if _, found := inventory[device]; !found {
			device = ""
		}
	} else {
		device = ""
	}
	f := engine.Normalize(user, device, form, platform, string(streamlocation.FromContext(ctx)))
	return p.ApplyEngine(c, f), nil
}

func (h *PlaybackHandler) PlaybackOptions(ctx context.Context, q engine.Lookup) (engine.Options, error) {
	store, ok := h.PolicyReader.(interface {
		PlaybackOptions(context.Context, engine.Lookup) (engine.Options, error)
	})
	if !ok {
		return engine.Options{}, errNoEngine
	}
	return store.PlaybackOptions(ctx, q)
}
