package pg

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1578: the ox cart comes into the sawmill's yard, those who buy wood keep more of it,
// and both ways can be run again.
func TestDeliveryRoundMigration_Integration(t *testing.T) {
	const (
		up, down = "LLM-1578c-delivery-round_up", "LLM-1578c-delivery-round_down"
		inn      = "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
		store    = "019d79ef-d9df-7f74-b155-4b413d04c1bd"
		carts    = `SELECT count(*) FROM world_state, jsonb_array_elements(carts)`
	)
	f := newFixture(t)
	ctx := t.Context()
	seedBuryingWorldState(t, f)
	seedSawmillVillage(t, f)
	runMigration(t, f, up)
	if n := buryingCount(t, f, carts); n != 0 {
		t.Fatalf("%d carts at a mill without a sawyer", n)
	}
	execAll(t, f, readMigrationsFile(t, garricksUp),
		// The Inn's keeper keeps 6 and gets 12; the store's keeps 20, which is not lowered.
		`UPDATE actor_attribute SET params = '{"restock": [{"max": 9, "item": "firewood", "source": "forage"}, {"max": 6, "item": "firewood", "source": "buy"}, {"max": 3, "item": "nail", "source": "buy"}], "trade": "inn"}' WHERE actor_id = '`+garrickWright+`'`,
		`UPDATE actor_attribute SET params = '{"restock": [{"max": 20, "item": "firewood", "source": "buy"}]}' WHERE actor_id = '`+garrickJoiner+`'`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by)
		 SELECT v.id::uuid, v.x, -960, a.id, 'Shop', v.own, 7, 'home' FROM (VALUES ('`+inn+`', 1600, '`+garrickWright+`'), ('`+store+`', 1900, '`+garrickJoiner+`')) v (id, x, own), asset a WHERE a.name = 'House South (Small)'`)
	keeps := func(who string) (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, `SELECT params::text FROM actor_attribute WHERE actor_id = $1 AND slug = 'worker'`, who).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	wasInn, wasStore := keeps(garrickWright), keeps(garrickJoiner)
	for range 2 {
		runMigration(t, f, up)
		const want = `{"trade": "inn", "restock": [{"max": 9, "item": "firewood", "source": "forage"}, {"max": 12, "item": "firewood", "source": "buy"}, {"max": 3, "item": "nail", "source": "buy"}]}`
		if got := keeps(garrickWright); got != want {
			t.Errorf("the Inn keeps %s", got)
		}
		if got := keeps(garrickJoiner); got != wasStore {
			t.Errorf("the store keeps %s", got)
		}
		if n := buryingCount(t, f, carts); n != 1 {
			t.Errorf("%d carts", n)
		}
	}

	// The engine takes it: it stands where it has room, is the sawyer's, and is still so
	// after a save.
	for i := range 2 {
		w := loadBuryingWorld(ctx, t, f)
		c := w.Environment.Carts["ox-cart"]
		yard := (sim.VillageTile{X: -30, Y: -11}).Grid()
		if c == nil || c.Owner != jothamID || c.At != yard || c.Home == nil || c.Home.At != yard || c.Home.Facing != "west" {
			t.Fatalf("load %d: the cart is %+v", i, c)
		}
		if _, err := sim.PlaceCart(sim.Cart{ID: c.ID, At: c.At, Facing: c.Facing}, w.LoadedAt).Fn(w); err != nil {
			t.Errorf("it has no room there: %v", err)
		}
		if err := SaveWorld(ctx, NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
			t.Fatalf("SaveWorld: %v", err)
		}
	}
	// One that is out stays out on a rerun.
	execAll(t, f, `UPDATE world_state SET carts = jsonb_set(carts, '{0,x}', '5')`)
	runMigration(t, f, up)
	if n := buryingCount(t, f, carts+` AS c WHERE c ->> 'x' = '5'`); n != 1 {
		t.Error("the rerun fetched the cart home")
	}

	execAll(t, f, fmt.Sprintf(`UPDATE actor SET move_destination = '{"kind": "cart", "cart_id": "ox-cart", "x": 1, "y": 2}' WHERE id = '%s'`, enosID))
	for range 2 {
		runMigration(t, f, down)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM world_state WHERE carts IS NOT NULL`) + buryingCount(t, f, `SELECT count(*) FROM actor WHERE move_destination IS NOT NULL`); n != 0 {
		t.Error("the cart or his walk with it is left after the way back")
	}
	if keeps(garrickWright) != wasInn || keeps(garrickJoiner) != wasStore {
		t.Errorf("after the way back they keep %s and %s", keeps(garrickWright), keeps(garrickJoiner))
	}

	// What an operator has changed since is left alone, also when it is a number that the
	// up gives to somebody else.
	runMigration(t, f, up)
	execAll(t, f, `UPDATE actor_attribute SET params = replace(params::text, '"max": 12', '"max": 16')::jsonb WHERE actor_id = '`+garrickWright+`'`)
	changed := keeps(garrickWright)
	runMigration(t, f, down)
	if got := keeps(garrickWright); got != changed || !strings.Contains(got, `"max": 16`) {
		t.Errorf("the way back undid an operator's change: %s", got)
	}
	// One that he put in its stead, by the same name, is his too.
	runMigration(t, f, up)
	execAll(t, f, `UPDATE world_state SET carts = '[{"id": "ox-cart", "kind": "ox", "owner": "`+jothamID+`", "x": 7, "y": 6, "facing": "east", "home": {"x": 7, "y": 6, "facing": "east"}}]'`)
	runMigration(t, f, down)
	if n := buryingCount(t, f, carts+` AS c WHERE c ->> 'x' = '7'`); n != 1 {
		t.Error("the way back took away the cart that an operator put in the place of the first")
	}
	execAll(t, f, `UPDATE world_state SET carts = NULL`)
	// So is a cart that did not come from here: one with a home on both ways, and one
	// without is not taken over.
	execAll(t, f, `UPDATE actor_attribute SET params = '`+wasInn+`' WHERE actor_id = '`+garrickWright+`'`,
		`UPDATE world_state SET carts = '[{"id": "ox-cart", "kind": "ox", "x": 5, "y": 6, "facing": "east", "home": {"x": 5, "y": 6, "facing": "east"}}]'`)
	runMigration(t, f, up)
	runMigration(t, f, down)
	if n := buryingCount(t, f, carts+` AS c WHERE c ->> 'x' = '5'`); n != 1 {
		t.Error("the way back took a cart away that the migration did not bring")
	}
	execAll(t, f, `UPDATE world_state SET carts = '[{"id": "ox-cart", "kind": "ox", "x": 5, "y": 6, "facing": "east"}]'`)
	if _, err := f.Pool.Exec(ctx, readMigrationsFile(t, up+".sql")); err == nil {
		t.Error("an operator's cart was taken for the yard's")
	}
	execAll(t, f, `UPDATE world_state SET carts = NULL`)

	// Something in its place: nothing is put on top of it.
	execAll(t, f, `INSERT INTO village_object (id, x, y, asset_id, display_name, snapshot_gen, placed_by) SELECT '019d0000-0000-7000-8000-0000000015c1', -28 * 32, -10 * 32, id, '', 7, 'home' FROM asset WHERE name = 'House South (Small)'`)
	if _, err := f.Pool.Exec(ctx, readMigrationsFile(t, up+".sql")); err == nil {
		t.Error("the cart was put where something stands")
	}
}
