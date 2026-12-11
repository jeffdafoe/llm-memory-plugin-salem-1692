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

// TestMeetingHouseBuildingMigration_Integration replays the LLM-1303 migration
// over the seeded Meeting House and the bushes and rocks by its door. The
// fixture migrates an EMPTY database, where neither the Red Monastery art nor
// the placement exist, so without this the repoint, its guards and the down
// would ship untested.
func TestMeetingHouseBuildingMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1303-meeting-house-building_up.sql"), read("LLM-1303-meeting-house-building_down.sql")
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
		houseArt     = "ff72e4d7-9e03-4405-81ab-1304fbd4549e"
		oldArt       = "389b2ebe-9430-4691-9b85-3e64898f19cb"
		meetingHouse = "019d9dd0-27db-728f-843a-5c9276b340d1"
	)
	// Where the house stands, in which art, where its visitors wait (-99
	// stands for no pin), and its state.
	type placed struct {
		asset  string
		x, y   float64
		lx, ly int
		state  string
	}
	old := placed{asset: oldArt, x: 527.47998046875, y: -1465.53759765625, lx: 0, ly: 2, state: "default"}
	moved := placed{asset: houseArt, x: 560, y: -1488, lx: 2, ly: 2, state: "default"}
	house := func() placed {
		t.Helper()
		var p placed
		var lx, ly sql.NullInt32
		if err := f.Pool.QueryRow(ctx, `SELECT asset_id::text, x, y, loiter_offset_x, loiter_offset_y, current_state FROM village_object WHERE id = $1`, meetingHouse).
			Scan(&p.asset, &p.x, &p.y, &lx, &ly, &p.state); err != nil {
			t.Fatalf("read the Meeting House: %v", err)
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
	// The bushes and rocks by the old door: id, before, after (the y stays).
	type spot struct{ x, y float64 }
	props := []struct {
		id         string
		old, moved spot
	}{
		{"019dc5f2-6281-7a0e-82c3-e66f10d04847", spot{437.368774414062, -1417.05249023438}, spot{341.368774414062, -1417.05249023438}},
		{"019dc5f1-aa98-758a-a8ba-e3a403298299", spot{435.027526855469, -1407.01062011719}, spot{339.027526855469, -1407.01062011719}},
		{"019dc5f2-85c9-7851-86a3-6ac4e248e660", spot{614.03076171875, -1415.79724121094}, spot{774.03076171875, -1415.79724121094}},
		{"019dc5f1-da2c-7849-8e0e-da7ac441bb74", spot{616.190551757812, -1405.75537109375}, spot{776.190551757812, -1405.75537109375}},
	}
	where := func() []spot {
		t.Helper()
		out := make([]spot, len(props))
		for i, p := range props {
			if err := f.Pool.QueryRow(ctx, `SELECT x, y FROM village_object WHERE id = $1`, p.id).Scan(&out[i].x, &out[i].y); err != nil {
				t.Fatalf("read prop %s: %v", p.id, err)
			}
		}
		return out
	}
	want := func(moved bool) []spot {
		out := make([]spot, len(props))
		for i, p := range props {
			out[i] = p.old
			if moved {
				out[i] = p.moved
			}
		}
		return out
	}
	seedProps := func() {
		t.Helper()
		for _, p := range props {
			exec(`INSERT INTO village_object (id, x, y, current_state) VALUES ($1, $2, $3, 'winter-bare')`, p.id, p.old.x, p.old.y)
		}
	}
	// refused runs sql, wants it to fail with `want` in the error, and wants
	// the house, the props (when seeded) and the Meeting House asset rows
	// exactly as they were.
	refused := func(sql, name, wantErr string) {
		t.Helper()
		before, assets := house(), count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt)
		propsBefore := where()
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, wantErr)
		}
		if after := house(); after != before {
			t.Errorf("%s: the refused run changed the house from %+v to %+v", name, before, after)
		}
		if after := where(); !reflect.DeepEqual(after, propsBefore) {
			t.Errorf("%s: the refused run moved the props from %+v to %+v", name, propsBefore, after)
		}
		if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != assets {
			t.Errorf("%s: the refused run changed the Meeting House asset rows (%d -> %d)", name, assets, n)
		}
	}

	// The fixture ran the up on an empty database: the asset is there, with
	// nothing standing in it.
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1`, houseArt); n != 2 {
		t.Fatalf("fresh database: %d Meeting House states, want default and lit", n)
	}
	run(down, "down on a fresh database")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Fatalf("down left the Meeting House asset")
	}

	// The props with no Meeting House are in nobody's way: neither the up nor
	// the down moves them.
	seedProps()
	run(up, "up with only the props")
	if got := where(); !reflect.DeepEqual(got, want(false)) {
		t.Errorf("only the props: the up moved them to %+v", got)
	}
	run(down, "down with only the props")
	if got := where(); !reflect.DeepEqual(got, want(false)) {
		t.Errorf("only the props: the down moved them to %+v", got)
	}

	// The live world before LLM-1303: the house in the Red Monastery with its
	// pin (0, 2), the props by its door.
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Red Monastery', 'structure')`, oldArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state, entry_policy, display_name, loiter_offset_x, loiter_offset_y)
	      VALUES ($1, $2, $3, $4, 'default', 'open', 'Meeting House', 0, 2)`, meetingHouse, old.x, old.y, oldArt)
	if got := house(); got != old {
		t.Fatalf("the world before LLM-1303: %+v", got)
	}

	// Moved, re-pinned, a hair off or lit since the art was measured against
	// the village: the up refuses and changes nothing.
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, meetingHouse)
	refused(up, "up with the house moved", "Meeting House is not where it stood")
	exec(`UPDATE village_object SET x = $2 + 0.005 WHERE id = $1`, meetingHouse, old.x)
	refused(up, "up with the house a hair off", "Meeting House is not where it stood")
	exec(`UPDATE village_object SET x = $2, loiter_offset_x = NULL, loiter_offset_y = NULL WHERE id = $1`, meetingHouse, old.x)
	refused(up, "up with the pin cleared", "Meeting House is not where it stood")
	exec(`UPDATE village_object SET loiter_offset_x = 0, loiter_offset_y = 2, current_state = 'lit' WHERE id = $1`, meetingHouse)
	refused(up, "up with the house lit on the old art", "Meeting House is not where it stood")
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, meetingHouse)
	// A prop moved since, or already where the up would put it: the up
	// refuses, so the down never moves a prop from a place this did not take
	// it from.
	exec(`UPDATE village_object SET y = y + 32 WHERE id = $1`, props[2].id)
	refused(up, "up with the east bush moved", "east raspberry bush by the Meeting House door is not where it stood")
	exec(`UPDATE village_object SET x = $2, y = $3 WHERE id = $1`, props[2].id, props[2].moved.x, props[2].moved.y)
	refused(up, "up with the east bush already at its new place", "east raspberry bush by the Meeting House door is not where it stood")
	exec(`UPDATE village_object SET x = $2 WHERE id = $1`, props[2].id, props[2].old.x)
	// A prop missing: the up refuses, so the down can take a prop at its new
	// place as one the up moved.
	exec(`DELETE FROM village_object WHERE id = $1`, props[3].id)
	refusedNoProps := func(sql, name, wantErr string) {
		t.Helper()
		before := house()
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("%s: err = %v, want the refusal %q", name, err, wantErr)
		}
		if after := house(); after != before {
			t.Errorf("%s: the refused run changed the house from %+v to %+v", name, before, after)
		}
	}
	refusedNoProps(up, "up with the east rock missing", "east rock by the Meeting House door is missing")
	exec(`INSERT INTO village_object (id, x, y, current_state) VALUES ($1, $2, $3, 'winter-bare')`, props[3].id, props[3].old.x, props[3].old.y)
	if got := where(); !reflect.DeepEqual(got, want(false)) {
		t.Fatalf("the refused up with a prop missing moved the others to %+v", got)
	}

	for pass := 1; pass <= 2; pass++ { // the rerun converges
		run(up, "up")
		if got := house(); got != moved {
			t.Errorf("pass %d: the house is %+v, want %+v", pass, got, moved)
		}
		if got := where(); !reflect.DeepEqual(got, want(true)) {
			t.Errorf("pass %d: the props are at %+v, want %+v", pass, got, want(true))
		}
		if n := count(`SELECT count(*) FROM asset_state_tag x JOIN asset_state s ON s.id = x.state_id WHERE s.asset_id = $1`, houseArt); n != 2 {
			t.Errorf("pass %d: %d Meeting House state tags, want day-active and night-active", pass, n)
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
		t.Errorf("the up removed the Red Monastery asset")
	}

	// Moved or re-pinned in the editor since the up: neither a rerun nor the
	// down overwrites the edit.
	exec(`UPDATE village_object SET y = -1456 WHERE id = $1`, meetingHouse)
	refused(up, "rerun up with the house moved since", "Meeting House stands in the new art but not where this put it")
	refused(down, "down with the house moved since", "Meeting House was moved or re-pinned since the up")
	exec(`UPDATE village_object SET y = -1488, loiter_offset_y = 3 WHERE id = $1`, meetingHouse)
	refused(down, "down with the pin edited since", "moved or re-pinned since the up")
	exec(`UPDATE village_object SET loiter_offset_y = 2 WHERE id = $1`, meetingHouse)
	exec(`UPDATE village_object SET x = x + 32 WHERE id = $1`, props[1].id)
	refused(up, "rerun up with the west rock moved since", "west rock by the Meeting House door is not where this put it")
	refused(down, "down with the west rock moved since", "west rock by the Meeting House door was moved since the up")
	exec(`UPDATE village_object SET x = $2 WHERE id = $1`, props[1].id, props[1].moved.x)

	// A rerun with a second placement in the art showing a state of its own
	// (an editor-added one): the up refuses rather than prune that state from
	// under it.
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'glow', 'res://assets/structures/meeting_house.png', 0, 0, 416, 512, 1, 0)`, houseArt)
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('11111111-1303-4000-8000-000000000002', 0, 0, $1, 'glow')`, houseArt)
	refused(up, "rerun up with a second placement in an editor-added state", "shows a state other than default and lit")
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt); n != 1 {
		t.Errorf("the refused rerun removed the editor-added state (%d rows)", n)
	}
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = '11111111-1303-4000-8000-000000000002'`)
	// Down with a second placement in the art refuses.
	refused(down, "down with a second Meeting House placement", "another placement stands in the Meeting House art")
	exec(`DELETE FROM village_object WHERE id = '11111111-1303-4000-8000-000000000002'`)
	// The house itself showing the editor-added state: the down refuses rather than reset
	// it and delete the state from under it.
	exec(`UPDATE village_object SET current_state = 'glow' WHERE id = $1`, meetingHouse)
	refused(down, "down with the house in an editor-added state", "Meeting House shows a state other than default and lit")
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt); n != 1 {
		t.Errorf("the refused down removed the editor-added state (%d rows)", n)
	}
	exec(`UPDATE village_object SET current_state = 'default' WHERE id = $1`, meetingHouse)
	exec(`DELETE FROM asset_state WHERE asset_id = $1 AND state = 'glow'`, houseArt)

	// With the Red Monastery gone from the catalog, the down refuses rather
	// than leave the house without art.
	exec(`DELETE FROM asset WHERE id = $1`, oldArt)
	refused(down, "down with the Red Monastery asset gone", "the Red Monastery asset is gone")
	exec(`INSERT INTO asset (id, name, category) VALUES ($1, 'Red Monastery', 'structure')`, oldArt)

	// Down at night puts the house back where it stood, in the old art's one
	// state, with its old pin, and the props back by its door.
	exec(`UPDATE village_object SET current_state = 'lit' WHERE id = $1`, meetingHouse)
	run(down, "down")
	if got := house(); got != old {
		t.Errorf("down: the house is %+v, want %+v", got, old)
	}
	if got := where(); !reflect.DeepEqual(got, want(false)) {
		t.Errorf("down: the props are at %+v, want %+v", got, want(false))
	}
	if n := count(`SELECT count(*) FROM asset WHERE id = $1`, houseArt); n != 0 {
		t.Errorf("down left the Meeting House asset")
	}

	// The house standing in some other art stops the up.
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, meetingHouse)
	refused(up, "up over the house in other art", "Meeting House placement stands in art other than the Red Monastery")
	exec(`UPDATE village_object SET asset_id = $2 WHERE id = $1`, meetingHouse, oldArt)

	// The house put in other art after the up: the down leaves it, and leaves
	// the props where the up put them, since their old places may lie in that
	// art.
	run(up, "up again")
	exec(`UPDATE village_object SET asset_id = gen_random_uuid() WHERE id = $1`, meetingHouse)
	run(down, "down with the house in other art")
	if got := where(); !reflect.DeepEqual(got, want(true)) {
		t.Errorf("down with the house in other art: the props went to %+v, want them left at %+v", got, want(true))
	}
	if got := house(); got.asset == oldArt || got.x != moved.x || got.y != moved.y {
		t.Errorf("down with the house in other art: it is %+v, want it left where it stood", got)
	}
}
