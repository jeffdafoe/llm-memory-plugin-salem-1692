package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// labor_busy_test.go — LLM-1498, the tools and the turn of whoever answers an offer whose
// worker is at a timed task.

func TestBusyWorkersOfferHasNoAnswerTools(t *testing.T) {
	w, stop := buildApothecaryWorld(t)
	defer stop()
	r := laborToolRegistry(t)
	cmd, err := HandleOfferWork(HandlerInput{ActorID: "prudence", AttemptID: "tk-1",
		Args: OfferWorkArgs{Worker: "Lewis Walker", Reward: 4, DurationMinutes: 240, Starts: sim.LaborStartNow}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Send(cmd); err != nil {
		t.Fatal(err)
	}
	for _, task := range []struct {
		name   string
		endsIn time.Duration // 0 for no task
		busy   bool
	}{
		{"free", 0, false},
		{"at a mend", time.Hour, true},
		{"a mend that is over and not swept", -time.Millisecond, false},
	} {
		busy := task.busy
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors["lewis"].SourceActivity = nil
			if task.endsIn != 0 {
				now := time.Now().UTC()
				world.Actors["lewis"].SourceActivity = &sim.SourceActivity{Kind: sim.SourceActivityRepair, ObjectID: "apothecary", StartedAt: now.Add(-time.Hour), Until: now.Add(task.endsIn)}
			}
			return nil, nil
		}}); err != nil {
			t.Fatal(err)
		}
		tools := advertisedTo(t, r, w, "lewis")
		if tools["accept_work"] == busy || tools["decline_work"] == busy {
			t.Errorf("%s: accept_work %v, decline_work %v, want %v", task.name, tools["accept_work"], tools["decline_work"], !busy)
		}
	}
}

// Lewis is asked to work and accepts. When he turned to a mend in the middle of his turn,
// the accept is refused and the offer stands. A second accept in the same turn is stopped
// before the world, and is told as settled only when the first one was taken.
func TestHarness_RefusedAcceptIsNotToldAsSettled(t *testing.T) {
	for _, busy := range []bool{true, false} {
		w, stop := buildApothecaryWorld(t)
		offer, err := HandleOfferWork(HandlerInput{ActorID: "prudence", AttemptID: "tk-1",
			Args: OfferWorkArgs{Worker: "Lewis Walker", Reward: 4, DurationMinutes: 240, Starts: sim.LaborStartNow}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Send(offer); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors["lewis"].TickInFlight, world.Actors["lewis"].TickAttemptID = true, "attempt-A"
			return nil, nil
		}}); err != nil {
			t.Fatal(err)
		}
		r := NewRegistry()
		accepts := 0
		if err := r.RegisterCommit("accept_work", json.RawMessage(`{"type":"object"}`), DecodeAcceptWorkArgs, func(in HandlerInput) (sim.Command, error) {
			accepts++
			accept, err := HandleAcceptWork(in)
			return sim.Command{Fn: func(world *sim.World) (any, error) {
				if busy {
					now := time.Now().UTC()
					world.Actors["lewis"].SourceActivity = &sim.SourceActivity{Kind: sim.SourceActivityRepair, ObjectID: "apothecary", StartedAt: now, Until: now.Add(time.Hour)}
				}
				return accept.Fn(world)
			}}, err
		}, false); err != nil {
			t.Fatal(err)
		}
		if err := r.RegisterTerminal("done"); err != nil {
			t.Fatal(err)
		}
		client := llm.NewFakeClient(
			llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "accept_work", `{"labor_id":1}`)}}},
			llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "accept_work", `{"labor_id":1}`)}}},
			llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c3", 0, "done", `{}`)}}},
		)
		h, err := NewHarness(HarnessConfig{Client: client, Registry: r})
		if err != nil {
			t.Fatal(err)
		}
		h.RunTick(context.Background(), w, tickJob{actorID: "lewis", attemptID: "attempt-A", rootEventID: 1})
		stop()

		first, second := "[ok] You took on the job for Prudence Ward", "[error: already_answered]"
		if busy {
			first, second = "[error] you are mending at the PW Apothecary just now, so you have not taken the job", "[error: answer_refused]"
		}
		if got := toolResultFor(client, "c1"); !strings.HasPrefix(got, first) {
			t.Errorf("busy = %v: the first accept reads %q, want %q", busy, got, first)
		}
		if got := toolResultFor(client, "c2"); !strings.HasPrefix(got, second) || accepts != 1 {
			t.Errorf("busy = %v: the second accept reads %q after %d calls to the world, want %q after 1", busy, got, accepts, second)
		}
	}
}
