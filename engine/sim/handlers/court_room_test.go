package handlers

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// At court the tools of trade are not offered, whatever would offer them elsewhere;
// speech, the way out and the end of a turn are (LLM-1323).
func TestGateTools_AtCourt(t *testing.T) {
	r := laborSpeakOnlyRegistry(t)
	p := perception.Payload{ActorID: "john", Surroundings: speakAudience()}
	if names := specNameSet(gateTools(r, p, nil)); names["pay_with_item"] != 1 || names["sell"] != 1 || names["offer_trade"] != 1 {
		t.Fatalf("away from court he is offered %v; the test proves nothing", names)
	}
	p.AtCourt = true
	names := specNameSet(gateTools(r, p, nil))
	for tool, want := range map[string]int{
		"pay_with_item": 0, "sell": 0, "offer_trade": 0,
		"speak": 1, "move_to": 1, "consume": 1, "done": 1,
	} {
		if names[tool] != want {
			t.Errorf("at court %s is offered %d times, want %d", tool, names[tool], want)
		}
	}
}
