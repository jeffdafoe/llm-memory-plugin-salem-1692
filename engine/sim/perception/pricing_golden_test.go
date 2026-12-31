package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pricing_golden_test.go — LLM-1379 part 2: the village market price in the
// prompt (market_price.go). Three scenes with pricing_engine_assist = live:
//
//   - a glutted good: cloaks unsold in the village, at a village price under
//     what the tailor's wool costs her. Her "running low" nudge is gone from
//     "## Your trade", the wool line is gone from "## Keeping up production",
//     and "(a loss)" stands beside the village price.
//   - a scarce good, both sides of the counter: flour snapped up as fast as it
//     comes, the village price above the catalog's. The storekeeper's wares line
//     names it; the innkeeper's overpay guard reads it.
//
// And the invariant: with off or shadow, whatever prices the engine holds, no
// prompt in the matrix changes.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "tailor_cloaks_glutted_live_pricing",
			summary: "LLM-1379: live pricing, a tailor at her shop with a customer. Cloaks have sat unsold in the " +
				"village and the village price (6) is under what her wool costs her per cloak (8). '## Your trade' " +
				"states the stock without 'running low' and names the loss; '## Keeping up production' has no wool " +
				"line; the wares line shows the village price, the movement words and '(a loss)'.",
			build: tailorCloaksGluttedLive,
		},
		perceptionScenario{
			name: "storekeeper_sells_scarce_flour_live_pricing",
			summary: "LLM-1379: the LLM-1360 flour scene with live pricing and flour snapped up across the village " +
				"(village price 6.4). Josiah's wares line names the village price in place of the 4-4 catalog " +
				"figure, with the movement words, and keeps his own 'of late you have sold for about 5'.",
			build: storekeeperSellsScarceFlourLive,
		},
		perceptionScenario{
			name: "innkeeper_buys_scarce_flour_live_pricing",
			summary: "LLM-1379: the same scene from Hannah's side. Her overpay guard reads the village price " +
				"(about 6) instead of the suppliers' middle sale (5).",
			build: innkeeperBuysScarceFlourLive,
		},
	)
}

// tailorGlutSnapshot is a tailor making cloaks from wool at her shop, a customer
// with her, Josiah's store stocked with wool. assist is the pricing switch; the
// market prices are always on the snapshot, so the same fixture shows what live
// changes and what off leaves alone.
func tailorGlutSnapshot(assist sim.PricingAssist) *sim.Snapshot {
	const (
		tailorID   = sim.ActorID("abigail")
		customerID = sim.ActorID("lewis")
		josiahID   = sim.ActorID("josiah")
		shop       = sim.StructureID("tailor_shop")
		huddle     = sim.HuddleID("h1")
	)
	start, end := 360, 1080 // 06:00-18:00
	now := 600              // 10:00, on shift
	published := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	tailor := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Abigail Hale",
		Role:              "tailor",
		State:             sim.StateIdle,
		WorkStructureID:   shop,
		InsideStructureID: shop,
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		CurrentHuddleID:   huddle,
		Coins:             40,
		Needs:             map[sim.NeedKey]int{},
		// One cloak on a shelf of 6 reads "running low"; 2 wool is one batch,
		// under the two-batch floor, so the wool runway line would fire.
		Goods: sim.GoodsOf(map[sim.ItemKind]int{"cloak": 1, "wool": 2}),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "cloak", Source: sim.RestockSourceProduce, Max: 6},
			{Item: "wool", Source: sim.RestockSourceBuy, Max: 8},
		}},
	}
	customer := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Lewis Walker",
		Role:              "wright",
		State:             sim.StateIdle,
		InsideStructureID: shop,
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		CurrentHuddleID:   huddle,
		Coins:             30,
		Needs:             map[sim.NeedKey]int{},
	}
	josiah := distributorKeeper(sim.TilePos{X: -59, Y: -96}, "")
	josiah.Goods = sim.GoodsOf(map[sim.ItemKind]int{"wool": 12})
	vobjs, structs := distributorObjects()
	vobjs[sim.VillageObjectID(shop)] = &sim.VillageObject{ID: sim.VillageObjectID(shop), Pos: sim.WorldPos{X: 640, Y: 640}}
	structs[shop] = plainStructure(shop, "Hale Tailoring")
	// Her last wool: 8 coins for 2, so a cloak's makings run her 8. The village
	// price of wool has since fallen to 2; she bought dear.
	wool := sim.NewRingBuffer[sim.PriceObservation](8)
	wool.Push(sim.PriceObservation{BuyerID: tailorID, Amount: 8, Qty: 2, Consumers: 1, At: published.Add(-50 * time.Hour)})
	return &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{tailorID: tailor, customerID: customer, josiahID: josiah},
		Structures:       structs,
		VillageObjects:   vobjs,
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{tailorID: {}, customerID: {}}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"cloak": {Name: "cloak", Capabilities: []string{"portable"}, DisplayLabel: "Cloak",
				DisplayLabelSingular: "cloak", DisplayLabelPlural: "cloaks", Category: sim.ItemCategory("clothing")},
			"wool": {Name: "wool", Capabilities: []string{"portable"}, DisplayLabel: "Wool",
				DisplayLabelSingular: "fleece of wool", DisplayLabelPlural: "fleeces of wool", Category: sim.ItemCategoryMaterial},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"cloak": {OutputItem: "cloak", OutputQty: 1, RateQty: 1, RatePerHours: 2, WholesalePrice: 7, RetailPrice: 12,
				Inputs: []sim.RecipeInput{{Item: "wool", Qty: 2}}},
			"wool": {OutputItem: "wool", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3},
		},
		PriceBook: map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
			{SellerID: josiahID, Item: "wool"}: wool,
		},
		RestockReorderPct: 25,
		PricingAssist:     assist,
		Environment: sim.WorldEnvironment{MarketPrices: map[sim.ItemKind]sim.MarketPrice{
			// 9.5 reference, drifted down at the not-selling rule.
			"cloak": {Price: 6.2, Rule: "stale", Movement: sim.MarketMovementUnsold, UpdatedAt: published},
			"wool":  {Price: 2.1, Rule: "deadband", Movement: sim.MarketMovementSteady, UpdatedAt: published},
		}},
	}
}

