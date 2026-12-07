package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCottageTurnMigration_Integration replays LLM-1261-cottage-turn: the
// Ironmaster's Cottage turned 22 degrees counterclockwise, its door tile and
// lit light moved with the art. The fixture has already run every up. This
// checks:
//
//   - the turned rows, the light against the cottage painter's manifest;
//   - a rerun of either direction writes no row (the rows' xmin stay put);
//   - the up and the down each refuse a door or light edited since, and
//     refuse as a whole: the other row is not left moved;
//   - both refuse a cottage with no lit state, and leave a database without
//     the cottage alone;
//   - down, then up, round trip.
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
	refuse := func(name, sql, want string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want one containing %q", name, err, want)
		}
	}
	const cottage = "df8c4075-715e-4750-a9af-1fba98ee7390"
	one := func(sql string) string {
		t.Helper()
		var s *string
		if err := f.Pool.QueryRow(ctx, "SELECT ("+sql+")::text").Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		if s == nil {
			return ""
		}
		return *s
	}
	litLight := `FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = '` + cottage + `' AND s.state = 'lit'`
	door := func() string {
		return one(`SELECT concat_ws(' ', door_offset_x, door_offset_y, footprint_left, footprint_right, footprint_top, footprint_bottom) FROM asset WHERE id = '` + cottage + `'`)
	}
	light := func() string {
		return one(`SELECT concat_ws(' ', l.offset_x, l.offset_y, l.pair_offset_x, l.color, l.radius) ` + litLight)
	}
	// written is the two rows' xmin: a row an UPDATE touched, even to the
	// same values, gets a new one.
	written := func() string {
		return one(`SELECT (SELECT xmin::text FROM asset WHERE id = '` + cottage + `') || ' ' || (SELECT l.xmin::text ` + litLight + `)`)
	}

	// The light the painter's manifest gives the turned art.
	var manifest struct {
		Light struct {
			OffsetX int `json:"offset_x"`
			OffsetY int `json:"offset_y"`
		} `json:"light"`
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(dir), "tools/structure-art/ironmaster_cottage.json"))
	if err != nil {
		t.Fatalf("read the cottage manifest: %v", err)
	}
	if err := json.Unmarshal(b, &manifest); err != nil {
		t.Fatalf("parse the cottage manifest: %v", err)
	}
	turnedLight := fmt.Sprintf("%d %d 0 #FFB872 110", manifest.Light.OffsetX, manifest.Light.OffsetY)
	const turnedDoor, unturnedDoor, unturnedLight = "0 1 3 2 4 1", "-1 1 3 2 4 1", "4 -18 0 #FFB872 110"

	if got := door() + " / " + light(); got != turnedDoor+" / "+turnedLight {
		t.Fatalf("after the replay: %q, want %q", got, turnedDoor+" / "+turnedLight)
	}
	before := written()
	run("rerun the up", up)
	if got := written(); got != before {
		t.Errorf("a rerun of the up wrote a row: xmin %s -> %s", before, got)
	}

	// The up refuses an edited light, and its door update (made first) is
	// rolled back with it. Start from the unturned rows.
	run("down", down)
	if got := door() + " / " + light(); got != unturnedDoor+" / "+unturnedLight {
		t.Fatalf("down: %q", got)
	}
	before = written()
	run("rerun the down", down)
	if got := written(); got != before {
		t.Errorf("a rerun of the down wrote a row: xmin %s -> %s", before, got)
	}
	run("edit the light", `UPDATE asset_state_light l SET offset_x = 9 FROM asset_state s
		WHERE s.id = l.state_id AND s.asset_id = '`+cottage+`' AND s.state = 'lit'`)
	refuse("up over an edited light", up, "lit light is not the one")
	if got := door(); got != unturnedDoor {
		t.Errorf("the refused up left the door moved: %q", got)
	}
	refuse("down over an edited light", down, "lit light is neither")
	run("restore the light", `UPDATE asset_state_light l SET offset_x = 4 FROM asset_state s
		WHERE s.id = l.state_id AND s.asset_id = '`+cottage+`' AND s.state = 'lit'`)
	run("edit the door", `UPDATE asset SET door_offset_x = 2 WHERE id = '`+cottage+`'`)
	refuse("up over an edited door", up, "door tile is not the one")
	refuse("down over an edited door", down, "door tile is neither")
	if got := light(); got != unturnedLight {
		t.Errorf("a refusal moved the light: %q", got)
	}
	run("restore the door", `UPDATE asset SET door_offset_x = -1 WHERE id = '`+cottage+`'`)

	// The down refuses an edited light on the turned rows, leaving the door
	// turned.
	run("up", up)
	run("edit the light", `UPDATE asset_state_light l SET offset_y = -30 FROM asset_state s
		WHERE s.id = l.state_id AND s.asset_id = '`+cottage+`' AND s.state = 'lit'`)
	refuse("down over an edited turned light", down, "lit light is neither")
	if got := door(); got != turnedDoor {
		t.Errorf("the refused down left the door moved: %q", got)
	}
	run("restore the light", `UPDATE asset_state_light l SET offset_y = -21 FROM asset_state s
		WHERE s.id = l.state_id AND s.asset_id = '`+cottage+`' AND s.state = 'lit'`)

	// The down refuses an edited door on the turned rows, leaving the light
	// turned.
	run("edit the turned door", `UPDATE asset SET door_offset_x = 2 WHERE id = '`+cottage+`'`)
	refuse("down over an edited turned door", down, "door tile is neither")
	if got := light(); got != turnedLight {
		t.Errorf("the refused down moved the light: %q", got)
	}
	run("restore the turned door", `UPDATE asset SET door_offset_x = 0 WHERE id = '`+cottage+`'`)

	// A cottage with no lit state: both refuse.
	run("rename the lit state", `UPDATE asset_state SET state = 'glow' WHERE asset_id = '`+cottage+`' AND state = 'lit'`)
	refuse("up with no lit state", up, "has no lit state")
	refuse("down with no lit state", down, "has no lit state")
	run("restore the lit state", `UPDATE asset_state SET state = 'lit' WHERE asset_id = '`+cottage+`' AND state = 'glow'`)

	// Down, then up, round trip.
	run("down", down)
	run("up after the down", up)
	if got := door() + " / " + light(); got != turnedDoor+" / "+turnedLight {
		t.Errorf("up after the down: %q", got)
	}

	// No cottage: both leave the database alone.
	run("drop the cottage", `DELETE FROM asset WHERE id = '`+cottage+`'`)
	run("up with no cottage", up)
	run("down with no cottage", down)
}
