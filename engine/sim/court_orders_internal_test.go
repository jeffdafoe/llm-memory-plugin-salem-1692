package sim

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// court_orders_internal_test.go — LLM-1266: a court pay ruling ends the open
// orders the magistrate names (only ones the payer still owes the payee), so a
// later lapse cannot refund the same coin a second time; recovery replays the
// recorded list and never scans again; and the court's paired read lists the
// open orders between two villagers, with their numbers.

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

func payRuling(amount int, ends ...OrderID) CourtRuling {
	return CourtRuling{Result: CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker", Amount: amount,
		Words: "Josiah Thorne shall pay Lewis Walker for the shovels.", EndsOrders: ends}
}

func TestApplyCourtRuling_PayEndsOnlyTheNamedOrders(t *testing.T) {
	w, _ := courtOrdersWorld()
	ruledAt := courtMorning.Add(4 * time.Hour)
	before := courtMorning.Add(-24 * time.Hour)
	lapse := courtMorning.Add(48 * time.Hour)

	named := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, before, lapse)
	// Owed by the same payer to the same payee, but not part of the matter: the
	// magistrate does not name it, so it runs its course.
	unnamed := addOpenOrder(w, 6, "josiah", "lewis", "shovel", 1, 10, before, lapse)

	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	res, err := ApplyCourtRuling(c.ID, payRuling(40, 1), ruledAt).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	got := res.(CourtRulingApplied).Case
	if named.State != OrderStateClosedByCourt {
		t.Fatalf("the named order is %q, want %q", named.State, OrderStateClosedByCourt)
	}
	if unnamed.State != OrderStateReady {
		t.Fatalf("the unnamed order is %q, want it left Ready", unnamed.State)
	}
	if len(got.EndedOrders) != 1 || got.EndedOrders[0] != (CourtEndedOrder{OrderID: 1, Goods: "4 shovels", Paid: 40}) {
		t.Fatalf("case EndedOrders = %+v", got.EndedOrders)
	}
	if w.Actors["josiah"].Coins != 60 || w.Actors["lewis"].Coins != 84 {
		t.Fatalf("after the ruling josiah=%d lewis=%d, want 60 and 84 (the court's 40 only)", w.Actors["josiah"].Coins, w.Actors["lewis"].Coins)
	}

	// The live case: the orders' time runs out after the ruling. The ended
	// order must not refund its 40 coins again; the unnamed one lapses as usual.
	if _, err := EvaluateOrderSweep(lapse.Add(time.Minute)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if named.State != OrderStateClosedByCourt || unnamed.State != OrderStateExpired {
		t.Fatalf("after the sweep named=%q unnamed=%q, want closed_by_court and expired", named.State, unnamed.State)
	}
	if w.Actors["josiah"].Coins != 50 || w.Actors["lewis"].Coins != 94 {
		t.Fatalf("after the sweep josiah=%d lewis=%d, want 50 and 94 (only the unnamed order's 10 refunded)", w.Actors["josiah"].Coins, w.Actors["lewis"].Coins)
	}
}

func TestApplyCourtRuling_PayWithoutEndsOrdersLeavesOrdersOpen(t *testing.T) {
	w, _ := courtOrdersWorld()
	o := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), courtMorning.Add(48*time.Hour))
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	res, err := ApplyCourtRuling(c.ID, payRuling(5), courtMorning.Add(4*time.Hour)).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	if o.State != OrderStateReady || len(res.(CourtRulingApplied).Case.EndedOrders) != 0 {
		t.Fatalf("a pay ruling naming no orders ended one: state %q, ended %+v", o.State, res.(CourtRulingApplied).Case.EndedOrders)
	}
}

