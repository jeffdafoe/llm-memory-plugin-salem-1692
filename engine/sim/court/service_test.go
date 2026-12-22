package court

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1440: nothing is handed over when a service is done. A row from before the `service`
// key reads as it did.
func TestRenderEvent_ServiceDone(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{
		"mending":              {DisplayLabelSingular: "mending", Capabilities: []string{"service", sim.CapabilityMending}},
		"equipment_service":    {Capabilities: []string{"service", sim.CapabilityEquipmentService}},
		sim.BusinessRepairKind: {Capabilities: []string{"service", sim.CapabilityBusinessRepair}},
	}
	for _, tc := range []struct {
		item    string
		qty     float64
		service any
		want    string
	}{
		{"mending", 1, "mending", "Hannah Boggs mended Ezekiel Crane's clothes"},
		{"nights_stay", 1, "room", "Hannah Boggs let a room to Ezekiel Crane for 1 night"},
		{"nights_stay", 3, "room", "Hannah Boggs let a room to Ezekiel Crane for 3 nights"},
		{"equipment_service", 1, "wright_work", "Hannah Boggs serviced the equipment at Ezekiel Crane's business"},
		{"business_repair", 1, "wright_work", "Hannah Boggs mended Ezekiel Crane's business"},
		{"old_work", 1, "wright_work", "Hannah Boggs finished Ezekiel Crane's order of work"}, // no longer in the catalog
		{"haircut", 1, "other", "Hannah Boggs provided 1 haircut to Ezekiel Crane"},
		{"mending", 1, nil, "Hannah Boggs handed over 1 mending to Ezekiel Crane"},
	} {
		p := map[string]any{"item": tc.item, "qty": tc.qty, "amount": float64(4), "recipient": "Ezekiel Crane"}
		if tc.service != nil {
			p["service"] = tc.service
		}
		if got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeDelivered, Speaker: "Hannah Boggs", Payload: p}, kinds); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
