package pg

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1561, part 3: the goods, the buy lines, and the orchard that grows.

const (
	orchardPrudence = "019dbcec-1149-7149-8a49-2cdb54680b86"
	orchardAdded    = `SELECT count(*) FROM village_object o JOIN asset a ON a.id = o.asset_id WHERE a.name LIKE 'Apple Tree%' AND o.x >= 124 * 32`
)

func mustCiderGoods(t *testing.T, f *integrationFixture, way string) {
	t.Helper()
	execAll(t, f, readMigrationsFile(t, "LLM-1561b-cider-goods_"+way+".sql"))
}

// seedOrchard puts the three pattern trees, their owner and the three buyers into a
// fresh database, with a man standing where a new tree comes.
func seedOrchard(t *testing.T, f *integrationFixture) (land []byte) {
	t.Helper()
	land = terrainBlob(sim.TerrainLightGrass)
	land[(-2+sim.PadY)*sim.MapW+127+sim.PadX] = sim.TerrainCobblestone
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO village_terrain (id, width, height, data) VALUES (1, $1, $2, $3)
		  ON CONFLICT (id) DO UPDATE SET width = EXCLUDED.width, height = EXCLUDED.height, data = EXCLUDED.data`, []any{sim.MapW, sim.MapH, land}},
		{`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES
		  ($1, 'Prudence Ward', 'p', 60, 5), ('70419d0c-3668-428c-8bd8-633993c3aa60', 'Hannah Boggs', 'h', 61, 5),
		  ('019da6b2-7074-7b19-ab19-89b6fc3a29a1', 'John Ellis', 'j', 64, 5), ('019dcac2-e78a-715e-91b7-101f339b0891', 'Josiah Thorne', 't', 65, 5),
		  ($2, 'Test Loafer', 'l', 128, -19)`, []any{orchardPrudence, ciderLoafer}},
		{`INSERT INTO attribute_definition (slug, display_name) VALUES ('herbalist', 'Herbalist'), ('innkeeper', 'Innkeeper'), ('tavernkeeper', 'Tavernkeeper'), ('merchant', 'Merchant') ON CONFLICT DO NOTHING`, nil},
		{`INSERT INTO actor_attribute (actor_id, slug, params) VALUES
		  ('` + orchardPrudence + `', 'herbalist', '{"restock":[{"max":5,"item":"sage","source":"forage"},{"max":10,"item":"apples","source":"forage"}]}'),
		  ('70419d0c-3668-428c-8bd8-633993c3aa60', 'innkeeper', '{"restock":[{"max":6,"item":"flour","source":"buy"}]}'),
		  ('019da6b2-7074-7b19-ab19-89b6fc3a29a1', 'tavernkeeper', '{"restock":[{"max":20,"item":"ale","source":"produce"}]}'),
		  ('019dcac2-e78a-715e-91b7-101f339b0891', 'merchant', '{"restock":[{"max":8,"item":"apples","source":"buy"}]}')`, nil},
		{`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, current_state, entry_policy, snapshot_gen)
		  SELECT v.id::uuid, v.x, v.y, a.id, 'Apple Tree', '` + orchardPrudence + `', 'winter-snowy', 'closed', 7
		    FROM (VALUES ('019da68d-f208-77af-b331-b64de9723109', 3495.9, -557.3, 'Apple Tree'), ('019da68b-e156-776e-a0e4-46c8c3b2f2f5', 3056.6, -527.2, 'Apple Tree 2'),
		                 ('019da68e-1ac4-75f4-9164-ad6bfb303a5d', 3287.5, -567.4, 'Apple Tree 3')) v (id, x, y, art) JOIN asset a ON a.name = v.art`, nil},
		{`INSERT INTO object_refresh (object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, last_refresh_at, gather_item, snapshot_gen)
		  SELECT id, 0, 0, 3, 'periodic', 168, '2026-12-20', 'apples', 7 FROM village_object`, nil},
		{`INSERT INTO setting (key, value) VALUES ('pricing_overrides', '{"iron":{"pin":8}}') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, nil},
	} {
		if _, err := f.Pool.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatalf("seed: %v\n%.200s", err, q.sql)
		}
	}
	seedBuryingWorldState(t, f)
	return land
}

