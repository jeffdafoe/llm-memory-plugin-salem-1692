package pg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSmeltingMigration_Integration replays LLM-1261 slice 3
// (LLM-1261-smelting), the ironmaster's trade. The fixture has already run every
// up on an empty database, where the live-only rows (Malcolm, the placed pit,
// the factor setting) do not exist, so only the reference data is there. The
// test then seeds those live rows as they stand on prod, reruns the up, and
// checks every row it promises; reruns it again to show a re-apply keeps what
// Malcolm holds and adds no second stock row; shows the down refusing once bog
// ore has been traded; and runs the down twice and the up once more.
func TestSmeltingMigration_Integration(t *testing.T) {
	f := newFixture(t)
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
	refuse := func(name, sql, want string) {
		t.Helper()
		_, err := f.Pool.Exec(ctx, sql)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: err = %v, want one containing %q", name, err, want)
		}
	}
	// one reads a single text value; "" when the row is absent.
	one := func(sql string) string {
		t.Helper()
		var s *string
		err := f.Pool.QueryRow(ctx, "SELECT ("+sql+")::text").Scan(&s)
		if err != nil {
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
	)
	ironRecipe := `SELECT concat_ws(' ', output_qty, rate_qty, rate_per_hours, inputs::text) FROM item_recipe WHERE output_item = 'iron'`
	wantIron := `1 2 3 [{"qty": 2, "item": "bog_ore"}, {"qty": 1, "item": "firewood"}]`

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
	if got := one(`SELECT concat_ws(' ', amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours) FROM asset_refresh_default WHERE asset_id = '` + pitAsset + `' AND gather_item = 'bog_ore'`); got != "0 6 6 periodic 6" {
		t.Errorf("pit default = %q", got)
	}

	// The live rows as prod has them before the deploy. firewood and the two
	// attribute definitions are live catalog rows too (no migration creates
	// them).
	run("seed the live rows", `
		INSERT INTO item_kind (name, display_label, category) VALUES ('firewood', 'Firewood', 'material') ON CONFLICT (name) DO NOTHING;
		INSERT INTO attribute_definition (slug, display_name, scope) VALUES ('merchant', 'Merchant', 'actor'), ('businessowner', 'Business owner', 'actor') ON CONFLICT (slug) DO NOTHING;
		INSERT INTO actor (id, display_name, current_x, current_y) VALUES ('`+malcolm+`', 'Malcolm Reid', 0, 0);
		INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('`+pit+`', 3455, 300, '`+pitAsset+`', 'dug');
		INSERT INTO setting (key, value) VALUES ('visitor_factor_iron_units', '10')`)
	run("up with the live rows", up)

	malcolmRow := `SELECT concat_ws(' ', llm_memory_agent, role, coins) FROM actor WHERE id = '` + malcolm + `'`
	merchant := `SELECT params::text FROM actor_attribute WHERE actor_id = '` + malcolm + `' AND slug = 'merchant'`
	wantMerchant := `{"restock": [{"max": 10, "item": "iron", "source": "produce"}, {"max": 8, "item": "bog_ore", "source": "forage"}, {"max": 4, "item": "firewood", "source": "buy"}]}`
	kit := `SELECT string_agg(item_kind || '=' || quantity, ' ' ORDER BY item_kind) FROM actor_inventory WHERE actor_id = '` + malcolm + `'`
	pitRows := `SELECT string_agg(concat_ws(' ', amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours), ';') FROM object_refresh WHERE object_id = '` + pit + `'`
	factor := `SELECT value FROM setting WHERE key = 'visitor_factor_iron_units'`

	checkUp := func(stage, wantKit string) {
		t.Helper()
		if got := one(malcolmRow); got != "zbbs-malcolm-reid ironmaster 20" {
			t.Errorf("%s: Malcolm = %q", stage, got)
		}
		if got := one(merchant); got != wantMerchant {
			t.Errorf("%s: merchant = %q", stage, got)
		}
		if got := one(`SELECT params::text FROM actor_attribute WHERE actor_id = '` + malcolm + `' AND slug = 'businessowner'`); got != `{"flavor": "reserved"}` {
			t.Errorf("%s: businessowner = %q", stage, got)
		}
		if got := one(kit); got != wantKit {
			t.Errorf("%s: inventory = %q, want %q", stage, got, wantKit)
		}
		if got := one(pitRows); got != "0 6 6 periodic 6" {
			t.Errorf("%s: pit stock rows = %q, want exactly one full row", stage, got)
		}
		if got := one(factor); got != "4" {
			t.Errorf("%s: factor iron = %q, want 4", stage, got)
		}
		if got := one(ironRecipe); got != wantIron {
			t.Errorf("%s: iron recipe = %q", stage, got)
		}
	}
	checkUp("up", "bog_ore=4 firewood=2")

	// A re-apply after he has worked: what he holds stays, no second pit row,
	// and an operator's later factor value is not overwritten.
	run("he works", `UPDATE actor_inventory SET quantity = 1 WHERE actor_id = '`+malcolm+`' AND item_kind = 'bog_ore'`)
	run("up again", up)
	checkUp("up again", "bog_ore=1 firewood=2")
	run("operator sets 6", `UPDATE setting SET value = '6' WHERE key = 'visitor_factor_iron_units'`)
	run("up over an operator value", up)
	if got := one(factor); got != "6" {
		t.Errorf("up overwrote the operator's factor value: %q", got)
	}
	run("back to 4", `UPDATE setting SET value = '4' WHERE key = 'visitor_factor_iron_units'`)

	// A hand edit to his trade list is put right by a re-apply.
	run("corrupt", `UPDATE actor_attribute SET params = '{"restock": []}' WHERE actor_id = '`+malcolm+`' AND slug = 'merchant'`)
	run("up repairs the trade list", up)
	if got := one(merchant); got != wantMerchant {
		t.Errorf("up did not repair the trade list: %q", got)
	}

	// Traded bog ore is history: the down refuses and changes nothing.
	run("a trade", `INSERT INTO pay_ledger (id, buyer_id, seller_id, offered_amount, state, ready_by, fulfillment_status, item_kind)
		VALUES (990001, 'x', '`+malcolm+`', 1, 'pending', CURRENT_DATE, 'pending', 'bog_ore')`)
	refuse("down after a trade", down, "bog_ore has been traded")
	checkUp("refused down", "bog_ore=1 firewood=2")
	run("forget the trade", `DELETE FROM pay_ledger WHERE id = 990001`)

	run("down", down)
	checkDown := func(stage string) {
		t.Helper()
		if got := one(`SELECT count(*) FROM item_kind WHERE name = 'bog_ore'`); got != "0" {
			t.Errorf("%s: bog_ore still there", stage)
		}
		if got := one(ironRecipe); got != "1 1 1 []" {
			t.Errorf("%s: iron recipe = %q, want 1 1 1 []", stage, got)
		}
		if got := one(malcolmRow); got != "20" {
			t.Errorf("%s: Malcolm = %q, want unlinked with no role", stage, got)
		}
		if got := one(`SELECT count(*) FROM actor_attribute WHERE actor_id = '` + malcolm + `'`); got != "0" {
			t.Errorf("%s: Malcolm keeps %s attributes", stage, got)
		}
		if got := one(kit); got != "firewood=2" {
			t.Errorf("%s: inventory = %q, want the firewood only", stage, got)
		}
		if got := one(pitRows); got != "" {
			t.Errorf("%s: pit rows = %q", stage, got)
		}
		if got := one(`SELECT count(*) FROM asset_refresh_default WHERE asset_id = '` + pitAsset + `'`); got != "0" {
			t.Errorf("%s: pit default still there", stage)
		}
		if got := one(factor); got != "10" {
			t.Errorf("%s: factor iron = %q, want 10", stage, got)
		}
	}
	checkDown("down")
	run("down again", down)
	checkDown("down again")

	// Slice 2's down refuses while a rest default uses its assets; with this
	// down done it no longer does. (Its placement guard still sees the pit, so
	// drop that first.)
	run("unplace the pit", `DELETE FROM village_object WHERE id = '`+pit+`'`)
	run("slice 2 down", read("LLM-1261-bloomery-art_down.sql"))
	run("slice 2 up", read("LLM-1261-bloomery-art_up.sql"))
	run("replace the pit", `INSERT INTO village_object (id, x, y, asset_id, current_state) VALUES ('`+pit+`', 3455, 300, '`+pitAsset+`', 'dug')`)

	run("up after down", up)
	checkUp("up after down", "bog_ore=4 firewood=2")
}
