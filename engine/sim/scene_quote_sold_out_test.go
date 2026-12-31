package sim_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// scene_quote_sold_out_test.go — LLM-1467: a buyer takes one of the seller's posted
// offers, and his other offers of the same goods are short because of that sale.
//
// The carter's half is in carter_internal_test.go. As in scene_quote_bargained_test.go,
// each test reads the offers after the command returns, so the coverage reconcile has
// already run and an offer that the take left open and short reads as shortfall.

const (
	takenQuoteID = sim.QuoteID(7)
	otherQuoteID = sim.QuoteID(8)
)

// takeForFourteen is Alice's take of an offer for 14 coins, with nothing but its id.
func takeForFourteen(t *testing.T, w *sim.World, id sim.QuoteID, at time.Time) sim.PayWithItemResult {
	t.Helper()
	res, err := w.Send(sim.PayWithItem("alice", "", "", 0, 14, false, nil, nil, id, 0, "", at))
	if err != nil {
		t.Fatalf("take of quote %d: %v", id, err)
	}
	got := res.(sim.PayWithItemResult)
	if !got.FastPath || got.State != sim.PayLedgerStateAccepted {
		t.Fatalf("take of quote %d = %+v, want a sale on the spot", id, got)
	}
	return got
}

func TestTakenQuote_OtherOffersOfTheGoods(t *testing.T) {
	berries := func(qty int) sim.QuoteLine { return sim.QuoteLine{ItemKind: "blueberries", Qty: qty} }
	currants := sim.QuoteLine{ItemKind: "currants", Qty: 1}
	lot := func(lines ...sim.QuoteLine) []sim.QuoteLine { return lines }
	for _, tc := range []struct {
		name  string
		taken []sim.QuoteLine // the offer Alice takes
		other []sim.QuoteLine // Bob's other offer
		to    sim.ActorID     // who the other offer is addressed to; "" is public
		stock int             // Bob's blueberries before the sale; he has 5 currants
		want  sim.SceneQuoteState
	}{
		{"to her, none left", lot(berries(3)), lot(berries(2)), "alice", 3, sim.SceneQuoteStateSoldOut},
		{"to her, too few left", lot(berries(3)), lot(berries(2)), "alice", 4, sim.SceneQuoteStateSoldOut},
		{"to her, exactly enough left", lot(berries(3)), lot(berries(2)), "alice", 5, sim.SceneQuoteStateActive},
		{"to anyone, too few left", lot(berries(3)), lot(berries(2)), "", 4, sim.SceneQuoteStateSoldOut},
		{"to anyone, exactly enough left", lot(berries(3)), lot(berries(2)), "", 5, sim.SceneQuoteStateActive},
		// He promised them to Carol and sold them to Alice: the line is true.
		{"to another buyer, too few left", lot(berries(3)), lot(berries(2)), "carol", 4, sim.SceneQuoteStateShortfall},
		{"to another buyer, enough left", lot(berries(3)), lot(berries(2)), "carol", 5, sim.SceneQuoteStateActive},
		{"other goods", lot(berries(3)), lot(currants), "alice", 3, sim.SceneQuoteStateActive},
		// The currants of this one were never sold, so he did break that offer.
		{"a bundle with goods outside the sale, now short", lot(berries(3)), lot(berries(2), currants), "alice", 3, sim.SceneQuoteStateShortfall},
		{"a bundle with goods outside the sale, enough left", lot(berries(3)), lot(berries(2), currants), "alice", 5, sim.SceneQuoteStateActive},
		{"she takes a bundle that holds the goods", lot(berries(3), currants), lot(berries(2)), "alice", 3, sim.SceneQuoteStateSoldOut},
		{"she takes a bundle, the other is a bundle of the same goods", lot(berries(3), currants), lot(currants, berries(2)), "alice", 3, sim.SceneQuoteStateSoldOut},
	} {
		// She can take an offer addressed to her or a public one, and a player takes
		// an offer through the same command as a villager.
		for _, takenTo := range []sim.ActorID{"alice", ""} {
			for kindName, buyerKind := range map[string]sim.ActorKind{"villager": sim.KindNPCShared, "player": sim.KindPC} {
				name := tc.name + "/takes a public offer/" + kindName
				if takenTo != "" {
					name = tc.name + "/takes an offer to her/" + kindName
				}
				t.Run(name, func(t *testing.T) {
					w, stop, at := buildBargainWorld(t, buyerKind, map[sim.ItemKind]int{"blueberries": tc.stock, "currants": 5})
					defer stop()
					seedQuote(t, w, standing(takenQuoteID, "bob", takenTo, at, tc.taken...))
					seedQuote(t, w, standing(otherQuoteID, "bob", tc.to, at, tc.other...))
					expired := captureSceneQuoteExpired(t, w)

					takeForFourteen(t, w, takenQuoteID, at)

					wantQuoteState(t, w, takenQuoteID, sim.SceneQuoteStateTaken)
					wantQuoteState(t, w, otherQuoteID, tc.want)
					if tc.want != sim.SceneQuoteStateSoldOut {
						return
					}
					view := readLiveQuotes(t, w)
					if q := view.Quotes[otherQuoteID]; !q.ResolvedAt.Equal(at) {
						t.Errorf("ResolvedAt = %v, want the time of the take %v", q.ResolvedAt, at)
					}
					if len(view.SceneIdx["sc1"]) != 0 {
						t.Errorf("scene index = %v, want both offers gone from it", view.SceneIdx["sc1"])
					}
					if len(*expired) != 2 || (*expired)[1].Reason != sim.SceneQuoteExpiredReasonSoldOut {
						t.Errorf("expired events = %+v, want the taken offer and then one %q", *expired, sim.SceneQuoteExpiredReasonSoldOut)
					}
				})
			}
		}
	}
}

