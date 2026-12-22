package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// buyer_spare_stock_test.go — LLM-1424: a buyer reads how many the seller can spare. The
// units he owes other buyers or keeps for his own use are not counted, and the buyer is
// not told why. What the buyer has on order himself, he may be told.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "farm_owner_at_smith_only_shovel_is_owed",
			summary: "LLM-1424: Elizabeth needs 3 shovels for the farm's upkeep and is with Ezekiel at the forge. He has 1 " +
				"shovel, and Moses has paid for it. The golden pins 'has no shovels to spare just now, but makes more to " +
				"order' with the pay_with_item call for an order, in place of 'can spare only 1 just now, so buy what he " +
				"has'. Moses is not named: that the shovel is his is Ezekiel's to tell.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, elizabeth := farmOwnerAtSmith(1)
				oweShovels(snap, "moses", 1)
				return snap, elizabeth, nil
			},
		},
		perceptionScenario{
			name: "shopkeeper_at_ironmaster_whose_only_bar_is_his",
			summary: "LLM-1424, live 2026-12-18: Josiah is at the Bloomery with Malcolm, who has 1 bar of iron. It is the bar " +
				"Josiah ordered and paid for. He read 'Malcolm Reid can spare only 1 just now, so buy what he has' and " +
				"offered 5 more coins for his own bar, twice in one day. The golden pins the hold-off that names his order, " +
				"and the order itself in '## Orders you're waiting on'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return shopkeeperAtIronmaster(1, 1)
			},
		},
	)
}

var spareStockNow = time.Date(2026, 12, 18, 15, 44, 0, 0, time.UTC)

// farmOwnerAtSmith is farm_owner_owes_upkeep_seller_low_stock with the smith's recipe, so
// a shovel is his to make to order.
func farmOwnerAtSmith(shovels int) (*sim.Snapshot, sim.ActorID) {
	snap, elizabeth, _ := farmOwnerOwesUpkeepSellerLowStock()
	snap.PublishedAt = spareStockNow
	snap.Actors["ezekiel"].Inventory[sim.ShovelItemKind] = shovels
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{"smith_huddle": {ID: "smith_huddle", Members: map[sim.ActorID]struct{}{elizabeth: {}, "ezekiel": {}}}}
	snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{
		"shovel": {Name: "shovel", DisplayLabel: "Shovel", DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels", Category: sim.ItemCategory("tool")},
	}
	snap.Recipes = map[sim.ItemKind]*sim.ItemRecipe{
		"shovel": {OutputItem: "shovel", OutputQty: 1, RateQty: 1, RatePerHours: 4, WholesalePrice: 6, RetailPrice: 12},
	}
	return snap, elizabeth
}

// oweShovels opens a paid order for qty of the smith's shovels.
func oweShovels(snap *sim.Snapshot, buyer sim.ActorID, qty int) {
	if qty > 0 {
		snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("ezekiel", buyer, "shovel", qty)}
	}
}

func paidOrder(seller, buyer sim.ActorID, item sim.ItemKind, qty int) *sim.Order {
	return &sim.Order{
		ID: 7, State: sim.OrderStateReady, SellerID: seller, BuyerID: buyer, Item: item, Qty: qty, Amount: 5 * qty,
		ConsumerIDs: []sim.ActorID{buyer},
		CreatedAt:   spareStockNow.Add(-90 * time.Minute), ExpiresAt: spareStockNow.Add(6 * time.Hour),
	}
}

