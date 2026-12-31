package sim_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cart_load_test.go — LLM-1578. Jotham Garrick sells wood at the sawmill, whose ox cart
// is his; Joseph Scott sells firewood too and has no cart. Hannah Boggs keeps the Inn and
// buys firewood in for it; Wendy is a player.

func buildYard(t *testing.T, withCart bool) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "jotham", displayName: "Jotham", kind: sim.KindNPCStateful, huddleID: "h1", coins: 10, inventory: map[sim.ItemKind]int{"firewood": 30, "board": 10}},
		{id: "joseph", displayName: "Joseph", kind: sim.KindNPCStateful, huddleID: "h1", inventory: map[sim.ItemKind]int{"firewood": 30}},
		{id: "hannah", displayName: "Hannah", kind: sim.KindNPCStateful, huddleID: "h1", coins: 100, inventory: map[sim.ItemKind]int{"bread": 5}},
		{id: "enos", displayName: "Enos", kind: sim.KindNPCStateful, huddleID: "h1", coins: 100},
		{id: "wendy", displayName: "Wendy", kind: sim.KindPC, huddleID: "h1", coins: 100},
	})
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		for kind, label := range map[sim.ItemKind][2]string{"firewood": {"bundle of firewood", "bundles of firewood"}, "board": {"board", "boards"}} {
			w.ItemKinds[kind] = &sim.ItemKindDef{Name: kind, DisplayLabel: string(kind), DisplayLabelSingular: label[0],
				DisplayLabelPlural: label[1], Category: "material", Capabilities: []string{"portable"}, CarryMax: map[sim.ItemKind]int{"firewood": 5, "board": 2}[kind]}
		}
		w.Structures["mill"] = &sim.Structure{ID: "mill", DisplayName: "Sawmill"}
		w.Structures["inn"] = &sim.Structure{ID: "inn", DisplayName: "Inn"}
		w.Actors["jotham"].WorkStructureID = "mill"
		w.Actors["hannah"].WorkStructureID = "inn"
		w.Actors["enos"].WorkStructureID = "mill"
		for _, id := range []sim.ActorID{"hannah", "enos"} {
			w.Actors[id].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "firewood", Source: sim.RestockSourceBuy, Max: 12}}}
		}
		if withCart {
			w.Environment.Carts = map[sim.CartID]*sim.Cart{"ox-cart": {ID: "ox-cart", Kind: sim.CartKindOx, Owner: "jotham", Facing: "east"}}
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	return w, stop
}

func buyWood(w *sim.World, buyer sim.ActorID, seller, item string, qty, amount int, at time.Time, opts ...sim.PayWithItemOpts) (sim.PayWithItemResult, error) {
	res, err := w.Send(sim.PayWithItem(buyer, seller, item, qty, amount, false, nil, nil, 0, 0, "", at, opts...))
	if err != nil {
		return sim.PayWithItemResult{}, err
	}
	return res.(sim.PayWithItemResult), nil
}

func openOrders(t *testing.T, w *sim.World) []sim.Order {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		var out []sim.Order
		for _, o := range w.Orders {
			if o.State == sim.OrderStateReady {
				out = append(out, *o)
			}
		}
		return out, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return res.([]sim.Order)
}

// More than an armful from the yard is paid for and stays there for the cart.
func TestCartLoad_OrderedPaidAndSetAside(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	events := capturePayWithItemEvents(t, w)

	placed, err := buyWood(w, "hannah", "Jotham", "firewood", 12, 8, at)
	if err != nil {
		t.Fatal(err)
	}
	if placed.CartFee != sim.CartLoadFee || placed.CartTo != "Inn" {
		t.Errorf("the offer says fee %d to %q", placed.CartFee, placed.CartTo)
	}
	if state, err := w.Send(sim.AcceptPay("jotham", placed.LedgerID, at)); err != nil || state != sim.PayLedgerStateAccepted {
		t.Fatalf("accept: %v, %v", state, err)
	}

	hannah, jotham := readBundleActorState(t, w, "hannah"), readBundleActorState(t, w, "jotham")
	if hannah.coins != 92 || jotham.coins != 10 {
		t.Errorf("purses %d and %d, want 92 and 10: the price that she named and no more, and none of it his yet", hannah.coins, jotham.coins)
	}
	if hannah.inv["firewood"] != 0 || jotham.inv["firewood"] != 30 {
		t.Errorf("firewood %d and %d, want it all in the yard", hannah.inv["firewood"], jotham.inv["firewood"])
	}
	orders := openOrders(t, w)
	if len(orders) != 1 || orders[0].CartFee != 2 || orders[0].Amount != 8 || !orders[0].ExpiresAt.Equal(at.Add(48*time.Hour)) {
		t.Fatalf("orders %+v", orders)
	}
	if e := events.Resolved[0]; e.CartFee != 2 || !e.StillToCome {
		t.Errorf("the sale is told with fee %d, still to come %v", e.CartFee, e.StillToCome)
	}

	// He cannot hand it over, nor send word to fetch it; and she cannot order twice.
	id := orders[0].ID
	if _, err := w.Send(sim.DeliverOrder("jotham", id, at)); err == nil || !strings.Contains(err.Error(), "ox cart") {
		t.Errorf("handed over by him: %v", err)
	}
	if _, err := w.Send(sim.SendOrderMessenger("jotham", id, "", at)); err == nil || !strings.Contains(err.Error(), "ox cart") {
		t.Errorf("a messenger for it: %v", err)
	}
	if _, err := buyWood(w, "hannah", "Jotham", "firewood", 8, 8, at); err == nil || !strings.Contains(err.Error(), "already paid for") {
		t.Errorf("a second load: %v", err)
	}
	// The set-aside wood is not for sale: 30 less 12 leaves 18.
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		if free := sim.UnreservedStock(w.Orders, "jotham", "firewood", 30); free != 18 {
			t.Errorf("%d free to sell, want 18", free)
		}
		if _, isCommission := sim.CommissionTakenFor(w, "jotham", placed.LedgerID); isCommission {
			t.Error("he reads that he has yet to make it")
		}
		if load, ok := sim.CartLoadTakenFor(w, "jotham", placed.LedgerID); !ok || load.Place != "Inn" || load.Goods != "12 bundles of firewood" {
			t.Errorf("what he took on: %+v", load)
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}

	// The sweep leaves it alone for two days, and then she gets everything back.
	for _, tc := range []struct {
		after time.Duration
		coins int
		open  int
	}{{47 * time.Hour, 92, 1}, {48 * time.Hour, 100, 0}} {
		if _, err := w.Send(sim.EvaluateOrderSweep(at.Add(tc.after))); err != nil {
			t.Fatal(err)
		}
		if got := readBundleActorState(t, w, "hannah").coins; got != tc.coins || len(openOrders(t, w)) != tc.open {
			t.Errorf("after %v: %d coins and %d open orders, want %d and %d", tc.after, got, len(openOrders(t, w)), tc.coins, tc.open)
		}
	}
}

