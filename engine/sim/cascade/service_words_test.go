package cascade

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// A closed order is logged as a delivery, also for a mend and a room. The keeper's own
// memory of the day must not call them goods handed over (LLM-1431).
func TestBuildSoulDaySnapshot_ServicesAreNotDelivered(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{
		"mending":     {Name: "mending", DisplayLabelSingular: "mending", DisplayLabelPlural: "mending", Capabilities: []string{"service", sim.CapabilityMending}},
		"nights_stay": {Name: "nights_stay", DisplayLabelSingular: "night's stay", DisplayLabelPlural: "nights' stay", Capabilities: []string{"service", "lodging"}},
		"bread":       {Name: "bread", DisplayLabelSingular: "loaf of bread", DisplayLabelPlural: "loaves of bread"},
	}
	delivered := func(kind sim.ItemKind, qty int, to string) sim.ActionLogEntry {
		return sim.ActionLogEntry{ActorID: "hannah", OccurredAt: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), ActionType: sim.ActionTypeDelivered,
			Goods: []sim.ItemKindQty{{Kind: kind, Qty: qty}}, CounterpartyName: to}
	}
	got := buildSoulDaySnapshot(sim.NarrativeCandidate{ActorID: "hannah", ActorName: "Hannah Boggs", ItemKinds: kinds, Events: []sim.ActionLogEntry{
		delivered("mending", 1, "Ezekiel Crane"), delivered("mending", 1, ""), delivered("nights_stay", 3, "Ezekiel Crane"), delivered("bread", 2, "Ezekiel Crane"),
	}})
	want := "- [Dec 22] mended clothes, for Ezekiel Crane\n" +
		"- [Dec 22] mended clothes\n" +
		"- [Dec 22] let a room: 3 nights' stay, to Ezekiel Crane\n" +
		"- [Dec 22] delivered: 2 loaves of bread\n"
	if !strings.Contains(got+"\n", want) {
		t.Errorf("snapshot = %q\nwant it to contain %q", got, want)
	}
}