func TestApplyCourtRuling_EndsOrdersRefusals(t *testing.T) {
	setup := func() *World {
		w, _ := courtOrdersWorld()
		before := courtMorning.Add(-time.Hour)
		addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, before, time.Time{})
		addOpenOrder(w, 2, "lewis", "josiah", "shovel", 1, 5, before, time.Time{}) // the payee is the seller
		addOpenOrder(w, 3, "josiah", "lewis", "room", 1, 6, before, time.Time{})   // a booking
		addOpenOrder(w, 4, "josiah", "anne", "shovel", 1, 7, before, time.Time{})  // another buyer
		done := addOpenOrder(w, 5, "josiah", "lewis", "shovel", 1, 9, before, time.Time{})
		done.State = OrderStateDelivered
		addOpenOrder(w, 7, "josiah", "lewis", "shovel", 1, 9, before, time.Time{})
		w.Actors["josiah"].SourceActivity = &SourceActivity{OrderID: 7} // the work on it is under way
		return w
	}
	cases := []struct {
		name string
		r    CourtRuling
		want string
	}{
		{"not a pay ruling", CourtRuling{Result: CourtResultNoCase, Words: "No case.", EndsOrders: []OrderID{1}}, "only a pay order ends orders"},
		{"the payee's own order", payRuling(5, 1, 2), "order 2 is not an open order"},
		{"a room booking", payRuling(5, 3), "order 3 is not an open order"},
		{"another buyer's order", payRuling(5, 4), "order 4 is not an open order"},
		{"an order already delivered", payRuling(5, 5), "order 5 is not an open order"},
		{"no such order", payRuling(5, 99), "order 99 is not an open order"},
		{"an order being worked", payRuling(5, 7), "order 7 is not an open order"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := setup()
			c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
			_, err := ApplyCourtRuling(c.ID, tc.r, courtMorning.Add(4*time.Hour)).Fn(w)
			var mfe ModelFacingError
			if !errors.As(err, &mfe) || !strings.Contains(mfe.Msg, tc.want) {
				t.Fatalf("err = %v, want a model-facing refusal containing %q", err, tc.want)
			}
			if w.CourtCases[c.ID].Status != CourtCaseStatusPending || w.Orders[1].State != OrderStateReady || w.Actors["josiah"].Coins != 100 {
				t.Fatalf("a refused ruling changed the world: case %s, order 1 %s, josiah %d", w.CourtCases[c.ID].Status, w.Orders[1].State, w.Actors["josiah"].Coins)
			}
		})
	}
}

