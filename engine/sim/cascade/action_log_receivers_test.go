package cascade

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1520: Alice buys Jefferey a bowl of stew. The seller remembers that it was for
// him. The buyer stays the other party of the sale, because she paid.
func TestSellerSettled_BoughtForAnother(t *testing.T) {
	w, rec, stop := buildSellerSaleWorld(t, 5)
	defer stop()
	at := time.Now().UTC()
	seedPendingOffer(t, w, sim.PayLedgerEntry{
		ID: 1, BuyerID: "alice", SellerID: "smith", ItemKind: "stew", Qty: 1, Amount: 3,
		ConsumeNow: true, ConsumerIDs: []sim.ActorID{"jeff"},
		State: sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
		SceneID: "sc1", HuddleID: "h1",
	})
	if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
		t.Fatalf("AcceptPay: %v", err)
	}
	e, r := sellerSettled(t, w, rec, "smith")
	if want := "Alice bought 1 stew from you for 3 coins. It was for Jefferey."; e.Text != want {
		t.Errorf("text = %q, want %q", e.Text, want)
	}
	if e.CounterpartyName != "Alice" || r.Payload["counterparty_actor_id"] != "alice" {
		t.Errorf("other party = %q / %v, want Alice", e.CounterpartyName, r.Payload["counterparty_actor_id"])
	}
	wantReceivedBy(t, r.Payload, "jeff")
}

// A handover of goods bought for another says who was handed them ("You delivered 1
// nail to Jefferey"). The durable row keeps the buyer as recipient: its readers pair
// the row with her payment.
func TestDeliveredActionLog_BoughtForAnother(t *testing.T) {
	w, rec, stop := buildSellerSaleWorld(t, 5)
	defer stop()
	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleOrderDeliveredActionLog(world, &sim.OrderDelivered{
			OrderID: 1, SellerID: "smith", BuyerID: "alice", ConsumerIDs: []sim.ActorID{"jeff"}, Item: "nail", Qty: 1, At: at,
		})
		handleOrderDeliveredActionLog(world, &sim.OrderDelivered{
			OrderID: 2, SellerID: "smith", BuyerID: "alice", ConsumerIDs: []sim.ActorID{"alice"}, Item: "nail", Qty: 1, At: at,
		})
	})
	ring := ringEntriesOfType(readActionLog(t, w), sim.ActionTypeDelivered)
	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeDelivered)
	if len(ring) != 2 || len(rows) != 2 {
		t.Fatalf("delivered ring = %+v, rows = %+v; want two of each", ring, rows)
	}
	if ring[0].CounterpartyName != "Jefferey" || ring[1].CounterpartyName != "Alice" {
		t.Errorf("handed to %q and %q, want Jefferey and Alice", ring[0].CounterpartyName, ring[1].CounterpartyName)
	}
	if rows[0].Payload["recipient_actor_id"] != "alice" {
		t.Errorf("recipient_actor_id = %v, want alice, who paid", rows[0].Payload["recipient_actor_id"])
	}
	wantReceivedBy(t, rows[0].Payload, "jeff")
	if _, ok := rows[1].Payload["received_by"]; ok {
		t.Errorf("her own order has received_by: %+v", rows[1].Payload)
	}
}

func wantReceivedBy(t *testing.T, payload map[string]any, id string) {
	t.Helper()
	got, _ := payload["received_by"].([]map[string]any)
	if len(got) != 1 || got[0]["id"] != id || got[0]["name"] != "Jefferey" {
		t.Errorf("received_by = %+v, want %s", payload["received_by"], id)
	}
}
