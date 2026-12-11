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

// TestHouseWestMediumMigration_Integration replays the LLM-1278 migration over
// the four seeded homes and the tree by the Cole Residence's door. The fixture
// migrates an EMPTY database, where neither the Red House (Medium) art nor the
// homes exist, so without this the repoint, its guards and the down would ship
// untested.
func TestHouseWestMediumMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1278-house-west-medium_up.sql"), read("LLM-1278-house-west-medium_down.sql")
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
		houseArt = "79a9bd4f-71fe-4ab8-8898-542de79f870c"
		oldArt   = "300136f5-9cee-4379-84f6-be10c0d1a6ab"
		walker   = "019d9dd2-cb59-7887-ac76-1f24b3f24baa"
		james    = "019d9dd3-9a1a-7314-a4f8-417bdb148d0a"
		cole     = "f408836e-a2e2-4f7f-8528-ec40be681a17"
		scott    = "019d9dd1-f7f4-7a51-be78-eaf1393863f7"
		coleTree = "019da6e7-30a1-7c19-81e5-c0b9ae63ced4"
	)
	// Where a home stands, in which art, where its visitors wait (-99 stands
	// for no pin), and its state.
	type placed struct {
		asset  string
		x, y   float64
		lx, ly int
		state  string
	}
	ids := []string{walker, james, cole, scott}
	// The Cole Residence alone had a pin, (-2, 0).
	old := []placed{
		{asset: oldArt, x: 1581.67358398438, y: -859.536010742188, lx: -99, ly: -99, state: "default"},
		{asset: oldArt, x: -586.945434570312, y: -1741.06286621094, lx: -99, ly: -99, state: "default"},
		{asset: oldArt, x: -182.323425292969, y: -601.848999023438, lx: -2, ly: 0, state: "default"},
		{asset: oldArt, x: 961.590087890625, y: -2130.1845703125, lx: -99, ly: -99, state: "default"},
	}
	// Three tiles north of the old tile, at its centre: the new door tile
	// (-2, 1) is the old one, (-2, -2).
	moved := []placed{
		{asset: houseArt, x: 1584, y: -944, lx: -3, ly: 2, state: "default"},
		{asset: houseArt, x: -592, y: -1840, lx: -3, ly: 2, state: "default"},
		{asset: houseArt, x: -176, y: -688, lx: -3, ly: 2, state: "default"},
		{asset: houseArt, x: 976, y: -2224, lx: -3, ly: 2, state: "default"},
	}
	// The tree by the Cole Residence's door, before and after.
	type spot struct{ x, y float64 }
	treeOld, treeMoved := spot{-249.916015625, -687.807373046875}, spot{-304, -720}
	tree := func() spot {
		t.Helper()
		var p spot
		if err := f.Pool.QueryRow(ctx, `SELECT x, y FROM village_object WHERE id = $1`, coleTree).Scan(&p.x, &p.y); err != nil {
			t.Fatalf("read the tree: %v", err)
		}
		return p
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
		var lx, ly any
		if p.lx != -99 {
			lx, ly = p.lx, p.ly
		}
		exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, entry_policy, display_name, loiter_offset_x, loiter_offset_y)
		      VALUES ($1, $2, $3, $4, $5, 'owner-only', 'Home', $6, $7)`, id, p.x, p.y, p.asset, p.state, lx, ly)
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the homes, the tree (when seeded) and the catalog's House West (Medium)
	// rows exactly as they were.
	refused := func(sql, name, want string) {
		t.Helper()
		before, assets := all(), count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt)
		trees := count(`SELECT count(*) FROM village_object WHERE id = $1`, coleTree)
		var treeBefore spot
		if trees == 1 {
			treeBefore = tree()
		}
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, want)
		}
		if after := all(); !reflect.DeepEqual(after, before) {
			t.Errorf("%s: the refused run changed the homes from %+v to %+v", name, before, after)
		}
		if trees == 1 && tree() != treeBefore {
			t.Errorf("%s: the refused run moved the tree from %+v to %+v", name, treeBefore, tree())
		}
		if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != assets {
			t.Errorf("%s: the refused run changed the House West (Medium) asset rows (%d -> %d)", name, assets, n)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, houseArt); n != 2 {
		t.Fatalf("fresh database: %d House West (Medium) states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Fatalf("down left the House West (Medium) asset")
	}

	// The tree with no Cole Residence is in nobody's way: neither the up nor
	// the down moves it.
	exec(`INSERT INTO village_object (id, x, y, current_state) VALUES ($1, $2, $3, 'winter-snowy')`, coleTree, treeOld.x, treeOld.y)
	run(up, "up with only the tree")
	if got := tree(); got != treeOld {
		t.Errorf("only the tree: the up moved it to %+v", got)
	}
	run(down, "down with only the tree")
	if got := tree(); got != treeOld {
		t.Errorf("only the tree: the down moved it to %+v", got)
	}
	exec(`DELETE FROM village_object WHERE id = $1`, coleTree)

	// A database with only one of the homes: the up converts it and does not
	// need the others; the down puts it back.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Red House (Medium)', 'structure')`, oldArt)
	seed(cole, old[2])
	run(up, "up with only the Cole Residence")
	if got := home(cole); got != moved[2] {
		t.Errorf("only the Cole Residence: it is %+v, want %+v", got, moved[2])
	}
	run(down, "down with only the Cole Residence")
	if got := home(cole); got != old[2] {
		t.Errorf("only the Cole Residence: the down left it %+v, want %+v", got, old[2])
	}

	// The live world before LLM-1278: all four homes in the Red House
	// (Medium), the Cole Residence pinned, and the tree by its door.
	seed(walker, old[0])
	seed(james, old[1])
	seed(scott, old[3])
	exec(`INSERT INTO village_object (id, x, y, current_state) VALUES ($1, $2, $3, 'winter-snowy')`, coleTree, treeOld.x, treeOld.y)
	if got := all(); !reflect.DeepEqual(got, old) {
		t.Fatalf("the world before LLM-1278: %+v", got)
	}

	// Any home moved, pinned, a hair off or lit since the art was measured
	// against the village: the up refuses and changes none, even when the
	// others were already converted earlier in the same run.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, scott)
	refused(up, "up with the Scott Residence moved", "Scott Residence is not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = 0, loiter_offset_y = 1 WHERE id = $1`, scott, old[3].x)
	refused(up, "up with a pin set", "Scott Residence is not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = NULL, loiter_offset_y = NULL WHERE id = $1`, scott)
	exec(`UPDATE village_object SET x = x + 0.005 WHERE id = $1`, scott)
	refused(up, "up with the Scott Residence a hair off", "Scott Residence is not where it stood")
	exec(`UPDATE village_object SET x = $2, current_state = 'lit' WHERE id = $1`, scott, old[3].x)
	refused(up, "up with the Scott Residence lit on the old art", "Scott Residence is not where it stood")
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, scott)
	exec(`UPDATE village_object SET loiter_offset_x = NULL, loiter_offset_y = NULL WHERE id = $1`, cole)
	refused(up, "up with the Cole Residence's pin cleared", "Cole Residence is not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = -2, loiter_offset_y = 0 WHERE id = $1`, cole)
	exec(`UPDATE village_object SET y = y - 32 WHERE id = $1`, walker)
	refused(up, "up with the Walker Residence moved", "Walker Residence is not where it stood")
	exec(`UPDATE village_object SET y = $2 WHERE id = $1`, walker, old[0].y)
	exec(`UPDATE village_object SET x = x - 32 WHERE id = $1`, coleTree)
	refused(up, "up with the tree moved", "the tree by the Cole Residence door is not where it stood")
	// Already where the up would put it, before the up: the up refuses, so
	// the down never moves the tree from a place this did not take it from.
	exec(`UPDATE village_object SET x = $2, y = $3 WHERE id = $1`, coleTree, treeMoved.x, treeMoved.y)
	refused(up, "up with the tree already at its new place", "the tree by the Cole Residence door is not where it stood")
	exec(`UPDATE village_object SET x = $2, y = $3 WHERE id = $1`, coleTree, treeOld.x, treeOld.y)

	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := all(); !reflect.DeepEqual(got, moved) {
			t.Errorf("pass %d: the homes are %+v, want %+v", pass, got, moved)
		}
		if got := tree(); got != treeMoved {
			t.Errorf("pass %d: the tree is at %+v, want %+v", pass, got, treeMoved)
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, houseArt); n != 2 {
			t.Errorf("pass %d: %d House West (Medium) state tags, want day-active and night-active", pass, n)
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
		t.Errorf("the up removed the Red House (Medium) asset")
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit, and the down moves no home.
	exec(`UPDATE village_object SET y = -1808 WHERE id = $1`, james)
	refused(up, "rerun up with the James Residence moved since", "James Residence stands in the new art but not where this put it")
	refused(down, "down with the James Residence moved since", "James Residence was moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = -1840, loiter_offset_y = 3 WHERE id = $1`, james)
	refused(down, "down with the pin edited since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = 2 WHERE id = $1`, james)
	exec(`UPDATE village_object SET y = y + 32 WHERE id = $1`, coleTree)
	refused(up, "rerun up with the tree moved since", "the tree by the Cole Residence door is not where this put it")
	refused(down, "down with the tree moved since", "the tree by the Cole Residence door was moved since the up")
	exec(`UPDATE village_object SET y = $2 WHERE id = $1`, coleTree, treeMoved.y)

	// A rerun with a fourth placement in the art showing a state of its own
	// (an editor-added one): the up refuses rather than prune that state from
	// under it, and both the placement and the state row survive.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'glow', 'res://assets/structures/house_west_medium.png', 0, 0, 256, 256, 1, 0)`, houseArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('11111111-1278-4000-8000-000000000002', 0, 0, $1, 'glow')`, houseArt)
	refused(up, "rerun up with a fourth placement in an editor-added state", "shows a state other than default and lit")
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt); n != 1 {
		t.Errorf("the refused rerun removed the editor-added state (%d rows)", n)
	}
	if n := count(`SELECT count(*) FROM village_object WHERE id = '11111111-1278-4000-8000-000000000002' AND asset_id = $1 AND current_state = 'glow'`, houseArt); n != 1 {
		t.Errorf("the refused rerun changed the fourth placement")
	}
	exec(`DELETE FROM village_object WHERE id = '11111111-1278-4000-8000-000000000002'`)
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt)

	// With the Red House (Medium) gone from the catalog, the down refuses
	// rather than leave the homes without art, and leaves the homes and the
	// House West (Medium) rows as they are.
	catalog := func() string {
		t.Helper()
		var out string
		if err := f.Pool.QueryRow(ctx, `SELECT concat_ws(' | ',
			(SELECT row(a.*)::text FROM asset a WHERE a.id = $1),
			(SELECT string_agg(row(s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate)::text, ', ' ORDER BY s.state) FROM asset_state s WHERE s.asset_id = $1),
			(SELECT string_agg(row(l.*)::text, ', ') FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = $1),
			(SELECT string_agg(row(t.*)::text, ', ' ORDER BY t.tag) FROM asset_state_tag t JOIN asset_state s ON s.id = t.state_id WHERE s.asset_id = $1),
			(SELECT string_agg(row(sl.slot_name, sl.offset_x, sl.offset_y)::text, ', ') FROM asset_slot sl WHERE sl.asset_id = $1))`, houseArt).Scan(&out); err != nil {
			t.Fatalf("read the House West (Medium) catalog rows: %v", err)
		}
		return out
	}
	exec(`DELETE FROM asset WHERE id = $1`, oldArt)
	rows := catalog()
	refused(down, "down with the Red House (Medium) asset gone", "the Red House (Medium) asset is gone")
	if got := catalog(); got != rows {
		t.Errorf("the refused down changed the House West (Medium) catalog rows:\n got %s\nwant %s", got, rows)
	}
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Red House (Medium)', 'structure')`, oldArt)

	// Down with a fifth placement in the House West (Medium) art refuses.
	exec(`INSERT INTO village_object (id, x, y, asset_id) VALUES ('11111111-1278-4000-8000-000000000001', 0, 0, $1)`, houseArt)
	refused(down, "down with a fifth House West (Medium) placement", "another placement stands in the House West (Medium) art")
	exec(`DELETE FROM village_object WHERE id = '11111111-1278-4000-8000-000000000001'`)

	// Down at night puts every home back where it stood, in the Red House's
	// one state, with its old pin, and the tree back by the Cole Residence.
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id IN ($1, $2, $3, $4)`, walker, james, cole, scott)
	run(down, "down")
	if got := all(); !reflect.DeepEqual(got, old) {
		t.Errorf("down: the homes are %+v, want %+v", got, old)
	}
	if got := tree(); got != treeOld {
		t.Errorf("down: the tree is at %+v, want %+v", got, treeOld)
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Errorf("down left the House West (Medium) asset")
	}

	// A home standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, walker)
	refused(up, "up over a home in other art", "Walker Residence placement stands in art other than the Red House (Medium)")
	exec(`UPDATE village_object SET asset_id = $2 WHERE id = $1`, walker, oldArt)

	// The Cole Residence put in other art after the up: the down leaves it,
	// and leaves the tree where the up put it, since its old place may lie in
	// that art; the other homes go back.
	run(up, "up again")
	if got := tree(); got != treeMoved {
		t.Fatalf("up again: the tree is at %+v, want %+v", got, treeMoved)
	}
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, cole)
	run(down, "down with the Cole Residence in other art")
	if got := tree(); got != treeMoved {
		t.Errorf("down with the Cole Residence in other art: the tree went to %+v, want it left at %+v", got, treeMoved)
	}
	if got := home(cole); got.asset == oldArt || got.x != moved[2].x || got.y != moved[2].y {
		t.Errorf("down with the Cole Residence in other art: it is %+v, want it left where it stood", got)
	}
	for i, id := range []string{walker, james, scott} {
		want := []placed{old[0], old[1], old[3]}[i]
		if got := home(id); got != want {
			t.Errorf("down with the Cole Residence in other art: %s is %+v, want %+v", id, got, want)
		}
	}
}