// TestApplyCourtRuling_EndedOrdersMustBeCovered — LLM-1312: an order the ruling
// ends gives nothing back on its own, so a fresh ruling may end orders only when
// the coins that really move (the amount, capped at the payer's purse) cover
// what the buyer paid on them. Otherwise the ruling is refused and nothing moves.
func TestApplyCourtRuling_EndedOrdersMustBeCovered(t *testing.T) {
	before := courtMorning.Add(-time.Hour)
	lapse := courtMorning.Add(48 * time.Hour)
	cases := []struct {
		name        string
		payerCoins  int
		ruling      CourtRuling
		withDeposit bool
		want        string // "" = the ruling stands
	}{
		{"the amount is short of the coins paid", 100, payRuling(5, 1), false, "order at least 50 coins"},
		{"the payer's purse is short", 20, payRuling(50, 1), false, "only 20 coins of the 50 coins you order can be paid now"},
		{"the payer's purse is empty", 0, payRuling(50, 1), false, "only 0 coins of the 50 coins you order can be paid now"},
		{"the sum covers both orders", 100, payRuling(50, 1), false, ""},
		{"the sum covers only one order", 100, payRuling(40, 1), false, "order at least 50 coins"},
		// A deposit commission: the buyer paid only the deposit, so that is what
		// the ruling must cover.
		{"a deposit order needs only its deposit", 100, payRuling(25, 1), true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, _ := courtOrdersWorld()
			w.Actors["josiah"].Coins = tc.payerCoins
			first := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, before, lapse)
			second := addOpenOrder(w, 2, "josiah", "lewis", "shovel", 1, 10, before, lapse)
			ruling := tc.ruling
			ruling.EndsOrders = []OrderID{1, 2}
			if tc.withDeposit {
				first.Deposit = 15 // 15 + 10 = 25 paid in all
			}
			lewisBefore := w.Actors["lewis"].Coins
			c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
			_, err := ApplyCourtRuling(c.ID, ruling, courtMorning.Add(4*time.Hour)).Fn(w)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("a covered ruling was refused: %v", err)
				}
				if first.State != OrderStateClosedByCourt || second.State != OrderStateClosedByCourt {
					t.Fatalf("orders are %q and %q, want both closed by the court", first.State, second.State)
				}
				if w.Actors["josiah"].Coins != tc.payerCoins-ruling.Amount || w.Actors["lewis"].Coins != lewisBefore+ruling.Amount {
					t.Fatalf("purses josiah %d, lewis %d; want %d and %d", w.Actors["josiah"].Coins, w.Actors["lewis"].Coins,
						tc.payerCoins-ruling.Amount, lewisBefore+ruling.Amount)
				}
				return
			}
			var mfe ModelFacingError
			if !errors.As(err, &mfe) || !strings.Contains(mfe.Msg, tc.want) || !strings.Contains(mfe.Msg, "leave them out of ends_orders and leave what was paid on them out of the sum you order") {
				t.Fatalf("err = %v, want a model-facing refusal containing %q and the way out", err, tc.want)
			}
			if w.CourtCases[c.ID].Status != CourtCaseStatusPending || first.State != OrderStateReady || second.State != OrderStateReady ||
				w.Actors["josiah"].Coins != tc.payerCoins || w.Actors["lewis"].Coins != lewisBefore {
				t.Fatalf("a refused ruling changed the world: case %s, orders %s/%s, josiah %d, lewis %d",
					w.CourtCases[c.ID].Status, first.State, second.State, w.Actors["josiah"].Coins, w.Actors["lewis"].Coins)
			}
			// The way out the refusal names: no orders ended, and a sum with
			// their refunds left out of it (3 coins, for some other part of the
			// claim). The ruling stands, the orders stay open to give their own
			// coins back, and only the 3 coins move, as far as the purse holds.
			ruling.EndsOrders = nil
			ruling.Amount = 3
			if _, err := ApplyCourtRuling(c.ID, ruling, courtMorning.Add(4*time.Hour)).Fn(w); err != nil {
				t.Fatalf("the ruling without ends_orders: %v", err)
			}
			if first.State != OrderStateReady || second.State != OrderStateReady {
				t.Fatalf("orders are %q and %q after a ruling that ends none", first.State, second.State)
			}
			moved := min(3, tc.payerCoins)
			if w.Actors["josiah"].Coins != tc.payerCoins-moved || w.Actors["lewis"].Coins != lewisBefore+moved {
				t.Fatalf("purses josiah %d, lewis %d after the 3-coin ruling; want %d and %d", w.Actors["josiah"].Coins, w.Actors["lewis"].Coins,
					tc.payerCoins-moved, lewisBefore+moved)
			}
		})
	}
}

// A payee gone from the village: nothing can be paid, so a ruling that ends
// orders is refused with the generic short-payment text. payee.Name comes from
// the case's filing record, so a gone actor does not break the message.
func TestApplyCourtRuling_EndedOrdersRefusedWhenThePayeeIsGone(t *testing.T) {
	w, _ := courtOrdersWorld()
	o := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), courtMorning.Add(48*time.Hour))
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	delete(w.Actors, "lewis")
	_, err := ApplyCourtRuling(c.ID, payRuling(40, 1), courtMorning.Add(4*time.Hour)).Fn(w)
	var mfe ModelFacingError
	if !errors.As(err, &mfe) || !strings.Contains(mfe.Msg, "only 0 coins of the 40 coins you order can be paid now") {
		t.Fatalf("err = %v, want the short-payment refusal", err)
	}
	if w.CourtCases[c.ID].Status != CourtCaseStatusPending || o.State != OrderStateReady || w.Actors["josiah"].Coins != 100 {
		t.Fatalf("a refused ruling changed the world: case %s, order %s, josiah %d", w.CourtCases[c.ID].Status, o.State, w.Actors["josiah"].Coins)
	}
}

