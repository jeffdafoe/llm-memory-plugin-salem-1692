package handlers

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// Every call of a turn names the people nearby, the calls that only carry tool
// results too: memory-api keeps nothing from one call to the next, so a call
// without the names has no Impressions. LLM-1324.
func TestHarness_NearbyPeopleOnEveryRound(t *testing.T) {
	r := NewRegistry()
	touchFn := func(_ HandlerInput) (sim.Command, error) {
		return sim.Command{Fn: func(*sim.World) (any, error) { return nil, nil }}, nil
	}
	if err := r.RegisterCommit("touch", json.RawMessage(`{"type":"object"}`), passthroughDecode, touchFn, false); err != nil {
		t.Fatalf("register touch: %v", err)
	}
	if err := r.RegisterTerminal("done"); err != nil {
		t.Fatalf("register done: %v", err)
	}
	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "touch", `{}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "done", `{}`)}}},
	)
	f := newIntegrationFixture(t, r, client)
	defer f.stop()

	now := time.Now()
	if _, err := f.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["bob"] = &sim.Actor{ID: "bob", DisplayName: "Bob Hale", CurrentHuddleID: "h1"}
		alice := world.Actors["alice"]
		alice.Kind = sim.KindNPCStateful
		alice.CurrentHuddleID = "h1"
		alice.Acquaintances = map[string]sim.Acquaintance{"Bob Hale": {}}
		world.Huddles["h1"] = &sim.Huddle{ID: "h1", Members: map[sim.ActorID]struct{}{"alice": {}, "bob": {}}, StartedAt: now}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed the conversation: %v", err)
	}
	seedDueWarrant(t, f.world, now)
	if _, err := f.world.Send(sim.EvaluateReactors(now)); err != nil {
		t.Fatalf("EvaluateReactors: %v", err)
	}
	if rec := f.waitForTerminalTelemetry(t); rec.Kind == "failed" || rec.Kind == "stale" {
		t.Fatalf("tick did not complete cleanly: kind=%q", rec.Kind)
	}

	reqs := client.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests: got %d, want 2 (touch round, done round)", len(reqs))
	}
	for i, req := range reqs {
		if got := strings.Join(req.NearbyPeople, "|"); got != "Bob Hale" {
			t.Errorf("round %d NearbyPeople = %q, want Bob Hale", i+1, got)
		}
	}
}