// An offer that he can still cover is still for sale: a player may take a second one
// from the Pay box. The second take empties the shelf, and only then does the third go.
func TestTakenQuote_SecondOfferCanStillBeTaken(t *testing.T) {
	w, stop, at := buildBargainWorld(t, sim.KindPC, map[sim.ItemKind]int{"blueberries": 5})
	defer stop()
	berries := func(qty int) sim.QuoteLine { return sim.QuoteLine{ItemKind: "blueberries", Qty: qty} }
	seedQuote(t, w, standing(7, "bob", "alice", at, berries(3)))
	seedQuote(t, w, standing(8, "bob", "alice", at, berries(2)))
	seedQuote(t, w, standing(9, "bob", "", at, berries(1)))

	takeForFourteen(t, w, 7, at)
	wantQuoteState(t, w, 8, sim.SceneQuoteStateActive)
	wantQuoteState(t, w, 9, sim.SceneQuoteStateActive)

	takeForFourteen(t, w, 8, at)
	wantQuoteState(t, w, 8, sim.SceneQuoteStateTaken)
	wantQuoteState(t, w, 9, sim.SceneQuoteStateSoldOut)
	if alice := readHoldings(t, w, "alice"); alice.inv["blueberries"] != 5 || alice.Coins != 22 {
		t.Errorf("alice holds %d blueberries and %d coins, want 5 and 22 (two sales)", alice.inv["blueberries"], alice.Coins)
	}
}

