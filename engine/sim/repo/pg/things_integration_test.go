package pg

import (
	"cmp"
	"context"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// goodsOfBefore is all that the tables of before LLM-1682 say of goods, one line for each good.
// The order of the spares is part of it.
func goodsOfBefore(t *testing.T, f *integrationFixture) []string {
	t.Helper()
	return column(t, f, `
SELECT concat_ws(' ', 'pack', actor_id, item_kind, quantity, 'tool', uses_left, 'garment', worn_minutes_left, 'spares', worn_spares, 'of', bought_from, extract(epoch FROM bought_at)) FROM actor_inventory
UNION ALL SELECT concat_ws(' ', 'journey', actor_id, item_kind, quantity, worn, bought_from, extract(epoch FROM bought_at)) FROM actor_away_item
UNION ALL SELECT concat_ws(' ', 'shelf', id, store->>'owner', k, v->>'qty', 'tool', v->>'tool_left', 'garment', v->>'garment_left', 'spares', v->>'spares',
                           'of', v->'bought'->>'Seller', extract(epoch FROM (v->'bought'->>'At')::timestamptz)) FROM village_object, jsonb_each(store->'goods') g(k, v)
UNION ALL SELECT concat_ws(' ', 'traveler', actor_id, jsonb_strip_nulls(plan)) FROM visitor
ORDER BY 1`)
}

// TestIntegration_ThingsMigration moves goods of every sort into the table thing and back, and
// has the same goods again. In between the engine reads them as they were.
func TestIntegration_ThingsMigration(t *testing.T) {
	f := beforeThings(t, newInstall(t))
	people := column(t, f, `SELECT id::text FROM actor ORDER BY id`)
	shops := column(t, f, `SELECT o.id::text FROM village_object o JOIN actor a ON a.id::text = o.owner_actor_id ORDER BY o.id`)
	if len(people) < 6 || len(shops) < 3 {
		t.Fatalf("%d people and %d shops", len(people), len(shops))
	}
	const at = `'2026-12-18 13:16:00.123456+00'`
	execAll(t, f, `DELETE FROM actor_inventory`,
		`INSERT INTO item_kind (name, display_label, category, durability_uses, wear_minutes) VALUES
		 ('t_axe', 'Axe', 'tool', 40, 0), ('t_coat', 'Coat', 'clothing', 0, 600), ('t_nail', 'Nail', 'material', 0, 0)`,
		`INSERT INTO actor_inventory (actor_id, item_kind, quantity, uses_left, worn_minutes_left, worn_spares, bought_from, bought_at) VALUES
		 ('`+people[0]+`', 't_nail', 32767, NULL, NULL, NULL, NULL, NULL),
		 ('`+people[0]+`', 't_axe', 1, 7, NULL, NULL, 'Ezekiel Crane', `+at+`),
		 ('`+people[0]+`', 't_coat', 5, NULL, 240, '{90,3,90}', 'Prudence Ward', NULL),
		 ('`+people[1]+`', 't_axe', 3, NULL, NULL, '{5,1,9}', NULL, NULL),
		 ('`+people[1]+`', 't_coat', 1, NULL, 1, NULL, NULL, NULL),
		 ('`+people[1]+`', 't_nail', 2, NULL, NULL, NULL, 'Asa O''Neil "the" peddler', `+at+`),
		 ('`+people[2]+`', 't_axe', 4, 40, NULL, '{39}', 'Ezekiel Crane', NULL)`,
		`UPDATE actor SET presence = 'away', away_since = now() WHERE id = '`+people[2]+`'`,
		`INSERT INTO actor_away_item (actor_id, item_kind, quantity, worn, bought_from, bought_at) VALUES
		 ('`+people[2]+`', 't_axe', 2, '{8}', NULL, NULL), ('`+people[2]+`', 't_nail', 60, NULL, 'Josiah Thorne', `+at+`)`,
		`UPDATE village_object SET store = '{"owner": "`+people[3]+`", "goods": {
		   "t_nail": {"qty": 40000}, "t_axe": {"qty": 3, "tool_left": 11, "spares": [6]},
		   "t_coat": {"qty": 2, "garment_left": 12, "bought": {"Seller": "Hannah Boggs", "At": "2026-12-18T08:16:00.5-05:00"}}}}' WHERE id = '`+shops[0]+`'`,
		`UPDATE village_object SET store = '{"owner": "`+people[4]+`", "goods": {"t_nail": {"qty": 1, "bought": {"Seller": "Hannah Boggs", "At": "0001-01-01T00:00:00Z"}}}}' WHERE id = '`+shops[1]+`'`,
		`UPDATE village_object SET store = '{"owner": "`+people[4]+`", "goods": {}}' WHERE id = '`+shops[2]+`'`,
		`INSERT INTO visitor (actor_id, display_name, archetype, origin, disposition, position_x, position_y, expires_at, phase, payload, plan) VALUES
		 ('vstr-00000001', 'A Peddler', 'peddler', 'Boston', 'dour', 1, 1, now(), 'x', '', '{"coins": 5, "inventory": {"t_nail": 6, "t_coat": 3}, "garment_wear": {"t_coat": 77}, "worn_spares": {"t_coat": [9, 2]}, "spend_budget": 3}'),
		 ('vstr-00000002', 'A Poor Man', 'peddler', 'Boston', 'dour', 1, 1, now(), 'x', '', '{"coins": 1}')`,
	)
	before := goodsOfBefore(t, f)
	afterThings(t, f)
	afterThings(t, f) // a second run finds it done

	w, err := LoadWorld(t.Context(), NewRepository(f.Pool), true)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 12, 18, 13, 16, 0, 123456000, time.UTC)
	for what, c := range map[string]struct {
		in   sim.Goods
		kind sim.ItemKind
		want sim.GoodRow
	}{
		"nails":         {w.Actors[sim.ActorID(people[0])].Goods, "t_nail", sim.GoodRow{Qty: 32767}},
		"an axe":        {w.Actors[sim.ActorID(people[0])].Goods, "t_axe", sim.GoodRow{Qty: 1, Left: 7, Bought: sim.Purchase{Seller: "Ezekiel Crane", At: when}}},
		"coats":         {w.Actors[sim.ActorID(people[0])].Goods, "t_coat", sim.GoodRow{Qty: 5, Left: 240, Spares: []int{90, 3, 90}, Bought: sim.Purchase{Seller: "Prudence Ward"}}},
		"worn axes":     {w.Actors[sim.ActorID(people[1])].Goods, "t_axe", sim.GoodRow{Qty: 3, Spares: []int{5, 1, 9}}},
		"left at home":  {w.AwayActors[sim.ActorID(people[2])].Goods, "t_axe", sim.GoodRow{Qty: 4, Left: 40, Spares: []int{39}, Bought: sim.Purchase{Seller: "Ezekiel Crane"}}},
		"on a journey":  {w.AwayActors[sim.ActorID(people[2])].Away.Pack, "t_axe", sim.GoodRow{Qty: 2, Spares: []int{8}}},
		"on the shelf":  {w.VillageObjects[sim.VillageObjectID(shops[0])].Store.Goods, "t_axe", sim.GoodRow{Qty: 3, Left: 11, Spares: []int{6}}},
		"many on it":    {w.VillageObjects[sim.VillageObjectID(shops[0])].Store.Goods, "t_nail", sim.GoodRow{Qty: 40000}},
		"with a seller": {w.VillageObjects[sim.VillageObjectID(shops[1])].Store.Goods, "t_nail", sim.GoodRow{Qty: 1, Bought: sim.Purchase{Seller: "Hannah Boggs"}}},
	} {
		got := c.in.Row(c.kind)
		got.Bought.At = got.Bought.At.UTC()
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", what, got, c.want)
		}
	}
	travelers, err := NewVisitorsRepo(f.Pool).LoadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range travelers {
		if row := v.Goods.Row("t_coat"); v.Coins == 5 && (v.Goods.Count("t_nail") != 6 || row.Qty != 3 || row.Left != 77 || !slices.Equal(row.Spares, []int{9, 2})) {
			t.Errorf("the peddler has %+v", v.Goods.Rows())
		}
	}

	beforeThings(t, f)
	// An empty shelf is no shelf, and the time of the year 1 is written in one way only.
	same := func(lines []string) []string {
		return slices.DeleteFunc(lines, func(l string) bool { return strings.HasSuffix(l, " {}") })
	}
	if got, want := same(goodsOfBefore(t, f)), same(before); !slices.Equal(got, want) {
		t.Errorf("up and down:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}

// Two sellers of one kind: the way back keeps the count and forgets both.
func TestIntegration_ThingsMigration_DownForgetsTwoSellers(t *testing.T) {
	f := newInstall(t)
	him := column(t, f, `SELECT min(id::text) FROM actor`)[0]
	execAll(t, f, `DELETE FROM thing`,
		`INSERT INTO thing (id, kind, qty, wear_left, in_use, bought_from, bought_at, actor_id)
		 SELECT n, (SELECT min(name) FROM item_kind), q, w, u, s, a::timestamptz, '`+him+`' FROM (VALUES
		   (1, 4, NULL, false, 'Moses James', '2026-12-18'), (2, 3, NULL, false, 'Hannah Boggs', '2026-12-18'), (3, 1, 9, false, NULL, NULL)) v (n, q, w, u, s, a)`)
	beforeThings(t, f)
	if got := column(t, f, `SELECT concat_ws(' ', quantity, worn_spares, bought_from, bought_at) FROM actor_inventory`); len(got) != 1 || got[0] != "8 {9}" {
		t.Errorf("he has %q, want 8 with one of them worn, and no seller", got)
	}
}

// A shelf with goods of two owners has no old form: the way back says so and changes nothing.
func TestIntegration_ThingsMigration_DownRefusesTwoOwners(t *testing.T) {
	f := newInstall(t)
	execAll(t, f, `DELETE FROM thing`,
		`INSERT INTO thing (id, kind, qty, actor_id, place, object_id)
		 SELECT row_number() OVER (ORDER BY id), (SELECT min(name) FROM item_kind), 1, id, 'shelf', (SELECT id FROM village_object ORDER BY id LIMIT 1) FROM (SELECT id FROM actor ORDER BY id LIMIT 2) a`)
	if _, err := f.Pool.Exec(t.Context(), readMigrationsFile(t, "LLM-1682-things_down.sql")); err == nil || !strings.Contains(err.Error(), "goods of two owners") {
		t.Fatalf("the down: %v", err)
	}
	f.Pool.Reset()
	if n := column(t, f, `SELECT count(*)::text FROM thing`); n[0] != "2" {
		t.Errorf("%s things are left, want 2", n[0])
	}
}

// Goods of nobody and wear of nothing: the migration goes on, as the engine did, and says so.
func TestIntegration_ThingsMigration_OddRows(t *testing.T) {
	f := beforeThings(t, newInstall(t))
	him, kind := column(t, f, `SELECT min(id::text) FROM actor`)[0], column(t, f, `SELECT min(name) FROM item_kind`)[0]
	execAll(t, f, `DELETE FROM actor_inventory`,
		`INSERT INTO actor_inventory (actor_id, item_kind, quantity, uses_left, worn_spares) VALUES ('`+him+`', '`+kind+`', 2, 7, '{4,0,5}')`,
		`UPDATE village_object SET store = '{"owner": "019d0000-0000-7000-8000-00000000dead", "goods": {"`+kind+`": {"qty": 3}}}' WHERE id = (SELECT id FROM village_object ORDER BY id LIMIT 1)`,
		`INSERT INTO visitor (actor_id, display_name, archetype, origin, disposition, position_x, position_y, expires_at, phase, payload, plan) VALUES
		 ('vstr-00000001', 'A Peddler', 'peddler', 'Boston', 'dour', 1, 1, now(), 'x', '', '{"inventory": {"coat": 2}, "garment_wear": {"coat": 9}, "worn_spares": {"coat": [3, 4]}}')`)
	// A connection of its own, because a pool gives no warnings.
	cfg := f.Pool.Config().ConnConfig.Copy()
	var warned []string
	cfg.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) {
		if n.Severity == "WARNING" {
			warned = append(warned, n.Message)
		}
	}
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(t.Context(), readMigrationsFile(t, "LLM-1682-things_up.sql")); err != nil {
		t.Fatal(err)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "019d0000-0000-7000-8000-00000000dead, who is not there") ||
		!strings.Contains(warned[0], him+" has 2 "+kind+" with the wear 7 {4,0,5}") || !strings.Contains(warned[0], "vstr-00000001 has 2 coat with the wear [3, 4]") {
		t.Errorf("it warns of %q", warned)
	}
	if got := column(t, f, `SELECT plan->>'goods' FROM visitor`); len(got) != 1 || got[0] != `[{"qty": 1, "kind": "coat", "wear_left": 3}, {"qty": 1, "kind": "coat", "in_use": true, "wear_left": 9}]` {
		t.Errorf("the traveler has %q", got)
	}
	if got := column(t, f, `SELECT concat_ws(' ', place, qty, wear_left, in_use) FROM thing ORDER BY id`); !slices.Equal(got, []string{"pack 1 4 f", "pack 1 7 t"}) {
		t.Errorf("the goods are %q", got)
	}
}

// The migration stops when somebody would lose something, and changes nothing.
func TestIntegration_ThingsMigration_StopsAtALoss(t *testing.T) {
	f := beforeThings(t, newInstall(t))
	before := goodsOfBefore(t, f)
	broken := strings.Replace(readMigrationsFile(t, "LLM-1682-things_up.sql"), "SELECT 0::bigint, qty - ", "SELECT 0::bigint, 1 + qty - ", 1)
	if _, err := f.Pool.Exec(t.Context(), broken); err == nil || !strings.Contains(err.Error(), "the goods are not the same after the move") {
		t.Fatalf("a move that adds units: %v", err)
	}
	f.Pool.Reset() // the connection was left inside the broken transaction
	if got := goodsOfBefore(t, f); !slices.Equal(got, before) {
		t.Error("the migration that stopped has changed the goods")
	}
}

// TestIntegration_GoodsSurviveSavesAndRestarts deals, uses, travels and shuts shops at random in
// the starter village. The engine saves and starts again all the while. After each start every
// pack, shelf and journey is as it was, and in the end no unit has been lost or doubled.
func TestIntegration_GoodsSurviveSavesAndRestarts(t *testing.T) {
	f := newInstall(t)
	repo := NewRepository(f.Pool)
	r := rand.New(rand.NewPCG(1682, 1682))
	execAll(t, f, `UPDATE item_kind SET durability_uses = 5 WHERE durability_uses > 0`, `UPDATE item_kind SET wear_minutes = 50 WHERE wear_minutes > 0`)
	var (
		w    *sim.World
		stop context.CancelFunc
	)
	do := func(fn func(w *sim.World)) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { fn(w); return nil, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	start := func() {
		var err error
		if w, err = LoadWorld(t.Context(), repo, true); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		stop = cancel
		go w.Run(ctx)
	}
	type place struct {
		who  string
		kind sim.ItemKind
	}
	everything := func() (all map[place]sim.GoodRow, units map[sim.ItemKind]int) {
		all, units = map[place]sim.GoodRow{}, map[sim.ItemKind]int{}
		add := func(who string, g sim.Goods) {
			for kind, qty := range g.Kinds() {
				row := g.Row(kind)
				row.Bought.At = row.Bought.At.UTC().Round(time.Microsecond)
				all[place{who, kind}] = row
				units[kind] += qty
			}
		}
		do(func(w *sim.World) {
			for id, a := range w.Actors {
				add("pack of "+string(id), a.Goods)
			}
			for id, a := range w.AwayActors {
				add("home of "+string(id), a.Goods)
				add("journey of "+string(id), a.Away.Pack)
			}
			for id, o := range w.VillageObjects {
				if o.Store != nil {
					add("shelf "+string(id)+" of "+string(o.Store.Owner), o.Store.Goods)
				}
			}
		})
		return all, units
	}

	start()
	var people []sim.ActorID
	var kinds, wearing []sim.ItemKind
	do(func(w *sim.World) {
		for _, id := range slices.Sorted(maps.Keys(w.Actors)) {
			a := w.Actors[id]
			if len(people) == 12 {
				break // few enough that they deal often with each other
			}
			if a.Kind != sim.KindNPCShared && a.Kind != sim.KindNPCStateful {
				continue
			}
			people = append(people, id)
			if o := w.VillageObjects[sim.VillageObjectID(a.WorkStructureID)]; o != nil && o.OwnerActorID == id {
				o.Tags = append(o.Tags, sim.TagStore)
				a.InsideStructureID = a.WorkStructureID
			}
		}
		for _, kind := range slices.Sorted(maps.Keys(w.ItemKinds)) {
			if def := w.ItemKinds[kind]; def.DurabilityUses > 0 || def.WearMinutes > 0 {
				wearing = append(wearing, kind)
			}
		}
		for _, id := range people {
			for kind := range w.Actors[id].Goods.Kinds() {
				if !slices.Contains(kinds, kind) {
					kinds = append(kinds, kind)
				}
			}
		}
		slices.SortFunc(kinds, func(x, y sim.ItemKind) int { return cmp.Compare(x, y) })
	})
	kinds = append(kinds[:min(len(kinds), 4)], wearing...)
	_, there := everything()
	shelved, traveled, manySpares := 0, 0, 0

	for round := range 12 {
		for range 300 {
			who, to, kind, n := people[r.IntN(len(people))], people[r.IntN(len(people))], kinds[r.IntN(len(kinds))], 1+r.IntN(3)
			now := time.Unix(1_790_000_000+int64(r.IntN(5))*86400, 0).UTC()
			switch r.IntN(8) {
			case 0, 1:
				do(func(w *sim.World) {
					if a := w.Actors[who]; a != nil {
						a.Goods.Add(kind, n)
						there[kind] += n
					}
				})
			case 2, 3:
				do(func(w *sim.World) {
					if a, b := w.Actors[who], w.Actors[to]; a != nil && b != nil && a != b {
						if r.IntN(2) == 0 {
							n = a.Goods.Count(kind) // the one in use goes only with the last
						}
						if lot, ok := a.Goods.Take(kind, n); ok {
							b.Goods.PutBought(lot, a.DisplayName, now)
						}
					}
				})
			case 4, 5:
				do(func(w *sim.World) {
					a, def := w.Actors[who], w.ItemKinds[kind]
					if a == nil || a.Goods.Count(kind) == 0 {
						return
					}
					gone := 0
					switch {
					case def.DurabilityUses > 0:
						_, gone = a.Goods.UseTool(kind, def.DurabilityUses, min(n, a.Goods.Count(kind)))
					case def.WearMinutes > 0:
						_, gone = a.Goods.WearGarment(kind, def.WearMinutes, 20*n)
					case a.Goods.Spend(kind, n):
						gone = n
					}
					there[kind] -= gone
				})
			case 6: // to his shop, or out of it
				do(func(w *sim.World) {
					if a := w.Actors[who]; a != nil && a.WorkStructureID != "" {
						if a.InsideStructureID != "" {
							a.InsideStructureID, a.Pos = "", sim.TilePos{X: a.Pos.X + 40, Y: a.Pos.Y}
						} else {
							a.InsideStructureID, a.Pos = a.WorkStructureID, sim.TilePos{X: a.Pos.X - 40, Y: a.Pos.Y}
						}
					}
				})
			case 7: // to another village, or back
				var rows []sim.ActorInventoryRow
				away := false
				do(func(w *sim.World) {
					if a := w.Actors[who]; a != nil {
						for k, has := range a.Goods.Kinds() {
							if len(rows) < 3 {
								rows = append(rows, sim.ActorInventoryRow{ItemKind: string(k), Quantity: 1 + r.IntN(has)})
							}
						}
					}
					away = w.AwayActors[who] != nil
				})
				var err error
				if away {
					_, err = w.Send(sim.BringBack(who, now))
				} else if len(w.Published().Actors) > len(people)/2 {
					_, err = w.Send(sim.SendAway(who, 0, rows, now))
				}
				if err != nil && r.IntN(1000) == 0 {
					t.Log(err)
				}
			}
		}
		was, units := everything()
		for kind := range maps.Keys(there) {
			if there[kind] != units[kind] {
				t.Fatalf("round %d: there are %d %s, want %d", round, units[kind], kind, there[kind])
			}
		}
		for p, row := range was {
			if len(row.Spares) > 1 {
				manySpares++
			}
			if strings.HasPrefix(p.who, "shelf") {
				shelved++
			}
			if strings.HasPrefix(p.who, "journey") {
				traveled++
			}
		}
		if _, err := sim.CheckpointNow(t.Context(), w, func(ctx context.Context, cp *sim.CheckpointSnapshot) error { return SaveWorld(ctx, repo, cp) }); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		stop()
		start()
		is, _ := everything()
		if !reflect.DeepEqual(is, was) {
			for p := range was {
				if !reflect.DeepEqual(is[p], was[p]) {
					t.Errorf("round %d, %s, %s: %+v after the start, and it was %+v", round, p.who, p.kind, is[p], was[p])
				}
			}
			t.Fatalf("round %d: %d goods, and there were %d", round, len(is), len(was))
		}
	}
	stop()
	if shelved == 0 || traveled == 0 || manySpares == 0 {
		t.Errorf("%d goods lay on shelves, %d were on a journey and %d had two worn spares or more: the test saw too little", shelved, traveled, manySpares)
	}
	t.Logf("%d goods on shelves, %d on journeys, %d with worn spares, %d kinds", shelved, traveled, manySpares, len(kinds))
}
