package pg

import "testing"

// LLM-1529: with a sawyer in the village, the village's pile and the furnace's give no more
// free wood, the smith gathers none, and the miller's own pile goes on.
func TestWoodpilesStopRefilling_Integration(t *testing.T) {
	const (
		village  = "a3466561-f9e2-45b8-a4a0-61dd6fd0f6ba"
		furnace  = "e726445c-0495-451b-9b0d-180695681d59"
		millers  = "db542217-2f17-4874-83f6-6300e770bf12"
		millers2 = "9db54c39-acea-4d85-9ebf-69241fdc1a02"
		smith    = "019d0000-0000-7000-8000-000000001531"
		miller   = "019d0000-0000-7000-8000-000000001532"
		wood     = `{"max": 10, "item": "firewood", "source": "forage"}`
		withWood = `actor_attribute WHERE params -> 'restock' @> '[{"item": "firewood", "source": "forage"}]'`
	)
	f := newFixture(t)
	seedSawmillVillage(t, f)
	execAll(t, f,
		`INSERT INTO actor (id, display_name, llm_memory_agent, current_x, current_y) VALUES ('`+smith+`', 'Test Smith', 'test-smith', 12, -10), ('`+miller+`', 'Test Miller', 'test-miller', 13, -10)`,
		`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('`+smith+`', 'worker', '{"restock": [{"max": 20, "item": "nail", "source": "produce"}, `+wood+`]}'), ('`+miller+`', 'worker', '{"restock": [`+wood+`]}')`,
		`INSERT INTO village_object (id, x, y, asset_id, display_name, owner_actor_id, snapshot_gen, placed_by)
		 SELECT v.id::uuid, v.x, 640, a.id, 'Wood Pile', v.own, 7, 'home' FROM (VALUES ('`+village+`', 960, '`+smith+`'), ('`+furnace+`', 1024, '`+garrickWright+`'), ('`+millers+`', 1088, '`+miller+`'), ('`+millers2+`', 1152, '`+miller+`')) v (id, x, own), asset a WHERE a.name = 'Bloomery Woodpile'`,
		`INSERT INTO object_refresh (object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item, snapshot_gen)
		 SELECT id, 0, (x / 64 - 13)::int, 10, 'periodic', 24, 'firewood', 7 FROM village_object WHERE display_name = 'Wood Pile'`)
	// Each pile with its own stock, none of them full: 2, 3, 4 and 5.
	stock := func(where string) (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(t.Context(), `SELECT COALESCE(string_agg(concat_ws(' ', object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours), ', ' ORDER BY object_id), '') FROM object_refresh WHERE object_id::text `+where).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	all, his, theirs := `<> ''`, `IN ('`+millers+`', '`+millers2+`')`, `IN ('`+village+`', '`+furnace+`')`
	wasAll, wasHis := stock(all), stock(his)
	up, down := readMigrationsFile(t, "LLM-1529-woodpiles_up.sql"), readMigrationsFile(t, "LLM-1529-woodpiles_down.sql")
	check := func(when string, refilling, gatherers int) {
		t.Helper()
		if n := buryingCount(t, f, `SELECT count(*) FROM object_refresh WHERE gather_item = 'firewood'`); n != refilling {
			t.Errorf("%s: %d piles refill, want %d", when, n, refilling)
		}
		if n := buryingCount(t, f, `SELECT count(*) FROM `+withWood); n != gatherers {
			t.Errorf("%s: %d gather wood, want %d", when, n, gatherers)
		}
	}
	execAll(t, f, up)
	check("no sawyer yet", 4, 2)
	execAll(t, f, readMigrationsFile(t, garricksUp))
	for range 2 {
		execAll(t, f, up)
		check("with the sawyer", 2, 1)
	}
	if got := stock(his); got != wasHis {
		t.Errorf("the miller's own piles are %q, want %q", got, wasHis)
	}
	if got := stock(theirs); got != "" {
		t.Errorf("the other two still give wood: %q", got)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM actor_attribute WHERE actor_id = '`+smith+`' AND params = '{"restock": [{"max": 20, "item": "nail", "source": "produce"}]}'`); n != 1 {
		t.Error("the smith lost more than his wood")
	}
	// The engine loads and saves the village with the bare piles, and with the old ones back.
	for _, c := range []struct {
		when, script string
		refilling    int
		gatherers    int
	}{{"saved", `SELECT 1`, 2, 1}, {"down and saved", down, 4, 2}, {"down again", down, 4, 2}, {"up again", up, 2, 1}} {
		execAll(t, f, c.script)
		for range 2 {
			w := loadBuryingWorld(t.Context(), t, f)
			if err := SaveWorld(t.Context(), NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
				t.Fatalf("SaveWorld: %v", err)
			}
		}
		check(c.when, c.refilling, c.gatherers)
	}

	// Put back by hand, full and with another line, and taken away again: the down gives
	// back what was there first, once.
	execAll(t, f,
		`INSERT INTO object_refresh (object_id, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, gather_item, snapshot_gen) VALUES ('`+village+`', 0, 9, 9, 'periodic', 12, 'firewood', 7)`,
		`UPDATE actor_attribute SET params = '{"restock": [{"max": 3, "item": "firewood", "source": "forage"}]}' WHERE actor_id = '`+smith+`'`, up, down)
	if got := stock(all); got != wasAll {
		t.Errorf("after a pile was put back by hand, up and down: %q, want %q", got, wasAll)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM actor_attribute WHERE actor_id = '`+smith+`' AND params = '{"restock": [`+wood+`]}'`); n != 1 {
		t.Error("the smith did not get his first line back")
	}

	// No other stock is left in the village, and it has been saved many times since.
	execAll(t, f, up, `DELETE FROM object_refresh`, `UPDATE village_object SET snapshot_gen = 500`, down)
	if n := buryingCount(t, f, `SELECT count(*) FROM object_refresh WHERE snapshot_gen = 500`); n != 2 {
		t.Errorf("%d rows came back as new as the last save, want 2", n)
	}
	w := loadBuryingWorld(t.Context(), t, f)
	if err := SaveWorld(t.Context(), NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	check("down with nothing else left", 2, 2)
}
