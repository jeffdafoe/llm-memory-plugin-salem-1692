package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// booking_lapsed_test.go — LLM-1013. A lodging booking nobody checks in by its
// deadline lapses through the same settlement as a goods order, but each party
// gets a room-specific line ("never taken up") as a next-turn beat, a
// booking_lapsed ring entry and a durable booking_lapsed row — never the
// LLM-993 order_lapsed "never handed over" story.

// bookingWorld is a direct (no Run goroutine) world with the lodging item, the
// keeper Hannah working Hannah's Inn and the guest Ezekiel, plus a capturing
// durable sink. Every actor is an NPC (the zero ActorKind), so warrants stamp.
func bookingWorld(t *testing.T, guestCoins, keeperCoins int) (*sim.World, *lapseSink) {
	t.Helper()
	w := newReadyByWorld(t)
	w.Structures["inn"] = &sim.Structure{ID: "inn", DisplayName: "Hannah's Inn"}
	w.Actors["ezekiel"] = &sim.Actor{ID: "ezekiel", DisplayName: "Ezekiel Crane", Coins: guestCoins}
	w.Actors["hannah"] = &sim.Actor{ID: "hannah", DisplayName: "Hannah Boggs", Coins: keeperCoins, WorkStructureID: "inn"}
	sink := &lapseSink{}
	w.SetActionLogSink(sink)
	return w, sink
}

// lapseBooking puts a Ready nights_stay order for the guest on the books and
// expires it the way the sweep does.
func lapseBooking(w *sim.World, nights, amount, deposit int, at time.Time) {
	o := &sim.Order{
		ID: 9, State: sim.OrderStateReady,
		BuyerID: "ezekiel", SellerID: "hannah",
		Item: "nights_stay", Qty: nights, Amount: amount, Deposit: deposit,
		ConsumerIDs: []sim.ActorID{"ezekiel"},
		ExpiresAt:   at.Add(-time.Minute),
	}
	w.Orders[o.ID] = o
	sim.FinalizeOrderTerminal(w, o, sim.OrderStateExpired, at)
}

