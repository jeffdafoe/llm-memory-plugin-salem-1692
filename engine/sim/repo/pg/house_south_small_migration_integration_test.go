package pg

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestHouseSouthSmallMigration_Integration replays the LLM-1275 migration over
// the three seeded homes. The fixture migrates an EMPTY database, where
// neither the Red House (Small) art nor the homes exist, so without this the
// repoint, its guards and the down would ship untested.
func TestHouseSouthSmallMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1275-house-south-small_up.sql"), read("LLM-1275-house-south-small_down.sql")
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
		oldArt   = "b24c6666-0830-481d-b502-be827f0c36c2"
		fox      = "019da653-985d-7d6b-886f-6520b275655e"
		ellis    = "019d9dd1-4246-7e87-bb4f-9755d3165aa2"
		marsh    = "019d9dd2-4562-7403-8b2c-177bedbcaa8f"
	)
	// Where a home stands, in which art, where its visitors wait (the old
	// placements had no pin: -99 stands for none), and its state.
	type placed struct {
		asset  string
		x, y   float64
		lx, ly int
		state  string
	}
	ids := []string{fox, ellis, marsh}
	old := []placed{
		{asset: oldArt, x: 1030.88745117188, y: -569.135314941406, lx: -99, ly: -99, state: "default"},
		{asset: oldArt, x: -163.095458984375, y: -2054.87036132812, lx: -99, ly: -99, state: "default"},
		{asset: oldArt, x: 1463.68237304688, y: -2087.50634765625, lx: -99, ly: -99, state: "default"},
	}
	// One tile west and two north of the old tile, at its centre: the new
	// door tile (1, 1) is the old one, (0, -1).
	moved := []placed{
		{asset: houseArt, x: 1008, y: -624, lx: 0, ly: 2, state: "default"},
		{asset: houseArt, x: -208, y: -2128, lx: 0, ly: 2, state: "default"},
		{asset: houseArt, x: 1424, y: -2160, lx: 0, ly: 2, state: "default"},
	}
	home := func(id string) placed {
		t.Helper()
		var p placed
		var lx, ly sql.NullInt32
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, id).
			Scan(&p.asset, &p.x, &p.y, &lx, &ly, &p.state); err != nil {
			t.Fatalf("read home %s: %v", id, err)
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
	all := func() []placed {
		t.Helper()
		out := make([]placed, len(ids))
		for i, id := range ids {
			out[i] = home(id)
		}
		return out
	}
	seed := func(id string, p placed) {
		t.Helper()
		exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, entry_policy, display_name)
		      VALUES ($1, $2, $3, $4, $5, 'owner-only', 'Home')`, id, p.x, p.y, p.asset, p.state)
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the homes and the catalog's House South (Small) rows exactly as they were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, assets := all(), count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt)
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := all(); !reflect.DeepEqual(after, before) {
			t.Errorf("%s: the refused run changed the homes from %+v to %+v", name, before, after)
		}
		if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != assets {
			t.Errorf("%s: the refused run changed the House South (Small) asset rows (%d -> %d)", name, assets, n)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, houseArt); n != 2 {
		t.Fatalf("fresh database: %d House South (Small) states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Fatalf("down left the House South (Small) asset")
	}

	// A database with only one of the homes: the up converts it and does not
	// need the others; the down puts it back.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Red House (Small)', 'structure')`, oldArt)
	seed(marsh, old[2])
	run(up, "up with only the Marsh Residence")
	if got := home(marsh); got != moved[2] {
		t.Errorf("only the Marsh Residence: it is %+v, want %+v", got, moved[2])
	}
	run(down, "down with only the Marsh Residence")
	if got := home(marsh); got != old[2] {
		t.Errorf("only the Marsh Residence: the down left it %+v, want %+v", got, old[2])
	}

	// The live world before LLM-1275: all three homes in the Red House
	// (Small), with no pin.
	seed(fox, old[0])
	seed(ellis, old[1])
	if got := all(); !reflect.DeepEqual(got, old) {
		t.Fatalf("the world before LLM-1275: %+v", got)
	}

	// Any home moved, pinned, a hair off or lit since the art was measured
	// against the village: the up refuses and changes none, even when the
	// others were already converted earlier in the same run.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, marsh)
	refused(up, "up with the Marsh Residence moved", "Marsh Residence is not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = 0, loiter_offset_y = 1 WHERE id = $1`, marsh, old[2].x)
	refused(up, "up with a pin set", "Marsh Residence is not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = NULL, loiter_offset_y = NULL WHERE id = $1`, marsh)
	exec(`UPDATE village_object SET x = x + 0.005 WHERE id = $1`, marsh)
	refused(up, "up with the Marsh Residence a hair off", "Marsh Residence is not where it stood")
	exec(`UPDATE village_object SET x = $2, current_state = 'lit' WHERE id = $1`, marsh, old[2].x)
	refused(up, "up with the Marsh Residence lit on the old art", "Marsh Residence is not where it stood")
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, marsh)
	exec(`UPDATE village_object SET y = y - 32 WHERE id = $1`, fox)
	refused(up, "up with the Fox Residence moved", "Fox Residence is not where it stood")
	exec(`UPDATE village_object SET y = $2 WHERE id = $1`, fox, old[0].y)

	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := all(); !reflect.DeepEqual(got, moved) {
			t.Errorf("pass %d: the homes are %+v, want %+v", pass, got, moved)
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, houseArt); n != 2 {
			t.Errorf("pass %d: %d House South (Small) state tags, want day-active and night-active", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1 AND s.state = 'lit'`, houseArt); n != 1 {
			t.Errorf("pass %d: %d lights on the lit state, want 1", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, houseArt); n != 1 {
			t.Errorf("pass %d: %d debris slots, want 1", pass, n)
		}
	}
	// The old asset stays in the catalog, unused.
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, oldArt); n != 1 {
		t.Errorf("the up removed the Red House (Small) asset")
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit, and the down moves no home.
	exec(`UPDATE village_object SET y = -2096 WHERE id = $1`, ellis)
	refused(up, "rerun up with the Ellis Residence moved since", "Ellis Residence stands in the new art but not where this put it")
	refused(down, "down with the Ellis Residence moved since", "Ellis Residence was moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = -2128, loiter_offset_y = 3 WHERE id = $1`, ellis)
	refused(down, "down with the pin edited since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = 2 WHERE id = $1`, ellis)

	// A rerun with a fourth placement in the art showing a state of its own
	// (an editor-added one): the up refuses rather than prune that state from
	// under it, and both the placement and the state row survive.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'glow', 'res://assets/structures/house_south_small.png', 0, 0, 256, 256, 1, 0)`, houseArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('11111111-1275-4000-8000-000000000002', 0, 0, $1, 'glow')`, houseArt)
	refused(up, "rerun up with a fourth placement in an editor-added state", "shows a state other than default and lit")
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt); n != 1 {
		t.Errorf("the refused rerun removed the editor-added state (%d rows)", n)
	}
	if n := count(`SELECT count(*) FROM village_object WHERE id = '11111111-1275-4000-8000-000000000002' AND asset_id = $1 AND current_state = 'glow'`, houseArt); n != 1 {
		t.Errorf("the refused rerun changed the fourth placement")
	}
	exec(`DELETE FROM village_object WHERE id = '11111111-1275-4000-8000-000000000002'`)
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt)

	// With the Red House (Small) gone from the catalog, the down refuses
	// rather than leave the homes without art, and leaves the homes and the
	// House South (Small) rows as they are.
	catalog := func() string {
		t.Helper()
		var out string
		if err := f.Pool.QueryRow(ctx, `SELECT concat_ws(' | ',
			(SELECT row(a.*)::text FROM asset a WHERE a.id = $1),
			(SELECT string_agg(row(s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)::text, ', ' ORDER BY s.state) FROM asset_state s WHERE s.asset_id = $1),
			(SELECT string_agg(row(l.*)::text, ', ') FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1),
			(SELECT string_agg(row(t.*)::text, ', ' ORDER BY t.tag) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = $1),
			(SELECT string_agg(row(sl.slot_name, sl.offset_x, sl.offset_y)::text, ', ') FROM asset_slot sl WHERE sl.asset_id = $1))`, houseArt).Scan(&out); err != nil {
			t.Fatalf("read the House South (Small) catalog rows: %v", err)
		}
		return out
	}
	exec(`DELETE FROM asset WHERE id = $1`, oldArt)
	rows := catalog()
	refused(down, "down with the Red House (Small) asset gone", "the Red House (Small) asset is gone")
	if got := catalog(); got != rows {
		t.Errorf("the refused down changed the House South (Small) catalog rows:\n got %s\nwant %s", got, rows)
	}
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Red House (Small)', 'structure')`, oldArt)

	// Down with a fourth placement in the House South (Small) art refuses.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1275-4000-8000-000000000001', 0, 0, $1)`, houseArt)
	refused(down, "down with a fourth House South (Small) placement", "another placement stands in the House South (Small) art")
	exec(`DELETE FROM village_object WHERE id = '11111111-1275-4000-8000-000000000001'`)

	// Down at night puts every home back where it stood, in the Red House's
	// one state, with no pin.
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id IN ($1, $2, $3)`, fox, ellis, marsh)
	run(down, "down")
	if got := all(); !reflect.DeepEqual(got, old) {
		t.Errorf("down: the homes are %+v, want %+v", got, old)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Errorf("down left the House South (Small) asset")
	}

	// A home standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, fox)
	refused(up, "up over a home in other art", "Fox Residence placement stands in art other than the Red House (Small)")
}
