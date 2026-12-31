package sim_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// recipe_uses_load_test.go — LLM-1061. The recipe reverse index (input -> the
// items it helps make, LLM-166) must come from the LOADED catalog. NewWorld's
// republish memoizes it from the empty catalog before LoadWorld fills
// World.Recipes, so FinalizeLoad has to rebuild it. These tests load a catalog
// and check the index and the consume rejection with no SetRecipe call first.
// The pg loader's twin is TestLoadWorld_RecipeUsesBuiltFromLoadedCatalog in
// repo/pg.

func loadRecipeUsesWorld(t *testing.T) *sim.World {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		// Food with no Satisfies: inedible raw, so consume rejects it.
		"meat": {Name: "meat", DisplayLabel: "Meat", DisplayLabelSingular: "cut of meat",
			DisplayLabelPlural: "cuts of meat", Category: sim.ItemCategoryFood},
		"stew": {Name: "stew", DisplayLabel: "Stew", DisplayLabelSingular: "bowl of stew"},
	})
	handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{
		"stew": {OutputItem: "stew", OutputQty: 1, RateQty: 1, RatePerHours: 2,
			Inputs: []sim.RecipeInput{{Item: "meat", Qty: 2}}},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"josiah": {ID: "josiah", DisplayName: "Josiah", Goods: sim.GoodsOf(map[sim.ItemKind]int{"meat": 3})},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	return w
}

func TestLoadWorld_RecipeUsesBuiltFromLoadedCatalog(t *testing.T) {
	w := loadRecipeUsesWorld(t)
	got := w.Published().RecipeUses
	want := map[sim.ItemKind][]sim.ItemKind{"meat": {"stew"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("published RecipeUses after load = %v, want %v", got, want)
	}
}

// The LLM-166 consume rejection names what the ingredient is for right after
// load, not only after a live recipe/set.
func TestLoadWorld_InedibleIngredientNamesRecipeUse(t *testing.T) {
	w := loadRecipeUsesWorld(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	_, err := w.Send(sim.Consume("josiah", "meat", 1, time.Now().UTC()))
	if err == nil || !errors.Is(err, sim.ErrNotConsumable) {
		t.Fatalf("meat consume: want ErrNotConsumable, got %v", err)
	}
	if got, want := err.Error(), "you cannot eat a cut of meat — it's used to produce stew"; got != want {
		t.Errorf("consume message = %q, want %q", got, want)
	}
}