// shopkeeperAtIronmaster is the Bloomery with Malcolm at his furnace and Josiah, whose
// shop is out of iron. Malcolm holds held bars and owes Josiah owed of them.
func shopkeeperAtIronmaster(held, owed int) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const josiah, malcolm = sim.ActorID("josiah"), sim.ActorID("malcolm")
	minute := 644 // 10:44
	snap := &sim.Snapshot{
		PublishedAt: spareStockNow, LocalMinuteOfDay: &minute, RestockReorderPct: 25,
		LocalDateUTC: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC),
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			josiah: {
				Kind: sim.KindNPCStateful, DisplayName: "Josiah Thorne", Role: "shopkeeper", State: sim.StateIdle, Coins: 120,
				WorkStructureID: "general_store", InsideStructureID: "bloomery", CurrentHuddleID: "h",
				Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{},
				RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "iron", Source: sim.RestockSourceBuy, Max: 20}}},
				Acquaintances: map[string]sim.Acquaintance{"Malcolm Reid": {}},
			},
			malcolm: {
				Kind: sim.KindNPCStateful, DisplayName: "Malcolm Reid", Role: "ironmaster", State: sim.StateIdle,
				WorkStructureID: "bloomery", InsideStructureID: "bloomery", CurrentHuddleID: "h",
				Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{"iron": held},
				RestockPolicy: producePolicy("iron", 10),
				Acquaintances: map[string]sim.Acquaintance{"Josiah Thorne": {}},
			},
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{"h": {ID: "h", Members: map[sim.ActorID]struct{}{josiah: {}, malcolm: {}}}},
		Structures: map[sim.StructureID]*sim.Structure{
			"general_store": plainStructure("general_store", "General Store"),
			"bloomery":      plainStructure("bloomery", "Bloomery"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"iron": {Name: "iron", DisplayLabel: "bar iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron", Category: sim.ItemCategoryMaterial},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"iron": {OutputItem: "iron", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 5, RetailPrice: 6},
		},
	}
	if owed > 0 {
		snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder(malcolm, josiah, "iron", owed)}
	}
	return snap, josiah, nil
}

func upkeepSection(snap *sim.Snapshot, buyer sim.ActorID) string {
	return promptSection(combinedPrompt(Render(Build(snap, buyer, nil), DefaultRenderConfig())), "## Farm upkeep")
}

const orderShovelsLine = "You need 3 fresh shovels to set the farm right for the season. Ezekiel Crane is here with you and has no shovels to spare just now, but makes more to order. " +
	`You can place an order — call pay_with_item with seller "Ezekiel Crane", item "shovel", the qty you need, a payment in coins (amount), with consume_now false, and your handoff line in say. ` +
	"Do not speak first: speaking ends your turn, and the offer would never be made. If they take the order, they hand it over once it is made."

// TestCoPresentBuy_SpareCount walks what a buyer in front of the smith reads, by how many
// he holds, owes and keeps.
func TestCoPresentBuy_SpareCount(t *testing.T) {
	for _, tc := range []struct {
		name             string
		held, owed, kept int
		makes            bool
		want, not        string
	}{
		{"owes none", 12, 0, 0, true, "sells shovels. Buy it now", "to spare"},
		{"owes none, short of what she needs", 1, 0, 0, true, "Ezekiel Crane can spare only 1 just now, so buy what he has", "to order"},
		{"owes some", 3, 1, 0, true, "Ezekiel Crane can spare only 2 just now, so buy what he has", "to order"},
		{"owes all", 1, 1, 0, true, orderShovelsLine, "Buy it now"},
		{"owes more than he holds", 1, 4, 0, true, orderShovelsLine, "Buy it now"},
		{"keeps some for his own use", 3, 0, 1, true, "Ezekiel Crane can spare only 2 just now", "to order"},
		{"keeps all for his own use", 1, 0, 1, true, orderShovelsLine, "Buy it now"},
		// He is not named: he has none to sell, now or later.
		{"owes all, not his to make", 1, 1, 0, false, "Buy 3 fresh shovels from the blacksmith", "Ezekiel"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, elizabeth := farmOwnerAtSmith(tc.held)
			smith := snap.Actors["ezekiel"]
			oweShovels(snap, "moses", tc.owed)
			smith.FarmUpkeepReserve = tc.kept
			if !tc.makes {
				delete(snap.Recipes, "shovel")
			}
			got := upkeepSection(snap, elizabeth)
			if !strings.Contains(got, tc.want) || strings.Contains(got, tc.not) {
				t.Errorf("want %q and not %q in:\n%s", tc.want, tc.not, got)
			}
			// She may not learn from the prompt who the others are for, or that they are owed.
			for _, told := range []string{"owed", "order for", "own use", "moses"} {
				if strings.Contains(got, told) {
					t.Errorf("the line tells her why (%q):\n%s", told, got)
				}
			}
		})
	}
}

