package sim

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// carter_internal_test.go — the carter's rules (carter.go): what counts as
// residue, the going rate, the route planner's matched / shortage / export
// legs, the due gate, and the mechanical buy leg with its projection.

var carterNow = time.Date(2026, 9, 17, 19, 30, 0, 0, time.UTC)

// carterWorld is the live 2026-09-17 shape: Elizabeth at the dairy holds 25
// wheat and 8 iron she has no line for, a coat she wears, and 30 firewood she
// burns; Joseph at the mill buys wheat (holds 3, a batch takes 5) and has coin;
// Ezekiel at the smithy buys iron and holds none but has coin; John at the
// tavern buys meat, holds none, and is broke; Josiah at the store is the
// distributor and holds nothing.
func carterWorld() *World {
	w := &World{
		Actors: map[ActorID]*Actor{
			"liz": {
				ID: "liz", DisplayName: "Elizabeth Ellis", Kind: KindNPCShared, State: StateIdle,
				WorkStructureID: "farm", InsideStructureID: "farm", Coins: 1,
				BusinessownerState: &BusinessownerState{Flavor: "dairykeeper"},
				RestockPolicy: &RestockPolicy{Restock: []RestockEntry{
					{Item: "milk", Source: RestockSourceProduce, Max: 30},
					{Item: "sage", Source: RestockSourceBuy, Max: 3},
				}},
				Goods: GoodsOf(map[ItemKind]int{"wheat": 25, "iron": 8, "milk": 2, "coat": 1, "firewood": 30, "sage": 3, "meat": 2}),
			},
			"joseph": {
				ID: "joseph", DisplayName: "Joseph Scott", Kind: KindNPCShared, State: StateIdle,
				WorkStructureID: "mill", InsideStructureID: "mill", Coins: 700,
				BusinessownerState: &BusinessownerState{Flavor: "miller"},
				RestockPolicy: &RestockPolicy{Restock: []RestockEntry{
					{Item: "flour", Source: RestockSourceProduce, Max: 20},
					{Item: "wheat", Source: RestockSourceBuy, Max: 50},
				}},
				Goods: GoodsOf(map[ItemKind]int{"wheat": 3, "flour": 10}),
			},
			"ezekiel": {
				ID: "ezekiel", DisplayName: "Ezekiel Crane", Kind: KindNPCStateful, State: StateIdle,
				WorkStructureID: "smithy", InsideStructureID: "smithy", Coins: 190,
				BusinessownerState: &BusinessownerState{Flavor: "blacksmith"},
				RestockPolicy: &RestockPolicy{Restock: []RestockEntry{
					{Item: "nail", Source: RestockSourceProduce, Max: 20},
					{Item: "iron", Source: RestockSourceBuy, Max: 6},
				}},
				Goods: GoodsOf(map[ItemKind]int{"nail": 7}),
			},
			"john": {
				ID: "john", DisplayName: "John Ellis", Kind: KindNPCStateful, State: StateIdle,
				WorkStructureID: "tavern", InsideStructureID: "tavern", Coins: 3,
				BusinessownerState: &BusinessownerState{Flavor: "tavernkeeper"},
				RestockPolicy: &RestockPolicy{Restock: []RestockEntry{
					{Item: "stew", Source: RestockSourceProduce, Max: 30},
					{Item: "meat", Source: RestockSourceBuy, Max: 12},
				}},
				Goods: GoodsOf(map[ItemKind]int{"water": 10, "ale": 40}),
			},
			"josiah": {
				ID: "josiah", DisplayName: "Josiah Thorne", Kind: KindNPCStateful, State: StateIdle,
				WorkStructureID: "store", InsideStructureID: "store", Coins: 1,
				BusinessownerState: &BusinessownerState{Flavor: "storekeeper"},
				RestockPolicy: &RestockPolicy{Restock: []RestockEntry{
					{Item: "cheese", Source: RestockSourceBuy, Max: 6},
				}},
				Goods: GoodsOf(map[ItemKind]int{"salt": 40}),
			},
		},
		VillageObjects: map[VillageObjectID]*VillageObject{
			"farm":   {ID: "farm", Pos: WorldPos{X: 100, Y: 100}, Tags: []string{TagBusiness}},
			"mill":   {ID: "mill", Pos: WorldPos{X: 300, Y: 300}, Tags: []string{TagBusiness}},
			"smithy": {ID: "smithy", Pos: WorldPos{X: 400, Y: 200}, Tags: []string{TagBusiness}},
			"tavern": {ID: "tavern", Pos: WorldPos{X: 320, Y: 320}, Tags: []string{TagBusiness}},
			"store":  {ID: "store", Pos: WorldPos{X: 200, Y: 200}, Tags: []string{TagBusiness, TagDistributor}},
		},
		Structures: map[StructureID]*Structure{
			"farm":   {ID: "farm", DisplayName: "Ellis Farm"},
			"mill":   {ID: "mill", DisplayName: "Mill"},
			"smithy": {ID: "smithy", DisplayName: "Blacksmith"},
			"tavern": {ID: "tavern", DisplayName: "The Tavern"},
			"store":  {ID: "store", DisplayName: "General Store"},
		},
		Recipes: map[ItemKind]*ItemRecipe{
			"flour": {OutputItem: "flour", OutputQty: 5, RateQty: 4, RatePerHours: 1, WholesalePrice: 3, RetailPrice: 4,
				Inputs: []RecipeInput{{Item: "wheat", Qty: 5}}},
			"wheat": {OutputItem: "wheat", OutputQty: 1, RateQty: 3, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
			"milk":  {OutputItem: "milk", OutputQty: 4, RateQty: 4, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
			"nail":  {OutputItem: "nail", OutputQty: 4, RateQty: 4, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
			"stew": {OutputItem: "stew", OutputQty: 6, RateQty: 30, RatePerHours: 6, WholesalePrice: 3, RetailPrice: 5,
				Inputs: []RecipeInput{{Item: "meat", Qty: 2}, {Item: "water", Qty: 3}}},
			"meat": {OutputItem: "meat", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 4},
			"ale":  {OutputItem: "ale", OutputQty: 1, RateQty: 4, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 1},
		},
		ItemKinds: map[ItemKind]*ItemKindDef{
			"wheat":    {Name: "wheat", DisplayLabel: "Wheat", DisplayLabelSingular: "sheaf of wheat", DisplayLabelPlural: "sheaves of wheat", Capabilities: []string{"portable"}},
			"iron":     {Name: "iron", DisplayLabel: "Iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron", Capabilities: []string{"portable"}},
			"milk":     {Name: "milk", DisplayLabel: "Milk", Capabilities: []string{"portable"}},
			"flour":    {Name: "flour", DisplayLabel: "Flour", Capabilities: []string{"portable"}},
			"nail":     {Name: "nail", DisplayLabel: "Nail", Capabilities: []string{"portable"}},
			"sage":     {Name: "sage", DisplayLabel: "Sage", Capabilities: []string{"portable"}},
			"salt":     {Name: "salt", DisplayLabel: "Salt", Capabilities: []string{"portable"}},
			"water":    {Name: "water", DisplayLabel: "Water", Capabilities: []string{"portable"}},
			"meat":     {Name: "meat", DisplayLabel: "Meat", DisplayLabelSingular: "cut of meat", DisplayLabelPlural: "cuts of meat", Capabilities: []string{"portable"}, Category: ItemCategoryFood},
			"stew":     {Name: "stew", DisplayLabel: "Stew"},
			"coat":     {Name: "coat", DisplayLabel: "Coat", Capabilities: []string{"portable"}, WearMinutes: 600},
			"firewood": {Name: "firewood", DisplayLabel: "Firewood", Capabilities: []string{"portable"}, Satisfies: []ItemSatisfaction{{Attribute: "cold", Immediate: 5}}},
			"ale":      {Name: "ale", DisplayLabel: "Ale", Capabilities: []string{"portable"}, Satisfies: []ItemSatisfaction{{Attribute: "thirst", Immediate: 4}}},
		},
		Settings: WorldSettings{CarterDays: 3, RestockReorderPct: 25},
	}
	// Iron has no recipe: it is priced off what the village has paid for it.
	w.PriceBook = map[PriceBookKey]*RingBuffer[PriceObservation]{}
	buf := NewRingBuffer[PriceObservation](PriceBookRingCapacity)
	buf.Push(PriceObservation{BuyerID: "josiah", Amount: 30, Qty: 10, Consumers: 1, At: carterNow.Add(-5 * 24 * time.Hour)})
	w.PriceBook[PriceBookKey{SellerID: "vstr-factor", Item: "iron"}] = buf
	return w
}

func TestResidueSpare(t *testing.T) {
	w := carterWorld()
	liz := w.Actors["liz"]
	for _, tc := range []struct {
		item ItemKind
		want int
		why  string
	}{
		{"wheat", 25, "no line for it — pure residue"},
		{"iron", 8, "no line for it — pure residue"},
		{"milk", 0, "her own produce line"},
		{"sage", 0, "her buy line — makings, not residue"},
		{"coat", 0, "the one garment she wears is spoken for"},
		{"firewood", 20, "a consumable keeps the larder keep-back"},
		{"meat", 0, "two cuts of food are under the larder keep-back"},
	} {
		if got := residueSpare(w, liz, tc.item); got != tc.want {
			t.Errorf("residueSpare(liz, %s) = %d, want %d (%s)", tc.item, got, tc.want, tc.why)
		}
	}
	// The distributor's shelf is the market, never residue; a visitor's pack is
	// not a shelf at all.
	if lots := residueLots(w, 4, carterNow); len(lots) == 0 {
		t.Fatal("no residue lots in the live shape")
	} else {
		for _, l := range lots {
			if l.holder.ID == "josiah" {
				t.Errorf("the distributor's %s counted as residue", l.item)
			}
		}
	}
	john := w.Actors["john"]
	if got := residueSpare(w, john, "ale"); got != 30 {
		t.Errorf("residueSpare(john, ale) = %d, want 30 — 40 tankards less the keep-back; a keeper's forty tankards are not a larder", got)
	}
}

func TestCarterUnitPrice(t *testing.T) {
	w := carterWorld()
	if got := carterUnitPrice(w, "wheat", carterNow); got != 1 {
		t.Errorf("wheat = %d, want the recipe's wholesale 1", got)
	}
	if got := carterUnitPrice(w, "iron", carterNow); got != 3 {
		t.Errorf("iron = %d, want 3 — 30 coin over 10 bars in the price book", got)
	}
	if got := carterUnitPrice(w, "salt", carterNow); got != 0 {
		t.Errorf("salt = %d, want 0 — no recipe, no observation: unpriced, never residue", got)
	}
	// An observation older than the window is not the going rate.
	if got := carterUnitPrice(w, "iron", carterNow.Add(60*24*time.Hour)); got != 0 {
		t.Errorf("iron two months on = %d, want 0", got)
	}
}

func TestPlanCarterRoute(t *testing.T) {
	w := carterWorld()
	legs := planCarterRoute(w, 100, 4, false, carterNow)
	// Joseph (wheat, a production input) and Ezekiel (iron, a production
	// input? no — a plain buy line) both have coin; John's meat line has a
	// standing-shortage-free keeper with 3 coin who cannot pay for 2 meat at 3
	// each, and the meat is under the larder keep-back anyway. Band shut: no
	// export legs.
	want := []CarterLeg{
		{Buy: true, Good: "wheat", Qty: 25, Counterparty: "farm", Keeper: "liz", Unit: 1},
		{Good: "wheat", Qty: 25, Counterparty: "mill", Keeper: "joseph", Unit: 1},
		{Buy: true, Good: "iron", Qty: 6, Counterparty: "farm", Keeper: "liz", Unit: 3},
		{Good: "iron", Qty: 6, Counterparty: "smithy", Keeper: "ezekiel", Unit: 3},
	}
	if len(legs) != len(want) {
		t.Fatalf("legs = %+v, want %+v", legs, want)
	}
	for i := range want {
		if legs[i] != want[i] {
			t.Errorf("leg %d = %+v, want %+v", i, legs[i], want[i])
		}
	}
	if got := carterRouteBuyTotal(legs); got != 25+18 {
		t.Errorf("buy total = %d, want 43", got)
	}
	if legs[1].Price() != 50 || legs[3].Price() != 24 {
		t.Errorf("asks = %d / %d, want 50 / 24 (the going rate plus one a unit)", legs[1].Price(), legs[3].Price())
	}

	// A buyer who cannot pay coin gets no matched leg — unless his shortage stands.
	w.Actors["joseph"].Coins = 0
	legs = planCarterRoute(w, 100, 4, false, carterNow)
	for _, l := range legs {
		if l.Good == "wheat" {
			t.Errorf("a broke miller was planned a wheat leg: %+v", l)
		}
	}
	w.Environment.InputShortages = []InputShortage{{KeeperID: "joseph", Item: "wheat", Days: 3}}
	legs = planCarterRoute(w, 100, 4, false, carterNow)
	if len(legs) < 2 || legs[0].Good != "wheat" || legs[1].Keeper != "joseph" {
		t.Errorf("a standing shortage was not served first: %+v", legs)
	}
	if !carterRouteHasShortage(w, legs) {
		t.Error("carterRouteHasShortage = false on a route that serves the shortage")
	}

	// The band open: what no buyer wants still goes, within the purse. Elizabeth has less coin
	// than John, and her wheat is worth more than her iron.
	w = carterWorld()
	w.Actors["joseph"].Coins = 0
	w.Actors["ezekiel"].Coins = 0
	legs = planCarterRoute(w, 60, 4, true, carterNow)
	if len(legs) == 0 {
		t.Fatal("band open, no buyers: want export legs")
	}
	buyTotal := 0
	for _, l := range legs {
		if !l.Buy {
			t.Errorf("export run planned a sell leg: %+v", l)
		}
		buyTotal += l.Price()
	}
	if buyTotal > 60-visitorBoardCoins {
		t.Errorf("export legs come to %d, over the %d the purse allows", buyTotal, 60-visitorBoardCoins)
	}
	if legs[0].Good != "wheat" || legs[0].Qty != 25 || legs[0].Keeper != "liz" {
		t.Errorf("the first export leg = %+v, want Elizabeth's 25 wheat", legs[0])
	}
	// The purse bounds the route: a small purse buys less.
	legs = planCarterRoute(w, 30, 4, true, carterNow)
	if got := carterRouteBuyTotal(legs); got > 10 {
		t.Errorf("30-coin purse bought %d of residue, want at most 10", got)
	}
}

func TestDueCarter(t *testing.T) {
	w := carterWorld()
	legs, purse, ok := dueCarter(w, carterNow)
	if !ok || len(legs) != 4 || purse != 43+visitorBoardCoins {
		t.Fatalf("dueCarter = %v legs=%d purse=%d, want a 4-leg route with 63 coin", ok, len(legs), purse)
	}
	// Off switch.
	w.Settings.CarterDays = 0
	if _, _, ok := dueCarter(w, carterNow); ok {
		t.Error("CarterDays 0: a carter was due")
	}
	// Cooldown holds a matched run back, not a shortage run.
	w.Settings.CarterDays = 3
	w.Environment.LastCarterAt = carterNow.Add(-24 * time.Hour)
	if _, _, ok := dueCarter(w, carterNow); ok {
		t.Error("a day into the cooldown: a carter was due")
	}
	w.Environment.InputShortages = []InputShortage{{KeeperID: "joseph", Item: "wheat", Days: 3}}
	if _, _, ok := dueCarter(w, carterNow); !ok {
		t.Error("a standing shortage the village can cover waited on the cooldown")
	}
	w.Environment.InputShortages = nil
	w.Environment.LastCarterAt = carterNow.Add(-4 * 24 * time.Hour)
	if _, _, ok := dueCarter(w, carterNow); !ok {
		t.Error("cooldown over: no carter")
	}
	// The first leg's holder must be at her post.
	w.Actors["liz"].State = StateSleeping
	if _, _, ok := dueCarter(w, carterNow); ok {
		t.Error("the first holder abed: a carter was sent anyway")
	}
	w.Actors["liz"].State = StateIdle
	// No buyer and the band shut (unconfigured, or resident coin over it):
	// nothing brings him. Band open and residue worth the spawn threshold: he
	// comes on his own.
	w.Actors["joseph"].Coins = 0
	w.Actors["ezekiel"].Coins = 0
	if _, _, ok := dueCarter(w, carterNow); ok {
		t.Error("no buyer, band unconfigured: a carter was due")
	}
	w.Settings.VisitorCoinBandHighPerVillager = 260 // 1300 for the five of them
	w.Actors["liz"].Coins = 2000                    // resident coin over the band
	if _, _, ok := dueCarter(w, carterNow); ok {
		t.Error("no buyer, band shut: a carter was due")
	}
	w.Actors["liz"].Coins = 1
	if legs, _, ok := dueCarter(w, carterNow); !ok {
		t.Error("no buyer, band open, 99 coin of residue: no carter")
	} else {
		for _, l := range legs {
			if !l.Buy {
				t.Errorf("export run has a sell leg: %+v", l)
			}
		}
	}
	w.Settings.CarterResidueSpawnCoins = 200
	if _, _, ok := dueCarter(w, carterNow); ok {
		t.Error("residue under the spawn threshold brought a carter")
	}
}

// TestPeddlerNeverWaitsOnACarterWhoCannotCome — the peddler's own due gate
// does not consult the carter at all (code_review): the supersede is the spawn
// ordering in dispatchVisitorSpawn, so a shortage whose residue sits on a shut
// shelf still brings the peddler.
func TestPeddlerNeverWaitsOnACarterWhoCannotCome(t *testing.T) {
	w := carterWorld()
	s := InputShortage{KeeperID: "joseph", Item: "wheat", Days: 3}
	w.Settings.ShortagePeddlerDays = 3
	w.Environment.InputShortages = []InputShortage{s}
	if _, _, ok := dueShortagePeddler(w, carterNow); !ok {
		t.Error("the peddler was not due for a standing shortage")
	}
	w.Actors["liz"].State = StateSleeping // the holder abed: no carter can make the run
	if _, _, ok := dueCarter(w, carterNow); ok {
		t.Error("a carter was due with the holder abed")
	}
	if _, _, ok := dueShortagePeddler(w, carterNow); !ok {
		t.Error("the peddler was held back although no carter can come")
	}
}

// TestSettleCarterBuyLegRejectsBadLeg — an out-of-band leg with no price or no
// quantity moves nothing (code_review): no goods, no coin, no log row.
func TestSettleCarterBuyLegRejectsBadLeg(t *testing.T) {
	for _, bad := range []CarterLeg{
		{Buy: true, Good: "wheat", Qty: 25, Counterparty: "farm", Keeper: "liz", Unit: 0},
		{Buy: true, Good: "wheat", Qty: 0, Counterparty: "farm", Keeper: "liz", Unit: 1},
	} {
		w := carterWorld()
		tr := &TradeErrand{Direction: TradeDirectionSell, Carter: true, Legs: []CarterLeg{bad}}
		carter := &Actor{ID: "vstr-cart", DisplayName: "Asa Larkin the carter", Kind: KindNPCShared, State: StateIdle,
			InsideStructureID: "farm", Coins: 63, VisitorState: &VisitorState{Trade: tr, SpendBudget: 63}}
		projectCarterLeg(tr, carter.Goods)
		w.Actors[carter.ID] = carter
		advanceCarter(w, carter, carterNow)
		if carter.Goods.Count("wheat") != 0 || w.Actors["liz"].Goods.Count("wheat") != 25 || carter.Coins != 63 || w.Actors["liz"].Coins != 1 || len(w.ActionLog) != 0 {
			t.Errorf("leg %+v moved something: carter %v/%d coin, liz %v/%d coin, log %d", bad, carter.Goods.Counts(), carter.Coins, w.Actors["liz"].Goods.Counts(), w.Actors["liz"].Coins, len(w.ActionLog))
		}
	}
}

// TestProjectCarterLegSkipsBadLegs — projection is the one place every route
// passes through, so a malformed leg of either kind is marked done there and
// never walked to or advertised (code_review): a zero-unit sell leg does not
// become the current leg, and a route of nothing but bad legs settles.
func TestProjectCarterLegSkipsBadLegs(t *testing.T) {
	tr := &TradeErrand{Direction: TradeDirectionSell, Carter: true, Legs: []CarterLeg{
		{Good: "wheat", Qty: 25, Counterparty: "mill", Keeper: "joseph", Unit: 0},
		{Buy: true, Good: "iron", Qty: 6, Counterparty: "farm", Keeper: "liz", Unit: 3},
	}}
	projectCarterLeg(tr, GoodsOf(map[ItemKind]int{"wheat": 25}))
	if !tr.Legs[0].Done || tr.Good != "iron" || tr.ShipmentQty != 0 || tr.Settled {
		t.Errorf("after projection: legs=%+v good=%s shipment=%d settled=%v, want the zero-unit sell skipped and the iron buy current", tr.Legs, tr.Good, tr.ShipmentQty, tr.Settled)
	}
	tr = &TradeErrand{Direction: TradeDirectionSell, Carter: true, Legs: []CarterLeg{
		{Good: "wheat", Qty: 0, Counterparty: "mill", Keeper: "joseph", Unit: 1},
	}}
	projectCarterLeg(tr, GoodsOf(map[ItemKind]int{"wheat": 25}))
	if !tr.Settled || tr.CarterLeg() != nil {
		t.Errorf("a route of one bad leg: settled=%v leg=%+v, want settled with no leg", tr.Settled, tr.CarterLeg())
	}
}

// TestCarterPartialSaleHoldsTheLeg pins the decision (code_review): a keeper
// who takes less than three quarters of the lot leaves the carter on that leg —
// the peddler's own rule — and the unsold balance stays in his pack to leave
// with him at daybreak. No decline protocol exists in the commerce path, so the
// engine cannot tell "still considering" from "refused the rest".
func TestCarterPartialSaleHoldsTheLeg(t *testing.T) {
	w := carterWorld()
	carter, tr := carterOnRoute(w)
	carter.InsideStructureID = "farm"
	advanceCarter(w, carter, carterNow) // the wheat buy settles; the sell at the mill is projected
	carter.InsideStructureID = "mill"
	if err := transferItem(w, carter, w.Actors["joseph"], "wheat", 10); err != nil {
		t.Fatal(err)
	}
	advanceCarter(w, carter, carterNow)
	if tr.Legs[1].Done || tr.Counterparty != "mill" || tr.Delivered != 10 {
		t.Errorf("after 10 of 25 taken: leg done=%v counterparty=%s delivered=%d, want the sell leg still current", tr.Legs[1].Done, tr.Counterparty, tr.Delivered)
	}
	if err := transferItem(w, carter, w.Actors["joseph"], "wheat", 9); err != nil {
		t.Fatal(err)
	}
	advanceCarter(w, carter, carterNow)
	if !tr.Legs[1].Done || carter.Goods.Count("wheat") != 6 {
		t.Errorf("after 19 of 25 taken: leg done=%v carter wheat=%d, want done (three quarters landed) with 6 left in the pack", tr.Legs[1].Done, carter.Goods.Count("wheat"))
	}
}

// carterOnRoute puts a carter at the farm with the live route projected.
func carterOnRoute(w *World) (*Actor, *TradeErrand) {
	legs := planCarterRoute(w, 100, 4, false, carterNow)
	tr := &TradeErrand{Direction: TradeDirectionSell, Carter: true, Legs: legs}
	carter := &Actor{ID: "vstr-cart", DisplayName: "Asa Larkin the carter", Kind: KindNPCShared, State: StateIdle,
		Coins: 63, VisitorState: &VisitorState{Trade: tr, SpendBudget: 63}}
	projectCarterLeg(tr, carter.Goods)
	w.Actors[carter.ID] = carter
	return carter, tr
}

func TestAdvanceCarter(t *testing.T) {
	w := carterWorld()
	carter, tr := carterOnRoute(w)
	if tr.Good != "wheat" || tr.Counterparty != "farm" || tr.Keeper != "liz" || tr.ShipmentQty != 0 || !tr.CarterBuying() {
		t.Fatalf("projection = %+v, want the wheat buy at the farm", tr)
	}
	// On the road: nothing settles.
	advanceCarter(w, carter, carterNow)
	if tr.Legs[0].Done || carter.Goods.Len() != 0 {
		t.Fatal("a buy leg settled before he arrived")
	}
	// At the farm with Elizabeth: the buy settles mechanically, at 1 a sheaf.
	carter.InsideStructureID = "farm"
	advanceCarter(w, carter, carterNow)
	liz := w.Actors["liz"]
	if !tr.Legs[0].Done || carter.Goods.Count("wheat") != 25 || liz.Goods.Count("wheat") != 0 {
		t.Fatalf("buy leg: done=%v carter wheat=%d liz wheat=%d, want done/25/0", tr.Legs[0].Done, carter.Goods.Count("wheat"), liz.Goods.Count("wheat"))
	}
	if carter.Coins != 38 || liz.Coins != 26 {
		t.Errorf("coin: carter %d liz %d, want 38 / 26", carter.Coins, liz.Coins)
	}
	if paid := ringOfType(w, ActionTypePaid); len(paid) != 1 || paid[0].Amount != 25 ||
		paid[0].CounterpartyName != "Elizabeth Ellis" || paid[0].Text != "25x wheat" {
		t.Errorf("action log = %+v, want one paid row, 25 coin to Elizabeth Ellis for 25x wheat", w.ActionLog)
	} else if got := paid[0].ForWords(w.ItemKinds); got != "25 sheaves of wheat" {
		t.Errorf("the sale reads as for %q, want 25 sheaves of wheat", got)
	}
	if carter.VisitorState.SpendBudget != 38 {
		t.Errorf("spend budget = %d after the buy, want 38 — the mechanical buy draws the LLM-644 budget like every other door", carter.VisitorState.SpendBudget)
	}
	if rec := w.coinPairRecord("liz", "vstr-cart"); rec == nil || len(rec.Received) != 1 || rec.Received[0].Kind != CoinPaymentForGoods {
		t.Errorf("coin record for liz<-carter = %+v, want one ForGoods receipt", rec)
	}
	// The next leg is projected: the sell at the mill, shipment 25.
	if tr.Good != "wheat" || tr.Counterparty != "mill" || tr.Keeper != "joseph" || tr.ShipmentQty != 25 || tr.Delivered != 0 || tr.CarterBuying() {
		t.Fatalf("projection after the buy = %+v, want the wheat sell at the mill", tr)
	}
	// The keeper takes the lot: the sell settles and the iron buy is projected.
	carter.InsideStructureID = "mill"
	if err := transferItem(w, carter, w.Actors["joseph"], "wheat", 25); err != nil {
		t.Fatal(err)
	}
	advanceCarter(w, carter, carterNow)
	if !tr.Legs[1].Done || tr.Good != "iron" || tr.Counterparty != "farm" || !tr.CarterBuying() {
		t.Fatalf("projection after the sell = %+v, want the iron buy at the farm", tr)
	}
	// Back at the farm: the iron leg settles, then at the smithy Ezekiel takes
	// most of it and the route is done — the errand settles itself.
	carter.InsideStructureID = "farm"
	advanceCarter(w, carter, carterNow)
	if carter.Goods.Count("iron") != 6 || carter.Coins != 38-18 {
		t.Fatalf("iron buy: carter iron=%d coin=%d, want 6 / 20", carter.Goods.Count("iron"), carter.Coins)
	}
	carter.InsideStructureID = "smithy"
	if err := transferItem(w, carter, w.Actors["ezekiel"], "iron", 5); err != nil {
		t.Fatal(err)
	}
	advanceCarter(w, carter, carterNow)
	if !tr.Settled || tr.CarterLeg() != nil {
		t.Errorf("route done: settled=%v leg=%+v, want settled with no leg", tr.Settled, tr.CarterLeg())
	}
	if carter.Goods.Count("iron") != 1 {
		t.Errorf("the unsold bar = %d, want 1 — it leaves with him", carter.Goods.Count("iron"))
	}
}

func TestSettleCarterBuyLegReadsTheShelfLive(t *testing.T) {
	w := carterWorld()
	carter, tr := carterOnRoute(w)
	carter.InsideStructureID = "farm"
	// The residue moved since the route was planned: he buys what is there.
	w.Actors["liz"].Goods.Set("wheat", 10)
	advanceCarter(w, carter, carterNow)
	if carter.Goods.Count("wheat") != 10 || carter.Coins != 53 || tr.Legs[0].Qty != 10 {
		t.Errorf("after a shrunken lot: wheat=%d coin=%d leg qty=%d, want 10 / 53 / 10", carter.Goods.Count("wheat"), carter.Coins, tr.Legs[0].Qty)
	}
	if tr.ShipmentQty != 10 {
		t.Errorf("the sell leg's shipment = %d, want 10 — sized to what he holds", tr.ShipmentQty)
	}
	// Gone entirely: the stop is over, the paired sell leg is skipped, and the
	// route moves on to the iron.
	w = carterWorld()
	carter, tr = carterOnRoute(w)
	carter.InsideStructureID = "farm"
	w.Actors["liz"].Goods.Set("wheat", 0)
	advanceCarter(w, carter, carterNow)
	if !tr.Legs[0].Done || !tr.Legs[1].Done || tr.Good != "iron" || len(w.ActionLog) != 0 {
		t.Errorf("empty shelf: legs=%+v good=%s log=%d, want both wheat legs done, iron projected, nothing logged", tr.Legs, tr.Good, len(w.ActionLog))
	}
	// The holder away from her post: he waits.
	w = carterWorld()
	carter, tr = carterOnRoute(w)
	carter.InsideStructureID = "farm"
	w.Actors["liz"].InsideStructureID = ""
	w.Actors["liz"].Pos = GridPoint{X: 500, Y: 500}
	advanceCarter(w, carter, carterNow)
	if tr.Legs[0].Done || carter.Goods.Count("wheat") != 0 {
		t.Error("the holder away: the buy settled anyway")
	}
}

// TestSettleCarterBuyLegTellsTheHolder — LLM-681, live 2026-09-28 at the Mill:
// the leg settled on the pacing pass, the holder's next prompt carried neither
// the payment nor any sign the sale was over, and her standing offer to the
// carter for the same goods still read "they have yet to answer" — so she asked
// to be paid again. The settle now stamps her a carter_bought beat and closes
// her offers to the carter for that good, and only those.
func TestSettleCarterBuyLegTellsTheHolder(t *testing.T) {
	w := carterWorld()
	carter, _ := carterOnRoute(w)
	quote := func(id QuoteID, buyer ActorID, lines ...QuoteLine) *SceneQuote {
		return &SceneQuote{ID: id, SceneID: "s1", SellerID: "liz", TargetBuyer: buyer, Lines: lines, Amount: 40,
			State: SceneQuoteStateActive, ExpiresAt: carterNow.Add(10 * time.Minute)}
	}
	wheat := QuoteLine{ItemKind: "wheat", Qty: 25}
	w.Quotes = map[QuoteID]*SceneQuote{
		1: quote(1, carter.ID, wheat),                                      // her offer to him for the wheat he buys: closed
		2: quote(2, carter.ID, QuoteLine{ItemKind: "iron", Qty: 8}),        // a different good: stands
		3: quote(3, "", wheat),                                             // public, and she has no wheat left: sold out (LLM-1467)
		4: quote(4, "joseph", wheat),                                       // to someone else: stands
		5: quote(5, carter.ID, wheat, QuoteLine{ItemKind: "iron", Qty: 8}), // a bundle: offers goods the leg did not buy
	}
	w.Scenes = map[SceneID]*Scene{"s1": {ID: "s1", QuoteIDs: []QuoteID{1, 2, 3, 4, 5}}}
	// The carter's own pending offers to her. Only the one for nothing but the
	// wheat is obsolete once the leg settles.
	offer := func(id LedgerID, buyer ActorID, kind ItemKind, lines ...QuoteLine) *PayLedgerEntry {
		return &PayLedgerEntry{ID: id, BuyerID: buyer, SellerID: "liz", ItemKind: kind, Qty: 25, Lines: lines, Amount: 20,
			State: PayLedgerStatePending, SceneID: "s1"}
	}
	w.PayLedger = map[LedgerID]*PayLedgerEntry{
		11: offer(11, carter.ID, "wheat"),                                        // his offer for the wheat: withdrawn
		12: offer(12, carter.ID, "iron"),                                         // another good: stands
		13: offer(13, "joseph", "wheat"),                                         // someone else's: stands
		14: offer(14, carter.ID, "", wheat, QuoteLine{ItemKind: "iron", Qty: 8}), // a bundle: stands
	}

	carter.InsideStructureID = "farm"
	advanceCarter(w, carter, carterNow)

	// Her offer said 40 coin; the leg paid 25. The offer closed, but it was not
	// the thing accepted — carter_settled, never taken.
	if w.Quotes[1].State != SceneQuoteStateCarterSettled || !w.Quotes[1].ResolvedAt.Equal(carterNow) {
		t.Errorf("her offer to the carter for wheat: state %s resolved %v, want carter_settled at the settle", w.Quotes[1].State, w.Quotes[1].ResolvedAt)
	}
	if got := w.Quotes[3].State; got != SceneQuoteStateSoldOut {
		t.Errorf("her public offer of the wheat: state %s, want sold_out", got)
	}
	for _, id := range []QuoteID{2, 4, 5} {
		if w.Quotes[id].State != SceneQuoteStateActive {
			t.Errorf("quote %d: state %s, want still active", id, w.Quotes[id].State)
		}
	}
	if got := w.Scenes["s1"].QuoteIDs; !slices.Equal(got, []QuoteID{2, 4, 5}) {
		t.Errorf("scene quote index = %v, want [2 4 5] — the closed offers leave it", got)
	}
	if got := w.PayLedger[11].State; got != PayLedgerStateWithdrawnByBuyer {
		t.Errorf("his pending offer for the wheat: state %s, want withdrawn_by_buyer", got)
	}
	for _, id := range []LedgerID{12, 13, 14} {
		if got := w.PayLedger[id].State; got != PayLedgerStatePending {
			t.Errorf("pay offer %d: state %s, want still pending", id, got)
		}
	}

	liz := w.Actors["liz"]
	var beat *CarterBoughtWarrantReason
	for _, m := range liz.Warrants {
		if r, ok := m.Reason.(CarterBoughtWarrantReason); ok {
			beat = &r
			if m.TriggerActorID != carter.ID {
				t.Errorf("trigger = %s, want the carter", m.TriggerActorID)
			}
		}
	}
	if beat == nil {
		t.Fatalf("no carter_bought warrant on the holder: %+v", liz.Warrants)
	}
	want := "Asa Larkin the carter bought 25 sheaves of wheat from you for 25 coins — the coin is in your purse and the goods have left your stock. " +
		"The sale is done, and your offer to the carter is closed; nothing more is owed either way."
	if beat.NarrationText != want || beat.Carter != carter.ID {
		t.Errorf("beat = %+v\nwant narration %q", *beat, want)
	}

	// A leg with no offer standing says nothing about one.
	w = carterWorld()
	carter, _ = carterOnRoute(w)
	carter.InsideStructureID = "farm"
	advanceCarter(w, carter, carterNow)
	found := false
	for _, m := range w.Actors["liz"].Warrants {
		if r, ok := m.Reason.(CarterBoughtWarrantReason); ok {
			found = true
			if strings.Contains(r.NarrationText, "offer") {
				t.Errorf("no offer stood, but the beat names one: %q", r.NarrationText)
			}
		}
	}
	if !found {
		t.Error("no carter_bought warrant when no offer stood")
	}

	// Two buy legs at one holder before her next turn: two beats, neither lost
	// to warrant dedup.
	w = carterWorld()
	tr := &TradeErrand{Direction: TradeDirectionSell, Carter: true, Legs: []CarterLeg{
		{Buy: true, Good: "wheat", Qty: 25, Counterparty: "farm", Keeper: "liz", Unit: 1},
		{Buy: true, Good: "iron", Qty: 6, Counterparty: "farm", Keeper: "liz", Unit: 3},
	}}
	carter = &Actor{ID: "vstr-cart", DisplayName: "Asa Larkin the carter", Kind: KindNPCShared, State: StateIdle,
		InsideStructureID: "farm", Coins: 63, VisitorState: &VisitorState{Trade: tr, SpendBudget: 63}}
	projectCarterLeg(tr, carter.Goods)
	w.Actors[carter.ID] = carter
	advanceCarter(w, carter, carterNow)
	advanceCarter(w, carter, carterNow)
	var lots []string
	for _, m := range w.Actors["liz"].Warrants {
		if r, ok := m.Reason.(CarterBoughtWarrantReason); ok {
			lots = append(lots, r.NarrationText)
		}
	}
	if len(lots) != 2 || !strings.Contains(lots[0], "25 sheaves of wheat") || !strings.Contains(lots[1], "6 bars of iron") {
		t.Errorf("beats after two legs = %q, want one for the wheat and one for the iron", lots)
	}

	// Nothing bought, nothing told.
	w = carterWorld()
	carter, _ = carterOnRoute(w)
	carter.InsideStructureID = "farm"
	w.Actors["liz"].Goods.Set("wheat", 0)
	advanceCarter(w, carter, carterNow)
	if len(w.Actors["liz"].Warrants) != 0 {
		t.Errorf("an empty shelf stamped the holder: %+v", w.Actors["liz"].Warrants)
	}
}

// A carter's purchase and the holder's offers to other people (LLM-1467). Each row is
// one offer of Elizabeth's, read after the coverage reconcile that ends the command:
// an offer that the purchase left open and short reads as shortfall there, and that
// is what tells her that she broke her word.
func TestSettleCarterBuyLegAndHerOtherOffers(t *testing.T) {
	line := func(good ItemKind, qty int) QuoteLine { return QuoteLine{ItemKind: good, Qty: qty} }
	for _, tc := range []struct {
		name  string
		to    ActorID // "" is a public offer
		lines []QuoteLine
		held  int // her wheat; the carter buys up to 25
		want  SceneQuoteState
	}{
		{"to anyone, none left", "", []QuoteLine{line("wheat", 5)}, 25, SceneQuoteStateSoldOut},
		{"to anyone, too few left", "", []QuoteLine{line("wheat", 5)}, 29, SceneQuoteStateSoldOut},
		{"to anyone, exactly enough left", "", []QuoteLine{line("wheat", 5)}, 30, SceneQuoteStateActive},
		// She promised them to Joseph and sold them to the carter: the line is true.
		{"to another buyer, too few left", "joseph", []QuoteLine{line("wheat", 5)}, 29, SceneQuoteStateShortfall},
		{"to another buyer, enough left", "joseph", []QuoteLine{line("wheat", 5)}, 30, SceneQuoteStateActive},
		{"other goods", "", []QuoteLine{line("iron", 8)}, 25, SceneQuoteStateActive},
		// The iron of this one was never sold, so she did break that offer.
		{"a bundle with goods he did not buy, now short", "", []QuoteLine{line("wheat", 5), line("iron", 8)}, 25, SceneQuoteStateShortfall},
		{"a bundle to the carter with goods he did not buy, now short", "vstr-cart", []QuoteLine{line("wheat", 5), line("iron", 8)}, 25, SceneQuoteStateShortfall},
		// Her offer to the carter himself closes whatever is left (LLM-681).
		{"to the carter, enough left", "vstr-cart", []QuoteLine{line("wheat", 5)}, 30, SceneQuoteStateCarterSettled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := carterWorld()
			carter, tr := carterOnRoute(w)
			carter.InsideStructureID = "farm"
			liz := w.Actors["liz"]
			liz.Goods.Set("wheat", tc.held)
			w.Scenes = map[SceneID]*Scene{"s1": {ID: "s1", QuoteIDs: []QuoteID{1}}}
			w.Quotes = map[QuoteID]*SceneQuote{1: {ID: 1, SceneID: "s1", SellerID: "liz", TargetBuyer: tc.to, Lines: tc.lines, Amount: 40,
				State: SceneQuoteStateActive, ExpiresAt: carterNow.Add(10 * time.Minute)}}

			advanceCarter(w, carter, carterNow)
			w.reconcileQuoteCoverage(carterNow)

			if !tr.Legs[0].Done || carter.Goods.Count("wheat") != 25 {
				t.Fatalf("the carter holds %d wheat, want the 25 he came for", carter.Goods.Count("wheat"))
			}
			if got := w.Quotes[1].State; got != tc.want {
				t.Errorf("her offer is %q, want %q", got, tc.want)
			}
			// She is told of the sale, and of a closed offer only when it was one to him.
			var beats []string
			for _, m := range liz.Warrants {
				if r, ok := m.Reason.(CarterBoughtWarrantReason); ok {
					beats = append(beats, r.NarrationText)
				}
			}
			if len(beats) != 1 {
				t.Fatalf("she got %d beats of the sale, want 1: %q", len(beats), beats)
			}
			closed := strings.Contains(beats[0], "your offer to the carter is closed")
			if want := tc.want == SceneQuoteStateCarterSettled; closed != want {
				t.Errorf("her beat says that her offer to him is closed: %v, want %v: %q", closed, want, beats[0])
			}
		})
	}
}

// Two carters call on her in one pacing pass, with no reconcile between them. The first
// leaves her short for her offer to the second, who then buys: that offer ends as
// settled with him. Her public offer went with the first purchase.
func TestTwoCartersInOnePass(t *testing.T) {
	w := carterWorld()
	w.Actors["liz"].Goods.Set("wheat", 10)
	caller := func(id ActorID, qty int) *Actor {
		tr := &TradeErrand{Direction: TradeDirectionSell, Carter: true, Legs: []CarterLeg{
			{Buy: true, Good: "wheat", Qty: qty, Counterparty: "farm", Keeper: "liz", Unit: 1},
		}}
		a := &Actor{ID: id, DisplayName: string(id), Kind: KindNPCShared, State: StateIdle, InsideStructureID: "farm",
			Coins: 50, VisitorState: &VisitorState{Trade: tr, SpendBudget: 50}}
		projectCarterLeg(tr, a.Goods)
		w.Actors[id] = a
		return a
	}
	first, second := caller("vstr-first", 4), caller("vstr-second", 3)
	offer := func(id QuoteID, to ActorID) *SceneQuote {
		return &SceneQuote{ID: id, SceneID: "s1", SellerID: "liz", TargetBuyer: to, Lines: []QuoteLine{{ItemKind: "wheat", Qty: 7}},
			Amount: 40, State: SceneQuoteStateActive, ExpiresAt: carterNow.Add(10 * time.Minute)}
	}
	w.Scenes = map[SceneID]*Scene{"s1": {ID: "s1", QuoteIDs: []QuoteID{1, 2}}}
	w.Quotes = map[QuoteID]*SceneQuote{1: offer(1, second.ID), 2: offer(2, "")}

	advanceCarter(w, first, carterNow)
	if q := w.Quotes[1]; first.Goods.Count("wheat") != 4 || q.State != SceneQuoteStateActive || quoteStillCoverable(w, q) {
		t.Fatalf("after the first purchase (%d wheat) her offer to the second is %q, want active and short", first.Goods.Count("wheat"), q.State)
	}
	if got := w.Quotes[2].State; got != SceneQuoteStateSoldOut {
		t.Errorf("after the first purchase her public offer is %q, want sold_out", got)
	}

	advanceCarter(w, second, carterNow)
	if second.Goods.Count("wheat") != 3 {
		t.Fatalf("the second carter holds %d wheat, want 3", second.Goods.Count("wheat"))
	}
	if got := w.Quotes[1].State; got != SceneQuoteStateCarterSettled {
		t.Errorf("after his own purchase her offer to him is %q, want carter_settled", got)
	}
}

// Nothing on the shelf to buy, so no sale: her public offer is the reconcile's to judge,
// and it is one that she could not keep.
func TestCarterWhoBuysNothingClosesNoOffer(t *testing.T) {
	w := carterWorld()
	carter, _ := carterOnRoute(w)
	carter.InsideStructureID = "farm"
	w.Actors["liz"].Goods.Set("wheat", 0)
	w.Scenes = map[SceneID]*Scene{"s1": {ID: "s1", QuoteIDs: []QuoteID{1}}}
	w.Quotes = map[QuoteID]*SceneQuote{1: {ID: 1, SceneID: "s1", SellerID: "liz", Lines: []QuoteLine{{ItemKind: "wheat", Qty: 5}}, Amount: 40,
		State: SceneQuoteStateActive, ExpiresAt: carterNow.Add(10 * time.Minute)}}

	advanceCarter(w, carter, carterNow)

	if got := w.Quotes[1].State; got != SceneQuoteStateActive {
		t.Errorf("her offer is %q after a stop that bought nothing, want active", got)
	}
	w.reconcileQuoteCoverage(carterNow)
	if got := w.Quotes[1].State; got != SceneQuoteStateShortfall {
		t.Errorf("her offer is %q after the reconcile, want shortfall", got)
	}
}

func TestCarterPersonaAndRoute(t *testing.T) {
	w := carterWorld()
	tr := &TradeErrand{Direction: TradeDirectionSell, Carter: true}
	if got := visitorMerchantLabel(w, tr); got != "carter" {
		t.Errorf("label = %q, want carter", got)
	}
	vs := &VisitorState{Trade: tr}
	if got := visitorSpriteName(vs); got == FactorSpriteName || got == "" {
		t.Errorf("sprite = %q, want a trader-pool sprite, not the factor's", got)
	}
	tr.Good = "wheat"
	first := visitorSpriteName(vs)
	tr.Good = "iron"
	if second := visitorSpriteName(vs); second != first {
		t.Errorf("sprite changed with the leg's good (%q -> %q)", first, second)
	}
	legs := planCarterRoute(w, 100, 4, false, carterNow)
	desc := describeCarterRoute(w, legs)
	for _, want := range []string{"buy 25 wheat at Ellis Farm (Elizabeth Ellis) for 25", "sell 25 wheat at Mill (Joseph Scott) for 50", "sell 6 iron at Blacksmith (Ezekiel Crane) for 24"} {
		if !strings.Contains(desc, want) {
			t.Errorf("route description %q lacks %q", desc, want)
		}
	}
}

// The live first run: two iron lots for the smith became buy-sell-buy-sell, and
// on the second call at the smithy eight minutes after the first the carter
// read the business as done and walked off with four bars. A want is one call.
func TestPlanCarterRouteCallsOnEachBuyerOnce(t *testing.T) {
	w := carterWorld()
	// The iron sits on two shelves; the smith also lacks water for his nails.
	w.Actors["liz"].Goods.Set("iron", 2)
	w.Actors["joseph"].Goods.Set("iron", 4)
	w.Actors["joseph"].Goods.Set("water", 30)
	w.Recipes["water"] = &ItemRecipe{OutputItem: "water", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 1}
	ez := w.Actors["ezekiel"]
	ez.RestockPolicy.Restock = append(ez.RestockPolicy.Restock, RestockEntry{Item: "water", Source: RestockSourceBuy, Max: 10})

	legs := planCarterRoute(w, 100, 4, false, carterNow)
	var smithLegs []CarterLeg
	for i, l := range legs {
		if !l.Buy && l.Keeper == "ezekiel" {
			smithLegs = append(smithLegs, l)
			continue
		}
		// Once he has sold at the smithy, nothing on the route may take him away
		// and back: no buy for the smith after the smith's first sell leg.
		if l.Buy && len(smithLegs) > 0 && i+1 < len(legs) {
			for _, later := range legs[i+1:] {
				if !later.Buy && later.Keeper == "ezekiel" {
					t.Fatalf("the route returns to the smithy after leaving it: %+v", legs)
				}
			}
		}
	}
	if len(smithLegs) != 2 {
		t.Fatalf("smith sell legs = %+v, want one for iron and one for water (route %+v)", smithLegs, legs)
	}
	for _, l := range smithLegs {
		switch l.Good {
		case "iron":
			if l.Qty != 6 {
				t.Errorf("iron sell leg = %d bars, want the 6 off both shelves in one offer", l.Qty)
			}
		case "water":
		default:
			t.Errorf("unexpected smith sell leg %+v", l)
		}
	}
	ironBuys := 0
	for _, l := range legs {
		if l.Buy && l.Good == "iron" {
			ironBuys++
		}
	}
	if ironBuys != 2 {
		t.Errorf("iron buy legs = %d, want 2 (one per shelf): %+v", ironBuys, legs)
	}

	// The coin rule holds across the lots of one want: a smith with 8 coin can
	// pay for two bars at 4, not two from each shelf.
	ez.Coins = 8
	found := false
	for _, l := range planCarterRoute(w, 100, 4, false, carterNow) {
		if !l.Buy && l.Good == "iron" {
			found = true
			if l.Qty != 2 {
				t.Errorf("iron sell leg = %d bars to a smith with 8 coin, want 2", l.Qty)
			}
		}
	}
	if !found {
		t.Fatal("no iron sell leg planned for a smith with 8 coin")
	}
}

// The live first run planned John Ellis 89 coin of sell legs against a purse of
// 32: each want was checked against the whole purse. The purse is one purse.
func TestPlanCarterRouteCoinRuleIsPerBuyer(t *testing.T) {
	w := carterWorld()
	// Joseph wants wheat (25 on Elizabeth's shelf, ask 2 a sheaf) and, now, iron
	// (8 bars there, ask 4 a bar); 40 coin covers 20 sheaves and nothing else, or
	// fewer sheaves and some bars — never both wants in full (50 + 32).
	jo := w.Actors["joseph"]
	jo.Coins = 40
	jo.RestockPolicy.Restock = append(jo.RestockPolicy.Restock, RestockEntry{Item: "iron", Source: RestockSourceBuy, Max: 8})
	w.Actors["ezekiel"].Coins = 0 // the iron is Joseph's or nobody's

	asked, sells := 0, 0
	for _, l := range planCarterRoute(w, 100, 4, false, carterNow) {
		if !l.Buy && l.Keeper == "joseph" {
			asked += l.Price()
			sells++
		}
	}
	if sells == 0 {
		t.Fatal("no sell leg planned for Joseph at all")
	}
	if asked > 40 {
		t.Errorf("Joseph is asked %d coin across %d sell legs with 40 in his purse", asked, sells)
	}

	// A standing shortage still plans past the purse (he may pay in goods), and
	// what it asks is not there for his next want.
	w.Environment.InputShortages = []InputShortage{{KeeperID: "joseph", Item: "wheat", Days: 3}}
	jo.Coins = 10
	for _, l := range planCarterRoute(w, 100, 4, false, carterNow) {
		if l.Buy || l.Keeper != "joseph" {
			continue
		}
		switch l.Good {
		case "wheat":
			if l.Qty != 25 {
				t.Errorf("shortage wheat leg = %d, want the whole 25 — a standing shortage is not coin-bound", l.Qty)
			}
		case "iron":
			t.Errorf("iron leg %+v planned against a purse the shortage already spoke for", l)
		}
	}
}

// Two sell legs back to back at one keeper — the shape carterLegsByBuyer makes.
// The first delivery must finish only the first leg, and the second good must be
// projected with a clean Delivered, the errand still open.
func TestAdvanceCarterThroughTwoSellsAtOneKeeper(t *testing.T) {
	w := carterWorld()
	tr := &TradeErrand{Direction: TradeDirectionSell, Carter: true, Legs: []CarterLeg{
		{Good: "iron", Qty: 6, Counterparty: "smithy", Keeper: "ezekiel", Unit: 3},
		{Good: "wheat", Qty: 8, Counterparty: "smithy", Keeper: "ezekiel", Unit: 1},
	}}
	carter := &Actor{ID: "vstr-cart", DisplayName: "Asa Larkin the carter", Kind: KindNPCShared, State: StateIdle,
		InsideStructureID: "smithy", Coins: 20, Goods: GoodsOf(map[ItemKind]int{"iron": 6, "wheat": 8}),
		VisitorState: &VisitorState{Trade: tr, SpendBudget: 20}}
	w.Actors[carter.ID] = carter
	projectCarterLeg(tr, carter.Goods)
	if tr.Good != "iron" || tr.ShipmentQty != 6 {
		t.Fatalf("projection = %+v, want the iron sell", tr)
	}
	// Wheat handed over while iron is the leg credits nothing to the iron leg.
	if err := transferItem(w, carter, w.Actors["ezekiel"], "iron", 6); err != nil {
		t.Fatal(err)
	}
	advanceCarter(w, carter, carterNow)
	if !tr.Legs[0].Done || tr.Legs[1].Done || tr.Settled {
		t.Fatalf("after the iron: legs done=%v/%v settled=%v, want true/false/false", tr.Legs[0].Done, tr.Legs[1].Done, tr.Settled)
	}
	if tr.Good != "wheat" || tr.Counterparty != "smithy" || tr.Keeper != "ezekiel" || tr.ShipmentQty != 8 || tr.Delivered != 0 {
		t.Fatalf("projection after the iron = %+v, want the wheat sell at the smithy with nothing delivered", tr)
	}
	if err := transferItem(w, carter, w.Actors["ezekiel"], "wheat", 8); err != nil {
		t.Fatal(err)
	}
	advanceCarter(w, carter, carterNow)
	if !tr.Legs[1].Done || !tr.Settled {
		t.Errorf("after the wheat: leg done=%v settled=%v, want both", tr.Legs[1].Done, tr.Settled)
	}
}

// LLM-1597: the coins kept for his bed and board pay for no leg, and a leg takes none of them.
func TestSettleCarterBuyLeg_LeavesHisBedAndBoard(t *testing.T) {
	for _, tc := range []struct{ purse, wheat int }{
		{45, 25}, // as dueCarter sizes it: the lot, and 20 besides
		{30, 10}, // short for the lot: he buys what the rest covers
		{20, 0},
	} {
		w := carterWorld()
		carter, tr := carterOnRoute(w)
		carter.Coins = tc.purse
		carter.VisitorState.SpendBudget, carter.VisitorState.KeptForBoard = tc.purse, visitorBoardCoins
		carter.InsideStructureID = "farm"
		advanceCarter(w, carter, carterNow)
		if !tr.Legs[0].Done || carter.Goods.Count("wheat") != tc.wheat || carter.Coins != tc.purse-tc.wheat || carter.VisitorState.KeptForBoard != 20 {
			t.Errorf("purse %d: done=%v, %d wheat, %d coins, %d kept; want the leg done with %d wheat and 20 kept",
				tc.purse, tr.Legs[0].Done, carter.Goods.Count("wheat"), carter.Coins, carter.VisitorState.KeptForBoard, tc.wheat)
		}
	}
}

// LLM-1727: the carter's purse does not reach for everybody's goods, so the holder with the
// fewest coins sells first, both to a buyer and for what he carries away.
func TestCarterBuysFromThePoorestFirst(t *testing.T) {
	// Ezekiel wants 6 iron. Elizabeth has 8 and John has 9, and neither has a use for it.
	route := func(liz, john, purse int, band bool) (out []string) {
		w := carterWorld()
		w.Actors["liz"].Coins, w.Actors["john"].Coins = liz, john
		w.Actors["liz"].Goods = GoodsOf(map[ItemKind]int{"iron": 8, "wheat": 5})
		w.Actors["john"].Goods = GoodsOf(map[ItemKind]int{"iron": 9})
		w.Actors["joseph"].Goods.Set("wheat", 50) // he wants none
		for _, l := range planCarterRoute(w, purse, 4, band, carterNow) {
			what := "sell"
			if l.Buy {
				what = "buy"
			}
			out = append(out, fmt.Sprintf("%s %d %s %s", what, l.Qty, l.Good, l.Keeper))
		}
		return out
	}
	for _, c := range []struct {
		name             string
		liz, john, purse int
		band             bool
		want             []string
	}{
		{"John has less", 40, 2, 100, false, []string{"buy 6 iron john", "sell 6 iron ezekiel"}},
		{"Elizabeth has less", 2, 40, 100, false, []string{"buy 6 iron liz", "sell 6 iron ezekiel"}},
		{"as much as each other: by id, as before", 9, 9, 100, false, []string{"buy 6 iron john", "sell 6 iron ezekiel"}},
		{"to carry away, as much as each other: the most valuable", 9, 9, 20 + 6*3 + 4*3, true, []string{"buy 6 iron john", "sell 6 iron ezekiel", "buy 4 iron liz"}},
		// 20 of the purse are for his bed and board. John's last 3 bars go before Elizabeth's
		// 8, though hers are worth more; of hers the iron before the wheat.
		{"to carry away", 40, 2, 20 + 6*3 + 3*3 + 4*3, true, []string{"buy 6 iron john", "sell 6 iron ezekiel", "buy 3 iron john", "buy 4 iron liz"}},
		{"to carry away, all of it", 40, 2, 100, true, []string{"buy 6 iron john", "sell 6 iron ezekiel", "buy 3 iron john", "buy 8 iron liz", "buy 5 wheat liz"}},
		{"to carry away, Elizabeth has less", 2, 40, 20 + 6*3 + 2*3 + 5, true, []string{"buy 6 iron liz", "sell 6 iron ezekiel", "buy 2 iron liz", "buy 5 wheat liz"}},
	} {
		if got := route(c.liz, c.john, c.purse, c.band); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}
