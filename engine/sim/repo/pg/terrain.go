package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TerrainRepo reads the singleton village_terrain blob (id=1). Reference
// state with no checkpoint path: a save of painted land in the editor writes it
// with Save.
type TerrainRepo struct {
	pool Pool
}

// NewTerrainRepo constructs a TerrainRepo against the given pool. Normal
// wiring path is pg.NewRepository.
func NewTerrainRepo(pool Pool) *TerrainRepo {
	return &TerrainRepo{pool: pool}
}

// loadTerrainSQL reads the singleton row. id=1 is enforced by the
// single_terrain CHECK constraint.
const loadTerrainSQL = `SELECT corner_x, corner_y, width, height, data FROM village_terrain WHERE id = 1`

// Load reads the village_terrain singleton. Returns (nil, nil) when no
// row exists — matches the mem repo contract and v1's HTTP 404 + client
// procedural-fallback behavior (LoadWorld tolerates a nil terrain).
//
// A row that IS present but whose blob has another length than its size
// says, or whose size no village can have, is a hard error: returning it
// would silently corrupt pathfinding rather than fail loudly. Every size
// from one tile to sim.MaxMapTiles is good: it belongs to the village.
//
// Runs against the pool directly (no Tx) — read-only restart path, same
// posture as the other repos' LoadAll.
func (r *TerrainRepo) Load(ctx context.Context) (*sim.Terrain, error) {
	var (
		corner sim.VillageTile
		t      sim.Terrain
	)
	err := r.pool.QueryRow(ctx, loadTerrainSQL).Scan(&corner.X, &corner.Y, &t.W, &t.H, &t.Data)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("pg terrain Load: query: %w", err)
	}
	if err := t.CheckSize(); err != nil {
		return nil, fmt.Errorf("pg terrain Load: %w", err)
	}
	if !t.Whole() {
		return nil, fmt.Errorf("pg terrain Load: blob length %d != expected %d (%dx%d)", len(t.Data), t.Size(), t.W, t.H)
	}
	t.X, t.Y = corner.Grid().X, corner.Grid().Y
	return &t, nil
}

const saveTerrainSQL = `
INSERT INTO village_terrain (id, corner_x, corner_y, width, height, data, updated_by, updated_at)
VALUES (1, $1, $2, $3, $4, $5, $6, now())
ON CONFLICT (id) DO UPDATE SET corner_x = EXCLUDED.corner_x, corner_y = EXCLUDED.corner_y,
    width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`

// Save stores land that an admin painted (LLM-1489). The caller has validated it.
func (r *TerrainRepo) Save(ctx context.Context, t *sim.Terrain, username string) error {
	if err := saveTerrain(ctx, r.pool, t, username); err != nil {
		return fmt.Errorf("pg terrain Save: %w", err)
	}
	return nil
}

// saveTerrain writes the land through a pool or a transaction.
func saveTerrain(ctx context.Context, db interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, t *sim.Terrain, username string) error {
	corner := t.Tile(0).Village()
	_, err := db.Exec(ctx, saveTerrainSQL, corner.X, corner.Y, t.W, t.H, t.Data, username)
	return err
}
