package sim

import (
	"testing"
	"time"
)

// lodger_rebook_booked_test.go — LLM-1123. A player who buys the next night the
// evening before holds a Ready order for it. The auto-renewal must not charge for
// that night again; ContinuePaidStays gives it to them (lodger_paid_stay_test.go).

// bookedRebookCheckout is the checkout the lodger's grant runs to: day D, 11:00.
var bookedRebookCheckout = time.Date(2026, 5, 24, 11, 0, 0, 0, time.UTC)

// bookedRebookWorld is a lodger with 10 coins whose room runs to checkout on day
// D, and one room order (#50) with hannah whose first night is readyBy.
func bookedRebookWorld(readyBy time.Time, nights int) (*World, *Actor, *Actor, *Order) {
	lodger := rebookLodger("jefferey", 10, 2, bookedRebookCheckout)
	keeper := rebookKeeper("hannah")
	w := rebookTestWorld(28, 11, lodger, keeper) // nightly = 4
	w.ItemKinds = map[ItemKind]*ItemKindDef{
		"nights_stay": {Name: "nights_stay", Capabilities: []string{"service", "lodging"}},
		"stew":        {Name: "stew"},
	}
	o := &Order{
		ID: 50, LedgerID: 50, State: OrderStateReady, BuyerID: "jefferey", SellerID: "hannah",
		Item: "nights_stay", Qty: nights, Amount: 4 * nights, ConsumerIDs: []ActorID{"jefferey"},
		ReadyBy:   readyBy,
		ExpiresAt: orderExpiresAt(w, "nights_stay", readyBy, rebookNow),
	}
	w.Orders = map[OrderID]*Order{o.ID: o}
	return w, lodger, keeper, o
}

// sweepBooked runs the renewal at `at` with the player's client connected.
func sweepBooked(t *testing.T, w *World, lodger *Actor, at time.Time) RebookLodgersResult {
	t.Helper()
	seen := at
	lodger.LastPCSeenAt = &seen
	res, err := RebookLodgersDue(at).Fn(w)
	if err != nil {
		t.Fatalf("RebookLodgersDue: %v", err)
	}
	return res.(RebookLodgersResult)
}

func TestRebook_NextNightAlreadyBooked(t *testing.T) {
	night := func(day int) time.Time { return time.Date(2026, 5, day, 0, 0, 0, 0, time.UTC) }
	cases := map[string]struct {
		readyBy time.Time
		nights  int
		change  func(w *World, o *Order)
		charged bool
	}{
		"next night bought the evening before": {readyBy: night(24), nights: 1},
		"several nights from the next one":     {readyBy: night(24), nights: 3},
		"bought from another worker at the inn": {readyBy: night(24), nights: 1, change: func(w *World, o *Order) {
			w.Actors["zeb"] = &Actor{ID: "zeb", WorkStructureID: "inn"}
			o.SellerID = "zeb"
		}},
		// The next night itself is still unpaid in these.
		"booked for the night after": {readyBy: night(25), nights: 1, charged: true},
		// Never handed over, and it lapses at the same checkout as the grant: to
		// skip the renewal would leave the player with neither.
		"overdue booking for the night just past": {readyBy: night(23), nights: 1, charged: true},
		// A row saved without an expiry loads with a far-future one.
		"overdue booking that never expires": {readyBy: night(23), nights: 1, charged: true, change: func(_ *World, o *Order) {
			o.ExpiresAt = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
		}},
		"overdue booking beside the next night's": {readyBy: night(24), nights: 1, change: func(w *World, o *Order) {
			old := *o
			old.ID, old.ReadyBy = 49, night(23)
			w.Orders[old.ID] = &old
		}},
		"delivered order": {readyBy: night(24), nights: 1, charged: true, change: func(_ *World, o *Order) {
			o.State = OrderStateDelivered
		}},
		"expired order": {readyBy: night(24), nights: 1, charged: true, change: func(_ *World, o *Order) {
			o.State = OrderStateExpired
		}},
		"another buyer's order": {readyBy: night(24), nights: 1, charged: true, change: func(_ *World, o *Order) {
			o.BuyerID = "ezekiel"
			o.ConsumerIDs = []ActorID{"ezekiel"}
		}},
		"another inn's order": {readyBy: night(24), nights: 1, charged: true, change: func(w *World, o *Order) {
			w.Actors["john"] = &Actor{ID: "john", WorkStructureID: "tavern"}
			o.SellerID = "john"
		}},
		"order for goods": {readyBy: night(24), nights: 1, charged: true, change: func(_ *World, o *Order) {
			o.Item = "stew"
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w, lodger, keeper, o := bookedRebookWorld(tc.readyBy, tc.nights)
			if tc.change != nil {
				tc.change(w, o)
			}
			// 05:00 on day D, as the renewal window opens.
			res := sweepBooked(t, w, lodger, bookedRebookCheckout.Add(-autoRebookLeadTime))

			wantCoins, wantRent, wantUntil := 10, 0, bookedRebookCheckout
			if tc.charged {
				wantCoins, wantRent, wantUntil = 6, 4, bookedRebookCheckout.AddDate(0, 0, 1)
			}
			if lodger.Coins != wantCoins || keeper.Coins != wantRent {
				t.Errorf("coins lodger=%d keeper=%d, want %d and %d", lodger.Coins, keeper.Coins, wantCoins, wantRent)
			}
			if got := *lodger.RoomAccess[RoomAccessKey{RoomID: 2, Source: AccessSourceLedger}].ExpiresAt; !got.Equal(wantUntil) {
				t.Errorf("room runs until %v, want %v", got, wantUntil)
			}
			wantRenewals := 0
			if tc.charged {
				wantRenewals = 1
			}
			if len(res.Renewals) != wantRenewals {
				t.Errorf("renewals = %d, want %d", len(res.Renewals), wantRenewals)
			}
		})
	}
}

