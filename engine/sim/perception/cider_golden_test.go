package perception

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cider_golden_test.go — golden scenarios for the cider mill (LLM-1561): its keeper
// presses apples he buys into kegs, taps a keg into twenty mugs, and sells both. The
// cues under test keep that turning:
//
//   - with a customer there, a price for the mug AND a price of its own for the keg: in
//     a trial with only the mug's price on his page he sold whole kegs for 2 coins;
//   - the choice between pressing a keg and tapping one;
//   - out of apples, the way to Prudence Ward's shop;
//   - the innkeeper's own view: the mill as the place to buy cider for her guests.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "cider_keeper_with_a_customer",
			summary: "Cider mill: Reuben Winslade with 14 mugs, 28 kegs and a customer, live pricing. His wares name a price " +
				"for a mug (about 2 or 3 coins) and one for a whole keg (about 40), and both are his to sell.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderSnapshot(map[sim.ItemKind]int{"cider": 14, "cider_keg": 28, "apples": 12}, true), ciderKeeperID, nil
			},
		},
		perceptionScenario{
			name: "cider_keeper_chooses_his_work",
			summary: "Cider mill: alone, 6 mugs left, 5 kegs, 24 apples. '## Your trade' offers both batches: twenty mugs out " +
				"of a keg in about half an hour, or one more keg in about 4 hours.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderSnapshot(map[sim.ItemKind]int{"cider": 6, "cider_keg": 5, "apples": 24}, false), ciderKeeperID, nil
			},
		},
		perceptionScenario{
			name: "cider_keeper_out_of_apples",
			summary: "Cider mill: no apples, 3 kegs, a full shelf of mugs. The restocking directory names Prudence Ward's " +
				"shop for apples, and nothing tells him to press a keg he has no apples for.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderSnapshot(map[sim.ItemKind]int{"cider": 24, "cider_keg": 3}, false), ciderKeeperID, nil
			},
		},
		perceptionScenario{
			name: "innkeeper_restocks_cider_from_the_mill",
			summary: "Cider mill: Hannah Boggs at her Inn with no cider (buy entry, cap 8). Her restocking directory names " +
				"the Cider Mill, and never a keg.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderSnapshot(map[sim.ItemKind]int{"cider": 14, "cider_keg": 28}, false), "hannah", nil
			},
		},
	)
}

const (
	ciderMillID   = sim.StructureID("cider_mill")
	ciderKeeperID = sim.ActorID("reuben")
)

