package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cart_load_golden_test.go — LLM-1578. Hannah Boggs of the Inn is at the sawmill, nearly
// out of firewood, and wants 10 more: she can carry 5, and the yard's ox cart brings more.

func init() {
	scene := func(name, summary string, who sim.ActorID, change func(*sim.Snapshot)) {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{name: name, summary: summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := yardSnapshot()
				if change != nil {
					change(snap)
				}
				return snap, who, nil
			}})
	}
	scene("innkeeper_wants_a_load_of_firewood", "LLM-1578: she may order 6 to 10 for coins alone, or carry off 3 with the 2 that she has on her (LLM-1658); the two ways are apart, because they are bought on other terms.", "hannah", nil)
	scene("innkeeper_wants_a_load_and_no_cart", "LLM-1578: the yard has no ox cart. She may ask for the 3 that she can still carry.", "hannah", func(s *sim.Snapshot) {
		s.Environment.Carts["ox-cart"].Owner = "somebody else"
	})
	atHome := func(s *sim.Snapshot) {
		s.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", DisplayName: "Inn", OwnerActorID: "hannah", Tags: []string{sim.TagStore}}
		hannah, jotham := s.Actors["hannah"], s.Actors[sawyerID]
		hannah.InsideStructureID, hannah.AtOwnShop = "inn", true
		jotham.InsideStructureID, jotham.Pos = "inn", hannah.Pos
		jotham.Goods.Set("firewood", 0)
		jotham.Shelved = sim.GoodsOf(map[sim.ItemKind]int{"firewood": 3})
		s.VillageObjects[sim.VillageObjectID(sawmillID)].Tags = append(s.VillageObjects[sim.VillageObjectID(sawmillID)].Tags, sim.TagStore)
	}
	scene("innkeeper_orders_a_load_from_her_own_shop", "LLM-1686: Jotham is at the Inn, with 3 bundles on his shelf at the mill and none on him, and makes more to order. She reads that 6 to 10 come by the ox cart, and that up to 5 come without it.", "hannah", atHome)
	scene("innkeeper_orders_firewood_and_no_cart", "LLM-1686: the same, and the yard has no ox cart. She may order 5 at a time.", "hannah", func(s *sim.Snapshot) {
		atHome(s)
		s.Environment.Carts["ox-cart"].Owner = "somebody else"
	})
	armsFull := func(s *sim.Snapshot) {
		s.Environment.Carts["ox-cart"].Owner = "somebody else"
		s.Actors["hannah"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"firewood": 5})
		s.Actors["hannah"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "firewood", Source: sim.RestockSourceBuy, Max: 30}}} // 5 is still few
	}
	scene("innkeeper_has_her_arms_full", "LLM-1658: she carries 5 already, he has no cart, and the Inn is not hers. She is told to put them down or use them, and nothing names a call to buy.", "hannah", armsFull)
	scene("innkeeper_has_her_hands_full_and_a_store", "LLM-1658: the same, but the Inn is hers and her goods stay there when she is out. She is told to take the wood there, and is not sent to buy more.", "hannah", func(s *sim.Snapshot) {
		armsFull(s)
		s.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", DisplayName: "Inn", OwnerActorID: "hannah", Tags: []string{sim.TagStore}}
	})
	scene("innkeeper_firewood_comes_by_cart", "LLM-1578: 10 bundles are paid for and wait for the cart. She reads where they go, just after the sale, and is not told to buy firewood again.", "hannah", loadForTheInn)
	scene("innkeeper_offered_a_load", "LLM-1578: he offers her 10 for 8 coins. The offer says that the cart brings them.", "hannah", func(s *sim.Snapshot) {
		s.Quotes = map[sim.QuoteID]*sim.SceneQuote{7: {ID: 7, State: sim.SceneQuoteStateActive, SceneID: "sc1", SellerID: sawyerID, TargetBuyer: "hannah",
			Lines: []sim.QuoteLine{{ItemKind: "firewood", Qty: 10}}, Amount: 8, ExpiresAt: s.PublishedAt.Add(5 * time.Minute)}}
	})
	scene("sawyer_offered_coins_for_a_load", "LLM-1578: Jotham reads her offer for 10, that his cart would bring them, and what is the cart's; and what nobody carries off.", sawyerID, func(s *sim.Snapshot) {
		s.PayLedger[41] = &sim.PayLedgerEntry{ID: 41, State: sim.PayLedgerStatePending, BuyerID: "hannah", SellerID: sawyerID, ItemKind: "firewood", Qty: 10, Amount: 8, CartFee: 2,
			CreatedAt: s.PublishedAt.Add(-time.Minute), ExpiresAt: s.PublishedAt.Add(2 * time.Minute), HuddleID: "h1", SceneID: "sc1"}
	})
	scene("sawyer_has_a_load_waiting_and_no_cart", "LLM-1578: the same load, and the cart is not his any more. It is still owed, so it is still on his page; the explanation of new loads is not.", sawyerID, func(s *sim.Snapshot) {
		loadForTheInn(s)
		s.Environment.Carts = nil
	})
	round := func(v sim.CartRoundView, x int) func(*sim.Snapshot) {
		return func(s *sim.Snapshot) {
			enos := s.Actors[woodcutterID]
			enos.CartRound = &v
			enos.Pos.X += x
			enos.Goods.Set("log", 4) // few enough that the wood would call him
			hour := 16*60 + 3
			s.LocalMinuteOfDay = &hour
		}
	}
	scene("woodcutter_called_to_the_ox_cart", "LLM-1578: it is time for the round and Enos walks to the cart. He reads whom the wood is for; neither the mill nor the trees call him.", woodcutterID,
		round(sim.CartRoundView{ToCart: true, Next: []string{"the Inn", "the Tavern"}}, 4))
	scene("woodcutter_at_a_door_with_the_ox_cart", "LLM-1578: he has just set down the Inn's load, and stands there a minute. He reads what comes next, and that he has time for a word.", woodcutterID,
		round(sim.CartRoundView{Brought: "10 bundles of firewood at the Inn", Next: []string{"the Tavern"}}, 40))
	scene("sawyer_has_a_load_waiting", "LLM-1578: the load is sold. He reads that the cart takes it, with no order to hand over and no tool for it.", sawyerID, loadForTheInn)
}

