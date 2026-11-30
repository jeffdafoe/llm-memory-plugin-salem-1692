package sim

import (
	"testing"
	"time"
)

// room_lapse_test.go — LLM-1017. The NPC lodger lapse at checkout, driven
// through the same two Commands the room sweep runs (rebook, then expire) at one
// instant. The perception "stay ended" line reads the lapsed grant off the
// snapshot, so this pins the state it depends on: the grant goes inactive, keeps
// its ExpiresAt, and reaches the published actor snapshot.

func TestRoomSweep_NPCLodgerLapsesAtCheckout(t *testing.T) {
	checkout := rebookNow // the grant's ExpiresAt: checkout on the last morning
	lodger := rebookLodger("ezekiel", 10, 2, checkout)
	lodger.Kind = KindNPCStateful // NPCs do not auto-renew (LLM-37)
	keeper := rebookKeeper("hannah")
	w := rebookTestWorld(28, 11, lodger, keeper) // nightly 4, affordable

	// One minute past checkout, as the room sweep sees it.
	now := checkout.Add(time.Minute)
	res, err := RebookLodgersDue(now).Fn(w)
	if err != nil {
		t.Fatalf("RebookLodgersDue: %v", err)
	}
	if n := len(res.(RebookLodgersResult).Renewals); n != 0 {
		t.Fatalf("renewals = %d, want 0 (an NPC lodger is not auto-renewed)", n)
	}
	if lodger.Coins != 10 || keeper.Coins != 0 {
		t.Errorf("coins lodger=%d keeper=%d, want 10 and 0 (no rent moved)", lodger.Coins, keeper.Coins)
	}

	exp, err := ExpireRoomAccess(now).Fn(w)
	if err != nil {
		t.Fatalf("ExpireRoomAccess: %v", err)
	}
	if got := exp.(ExpireRoomAccessResult).Expired; got != 1 {
		t.Fatalf("expired = %d, want 1", got)
	}

	key := RoomAccessKey{RoomID: 2, Source: AccessSourceLedger}
	ra := lodger.RoomAccess[key]
	if ra == nil {
		t.Fatal("lapsed grant was removed; the stay-ended line needs it kept")
	}
	if ra.Active {
		t.Error("grant still active after the expire sweep")
	}
	if ra.ExpiresAt == nil || !ra.ExpiresAt.Equal(checkout) {
		t.Errorf("ExpiresAt = %v, want the checkout instant %v kept", ra.ExpiresAt, checkout)
	}
	if IsActiveLedgerGrant(ra, now) {
		t.Error("IsActiveLedgerGrant true for a lapsed grant")
	}

	// The published actor snapshot carries the lapsed grant with its checkout
	// instant, as an independent copy.
	snap := snapshotActor(lodger, 0, false)
	sra := snap.RoomAccess[key]
	if sra == nil || sra.Active || sra.ExpiresAt == nil || !sra.ExpiresAt.Equal(checkout) {
		t.Fatalf("snapshot grant = %+v, want inactive with ExpiresAt %v", sra, checkout)
	}
	if sra == ra || sra.ExpiresAt == ra.ExpiresAt {
		t.Error("snapshot grant aliases the world's grant")
	}

	// A second sweep is a no-op: the lapse is counted once.
	exp, err = ExpireRoomAccess(now.Add(time.Minute)).Fn(w)
	if err != nil {
		t.Fatalf("second ExpireRoomAccess: %v", err)
	}
	if got := exp.(ExpireRoomAccessResult).Expired; got != 0 {
		t.Errorf("second sweep expired = %d, want 0", got)
	}
}

// TestRoomSweep_NPCLodgerLapseRecordsNotice (LLM-1012): the sweep that ends an
// NPC lodger's grant on time records a stay-ended notice naming the inn and
// identifying the grant (room and expiry), so perception can match the
// "## Your lodging" line to it.
func TestRoomSweep_NPCLodgerLapseRecordsNotice(t *testing.T) {
	checkout := rebookNow
	lodger := rebookLodger("ezekiel", 10, 2, checkout)
	lodger.Kind = KindNPCStateful
	w := rebookTestWorld(28, 11, lodger, rebookKeeper("hannah"))

	if _, err := ExpireRoomAccess(checkout.Add(time.Minute)).Fn(w); err != nil {
		t.Fatalf("ExpireRoomAccess: %v", err)
	}
	if len(lodger.Notices) != 1 {
		t.Fatalf("lodger notices = %+v, want one", lodger.Notices)
	}
	c, ok := lodger.Notices[0].Data.(LodgingEndedChange)
	if !ok || c.InnName != "Hannah's Inn" || c.RoomID != 2 || !c.ExpiresAt.Equal(checkout) {
		t.Errorf("notice = %+v, want Hannah's Inn, room 2, expiry %v", lodger.Notices[0].Data, checkout)
	}

	// The second sweep finds nothing to end and records nothing more.
	if _, err := ExpireRoomAccess(checkout.Add(2 * time.Minute)).Fn(w); err != nil {
		t.Fatalf("second ExpireRoomAccess: %v", err)
	}
	if len(lodger.Notices) != 1 {
		t.Errorf("a second sweep added notices: %d", len(lodger.Notices))
	}
}