// TestCoPresentBuy_NoneToSpareHoldsOff: an order needs coin and a seller who has not said
// no twice, and a buyer whose own order is waiting is not sent to pay for it again.
func TestCoPresentBuy_NoneToSpareHoldsOff(t *testing.T) {
	iron := func(snap *sim.Snapshot, buyer sim.ActorID) string {
		return promptSection(combinedPrompt(Render(Build(snap, buyer, nil), DefaultRenderConfig())), "## Restocking")
	}
	t.Run("his own order", func(t *testing.T) {
		snap, josiah, _ := shopkeeperAtIronmaster(1, 1)
		got := iron(snap, josiah)
		if !strings.Contains(got, "Malcolm Reid is here with you and has no bar iron to spare just now beyond what you have already ordered. Your order is still to be handed over — do not pay for it again.") ||
			strings.Contains(got, "pay_with_item") {
			t.Errorf("he is not told the bar is his own:\n%s", got)
		}
		// The units owed to him are not hidden from him: the order line names them.
		out := combinedPrompt(Render(Build(snap, josiah, nil), DefaultRenderConfig()))
		if !strings.Contains(promptSection(out, "## Orders you're waiting on"), "Malcolm Reid owes you 1 bar of iron") {
			t.Errorf("his order is not in the prompt:\n%s", out)
		}
	})
	t.Run("his own order, and more on the shelf", func(t *testing.T) {
		snap, josiah, _ := shopkeeperAtIronmaster(3, 1)
		if got := iron(snap, josiah); !strings.Contains(got, "Malcolm Reid can spare only 2 just now") {
			t.Errorf("the 2 free bars are not offered:\n%s", got)
		}
	})
	t.Run("no coin", func(t *testing.T) {
		snap, elizabeth := farmOwnerAtSmith(1)
		oweShovels(snap, "moses", 1)
		buyer := snap.Actors[elizabeth]
		buyer.Coins = 0
		buyer.Inventory["shovel"] = 0
		if _, block := classifyCoPresentBuy(snap, elizabeth, buyer, "ezekiel", "shovel"); block != copresentBuyBlockedCoin {
			t.Errorf("block = %v, want the coin hold-off: an order is paid in coin", block)
		}
	})
	t.Run("two refusals", func(t *testing.T) {
		snap, elizabeth, _ := farmOwnerStandoffDeclinedShovels()
		withRecipe, _ := farmOwnerAtSmith(1)
		snap.Recipes, snap.ItemKinds = withRecipe.Recipes, withRecipe.ItemKinds
		snap.Actors["ezekiel"].Inventory["shovel"] = 1
		oweShovels(snap, "moses", 1)
		if _, block := classifyCoPresentBuy(snap, elizabeth, snap.Actors[elizabeth], "ezekiel", "shovel"); block != copresentBuyBlockedTerms {
			t.Errorf("block = %v, want the terms hold-off", block)
		}
	})
}