// The packhorse (LLM-1713): who taps cider orders a keg at the mill and it is brought.
func init() {
	scene := func(name, summary string, who sim.ActorID, change func(*sim.Snapshot)) {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{name: name, summary: summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				s := kegSnapshot()
				change(s)
				return s, who, nil
			}})
	}
	ordered := func(s *sim.Snapshot) {
		at := s.PublishedAt.Add(-time.Minute)
		s.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{42: {ID: 42, State: sim.PayLedgerStateAccepted, BuyerID: "john", SellerID: ciderKeeperID, ItemKind: sim.CiderKeg, Qty: 1, Amount: 42, CartFee: 2, CreatedAt: at, ResolvedAt: at, HuddleID: "h1"}}
		s.Orders = map[sim.OrderID]*sim.Order{42: {ID: 42, LedgerID: 42, State: sim.OrderStateReady, BuyerID: "john", SellerID: ciderKeeperID, Item: sim.CiderKeg, Qty: 1, Amount: 42, CartFee: 2,
			ConsumerIDs: []sim.ActorID{"john"}, CreatedAt: at, ReadyBy: s.LocalDateUTC, ExpiresAt: at.Add(48 * time.Hour)}}
	}
	scene("tavernkeeper_low_on_cider", "LLM-1713: John Ellis alone in the Tavern with 4 mugs and no keg. His restocking names the Cider Mill for one keg.", "john", func(s *sim.Snapshot) {
		john := s.Actors["john"]
		john.InsideStructureID, john.CurrentHuddleID = "tavern", ""
		s.Huddles = nil
	})
	scene("tavernkeeper_orders_a_keg", "LLM-1713: John at the mill with Reuben. One way to buy: a keg, brought by the packhorse, coins alone, 2 of them for it.", "john", func(*sim.Snapshot) {})
	scene("tavernkeeper_has_a_keg_coming", "LLM-1713: his keg is paid for. He reads what brings it and where, and is not sent for another.", "john", ordered)
	scene("tavernkeeper_has_a_keg_to_tap", "LLM-1713: the keg is there and the mugs are nearly out. '## Your trade' offers twenty mugs out of it.", "john", func(s *sim.Snapshot) {
		john := s.Actors["john"]
		john.InsideStructureID, john.CurrentHuddleID = "tavern", ""
		john.Goods.Set(sim.CiderKeg, 1)
		s.Huddles = nil
	})
	scene("tavernkeeper_taps_his_last_keg", "LLM-1713: he is tapping the keg that Reuben has just brought, and Reuben still stands there. Twenty mugs are on their way, so nothing asks him for another keg (live: Hannah Boggs bought a second one in that minute).", "john", func(s *sim.Snapshot) {
		john := s.Actors["john"]
		john.InsideStructureID, s.Actors[ciderKeeperID].InsideStructureID = "tavern", "tavern"
		john.ProductionItem, john.ProductionRemainingSeconds, john.ProductionTotalSeconds = "cider", 1700, 1800
	})
	scene("cider_keeper_has_a_keg_ordered", "LLM-1713: Reuben has sold John a keg. He reads that the packhorse takes it, with nothing to hand over.", ciderKeeperID, ordered)
	scene("keeper_of_both_a_packhorse_and_an_ox_cart", "LLM-1713: one yard with both. Each load is named with what brings it.", ciderKeeperID, func(s *sim.Snapshot) {
		ordered(s)
		s.Environment.Carts["ox-cart"] = &sim.Cart{ID: "ox-cart", Kind: sim.CartKindOx, Owner: ciderKeeperID, Facing: "west"}
		s.ItemKinds["firewood"] = &sim.ItemKindDef{Name: "firewood", DisplayLabel: "Firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "bundles of firewood", Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}, CarryMax: 5}
		s.Actors[ciderKeeperID].Goods.Set("firewood", 20)
		wood := *s.Orders[42]
		wood.ID, wood.LedgerID, wood.Item, wood.Qty, wood.Amount = 43, 43, "firewood", 10, 8
		s.Orders[43] = &wood
	})
	scene("cider_keepers_daughter_leads_the_packhorse", "LLM-1713: Jerusha has set down the Tavern's keg. She reads what comes next, of a horse and cider and not of a cart and wood.", "jerusha", func(s *sim.Snapshot) {
		s.Actors["jerusha"].CartRound = &sim.CartRoundView{Pack: true, Brought: "1 keg of cider at the Tavern", Next: []string{"the Inn"}}
	})
}

// kegSnapshot is the mill at 10:00 with its packhorse, and John Ellis in it, who taps cider at
// the Tavern and is down to 4 mugs.
func kegSnapshot() *sim.Snapshot {
	s := ciderSnapshot(map[sim.ItemKind]int{"cider": 14, "cider_keg": 28, "apples": 12}, true)
	s.LocalDateUTC = time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	s.Environment.Carts = map[sim.CartID]*sim.Cart{"packhorse": {ID: "packhorse", Kind: sim.CartKindPack, Owner: ciderKeeperID, Facing: "west", Home: &sim.CartStand{Facing: "west"}}}
	s.ItemKinds[sim.CiderKeg].CarryMax = 1
	john := s.Actors["lewis"]
	delete(s.Actors, "lewis")
	s.Actors["john"] = john
	john.DisplayName, john.Role, john.WorkStructureID, john.Coins = "John Ellis", "tavernkeeper", "tavern", 208
	john.Goods = sim.GoodsOf(map[sim.ItemKind]int{"cider": 4})
	john.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "cider", Source: sim.RestockSourceProduce, Max: 25}, {Item: sim.CiderKeg, Source: sim.RestockSourceBuy, Max: 1}}}
	john.Acquaintances = map[string]sim.Acquaintance{"Reuben Winslade": {}}
	s.Actors[ciderKeeperID].Acquaintances = map[string]sim.Acquaintance{"John Ellis": {}}
	s.Structures["tavern"] = plainStructure("tavern", "Tavern")
	s.VillageObjects["tavern"] = &sim.VillageObject{ID: "tavern", Pos: sim.WorldPos{X: 1640, Y: 640}, Tags: []string{sim.TagBusiness}, OwnerActorID: "john"}
	s.Huddles = map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{ciderKeeperID: {}, "john": {}}, StartedAt: s.PublishedAt.Add(-5 * time.Minute)}}
	s.Actors["jerusha"] = &sim.ActorSnapshot{Kind: sim.KindNPCStateful, DisplayName: "Jerusha Winslade", State: sim.StateIdle, Needs: map[sim.NeedKey]int{}, Coins: 6}
	return s
}

