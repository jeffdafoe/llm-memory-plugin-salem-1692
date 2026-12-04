package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_for_people_test.go — LLM-1188. A quote for one good that names who it is
// for is taken as the prompt says: the quote_id, the good and the price, with no
// consumers. The quote says who gets the goods.

// berriesForWorld is Prudence's open quote of 2 blueberries a head at 8 coins, for
// the named people, in one conversation with Bea, Cyrus and Dan.
func berriesForWorld(t *testing.T, at time.Time, consumers ...sim.ActorID) (*sim.World, func()) {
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
		Lines:       []sim.QuoteLine{{ItemKind: "blueberries", Qty: 2}},
		ConsumerIDs: consumers,
		Amount:      8,
		State:       sim.SceneQuoteStateActive,
		ExpiresAt:   at.Add(10 * time.Minute),
	})
	return w, stop
}

// takeBerries is the call the prompt gives: quote_id, item, qty and amount.
func takeBerries(w *sim.World, buyer sim.ActorID, at time.Time, consumers ...string) error {
	_, err := w.Send(sim.PayWithItem(buyer, "", "blueberries", 2, 8, false, consumers, nil, 7, 0, "", at))
	return err
}

func TestQuoteForPeople_BuyerAlone(t *testing.T) {
	for name, consumers := range map[string][]string{"as the prompt says": nil, "naming herself": {"Bea"}} {
		t.Run(name, func(t *testing.T) {
			at := time.Now().UTC()
			w, stop := berriesForWorld(t, at, "bea")
			defer stop()

			if err := takeBerries(w, "bea", at, consumers...); err != nil {
				t.Fatalf("take: %v", err)
			}
			if bea := readBundleActorState(t, w, "bea"); bea.coins != 42 || bea.inv["blueberries"] != 2 {
				t.Errorf("Bea = %+v, want 42 coins and 2 blueberries", bea)
			}
		})
	}
}

// A quote that names no one is for its buyer, so a buyer who names only themself
// asks for the same thing.
func TestQuoteForPeople_OpenQuoteBuyerNamesHerself(t *testing.T) {
	at := time.Now().UTC()
	w, stop := berriesForWorld(t, at)
	defer stop()

	if err := takeBerries(w, "bea", at, "Bea"); err != nil {
		t.Fatalf("take: %v", err)
	}
}

func TestQuoteForPeople_BuyerTakesForAll(t *testing.T) {
	at := time.Now().UTC()
	w, stop := berriesForWorld(t, at, "bea", "cyrus")
	defer stop()

	if err := takeBerries(w, "bea", at); err != nil {
		t.Fatalf("take: %v", err)
	}
	bea := readBundleActorState(t, w, "bea")
	cyrus := readBundleActorState(t, w, "cyrus")
	if bea.coins != 42 || cyrus.coins != 50 {
		t.Errorf("coins: bea=%d cyrus=%d, want 42 / 50", bea.coins, cyrus.coins)
	}
	if bea.inv["blueberries"] != 2 || cyrus.inv["blueberries"] != 2 {
		t.Errorf("blueberries: bea=%d cyrus=%d, want 2 each", bea.inv["blueberries"], cyrus.inv["blueberries"])
	}
	if pru := readBundleActorState(t, w, "pru"); pru.coins != 8 || pru.inv["blueberries"] != 1 {
		t.Errorf("Prudence = %+v, want 8 coins and 1 blueberry left", pru)
	}
}

// The stock must cover everyone the quote names, not the buyer alone.
func TestQuoteForPeople_StockMustCoverAll(t *testing.T) {
	at := time.Now().UTC()
	w, stop := berriesForWorld(t, at, "bea", "cyrus")
	defer stop()

	// One command, because a quote that its seller cannot cover is closed between
	// commands.
	mustSend(t, w, func(world *sim.World) {
		world.Actors["pru"].Inventory["blueberries"] = 3
		_, err := sim.PayWithItem("bea", "", "blueberries", 2, 8, false, nil, nil, 7, 0, "", at).Fn(world)
		if err == nil || !strings.Contains(err.Error(), "need 4") {
			t.Errorf("err = %v, want a refusal that needs 4", err)
		}
	})
}

func TestQuoteForPeople_NamedPersonLeft(t *testing.T) {
	at := time.Now().UTC()
	w, stop := berriesForWorld(t, at, "bea", "cyrus")
	defer stop()
	if _, err := w.Send(sim.LeaveHuddle("cyrus", at)); err != nil {
		t.Fatalf("LeaveHuddle: %v", err)
	}

	if err := takeBerries(w, "bea", at); err == nil || !strings.Contains(err.Error(), "Cyrus") {
		t.Fatalf("err = %v, want a refusal that names Cyrus", err)
	}
	assertBundleNotTaken(t, w, "bea")
}

// Someone the quote does not name pays only if they say who it is for, and the
// refusal tells them how.
func TestQuoteForPeople_BuyerNotNamedMustNameThem(t *testing.T) {
	at := time.Now().UTC()
	w, stop := berriesForWorld(t, at, "bea", "cyrus")
	defer stop()

	err := takeBerries(w, "dan", at)
	if err == nil || !strings.Contains(err.Error(), `consumers ["Bea", "Cyrus"]`) {
		t.Fatalf("err = %v, want the consumers to retry with", err)
	}
	assertBundleNotTaken(t, w, "dan")

	if err := takeBerries(w, "dan", at, "Bea", "Cyrus"); err != nil {
		t.Fatalf("the corrected take: %v", err)
	}
	if bea := readBundleActorState(t, w, "bea"); bea.inv["blueberries"] != 2 {
		t.Errorf("Bea has %d blueberries, want 2", bea.inv["blueberries"])
	}
}

