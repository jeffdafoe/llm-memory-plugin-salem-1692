package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHouseWestWiderMigration_Integration replays LLM-1273-house-west-wider:
// House West (Small) repainted with a 44-deep gable end, its frames, anchor,
// light pair and debris slot re-pinned. The fixture has already run every up.
// This checks:
//
//   - the widened rows, and the footprint, door tile and render scale left as
//     LLM-1259 set them;
//   - a rerun of either direction writes no row (the rows' xmin stay put);
//   - the up and the down each refuse a value edited since, and refuse as a
//     whole: the rows they had already converted are rolled back with it;
//   - both refuse a house with no lit state, and leave a database without the
//     asset alone;
//   - down, then up, round trip.
func TestHouseWestWiderMigration_Integration(t *testing.T) {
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
	up, down := read("LLM-1273-house-west-wider_up.sql"), read("LLM-1273-house-west-wider_down.sql")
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
	const house = "247ac978-d75a-44c9-8287-4aa6c0840d8d"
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
	// rows renders every row LLM-1273 touches, and the ones it must leave:
	// the anchor in frame px (rounded, so 146/240 reads 146), the footprint,
	// door tile and render scale, each state's frame and animation, the light,
	// the slot.
	rows := func() string {
		return one(`SELECT concat_ws(' | ',
			(SELECT concat_ws(' ', round(anchor_x * (SELECT src_w FROM asset_state WHERE asset_id = a.id AND state = 'default')),
			                       round(anchor_y * (SELECT src_h FROM asset_state WHERE asset_id = a.id AND state = 'default')),
			                       footprint_left, footprint_right, footprint_top, footprint_bottom,
			                       door_offset_x, door_offset_y, render_scale)
			   FROM asset a WHERE a.id = '` + house + `'),
			(SELECT string_agg(concat_ws(' ', state, sheet, src_x, src_y, src_w, src_h, frame_count, frame_rate), ', ' ORDER BY state)
			   FROM asset_state WHERE asset_id = '` + house + `'),
			(SELECT concat_ws(' ', l.offset_x, l.offset_y, l.pair_offset_x, l.color, l.radius)
			   FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = '` + house + `'),
			(SELECT string_agg(concat_ws(' ', slot_name, offset_x, offset_y), ', ' ORDER BY slot_name)
			   FROM asset_slot WHERE asset_id = '` + house + `'))`)
	}
	// written is the touched rows' xmin: a row an UPDATE touched, even to the
	// same values, gets a new one.
	written := func() string {
		return one(`SELECT concat_ws(' ',
			(SELECT xmin::text FROM asset WHERE id = '` + house + `'),
			(SELECT string_agg(xmin::text, ' ' ORDER BY state) FROM asset_state WHERE asset_id = '` + house + `'),
			(SELECT string_agg(l.xmin::text, ' ') FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = '` + house + `'),
			(SELECT string_agg(xmin::text, ' ') FROM asset_slot WHERE asset_id = '` + house + `'))`)
	}
	const (
		wider  = "144 181 2 2 4 1 -2 0 1 | default res://assets/structures/house_west_small.png 0 0 256 256 1 0, lit res://assets/structures/house_west_small.png 256 0 256 256 1 0 | 12 -17 17 #FFB872 100 | debris 16 33"
		narrow = "146 168 2 2 4 1 -2 0 1 | default res://assets/structures/house_west_small.png 0 0 240 232 1 0, lit res://assets/structures/house_west_small.png 240 0 240 232 1 0 | 6 -24 17 #FFB872 100 | debris 10 26"
	)

	if got := rows(); got != wider {
		t.Fatalf("after the replay:\n got %q\nwant %q", got, wider)
	}
	before := written()
	run("rerun the up", up)
	if got := written(); got != before {
		t.Errorf("a rerun of the up wrote a row: xmin %s -> %s", before, got)
	}

	run("down", down)
	if got := rows(); got != narrow {
		t.Fatalf("down:\n got %q\nwant %q", got, narrow)
	}
	before = written()
	run("rerun the down", down)
	if got := written(); got != before {
		t.Errorf("a rerun of the down wrote a row: xmin %s -> %s", before, got)
	}

	// From the narrow rows, the up refuses each value edited since, and rolls
	// back what it had converted before the check.
	edits := []struct{ name, edit, restore, want string }{
		{"the anchor",
			`UPDATE asset SET anchor_x = 0.5 WHERE id = '` + house + `'`,
			`UPDATE asset SET anchor_x = (146.0 / 240.0)::double precision WHERE id = '` + house + `'`,
			"asset row is not as authored"},
		{"a frame",
			`UPDATE asset_state SET src_w = 250 WHERE asset_id = '` + house + `' AND state = 'lit'`,
			`UPDATE asset_state SET src_w = 240 WHERE asset_id = '` + house + `' AND state = 'lit'`,
			"states are not the two 256x256 frames"},
		{"the light",
			`UPDATE asset_state_light l SET offset_x = 9 FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = '` + house + `'`,
			`UPDATE asset_state_light l SET offset_x = 6 FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = '` + house + `'`,
			"light pair on the lit state"},
		{"the slot",
			`UPDATE asset_slot SET offset_y = 20 WHERE asset_id = '` + house + `'`,
			`UPDATE asset_slot SET offset_y = 26 WHERE asset_id = '` + house + `'`,
			"debris slot at (16, 33)"},
		{"the light's colour",
			`UPDATE asset_state_light l SET color = '#FFFFFF' FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = '` + house + `'`,
			`UPDATE asset_state_light l SET color = '#FFB872' FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = '` + house + `'`,
			"light pair on the lit state"},
		{"the footprint",
			`UPDATE asset SET footprint_top = 5 WHERE id = '` + house + `'`,
			`UPDATE asset SET footprint_top = 4 WHERE id = '` + house + `'`,
			"asset row is not as authored"},
	}
	for _, e := range edits {
		run("edit "+e.name, e.edit)
		edited := rows()
		refuse("up over an edited "+e.name, up, e.want)
		if got := rows(); got != edited {
			t.Errorf("the up refused over %s but changed rows:\n got %q\nwant %q", e.name, got, edited)
		}
		run("restore "+e.name, e.restore)
	}
	if got := rows(); got != narrow {
		t.Fatalf("restored to the narrow rows:\n got %q\nwant %q", got, narrow)
	}

	// From the wider rows, the down refuses each value edited since, and rolls
	// back the anchor, frames, light and slot it had already put back.
	run("up", up)
	downEdits := []struct{ name, edit, restore, want string }{
		{"wider light",
			`UPDATE asset_state_light l SET offset_y = -30 FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = '` + house + `'`,
			`UPDATE asset_state_light l SET offset_y = -17 FROM asset_state s WHERE s.id = l.state_id AND s.asset_id = '` + house + `'`,
			"light pair is not as LLM-1259 set it"},
		// A lit frame made a two-frame animation would run off the restored
		// 480 px sheet.
		{"lit frame count",
			`UPDATE asset_state SET frame_count = 2 WHERE asset_id = '` + house + `' AND state = 'lit'`,
			`UPDATE asset_state SET frame_count = 1 WHERE asset_id = '` + house + `' AND state = 'lit'`,
			"states are not the two 240x232 frames"},
		{"render scale",
			`UPDATE asset SET render_scale = 2 WHERE id = '` + house + `'`,
			`UPDATE asset SET render_scale = 1 WHERE id = '` + house + `'`,
			"asset row is not as LLM-1259 set it"},
		{"extra slot",
			`INSERT INTO asset_slot (slot_name, offset_x, offset_y, asset_id) VALUES ('yard', 0, 40, '` + house + `')`,
			`DELETE FROM asset_slot WHERE asset_id = '` + house + `' AND slot_name = 'yard'`,
			"debris slot is not as LLM-1259 set it"},
	}
	for _, e := range downEdits {
		run("edit the "+e.name, e.edit)
		edited := rows()
		refuse("down over an edited "+e.name, down, e.want)
		if got := rows(); got != edited {
			t.Errorf("the down refused over the %s but changed rows:\n got %q\nwant %q", e.name, got, edited)
		}
		run("restore the "+e.name, e.restore)
	}
	if got := rows(); got != wider {
		t.Fatalf("restored to the wider rows:\n got %q\nwant %q", got, wider)
	}

	// A house with no lit state: both refuse.
	run("rename the lit state", `UPDATE asset_state SET state = 'glow' WHERE asset_id = '`+house+`' AND state = 'lit'`)
	refuse("up with no lit state", up, "has no lit state")
	refuse("down with no lit state", down, "has no lit state")
	run("restore the lit state", `UPDATE asset_state SET state = 'lit' WHERE asset_id = '`+house+`' AND state = 'glow'`)

	// Down, then up, round trip.
	run("down", down)
	run("up after the down", up)
	if got := rows(); got != wider {
		t.Errorf("up after the down:\n got %q\nwant %q", got, wider)
	}

	// No asset: both leave the database alone.
	run("drop the house", `DELETE FROM asset WHERE id = '`+house+`'`)
	run("up with no house", up)
	run("down with no house", down)
}
