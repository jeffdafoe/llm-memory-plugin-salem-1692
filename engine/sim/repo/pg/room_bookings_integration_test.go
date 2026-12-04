package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// room_bookings_integration_test.go — room sales and the checkpoint, against a
// real Postgres (LLM-1119, LLM-1148). pay_ledger keeps one delivered room per
// (guest, keeper, night), and a room's dates must fit their columns. Only a real
// database enforces either rule, so the room paths run here through the engine's
// own commands, with a save after each step.

const (
	bookingGuestID  = sim.ActorID("aaaaaaaa-0000-0000-0000-000000001119")
	bookingKeeperID = sim.ActorID("bbbbbbbb-0000-0000-0000-000000001119")
	bookingInnID    = sim.StructureID("cccccccc-0000-0000-0000-000000001119")
)

// bookingInn is a saved and reloaded village with one inn, its keeper and a
// homeless guest, with the production order sink wired.
type bookingInn struct {
	t    *testing.T
	f    *integrationFixture
	repo sim.Repository
	w    *sim.World
	// today is 15:00 village time on the day the test starts; a room booked
	// then for "in 1 day" is for the night of tomorrow().
	today time.Time
}

func newBookingInn(t *testing.T) *bookingInn {
	t.Helper()
	f := newFixture(t)
	ctx := t.Context()
	if _, err := f.Pool.Exec(ctx, `
		INSERT INTO item_kind (name, display_label, category, capabilities)
		VALUES ('nights_stay', 'a night''s stay', 'service', '{service,lodging}')
		ON CONFLICT (name) DO UPDATE SET capabilities = EXCLUDED.capabilities`); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	inn := &bookingInn{t: t, f: f, repo: NewRepository(f.Pool)}

	seed := checkpointableWorld(inn.repo)
	seed.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(bookingInnID): {ID: sim.VillageObjectID(bookingInnID), AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen},
	}
	seed.Structures = map[sim.StructureID]*sim.Structure{
		bookingInnID: {ID: bookingInnID, DisplayName: "Inn", Rooms: []*sim.Room{
			{ID: 1, StructureID: bookingInnID, Kind: sim.RoomKindCommon, Name: "common"},
			{ID: 2, StructureID: bookingInnID, Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
			{ID: 3, StructureID: bookingInnID, Kind: sim.RoomKindPrivate, Name: "bedroom_2"},
		}},
	}
	seed.Actors = map[sim.ActorID]*sim.Actor{
		bookingGuestID:  {ID: bookingGuestID, DisplayName: "Jefferey", State: sim.StateIdle, Coins: 100, InsideStructureID: bookingInnID},
		bookingKeeperID: {ID: bookingKeeperID, DisplayName: "Hannah", State: sim.StateIdle, Coins: 50, InsideStructureID: bookingInnID, WorkStructureID: bookingInnID},
	}
	if err := SaveWorld(ctx, inn.repo, seed.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (seed): %v", err)
	}
	inn.restart()

	local := time.Now().In(inn.w.Settings.Location)
	inn.today = time.Date(local.Year(), local.Month(), local.Day(), 15, 0, 0, 0, inn.w.Settings.Location)
	return inn
}

// withBookings saves rooms the guest paid for tonight, one per quantity, as
// orders 100, 101 and so on, and reloads the village.
func (inn *bookingInn) withBookings(nights ...int) *bookingInn {
	inn.t.Helper()
	tonight := night(inn.today)
	for i, qty := range nights {
		id := sim.OrderID(100 + i)
		inn.w.Orders[id] = &sim.Order{
			ID: id, LedgerID: sim.LedgerID(id), State: sim.OrderStateReady,
			BuyerID: bookingGuestID, SellerID: bookingKeeperID, Item: "nights_stay", Qty: qty, Amount: 4,
			ConsumerIDs: []sim.ActorID{bookingGuestID},
			CreatedAt:   time.Now().UTC(), ReadyBy: tonight, ExpiresAt: tonight.AddDate(0, 0, 2),
		}
	}
	inn.save("with the bookings")
	inn.restart()
	return inn
}