func loadForTheInn(s *sim.Snapshot) {
	at := s.PublishedAt.Add(-time.Minute)
	s.PayLedger[42] = &sim.PayLedgerEntry{ID: 42, State: sim.PayLedgerStateAccepted, BuyerID: "hannah", SellerID: sawyerID, ItemKind: "firewood", Qty: 10, Amount: 8, CartFee: 2, CreatedAt: at, ResolvedAt: at, HuddleID: "h1"}
	s.Orders = map[sim.OrderID]*sim.Order{42: {ID: 42, LedgerID: 42, State: sim.OrderStateReady, BuyerID: "hannah", SellerID: sawyerID, Item: "firewood", Qty: 10, Amount: 8, CartFee: 2,
		ConsumerIDs: []sim.ActorID{"hannah"}, CreatedAt: at, ReadyBy: s.LocalDateUTC, ExpiresAt: at.Add(48 * time.Hour)}}
}

// yardSnapshot is the sawmill at 10:00 with Hannah in it, talking to Jotham.
func yardSnapshot() *sim.Snapshot {
	s := garrickSnapshot(14, 0, false)
	s.LocalDateUTC = time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	s.Structures["inn"] = plainStructure("inn", "Inn")
	s.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{}
	s.Environment.Carts = map[sim.CartID]*sim.Cart{"ox-cart": {ID: "ox-cart", Kind: sim.CartKindOx, Owner: sawyerID, Facing: "east"}}
	jotham := s.Actors[sawyerID]
	jotham.Goods.Set("firewood", 30)
	jotham.CurrentHuddleID = "h1"
	jotham.Acquaintances["Hannah Boggs"] = sim.Acquaintance{}
	open, shut := 360, 1320
	s.Actors["hannah"] = &sim.ActorSnapshot{
		Kind: sim.KindNPCStateful, DisplayName: "Hannah Boggs", Role: "innkeeper", State: sim.StateIdle,
		WorkStructureID: "inn", InsideStructureID: sawmillID, CurrentHuddleID: "h1", Pos: jotham.Pos, ScheduleStartMin: &open, ScheduleEndMin: &shut,
		Coins: 60, Goods: sim.GoodsOf(map[sim.ItemKind]int{"firewood": 2}), Needs: map[sim.NeedKey]int{},
		Acquaintances: map[string]sim.Acquaintance{"Jotham Garrick": {}},
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "firewood", Source: sim.RestockSourceBuy, Max: 12}}},
	}
	s.Huddles = map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{sawyerID: {}, "hannah": {}}, StartedAt: s.PublishedAt.Add(-5 * time.Minute)}}
	return s
}

