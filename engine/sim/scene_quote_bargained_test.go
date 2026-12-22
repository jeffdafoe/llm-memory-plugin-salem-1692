package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// scene_quote_bargained_test.go — LLM-1460: a seller who accepts a buyer's own
// offer has sold her the goods, so his posted offer of them to her is finished.
//
// Every test reads the quote after the accept command returns. The coverage
// reconcile (LLM-409) runs at the end of that same command, so a quote the accept
// leaves open with no stock behind it already reads as shortfall here, and that is
// the state the false "An offer you couldn't keep" line renders from.

const bargainQuoteID = sim.QuoteID(7)

// buildBargainWorld is Bob the seller with Alice and Carol in one conversation.
func buildBargainWorld(t *testing.T, buyerKind sim.ActorKind, stock map[sim.ItemKind]int) (*sim.World, func(), time.Time) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: buyerKind, huddleID: "h1", coins: 50,
			inventory: map[sim.ItemKind]int{"raspberries": 3}},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1", coins: 5, inventory: stock},
		{id: "carol", displayName: "Carol", kind: sim.KindNPCShared, huddleID: "h1", coins: 50},
	})
	addBundleCatalogKinds(t, w, "blueberries", "raspberries", "currants")
	return w, stop, time.Now().UTC()
}

// standing is an open quote for 14 coins.
func standing(id sim.QuoteID, seller, buyer sim.ActorID, at time.Time, lines ...sim.QuoteLine) sim.SceneQuote {
	return sim.SceneQuote{
		ID: id, SceneID: "sc1", SellerID: seller, TargetBuyer: buyer, Lines: lines, Amount: 14,
		State: sim.SceneQuoteStateActive, CreatedAt: at, ExpiresAt: at.Add(10 * time.Minute),
	}
}

// bid is Alice's pending offer to Bob, ledger 1: 10 coins for the goods.
func bid(at time.Time, item sim.ItemKind, qty int) sim.PayLedgerEntry {
	return sim.PayLedgerEntry{
		ID: 1, BuyerID: "alice", SellerID: "bob", ItemKind: item, Qty: qty, Amount: 10,
		State: sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
		SceneID: "sc1", HuddleID: "h1",
	}
}

func wantQuoteState(t *testing.T, w *sim.World, id sim.QuoteID, want sim.SceneQuoteState) {
	t.Helper()
	if got := readLiveQuotes(t, w).Quotes[id].State; got != want {
		t.Errorf("quote %d state = %q, want %q", id, got, want)
	}
}

func acceptBid(t *testing.T, w *sim.World, at time.Time) {
	t.Helper()
	res, err := w.Send(sim.AcceptPay("bob", 1, at))
	if err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if got := res.(sim.PayLedgerState); got != sim.PayLedgerStateAccepted {
		t.Fatalf("AcceptPay state = %q, want accepted", got)
	}
}

