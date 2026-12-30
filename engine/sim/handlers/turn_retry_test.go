package handlers

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// turn_retry_test.go — LLM-1369 through the real worker and harness: the first model
// call of a turn fails, once or every time.

func TestFailedFirstCall(t *testing.T) {
	fails := func(class llm.ErrorClass) llm.ScriptedTurn {
		return llm.ScriptedTurn{Err: &llm.Error{Class: class, Message: "down"}}
	}
	works := llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "say", `{}`)}}}
	line := sim.WarrantMeta{TriggerActorID: "bob", Reason: sim.NPCSpeechWarrantReason{SpeechID: 5, Speaker: "bob", Excerpt: "Hast thou seen my goat?"}}
	nudge := sim.WarrantMeta{Force: true, Reason: sim.AdminDirectiveWarrantReason{Message: "go to the Tavern"}}
	need := sim.WarrantMeta{Reason: sim.NeedThresholdWarrantReason{Need: "hunger"}}

	for _, tc := range []struct {
		name    string
		warrant sim.WarrantMeta
		script  []llm.ScriptedTurn
		calls   int
		said    int
		shows   string // in every prompt
		retried string
		lost    string // of the last turn
	}{
		{"transport, then it works: a line", line, []llm.ScriptedTurn{fails(llm.ErrorTransport), works}, 2, 1, "goat", "npc_spoke", ""},
		{"transport, then it works: a nudge", nudge, []llm.ScriptedTurn{fails(llm.ErrorTransport), works}, 2, 1, "Tavern", "impulse", ""},
		{"transport: a need is asked again by its producer", need, []llm.ScriptedTurn{fails(llm.ErrorTransport), works}, 1, 0, "", "", ""},
		{"transport every time: a line", line, []llm.ScriptedTurn{fails(llm.ErrorTransport), fails(llm.ErrorTransport), works}, 2, 0, "goat", "npc_spoke", "npc_spoke"},
		{"transport every time: a nudge", nudge, []llm.ScriptedTurn{fails(llm.ErrorTransport), fails(llm.ErrorTransport), works}, 2, 0, "Tavern", "impulse", "impulse"},
		{"rate limited", line, []llm.ScriptedTurn{fails(llm.ErrorRateLimited), works}, 1, 0, "goat", "", "npc_spoke"},
		{"no budget", line, []llm.ScriptedTurn{fails(llm.ErrorBudgetExceeded), works}, 1, 0, "goat", "", "npc_spoke"},
		{"malformed", line, []llm.ScriptedTurn{fails(llm.ErrorMalformed), works}, 1, 0, "goat", "", "npc_spoke"},
		{"too large", line, []llm.ScriptedTurn{fails(llm.ErrorTooLarge), works}, 1, 0, "goat", "", "npc_spoke"},
		{"refused by the provider", line, []llm.ScriptedTurn{fails(llm.ErrorProviderRefusal), works}, 1, 0, "goat", "", "npc_spoke"},
		{"an error of no known class", line, []llm.ScriptedTurn{{Err: errors.New("odd")}, works}, 1, 0, "goat", "", "npc_spoke"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := llm.NewFakeClient(tc.script...)
			w, tel, _ := newParallelFixture(t, []sim.ActorID{"alice", "bob"}, 1, client, sayRegistry(t))
			send := func(c sim.Command) any {
				t.Helper()
				res, err := w.Send(c)
				if err != nil {
					t.Fatal(err)
				}
				return res
			}
			turns := 0 // started so far; only the world goroutine touches it
			send(sim.Command{Fn: func(world *sim.World) (any, error) {
				// A scan arms the next one on a timer: keep that one out of the test.
				world.Settings.ReactorEvaluatorCadence = time.Hour
				world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
					if _, ok := e.(*sim.ReactorTickDue); ok {
						turns++
					}
				}))
				for _, id := range []sim.ActorID{"alice", "bob"} {
					world.Actors[id].Kind = sim.KindNPCStateful
					world.Actors[id].CurrentHuddleID = "h1"
				}
				world.Huddles["h1"] = &sim.Huddle{ID: "h1", Members: map[sim.ActorID]struct{}{"alice": {}, "bob": {}}}
				return nil, nil
			}})
			ended := func() (recs []sim.TickTelemetryRecord) {
				for _, rec := range tel.snapshot() {
					if rec.Kind == "completed" || rec.Kind == "failed" {
						recs = append(recs, rec)
					}
				}
				return recs
			}
			// A scan emits ReactorTickDue before its Send returns, so started is exact
			// after each scan, also when the scan started no turn. The record of a turn
			// is written last, after the actor is idle again (runJob), so an idle actor
			// does not mean that the record is there (LLM-1652).
			started := func() int {
				return send(sim.Command{Fn: func(*sim.World) (any, error) { return turns, nil }}).(int)
			}
			allEnded := func() bool { return len(ended()) == started() }

			send(sim.StampWarrant("alice", tc.warrant, time.Now()))
			eventually(t, "the first turn to start", func() bool {
				send(sim.EvaluateReactors(time.Now()))
				return started() > 0
			})
			eventually(t, "the first turn to end", allEnded)
			// Three more scans, each past the wait of the one before.
			for i := 1; i <= 3; i++ {
				send(sim.EvaluateReactors(time.Now().Add(time.Duration(i) * time.Minute)))
				eventually(t, "every turn to end", allEnded)
			}

			// One call to the model in each turn.
			if got := started(); got != tc.calls {
				t.Errorf("%d turns, want %d", got, tc.calls)
			}
			if got := client.CallCount(); got != tc.calls {
				t.Errorf("%d model calls, want %d", got, tc.calls)
			}
			for i, req := range client.Requests() {
				if !strings.Contains(requestText(req), tc.shows) {
					t.Errorf("prompt %d does not show %q", i+1, tc.shows)
				}
			}
			said := send(sim.Command{Fn: func(world *sim.World) (any, error) {
				return len(world.Huddles["h1"].RecentUtterances), nil
			}}).(int)
			if said != tc.said {
				t.Errorf("she spoke %d times, want %d", said, tc.said)
			}
			recs := ended()
			if got := recs[0].Detail["retried_kinds"]; got != tc.retried {
				t.Errorf("retried_kinds = %q, want %q", got, tc.retried)
			}
			if got := recs[len(recs)-1].Detail["lost_kinds"]; got != tc.lost {
				t.Errorf("lost_kinds = %q, want %q", got, tc.lost)
			}
		})
	}
}

// She has acted already when a later call fails: nothing comes back.
func TestFailedLaterCallBringsNothingBack(t *testing.T) {
	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{Content: "Let me think."}}, // a reprompt follows
		llm.ScriptedTurn{Err: &llm.Error{Class: llm.ErrorTransport, Message: "down"}},
	)
	f := newIntegrationFixture(t, NewRegistry(), client)
	defer f.stop()
	now := time.Now()
	seedDueWarrant(t, f.world, now)
	if _, err := f.world.Send(sim.EvaluateReactors(now)); err != nil {
		t.Fatal(err)
	}
	rec := f.waitForTerminalTelemetry(t)
	if rec.Detail["iteration_count"] != "2" || rec.Detail["retried_kinds"] != "" || rec.Detail["lost_kinds"] != "" {
		t.Errorf("detail = %v, want two calls and nothing retried or lost", rec.Detail)
	}
	if _, err := f.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		if a := world.Actors["alice"]; a.WarrantedSince != nil {
			t.Error("a warrant came back")
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
}
