package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pay_with_item_quote_take_withdraw_test.go — LLM-1122: taking a seller's quote
// settles the buyer's own open offers for the same goods, so the seller cannot
// accept one of them afterwards and charge for the purchase twice.

// buildQuoteTakeHaggleWorld is Alice buying from Bob, who has blueberries and
// raspberries. Quote 7 is 1 blueberries for 4 coins.
func buildQuoteTakeHaggleWorld(t *testing.T) (*sim.World, func(), time.Time) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", coins: 50},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1",
			inventory: map[sim.ItemKind]int{"blueberries": 9, "raspberries": 9}},
	})
	addBundleCatalogKinds(t, w, "blueberries", "raspberries")
	at := time.Now().UTC()
	seedQuote(t, w, sim.SceneQuote{
		ID: 7, SceneID: "sc1", SellerID: "bob",
		Lines: []sim.QuoteLine{{ItemKind: "blueberries", Qty: 1}}, Amount: 4, State: sim.SceneQuoteStateActive,
		CreatedAt: at, ExpiresAt: at.Add(10 * time.Minute),
	})
	return w, stop, at
}

// offer stakes a pending offer of Alice's to Bob and returns its ledger id.
func offer(t *testing.T, w *sim.World, item string, qty, amount int, inResponseTo sim.LedgerID, at time.Time) sim.LedgerID {
	t.Helper()
	res, err := w.Send(sim.PayWithItem("alice", "Bob", item, qty, amount, false, nil, nil, 0, inResponseTo, "", at))
	if err != nil {
		t.Fatalf("offer %d for %d %s: %v", amount, qty, item, err)
	}
	out := res.(sim.PayWithItemResult)
	if out.State != sim.PayLedgerStatePending {
		t.Fatalf("offer state = %q, want pending", out.State)
	}
	return out.LedgerID
}

// takeQuote is the explicit take: the buyer names the quote by id.
func takeQuote(t *testing.T, w *sim.World, quoteID sim.QuoteID, amount int, at time.Time) {
	t.Helper()
	res, err := w.Send(sim.PayWithItem("alice", "", "", 0, amount, false, nil, nil, quoteID, 0, "", at))
	if err != nil {
		t.Fatalf("take quote %d: %v", quoteID, err)
	}
	if out := res.(sim.PayWithItemResult); !out.FastPath || out.State != sim.PayLedgerStateAccepted {
		t.Fatalf("take result = %+v, want fast-path accepted", out)
	}
}

func wantLedgerState(t *testing.T, w *sim.World, id sim.LedgerID, want sim.PayLedgerState) {
	t.Helper()
	if got := readPayLedger(t, w)[id].State; got != want {
		t.Errorf("ledger %d state = %q, want %q", id, got, want)
	}
}

func wantAliceCoins(t *testing.T, w *sim.World, want int) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		if got := world.Actors["alice"].Coins; got != want {
			t.Errorf("Alice's coins = %d, want %d", got, want)
		}
	})
}

// The ticket's sequence: an offer below the quote, then the quote itself.
func TestPayWithItem_QuoteTake_WithdrawsLowerOffer(t *testing.T) {
	w, stop, at := buildQuoteTakeHaggleWorld(t)
	defer stop()

	low := offer(t, w, "blueberries", 1, 3, 0, at)
	takeQuote(t, w, 7, 4, at)

	wantLedgerState(t, w, low, sim.PayLedgerStateWithdrawnByBuyer)
	if _, err := w.Send(sim.AcceptPay("bob", low, at)); err == nil {
		t.Error("Bob accepted the old offer after the quote was taken")
	}
	wantAliceCoins(t, w, 46)
}

// An offer for a different quantity is a separate order and stays open.
func TestPayWithItem_QuoteTake_KeepsDistinctOffer(t *testing.T) {
	w, stop, at := buildQuoteTakeHaggleWorld(t)
	defer stop()

	three := offer(t, w, "blueberries", 3, 9, 0, at)
	takeQuote(t, w, 7, 4, at)

	wantLedgerState(t, w, three, sim.PayLedgerStatePending)
}

// Alice's answer to a counter is a pending offer too, and Bob can accept it.
func TestPayWithItem_QuoteTake_WithdrawsAnswerToCounter(t *testing.T) {
	w, stop, at := buildQuoteTakeHaggleWorld(t)
	defer stop()

	first := offer(t, w, "blueberries", 1, 2, 0, at)
	if _, err := w.Send(sim.CounterPay("bob", first, 5, nil, "", at)); err != nil {
		t.Fatalf("CounterPay: %v", err)
	}
	second := offer(t, w, "blueberries", 1, 3, first, at)
	takeQuote(t, w, 7, 4, at)

	wantLedgerState(t, w, second, sim.PayLedgerStateWithdrawnByBuyer)
	wantLedgerState(t, w, first, sim.PayLedgerStateCountered) // answered: history
	wantAliceCoins(t, w, 46)
}

// A counter Alice has not answered is closed by the take: left open, her next
// turn still shows it and she can agree to buy the same goods again.
func TestPayWithItem_QuoteTake_ClosesUnansweredCounter(t *testing.T) {
	w, stop, at := buildQuoteTakeHaggleWorld(t)
	defer stop()

	first := offer(t, w, "blueberries", 1, 2, 0, at)
	if _, err := w.Send(sim.CounterPay("bob", first, 4, nil, "", at)); err != nil {
		t.Fatalf("CounterPay: %v", err)
	}
	takeQuote(t, w, 7, 4, at)

	wantLedgerState(t, w, first, sim.PayLedgerStateWithdrawnByBuyer)
	_, err := w.Send(sim.PayWithItem("alice", "Bob", "blueberries", 1, 4, false, nil, nil, 0, first, "", at))
	if err == nil || !strings.Contains(err.Error(), "is not countered") {
		t.Errorf("answering the closed counter: err = %v, want a not-countered reject", err)
	}
}

// A bundle covers an offer for one of its goods, up to the quantity it carries.
func TestPayWithItem_QuoteTake_BundleWithdrawsCoveredOffer(t *testing.T) {
	w, stop, at := buildQuoteTakeHaggleWorld(t)
	defer stop()
	seedQuote(t, w, sim.SceneQuote{
		ID: 8, SceneID: "sc1", SellerID: "bob",
		Lines:  []sim.QuoteLine{{ItemKind: "blueberries", Qty: 2}, {ItemKind: "raspberries", Qty: 1}},
		Amount: 10, State: sim.SceneQuoteStateActive,
		CreatedAt: at, ExpiresAt: at.Add(10 * time.Minute),
	})

	covered := offer(t, w, "blueberries", 1, 3, 0, at)
	larger := offer(t, w, "raspberries", 3, 6, 0, at)
	takeQuote(t, w, 8, 10, at)

	wantLedgerState(t, w, covered, sim.PayLedgerStateWithdrawnByBuyer)
	wantLedgerState(t, w, larger, sim.PayLedgerStatePending)
	wantAliceCoins(t, w, 40)
}