func TestAcceptedBidClosesTheSellersOffer(t *testing.T) {
	berries := func(qty int) sim.QuoteLine { return sim.QuoteLine{ItemKind: "blueberries", Qty: qty} }
	currants := sim.QuoteLine{ItemKind: "currants", Qty: 1}
	for _, tc := range []struct {
		name  string
		buyer sim.ActorID // who the offer is addressed to; "" is a public offer
		lines []sim.QuoteLine
		stock int // Bob's blueberries before the sale
		sold  int // how many Alice buys
		want  sim.SceneQuoteState
	}{
		{"his last stock", "alice", []sim.QuoteLine{berries(2)}, 2, 2, sim.SceneQuoteStateBargained},
		{"stock left on hand", "alice", []sim.QuoteLine{berries(2)}, 6, 2, sim.SceneQuoteStateBargained},
		{"part of the quantity, too little left", "alice", []sim.QuoteLine{berries(10)}, 10, 4, sim.SceneQuoteStateBargained},
		{"part of the quantity, enough left", "alice", []sim.QuoteLine{berries(10)}, 20, 4, sim.SceneQuoteStateBargained},
		{"more than the quantity", "alice", []sim.QuoteLine{berries(2)}, 6, 4, sim.SceneQuoteStateBargained},
		{"a public offer he can no longer cover", "", []sim.QuoteLine{berries(2)}, 2, 2, sim.SceneQuoteStateBargained},
		{"a public offer he can still cover", "", []sim.QuoteLine{berries(2)}, 6, 2, sim.SceneQuoteStateActive},
		{"a bundle with goods outside the sale", "alice", []sim.QuoteLine{berries(2), currants}, 6, 2, sim.SceneQuoteStateActive},
		// The rest of the bundle was never sold, so he did break that offer.
		{"a bundle with goods outside the sale, now short", "alice", []sim.QuoteLine{berries(2), currants}, 2, 2, sim.SceneQuoteStateShortfall},
		{"other goods", "alice", []sim.QuoteLine{currants}, 6, 2, sim.SceneQuoteStateActive},
		{"another buyer, stock left", "carol", []sim.QuoteLine{berries(2)}, 6, 2, sim.SceneQuoteStateActive},
		// The goods went to someone else than he promised them to: the line is true.
		{"another buyer, his last stock", "carol", []sim.QuoteLine{berries(2)}, 2, 2, sim.SceneQuoteStateShortfall},
	} {
		// A player buys through the same offer and accept as a villager.
		for kindName, buyerKind := range map[string]sim.ActorKind{"villager": sim.KindNPCShared, "player": sim.KindPC} {
			t.Run(tc.name+"/"+kindName, func(t *testing.T) {
				w, stop, at := buildBargainWorld(t, buyerKind, map[sim.ItemKind]int{"blueberries": tc.stock, "currants": 5})
				defer stop()
				seedQuote(t, w, standing(bargainQuoteID, "bob", tc.buyer, at, tc.lines...))
				seedLedgerEntry(t, w, bid(at, "blueberries", tc.sold))
				expired := captureSceneQuoteExpired(t, w)

				acceptBid(t, w, at)

				wantQuoteState(t, w, bargainQuoteID, tc.want)
				if tc.want != sim.SceneQuoteStateBargained {
					return
				}
				view := readLiveQuotes(t, w)
				if q := view.Quotes[bargainQuoteID]; !q.ResolvedAt.Equal(at) {
					t.Errorf("ResolvedAt = %v, want the accept time %v", q.ResolvedAt, at)
				}
				if len(view.SceneIdx["sc1"]) != 0 {
					t.Errorf("scene index = %v, want the closed offer gone from it", view.SceneIdx["sc1"])
				}
				if len(*expired) != 1 || (*expired)[0].Reason != sim.SceneQuoteExpiredReasonBargained {
					t.Errorf("expired events = %+v, want one %q", *expired, sim.SceneQuoteExpiredReasonBargained)
				}
			})
		}
	}
}

// The old price is gone with the offer: the buyer cannot take it as a second sale.
func TestAcceptedBid_OldOfferCannotBeTakenAgain(t *testing.T) {
	w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 6})
	defer stop()
	seedQuote(t, w, standing(bargainQuoteID, "bob", "alice", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 2}))
	seedLedgerEntry(t, w, bid(at, "blueberries", 2))
	// The same offer to Carol stands, so her take shows that this one was good to take.
	seedQuote(t, w, standing(8, "bob", "carol", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 2}))
	acceptBid(t, w, at)

	_, err := w.Send(sim.PayWithItem("alice", "", "", 0, 14, false, nil, nil, bargainQuoteID, 0, "", at))
	if err == nil || !strings.Contains(err.Error(), "no longer active") {
		t.Errorf("the buyer's take of the old offer: %v, want a refusal because it is no longer active", err)
	}
	if _, err := w.Send(sim.PayWithItem("carol", "", "", 0, 14, false, nil, nil, 8, 0, "", at)); err != nil {
		t.Errorf("Carol's take of the same offer to her: %v, want a sale", err)
	}
	if alice := readHoldings(t, w, "alice"); alice.inv["blueberries"] != 2 || alice.Coins != 40 {
		t.Errorf("alice holds %d blueberries and %d coins, want 2 and 40 (one sale)", alice.inv["blueberries"], alice.Coins)
	}
}

