package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_for_people_golden_test.go — LLM-1188. Josiah offers Patience flour that is
// not for her alone. The offer says who it is for, that the flour is per person and
// that the price pays for everyone, and the call it gives her is one that settles.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "buyer_quote_for_two",
			summary: "LLM-1188: Josiah's flour is for Patience and John, who both stand with him. She takes it with the " +
				"quote_id, the good and the price; the quote says who gets it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, patienceID, _ := flourForPatienceAndJohn()
				return snap, patienceID, nil
			},
		},
		perceptionScenario{
			name: "buyer_quote_for_two_announced",
			summary: "LLM-1188: the same offer on the turn Josiah announces it to the room. The announcement names its " +
				"people as well.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, patienceID, quote := flourForPatienceAndJohn()
				quote.TargetBuyer = ""
				return snap, patienceID, []sim.WarrantMeta{{
					TriggerActorID: quote.SellerID,
					Reason: sim.SceneQuoteTargetedWarrantReason{
						QuoteID: quote.ID, SellerID: quote.SellerID, Lines: quote.Lines,
						Amount: quote.Amount, ConsumerIDs: quote.ConsumerIDs, Overheard: true,
					},
					SourceEventID: 1,
				}}
			},
		},
		perceptionScenario{
			name: "buyer_quote_for_another",
			summary: "LLM-1188: Josiah asks Patience to buy John his flour. She knows John by name, so the call names him " +
				"as the one who gets it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, patienceID, quote := flourForPatienceAndJohn()
				quote.ConsumerIDs = []sim.ActorID{"john"}
				snap.Actors[patienceID].Acquaintances["John Ellis"] = sim.Acquaintance{}
				return snap, patienceID, nil
			},
		},
	)
}

// flourForPatienceAndJohn is bundleForPatienceAndJohn with both present and the
// quote cut down to its flour.
func flourForPatienceAndJohn() (*sim.Snapshot, sim.ActorID, *sim.SceneQuote) {
	snap, patienceID, _ := bundleForPatienceAndJohn("h1")
	quote := snap.Quotes[5]
	quote.Lines = quote.Lines[:1]
	return snap, patienceID, quote
}

// Patience makes flour herself, which is no reason to keep John from his.
func TestQuoteForAnother_PayersOwnStockIsNoReasonToDecline(t *testing.T) {
	makesIt := func(sim.ItemKind) (produced, atCap bool) { return true, true }
	nameOf := func(sim.ActorID) string { return "John Ellis" }
	ability := quoteTakeAbility{
		self: "patience", peers: map[sim.ActorID]bool{"josiah": true, "john": true},
		peerNames: map[sim.ActorID]string{"john": "John Ellis"},
	}
	lines := []sim.QuoteLine{{ItemKind: "flour", Qty: 2}}
	forJohn := []sim.ActorID{"john"}

	var standing strings.Builder
	renderStandingQuotesToMe(&standing, []StandingQuoteToMeView{
		{QuoteID: 5, SellerName: "Josiah", Lines: lines, Amount: 4, ConsumerIDs: forJohn},
	}, makesIt, ability, nameOf, nil)
	announced := renderQuoteWarrantLine(1, "Josiah", sim.SceneQuoteTargetedWarrantReason{
		QuoteID: 5, SellerID: "josiah", Lines: lines, Amount: 4, ConsumerIDs: forJohn,
	}, false, "produced", ability, nameOf, nil)

	for name, got := range map[string]string{"standing": standing.String(), "announced": announced} {
		if !strings.Contains(got, `consumers ["John Ellis"]`) || strings.Contains(got, "Decline") {
			t.Errorf("%s: %s", name, got)
		}
	}
}