// TestWalkToSuppliers_SpareStock: a shop with none to spare stays on the "buy from" list
// when its keeper makes the good, and drops off while he does not.
func TestWalkToSuppliers_SpareStock(t *testing.T) {
	for _, tc := range []struct {
		name       string
		held, owed int
		worn       bool
		source     sim.RestockSource
		listed     bool
	}{
		{"maker, owes none", 2, 0, false, sim.RestockSourceProduce, true},
		{"maker, owes some", 2, 1, false, sim.RestockSourceProduce, true},
		{"maker, owes all", 1, 1, false, sim.RestockSourceProduce, true},
		{"maker, wears his only one", 1, 0, true, sim.RestockSourceProduce, true},
		{"gatherer, owes none", 2, 0, false, sim.RestockSourceForage, true},
		{"gatherer, owes some", 2, 1, false, sim.RestockSourceForage, true},
		{"gatherer, owes all", 1, 1, false, sim.RestockSourceForage, false},
		{"gatherer, wears his only one", 1, 0, true, sim.RestockSourceForage, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, josiah, _ := shopkeeperAtIronmaster(tc.held, 0)
			if tc.owed > 0 {
				snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("malcolm", "lewis", "iron", tc.owed)}
			}
			if tc.worn {
				snap.ItemKinds["iron"].WearMinutes = 600
			}
			malcolm := snap.Actors["malcolm"]
			malcolm.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "iron", Source: tc.source, Max: 10}}}
			buyer := snap.Actors[josiah]
			vendors, _ := findItemVendors(snap, josiah, buyer, "iron")
			if got := len(vendors) == 1; got != tc.listed {
				t.Errorf("named as a place to buy = %v, want %v", got, tc.listed)
			}
			if name, _ := coPresentSellerForItem(snap, josiah, buyer, "iron"); (name != "") != tc.listed {
				t.Errorf("named as a seller here = %q, want named = %v", name, tc.listed)
			}
		})
	}
	t.Run("one with some to spare is named before a maker without", func(t *testing.T) {
		snap, josiah, _ := shopkeeperAtIronmaster(1, 0)
		snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("malcolm", "lewis", "iron", 1)}
		other := *snap.Actors["malcolm"]
		other.DisplayName = "Zebulon Fry"
		snap.Actors["zebulon"] = &other
		if name, _ := coPresentSellerForItem(snap, josiah, snap.Actors[josiah], "iron"); name != "Zebulon Fry" {
			t.Errorf("named %q, want the one who has a bar to spare", name)
		}
	})
}

// TestHungerLines_SpareStock: the shop lines and the line for someone at her side name only
// food that can be spared. An order feeds nobody tonight, so a maker gets no pass here.
func TestHungerLines_SpareStock(t *testing.T) {
	const forThePot = 2 * sim.RestockInputBatchBuffer // 2 to a pot
	for _, tc := range []struct {
		name       string
		held, owed int
		pot        bool // the keeper cooks stew from carrots, and keeps some back for it
		listed     bool
	}{
		{"owes none", 2, 0, false, true},
		{"owes some", 2, 1, false, true},
		{"owes all", 2, 2, false, false},
		{"keeps some for the pot", forThePot + 1, 0, true, true},
		{"keeps all for the pot", forThePot, 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := &sim.Snapshot{
				PublishedAt: spareStockNow,
				Actors: map[sim.ActorID]*sim.ActorSnapshot{
					"john":  {Kind: sim.KindNPCStateful, DisplayName: "John Ellis", WorkStructureID: "tavern", CurrentHuddleID: "h", Inventory: map[sim.ItemKind]int{"carrots": tc.held}},
					"lewis": {Kind: sim.KindNPCStateful, DisplayName: "Lewis Walker", CurrentHuddleID: "h", Coins: 20, Inventory: map[sim.ItemKind]int{}},
				},
				Huddles:    map[sim.HuddleID]*sim.Huddle{"h": {ID: "h", Members: map[sim.ActorID]struct{}{"john": {}, "lewis": {}}}},
				Structures: map[sim.StructureID]*sim.Structure{"tavern": plainStructure("tavern", "Tavern")},
				ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
					"carrots": {Name: "carrots", DisplayLabel: "Carrots", DisplayLabelSingular: "carrot", Category: sim.ItemCategoryFood, Capabilities: []string{"portable"}, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 3}}},
					"stew":    {Name: "stew", DisplayLabel: "Stew", Category: sim.ItemCategoryFood},
				},
				// He makes carrots too, so that "made to order" is open to him.
				Recipes: map[sim.ItemKind]*sim.ItemRecipe{
					"stew":    {OutputItem: "stew", OutputQty: 1, RateQty: 1, RatePerHours: 1, Inputs: []sim.RecipeInput{{Item: "carrots", Qty: 2}}},
					"carrots": {OutputItem: "carrots", OutputQty: 1, RateQty: 1, RatePerHours: 1},
				},
			}
			if tc.pot {
				snap.Actors["john"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
					{Item: "stew", Source: sim.RestockSourceProduce, Max: 10}, {Item: "carrots", Source: sim.RestockSourceBuy, Max: 12},
				}}
			} else {
				snap.Actors["john"].RestockPolicy = producePolicy("carrots", 10)
			}
			if tc.owed > 0 {
				snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("john", "hannah", "carrots", tc.owed)}
			}
			if got := len(findVendorConsumables(snap, "lewis", "hunger", "ask the seller")) == 1; got != tc.listed {
				t.Errorf("named at the Tavern = %v, want %v", got, tc.listed)
			}
			if got := len(gatherCoPresentPeerOffers(snap, "lewis", snap.Actors["lewis"], "hunger")) == 1; got != tc.listed {
				t.Errorf("named as John's, who is beside him = %v, want %v", got, tc.listed)
			}
		})
	}
}

