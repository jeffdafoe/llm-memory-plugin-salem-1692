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

	// The props exist on their own first: with no Tavern to convert, the up
	// leaves them where they stand.
	type prop struct {
		id         string
		oldX, oldY float64
		newX, newY float64
	}
	props := []prop{
		{torch, 1540.62536621094, 682.675659179688, 1488, 720},
		{board, 1634.90148925781, 649.563354492188, 1712, 656},
		{crate, 1661.84375, 461.835266113281, 1716, 462},
	}
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Black House (Medium)', 'structure')`, oldArt)
	for _, p := range props {
		exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ($1, $2, $3, $4)`, p.id, p.oldX, p.oldY, oldArt)
	}
	run(up, "up with no Tavern")
	for _, p := range props {
		if x, y := at(p.id); x != p.oldX || y != p.oldY {
			t.Errorf("no Tavern: %s moved to (%v, %v)", p.id, x, y)
		}
	}
	// A prop that happens to stand where the up would put it: with no Tavern
	// converted, neither the down nor the up touches it.
	exec(`UPDATE village_object SET x = $2, y = $3 WHERE id = $1`, torch, props[0].newX, props[0].newY)
	run(down, "down with no Tavern")
	run(up, "up again with no Tavern")
	if x, y := at(torch); x != props[0].newX || y != props[0].newY {
		t.Errorf("no Tavern: the down/up moved the torch to (%v, %v), want it left at (%v, %v)", x, y, props[0].newX, props[0].newY)
	}
	exec(`UPDATE village_object SET x = $2, y = $3 WHERE id = $1`, torch, props[0].oldX, props[0].oldY)

	// The live world before LLM-1224: the Tavern in the Black House, lit.
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, loiter_offset_x, loiter_offset_y, tags)
	      VALUES ($1, 1503.38696289062, 635.536071777344, $2, 'lit', -3, 1, '{business,lodging,tavern,hearth}')`, tavern, oldArt)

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
		for _, p := range props {
			if x, y := at(p.id); x != p.newX || y != p.newY {
				t.Errorf("pass %d: %s at (%v, %v), want (%v, %v)", pass, p.id, x, y, p.newX, p.newY)
			}
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, tavernArt); n != 2 {
			t.Errorf("pass %d: %d Tavern state tags, want day-active and night-active", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, tavernArt); n != 1 {
			t.Errorf("pass %d: %d debris slots, want 1", pass, n)
		}
	}

	// Down with a second placement in the Tavern art refuses, and changes nothing.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1224-4000-8000-000000000001', 0, 0, $1)`, tavernArt)
	if _, err := f.Pool.Exec(ctx, down); err == nil || !strings.Contains(err.Error(), "another placement stands in the Tavern art") {
		t.Errorf("down with a second Tavern placement: err = %v, want the refusal", err)
	}
	if x, _ := at(torch); x != 1488 {
		t.Errorf("refused down moved the torch to x %v", x)
	}
	exec(`DELETE FROM village_object WHERE id = '11111111-1224-4000-8000-000000000001'`)

	// A prop moved in the editor since stays where it was put; the rest go back.
	exec(`UPDATE village_object SET x = 1800, y = 700 WHERE id = $1`, crate)
	run(down, "down")
	var asset string
	var lx, ly int
	if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, loiter_offset_x, loiter_offset_y FROM village_object WHERE id = $1`, tavern).Scan(&asset, &lx, &ly); err != nil {
		t.Fatalf("read the Tavern: %v", err)
	}
	if x, y := at(tavern); asset != oldArt || x != 1503.38696289062 || y != 635.536071777344 || lx != -3 || ly != 1 {
		t.Errorf("down: the Tavern stands in %s at (%v, %v), waits at (%d, %d); want the Black House where it stood, (-3, 1)", asset, x, y, lx, ly)
	}
	for _, p := range props[:2] {
		if x, y := at(p.id); x != p.oldX || y != p.oldY {
			t.Errorf("down: %s at (%v, %v), want where it stood", p.id, x, y)
		}
	}
	if x, y := at(crate); x != 1800 || y != 700 {
		t.Errorf("down: the crate moved since went to (%v, %v), want it left at (1800, 700)", x, y)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, tavernArt); n != 0 {
		t.Errorf("down left the Tavern asset")
	}

	// A prop somewhere nobody checked stops the up.
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "neither where it stood") {
		t.Errorf("up with the crate moved: err = %v, want the refusal", err)
	}
	// The refusal rolled back the whole up: the Tavern and the props it had
	// already moved are where they were.
	if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text FROM village_object WHERE id = $1`, tavern).Scan(&asset); err != nil {
		t.Fatalf("read the Tavern: %v", err)
	}
	if x, y := at(tavern); asset != oldArt || x != 1503.38696289062 || y != 635.536071777344 {
		t.Errorf("refused up: the Tavern stands in %s at (%v, %v), want the Black House where it stood", asset, x, y)
	}
	for _, p := range props[:2] {
		if x, y := at(p.id); x != p.oldX || y != p.oldY {
			t.Errorf("refused up: %s at (%v, %v), want where it stood", p.id, x, y)
		}
	}
	exec(`UPDATE village_object SET x = $2, y = $3 WHERE id = $1`, crate, props[2].oldX, props[2].oldY)

	// A Tavern placement standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, tavern)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "other than the Black House") {
		t.Errorf("up over a Tavern in other art: err = %v, want the refusal", err)
	}
}
