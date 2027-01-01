package pg

import (
	"strings"
	"testing"
)

// TestMeetingHousePaintingMigration_Integration: LLM-1711 gives the Meeting House's asset the
// frames, the anchor, the larger footprint and the light of its new art, twice the same; the
// down gives back those of LLM-1303. The door's tile and where the house stands never change.
// Whoever stands where the house grows steps before it, and something solid there stops the up.
func TestMeetingHousePaintingMigration_Integration(t *testing.T) {
	const (
		art   = "ff72e4d7-9e03-4405-81ab-1304fbd4549e"
		house = "019d9dd0-27db-728f-843a-5c9276b340d1"

		catalog = `SELECT concat_ws(' ', footprint_left, footprint_right, footprint_top, footprint_bottom, door_offset_x, door_offset_y, round(anchor_x::numeric, 4), round(anchor_y::numeric, 4),
		             (SELECT string_agg(concat_ws(',', state, src_x, src_w, src_h), ' ' ORDER BY state) FROM asset_state WHERE asset_id = a.id),
		             (SELECT concat_ws(',', offset_x, offset_y) FROM asset_slot WHERE asset_id = a.id AND slot_name = 'debris'),
		             (SELECT concat_ws(',', l.offset_x, l.offset_y, l.pair_offset_x) FROM asset_state_light l JOIN asset_state s ON s.id = l.state_id WHERE s.asset_id = a.id)) FROM asset a WHERE id = '` + art + `'`
		place = `SELECT concat_ws(' ', x, y, loiter_offset_x, loiter_offset_y, current_state) FROM village_object WHERE id = '` + house + `'`

		// The old one as the live village had it, read there on 2027-01-01.
		before = "5 5 8 1 -1 1 0.4736 0.7949 default,0,416,512 lit,416,416,512 24,76 -21,0,60"
		after  = "6 6 10 1 -1 1 0.4669 0.8561 default,0,484,570 lit,484,484,570 24,76 -27,0,74"
		stands = "560 -1488 2 2 default"
	)
	f := newFixture(t)
	up, down := readMigrationsFile(t, "LLM-1711-meeting-house-painting_up.sql"), readMigrationsFile(t, "LLM-1711-meeting-house-painting_down.sql")
	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, entry_policy, loiter_offset_x, loiter_offset_y, snapshot_gen, placed_by)
		VALUES ('`+house+`', 560, -1488, '`+art+`', 'Meeting House', 'open', 2, 2, 7, 'home')`,
		`INSERT INTO structure (id, display_name, snapshot_gen) VALUES ('`+house+`', 'Meeting House', 9)`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES
		   ('019d0000-0000-7000-8000-000000001711', 'Test East', 'test-east', 23, -50), ('019d0000-0000-7000-8000-000000001712', 'Test Behind', 'test-behind', 17, -58)`,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y, inside_structure_id) VALUES ('019d0000-0000-7000-8000-000000001713', 'Test Inside', 'test-inside', 16, -46, '`+house+`')`)

	wants := func(when, sql, want string) {
		t.Helper()
		var got string
		if err := f.Pool.QueryRow(t.Context(), sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", when, got, want)
		}
	}
	wants("a new database", catalog, after)
	for _, step := range []struct{ when, sql, want string }{
		{"down", down, before}, {"up", up, after}, {"up again", up, after}, {"down after both", down, before},
	} {
		execAll(t, f, step.sql)
		wants(step.when, catalog, step.want)
		wants(step.when+", the place", place, stands)
	}

	// East of the old wall: before the house now. Behind the belfry and inside: as they were.
	wants("people", `SELECT string_agg(concat_ws(',', current_x, current_y), ' ' ORDER BY id) FROM actor WHERE id::text LIKE '019d0000-0000-7000-8000-00000000171%'`, "23,-45 17,-58 16,-46")

	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by)
		SELECT '019d0000-0000-7000-8000-000000001714', 368, -1700, id, '', 7, 'home' FROM asset WHERE name = 'Woodpile (Saw)'`)
	if _, err := f.Pool.Exec(t.Context(), up); err == nil || !strings.Contains(err.Error(), "stands where the larger Meeting House comes") {
		t.Errorf("up with a woodpile in the way: %v", err)
	}
	wants("the refused up", catalog, before)
}
