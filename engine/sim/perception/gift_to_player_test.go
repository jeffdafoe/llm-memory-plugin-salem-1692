package perception

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// "## How your gift offers ended" leaves out a gift to a player: the giver read of it in
// the result of the give call (LLM-1418).
func TestSettledGifts_LeaveOutTheOneGivenAtOnce(t *testing.T) {
	now := time.Now().UTC()
	entry := func(id sim.LedgerID, to sim.ActorID, atOnce bool) *sim.PayLedgerEntry {
		return &sim.PayLedgerEntry{ID: id, BuyerID: "alice", SellerID: to, IsGift: true, GivenAtOnce: atOnce,
			State: sim.PayLedgerStateAccepted, ResolvedAt: now, PayItems: []sim.ItemKindQty{{Kind: "bread", Qty: 1}}}
	}
	alice := &sim.ActorSnapshot{DisplayName: "Alice"}
	snap := &sim.Snapshot{
		PublishedAt: now,
		Actors:      map[sim.ActorID]*sim.ActorSnapshot{"alice": alice, "bob": {DisplayName: "Bob"}, "jeff": {DisplayName: "Jefferey"}},
		PayLedger:   map[sim.LedgerID]*sim.PayLedgerEntry{1: entry(1, "jeff", true), 2: entry(2, "bob", false)},
	}
	got := buildSettledGiftsFromMe(snap, "alice", alice)
	if len(got) != 1 || got[0].LedgerID != 2 {
		t.Errorf("settled gifts = %+v, want the one to Bob alone", got)
	}
}
