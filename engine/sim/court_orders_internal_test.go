package sim

import (
	"strings"
	"testing"
	"time"
)

// court_orders_internal_test.go — LLM-1266: a court pay order ends the open
// orders its payer owes its payee, so a later lapse cannot refund the same coin
// a second time; and the court's paired read lists the open orders between two
// villagers.

// courtOrdersWorld is courtWorld with a shovel and a room in the catalog and
// coin enough on both sides that a lapse refund would show in the purses.
func courtOrdersWorld() (*World, *recordingActionLogSink) {
	w, sink := courtWorld()
	w.Actors["josiah"].Coins = 100
	w.ItemKinds = map[ItemKind]*ItemKindDef{
		"shovel": {Name: "shovel", DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels"},
		"room":   {Name: "room", DisplayLabelSingular: "room", DisplayLabelPlural: "rooms", Capabilities: []string{"lodging"}},
	}
	w.Orders = map[OrderID]*Order{}
	return w, sink
}

func addOpenOrder(w *World, id OrderID, seller, buyer ActorID, item ItemKind, qty, amount int, created, expires time.Time) *Order {
	o := &Order{
		ID: id, LedgerID: LedgerID(id), State: OrderStateReady,
		SellerID: seller, BuyerID: buyer, Item: item, Qty: qty, Amount: amount,
		ConsumerIDs: []ActorID{buyer}, CreatedAt: created, ExpiresAt: expires,
	}
	w.Orders[id] = o
	return o
}

func TestApplyCourtRuling_PayOrderClosesThePayersOpenOrdersToThePayee(t *testing.T) {
	w, _ := courtOrdersWorld()
	ruledAt := courtMorning.Add(4 * time.Hour)
	before := courtMorning.Add(-24 * time.Hour)
	lapse := courtMorning.Add(48 * time.Hour)

	owed := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, before, lapse)                  // the debt the ruling settles
	reverse := addOpenOrder(w, 2, "lewis", "josiah", "shovel", 1, 5, before, time.Time{})          // the payee is the seller here
	later := addOpenOrder(w, 3, "josiah", "lewis", "shovel", 1, 10, ruledAt.Add(time.Hour), lapse) // a new bargain after the ruling
	room := addOpenOrder(w, 4, "josiah", "lewis", "room", 1, 6, before, time.Time{})               // a booking: no ruling takes a room back
	elsewhere := addOpenOrder(w, 5, "josiah", "anne", "shovel", 1, 7, before, time.Time{})         // another buyer

	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	if _, err := ApplyCourtRuling(c.ID, CourtRuling{Result: CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker", Amount: 49, Words: "Josiah Thorne shall pay Lewis Walker for the shovels."}, ruledAt).Fn(w); err != nil {
		t.Fatal(err)
	}
	if owed.State != OrderStateClosedByCourt {
		t.Fatalf("the order the payer owed the payee is %q, want %q", owed.State, OrderStateClosedByCourt)
	}
	for _, o := range []*Order{reverse, later, room, elsewhere} {
		if o.State != OrderStateReady {
			t.Fatalf("order %d is %q, want it left Ready", o.ID, o.State)
		}
	}
	if w.Actors["josiah"].Coins != 51 || w.Actors["lewis"].Coins != 93 {
		t.Fatalf("after the ruling josiah=%d lewis=%d, want 51 and 93 (the court's 49 only)", w.Actors["josiah"].Coins, w.Actors["lewis"].Coins)
	}

	// The live case: the order's time runs out after the ruling. The closed
	// order must not refund its 40 coins again; the later order lapses as usual.
	if _, err := EvaluateOrderSweep(lapse.Add(time.Minute)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if owed.State != OrderStateClosedByCourt {
		t.Fatalf("the sweep moved the closed order to %q", owed.State)
	}
	if later.State != OrderStateExpired {
		t.Fatalf("the later order is %q, want it to lapse as usual", later.State)
	}
	if w.Actors["josiah"].Coins != 41 || w.Actors["lewis"].Coins != 103 {
		t.Fatalf("after the sweep josiah=%d lewis=%d, want 41 and 103 (only the later order's 10 refunded)", w.Actors["josiah"].Coins, w.Actors["lewis"].Coins)
	}
}

func TestApplyCourtRuling_PayOrderClosesOrdersEvenWhenThePayerHadNoCoin(t *testing.T) {
	w, _ := courtOrdersWorld()
	w.Actors["josiah"].Coins = 0
	owed := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), courtMorning.Add(48*time.Hour))
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	if _, err := ApplyCourtRuling(c.ID, CourtRuling{Result: CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker", Amount: 40, Words: "Josiah Thorne shall pay Lewis Walker."}, courtMorning.Add(4*time.Hour)).Fn(w); err != nil {
		t.Fatal(err)
	}
	// The court asks no more of a payer who had nothing, so the order does not
	// stay open to collect later through its lapse.
	if owed.State != OrderStateClosedByCourt {
		t.Fatalf("order is %q, want %q", owed.State, OrderStateClosedByCourt)
	}
}

func TestApplyCourtRuling_OnlyAPayOrderClosesOrders(t *testing.T) {
	for _, r := range []CourtRuling{
		{Result: CourtResultNoCase, Words: "There is no case."},
		{Result: CourtResultFoundFor, FoundFor: "Josiah Thorne", Words: "The court finds for Josiah Thorne."},
		{Result: CourtResultNoSuchCharge, Words: "This court hears no such charge."},
	} {
		t.Run(string(r.Result), func(t *testing.T) {
			w, _ := courtOrdersWorld()
			owed := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), courtMorning.Add(48*time.Hour))
			c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
			if _, err := ApplyCourtRuling(c.ID, r, courtMorning.Add(4*time.Hour)).Fn(w); err != nil {
				t.Fatal(err)
			}
			if owed.State != OrderStateReady {
				t.Fatalf("a %s ruling moved the order to %q", r.Result, owed.State)
			}
		})
	}
}