// A counter at or below the bid is a yes (CounterPay's coercion), so it closes the
// offer as an accept does. A real counter is not a sale and closes nothing.
func TestCounterPay_ClosesTheOfferOnlyWhenItIsAYes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		counter int
		want    sim.SceneQuoteState
	}{
		{"at the bid", 10, sim.SceneQuoteStateBargained},
		{"below the bid", 8, sim.SceneQuoteStateBargained},
		{"above the bid", 12, sim.SceneQuoteStateActive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 2})
			defer stop()
			seedQuote(t, w, standing(bargainQuoteID, "bob", "alice", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 2}))
			seedLedgerEntry(t, w, bid(at, "blueberries", 2))
			if _, err := w.Send(sim.CounterPay("bob", 1, tc.counter, nil, "", at)); err != nil {
				t.Fatalf("CounterPay: %v", err)
			}
			wantQuoteState(t, w, bargainQuoteID, tc.want)
		})
	}
}

// Several offers of the goods to her all go, and a sale of several goods closes a
// bundle of them.
func TestAcceptedBid_ClosesEveryOfferItMet(t *testing.T) {
	w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 9, "currants": 9})
	defer stop()
	berries := sim.QuoteLine{ItemKind: "blueberries", Qty: 2}
	currants := sim.QuoteLine{ItemKind: "currants", Qty: 2}
	seedQuote(t, w, standing(7, "bob", "alice", at, berries))
	seedQuote(t, w, standing(8, "bob", "alice", at, currants))
	seedQuote(t, w, standing(9, "bob", "alice", at, berries, currants))
	entry := bid(at, "", 0)
	entry.Lines = []sim.QuoteLine{berries, currants}
	seedLedgerEntry(t, w, entry)
	expired := captureSceneQuoteExpired(t, w)

	acceptBid(t, w, at)

	for _, id := range []sim.QuoteID{7, 8, 9} {
		wantQuoteState(t, w, id, sim.SceneQuoteStateBargained)
	}
	// The world keeps quotes in a map, which Go walks in a random order.
	for i, want := range []sim.QuoteID{7, 8, 9} {
		if len(*expired) != 3 || (*expired)[i].QuoteID != want {
			t.Fatalf("expired events = %+v, want quotes 7, 8, 9 in that order", *expired)
		}
	}
}

// Goods given as payment are goods handed over too: Alice offered Bob her
// raspberries for coins, then paid for his blueberries with some of them.
func TestAcceptedBid_PaidInGoods_ClosesBothSidesOffers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		to      sim.ActorID // who Alice's offer of raspberries is addressed to; "" is public
		offered int
		paid    int // of her 3 raspberries
		coins   int
		want    sim.SceneQuoteState
	}{
		{"to him, goods alone", "bob", 3, 3, 0, sim.SceneQuoteStateBargained},
		{"to him, goods and coins", "bob", 3, 3, 4, sim.SceneQuoteStateBargained},
		{"to him, enough left", "bob", 1, 2, 0, sim.SceneQuoteStateBargained},
		{"to anyone, too few left", "", 3, 3, 0, sim.SceneQuoteStateBargained},
		{"to anyone, enough left", "", 1, 2, 0, sim.SceneQuoteStateActive},
		{"promised to Carol, given to him", "carol", 3, 3, 0, sim.SceneQuoteStateShortfall},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 2})
			defer stop()
			seedQuote(t, w, standing(7, "bob", "alice", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 2}))
			seedQuote(t, w, standing(8, "alice", tc.to, at, sim.QuoteLine{ItemKind: "raspberries", Qty: tc.offered}))
			entry := bid(at, "blueberries", 2)
			entry.Amount = tc.coins
			entry.PayItems = []sim.ItemKindQty{{Kind: "raspberries", Qty: tc.paid}}
			seedLedgerEntry(t, w, entry)

			acceptBid(t, w, at)

			wantQuoteState(t, w, 7, sim.SceneQuoteStateBargained)
			wantQuoteState(t, w, 8, tc.want)
		})
	}
}

