package sim_test

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// scene_quote_errand_gate_test.go — LLM-1587. sell refuses an offer that crosses a
// merchant visitor's errand, the rule pay_with_item already keeps (LLM-455,
// pay_with_item_factor_gate_test.go, which owns tagFactorWorld). Live 2026-12-24:
// Anne Walker's offer of thread to the factor stood in his prompt while every try
// to pay for it was refused.

func TestSceneQuoteCreate_ErrandGate(t *testing.T) {
	line := func(item string, qty int) sim.QuoteLineInput {
		return sim.QuoteLineInput{ItemName: item, Qty: qty}
	}
	const factor = "Elias Drum the factor"
	cases := []struct {
		name   string
		seller sim.ActorID
		lines  []sim.QuoteLineInput
		target string
		// want is what the refusal must say; empty means the offer is posted.
		want []string
	}{
		{"villager_offers_factor_a_trade_good", "hannah", []sim.QuoteLineInput{line("wheat", 2)}, factor,
			[]string{factor, "Josiah Thorne alone", "can't buy the", "wheat", "Look for another buyer"}},
		{"villager_offers_factor_a_meal", "hannah", []sim.QuoteLineInput{line("bread", 1)}, factor, nil},
		// The lot is refused for the wheat, and the bread may still be offered.
		{"villager_offers_factor_a_meal_with_a_trade_good", "hannah", []sim.QuoteLineInput{line("bread", 1), line("wheat", 2)}, factor,
			[]string{"Josiah Thorne alone", "can't buy the", "wheat", "You can still offer the", "bread"}},
		{"villager_offers_the_room_a_trade_good", "hannah", []sim.QuoteLineInput{line("wheat", 2)}, "", nil},
		{"villager_offers_villager_a_trade_good", "hannah", []sim.QuoteLineInput{line("wheat", 2)}, "Josiah Thorne", nil},
		{"errand_keeper_offers_factor_a_trade_good", "josiah", []sim.QuoteLineInput{line("wheat", 2)}, factor, nil},
		{"factor_offers_his_errand_keeper", "elias", []sim.QuoteLineInput{line("coat", 1)}, "Josiah Thorne", nil},
		{"factor_offers_another_villager", "elias", []sim.QuoteLineInput{line("coat", 1)}, "Hannah Boggs",
			[]string{"you came to trade with Josiah Thorne alone", "coat", "Hannah Boggs"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, at := tagFactorWorld(t)
			defer stop()
			_, err := w.Send(sim.SceneQuoteCreate(tc.seller, tc.lines, 4, false, tc.target, nil, at))
			posted := 0
			mustSend(t, w, func(world *sim.World) { posted = len(world.Quotes) })
			if len(tc.want) == 0 {
				if err != nil || posted != 1 {
					t.Fatalf("offer should be posted: err = %v, quotes = %d", err, posted)
				}
				return
			}
			if err == nil {
				t.Fatal("offer was posted, want a refusal")
			}
			if posted != 0 {
				t.Errorf("a refused offer left %d quotes standing", posted)
			}
			for _, part := range tc.want {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("refusal %q does not say %q", err, part)
				}
			}
			if strings.Contains(strings.ToLower(err.Error()), "distributor") {
				t.Errorf("refusal %q carries the mechanic word \"distributor\" (LLM-292)", err)
			}
		})
	}
}

// A refused offer must not take down the seller's offer that already stands: the
// gate runs before a new quote displaces an old one.
func TestSceneQuoteCreate_ErrandGateKeepsStandingOffer(t *testing.T) {
	w, stop, at := tagFactorWorld(t)
	defer stop()
	wheat := []sim.QuoteLineInput{{ItemName: "wheat", Qty: 2}}
	if _, err := w.Send(sim.SceneQuoteCreate("hannah", wheat, 4, false, "", nil, at)); err != nil {
		t.Fatalf("public offer: %v", err)
	}
	if _, err := w.Send(sim.SceneQuoteCreate("hannah", wheat, 3, false, "Elias Drum the factor", nil, at)); err == nil {
		t.Fatal("offer to the factor was posted, want a refusal")
	}
	mustSend(t, w, func(world *sim.World) {
		if len(world.Quotes) != 1 {
			t.Fatalf("quotes = %d, want the public one alone", len(world.Quotes))
		}
		for _, q := range world.Quotes {
			if q.State != sim.SceneQuoteStateActive {
				t.Errorf("public offer state = %q, want active", q.State)
			}
		}
	})
}
