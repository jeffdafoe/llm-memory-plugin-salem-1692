package handlers

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// court_question_test.go — LLM-1328, a villager's turn before the court through the
// tool gate and the harness.

func courtQuestion() *perception.CourtQuestionView {
	return &perception.CourtQuestionView{CourtQuestionSnapshot: &sim.CourtQuestionSnapshot{ID: 1, Text: "What did you see?"}}
}

// Somebody who is asked can answer, pass or walk out, also from a job or a bake that
// takes the way out from them on other days.
func TestGateTools_CourtQuestion(t *testing.T) {
	r := laborSpeakOnlyRegistry(t)
	hand := perception.Payload{ActorID: "silence", Surroundings: speakAudience(), Laboring: &perception.LaboringView{Employer: "john"}}
	baker := bakingPayload()
	for name, p := range map[string]perception.Payload{"villager": {ActorID: "silence", Surroundings: speakAudience()}, "hired hand": hand, "baker": baker} {
		p.AtCourt = true
		before := specNameSet(gateTools(r, p, nil))
		if before["consume"] != 1 {
			t.Errorf("%s: not offered consume before the question; the test proves nothing", name)
		}
		p.CourtQuestion = courtQuestion()
		after := specNameSet(gateTools(r, p, nil))
		for tool := range after {
			if !AnswersTheCourt(tool) {
				t.Errorf("%s: offered %s before the court", name, tool)
			}
		}
		for _, tool := range []string{"speak", "done", "move_to"} {
			if after[tool] != 1 {
				t.Errorf("%s: not offered %s", name, tool)
			}
		}
	}
}

// Whatever woke them: an idle wake whose prompt shows the question is the turn to answer.
func TestShouldSkipNoop_CourtQuestion(t *testing.T) {
	p := quietPayload()
	idle := []sim.WarrantMeta{idleBackstopWarrant()}
	if !shouldSkipNoop(p, defaultThresholds(), idle) {
		t.Fatal("an idle wake is not skipped; the test proves nothing")
	}
	p.CourtQuestion = courtQuestion()
	if shouldSkipNoop(p, defaultThresholds(), idle) {
		t.Error("the turn to answer is skipped")
	}
}