// Every short offer goes in one take, lowest id first, and Carol's is still a broken one.
func TestTakenQuote_ClosesEveryShortOffer(t *testing.T) {
	w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 3})
	defer stop()
	berries := func(qty int) sim.QuoteLine { return sim.QuoteLine{ItemKind: "blueberries", Qty: qty} }
	seedQuote(t, w, standing(7, "bob", "alice", at, berries(3)))
	seedQuote(t, w, standing(8, "bob", "carol", at, berries(1)))
	seedQuote(t, w, standing(9, "bob", "", at, berries(1)))
	seedQuote(t, w, standing(10, "bob", "alice", at, berries(2)))
	seedQuote(t, w, standing(11, "bob", "alice", at, berries(1)))
	expired := captureSceneQuoteExpired(t, w)

	takeForFourteen(t, w, 7, at)

	// The world keeps quotes in a map, which Go walks in a random order.
	want := []struct {
		id     sim.QuoteID
		reason string
	}{
		{7, sim.SceneQuoteExpiredReasonTaken},
		{9, sim.SceneQuoteExpiredReasonSoldOut},
		{10, sim.SceneQuoteExpiredReasonSoldOut},
		{11, sim.SceneQuoteExpiredReasonSoldOut},
		{8, sim.SceneQuoteExpiredReasonShortfall},
	}
	if len(*expired) != len(want) {
		t.Fatalf("expired events = %+v, want %+v", *expired, want)
	}
	for i, e := range want {
		if got := (*expired)[i]; got.QuoteID != e.id || got.Reason != e.reason {
			t.Errorf("event %d = quote %d %q, want quote %d %q", i, got.QuoteID, got.Reason, e.id, e.reason)
		}
	}
}

// Only the seller's own offers: Carol sells the same goods and has sold nothing.
func TestTakenQuote_LeavesOtherSellersAlone(t *testing.T) {
	w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 3})
	defer stop()
	mustSend(t, w, func(world *sim.World) {
		world.Actors["carol"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"blueberries": 2})
	})
	berries := func(qty int) sim.QuoteLine { return sim.QuoteLine{ItemKind: "blueberries", Qty: qty} }
	seedQuote(t, w, standing(7, "bob", "alice", at, berries(3)))
	seedQuote(t, w, standing(8, "carol", "alice", at, berries(2)))

	takeForFourteen(t, w, 7, at)

	wantQuoteState(t, w, 8, sim.SceneQuoteStateActive)
}

// The two other ways into a take: an offer in words that matches an open one
// (ZBBS-HOME-424), and goods eaten on the spot.
func TestTakenQuote_ByMatchAndEatenHere(t *testing.T) {
	for _, tc := range []struct {
		name    string
		eatHere bool
	}{{"matched, carried off", false}, {"matched, eaten here", true}} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 3})
			defer stop()
			taken := standing(7, "bob", "alice", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 3})
			taken.ConsumeNow = tc.eatHere
			seedQuote(t, w, taken)
			seedQuote(t, w, standing(8, "bob", "alice", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 2}))

			res, err := w.Send(sim.PayWithItem("alice", "Bob", "blueberries", 3, 14, tc.eatHere, nil, nil, 0, 0, "", at))
			if err != nil {
				t.Fatalf("PayWithItem: %v", err)
			}
			if got := res.(sim.PayWithItemResult); !got.FastPath {
				t.Fatalf("result = %+v, want the open offer taken", got)
			}

			wantQuoteState(t, w, 7, sim.SceneQuoteStateTaken)
			wantQuoteState(t, w, 8, sim.SceneQuoteStateSoldOut)
		})
	}
}

// Goods that he keeps for his own use are not for sale, so they do not cover an offer.
// Lewis holds 14 nails and keeps 10. He sells 3 of the 4 that he can spare.
func TestTakenQuote_GoodsKeptForUseDoNotCoverAnOffer(t *testing.T) {
	w, stop := keptNailsWorld(t, 14, sim.RestockEntry{Item: "nail", Source: sim.RestockSourceBuy, Max: 10})
	defer stop()
	at := time.Now().UTC()
	nails := func(qty int) sim.QuoteLine { return sim.QuoteLine{ItemKind: "nail", Qty: qty} }
	seedQuote(t, w, standing(7, "lewis", "hannah", at, nails(3)))
	seedQuote(t, w, standing(8, "lewis", "hannah", at, nails(2)))
	seedQuote(t, w, standing(9, "lewis", "", at, nails(1)))

	if _, err := w.Send(sim.PayWithItem("hannah", "", "", 0, 14, false, nil, nil, 7, 0, "", at)); err != nil {
		t.Fatalf("take: %v", err)
	}

	if lewis := readHoldings(t, w, "lewis"); lewis.inv["nail"] != 11 {
		t.Fatalf("Lewis holds %d nails, want 11", lewis.inv["nail"])
	}
	wantQuoteState(t, w, 8, sim.SceneQuoteStateSoldOut)
	wantQuoteState(t, w, 9, sim.SceneQuoteStateActive)
}

