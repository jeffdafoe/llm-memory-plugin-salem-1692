package sim_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// room_sale_rules_test.go — what a keeper may sell a guest: no night twice
// (LLM-1119), and no more than MaxLodgingNights at a time (LLM-1148). The save
// side of both runs against Postgres in repo/pg/room_bookings_integration_test.go.

func roomSaleWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCStateful, huddleID: "h1", coins: 500},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
	})
	seedLodgingFixture(t, w, "bob", []*sim.Room{
		{ID: 1, StructureID: "inn", Kind: sim.RoomKindCommon, Name: "common"},
		{ID: 2, StructureID: "inn", Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
		{ID: 3, StructureID: "inn", Kind: sim.RoomKindPrivate, Name: "bedroom_2"},
	})
	// Bookings are dated by the village's calendar day and midnightUTC by the UTC
	// one. On the default Eastern clock those differ every evening.
	mustSend(t, w, func(world *sim.World) { world.Settings.Location = time.UTC })
	return w, stop
}

func offerRoom(w *sim.World, nights, daysAhead int, at time.Time) (sim.LedgerID, error) {
	res, err := w.Send(sim.PayWithItem("alice", "Bob", "nights_stay", nights, 4, false, nil, nil, 0, 0, "", at,
		sim.PayWithItemOpts{ReadyInDays: daysAhead}))
	if err != nil {
		return 0, err
	}
	return res.(sim.PayWithItemResult).LedgerID, nil
}

