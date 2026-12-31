package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// trader_sold_out_test.go — the keeper's "## A trader's come to deal" cue ends
// with the deal (LLM-1485). Live, Hannah Boggs bought both of a peddler's sacks
// of salt and 59 more of her prompts told her to buy salt from him.

const traderCueHeader = "## A trader's come to deal"

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "keeper_after_buying_out_peddler",
			summary: "LLM-1485: John Ellis still in company with the meat peddler after buying all four cuts. The meat is in " +
				"John's stock and the peddler's pack is empty, so there is no '## A trader's come to deal' and nothing else " +
				"sends John to him for meat.",
			build: keeperAfterBuyingOutPeddlerScenario,
		},
		perceptionScenario{
			name: "distributor_views_sold_out_factor",
			summary: "LLM-1485: the distributor with a factor whose whole bale is sold and who holds only the wheat the " +
				"distributor paid him with. '## A trader's come to deal' says the city goods are sold and that he still buys " +
				"surplus; it lists no pack and gives no pay_with_item.",
			build: distributorViewsSoldOutFactorScenario,
		},
	)
}

func keeperAfterBuyingOutPeddlerScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := peddlerSnapshot()
	peddler, john := snap.Actors[peddlerID], snap.Actors[peddlerKeeperID]
	john.Goods.Add("meat", peddler.Goods.Count("meat"))
	peddler.Goods.Set("meat", 0)
	peddler.VisitorState.Trade.Delivered = 4
	peddler.VisitorState.Trade.Settled = true
	return snap, peddlerKeeperID, nil
}

func distributorViewsSoldOutFactorScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, josiahID, warrants := distributorViewsFactorScenario()
	factor := snap.Actors["vstr-0000fac0"]
	factor.Goods = sim.GoodsOf(map[sim.ItemKind]int{"wheat": 5})
	factor.VisitorState.ReceivedFrom = map[sim.ActorID]map[sim.ItemKind]int{josiahID: {"wheat": 5}}
	return snap, josiahID, warrants
}

// errandVisitOf is the cue as Build gives it to the scenario's subject.
func errandVisitOf(build func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta), mut func(*sim.Snapshot)) *ErrandVisitView {
	snap, subject, warrants := build()
	if mut != nil {
		mut(snap)
	}
	p := Build(snap, subject, warrants)
	return p.ErrandVisit
}

