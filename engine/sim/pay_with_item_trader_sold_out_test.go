package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// pay_with_item_trader_sold_out_test.go — LLM-1485: an offer to buy from a
// visiting trader who has sold out is refused because he has none, not with the
// LLM-293 "you sell X" steer. Live, Hannah Boggs read that steer as "I had the
// trade backward" and sent the same purchase again.

// soldOutTraderWorld seats a salt peddler with an empty pack (his errand is with
// Hannah at the inn), Hannah, John of the tavern and Josiah of the general store.
// All three deal in salt; Hannah also makes porridge.
func soldOutTraderWorld(t *testing.T) (*sim.World, func(), time.Time) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "asa", displayName: "Asa Larkin the salt-peddler", kind: sim.KindNPCShared, huddleID: "h1", coins: 40, inventory: map[sim.ItemKind]int{}},
		{id: "hannah", displayName: "Hannah Boggs", kind: sim.KindNPCStateful, huddleID: "h1", coins: 30, inventory: map[sim.ItemKind]int{"salt": 2, "porridge": 5}},
		{id: "john", displayName: "John Ellis", kind: sim.KindNPCStateful, huddleID: "h1", coins: 30, inventory: map[sim.ItemKind]int{}},
		{id: "josiah", displayName: "Josiah Thorne", kind: sim.KindNPCStateful, huddleID: "h1", coins: 30, inventory: map[sim.ItemKind]int{}},
	})
	mustSend(t, w, func(world *sim.World) {
		if world.VillageObjects == nil {
			world.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{}
		}
		for _, k := range []sim.ItemKind{"salt", "porridge", "coat", "iron"} {
			world.ItemKinds[k] = &sim.ItemKindDef{Name: k, DisplayLabel: string(k), Capabilities: []string{"portable"}}
		}
		world.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", OwnerActorID: "hannah"}
		world.VillageObjects["tavern"] = &sim.VillageObject{ID: "tavern", OwnerActorID: "john"}
		world.VillageObjects["general_store"] = &sim.VillageObject{ID: "general_store", OwnerActorID: "josiah", Tags: []string{sim.TagDistributor}}
		world.Actors["hannah"].WorkStructureID = "inn"
		world.Actors["john"].WorkStructureID = "tavern"
		world.Actors["josiah"].WorkStructureID = "general_store"
		saltLine := sim.RestockEntry{Item: "salt", Source: sim.RestockSourceBuy, Max: 4}
		world.Actors["hannah"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
			saltLine, {Item: "porridge", Source: sim.RestockSourceProduce, Max: 10},
		}}
		world.Actors["john"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{saltLine}}
		world.Actors["josiah"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
			saltLine, {Item: "coat", Source: sim.RestockSourceBuy, Max: 4}, {Item: "wheat", Source: sim.RestockSourceBuy, Max: 40},
		}}
		world.Actors["asa"].VisitorState = &sim.VisitorState{
			Phase: sim.VisitorPhaseMakingRounds, SpendBudget: 40,
			Trade: &sim.TradeErrand{Direction: sim.TradeDirectionSell, Good: "salt", Counterparty: "inn", Keeper: "hannah",
				Peddler: true, ShipmentQty: 2, Delivered: 2, Settled: true},
		}
	})
	return w, stop, time.Now().UTC()
}