// bookRoom has alice book a room ahead and bob accept.
func bookRoom(t *testing.T, w *sim.World, nights, daysAhead int, at time.Time) sim.OrderID {
	t.Helper()
	id, err := offerRoom(w, nights, daysAhead, at)
	if err != nil {
		t.Fatalf("book %d nights in %d days: %v", nights, daysAhead, err)
	}
	if _, err := w.Send(sim.AcceptPay("bob", id, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	return sim.OrderID(id)
}

// seedPendingRoomOffer is an offer already in front of the keeper when the
// guest's other booking was accepted.
func seedPendingRoomOffer(t *testing.T, w *sim.World, id sim.LedgerID, readyBy, at time.Time) {
	t.Helper()
	seedLedgerEntry(t, w, sim.PayLedgerEntry{
		ID: id, BuyerID: "alice", SellerID: "bob", ItemKind: "nights_stay", Qty: 1, Amount: 4,
		State: sim.PayLedgerStatePending, ExpiresAt: at.Add(3 * time.Minute), ReadyBy: readyBy,
		SceneID: "sc1", HuddleID: "h1",
	})
}

func readyRoomOrders(t *testing.T, w *sim.World) int {
	t.Helper()
	n := 0
	mustSend(t, w, func(world *sim.World) {
		for _, o := range world.Orders {
			if o.State == sim.OrderStateReady {
				n++
			}
		}
	})
	return n
}

// TestRoomBookedForANight_CannotBeBoughtAgain walks every way to buy a room
// while a booking for the same night waits to be handed over.
func TestRoomBookedForANight_CannotBeBoughtAgain(t *testing.T) {
	at := time.Now().UTC()
	inThreeDays := midnightUTC(at).AddDate(0, 0, 3)

	t.Run("offer", func(t *testing.T) {
		w, stop := roomSaleWorld(t)
		defer stop()
		bookRoom(t, w, 2, 3, at)
		if _, err := offerRoom(w, 1, 4, at); err == nil || !strings.Contains(err.Error(), "already have a room booked") {
			t.Errorf("offer for a booked night: err = %v", err)
		}
	})
	t.Run("quote take", func(t *testing.T) {
		w, stop := roomSaleWorld(t)
		defer stop()
		bookRoom(t, w, 1, 3, at)
		// Four nights from tonight reach the booked one.
		res, err := w.Send(sim.SceneQuoteCreate("bob", []sim.QuoteLineInput{{ItemName: "nights_stay", Qty: 4}}, 16, false, "Alice", nil, at))
		if err != nil {
			t.Fatalf("SceneQuoteCreate: %v", err)
		}
		quoteID := res.(sim.SceneQuoteCreateResult).QuoteID
		if _, err := w.Send(sim.PayWithItem("alice", "Bob", "nights_stay", 4, 16, false, nil, nil, quoteID, 0, "", at)); err == nil || !strings.Contains(err.Error(), "already have a room booked") {
			t.Errorf("quote take over a booked night: err = %v", err)
		}
	})
	t.Run("accept", func(t *testing.T) {
		w, stop := roomSaleWorld(t)
		defer stop()
		bookRoom(t, w, 1, 3, at)
		seedPendingRoomOffer(t, w, 900, inThreeDays, at)
		if _, err := w.Send(sim.AcceptPay("bob", 900, at)); err == nil || !strings.Contains(err.Error(), "decline_pay") {
			t.Errorf("accept for a booked night: err = %v", err)
		}
		if n := readyRoomOrders(t, w); n != 1 {
			t.Errorf("ready room orders = %d, want 1", n)
		}
	})
	t.Run("counter that becomes an accept", func(t *testing.T) {
		w, stop := roomSaleWorld(t)
		defer stop()
		bookRoom(t, w, 1, 3, at)
		seedPendingRoomOffer(t, w, 900, inThreeDays, at)
		if _, err := w.Send(sim.CounterPay("bob", 900, 4, nil, "done", at)); err == nil {
			t.Error("a counter at the offered price sold the booked night again")
		}
		if n := readyRoomOrders(t, w); n != 1 {
			t.Errorf("ready room orders = %d, want 1", n)
		}
	})
}

// TestRoomBookedAhead_LeavesOtherNightsOpen — a booking for a later night does
// not keep its guest out of a room tonight.
func TestRoomBookedAhead_LeavesOtherNightsOpen(t *testing.T) {
	w, stop := roomSaleWorld(t)
	defer stop()
	at := time.Now().UTC()
	bookRoom(t, w, 1, 3, at)
	bookRoom(t, w, 2, 0, at)
	mustSend(t, w, func(world *sim.World) {
		if n := len(world.Actors["alice"].RoomAccess); n != 1 {
			t.Errorf("alice holds %d rooms tonight, want 1", n)
		}
	})
}

func TestRoomOrderInTheWay(t *testing.T) {
	today := time.Date(2026, 6, 25, 0, 0, 0, 0, time.UTC)
	day := func(n int) time.Time { return today.AddDate(0, 0, n) }
	tests := []struct {
		name          string
		bookedFrom, q int
		wantFrom, n   int
		inTheWay      bool
	}{
		{"due today, any night", 0, 1, 9, 1, true},
		{"overdue, any night", -1, 1, 9, 1, true},
		{"same night", 3, 1, 3, 1, true},
		{"stay ends on the booked morning", 3, 1, 0, 3, false},
		{"stay reaches the booked night", 3, 1, 0, 4, true},
		{"stay starts inside the booking", 3, 5, 7, 1, true},
		{"stay starts when the booking ends", 3, 5, 8, 1, false},
	}
	for _, tc := range tests {
		o := &sim.Order{State: sim.OrderStateReady, SellerID: "bob", BuyerID: "alice", Qty: tc.q, ReadyBy: day(tc.bookedFrom)}
		if got := sim.RoomOrderInTheWay(o, "bob", "alice", day(tc.wantFrom), tc.n, today); got != tc.inTheWay {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.inTheWay)
		}
	}
}

// TestRoomSale_NightsLimit — the buyer's offer and the keeper's quote are both
// refused past the limit, and the refusal names it.
func TestRoomSale_NightsLimit(t *testing.T) {
	w, stop := roomSaleWorld(t)
	defer stop()
	at := time.Now().UTC()
	quote := func(nights int) error {
		_, err := w.Send(sim.SceneQuoteCreate("bob", []sim.QuoteLineInput{{ItemName: "nights_stay", Qty: nights}}, 4, false, "", nil, at))
		return err
	}
	for _, nights := range []int{sim.MaxLodgingNights + 1, sim.MaxPayWithItemQty} {
		if _, err := offerRoom(w, nights, 0, at); err == nil || !strings.Contains(err.Error(), "at most 14 nights") {
			t.Errorf("offer for %d nights: err = %v", nights, err)
		}
		if err := quote(nights); err == nil || !strings.Contains(err.Error(), "at most 14 nights") {
			t.Errorf("quote for %d nights: err = %v", nights, err)
		}
	}
	if err := quote(sim.MaxLodgingNights); err != nil {
		t.Errorf("quote at the limit: %v", err)
	}
	if _, err := offerRoom(w, sim.MaxLodgingNights, 0, at); err != nil {
		t.Errorf("offer at the limit: %v", err)
	}
}

// TestGather_Limit — one gather asks for a load a person could carry off, and a
// well's use counter stops at what its column holds.
func TestGather_Limit(t *testing.T) {
	w, cancel := buildDamageWorld(t)
	defer cancel()
	placeAt(t, w, "joseph", "well-a")
	grantForageEntry(t, w, "joseph", "water")
	if _, err := w.Send(sim.Gather("joseph", sim.MaxGatherPerTrip+1, time.Now())); err == nil || !strings.Contains(err.Error(), "at most 50") {
		t.Errorf("gather past the limit: err = %v", err)
	}
	mustSend(t, w, func(world *sim.World) { world.VillageObjects["well-a"].UseSinceRepair = math.MaxInt32 - 1 })
	if _, err := w.Send(sim.Gather("joseph", sim.MaxGatherPerTrip, time.Now())); err != nil {
		t.Fatalf("gather at the limit: %v", err)
	}
	mustSend(t, w, func(world *sim.World) {
		if got := world.VillageObjects["well-a"].UseSinceRepair; got != math.MaxInt32 {
			t.Errorf("well use = %d, want it to stop at %d", got, math.MaxInt32)
		}
	})
}
