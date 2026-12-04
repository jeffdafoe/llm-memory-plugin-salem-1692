package perception

import (
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// bundle_consumers_golden_test.go — LLM-1126. Josiah offers Patience a bundle for
// her and John. The take is refused while John is out of the conversation, so her
// prompt says how to take it only while he is in it.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "buyer_bundle_for_two_both_here",
			summary: "LLM-1126: Josiah's flour and bread bundle is for Patience and John, and both stand with him. " +
				"Patience sees the offer and how to take it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return bundleForPatienceAndJohn("h1")
			},
		},
		perceptionScenario{
			name: "buyer_bundle_for_two_one_gone",
			summary: "LLM-1126: the same bundle after John has left the conversation. The take would be refused, so " +
				"Patience sees that the offer stands but not how to take it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return bundleForPatienceAndJohn("")
			},
		},
		perceptionScenario{
			name: "buyer_bundle_for_two_announced_then_one_gone",
			summary: "LLM-1126: Josiah announced the bundle and John left before Patience's turn. The announcement still " +
				"reaches her, without the call.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, patienceID, _ := bundleForPatienceAndJohn("")
				quote := snap.Quotes[5]
				return snap, patienceID, []sim.WarrantMeta{{
					TriggerActorID: quote.SellerID,
					Reason: sim.SceneQuoteTargetedWarrantReason{
						QuoteID: quote.ID, SellerID: quote.SellerID, Lines: quote.Lines,
						Amount: quote.Amount, ConsumerIDs: quote.ConsumerIDs,
					},
					SourceEventID: 1,
				}}
			},
		},
	)
}

// bundleForPatienceAndJohn is buyerSeesStandingQuoteAfterWarrantSpent with the
// quote made a bundle for Patience and John, and John in the given huddle.
func bundleForPatienceAndJohn(johnHuddle sim.HuddleID) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, patienceID, warrants := buyerSeesStandingQuoteAfterWarrantSpent()
	const johnID = sim.ActorID("john")
	john := &sim.ActorSnapshot{
		Kind: sim.KindNPCShared, DisplayName: "John Ellis", Role: "farmer",
		State: sim.StateIdle, Needs: map[sim.NeedKey]int{}, CurrentHuddleID: johnHuddle,
	}
	if johnHuddle != "" {
		john.InsideStructureID = snap.Actors[patienceID].InsideStructureID
		snap.Huddles[johnHuddle].Members[johnID] = struct{}{}
	}
	snap.Actors[johnID] = john
	quote := snap.Quotes[5]
	quote.Lines = []sim.QuoteLine{{ItemKind: "flour", Qty: 2}, {ItemKind: "bread", Qty: 1}}
	quote.ConsumerIDs = []sim.ActorID{patienceID, johnID}
	snap.Actors[quote.SellerID].Inventory["bread"] = 4
	return snap, patienceID, warrants
}