// What each buyer can have, from whom, and in what words they are refused.
func TestCartLoad_WhoCanHaveHowMuch(t *testing.T) {
	bread := []sim.PayItemInput{{Item: "bread", Qty: 3}}
	for _, tc := range []struct {
		name     string
		noCart   bool
		buyer    sim.ActorID
		seller   string
		item     string
		qty      int
		amount   int
		goods    []sim.PayItemInput
		opts     []sim.PayWithItemOpts
		fee      int
		refusal  string // "" when the offer stands
		consumer []string
	}{
		{name: "an armful", buyer: "hannah", seller: "Jotham", item: "firewood", qty: 5, amount: 5},
		{name: "one more goes by cart", buyer: "hannah", seller: "Jotham", item: "firewood", qty: 6, amount: 5, fee: 2},
		{name: "no cart in the village", noCart: true, buyer: "hannah", seller: "Jotham", item: "firewood", qty: 12, amount: 6, refusal: "more than you can carry"},
		{name: "a player carries an armful", buyer: "wendy", seller: "Jotham", item: "firewood", qty: 5, amount: 5},
		{name: "a player has no cart coming", buyer: "wendy", seller: "Jotham", item: "firewood", qty: 6, amount: 9, refusal: "more than you can carry: 5 bundles of firewood"},
		{name: "a seller without a cart", buyer: "hannah", seller: "Joseph", item: "firewood", qty: 6, amount: 9, refusal: "more than you can carry"},
		{name: "somebody of the yard itself", buyer: "enos", seller: "Jotham", item: "firewood", qty: 6, amount: 9, refusal: "more than you can carry"},
		{name: "boards", buyer: "wendy", seller: "Jotham", item: "board", qty: 3, amount: 9, refusal: "2 boards at a time"},
		{name: "a business that has no use for boards", buyer: "hannah", seller: "Jotham", item: "board", qty: 3, amount: 9, refusal: "2 boards at a time"},
		{name: "paid in goods", buyer: "hannah", seller: "Jotham", item: "firewood", qty: 6, goods: bread, refusal: "paid in coins"},
		{name: "a deposit", buyer: "hannah", seller: "Jotham", item: "firewood", qty: 6, amount: 9, opts: []sim.PayWithItemOpts{{Deposit: 4}}, refusal: "no deposit"},
		{name: "no more than the fee", buyer: "hannah", seller: "Jotham", item: "firewood", qty: 6, amount: 2, refusal: "2 coins of the price are for the cart"},
		{name: "for two people, each their own", buyer: "hannah", seller: "Jotham", item: "firewood", qty: 5, amount: 9, consumer: []string{"Hannah", "Wendy"}},
		{name: "a load for two people", buyer: "hannah", seller: "Jotham", item: "firewood", qty: 6, amount: 9, consumer: []string{"Hannah", "Wendy"}, refusal: "for the buyer alone"},
		{name: "a load for somebody else", buyer: "hannah", seller: "Jotham", item: "firewood", qty: 6, amount: 9, consumer: []string{"Wendy"}, refusal: "more than Wendy can carry"},
		{name: "with other goods", buyer: "hannah", seller: "Jotham", qty: 0, amount: 12,
			opts: []sim.PayWithItemOpts{{Lines: []sim.QuoteLineInput{{ItemName: "firewood", Qty: 8}, {ItemName: "board", Qty: 1}}}}, refusal: "one good at a time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildYard(t, !tc.noCart)
			defer stop()
			res, err := w.Send(sim.PayWithItem(tc.buyer, tc.seller, tc.item, tc.qty, tc.amount, false, tc.consumer, tc.goods, 0, 0, "", time.Now().UTC(), tc.opts...))
			if tc.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusal) {
					t.Fatalf("got %v, want a refusal with %q", err, tc.refusal)
				}
				if n := len(readPayLedger(t, w)); n != 0 {
					t.Errorf("%d offers stand after the refusal", n)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := res.(sim.PayWithItemResult).CartFee; got != tc.fee {
				t.Errorf("fee %d, want %d", got, tc.fee)
			}
		})
	}
}

