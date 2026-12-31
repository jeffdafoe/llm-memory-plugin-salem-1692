package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// harness_failed_accept_e2e_test.go — LLM-1045, through the real accept_pay and
// decline_pay handlers on a running world (the guard tests in
// harness_ledger_resolution_dedup_test.go use fake observation tools). The live
// case: Hannah Boggs accepted an offer for goods she did not hold. LLM-302 bounces
// that accept and leaves the offer pending, naming decline_pay and counter_pay as
// the way out; before the fix the same-tick guard had already marked the offer
// answered, so the decline was refused with "you already answered that offer".

// buildFailedAcceptWorld starts a running world with a buyer (Alice) and a seller
// (Bob) together in the inn. Bob holds 2 bread and no stew, and has no recipe or
// restock entry for stew, so an offer for stew is not a commission: his accept
// bounces on the stock gate. Returns the world and its stop func.
func buildFailedAcceptWorld(t *testing.T) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"stew":  {Name: "stew", DisplayLabel: "Stew", DisplayLabelSingular: "bowl of stew", DisplayLabelPlural: "bowls of stew", Category: sim.ItemCategoryFood},
		"bread": {Name: "bread", DisplayLabel: "Bread", DisplayLabelSingular: "loaf of bread", DisplayLabelPlural: "loaves of bread", Category: sim.ItemCategoryFood},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"inn": {ID: "inn", DisplayName: "The Inn"},
	})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"bldg-asset": {ID: "bldg-asset", Category: "structure"}})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"inn": {ID: "inn", AssetID: "bldg-asset", Pos: sim.WorldPos{X: 160, Y: 160}},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"alice": {
			ID: "alice", DisplayName: "Alice", Kind: sim.KindNPCShared,
			State: sim.StateIdle, Coins: 50, InsideStructureID: "inn",
			Acquaintances: map[string]sim.Acquaintance{"Bob": {}},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
		"bob": {
			ID: "bob", DisplayName: "Bob", Kind: sim.KindNPCStateful,
			State: sim.StateIdle, InsideStructureID: "inn", WorkStructureID: "inn",
			Goods:         sim.GoodsOf(map[sim.ItemKind]int{"bread": 2}),
			Acquaintances: map[string]sim.Acquaintance{"Alice": {}},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	return w, cancel
}

// ledgerState reads one pay-offer's state on the world goroutine.
func ledgerState(t *testing.T, w *sim.World, id sim.LedgerID) sim.PayLedgerState {
	t.Helper()
	v, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		e, ok := world.PayLedger[id]
		if !ok {
			return nil, fmt.Errorf("ledger %d not found", id)
		}
		return e.State, nil
	}})
	if err != nil {
		t.Fatalf("read ledger %d: %v", id, err)
	}
	return v.(sim.PayLedgerState)
}

func TestHarness_FailedAcceptThenDecline_RealHandlers(t *testing.T) {
	w, stop := buildFailedAcceptWorld(t)
	defer stop()

	// Alice offers 4 coins for a bowl of stew to keep, and Bob's tick is put in
	// flight. Both run on the world goroutine, so the huddle and offer events are
	// emitted there and the tick's root event below is a real one.
	now := time.Now().UTC()
	v, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		if _, err := sim.EnsureColocatedHuddle("alice", now).Fn(world); err != nil {
			return nil, fmt.Errorf("EnsureColocatedHuddle: %w", err)
		}
		res, err := sim.PayWithItem("alice", "Bob", "stew", 1, 4, false, nil, nil, 0, 0, "", now).Fn(world)
		if err != nil {
			return nil, fmt.Errorf("PayWithItem: %w", err)
		}
		placed, ok := res.(sim.PayWithItemResult)
		if !ok || placed.State != sim.PayLedgerStatePending {
			return nil, fmt.Errorf("offer = %+v, want a pending offer", res)
		}
		bob := world.Actors["bob"]
		bob.TickInFlight = true
		bob.TickAttemptID = "attempt-A"
		return placed.LedgerID, nil
	}})
	if err != nil {
		t.Fatalf("seed offer: %v", err)
	}
	ledgerID := v.(sim.LedgerID)

	r := NewRegistry()
	if err := RegisterAcceptPay(r); err != nil {
		t.Fatalf("RegisterAcceptPay: %v", err)
	}
	if err := RegisterDeclinePay(r); err != nil {
		t.Fatalf("RegisterDeclinePay: %v", err)
	}
	// eat changes Bob's own goods, which forces the mid-tick re-render — the one
	// place the answered-offers set (WithResolvedPayOffers) reaches the prompt.
	eatFn := func(in HandlerInput) (sim.Command, error) {
		return sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors[in.ActorID].Goods.Spend("bread", 1)
			return sim.ConsumeResult{Kind: "bread", Requested: 1, Consumed: 1}, nil
		}}, nil
	}
	if err := r.RegisterCommit("eat", json.RawMessage(`{"type":"object"}`), passthroughDecode, eatFn, false); err != nil {
		t.Fatalf("register eat: %v", err)
	}
	if err := r.RegisterTerminal("done"); err != nil {
		t.Fatalf("register done: %v", err)
	}

	ledgerArg := fmt.Sprintf(`{"ledger_id": %d}`, ledgerID)
	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "accept_pay", ledgerArg)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "eat", `{}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "decline_pay", fmt.Sprintf(`{"ledger_id": %d, "say": "I've no stew to sell you."}`, ledgerID))}}},
	)
	h, err := NewHarness(HarnessConfig{Client: client, Registry: r})
	if err != nil {
		t.Fatalf("NewHarness: %v", err)
	}

	job := tickJob{actorID: "bob", attemptID: "attempt-A", rootEventID: 1}
	result := h.RunTick(context.Background(), w, job)

	reqs := client.Requests()
	if len(reqs) != 3 {
		t.Fatalf("LLM rounds: got %d, want 3 (failed accept, eat, decline); status %v", len(reqs), result.TerminalStatus)
	}
	offerLine := fmt.Sprintf("(offer id %d)", ledgerID)
	if !strings.Contains(reqs[0].EphemeralContext, offerLine) {
		t.Fatalf("round 1 must show the offer, got:\n%s", reqs[0].EphemeralContext)
	}

	// Round 2 carries the accept's result: the LLM-302 shortfall steer, and the
	// offer is still pending.
	accept := toolResultFor(client, "c1")
	if !strings.Contains(accept, "you hold no stew") || !strings.Contains(accept, "decline_pay") {
		t.Errorf("accept_pay result: got %q, want the stock-shortfall steer naming decline_pay", accept)
	}

	// Round 3 is the re-rendered body (Bob ate a loaf). A failed accept did not
	// answer the offer, so the re-render must still show it.
	if !strings.Contains(reqs[2].EphemeralContext, "bread (x1)") {
		t.Fatalf("round 3 must be the refreshed body (bread x1), got:\n%s", reqs[2].EphemeralContext)
	}
	if !strings.Contains(reqs[2].EphemeralContext, offerLine) {
		t.Errorf("round 3 must still show the unanswered offer after a failed accept, got:\n%s", reqs[2].EphemeralContext)
	}

	// The decline the steer advised reaches the command and settles the offer.
	if !contains(result.ToolsSucceeded, "decline_pay") {
		t.Errorf("ToolsSucceeded should include decline_pay, got %v (failed/rejected %v)", result.ToolsSucceeded, result.ToolsFailedRejected)
	}
	if got := ledgerState(t, w, ledgerID); got != sim.PayLedgerStateDeclined {
		t.Errorf("ledger %d state: got %v, want Declined", ledgerID, got)
	}
}