func TestGoldensKegs(t *testing.T) {
	for name, tc := range map[string]struct{ says, never []string }{
		"tavernkeeper_low_on_cider":                  {[]string{"## Restocking", "Cider Mill", "room for 1 more at the most"}, []string{"ox cart"}},
		"tavernkeeper_orders_a_keg":                  {[]string{"To have it brought to your business by the packhorse", "a qty of 1, and coins alone (amount), 2 of them for the packhorse"}, []string{"ox cart", "carry it off yourself", "You carry all you can"}},
		"tavernkeeper_has_a_keg_coming":              {[]string{"the packhorse brings it to the Tavern"}, []string{"## Restocking", "ox cart", "at 4 in the afternoon"}},
		"tavernkeeper_has_a_keg_to_tap":              {[]string{"## Your trade"}, []string{"## Restocking"}},
		"tavernkeeper_taps_his_last_keg":             {nil, []string{"## Restocking", "## Keeping up production", "pay_with_item with seller"}},
		"cider_keeper_has_a_keg_ordered":             {[]string{"## The packhorse", "1 keg of cider for John Ellis, paid for: the packhorse takes it to the Tavern"}, []string{"ox cart", "## Orders to deliver"}},
		"keeper_of_both_a_packhorse_and_an_ox_cart":  {[]string{"## The ox cart\n- 10 bundles of firewood for John Ellis, paid for: the cart takes it", "- 1 keg of cider for John Ellis, paid for: the packhorse takes it"}, nil},
		"cider_keepers_daughter_leads_the_packhorse": {[]string{"## Your round with the packhorse", "You have just set down 1 keg of cider at the Tavern. The rest is for the Inn, and then you bring the horse home."}, []string{"oxen", "cart", "wood"}},
	} {
		i := slices.IndexFunc(perceptionScenarios, func(sc perceptionScenario) bool { return sc.name == name })
		if i < 0 {
			t.Errorf("no scenario %s", name)
			continue
		}
		page := renderScenario(perceptionScenarios[i])
		for _, want := range tc.says {
			if !strings.Contains(page, want) {
				t.Errorf("%s does not say %q:\n%s", name, want, page)
			}
		}
		for _, no := range tc.never {
			if strings.Contains(page, no) {
				t.Errorf("%s says %q:\n%s", name, no, page)
			}
		}
	}
}

