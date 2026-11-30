package sim_test

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// catalog_edit_alias_test.go — LLM-1062. A value in World.ItemKinds /
// World.Recipes is never changed after it goes in, because published snapshots
// share it. Copying a struct still shares its slices' backing arrays, so these
// tests write through every slice the caller or the result holds and assert
// the published def / recipe does not change. Uses buildCatalogCOWTestWorld
// (catalog_edit_cow_test.go): stew kind with hunger 10, a stew recipe.

func fullRecipe() sim.ItemRecipe {
	return sim.ItemRecipe{
		OutputItem: "stew", OutputQty: 2, RateQty: 1, RatePerHours: 2,
		Inputs:      []sim.RecipeInput{{Item: "milk", Qty: 1}},
		BoostInputs: []sim.BoostInput{{Item: "water", Qty: 1, BonusQty: 1}},
		BoostState:  []sim.BoostState{{State: sim.BoostStateHearthLit, BonusQty: 1}},
		SpeedInputs: []sim.SpeedInput{{Item: "water", Qty: 1, RatePct: 150}},
	}
}

// Write through every slice of r. Each slice has one element (fullRecipe). The
// ingredient's ITEM changes too (milk -> salt), so an aliased write would also
// leave the reverse index stale, not just change a quantity.
func scribbleRecipe(r sim.ItemRecipe) {
	r.Inputs[0].Item = "salt"
	r.Inputs[0].Qty = 99
	r.BoostInputs[0].BonusQty = 99
	r.BoostState[0].BonusQty = 99
	r.SpeedInputs[0].RatePct = 199
}

func assertStewRecipeIntact(t *testing.T, w *sim.World) {
	t.Helper()
	got := w.Published().Recipes["stew"]
	if got == nil {
		t.Fatal("published stew recipe missing")
	}
	// OutputQty 2 is fullRecipe's, not the seeded recipe's 1: the edit landed.
	if got.OutputQty != 2 {
		t.Errorf("published stew OutputQty = %d, want 2 (the edit did not land)", got.OutputQty)
	}
	if len(got.Inputs) != 1 || len(got.BoostInputs) != 1 || len(got.BoostState) != 1 || len(got.SpeedInputs) != 1 {
		t.Fatalf("published stew recipe slice lengths wrong, want one each: %+v", got)
	}
	if got.Inputs[0].Item != "milk" || got.Inputs[0].Qty != 1 || got.BoostInputs[0].BonusQty != 1 ||
		got.BoostState[0].BonusQty != 1 || got.SpeedInputs[0].RatePct != 150 {
		t.Errorf("published stew recipe changed through a caller slice: %+v", got)
	}
	// The reverse index must still match the catalog: milk -> stew, no salt.
	uses := w.Published().RecipeUses
	if got := uses["milk"]; len(got) != 1 || got[0] != "stew" {
		t.Errorf("RecipeUses[milk] = %v, want [stew]", got)
	}
	if got := uses["salt"]; len(got) != 0 {
		t.Errorf("RecipeUses[salt] = %v, want no edge", got)
	}
}

func TestSetRecipe_CallerSlicesNotShared(t *testing.T) {
	t.Run("caller writes after the send", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		r := fullRecipe()
		if _, err := w.Send(sim.SetRecipe(r)); err != nil {
			t.Fatalf("SetRecipe: %v", err)
		}
		scribbleRecipe(r)
		assertStewRecipeIntact(t, w)
	})

	// The command is built, then the caller changes its recipe before the
	// world goroutine runs it. The catalog gets the recipe as it was at build.
	// The result is still the caller's own r, so it shows the caller's edits.
	t.Run("caller writes between build and run", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		r := fullRecipe()
		cmd := sim.SetRecipe(r)
		scribbleRecipe(r)
		res, err := w.Send(cmd)
		if err != nil {
			t.Fatalf("SetRecipe: %v", err)
		}
		assertStewRecipeIntact(t, w)
		got, ok := res.(sim.ItemRecipe)
		if !ok {
			t.Fatalf("result type %T, want sim.ItemRecipe", res)
		}
		if got.Inputs[0].Item != "salt" || got.Inputs[0].Qty != 99 {
			t.Errorf("result Inputs = %+v, want the caller's own edited slice", got.Inputs)
		}
	})
}

