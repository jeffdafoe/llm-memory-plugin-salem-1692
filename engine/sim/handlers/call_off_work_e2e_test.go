package handlers

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestCallOffWork_SpokenAndOver — LLM-1352, through the tool: Lewis tells Prudence that he
// cannot come in the morning. She hears it, the promise is over, and she is told.
func TestCallOffWork_SpokenAndOver(t *testing.T) {
	w, stop := buildApothecaryWorld(t)
	defer stop()
	const words = "I cannot come in the morning after all, Prudence Ward."
	var heard []string
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Subscribe(sim.SubscriberFunc(handleLaborLapseNotices))
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if s, ok := evt.(*sim.Spoke); ok {
				heard = append(heard, s.Text)
			}
		}))
		now := time.Now().UTC()
		world.LaborLedger[5] = &sim.LaborOffer{
			ID: 5, WorkerID: "lewis", EmployerID: "prudence", InitiatedBy: "prudence", Reward: 4, DurationMin: 240,
			State: sim.LaborStateBooked, AcceptedAt: &now, StartsAt: now.Add(12 * time.Hour),
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	// The way two villagers come to be in one conversation here: one offers, or speaks.
	offer, err := HandleOfferWork(HandlerInput{ActorID: "prudence", AttemptID: "tk-0",
		Args: OfferWorkArgs{Worker: "Lewis Walker", Reward: 4, DurationMinutes: 240, Starts: sim.LaborStartNow}})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Send(offer) // refused or not, the conversation is there

	cmd, err := HandleCallOffWork(HandlerInput{ActorID: "lewis", AttemptID: "tk-1", Args: CallOffWorkArgs{LaborID: 5, Say: words}})
	if err != nil {
		t.Fatal(err)
	}
	res, err := w.Send(cmd)
	if err != nil {
		t.Fatalf("call_off_work rejected: %v", err)
	}
	done := res.(sim.LaborCallOffResult)
	if done.OtherName != "Prudence Ward" || !done.Announced {
		t.Errorf("result = %+v, want it said to Prudence Ward", done)
	}
	var state sim.LaborLedgerState
	var told []sim.ChangeNotice
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		state = world.LaborLedger[5].State
		for _, n := range world.Actors["prudence"].Notices {
			told = append(told, n)
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if state != sim.LaborStateCalledOff || len(told) != 1 {
		t.Errorf("state %q, %d notices to Prudence; want called_off and one", state, len(told))
	}
	if !strings.Contains(strings.Join(heard, "|"), words) {
		t.Errorf("heard %q, want his words", heard)
	}
	if got := commitResultContent(&ValidatedCall{Name: callOffWorkToolName, DecodedArgs: CallOffWorkArgs{LaborID: 5, Say: words}}, done); !strings.Contains(got, "You called off the work agreed with Prudence Ward") {
		t.Errorf("tool result = %q", got)
	}
}
