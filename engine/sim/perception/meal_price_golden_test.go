package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// meal_price_golden_test.go — LLM-1650: a cooked meal sold above the village
// price comes back down to it (mealPriceUnit, market_price.go).
//
// The scene is the live Inn of 2026-12-29. The village price of porridge stood at
// 3 and Hannah Boggs sold it at 5: her own line repeated the 5, and so did the
// line that sent each buyer to her.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "innkeeper_porridge_above_village_price",
			summary: "LLM-1650: live pricing. Hannah has sold porridge at 5 while the village price is 3 and a bowl's " +
				"makings run her under 3. The porridge line under '## What your wares fetch' does not repeat the 5; it says " +
				"folk have lately paid more than the village price and ends with 'ask 3 coins each at your counter'. Fried " +
				"meat sells at 7, under its village price of 8, and keeps 'of late you have sold for about 7'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return dearPorridge(20), "hannah", nil },
		},
		perceptionScenario{
			name: "hungry_buyer_porridge_above_village_price",
			summary: "LLM-1650: the same Inn from the buyer's side. Malcolm last paid 5 for porridge. Both the 'is here with " +
				"you' line and the Inn's shop line show 3 coins, the price Hannah is told to ask, and fried meat keeps the 7 " +
				"he last paid. He holds 3 coins, so porridge is within his purse.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return dearPorridge(3), "malcolm", nil },
		},
	)
}

// dearPorridge is the LLM-1317 Inn with live pricing: Malcolm (with the given
// purse) and Hannah in talk, her one porridge sale at 5 coins and her one fried
// meat sale at 7, both to him. Flour costs her 4 a sack, so six bowls take 13
// coins of makings with the water: a little over 2 a bowl, 3 rounded up.
func dearPorridge(coins int) *sim.Snapshot {
	snap, _, _ := hungryAtInn(innBuyer{coins: coins, inside: true})
	hannah := snap.Actors["hannah"]
	hannah.Coins = 397
	hannah.Acquaintances = map[string]sim.Acquaintance{"Malcolm Reid": {}}
	hannah.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "porridge", Source: sim.RestockSourceProduce, Max: 20},
		{Item: "fried_meat", Source: sim.RestockSourceProduce, Max: 4},
	}}
	snap.Recipes = map[sim.ItemKind]*sim.ItemRecipe{
		"porridge": {OutputItem: "porridge", OutputQty: 6, RateQty: 8, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 3,
			Inputs: []sim.RecipeInput{{Item: "flour", Qty: 2}, {Item: "water", Qty: 5}}},
		"fried_meat": {OutputItem: "fried_meat", OutputQty: 1, RateQty: 12, RatePerHours: 1, WholesalePrice: 4, RetailPrice: 7,
			Inputs: []sim.RecipeInput{{Item: "meat", Qty: 1}}},
		"flour": {OutputItem: "flour", OutputQty: 5, RateQty: 4, RatePerHours: 1, WholesalePrice: 4, RetailPrice: 4},
		"water": {OutputItem: "water", OutputQty: 1, RateQty: 12, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 1},
		"meat":  {OutputItem: "meat", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 4},
	}
	snap.ItemKinds["flour"] = &sim.ItemKindDef{Name: "flour", DisplayLabel: "Flour", DisplayLabelSingular: "sack of flour",
		DisplayLabelPlural: "sacks of flour", Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}}
	snap.PricingAssist = sim.PricingAssistLive
	snap.Environment.MarketPrices = map[sim.ItemKind]sim.MarketPrice{
		"porridge":   {Price: 3, Rule: "market_up", Limit: "ceiling", Movement: sim.MarketMovementSnappedUp},
		"fried_meat": {Price: 8.25, Rule: "market_up", Limit: "ceiling", Movement: sim.MarketMovementSnappedUp},
	}
	return snap
}

// boughtFlourAt sets what Hannah last paid for a sack of flour.
func boughtFlourAt(snap *sim.Snapshot, coins int) {
	snap.PriceBook[sim.PriceBookKey{SellerID: "josiah", Item: "flour"}] =
		paidOnce("hannah", coins*4, 4, snap.PublishedAt.Add(-30*time.Hour))
}

