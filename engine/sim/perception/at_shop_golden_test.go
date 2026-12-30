package perception

import (
	"maps"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// at_shop_golden_test.go — LLM-1656: what a keeper reads of his shop while he is out, and
// what a buyer reads of it.

// millerOut is cornSnapshot with the miller outdoors, far from his Mill, his goods on its shelf.
func millerOut() *sim.Snapshot {
	snap := cornSnapshot(400)
	joseph := snap.Actors["joseph"]
	joseph.InsideStructureID, joseph.Pos = "", sim.TilePos{X: 200, Y: 200}
	joseph.Inventory, joseph.Shelved = map[sim.ItemKind]int{}, map[sim.ItemKind]int{"cornmeal": 9, "corn": 20}
	return snap
}

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "miller_out_with_his_goods_at_the_mill",
		summary: "LLM-1656: Joseph Scott is out, and his corn and cornmeal are on the shelf of the Mill. He reads what he " +
			"has there and that it stays there, and he is not told to buy corn: he has all that he has room for.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return millerOut(), "joseph", nil },
	})
}

func TestAKeeperOutKnowsWhatIsInHisShop(t *testing.T) {
	read := func(snap *sim.Snapshot, who sim.ActorID) string {
		return renderScenario(perceptionScenario{name: "shop", build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return snap, who, nil }})
	}
	got := read(millerOut(), "joseph")
	if want := "At the Mill you have baskets of corn (x20), sacks of cornmeal (x9)."; !strings.Contains(got, want) {
		t.Errorf("he does not read %q:\n%s", want, got)
	}
	if strings.Contains(got, "## Restocking") {
		t.Errorf("he is told to buy what lies on his shelf:\n%s", got)
	}
	// A buyer is sent to the shop as when its keeper is in: what differs is only where he stands.
	in, out := cornSnapshot(400), millerOut()
	in.Actors["joseph"].Inventory = maps.Clone(out.Actors["joseph"].Shelved)
	in.Actors["joseph"].InsideStructureID, in.Actors["joseph"].Pos = "", out.Actors["joseph"].Pos
	for _, who := range []sim.ActorID{"josiah", "john", cornFarmerID} {
		if a, b := read(in, who), read(out, who); a != b {
			t.Errorf("%s reads something else when the goods are on the shelf:\n--- pack\n%s\n--- shelf\n%s", who, a, b)
		}
	}
}