func TestApplyCourtRuling_RecoveredPayOrderClosesTheOrdersOfItsOwnTime(t *testing.T) {
	w, _ := courtOrdersWorld()
	decided := courtMorning.Add(4 * time.Hour)
	owed := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), courtMorning.Add(48*time.Hour))
	// Made after the ruling was given and before the engine came back up: the
	// recovered ruling must not reach it.
	after := addOpenOrder(w, 2, "josiah", "lewis", "shovel", 1, 10, decided.Add(time.Minute), courtMorning.Add(48*time.Hour))
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	if _, err := ApplyCourtRuling(c.ID, CourtRuling{
		Result: CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker", Amount: 49, Words: "Josiah Thorne shall pay Lewis Walker.",
		DecidedAt: decided, Recovered: true, RecoveredPaid: 49,
	}, decided.Add(10*time.Minute)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if owed.State != OrderStateClosedByCourt {
		t.Fatalf("recovered ruling left the owed order %q", owed.State)
	}
	if after.State != OrderStateReady {
		t.Fatalf("recovered ruling closed an order made after it was given (%q)", after.State)
	}
}

func TestCourtRulingNarration_PayOrderSaysTheOrdersEnd(t *testing.T) {
	w, _ := courtOrdersWorld()
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	res, err := ApplyCourtRuling(c.ID, CourtRuling{Result: CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker", Amount: 5, Words: "Josiah Thorne shall pay Lewis Walker."}, courtMorning.Add(4*time.Hour)).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	got := res.(CourtRulingApplied).Case
	for _, tc := range []struct {
		who  ActorID
		want string
	}{
		{"josiah", "Any order you still owed Lewis Walker is ended by it"},
		{"lewis", "Any order Josiah Thorne still owed you is ended by it"},
		{"gideon", "Any order Josiah Thorne still owed Lewis Walker is ended by it"},
	} {
		if line := CourtRulingNarration(got, tc.who); !strings.Contains(line, tc.want) || !strings.HasSuffix(line, " The matter is closed.") {
			t.Fatalf("%s's narration %q should contain %q and end with the closing sentence", tc.who, line, tc.want)
		}
	}
	noCase := &CourtCase{Result: CourtResultNoCase, FiledByName: "Constable Gideon Marsh", Words: "No case."}
	if line := CourtRulingNarration(noCase, "josiah"); strings.Contains(line, "is ended by it") {
		t.Fatalf("a no_case ruling speaks of ended orders: %q", line)
	}
}

func TestCourtOpenOrdersBetween_ListsBothWaysAndWhatAPayOrderEnds(t *testing.T) {
	w, _ := courtOrdersWorld()
	now := courtMorning
	created := time.Date(2026, 10, 2, 12, 49, 0, 0, time.UTC)
	addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, created, time.Date(2026, 10, 5, 5, 49, 0, 0, time.UTC))
	deposit := addOpenOrder(w, 2, "lewis", "josiah", "shovel", 3, 15, created.Add(time.Hour), time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC))
	deposit.Deposit = 5
	addOpenOrder(w, 3, "josiah", "lewis", "room", 1, 6, created, time.Time{})  // a booking is left out
	addOpenOrder(w, 4, "josiah", "anne", "shovel", 1, 7, created, time.Time{}) // another buyer is left out
	done := addOpenOrder(w, 5, "josiah", "lewis", "shovel", 2, 18, created, time.Time{})
	done.State = OrderStateClosedByCourt // a closed order is no longer open

	res, err := CourtOpenOrdersBetween("josiah", "lewis", now).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	text := res.(string)
	for _, want := range []string{
		"Orders still open between Josiah Thorne and Lewis Walker now:",
		"- On Oct 2, 12:49 PM, Lewis Walker ordered 4 shovels from Josiah Thorne and paid 40 coins. Not yet handed over.",
		"If it is not handed over by Oct 5, 5:49 AM, the order ends and the 40 coins go back to Lewis Walker on their own, as far as Josiah Thorne's purse holds them.",
		"A pay order from Josiah Thorne to Lewis Walker ends this order, and then nothing goes back on it.",
		"- On Oct 2, 1:49 PM, Josiah Thorne ordered 3 shovels from Lewis Walker and paid 5 coins of the 15 coins agreed; the other 10 coins are due when they are handed over.",
		"the 5 coins go back to Josiah Thorne, unless the goods were ready and Josiah Thorne did not come for them, and then Lewis Walker keeps them.",
		"A pay order from Lewis Walker to Josiah Thorne ends this order",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("open orders text is missing %q:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "\n- "); n != 2 {
		t.Fatalf("%d orders listed, want 2 (no booking, no other buyer, no closed order):\n%s", n, text)
	}

	res, err = CourtOpenOrdersBetween("josiah", "wendy", now).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.(string); got != "No order is open between Josiah Thorne and Wendy now." {
		t.Fatalf("no open orders: got %q", got)
	}
}
