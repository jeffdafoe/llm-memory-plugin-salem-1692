package sim

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// order_words_internal_test.go — LLM-1429. What a buyer and a seller remember of an order,
// and the refusals that count goods, have the catalog's words.

func TestOrderDeliveredFacts_NameGoodsInCatalogWords(t *testing.T) {
	k := wordsCatalog()
	one, three := []ActorID{"hannah"}, []ActorID{"hannah", "lewis", "mary"}
	for _, tc := range []struct {
		order   Order
		balance int
		seller  string
		buyer   string
	}{
		{Order{Item: "stew", Qty: 2, ConsumerIDs: one}, 0, "I delivered 2 bowls of stew to Hannah Boggs.", "Josiah Thorne delivered me 2 bowls of stew."},
		{Order{Item: "stew", Qty: 1, ConsumerIDs: three}, 0, "I delivered 1 bowl of stew to Hannah Boggs and 2 others.", "Josiah Thorne delivered me 1 bowl of stew."},
		{Order{Item: "nights_stay", Qty: 1, ConsumerIDs: one}, 0, "I delivered 1 night's stay to Hannah Boggs.", "Josiah Thorne delivered me 1 night's stay."},
		{Order{Item: "bread", Qty: 3, ConsumerIDs: one}, 0, "I delivered 3 bread to Hannah Boggs.", "Josiah Thorne delivered me 3 bread."},             // no counted form
		{Order{Item: "horn_comb", Qty: 1, ConsumerIDs: one}, 0, "I delivered 1 horn comb to Hannah Boggs.", "Josiah Thorne delivered me 1 horn comb."}, // not in the catalog
		{Order{Item: "iron", Qty: 5, ConsumerIDs: one}, 10, "I delivered 5 bars of iron to Hannah Boggs. They settled the 10-coin balance on collection.",
			"Josiah Thorne delivered me 5 bars of iron. I settled the 10-coin balance on collection."},
	} {
		if got := orderDeliveredFactText(k, "Hannah Boggs", &tc.order, tc.balance, false); got != tc.seller {
			t.Errorf("the seller remembers %q, want %q", got, tc.seller)
		}
		if got := orderDeliveredFactText(k, "Josiah Thorne", &tc.order, tc.balance, true); got != tc.buyer {
			t.Errorf("the buyer remembers %q, want %q", got, tc.buyer)
		}
	}
}

// depositEnds is every way in which an order with a deposit runs out.
var depositEnds = []struct {
	name    string
	settled expirySettlement
	seller  string // with the goods at %
	buyer   string
}{
	{"kept", expirySettlement{Forfeited: true}, "Hannah Boggs never came for the % I made to order, so I kept their 5-coin deposit and put the goods back up for sale.",
		"I never collected the % I commissioned from Josiah Thorne, and forfeited my 5-coin deposit."},
	{"given back", expirySettlement{Refunded: 5}, "I never made the % Hannah Boggs commissioned, so their 5-coin deposit went back to them.",
		"Josiah Thorne never made the % I commissioned, and my 5-coin deposit came back."},
	{"given back in part", expirySettlement{Refunded: 2}, "I never made the % Hannah Boggs commissioned. I had already spent their 5-coin deposit, so I could give back only 2.",
		"Josiah Thorne never made the % I commissioned, and only 2 of my 5-coin deposit came back."},
	{"not given back", expirySettlement{}, "I never made the % Hannah Boggs commissioned. I had already spent their 5-coin deposit and had nothing to give back.",
		"Josiah Thorne never made the % I commissioned, and none of my 5-coin deposit came back."},
}

// depositFacts lets an order for these goods run out and returns what the two remember.
func depositFacts(t *testing.T, seller, buyer string, item ItemKind, qty int, settled expirySettlement) (sellerFact, buyerFact string) {
	t.Helper()
	w := wordsWorld()
	w.ItemKinds["long"] = &ItemKindDef{Name: "long", DisplayLabelSingular: strings.Repeat("é", 64), DisplayLabelPlural: strings.Repeat("é", 64)}
	w.Actors["josiah"] = &Actor{ID: "josiah", DisplayName: seller, Kind: KindNPCShared}
	w.Actors["hannah"].DisplayName = buyer
	o := &Order{ID: 1, BuyerID: "hannah", SellerID: "josiah", ConsumerIDs: []ActorID{"hannah"}, Item: item, Qty: qty, Amount: 15, Deposit: 5}
	recordExpiredDepositFacts(w, o, settled, time.Now())
	return w.Actors["josiah"].Relationships["hannah"].SalientFacts[0].Text, w.Actors["hannah"].Relationships["josiah"].SalientFacts[0].Text
}

