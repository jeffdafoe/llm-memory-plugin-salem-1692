package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// candle_carry_test.go — LLM-1382: the carry line says a tallow candle is for a
// lantern. The no-lantern carry line is pinned by the golden
// keeper_at_home_with_candles_no_lantern.

// carryLine returns the prompt's "You are carrying:" line, or "" when absent.
func carryLine(prompt string) string {
	for _, line := range strings.Split(prompt, "\n") {
		if strings.HasPrefix(line, "You are carrying: ") {
			return line
		}
	}
	return ""
}

// A pack that holds a lantern too (Josiah's stock) is not told it has none.
func TestCarryLine_CandleWithLantern(t *testing.T) {
	snap, actorID, warrants := keeperAtHomeWithCandlesNoLantern()
	snap.Actors[actorID].Inventory[sim.HornLanternKind] = 1
	snap.ItemKinds[sim.HornLanternKind] = &sim.ItemKindDef{
		Name: sim.HornLanternKind, Capabilities: []string{"portable", sim.CapabilityLight}, DisplayLabel: "Horn Lantern",
		DisplayLabelSingular: "horn lantern", DisplayLabelPlural: "horn lanterns",
		Category: "gear",
	}
	got := carryLine(combinedPrompt(Render(Build(snap, actorID, warrants), DefaultRenderConfig())))
	if !strings.Contains(got, "tallow candles (x2, for a lantern)") {
		t.Errorf("carry line should say the candles are for a lantern, got %q", got)
	}
	if strings.Contains(got, "you have none") {
		t.Errorf("a pack with a lantern must not be told it has none, got %q", got)
	}
}

// The for-sale listing carries the candle's note but not "you have none": that
// remark is about the pack, and beside an offer it reads as if a lantern would
// let the seller burn the candles.
func TestOfferableGoods_CandleNoteWithoutPackNote(t *testing.T) {
	snap, actorID, _ := keeperAtHomeWithCandlesNoLantern()
	inventory := buildInventoryView(snap, actorID, snap.Actors[actorID])
	if len(inventory) != 1 || inventory[0].PackNote != "you have none" {
		t.Fatalf("inventory = %+v, want one candle row with the pack note", inventory)
	}
	view := buildOfferableCustomers(snap, actorID, true, []HuddleMember{{ID: "buyer", DisplayName: "Hannah Boggs"}}, inventory)
	if view == nil || len(view.Goods) != 1 {
		t.Fatalf("offerable view = %+v, want the candles listed", view)
	}
	if view.Goods[0].Use != "for a lantern" {
		t.Errorf("for-sale Use = %q, want %q", view.Goods[0].Use, "for a lantern")
	}
}

// A recipe use of the candle, should one be added, wins over the lantern note,
// and the pack note goes with it: no "you have none" after a recipe clause.
func TestCarryLine_CandleRecipeUseWins(t *testing.T) {
	snap, actorID, warrants := keeperAtHomeWithCandlesNoLantern()
	snap.RecipeUses = map[sim.ItemKind][]sim.ItemKind{sim.TallowCandleKind: {"lamp_oil"}}
	inventory := buildInventoryView(snap, actorID, snap.Actors[actorID])
	if len(inventory) != 1 || inventory[0].PackNote != "" || !strings.HasPrefix(inventory[0].Use, "used to produce") {
		t.Fatalf("inventory = %+v, want the recipe clause and no pack note", inventory)
	}
	got := carryLine(combinedPrompt(Render(Build(snap, actorID, warrants), DefaultRenderConfig())))
	if strings.Contains(got, "you have none") || strings.Contains(got, "lantern") {
		t.Errorf("carry line should carry only the recipe clause, got %q", got)
	}
}
