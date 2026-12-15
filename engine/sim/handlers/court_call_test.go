package handlers

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// court_call_test.go — LLM-1322. A call to court gives a hired hand move_to, and a
// summons keeps the turns coming.

func TestGateTools_CourtCallGivesMoveTo(t *testing.T) {
	r := laborSpeakOnlyRegistry(t)
	hand := func(c *perception.CourtCallView) perception.Payload {
		return perception.Payload{ActorID: "silence", Surroundings: speakAudience(), Laboring: &perception.LaboringView{Employer: "john"}, CourtCall: c}
	}
	baker := func(c *perception.CourtCallView) perception.Payload {
		p := bakingPayload()
		p.CourtCall = c
		return p
	}
	for _, tc := range []struct {
		name string
		p    perception.Payload
		want int
	}{
		{"hired hand, no call", hand(nil), 0},
		{"hired hand, summoned", hand(&perception.CourtCallView{Summoned: true}), 1},
		{"hired hand, invited", hand(&perception.CourtCallView{}), 1},
		{"hired hand, in the Meeting House", hand(&perception.CourtCallView{Here: true}), 1},
		{"hired hand, let go after the court", hand(&perception.CourtCallView{Here: true, Over: true, Free: true}), 1},
		{"baker, no call", baker(nil), 0},
		{"baker, summoned", baker(&perception.CourtCallView{Summoned: true}), 1},
		{"baker, invited", baker(&perception.CourtCallView{}), 0},
	} {
		names := specNameSet(gateTools(r, tc.p, nil))
		if names["move_to"] != tc.want {
			t.Errorf("%s: move_to %d, want %d", tc.name, names["move_to"], tc.want)
		}
		if names["sell"] != 0 || names["offer_trade"] != 0 {
			t.Errorf("%s: the call brings back the trade tools", tc.name)
		}
	}
}

// An idle wake runs for a summons not yet answered, so the villager reads it again.
// An invitation and the wait in the room do not make every idle wake a turn.
func TestShouldSkipNoop_CourtCall(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    *perception.CourtCallView
		skip bool
	}{
		{"no call", nil, true},
		{"summoned", &perception.CourtCallView{Summoned: true}, false},
		{"summoned, on the way", &perception.CourtCallView{Summoned: true, Coming: true}, true},
		{"summoned, there", &perception.CourtCallView{Summoned: true, Here: true}, true},
		{"invited", &perception.CourtCallView{}, true},
	} {
		p := quietPayload()
		p.CourtCall = tc.c
		if got := shouldSkipNoop(p, defaultThresholds(), []sim.WarrantMeta{idleBackstopWarrant()}); got != tc.skip {
			t.Errorf("%s: skip = %v, want %v", tc.name, got, tc.skip)
		}
		if tc.c != nil && shouldSkipNoop(p, defaultThresholds(), []sim.WarrantMeta{{Reason: sim.CourtCallWarrantReason{}}}) {
			t.Errorf("%s: the court's own wake is skipped", tc.name)
		}
	}
}

// The whole way for a hired hand: the call, the two-second tick, the reactor, the
// worker and the request the model gets. One request for the summons, with the
// section and move_to in it, and one for the end of the court, without them.
func TestCourtCall_EndToEnd(t *testing.T) {
	done := llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "done", `{}`)}}}
	client := llm.NewFakeClient(done, done, done, done)
	r := NewRegistry()
	if err := RegisterMoveTo(r); err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterTerminal("done"); err != nil {
		t.Fatal(err)
	}
	f := newIntegrationFixture(t, r, client)
	defer f.stop()

	now := time.Now().UTC()
	send := func(c sim.Command) {
		t.Helper()
		if _, err := f.world.Send(c); err != nil {
			t.Fatal(err)
		}
	}
	// step runs the tick and the reactor at now+after and waits until the model has
	// had want requests and no turn is going on.
	step := func(after time.Duration, want int) {
		t.Helper()
		send(sim.EvaluateFamiliarTick(now.Add(after)))
		send(sim.EvaluateReactors(now.Add(after + 10*time.Second))) // past the wake's jitter
		eventually(t, "the turns to end", func() bool {
			return len(client.Requests()) >= want && !actorTickInFlight(t, f.world)
		})
		if got := len(client.Requests()); got != want {
			t.Fatalf("after %v: %d requests, want %d", after, got, want)
		}
	}
	prompt := func(i int) string {
		var b strings.Builder
		for _, m := range client.Requests()[i].Messages {
			b.WriteString(m.Content + "\n")
		}
		return b.String() + client.Requests()[i].EphemeralContext
	}
	hasMoveTo := func(i int) bool {
		for _, s := range client.Requests()[i].Tools {
			if s.Name == "move_to" {
				return true
			}
		}
		return false
	}

	send(sim.Command{Fn: func(w *sim.World) (any, error) {
		for _, id := range []sim.StructureID{"meeting_house", "store"} {
			w.Structures[id] = &sim.Structure{ID: id, DisplayName: string(id)}
			w.VillageObjects[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id)}
		}
		w.VillageObjects["meeting_house"].Tags = []string{sim.TagMeetingHouse}
		a := w.Actors["alice"]
		until := now.Add(3 * time.Hour)
		a.Kind, a.State, a.LaboringUntil, a.InsideStructureID = sim.KindNPCStateful, sim.StateLaboring, &until, "store"
		w.Actors["boss"] = &sim.Actor{ID: "boss", DisplayName: "boss", Kind: sim.KindPC, WorkStructureID: "store", InsideStructureID: "store"}
		w.LaborLedger[1] = &sim.LaborOffer{ID: 1, WorkerID: "alice", EmployerID: "boss", State: sim.LaborStateWorking, WorkingUntil: &until}
		return nil, nil
	}})
	step(0, 0)
	send(sim.CallToCourt(sim.CourtCallRequest{Matter: "Bent pins.", Summoned: []sim.ActorID{"alice"}, SitsAt: now.Add(20 * time.Minute), Until: now.Add(time.Hour)}, now))
	step(0, 1)
	step(time.Minute, 1)
	if p := prompt(0); !strings.Contains(p, "## The Magistrate has sent for you") || !strings.Contains(p, "Bent pins.") || !hasMoveTo(0) {
		t.Errorf("the summons: move_to %v, in\n%s", hasMoveTo(0), p)
	}
	step(6*time.Minute, 2)
	if p := prompt(1); !strings.Contains(p, "you have not set out") {
		t.Errorf("the reminder:\n%s", p)
	}

	send(sim.Command{Fn: func(w *sim.World) (any, error) {
		w.Actors["alice"].InsideStructureID = "meeting_house"
		return nil, nil
	}})
	send(sim.EndCourtCall(now.Add(7 * time.Minute)))
	step(7*time.Minute, 3)
	step(8*time.Minute, 3)
	if p := prompt(2); !strings.Contains(p, "will not sit after all") || strings.Contains(p, "Bent pins.") {
		t.Errorf("the end:\n%s", p)
	}
}
