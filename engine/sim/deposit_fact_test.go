package sim_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// deposit_fact_test.go — LLM-1184. What each side remembers of a sale with a
// deposit: the deposit is what was paid, and the price is what was agreed. The
// fact used to say the whole price was paid, and the delivery then added the
// balance on top of it.

// requireSaleFacts checks the only fact each side holds about the other.
func requireSaleFacts(t *testing.T, w *sim.World, buyer, seller sim.ActorID, buyerFact, sellerFact string) {
	t.Helper()
	if got := readSalientFacts(t, w, buyer, seller); !reflect.DeepEqual(got, []string{buyerFact}) {
		t.Errorf("%s remembers %q, want %q", buyer, got, buyerFact)
	}
	if got := readSalientFacts(t, w, seller, buyer); !reflect.DeepEqual(got, []string{sellerFact}) {
		t.Errorf("%s remembers %q, want %q", seller, got, sellerFact)
	}
}

// smithKeepsFacts makes the smith a shared-VA villager, so his side of the sale
// is stored too: a stateful NPC keeps no relationship facts.
func smithKeepsFacts(t *testing.T, w *sim.World) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) { world.Actors["smith"].Kind = sim.KindNPCShared })
}

// TestDepositFact_AcceptedOffer: the smith accepts 5 of 15 coins down for a nail
// he has yet to make, and later hands it over. Read together, the facts of the
// whole deal add up to the price.
func TestDepositFact_AcceptedOffer(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
	defer stop()
	smithKeepsFacts(t, w)
	at := time.Now().UTC()
	commissionOfferWithDeposit(t, w, 1, "nail", 1, 15, 5, at)
	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	const buyerPaid = "I paid Smith a deposit of 5 coins toward the 15 coins agreed for 1 nail."
	const sellerPaid = "Alice paid me a deposit of 5 coins toward the 15 coins agreed for 1 nail."
	requireSaleFacts(t, w, "alice", "smith", buyerPaid, sellerPaid)

	mustSend(t, w, func(world *sim.World) {
		world.Actors["smith"].Goods = sim.GoodsOf(map[sim.ItemKind]int{"nail": 1})
	})
	if _, err := w.Send(sim.DeliverOrder("smith", 1, at.Add(time.Hour))); err != nil {
		t.Fatalf("DeliverOrder: %v", err)
	}
	for _, side := range []struct {
		from, to sim.ActorID
		paid     string
	}{{"alice", "smith", buyerPaid}, {"smith", "alice", sellerPaid}} {
		got := readSalientFacts(t, w, side.from, side.to)
		if len(got) != 2 || got[0] != side.paid || !strings.Contains(got[1], "settled the 10-coin balance") {
			t.Errorf("%s remembers %q, want the deposit and then the 10-coin balance", side.from, got)
		}
	}
}

// TestDepositFact_QuoteTake: the same sale made by taking the smith's open quote.
func TestDepositFact_QuoteTake(t *testing.T) {
	for _, mode := range takeQuoteModes {
		t.Run(mode.name, func(t *testing.T) {
			w, stop := buildCommissionWorld(t, produceNail(), nil, 50, nil)
			defer stop()
			smithKeepsFacts(t, w)
			at := time.Now().UTC()
			quoteID := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}}, 15, at)
			var named sim.QuoteID
			if mode.explicit {
				named = quoteID
			}
			if _, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, named, 0, "", at,
				sim.PayWithItemOpts{Deposit: 5})); err != nil {
				t.Fatalf("PayWithItem: %v", err)
			}
			requireSaleFacts(t, w, "alice", "smith",
				"I paid Smith a deposit of 5 coins toward the 15 coins agreed for 1 nail.",
				"Alice paid me a deposit of 5 coins toward the 15 coins agreed for 1 nail.")
		})
	}
}

// TestDepositFact_WrightService: a deposit on the wright's work reads the same.
func TestDepositFact_WrightService(t *testing.T) {
	w, stop := buildWrightWorld(t)
	defer stop()
	bookWrightJob(t, w, "equipment_service", 10, 1)
	requireSaleFacts(t, w, "ezekiel", "lewis",
		"I paid Lewis Walker a deposit of 1 coin toward the 10 coins agreed for 1 equipment service.",
		"Ezekiel Crane paid me a deposit of 1 coin toward the 10 coins agreed for 1 equipment service.")
}

// TestDepositFact_PaidInFull: a sale paid in full names the price as paid, both
// for work still to come and when a deposit was named on goods handed over at
// once (which charges the whole price).
func TestDepositFact_PaidInFull(t *testing.T) {
	for _, tc := range []struct {
		name    string
		onHand  map[sim.ItemKind]int
		deposit int
	}{
		{"commission with no deposit", nil, 0},
		{"deposit on goods on hand", map[sim.ItemKind]int{"nail": 1}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildCommissionWorld(t, produceNail(), tc.onHand, 50, nil)
			defer stop()
			smithKeepsFacts(t, w)
			at := time.Now().UTC()
			commissionOfferWithDeposit(t, w, 1, "nail", 1, 15, tc.deposit, at)
			if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
				t.Fatalf("AcceptPay: %v", err)
			}
			requireSaleFacts(t, w, "alice", "smith",
				"I paid Smith 15 coins for 1 nail.",
				"Alice paid me 15 coins for 1 nail.")
		})
	}
}
