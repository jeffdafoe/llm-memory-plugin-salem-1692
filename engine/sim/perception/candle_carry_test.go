package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// candle_carry_test.go — LLM-1382: the carry line says a tallow candle is for a
// lantern. The no-lantern case is pinned by the golden
// keeper_at_home_with_candles_no_lantern; this covers the pack that holds a
// lantern too (Josiah's stock), which must not say "you have none".
func TestCarryLine_CandleWithLantern(t *testing.T) {
	snap, actorID, warrants := keeperAtHomeWithCandlesNoLantern()
	snap.Actors[actorID].Inventory[sim.HornLanternKind] = 1
	snap.ItemKinds[sim.HornLanternKind] = &sim.ItemKindDef{
		Name: sim.HornLanternKind, Capabilities: []string{"portable", sim.CapabilityLight}, DisplayLabel: "Horn Lantern",
		DisplayLabelSingular: "horn lantern", DisplayLabelPlural: "horn lanterns",
		Category: "gear",
	}
	got := combinedPrompt(Render(Build(snap, actorID, warrants), DefaultRenderConfig()))
	if !strings.Contains(got, "tallow candles (x2, for a lantern)") {
		t.Errorf("carry line should say the candles are for a lantern, got:\n%s", got)
	}
	if strings.Contains(got, "you have none") {
		t.Errorf("a pack with a lantern must not be told it has none, got:\n%s", got)
	}
}
