package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// satiation_dishes_test.go — LLM-1317. The food list named one dish per shop,
// picked by the first bite, so hungry villagers at the Inn were shown fried meat at
// 7 coins while a cheaper, more filling porridge at 5 went unpriced or unnamed.
//
// The fixture is the live Inn of 2026-12-15 with its real catalog values: fried
// meat eases 12 at once; porridge eases 10 at once and 6 more over 12 minutes.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "hungry_at_inn_with_two_dishes",
			summary: "LLM-1317: Malcolm Reid stands in the Inn with Hannah Boggs, very hungry, 20 coins. She has porridge and " +
				"fried meat, and he has bought both from her before. The golden pins that the Inn line names BOTH dishes with " +
				"the price he knows for each, porridge first and marked as the one that keeps filling him if he stays, and that " +
				"the 'is here with you, carrying' lines carry the same prices in the same order.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return hungryAtInn(innBuyer{coins: 20, inside: true})
			},
		},
		perceptionScenario{
			name: "hungry_walking_in_sees_both_inn_dishes",
			summary: "LLM-1317: the same buyer still out in the village, who has bought fried meat from Hannah but never " +
				"porridge. No huddle, so only the walk-to list renders. The golden pins one line for the Inn with both dishes, " +
				"porridge first with 'ask the seller' and fried meat with the price he knows.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return hungryAtInn(innBuyer{coins: 20, neverBought: "porridge"})
			},
		},
		perceptionScenario{
			name: "hungry_buyer_affords_only_porridge",
			summary: "LLM-1317 means-to-pay per dish: the buyer at the Inn has 5 coins and nothing to trade. Porridge costs him " +
				"5 and fried meat 7. The golden pins that the Inn line names porridge alone, and that the co-present fried " +
				"meat line says its price is more than he has and does not tell him to offer for it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return hungryAtInn(innBuyer{coins: 5, inside: true})
			},
		},
	)
}

// innBuyer is what varies between the scenarios above.
type innBuyer struct {
	coins       int
	inside      bool         // in the Inn, talking with Hannah; else out in the village
	neverBought sim.ItemKind // a dish he has no price for
}

func innDishCatalog() map[sim.ItemKind]*sim.ItemKindDef {
	return map[sim.ItemKind]*sim.ItemKindDef{
		"porridge": {Name: "porridge", DisplayLabel: "Porridge", DisplayLabelSingular: "bowl of porridge", Category: sim.ItemCategoryFood,
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 10, DwellAmount: 1, DwellPeriodMinutes: 2, DwellTotalTicks: 6}}},
		"fried_meat": {Name: "fried_meat", DisplayLabel: "Fried Meat", DisplayLabelSingular: "fried meat", Category: sim.ItemCategoryFood,
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 12}}},
		"ale": {Name: "ale", DisplayLabel: "Ale", DisplayLabelSingular: "mug of ale", Category: sim.ItemCategoryDrink,
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 2}, {Attribute: "thirst", Immediate: 4}}},
		"cheese": {Name: "cheese", DisplayLabel: "Cheese", DisplayLabelSingular: "wedge of cheese", Category: sim.ItemCategoryFood, Capabilities: []string{"portable"},
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 8}}},
		"bread": {Name: "bread", DisplayLabel: "Bread", DisplayLabelSingular: "loaf of bread", Category: sim.ItemCategoryFood, Capabilities: []string{"portable"},
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 4}}},
		"nail": {Name: "nail", DisplayLabel: "nails", Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}},
	}
}

// paidOnce is one remembered purchase of qty units for amount coins.
func paidOnce(buyer sim.ActorID, amount, qty int, at time.Time) *sim.RingBuffer[sim.PriceObservation] {
	buf := sim.NewRingBuffer[sim.PriceObservation](4)
	buf.Push(sim.PriceObservation{BuyerID: buyer, Amount: amount, Qty: qty, Consumers: 1, At: at})
	return buf
}

