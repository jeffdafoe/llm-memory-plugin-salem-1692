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
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(strings.ToLower(line), "map") {
				t.Log(line)
			}
		}
		if strings.Contains(text, "map of salem") || strings.Contains(text, "maps of salem") {
			t.Error("the village is written small")
		}
		return text
	}
	if text := read(3, 2); strings.Count(text, "ap of Salem")+strings.Count(text, "aps of Salem") < 3 {
		t.Errorf("he does not read of his maps, their price and those of the trader:\n%s", text)
	}
	if text := read(0, 0); strings.Contains(strings.ToLower(text), "map") {
		t.Errorf("there is no map, and he reads of one:\n%s", text)
	}
}