// Recovery replays what was decided and recorded, and is not held to the
// LLM-1312 cover rule: a ruling recorded before the rule, paying 5 coins and
// ending an order with 40 paid on it, still replays.
func TestApplyCourtRuling_RecoveryIsNotHeldToTheCoverRule(t *testing.T) {
	w, _ := courtOrdersWorld()
	o := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), courtMorning.Add(48*time.Hour))
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	r := payRuling(5)
	r.DecidedAt, r.Recovered, r.RecoveredPaid = courtMorning.Add(4*time.Hour), true, 5
	r.RecoveredEndedOrders = []CourtEndedOrder{{OrderID: 1, Goods: "4 shovels", Paid: 40}}
	if _, err := ApplyCourtRuling(c.ID, r, courtMorning.Add(5*time.Hour)).Fn(w); err != nil {
		t.Fatalf("recovering an under-covered recorded ruling: %v", err)
	}
	if o.State != OrderStateClosedByCourt || w.Actors["josiah"].Coins != 95 || w.Actors["lewis"].Coins != 49 {
		t.Fatalf("after recovery order %s, josiah %d, lewis %d; want closed_by_court, 95, 49", o.State, w.Actors["josiah"].Coins, w.Actors["lewis"].Coins)
	}
}

// rulingRowsAsRecorded returns the `ruled` payloads the sink holds, through a
// JSON round trip — the shape LoadCourtRecord hands recovery (numbers as
// float64, arrays as []any).
func rulingRowsAsRecorded(t *testing.T, sink *recordingActionLogSink) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, row := range sink.rows {
		if row.ActionType != ActionTypeRuled {
			continue
		}
		raw, err := json.Marshal(row.Payload)
		if err != nil {
			t.Fatal(err)
		}
		var p map[string]any
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func TestCourtRulingFromRecord_EndedOrders(t *testing.T) {
	w, sink := courtOrdersWorld()
	addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), time.Time{})
	addOpenOrder(w, 2, "josiah", "lewis", "shovel", 2, 18, courtMorning.Add(-time.Hour), time.Time{})
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	sink.rows = nil
	if _, err := ApplyCourtRuling(c.ID, payRuling(58, 1, 2), courtMorning.Add(4*time.Hour)).Fn(w); err != nil {
		t.Fatal(err)
	}
	rows := rulingRowsAsRecorded(t, sink)
	if len(rows) != 3 {
		t.Fatalf("%d ruled rows, want 3", len(rows))
	}
	r, err := CourtRulingFromRecord(CourtRecord{Ruling: rows[0], Rulings: rows[1:]})
	if err != nil {
		t.Fatal(err)
	}
	want := []CourtEndedOrder{{OrderID: 1, Goods: "4 shovels", Paid: 40}, {OrderID: 2, Goods: "2 shovels", Paid: 18}}
	if len(r.RecoveredEndedOrders) != 2 || r.RecoveredEndedOrders[0] != want[0] || r.RecoveredEndedOrders[1] != want[1] {
		t.Fatalf("recovered ended orders = %+v, want %+v", r.RecoveredEndedOrders, want)
	}

	// A record from before LLM-1266 (no key) ends none.
	legacy := map[string]any{}
	for k, v := range rows[0] {
		if k != "ended_orders" {
			legacy[k] = v
		}
	}
	if r, err := CourtRulingFromRecord(CourtRecord{Ruling: legacy}); err != nil || r.RecoveredEndedOrders != nil {
		t.Fatalf("legacy record: ended %+v, err %v; want none", r.RecoveredEndedOrders, err)
	}
	// Rows that disagree on the orders refuse.
	if _, err := CourtRulingFromRecord(CourtRecord{Ruling: rows[0], Rulings: []map[string]any{legacy}}); err == nil {
		t.Fatal("rows disagreeing on ended_orders were accepted")
	}
	// Malformed values refuse rather than read as none.
	oneOK := map[string]any{"order_id": 1.0, "goods": "x", "paid": 1.0}
	tooMany := make([]any, MaxCourtEndedOrders+1)
	for i := range tooMany {
		tooMany[i] = map[string]any{"order_id": float64(i + 1), "goods": "x", "paid": 1.0}
	}
	for name, bad := range map[string]any{
		"null":           nil,
		"empty":          []any{},
		"too many":       tooMany,
		"missing goods":  []any{map[string]any{"order_id": 1.0, "paid": 1.0}},
		"numeric goods":  []any{map[string]any{"order_id": 1.0, "goods": 4.0, "paid": 1.0}},
		"blank goods":    []any{map[string]any{"order_id": 1.0, "goods": " ", "paid": 1.0}},
		"id past 2^53":   []any{map[string]any{"order_id": float64(1<<53) * 2, "goods": "x", "paid": 1.0}},
		"missing paid":   []any{map[string]any{"order_id": 1.0, "goods": "x"}},
		"not an object":  []any{oneOK, "x"},
		"not an array":   "1",
		"a fraction":     []any{map[string]any{"order_id": 1.5, "goods": "x", "paid": 1.0}},
		"a zero id":      []any{map[string]any{"order_id": 0.0, "goods": "x", "paid": 1.0}},
		"a negative pay": []any{map[string]any{"order_id": 1.0, "goods": "x", "paid": -1.0}},
		"named twice":    []any{map[string]any{"order_id": 1.0, "goods": "x", "paid": 1.0}, map[string]any{"order_id": 1.0, "goods": "x", "paid": 1.0}},
	} {
		p := map[string]any{}
		for k, v := range rows[0] {
			p[k] = v
		}
		p["ended_orders"] = bad
		if _, err := CourtRulingFromRecord(CourtRecord{Ruling: p}); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
	// Only a pay ruling may carry the key.
	noCase := map[string]any{"result": "no_case", "words": "No case.", "ended_orders": []any{}}
	if _, err := CourtRulingFromRecord(CourtRecord{Ruling: noCase}); err == nil {
		t.Fatal("a no_case record carrying ended_orders was accepted")
	}
}