// restart loads the village from the database, as a boot does, and puts the
// guest and the keeper back in conversation. Anything not saved is lost.
func (inn *bookingInn) restart() {
	inn.t.Helper()
	w, err := LoadWorld(inn.t.Context(), inn.repo, true /*requireAllImpl*/)
	if err != nil {
		inn.t.Fatalf("LoadWorld: %v", err)
	}
	w.SetTerminalOrderSink(NewOrdersRepo(inn.f.Pool))
	w.Settings.LodgingCheckOutHour = 11
	inn.w = w
	now := time.Now().UTC()
	scene := inn.mustDo("CreateScene", sim.CreateScene("test", sim.NewStructureBound(bookingInnID), now)).(sim.SceneID)
	inn.mustDo("JoinHuddle keeper", sim.JoinHuddle(bookingKeeperID, bookingInnID, scene, now))
	inn.mustDo("JoinHuddle guest", sim.JoinHuddle(bookingGuestID, bookingInnID, scene, now))
}

// The world is not running, so a command is called directly on this goroutine.
func (inn *bookingInn) do(c sim.Command) (any, error) { return c.Fn(inn.w) }

func (inn *bookingInn) mustDo(what string, c sim.Command) any {
	inn.t.Helper()
	res, err := inn.do(c)
	if err != nil {
		inn.t.Fatalf("%s: %v", what, err)
	}
	return res
}

// save writes a checkpoint the way CheckpointNow does.
func (inn *bookingInn) save(when string) {
	inn.t.Helper()
	cp := inn.w.BuildCheckpointSnapshot()
	cp.ClampToPersistable()
	if err := SaveWorld(inn.t.Context(), inn.repo, cp); err != nil {
		inn.t.Fatalf("checkpoint %s: %v", when, err)
	}
}

func (inn *bookingInn) tomorrow() time.Time { return inn.today.AddDate(0, 0, 1) }

// night is the ready_by date of the night that starts on day's calendar date.
func night(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
}

// offerRoom is the guest offering for a room some days ahead.
func (inn *bookingInn) offerRoom(nights, daysAhead int, at time.Time) (sim.LedgerID, error) {
	res, err := inn.do(sim.PayWithItem(bookingGuestID, "Hannah", "nights_stay", nights, 4*nights, false, nil, nil, 0, 0, "", at,
		sim.PayWithItemOpts{ReadyInDays: daysAhead}))
	if err != nil {
		return 0, err
	}
	return res.(sim.PayWithItemResult).LedgerID, nil
}

// savedNight reads the ready_by and status of an order's row.
func (inn *bookingInn) savedNight(id sim.OrderID) (time.Time, string) {
	inn.t.Helper()
	var readyBy time.Time
	var status string
	if err := inn.f.Pool.QueryRow(inn.t.Context(),
		`SELECT ready_by, fulfillment_status FROM pay_ledger WHERE id = $1`, int64(id)).Scan(&readyBy, &status); err != nil {
		inn.t.Fatalf("read pay_ledger row %d: %v", id, err)
	}
	return readyBy, status
}

// TestIntegration_RoomBookedAhead_ThenOfferedSameDay — a guest books tomorrow's
// room, and tomorrow the keeper quotes them a room for that same night. The
// booked room is the one they get, and the village saves after every step.
func TestIntegration_RoomBookedAhead_ThenOfferedSameDay(t *testing.T) {
	inn := newBookingInn(t)

	ledgerID, err := inn.offerRoom(1, 1, inn.today)
	if err != nil {
		t.Fatalf("book ahead: %v", err)
	}
	inn.mustDo("AcceptPay", sim.AcceptPay(bookingKeeperID, ledgerID, inn.today))
	inn.save("after the booking")

	at := inn.tomorrow()
	quote := inn.mustDo("SceneQuoteCreate", sim.SceneQuoteCreate(bookingKeeperID,
		[]sim.QuoteLineInput{{ItemName: "nights_stay", Qty: 1}}, 4, false, "Jefferey", nil, at)).(sim.SceneQuoteCreateResult)
	if _, err := inn.do(sim.PayWithItem(bookingGuestID, "Hannah", "nights_stay", 1, 4, false, nil, nil, quote.QuoteID, 0, "", at)); err == nil {
		t.Error("the guest bought a second room for the night they had already booked")
	}
	inn.save("after the quote")

	inn.mustDo("DeliverOrder", sim.DeliverOrder(bookingKeeperID, sim.OrderID(ledgerID), at))
	inn.save("after the check-in")
	if got, status := inn.savedNight(sim.OrderID(ledgerID)); !got.Equal(night(at)) || status != "delivered" {
		t.Errorf("saved booking = %s %s, want %s delivered", got.Format(time.DateOnly), status, night(at).Format(time.DateOnly))
	}
}