func tailorCloaksGluttedLive() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return tailorGlutSnapshot(sim.PricingAssistLive), "abigail", nil
}

// scarceFlour is the LLM-1360 flour scene with flour snapped up across the
// village: the market rule has lifted the price from the 4-coin reference.
func scarceFlour() *sim.Snapshot {
	snap := flourAfterOddSale()
	snap.PricingAssist = sim.PricingAssistLive
	snap.Environment.MarketPrices = map[sim.ItemKind]sim.MarketPrice{
		"flour": {Price: 6.4, Rule: "market_up", Limit: "ceiling", Movement: sim.MarketMovementSnappedUp, UpdatedAt: snap.PublishedAt},
	}
	return snap
}

func storekeeperSellsScarceFlourLive() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return scarceFlour(), "josiah", nil
}

func innkeeperBuysScarceFlourLive() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return scarceFlour(), "hannah", nil
}

func renderTailor(assist sim.PricingAssist) string {
	return combinedPrompt(Render(Build(tailorGlutSnapshot(assist), "abigail", nil), DefaultRenderConfig()))
}

// TestGlutQuietsMakeMore states the glut scene's point against the same fixture
// with pricing off: off nags "running low" and shows the wool runway line; live
// drops both and shows the loss beside the village price.
func TestGlutQuietsMakeMore(t *testing.T) {
	off := renderTailor(sim.PricingAssistOff)
	for _, want := range []string{
		"Your stock of cloaks is running low",
		"You use Wool to make Cloak",
		"- Cloak: 7 to 12 coins each; the makings run you about 8 coins each.",
	} {
		if !strings.Contains(off, want) {
			t.Errorf("pricing off: want %q in the page (the fixture no longer shows what live takes away):\n%s", want, off)
		}
	}
	live := renderTailor(sim.PricingAssistLive)
	for _, gone := range []string{"Your stock of cloaks is running low", "You use Wool to make Cloak", "7 to 12 coins"} {
		if strings.Contains(live, gone) {
			t.Errorf("live glut: %q still in the page:\n%s", gone, live)
		}
	}
	for _, want := range []string{
		"You have some cloaks on hand, but what is for sale has sat unsold this past while. The village price is about 6 coins each, and the makings run you about 8 coins each (a loss).",
		// LLM-1386: the makings clause keeps the cloak on its own line, with the short unsold words.
		"- Cloak: the village price is about 6 coins each, and stock on offer has sat unsold this past while; the makings run you about 8 coins each (a loss at the village price).",
		// The produce tool's cue stays: the choice is still hers.
		"Start a batch with produce",
	} {
		if !strings.Contains(live, want) {
			t.Errorf("live glut: want %q in the page:\n%s", want, live)
		}
	}
}