func TestApplyCourtRuling_RecoveryEndsTheRecordedOrdersOnly(t *testing.T) {
	for _, tc := range []struct {
		name     string
		recorded []CourtEndedOrder
		want1    OrderState
	}{
		{"recorded", []CourtEndedOrder{{OrderID: 1, Goods: "4 shovels", Paid: 40}}, OrderStateClosedByCourt},
		{"legacy record", nil, OrderStateReady},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _ := courtOrdersWorld()
			decided := courtMorning.Add(4 * time.Hour)
			one := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), time.Time{})
			other := addOpenOrder(w, 6, "josiah", "lewis", "shovel", 1, 10, courtMorning.Add(-time.Hour), time.Time{})
			c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
			r := payRuling(40)
			r.DecidedAt, r.Recovered, r.RecoveredPaid, r.RecoveredEndedOrders = decided, true, 40, tc.recorded
			res, err := ApplyCourtRuling(c.ID, r, decided.Add(10*time.Minute)).Fn(w)
			if err != nil {
				t.Fatal(err)
			}
			if one.State != tc.want1 {
				t.Fatalf("order 1 is %q, want %q", one.State, tc.want1)
			}
			if other.State != OrderStateReady {
				t.Fatalf("recovery ended an order the ruling never named (%q)", other.State)
			}
			if got := res.(CourtRulingApplied).Case.EndedOrders; len(got) != len(tc.recorded) {
				t.Fatalf("case EndedOrders = %+v, want %+v", got, tc.recorded)
			}
		})
	}
}