// TestIntegration_TwoSavedBookingsForOneNight — a village can already hold two
// paid bookings for one night. Handing over both extends the stay, and the night
// the engine gives the second is the night saved on its row.
func TestIntegration_TwoSavedBookingsForOneNight(t *testing.T) {
	inn := newBookingInn(t).withBookings(1, 1)
	at := inn.today
	inn.mustDo("DeliverOrder 100", sim.DeliverOrder(bookingKeeperID, 100, at))
	inn.save("after the first check-in")
	inn.mustDo("DeliverOrder 101", sim.DeliverOrder(bookingKeeperID, 101, at))
	inn.save("after the second check-in")

	first, _ := inn.savedNight(100)
	second, status := inn.savedNight(101)
	if !second.Equal(first.AddDate(0, 0, 1)) || status != "delivered" {
		t.Errorf("saved nights = %s and %s (%s), want consecutive nights", first.Format(time.DateOnly), second.Format(time.DateOnly), status)
	}
}

// TestIntegration_RoomBoughtAgainWithoutTheGrant — a guest who comes back the same
// day without their room, as a returning traveler does, can take one again.
func TestIntegration_RoomBoughtAgainWithoutTheGrant(t *testing.T) {
	inn := newBookingInn(t)
	for _, when := range []string{"after the first room", "after the second room"} {
		ledgerID, err := inn.offerRoom(1, 0, inn.today)
		if err != nil {
			t.Fatalf("offer: %v", err)
		}
		inn.mustDo("AcceptPay", sim.AcceptPay(bookingKeeperID, ledgerID, inn.today))
		inn.save(when)
		inn.w.Actors[bookingGuestID].RoomAccess = nil
	}
}

// TestIntegration_RoomCheckIn_LostWithTheCrash — a crash between a check-in and
// the next save loses the guest's room. The booking must come back with it, so
// the guest can be checked in again and the village can save.
func TestIntegration_RoomCheckIn_LostWithTheCrash(t *testing.T) {
	inn := newBookingInn(t).withBookings(1)
	inn.mustDo("DeliverOrder", sim.DeliverOrder(bookingKeeperID, 100, inn.today))

	inn.restart() // no save in between

	if o := inn.w.Orders[100]; o == nil || o.State != sim.OrderStateReady {
		t.Errorf("booking after the crash = %+v, want ready again: the guest's room was not saved", o)
		// The guest has no room, so they buy one for the same night.
		ledgerID, err := inn.offerRoom(1, 0, inn.today)
		if err != nil {
			t.Fatalf("buy a room again: %v", err)
		}
		inn.mustDo("AcceptPay", sim.AcceptPay(bookingKeeperID, ledgerID, inn.today))
	} else {
		inn.mustDo("DeliverOrder again", sim.DeliverOrder(bookingKeeperID, 100, inn.today))
	}
	inn.save("after the second check-in")
}

// TestIntegration_SavedBookingForTooManyNights — a booking saved before the
// nights limit is handed over for the limit, and the village still saves.
func TestIntegration_SavedBookingForTooManyNights(t *testing.T) {
	const farTooMany = 146_000_000
	inn := newBookingInn(t).withBookings(farTooMany)
	inn.mustDo("DeliverOrder", sim.DeliverOrder(bookingKeeperID, 100, inn.today))
	inn.save("after the check-in")
	for _, ra := range inn.w.Actors[bookingGuestID].RoomAccess {
		if ra.ExpiresAt.After(inn.today.AddDate(0, 2, 0)) {
			t.Errorf("room held until %s", ra.ExpiresAt)
		}
	}
}

