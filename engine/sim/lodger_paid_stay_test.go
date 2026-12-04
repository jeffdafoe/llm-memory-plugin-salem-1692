package sim

import (
	"testing"
	"time"
)

// lodger_paid_stay_test.go — LLM-1181. A lodger who has paid for the next night keeps
// the room at checkout. The world is bookedRebookWorld: jefferey's room (bedroom_1 at
// the inn) runs to day D (2026-05-24) 11:00, and order #50 with hannah is paid.

func paidStayNight(day int) time.Time { return time.Date(2026, 5, day, 0, 0, 0, 0, time.UTC) }

// paidStayGrant is the lodger's grant on bedroom_1.
func paidStayGrant(lodger *Actor) *RoomAccess {
	return lodger.RoomAccess[RoomAccessKey{RoomID: 2, Source: AccessSourceLedger}]
}

// roomSweep runs one room sweep (RunRoomSweep's order), then the order sweep's lapse of
// anything past its deadline, with the player's client connected or not.
func roomSweep(t *testing.T, w *World, lodger *Actor, at time.Time, online bool) {
	t.Helper()
	seen := at
	if !online {
		seen = at.Add(-24 * time.Hour)
	}
	lodger.LastPCSeenAt = &seen
	for _, cmd := range []Command{RebookLodgersDue(at), ContinuePaidStays(at), ExpireRoomAccess(at), EvictExpiredOccupants(at)} {
		if _, err := cmd.Fn(w); err != nil {
			t.Fatalf("room sweep at %v: %v", at, err)
		}
	}
	restartExpirePendingOrders(w, at)
}

// sweepThrough runs the sweeps every half hour from `from` to `to`.
func sweepThrough(t *testing.T, w *World, lodger *Actor, from, to time.Time, online bool) {
	t.Helper()
	for at := from; !at.After(to); at = at.Add(30 * time.Minute) {
		roomSweep(t, w, lodger, at, online)
	}
}

func TestPaidNightKeepsTheRoomThroughCheckout(t *testing.T) {
	evening := bookedRebookCheckout.Add(-15 * time.Hour) // 20:00 on D-1
	afternoon := bookedRebookCheckout.Add(3 * time.Hour)
	cases := map[string]struct {
		kind    ActorKind
		readyBy time.Time
		nights  int
		change  func(w *World, o *Order)
		until   time.Time // zero: the room is gone at checkout
		ready   bool      // the order still waits for the keeper
	}{
		"player":         {kind: KindPC, readyBy: paidStayNight(24), nights: 1, until: bookedRebookCheckout.AddDate(0, 0, 1)},
		"villager":       {kind: KindNPCStateful, readyBy: paidStayNight(24), nights: 1, until: bookedRebookCheckout.AddDate(0, 0, 1)},
		"several nights": {kind: KindNPCStateful, readyBy: paidStayNight(24), nights: 3, until: bookedRebookCheckout.AddDate(0, 0, 3)},
		"sold by another worker at the inn": {kind: KindNPCStateful, readyBy: paidStayNight(24), nights: 1,
			change: func(w *World, o *Order) {
				w.Actors["zeb"] = &Actor{ID: "zeb", WorkStructureID: "inn"}
				o.SellerID = "zeb"
			},
			until: bookedRebookCheckout.AddDate(0, 0, 1)},
		// These nights do not join up with the stay, so the keeper still hands them over.
		"another inn": {kind: KindNPCStateful, readyBy: paidStayNight(24), nights: 1, ready: true,
			change: func(w *World, o *Order) {
				w.Actors["john"] = &Actor{ID: "john", WorkStructureID: "tavern"}
				o.SellerID = "john"
			}},
		"a later night, with a gap": {kind: KindNPCStateful, readyBy: paidStayNight(25), nights: 1, ready: true},
		"someone else's night": {kind: KindNPCStateful, readyBy: paidStayNight(24), nights: 1, ready: true,
			change: func(_ *World, o *Order) {
				o.BuyerID, o.ConsumerIDs = "ezekiel", []ActorID{"ezekiel"}
			}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w, lodger, keeper, o := bookedRebookWorld(tc.readyBy, tc.nights)
			lodger.Kind = tc.kind
			if tc.kind == KindPC {
				lodger.LoginUsername = "jeff"
			}
			lodger.InsideRoomID = 2
			if tc.change != nil {
				tc.change(w, o)
			}
			sweepThrough(t, w, lodger, evening, afternoon, true)

			grant := paidStayGrant(lodger)
			if tc.until.IsZero() {
				if grant.Active {
					t.Errorf("room runs until %v, want it ended at checkout", grant.ExpiresAt)
				}
			} else if !grant.Active || !grant.ExpiresAt.Equal(tc.until) || len(lodger.RoomAccess) != 1 || lodger.InsideRoomID != 2 {
				t.Errorf("active=%v until=%v rooms=%d inside=%d, want the same room until %v",
					grant.Active, grant.ExpiresAt, len(lodger.RoomAccess), lodger.InsideRoomID, tc.until)
			}
			if got := o.State == OrderStateReady; got != tc.ready {
				t.Errorf("order state = %q, want ready=%v", o.State, tc.ready)
			}
			// The night was paid for when it was bought: no coin moves now.
			if lodger.Coins != 10 || keeper.Coins != 0 {
				t.Errorf("coins lodger=%d keeper=%d, want 10 and 0", lodger.Coins, keeper.Coins)
			}
		})
	}
}

