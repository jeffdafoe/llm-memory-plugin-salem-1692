package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBloomeryArtMigration_Integration replays the LLM-1261 migration, which
// adds three catalog assets and places nothing. The fixture has already run
// the up on its empty database; this checks the rows it left, that a rerun
// converges, that it repairs a hand edit, that the down refuses while a
// placement stands in one of the assets, and that the down then removes all
// three.
func TestBloomeryArtMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1261-bloomery-art_up.sql"), read("LLM-1261-bloomery-art_down.sql")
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
		bloomery = "235f7d16-af53-474f-a8ce-d5fd868caf2d"
		cottage  = "df8c4075-715e-4750-a9af-1fba98ee7390"
		pit      = "e36933ce-6874-42bf-8a8e-79be9432878a"
	)
	ids := []any{bloomery, cottage, pit}
	// Every state with its tag, "asset state tag" sorted, and the lights.
	states := func() string {
		t.Helper()
		rows, err := f.Pool.Query(ctx, `SELECT s.asset_id::text || ' ' || s.state || ' ' || coalesce(string_agg(x.tag, ','), '')
		                                  FROM asset_state s LEFT JOIN asset_state_tag x ON x.state_id = s.id
		                                 WHERE s.asset_id IN ($1, $2, $3) GROUP BY s.asset_id, s.state ORDER BY 1`, ids...)
		if err != nil {
			t.Fatalf("read the states: %v", err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatalf("scan a state: %v", err)
			}
			out = append(out, s)
		}
		return strings.Join(out, "; ")
	}
	wantStates := strings.Join([]string{
		bloomery + " default day-active",
		bloomery + " lit night-active",
		cottage + " default day-active",
		cottage + " lit night-active",
		pit + " dug bare",
		pit + " stocked berries",
	}, "; ")
	check := func(when string) {
		t.Helper()
		if got := states(); got != wantStates {
			t.Errorf("%s: states\n got %s\nwant %s", when, got, wantStates)
		}
		if n := count(`SELECT count(*) FROM asset WHERE id IN ($1, $2, $3)`, ids...); n != 3 {
			t.Errorf("%s: %d of the three assets", when, n)
		}
		if n := count(`SELECT count(*) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id
		                WHERE s.asset_id IN ($1, $2, $3)`, ids...); n != 2 {
			t.Errorf("%s: %d lights, want one on each building's lit state", when, n)
		}
		if n := count(`SELECT count(*) FROM asset_slot WHERE asset_id IN ($1, $2, $3) AND slot_name = 'debris'`, ids...); n != 2 {
			t.Errorf("%s: %d debris slots, want one on each building", when, n)
		}
		// The pit: the stock tags berry_state.go reads, its look while
		// stocked the default, no footprint, walkable.
		if n := count(`SELECT count(*) FROM asset WHERE id = $1 AND default_state = 'stocked' AND NOT is_obstacle
		                AND footprint_left = 0 AND footprint_right = 0 AND footprint_top = 0 AND footprint_bottom = 0`, pit); n != 1 {
			t.Errorf("%s: the pit's asset row is not as authored", when)
		}
		// The Bloomery keeps its worker in sight; the cottage does not.
		if n := count(`SELECT count(*) FROM asset WHERE (id = $1 AND visible_when_inside) OR (id = $2 AND NOT visible_when_inside)`, bloomery, cottage); n != 2 {
			t.Errorf("%s: visible_when_inside is not set as authored", when)
		}
	}

	check("fresh database")
	run(up, "rerun")
	check("rerun")

	// A hand edit, a stray state and a stray tag: the rerun puts it back.
	exec(`UPDATE asset SET footprint_left = 9, name = 'Forge' WHERE id = $1`, bloomery)
	exec(`INSERT INTO asset_state (asset_id, state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate)
	      VALUES ($1, 'stray', 'res://x.png', 0, 0, 1, 1, 1, 0)`, pit)
	exec(`INSERT INTO asset_state_tag (state_id, tag) SELECT id, 'rotatable' FROM asset_state WHERE asset_id = $1 AND state = 'lit'`, cottage)
	run(up, "up over a hand edit")
	check("up over a hand edit")
	if n := count(`SELECT count(*) FROM asset WHERE id = $1 AND footprint_left = 3 AND name = 'Bloomery'`, bloomery); n != 1 {
		t.Errorf("the up did not repair the Bloomery's hand edit")
	}

	// A placement in one of the assets stops the down, and the down changes
	// nothing.
	exec(`INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('11111111-1261-4000-8000-000000000001', 0, 0, $1, 'stocked')`, pit)
	if _, err := f.Pool.Exec(ctx, down); err == nil || !strings.Contains(err.Error(), "a placement stands in") {
		t.Errorf("down with a pit placed: err = %v, want the refusal", err)
	}
	check("refused down")
	exec(`DELETE FROM village_object WHERE id = '11111111-1261-4000-8000-000000000001'`)

	run(down, "down")
	if n := count(`SELECT count(*) FROM asset WHERE id IN ($1, $2, $3)`, ids...); n != 0 {
		t.Errorf("down left %d of the assets", n)
	}
	if n := count(`SELECT count(*) FROM asset_state WHERE asset_id IN ($1, $2, $3)`, ids...); n != 0 {
		t.Errorf("down left %d states", n)
	}
	run(down, "down again")
	run(up, "up after the down")
	check("up after the down")
}