// ciderSnapshot is the village at 10:00 with live pricing: Reuben Winslade at the mill
// with inv, Prudence Ward at her shop with apples, Hannah Boggs at the Inn, and, when
// custom, Lewis Walker come in to him. The recipes are those of LLM-1561b-cider-goods.
func ciderSnapshot(inv map[sim.ItemKind]int, custom bool) *sim.Snapshot {
	start, end := 360, 1080
	now := 600
	published := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	keeper := func(name, role string, at sim.StructureID, policy ...sim.RestockEntry) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle,
			WorkStructureID: at, InsideStructureID: at, ScheduleStartMin: &start, ScheduleEndMin: &end,
			Coins: 30, Needs: map[sim.NeedKey]int{},
			BusinessownerState: &sim.BusinessownerState{Flavor: "reserved"},
			RestockPolicy:      &sim.RestockPolicy{Restock: policy},
		}
	}
	reuben := keeper("Reuben Winslade", "cider maker", ciderMillID,
		sim.RestockEntry{Item: "cider", Source: sim.RestockSourceProduce, Max: 30},
		sim.RestockEntry{Item: "cider_keg", Source: sim.RestockSourceProduce, Max: 45},
		sim.RestockEntry{Item: "apples", Source: sim.RestockSourceBuy, Max: 40})
	reuben.Goods = sim.GoodsOf(inv)
	prudence := keeper("Prudence Ward", "herbalist", "apothecary", sim.RestockEntry{Item: "apples", Source: sim.RestockSourceForage, Max: 40})
	prudence.Goods.Set("apples", 31)
	hannah := keeper("Hannah Boggs", "innkeeper", "inn", sim.RestockEntry{Item: "cider", Source: sim.RestockSourceBuy, Max: 8})
	lewis := keeper("Lewis Walker", "wright", "workshop")

	vobjs, structs := distributorObjects()
	for id, name := range map[sim.StructureID]string{ciderMillID: "Cider Mill", "apothecary": "PW Apothecary", "inn": "The Inn", "workshop": "The Workshop"} {
		vobjs[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id), Pos: sim.WorldPos{X: 640, Y: 640}, Tags: []string{sim.TagBusiness}}
		structs[id] = plainStructure(id, name)
	}
	vobjs[sim.VillageObjectID(ciderMillID)].OwnerActorID = ciderKeeperID
	vobjs[sim.VillageObjectID(ciderMillID)].Tags = []string{sim.TagBusiness, sim.TagCiderMill}
	snap := &sim.Snapshot{
		PublishedAt: published, LocalMinuteOfDay: &now, NeedThresholds: sim.NeedThresholds{},
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{ciderKeeperID: reuben, "prudence": prudence, "hannah": hannah, "lewis": lewis},
		Structures:     structs,
		VillageObjects: vobjs,
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"cider": {Name: "cider", DisplayLabel: "Cider", DisplayLabelSingular: "mug of cider", DisplayLabelPlural: "mugs of cider",
				Category: sim.ItemCategoryDrink, Capabilities: []string{"portable"},
				Satisfies: []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 6}, {Attribute: "hunger", Immediate: 2}}},
			"cider_keg": {Name: "cider_keg", DisplayLabel: "Keg of cider", DisplayLabelSingular: "keg of cider", DisplayLabelPlural: "kegs of cider",
				Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}},
			"apples": {Name: "apples", DisplayLabel: "Apples", DisplayLabelSingular: "apple", DisplayLabelPlural: "apples",
				Category: sim.ItemCategoryFood, Capabilities: []string{"portable"}, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 2}}},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"cider": {OutputItem: "cider", OutputQty: 20, RateQty: 40, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3,
				Inputs: []sim.RecipeInput{{Item: "cider_keg", Qty: 1}}},
			"cider_keg": {OutputItem: "cider_keg", OutputQty: 1, RateQty: 1, RatePerHours: 4, WholesalePrice: 36, RetailPrice: 44,
				Inputs: []sim.RecipeInput{{Item: "apples", Qty: 10}}},
			"apples": {OutputItem: "apples", OutputQty: 1, RateQty: 3, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
		},
		RestockReorderPct: 25,
		PricingAssist:     sim.PricingAssistLive,
		Environment: sim.WorldEnvironment{MarketPrices: map[sim.ItemKind]sim.MarketPrice{
			"cider":     {Price: 2.4, Movement: sim.MarketMovementSteady, UpdatedAt: published},
			"cider_keg": {Price: 40, Rule: "pin", Movement: sim.MarketMovementSlow, UpdatedAt: published},
			"apples":    {Price: 1.4, Movement: sim.MarketMovementSteady, UpdatedAt: published},
		}},
	}
	if custom {
		reuben.CurrentHuddleID, lewis.CurrentHuddleID = "h1", "h1"
		lewis.InsideStructureID = ciderMillID
		snap.Huddles = map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{ciderKeeperID: {}, "lewis": {}}}}
	}
	return snap
}

// TestGoldensCiderLoopCues pins what each scene must and must not say.
func TestGoldensCiderLoopCues(t *testing.T) {
	scene := func(name string) string {
		for _, sc := range perceptionScenarios {
			if sc.name == name {
				return renderScenario(sc)
			}
		}
		t.Fatalf("no scenario %q", name)
		return ""
	}

	custom := scene("cider_keeper_with_a_customer")
	wares := promptSection(custom, "## What your wares fetch")
	for _, want := range []string{"\n- Cider: the village price is about 2 coins each", "\n- Keg of cider: the village price is about 40 coins each"} {
		if !strings.Contains(wares, want) {
			t.Errorf("with a customer: his wares do not say %q:\n%s", want, custom)
		}
	}
	if strings.Contains(wares, "(a loss") {
		t.Errorf("with a customer: a mug at its price reads as a loss:\n%s", wares)
	}

	work := promptSection(scene("cider_keeper_chooses_his_work"), "## Your trade")
	for _, want := range []string{"20 more", "30 minutes", "4 hours", "you have the makings"} {
		if !strings.Contains(work, want) {
			t.Errorf("choosing his work: missing %q:\n%s", want, work)
		}
	}

	bare := scene("cider_keeper_out_of_apples")
	if route := restockRoute(restockingSection(bare), "Apples"); !strings.Contains(route, "destination: apothecary") {
		t.Errorf("out of apples: not sent to Prudence Ward (route %q):\n%s", route, bare)
	}

	inn := restockingSection(scene("innkeeper_restocks_cider_from_the_mill"))
	if route := restockRoute(inn, "Cider"); !strings.Contains(route, "destination: cider_mill") {
		t.Errorf("the innkeeper is not sent to the mill for cider (route %q):\n%s", route, inn)
	}
	if strings.Contains(strings.ToLower(inn), "keg") {
		t.Errorf("the innkeeper is told of kegs:\n%s", inn)
	}
}
