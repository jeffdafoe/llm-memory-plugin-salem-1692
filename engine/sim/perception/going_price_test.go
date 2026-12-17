package perception

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// coinsFor is one sale in the tables below: coins paid for qty units.
type coinsFor struct{ coins, qty int }

// goingRing files the sales as one seller's ring, one hour apart and all inside the
// window, bought by buyer.
func goingRing(published time.Time, buyer sim.ActorID, sales []coinsFor) *sim.RingBuffer[sim.PriceObservation] {
	ring := sim.NewRingBuffer[sim.PriceObservation](sim.PriceBookRingCapacity)
	for i, s := range sales {
		ring.Push(sim.PriceObservation{BuyerID: buyer, Amount: s.coins, Qty: s.qty, Consumers: 1,
			At: published.Add(-time.Duration(len(sales)-i) * time.Hour)})
	}
	return ring
}

// TestSaleRatesMiddle defines the figure for every window size: none, one, two, odd
// and even, and the three roundings.
func TestSaleRatesMiddle(t *testing.T) {
	cases := []struct {
		name                 string
		sales                []coinsFor
		known                bool
		floor, nearest, ceil int
	}{
		{name: "no sale"},
		{name: "one sale is that sale", sales: []coinsFor{{15, 3}}, known: true, floor: 5, nearest: 5, ceil: 5},
		{name: "two sales: the midpoint", sales: []coinsFor{{5, 1}, {9, 1}}, known: true, floor: 7, nearest: 7, ceil: 7},
		{name: "two sales: each has one vote, whatever its size", sales: []coinsFor{{100, 20}, {9, 1}}, known: true, floor: 7, nearest: 7, ceil: 7},
		{name: "a half rounds up", sales: []coinsFor{{5, 1}, {6, 1}}, known: true, floor: 5, nearest: 6, ceil: 6},
		{name: "one sale at three times the price in five", sales: []coinsFor{{5, 1}, {5, 1}, {15, 1}, {5, 1}, {5, 1}}, known: true, floor: 5, nearest: 5, ceil: 5},
		{name: "the odd sale may be the largest", sales: []coinsFor{{5, 1}, {5, 1}, {300, 20}, {5, 1}, {5, 1}}, known: true, floor: 5, nearest: 5, ceil: 5},
		{name: "one very cheap sale in five", sales: []coinsFor{{5, 1}, {5, 1}, {1, 10}, {5, 1}, {5, 1}}, known: true, floor: 5, nearest: 5, ceil: 5},
		{name: "even count: between the two middle sales", sales: []coinsFor{{1, 1}, {4, 1}, {6, 1}, {40, 1}}, known: true, floor: 5, nearest: 5, ceil: 5},
		{name: "fractions with different units: 1.5 and 4/3", sales: []coinsFor{{3, 2}, {4, 3}}, known: true, floor: 1, nearest: 1, ceil: 2},
		{name: "under half a coin", sales: []coinsFor{{1, 10}}, known: true, floor: 0, nearest: 0, ceil: 1},
		{name: "a sale with no coins or no units is no price", sales: []coinsFor{{0, 4}, {7, 0}}},
		{name: "it does not pull the middle either", sales: []coinsFor{{0, 4}, {0, 2}, {5, 1}}, known: true, floor: 5, nearest: 5, ceil: 5},
		{name: "huge rows do not wrap", sales: []coinsFor{{math.MaxInt32, 1}, {math.MaxInt32, 2}}, known: true,
			floor: 1610612735, nearest: 1610612735, ceil: 1610612736},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var rates saleRates
			for _, s := range c.sales {
				rates.add(sim.PriceObservation{Amount: s.coins, Qty: s.qty, Consumers: 1})
			}
			got := rates.middle()
			if got.known() != c.known || got.floor() != c.floor || got.nearest() != c.nearest || got.ceil() != c.ceil {
				t.Errorf("middle = %+v: known=%v floor=%d nearest=%d ceil=%d, want known=%v floor=%d nearest=%d ceil=%d",
					got, got.known(), got.floor(), got.nearest(), got.ceil(), c.known, c.floor, c.nearest, c.ceil)
			}
		})
	}
}

