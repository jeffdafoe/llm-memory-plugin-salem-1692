package pg

import (
	"context"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1656: in a new village the keeper of the Tavern goes out, the village is saved and
// starts again, and his goods are on the shelf, each with what is known of it. The down gives
// them back to him.
func TestShopStore_Integration(t *testing.T) {
	const john, tavern = sim.ActorID("019da6b2-7074-7b19-ab19-89b6fc3a29a1"), sim.VillageObjectID("019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9")
	f := newInstall(t)
	start := func() (func(fn func(w *sim.World)), func()) {
		w, err := LoadWorld(t.Context(), NewRepository(f.Pool), false)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		go w.Run(ctx)
		return func(fn func(w *sim.World)) {
			t.Helper()
			if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { fn(w); return nil, nil }}); err != nil {
				t.Fatal(err)
			}
		}, cancel
	}
	do, stop := start()
	found := false
	do(func(w *sim.World) {
		a := w.Actors[john]
		if found = a != nil && w.VillageObjects[tavern] != nil && w.VillageObjects[tavern].OwnerActorID == john; !found {
			return
		}
		w.VillageObjects[tavern].Tags = append(w.VillageObjects[tavern].Tags, sim.TagStore)
		a.InsideStructureID, a.Coins = sim.StructureID(tavern), 100
		a.Goods = sim.GoodsOf(map[sim.ItemKind]int{"stew": 27, "skillet": 2, "whalebone_charm": 1})
		a.Goods = a.Goods.WithWear(map[sim.ItemKind]int{"skillet": 7})
	})
	if !found {
		t.Fatal("the new village has no John Ellis with a Tavern")
	}
	do(func(w *sim.World) {
		a := w.Actors[john]
		a.InsideStructureID, a.Pos = "", sim.TilePos{X: a.Pos.X + 30, Y: a.Pos.Y}
	})
	var saved *sim.CheckpointSnapshot
	do(func(w *sim.World) { saved = w.BuildCheckpointSnapshot() })
	if err := SaveWorld(t.Context(), NewRepository(f.Pool), saved); err != nil {
		t.Fatal(err)
	}
	stop()
	do, stop = start()
	do(func(w *sim.World) {
		a, shelf := w.Actors[john], w.VillageObjects[tavern].Store
		if shelf == nil || shelf.Owner != john || shelf.Goods.Count("stew") != 27 || shelf.Goods.Count("skillet") != 2 || shelf.Goods.Row("skillet").Left != 7 {
			t.Errorf("after the start the shelf is %+v", shelf)
		}
		if a.Goods.Count("stew") != 0 || a.Goods.Count("whalebone_charm") != 1 {
			t.Errorf("after the start he carries %v", a.Goods.Counts())
		}
	})
	stop()
	beforeThings(t, f)
	execAll(t, f, readMigrationsFile(t, "LLM-1656-shop-store_down.sql"))
	if got := column(t, f, `SELECT item_kind || ' ' || quantity FROM actor_inventory WHERE actor_id = '`+string(john)+`' ORDER BY item_kind`); len(got) != 3 || got[1] != "stew 27" {
		t.Errorf("after the down he has %v", got)
	}
	execAll(t, f, readMigrationsFile(t, "LLM-1656-shop-store_up.sql"))
}
