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
