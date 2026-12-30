package pg

import (
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1623: the field lies on earth of its own beside the carrots, all of it is one thing by
// its tag, the engine keeps it through a save, and the down gives the grass back.
func TestCornFieldMigration_Integration(t *testing.T) {
	const field = `'field:16230000-0000-4000-8000-0000000000f1' = ANY (tags)`
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1623c-corn-field_up.sql"), readMigrationsFile(t, "LLM-1623c-corn-field_down.sql")
	check := func(when string) {
		t.Helper()
		got := column(t, f, `SELECT a.name || ' ' || count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id
		   WHERE `+field+` AND o.owner_actor_id = '019da6ae-3376-73fc-8872-1cbb3ada1c78' GROUP BY a.name ORDER BY a.name`)
		if want := []string{"Corn 14", "Corn 2 6", "Corn 3 8", "Corn 4 31", "Corn Crib 1"}; !slices.Equal(got, want) {
			t.Errorf("%s the field has %v, want %v", when, got, want)
		}
	}
	check("on a new install")
	// Corn 4 is Corn 3 with the other plant of the sheet.
	if got := column(t, f, `SELECT string_agg(concat_ws(' ', s.state, s.src_x, s.src_y, (SELECT string_agg(tag, ',' ORDER BY tag) FROM asset_state_tag WHERE state_id = s.id)), '; ' ORDER BY s.state)
	    FROM asset_state s JOIN asset a ON a.id = s.asset_id WHERE a.name IN ('Corn 3', 'Corn 4') GROUP BY a.name ORDER BY a.name`); len(got) != 2 || strings.Count(got[0], ";") != 4 ||
		got[1] != strings.NewReplacer(" 0 month", " 76 month").Replace(got[0]) {
		t.Errorf("Corn 3 and Corn 4 are\n%s", strings.Join(got, "\n"))
	}

	// On earth, and no plant on a tree.
	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
	if err != nil {
		t.Fatal(err)
	}
	trees := map[sim.TilePos]string{}
	for _, o := range w.VillageObjects {
		if a := w.Assets[o.AssetID]; a != nil && a.Category == "tree" {
			trees[o.Pos.Tile()] = a.Name
		}
	}
	for id, o := range w.VillageObjects {
		if a := w.Assets[o.AssetID]; a == nil || !sim.FollowsTheYear(a) {
			continue
		}
		tile := o.Pos.Tile()
		if tree := trees[tile]; tree != "" {
			t.Errorf("%s stands on the %s at %v", id, tree, tile)
		}
		if o.Attributable() || len(o.Refreshes) > 0 {
			t.Errorf("%s has a name or a stock: %+v", id, o)
		}
		if ground, _ := w.Terrain.At(tile.X, tile.Y); ground != sim.TerrainDirt {
			t.Errorf("%s stands on ground %d at %v", id, ground, tile)
		}
	}
	if err := SaveWorld(t.Context(), NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
		t.Fatal(err)
	}
	execAll(t, f, up)
	check("after a save and a rerun")

	const land = `SELECT md5(data) FROM village_terrain`
	with := column(t, f, land)[0]
	execAll(t, f, down)
	if n := buryingCount(t, f, `SELECT count(*) FROM village_object WHERE `+field); n != 1 { // the crib is not this migration's
		t.Errorf("%d things of the field are left", n)
	}
	without := column(t, f, land)[0]
	execAll(t, f, up)
	check("put back")
	if again := column(t, f, land)[0]; without == with || again != with {
		t.Errorf("the land was %s, is %s without the field and %s with it again", with, without, again)
	}
}