// soldPorridgeAt sets the one porridge sale both sides remember.
func soldPorridgeAt(snap *sim.Snapshot, coins int) {
	snap.PriceBook[sim.PriceBookKey{SellerID: "hannah", Item: "porridge"}] =
		paidOnce("malcolm", coins, 1, snap.PublishedAt.Add(-24*time.Hour))
}

// waresLine is Hannah's line for one good under "## What your wares fetch".
func waresLine(t *testing.T, snap *sim.Snapshot, label string) string {
	t.Helper()
	page := combinedPrompt(Render(Build(snap, "hannah", nil), DefaultRenderConfig()))
	for _, line := range strings.Split(promptSection(page, "## What your wares fetch"), "\n") {
		if strings.HasPrefix(line, "- "+label+":") {
			return line
		}
	}
	t.Fatalf("no %s line on the page:\n%s", label, page)
	return ""
}

// TestMealAskOnTheCooksLine is the cook's half: when the ask shows, what it says,
// and each case that leaves the line as it was.
func TestMealAskOnTheCooksLine(t *testing.T) {
	const usual = "of late you have sold for about "
	cases := []struct {
		name   string
		mutate func(*sim.Snapshot)
		ask    string // "" = no ask of this kind, and her own sale price shows
	}{
		{"sold at 5, village price 3", func(*sim.Snapshot) {}, "ask 3 coins each at your counter"},
		{"one coin above is enough", func(s *sim.Snapshot) { soldPorridgeAt(s, 4) }, "ask 3 coins each at your counter"},
		// Flour at 8: 21 coins for six bowls, so 4 a bowl rounded up. The cook is
		// never sent under her cost.
		{"makings above the village price", func(s *sim.Snapshot) { boughtFlourAt(s, 8) }, "ask 4 coins each at your counter"},
		{"already down at the village price", func(s *sim.Snapshot) { soldPorridgeAt(s, 3) }, ""},
		{"below the village price: never raised", func(s *sim.Snapshot) { soldPorridgeAt(s, 2) }, ""},
		{"at her cost, above the village price", func(s *sim.Snapshot) { boughtFlourAt(s, 8); soldPorridgeAt(s, 4) }, ""},
		{"pricing off", func(s *sim.Snapshot) { s.PricingAssist = sim.PricingAssistOff }, ""},
		{"pricing in shadow", func(s *sim.Snapshot) { s.PricingAssist = sim.PricingAssistShadow }, ""},
		{"no village price yet", func(s *sim.Snapshot) { s.Environment.MarketPrices = nil }, ""},
		{"a good that can be carried off", func(s *sim.Snapshot) { s.ItemKinds["porridge"].Capabilities = []string{"portable"} }, ""},
		{"a meal she does not cook", func(s *sim.Snapshot) { s.Actors["hannah"].RestockPolicy.Restock[0].Source = sim.RestockSourceBuy }, ""},
	}
	for _, c := range cases {
		snap := dearPorridge(20)
		c.mutate(snap)
		line := waresLine(t, snap, "Porridge")
		if c.ask == "" {
			if strings.Contains(line, "coins each at your counter") || !strings.Contains(line, usual) {
				t.Errorf("%s: want her own sale price and no ask:\n%s", c.name, line)
			}
			continue
		}
		if !strings.HasSuffix(line, " — "+c.ask+".") || !strings.Contains(line, "folk have lately paid you more than that") {
			t.Errorf("%s: want the line to end with %q:\n%s", c.name, c.ask, line)
		}
		if strings.Contains(line, usual) {
			t.Errorf("%s: the dear price is still on the line:\n%s", c.name, line)
		}
	}
}

