package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1381: the engine speaks no handover line for a keeper. The seller's own
// model speaks when the goods change hands, and a stock line beside it made the
// seller talk twice ("Your purchase, Elizabeth Ellis." before her real words).
// Runs the REAL businessowner cascade (buildBusinessArrivalWorld registers it)
// so a handover subscriber wired back in would fail here.
func TestOrderDelivered_KeeperSpeaksNoEngineHandover(t *testing.T) {
	w, rec, cancel := buildBusinessArrivalWorld(t, []businessArrivalActor{
		{id: "keeper", inside: "shop", kind: sim.KindNPCShared, huddleID: "h1", keeperOf: "shop", state: sim.StateIdle},
		{id: "buyer", inside: "shop", kind: sim.KindNPCShared, huddleID: "h1", state: sim.StateIdle},
	})
	defer cancel()

	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		sim.EmitForTest(world, &sim.OrderDelivered{
			OrderID: 1, SellerID: "keeper", BuyerID: "buyer",
			Item: "sage", Qty: 2, Amount: 4, ConsumerIDs: []sim.ActorID{"buyer"},
			LedgerID: 1, At: time.Now().UTC(),
		})
		return nil, nil
	}}); err != nil {
		t.Fatalf("emit OrderDelivered: %v", err)
	}

	if got := rec.bySpeaker("keeper"); len(got) != 0 {
		t.Errorf("the keeper got an engine line at the handover: %q", got[0].Text)
	}
}
