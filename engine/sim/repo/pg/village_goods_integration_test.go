package pg

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// village_goods_integration_test.go — LLM-1683: goods that belong to a village, in the database.

const learnedPieRow = `INSERT INTO item_kind (name, display_label, display_label_singular, category, capabilities, origin, origin_key, origin_village, told_by) VALUES
	('eel_pie~3f9a1c20b7d4', 'Eel pie', 'slice of eel pie', 'food', '{portable}', '3f9a1c20-b7d4-4e55-8a10-000000000001', 'eel_pie', 'Beverly', '3f9a1c20-b7d4-4e55-8a10-000000000001');
	INSERT INTO item_satisfies (item_kind, attribute, amount) VALUES ('eel_pie~3f9a1c20b7d4', 'hunger', 6)`

// On a new install no good belongs to the village: all of them come with the game. The migration
// goes back and forth, runs twice, and its way back does not take a good away that somebody has.
func TestVillageGoodsMigration_Integration(t *testing.T) {
	f := newInstall(t)
	up, down := readMigrationsFile(t, "LLM-1683-goods-of-a-village_up.sql"), readMigrationsFile(t, "LLM-1683-goods-of-a-village_down.sql")
	kinds := NewItemKindsRepo(f.Pool)
	before, err := kinds.LoadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for kind, def := range before {
		if def.OfVillage || def.Origin != nil {
			t.Errorf("%s is no shared good: %+v", kind, def)
		}
	}

	execAll(t, f, up, learnedPieRow, `INSERT INTO thing (id, kind, qty, actor_id)
		SELECT (SELECT max(id) + 1 FROM thing), 'eel_pie~3f9a1c20b7d4', 2, id FROM actor ORDER BY id LIMIT 1`)
	after, err := kinds.LoadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	pie := after["eel_pie~3f9a1c20b7d4"]
	if pie == nil || !pie.Learned() || pie.Origin.Key != "eel_pie" || pie.DisplayLabel != "Eel pie of Beverly" || pie.CountNoun(1) != "slice of eel pie of Beverly" || !pie.Consumable() {
		t.Fatalf("loaded %+v", pie)
	}

	if _, err := f.Pool.Exec(t.Context(), down); err == nil {
		t.Error("the down takes away a good that somebody has")
	}
	execAll(t, f, `DELETE FROM thing WHERE kind = 'eel_pie~3f9a1c20b7d4'`, down)
	if n := count(t, f, `SELECT count(*) FROM item_kind`); n != len(before) {
		t.Errorf("%d kinds after the down, %d before the up", n, len(before))
	}

	// A village whose owner has added a good before the upgrade, and the game one after it.
	execAll(t, f, `INSERT INTO item_kind (name, display_label, category) VALUES ('samp', 'Samp', 'food')`,
		up, `INSERT INTO item_kind (name, display_label, category) VALUES ('new_ware', 'New ware', 'craft')`, up)
	if got := column(t, f, `SELECT name FROM item_kind WHERE of_village`); len(got) != 1 || got[0] != "samp" {
		t.Errorf("the owner's own goods are %v", got)
	}
}

// What the database itself refuses.
func TestVillageGoodsRules_Integration(t *testing.T) {
	f := newInstall(t)
	execAll(t, f, learnedPieRow)
	for what, sql := range map[string]string{
		"the same good twice":                       strings.Replace(learnedPieRow, "eel_pie~3f9a1c20b7d4", "eel_pie~000000000000", 1),
		"a village and no key":                      `UPDATE item_kind SET origin = gen_random_uuid() WHERE name = 'bread'`,
		"a learned good with the key of an own one": `UPDATE item_kind SET name = 'eel_pie' WHERE origin IS NOT NULL`,
		"a learned good that is our own":            `UPDATE item_kind SET of_village = true WHERE origin IS NOT NULL`,
	} {
		if _, err := f.Pool.Exec(t.Context(), sql); err == nil {
			t.Errorf("%s: no error", what)
		}
	}
}

// item/set settles whose a good is when it makes the kind, and never after that.
func TestVillageGoodsUpsert_Integration(t *testing.T) {
	f := newInstall(t)
	kinds := NewItemKindsRepo(f.Pool)
	put := func(def sim.ItemKindDef) {
		t.Helper()
		if err := kinds.UpsertItemKind(t.Context(), def); err != nil {
			t.Fatal(err)
		}
	}
	put(sim.ItemKindDef{Name: "eel_pie", DisplayLabel: "Eel pie", Category: "food", OfVillage: true})
	put(sim.ItemKindDef{Name: "eel_pie", DisplayLabel: "Eel pasty", Category: "food"})
	put(sim.ItemKindDef{Name: "bread", DisplayLabel: "Bread", Category: "food", OfVillage: true})
	execAll(t, f, learnedPieRow)
	if err := kinds.UpsertItemKind(t.Context(), sim.ItemKindDef{Name: "eel_pie~3f9a1c20b7d4", DisplayLabel: "Ours now", Category: "food"}); err == nil {
		t.Error("a good of another village is edited")
	}
	all, err := kinds.LoadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if pie := all["eel_pie~3f9a1c20b7d4"]; pie.DisplayLabel != "Eel pie of Beverly" {
		t.Errorf("%+v", pie)
	}
	if pie := all["eel_pie"]; !pie.OfVillage || pie.DisplayLabel != "Eel pasty" {
		t.Errorf("%+v", pie)
	}
	if all["bread"].OfVillage {
		t.Error("bread belongs to the village after an edit")
	}
}

// The starter village has the owner's own goods and none of other villages, also when somebody
// has one in his pack, and it loads.
func TestStarterWithoutLearnedGoods_Integration(t *testing.T) {
	f := livingVillage(t)
	execAll(t, f, learnedPieRow,
		`INSERT INTO item_kind (name, display_label, category, of_village) VALUES ('town_map', 'Map', 'material', true)`,
		`INSERT INTO thing (id, kind, qty, actor_id) SELECT (SELECT max(id) FROM thing) + row_number() OVER (), k.kind, 1, a.id
			FROM (SELECT id FROM actor WHERE llm_memory_agent IS NOT NULL ORDER BY id LIMIT 1) a, (VALUES ('eel_pie~3f9a1c20b7d4'), ('town_map')) k(kind)`)
	v := mustExport(t, f)
	if strings.Contains(string(v.SQL), "eel_pie") || strings.Contains(string(v.SQL), "origin") {
		t.Error("the starter village has a good of another village")
	}
	to := newFixture(t)
	execAll(t, to, string(v.SQL))
	if n := count(t, to, `SELECT count(*) FROM thing t JOIN item_kind k ON k.name = t.kind WHERE k.of_village AND t.kind = 'town_map'`); n != 1 {
		t.Errorf("%d maps that are the village's own", n)
	}
}
