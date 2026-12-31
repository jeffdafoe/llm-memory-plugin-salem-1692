package perception

import (
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "cold_outdoors_in_storm_worn_coat_received",
		summary: "LLM-1192: Lewis was handed a coat that someone else wore thin, and has not worn it himself yet. It is " +
			"as thin on him as on its last owner, so the page reads like cold_outdoors_in_storm_threadbare_coat.",
		build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			snap, lewis, warrants := coldOutdoorsInStormThreadbareCoat()
			a := snap.Actors[lewis]
			worn := a.Goods.Row("coat").GarmentLeft
			a.Goods = sim.GoodsOf(a.Goods.Counts()).WithSpares(map[sim.ItemKind][]int{"coat": {worn}})
			return snap, lewis, warrants
		},
	})
}
