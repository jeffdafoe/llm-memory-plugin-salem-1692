package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// maker_order_golden_test.go — LLM-1689. The page's half of "a sale that is over does not
// stop an order to the maker": the engine takes the order, so the maker stays in the list
// of suppliers. Before, one bundle sold to the sawyer took the sawmill off the list for
// three hours.

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "keeper_restock_keeps_the_maker_she_sold_to",
		summary: "LLM-1689: Hannah is low on firewood. An hour ago she sold some to Jotham Garrick, who makes it at the " +
			"sawmill. The golden pins that the sawmill is still a place to buy it. The twin of " +
			"keeper_restock_drops_supplier_she_sold_to, where the man she sold it to does not make it.",
		build: keeperRestockKeepsTheMakerSheSoldTo,
	})
}

// keeperRestockKeepsTheMakerSheSoldTo is keeperRestockDropsSupplierSheSoldTo with the man
// she sold firewood to as its maker, and nobody else who has any.
func keeperRestockKeepsTheMakerSheSoldTo() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, hannah, warrants := keeperRestockDropsSupplierSheSoldTo()
	delete(snap.Actors, "martha")
	delete(snap.Structures, "marthas_copse")
	delete(snap.VillageObjects, "marthas_copse")
	snap.Structures["general_store"] = plainStructure("general_store", "Sawmill")
	snap.VillageObjects["general_store"].Tags = nil
	jotham := snap.Actors["josiah"]
	jotham.DisplayName, jotham.Role = "Jotham Garrick", "sawyer"
	jotham.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "firewood", Source: sim.RestockSourceProduce, Max: 40}}}
	return snap, hannah, warrants
}

func TestSoldToKeepsTheMaker(t *testing.T) {
	const bar = "you sold it to them yourself"
	for _, tc := range []struct {
		name   string
		set    func(hannah, jotham *sim.ActorSnapshot)
		barred bool
	}{
		{"he makes it", func(_, _ *sim.ActorSnapshot) {}, false},
		{"he only gathers it", func(_, jotham *sim.ActorSnapshot) {
			jotham.RestockPolicy.Restock[0].Source = sim.RestockSourceForage
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, id, warrants := keeperRestockKeepsTheMakerSheSoldTo()
			tc.set(snap.Actors[id], snap.Actors["josiah"])
			out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
			if got := strings.Contains(out, bar); got != tc.barred {
				t.Errorf("barred = %v, want %v; got:\n%s", got, tc.barred, out)
			}
			if got := strings.Contains(out, "(destination: general_store)"); got == tc.barred {
				t.Errorf("the sawmill is a destination = %v, want %v; got:\n%s", got, !tc.barred, out)
			}
		})
	}
}
