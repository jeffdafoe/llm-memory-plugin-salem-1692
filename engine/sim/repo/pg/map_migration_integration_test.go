package pg

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1646: a new install has a map of its own, and the keeper of its store, who has another name
// than ours there, has the line to buy maps and three of them.
func TestMapMigration_Integration(t *testing.T) {
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1683c-map-of-the-village_up.sql"), readMigrationsFile(t, "LLM-1683c-map-of-the-village_down.sql")
	const keeper = `(SELECT owner_actor_id::uuid FROM village_object WHERE 'distributor' = ANY(tags))`
	lines := func() int {
		return count(t, f, `SELECT count(*) FROM actor_attribute, jsonb_array_elements(params->'restock') e
			WHERE actor_id = `+keeper+` AND e = '{"item": "map", "source": "buy", "max": 3}'`)
	}
	maps := func() int {
		return count(t, f, `SELECT COALESCE(sum(qty), 0) FROM thing WHERE kind = 'map' AND place = 'pack' AND actor_id = `+keeper)
	}
	has := func(when string, wantLines, wantMaps int) {
		t.Helper()
		if l, m := lines(), maps(); l != wantLines || m != wantMaps {
			t.Errorf("%s: %d lines and %d maps, want %d and %d", when, l, m, wantLines, wantMaps)
		}
	}
	has("a new install", 1, 3)
	allLines := `SELECT count(*) FROM actor_attribute, jsonb_array_elements(params->'restock')`
	others, things := count(t, f, allLines)-1, count(t, f, `SELECT count(*) FROM thing`)-1

	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), true)
	if err != nil {
		t.Fatal(err)
	}
	def := w.ItemKinds[sim.VillageMapKind]
	if !def.IsOurMap() || def.DisplayLabel != "Map of "+w.VillageName() || def.CountNoun(2) != "maps of "+w.VillageName() || def.Ours.Label != "Map" || def.CarryMax != 5 {
		t.Errorf("the engine has %+v", def)
	}
	if r := w.Recipes[sim.VillageMapKind]; r == nil || r.WholesalePrice != 4 || r.RetailPrice != 8 || len(r.Inputs) != 0 {
		t.Errorf("the price is %+v", r)
	}

	// He sells them, and the migration runs again.
	execAll(t, f, `DELETE FROM thing WHERE kind = 'map'`, up)
	has("a second run after they are sold", 1, 0)

	execAll(t, f, down)
	has("after the down", 0, 0)
	if n, l, th := count(t, f, `SELECT count(*) FROM item_kind WHERE name = 'map'`), count(t, f, allLines), count(t, f, `SELECT count(*) FROM thing`); n != 0 || l != others || th != things {
		t.Errorf("the down leaves %d kinds, %d lines of %d and %d things of %d", n, l, others, th, things)
	}
	execAll(t, f, up)
	has("up again", 1, 3)

	// An owner has a good of his own with this key. It stays as it is, and so does what people have.
	execAll(t, f, down, `INSERT INTO item_kind (name, display_label, category, capabilities, of_village) VALUES ('map', 'Old map', 'craft', '{portable}', true)`,
		`INSERT INTO item_recipe (output_item, output_qty, rate_qty, rate_per_hours, inputs, wholesale_price, retail_price) VALUES ('map', 1, 1, 1, '[]', 1, 2)`,
		`INSERT INTO thing (id, kind, qty, actor_id) SELECT (SELECT max(id) + 1 FROM thing), 'map', 5, `+keeper)
	if _, err := f.Pool.Exec(t.Context(), up); err == nil {
		t.Error("the owner's own good has become the map of the village")
	}
	has("with an owner's own good", 0, 5)
	if n := count(t, f, `SELECT count(*) FROM item_kind k JOIN item_recipe r ON r.output_item = k.name WHERE k.name = 'map' AND k.display_label = 'Old map' AND r.retail_price = 2`); n != 1 {
		t.Error("his good or its price is another one")
	}
}