// LLM-1658: what he has in his pack counts, from whomever he had it and whenever.
func TestCarryMax_CountsWhatIsCarried(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	buy := func(seller string, sellerID sim.ActorID, qty int) error {
		t.Helper()
		res, err := buyWood(w, "wendy", seller, "firewood", qty, 5, at)
		if err != nil {
			return err
		}
		if _, err := w.Send(sim.AcceptPay(sellerID, res.LedgerID, at)); err != nil {
			t.Fatalf("accept: %v", err)
		}
		return nil
	}
	if err := buy("Jotham", "jotham", 3); err != nil {
		t.Fatal(err)
	}
	if err := buy("Joseph", "joseph", 3); err == nil || !strings.Contains(err.Error(), "with the 3 bundles of firewood that you carry already, you can take only 2 bundles of firewood more") {
		t.Errorf("three and three, of two sellers: %v", err)
	}
	if err := buy("Joseph", "joseph", 2); err != nil {
		t.Errorf("three and two: %v", err)
	}
	if err := buy("Jotham", "jotham", 1); err == nil || !strings.Contains(err.Error(), "you carry 5 bundles of firewood already") {
		t.Errorf("one more after an armful: %v", err)
	}
	mustSend(t, w, func(w *sim.World) { w.Actors["wendy"].Goods.Set("firewood", 1) }) // she has burned four
	if err := buy("Jotham", "jotham", 4); err != nil {
		t.Errorf("four more after four are gone: %v", err)
	}
}

// LLM-1658: whom nothing limits: a keeper in his own store, a traveler with a cart, who eats
// on the spot, and for a good without a limit.
func TestCarryMax_WhomNothingLimits(t *testing.T) {
	at := time.Now().UTC()
	for name, tc := range map[string]struct {
		change func(w *sim.World)
		here   bool
		item   string
		ok     bool
	}{
		"away from her shop":     {func(w *sim.World) {}, false, "firewood", false},
		"to be had on the spot":  {func(w *sim.World) { w.ItemKinds["ale"].CarryMax = 5; w.Actors["joseph"].Goods.Set("ale", 30) }, true, "ale", true},
		"ale to take home":       {func(w *sim.World) { w.ItemKinds["ale"].CarryMax = 5; w.Actors["joseph"].Goods.Set("ale", 30) }, false, "ale", false},
		"a good without a limit": {func(w *sim.World) { w.ItemKinds["firewood"].CarryMax = 0 }, false, "firewood", true},
		"a traveler with a cart": {func(w *sim.World) {
			w.Environment.Carts["cart-hannah"] = &sim.Cart{ID: "cart-hannah", Kind: sim.CartKindHorse, Owner: "hannah"}
		}, false, "firewood", true},
		"in her shop, without the tag":  {func(w *sim.World) { atHerInn(w) }, false, "firewood", true},
		"in her shop, which is a store": {func(w *sim.World) { atHerInn(w, sim.TagStore) }, false, "firewood", true},
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := buildYard(t, true)
			defer stop()
			mustSend(t, w, func(w *sim.World) { w.Actors["hannah"].RestockPolicy = nil; tc.change(w) }) // no cart comes to her
			_, err := w.Send(sim.PayWithItem("hannah", "Joseph", tc.item, 12, 12, tc.here, nil, nil, 0, 0, "", at))
			if refused := err != nil && strings.Contains(err.Error(), "more than you can carry"); refused == tc.ok || tc.ok && err != nil {
				t.Errorf("got %v, want allowed: %v", err, tc.ok)
			}
			// A trader's lot of the same: he may offer it to the room when somebody there can take it.
			_, err = w.Send(sim.SceneQuoteCreate("joseph", []sim.QuoteLineInput{{ItemName: tc.item, Qty: 12}}, 12, tc.here, "", nil, at))
			if refused := err != nil && strings.Contains(err.Error(), "nobody can carry off more"); refused == tc.ok || tc.ok && err != nil {
				t.Errorf("his lot: got %v, want allowed: %v", err, tc.ok)
			}
		})
	}
}

// She orders a load for the cart while she is out, and is home when he accepts it: it goes to
// her all the same.
func TestCartLoad_AcceptedWhenSheIsHome(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	res, err := buyWood(w, "hannah", "Jotham", "firewood", 10, 12, at)
	if err != nil || res.CartFee == 0 {
		t.Fatalf("%+v, %v", res, err)
	}
	mustSend(t, w, func(w *sim.World) { atHerInn(w, sim.TagStore) })
	if state, err := w.Send(sim.AcceptPay("jotham", res.LedgerID, at)); err != nil || state != sim.PayLedgerStateAccepted {
		t.Errorf("he cannot accept: %v, %v", state, err)
	}
	if n := len(openOrders(t, w)); n != 1 {
		t.Errorf("%d loads on order, want 1", n)
	}
}

