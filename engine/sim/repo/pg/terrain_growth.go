package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// growthsKept is how many growths can be taken back, the last one first. Each keeps the
// whole land from before it.
const growthsKept = 5

// Grow stores land that has grown, and what it was before (LLM-1611). All or nothing.
func (r *TerrainRepo) Grow(ctx context.Context, before, grown *sim.Terrain, username string) error {
	return r.inTx(ctx, "Grow", func(tx pgx.Tx) error {
		corner := before.Tile(0).Village()
		if _, err := tx.Exec(ctx, `
			INSERT INTO village_terrain_growth (grown_by, corner_x, corner_y, width, height, data)
			VALUES ($1, $2, $3, $4, $5, $6)`, username, corner.X, corner.Y, before.W, before.H, before.Data); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM village_terrain_growth
			 WHERE id NOT IN (SELECT id FROM village_terrain_growth ORDER BY id DESC LIMIT $1)`, growthsKept); err != nil {
			return err
		}
		return saveTerrain(ctx, tx, grown, username)
	})
}

// LastGrowth is the growth that can be taken back, or nil.
func (r *TerrainRepo) LastGrowth(ctx context.Context) (*sim.LandGrowth, error) {
	g := sim.LandGrowth{Before: &sim.Terrain{}}
	var corner sim.VillageTile
	err := r.pool.QueryRow(ctx, `
		SELECT id, grown_at, grown_by, corner_x, corner_y, width, height, data
		  FROM village_terrain_growth ORDER BY id DESC LIMIT 1`).
		Scan(&g.ID, &g.At, &g.By, &corner.X, &corner.Y, &g.Before.W, &g.Before.H, &g.Before.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("pg terrain LastGrowth: %w", err)
	}
	g.Before.X, g.Before.Y = corner.Grid().X, corner.Grid().Y
	if !g.Before.Whole() {
		return nil, fmt.Errorf("pg terrain LastGrowth: %d tiles, want %d x %d", len(g.Before.Data), g.Before.W, g.Before.H)
	}
	return &g, nil
}

// TakeBack stores the land without its last growth, and forgets that growth. All or nothing.
func (r *TerrainRepo) TakeBack(ctx context.Context, growth int64, small *sim.Terrain, username string) error {
	return r.inTx(ctx, "TakeBack", func(tx pgx.Tx) error {
		done, err := tx.Exec(ctx, `DELETE FROM village_terrain_growth WHERE id = $1`, growth)
		if err != nil {
			return err
		}
		if done.RowsAffected() != 1 {
			return fmt.Errorf("growth %d is not there", growth)
		}
		return saveTerrain(ctx, tx, small, username)
	})
}

func (r *TerrainRepo) inTx(ctx context.Context, what string, do func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pg terrain %s: %w", what, err)
	}
	// After a commit this does nothing.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := do(tx); err != nil {
		return fmt.Errorf("pg terrain %s: %w", what, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("pg terrain %s: commit: %w", what, err)
	}
	return nil
}