// The whole way: the caller asks from outside the world, the reactor gives the turn,
// the worker runs it, the model answers, and the caller has the reply.
func TestCourtQuestion_EndToEnd(t *testing.T) {
	tool := func(name, args string) llm.ScriptedTurn {
		return llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, name, args)}}}
	}
	speak := tool("speak", `{"text":"Bridget. I saw Bridget take it.","to":"the Magistrate"}`)
	down := llm.ScriptedTurn{Err: errors.New("the model is down")}
	for _, tc := range []struct {
		name   string
		script []llm.ScriptedTurn
		room   bool
		want   sim.CourtOutcome
		calls  int
	}{
		{"answers", []llm.ScriptedTurn{speak}, false, sim.CourtAnswered, 1},
		{"passes", []llm.ScriptedTurn{tool("done", `{}`)}, false, sim.CourtPassed, 1},
		{"answers as one of the room", []llm.ScriptedTurn{speak}, true, sim.CourtAnswered, 1},
		{"writes it down first instead of saying it", []llm.ScriptedTurn{{Response: llm.Response{Content: "I saw Bridget."}}, speak}, false, sim.CourtAnswered, 2},
		{"the model fails once", []llm.ScriptedTurn{down, speak}, false, sim.CourtAnswered, 2},
		{"the model fails twice", []llm.ScriptedTurn{down, down, speak}, false, sim.CourtSilent, 2},
		// Each try claims a payment that nobody made, and is refused (validateStateClaims).
		{"is refused each time", slices.Repeat([]llm.ScriptedTurn{tool("speak", `{"text":"You have paid me in full."}`)}, DefaultIterationBudget+2), false, sim.CourtSilent, DefaultIterationBudget},
		{"walks out", []llm.ScriptedTurn{tool("move_to", `{"destination":"store"}`)}, false, sim.CourtLeft, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each case has a world of its own, and spends 5 seconds of the wall clock on
			// waiting. So they wait together.
			t.Parallel()
			client := llm.NewFakeClient(tc.script...)
			r := NewRegistry()
			if err := errors.Join(RegisterSpeak(r), r.RegisterTerminal("done"), RegisterMoveTo(r)); err != nil {
				t.Fatal(err)
			}
			f := newIntegrationFixture(t, r, client)
			defer f.stop()
			w := f.world
			send := func(c sim.Command) {
				t.Helper()
				if _, err := w.Send(c); err != nil {
					t.Fatal(err)
				}
			}
			two := 2
			send(sim.Command{Fn: func(w *sim.World) (any, error) {
				w.Settings.ReactorJitterMin, w.Settings.ReactorJitterMax, w.Settings.MinReactorTickGap = time.Millisecond, 2*time.Millisecond, time.Millisecond
				w.Assets["house"] = &sim.Asset{ID: "house", DoorOffsetX: &two, DoorOffsetY: &two}
				for i, id := range []sim.StructureID{"meeting_house", "store"} {
					w.Structures[id] = &sim.Structure{ID: id, DisplayName: string(id)}
					w.VillageObjects[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id), AssetID: "house", Pos: sim.WorldPos{X: 320 * float64(i+1), Y: 320}}
				}
				w.VillageObjects["meeting_house"].Tags = []string{sim.TagMeetingHouse}
				alice := w.Actors["alice"]
				alice.Kind, alice.State = sim.KindNPCStateful, sim.StateIdle
				// Somebody who is not there, whom the answer names first.
				w.Actors["bridget"] = &sim.Actor{ID: "bridget", DisplayName: "Bridget Bishop", Kind: sim.KindNPCStateful, State: sim.StateSleeping}
				return nil, nil
			}})
			send(sim.EnterCourt(time.Now()))
			send(sim.JoinHuddle("alice", "meeting_house", "", time.Now()))

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			ask := sim.CourtAsk{Text: "Who took it?", To: "alice"}
			if tc.room {
				ask.To = ""
			}
			type result struct {
				reply sim.CourtReply
				err   error
			}
			got := make(chan result, 1)
			go func() {
				reply, err := sim.AskCourtAndWait(ctx, w, ask, time.Now)
				got <- result{reply, err}
			}()
			var res result
			for waiting := true; waiting; {
				select {
				case res = <-got:
					waiting = false
				case <-time.After(2 * time.Millisecond):
					send(sim.EvaluateFamiliarTick(time.Now()))
					send(sim.EvaluateReactors(time.Now()))
				}
			}
			if res.err != nil || len(res.reply.Answers) != 1 || res.reply.Answers[0].Outcome != tc.want {
				t.Fatalf("the reply: %+v (%v), want %s", res.reply, res.err, tc.want)
			}
			if tc.want == sim.CourtAnswered && strings.Join(res.reply.Answers[0].Words, "") != "Bridget. I saw Bridget take it." {
				t.Errorf("the words: %q", res.reply.Answers[0].Words)
			}
			if n := client.CallCount(); n != tc.calls {
				t.Errorf("%d model calls, want %d", n, tc.calls)
			}
			first := client.Requests()[0]
			if !strings.Contains(first.EphemeralContext, "Who took it?") || !strings.Contains(first.Messages[0].Content, "Who took it?") {
				t.Errorf("the question is not in the request:\n%s\n%s", first.Messages[0].Content, first.EphemeralContext)
			}
			// Nothing more comes of it.
			eventually(t, "the turn to end", func() bool { return !actorTickInFlight(t, w) })
			send(sim.Command{Fn: func(w *sim.World) (any, error) {
				for _, m := range w.Actors["alice"].Warrants {
					if m.Kind() == sim.WarrantKindCourtQuestion {
						t.Error("a wake is left")
					}
				}
				return nil, nil
			}})
		})
	}
}

// The guest of the store room talks, and does nothing else (LLM-1702).
func TestGateTools_StoreGuest(t *testing.T) {
	r := laborSpeakOnlyRegistry(t)
	p := perception.Payload{ActorID: sim.StoreGuestID, Surroundings: speakAudience()}
	if before := specNameSet(gateTools(r, p, nil)); before["move_to"] != 1 || before["consume"] != 1 {
		t.Fatalf("offered %v without his scene; the test proves nothing", before)
	}
	p.StoreGuest = &perception.StoreGuestView{InStore: true}
	if after := specNameSet(gateTools(r, p, nil)); len(after) != 2 || after["speak"] != 1 || after["done"] != 1 {
		t.Errorf("offered %v, want speak and done", after)
	}
	arrived := []sim.WarrantMeta{{Reason: sim.BasicWarrantReason{K: sim.WarrantKindArrived}}}
	if !shouldSkipNoop(p, defaultThresholds(), arrived) {
		t.Error("alone in the store he has a turn")
	}
	p.StoreGuest.Company = []string{"Anne Hale"}
	if shouldSkipNoop(p, defaultThresholds(), arrived) {
		t.Error("with company he has none")
	}
}
