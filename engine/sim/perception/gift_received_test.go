package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gift_received_test.go — LLM-1419. The one who took a gift now has a `settled` entry
// in the action log. It is for the day note and the narrative consolidation. No part
// of the live prompt reads it, so a gift that the prompt tells in another place (here
// in what the villager remembers of the giver) is not told a second time.
func TestGiftReceived_SettledEntryAddsNothingToThePrompt(t *testing.T) {
	prompt := func(withEntry bool) string {
		snap, _, _ := flourAndWaterGift(sim.PayTerminalStateAccepted)
		at := snap.PayLedger[77].ResolvedAt
		lewis := snap.Actors["lewis"]
		lewis.Kind = sim.KindNPCShared // the kind whose prompt has the relationships
		lewis.Relationships = map[sim.ActorID]*sim.Relationship{"joseph": {
			SummaryText: "Joseph Scott gave me flour and water as a gift.",
			SalientFacts: []sim.SalientFact{{
				At: at, Kind: sim.InteractionReceivedGift, Text: "Joseph Scott gave me 1 sack of flour, 1 flask of water as a gift.",
			}},
		}}
		if withEntry {
			snap.ActionLog = append(snap.ActionLog, sim.ActionLogEntry{ActorID: "lewis", OccurredAt: at, ActionType: sim.ActionTypeSettled,
				CounterpartyName: "Joseph Scott", Text: "Joseph Scott gave you 1 sack of flour and 1 flask of water as a gift."})
		}
		return combinedPrompt(Render(Build(snap, "lewis", nil), DefaultRenderConfig()))
	}
	got := prompt(true)
	if n := strings.Count(got, "as a gift"); n != 1 {
		t.Errorf("the gift is told %d times, want once:\n%s", n, got)
	}
	if got != prompt(false) {
		t.Errorf("the settled entry changed the prompt:\n%s", got)
	}
}
