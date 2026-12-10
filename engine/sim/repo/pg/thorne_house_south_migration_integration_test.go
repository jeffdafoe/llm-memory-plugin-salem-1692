package pg

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestThorneHouseSouthMigration_Integration replays the LLM-1276 migration
// over the seeded Thorne Residence. The fixture migrates an EMPTY database,
// where neither the Blue House (Small) art nor the home exist, so without this
// the move, its guards and the down would ship untested.
func TestThorneHouseSouthMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1276-thorne-house-south_up.sql"), read("LLM-1276-thorne-house-south_down.sql")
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
		houseArt = "f77dcbcb-e869-4ede-80c6-62abb5726fdf"
		oldArt   = "83afc7c9-b201-495a-b9fe-239bdcd5b817"
		thorne   = "019d98b0-a5e5-7117-8a8e-9551e152eb33"
	)
	// Where the home stands, in which art, where its visitors wait (-99 stands
	// for no pin), and its state.
	type placed struct {
		asset  string
		x, y   float64
		lx, ly int
		state  string
	}
	old := placed{asset: oldArt, x: 872.858215332031, y: 1028.09057617188, lx: -99, ly: -99, state: "default"}
	// One tile west and two north of the old tile, at its centre: the new door
	// tile (1, 1) is the old one, (0, -1).
	moved := placed{asset: houseArt, x: 848, y: 976, lx: 0, ly: 2, state: "default"}
	home := func() placed {
		t.Helper()
		var p placed
		var lx, ly sql.NullInt32
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, thorne).
			Scan(&p.asset, &p.x, &p.y, &lx, &ly, &p.state); err != nil {
			t.Fatalf("read the Thorne Residence: %v", err)
		}
		p.lx, p.ly = -99, -99
		if lx.Valid {
			p.lx = int(lx.Int32)
		}
		if ly.Valid {
			p.ly = int(ly.Int32)
		}
		return p
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the home as it was.
	refused := func(sql, name, want string) {
		t.Helper()
		before := home()
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := home(); after != before {
			t.Errorf("%s: the refused run changed the home from %+v to %+v", name, before, after)
		}
	}

	// A fresh database (the fixture ran every up): no home, nothing to do,
	// either way.
	run(up, "up on a fresh database")
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM village_object WHERE asset_id = $1`, houseArt); n != 0 {
		t.Fatalf("fresh database: %d placements in House South (Small)", n)
	}

	// The live world before LLM-1276.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Blue House (Small)', 'structure')`, oldArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, entry_policy, display_name)
	      VALUES ($1, $2, $3, $4, $5, 'owner-only', 'Thorne Residence')`, thorne, old.x, old.y, old.asset, old.state)

	// Moved, pinned, a hair off or lit since the art was measured against the
	// village: the up refuses.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, thorne)
	refused(up, "up with the home moved", "is not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = 0, loiter_offset_y = 1 WHERE id = $1`, thorne, old.x)
	refused(up, "up with a pin set", "is not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = NULL, loiter_offset_y = NULL, y = y + 0.005 WHERE id = $1`, thorne)
	refused(up, "up with the home a hair off", "is not where it stood")
	exec(`UPDATE village_object SET y = $2, current_state = 'lit' WHERE id = $1`, thorne, old.y)
	refused(up, "up with the home lit on the old art", "is not where it stood")
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, thorne)
	if got := home(); got != old {
		t.Fatalf("the world before LLM-1276: %+v", got)
	}

	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := home(); got != moved {
			t.Errorf("pass %d: the home is %+v, want %+v", pass, got, moved)
		}
	}
	// The old asset stays in the catalog, unused.
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, oldArt); n != 1 {
		t.Errorf("the up removed the Blue House (Small) asset")
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit.
	exec(`UPDATE village_object SET y = 1008 WHERE id = $1`, thorne)
	refused(up, "rerun up with the home moved since", "stands in the new art but not where this put it")
	refused(down, "down with the home moved since", "was moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = 976, loiter_offset_y = 3 WHERE id = $1`, thorne)
	refused(down, "down with the pin edited since", "was moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = 2 WHERE id = $1`, thorne)

	// Set in the editor to a state of its own since the up: the down refuses
	// rather than drop that state, and the state row survives.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'glow', 'res://assets/structures/house_south_small.png', 0, 0, 256, 256, 1, 0)`, houseArt)
	exec(`UPDATE village_object SET current_state = 'glow' WHERE id = $1`, thorne)
	refused(down, "down with the home in an editor-added state", "shows a state other than default and lit")
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt); n != 1 {
		t.Errorf("the refused down removed the editor-added state (%d rows)", n)
	}
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, thorne)
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt)

	// With the Blue House (Small) gone from the catalog, the down refuses
	// rather than leave the home without art.
	exec(`DELETE FROM asset WHERE id = $1`, oldArt)
	refused(down, "down with the Blue House (Small) asset gone", "the Blue House (Small) asset is gone")
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Blue House (Small)', 'structure')`, oldArt)

	// Down at night puts the home back where it stood, in the Blue House's one
	// state, with no pin; House South (Small) stays for the other homes.
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id = $1`, thorne)
	run(down, "down")
	if got := home(); got != old {
		t.Errorf("down: the home is %+v, want %+v", got, old)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 1 {
		t.Errorf("down removed the House South (Small) asset")
	}

	// A home standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, thorne)
	refused(up, "up over a home in other art", "stands in art other than the Blue House (Small)")
	exec(`UPDATE village_object SET asset_id = $2 WHERE id = $1`, thorne, oldArt)

	// Without the House South (Small) asset, the up refuses.
	exec(`DELETE FROM asset_slot WHERE asset_id = $1`, houseArt)
	exec(`DELETE FROM asset_state_tag t USING asset_state s WHERE s.id = t.state_id AND s.asset_id = $1`, houseArt)
	exec(`DELETE FROM asset_state_light l USING asset_state s WHERE s.id = l.state_id AND s.asset_id = $1`, houseArt)
	exec(`DELETE FROM asset_state WHERE asset_id = $1`, houseArt)
	exec(`DELETE FROM asset WHERE id = $1`, houseArt)
	refused(up, "up without the House South (Small) asset", "the House South (Small) asset is missing")
}
