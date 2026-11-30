package sim_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// catalog_edit_cow_test.go — LLM-1046. The published Snapshot aliases
// World.ItemKinds and World.Recipes (no clone), and HTTP handlers and the
// perception worker pool read those maps off the world goroutine. So the three
// live catalog edits (SetItemKind, SetItemSatisfaction, SetRecipe) must never
// write into a map a published snapshot holds: each builds a new map and
// assigns it. The first test checks that an old snapshot's map does not change
// while the new snapshot sees the edit. The second runs the edits while another
// goroutine ranges the published maps; under `go test -race` an in-place map
// write fails it as a data race.

func buildCatalogCOWTestWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"stew": {Name: "stew", DisplayLabel: "Hearty Stew", Category: sim.ItemCategoryFood, SortOrder: 5,
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 10}}},
		"milk":  {Name: "milk", DisplayLabel: "Milk", Category: sim.ItemCategoryFood},
		"water": {Name: "water", DisplayLabel: "Water", Category: sim.ItemCategoryFood},
	})
	handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{
		"stew": {OutputItem: "stew", OutputQty: 1, RateQty: 1, RatePerHours: 2,
			Inputs: []sim.RecipeInput{{Item: "milk", Qty: 1}}},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	// Send one no-op command so Run has published a snapshot before the test
	// captures one.
	if _, err := w.Send(sim.Command{Fn: func(*sim.World) (any, error) { return nil, nil }}); err != nil {
		t.Fatalf("warm-up command: %v", err)
	}
	return w, func() { cancel(); <-done }
}

