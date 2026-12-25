package pg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// carts_migration_integration_test.go — LLM-1582: the one ox cart becomes a list of
// carts, and hitching posts stand in the village.

func runMigration(t *testing.T, f *integrationFixture, name string) {
	t.Helper()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, name+".sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Pool.Exec(t.Context(), string(b)); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// An ox cart on the road at the restart is carried over with its driver's walk.
func TestCartsMigration_CarriesTheOxCartOver(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	const amos = "019d0000-0000-7000-8000-000000001582"
	seedBuryingWorldState(t, f)
	runMigration(t, f, "LLM-1582-carts_down")
	for _, q := range []string{
		`UPDATE world_state SET ox_cart = '{"x": 12, "y": -30, "facing": "west", "wood": 3, "boards": 0}'`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y, move_destination)
		 VALUES ('` + amos + `', 'Amos', 'test-amos', 12, -30, '{"kind": "ox_cart", "x": 5, "y": 6}')`,
	} {
		if _, err := f.Pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // and once more, as a rerun
		runMigration(t, f, "LLM-1582-carts_up")
		var blob, walk []byte
		if err := f.Pool.QueryRow(ctx, `SELECT (SELECT carts FROM world_state LIMIT 1), move_destination FROM actor WHERE id = $1`, amos).Scan(&blob, &walk); err != nil {
			t.Fatal(err)
		}
		carts, err := decodeCarts(blob)
		if err != nil {
			t.Fatal(err)
		}
		c := carts["ox-cart"]
		if len(carts) != 1 || c == nil || c.Kind != sim.CartKindOx || c.At != (sim.VillageTile{X: 12, Y: -30}).Grid() || c.Facing != "west" || len(c.Load) != 1 || c.Load["wood"] != 3 {
			t.Errorf("carried over as %s", blob)
		}
		if dest, err := decodeMoveDestination(walk); err != nil || dest.Kind != sim.MoveDestinationCart || dest.CartID != "ox-cart" || *dest.Position != (sim.VillageTile{X: 5, Y: 6}).Grid() {
			t.Errorf("his walk is %s, %v", walk, err)
		}
	}
	// Without one there is none.
	runMigration(t, f, "LLM-1582-carts_down")
	if _, err := f.Pool.Exec(ctx, `UPDATE world_state SET ox_cart = NULL`); err != nil {
		t.Fatal(err)
	}
	runMigration(t, f, "LLM-1582-carts_up")
	if n := buryingCount(t, f, `SELECT count(*) FROM world_state WHERE carts IS NOT NULL`); n != 0 {
		t.Error("a cart out of nothing")
	}
}

func TestHitchingPostsMigration(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	const posts = `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name = '` + sim.HitchingPostAsset + `'`
	if n := buryingCount(t, f, posts); n != 0 {
		t.Fatalf("%d posts in a village without the buildings", n)
	}
	const house = "019d0000-0000-7000-8000-0000000015aa"
	if _, err := f.Pool.Exec(ctx, `INSERT INTO asset (id, name, category, anchor_x, anchor_y, is_obstacle) VALUES ($1, 'Test House', 'structure', 0.5, 0.9, true)`, house); err != nil {
		t.Fatal(err)
	}
	// The four as they stand in the village, but the Tavern has been moved far off, and
	// something else is where the store's post would be.
	for id, at := range map[string][2]float64{
		"019d98b1-5e4d-73fa-9fd3-21b119c37965": {2320, 80}, "019d98af-ac9b-7833-8e03-5a7015bb5b0c": {2288, 592},
		"019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9": {-1520, 656}, "019d79ef-d9df-7f74-b155-4b413d04c1bd": {1136, 400},
		"019d0000-0000-7000-8000-0000000015ab": {30*32 + 5, 17*32 + 5},
	} {
		if _, err := f.Pool.Exec(ctx, `INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, snapshot_gen) VALUES ($1, $2, $3, $4, '', 'open', 7)`, id, at[0], at[1], house); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		runMigration(t, f, "LLM-1582b-hitching-posts_up")
		if n := buryingCount(t, f, posts); n != 2 {
			t.Errorf("%d posts, want those at the mill and the Inn", n)
		}
	}
	if n := buryingCount(t, f, posts+` AND o.display_name = '' AND o.snapshot_gen = 7 AND (floor(o.x / 32), floor(o.y / 32)) IN ((75, 8), (67, 23))`); n != 2 {
		t.Errorf("%d of them stand where they should, to be kept by the first save", n)
	}
	runMigration(t, f, "LLM-1582b-hitching-posts_down")
	if n := buryingCount(t, f, posts); n != 0 {
		t.Errorf("%d posts left after the way back", n)
	}
}
