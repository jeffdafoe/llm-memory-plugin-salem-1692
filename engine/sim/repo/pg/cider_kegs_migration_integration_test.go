package pg

import (
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1713: the packhorse comes to the cider mill and the three who sell cider buy it by the
// keg; both ways can be run again, and the engine keeps the horse over a save, also with a
// round begun.
func TestCiderKegsMigration_Integration(t *testing.T) {
	const (
		up, down = "LLM-1713-cider-kegs_up.sql", "LLM-1713-cider-kegs_down.sql"
		hannahID = "70419d0c-3668-428c-8bd8-633993c3aa60"
		johnID   = "019da6b2-7074-7b19-ab19-89b6fc3a29a1"
		mugs     = `{"restock": [{"max": 30, "item": "stew", "source": "produce"}, {"max": 6, "item": "cider", "note": "his own", "source": "buy"}, {"max": 4, "item": "sage", "source": "buy"}], "trade": "inn"}`
		kegs     = `{"trade": "inn", "restock": [{"max": 30, "item": "stew", "source": "produce"}, {"max": 25, "item": "cider", "source": "produce"}, {"max": 4, "item": "sage", "source": "buy"}, {"max": 1, "item": "cider_keg", "source": "buy"}]}`
		own      = `{"restock": [{"max": 8, "item": "cider", "source": "buy"}, {"max": 3, "item": "cider_keg", "source": "buy"}]}`
	)
	f := beforeThings(t, newFixture(t))
	ctx := t.Context()
	seedCiderVillage(t, f)
	execAll(t, f, readMigrationsFile(t, up))
	if n := buryingCount(t, f, `SELECT count(*) FROM world_state WHERE carts @> '[{"id": "packhorse"}]'`); n != 0 {
		t.Fatal("a mill without a keeper got a packhorse")
	}
	execAll(t, f, readMigrationsFile(t, winsladesUp),
		`INSERT INTO attribute_definition (slug, display_name) VALUES ('tavernkeeper', 'Tavernkeeper'), ('innkeeper', 'Innkeeper') ON CONFLICT DO NOTHING`)
	execAll(t, f, `DELETE FROM actor WHERE id IN ('`+johnID+`', '`+hannahID+`')`)
	for id, slug := range map[string]string{johnID: "tavernkeeper", hannahID: "innkeeper"} {
		execAll(t, f, `INSERT INTO actor (id, display_name, current_x, current_y) VALUES ('`+id+`', '`+slug+`', 1, 1)`)
	}
	// John buys mugs; Hannah has a line for kegs already, and keeps both.
	execAll(t, f, `DELETE FROM actor_attribute WHERE actor_id IN ('`+johnID+`', '`+hannahID+`')`,
		`INSERT INTO actor_attribute (actor_id, slug, params) VALUES ('`+johnID+`', 'tavernkeeper', '`+mugs+`'), ('`+hannahID+`', 'innkeeper', '`+own+`')`)
	params := func(id string) (s string) {
		t.Helper()
		if err := f.Pool.QueryRow(ctx, `SELECT params::text FROM actor_attribute WHERE actor_id = $1 AND slug IN ('tavernkeeper', 'innkeeper')`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	was, hers := params(johnID), params(hannahID)
	for range 2 {
		execAll(t, f, readMigrationsFile(t, up))
		if got := params(johnID); got != kegs {
			t.Errorf("John keeps %s", got)
		}
		if got := params(hannahID); got != hers {
			t.Errorf("Hannah keeps %s", got)
		}
		if n := buryingCount(t, f, `SELECT count(*) FROM world_state, jsonb_array_elements(carts) c WHERE c ->> 'id' = 'packhorse'`); n != 1 {
			t.Errorf("%d packhorses", n)
		}
	}

	afterThings(t, f)
	for i := range 2 {
		w := loadBuryingWorld(ctx, t, f)
		c := w.Environment.Carts["packhorse"]
		if c == nil || c.Kind != sim.CartKindPack || c.Owner != reubenID || c.Home == nil || c.Home.Facing != "west" || i == 1 && (!slices.Equal(c.Aboard, []sim.OrderID{5, 7}) || !c.Out) {
			t.Fatalf("load %d: the horse is %+v", i, c)
		}
		if _, err := sim.PlaceCart(sim.Cart{ID: c.ID, At: c.At, Facing: c.Facing}, w.LoadedAt).Fn(w); err != nil {
			t.Errorf("it has no room there: %v", err)
		}
		out := *w.Environment.Carts["packhorse"]
		out.Out, out.Aboard, out.SetOut = true, []sim.OrderID{5, 7}, w.LoadedAt
		w.Environment.Carts["packhorse"] = &out
		if err := SaveWorld(ctx, NewRepository(f.Pool), w.BuildCheckpointSnapshot()); err != nil {
			t.Fatalf("SaveWorld: %v", err)
		}
	}

	execAll(t, f, readMigrationsFile(t, down), readMigrationsFile(t, down))
	if got := params(johnID); got != was {
		t.Errorf("after the down John keeps %s, want %s", got, was)
	}
	if n := buryingCount(t, f, `SELECT count(*) FROM world_state WHERE carts @> '[{"id": "packhorse"}]'`); n != 0 {
		t.Error("the down left the horse")
	}
	if got := params(hannahID); got != hers {
		t.Errorf("after the down Hannah keeps %s", got)
	}

	// A line that somebody has changed since the up stays as it is now.
	execAll(t, f, readMigrationsFile(t, up), `UPDATE actor_attribute SET params = jsonb_set(params, '{restock,1,max}', '40') WHERE actor_id = '`+johnID+`'`)
	changed := params(johnID)
	execAll(t, f, readMigrationsFile(t, down))
	if got := params(johnID); got != changed || !strings.Contains(got, `"max": 40`) {
		t.Errorf("the down took back an edit: %s", got)
	}

	// The same line twice: nobody can say which one came from the up.
	execAll(t, f, `UPDATE actor_attribute SET params = '`+mugs+`' WHERE actor_id = '`+johnID+`'`, readMigrationsFile(t, up),
		`UPDATE actor_attribute SET params = jsonb_set(params, '{restock}', params -> 'restock' || '[{"item": "cider_keg", "source": "buy", "max": 1}]') WHERE actor_id = '`+johnID+`'`)
	twice := params(johnID)
	execAll(t, f, readMigrationsFile(t, down))
	if got := params(johnID); got != twice {
		t.Errorf("the down chose between two equal lines: %s", got)
	}

	// Somebody else's packhorse: neither it nor the keepers are touched.
	execAll(t, f, `UPDATE actor_attribute SET params = '`+mugs+`' WHERE actor_id = '`+johnID+`'`,
		`UPDATE world_state SET carts = '[{"id": "packhorse", "kind": "horse", "x": 1, "y": 1, "facing": "west", "home": {"x": 1, "y": 1, "facing": "west"}}]'`)
	if _, err := f.Pool.Exec(ctx, readMigrationsFile(t, up)); err == nil || !strings.Contains(err.Error(), "another packhorse") {
		t.Errorf("beside another packhorse the up says %v", err)
	}
	_, _ = f.Pool.Exec(ctx, "ROLLBACK")
}