// TestRoomSweep_LodgingEndedNoNotice covers who is not told: a grant found
// expired long after checkout (the engine was down; the standing line still
// covers the day), a lodger who already holds another active grant (the stay
// goes on), and a PC (who never takes a turn).
func TestRoomSweep_LodgingEndedNoNotice(t *testing.T) {
	checkout := rebookNow
	cases := map[string]func() (*Actor, time.Time){
		"found late": func() (*Actor, time.Time) {
			l := rebookLodger("ezekiel", 10, 2, checkout)
			l.Kind = KindNPCStateful
			return l, checkout.Add(lodgingEndedNoticeLateness + time.Second)
		},
		"rebooked": func() (*Actor, time.Time) {
			l := rebookLodger("ezekiel", 10, 2, checkout)
			l.Kind = KindNPCStateful
			next := checkout.Add(24 * time.Hour)
			l.RoomAccess[RoomAccessKey{RoomID: 1, Source: AccessSourceLedger}] = &RoomAccess{
				RoomID: 1, Source: AccessSourceLedger, Active: true, ExpiresAt: &next, LedgerID: 2,
			}
			return l, checkout.Add(time.Minute)
		},
		"pc": func() (*Actor, time.Time) {
			return rebookLodger("ezekiel", 10, 2, checkout), checkout.Add(time.Minute)
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			lodger, at := build()
			w := rebookTestWorld(28, 11, lodger, rebookKeeper("hannah"))
			exp, err := ExpireRoomAccess(at).Fn(w)
			if err != nil {
				t.Fatalf("ExpireRoomAccess: %v", err)
			}
			if exp.(ExpireRoomAccessResult).Expired != 1 {
				t.Fatalf("expired = %d, want 1: the grant must still lapse", exp.(ExpireRoomAccessResult).Expired)
			}
			if len(lodger.Notices) != 0 {
				t.Errorf("notices = %+v, want none", lodger.Notices)
			}
		})
	}
}

// TestRoomSweep_LodgingEndedNoticeAtTheLatenessBound: a grant found exactly
// lodgingEndedNoticeLateness after checkout still gets its notice; the notice's
// time is the sweep's (when the lodger is told), not the checkout's.
func TestRoomSweep_LodgingEndedNoticeAtTheLatenessBound(t *testing.T) {
	checkout := rebookNow
	lodger := rebookLodger("ezekiel", 10, 2, checkout)
	lodger.Kind = KindNPCStateful
	w := rebookTestWorld(28, 11, lodger, rebookKeeper("hannah"))
	at := checkout.Add(lodgingEndedNoticeLateness)
	if _, err := ExpireRoomAccess(at).Fn(w); err != nil {
		t.Fatalf("ExpireRoomAccess: %v", err)
	}
	if len(lodger.Notices) != 1 || !lodger.Notices[0].OccurredAt.Equal(at) {
		t.Fatalf("notices = %+v, want one at the sweep time %v", lodger.Notices, at)
	}
	if c := lodger.Notices[0].Data.(LodgingEndedChange); !c.ExpiresAt.Equal(checkout) {
		t.Errorf("notice identifies expiry %v, want the checkout %v", c.ExpiresAt, checkout)
	}
}

// TestRoomSweep_SeveralGrantsLapseOneNotice: when several of a lodger's ledger
// grants lapse in one sweep, all are deactivated but only one notice is
// recorded, for the latest expiry; on a tie the lower room id wins. Room and
// expiry are what perception matches the stay-ended line by, so this must be
// the grant that line names.
func TestRoomSweep_SeveralGrantsLapseOneNotice(t *testing.T) {
	checkout := rebookNow
	cases := []struct {
		name     string
		expiries map[RoomID]time.Time
		wantRoom RoomID
		wantExp  time.Time
	}{
		{"different expiries", map[RoomID]time.Time{2: checkout.Add(-2 * time.Minute), 1: checkout}, 1, checkout},
		{"tied expiries", map[RoomID]time.Time{2: checkout, 1: checkout}, 1, checkout},
		{"latest is the higher room", map[RoomID]time.Time{1: checkout.Add(-2 * time.Minute), 2: checkout}, 2, checkout},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lodger := &Actor{ID: "ezekiel", Kind: KindNPCStateful, RoomAccess: map[RoomAccessKey]*RoomAccess{}}
			for room, exp := range c.expiries {
				e := exp
				lodger.RoomAccess[RoomAccessKey{RoomID: room, Source: AccessSourceLedger}] = &RoomAccess{
					RoomID: room, Source: AccessSourceLedger, Active: true, ExpiresAt: &e, LedgerID: int64(room),
				}
			}
			w := rebookTestWorld(28, 11, lodger, rebookKeeper("hannah"))
			res, err := ExpireRoomAccess(checkout.Add(time.Minute)).Fn(w)
			if err != nil {
				t.Fatalf("ExpireRoomAccess: %v", err)
			}
			if got := res.(ExpireRoomAccessResult).Expired; got != len(c.expiries) {
				t.Errorf("expired = %d, want all %d", got, len(c.expiries))
			}
			if len(lodger.Notices) != 1 {
				t.Fatalf("notices = %d, want exactly 1", len(lodger.Notices))
			}
			got := lodger.Notices[0].Data.(LodgingEndedChange)
			if got.RoomID != c.wantRoom || !got.ExpiresAt.Equal(c.wantExp) {
				t.Errorf("notice names room %d expiring %v, want room %d expiring %v", got.RoomID, got.ExpiresAt, c.wantRoom, c.wantExp)
			}
		})
	}
}