func TestCatalogEdits_LeavePublishedSnapshotMapsUnchanged(t *testing.T) {
	t.Run("SetItemKind insert", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		old := w.Published()
		oldLen := len(old.ItemKinds)

		if _, err := w.Send(sim.SetItemKind(sim.ItemKindDef{Name: "shovel", DisplayLabel: "Shovel", Category: "tool"})); err != nil {
			t.Fatalf("SetItemKind: %v", err)
		}

		if _, ok := old.ItemKinds["shovel"]; ok {
			t.Errorf("old snapshot's ItemKinds gained the new key: the edit wrote into the published map")
		}
		if len(old.ItemKinds) != oldLen {
			t.Errorf("old snapshot's ItemKinds len = %d, want %d", len(old.ItemKinds), oldLen)
		}
		if got := w.Published().ItemKinds["shovel"]; got == nil || got.DisplayLabel != "Shovel" {
			t.Errorf("new snapshot shovel = %+v, want the inserted def", got)
		}
	})

	t.Run("SetItemKind update", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		old := w.Published()
		oldStew := old.ItemKinds["stew"]

		if _, err := w.Send(sim.SetItemKind(sim.ItemKindDef{Name: "stew", DisplayLabel: "Beef Stew", Category: sim.ItemCategoryFood})); err != nil {
			t.Fatalf("SetItemKind: %v", err)
		}

		if old.ItemKinds["stew"] != oldStew {
			t.Errorf("old snapshot's stew entry was replaced: the edit wrote into the published map")
		}
		if oldStew.DisplayLabel != "Hearty Stew" {
			t.Errorf("old stew def was mutated in place: label %q", oldStew.DisplayLabel)
		}
		if got := w.Published().ItemKinds["stew"]; got == nil || got.DisplayLabel != "Beef Stew" {
			t.Errorf("new snapshot stew = %+v, want label Beef Stew", got)
		}
	})

	t.Run("SetItemSatisfaction", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		old := w.Published()
		oldStew := old.ItemKinds["stew"]
		oldLen := len(old.ItemKinds)

		if _, err := w.Send(sim.SetItemSatisfaction("stew", "hunger", 25)); err != nil {
			t.Fatalf("SetItemSatisfaction: %v", err)
		}

		if old.ItemKinds["stew"] != oldStew {
			t.Errorf("old snapshot's stew entry was replaced: the edit wrote into the published map")
		}
		if len(old.ItemKinds) != oldLen {
			t.Errorf("old snapshot's ItemKinds len = %d, want %d", len(old.ItemKinds), oldLen)
		}
		if oldStew.Satisfies[0].Immediate != 10 {
			t.Errorf("old stew satiation was mutated in place: %+v", oldStew.Satisfies)
		}
		got := w.Published().ItemKinds["stew"]
		if got == nil || len(got.Satisfies) != 1 || got.Satisfies[0].Immediate != 25 {
			t.Errorf("new snapshot stew satiation = %+v, want hunger 25", got)
		}
	})

	t.Run("SetItemSatisfaction new attribute", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		old := w.Published()
		oldStew := old.ItemKinds["stew"]

		if _, err := w.Send(sim.SetItemSatisfaction("stew", "thirst", 4)); err != nil {
			t.Fatalf("SetItemSatisfaction: %v", err)
		}

		if old.ItemKinds["stew"] != oldStew || len(oldStew.Satisfies) != 1 ||
			oldStew.Satisfies[0].Attribute != "hunger" || oldStew.Satisfies[0].Immediate != 10 {
			t.Errorf("old snapshot's stew changed: %+v", old.ItemKinds["stew"])
		}
		got := w.Published().ItemKinds["stew"]
		if got == nil || len(got.Satisfies) != 2 ||
			got.Satisfies[0].Attribute != "hunger" || got.Satisfies[0].Immediate != 10 ||
			got.Satisfies[1].Attribute != "thirst" || got.Satisfies[1].Immediate != 4 {
			t.Errorf("new snapshot stew satiation = %+v, want hunger 10 plus thirst 4", got)
		}
	})

	t.Run("SetRecipe insert", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		old := w.Published()
		oldLen := len(old.Recipes)

		if _, err := w.Send(sim.SetRecipe(sim.ItemRecipe{OutputItem: "milk", OutputQty: 2, RateQty: 1, RatePerHours: 1})); err != nil {
			t.Fatalf("SetRecipe: %v", err)
		}

		if _, ok := old.Recipes["milk"]; ok {
			t.Errorf("old snapshot's Recipes gained the new key: the edit wrote into the published map")
		}
		if len(old.Recipes) != oldLen {
			t.Errorf("old snapshot's Recipes len = %d, want %d", len(old.Recipes), oldLen)
		}
		if got := w.Published().Recipes["milk"]; got == nil || got.OutputQty != 2 {
			t.Errorf("new snapshot milk recipe = %+v, want OutputQty 2", got)
		}
	})

	t.Run("SetRecipe update", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		old := w.Published()
		oldStew := old.Recipes["stew"]

		if _, err := w.Send(sim.SetRecipe(sim.ItemRecipe{OutputItem: "stew", OutputQty: 3, RateQty: 1, RatePerHours: 2})); err != nil {
			t.Fatalf("SetRecipe: %v", err)
		}

		if old.Recipes["stew"] != oldStew {
			t.Errorf("old snapshot's stew recipe was replaced: the edit wrote into the published map")
		}
		if oldStew.OutputQty != 1 {
			t.Errorf("old stew recipe was mutated in place: OutputQty %d", oldStew.OutputQty)
		}
		if got := w.Published().Recipes["stew"]; got == nil || got.OutputQty != 3 {
			t.Errorf("new snapshot stew recipe = %+v, want OutputQty 3", got)
		}
	})

	// The reverse index (input -> outputs) must follow the new map: an
	// ingredient swap drops the old edge and adds the new one in the new
	// snapshot, while the old snapshot keeps its old index.
	t.Run("SetRecipe ingredient change updates RecipeUses", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		// Set the milk recipe through SetRecipe first so the index is built from
		// a live edit, not from the boot path.
		if _, err := w.Send(sim.SetRecipe(sim.ItemRecipe{OutputItem: "stew", OutputQty: 1, RateQty: 1, RatePerHours: 2,
			Inputs: []sim.RecipeInput{{Item: "milk", Qty: 1}}})); err != nil {
			t.Fatalf("SetRecipe (milk): %v", err)
		}
		old := w.Published()
		if got := old.RecipeUses["milk"]; len(got) != 1 || got[0] != "stew" {
			t.Fatalf("RecipeUses[milk] = %v, want [stew]", got)
		}

		if _, err := w.Send(sim.SetRecipe(sim.ItemRecipe{OutputItem: "stew", OutputQty: 1, RateQty: 1, RatePerHours: 2,
			Inputs: []sim.RecipeInput{{Item: "water", Qty: 1}}})); err != nil {
			t.Fatalf("SetRecipe: %v", err)
		}

		if got := old.RecipeUses["milk"]; len(got) != 1 || got[0] != "stew" || len(old.RecipeUses["water"]) != 0 {
			t.Errorf("old snapshot RecipeUses changed: %v", old.RecipeUses)
		}
		uses := w.Published().RecipeUses
		if len(uses["milk"]) != 0 {
			t.Errorf("new snapshot still has milk -> %v, want no edge", uses["milk"])
		}
		if len(uses["water"]) != 1 || uses["water"][0] != "stew" {
			t.Errorf("new snapshot RecipeUses[water] = %v, want [stew]", uses["water"])
		}
	})

	// Two edits in a row: the second copies the map the first one built, so
	// both keys survive.
	t.Run("two edits keep both keys", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()

		for _, name := range []sim.ItemKind{"shovel", "rake"} {
			if _, err := w.Send(sim.SetItemKind(sim.ItemKindDef{Name: name, DisplayLabel: string(name), Category: "tool"})); err != nil {
				t.Fatalf("SetItemKind %s: %v", name, err)
			}
		}
		for _, out := range []sim.ItemKind{"milk", "water"} {
			if _, err := w.Send(sim.SetRecipe(sim.ItemRecipe{OutputItem: out, OutputQty: 1, RateQty: 1, RatePerHours: 1})); err != nil {
				t.Fatalf("SetRecipe %s: %v", out, err)
			}
		}

		snap := w.Published()
		if snap.ItemKinds["shovel"] == nil || snap.ItemKinds["rake"] == nil || snap.ItemKinds["stew"] == nil {
			t.Errorf("ItemKinds lost a key: %v", snap.ItemKinds)
		}
		if snap.Recipes["milk"] == nil || snap.Recipes["water"] == nil || snap.Recipes["stew"] == nil {
			t.Errorf("Recipes lost a key: %v", snap.Recipes)
		}
	})
}

