package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTavernBuildingMigration_Integration replays the LLM-1224 migration over
// a seeded Tavern placement and the props round it. The fixture migrates an
// EMPTY database, where neither the Black House art nor the Tavern placement
// exists, so without this the repoint, the prop moves and the down would ship
// untested.
func TestTavernBuildingMigration_Integration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}
	up, down := read("LLM-1224-tavern-building_up.sql"), read("LLM-1224-tavern-building_down.sql")
	run := func(sql, name string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("run %s: %v", name, err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", strings.Join(strings.Fields(sql)[0:3], " "), err)
		}
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := f.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	const (
		tavernArt = "c0931ece-b4ae-4e51-9ba8-a095b7687300"
		oldArt    = "b967fd3a-05ca-46e1-a84b-ea8226b72b6b"
		tavern    = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
		torch     = "019d9d15-a920-711b-a921-b561807542d2"
		board     = "019da70b-75c7-75e2-8511-c88c30fb7853"
		crate     = "620d0bf0-006a-4099-b136-a10b49eb2cb6"
	)
	at := func(id string) (x, y float64) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, `SELECT x, y FROM village_object WHERE id = $1`, id).Scan(&x, &y); err != nil {
			t.Fatalf("position of %s: %v", id, err)
		}
		return x, y
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, tavernArt); n != 2 {
		t.Fatalf("fresh database: %d Tavern states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, tavernArt); n != 0 {
		t.Fatalf("down left the Tavern asset")
	}

	// The live world before LLM-1224: the Tavern in the Black House, lit, the
	// three props where they stood.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Black House (Medium)', 'structure')`, oldArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, loiter_offset_x, loiter_offset_y, tags)
	      VALUES ($1, 1503.38696289062, 635.536071777344, $2, 'lit', -3, 1, '{business,lodging,tavern,hearth}')`, tavern, oldArt)
	for _, p := range []struct {
		id   string
		x, y float64
	}{{torch, 1540.62536621094, 682.675659179688}, {board, 1634.90148925781, 649.563354492188}, {crate, 1661.84375, 461.835266113281}} {
		exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ($1, $2, $3, $4)`, p.id, p.x, p.y, oldArt)
	}

	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		var asset string
		var lx, ly int
		var state string
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, tavern).
			Scan(&asset, &lx, &ly, &state); err != nil {
			t.Fatalf("read the Tavern: %v", err)
		}
		if x, y := at(tavern); asset != tavernArt || x != 1520 || y != 656 || lx != -4 || ly != 1 || state != "lit" {
			t.Errorf("pass %d: the Tavern stands in %s at (%v, %v), waits at (%d, %d), shows %s; want the new art at (1520, 656), (-4, 1), still lit",
				pass, asset, x, y, lx, ly, state)
		}
		for id, want := range map[string][2]float64{torch: {1488, 720}, board: {1712, 656}, crate: {1716, 462}} {
			if x, y := at(id); x != want[0] || y != want[1] {
				t.Errorf("pass %d: %s at (%v, %v), want %v", pass, id, x, y, want)
			}
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, tavernArt); n != 2 {
			t.Errorf("pass %d: %d Tavern state tags, want day-active and night-active", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, tavernArt); n != 1 {
			t.Errorf("pass %d: %d debris slots, want 1", pass, n)
		}
	}

	// Down puts it all back.
	run(down, "down")
	var asset string
	if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text FROM village_object WHERE id = $1`, tavern).Scan(&asset); err != nil {
		t.Fatalf("read the Tavern: %v", err)
	}
	if x, y := at(tavern); asset != oldArt || x != 1503.38696289062 || y != 635.536071777344 {
		t.Errorf("down: the Tavern stands in %s at (%v, %v), want the Black House where it stood", asset, x, y)
	}
	if x, y := at(torch); x != 1540.62536621094 || y != 682.675659179688 {
		t.Errorf("down: torch at (%v, %v), want where it stood", x, y)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, tavernArt); n != 0 {
		t.Errorf("down left the Tavern asset")
	}

	// A Tavern placement standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, tavern)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "other than the Black House") {
		t.Errorf("up over a Tavern in other art: err = %v, want the refusal", err)
	}
}