// A take of a lot still to be made moves no goods, but the order claims what he holds:
// Smith has 2 nails and sells 3. His offer of the 2 on the shelf is finished. His offer
// to make 4 more stands, since he can still make them. A deposit changes only the coins.
func TestTakenQuote_MadeToOrder(t *testing.T) {
	for _, deposit := range []int{0, 5} {
		w, stop := buildCommissionWorld(t, produceNail(), map[sim.ItemKind]int{"nail": 2}, 50, nil)
		at := time.Now().UTC()
		post := func(qty int, to string) sim.QuoteID {
			res, err := w.Send(sim.SceneQuoteCreate("smith", []sim.QuoteLineInput{{ItemName: "nail", Qty: qty}}, 14, false, to, nil, at))
			if err != nil {
				t.Fatalf("SceneQuoteCreate of %d nails: %v", qty, err)
			}
			return res.(sim.SceneQuoteCreateResult).QuoteID
		}
		taken := post(3, "Alice")
		onTheShelf := post(2, "")
		toMake := post(4, "")

		res, err := w.Send(sim.PayWithItem("alice", "", "", 0, 14, false, nil, nil, taken, 0, "", at, sim.PayWithItemOpts{Deposit: deposit}))
		if err != nil {
			t.Fatalf("take with deposit %d: %v", deposit, err)
		}
		if got := res.(sim.PayWithItemResult); !got.Commissioned {
			t.Fatalf("take = %+v, want an order for the nails", got)
		}
		if smith := readHoldings(t, w, "smith"); smith.inv["nail"] != 2 {
			t.Fatalf("Smith holds %d nails, want the 2 he had", smith.inv["nail"])
		}

		wantQuoteState(t, w, onTheShelf, sim.SceneQuoteStateSoldOut)
		wantQuoteState(t, w, toMake, sim.SceneQuoteStateActive)
		stop()
	}
}

// No sale, no close. The last row is the take paid in goods: an offer has a price in
// coins, so the engine refuses it, and goods for goods goes through an accept instead.
func TestFailedTake_LeavesTheOtherOfferOpen(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spoil func(*sim.World)
		coins int
		goods []sim.PayItemInput
	}{
		{"she has too few coins", func(w *sim.World) { w.Actors["alice"].Coins = 3 }, 14, nil},
		{"she pays under the price", func(*sim.World) {}, 9, nil},
		{"she left", func(w *sim.World) { w.Actors["alice"].CurrentHuddleID = "" }, 14, nil},
		{"she pays in goods", func(*sim.World) {}, 14, []sim.PayItemInput{{Item: "raspberries", Qty: 3}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 3})
			defer stop()
			seedQuote(t, w, standing(7, "bob", "alice", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 3}))
			seedQuote(t, w, standing(8, "bob", "alice", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 2}))
			mustSend(t, w, tc.spoil)
			holdings := func() string {
				alice, bob := readHoldings(t, w, "alice"), readHoldings(t, w, "bob")
				return fmt.Sprintf("Alice %d coins %v, Bob %d coins %v", alice.Coins, alice.inv, bob.Coins, bob.inv)
			}
			before := holdings()

			if _, err := w.Send(sim.PayWithItem("alice", "Bob", "blueberries", 3, tc.coins, false, nil, tc.goods, 7, 0, "", at)); err == nil {
				t.Fatal("the take went through, want a refusal")
			}

			if after := holdings(); after != before {
				t.Errorf("a refused take moved something:\nbefore %s\nafter  %s", before, after)
			}
			wantQuoteState(t, w, 7, sim.SceneQuoteStateActive)
			wantQuoteState(t, w, 8, sim.SceneQuoteStateActive)
		})
	}
}
