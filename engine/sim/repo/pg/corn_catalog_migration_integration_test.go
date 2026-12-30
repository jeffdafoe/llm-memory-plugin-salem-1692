package pg

import (
	"slices"
	"strings"
	"testing"
)

// LLM-1623: on a new install the catalog has one cell of the corn's sheet for each month, and
// one of the crib's for each filling, with snow and without. How the engine picks among them:
// sim/calendar_art_test.go.
func TestCornCatalogMigration_Integration(t *testing.T) {
	const ours = `id::text LIKE '16230000-0000-4000-8000-00000000000_'`
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1623a-corn-catalog_up.sql"), readMigrationsFile(t, "LLM-1623a-corn-catalog_down.sql")
	var want []string
	for _, a := range []struct{ name, line, autumn string }{{"Corn", "0", "3"}, {"Corn 2", "1", "3"}, {"Corn 3", "0", "4"}} {
		cells := []string{"4", "4", "4", "0", "0", "1", "2", "2", a.autumn, a.autumn, a.autumn, "4"} // January first
		want = append(want, a.name+": "+strings.Join(cells, " ")+" in line "+a.line)
	}
	check := func(when string) {
		t.Helper()
		got := column(t, f, `SELECT a.name || ': ' || string_agg((s.src_x / 64)::text, ' ' ORDER BY substr(t.tag, 7)::int) || ' in line ' || string_agg(DISTINCT (s.src_y / 76)::text, ' ')
		    FROM asset a JOIN asset_state s ON s.asset_id = a.id JOIN asset_state_tag t ON t.state_id = s.id
		   WHERE a.`+ours+` AND t.tag LIKE 'month-%' AND s.sheet = 'res://assets/trees/corn.png' AND (s.src_w, s.src_h) = (64, 76)
		   GROUP BY a.name ORDER BY a.name`)
		if !slices.Equal(got, want) {
			t.Errorf("%s the corn is\n%s\nwant\n%s", when, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		// How full it is, then the snow, in the order of the cells.
		got = column(t, f, `SELECT concat_ws(' ', s.src_x / 148, s.src_y / 108, array_agg(t.tag ORDER BY t.tag))
		    FROM asset a JOIN asset_state s ON s.asset_id = a.id JOIN asset_state_tag t ON t.state_id = s.id
		   WHERE a.name = 'Corn Crib' AND a.is_obstacle AND s.sheet = 'res://assets/structures/corn-crib.png' AND (s.src_w, s.src_h) = (148, 108)
		   GROUP BY s.id ORDER BY s.src_y, s.src_x`)
		if crib := []string{"0 0 {fill-0}", "1 0 {fill-1}", "2 0 {fill-26}", "3 0 {fill-51}", "4 0 {fill-76}",
			"0 1 {fill-0,season-winter-snowy}", "1 1 {fill-1,season-winter-snowy}", "2 1 {fill-26,season-winter-snowy}",
			"3 1 {fill-51,season-winter-snowy}", "4 1 {fill-76,season-winter-snowy}"}; !slices.Equal(got, crib) {
			t.Errorf("%s the crib is\n%s", when, strings.Join(got, "\n"))
		}
	}
	check("on a new install")
	execAll(t, f, up)
	check("after a rerun")
	if _, err := LoadWorld(t.Context(), NewRepository(f.Pool), false); err != nil {
		t.Fatal(err)
	}

	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by)
	    VALUES ('16230000-0000-4000-8000-0000000000ff', 0, 0, '16230000-0000-4000-8000-000000000001', '', 7, 'home')`)
	if _, err := f.Pool.Exec(t.Context(), down); err == nil {
		t.Error("the corn left the catalog while some was standing")
	}
	execAll(t, f, `DELETE FROM village_object WHERE id = '16230000-0000-4000-8000-0000000000ff'`, down)
	if left := column(t, f, `SELECT name FROM asset WHERE `+ours); len(left) > 0 {
		t.Errorf("left after the down: %v", left)
	}
	execAll(t, f, up)
	check("put back")
}
