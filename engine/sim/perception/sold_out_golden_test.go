package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// sold_out_golden_test.go — LLM-1690: a trader who has none left of what he brought reads
// that he has none left. Live 2026-12-30: with an empty pack Amos Tilden read "The village
// has most of the salt you brought", and offered a man in the tavern four measures of it.

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "peddler_sold_out_evening",
		summary: "LLM-1690: the meat-peddler has sold all he brought and sits in the tavern as the light goes. His pack is " +
			"empty, so no line says what he carries. The golden pins that his rounds say that he has none left to sell.",
		build: peddlerSoldOutEveningScenario,
	})
}

func peddlerSoldOutEveningScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := peddlerSnapshot()
	evening := 1110 // 18:30, half an hour to dusk
	snap.LocalMinuteOfDay = &evening
	snap.DawnMinute, snap.DuskMinute, snap.DawnDuskMinuteOK = 420, 1140, true
	peddler := snap.Actors[peddlerID]
	peddler.Goods = sim.GoodsOf(nil)
	peddler.VisitorState.Trade.Settled = true
	return snap, peddlerID, nil
}

const (
	mostOfIt = "The village has most of the "
	noneLeft = "You have none left to sell of the meat you brought, and your business here is done; "
)

func TestSettledSellerReadsWhatIsLeft(t *testing.T) {
	const bed, social = "the tavern's the place now", "the rest of the day is yours"
	for _, tc := range []struct {
		name         string
		minute, left int
		want         string
	}{
		{"evening, none left", 1110, 0, noneLeft + bed},
		{"day, none left", 780, 0, noneLeft + social},
		{"evening, one left", 1110, 1, mostOfIt + "meat you brought, and your business here is done; " + bed},
		{"day, one left", 780, 1, mostOfIt + "meat you brought, and your business here is done; " + social},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, id, warrants := peddlerSoldOutEveningScenario()
			snap.LocalMinuteOfDay = &tc.minute
			snap.Actors[id].Goods = sim.GoodsOf(map[sim.ItemKind]int{"meat": tc.left})
			if out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig())); !strings.Contains(out, tc.want) {
				t.Errorf("want %q; got:\n%s", tc.want, out)
			}
		})
	}
}

// TestNoneLeftIsForSellersOnly: a buyer and a carter whose business is done keep their own
// lines, though they hold none of the good.
func TestNoneLeftIsForSellersOnly(t *testing.T) {
	for name, set := range map[string]func(*sim.TradeErrand){
		"buyer":  func(tr *sim.TradeErrand) { tr.Direction, tr.Peddler = sim.TradeDirectionBuy, false },
		"carter": func(tr *sim.TradeErrand) { tr.Carter, tr.Peddler = true, false },
	} {
		t.Run(name, func(t *testing.T) {
			snap, id, warrants := peddlerSoldOutEveningScenario()
			set(snap.Actors[id].VisitorState.Trade)
			out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
			if strings.Contains(out, "none left to sell") || !strings.Contains(out, "tavern's the place now") {
				t.Errorf("want his own line for a day that is done; got:\n%s", out)
			}
		})
	}
}

// TestGoldensMostOfItOnlyWithSomeLeft: in every scenario, who reads that the village has
// most of what he brought still holds some of it.
func TestGoldensMostOfItOnlyWithSomeLeft(t *testing.T) {
	for _, sc := range perceptionScenarios {
		t.Run(sc.name, func(t *testing.T) {
			if !strings.Contains(renderScenario(sc), mostOfIt) {
				return
			}
			snap, id, _ := sc.build()
			if a := snap.Actors[id]; a.VisitorState == nil || a.VisitorState.Trade == nil || a.Goods.Count(a.VisitorState.Trade.Good) == 0 {
				t.Errorf("scenario %q: he reads %q and holds none of it", sc.name, mostOfIt)
			}
		})
	}
}