// A lot for two: what counts is who gets the goods, and not who pays.
func TestCarryMax_ALotForTwo(t *testing.T) {
	at := time.Now().UTC()
	for _, tc := range []struct {
		names []string
		ok    bool
	}{{[]string{"Hannah"}, true}, {[]string{"Hannah", "Wendy"}, false}, {[]string{"Wendy"}, false}} {
		w, stop := buildYard(t, true)
		mustSend(t, w, func(w *sim.World) { atHerInn(w, sim.TagStore) }) // nothing limits Hannah there
		_, err := w.Send(sim.SceneQuoteCreate("joseph", []sim.QuoteLineInput{{ItemName: "firewood", Qty: 8}}, 12, false, "Hannah", tc.names, at))
		if (err == nil) != tc.ok {
			t.Errorf("8 each for %v: %v, want allowed: %v", tc.names, err, tc.ok)
		}
		stop()
	}
}

// Hannah pays for wood for herself and Wendy, and Wendy's arms are full by the time that he
// answers. Nothing moves.
func TestCarryMax_AGuestWhoseArmsAreFull(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	res, err := w.Send(sim.PayWithItem("hannah", "Joseph", "firewood", 3, 6, false, []string{"Hannah", "Wendy"}, nil, 0, 0, "", at))
	if err != nil {
		t.Fatal(err)
	}
	mustSend(t, w, func(w *sim.World) { w.Actors["wendy"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"firewood": 4}) })
	if _, err := w.Send(sim.AcceptPay("joseph", res.(sim.PayWithItemResult).LedgerID, at)); err == nil || !strings.Contains(err.Error(), "more than they can take") {
		t.Errorf("he accepts: %v", err)
	}
	for id, want := range map[sim.ActorID][2]int{"hannah": {100, 0}, "wendy": {100, 4}, "joseph": {0, 30}} {
		if got := readBundleActorState(t, w, id); got.coins != want[0] || got.inv["firewood"] != want[1] {
			t.Errorf("%s has %d coins and %d firewood, want %v", id, got.coins, got.inv["firewood"], want)
		}
	}
}

// The pack of a keeper whose shop is no store is all that she has, on her shelves too. So only
// the deal counts, or she could never buy what she has much of.
func TestCarryMax_AKeeperWithoutAStore(t *testing.T) {
	for _, store := range []bool{false, true} {
		w, stop := buildYard(t, true)
		mustSend(t, w, func(w *sim.World) {
			atHerInn(w)
			if store {
				atHerInn(w, sim.TagStore)
			}
			a := w.Actors["hannah"]
			a.InsideStructureID, a.RestockPolicy = "", nil // out, and it is no trade good of hers
			a.Pos = sim.TilePos{X: 90, Y: 90}
			a.Goods.Set("firewood", 9)
		})
		_, err := buyWood(w, "hannah", "Joseph", "firewood", 5, 5, time.Now().UTC())
		if (err == nil) == store {
			t.Errorf("her Inn is a store: %v; with 9 on her she buys 5 more: %v", store, err)
		}
		stop()
	}
}

func atHerInn(w *sim.World, tags ...string) {
	zero := 0
	w.Assets["inn"] = &sim.Asset{ID: "inn"}
	w.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", AssetID: "inn", DisplayName: "Inn", OwnerActorID: "hannah", Tags: tags, LoiterOffsetX: &zero, LoiterOffsetY: &zero}
	w.Actors["hannah"].InsideStructureID = "inn"
}

// An offer that was good when it was made, and is too much when the seller answers.
func TestCartLoad_AcceptedTooLate(t *testing.T) {
	at := time.Now().UTC()
	pending := sim.PayLedgerEntry{ID: 90, BuyerID: "hannah", SellerID: "jotham", ItemKind: "firewood", Amount: 6,
		State: sim.PayLedgerStatePending, ExpiresAt: at.Add(3 * time.Minute), SceneID: "sc1", HuddleID: "h1"}
	carried, load := pending, pending
	carried.Qty = 4
	load.Qty, load.CartFee = 8, 2
	for name, tc := range map[string]struct {
		entry sim.PayLedgerEntry
		done  func(*sim.World)
		want  string
	}{
		"her arms are full": {carried, func(w *sim.World) { w.Actors["hannah"].Goods.Set("firewood", 3) }, "more than they can take"},
		"a load is on order": {load, func(w *sim.World) {
			w.Orders[80] = &sim.Order{ID: 80, State: sim.OrderStateReady, BuyerID: "hannah", SellerID: "jotham", Item: "firewood", Qty: 6, Amount: 8, CartFee: 2, ConsumerIDs: []sim.ActorID{"hannah"}, ExpiresAt: at.Add(time.Hour)}
		}, "cannot take this load"},
		"the cart is gone": {load, func(w *sim.World) { w.Environment.Carts = nil }, "cannot take this load"},
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := buildYard(t, true)
			defer stop()
			seedLedgerEntry(t, w, tc.entry)
			if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { tc.done(w); return nil, nil }}); err != nil {
				t.Fatal(err)
			}
			state, err := w.Send(sim.AcceptPay("jotham", 90, at))
			if err == nil || !strings.Contains(err.Error(), tc.want) || state != sim.PayLedgerStatePending {
				t.Errorf("got %v, %v; want it still open, and %q", state, err, tc.want)
			}
			if got := readBundleActorState(t, w, "hannah").coins; got != 100 {
				t.Errorf("she has %d coins, want all 100", got)
			}
		})
	}
}

