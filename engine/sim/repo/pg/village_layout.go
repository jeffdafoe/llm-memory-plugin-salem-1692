package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagegen"
)

// village_layout.go — gives a new install a village of its own (LLM-1489).
//
// A village that people live in must never be laid out again, so the setting row
// below is what allows it. The starter village carries the row as "starter"; the
// layout replaces that with its seed. A village without the row, such as one that
// was there before this existed, is refused.
//
// The engine settles the village before it loads it (SettleVillage), so a starter
// village that an engine has once started on keeps its layout, whether or not it was
// ever laid out. The two take the same row lock: an engine that starts during a
// layout waits for it and then loads the new map.
//
// The seed fixes where everything stands. The database gives added bridges their ids,
// so those differ from one install to the next.

const (
	villageLayoutSetting = "village_layout"
	villageLayoutStarter = "starter"
	villageLayoutSettled = "as shipped"
)

// SettleVillage ends the time in which the village may be laid out. The engine
// calls it at every start, before it loads the world.
func SettleVillage(ctx context.Context, pool Pool) error {
	if _, err := pool.Exec(ctx, `UPDATE setting SET value = $2 WHERE key = $1 AND value = $3`,
		villageLayoutSetting, villageLayoutSettled, villageLayoutStarter); err != nil {
		return fmt.Errorf("settle the village: %w", err)
	}
	return nil
}

// ErrNotStarterVillage — the database does not hold an untouched starter village.
var ErrNotStarterVillage = errors.New("this is not a new starter village, so it is left as it is")

// LayVillageOut lays the starter village out by seed and saves it, all in one
// transaction.
func LayVillageOut(ctx context.Context, pool Pool, seed uint64) (*villagegen.Layout, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("village layout: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockStarterVillage(ctx, tx); err != nil {
		return nil, err
	}

	m, err := loadVillageMap(ctx, tx)
	if err != nil {
		return nil, err
	}
	layout, err := villagegen.Generate(m, seed)
	if err != nil {
		return nil, err
	}
	if err := saveVillageLayout(ctx, tx, layout); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE setting SET value = $2 WHERE key = $1`,
		villageLayoutSetting, fmt.Sprintf("seed %d", seed)); err != nil {
		return nil, fmt.Errorf("village layout: save %s: %w", villageLayoutSetting, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("village layout: commit: %w", err)
	}
	return layout, nil
}

// lockStarterVillage fails with ErrNotStarterVillage unless this is a starter village
// that no engine has started on and that has no layout yet. An engine that starts
// waits until the transaction ends.
func lockStarterVillage(ctx context.Context, tx pgx.Tx) error {
	var state string
	err := tx.QueryRow(ctx, `SELECT COALESCE(value, '') FROM setting WHERE key = $1 FOR UPDATE`, villageLayoutSetting).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotStarterVillage
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", villageLayoutSetting, err)
	}
	if state != villageLayoutStarter {
		return fmt.Errorf("%w (%s is %q)", ErrNotStarterVillage, villageLayoutSetting, state)
	}
	return nil
}

func loadVillageMap(ctx context.Context, tx pgx.Tx) (villagegen.Map, error) {
	var m villagegen.Map
	var err error
	if m.Terrain, err = NewTerrainRepo(tx).Load(ctx); err != nil {
		return m, err
	}
	if m.Assets, err = NewAssetsRepo(tx).LoadAll(ctx); err != nil {
		return m, err
	}
	if m.Objects, err = NewVillageObjectsRepo(tx).LoadAll(ctx); err != nil {
		return m, err
	}
	m.Actors, err = NewActorsRepo(tx).LoadAll(ctx)
	return m, err
}

func saveVillageLayout(ctx context.Context, tx pgx.Tx, l *villagegen.Layout) error {
	batch := &pgx.Batch{}
	one := func(sql string, args ...any) {
		batch.Queue(sql, args...).Exec(func(ct pgconn.CommandTag) error {
			if ct.RowsAffected() != 1 {
				return fmt.Errorf("%d rows changed, want 1: %s %v", ct.RowsAffected(), sql, args[0])
			}
			return nil
		})
	}
	one(`UPDATE village_terrain SET data = $1, updated_by = 'village-layout', updated_at = now() WHERE id = 1`, l.Terrain.Data)
	for id, pos := range l.Objects {
		one(`UPDATE village_object SET x = $2, y = $3 WHERE id = $1::uuid`, string(id), pos.X, pos.Y)
	}
	for _, id := range l.Removed {
		one(`DELETE FROM village_object WHERE id = $1::uuid`, string(id))
	}
	for _, pos := range l.NewBridges {
		one(`
INSERT INTO village_object (asset_id, current_state, x, y, placed_by, display_name, entry_policy, loiter_offset_x, loiter_offset_y, tags)
SELECT asset_id, current_state, $2, $3, placed_by, display_name, entry_policy, loiter_offset_x, loiter_offset_y, tags
  FROM village_object WHERE id = $1::uuid`, string(l.BridgeLike), pos.X, pos.Y)
	}
	for id, pos := range l.Actors {
		at := pos.Village()
		one(`UPDATE actor SET current_x = $2, current_y = $3 WHERE id = $1::uuid`, string(id), at.X, at.Y)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("village layout: save: %w", err)
	}
	return nil
}