// TestCatalogEdits_RaceWithPublishedReaders is stress coverage, best run with
// `go test -race`. In each subtest a reader goroutine keeps ranging the
// published ItemKinds and Recipes maps (what the HTTP handlers and perception
// do) while the world goroutine applies one edit many times. The deterministic
// guard is the snapshot test above; this one checks the real concurrent shape.
// With an in-place map write the race detector reports a data race (and a plain
// run can stop with "concurrent map iteration and map write"). It is not a
// guaranteed failure, because it depends on how the goroutines are scheduled.
func TestCatalogEdits_RaceWithPublishedReaders(t *testing.T) {
	edits := []struct {
		name string
		cmd  func(i int) sim.Command
	}{
		{"SetItemKind", func(i int) sim.Command {
			return sim.SetItemKind(sim.ItemKindDef{Name: "shovel", DisplayLabel: "Shovel", Category: "tool", SortOrder: i})
		}},
		{"SetItemSatisfaction", func(i int) sim.Command {
			return sim.SetItemSatisfaction("stew", "hunger", 10+i)
		}},
		{"SetRecipe", func(i int) sim.Command {
			return sim.SetRecipe(sim.ItemRecipe{OutputItem: "stew", OutputQty: 1 + i%3, RateQty: 1, RatePerHours: 2})
		}},
	}
	for _, e := range edits {
		t.Run(e.name, func(t *testing.T) {
			w, stop := buildCatalogCOWTestWorld(t)
			defer stop()

			// A closed channel stops the reader; the WaitGroup makes the test
			// wait for it to exit before the world is torn down. ready is
			// closed after the reader's first full pass over both maps, so the
			// edits cannot all finish before it reads. passes is read only
			// after wg.Wait, which orders it after the reader's last write.
			quit := make(chan struct{})
			ready := make(chan struct{})
			var wg sync.WaitGroup
			passes := 0
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					snap := w.Published()
					entries := 0
					for _, def := range snap.ItemKinds {
						entries += 1 + len(def.Satisfies)
					}
					for _, r := range snap.Recipes {
						entries += r.OutputQty
					}
					if entries == 0 {
						t.Errorf("reader saw empty catalogs")
					}
					passes++
					if passes == 1 {
						close(ready)
					}
					select {
					case <-quit:
						return
					default:
					}
				}
			}()

			<-ready
			for i := 0; i < 200; i++ {
				if _, err := w.Send(e.cmd(i)); err != nil {
					t.Errorf("%s: %v", e.name, err)
					break
				}
			}
			close(quit)
			wg.Wait()
			t.Logf("reader made %d passes", passes)
		})
	}
}
