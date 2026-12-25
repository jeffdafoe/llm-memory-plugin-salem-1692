package perception

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestEquipmentGearPhrase — the gear the wright's cues name for each kind of
// business. The Bloomery (LLM-1261) carries the wholesaler tag like the Mill,
// so its row is the one that must not fall through to "millstones".
func TestEquipmentGearPhrase(t *testing.T) {
	cases := []struct {
		name string
		tags []string
		want string
	}{
		{"bloomery", []string{"business", sim.TagWholesaler, "bloomery"}, "bellows and furnace"},
		{"mill", []string{"business", sim.TagWholesaler}, "millstones"},
		{"cider mill", []string{"business", sim.TagCiderMill}, "press and grinder"},
		{"sawmill", []string{"business", sim.TagSawmill}, "wheel and saw"},
		{"smithy", []string{"business", "smithy", sim.TagMarketStall}, "bellows and anvil"},
		{"no trade tag", []string{"business"}, "tools of the trade"},
	}
	for _, c := range cases {
		got := equipmentGearPhrase(&sim.VillageObject{Tags: c.tags})
		if got != c.want {
			t.Errorf("%s %v = %q, want %q", c.name, c.tags, got, c.want)
		}
	}
	if got := equipmentGearPhrase(nil); got != "tools of the trade" {
		t.Errorf("nil object = %q, want tools of the trade", got)
	}
}