// What each of those pages must and must not say.
func TestGoldensCartLoad(t *testing.T) {
	for name, tc := range map[string]struct{ says, never []string }{
		"innkeeper_wants_a_load_of_firewood":        {[]string{"a qty from 6 to 10, and coins alone (amount), 2 of them for the cart", "a qty up to 3"}, []string{"up to 10"}},
		"innkeeper_orders_a_load_from_her_own_shop": {[]string{"has no Firewood to spare just now, but makes more to order", "a qty from 6 to 10, and coins alone (amount), 2 of them for the cart", "a qty up to 5"}, []string{"the qty you need", "carry it off yourself"}},
		"innkeeper_orders_firewood_and_no_cart":     {[]string{"Order no more than 5 at a time"}, []string{"ox cart"}},
		"innkeeper_wants_a_load_and_no_cart":        {[]string{"a qty up to 3", "You can carry only 3"}, []string{"ox cart", "up to 10"}},
		"innkeeper_has_her_arms_full":               {[]string{"you carry all the Firewood you can already"}, []string{"pay_with_item with seller", "ox cart", "in an hour"}},
		"innkeeper_has_her_hands_full_and_a_store":  {[]string{"You carry all the bundles of firewood that you can. Take them to the Inn before you get more."}, []string{"## Restocking", "pay_with_item with seller"}},
		"innkeeper_firewood_comes_by_cart":          {[]string{"the ox cart brings it to the Inn when it goes out, at 4 in the afternoon", "don't offer for it again"}, []string{"## Restocking", "expires in", "will hand it over"}},
		"innkeeper_offered_a_load":                  {[]string{"which the ox cart brings to your business", "quote_id 7"}, nil},
		"sawyer_offered_coins_for_a_load":           {[]string{"so your ox cart would bring it to them, and 2 of the coins", "Nobody carries off more than 2 boards or 5 bundles of firewood"}, nil},
		"woodcutter_called_to_the_ox_cart":          {[]string{"The wood on it is for the Inn and the Tavern. You are on your way to the cart now."}, []string{"make your way", "oak_far", "whenever you wish"}},
		"woodcutter_at_a_door_with_the_ox_cart":     {[]string{"You have just set down 10 bundles of firewood at the Inn. The rest is for the Tavern, and then you bring the cart home.", "you have time for a word"}, []string{"make your way", "oak_far", "whenever you wish"}},
		"sawyer_has_a_load_waiting_and_no_cart":     {[]string{"10 bundles of firewood for Hannah Boggs, paid for"}, []string{"Nobody carries off"}},
		"sawyer_has_a_load_waiting":                 {[]string{"10 bundles of firewood for Hannah Boggs, paid for: the cart takes it to the Inn"}, []string{"## Orders to deliver", "deliver_order", "still to make"}},
	} {
		found := false
		for _, sc := range perceptionScenarios {
			if sc.name != name {
				continue
			}
			found = true
			page := renderScenario(sc)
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
		if !found {
			t.Errorf("no scenario %s", name)
		}
	}
}

// Who has enough at the shop is not told to bring more, however much is in the pack.
func TestHandsFullOnlyWhenShort(t *testing.T) {
	for _, tc := range []struct {
		pack, shelf int
		want        bool
	}{{5, 0, true}, {4, 0, false}, {5, 25, false}} {
		s := yardSnapshot()
		s.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", DisplayName: "Inn", OwnerActorID: "hannah", Tags: []string{sim.TagStore}}
		h := s.Actors["hannah"]
		h.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "firewood", Source: sim.RestockSourceBuy, Max: 30}}}
		h.Shelved = sim.GoodsOf(map[sim.ItemKind]int{"firewood": tc.shelf})
		h.Goods = sim.GoodsOf(map[sim.ItemKind]int{"firewood": tc.pack})
		page := renderScenario(perceptionScenario{name: "hands", build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return s, "hannah", nil }})
		if got := strings.Contains(page, "You carry all the "); got != tc.want {
			t.Errorf("%d on her and %d at the Inn: told to take it there: %v, want %v", tc.pack, tc.shelf, got, tc.want)
		}
	}
}

