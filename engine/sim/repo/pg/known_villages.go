package pg

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// KnownVillagesRepo reads and writes known_village (LLM-1545): the names of the other
// villages, and what the signs say of the roads to them. Each checkpoint replaces the whole
// table, which has a handful of rows.
type KnownVillagesRepo struct {
	pool Pool
}

// LoadAll loads every village that this one knows, by id.
func (r *KnownVillagesRepo) LoadAll(ctx context.Context) (map[string]sim.KnownVillage, error) {
	rows, err := r.pool.Query(ctx, `SELECT village_id::text, name, road_open, no_road, road_changed_at, coordinator FROM known_village`)
	if err != nil {
		return nil, fmt.Errorf("pg known_villages LoadAll query: %w", err)
	}
	defer rows.Close()
	out := map[string]sim.KnownVillage{}
	for rows.Next() {
		var id string
		var v sim.KnownVillage
		var changedAt *time.Time // NULL: the signs never said anything else
		if err := rows.Scan(&id, &v.Name, &v.Open, &v.NoRoad, &changedAt, &v.Coordinator); err != nil {
			return nil, fmt.Errorf("pg known_villages LoadAll scan: %w", err)
		}
		v.ChangedAt = timeOrZero(changedAt)
		out[id] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pg known_villages LoadAll iter: %w", err)
	}
	return out, nil
}

// SaveSnapshot replaces the table's content inside the checkpoint Tx.
func (r *KnownVillagesRepo) SaveSnapshot(ctx context.Context, tx sim.Tx, villages map[string]sim.KnownVillage) error {
	if tx == nil {
		return fmt.Errorf("pg known_villages SaveSnapshot: nil tx")
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('known_village_snapshot'), 0)`); err != nil {
		return fmt.Errorf("pg known_villages SaveSnapshot: advisory lock: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM known_village`); err != nil {
		return fmt.Errorf("pg known_villages SaveSnapshot: delete: %w", err)
	}
	for _, id := range slices.Sorted(maps.Keys(villages)) {
		v := villages[id]
		var changedAt any
		if !v.ChangedAt.IsZero() {
			changedAt = v.ChangedAt
		}
		if _, err := tx.Exec(ctx, `INSERT INTO known_village (village_id, name, road_open, no_road, road_changed_at, coordinator) VALUES ($1::uuid, $2, $3, $4, $5, $6)`,
			id, v.Name, v.Open, v.NoRoad, changedAt, v.Coordinator); err != nil {
			return fmt.Errorf("pg known_villages SaveSnapshot: insert %s: %w", id, err)
		}
	}
	return nil
}