func ciderGoodsRows(t *testing.T, f *integrationFixture) (s string) {
	t.Helper()
	if err := f.Pool.QueryRow(t.Context(), `SELECT concat_ws(E'\n',
		(SELECT jsonb_agg(to_jsonb(o) ORDER BY o.id) FROM village_object o),
		(SELECT jsonb_agg(to_jsonb(r) - 'id' ORDER BY r.object_id) FROM object_refresh r),
		(SELECT jsonb_agg(to_jsonb(a) ORDER BY a.actor_id, a.slug) FROM actor_attribute a),
		(SELECT value::jsonb FROM setting WHERE key = 'pricing_overrides'),
		(SELECT count(*) FROM item_kind), (SELECT count(*) FROM item_recipe), (SELECT count(*) FROM asset_state_tag))`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCiderGoodsMigration_Integration(t *testing.T) {
	f := newFixture(t)
	// The template ran the up with nobody in the village: the goods, and no trees.
	if n := buryingCount(t, f, `SELECT count(*) FROM item_recipe WHERE output_item IN ('cider', 'cider_keg')`); n != 2 {
		t.Fatalf("an empty village has %d cider recipes, want 2", n)
	}
	before := seedOrchard(t, f)
	mustCiderGoods(t, f, "down")
	was := ciderGoodsRows(t, f)
	mustCiderGoods(t, f, "up")
	first := ciderGoodsRows(t, f)
	mustCiderGoods(t, f, "up")
	if ciderGoodsRows(t, f) != first {
		t.Error("the rerun changed the village")
	}
	for _, c := range []struct {
		what, sql string
		want      int
	}{
		{"new trees, each Prudence's, bare in winter as the old ones", orchardAdded + ` AND o.owner_actor_id = '` + orchardPrudence + `' AND o.current_state = 'winter-snowy' AND o.display_name = 'Apple Tree' AND o.snapshot_gen = 7`, 20},
		{"kinds of tree among them", `SELECT count(DISTINCT o.asset_id) FROM village_object o WHERE o.x >= 124 * 32`, 3},
		{"rows of fruit, three each", `SELECT count(*) FROM object_refresh r JOIN village_object o ON o.id = r.object_id WHERE o.x >= 124 * 32 AND r.max_quantity = 3 AND r.gather_item = 'apples' AND r.last_refresh_at IS NOT NULL`, 20},
		{"trees on one tile", `SELECT count(*) FROM (SELECT 1 FROM village_object GROUP BY floor(x / 32), floor(y / 32) HAVING count(*) > 1) d`, 0},
		{"buyers of cider", `SELECT count(*) FROM actor_attribute WHERE params->'restock' @> '[{"item":"cider","source":"buy"}]'`, 3},
		{"Prudence's apples", `SELECT count(*) FROM actor_attribute WHERE params->'restock' = '[{"max":5,"item":"sage","source":"forage"},{"max":40,"item":"apples","source":"forage"}]'`, 1},
		{"both overrides", `SELECT count(*) FROM setting WHERE key = 'pricing_overrides' AND value::jsonb = '{"iron":{"pin":8},"cider_keg":{"pin":40}}'`, 1},
		{"levels of the heap", `SELECT count(*) FROM asset_state_tag WHERE tag LIKE 'stock-apples-%'`, 4},
		{"the man, a step out of the new tree", `SELECT count(*) FROM actor WHERE id = '` + ciderLoafer + `' AND current_x = 128 AND current_y = -18`, 1},
	} {
		if n := buryingCount(t, f, c.sql); n != c.want {
			t.Errorf("%s: %d, want %d", c.what, n, c.want)
		}
	}
	after, dirt := buryingLand(t, f), 0
	for i := range after {
		if after[i] != before[i] {
			dirt++
			if after[i] != sim.TerrainDirt {
				t.Errorf("tile %d went from %d to %d", i, before[i], after[i])
			}
		}
	}
	if dirt != 22*21-1 { // the one cobble stays
		t.Errorf("%d tiles of new earth, want %d", dirt, 22*21-1)
	}

	mustCiderGoods(t, f, "down")
	if got := ciderGoodsRows(t, f); got != was {
		t.Errorf("the down did not put the rows back:\n got %s\nwant %s", got, was)
	}
	if !bytes.Equal(buryingLand(t, f), before) {
		t.Error("the down did not put the land back")
	}
}

// What the engine loads from it: the recipes, the pin, and the trees through a save.
func TestCiderGoodsLoad_Integration(t *testing.T) {
	f := newFixture(t)
	seedOrchard(t, f)
	mustCiderGoods(t, f, "up")
	recipes, err := NewRecipesRepo(f.Pool).LoadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	keg, mug := recipes[sim.CiderKeg], recipes["cider"]
	if keg == nil || mug == nil {
		t.Fatal("no recipes")
	}
	if got := sim.CycleDurationSeconds(keg); got != 4*3600 || keg.OutputQty != 1 || len(keg.Inputs) != 1 || keg.Inputs[0].Qty != 10 {
		t.Errorf("a keg takes %d s, gives %d, of %v", got, keg.OutputQty, keg.Inputs)
	}
	if got := sim.CycleDurationSeconds(mug); got != 1800 || mug.OutputQty != 20 {
		t.Errorf("tapping takes %d s and gives %d", got, mug.OutputQty)
	}
	var raw string
	if err := f.Pool.QueryRow(t.Context(), `SELECT value FROM setting WHERE key = 'pricing_overrides'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	overrides, err := sim.ParsePricingOverrides(raw)
	if err != nil || overrides[sim.CiderKeg].Pin == nil || *overrides[sim.CiderKeg].Pin != 40 {
		t.Errorf("overrides %v, %v", overrides, err)
	}
}

func TestCiderGoodsMigrationRefuses_Integration(t *testing.T) {
	for _, c := range []struct{ name, way, change, want string }{
		{"a thing where the orchard grows", "up", `INSERT INTO village_object (x, y, asset_id, display_name) SELECT 4400, -300, id, '' FROM asset WHERE name = 'Apple Heap'`, "stand where the orchard grows"},
		{"woods there", "up", `UPDATE village_terrain SET data = set_byte(data, (-10 + height - 68) * width + 140 + width - 160, 8)`, "not open ground"},
		{"a pattern tree sold", "up", `UPDATE village_object SET owner_actor_id = '` + ciderLoafer + `' WHERE id = '019da68d-f208-77af-b331-b64de9723109'`, "orchard is not as it was"},
		{"nobody to pick", "up", `UPDATE actor_attribute SET params = '{}' WHERE slug = 'herbalist'`, "no line for picking apples"},
		{"somebody makes cider", "down", `UPDATE actor_attribute SET params = '{"restock":[{"item":"cider_keg","source":"produce","max":45}]}' WHERE slug = 'innkeeper'`, "still makes or buys"},
		{"somebody holds a mug", "down", `INSERT INTO actor_inventory (actor_id, item_kind, quantity) VALUES ('` + orchardPrudence + `', 'cider', 1)`, "violates foreign key"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			seedOrchard(t, f)
			if c.way == "down" {
				mustCiderGoods(t, f, "up")
			}
			if tag, err := f.Pool.Exec(t.Context(), c.change); err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("change: %v, %d rows", err, tag.RowsAffected())
			}
			before := ciderGoodsRows(t, f)
			_, err := f.Pool.Exec(t.Context(), readMigrationsFile(t, "LLM-1561b-cider-goods_"+c.way+".sql"))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			f.Pool.Reset()
			if ciderGoodsRows(t, f) != before {
				t.Error("a refused run changed the village")
			}
		})
	}
}
