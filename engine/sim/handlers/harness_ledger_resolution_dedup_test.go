package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// harness_ledger_resolution_dedup_test.go — LLM-104: the same-tick pay-offer
// resolution guard (resolvedLedgerThisTick). The four resolution tools (accept_pay
// / decline_pay / counter_pay / withdraw_pay) each answer one pending pay-offer by
// id; the first answer this tick moves the ledger out of `pending`, so any second
// answer against that id — same tool or a different one — is a guaranteed no-op
// that only reaches the command's "no longer pending (currently …)" error. The
// guard keys on the LEDGER ID alone (shared across the family), strictly broader
// than the ZBBS-HOME-414 genericCallKey guard these tools used to ride: that one
// keys on name + full decoded args, so a counter re-fired with a `message` added
// (different args) and a counter then an accept of the same ledger (different tool
// name) both slipped through. These tests pin both gaps + the per-ledger scope.
//
// LLM-1045: only a SUCCESSFUL answer records the ledger. A failed one (LLM-302's
// accept stock shortfall leaves the offer pending and advises decline_pay or
// counter_pay) records failedResolutionKey instead, which blocks only the identical
// retry; the advised different answer goes through.

// TestLedgerResolutionID covers the predicate: each resolution-family (name, arg
// shape) pair yields its ledger id + true; everything else yields (0, false). The
// match binds the tool NAME and the arg shape and fails closed on a mismatch.
func TestLedgerResolutionID(t *testing.T) {
	cases := []struct {
		name string
		args any
		want LenientID
	}{
		{"accept_pay", AcceptPayArgs{LedgerID: 7}, 7},
		{"decline_pay", DeclinePayArgs{LedgerID: 8}, 8},
		{"counter_pay", CounterPayArgs{LedgerID: 9}, 9},
		{"withdraw_pay", WithdrawPayArgs{LedgerID: 10}, 10},
	}
	for _, tc := range cases {
		id, ok := ledgerResolutionID(&ValidatedCall{Name: tc.name, DecodedArgs: tc.args})
		if !ok || id != tc.want {
			t.Errorf("%s: got (%d, %v), want (%d, true)", tc.name, id, ok, tc.want)
		}
	}
	// speak is not a resolution call (its own guard owns it).
	if _, ok := ledgerResolutionID(&ValidatedCall{Name: "speak", DecodedArgs: SpeakArgs{Text: "hi"}}); ok {
		t.Error("speak must not be a ledger-resolution call")
	}
	// The OFFER family (pay_with_item) stakes a NEW offer, it does not answer one —
	// payOfferKey owns it, not this guard.
	if _, ok := ledgerResolutionID(&ValidatedCall{Name: "pay_with_item", DecodedArgs: PayWithItemArgs{Seller: "Moses", Item: "carrots", Qty: 1, Amount: 5}}); ok {
		t.Error("pay_with_item must not be a ledger-resolution call")
	}
	// Name binding: a non-resolution tool name carrying a resolution arg struct must
	// NOT be treated as a resolution (over-blocking a dispatch guard is worse than
	// under-blocking).
	if _, ok := ledgerResolutionID(&ValidatedCall{Name: "not_counter_pay", DecodedArgs: CounterPayArgs{LedgerID: 9}}); ok {
		t.Error("a non-resolution tool name must not be treated as ledger resolution")
	}
	// Shape binding: a resolution name with a mismatched arg shape fails closed.
	if _, ok := ledgerResolutionID(&ValidatedCall{Name: "counter_pay", DecodedArgs: SpeakArgs{Text: "hi"}}); ok {
		t.Error("counter_pay with a non-CounterPayArgs shape must fail closed")
	}
	// Nil safety.
	if _, ok := ledgerResolutionID(nil); ok {
		t.Error("nil call: want ok=false")
	}
}

