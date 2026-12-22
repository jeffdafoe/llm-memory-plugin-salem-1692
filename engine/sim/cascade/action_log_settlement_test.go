package cascade

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log_settlement_test.go — LLM-105: the `paid` durable mirror now records the
// FULL settlement terms (pay_items, ledger_id, consume_now) so the audit trail can
// tell a paid sale from a barter from a zero-value give-away. This marshals the
// emitted payload and re-parses it with the same json contract the pg settlements
// read (fillSettlementPayload) relies on, so a key-name drift between writer and
// reader is caught here.
func TestHandlePayResolvedActionLog_DurablePayloadRecordsSettlementTerms(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		// barter eat-here: 0 coins, 1 skillet for stew, consume-now.
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{
			LedgerID: 332, BuyerID: "hannah", SellerID: "bob", ItemKind: "stew", QtyPerConsumer: 1,
			ConsumeNow: true, Amount: 0, PayItems: []sim.ItemKindQty{{Kind: "skillet", Qty: 1}},
			TerminalState: sim.PayTerminalStateAccepted, At: at,
		})
		// free give-away: 0 coins, no goods — the free-food signal.
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{
			LedgerID: 331, BuyerID: "hannah", SellerID: "bob", ItemKind: "stew", QtyPerConsumer: 1,
			ConsumeNow: true, Amount: 0, TerminalState: sim.PayTerminalStateAccepted, At: at,
		})
	})

	rows := durableRowsExceptType(rec.snapshot(), sim.ActionTypeSettled) // LLM-1019: the seller's settled rows are pinned in action_log_settled_test.go
	if len(rows) != 2 {
		t.Fatalf("recorded %d durable rows, want 2", len(rows))
	}

	type payItem struct {
		Item string `json:"item"`
		Qty  int    `json:"qty"`
	}
	type parsed struct {
		Recipient  string    `json:"recipient"`
		Amount     int       `json:"amount"`
		For        string    `json:"for"`
		ConsumeNow bool      `json:"consume_now"`
		LedgerID   uint64    `json:"ledger_id"`
		PayItems   []payItem `json:"pay_items"`
	}
	decode := func(p map[string]any) parsed {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		var out parsed
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("unmarshal payload: %v", err)
		}
		return out
	}

	// barter — goods recorded, amount 0, ledger + consume_now present, narration
	// keys (recipient/for) preserved.
	b := decode(rows[0].Payload)
	if b.Amount != 0 || b.LedgerID != 332 || !b.ConsumeNow {
		t.Errorf("barter coins/ledger/consume_now = %d/%d/%v, want 0/332/true", b.Amount, b.LedgerID, b.ConsumeNow)
	}
	if len(b.PayItems) != 1 || b.PayItems[0].Item != "skillet" || b.PayItems[0].Qty != 1 {
		t.Errorf("barter pay_items = %+v, want [{skillet 1}]", b.PayItems)
	}
	if b.Recipient != "Bob" || b.For != "stew" {
		t.Errorf("barter recipient/for = %q/%q, want Bob/stew", b.Recipient, b.For)
	}

	// give-away — no goods leg → empty pay_items + amount 0 (the unambiguous
	// free-food signal: amount 0 AND no pay_items).
	g := decode(rows[1].Payload)
	if g.Amount != 0 || g.LedgerID != 331 || len(g.PayItems) != 0 {
		t.Errorf("give-away coins/ledger/pay_items = %d/%d/%v, want 0/331/none", g.Amount, g.LedgerID, g.PayItems)
	}
}

// TestHandleLaborResolvedActionLog_DurablePayloadRecordsTerms — LLM-162: the
// completed-labor durable mirror records employer + amount + duration_min +
// labor_id so the dream distiller has the full economic fact a bare coin delta
// lacks. Marshals + re-parses the payload to catch writer/reader key drift.
func TestHandleLaborResolvedActionLog_DurablePayloadRecordsTerms(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleLaborResolvedActionLog(world, &sim.LaborResolved{
			LaborID: 42, WorkerID: "hannah", EmployerID: "bob", Reward: 7, DurationMin: 45,
			TerminalState: sim.LaborTerminalStateCompleted, HuddleID: "h1", At: at,
		})
	})

	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeLabored)
	if len(rows) != 1 {
		t.Fatalf("recorded %d durable labored rows, want 1", len(rows))
	}
	row := rows[0]
	if row.ActorID != "hannah" || row.ActionType != sim.ActionTypeLabored ||
		row.SpeakerName != "Hannah" || row.Source != "agent" || row.HuddleID != "h1" {
		t.Errorf("durable header = %+v", row)
	}

	type parsed struct {
		Employer    string `json:"employer"`
		Amount      int    `json:"amount"`
		DurationMin int    `json:"duration_min"`
		LaborID     uint64 `json:"labor_id"`
	}
	raw, err := json.Marshal(row.Payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	var p parsed
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if p.Employer != "Bob" || p.Amount != 7 || p.DurationMin != 45 || p.LaborID != 42 {
		t.Errorf("payload = %+v, want {Bob 7 45 42}", p)
	}
}

// An accepted gift is a paid row with no text, by design: nothing was bought. The
// ring entry says that it is a gift, so its readers can say "gave" (LLM-1412). A
// barter for goods alone is not one.
func TestPayResolvedActionLog_MarksGift(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	goods := []sim.ItemKindQty{{Kind: "milk", Qty: 1}}
	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 1, BuyerID: "hannah", SellerID: "bob", IsGift: true,
			PayItems: goods, TerminalState: sim.PayTerminalStateAccepted, At: at})
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 2, BuyerID: "hannah", SellerID: "bob", ItemKind: "stew", QtyPerConsumer: 1,
			PayItems: goods, TerminalState: sim.PayTerminalStateAccepted, At: at})
	})
	got := ringEntriesOfType(readActionLog(t, w), sim.ActionTypePaid)
	if len(got) != 2 {
		t.Fatalf("paid entries = %d, want 2", len(got))
	}
	if gift := got[0]; !gift.IsGift || gift.Text != "" || len(gift.PayItems) != 1 {
		t.Errorf("gift entry = %+v", gift)
	}
	if barter := got[1]; barter.IsGift || barter.Text != "stew" {
		t.Errorf("barter entry = %+v", barter)
	}
}