func TestPeddlerCueEndsWithTheDeal(t *testing.T) {
	pack := func(qty int, settled bool) func(*sim.Snapshot) {
		return func(snap *sim.Snapshot) {
			snap.Actors[peddlerID].Goods.Set("meat", qty)
			snap.Actors[peddlerID].VisitorState.Trade.Settled = settled
		}
	}
	for _, tc := range []struct {
		name string
		mut  func(*sim.Snapshot)
		want bool
	}{
		{"open deal, goods in the pack", nil, true},
		{"part sold, deal still open", pack(2, false), true},
		{"settled with goods left", pack(1, true), false},
		{"sold out, not yet marked settled", pack(0, false), false},
		{"sold out and settled", pack(0, true), false},
		{"sold out of the good, holding goods taken in payment", func(snap *sim.Snapshot) {
			pack(0, false)(snap)
			snap.Actors[peddlerID].Goods.Set("ale", 6)
		}, false},
		{"goods meant for another keeper", func(snap *sim.Snapshot) {
			snap.Actors[peddlerID].VisitorState.Trade.Keeper = "hannah"
		}, false},
	} {
		if got := errandVisitOf(keeperViewsPeddlerScenario, tc.mut) != nil; got != tc.want {
			t.Errorf("%s: cue shown = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A carter's sell leg is the peddler's shape: between the sale and the tick that
// moves him to his next leg, the pack is empty and there is nothing to buy.
func TestCarterCueEndsWithAnEmptyPack(t *testing.T) {
	if errandVisitOf(keeperViewsCarterScenario, nil) == nil {
		t.Fatal("fixture: want the cue while he carries the wheat")
	}
	if v := errandVisitOf(keeperViewsCarterScenario, func(snap *sim.Snapshot) {
		snap.Actors[carterID].Goods.Set("wheat", 0)
	}); v != nil {
		t.Errorf("cue shown for a carter with no wheat left: %+v", v)
	}
	if v := errandVisitOf(holderViewsCarterScenario, nil); v == nil || !v.CarterBuying {
		t.Errorf("a carter on a buy leg comes with an empty pack and must keep his cue, got %+v", v)
	}
}

// A sold-out peddler does not hide another trader in the same company.
func TestSoldOutPeddlerDoesNotHideTheNextTrader(t *testing.T) {
	v := errandVisitOf(keeperAfterBuyingOutPeddlerScenario, func(snap *sim.Snapshot) {
		const id = sim.ActorID("vstr-0000zzzz") // sorts after the sold-out one
		second := peddlerActor()
		second.DisplayName = "Eli Dunning the meat-peddler"
		snap.Actors[id] = second
		snap.Huddles[peddlerScenarioHuddle].Members[id] = struct{}{}
	})
	if v == nil || v.TraderName != "Eli Dunning the meat-peddler" {
		t.Errorf("want the cue for the peddler who still has meat, got %+v", v)
	}
}

// Nor does a sold-out factor, whose own cue still stands when he is alone.
func TestSoldOutFactorYieldsToATraderWithGoods(t *testing.T) {
	v := errandVisitOf(distributorViewsSoldOutFactorScenario, func(snap *sim.Snapshot) {
		const id = sim.ActorID("vstr-0000zzzz") // sorts after the sold-out one
		second := factorActor(sim.TilePos{X: -60, Y: -95}, "general_store", "h1")
		second.DisplayName = "Tobias Reed the factor"
		snap.Actors[id] = second
		snap.Huddles["h1"].Members[id] = struct{}{}
	})
	if v == nil || v.SoldOut || v.TraderName != "Tobias Reed the factor" {
		t.Errorf("want the cue for the factor who still has goods, got %+v", v)
	}
}

func TestFactorCueWhenSoldOut(t *testing.T) {
	const factorID = sim.ActorID("vstr-0000fac0")
	hold := func(inv map[sim.ItemKind]int, from map[sim.ActorID]map[sim.ItemKind]int) func(*sim.Snapshot) {
		return func(snap *sim.Snapshot) {
			snap.Actors[factorID].Goods = sim.GoodsOf(inv)
			snap.Actors[factorID].VisitorState.ReceivedFrom = from
			snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
				"nights_stay": {Name: "nights_stay", DisplayLabel: "Night's stay", Capabilities: []string{"service"}},
			}
		}
	}
	type items = map[sim.ItemKind]int
	type rows = map[sim.ActorID]map[sim.ItemKind]int
	for _, tc := range []struct {
		name    string
		mut     func(*sim.Snapshot)
		shown   bool
		soldOut bool
	}{
		{"goods he brought", nil, true, false},
		{"settled with goods left", func(snap *sim.Snapshot) {
			snap.Actors[factorID].VisitorState.Trade.Settled = true
		}, true, false},
		{"empty pack", hold(items{}, nil), true, true},
		{"only what the keeper paid him with", hold(items{"wheat": 5}, rows{"josiah": {"wheat": 5}}), true, true},
		{"only what two villagers sold him", hold(items{"wheat": 5}, rows{"josiah": {"wheat": 3}, "john": {"wheat": 2}}), true, true},
		{"a booked room is not for sale", hold(items{"nights_stay": 1}, nil), true, true},
		{"one coat of his own beside the keeper's", hold(items{"coat": 3}, rows{"josiah": {"coat": 2}}), true, false},
		{"empty pack and his own coin spent", func(snap *sim.Snapshot) {
			hold(items{}, nil)(snap)
			snap.Actors[factorID].VisitorState.SpendBudget = 0 // sale takings are not his to spend
		}, false, false},
	} {
		v := errandVisitOf(distributorViewsFactorScenario, tc.mut)
		if (v != nil) != tc.shown {
			t.Errorf("%s: cue shown = %v, want %v", tc.name, v != nil, tc.shown)
			continue
		}
		if v != nil && v.SoldOut != tc.soldOut {
			t.Errorf("%s: SoldOut = %v, want %v", tc.name, v.SoldOut, tc.soldOut)
		}
	}

	out := renderScenario(perceptionScenario{build: distributorViewsSoldOutFactorScenario})
	if !strings.Contains(out, "he'll still buy the surplus stacking up in your store") {
		t.Errorf("a sold-out factor still buys, and the cue must say so:\n%s", out)
	}
	for _, bad := range []string{"He's brought city goods to sell", "In his pack:", "Buy what the village needs from his pack"} {
		if strings.Contains(out, bad) {
			t.Errorf("a sold-out factor's cue still sells (%q):\n%s", bad, out)
		}
	}
}

func TestKeeperAfterBuyingOutPeddlerIsNotSentBack(t *testing.T) {
	out := renderScenario(perceptionScenario{build: keeperAfterBuyingOutPeddlerScenario})
	if strings.Contains(out, traderCueHeader) || strings.Contains(out, `seller "Asa Larkin the meat-peddler"`) {
		t.Errorf("the keeper is still sent to buy from a peddler with nothing left:\n%s", out)
	}
}

// The cue goes at the settle with stones maybe still in the pack. The wright's
// rounds then name the leftover themselves, with the buy, but only when no
// resident sells the stone; a resident supplier keeps his walk-to line.
func TestWrightRoundsWithASettledTrader(t *testing.T) {
	const nobody = "Nobody in the village has whetstones to sell"
	rounds := func(stones int, mut func(*sim.Snapshot)) string {
		return renderScenario(perceptionScenario{build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			snap, subject, warrants := wrightViewsPeddlerScenario()
			snap.Actors[wrightPeddlerID].Goods.Set(sim.WhetstoneKind, stones)
			snap.Actors[wrightPeddlerID].VisitorState.Trade.Settled = true
			if mut != nil {
				mut(snap)
			}
			return snap, subject, warrants
		}})
	}
	const buyHere = `call pay_with_item with seller "Eli Dunning the whetstone-peddler", item "whetstone", a qty up to 1`

	out := rounds(1, nil)
	if !strings.Contains(out, buyHere) || strings.Contains(out, nobody) || strings.Contains(out, traderCueHeader) {
		t.Errorf("a leftover stone and no other seller: want the buy on the rounds line:\n%s", out)
	}
	if out = rounds(0, nil); !strings.Contains(out, nobody) || strings.Contains(out, "Eli Dunning the whetstone-peddler\"") {
		t.Errorf("sold out: want no buy from him:\n%s", out)
	}
	if out = rounds(1, func(snap *sim.Snapshot) { addStoneSmith(snap, 2) }); !strings.Contains(out, "Use move_to to reach a supplier") || strings.Contains(out, buyHere) {
		t.Errorf("a smith who sells stone: want the walk to him kept:\n%s", out)
	}
	if out = rounds(1, func(snap *sim.Snapshot) { snap.Actors[wrightPeddlerID].VisitorState.Trade.Good = "iron" }); strings.Contains(out, buyHere) {
		t.Errorf("a stone that is not his errand's good is not named:\n%s", out)
	}
}