func hungryAtInn(b innBuyer) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		malcolm = sim.ActorID("malcolm")
		hannah  = sim.ActorID("hannah")
		inn     = sim.StructureID("the_inn")
		huddle  = sim.HuddleID("h1")
	)
	now := 750 // 12:30
	published := time.Date(2026, 12, 15, 12, 30, 0, 0, time.UTC)
	innPos := sim.WorldPos{X: 3200, Y: 3200}
	subj := &sim.ActorSnapshot{
		Kind:          sim.KindNPCStateful,
		DisplayName:   "Malcolm Reid",
		State:         sim.StateIdle,
		Pos:           sim.TilePos{X: innPos.Tile().X - 20, Y: innPos.Tile().Y},
		Coins:         b.coins,
		Needs:         map[sim.NeedKey]int{"hunger": sim.DefaultHungerRedThreshold},
		Acquaintances: map[string]sim.Acquaintance{"Hannah Boggs": {}},
	}
	keeper := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		Pos:               innPos.Tile(),
		WorkStructureID:   inn,
		InsideStructureID: inn,
		Goods:             sim.GoodsOf(map[sim.ItemKind]int{"porridge": 9, "fried_meat": 4}),
	}
	snap := &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{malcolm: subj, hannah: keeper},
		Structures:       map[sim.StructureID]*sim.Structure{inn: plainStructure(inn, "Hannah's Inn")},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(inn): {ID: sim.VillageObjectID(inn), DisplayName: "Hannah's Inn", Pos: innPos},
		},
		ItemKinds: innDishCatalog(),
		PriceBook: map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{},
	}
	for kind, price := range map[sim.ItemKind]int{"porridge": 5, "fried_meat": 7} {
		if kind != b.neverBought {
			snap.PriceBook[sim.PriceBookKey{SellerID: hannah, Item: kind}] = paidOnce(malcolm, price, 1, published.Add(-24*time.Hour))
		}
	}
	if b.inside {
		subj.Pos = innPos.Tile()
		subj.InsideStructureID = inn
		subj.CurrentHuddleID = huddle
		keeper.CurrentHuddleID = huddle
		snap.Huddles = map[sim.HuddleID]*sim.Huddle{
			huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{malcolm: {}, hannah: {}}},
		}
	}
	return snap, malcolm, nil
}

// innLine renders the eat/drink section for the fixture after mutate and returns
// the Inn's shop line.
func innLine(t *testing.T, b innBuyer, mutate func(*sim.Snapshot)) string {
	t.Helper()
	snap, id, _ := hungryAtInn(b)
	if mutate != nil {
		mutate(snap)
	}
	var out strings.Builder
	renderSatiation(&out, buildSatiation(snap, id, snap.Actors[id]))
	var lines []string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, "- Hannah's Inn — buy ") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("want exactly one Inn line, got %d:\n%s", len(lines), out.String())
	}
	return lines[0]
}