// A used night is not refunded later, and the keeper cannot hand it over again.
func TestPaidNightIsUsedOnce(t *testing.T) {
	w, lodger, keeper, o := bookedRebookWorld(paidStayNight(24), 1)
	lodger.Kind = KindNPCStateful
	sweepThrough(t, w, lodger, bookedRebookCheckout.Add(-12*time.Hour), bookedRebookCheckout.AddDate(0, 0, 2), true)

	if o.State != OrderStateDelivered || o.DeliveredAt == nil {
		t.Errorf("order state = %q, delivered at %v, want delivered", o.State, o.DeliveredAt)
	}
	if lodger.Coins != 10 || keeper.Coins != 0 {
		t.Errorf("coins lodger=%d keeper=%d, want 10 and 0: no refund", lodger.Coins, keeper.Coins)
	}
	if grant := paidStayGrant(lodger); grant.Active || !grant.ExpiresAt.Equal(bookedRebookCheckout.AddDate(0, 0, 1)) {
		t.Errorf("active=%v until %v, want one more night and then out", grant.Active, grant.ExpiresAt)
	}
	if _, err := DeliverOrder("hannah", o.ID, bookedRebookCheckout.Add(time.Hour)).Fn(w); err == nil {
		t.Error("the keeper handed over a night that was already used")
	}
}

// A keeper who does hand the room over before the sweep gives that one night only.
func TestPaidNightHandedOverByTheKeeper(t *testing.T) {
	w, lodger, keeper, o := bookedRebookWorld(paidStayNight(24), 1)
	lodger.Kind = KindNPCStateful
	lodger.CurrentHuddleID, keeper.CurrentHuddleID = "h1", "h1"
	if _, err := DeliverOrder("hannah", o.ID, paidStayNight(24).Add(time.Hour)).Fn(w); err != nil {
		t.Fatalf("DeliverOrder: %v", err)
	}
	sweepThrough(t, w, lodger, paidStayNight(24).Add(2*time.Hour), bookedRebookCheckout.Add(time.Hour), true)
	if grant := paidStayGrant(lodger); !grant.Active || !grant.ExpiresAt.Equal(bookedRebookCheckout.AddDate(0, 0, 1)) {
		t.Errorf("active=%v until %v, want one night", grant.Active, grant.ExpiresAt)
	}
}

// No hand-over took place, so the event that voices and logs one is not sent.
func TestPaidNightSendsNoHandover(t *testing.T) {
	w, lodger, _, _ := bookedRebookWorld(paidStayNight(24), 1)
	lodger.Kind = KindNPCStateful
	delivered := 0
	w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
		if _, ok := evt.(*OrderDelivered); ok {
			delivered++
		}
	}))
	res, err := ContinuePaidStays(bookedRebookCheckout.Add(-time.Hour)).Fn(w)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.(ContinuePaidStaysResult).Continued); n != 1 || delivered != 0 {
		t.Errorf("continued=%d delivered events=%d, want 1 and 0", n, delivered)
	}
}

// An absent player's room is held free (LLM-450), and the paid night moves with it, past
// the date it would have lapsed on and over a restart. Broke by their return, they still
// have the night they paid for.
func TestPaidNightOfAnOfflinePlayer(t *testing.T) {
	w, lodger, keeper, o := bookedRebookWorld(paidStayNight(24), 1)
	w.PayLedger = map[LedgerID]*PayLedgerEntry{o.LedgerID: {ID: o.LedgerID, ReadyBy: o.ReadyBy}}
	lodger.Coins = 0
	back := bookedRebookCheckout.AddDate(0, 0, 2).Add(3 * time.Hour) // D+2, 14:00
	sweepThrough(t, w, lodger, paidStayNight(24), back, false)
	restartExpirePendingOrders(w, back)
	if grant := paidStayGrant(lodger); !grant.Active || !grant.ExpiresAt.Equal(bookedRebookCheckout.AddDate(0, 0, 3)) {
		t.Fatalf("while away: active=%v until %v, want held to D+3", grant.Active, grant.ExpiresAt)
	}
	if o.State != OrderStateReady || !o.ReadyBy.Equal(paidStayNight(27)) || !w.PayLedger[o.LedgerID].ReadyBy.Equal(paidStayNight(27)) ||
		!o.ExpiresAt.Equal(bookedRebookCheckout.AddDate(0, 0, 4)) {
		t.Fatalf("while away: order %q for %v lapsing %v, want it waiting for D+3", o.State, o.ReadyBy, o.ExpiresAt)
	}

	sweepThrough(t, w, lodger, back, bookedRebookCheckout.AddDate(0, 0, 3).Add(time.Hour), true)
	if grant := paidStayGrant(lodger); !grant.Active || !grant.ExpiresAt.Equal(bookedRebookCheckout.AddDate(0, 0, 4)) || o.State != OrderStateDelivered {
		t.Errorf("after the return: active=%v until %v order %q, want the paid night used", grant.Active, grant.ExpiresAt, o.State)
	}
	if lodger.Coins != 0 || keeper.Coins != 0 {
		t.Errorf("coins lodger=%d keeper=%d, want 0 and 0", lodger.Coins, keeper.Coins)
	}
}

