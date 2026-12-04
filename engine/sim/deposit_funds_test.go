package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// deposit_funds_test.go — LLM-1127. A buyer who names a deposit needs only the
// coins the sale would take from him now. Both offer-time funds checks asked for
// the full price, so a buyer who could pay the deposit was refused before the
// seller heard the offer.

// TestDepositOffer_NeedsOnlyTheDeposit: alice holds 10 coins and offers 15 for a
// nail smith has yet to make, with 5 down. The offer reaches smith, and his accept
// takes the 5.
func TestDepositOffer_NeedsOnlyTheDeposit(t *testing.T) {
	w, stop := buildCommissionWorld(t, produceNail(), nil, 10, nil)
	defer stop()
	at := time.Now().UTC()

	res, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, 0, 0, "", at,
		sim.PayWithItemOpts{Deposit: 5}))
	if err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	r := res.(sim.PayWithItemResult)
	if r.State != sim.PayLedgerStatePending {
		t.Fatalf("result = %+v, want a pending offer", r)
	}
	if _, err := w.Send(sim.AcceptPay("smith", r.LedgerID, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	if alice, smith := readHoldings(t, w, "alice"), readHoldings(t, w, "smith"); alice.Coins != 5 || smith.Coins != 5 {
		t.Errorf("coins alice=%d smith=%d, want 5 / 5 (only the deposit moved)", alice.Coins, smith.Coins)
	}
	if o := readOrders(t, w)[sim.OrderID(r.LedgerID)]; sim.OrderBalanceDue(&o) != 10 {
		t.Errorf("order = %+v, want 10 coins due", o)
	}
}

// TestDepositOffer_WrightServiceNeedsOnlyTheDeposit: a deposit on the wright's work
// is always honored, so it is all the buyer needs to make the offer.
func TestDepositOffer_WrightServiceNeedsOnlyTheDeposit(t *testing.T) {
	w, stop := buildWrightWorld(t)
	defer stop()
	mustSend(t, w, func(world *sim.World) { world.Actors["ezekiel"].Coins = 6 })

	res, err := w.Send(sim.PayWithItem("ezekiel", "Lewis Walker", "equipment_service", 1, 10, false, nil, nil, 0, 0, "", time.Now().UTC(),
		sim.PayWithItemOpts{Deposit: 4}))
	if err != nil {
		t.Fatalf("PayWithItem: %v", err)
	}
	if r := res.(sim.PayWithItemResult); r.State != sim.PayLedgerStatePending {
		t.Errorf("result = %+v, want a pending offer", r)
	}
}

// TestDepositQuoteTake_NeedsOnlyTheDeposit is the same purse against smith's open
// quote, taken on the spot by quote_id and by a bare offer on the same terms.
func TestDepositQuoteTake_NeedsOnlyTheDeposit(t *testing.T) {
	for _, mode := range takeQuoteModes {
		t.Run(mode.name, func(t *testing.T) {
			w, stop := buildCommissionWorld(t, produceNail(), nil, 10, nil)
			defer stop()
			at := time.Now().UTC()
			quoteID := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}}, 15, at)
			var named sim.QuoteID
			if mode.explicit {
				named = quoteID
			}

			res, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, named, 0, "", at,
				sim.PayWithItemOpts{Deposit: 5}))
			if err != nil {
				t.Fatalf("PayWithItem: %v", err)
			}
			if r := res.(sim.PayWithItemResult); !r.FastPath || !r.Commissioned || r.BalanceDue != 10 {
				t.Errorf("result = %+v, want a fast-path commission with 10 coins still due", r)
			}
			if alice := readHoldings(t, w, "alice"); alice.Coins != 5 {
				t.Errorf("alice = %d coins, want 5", alice.Coins)
			}
		})
	}
}

// TestDeposit_NotHonoredNeedsFullPrice: goods handed over at the sale are paid in
// full whatever deposit is named, so the buyer must hold the full price. Every way
// to buy refuses, and nothing moves.
func TestDeposit_NotHonoredNeedsFullPrice(t *testing.T) {
	nail := sim.QuoteLineInput{ItemName: "nail", Qty: 1}
	widget := sim.QuoteLineInput{ItemName: "widget", Qty: 1}
	for _, tc := range []struct {
		name      string
		quote     []sim.QuoteLineInput // nil: no quote stands
		nameQuote bool
	}{
		{"offer", nil, false},
		{"quote take by quote_id", []sim.QuoteLineInput{nail}, true},
		{"quote take by auto-match", []sim.QuoteLineInput{nail}, false},
		{"bundle", []sim.QuoteLineInput{nail, widget}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildCommissionWorld(t, produceNailAndWidget(), map[sim.ItemKind]int{"nail": 1, "widget": 1}, 10, nil)
			defer stop()
			at := time.Now().UTC()
			var named sim.QuoteID
			if tc.quote != nil {
				quoteID := postQuote(t, w, tc.quote, 15, at)
				if tc.nameQuote {
					named = quoteID
				}
			}

			_, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, named, 0, "", at,
				sim.PayWithItemOpts{Deposit: 5}))
			if err == nil || !strings.Contains(err.Error(), "have 10 to spend, need 15") {
				t.Errorf("err = %v, want a refusal that asks for the full 15 coins", err)
			}
			if alice := readHoldings(t, w, "alice"); alice.Coins != 10 || len(alice.inv) != 0 {
				t.Errorf("alice = %d coins, %v; want 10 coins and nothing bought", alice.Coins, alice.inv)
			}
		})
	}
}

// TestDeposit_ShortOfDepositRefuses: a purse that does not cover the deposit is
// refused over the deposit, not over a quantity or a price.
func TestDeposit_ShortOfDepositRefuses(t *testing.T) {
	for _, tc := range []struct {
		name             string
		quoted, explicit bool
	}{
		{"offer", false, false},
		{"quote take by quote_id", true, true},
		{"quote take by auto-match", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildCommissionWorld(t, produceNail(), nil, 3, nil)
			defer stop()
			at := time.Now().UTC()
			var named sim.QuoteID
			if tc.quoted {
				quoteID := postQuote(t, w, []sim.QuoteLineInput{{ItemName: "nail", Qty: 1}}, 15, at)
				if tc.explicit {
					named = quoteID
				}
			}

			_, err := w.Send(sim.PayWithItem("alice", "Smith", "nail", 1, 15, false, nil, nil, named, 0, "", at,
				sim.PayWithItemOpts{Deposit: 5}))
			if err == nil || !strings.Contains(err.Error(), "deposit (have 3 to spend, need 5)") {
				t.Errorf("err = %v, want a refusal over the 5-coin deposit", err)
			}
		})
	}
}
