package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1646: what the keeper of the store reads of the map of the village: what he carries, what it
// fetches, and that a trader has brought some. When he has none, nothing is said of it, although he
// has a line to buy them: only players want one.
func TestTheKeeperReadsOfTheMap(t *testing.T) {
	read := func(his, traders int) string {
		snap, josiah, warrants := distributorViewsFactorScenario()
		def := sim.ItemKindDef{Name: sim.VillageMapKind, DisplayLabel: "Map of Salem", DisplayLabelSingular: "map of Salem", DisplayLabelPlural: "maps of Salem",
			Category: "gear", Capabilities: []string{"portable", sim.CapabilityMap}, OfVillage: true,
			Ours: &sim.OwnGoodNames{Village: "Salem", Label: "Map", One: "map", Many: "maps"}}
		snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{def.Name: &def}
		snap.Recipes[def.Name] = &sim.ItemRecipe{OutputItem: def.Name, OutputQty: 1, WholesalePrice: 4, RetailPrice: 8}
		snap.RestockReorderPct = 25
		keeper := snap.Actors[josiah]
		keeper.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: def.Name, Source: sim.RestockSourceBuy, Max: 3}}}
		keeper.Goods.Add(def.Name, his)
		for id, a := range snap.Actors {
			if id != josiah {
				a.Goods.Add(def.Name, traders)
			}
		}
		text := combinedPrompt(Render(Build(snap, josiah, warrants), DefaultRenderConfig()))
		if strings.Contains(text, "map of salem") || strings.Contains(text, "maps of salem") {
			t.Error("the village is written small")
		}
		return text
	}
	const carried, price, brought = "You are carrying: maps of Salem (x3).", "- Map of Salem: 4 to 8 coins each.", "2 maps of Salem (the customary price is about 4)"
	for _, c := range []struct {
		his, traders int
		want, never  []string
	}{
		{3, 2, []string{carried, price, brought}, nil},
		{3, 0, []string{carried, price}, []string{brought}},
		{0, 2, []string{brought}, []string{carried, price}},
	} {
		text := read(c.his, c.traders)
		for _, want := range c.want {
			if !strings.Contains(text, want) {
				t.Errorf("he has %d and the trader %d: %q is not in\n%s", c.his, c.traders, want, text)
			}
		}
		for _, never := range c.never {
			if strings.Contains(text, never) {
				t.Errorf("he has %d and the trader %d, and he reads %q", c.his, c.traders, never)
			}
		}
	}
	if text := read(0, 0); strings.Contains(strings.ToLower(text), "map") {
		t.Errorf("there is no map, and he reads of one:\n%s", text)
	}
}