// Two single nights booked one after the other stay two nights through a hold, and a
// booking with a gap before it keeps its own date.
func TestPaidNightsOfAnOfflinePlayerStayApart(t *testing.T) {
	w, lodger, _, first := bookedRebookWorld(paidStayNight(24), 1)
	book := func(id OrderID, day int) *Order {
		o := *first
		o.ID, o.LedgerID, o.ReadyBy = id, LedgerID(id), paidStayNight(day)
		o.ExpiresAt = orderExpiresAt(w, o.Item, o.ReadyBy, rebookNow)
		w.Orders[id] = &o
		return &o
	}
	second, later := book(51, 25), book(52, 28)
	roomSweep(t, w, lodger, bookedRebookCheckout.Add(-time.Hour), false)
	if !first.ReadyBy.Equal(paidStayNight(25)) || !second.ReadyBy.Equal(paidStayNight(26)) || !later.ReadyBy.Equal(paidStayNight(28)) {
		t.Fatalf("nights %v, %v and %v, want the 25th, the 26th and the 28th", first.ReadyBy, second.ReadyBy, later.ReadyBy)
	}
	// Back for good: both are used, and the stay runs on to the 27th.
	sweepThrough(t, w, lodger, bookedRebookCheckout.Add(time.Hour), bookedRebookCheckout.AddDate(0, 0, 2).Add(time.Hour), true)
	if grant := paidStayGrant(lodger); first.State != OrderStateDelivered || second.State != OrderStateDelivered ||
		!grant.ExpiresAt.Equal(bookedRebookCheckout.AddDate(0, 0, 3)) || lodger.Coins != 10 {
		t.Errorf("orders %q and %q, room until %v, %d coins; want both used, the 27th, and 10", first.State, second.State, grant.ExpiresAt, lodger.Coins)
	}
}

// The engine was down at checkout. The first sweep finds the stay already over and not
// swept yet, and the paid night continues it, for a player too: the hold for an absent
// player needs a grant that still runs.
func TestPaidNightAfterARestartPastCheckout(t *testing.T) {
	for _, kind := range []ActorKind{KindPC, KindNPCStateful} {
		w, lodger, _, o := bookedRebookWorld(paidStayNight(24), 1)
		lodger.Kind = kind
		// A free room that comes first by name: the lodger still keeps their own.
		w.Structures["inn"].Rooms = append(w.Structures["inn"].Rooms, &Room{ID: 3, StructureID: "inn", Kind: RoomKindPrivate, Name: "bedroom_0"})
		at := bookedRebookCheckout.Add(4 * time.Hour)
		restartExpirePendingOrders(w, at)
		roomSweep(t, w, lodger, at, false)
		if grant := paidStayGrant(lodger); !grant.Active || !grant.ExpiresAt.Equal(bookedRebookCheckout.AddDate(0, 0, 1)) || o.State != OrderStateDelivered || len(lodger.RoomAccess) != 1 {
			t.Errorf("%v: active=%v until %v order %q, want the room kept", kind, grant.Active, grant.ExpiresAt, o.State)
		}
	}
}

// Down past the paid night itself: the order lapses with a refund, and is not spent on
// a night that is over.
func TestPaidNightOverBeforeTheRestart(t *testing.T) {
	for name, neverExpires := range map[string]bool{"lapsed": false, "saved without an expiry": true} {
		w, lodger, keeper, o := bookedRebookWorld(paidStayNight(24), 1)
		lodger.Kind = KindNPCStateful
		keeper.Coins = 4
		if neverExpires {
			o.ExpiresAt = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
		}
		at := bookedRebookCheckout.AddDate(0, 0, 1).Add(time.Hour)
		restartExpirePendingOrders(w, at)
		roomSweep(t, w, lodger, at, true)
		if o.State == OrderStateDelivered || paidStayGrant(lodger).Active {
			t.Errorf("%s: order %q, room active=%v, want the night not used", name, o.State, paidStayGrant(lodger).Active)
		}
		if !neverExpires && lodger.Coins != 14 {
			t.Errorf("%s: lodger has %d coins, want 14 (refunded)", name, lodger.Coins)
		}
	}
}