// A seller's lot is no lighter than an offer.
func TestCartLoad_Lots(t *testing.T) {
	at := time.Now().UTC()
	for _, tc := range []struct {
		name     string
		seller   sim.ActorID
		qty      int
		amount   int
		target   string
		consumer []string
		refusal  string
	}{
		{"to the room", "jotham", 12, 8, "", nil, "name that buyer"},
		{"to a player", "jotham", 12, 8, "Wendy", nil, "Wendy cannot carry off more than 5 bundles"},
		{"without a cart", "joseph", 12, 8, "Hannah", nil, "nobody can carry off more"},
		{"for no more than the fee", "jotham", 12, 2, "Hannah", nil, "2 coins of the price are for the cart"},
		{"for somebody else", "jotham", 12, 8, "Hannah", []string{"Wendy"}, "for the buyer alone"},
		{"an armful to the room", "jotham", 5, 8, "", nil, ""},
		{"a load to the Inn", "jotham", 12, 8, "Hannah", nil, ""},
		{"a load to the Inn, for her by name", "jotham", 12, 8, "Hannah", []string{"Hannah"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildYard(t, true)
			defer stop()
			res, err := w.Send(sim.SceneQuoteCreate(tc.seller, []sim.QuoteLineInput{{ItemName: "firewood", Qty: tc.qty}}, tc.amount, false, tc.target, tc.consumer, at))
			if tc.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusal) {
					t.Errorf("got %v, want a refusal with %q", err, tc.refusal)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			took, err := w.Send(sim.PayWithItem("hannah", "", "", 0, 8, false, nil, nil, res.(sim.SceneQuoteCreateResult).QuoteID, 0, "", at))
			if err != nil {
				t.Fatal(err)
			}
			byCart := tc.qty > 5
			r := took.(sim.PayWithItemResult)
			if (r.CartFee > 0) != byCart || r.TookHome == byCart {
				t.Errorf("taken with fee %d, handed over %v", r.CartFee, r.TookHome)
			}
			if got := readBundleActorState(t, w, "hannah").inv["firewood"]; (got == 0) != byCart {
				t.Errorf("she holds %d", got)
			}
		})
	}
}

// What each party reads when the cart never came.
func TestCartLoadLapsedNarration(t *testing.T) {
	for role, want := range map[string]string{
		sim.OrderRoleBuyer:  "The ox cart never brought you the 12 bundles of firewood you paid Jotham for, so your 8 coins came back to you.",
		sim.OrderRoleSeller: "The ox cart never got 12 bundles of firewood to Jotham in time, so the 8 coins they paid went back to them.",
	} {
		c := sim.OrderLapsedChange{Role: role, Lot: "12 bundles of firewood", CounterpartyName: "Jotham", Amount: 8, Refunded: 8, ByCart: true}
		if got := c.Line(); got != want {
			t.Errorf("%s: %q, want %q", role, got, want)
		}
	}
}

// The coins stay with the order until it closes, whatever the seller does with his own
// purse meanwhile, and are paid out once.
func TestCartLoad_WhoGetsTheCoins(t *testing.T) {
	at := time.Now().UTC()
	for _, tc := range []struct {
		name           string
		change         func(*sim.World)
		end            sim.OrderState
		hannah, jotham int
	}{
		{"it lapses after he has spent all he had", func(w *sim.World) { w.Actors["jotham"].Coins = 0 }, sim.OrderStateExpired, 100, 0},
		{"it is delivered", nil, sim.OrderStateDelivered, 92, 18},
		{"a court closes it", nil, sim.OrderStateClosedByCourt, 92, 18},
		{"it lapses and she is gone", func(w *sim.World) { delete(w.Actors, "hannah") }, sim.OrderStateExpired, 0, 18},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildYard(t, true)
			defer stop()
			placed, err := buyWood(w, "hannah", "Jotham", "firewood", 12, 8, at)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Send(sim.AcceptPay("jotham", placed.LedgerID, at)); err != nil {
				t.Fatal(err)
			}
			if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
				if tc.change != nil {
					tc.change(w)
				}
				for range 2 {
					sim.FinalizeOrderTerminalForTest(w, w.Orders[sim.OrderID(placed.LedgerID)], tc.end, at)
				}
				if a := w.Actors["hannah"]; a != nil && a.Coins != tc.hannah {
					t.Errorf("she has %d coins, want %d", a.Coins, tc.hannah)
				}
				if got := w.Actors["jotham"].Coins; got != tc.jotham {
					t.Errorf("he has %d coins, want %d", got, tc.jotham)
				}
				// He is told that the coins went back to her exactly when they did.
				told := slices.ContainsFunc(w.Actors["jotham"].Notices, func(n sim.ChangeNotice) bool { return n.Data.Kind() == sim.NoticeKindOrderLapsed })
				if back := tc.hannah == 100; told != back {
					t.Errorf("he is told of a refund: %v, and there was one: %v", told, back)
				}
				return nil, nil
			}}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Wood that somebody pays with is carried off by the one who is paid.
func TestCartLoad_WoodAsPayment(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	swap := func(wood, bread int, at time.Time) error {
		t.Helper()
		res, err := w.Send(sim.PayWithItem("jotham", "Hannah", "bread", bread, 0, false, nil, []sim.PayItemInput{{Item: "firewood", Qty: wood}}, 0, 0, "", at))
		if err != nil {
			return err
		}
		if state, err := w.Send(sim.AcceptPay("hannah", res.(sim.PayWithItemResult).LedgerID, at)); err != nil || state != sim.PayLedgerStateAccepted {
			t.Fatalf("accept: %v, %v", state, err)
		}
		return nil
	}
	if err := swap(12, 1, at); err == nil || !strings.Contains(err.Error(), "Hannah can carry off only 5 bundles") {
		t.Errorf("12 for a loaf: %v", err)
	}
	if err := swap(4, 1, at); err != nil {
		t.Fatal(err)
	}
	if _, err := buyWood(w, "hannah", "Jotham", "firewood", 2, 2, at); err == nil || !strings.Contains(err.Error(), "only 1 bundle of firewood more") {
		t.Errorf("2 more for coins after 4 for a loaf: %v", err)
	}
	if err := swap(4, 1, at.Add(time.Hour)); err == nil || !strings.Contains(err.Error(), "only 1 bundle of firewood for now") {
		t.Errorf("an hour changes nothing: %v", err)
	}
}

