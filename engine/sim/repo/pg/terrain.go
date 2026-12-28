package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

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
	return r.load(ctx, loadTerrainSQL)
}

// Settled is Load for the time after a write that gave an error. The database can still be
// busy with that write's commit, and Load would then give the land from before it. The
// write has the row locked until it is decided, so this waits for the lock, and gives an
// error when that takes longer than ctx allows. What it gives does not change any more.
//
// Without a row there is nothing to wait for, and the first land of a village can still be
// on its way. That is an error too.
func (r *TerrainRepo) Settled(ctx context.Context) (*sim.Terrain, error) {
	t, err := r.load(ctx, loadTerrainSQL+` FOR UPDATE`)
	if err == nil && t == nil {
		return nil, errors.New("pg terrain Settled: there is no land yet")
	}
	return t, err
}

func (r *TerrainRepo) load(ctx context.Context, query string) (*sim.Terrain, error) {
	var (
		corner sim.VillageTile
		t      sim.Terrain
	)
	err := r.pool.QueryRow(ctx, query).Scan(&corner.X, &corner.Y, &t.W, &t.H, &t.Data)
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
//
// A transaction for one statement, because of Settled: the commit goes out only when the
// row is locked. A statement alone could still take effect after Settled has looked.
func (r *TerrainRepo) Save(ctx context.Context, t *sim.Terrain, username string) error {
	return r.inTx(ctx, "Save", func(tx pgx.Tx) error { return saveTerrain(ctx, tx, t, username) })
}

func saveTerrain(ctx context.Context, tx pgx.Tx, t *sim.Terrain, username string) error {
	corner := t.Tile(0).Village()
	_, err := tx.Exec(ctx, saveTerrainSQL, corner.X, corner.Y, t.W, t.H, t.Data, username)
	return err
}