// TestWarmGarmentVendors_SpareStock: the coat on a keeper's own back is not for sale.
func TestWarmGarmentVendors_SpareStock(t *testing.T) {
	for _, tc := range []struct {
		name       string
		held, owed int
		stock      bool // a trader, whose coats are all wares
		listed     bool
	}{
		{"wears his only one", 1, 0, false, false},
		{"wears one, has another", 2, 0, false, true},
		{"wears one, owes the other", 2, 1, false, false},
		{"trader, owes none", 1, 0, true, true},
		{"trader, owes all", 1, 1, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := warmVendorCatalog()
			catalog["coat"].WearMinutes = 600
			keeper := &sim.ActorSnapshot{Kind: sim.KindNPCStateful, WorkStructureID: "shop", Inventory: map[sim.ItemKind]int{"coat": tc.held}}
			if tc.stock {
				keeper.VisitorState = &sim.VisitorState{Trade: &sim.TradeErrand{}}
			}
			snap := &sim.Snapshot{
				ItemKinds:  catalog,
				Structures: map[sim.StructureID]*sim.Structure{"shop": plainStructure("shop", "General Store")},
				Actors:     map[sim.ActorID]*sim.ActorSnapshot{"keeper": keeper},
			}
			if tc.owed > 0 {
				snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("keeper", "lewis", "coat", tc.owed)}
			}
			if got := len(findWarmGarmentVendors(snap)) == 1; got != tc.listed {
				t.Errorf("named as a seller of coats = %v, want %v", got, tc.listed)
			}
		})
	}
}

