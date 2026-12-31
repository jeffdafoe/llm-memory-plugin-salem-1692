package pg

import (
	"slices"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1626: the catalog has the Road Sign, which can lead to another village, and nothing
// damages it. Without it, those that stand are Wood Sign Posts and lead where they did.
func TestRoadSignAssetMigration_Integration(t *testing.T) {
	const sign, post, village = "16260000-0000-4000-8000-000000000001", "796d76b4-9a3b-4541-9852-98d389c1906a", "22222222-2222-4222-8222-222222222222"
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1626-road-sign_up.sql"), readMigrationsFile(t, "LLM-1626-road-sign_down.sql")
	check := func(when string) {
		t.Helper()
		got := column(t, f, `SELECT concat_ws(' ', a.name, a.category, a.default_state, a.anchor_x, a.anchor_y, a.render_scale, a.is_obstacle, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h,
		    (SELECT count(*) FROM asset_state_tag t WHERE t.state_id = s.id)) FROM asset a JOIN asset_state s ON s.asset_id = a.id WHERE a.id = '`+sign+`'`)
		if want := []string{"Road Sign sign default 0.5 0.85 1 f default res://assets/trees/road-sign.png 0 0 96 96 0"}; !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	check("on a new install")
	execAll(t, f, up)
	check("after a rerun")

	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, leads_to, snapshot_gen, placed_by)
	    VALUES ('16260000-0000-4000-8000-0000000000ff', 16, 16, '`+sign+`', 'Beverly road', ARRAY['`+village+`']::uuid[], 7, 'home')`)
	leads := func(when, asset string) {
		t.Helper()
		w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
		if err != nil {
			t.Fatal(err)
		}
		o := w.VillageObjects["16260000-0000-4000-8000-0000000000ff"]
		if o == nil || !o.IsRoadSign() || o.AssetID != sim.AssetID(asset) || !slices.Equal(o.LeadsTo, []string{village}) || w.Assets[o.AssetID].Category != sim.AssetCategorySign {
			t.Errorf("%s the sign is %+v", when, o)
		}
	}
	leads("with the asset", sign)
	execAll(t, f, down)
	leads("after the down", post)
	if left := column(t, f, `SELECT name FROM asset WHERE id = '`+sign+`'`); len(left) > 0 {
		t.Errorf("left after the down: %v", left)
	}
	execAll(t, f, up)
	check("put back")
}