func TestSatiationShopLine_Dishes(t *testing.T) {
	const porridge = "a bowl of porridge (a hearty meal, and it keeps filling you if you stay to finish it)"
	price := func(amount, qty int) *sim.RingBuffer[sim.PriceObservation] {
		return paidOnce("malcolm", amount, qty, time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	}
	cases := []struct {
		name   string
		buyer  innBuyer
		mutate func(*sim.Snapshot)
		want   string
	}{
		{
			name: "both dishes, bigger whole meal first", buyer: innBuyer{coins: 20},
			want: porridge + ", ~5 coins, to eat there; or a fried meat (a hearty meal), ~7 coins, to eat there (destination: the_inn)",
		},
		{
			name: "coins cover only the cheaper dish", buyer: innBuyer{coins: 5},
			want: porridge + ", ~5 coins, to eat there (destination: the_inn)",
		},
		{
			// The payment was 10 for two. 5 coins still buy one.
			name: "a price paid for several is read per unit", buyer: innBuyer{coins: 5},
			mutate: func(s *sim.Snapshot) {
				s.PriceBook[sim.PriceBookKey{SellerID: "hannah", Item: "porridge"}] = price(10, 2)
			},
			want: porridge + ", about 5 coins each, to eat there (destination: the_inn)",
		},
		{
			// The bigger meal is out of reach; the one he can pay for leads.
			name: "a dish for coins comes before one for trade", buyer: innBuyer{coins: 7},
			mutate: func(s *sim.Snapshot) {
				s.Actors["malcolm"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 5})
				s.PriceBook[sim.PriceBookKey{SellerID: "hannah", Item: "porridge"}] = price(9, 1)
			},
			want: "a fried meat (a hearty meal), ~7 coins, to eat there; or " + porridge +
				", which your coins won't cover — offer goods you carry in trade instead (use pay_with_item with pay_items), to eat there (destination: the_inn)",
		},
		{
			name: "two dishes for trade say how only once", buyer: innBuyer{coins: 0},
			mutate: func(s *sim.Snapshot) { s.Actors["malcolm"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 5}) },
			want: porridge + ", which your coins won't cover — offer goods you carry in trade instead (use pay_with_item with pay_items), to eat there; " +
				"or a fried meat (a hearty meal), which your coins won't cover either, to eat there (destination: the_inn)",
		},
		{
			name: "a dish remembered out of stock is not named beside one that is not", buyer: innBuyer{coins: 20},
			mutate: func(s *sim.Snapshot) { rememberOut(s, "porridge") },
			want:   "a fried meat (a hearty meal), ~7 coins, to eat there (destination: the_inn)",
		},
		{
			name: "everything remembered out names the best dish with the note", buyer: innBuyer{coins: 20},
			mutate: func(s *sim.Snapshot) { rememberOut(s, "porridge", "fried_meat") },
			want:   porridge + ", ~5 coins, to eat there (destination: the_inn)" + outOfStockAnnotation,
		},
		{
			// The one dish named is the best by the line's own order. The cap's meal
			// place is for a shop with something in stock.
			name: "everything remembered out keeps the dish his coins cover", buyer: innBuyer{coins: 5},
			mutate: func(s *sim.Snapshot) {
				s.Actors["malcolm"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 5})
				s.Actors["hannah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": 1, "fried_meat": 1})
				rememberOut(s, "bread", "fried_meat")
			},
			want: "a loaf of bread (a small bite), ask the seller (destination: the_inn)" + outOfStockAnnotation,
		},
		{
			// LLM-318: ale eases hunger, but it is not food.
			name: "a drink is not named as food beside real food", buyer: innBuyer{coins: 20},
			mutate: func(s *sim.Snapshot) {
				s.Actors["hannah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"ale": 9, "fried_meat": 1})
			},
			want: "a fried meat (a hearty meal), ~7 coins, to eat there (destination: the_inn)",
		},
		{
			name: "a shop with only a drink still shows", buyer: innBuyer{coins: 20},
			mutate: func(s *sim.Snapshot) { s.Actors["hannah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"ale": 9}) },
			want:   "a mug of ale (a nibble), ask the seller, to eat there (destination: the_inn)",
		},
		{
			name: "dishes are capped, the least filling dropped", buyer: innBuyer{coins: 20},
			mutate: func(s *sim.Snapshot) {
				s.Actors["hannah"].Goods.Set("bread", 3)
				s.Actors["hannah"].Goods.Set("cheese", 3)
			},
			want: porridge + ", ~5 coins, to eat there; or a fried meat (a hearty meal), ~7 coins, to eat there; " +
				"or a wedge of cheese (a good meal), ask the seller (destination: the_inn)",
		},
		{
			// Three snacks his coins cover must not push the one meal off the line.
			name: "the cap keeps a meal", buyer: innBuyer{coins: 1},
			mutate: func(s *sim.Snapshot) {
				s.Actors["malcolm"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 5})
				s.ItemKinds["carrot"] = &sim.ItemKindDef{Name: "carrot", DisplayLabel: "carrots", Category: sim.ItemCategoryFood, Capabilities: []string{"portable"},
					Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 3}}}
				s.ItemKinds["berry"] = &sim.ItemKindDef{Name: "berry", DisplayLabel: "berries", Category: sim.ItemCategoryFood, Capabilities: []string{"portable"},
					Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 2}}}
				s.Actors["hannah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": 1, "carrot": 1, "berry": 1, "fried_meat": 1})
				for _, snack := range []sim.ItemKind{"bread", "carrot", "berry"} {
					s.PriceBook[sim.PriceBookKey{SellerID: "hannah", Item: snack}] = price(1, 1)
				}
			},
			want: "a loaf of bread (a small bite), ~1 coins; or carrots (a small bite), ~1 coins; " +
				"or a fried meat (a hearty meal), which your coins won't cover — offer goods you carry in trade instead (use pay_with_item with pay_items), to eat there (destination: the_inn)",
		},
		{
			// Two keepers at the Inn with the same dish: one entry, the known price.
			name: "the same dish from two keepers is named once", buyer: innBuyer{coins: 20},
			mutate: func(s *sim.Snapshot) {
				s.Actors["abel"] = &sim.ActorSnapshot{Kind: sim.KindNPCShared, WorkStructureID: "the_inn", Goods: sim.GoodsOf(map[sim.ItemKind]int{"porridge": 2})}
			},
			want: porridge + ", ~5 coins, to eat there; or a fried meat (a hearty meal), ~7 coins, to eat there (destination: the_inn)",
		},
		{
			// One unit already covers the whole need, so the slow part adds nothing.
			name: "the slow part is not mentioned when the first bite is enough", buyer: innBuyer{coins: 20},
			mutate: func(s *sim.Snapshot) { s.Actors["malcolm"].Needs["hunger"] = 10 },
			want: "a bowl of porridge (a hearty meal — a single one would fully satisfy your hunger), ~5 coins, to eat there; " +
				"or a fried meat (a hearty meal — a single one would fully satisfy your hunger), ~7 coins, to eat there (destination: the_inn)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := strings.TrimPrefix(innLine(t, tc.buyer, tc.mutate), "- Hannah's Inn — buy "); got != tc.want {
				t.Errorf("Inn line\n got: %s\nwant: %s", got, tc.want)
			}
		})
	}
}

