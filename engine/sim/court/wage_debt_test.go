package court

import (
	"encoding/json"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1536: a payment on an unpaid wage reads as that, in the engine's words and not as
// something that the payer said.
func TestRenderEvent_LateWage(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{"milk": {DisplayLabelSingular: "jug of milk", DisplayLabelPlural: "jugs of milk"}}
	for payload, want := range map[string]string{
		`{"recipient":"Silence Walker","amount":5,"wage_labor_id":145,"for":"wages owed for work, with 1 coin still to pay"}`:                               "Malcolm Reid paid Silence Walker 5 coins for wages owed for work, with 1 coin still to pay",
		`{"recipient":"Silence Walker","amount":0,"pay_items":[{"item":"milk","qty":2}],"wage_labor_id":145,"for":"wages owed for work, now paid in full"}`: "Malcolm Reid paid Silence Walker in goods: 2 jugs of milk for wages owed for work, now paid in full",
	} {
		var p map[string]any
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			t.Fatal(err)
		}
		if got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypePaid, Speaker: "Malcolm Reid", Payload: p}, kinds); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}