// TestSettledOffer_SpareStock: after a failed purchase the buyer reads the spare count, so
// he does not come back for exactly the units the seller keeps (live 2026-12-19, the
// Tavern's last 2 sacks of salt).
func TestSettledOffer_SpareStock(t *testing.T) {
	t.Run("for two people, counts what both would get", func(t *testing.T) {
		snap, elizabeth := farmOwnerAtSmith(3)
		oweShovels(snap, "moses", 1)
		e := &sim.PayLedgerEntry{
			ID: 9, BuyerID: elizabeth, SellerID: "ezekiel", ItemKind: "shovel", Qty: 2, Amount: 24,
			ConsumerIDs: []sim.ActorID{elizabeth, "moses"},
			State:       sim.PayLedgerStateDeclined, ResolvedAt: spareStockNow.Add(-30 * time.Second),
		}
		snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{9: e}
		const want = "didn't go through — they have only 2 shovels to spare, so it's closed"
		if out := combinedPrompt(Render(Build(snap, elizabeth, nil), DefaultRenderConfig())); !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, promptSection(out, "## Recently settled offers"))
		}
		e.Lines, e.ItemKind, e.Qty = []sim.QuoteLine{{ItemKind: "shovel", Qty: 2}}, "", 0
		if out := combinedPrompt(Render(Build(snap, elizabeth, nil), DefaultRenderConfig())); !strings.Contains(out, want) {
			t.Errorf("several goods: want %q in:\n%s", want, promptSection(out, "## Recently settled offers"))
		}
	})
	for _, tc := range []struct {
		name             string
		held, owed, kept int
		asked            int
		want             string
	}{
		{"holds none", 0, 0, 0, 2, "they hold no shovels, so it's closed; stop waiting on it"},
		{"owes none, holds too few", 1, 0, 0, 2, "they hold only 1 shovel, so it's closed; stop waiting on it"},
		{"owes none, holds enough", 2, 0, 0, 2, "it's closed, so stop waiting on it"},
		{"owes some, spares enough", 3, 1, 0, 2, "it's closed, so stop waiting on it"},
		{"owes some", 3, 2, 0, 2, "they have only 1 shovel to spare, so it's closed; stop waiting on it"},
		{"owes all", 2, 2, 0, 2, "they have no shovels to spare, so it's closed; stop waiting on it"},
		{"keeps some", 2, 0, 1, 2, "they have only 1 shovel to spare, so it's closed; stop waiting on it"},
		{"keeps all", 2, 0, 2, 2, "they have no shovels to spare, so it's closed; stop waiting on it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, elizabeth := farmOwnerAtSmith(tc.held)
			oweShovels(snap, "moses", tc.owed)
			snap.Actors["ezekiel"].FarmUpkeepReserve = tc.kept
			snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{9: {
				ID: 9, BuyerID: elizabeth, SellerID: "ezekiel", ItemKind: "shovel", Qty: tc.asked, Amount: 12,
				State: sim.PayLedgerStateDeclined, ResolvedAt: spareStockNow.Add(-30 * time.Second),
			}}
			out := combinedPrompt(Render(Build(snap, elizabeth, nil), DefaultRenderConfig()))
			if !strings.Contains(out, "didn't go through — "+tc.want+" (offer id 9).") {
				t.Errorf("want %q in:\n%s", tc.want, promptSection(out, "## Recently settled offers"))
			}
			// The same good asked for in an offer of several.
			snap.PayLedger[9].Lines = []sim.QuoteLine{{ItemKind: "shovel", Qty: tc.asked}, {ItemKind: "nail", Qty: 1}}
			snap.PayLedger[9].ItemKind, snap.PayLedger[9].Qty = "", 0
			snap.ItemKinds["nail"] = &sim.ItemKindDef{Name: "nail", DisplayLabelSingular: "nail", DisplayLabelPlural: "nails"}
			lot := map[string]string{
				"holds none":               "they hold no shovels and no nails",
				"owes none, holds too few": "they hold only 1 shovel and no nails",
				"owes some":                "they have only 1 shovel to spare and hold no nails",
				"owes all":                 "they have no shovels to spare and hold no nails",
				"keeps some":               "they have only 1 shovel to spare and hold no nails",
				"keeps all":                "they have no shovels to spare and hold no nails",
			}[tc.name]
			if lot == "" {
				lot = "they hold no nails"
			}
			out = combinedPrompt(Render(Build(snap, elizabeth, nil), DefaultRenderConfig()))
			if !strings.Contains(out, "didn't go through — "+lot+", so it's closed; stop waiting on it") {
				t.Errorf("several goods: want %q in:\n%s", lot, promptSection(out, "## Recently settled offers"))
			}
		})
	}
}
