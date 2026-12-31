package perception

import (
	"fmt"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// BenchmarkBuildWithFullPacks builds the page of every tenth golden scenario, with 20 more kinds
// of goods in each pack than the scenario has. LLM-1682 compares it again.
func BenchmarkBuildWithFullPacks(b *testing.B) {
	type page struct {
		snap     *sim.Snapshot
		id       sim.ActorID
		warrants []sim.WarrantMeta
		opts     []BuildOption
	}
	var pages []page
	for i := 0; i < len(perceptionScenarios); i += 10 {
		sc := perceptionScenarios[i]
		p := page{opts: sc.opts}
		p.snap, p.id, p.warrants = sc.build()
		for _, a := range p.snap.Actors {
			for k := range 20 {
				a.Goods.Add(sim.ItemKind(fmt.Sprintf("good_%02d", k)), 5+k)
			}
		}
		pages = append(pages, p)
	}
	for b.Loop() {
		for _, p := range pages {
			Build(p.snap, p.id, p.warrants, p.opts...)
		}
	}
}
