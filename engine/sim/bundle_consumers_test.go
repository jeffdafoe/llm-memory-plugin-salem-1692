package sim_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// bundle_consumers_test.go — LLM-1126. A bundle quote that names who gets the
// goods can be taken only by someone it names, with everyone it names present.
// A refused take moves no coins and no goods and leaves the quote open.

// bundleForWorld is Prudence's open berry bundle at 8 coins, for the
// named people, in one conversation with Bea, Cyrus and Dan.
func bundleForWorld(t *testing.T, at time.Time, consumeNow bool, consumers ...sim.ActorID) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "pru", displayName: "Prudence", kind: sim.KindNPCShared, huddleID: "h1",
			inventory: map[sim.ItemKind]int{"blueberries": 5, "raspberries": 5}},
		{id: "bea", displayName: "Bea", kind: sim.KindNPCShared, huddleID: "h1", coins: 50},
		{id: "cyrus", displayName: "Cyrus", kind: sim.KindNPCShared, huddleID: "h1", coins: 50},
		{id: "dan", displayName: "Dan", kind: sim.KindNPCShared, huddleID: "h1", coins: 50},
	})
	addBundleCatalogKinds(t, w, "blueberries", "raspberries")
	seedQuote(t, w, sim.SceneQuote{
		ID:          7,
		SceneID:     "sc1",
		SellerID:    "pru",
		Lines:       []sim.QuoteLine{{ItemKind: "blueberries", Qty: 1}, {ItemKind: "raspberries", Qty: 1}},
		ConsumeNow:  consumeNow,
		ConsumerIDs: consumers,
		Amount:      8,
		State:       sim.SceneQuoteStateActive,
		ExpiresAt:   at.Add(10 * time.Minute),
	})
	return w, stop
}

func takeBundle(w *sim.World, buyer sim.ActorID, at time.Time) error {
	_, err := w.Send(sim.PayWithItem(buyer, "", "", 0, 8, false, nil, nil, 7, 0, "", at))
	return err
}

// assertBundleNotTaken checks that a refused take changed nothing.
func assertBundleNotTaken(t *testing.T, w *sim.World, buyer sim.ActorID) {
	t.Helper()
	if got := readBundleActorState(t, w, buyer).coins; got != 50 {
		t.Errorf("%s has %d coins, want 50 — a refused take moved coins", buyer, got)
	}
	seller := readBundleActorState(t, w, "pru")
	if seller.coins != 0 || seller.inv["blueberries"] != 5 || seller.inv["raspberries"] != 5 {
		t.Errorf("seller = %+v, want no coins and all her stock", seller)
	}
	if n := len(readPayLedger(t, w)); n != 0 {
		t.Errorf("ledger entries = %d, want 0", n)
	}
	if st := readLiveQuotes(t, w).Quotes[7].State; st != sim.SceneQuoteStateActive {
		t.Errorf("quote state = %s, want active", st)
	}
}

// forEachDisposition runs the case for a take-home and an eat-here bundle: the
// two are delivered by different code.
func forEachDisposition(t *testing.T, run func(t *testing.T, consumeNow bool)) {
	t.Run("take home", func(t *testing.T) { run(t, false) })
	t.Run("eat here", func(t *testing.T) { run(t, true) })
}

func TestBundleForOthers_BuyerNotNamedCannotTake(t *testing.T) {
	forEachDisposition(t, func(t *testing.T, consumeNow bool) {
		at := time.Now().UTC()
		w, stop := bundleForWorld(t, at, consumeNow, "bea")
		defer stop()

		err := takeBundle(w, "dan", at)
		if err == nil {
			t.Fatal("Dan took a bundle that is for Bea")
		}
		if !strings.Contains(err.Error(), "Bea") {
			t.Errorf("error = %q, want it to say who the bundle is for", err)
		}
		assertBundleNotTaken(t, w, "dan")
	})
}

func TestBundleForOthers_NamedPersonLeftTheConversation(t *testing.T) {
	forEachDisposition(t, func(t *testing.T, consumeNow bool) {
		at := time.Now().UTC()
		w, stop := bundleForWorld(t, at, consumeNow, "bea", "cyrus")
		defer stop()
		if _, err := w.Send(sim.LeaveHuddle("cyrus", at)); err != nil {
			t.Fatalf("LeaveHuddle: %v", err)
		}

		err := takeBundle(w, "bea", at)
		if err == nil {
			t.Fatal("Bea took a bundle that is also for Cyrus, who has left")
		}
		if !strings.Contains(err.Error(), "Cyrus") {
			t.Errorf("error = %q, want it to say who is missing", err)
		}
		assertBundleNotTaken(t, w, "bea")
	})
}