// The night is the village's calendar date, not the UTC one: checkout at 20:00
// in New York is already the next day in UTC.
func TestRebook_NextNightAlreadyBooked_VillageDate(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("no tz data: %v", err)
	}
	w, lodger, _, o := bookedRebookWorld(time.Date(2026, 5, 24, 0, 0, 0, 0, time.UTC), 1)
	w.Settings.Location = ny
	w.Settings.LodgingCheckOutHour = 20
	checkout := time.Date(2026, 5, 24, 20, 0, 0, 0, ny)
	lodger.RoomAccess[RoomAccessKey{RoomID: 2, Source: AccessSourceLedger}].ExpiresAt = &checkout
	o.ExpiresAt = orderExpiresAt(w, "nights_stay", o.ReadyBy, rebookNow)

	res := sweepBooked(t, w, lodger, checkout.Add(-time.Hour))
	if lodger.Coins != 10 || len(res.Renewals) != 0 {
		t.Errorf("coins = %d, renewals = %d, want 10 and 0", lodger.Coins, len(res.Renewals))
	}
}

// An offline player's room is still held free (LLM-450), paid booking or not.
func TestRebook_NextNightBooked_OfflineStillHeld(t *testing.T) {
	w, lodger, keeper, _ := bookedRebookWorld(time.Date(2026, 5, 24, 0, 0, 0, 0, time.UTC), 1)
	at := bookedRebookCheckout.Add(-time.Hour)
	stale := at.Add(-time.Hour)
	lodger.LastPCSeenAt = &stale
	res, err := RebookLodgersDue(at).Fn(w)
	if err != nil {
		t.Fatalf("RebookLodgersDue: %v", err)
	}
	r := res.(RebookLodgersResult)
	if lodger.Coins != 10 || keeper.Coins != 0 || r.Holds != 1 || len(r.Renewals) != 0 {
		t.Errorf("lodger=%d keeper=%d holds=%d renewals=%d, want 10, 0, 1 and 0",
			lodger.Coins, keeper.Coins, r.Holds, len(r.Renewals))
	}
	want := bookedRebookCheckout.AddDate(0, 0, 1)
	if got := *lodger.RoomAccess[RoomAccessKey{RoomID: 2, Source: AccessSourceLedger}].ExpiresAt; !got.Equal(want) {
		t.Errorf("room held until %v, want %v", got, want)
	}
}
