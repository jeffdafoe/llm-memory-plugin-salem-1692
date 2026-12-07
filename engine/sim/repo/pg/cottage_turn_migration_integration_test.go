package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCottageTurnMigration_Integration replays LLM-1261-cottage-turn: the
// Ironmaster's Cottage turned 22 degrees counterclockwise, its door tile and
// lit light moved with the art. The fixture has already run every up. This
// checks the turned rows; that a rerun changes nothing; that a light or door
// edited since slice 2 fails the up rather than being overwritten; and that
// the down puts back the unturned values and the up turns them again.
func TestCottageTurnMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1261-cottage-turn_up.sql"), read("LLM-1261-cottage-turn_down.sql")
	run := func(name, sql string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	const cottage = "df8c4075-715e-4750-a9af-1fba98ee7390"
	// rows is the cottage's door, footprint and lit light, as one line.
	rows := func() string {
		t.Helper()
		var s string
		if err := f.Pool.QueryRow(ctx, `
			SELECT concat_ws(' ', a.door_offset_x, a.door_offset_y, a.footprint_left, a.footprint_right, a.footprint_top, a.footprint_bottom,
			                 l.offset_x, l.offset_y, l.pair_offset_x, l.color, l.radius)
			  FROM asset a JOIN asset_state s ON s.asset_id = a.id AND s.state = 'lit'
			  JOIN asset_state_light l ON l.state_id = s.id
			 WHERE a.id = $1`, cottage).Scan(&s); err != nil {
			t.Fatalf("read the cottage: %v", err)
		}
		return s
	}
	const turned, unturned = "0 1 3 2 4 1 20 -21 0 #FFB872 110", "-1 1 3 2 4 1 4 -18 0 #FFB872 110"

	if got := rows(); got != turned {
		t.Fatalf("after the replay: %q, want %q", got, turned)
	}
	run("rerun", up)
	if got := rows(); got != turned {
		t.Errorf("rerun: %q, want %q", got, turned)
	}

	// Something edited since slice 2 is not the turn's to overwrite.
	run("edit the light", `UPDATE asset_state_light l SET offset_x = 9 FROM asset_state s
		WHERE s.id = l.state_id AND s.asset_id = '`+cottage+`' AND s.state = 'lit'`)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "lit light is not the one") {
		t.Errorf("up over an edited light: err = %v, want the refusal", err)
	}
	run("restore the light", `UPDATE asset_state_light l SET offset_x = 20 FROM asset_state s
		WHERE s.id = l.state_id AND s.asset_id = '`+cottage+`' AND s.state = 'lit'`)
	run("edit the door", `UPDATE asset SET door_offset_x = 2 WHERE id = '`+cottage+`'`)
	if _, err := f.Pool.Exec(ctx, up); err == nil || !strings.Contains(err.Error(), "door tile is not the one") {
		t.Errorf("up over an edited door: err = %v, want the refusal", err)
	}
	run("restore the door", `UPDATE asset SET door_offset_x = 0 WHERE id = '`+cottage+`'`)

	run("down", down)
	if got := rows(); got != unturned {
		t.Errorf("down: %q, want %q", got, unturned)
	}
	run("down again", down)
	if got := rows(); got != unturned {
		t.Errorf("down again: %q, want %q", got, unturned)
	}
	run("up after the down", up)
	if got := rows(); got != turned {
		t.Errorf("up after the down: %q, want %q", got, turned)
	}
}