// What she may ask for, and in how many ways, for each limit.
func TestLoadLimitLines(t *testing.T) {
	const load, carry, only = "To have a load brought", "Or, to carry it off yourself: the same call with a qty up to", "You can carry only"
	for _, tc := range []struct {
		name  string
		view  *LoadLimitView
		stock int
		says  []string
		never []string
	}{
		{"no limit", nil, 30, []string{"a qty up to 10"}, []string{load, only}},
		{"an armful, no cart", &LoadLimitView{Armful: 5, Left: 5}, 30, []string{"a qty up to 5", only + " 5"}, []string{load}},
		{"what is left of it", &LoadLimitView{Armful: 5, Left: 2}, 30, []string{"a qty up to 2", only + " 2"}, []string{load}},
		{"arms full", &LoadLimitView{Armful: 5}, 30, []string{"you carry all the"}, []string{"pay_with_item"}},
		{"a cart", &LoadLimitView{Armful: 5, Left: 2, Cart: true}, 30, []string{load, "a qty from 6 to 10", "coins alone", carry + " 2"}, []string{"up to 10"}},
		{"a cart, arms full", &LoadLimitView{Armful: 5, Cart: true}, 30, []string{load, "a qty from 6 to 10", "You carry all you can yourself already"}, []string{carry}},
		{"a cart, and he has 6", &LoadLimitView{Armful: 5, Left: 5, Cart: true}, 6, []string{load, "a qty of 6"}, []string{"to 10"}},
		{"a cart, and he has 4", &LoadLimitView{Armful: 5, Left: 5, Cart: true}, 4, []string{"a qty up to 4", "can spare only 4"}, []string{load}},
	} {
		var b strings.Builder
		renderRestocking(&b, &RestockingView{BuyerCoins: 60, Items: []RestockItemView{{Kind: "firewood", kind: "firewood", ItemLabel: "Firewood", CurrentQty: 2, Cap: 12,
			CoPresentSeller: "Jotham Garrick", SellerStock: tc.stock, AffordableQty: -1, Load: tc.view}}})
		for _, want := range tc.says {
			if !strings.Contains(b.String(), want) {
				t.Errorf("%s: no %q in\n%s", tc.name, want, b.String())
			}
		}
		for _, no := range tc.never {
			if strings.Contains(b.String(), no) {
				t.Errorf("%s: %q in\n%s", tc.name, no, b.String())
			}
		}
	}
}

// Two lots at once (LLM-1581): boards for the business of somebody who uses them there, and
// firewood for her house. Each says where the cart would bring it.
func TestCartLoad_ALotForTheHouseAndOneForTheBusiness(t *testing.T) {
	s := yardSnapshot()
	hannah, wood := s.Actors["hannah"], 0
	hannah.HomeStructureID = "house"
	hannah.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "board", Source: sim.RestockSourceBuy, Max: 12}}}
	s.VillageObjects["house"] = &sim.VillageObject{ID: "house", HomeWood: &wood}
	s.HomeWood = sim.HomeWoodRules{On: true}
	s.Quotes = map[sim.QuoteID]*sim.SceneQuote{}
	for id, kind := range map[sim.QuoteID]sim.ItemKind{7: "firewood", 8: "board"} {
		s.Quotes[id] = &sim.SceneQuote{ID: id, State: sim.SceneQuoteStateActive, SceneID: "sc1", SellerID: sawyerID, TargetBuyer: "hannah",
			Lines: []sim.QuoteLine{{ItemKind: kind, Qty: 10}}, Amount: 9, ExpiresAt: s.PublishedAt.Add(5 * time.Minute)}
	}
	page := combinedPrompt(Render(Build(s, "hannah", nil), DefaultRenderConfig()))
	for good, place := range map[string]string{"firewood": "which the ox cart brings to your house", "board": "which the ox cart brings to your business"} {
		said := false
		for _, line := range strings.Split(page, "\n") {
			said = said || strings.Contains(line, "10 "+map[string]string{"firewood": "bundles of firewood", "board": "boards"}[good]) && strings.Contains(line, place)
		}
		if !said {
			t.Errorf("the lot of %s does not say %q:\n%s", good, place, page)
		}
	}
}

// In her own shop she reads of the cart only when he has none with him. What he has is offered
// up to that number, which the sale lets her have at once, so the two cannot disagree.
func TestHomeOrderFollowsWhatHeHasWithHim(t *testing.T) {
	for _, tc := range []struct {
		has   int
		says  string
		never string
	}{
		{0, "a qty from 6 to 10", "can spare only"},
		{3, "can spare only 3", "ox cart"},
		{5, "can spare only 5", "ox cart"},
		{8, "can spare only 8", "ox cart"},
		{30, "a qty up to 10", "ox cart"},
	} {
		for _, sc := range perceptionScenarios {
			if sc.name != "innkeeper_orders_a_load_from_her_own_shop" {
				continue
			}
			page := renderScenario(perceptionScenario{name: "home", build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				s, who, why := sc.build()
				s.Actors[sawyerID].Goods.Set("firewood", tc.has)
				return s, who, why
			}})
			if !strings.Contains(page, tc.says) || strings.Contains(page, tc.never) {
				t.Errorf("he has %d: want %q and no %q in\n%s", tc.has, tc.says, tc.never, page)
			}
		}
	}
}
