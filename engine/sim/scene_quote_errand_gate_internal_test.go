package sim

import (
	"strings"
	"testing"
)

// scene_quote_errand_gate_internal_test.go — LLM-1587, the travelers that the
// factor's world (scene_quote_errand_gate_test.go) does not have.

func TestQuoteErrandRefusal_OtherTravelers(t *testing.T) {
	traveler := func(id, name string, errand *TradeErrand) *Actor {
		return &Actor{ID: ActorID(id), DisplayName: name, VisitorState: &VisitorState{Trade: errand}}
	}
	liz := &Actor{ID: "liz", DisplayName: "Elizabeth Ellis", WorkStructureID: "farm"}
	malcolm := &Actor{ID: "malcolm", DisplayName: "Malcolm Reid", WorkStructureID: "bloomery"}
	mate := &Actor{ID: "mate", DisplayName: "John Ellis", WorkStructureID: "farm"}
	// On a buy leg the errand fields name the holder he is walking to (projectCarterLeg).
	carter := traveler("carter", "Asa Larkin the carter", &TradeErrand{
		Direction: TradeDirectionSell, Good: "wheat", Counterparty: "farm", Keeper: "liz", Carter: true,
		Legs: []CarterLeg{{Buy: true, Good: "wheat", Qty: 7, Counterparty: "farm", Keeper: "liz", Unit: 1}},
	})
	peddler := traveler("peddler", "Asa Pratt the salt-peddler", &TradeErrand{
		Direction: TradeDirectionSell, Good: "salt", Counterparty: "farm", Keeper: "liz", Peddler: true,
	})
	w := &World{
		Actors: map[ActorID]*Actor{"liz": liz, "malcolm": malcolm, "mate": mate, "carter": carter, "peddler": peddler},
		ItemKinds: map[ItemKind]*ItemKindDef{
			"wheat":       {Name: "wheat", DisplayLabel: "Wheat"},
			"iron":        {Name: "iron", DisplayLabel: "Iron"},
			"salt":        {Name: "salt", DisplayLabel: "Salt"},
			"nights_stay": {Name: "nights_stay", DisplayLabel: "Night's stay", Capabilities: []string{"service", "lodging"}},
		},
	}
	cases := []struct {
		name           string
		seller, target *Actor
		good           ItemKind
		want           string // empty means the offer may stand
	}{
		// LLM-681: the holder's offer is closed by the buy leg itself, so it must be allowed.
		{"holder_offers_carter_on_his_buy_leg", liz, carter, "wheat", ""},
		{"another_keeper_offers_the_carter", malcolm, carter, "iron", "came to trade with Elizabeth Ellis alone and can't buy the iron"},
		{"a_room_for_a_traveler", malcolm, carter, "nights_stay", ""},
		{"peddler_offers_his_keeper", peddler, liz, "salt", ""},
		// A peddler's errand is with one person, not with everybody at that post (LLM-656).
		{"peddler_offers_his_keepers_shop_mate", peddler, mate, "salt", "you came to trade with Elizabeth Ellis alone"},
		{"two_travelers", peddler, carter, "salt", "not with another traveler"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := quoteErrandRefusal(w, tc.seller, tc.target, []QuoteLine{{ItemKind: tc.good, Qty: 1}})
			if tc.want == "" {
				if err != nil {
					t.Fatalf("refused, want allowed: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to say %q", err, tc.want)
			}
			// The seller reads this. The buy-side wording must not leak through.
			if strings.Contains(err.Error(), "that trader") || strings.Contains(err.Error(), "take your custom") {
				t.Errorf("refusal %q is worded for the buyer", err)
			}
		})
	}
}
