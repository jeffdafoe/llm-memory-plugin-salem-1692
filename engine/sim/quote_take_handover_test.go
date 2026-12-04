package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
)

// quote_take_handover_test.go — LLM-1183. The seller's handover cue after a quote
// take, through the real sale, for the services: a wright's work and a room booked
// ahead leave an open order, a room for tonight does not. The made-to-order good is
// in handlers/commission_accept_result_test.go.

// takeQuoteHandover posts seller's quote for one item, has buyer take it, and
// returns the seller's handover cue and the state of the order the take left.
func takeQuoteHandover(t *testing.T, w *sim.World, seller, buyer sim.ActorID, sellerName string, item sim.ItemKind, amount int, opts sim.PayWithItemOpts) (sim.ServeHandoverWarrantReason, sim.OrderState) {
	t.Helper()
	at := time.Now().UTC()
	mustSend(t, w, handlers.RegisterPayWithItemHandlers)
	if _, err := w.Send(sim.SceneQuoteCreate(seller, []sim.QuoteLineInput{{ItemName: string(item), Qty: 1}}, amount, false, "", nil, at)); err != nil {
		t.Fatalf("SceneQuoteCreate %s: %v", item, err)
	}
	var quoteID sim.QuoteID
	mustSend(t, w, func(world *sim.World) {
		for id := range world.Quotes {
			quoteID = id
		}
	})
	res, err := w.Send(sim.PayWithItem(buyer, sellerName, string(item), 1, amount, false, nil, nil, quoteID, 0, "", at, opts))
	if err != nil {
		t.Fatalf("PayWithItem %s: %v", item, err)
	}
	ledgerID := res.(sim.PayWithItemResult).LedgerID

	var cue sim.ServeHandoverWarrantReason
	var state sim.OrderState
	mustSend(t, w, func(world *sim.World) {
		for _, meta := range world.Actors[seller].Warrants {
			if r, ok := meta.Reason.(sim.ServeHandoverWarrantReason); ok {
				cue = r
			}
		}
		if o := world.Orders[sim.OrderID(ledgerID)]; o != nil {
			state = o.State
		}
	})
	if cue.LedgerID != ledgerID {
		t.Fatalf("no handover cue for ledger %d on %s", ledgerID, seller)
	}
	return cue, state
}

func TestQuoteTakeHandover_WrightServicePaidAhead(t *testing.T) {
	for _, item := range []sim.ItemKind{sim.BusinessRepairKind, "equipment_service"} {
		t.Run(string(item), func(t *testing.T) {
			w, done := buildWrightWorld(t)
			defer done()
			cue, state := takeQuoteHandover(t, w, "lewis", "ezekiel", "Lewis Walker", item, 16, sim.PayWithItemOpts{})
			if state != sim.OrderStateReady || !cue.PaidAhead {
				t.Errorf("order %q, PaidAhead %v; want ready and true", state, cue.PaidAhead)
			}
		})
	}
}

func TestQuoteTakeHandover_Lodging(t *testing.T) {
	for _, tc := range []struct {
		name      string
		inDays    int
		wantState sim.OrderState
		wantAhead bool
	}{
		{"booked ahead", 3, sim.OrderStateReady, true},
		{"tonight", 0, sim.OrderStateDelivered, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
				{id: "alice", displayName: "Alice", kind: sim.KindNPCStateful, huddleID: "h1", coins: 100},
				{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1"},
			})
			defer stop()
			seedLodgingFixture(t, w, "bob", []*sim.Room{
				{ID: 1, StructureID: "inn", Kind: sim.RoomKindCommon, Name: "common"},
				{ID: 2, StructureID: "inn", Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
			})
			cue, state := takeQuoteHandover(t, w, "bob", "alice", "Bob", "nights_stay", 4, sim.PayWithItemOpts{ReadyInDays: tc.inDays})
			if state != tc.wantState || cue.PaidAhead != tc.wantAhead {
				t.Errorf("order %q, PaidAhead %v; want %q and %v", state, cue.PaidAhead, tc.wantState, tc.wantAhead)
			}
		})
	}
}