func TestExpiredDepositFacts_NameGoodsInCatalogWords(t *testing.T) {
	for _, end := range depositEnds {
		for _, lot := range []struct {
			item ItemKind
			qty  int
			want string
		}{{"iron", 1, "bar of iron"}, {"iron", 5, "5 bars of iron"}, {"horn_comb", 1, "horn comb"}, {"horn_comb", 2, "2 horn comb"}} {
			seller, buyer := depositFacts(t, "Josiah Thorne", "Hannah Boggs", lot.item, lot.qty, end.settled)
			if want := strings.ReplaceAll(end.seller, "%", lot.want); seller != want {
				t.Errorf("%s: the seller remembers %q, want %q", end.name, seller, want)
			}
			if want := strings.ReplaceAll(end.buyer, "%", lot.want); buyer != want {
				t.Errorf("%s: the buyer remembers %q, want %q", end.name, buyer, want)
			}
		}
	}
}

// The longest noun that the table holds (64), with a long name: the goods lose their
// name, and the sentence is whole.
func TestOrderFacts_LongNounIsNotCut(t *testing.T) {
	name := strings.Repeat("N", 60)
	var facts []string
	for _, end := range depositEnds {
		seller, buyer := depositFacts(t, name, name, "long", 12, end.settled)
		facts = append(facts, seller, buyer)
	}
	w := wordsWorld()
	w.ItemKinds["long"] = &ItemKindDef{Name: "long", DisplayLabelPlural: strings.Repeat("é", 64)}
	for _, buyerSide := range []bool{false, true} {
		o := &Order{Item: "long", Qty: 12, ConsumerIDs: []ActorID{"a", "b"}}
		facts = append(facts, orderDeliveredFactText(w.ItemKinds, strings.Repeat("N", 100), o, 10, buyerSide))
	}
	unnamed := 0
	for _, f := range facts {
		if utf8.RuneCountInString(f) > MaxSalientFactTextLen || !strings.HasSuffix(f, ".") {
			t.Errorf("fact is cut or too long: %q", f)
		}
		if !strings.Contains(f, "é") {
			unnamed++
		}
	}
	if unnamed == 0 {
		t.Error("every fact had room for the noun, so this test shows nothing")
	}
}

// The refusals that a seller or a giver reads, where they count goods.
func TestRefusals_CountGoodsInCatalogWords(t *testing.T) {
	w := wordsWorld()
	hannah := w.Actors["hannah"]
	hannah.Inventory = map[ItemKind]int{"flour": 3}
	w.Orders = map[OrderID]*Order{1: {ID: 1, State: OrderStateReady, SellerID: "hannah", BuyerID: "lewis", ConsumerIDs: []ActorID{"lewis"}, Item: "flour", Qty: 2}}
	_, short := DeliverOrder("hannah", 1, time.Now()).Fn(&World{ItemKinds: w.ItemKinds, Actors: map[ActorID]*Actor{"hannah": {ID: "hannah", Inventory: map[ItemKind]int{"flour": 1}},
		"lewis": {ID: "lewis"}}, Orders: w.Orders})
	for _, tc := range []struct {
		got  error
		want string
	}{
		{giftShortfall(w, hannah, goodsOf("flour", 2)), "you can give only 1 of your 3 sacks of flour — the rest is held for a buyer's order."},
		{quoteKeptForUseError(w.ItemKinds, "flour", 3, 0, SpokenForUpkeep), "the 3 sacks of flour you carry are for the farm's upkeep — not for trade, so you cannot offer them."},
		{quoteKeptForUseError(w.ItemKinds, "flour", 3, 1, SpokenForUpkeep), "you can spare only 1 sack of flour — the rest you carry are for the farm's upkeep, not for trade. Quote 1 or fewer."},
		{short, `deliver_order: seller "hannah" has 1 sack of flour, need 2 for order 1`},
	} {
		if tc.got == nil {
			tc.got = errors.New("no refusal")
		}
		if tc.got.Error() != tc.want {
			t.Errorf("got  %q\nwant %q", tc.got, tc.want)
		}
	}
}
