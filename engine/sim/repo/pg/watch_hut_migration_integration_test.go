package pg

import (
	"slices"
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
		if got := column(t, f, `SELECT concat_ws(' ', x, y, loiter_offset_x, loiter_offset_y, tags::text, display_name = '') FROM village_object WHERE id = '`+string(hut)+`'`); !slices.Equal(got, []string{"-1680 -1456 1 1 {watch-hut} t"}) {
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
	if err := SaveWorld(t.Context(), NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
		t.Fatal(err)
	}
	execAll(t, f, up)
	check("after a save and a rerun")

	execAll(t, f, down)
	execAll(t, f, down)
	if got := column(t, f, `SELECT count(*)::text FROM village_object`)[0]; got != others {
		t.Errorf("%s things are left, want %s", got, others)
	}
	execAll(t, f, up)
	check("put back")
}
