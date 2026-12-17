package handlers

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// LLM-1354, through the real worker and harness: a nudge to a sleeper reaches the
// model, with the bedtime sweep running all the time until it does.
func TestNudgedSleeperReachesTheModel(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reason sim.WarrantReason
	}{
		{"no message", sim.BasicWarrantReason{K: sim.WarrantKindAdmin}},
		{"a message", sim.AdminDirectiveWarrantReason{Message: "go to the Tavern"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := llm.NewFakeClient(llm.ScriptedTurn{Response: llm.Response{
				ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "done", `{}`)},
			}})
			w, _, _ := newParallelFixture(t, []sim.ActorID{"lewis"}, 1, client, NewRegistry())
			send := func(c sim.Command) any {
				t.Helper()
				res, err := w.Send(c)
				if err != nil {
					t.Fatal(err)
				}
				return res
			}
			send(sim.Command{Fn: func(world *sim.World) (any, error) {
				a := world.Actors["lewis"]
				a.Kind, a.HomeStructureID, a.InsideStructureID = sim.KindNPCStateful, "home", "home"
				return nil, nil
			}})
			if n := send(sim.AutoBedAtHomeNPCs(time.Now())); n != 1 {
				t.Fatalf("the sweep bedded %v, want 1", n)
			}

			if res := send(sim.NudgeActor("lewis", tc.reason, time.Now())).(sim.NudgeResult); !res.Woken {
				t.Fatalf("result = %+v, want woken", res)
			}
			send(sim.AutoBedAtHomeNPCs(time.Now()))
			eventually(t, "the nudge at the model", func() bool {
				if len(client.Requests()) > 0 {
					return true
				}
				send(sim.EvaluateReactors(time.Now()))
				send(sim.AutoBedAtHomeNPCs(time.Now()))
				return false
			})
			directive, ok := tc.reason.(sim.AdminDirectiveWarrantReason)
			if !ok {
				return
			}
			var prompt strings.Builder
			for _, m := range client.Requests()[0].Messages {
				prompt.WriteString(m.Content)
			}
			if !strings.Contains(prompt.String(), directive.Message) {
				t.Errorf("the prompt does not carry the message:\n%s", prompt.String())
			}
		})
	}
}