// The other two ways to a sale: an answer to a counter, and an offer that meets a lot.
// Each takes the price once, leaves one order and hands nothing over.
func TestCartLoad_CounterAndLot(t *testing.T) {
	at := time.Now().UTC()
	check := func(t *testing.T, w *sim.World, coins int) {
		t.Helper()
		orders := openOrders(t, w)
		if got := readBundleActorState(t, w, "hannah"); got.coins != coins || got.inv["firewood"] != 0 || len(orders) != 1 || orders[0].CartFee != 2 || orders[0].Amount != 100-coins {
			t.Errorf("she has %d coins and %d firewood, orders %+v; want %d coins and one load for the rest", got.coins, got.inv["firewood"], orders, coins)
		}
	}
	t.Run("counter", func(t *testing.T) {
		w, stop := buildYard(t, true)
		defer stop()
		first, err := buyWood(w, "hannah", "Jotham", "firewood", 12, 6, at)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Send(sim.CounterPay("jotham", first.LedgerID, 9, nil, "", at)); err != nil {
			t.Fatal(err)
		}
		res, err := w.Send(sim.PayWithItem("hannah", "Jotham", "firewood", 12, 9, false, nil, nil, 0, first.LedgerID, "", at))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Send(sim.AcceptPay("jotham", res.(sim.PayWithItemResult).LedgerID, at)); err != nil {
			t.Fatal(err)
		}
		check(t, w, 91)
	})
	t.Run("a counter at what she offered", func(t *testing.T) {
		w, stop := buildYard(t, true)
		defer stop()
		first, err := buyWood(w, "hannah", "Jotham", "firewood", 12, 8, at)
		if err != nil {
			t.Fatal(err)
		}
		if state, err := w.Send(sim.CounterPay("jotham", first.LedgerID, 8, nil, "", at)); err != nil || state != sim.PayLedgerStateAccepted {
			t.Fatalf("%v, %v", state, err)
		}
		check(t, w, 92)
	})
	t.Run("an offer that meets his lot", func(t *testing.T) {
		w, stop := buildYard(t, true)
		defer stop()
		if _, err := w.Send(sim.SceneQuoteCreate("jotham", []sim.QuoteLineInput{{ItemName: "firewood", Qty: 12}}, 8, false, "Hannah", nil, at)); err != nil {
			t.Fatal(err)
		}
		r, err := buyWood(w, "hannah", "Jotham", "firewood", 12, 8, at)
		if err != nil || !r.FastPath {
			t.Fatalf("not settled against the lot: %+v, %v", r, err)
		}
		check(t, w, 92)
	})
}

