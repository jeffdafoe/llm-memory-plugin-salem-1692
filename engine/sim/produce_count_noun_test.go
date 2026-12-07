package sim_test

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestProduceCountNoun pins the completion narration's noun (LLM-1261): the
// Bloomery's first one-bar batch landed as "1 bars of iron ready in your stores".
// One unit takes the catalog singular, more take the plural, and a kind with no
// catalog phrase falls back to its key either way.
func TestProduceCountNoun(t *testing.T) {
	w := &sim.World{ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
		"iron": {Name: "iron", DisplayLabel: "bar iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron"},
	}}
	for _, tc := range []struct {
		kind sim.ItemKind
		qty  int
		want string
	}{
		{"iron", 1, "bar of iron"},
		{"iron", 2, "bars of iron"},
		{"slag", 1, "slag"},
		{"slag", 3, "slag"},
	} {
		if got := sim.ProduceCountNoun(w, tc.kind, tc.qty); got != tc.want {
			t.Errorf("ProduceCountNoun(%s, %d) = %q, want %q", tc.kind, tc.qty, got, tc.want)
		}
	}
	if got := sim.ProductionCompletionNarration(sim.ProduceCountNoun(w, "iron", 1), 1); got != "You finish the batch — 1 bar of iron ready in your stores." {
		t.Errorf("one-bar narration = %q", got)
	}
}