// TestIntegration_SaveWorld_RoomDatePastTheCalendar — a room date no column can
// hold, on a resident, a visitor and an order. Unclamped it fails the save;
// clamped, the village saves.
func TestIntegration_SaveWorld_RoomDatePastTheCalendar(t *testing.T) {
	inn := newBookingInn(t).withBookings(1)
	ctx := t.Context()
	farOff := time.Date(400_000, 1, 1, 0, 0, 0, 0, time.UTC)
	grant := func(room sim.RoomID) map[sim.RoomAccessKey]*sim.RoomAccess {
		until := farOff
		return map[sim.RoomAccessKey]*sim.RoomAccess{{RoomID: room, Source: sim.AccessSourceLedger}: {
			RoomID: room, Source: sim.AccessSourceLedger, LedgerID: 100, ExpiresAt: &until, Active: true, CreatedAt: time.Now().UTC(),
		}}
	}
	persona, ok := sim.VisitorPersonaByName("Roger Standish")
	if !ok {
		t.Fatal("Roger Standish is not a visitor persona")
	}
	visitorID := persona.ID
	traveler := &sim.Actor{
		ID: visitorID, DisplayName: "Roger Standish the messenger", Kind: sim.KindNPCShared, LLMAgent: sim.VisitorAgentName,
		State: sim.StateIdle, Inventory: map[sim.ItemKind]int{}, Pos: sim.TilePos{X: sim.PadX + 3, Y: sim.PadY + 3},
		VisitorState: &sim.VisitorState{Archetype: "messenger", Origin: "Boston", Disposition: "brisk",
			ExpiresAt: time.Now().UTC().Add(6 * time.Hour), Phase: sim.VisitorPhasePresent},
	}

	for _, tc := range []struct {
		name  string
		apply func()
		undo  func()
	}{
		{"resident's room",
			func() { inn.w.Actors[bookingGuestID].RoomAccess = grant(2) },
			func() { inn.w.Actors[bookingGuestID].RoomAccess = nil }},
		{"visitor's room",
			func() { traveler.RoomAccess = grant(3); inn.w.Actors[visitorID] = traveler },
			func() { delete(inn.w.Actors, visitorID) }},
		{"order",
			func() { inn.w.Orders[100].ReadyBy, inn.w.Orders[100].ExpiresAt = farOff, farOff },
			func() {}},
	} {
		tc.apply()
		if err := SaveWorld(ctx, inn.repo, inn.w.BuildCheckpointSnapshot()); err == nil {
			t.Errorf("%s: an unclamped date in the year 400000 saved; the clamp guards nothing", tc.name)
		}
		cp := inn.w.BuildCheckpointSnapshot()
		if cp.ClampToPersistable().Clean() {
			t.Errorf("%s: the clamp corrected nothing", tc.name)
		}
		if err := SaveWorld(ctx, inn.repo, cp); err != nil {
			t.Errorf("%s: clamped save: %v", tc.name, err)
		}
		tc.undo()
	}
}

// TestIntegration_PaidNightContinuesTheStay — a guest with a room buys the next night
// and keeps the room at checkout (LLM-1181). The village restarts before the night is
// given and after: it is given once, and what is saved agrees.
func TestIntegration_PaidNightContinuesTheStay(t *testing.T) {
	inn := newBookingInn(t)
	var ledgerID sim.LedgerID
	for _, when := range []string{"tonight", "the next night"} {
		id, err := inn.offerRoom(1, 0, inn.today)
		if err != nil {
			t.Fatalf("buy %s: %v", when, err)
		}
		inn.mustDo("AcceptPay", sim.AcceptPay(bookingKeeperID, id, inn.today))
		ledgerID = id
	}
	inn.save("after the purchases")
	inn.restart()

	next := inn.tomorrow()
	checkout := time.Date(next.Year(), next.Month(), next.Day(), 11, 0, 0, 0, inn.w.Settings.Location)
	for _, when := range []string{"first", "after the restart"} {
		inn.mustDo("ContinuePaidStays", sim.ContinuePaidStays(checkout.Add(-time.Hour)))
		inn.mustDo("ExpireRoomAccess", sim.ExpireRoomAccess(checkout.Add(time.Hour)))

		guest := inn.w.Actors[bookingGuestID]
		ra := guest.RoomAccess[sim.RoomAccessKey{RoomID: 2, Source: sim.AccessSourceLedger}]
		if ra == nil || !ra.Active || !ra.ExpiresAt.Equal(checkout.AddDate(0, 0, 1)) || len(guest.RoomAccess) != 1 {
			t.Fatalf("%s: the guest holds %+v, want bedroom_1 until %v", when, ra, checkout.AddDate(0, 0, 1))
		}
		if guest.Coins != 92 {
			t.Errorf("%s: the guest has %d coins, want 92", when, guest.Coins)
		}
		inn.save(when)
		if got, status := inn.savedNight(sim.OrderID(ledgerID)); !got.Equal(night(next)) || status != "delivered" {
			t.Errorf("%s: the saved night is %v, %q; want %v, delivered", when, got, status, night(next))
		}
		inn.restart()
	}
}