// A gift is not a sale: it closes no offer, on either side.
func TestAcceptedGift_ClosesNoOffer(t *testing.T) {
	w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 2, "raspberries": 5})
	defer stop()
	seedQuote(t, w, standing(7, "alice", "bob", at, sim.QuoteLine{ItemKind: "raspberries", Qty: 1}))
	seedQuote(t, w, standing(8, "bob", "alice", at, sim.QuoteLine{ItemKind: "raspberries", Qty: 1}))
	entry := bid(at, "", 0)
	entry.Amount = 0
	entry.IsGift = true
	entry.PayItems = []sim.ItemKindQty{{Kind: "raspberries", Qty: 2}}
	seedLedgerEntry(t, w, entry)

	res, err := w.Send(sim.AcceptGift("bob", 1, at))
	if err != nil || res.(sim.PayLedgerState) != sim.PayLedgerStateAccepted {
		t.Fatalf("AcceptGift = %v, %v, want accepted", res, err)
	}
	wantQuoteState(t, w, 7, sim.SceneQuoteStateActive)
	wantQuoteState(t, w, 8, sim.SceneQuoteStateActive)
}

// No sale, no close: an accept that fails at a gate leaves his offer standing.
func TestFailedAccept_LeavesTheOfferOpen(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spoil func(*sim.World)
		sold  int
	}{
		{"the buyer spent her coins", func(w *sim.World) { w.Actors["alice"].Coins = 0 }, 2},
		{"the buyer left", func(w *sim.World) { w.Actors["alice"].CurrentHuddleID = "" }, 2},
		{"he holds fewer than she asks for", func(*sim.World) {}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, at := buildBargainWorld(t, sim.KindNPCShared, map[sim.ItemKind]int{"blueberries": 2})
			defer stop()
			seedQuote(t, w, standing(bargainQuoteID, "bob", "alice", at, sim.QuoteLine{ItemKind: "blueberries", Qty: 2}))
			seedLedgerEntry(t, w, bid(at, "blueberries", tc.sold))
			mustSend(t, w, tc.spoil)
			if res, err := w.Send(sim.AcceptPay("bob", 1, at)); err == nil && res.(sim.PayLedgerState) == sim.PayLedgerStateAccepted {
				t.Fatal("the accept went through, want a failure")
			}
			wantQuoteState(t, w, bargainQuoteID, sim.SceneQuoteStateActive)
		})
	}
}

// A lot he offered to MAKE is never short of stock, so only this close ends it. Left
// open, she could order the same goods twice. The same lot offered to anyone stands.
func TestAcceptedBid_MakeToOrder(t *testing.T) {
	for _, tc := range []struct {
		buyer string
		want  sim.SceneQuoteState
	}{
		{"Alice", sim.SceneQuoteStateBargained},
		{"", sim.SceneQuoteStateActive},
	} {
		w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
		at := time.Now().UTC()
		res, err := w.Send(sim.SceneQuoteCreate("smith", []sim.QuoteLineInput{{ItemName: "nail", Qty: 2}}, 12, false, tc.buyer, nil, at))
		if err != nil {
			t.Fatalf("SceneQuoteCreate: %v", err)
		}
		qid := res.(sim.SceneQuoteCreateResult).QuoteID
		commissionOffer(t, w, 1, "nail", 2, 8, at)
		if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
			t.Fatalf("AcceptPay: %v", err)
		}
		if orders := readOrders(t, w); len(orders) != 1 {
			t.Fatalf("orders = %+v, want one: the nails are still to be made", orders)
		}
		wantQuoteState(t, w, qid, tc.want)
		stop()
	}
}