// A recorded order that settled another way before the replay — lapsed and
// refunded at load, delivered, or taken up by a wright's job — must stop the
// recovery before any coin moves: paying the ruling then would pay twice.
func TestApplyCourtRuling_RecoveryRefusesAnOrderThatMovedOn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(w *World, o *Order)
	}{
		{"lapsed", func(_ *World, o *Order) { o.State = OrderStateExpired }},
		{"delivered", func(_ *World, o *Order) { o.State = OrderStateDelivered }},
		{"gone", func(w *World, o *Order) { delete(w.Orders, o.ID) }},
		{"being worked", func(w *World, o *Order) { w.Actors["josiah"].SourceActivity = &SourceActivity{OrderID: o.ID} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, sink := courtOrdersWorld()
			o := addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), time.Time{})
			tc.change(w, o)
			c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
			sink.rows = nil
			r := payRuling(40)
			r.DecidedAt, r.Recovered, r.RecoveredPaid = courtMorning.Add(4*time.Hour), true, 40
			r.RecoveredEndedOrders = []CourtEndedOrder{{OrderID: 1, Goods: "4 shovels", Paid: 40}}
			_, err := ApplyCourtRuling(c.ID, r, courtMorning.Add(5*time.Hour)).Fn(w)
			if err == nil || !strings.Contains(err.Error(), "left for the operator") {
				t.Fatalf("err = %v, want a refusal left for the operator", err)
			}
			if w.CourtCases[c.ID].Status != CourtCaseStatusPending || w.Actors["josiah"].Coins != 100 || w.Actors["lewis"].Coins != 44 || len(sink.rows) != 0 {
				t.Fatalf("a refused recovery changed something: case %s, josiah %d, lewis %d, %d rows",
					w.CourtCases[c.ID].Status, w.Actors["josiah"].Coins, w.Actors["lewis"].Coins, len(sink.rows))
			}
		})
	}
}

// An order id beyond float64's exact range would be accepted live and then
// lost or refused on recovery; both paths use the same bound, and a large id
// inside it survives the JSON round trip exactly.
func TestCourtEndedOrders_LargeIDRoundTripsAndTheBoundIsShared(t *testing.T) {
	w, sink := courtOrdersWorld()
	const big = OrderID(3_000_000_000) // above MaxInt32
	addOpenOrder(w, big, "josiah", "lewis", "shovel", 1, 9, courtMorning.Add(-time.Hour), time.Time{})
	tooBig := OrderID(maxCourtRecordedOrderID + 1)
	addOpenOrder(w, tooBig, "josiah", "lewis", "shovel", 1, 9, courtMorning.Add(-time.Hour), time.Time{})

	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	if _, err := ApplyCourtRuling(c.ID, payRuling(9, tooBig), courtMorning.Add(4*time.Hour)).Fn(w); err == nil {
		t.Fatal("a ruling naming an order id recovery could not read back was accepted")
	}
	sink.rows = nil
	if _, err := ApplyCourtRuling(c.ID, payRuling(9, big), courtMorning.Add(4*time.Hour)).Fn(w); err != nil {
		t.Fatal(err)
	}
	rows := rulingRowsAsRecorded(t, sink)
	r, err := CourtRulingFromRecord(CourtRecord{Ruling: rows[0], Rulings: rows[1:]})
	if err != nil {
		t.Fatalf("recovery could not read the ruling it wrote: %v", err)
	}
	if len(r.RecoveredEndedOrders) != 1 || r.RecoveredEndedOrders[0].OrderID != big {
		t.Fatalf("recovered %+v, want order %d", r.RecoveredEndedOrders, big)
	}
}