// newLedgerResolutionHarness registers the resolution-family tools under test with
// their REAL decoders (so DecodedArgs lands as the typed arg struct the guard type-
// switches on) but no-op command fns. The guard fires before dispatch, so a CommitFn
// runs only for a call actually let through; each dispatch is logged.
func newLedgerResolutionHarness(t *testing.T, client llm.Client) (*Harness, *[]string) {
	t.Helper()
	return newLedgerResolutionHarnessFailing(t, client, nil)
}

// newLedgerResolutionHarnessFailing is newLedgerResolutionHarness where the first
// failFirst[name] dispatched calls of a tool fail with a model-facing error — the
// shape LLM-302's accept stock shortfall reaches the model in, with the offer left
// pending. Later calls of that tool succeed.
//
// The tools are registered as OBSERVATIONS, like newPayOfferDedupHarness does for
// pay_with_item: an observation runs without a world command, so a test can make it
// succeed or fail at will (a commit needs a valid root event, which this bare test
// world does not have). The guard keys on the tool name and arg shape, never on the
// registration class, so it applies the same way.
func newLedgerResolutionHarnessFailing(t *testing.T, client llm.Client, failFirst map[string]int) (*Harness, *[]string) {
	t.Helper()
	r := NewRegistry()
	var log []string
	calls := map[string]int{}
	mk := func(name string) func(context.Context, HandlerInput) (string, error) {
		return func(_ context.Context, _ HandlerInput) (string, error) {
			log = append(log, name)
			calls[name]++
			if calls[name] <= failFirst[name] {
				return "", modelSafeError{msg: "you hold no room — you can't accept this trade; decline_pay it, or counter_pay with what you can actually give."}
			}
			return "[ok]", nil
		}
	}
	reg := func(name string, decode func(json.RawMessage) (any, error)) {
		if err := r.RegisterObservation(name, json.RawMessage(`{"type":"object"}`), decode, mk(name)); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	reg("counter_pay", DecodeCounterPayArgs)
	reg("accept_pay", DecodeAcceptPayArgs)
	reg("decline_pay", DecodeDeclinePayArgs)
	reg("withdraw_pay", DecodeWithdrawPayArgs)
	if err := r.RegisterTerminal("done"); err != nil {
		t.Fatalf("register done: %v", err)
	}
	h, err := NewHarness(HarnessConfig{Client: client, Registry: r})
	if err != nil {
		t.Fatalf("NewHarness: %v", err)
	}
	return h, &log
}

// A counter on ledger N followed by an accept of that SAME ledger this tick: the
// accept is rejected before dispatch. The live John×Ezekiel case — John countered
// offer 332, then tried to accept his own just-countered ledger, which the engine
// could only answer with "no longer pending (currently countered)".
func TestHarness_LedgerResolution_RejectsAcceptOfJustCounteredLedger(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "counter_pay", `{"ledger_id":332,"amount":2}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "accept_pay", `{"ledger_id":332}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarness(t, client)

	result := h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if result.TerminalStatus != sim.TickStatusDone {
		t.Errorf("status: got %v, want Done", result.TerminalStatus)
	}
	if got := *log; len(got) != 1 || got[0] != "counter_pay" {
		t.Errorf("dispatched: got %v, want [counter_pay] (accept of the just-countered ledger blocked before dispatch)", got)
	}
	if !contains(result.ToolsFailedRejected, "accept_pay") {
		t.Errorf("ToolsFailedRejected should include the blocked accept_pay, got %v", result.ToolsFailedRejected)
	}
}

// A counter on ledger N re-fired with a `message` added — byte-DIFFERENT args, so
// the old genericCallKey guard would have let it through. The ledger-id guard
// rejects it: one answer per offer per tick. This is the exact slip-through that
// drove the live double-counter (the perception's "say a brief word with the
// counter" cue, satisfied by stuffing the word into a second counter_pay).
func TestHarness_LedgerResolution_RejectsMessageDecoratedRecounter(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "counter_pay", `{"ledger_id":332,"amount":2}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "counter_pay", `{"ledger_id":332,"amount":2,"message":"how about this"}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarness(t, client)

	result := h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if got := *log; len(got) != 1 || got[0] != "counter_pay" {
		t.Errorf("dispatched: got %v, want [counter_pay] (message-decorated re-counter blocked before dispatch)", got)
	}
	if !contains(result.ToolsFailedRejected, "counter_pay") {
		t.Errorf("ToolsFailedRejected should include the blocked re-counter, got %v", result.ToolsFailedRejected)
	}
}

// withdraw_pay is part of the guarded family and left genericCallKey too: a withdraw
// of a ledger already answered this tick (here, just countered) is blocked before
// dispatch — the cross-family shared-ledger key in action.
func TestHarness_LedgerResolution_RejectsWithdrawOfAlreadyAnsweredLedger(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "counter_pay", `{"ledger_id":332,"amount":2}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "withdraw_pay", `{"ledger_id":332}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarness(t, client)

	result := h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if got := *log; len(got) != 1 || got[0] != "counter_pay" {
		t.Errorf("dispatched: got %v, want [counter_pay] (withdraw of the already-answered ledger blocked before dispatch)", got)
	}
	if !contains(result.ToolsFailedRejected, "withdraw_pay") {
		t.Errorf("ToolsFailedRejected should include the blocked withdraw_pay, got %v", result.ToolsFailedRejected)
	}
}

// Per-ledger scope: answering a DIFFERENT offer is always allowed — the guard only
// ever blocks a second answer to the SAME ledger.
func TestHarness_LedgerResolution_DifferentLedgerAllowed(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "counter_pay", `{"ledger_id":332,"amount":2}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "decline_pay", `{"ledger_id":331}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarness(t, client)

	result := h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if result.TerminalStatus != sim.TickStatusDone {
		t.Errorf("status: got %v, want Done", result.TerminalStatus)
	}
	if got := *log; len(got) != 2 {
		t.Errorf("dispatched: got %v, want both counter_pay + decline_pay (distinct ledgers each allowed)", got)
	}
}

// TestFailedResolutionKey covers the LLM-1045 key: name + ledger, plus the terms for
// counter_pay; the spoken line never takes part.
func TestFailedResolutionKey(t *testing.T) {
	key := func(name string, args any) string {
		k, ok := failedResolutionKey(&ValidatedCall{Name: name, DecodedArgs: args})
		if !ok {
			t.Fatalf("%s: want a key, got ok=false", name)
		}
		return k
	}
	if key("accept_pay", AcceptPayArgs{LedgerID: 7, Say: "Four coins it is."}) != key("accept_pay", AcceptPayArgs{LedgerID: 7, Say: "Aye, four."}) {
		t.Error("accept_pay: a reworded say must give the same key")
	}
	if key("accept_pay", AcceptPayArgs{LedgerID: 7}) == key("accept_pay", AcceptPayArgs{LedgerID: 8}) {
		t.Error("accept_pay: different ledgers must give different keys")
	}
	if key("accept_pay", AcceptPayArgs{LedgerID: 7}) == key("decline_pay", DeclinePayArgs{LedgerID: 7}) {
		t.Error("accept_pay and decline_pay on one ledger must give different keys")
	}
	if key("withdraw_pay", WithdrawPayArgs{LedgerID: 7, Message: "never mind"}) != key("withdraw_pay", WithdrawPayArgs{LedgerID: 7}) {
		t.Error("withdraw_pay: the message must not take part in the key")
	}
	if key("counter_pay", CounterPayArgs{LedgerID: 7, Amount: 5, Say: "Five."}) != key("counter_pay", CounterPayArgs{LedgerID: 7, Amount: 5, Say: "Five, no less."}) {
		t.Error("counter_pay: same terms with a reworded say must give the same key")
	}
	if key("counter_pay", CounterPayArgs{LedgerID: 7, Amount: 5}) == key("counter_pay", CounterPayArgs{LedgerID: 7, Amount: 6}) {
		t.Error("counter_pay: different amounts must give different keys")
	}
	salt := payItemList{{Item: "salt", Qty: 1}}
	if key("counter_pay", CounterPayArgs{LedgerID: 7, Amount: 5}) == key("counter_pay", CounterPayArgs{LedgerID: 7, Amount: 5, PayItems: salt}) {
		t.Error("counter_pay: different pay_items must give different keys")
	}
	if key("counter_pay", CounterPayArgs{LedgerID: 7, Amount: 5}) != key("counter_pay", CounterPayArgs{LedgerID: 7, Amount: 5, PayItems: payItemList{}}) {
		t.Error("counter_pay: omitted and empty pay_items both mean no goods and must give the same key")
	}
	if _, ok := failedResolutionKey(&ValidatedCall{Name: "speak", DecodedArgs: SpeakArgs{Text: "hi"}}); ok {
		t.Error("speak must not get a failed-resolution key")
	}
	if _, ok := failedResolutionKey(nil); ok {
		t.Error("nil call: want ok=false")
	}
}

// toolResultFor returns the content of the tool message answering callID in the
// last request the fake client saw, or "" when there is none.
func toolResultFor(client *llm.FakeClient, callID string) string {
	reqs := client.Requests()
	if len(reqs) == 0 {
		return ""
	}
	for _, m := range reqs[len(reqs)-1].Messages {
		if m.Role == llm.RoleTool && m.ToolCallID == callID {
			return m.Content
		}
	}
	return ""
}

// The live Hannah case (LLM-1045): an accept fails with a stock shortfall, which
// leaves the offer pending and advises decline_pay. The decline must reach the
// command — before the fix the guard had already recorded the ledger and answered
// "you already answered that offer".
func TestHarness_LedgerResolution_FailedAcceptThenDeclineAllowed(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "accept_pay", `{"ledger_id":16895}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "decline_pay", `{"ledger_id":16895,"say":"I've no room for that."}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarnessFailing(t, client, map[string]int{"accept_pay": 1})

	result := h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if got := *log; len(got) != 2 || got[0] != "accept_pay" || got[1] != "decline_pay" {
		t.Errorf("dispatched: got %v, want [accept_pay decline_pay] (the advised decline must reach the command)", got)
	}
	if !contains(result.ToolsSucceeded, "decline_pay") {
		t.Errorf("ToolsSucceeded should include decline_pay, got %v", result.ToolsSucceeded)
	}
	if got := toolResultFor(client, "c2"); strings.Contains(got, "already_did_that") {
		t.Errorf("decline_pay result: got %q, must not be the already-answered reject", got)
	}
}

// A failed accept followed by a counter on the same ledger: the counter goes
// through (the other answer LLM-302's error advises).
func TestHarness_LedgerResolution_FailedAcceptThenCounterAllowed(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "accept_pay", `{"ledger_id":16895}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "counter_pay", `{"ledger_id":16895,"amount":4}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarnessFailing(t, client, map[string]int{"accept_pay": 1})

	h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if got := *log; len(got) != 2 || got[1] != "counter_pay" {
		t.Errorf("dispatched: got %v, want [accept_pay counter_pay]", got)
	}
}

// A failed accept retried with only the spoken line reworded: blocked before
// dispatch with the honest already_failed steer, not the false already_did_that.
// After that, the decline still goes through.
func TestHarness_LedgerResolution_IdenticalRetryOfFailedAcceptBlocked(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "accept_pay", `{"ledger_id":16895,"say":"Four coins it is."}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "accept_pay", `{"ledger_id":16895,"say":"Four it is, Master Crane."}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "decline_pay", `{"ledger_id":16895}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c4", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarnessFailing(t, client, map[string]int{"accept_pay": 1})

	result := h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if got := *log; len(got) != 2 || got[0] != "accept_pay" || got[1] != "decline_pay" {
		t.Errorf("dispatched: got %v, want [accept_pay decline_pay] (the reworded accept retry blocked before dispatch)", got)
	}
	got := toolResultFor(client, "c2")
	if !strings.Contains(got, "already_failed") || strings.Contains(got, "already answered") {
		t.Errorf("blocked retry result: got %q, want the already_failed steer", got)
	}
	if !contains(result.ToolsSucceeded, "decline_pay") {
		t.Errorf("ToolsSucceeded should include decline_pay, got %v", result.ToolsSucceeded)
	}
}

// A counter that fails, then a counter with DIFFERENT terms on the same ledger:
// the second is a new answer and goes through; once it succeeds the ledger is
// answered and a further accept is the usual already_did_that.
func TestHarness_LedgerResolution_FailedCounterThenNewTermsAllowed(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "counter_pay", `{"ledger_id":332,"amount":9}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "counter_pay", `{"ledger_id":332,"amount":6}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "accept_pay", `{"ledger_id":332}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c4", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarnessFailing(t, client, map[string]int{"counter_pay": 1})

	result := h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if got := *log; len(got) != 2 || got[0] != "counter_pay" || got[1] != "counter_pay" {
		t.Errorf("dispatched: got %v, want [counter_pay counter_pay] (new terms allowed, then the accept blocked)", got)
	}
	if !contains(result.ToolsFailedRejected, "accept_pay") {
		t.Errorf("ToolsFailedRejected should include the accept after the successful counter, got %v", result.ToolsFailedRejected)
	}
	if got := toolResultFor(client, "c3"); !strings.Contains(got, "already_did_that") {
		t.Errorf("accept after a successful counter: got %q, want already_did_that", got)
	}
}

// A failed counter, then a counter with the SAME amount but different goods: the
// goods are part of the terms, so the second counter is a new answer and reaches
// dispatch. A third counter that repeats the failed terms with the goods sent as
// an explicit empty list is the same call as the first and is blocked.
func TestHarness_LedgerResolution_FailedCounterThenNewGoodsAllowed(t *testing.T) {
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()

	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "counter_pay", `{"ledger_id":332,"amount":4}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "counter_pay", `{"ledger_id":332,"amount":4,"pay_items":[]}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "counter_pay", `{"ledger_id":332,"amount":4,"pay_items":[{"item":"salt","qty":1}]}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c4", 0, "done", `{}`)}}},
	)
	h, log := newLedgerResolutionHarnessFailing(t, client, map[string]int{"counter_pay": 1})

	h.RunTick(context.Background(), w, newTestJob("attempt-A", nil))

	if got := *log; len(got) != 2 {
		t.Errorf("dispatched: got %v, want 2 counter_pay (the failed one, then the one with goods)", got)
	}
	if got := toolResultFor(client, "c2"); !strings.Contains(got, "already_failed") {
		t.Errorf("same terms with an empty pay_items: got %q, want the already_failed reject", got)
	}
	if got := toolResultFor(client, "c3"); strings.Contains(got, "already_") {
		t.Errorf("counter with new goods: got %q, want it dispatched", got)
	}
}

// TestResolvedPayOfferIDs covers the LLM-173 projection from the resolvedLedgerThisTick
// guard set (keyed by the lenient wire id) onto the sim.LedgerID set the within-tick
// re-render feeds perception.WithResolvedPayOffers. An empty set returns nil so the
// option is a no-op on a refresh that follows a non-resolution commit.
func TestResolvedPayOfferIDs(t *testing.T) {
	if got := resolvedPayOfferIDs(nil); got != nil {
		t.Errorf("nil set: got %v, want nil", got)
	}
	if got := resolvedPayOfferIDs(map[LenientID]struct{}{}); got != nil {
		t.Errorf("empty set: got %v, want nil", got)
	}
	got := resolvedPayOfferIDs(map[LenientID]struct{}{377: {}, 5: {}})
	if len(got) != 2 {
		t.Fatalf("converted set size = %d, want 2", len(got))
	}
	for _, id := range []sim.LedgerID{377, 5} {
		if _, ok := got[id]; !ok {
			t.Errorf("converted set missing ledger %d", id)
		}
	}
}