// TestGoingPriceReadsItsOwnSales: the window, the seller and the buyer filter the
// price the same way they filter the totals, and a group order counts every unit.
func TestGoingPriceReadsItsOwnSales(t *testing.T) {
	published := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	old := published.Add(-8 * 24 * time.Hour)
	recent := published.Add(-time.Hour)
	josiah := sim.NewRingBuffer[sim.PriceObservation](8)
	josiah.Push(sim.PriceObservation{BuyerID: "hannah", Amount: 90, Qty: 1, Consumers: 1, At: old})
	josiah.Push(sim.PriceObservation{BuyerID: "hannah", Amount: 12, Qty: 1, Consumers: 3, At: recent}) // 4 each
	josiah.Push(sim.PriceObservation{BuyerID: "john", Amount: 8, Qty: 1, Consumers: 1, At: recent})
	joseph := sim.NewRingBuffer[sim.PriceObservation](8)
	joseph.Push(sim.PriceObservation{BuyerID: "hannah", Amount: 2, Qty: 1, Consumers: 1, At: recent})
	snap := &sim.Snapshot{
		PublishedAt: published,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"josiah": {RestockPolicy: buyPolicy("flour", 10)},
			"joseph": {RestockPolicy: producePolicy("flour", 10)},
		},
		PriceBook: map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
			{SellerID: "josiah", Item: "flour"}: josiah,
			{SellerID: "joseph", Item: "flour"}: joseph,
		},
	}
	if got := sellerGoingPrice(snap, "josiah", "flour", restockSalesWindow).nearest(); got != 6 {
		t.Errorf("Josiah's going price = %d, want 6 (4 and 8, the old 90 out of the window)", got)
	}
	if got := buyerGoingPrice(snap, "hannah", "flour", restockSalesWindow).nearest(); got != 3 {
		t.Errorf("Hannah's paid price = %d, want 3 (4 and 2, across both sellers)", got)
	}
	if got := observedShopPrice(snap, "flour", restockSalesWindow).nearest(); got != 6 {
		t.Errorf("the shops' price = %d, want 6 (the miller's own sale is not a shop's)", got)
	}
	if sellerGoingPrice(nil, "josiah", "flour", restockSalesWindow).known() ||
		buyerGoingPrice(nil, "hannah", "flour", restockSalesWindow).known() ||
		observedShopPrice(nil, "flour", restockSalesWindow).known() {
		t.Error("a nil snapshot has no price")
	}
}

// TestResaleLineMiddlePriceAgainstTotals walks the cases where the middle sale and
// the window's totals disagree about a resold good: the line must not contradict the
// two figures it shows, and a real loss must still end in an ask.
func TestResaleLineMiddlePriceAgainstTotals(t *testing.T) {
	const lossWords = "selling below your costs"
	cases := []struct {
		name         string
		bought, sold []coinsFor
		low, high    int
		paid, recent int
		lossSaid     bool
		ask          int
	}{
		// The live cheese of 2026-11-29: usual price above cost, real takings not.
		{name: "real loss, shown as a gain: no loss words, still an ask",
			bought: []coinsFor{{4, 1}}, sold: []coinsFor{{5, 1}, {5, 1}, {20, 10}}, low: 3, high: 6,
			paid: 4, recent: 5, ask: 6},
		{name: "the ask never talks the usual price down",
			bought: []coinsFor{{4, 1}}, sold: []coinsFor{{8, 1}, {8, 1}, {20, 10}}, low: 3, high: 6,
			paid: 4, recent: 8, ask: 8},
		// Cost-plus is 5 off the shown 4, and the totals sell at 6: only the loss test
		// knows that the goods cost 8.
		{name: "real loss hidden by one dear purchase still asks",
			bought: []coinsFor{{4, 1}, {4, 1}, {100, 11}}, sold: []coinsFor{{6, 1}}, low: 3, high: 6,
			paid: 4, recent: 6, ask: 6},
		{name: "one dear sale does not silence the ask",
			bought: []coinsFor{{6, 1}}, sold: []coinsFor{{5, 1}, {5, 1}, {60, 4}}, low: 4, high: 5,
			paid: 6, recent: 5, ask: 8},
		{name: "a loss the figures show is still said",
			bought: []coinsFor{{6, 1}}, sold: []coinsFor{{5, 1}, {5, 1}, {5, 1}}, low: 4, high: 5,
			paid: 6, recent: 5, lossSaid: true, ask: 8},
		// 86 coins for 12: a gain, but not the markup. The ask stays on the totals.
		{name: "usual price earns the markup, the week does not: ask to hold it",
			bought: []coinsFor{{6, 1}}, sold: []coinsFor{{8, 1}, {8, 1}, {70, 10}}, low: 4, high: 5,
			paid: 6, recent: 8, ask: 8},
		{name: "a winning line stays quiet",
			bought: []coinsFor{{2, 1}}, sold: []coinsFor{{5, 1}, {5, 1}, {5, 1}}, low: 3, high: 6,
			paid: 2, recent: 5},
	}
	published := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			subj := &sim.ActorSnapshot{RestockPolicy: buyPolicy("cheese", 10)}
			snap := &sim.Snapshot{
				PublishedAt: published,
				Actors:      map[sim.ActorID]*sim.ActorSnapshot{"josiah": subj},
				Recipes: map[sim.ItemKind]*sim.ItemRecipe{
					"cheese": {OutputItem: "cheese", WholesalePrice: c.low, RetailPrice: c.high},
				},
				PriceBook: map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
					{SellerID: "ellis_farm", Item: "cheese"}: goingRing(published, "josiah", c.bought),
					{SellerID: "josiah", Item: "cheese"}:     goingRing(published, "martha", c.sold),
				},
			}
			v := buildTradeValue(snap, "josiah", subj, true)
			if v == nil || len(v.Items) != 1 {
				t.Fatalf("want 1 item, got %+v", v)
			}
			it := v.Items[0]
			if it.PaidUnit != c.paid || it.RecentUnit != c.recent || it.AskUnit != c.ask {
				t.Errorf("paid=%d recent=%d ask=%d, want paid=%d recent=%d ask=%d",
					it.PaidUnit, it.RecentUnit, it.AskUnit, c.paid, c.recent, c.ask)
			}
			var b strings.Builder
			renderTradeValue(&b, v)
			if said := strings.Contains(b.String(), lossWords); said != c.lossSaid {
				t.Errorf("loss words present=%v, want %v:\n%s", said, c.lossSaid, b.String())
			}
			if asked := strings.Contains(b.String(), "ask "); asked != (c.ask > 0) {
				t.Errorf("ask present=%v, want %v:\n%s", asked, c.ask > 0, b.String())
			}
		})
	}
}

