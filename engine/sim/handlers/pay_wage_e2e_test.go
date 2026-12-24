package handlers

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestPayWage_SpokenAndPaid — LLM-1536, through the tool: Prudence pays Lewis two of the
// three coins she owes him. The coins move, he hears her, he is woken with the news, and the
// result tells her what is left.
func TestPayWage_SpokenAndPaid(t *testing.T) {
	w, stop := buildApothecaryWorld(t)
	defer stop()
	const words = "Here are two of the three, Lewis Walker."
	var heard []string
	var woke []sim.PaidWarrantReason
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		RegisterPayHandlers(world)
		world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
			if s, ok := evt.(*sim.Spoke); ok {
				heard = append(heard, s.Text)
			}
		}))
		world.WageDebts = map[sim.LaborID]*sim.WageDebt{5: {LaborID: 5, EmployerID: "prudence", WorkerID: "lewis", Coins: 3, Since: time.Now().UTC()}}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	offer, err := HandleOfferWork(HandlerInput{ActorID: "prudence", AttemptID: "tk-0",
		Args: OfferWorkArgs{Worker: "Lewis Walker", Reward: 4, DurationMinutes: 240, Starts: sim.LaborStartNow}})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Send(offer) // refused or not, the two are in one conversation

	args, err := DecodePayWageArgs(json.RawMessage(`{"labor_id":"5","amount":2,"say":"` + words + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := HandlePayWage(HandlerInput{ActorID: "prudence", AttemptID: "tk-1", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	res, err := w.Send(cmd)
	if err != nil {
		t.Fatalf("pay_wage rejected: %v", err)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		if p, l, d := world.Actors["prudence"].Coins, world.Actors["lewis"].Coins, world.WageDebts[5]; p != 38 || l != 28 || d == nil || d.Coins != 1 {
			t.Errorf("purses %d and %d, debt %+v; want 38, 28 and 1 coin left", p, l, d)
		}
		for _, m := range world.Actors["lewis"].Warrants {
			if r, ok := m.Reason.(sim.PaidWarrantReason); ok {
				woke = append(woke, r)
			}
		}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if len(woke) != 1 || woke[0].Payment != "2 coins" || woke[0].ForText != "wages owed for work, with 1 coin still to pay" {
		t.Errorf("Lewis's news = %+v", woke)
	}
	if !strings.Contains(strings.Join(heard, "|"), words) {
		t.Errorf("heard %q, want her words", heard)
	}
	got := commitResultContent(&ValidatedCall{Name: payWageToolName, DecodedArgs: args}, res)
	if !strings.Contains(got, "You paid Lewis Walker 2 coins. You still owe them 1 coin.") || !strings.Contains(got, words) {
		t.Errorf("tool result = %q", got)
	}
}

func TestDecodePayWageArgs_Refuses(t *testing.T) {
	for _, raw := range []string{`[]`, `{}`, `{"labor_id":0}`, `{"labor_id":1,"amount":-1}`, `{"labor_id":1,"for":"debt"}`,
		`{"labor_id":1} {}`, `{"labor_id":1,"goods":[{"item":"milk","qty":0}]}`, `{"labor_id":1,"say":"` + strings.Repeat("a", MaxSpeakTextChars+1) + `"}`} {
		if _, err := DecodePayWageArgs(json.RawMessage(raw)); err == nil {
			t.Errorf("%.60s was taken", raw)
		}
	}
}