// rememberOut gives the buyer a fresh memory of the Inn being out of each kind.
func rememberOut(s *sim.Snapshot, kinds ...sim.ItemKind) {
	obs := map[sim.ObservedStateKey]time.Time{}
	for _, kind := range kinds {
		obs[sim.ObservedStateKey{StructureID: "the_inn", ItemKind: kind, Condition: sim.ObservedOutOfStock}] = s.PublishedAt.Add(-time.Hour)
	}
	s.Actors["malcolm"].Observed = sim.NewObservedStates(obs)
}

// TestSatiation_NoDishPayableDropsTheShop: with no coins for any dish and nothing
// to trade, the shop is not listed.
func TestSatiation_NoDishPayableDropsTheShop(t *testing.T) {
	snap, id, _ := hungryAtInn(innBuyer{coins: 4})
	if v := buildSatiation(snap, id, snap.Actors[id]); v != nil {
		t.Errorf("want no eat/drink section, got %+v", v)
	}
}

// TestSatiation_ThirstNamesEachDrink: the same line serves thirst, where a drink is
// the point and the slow part reads as drink, not food.
func TestSatiation_ThirstNamesEachDrink(t *testing.T) {
	snap, id, _ := hungryAtInn(innBuyer{coins: 20})
	snap.Actors[id].Needs = map[sim.NeedKey]int{"thirst": sim.DefaultThirstRedThreshold}
	snap.ItemKinds["ale"].Satisfies = []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 4, DwellAmount: 1, DwellPeriodMinutes: 2, DwellTotalTicks: 8}}
	snap.ItemKinds["milk"] = &sim.ItemKindDef{Name: "milk", DisplayLabel: "milk", Category: sim.ItemCategoryDrink, Capabilities: []string{"portable"},
		Satisfies: []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 6}}}
	snap.Actors["hannah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"ale": 3, "milk": 3})
	var out strings.Builder
	renderSatiation(&out, buildSatiation(snap, id, snap.Actors[id]))
	want := "- Hannah's Inn — buy a mug of ale (a sip, and it keeps easing your thirst if you stay to finish it), ask the seller, to eat there; " +
		"or milk (a drink), ask the seller (destination: the_inn)\n"
	if !strings.Contains(out.String(), want) {
		t.Errorf("want %q in:\n%s", want, out.String())
	}
}