// TestMakingsLineMiddlePriceAgainstTotals is the same walk for a good the actor
// makes: one 5-coin cut of meat a serving.
func TestMakingsLineMiddlePriceAgainstTotals(t *testing.T) {
	cases := []struct {
		name   string
		sold   []coinsFor
		recent int
		margin makingsMargin
		ask    int
	}{
		{name: "real loss, shown as a gain: no verdict, still an ask at the usual price",
			sold: []coinsFor{{9, 1}, {9, 1}, {20, 10}}, recent: 9, margin: makingsMarginNone, ask: 9},
		{name: "a loss the figures show keeps its verdict",
			sold: []coinsFor{{4, 1}, {4, 1}, {4, 1}}, recent: 4, margin: makingsMarginBelowCost, ask: 7},
		{name: "a loss at an equal shown figure keeps its verdict",
			sold: []coinsFor{{5, 1}, {5, 1}, {4, 1}}, recent: 5, margin: makingsMarginBelowCost, ask: 7},
		{name: "real gain from one dear sale: no verdict",
			sold: []coinsFor{{4, 1}, {4, 1}, {60, 4}}, recent: 4, margin: makingsMarginNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			snap, subj := tvMakingsSnap(1, 1, []sim.RecipeInput{{Item: "meat", Qty: 1}})
			snap.PriceBook[sim.PriceBookKey{SellerID: "hannah", Item: "fried_meat"}] = goingRing(snap.PublishedAt, "buyer", c.sold)
			v := buildTradeValue(snap, "hannah", subj, true)
			if v == nil || len(v.Items) != 1 {
				t.Fatalf("want 1 item, got %+v", v)
			}
			it := v.Items[0]
			if it.RecentUnit != c.recent || it.MakingsMargin != c.margin || it.MakingsAskUnit != c.ask {
				t.Errorf("recent=%d margin=%d ask=%d, want recent=%d margin=%d ask=%d",
					it.RecentUnit, it.MakingsMargin, it.MakingsAskUnit, c.recent, c.margin, c.ask)
			}
		})
	}
}