// Firewood for a house (LLM-1581), through the real purchase: Joseph has no business
// here, and his house lays in for the winter. The order holds his coins. When the rule is
// switched off no cart comes, and after two days he has all of them back, the cart's part too.
func TestCartLoad_ToAHouse(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	set := func(f func(*sim.World)) {
		t.Helper()
		if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { f(w); return nil, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	set(func(w *sim.World) {
		wood := 0
		w.Settings.HomeWoodEnabled = true
		w.Structures["house"] = &sim.Structure{ID: "house", DisplayName: "Ellis Residence"}
		w.VillageObjects["house"] = &sim.VillageObject{ID: "house", DisplayName: "Ellis Residence", HomeWood: &wood}
		joseph := w.Actors["joseph"]
		joseph.HomeStructureID, joseph.Coins, joseph.Goods = "house", 40, sim.Goods{}
	})
	placed, err := buyWood(w, "joseph", "Jotham", "firewood", 12, 16, at)
	if err != nil {
		t.Fatal(err)
	}
	if placed.CartFee != sim.CartLoadFee || placed.CartTo != "Ellis Residence" {
		t.Errorf("the offer says fee %d to %q", placed.CartFee, placed.CartTo)
	}
	if state, err := w.Send(sim.AcceptPay("jotham", placed.LedgerID, at)); err != nil || state != sim.PayLedgerStateAccepted {
		t.Fatalf("accept: %v, %v", state, err)
	}
	purses := func() [3]int {
		return [3]int{readBundleActorState(t, w, "joseph").coins, readBundleActorState(t, w, "jotham").coins, readBundleActorState(t, w, "enos").coins}
	}
	if got := purses(); got != [3]int{24, 10, 100} {
		t.Errorf("purses after the sale: %v", got)
	}
	// It is the order that the rounds of cart_round_internal_test.go and
	// town_lays_in_internal_test.go begin with (orderLoad there, which marks the goods ready too).
	orders := openOrders(t, w)
	if len(orders) != 1 {
		t.Fatalf("orders %+v", orders)
	}
	if o := orders[0]; o.BuyerID != "joseph" || o.SellerID != "jotham" || o.Item != "firewood" || o.Qty != 12 || o.Amount != 16 || o.CartFee != 2 ||
		!slices.Equal(o.ConsumerIDs, []sim.ActorID{"joseph"}) || !o.ExpiresAt.Equal(at.Add(48*time.Hour)) {
		t.Errorf("the order is %+v", o)
	}
	set(func(w *sim.World) { w.Settings.HomeWoodEnabled = false })
	for _, tc := range []struct {
		after time.Duration
		want  [3]int
	}{{47 * time.Hour, [3]int{24, 10, 100}}, {48 * time.Hour, [3]int{40, 10, 100}}} {
		if _, err := w.Send(sim.EvaluateOrderSweep(at.Add(tc.after))); err != nil {
			t.Fatal(err)
		}
		if got := purses(); got != tc.want {
			t.Errorf("after %v the purses are %v, want %v", tc.after, got, tc.want)
		}
	}
	if got := readBundleActorState(t, w, "jotham").inv["firewood"]; got != 30 {
		t.Errorf("the yard has %d bundles, want its 30", got)
	}
}

// Order 20081 (LLM-1686): Hannah orders firewood from her own Inn, and Jotham has none with him.
// It has to come from his yard, so more than an armful is a load for the cart. What he has
// with him she can have at once, however much.
func TestCartLoad_OrderedFromHerOwnShop(t *testing.T) {
	at := time.Now().UTC()
	for name, tc := range map[string]struct {
		qty, has int
		change   func(*sim.World)
		fee      int
		refused  string
		ordered  bool // an order is open afterwards
	}{
		"eight, still to be made":          {8, 0, nil, sim.CartLoadFee, "", true},
		"eight, and he has some of them":   {8, 7, nil, sim.CartLoadFee, "", true},
		"an armful, still to be made":      {5, 0, nil, 0, "", true},
		"an armful, with 12 on her shelf":  {5, 0, func(w *sim.World) { w.Actors["hannah"].Goods.Set("firewood", 12) }, 0, "", true},
		"eight, and he has them with him":  {8, 8, nil, 0, "", false},
		"eight, and the yard has no cart":  {8, 0, func(w *sim.World) { w.Environment.Carts = nil }, 0, "more than you can carry", false},
		"eight, of a good without a limit": {8, 0, func(w *sim.World) { w.ItemKinds["firewood"].CarryMax = 0 }, 0, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			w, stop := buildYard(t, true)
			defer stop()
			mustSend(t, w, func(w *sim.World) {
				atHerInn(w, sim.TagStore)
				makesFirewood(w, tc.has)
				if tc.change != nil {
					tc.change(w)
				}
			})
			res, err := buyWood(w, "hannah", "Jotham", "firewood", tc.qty, 10, at)
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Errorf("got %+v, %v, want refused: %s", res, err, tc.refused)
				}
				return
			}
			if err != nil || res.CartFee != tc.fee {
				t.Fatalf("got %+v, %v, want fee %d", res, err, tc.fee)
			}
			if state, err := w.Send(sim.AcceptPay("jotham", res.LedgerID, at)); err != nil || state != sim.PayLedgerStateAccepted {
				t.Fatalf("accept: %v, %v", state, err)
			}
			orders := openOrders(t, w)
			if !tc.ordered {
				if got := readBundleActorState(t, w, "hannah").inv["firewood"]; len(orders) != 0 || got != tc.qty {
					t.Errorf("%d open orders and %d firewood with her, want it handed over", len(orders), got)
				}
				return
			}
			if len(orders) != 1 || orders[0].Qty != tc.qty || orders[0].CartFee != tc.fee {
				t.Errorf("orders %+v, want one of %d with fee %d", orders, tc.qty, tc.fee)
			}
		})
	}
}

// Joseph stands in his own shop, which has no use for firewood, and orders for his house
// (LLM-1581). What Jotham has with him he can have at once; a load that is still to come goes to
// the house by the cart, and not to the shop.
func TestCartLoad_ForHisHouseFromHisOwnShop(t *testing.T) {
	at := time.Now().UTC()
	for has, byCart := range map[int]bool{0: true, 7: true, 12: false} {
		t.Run(fmt.Sprintf("he has %d with him", has), func(t *testing.T) {
			w, stop := buildYard(t, true)
			defer stop()
			mustSend(t, w, func(w *sim.World) {
				zero, wood := 0, 0
				w.Settings.HomeWoodEnabled = true
				w.Structures["shop"], w.Structures["house"] = &sim.Structure{ID: "shop", DisplayName: "Workshop"}, &sim.Structure{ID: "house", DisplayName: "Ellis Residence"}
				w.Assets["shop"] = &sim.Asset{ID: "shop"}
				w.VillageObjects["shop"] = &sim.VillageObject{ID: "shop", AssetID: "shop", DisplayName: "Workshop", OwnerActorID: "joseph", LoiterOffsetX: &zero, LoiterOffsetY: &zero}
				w.VillageObjects["house"] = &sim.VillageObject{ID: "house", DisplayName: "Ellis Residence", HomeWood: &wood}
				joseph := w.Actors["joseph"]
				joseph.HomeStructureID, joseph.WorkStructureID, joseph.InsideStructureID, joseph.Coins, joseph.Goods = "house", "shop", "shop", 40, sim.Goods{}
				makesFirewood(w, has)
			})
			res, err := buyWood(w, "joseph", "Jotham", "firewood", 12, 16, at)
			if err != nil {
				t.Fatal(err)
			}
			if got := res.CartTo == "Ellis Residence" && res.CartFee == sim.CartLoadFee; got != byCart || !byCart && res.CartFee != 0 {
				t.Errorf("fee %d to %q, want the cart to the house: %v", res.CartFee, res.CartTo, byCart)
			}
			if state, err := w.Send(sim.AcceptPay("jotham", res.LedgerID, at)); err != nil || state != sim.PayLedgerStateAccepted {
				t.Fatalf("accept: %v, %v", state, err)
			}
			orders, inPack := openOrders(t, w), readBundleActorState(t, w, "joseph").inv["firewood"]
			if byCart && (len(orders) != 1 || orders[0].CartFee != sim.CartLoadFee || inPack != 0) || !byCart && (len(orders) != 0 || inPack != 12) {
				t.Errorf("orders %+v and %d in his pack, want by the cart: %v", orders, inPack, byCart)
			}
			if byCart && len(orders) == 1 {
				mustSend(t, w, func(*sim.World) {}) // a snapshot with the order in it
				if place, toHouse := sim.LoadsOfSnapshot(w.Published()).BoundFor(&orders[0]); place != "house" || !toHouse {
					t.Errorf("the cart takes it to %q, his house: %v", place, toHouse)
				}
			}
		})
	}
}

