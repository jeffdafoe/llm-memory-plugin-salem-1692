package pg

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSeedLetsAFreshDatabaseLoad checks migrations/seed.sql, which deploy.yml
// loads after schema.sql on a new database. Without its world_state row the
// engine stops at boot, so a new install never came up (LLM-1470). The other
// integration tests insert their own row and did not show it.
func TestSeedLetsAFreshDatabaseLoad(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	if _, err := LoadWorld(ctx, repo, true); err == nil {
		t.Fatal("LoadWorld succeeded without the seed: seed.sql is not needed any more, or this test's fixture loads it")
	}

	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(filepath.Join(dir, "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// schema.sql leaves the search_path empty for the seed that follows it. SET
	// LOCAL keeps that inside the transaction, so the pool's connection goes back
	// with its normal path.
	tx, err := f.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Rollback after a Commit does nothing, so this only acts on a failure.
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET LOCAL search_path TO ''"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(seed)); err != nil {
		t.Fatalf("apply seed.sql: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	// true is what the engine's main uses: no part of the world may be missing.
	if _, err := LoadWorld(ctx, repo, true); err != nil {
		t.Fatalf("LoadWorld after the seed: %v", err)
	}
}