// TestMealAskYieldsToALoss: a sale above the village price can still lose coin
// over the week's real totals (one very cheap batch). The ask that stops a loss
// wins on the cook's line, and the other two readers leave the price alone with
// it: the buyer still reads what he last paid, and a barter offer is weighed at
// the price she is told to hold.
func TestMealAskYieldsToALoss(t *testing.T) {
	snap := dearPorridge(20)
	book := sim.NewRingBuffer[sim.PriceObservation](8)
	at := snap.PublishedAt.Add(-24 * time.Hour)
	// Two sales at 5 a bowl and one of 40 bowls for 40: the middle sale is 5, the
	// real rate 50 coins for 42 bowls, under the makings.
	book.Push(sim.PriceObservation{BuyerID: "malcolm", Amount: 40, Qty: 40, Consumers: 1, At: at})
	book.Push(sim.PriceObservation{BuyerID: "malcolm", Amount: 5, Qty: 1, Consumers: 1, At: at})
	book.Push(sim.PriceObservation{BuyerID: "malcolm", Amount: 5, Qty: 1, Consumers: 1, At: at})
	snap.PriceBook[sim.PriceBookKey{SellerID: "hannah", Item: "porridge"}] = book
	line := waresLine(t, snap, "Porridge")
	if !strings.HasSuffix(line, " — ask 5 coins or more at your counter.") || strings.Contains(line, "coins each at your counter") {
		t.Errorf("want the loss ask alone:\n%s", line)
	}
	if text, coins := buyerPriceHint(snap, "malcolm", "hannah", "porridge", "ask the seller"); text != "~5 coins" || coins != 5 {
		t.Errorf("buyer's hint = %q, %d; want the 5 he last paid", text, coins)
	}
	if got := offerItemUnitWorth(snap, "hannah", "porridge"); got != 5 {
		t.Errorf("barter worth = %d, want the 5 she is told to hold", got)
	}
}

// TestBuyerPriceHint is the buyer's half: the text and the number both cues read.
func TestBuyerPriceHint(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*sim.Snapshot)
		item   sim.ItemKind
		text   string
		coins  int
	}{
		{"last paid 5, village price 3", func(*sim.Snapshot) {}, "porridge", "~3 coins", 3},
		{"never under the cook's makings", func(s *sim.Snapshot) { boughtFlourAt(s, 8) }, "porridge", "~4 coins", 4},
		{"last paid less: his own price stands", func(s *sim.Snapshot) { soldPorridgeAt(s, 2) }, "porridge", "~2 coins", 2},
		{"last paid under the village price", func(*sim.Snapshot) {}, "fried_meat", "~7 coins", 7},
		{"never bought there: he must ask", func(s *sim.Snapshot) {
			delete(s.PriceBook, sim.PriceBookKey{SellerID: "hannah", Item: "porridge"})
		}, "porridge", "ask the seller", 0},
		{"pricing off", func(s *sim.Snapshot) { s.PricingAssist = sim.PricingAssistOff }, "porridge", "~5 coins", 5},
	}
	for _, c := range cases {
		snap := dearPorridge(20)
		c.mutate(snap)
		text, coins := buyerPriceHint(snap, "malcolm", "hannah", c.item, "ask the seller")
		if text != c.text || coins != c.coins {
			t.Errorf("%s: got %q, %d; want %q, %d", c.name, text, coins, c.text, c.coins)
		}
	}
}

// TestDearMealBothSidesNameOnePrice is the point of the change: the price the
// cook is told to ask is the price the buyer reads, in both of his food cues, and
// a buyer who holds just that much is told he can buy.
func TestDearMealBothSidesNameOnePrice(t *testing.T) {
	if line := waresLine(t, dearPorridge(3), "Porridge"); !strings.HasSuffix(line, "ask 3 coins each at your counter.") {
		t.Fatalf("cook's line:\n%s", line)
	}
	page := combinedPrompt(Render(Build(dearPorridge(3), "malcolm", nil), DefaultRenderConfig()))
	if got := strings.Count(page, "~3 coins"); got != 2 {
		t.Errorf("want ~3 coins in both food cues, found it %d times:\n%s", got, page)
	}
	if strings.Contains(page, "~5 coins") {
		t.Errorf("the dear price is still on the buyer's page:\n%s", page)
	}
}

// TestDearMealBarterWorth: an offer of goods for the meal is weighed at the price
// she is told to ask, so a fair swap at 3 is not called short of 5.
func TestDearMealBarterWorth(t *testing.T) {
	snap := dearPorridge(20)
	if got := offerItemUnitWorth(snap, "hannah", "porridge"); got != 3 {
		t.Errorf("porridge worth = %d, want 3", got)
	}
	if got := offerItemUnitWorth(snap, "hannah", "fried_meat"); got != 7 {
		t.Errorf("fried meat worth = %d, want her own 7", got)
	}
	snap.PricingAssist = sim.PricingAssistOff
	if got := offerItemUnitWorth(snap, "hannah", "porridge"); got != 5 {
		t.Errorf("pricing off: porridge worth = %d, want her own 5", got)
	}
}