func TestBundleForOthers_NamedPersonLeftTheWorld(t *testing.T) {
	forEachDisposition(t, func(t *testing.T, consumeNow bool) {
		at := time.Now().UTC()
		w, stop := bundleForWorld(t, at, consumeNow, "bea", "cyrus")
		defer stop()
		if _, err := w.Send(sim.DeleteActor("cyrus")); err != nil {
			t.Fatalf("DeleteActor: %v", err)
		}

		if err := takeBundle(w, "bea", at); err == nil {
			t.Fatal("Bea took a bundle that is also for Cyrus, who is gone")
		}
		assertBundleNotTaken(t, w, "bea")
	})
}

// A take the commit refuses leaves no accepted sale on the ledger.
func TestBundleForOthers_RefusedCommitLeavesNoSale(t *testing.T) {
	forEachDisposition(t, func(t *testing.T, consumeNow bool) {
		at := time.Now().UTC()
		w, stop := bundleForWorld(t, at, consumeNow, "bea", "cyrus")
		defer stop()
		// Take home: Cyrus has no room for his own share. Eat here: Bea has no
		// room for what is left over.
		full := sim.ActorID("cyrus")
		if consumeNow {
			full = "bea"
		}
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors[full].Goods = sim.GoodsOf(map[sim.ItemKind]int{"raspberries": math.MaxInt})
			return nil, nil
		}}); err != nil {
			t.Fatal(err)
		}

		if err := takeBundle(w, "bea", at); err == nil {
			t.Fatal("the take settled, want a refusal")
		}
		assertBundleNotTaken(t, w, "bea")
	})
}

// A round for the table still works: Bea pays, and each named person gets theirs.
func TestBundleForOthers_NamedBuyerTakesForAll(t *testing.T) {
	at := time.Now().UTC()
	w, stop := bundleForWorld(t, at, false, "bea", "cyrus")
	defer stop()

	if err := takeBundle(w, "bea", at); err != nil {
		t.Fatalf("take: %v", err)
	}
	bea := readBundleActorState(t, w, "bea")
	cyrus := readBundleActorState(t, w, "cyrus")
	if bea.coins != 42 || cyrus.coins != 50 {
		t.Errorf("coins: bea=%d cyrus=%d, want 42 / 50", bea.coins, cyrus.coins)
	}
	for name, st := range map[string]pwiBundleState{"bea": bea, "cyrus": cyrus} {
		if st.inv["blueberries"] != 1 || st.inv["raspberries"] != 1 {
			t.Errorf("%s inventory = %v, want one of each", name, st.inv)
		}
	}
}

// A bundle aimed at someone it does not name could never be taken, so the seller
// cannot post one.
func TestSceneQuoteCreate_Bundle_TargetBuyerMustBeNamed(t *testing.T) {
	w, stop := buildQuoteTestWorld(t, "h1", "sc1", []quoteTestActor{
		{id: "aldous", displayName: "Aldous", kind: sim.KindNPCStateful, huddleID: "h1", inventory: map[sim.ItemKind]int{"ale": 5, "bread": 5}},
		{id: "bea", displayName: "Bea", kind: sim.KindNPCStateful, huddleID: "h1"},
		{id: "dan", displayName: "Dan", kind: sim.KindNPCStateful, huddleID: "h1"},
	})
	defer stop()
	at := time.Now().UTC()
	lines := []sim.QuoteLineInput{{ItemName: "ale", Qty: 1}, {ItemName: "bread", Qty: 1}}

	_, err := w.Send(sim.SceneQuoteCreate("aldous", lines, 8, true, "Dan", []string{"Bea"}, at))
	if err == nil || !strings.Contains(err.Error(), "Dan") {
		t.Fatalf("err = %v, want a refusal that names Dan", err)
	}
	if n := len(readLiveQuotes(t, w).Quotes); n != 0 {
		t.Errorf("quotes = %d, want 0", n)
	}

	if _, err := w.Send(sim.SceneQuoteCreate("aldous", lines, 8, true, "Dan", []string{"Dan", "Bea"}, at)); err != nil {
		t.Errorf("target among the named people: %v", err)
	}
	// One good keeps its own rule: the buyer names the same people in the take.
	if _, err := w.Send(sim.SceneQuoteCreate("aldous", lines[:1], 4, true, "Dan", []string{"Bea"}, at)); err != nil {
		t.Errorf("a single good for someone else: %v", err)
	}
}
