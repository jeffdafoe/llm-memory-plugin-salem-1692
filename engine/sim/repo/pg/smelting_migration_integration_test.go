package pg

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestSmeltingMigration_Integration replays LLM-1261 slice 3
// (LLM-1261-smelting), the ironmaster's trade. The fixture has already run every
// up on an empty database, where the live-only rows (Malcolm, the placed pit)
// do not exist, so only the reference data is there. The test then seeds the
// live rows as they stand on prod and checks:
//
//   - the up activates Malcolm once (agent, role, +20 coins, the kit) and sets
//     up his trade and the pit's stock;
//   - a re-apply after he has earned and spent keeps his purse and does not
//     issue the kit again, while it does restore a hand-edited trade list;
//   - the factor setting goes 10 -> 4 once; a re-apply leaves an operator's
//     later value alone, and the down leaves the setting as it finds it;
//   - the down stops smelting without losing anything held or traded: with ore
//     held (by anyone), traded, or yielded by another source, bog_ore stays
//     with every holding; with nothing left naming it, it goes; only the
//     pinned pit's stock rows go;
//   - the down twice, an operator's unlink, then the up again, restore the
//     trade and the link with no second purse or kit.
func TestSmeltingMigration_Integration(t *testing.T) {
	f := beforeThings(t, newFixture(t))
	ctx := context.Background()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatalf("findMigrationsDir: %v", err)
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}
	up, down := read("LLM-1261-smelting_up.sql"), read("LLM-1261-smelting_down.sql")
	run := func(name, sql string) {
		t.Helper()
		if _, err := f.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// one reads a single value as text; "" when the row is absent.
	one := func(sql string) string {
		t.Helper()
		var s *string
		if err := f.Pool.QueryRow(ctx, "SELECT ("+sql+")::text").Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		if s == nil {
			return ""
		}
		return *s
	}

	const (
		malcolm  = "5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f"
		pit      = "46877000-5e16-4360-9a3f-e579b4d070a0"
		pitAsset = "e36933ce-6874-42bf-8a8e-79be9432878a"
		other    = "22222222-1261-4000-8000-000000000002"
	)
	ironRecipe := `SELECT concat_ws(' ', output_qty, rate_qty, rate_per_hours, inputs::text) FROM item_recipe WHERE output_item = 'iron'`
	wantIron := `1 2 3 [{"qty": 2, "item": "bog_ore"}, {"qty": 1, "item": "firewood"}]`
	bogOre := `SELECT count(*) FROM item_kind WHERE name = 'bog_ore'`
	pitDefault := `SELECT string_agg(concat_ws(' ', amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours), ';') FROM asset_refresh_default WHERE asset_id = '` + pitAsset + `'`

	// Reference data from the fixture's replay, on a database with no actors.
	if got := one(`SELECT concat_ws(' ', category, sort_order, capabilities::text) FROM item_kind WHERE name = 'bog_ore'`); got != "material 398 {portable}" {
		t.Errorf("bog_ore item = %q", got)
	}
	if got := one(`SELECT concat_ws(' ', wholesale_price, retail_price, inputs::text) FROM item_recipe WHERE output_item = 'bog_ore'`); got != "1 2 []" {
		t.Errorf("bog_ore anchor = %q", got)
	}
	if got := one(ironRecipe); got != wantIron {
		t.Errorf("iron recipe = %q, want %q", got, wantIron)
	}
	if got := one(pitDefault); got != "0 6 6 periodic 6" {
		t.Errorf("pit default = %q", got)
	}

	// The live rows as prod has them before the deploy: Malcolm made by
	// npc/create (0 coins, no agent), the placed pit, the factor setting.
	// firewood and the two attribute definitions are live catalog rows too.
	run("seed the live rows", `
		INSERT INTO item_kind (name, display_label, category) VALUES ('firewood', 'Firewood', 'material') ON CONFLICT (name) DO NOTHING;
		INSERT INTO attribute_definition (slug, display_name, scope) VALUES ('merchant', 'Merchant', 'actor'), ('businessowner', 'Business owner', 'actor') ON CONFLICT (slug) DO NOTHING;
		INSERT INTO actor (id, display_name, current_x, current_y, coins) VALUES ('`+malcolm+`', 'Malcolm Reid', 0, 0, 0);
		INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('`+pit+`', 3455, 300, '`+pitAsset+`', 'dug');
		INSERT INTO setting (key, value) VALUES ('visitor_factor_iron_units', '10')`)
	run("up with the live rows", up)

	malcolmRow := `SELECT concat_ws(' ', llm_memory_agent, role, coins) FROM actor WHERE id = '` + malcolm + `'`
	merchant := `SELECT params::text FROM actor_attribute WHERE actor_id = '` + malcolm + `' AND slug = 'merchant'`
	wantMerchant := `{"restock": [{"max": 10, "item": "iron", "source": "produce"}, {"max": 8, "item": "bog_ore", "source": "forage"}, {"max": 4, "item": "firewood", "source": "buy"}]}`
	manner := `SELECT params::text FROM actor_attribute WHERE actor_id = '` + malcolm + `' AND slug = 'businessowner'`
	holdings := func(actor string) string {
		return `SELECT string_agg(item_kind || '=' || quantity, ' ' ORDER BY item_kind) FROM actor_inventory WHERE actor_id = '` + actor + `'`
	}
	pitRows := `SELECT string_agg(concat_ws(' ', amount, max_quantity, refresh_mode, refresh_period_hours), ';') FROM object_refresh WHERE object_id = '` + pit + `'`
	factor := `SELECT value FROM setting WHERE key = 'visitor_factor_iron_units'`

	checkTrade := func(stage string) {
		t.Helper()
		if got := one(merchant); got != wantMerchant {
			t.Errorf("%s: merchant = %q", stage, got)
		}
		if got := one(manner); got != `{"flavor": "reserved"}` {
			t.Errorf("%s: businessowner = %q", stage, got)
		}
		if got := one(pitRows); got != "0 6 periodic 6" {
			t.Errorf("%s: pit stock rows = %q, want exactly one", stage, got)
		}
		if got := one(ironRecipe); got != wantIron {
			t.Errorf("%s: iron recipe = %q", stage, got)
		}
	}
	checkTrade("up")
	if got := one(factor); got != "4" {
		t.Errorf("up: factor iron = %q, want 4", got)
	}
	if got := one(malcolmRow); got != "zbbs-malcolm-reid ironmaster 20" {
		t.Errorf("up: Malcolm = %q, want activated with 20 coins", got)
	}
	if got := one(holdings(malcolm)); got != "bog_ore=4 firewood=2" {
		t.Errorf("up: kit = %q", got)
	}

	// He works: earns, spends, uses up his ore (the row goes when it reaches
	// zero) and some firewood. A re-apply leaves all of that as it is.
	run("he works", `UPDATE actor SET coins = 33 WHERE id = '`+malcolm+`';
		DELETE FROM actor_inventory WHERE actor_id = '`+malcolm+`' AND item_kind = 'bog_ore';
		UPDATE actor_inventory SET quantity = 1 WHERE actor_id = '`+malcolm+`' AND item_kind = 'firewood'`)
	run("up again", up)
	checkTrade("up again")
	if got := one(malcolmRow); got != "zbbs-malcolm-reid ironmaster 33" {
		t.Errorf("up again: Malcolm = %q, want his own 33 coins kept", got)
	}
	if got := one(holdings(malcolm)); got != "firewood=1" {
		t.Errorf("up again: holdings = %q, want no second kit", got)
	}

	// An operator's later factor value survives a re-apply.
	run("operator sets 6", `UPDATE setting SET value = '6' WHERE key = 'visitor_factor_iron_units'`)
	run("up over an operator value", up)
	if got := one(factor); got != "6" {
		t.Errorf("up overwrote the operator's factor value: %q", got)
	}

	// A hand edit to his trade is put right by a re-apply.
	run("corrupt", `UPDATE actor_attribute SET params = '{"restock": []}' WHERE actor_id = '`+malcolm+`' AND slug = 'merchant';
		UPDATE actor_attribute SET params = '{}' WHERE actor_id = '`+malcolm+`' AND slug = 'businessowner'`)
	run("up repairs the trade", up)
	checkTrade("up repairs the trade")

	checkStopped := func(stage string) {
		t.Helper()
		if got := one(ironRecipe); got != "1 1 1 []" {
			t.Errorf("%s: iron recipe = %q, want 1 1 1 []", stage, got)
		}
		if got := one(`SELECT count(*) FROM actor_attribute WHERE actor_id = '` + malcolm + `'`); got != "0" {
			t.Errorf("%s: Malcolm keeps %s trade attributes", stage, got)
		}
		if got := one(pitRows); got != "" {
			t.Errorf("%s: pit rows = %q", stage, got)
		}
		if got := one(pitDefault); got != "" {
			t.Errorf("%s: pit default = %q", stage, got)
		}
		if got := one(malcolmRow); got != "zbbs-malcolm-reid ironmaster 33" {
			t.Errorf("%s: Malcolm = %q; the down keeps his activation", stage, got)
		}
		if got := one(factor); got != "6" {
			t.Errorf("%s: factor iron = %q; the down leaves it as it finds it", stage, got)
		}
	}

	// Ore held by someone else, with no trade on record: the down stops
	// smelting and keeps bog_ore and the holding.
	run("someone holds ore", `INSERT INTO actor (id, display_name, current_x, current_y) VALUES ('`+other+`', 'Other', 0, 0);
		INSERT INTO actor_inventory (actor_id, item_kind, quantity) VALUES ('`+other+`', 'bog_ore', 3)`)
	run("down with ore held elsewhere", down)
	checkStopped("down with ore held elsewhere")
	if got := one(bogOre); got != "1" {
		t.Error("down deleted bog_ore while someone holds it")
	}
	if got := one(holdings(other)); got != "bog_ore=3" {
		t.Errorf("down touched another's ore: %q", got)
	}

	// A trade on record keeps the item too, once nobody holds any.
	run("the ore is traded away", `DELETE FROM actor_inventory WHERE actor_id = '`+other+`';
		INSERT INTO pay_ledger (id, buyer_id, seller_id, offered_amount, state, ready_by, fulfillment_status, item_kind)
		VALUES (990001, 'x', '`+other+`', 1, 'pending', CURRENT_DATE, 'pending', 'bog_ore')`)
	run("down with a trade on record", down)
	if got := one(bogOre); got != "1" {
		t.Error("down deleted bog_ore with a trade on record")
	}

	// So does another source that yields it, whose row the down leaves alone.
	run("forget the trade; another source", `DELETE FROM pay_ledger WHERE id = 990001;
		INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('`+other+`', 0, 0, '`+pitAsset+`', 'dug');
		INSERT INTO object_refresh (object_id, attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item)
		VALUES ('`+other+`', NULL, 0, 2, 2, 'periodic', 6, 'bog_ore')`)
	run("down with another source", down)
	if got := one(bogOre); got != "1" {
		t.Error("down deleted bog_ore while another source yields it")
	}
	if got := one(`SELECT count(*) FROM object_refresh WHERE object_id = '` + other + `'`); got != "1" {
		t.Error("down removed another source's stock row")
	}

	// Nothing left naming it: the item goes.
	run("remove the other source", `DELETE FROM village_object WHERE id = '`+other+`'`)
	run("down", down)
	checkStopped("down")
	if got := one(bogOre); got != "0" {
		t.Error("bog_ore stayed with nothing naming it")
	}
	run("down again", down)
	checkStopped("down again")

	// Slice 2's down refuses while a rest default uses its assets; with this
	// down done it no longer does. (Its placement guard still sees the pit, so
	// drop that first.)
	run("unplace the pit", `DELETE FROM village_object WHERE id = '`+pit+`'`)
	run("slice 2 down", read("LLM-1261-bloomery-art_down.sql"))
	run("slice 2 up", read("LLM-1261-bloomery-art_up.sql"))
	run("replace the pit", `INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('`+pit+`', 3455, 300, '`+pitAsset+`', 'dug')`)

	// An operator unlinks him (as the down's comment allows) and restores the
	// factor to 10. The up again: the trade comes back and he is linked again,
	// with no second purse or kit (his role marks that he had them), and the
	// restored 10 is cut to 4 again, as both migrations' comments say.
	run("unlink and restore the factor", `UPDATE actor SET llm_memory_agent = NULL WHERE id = '`+malcolm+`';
		UPDATE setting SET value = '10' WHERE key = 'visitor_factor_iron_units'`)
	run("up after down", up)
	checkTrade("up after down")
	if got := one(malcolmRow); got != "zbbs-malcolm-reid ironmaster 33" {
		t.Errorf("up after down: Malcolm = %q, want linked again with no second purse", got)
	}
	if got := one(factor); got != "4" {
		t.Errorf("up after down: factor iron = %q, want a restored 10 cut to 4", got)
	}
	if got := one(holdings(malcolm)); got != "firewood=1" {
		t.Errorf("up after down: holdings = %q, want no second kit", got)
	}
}