// bookingTold collects what one actor was told: the OrderLapsed beat texts, the
// booking_lapsed ring entries, and the durable booking_lapsed rows.
func bookingTold(w *sim.World, sink *lapseSink, id sim.ActorID) (beats []string, ring []sim.ActionLogEntry, durable []sim.DurableActionLogRow) {
	if a := w.Actors[id]; a != nil {
		for _, m := range a.Warrants {
			if r, ok := m.Reason.(sim.OrderLapsedWarrantReason); ok {
				beats = append(beats, r.NarrationText)
			}
		}
	}
	for _, e := range w.ActionLog {
		if e.ActorID == id && e.ActionType == sim.ActionTypeBookingLapsed {
			ring = append(ring, e)
		}
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	for _, r := range sink.rows {
		if r.ActorID == id && r.ActionType == sim.ActionTypeBookingLapsed {
			durable = append(durable, r)
		}
	}
	return beats, ring, durable
}

// requireBookingLine asserts exactly one beat, ring entry and durable row for
// the actor, all carrying want, with the ring entry and row stamped with role.
// Fatal on a miss, so callers can read the returned row.
func requireBookingLine(t *testing.T, w *sim.World, sink *lapseSink, id sim.ActorID, role, want string) sim.DurableActionLogRow {
	t.Helper()
	beats, ring, durable := bookingTold(w, sink, id)
	if len(beats) != 1 || beats[0] != want {
		t.Fatalf("%s beats = %q, want exactly [%q]", id, beats, want)
	}
	if len(ring) != 1 || ring[0].Text != want || ring[0].Role != role {
		t.Fatalf("%s booking_lapsed ring = %+v, want one %s entry with text %q", id, ring, role, want)
	}
	if len(durable) != 1 || durable[0].Payload["text"] != want || durable[0].Payload["role"] != role {
		t.Fatalf("%s durable booking_lapsed = %+v, want one %s row with text %q", id, durable, role, want)
	}
	return durable[0]
}

func requireNoBookingLine(t *testing.T, w *sim.World, sink *lapseSink, id sim.ActorID) {
	t.Helper()
	if b, r, d := bookingTold(w, sink, id); len(b)+len(r)+len(d) != 0 {
		t.Errorf("%s: want no booking beat/entry/row, got beats %q, ring %d, durable %d", id, b, len(r), len(d))
	}
}

// requireNoOrderLapsed: a lodging lapse never writes the goods-order rows.
func requireNoOrderLapsed(t *testing.T, w *sim.World, sink *lapseSink) {
	t.Helper()
	for _, e := range w.ActionLog {
		if e.ActionType == sim.ActionTypeOrderLapsed {
			t.Errorf("lodging lapse wrote an order_lapsed ring entry: %+v", e)
		}
	}
	if n := len(sink.lapsed("ezekiel")) + len(sink.lapsed("hannah")); n != 0 {
		t.Errorf("lodging lapse wrote %d durable order_lapsed rows", n)
	}
}

func TestBookingLapsed_FullRefundTellsBoth(t *testing.T) {
	w, sink := bookingWorld(t, 5, 30)
	lapseBooking(w, 1, 4, 0, time.Now().UTC())

	if g, k := w.Actors["ezekiel"].Coins, w.Actors["hannah"].Coins; g != 9 || k != 26 {
		t.Errorf("coins guest=%d keeper=%d, want 9 and 26", g, k)
	}
	requireBookingLine(t, w, sink, "ezekiel", sim.BookingRoleGuest,
		"The room you booked at Hannah's Inn was never taken up, so the booking lapsed, and the 4 coins you paid came back to you.")
	row := requireBookingLine(t, w, sink, "hannah", sim.BookingRoleKeeper,
		"The room Ezekiel Crane booked with you was never taken up, so the booking lapsed, and the 4 coins they paid went back to them out of your purse.")
	requireNoOrderLapsed(t, w, sink)

	p := row.Payload
	if p["amount"] != 4 || p["refunded"] != 4 || p["forfeited"] != false || p["nights"] != 1 || p["inn"] != "Hannah's Inn" || p["counterparty"] != "Ezekiel Crane" {
		t.Errorf("keeper durable payload = %+v", p)
	}
	if row.Source != "engine" || row.HuddleID != "" {
		t.Errorf("keeper durable row source=%q huddle=%q, want engine and no huddle", row.Source, row.HuddleID)
	}
}

func TestBookingLapsed_PartialRefundTellsBoth(t *testing.T) {
	w, sink := bookingWorld(t, 5, 2)
	lapseBooking(w, 1, 4, 0, time.Now().UTC())

	if g, k := w.Actors["ezekiel"].Coins, w.Actors["hannah"].Coins; g != 7 || k != 0 {
		t.Errorf("coins guest=%d keeper=%d, want 7 and 0", g, k)
	}
	row := requireBookingLine(t, w, sink, "ezekiel", sim.BookingRoleGuest,
		"The room you booked at Hannah's Inn was never taken up, so the booking lapsed. Hannah Boggs had already spent part of the 4 coins you paid, so only 2 coins came back to you.")
	requireBookingLine(t, w, sink, "hannah", sim.BookingRoleKeeper,
		"The room Ezekiel Crane booked with you was never taken up, so the booking lapsed. You had already spent part of the 4 coins they paid, so you could give back only the 2 coins you had left.")
	if row.Payload["refunded"] != 2 {
		t.Errorf("guest durable refunded = %v, want 2", row.Payload["refunded"])
	}
}

func TestBookingLapsed_EmptyPurseTellsBoth(t *testing.T) {
	w, sink := bookingWorld(t, 5, 0)
	lapseBooking(w, 1, 4, 0, time.Now().UTC())

	requireBookingLine(t, w, sink, "ezekiel", sim.BookingRoleGuest,
		"The room you booked at Hannah's Inn was never taken up, so the booking lapsed. Hannah Boggs had already spent the 4 coins you paid, so none of it came back to you.")
	requireBookingLine(t, w, sink, "hannah", sim.BookingRoleKeeper,
		"The room Ezekiel Crane booked with you was never taken up, so the booking lapsed. You had already spent the 4 coins they paid and your purse was empty, so nothing went back to them.")
}

// TestBookingLapsed_ForfeitTellsBoth: a booking with a partial deposit forfeits
// it (a room is a service, so settleExpiredOrder counts the keeper as holding
// it). Intake never puts a deposit on a lodging order today (the deposit rides
// only the commission branch), so the order is hand-built.
func TestBookingLapsed_ForfeitTellsBoth(t *testing.T) {
	w, sink := bookingWorld(t, 5, 30)
	lapseBooking(w, 1, 4, 2, time.Now().UTC())

	if g, k := w.Actors["ezekiel"].Coins, w.Actors["hannah"].Coins; g != 5 || k != 30 {
		t.Errorf("coins guest=%d keeper=%d, want 5 and 30 (deposit kept, nothing moves)", g, k)
	}
	requireBookingLine(t, w, sink, "ezekiel", sim.BookingRoleGuest,
		"The room you booked at Hannah's Inn was never taken up, so the booking lapsed, and your 2-coin deposit stays with the keeper.")
	row := requireBookingLine(t, w, sink, "hannah", sim.BookingRoleKeeper,
		"The room Ezekiel Crane booked with you was never taken up, so the booking lapsed, and you keep their 2-coin deposit.")
	if row.Payload["forfeited"] != true || row.Payload["deposit"] != true || row.Payload["amount"] != 2 {
		t.Errorf("keeper durable payload = %+v, want forfeited deposit of 2", row.Payload)
	}
}

func TestBookingLapsed_MultiNightWording(t *testing.T) {
	w, sink := bookingWorld(t, 5, 30)
	lapseBooking(w, 3, 12, 0, time.Now().UTC())

	requireBookingLine(t, w, sink, "ezekiel", sim.BookingRoleGuest,
		"The room you booked at Hannah's Inn for 3 nights was never taken up, so the booking lapsed, and the 12 coins you paid came back to you.")
	requireBookingLine(t, w, sink, "hannah", sim.BookingRoleKeeper,
		"The room Ezekiel Crane booked with you for 3 nights was never taken up, so the booking lapsed, and the 12 coins they paid went back to them out of your purse.")
}

// TestBookingLapsed_GuestGoneSaysNothing: a refund to a guest who left the world
// is blocked before any coin moves, so there is nothing true to tell anyone.
func TestBookingLapsed_GuestGoneSaysNothing(t *testing.T) {
	w, sink := bookingWorld(t, 5, 30)
	delete(w.Actors, "ezekiel")
	lapseBooking(w, 1, 4, 0, time.Now().UTC())

	if k := w.Actors["hannah"].Coins; k != 30 {
		t.Errorf("keeper coins = %d, want 30 (no refund to a departed guest)", k)
	}
	requireNoBookingLine(t, w, sink, "hannah")
}

// TestBookingLapsed_KeeperGoneTellsTheGuest: with the keeper gone the guest is
// refunded in full and told, with fallback names for the inn and the keeper.
func TestBookingLapsed_KeeperGoneTellsTheGuest(t *testing.T) {
	w, sink := bookingWorld(t, 5, 30)
	delete(w.Actors, "hannah")
	lapseBooking(w, 1, 4, 0, time.Now().UTC())

	requireBookingLine(t, w, sink, "ezekiel", sim.BookingRoleGuest,
		"The room you booked at the inn was never taken up, so the booking lapsed, and the 4 coins you paid came back to you.")
}

// TestBookingLapsed_GoodsOrderUnchanged: a goods order still writes the LLM-993
// order_lapsed rows and no booking_lapsed one.
func TestBookingLapsed_GoodsOrderUnchanged(t *testing.T) {
	w, sink := bookingWorld(t, 5, 30)
	o := &sim.Order{
		ID: 10, State: sim.OrderStateReady,
		BuyerID: "ezekiel", SellerID: "hannah",
		Item: "stew", Qty: 1, Amount: 3,
		ConsumerIDs: []sim.ActorID{"ezekiel"},
		ExpiresAt:   time.Now().UTC().Add(-time.Minute),
	}
	w.Orders[o.ID] = o
	sim.FinalizeOrderTerminal(w, o, sim.OrderStateExpired, time.Now().UTC())

	// The beat type is shared (OrderLapsedWarrantReason), so check the rows.
	for _, id := range []sim.ActorID{"ezekiel", "hannah"} {
		if _, ring, durable := bookingTold(w, sink, id); len(ring)+len(durable) != 0 {
			t.Errorf("%s: goods lapse wrote booking_lapsed rows: ring %d, durable %d", id, len(ring), len(durable))
		}
	}
	if n := len(sink.lapsed("ezekiel")); n != 1 {
		t.Errorf("goods lapse durable order_lapsed rows for the buyer = %d, want 1", n)
	}
}
