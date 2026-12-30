package pg

import (
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const cornCrib = "16230000-0000-4000-8000-0000000000c1"

// LLM-1623: a new install has the crib with corn in it, its farmer knows it, the four trades
// have their lines, and each new village has the crib at its field.
func TestCornGoodsMigration_Integration(t *testing.T) {
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1623b-corn-goods_up.sql"), readMigrationsFile(t, "LLM-1623b-corn-goods_down.sql")
	lines := func() []string {
		t.Helper()
		return column(t, f, `SELECT concat_ws(' ', t.slug, e->>'item', e->>'source', e->>'max') FROM actor_attribute t, jsonb_array_elements(t.params->'restock') e
		   WHERE e->>'item' IN ('corn', 'cornmeal', 'hasty_pudding') ORDER BY 1`)
	}
	want := []string{"farmer corn forage 10", "innkeeper cornmeal buy 6", "merchant corn buy 20", "merchant cornmeal buy 10",
		"merchant cornmeal produce 10", "tavernkeeper cornmeal buy 6", "tavernkeeper hasty_pudding produce 12"}
	cakes := func() string {
		t.Helper()
		return column(t, f, `SELECT string_agg(i->>'item', ',' ORDER BY i->>'item') FROM item_recipe, jsonb_array_elements(inputs) i WHERE output_item = 'journeycake'`)[0]
	}
	pins := func() string {
		t.Helper()
		return column(t, f, `SELECT concat_ws(' ', value::jsonb #>> '{corn,pin}', value::jsonb #>> '{cornmeal,pin}') FROM setting WHERE key = 'pricing_overrides'`)[0]
	}
	check := func(when string, stock string) {
		t.Helper()
		if got := lines(); !slices.Equal(got, want) {
			t.Errorf("%s the trades have\n%s", when, strings.Join(got, "\n"))
		}
		if got := cakes(); got != "cornmeal,water" {
			t.Errorf("%s a journeycake is made of %s", when, got)
		}
		if got := pins(); got != "2 5" {
			t.Errorf("%s the pins are %q", when, got)
		}
		if got := column(t, f, `SELECT concat_ws(' ', r.available_quantity, r.max_quantity, r.gather_item, COALESCE(r.refresh_period_hours::text, 'never'))
		    FROM object_refresh r WHERE r.object_id = '`+cornCrib+`'`); !slices.Equal(got, []string{stock + " 480 corn never"}) {
			t.Errorf("%s the crib has %v", when, got)
		}
	}
	check("on a new install", "400")

	// The farmer knows it and takes from it, and it is still there after a save.
	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
	if err != nil {
		t.Fatal(err)
	}
	crib := w.VillageObjects[cornCrib]
	if crib == nil || !crib.Attributable() {
		t.Fatalf("the crib is %+v", crib)
	}
	moses := w.Actors[crib.OwnerActorID]
	if moses == nil || moses.KnownPlaces[sim.PlaceRef(cornCrib)] == nil || !moses.KnownPlaces[sim.PlaceRef(cornCrib)].HasAffordance("gather:corn") {
		t.Fatalf("its farmer does not know it: %+v", moses)
	}
	left := 370
	crib.Refreshes[0].AvailableQuantity = &left
	if err := SaveWorld(t.Context(), NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
		t.Fatal(err)
	}
	execAll(t, f, up)
	check("after a save and a rerun", "370")

	// What an operator tuned stays, and what is missing comes back.
	execAll(t, f, `UPDATE actor_attribute SET params = replace(replace(params::text, '{"max": 20, "item": "corn", "source": "buy"}', '{"max": 25, "item": "corn", "source": "buy"}'),
	    ', {"max": 6, "item": "cornmeal", "source": "buy"}', '')::jsonb WHERE params ? 'restock'`, up)
	want[2] = "merchant corn buy 25"
	check("after an operator's change", "370")

	const cakeOf = `UPDATE item_recipe SET inputs = '[{"item": "cornmeal", "qty": %s}, {"item": "water", "qty": 2}]' WHERE output_item = 'journeycake'`
	execAll(t, f, strings.Replace(cakeOf, "%s", "3", 1))
	if _, err := f.Pool.Exec(t.Context(), down); err == nil || !strings.Contains(err.Error(), "still made of corn") {
		t.Errorf("the down while a cake with other makings needs cornmeal: %v", err)
	}
	execAll(t, f, `ROLLBACK`, strings.Replace(cakeOf, "%s", "2", 1))
	check("after the refused down", "370")
	execAll(t, f, down)
	if n := buryingCount(t, f, `SELECT (SELECT count(*) FROM village_object WHERE id = '`+cornCrib+`') + (SELECT count(*) FROM object_refresh WHERE gather_item = 'corn')`); n != 0 {
		t.Error("the crib stands after the down")
	}
	if got := lines(); len(got) > 0 || cakes() != "flour,water" {
		t.Errorf("after the down the trades have %v, and a journeycake is made of %s", got, cakes())
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM item_kind WHERE name IN ('corn', 'cornmeal', 'hasty_pudding')`); n != 0 {
		t.Errorf("%d goods are left after the down", n)
	}
	want[2] = "merchant corn buy 20"
	execAll(t, f, up)
	check("put back", "400")

	// Without the farmer there are the goods and nothing else.
	execAll(t, f, down, `DELETE FROM village_object WHERE owner_actor_id = '019da6ae-3376-73fc-8872-1cbb3ada1c78'`, `DELETE FROM actor WHERE id = '019da6ae-3376-73fc-8872-1cbb3ada1c78'`, up)
	if got := lines(); len(got) > 0 || cakes() != "flour,water" || buryingCount(t, f, `SELECT count(*) FROM item_kind WHERE name IN ('corn', 'cornmeal', 'hasty_pudding')`) != 3 {
		t.Errorf("without the farmer the trades have %v, and a journeycake is made of %s", got, cakes())
	}
}

// The crib stands at the head of its field in every new village.
func TestTheCribMovesWithItsField_Integration(t *testing.T) {
	const apart = `SELECT round(min(greatest(abs(c.x - o.x), abs(c.y - o.y))) / 32)::text FROM village_object c, village_object o JOIN asset a ON a.id = o.asset_id
	    WHERE c.id = '` + cornCrib + `' AND a.name = 'Carrots'`
	for _, seed := range []uint64{1, 2, 3} {
		f := newInstall(t)
		before := column(t, f, apart)[0]
		if _, err := LayVillageOut(t.Context(), f.Pool, seed); err != nil {
			t.Fatal(err)
		}
		if after := column(t, f, apart)[0]; after != before {
			t.Errorf("seed %d: the crib is %s tiles from the carrots, and was %s", seed, after, before)
		}
	}
}