func TestBetterSellerOfDish(t *testing.T) {
	coins5, coins7, unknown, trade := SatiationDish{costCoins: 5}, SatiationDish{costCoins: 7}, SatiationDish{}, SatiationDish{costCoins: 3, Barter: true}
	for _, tc := range []struct {
		name string
		a, b SatiationDish
		want bool
	}{
		{"coins cover it beats goods only", coins7, trade, true},
		{"a known price beats an unknown one", coins7, unknown, true},
		{"cheaper wins", coins5, coins7, true},
		{"dearer does not", coins7, coins5, false},
		{"a tie keeps the first", coins5, coins5, false},
	} {
		if got := betterSellerOfDish(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestSatiationPeerLines_GoodsForADearDish: with goods to trade, the dish the coins
// don't cover is offered for goods, after the one they do cover, even when it is
// the bigger meal.
func TestSatiationPeerLines_GoodsForADearDish(t *testing.T) {
	snap, id, _ := hungryAtInn(innBuyer{coins: 7, inside: true})
	snap.Actors[id].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 5})
	snap.PriceBook[sim.PriceBookKey{SellerID: "hannah", Item: "porridge"}] = paidOnce(id, 9, 1, snap.PublishedAt.Add(-time.Hour))
	var out strings.Builder
	renderSatiation(&out, buildSatiation(snap, id, snap.Actors[id]))
	meat := strings.Index(out.String(), "carrying Fried Meat (a hearty meal), ~7 coins — you could offer to buy it")
	porridge := strings.Index(out.String(), "~9 coins, which is more than you have to spend — you could offer goods you carry for it now")
	if meat < 0 || porridge < 0 || meat > porridge {
		t.Errorf("want fried meat for coins, then porridge for goods (at %d, %d):\n%s", meat, porridge, out.String())
	}
}

// TestSatiationMealBridge_IgnoresAPeerDishOutOfReach: a buyer holding a snack is
// told to look past it only for a meal he can get. A dish a companion carries, over
// his coins and with nothing to trade, is not one.
func TestSatiationMealBridge_IgnoresAPeerDishOutOfReach(t *testing.T) {
	for _, tc := range []struct {
		coins  int
		bridge bool
	}{{6, false}, {7, true}} {
		snap, id, _ := hungryAtInn(innBuyer{coins: tc.coins, inside: true})
		snap.Actors[id].Needs["hunger"] = 14 // felt, below red
		// An eat-here snack in hand: food, but nothing to trade.
		snap.ItemKinds["berry"] = &sim.ItemKindDef{Name: "berry", DisplayLabel: "berries", Category: sim.ItemCategoryFood,
			Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 2}}}
		snap.Actors[id].Goods = sim.GoodsOf(map[sim.ItemKind]int{"berry": 2})
		snap.Actors["hannah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"fried_meat": 4})
		v := buildSatiation(snap, id, snap.Actors[id])
		if v == nil || v.Needs[0].BridgeToMeal != tc.bridge {
			t.Errorf("with %d coins for a 7-coin dish: view %+v, want BridgeToMeal %v", tc.coins, v, tc.bridge)
		}
	}
}

// TestSatiationPeerLines_PriceAndOrder: the co-present lines name the price this
// buyer knows and follow the shop line's order. An unknown price adds nothing.
func TestSatiationPeerLines_PriceAndOrder(t *testing.T) {
	snap, id, _ := hungryAtInn(innBuyer{coins: 6, inside: true})
	delete(snap.PriceBook, sim.PriceBookKey{SellerID: "hannah", Item: "porridge"})
	var out strings.Builder
	renderSatiation(&out, buildSatiation(snap, id, snap.Actors[id]))
	porridge := strings.Index(out.String(), "carrying Porridge (a hearty meal, and it keeps filling you if you stay to finish it) — you could offer")
	meat := strings.Index(out.String(), "carrying Fried Meat (a hearty meal), ~7 coins, which is more than you have to spend.\n")
	if porridge < 0 || meat < 0 || porridge > meat {
		t.Errorf("want the unpriced porridge line, then the priced fried meat line (at %d, %d):\n%s", porridge, meat, out.String())
	}
}

// TestNeedRedirect_PassesOverADishForTheNext: the loop-break names the first dish
// at a shop that serves, not just the shop's first dish.
func TestNeedRedirect_PassesOverADishForTheNext(t *testing.T) {
	nv := SatiationNeedView{Need: "hunger", Verb: "eat", BridgeToMeal: true,
		OwnStock: []OwnStockItem{{Label: "raspberries", Magnitude: 2}},
		Vendors: []SatiationVendor{{StructureLabel: "Inn", StructureID: "inn", Dishes: []SatiationDish{
			{ItemLabel: "pie", Magnitude: 10, costCoins: 9},
			{ItemLabel: "berries", Magnitude: 2, costCoins: 1},
			{ItemLabel: "cheese", Magnitude: 8, costCoins: 3},
		}}},
	}
	if got := needRedirectFor(nv, 5); got == nil || got.ItemLabel != "cheese" || got.TargetID != "inn" {
		t.Errorf("redirect = %+v, want cheese at the inn (pie is over 5 coins, berries are a snack)", got)
	}
}