// TestMakingsVerdictJudgesRealPurchases: the verdict and the decision to ask read
// what the inputs really cost, not the middle purchase the line shows. 74 coins for 8
// cuts is 9.25 each (10 rounded up), shown as 4.
func TestMakingsVerdictJudgesRealPurchases(t *testing.T) {
	cases := []struct {
		name   string
		sold   []coinsFor
		margin makingsMargin
		ask    int
	}{
		{name: "real loss above the shown cost: no verdict, still an ask", sold: []coinsFor{{6, 1}}, margin: makingsMarginNone, ask: 7},
		{name: "real loss at the shown cost: the verdict too", sold: []coinsFor{{4, 1}}, margin: makingsMarginBelowCost, ask: 7},
		{name: "over the real cost: quiet", sold: []coinsFor{{11, 1}}, margin: makingsMarginNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			snap, subj := tvMakingsSnap(1, 1, []sim.RecipeInput{{Item: "meat", Qty: 1}})
			snap.PriceBook[sim.PriceBookKey{SellerID: "farm", Item: "meat"}] = goingRing(snap.PublishedAt, "hannah", []coinsFor{{7, 2}, {7, 2}, {60, 4}})
			snap.PriceBook[sim.PriceBookKey{SellerID: "hannah", Item: "fried_meat"}] = goingRing(snap.PublishedAt, "buyer", c.sold)
			v := buildTradeValue(snap, "hannah", subj, true)
			if v == nil || len(v.Items) != 1 {
				t.Fatalf("want 1 item, got %+v", v)
			}
			it := v.Items[0]
			if it.CostBatch != 4 || it.MakingsMargin != c.margin || it.MakingsAskUnit != c.ask {
				t.Errorf("shown cost=%d margin=%d ask=%d, want cost=4 margin=%d ask=%d",
					it.CostBatch, it.MakingsMargin, it.MakingsAskUnit, c.margin, c.ask)
			}
		})
	}
}

// TestMakingsCostReadsMiddlePurchase: one odd purchase of an input does not move the
// cost, and the cost still rounds up.
func TestMakingsCostReadsMiddlePurchase(t *testing.T) {
	snap, subj := tvMakingsSnap(0, 0, []sim.RecipeInput{{Item: "meat", Qty: 1}})
	snap.PriceBook = map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
		{SellerID: "farm", Item: "meat"}: goingRing(snap.PublishedAt, "hannah", []coinsFor{{7, 2}, {7, 2}, {60, 4}}),
	}
	v := buildTradeValue(snap, "hannah", subj, true)
	if v == nil || len(v.Items) != 1 {
		t.Fatalf("want 1 item, got %+v", v)
	}
	if got := v.Items[0].CostBatch; got != 4 {
		t.Errorf("cost of a serving = %d, want 4 (3.5 rounded up)", got)
	}
}

// TestWrightHoldsOnlyARateThatCoversItsCost: his ask is held at his usual rate only
// when that rate covers the work. One job at 40 lifts the average over the ask of 13,
// but his usual 8 is under the 7-coin stone plus margin.
func TestWrightHoldsOnlyARateThatCoversItsCost(t *testing.T) {
	snap, _ := equipmentScenarioBase(150, 2, "h1")
	addStoneCostHistory(snap, []int{7, 7, 40}, []int{8, 8, 40})
	got := wrightServiceAsk(snap, "lewis", sim.CapabilityEquipmentService)
	if got.MaterialCost != 7 || got.RecentRate != 8 || got.Ask != 13 || got.HoldsRate {
		t.Errorf("got cost=%d rate=%d ask=%d holds=%v, want cost=7 rate=8 ask=13 holds=false",
			got.MaterialCost, got.RecentRate, got.Ask, got.HoldsRate)
	}
}

// TestOfferWorthReadsMiddleSale: the worth of a bartered good is the middle sale, and
// the middle purchase where the actor has sold none.
func TestOfferWorthReadsMiddleSale(t *testing.T) {
	published := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	odd := []coinsFor{{5, 1}, {5, 1}, {60, 4}}
	snap := &sim.Snapshot{PublishedAt: published, PriceBook: map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
		{SellerID: "josiah", Item: "flour"}: goingRing(published, "hannah", odd),
	}}
	if worth, source := offerItemUnitWorthSource(snap, "josiah", "flour"); worth != 5 || source != worthFromSales {
		t.Errorf("seller's worth = %d (source %d), want 5 from sales", worth, source)
	}
	if worth, source := offerItemUnitWorthSource(snap, "hannah", "flour"); worth != 5 || source != worthFromPurchases {
		t.Errorf("buyer's worth = %d (source %d), want 5 from purchases", worth, source)
	}
}