// An offer with no quote_id from the one person a quote names takes that quote,
// instead of standing beside it.
func TestQuoteForPeople_BareOfferTakesQuoteForBuyer(t *testing.T) {
	at := time.Now().UTC()
	w, stop := berriesForWorld(t, at, "bea")
	defer stop()

	res, err := w.Send(sim.PayWithItem("bea", "Prudence", "blueberries", 2, 8, false, nil, nil, 0, 0, "", at))
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	if !res.(sim.PayWithItemResult).FastPath {
		t.Error("the offer stands beside the quote, want it to take the quote")
	}
}

// A bare offer is for the buyer alone, so it never takes a quote for several.
func TestQuoteForPeople_BareOfferLeavesQuoteForSeveral(t *testing.T) {
	at := time.Now().UTC()
	w, stop := berriesForWorld(t, at, "bea", "cyrus")
	defer stop()

	res, err := w.Send(sim.PayWithItem("bea", "Prudence", "blueberries", 2, 8, false, nil, nil, 0, 0, "", at))
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	if res.(sim.PayWithItemResult).FastPath {
		t.Error("the offer bought for Cyrus too")
	}
}

// Taking a quote that names only the buyer withdraws her own open offer for the
// same goods, which names no one.
func TestQuoteForPeople_TakeWithdrawsMirrorOffer(t *testing.T) {
	for name, lines := range map[string][]sim.QuoteLine{
		"one good": {{ItemKind: "blueberries", Qty: 2}},
		"bundle":   {{ItemKind: "blueberries", Qty: 2}, {ItemKind: "raspberries", Qty: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			at := time.Now().UTC()
			w, stop := berriesForWorld(t, at, "bea")
			defer stop()
			mustSend(t, w, func(world *sim.World) { world.Quotes[7].Lines = lines })

			res, err := w.Send(sim.PayWithItem("bea", "Prudence", "blueberries", 2, 5, false, nil, nil, 0, 0, "", at))
			if err != nil {
				t.Fatalf("offer: %v", err)
			}
			low := res.(sim.PayWithItemResult).LedgerID
			wantLedgerState(t, w, low, sim.PayLedgerStatePending)

			if _, err := w.Send(sim.PayWithItem("bea", "", "", 0, 8, false, nil, nil, 7, 0, "", at)); err != nil {
				t.Fatalf("take: %v", err)
			}
			wantLedgerState(t, w, low, sim.PayLedgerStateWithdrawnByBuyer)
		})
	}
}

// Naming the target buyer alone changes nothing, so it re-prices her quote instead
// of putting a second one beside it.
func TestSceneQuoteCreate_NamingOnlyTheTargetReprices(t *testing.T) {
	w, stop := buildQuoteTestWorld(t, "h1", "sc1", []quoteTestActor{
		{id: "aldous", displayName: "Aldous", kind: sim.KindNPCStateful, huddleID: "h1", inventory: map[sim.ItemKind]int{"ale": 5}},
		{id: "bea", displayName: "Bea", kind: sim.KindNPCStateful, huddleID: "h1"},
	})
	defer stop()
	at := time.Now().UTC()
	ale := []sim.QuoteLineInput{{ItemName: "ale", Qty: 1}}
	if _, err := w.Send(sim.SceneQuoteCreate("aldous", ale, 4, true, "Bea", nil, at)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Send(sim.SceneQuoteCreate("aldous", ale, 3, true, "Bea", []string{"Bea"}, at)); err != nil {
		t.Fatal(err)
	}
	var active []sim.SceneQuote
	for _, q := range readLiveQuotes(t, w).Quotes {
		if q.State == sim.SceneQuoteStateActive {
			active = append(active, q)
		}
	}
	if len(active) != 1 || active[0].Amount != 3 {
		t.Fatalf("active quotes = %+v, want the one at 3 coins", active)
	}
	// GET /pc/quotes leaves out a quote that names people, so this one must not.
	if len(active[0].ConsumerIDs) != 0 {
		t.Errorf("ConsumerIDs = %v, want none", active[0].ConsumerIDs)
	}
}

// A room is booked by the guest who sleeps in it, so a quote for several guests
// could never be taken.
func TestSceneQuoteCreate_ServiceForSeveralIsRefused(t *testing.T) {
	w, stop := buildQuoteTestWorld(t, "h1", "sc1", []quoteTestActor{
		{id: "john", displayName: "John", kind: sim.KindNPCStateful, huddleID: "h1"},
		{id: "bea", displayName: "Bea", kind: sim.KindNPCStateful, huddleID: "h1"},
		{id: "dan", displayName: "Dan", kind: sim.KindNPCStateful, huddleID: "h1"},
	})
	defer stop()
	at := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		world.ItemKinds["nights_stay"] = &sim.ItemKindDef{
			Name: "nights_stay", DisplayLabel: "Night's stay", Capabilities: []string{"service", "lodging"},
		}
	})
	room := []sim.QuoteLineInput{{ItemName: "nights_stay", Qty: 1}}

	for name, tc := range map[string]struct {
		target    string
		consumers []string
	}{
		"two guests":    {"Bea", []string{"Bea", "Dan"}},
		"another guest": {"Bea", []string{"Dan"}},
		"open to all":   {"", []string{"Bea"}},
	} {
		_, err := w.Send(sim.SceneQuoteCreate("john", room, 4, false, tc.target, tc.consumers, at))
		if err == nil || !strings.Contains(err.Error(), "leave consumers out") {
			t.Errorf("%s: err = %v, want a refusal that says to leave consumers out", name, err)
		}
	}
	if _, err := w.Send(sim.SceneQuoteCreate("john", room, 4, false, "Bea", []string{"Bea"}, at)); err != nil {
		t.Errorf("the guest alone: %v", err)
	}
}