func TestCourtRulingNarration_NamesTheEndedOrders(t *testing.T) {
	w, _ := courtOrdersWorld()
	addOpenOrder(w, 1, "josiah", "lewis", "shovel", 4, 40, courtMorning.Add(-time.Hour), time.Time{})
	addOpenOrder(w, 2, "josiah", "lewis", "shovel", 2, 18, courtMorning.Add(-time.Hour), time.Time{})
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	res, err := ApplyCourtRuling(c.ID, payRuling(58, 1, 2), courtMorning.Add(4*time.Hour)).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	got := res.(CourtRulingApplied).Case
	for _, tc := range []struct {
		who  ActorID
		want string
	}{
		{"josiah", "The same ruling ended the orders you still owed Lewis Walker for the 4 shovels (40 coins paid) and the 2 shovels (18 coins paid): nothing more is owed on them, and no coin goes back on them."},
		{"lewis", "The same ruling ended the orders Josiah Thorne still owed you for the 4 shovels"},
		{"gideon", "The same ruling ended the orders Josiah Thorne still owed Lewis Walker for the 4 shovels"},
	} {
		if line := CourtRulingNarration(got, tc.who, false); !strings.Contains(line, tc.want) || !strings.HasSuffix(line, " The matter is closed.") {
			t.Fatalf("%s's narration %q should contain %q and end with the closing sentence", tc.who, line, tc.want)
		}
	}
	one := got.Clone()
	one.EndedOrders = one.EndedOrders[:1]
	if line := CourtRulingNarration(one, "josiah", false); !strings.Contains(line, "ended the order you still owed Lewis Walker for the 4 shovels (40 coins paid): nothing more is owed on it, and no coin goes back on it.") {
		t.Fatalf("one ended order: %q", line)
	}
	none := got.Clone()
	none.EndedOrders = nil
	if line := CourtRulingNarration(none, "josiah", false); strings.Contains(line, "ended the order") {
		t.Fatalf("a pay ruling that ended none speaks of ended orders: %q", line)
	}
}

func TestCourtOpenOrdersBetween_ListsBothWaysWithNumbers(t *testing.T) {
	w, _ := courtOrdersWorld()
	created := time.Date(2026, 10, 2, 12, 49, 0, 0, time.UTC)
	addOpenOrder(w, 17278, "josiah", "lewis", "shovel", 4, 40, created, time.Date(2026, 10, 5, 5, 49, 0, 0, time.UTC))
	deposit := addOpenOrder(w, 17300, "lewis", "josiah", "shovel", 3, 15, created.Add(time.Hour), time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC))
	deposit.Deposit = 5
	addOpenOrder(w, 17400, "josiah", "lewis", "shovel", 1, 9, created.Add(2*time.Hour), time.Time{})
	w.Actors["josiah"].SourceActivity = &SourceActivity{OrderID: 17400}
	addOpenOrder(w, 3, "josiah", "lewis", "room", 1, 6, created, time.Time{})  // a booking is left out
	addOpenOrder(w, 4, "josiah", "anne", "shovel", 1, 7, created, time.Time{}) // another buyer is left out
	done := addOpenOrder(w, 5, "josiah", "lewis", "shovel", 2, 18, created, time.Time{})
	done.State = OrderStateClosedByCourt // a closed order is no longer open

	res, err := CourtOpenOrdersBetween("josiah", "lewis").Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	text := res.(string)
	for _, want := range []string{
		"Orders still open between Josiah Thorne and Lewis Walker now:",
		"- Order 17278. On Oct 2, 12:49 PM, Lewis Walker ordered 4 shovels from Josiah Thorne and paid 40 coins. Not yet handed over.",
		"If it is not handed over by Oct 5, 5:49 AM, the order ends and the 40 coins go back to Lewis Walker on their own, as far as Josiah Thorne's purse holds them.",
		"A ruling that Josiah Thorne pay Lewis Walker can end this order: name order 17278 in ends_orders",
		"- Order 17300. On Oct 2, 1:49 PM, Josiah Thorne ordered 3 shovels from Lewis Walker and paid 5 coins of the 15 coins agreed; the other 10 coins are due when they are handed over.",
		"the 5 coins go back to Josiah Thorne, unless the goods were ready and Josiah Thorne did not come for them, and then Lewis Walker keeps them.",
		"A ruling that Lewis Walker pay Josiah Thorne can end this order: name order 17300 in ends_orders",
		"- Order 17400.",
		"The work on it is under way right now, so no ruling can end it.",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("open orders text is missing %q:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "\n- "); n != 3 {
		t.Fatalf("%d orders listed, want 3 (no booking, no other buyer, no closed order):\n%s", n, text)
	}

	res, err = CourtOpenOrdersBetween("josiah", "wendy").Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.(string); got != "No order is open between Josiah Thorne and Wendy now." {
		t.Fatalf("no open orders: got %q", got)
	}
}
