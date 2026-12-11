package pg

import (
	"context"
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHouseNorthSmallMigration_Integration replays the LLM-1292 migration over
// the seeded Ward Residence. The fixture migrates an EMPTY database, where
// neither the Blue House (Tiny) art nor the home exists, so without this the
// repoint, its guards and the down would ship untested.
func TestHouseNorthSmallMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1292-house-north-small_up.sql"), read("LLM-1292-house-north-small_down.sql")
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
		houseArt = "177028b2-e591-4725-9d6d-e321c9f8d589"
		oldArt   = "320aa093-17d4-4ef6-92cd-388de49243cc"
		ward     = "019dbcdb-4004-7991-9387-5b4cbf026eb0"
	)
	// Where the home stands, in which art, where its visitors wait (-99 stands
	// for no pin), and its state.
	type placed struct {
		asset  string
		x, y   float64
		lx, ly int
		state  string
	}
	old := placed{asset: oldArt, x: 112.760131835938, y: -13.490478515625, lx: -99, ly: -99, state: "default"}
	// One tile west and four north of the old tile, at its centre: the new
	// door tile (1, -4) is the old one, (0, -8).
	moved := placed{asset: houseArt, x: 80, y: -144, lx: 3, ly: -1, state: "default"}
	// The door tile from each placement, worked out as the engine does
	// (WorldPos.Tile: floor of world / 32; the pad cancels): anchor tile plus
	// the asset's door offset. The move keeps it where it was.
	doorTile := func(x, y float64, dx, dy int) [2]int {
		return [2]int{int(math.Floor(x/32)) + dx, int(math.Floor(y/32)) + dy}
	}
	if o, n := doorTile(old.x, old.y, 0, -8), doorTile(moved.x, moved.y, 1, -4); o != n {
		t.Fatalf("the move changes the door tile: %v on the Blue House (Tiny), %v on House North (Small)", o, n)
	}
	home := func() placed {
		t.Helper()
		var p placed
		var lx, ly sql.NullInt32
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, ward).
			Scan(&p.asset, &p.x, &p.y, &lx, &ly, &p.state); err != nil {
			t.Fatalf("read the Ward Residence: %v", err)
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
	// catalog is every House North (Small) catalog row, as text.
	catalog := func() string {
		t.Helper()
		var out string
		if err := f.Pool.QueryRow(ctx, `SELECT concat_ws(' | ',
			(SELECT row(a.*)::text FROM asset a WHERE a.id = $1),
			(SELECT string_agg(row(s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)::text, ', ' ORDER BY s.state) FROM asset_state s WHERE s.asset_id = $1),
			(SELECT string_agg(row(l.*)::text, ', ') FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1),
			(SELECT string_agg(row(t.*)::text, ', ' ORDER BY t.tag) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = $1),
			(SELECT string_agg(row(sl.slot_name, sl.offset_x, sl.offset_y)::text, ', ') FROM asset_slot sl WHERE sl.asset_id = $1))`, houseArt).Scan(&out); err != nil {
			t.Fatalf("read the House North (Small) catalog rows: %v", err)
		}
		return out
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the home and the catalog's House North (Small) rows exactly as they were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, rows := home(), catalog()
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := home(); after != before {
			t.Errorf("%s: the refused run changed the home from %+v to %+v", name, before, after)
		}
		if got := catalog(); got != rows {
			t.Errorf("%s: the refused run changed the House North (Small) catalog rows:\n got %s\nwant %s", name, got, rows)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, houseArt); n != 2 {
		t.Fatalf("fresh database: %d House North (Small) states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Fatalf("down left the House North (Small) asset")
	}

	// The live world before LLM-1292: the Ward Residence in the Blue House
	// (Tiny), with no pin.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Blue House (Tiny)', 'structure')`, oldArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, entry_policy, display_name)
	      VALUES ($1, $2, $3, $4, 'default', 'owner-only', 'Ward Residence')`, ward, old.x, old.y, oldArt)
	run(up, "up to seed the catalog rows")
	run(down, "down back to the world before")
	if got := home(); got != old {
		t.Fatalf("the world before LLM-1292: %+v, want %+v", got, old)
	}

	// The home moved, pinned, a hair off or lit since the art was measured
	// against the village: the up refuses and changes nothing.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, ward)
	refused(up, "up with the home moved", "Ward Residence is not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = 0, loiter_offset_y = 1 WHERE id = $1`, ward, old.x)
	refused(up, "up with a pin set", "Ward Residence is not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = NULL, loiter_offset_y = NULL WHERE id = $1`, ward)
	exec(`UPDATE village_object SET y = y + 0.005 WHERE id = $1`, ward)
	refused(up, "up with the home a hair off", "Ward Residence is not where it stood")
	exec(`UPDATE village_object SET y = $2, current_state = 'lit' WHERE id = $1`, ward, old.y)
	refused(up, "up with the home lit on the old art", "Ward Residence is not where it stood")
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, ward)

	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := home(); got != moved {
			t.Errorf("pass %d: the home is %+v, want %+v", pass, got, moved)
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, houseArt); n != 2 {
			t.Errorf("pass %d: %d House North (Small) state tags, want day-active and night-active", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1 AND s.state = 'lit'`, houseArt); n != 1 {
			t.Errorf("pass %d: %d lights on the lit state, want 1", pass, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id = $1 AND slot_name = 'debris'`, houseArt); n != 1 {
			t.Errorf("pass %d: %d debris slots, want 1", pass, n)
		}
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, oldArt); n != 1 {
		t.Errorf("the up removed the Blue House (Tiny) asset")
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit.
	exec(`UPDATE village_object SET y = -112 WHERE id = $1`, ward)
	refused(up, "rerun up with the home moved since", "Ward Residence stands in the new art but not where this put it")
	refused(down, "down with the home moved since", "Ward Residence was moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = -144, loiter_offset_y = 0 WHERE id = $1`, ward)
	refused(down, "down with the pin edited since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = -1 WHERE id = $1`, ward)

	// A rerun with a second placement in the art showing a state of its own
	// (an editor-added one): the up refuses rather than prune that state from
	// under it.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'glow', 'res://assets/structures/house_north_small.png', 0, 0, 192, 224, 1, 0)`, houseArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('11111111-1292-4000-8000-000000000002', 0, 0, $1, 'glow')`, houseArt)
	refused(up, "rerun up with a second placement in an editor-added state", "shows a state other than default and lit")
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt); n != 1 {
		t.Errorf("the refused rerun removed the editor-added state (%d rows)", n)
	}
	exec(`DELETE FROM village_object WHERE id = '11111111-1292-4000-8000-000000000002'`)
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt)

	// The home showing an editor-added state on the new art: the down refuses
	// rather than reset it and delete the state from under it.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'glow', 'res://assets/structures/house_north_small.png', 0, 0, 192, 224, 1, 0)`, houseArt)
	exec(`UPDATE village_object SET current_state = 'glow' WHERE id = $1`, ward)
	refused(down, "down with the home in an editor-added state", "Ward Residence shows a state other than default and lit")
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, ward)
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt)

	// With the Blue House (Tiny) gone from the catalog, the down refuses
	// rather than leave the home without art.
	exec(`DELETE FROM asset WHERE id = $1`, oldArt)
	refused(down, "down with the Blue House (Tiny) asset gone", "the Blue House (Tiny) asset is gone")
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Blue House (Tiny)', 'structure')`, oldArt)

	// Down with a second placement in the House North (Small) art refuses.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1292-4000-8000-000000000001', 0, 0, $1)`, houseArt)
	refused(down, "down with a second House North (Small) placement", "another placement stands in the House North (Small) art")
	exec(`DELETE FROM village_object WHERE id = '11111111-1292-4000-8000-000000000001'`)

	// Down at night puts the home back where it stood, in the Blue House's one
	// state, with no pin.
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id = $1`, ward)
	run(down, "down")
	if got := home(); got != old {
		t.Errorf("down: the home is %+v, want %+v", got, old)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Errorf("down left the House North (Small) asset")
	}

	// The home standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, ward)
	refused(up, "up over the home in other art", "Ward Residence placement stands in art other than the Blue House (Tiny)")
}