// makesFirewood has Jotham make firewood to order, with some of it on him.
func makesFirewood(w *sim.World, has int) {
	if w.Recipes == nil {
		w.Recipes = map[sim.ItemKind]*sim.ItemRecipe{}
	}
	w.Recipes["firewood"] = &sim.ItemRecipe{OutputItem: "firewood", OutputQty: 6, RateQty: 6, RatePerHours: 1}
	jotham := w.Actors["jotham"]
	jotham.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "firewood", Source: sim.RestockSourceProduce, Max: 30}}}
	jotham.Goods.Set("firewood", has)
}

// He had eight with him when she asked, and has sold some before he answers: now they would
// have to come from the yard, and the cart was not part of the deal.
func TestCartLoad_GoneBeforeHeAccepts(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	mustSend(t, w, func(w *sim.World) { atHerInn(w, sim.TagStore); makesFirewood(w, 8) })
	res, err := buyWood(w, "hannah", "Jotham", "firewood", 8, 10, at)
	if err != nil || res.CartFee != 0 {
		t.Fatalf("%+v, %v", res, err)
	}
	mustSend(t, w, func(w *sim.World) { w.Actors["jotham"].Goods.Set("firewood", 3) })
	if _, err := w.Send(sim.AcceptPay("jotham", res.LedgerID, at)); err == nil || !strings.Contains(err.Error(), "more than anybody can carry") {
		t.Errorf("accept: %v, want it refused", err)
	}
	if n := len(openOrders(t, w)); n != 0 {
		t.Errorf("%d open orders, want none", n)
	}
}

// Goods that she pays with are handed over at the deal, so a keeper in his own shop takes them
// all, also when he could make her some of them himself.
func TestCartLoad_PaidInHisOwnShop(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	mustSend(t, w, func(w *sim.World) {
		atHerInn(w, sim.TagStore)
		makesFirewood(w, 8)
	})
	if _, err := w.Send(sim.PayWithItem("jotham", "Hannah", "bread", 1, 0, false, nil, []sim.PayItemInput{{Item: "firewood", Qty: 8}}, 0, 0, "", at)); err != nil {
		t.Errorf("eight firewood for a loaf, to her in her Inn: %v", err)
	}
}

// A lot that he has yet to make is offered to the keeper by name, for the cart.
func TestCartLoad_LotToBeMadeForHerShop(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	mustSend(t, w, func(w *sim.World) { atHerInn(w, sim.TagStore); makesFirewood(w, 0) })
	lot := []sim.QuoteLineInput{{ItemName: "firewood", Qty: 8}}
	if _, err := w.Send(sim.SceneQuoteCreate("jotham", lot, 10, false, "", nil, at)); err == nil || !strings.Contains(err.Error(), "name that buyer") {
		t.Errorf("to the room: %v, want him told to name her", err)
	}
	if _, err := w.Send(sim.SceneQuoteCreate("jotham", lot, 10, false, "Hannah", nil, at)); err != nil {
		t.Errorf("to her: %v", err)
	}
}

// The other way round: the cart was agreed on, and by the accept he has the wood with him. The
// load still goes by the cart, whose fee is in the price.
func TestCartLoad_AgreedAndThenHeHasThem(t *testing.T) {
	w, stop := buildYard(t, true)
	defer stop()
	at := time.Now().UTC()
	mustSend(t, w, func(w *sim.World) { atHerInn(w, sim.TagStore); makesFirewood(w, 0) })
	res, err := buyWood(w, "hannah", "Jotham", "firewood", 8, 10, at)
	if err != nil || res.CartFee != sim.CartLoadFee {
		t.Fatalf("%+v, %v", res, err)
	}
	mustSend(t, w, func(w *sim.World) { w.Actors["jotham"].Goods.Set("firewood", 20) })
	if _, err := w.Send(sim.AcceptPay("jotham", res.LedgerID, at)); err != nil {
		t.Fatal(err)
	}
	if orders := openOrders(t, w); len(orders) != 1 || orders[0].CartFee != sim.CartLoadFee {
		t.Errorf("orders %+v, want the load for the cart", orders)
	}
}