func TestSetItemKind_SlicesNotShared(t *testing.T) {
	assertStewIntact := func(t *testing.T, w *sim.World) {
		t.Helper()
		got := w.Published().ItemKinds["stew"]
		if got == nil {
			t.Fatal("published stew def missing")
		}
		if len(got.Capabilities) != 1 || got.Capabilities[0] != "portable" {
			t.Errorf("published stew capabilities changed: %v", got.Capabilities)
		}
		if len(got.Satisfies) != 1 || got.Satisfies[0].Immediate != 10 {
			t.Errorf("published stew satiation changed: %+v", got.Satisfies)
		}
	}
	stewEdit := func() sim.ItemKindDef {
		return sim.ItemKindDef{Name: "stew", DisplayLabel: "Beef Stew", Category: sim.ItemCategoryFood,
			Capabilities: []string{"portable"}}
	}

	t.Run("caller writes Capabilities after the send", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		def := stewEdit()
		if _, err := w.Send(sim.SetItemKind(def)); err != nil {
			t.Fatalf("SetItemKind: %v", err)
		}
		def.Capabilities[0] = "scribbled"
		assertStewIntact(t, w)
	})

	t.Run("caller writes Capabilities between build and run", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		def := stewEdit()
		cmd := sim.SetItemKind(def)
		def.Capabilities[0] = "scribbled"
		if _, err := w.Send(cmd); err != nil {
			t.Fatalf("SetItemKind: %v", err)
		}
		assertStewIntact(t, w)
	})

	// On an insert the caller's own Satisfies is stored. A write to it after
	// the command is built must not reach the catalog. (The update cases above
	// cannot show this: an update replaces Satisfies with the existing entry's.)
	t.Run("caller writes Satisfies on insert between build and run", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		def := sim.ItemKindDef{Name: "cider", DisplayLabel: "Cider", Category: sim.ItemCategoryFood,
			Satisfies: []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 6}}}
		cmd := sim.SetItemKind(def)
		def.Satisfies[0].Immediate = 999
		if _, err := w.Send(cmd); err != nil {
			t.Fatalf("SetItemKind: %v", err)
		}
		got := w.Published().ItemKinds["cider"]
		if got == nil || len(got.Satisfies) != 1 || got.Satisfies[0].Immediate != 6 {
			t.Errorf("published cider = %+v, want thirst 6 from build time", got)
		}
	})

	// The new entry's Satisfies is its own copy, not the previous entry's
	// backing array (compared by element address, no write needed).
	t.Run("update gets its own Satisfies storage", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		oldStew := w.Published().ItemKinds["stew"]
		if _, err := w.Send(sim.SetItemKind(stewEdit())); err != nil {
			t.Fatalf("SetItemKind: %v", err)
		}
		newStew := w.Published().ItemKinds["stew"]
		if oldStew == nil || newStew == nil {
			t.Fatalf("stew entry missing: old=%v new=%v", oldStew, newStew)
		}
		if len(newStew.Satisfies) != 1 || len(oldStew.Satisfies) != 1 {
			t.Fatalf("satiation lengths old=%d new=%d, want 1 and 1", len(oldStew.Satisfies), len(newStew.Satisfies))
		}
		if &newStew.Satisfies[0] == &oldStew.Satisfies[0] {
			t.Errorf("new stew shares Satisfies storage with the previous entry")
		}
	})

	// On an update the stored def carries the existing satiation forward. The
	// returned def must not share that slice (or Capabilities) with it.
	t.Run("caller writes the returned def", func(t *testing.T) {
		w, stop := buildCatalogCOWTestWorld(t)
		defer stop()
		res, err := w.Send(sim.SetItemKind(stewEdit()))
		if err != nil {
			t.Fatalf("SetItemKind: %v", err)
		}
		got, ok := res.(sim.ItemKindDef)
		if !ok {
			t.Fatalf("result type %T, want sim.ItemKindDef", res)
		}
		if len(got.Satisfies) != 1 || len(got.Capabilities) != 1 {
			t.Fatalf("returned def = %+v, want one satiation entry and one capability", got)
		}
		got.Satisfies[0].Immediate = 999
		got.Capabilities[0] = "scribbled"
		assertStewIntact(t, w)
	})
}