// TestGlutNeedsBothUnsoldAndALoss: the glut rule takes both halves. Unsold at a
// price that covers the makings, or a loss on a good that sells, keeps the
// "running low" line.
func TestGlutNeedsBothUnsoldAndALoss(t *testing.T) {
	cases := []struct {
		name     string
		price    float64
		movement sim.MarketMovement
	}{
		{"unsold but pays", 9, sim.MarketMovementUnsold},
		{"a loss but selling", 6.2, sim.MarketMovementSlow},
	}
	for _, c := range cases {
		snap := tailorGlutSnapshot(sim.PricingAssistLive)
		snap.Environment.MarketPrices["cloak"] = sim.MarketPrice{Price: c.price, Movement: c.movement}
		page := combinedPrompt(Render(Build(snap, "abigail", nil), DefaultRenderConfig()))
		if !strings.Contains(page, "Your stock of cloaks is running low") || !strings.Contains(page, "You use Wool to make Cloak") {
			t.Errorf("%s: the make-more lines went quiet without a glut:\n%s", c.name, page)
		}
		if strings.Contains(page, "(a loss") {
			t.Errorf("%s: '(a loss)' shown without a glut or a loss on her own sales:\n%s", c.name, page)
		}
	}
}

// TestScarceFlourReadsVillagePrice states the scarce scenes' point.
func TestScarceFlourReadsVillagePrice(t *testing.T) {
	seller := renderScenario(perceptionScenario{build: storekeeperSellsScarceFlourLive})
	if want := "- flour: the village price is about 6 coins each, and folk snap up all there is; you have lately paid about 3 coins each for it; of late you have sold for about 5 coins each."; !strings.Contains(seller, want) {
		t.Errorf("seller's page: want %q:\n%s", want, seller)
	}
	buyer := renderScenario(perceptionScenario{build: innkeeperBuysScarceFlourLive})
	if want := "The village price is about 6 coins each — pay much above that and you're overpaying."; !strings.Contains(buyer, want) {
		t.Errorf("buyer's page: want %q:\n%s", want, buyer)
	}
	if strings.Contains(buyer, "Of late it has been going for about 5") {
		t.Errorf("buyer's page still reads the suppliers' middle sale:\n%s", buyer)
	}
}

// TestGoldensPricingOffLeavesPromptsUnchanged is the LLM-1379 cross-scenario
// invariant: with pricing_engine_assist off or shadow, a prompt is exactly what
// it was before market prices existed, whatever prices the engine holds. For
// every scenario, the page with no market prices at all is the reference; the
// page with a price (and every movement tier, and a glut-making low price) on
// every good, under off and under shadow, must match it byte for byte.
//
// Guarded against going vacuous: the same prices under live must change at
// least one page, or the invariant proves nothing about the gate.
func TestGoldensPricingOffLeavesPromptsUnchanged(t *testing.T) {
	tiers := []sim.MarketMovement{"", sim.MarketMovementUnsold, sim.MarketMovementSnappedUp, sim.MarketMovementSlow, sim.MarketMovementSteady}
	// render prices every good in the recipe book at 1 coin with one tier (a
	// price of 1 makes nearly every made good a glut when unsold), or leaves
	// the market prices out entirely when withPrices is false. One tier per
	// pass, not a mix, so what each pass covers does not depend on the order Go
	// happens to walk the map in.
	render := func(sc perceptionScenario, assist sim.PricingAssist, withPrices bool, tier sim.MarketMovement) string {
		snap, actorID, warrants := sc.build()
		snap.PricingAssist = assist
		snap.Environment.MarketPrices = nil
		if withPrices {
			prices := map[sim.ItemKind]sim.MarketPrice{}
			for item := range snap.Recipes {
				prices[item] = sim.MarketPrice{Price: 1, Movement: tier}
			}
			snap.Environment.MarketPrices = prices
		}
		return combinedPrompt(Render(Build(snap, actorID, warrants, sc.opts...), DefaultRenderConfig()))
	}
	changedLive := 0
	for _, sc := range perceptionScenarios {
		reference := render(sc, "", false, "")
		for _, tier := range tiers {
			for _, assist := range []sim.PricingAssist{sim.PricingAssistOff, sim.PricingAssistShadow} {
				if got := render(sc, assist, true, tier); got != reference {
					t.Errorf("%s: pricing %s (tier %q) changed the prompt.\n--- got ---\n%s\n--- want (no market prices) ---\n%s", sc.name, assist, tier, got, reference)
				}
			}
		}
		if render(sc, sim.PricingAssistLive, true, sim.MarketMovementUnsold) != reference {
			changedLive++
		}
	}
	if changedLive == 0 {
		t.Fatal("live pricing changed no prompt in the matrix — the off/shadow invariant is vacuous")
	}
}

