package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cider_trader_golden_test.go — golden scenarios for the cider mill's out-of-town trader
// (LLM-1561, sim/cider_trader.go): he buys one keg from Reuben Winslade for coin, and in
// the months without apples he then offers the ones he brought. Two errands after each
// other, so that each page asks one thing of him.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "cider_trader_at_the_mill",
			summary: "Cider trader: he stands in the mill with Reuben, 70 coins and 20 apples. '## Your rounds' asks one thing: " +
				"buy one keg, which goes for about 40 coins; the apples are for Reuben as well, once that is bought.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderTraderSnapshot(false, 20), ciderTraderID, nil
			},
		},
		perceptionScenario{
			name:    "cider_trader_offers_his_apples",
			summary: "Cider trader: the keg is in his pack. '## Your rounds' is now the peddler's: offer the 20 apples to Reuben with sell.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderTraderSnapshot(true, 20), ciderTraderID, nil
			},
		},
		perceptionScenario{
			name: "cider_keeper_views_the_trader",
			summary: "Cider trader: Reuben's own page while the trader wants his keg. '## A trader's come to deal' says what he came " +
				"for, and his wares name about 40 coins for a keg.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderTraderSnapshot(false, 20), ciderKeeperID, nil
			},
		},
	)
}

const ciderTraderID = sim.ActorID("vstr-0000c1de")

// ciderTraderSnapshot is an afternoon in January at the mill: nobody in the village has
// apples but the trader. hasKeg is after the first of his two errands; apples is his load,
// 0 in the months when the orchard bears.
func ciderTraderSnapshot(hasKeg bool, apples int) *sim.Snapshot {
	snap := ciderSnapshot(map[sim.ItemKind]int{"cider": 14, "cider_keg": 28, "apples": 4}, false)
	now := 930
	snap.LocalMinuteOfDay = &now
	snap.PublishedAt = time.Date(2027, 1, 14, 20, 30, 0, 0, time.UTC)
	snap.Actors["prudence"].Goods.Set("apples", 0)
	then := &sim.TradeErrand{Direction: sim.TradeDirectionSell, Good: "apples", Counterparty: ciderMillID, Keeper: ciderKeeperID, Peddler: true, ShipmentQty: apples}
	if apples == 0 {
		then = nil
	}
	trader := &sim.ActorSnapshot{
		Kind: sim.KindNPCShared, DisplayName: "Asa Larkin the cider-buyer", State: sim.StateIdle,
		Pos: farCorner, InsideStructureID: ciderMillID, CurrentHuddleID: "h1", Coins: 70,
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"apples": apples}), Needs: map[sim.NeedKey]int{},
		VisitorState: &sim.VisitorState{
			SpendBudget: 70, Archetype: "cider-buyer", Origin: "Ipswich", Disposition: "plainspoken", Phase: sim.VisitorPhaseMakingRounds,
			Trade: &sim.TradeErrand{Direction: sim.TradeDirectionBuy, Good: sim.CiderKeg, Counterparty: ciderMillID, Keeper: ciderKeeperID, Then: then},
		},
	}
	if apples == 0 {
		trader.Goods.Set("apples", 0)
	}
	if hasKeg {
		trader.Goods.Set(sim.CiderKeg, 1)
		trader.Coins, trader.VisitorState.SpendBudget = 30, 30
		trader.VisitorState.Trade = then
		snap.Actors[ciderKeeperID].Goods.Spend(sim.CiderKeg, 1)
		snap.Actors[ciderKeeperID].Coins += 40
	}
	snap.Actors[ciderTraderID] = trader
	snap.Actors[ciderKeeperID].CurrentHuddleID = "h1"
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{ciderKeeperID: {}, ciderTraderID: {}}}}
	return snap
}

// TestCiderTraderCues pins what the pages must and must not say.
func TestCiderTraderCues(t *testing.T) {
	page := func(snap *sim.Snapshot, who sim.ActorID) string {
		return renderScenario(perceptionScenario{build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return snap, who, nil }})
	}
	check := func(what, got string, want, not []string) {
		t.Helper()
		for _, s := range want {
			if !strings.Contains(got, s) {
				t.Errorf("%s: no %q in\n%s", what, s, got)
			}
		}
		for _, s := range not {
			if strings.Contains(got, s) {
				t.Errorf("%s: %q in\n%s", what, s, got)
			}
		}
	}
	buy := `pay_with_item with seller "Reuben Winslade", item "cider_keg", qty 1`
	sell := `sell with item "apples"`
	check("he wants a keg", promptSection(page(ciderTraderSnapshot(false, 20), ciderTraderID), "## Your rounds"),
		[]string{buy, "about 40 coins", "The apples in your pack are for them as well, once that is bought."}, []string{sell})
	check("he has his keg", promptSection(page(ciderTraderSnapshot(true, 20), ciderTraderID), "## Your rounds"),
		[]string{sell, `target_buyer "Reuben Winslade"`}, []string{"cider_keg"})
	check("in the months with apples", promptSection(page(ciderTraderSnapshot(false, 0), ciderTraderID), "## Your rounds"),
		[]string{buy}, []string{"apples"})
	check("Reuben, asked for a keg", page(ciderTraderSnapshot(false, 20), ciderKeeperID),
		[]string{"## A trader's come to deal", "has come to buy your keg of cider", "- Keg of cider: the village price is about 40 coins each"}, nil)
	check("Reuben, offered apples", promptSection(page(ciderTraderSnapshot(true, 20), ciderKeeperID), "## A trader's come to deal"),
		[]string{"has come to you with apples — the makings of your keg of cider", "20 apples", `item "apples"`}, nil)

	away := ciderTraderSnapshot(false, 20)
	away.Actors[ciderTraderID].InsideStructureID, away.Actors[ciderTraderID].CurrentHuddleID = "", ""
	away.Huddles, away.Actors[ciderKeeperID].CurrentHuddleID = nil, ""
	check("on his way", promptSection(page(away, ciderTraderID), "## Your rounds"),
		[]string{"You came to buy one keg of cider at Cider Mill", "The apples in your pack are for the same keeper as well, once that is bought."}, []string{"pay_with_item"})
}
