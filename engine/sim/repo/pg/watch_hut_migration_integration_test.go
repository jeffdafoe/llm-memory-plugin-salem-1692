package pg

import (
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1623e: the hut stands beside the crib, somebody can stand at its ladder, the engine keeps
// it through a save, and a rerun and the down leave everything else alone.
func TestWatchHutMigration_Integration(t *testing.T) {
	const hut = sim.VillageObjectID("16230000-0000-4000-8000-0000000000d1")
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1623e-watch-hut_up.sql"), readMigrationsFile(t, "LLM-1623e-watch-hut_down.sql")
	others := column(t, f, `SELECT count(*)::text FROM village_object WHERE id <> '`+string(hut)+`'`)[0]
	check := func(when string) {
		t.Helper()
		if got := column(t, f, `SELECT concat_ws(' ', x, y, loiter_offset_x, loiter_offset_y, tags::text, display_name = '') FROM village_object WHERE id = '`+string(hut)+`'`); !slices.Equal(got, []string{"-1680 -1520 1 1 {watch-hut} t"}) {
			t.Errorf("%s the hut is %v", when, got)
		}
		got := column(t, f, `SELECT concat_ws(' ', s.state, s.src_x, t.tag, l.radius) FROM asset_state s JOIN asset a ON a.id = s.asset_id
		    JOIN asset_state_tag t ON t.state_id = s.id LEFT JOIN asset_state_light l ON l.state_id = s.id WHERE a.name = 'Watch Hut' ORDER BY 1`)
		if want := []string{"default 0 day-active", "lit 184 night-active 88"}; !slices.Equal(got, want) {
			t.Errorf("%s its looks are %v, want %v", when, got, want)
		}
	}
	check("on a new install")

	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
	if err != nil {
		t.Fatal(err)
	}
	o := w.VillageObjects[hut]
	if o == nil || !o.HasTag(sim.TagWatchHut) || o.Attributable() || o.OwnerActorID != w.VillageObjects["16230000-0000-4000-8000-0000000000c1"].OwnerActorID {
		t.Fatalf("in the engine: %+v", o)
	}
	// One walks from the crib to the ladder, and round the hut.
	grid, err := sim.NewWalkGrid(w.Terrain, w.Assets, w.VillageObjects)
	if err != nil {
		t.Fatal(err)
	}
	crib, ladder, behind := sim.GridPoint{X: -58, Y: -45}, sim.GridPoint{X: -52, Y: -47}, sim.GridPoint{X: -53, Y: -50}
	if grid.CanWalk(-53, -48) {
		t.Error("one walks through the hut")
	}
	for _, way := range [][2]sim.GridPoint{{crib, ladder}, {ladder, behind}} {
		if path := sim.FindPath(grid, way[0], way[1]); len(path) == 0 || len(path) > 12 {
			t.Errorf("from %v to %v: %v", way[0], way[1], path)
		}
	}
	if err := SaveWorld(t.Context(), NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
		t.Fatal(err)
	}
	execAll(t, f, up)
	check("after a save and a rerun")

	// Another hut from the editor: the down refuses, and nothing is gone.
	execAll(t, f, `INSERT INTO village_object (id, x, y, current_state, asset_id) VALUES ('00000000-0000-4000-8000-0000000000aa', 0, 0, 'default', '16230000-0000-4000-8000-000000000007')`)
	conn, err := f.Pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(t.Context(), down); err == nil || !strings.Contains(err.Error(), "other watch huts stand") {
		t.Errorf("with another hut the down says %v", err)
	}
	if _, err := conn.Exec(t.Context(), `ROLLBACK`); err != nil {
		t.Error(err)
	}
	conn.Release()
	check("after a refused down")
	execAll(t, f, `DELETE FROM village_object WHERE id = '00000000-0000-4000-8000-0000000000aa'`)

	execAll(t, f, down)
	execAll(t, f, down)
	if got := column(t, f, `SELECT count(*)::text FROM village_object`)[0]; got != others {
		t.Errorf("%s things are left, want %s", got, others)
	}
	// Somebody stands where it goes: they step to the foot of the ladder, which is free ground.
	who := column(t, f, `SELECT id::text FROM actor ORDER BY id LIMIT 1`)[0]
	execAll(t, f, `UPDATE actor SET inside_structure_id = NULL, current_x = -53, current_y = -48 WHERE id = '`+who+`'`)
	execAll(t, f, up)
	check("put back")
	if got := column(t, f, `SELECT concat_ws(' ', current_x, current_y) FROM actor WHERE id = '`+who+`'`)[0]; got != "-53 -47" {
		t.Errorf("who stood there is at %s", got)
	}
}