// TestGlutLossOnWholesaleLineNamesTheVillagePrice: a wholesale producer's line
// shows the shop's price and his own bulk price, either of which can stand above
// the village price. The glut verdict rides the makings figure and says it is a
// loss at the village price; the bulk clause, profitable here, carries none.
func TestGlutLossOnWholesaleLineNamesTheVillagePrice(t *testing.T) {
	snap, josephID, _ := millerFlourWholesaleEarnsNothing()
	published := snap.PublishedAt
	// His bulk sales now pay: 24 sacks for 72 coins. Shops sell at 4.
	mill := sim.NewRingBuffer[sim.PriceObservation](8)
	mill.Push(sim.PriceObservation{BuyerID: "josiah", Amount: 72, Qty: 24, Consumers: 1, At: published.Add(-18 * time.Hour)})
	shop := sim.NewRingBuffer[sim.PriceObservation](8)
	shop.Push(sim.PriceObservation{BuyerID: "silence", Amount: 24, Qty: 6, Consumers: 1, At: published.Add(-8 * time.Hour)})
	// He bought wheat at 2 a sheaf: a sack's makings run him 2.
	wheat := sim.NewRingBuffer[sim.PriceObservation](8)
	wheat.Push(sim.PriceObservation{BuyerID: josephID, Amount: 20, Qty: 10, Consumers: 1, At: published.Add(-20 * time.Hour)})
	snap.PriceBook[sim.PriceBookKey{SellerID: josephID, Item: "flour"}] = mill
	snap.PriceBook[sim.PriceBookKey{SellerID: "josiah", Item: "flour"}] = shop
	snap.PriceBook[sim.PriceBookKey{SellerID: "moses", Item: "wheat"}] = wheat
	snap.PricingAssist = sim.PricingAssistLive
	snap.Environment.MarketPrices = map[sim.ItemKind]sim.MarketPrice{
		"flour": {Price: 1.2, Movement: sim.MarketMovementUnsold},
	}
	page := combinedPrompt(Render(Build(snap, josephID, nil), DefaultRenderConfig()))
	want := "Folk have lately paid about 4 coins each in the shops, it costs you about 2 coins each to produce (a loss at the village price), " +
		"but the shop has lately paid you about 3 coins each; what is for sale has sat unsold this past while. Send other buyers to Josiah Thorne."
	if !strings.Contains(page, want) {
		t.Errorf("wholesale line: want %q:\n%s", want, page)
	}
	if strings.Contains(page, "(a loss)") {
		t.Errorf("a bare '(a loss)' beside a profitable bulk price:\n%s", page)
	}
}

// TestShortageWinsOverGlut: a standing village shortage of the good says it is
// wanted, so the glut reading gives way to it — the shortage leads the trade
// scene, the wool runway line comes back, and no loss verdict shows.
//
// The tailor holds no cloaks here: a shortage of a good the producer herself
// holds is not read at all (standingShortage — her stock is the end of it), so
// the overlap can only happen on an empty shelf. The same fixture is rendered
// without and with the shortage, so the shortage is what makes the difference.
func TestShortageWinsOverGlut(t *testing.T) {
	render := func(shortage bool) string {
		snap := tailorGlutSnapshot(sim.PricingAssistLive)
		snap.Actors["abigail"].Goods.Set("cloak", 0)
		if shortage {
			snap.Environment.InputShortages = []sim.InputShortage{{KeeperID: "lewis", Item: "cloak", Days: 3}}
		}
		return combinedPrompt(Render(Build(snap, "abigail", nil), DefaultRenderConfig()))
	}
	const glutScene = "You have no cloaks on hand, but what is for sale has sat unsold this past while."
	before := render(false)
	if !strings.Contains(before, glutScene) || !strings.Contains(before, "(a loss") || strings.Contains(before, "You use Wool to make Cloak") {
		t.Fatalf("without a shortage the empty-shelf fixture should read as a glut:\n%s", before)
	}
	after := render(true)
	for _, want := range []string{"has been without cloaks for 3 days", "You use Wool to make Cloak"} {
		if !strings.Contains(after, want) {
			t.Errorf("want %q with a standing shortage:\n%s", want, after)
		}
	}
	if strings.Contains(after, glutScene) || strings.Contains(after, "(a loss") {
		t.Errorf("the glut reading survived a standing shortage:\n%s", after)
	}
}