func TestPayWithItem_TraderSoldOut(t *testing.T) {
	const noSalt = "Asa Larkin the salt-peddler has no salt left to sell."
	sellsSteer := func(kind string) string {
		return "you sell " + kind + " — to sell it to Asa Larkin the salt-peddler, offer it with sell or wait for their bid and use accept_pay; pay_with_item is for buying, not selling."
	}
	setTrade := func(tr sim.TradeErrand) func(*sim.World) {
		return func(world *sim.World) { world.Actors["asa"].VisitorState.Trade = &tr }
	}
	factor := setTrade(sim.TradeErrand{Direction: sim.TradeDirectionSell, Good: "iron", Counterparty: "general_store"})
	carter := setTrade(sim.TradeErrand{Direction: sim.TradeDirectionSell, Carter: true, Good: "iron", Counterparty: "tavern", Keeper: "john",
		Legs: []sim.CarterLeg{
			{Buy: true, Good: "salt", Qty: 2, Counterparty: "tavern", Keeper: "john", Unit: 1, Done: true},
			{Good: "salt", Qty: 2, Counterparty: "inn", Keeper: "hannah", Unit: 1, Done: true},
			{Good: "iron", Qty: 2, Counterparty: "tavern", Keeper: "john", Unit: 1},
		}})
	for _, tc := range []struct {
		name  string
		mut   func(*sim.World)
		buyer sim.ActorID
		item  string
		want  string // the whole refusal; "" = the offer stands
	}{
		{"his keeper asks for more", nil, "hannah", "salt", noSalt},
		{"his keeper has no policy line for the good", func(world *sim.World) {
			world.Actors["hannah"].RestockPolicy = nil
		}, "hannah", "salt", noSalt},
		{"a sack still in the pack", func(world *sim.World) {
			world.Actors["asa"].Goods.Set("salt", 1)
		}, "hannah", "salt", ""},
		{"another keeper is sent to the one who has it", nil, "john", "salt",
			"that trader deals only with Hannah Boggs — the goods he carries go to Hannah Boggs, who supplies the village; buy them from Hannah Boggs instead."},
		// LLM-293 stands: the trader is her customer for her own ware.
		{"she names the peddler as seller of her porridge", nil, "hannah", "porridge", sellsSteer("porridge")},
		{"a visitor who came to buy salt", setTrade(sim.TradeErrand{Direction: sim.TradeDirectionBuy, Good: "salt", Counterparty: "inn"}),
			"hannah", "salt", sellsSteer("salt")},
		{"a visitor with no errand", func(world *sim.World) {
			world.Actors["asa"].VisitorState.Trade = nil
		}, "hannah", "salt", sellsSteer("salt")},
		{"a factor out of his headline good", factor, "josiah", "iron", "Asa Larkin the salt-peddler has no iron left to sell."},
		{"a factor without another good of his trade", factor, "josiah", "salt", "Asa Larkin the salt-peddler has no salt to sell."},
		{"a factor who buys the keeper's surplus", factor, "josiah", "wheat", sellsSteer("wheat")},
		{"a carter past his sell leg to her", carter, "hannah", "salt", noSalt},
		{"a carter whose sell leg to her is still ahead", func(world *sim.World) {
			carter(world)
			world.Actors["asa"].VisitorState.Trade.Legs[1].Done = false
		}, "hannah", "salt", "Asa Larkin the salt-peddler has no salt to sell."},
		{"a carter who bought that good from this keeper", carter, "john", "salt", sellsSteer("salt")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, at := soldOutTraderWorld(t)
			defer stop()
			if tc.mut != nil {
				mustSend(t, w, tc.mut)
			}
			_, err := w.Send(sim.PayWithItem(tc.buyer, "Asa Larkin the salt-peddler", tc.item, 1, 5, false, nil, nil, 0, 0, "", at))
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Errorf("refusal = %q\nwant      %q", got, tc.want)
			}
		})
	}
}

// The live sequence on one world: she buys his last sack, and before the visitor
// tick marks the errand settled her next prompt must not send her back to him,
// and a second purchase must be refused for the true reason.
func TestTraderSoldOut_FromTheSaleToTheNextPrompt(t *testing.T) {
	w, stop, at := soldOutTraderWorld(t)
	defer stop()
	mustSend(t, w, func(world *sim.World) {
		asa := world.Actors["asa"]
		asa.Goods.Set("salt", 2)
		asa.VisitorState.Trade.Delivered = 0
		asa.VisitorState.Trade.Settled = false
	})
	const heading = "## A trader's come to deal"
	const buyFromHim = `seller "Asa Larkin the salt-peddler"`
	prompt := func() string {
		out := perception.Render(perception.Build(w.Published(), "hannah", nil), perception.DefaultRenderConfig())
		return out.Text + "\n" + out.EphemeralText
	}
	if before := prompt(); !strings.Contains(before, heading) || !strings.Contains(before, buyFromHim) {
		t.Fatalf("fixture: want the trader's cue before the sale:\n%s", before)
	}
	res, err := w.Send(sim.PayWithItem("hannah", "Asa Larkin the salt-peddler", "salt", 2, 10, false, nil, nil, 0, 0, "", at))
	if err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	if _, err := w.Send(sim.AcceptPay("asa", res.(sim.PayWithItemResult).LedgerID, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	mustSend(t, w, func(world *sim.World) {
		asa := world.Actors["asa"]
		if asa.Goods.Count("salt") != 0 || asa.VisitorState.Trade.Settled {
			t.Errorf("fixture: want his pack empty and the errand not yet settled, got salt=%d settled=%v",
				asa.Goods.Count("salt"), asa.VisitorState.Trade.Settled)
		}
	})
	if next := prompt(); strings.Contains(next, heading) || strings.Contains(next, buyFromHim) {
		t.Errorf("her next prompt still sends her to him:\n%s", next)
	}
	_, err = w.Send(sim.PayWithItem("hannah", "Asa Larkin the salt-peddler", "salt", 1, 5, false, nil, nil, 0, 0, "", at))
	if err == nil || err.Error() != "Asa Larkin the salt-peddler has no salt left to sell." {
		t.Errorf("second purchase: err = %v", err)
	}
}
