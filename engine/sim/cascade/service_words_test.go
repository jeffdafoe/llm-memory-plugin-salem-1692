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
		"haircut":              {Name: "haircut", DisplayLabelSingular: "haircut", Capabilities: []string{"service"}}, // no line knows it
		"mending":              {Name: "mending", DisplayLabelSingular: "mending", DisplayLabelPlural: "mending", Capabilities: []string{"service", sim.CapabilityMending}},
		"nights_stay":          {Name: "nights_stay", DisplayLabelSingular: "night's stay", DisplayLabelPlural: "nights' stay", Capabilities: []string{"service", "lodging"}},
		"equipment_service":    {Name: "equipment_service", DisplayLabelSingular: "equipment service", Capabilities: []string{"service", sim.CapabilityEquipmentService}},
		sim.BusinessRepairKind: {Name: sim.BusinessRepairKind, DisplayLabelSingular: "building repair", Capabilities: []string{"service", sim.CapabilityBusinessRepair}},
		"bread":                {Name: "bread", DisplayLabelSingular: "loaf of bread", DisplayLabelPlural: "loaves of bread"},
	}
	delivered := func(kind sim.ItemKind, qty int, to string) sim.ActionLogEntry {
		return sim.ActionLogEntry{ActorID: "hannah", OccurredAt: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), ActionType: sim.ActionTypeDelivered,
			Goods: []sim.ItemKindQty{{Kind: kind, Qty: qty}}, CounterpartyName: to}
	}
	got := buildSoulDaySnapshot(sim.NarrativeCandidate{ActorID: "hannah", ActorName: "Hannah Boggs", ItemKinds: kinds, Events: []sim.ActionLogEntry{
		delivered("mending", 1, "Ezekiel Crane"), delivered("mending", 1, ""), delivered("nights_stay", 3, "Ezekiel Crane"), delivered("bread", 2, "Ezekiel Crane"),
		delivered("equipment_service", 1, "Ezekiel Crane"), delivered(sim.BusinessRepairKind, 1, "Ezekiel Crane"), delivered(sim.BusinessRepairKind, 1, ""), delivered("haircut", 1, "Ezekiel Crane"),
	}})
	want := "- [Dec 22] mended clothes, for Ezekiel Crane\n" +
		"- [Dec 22] mended clothes\n" +
		"- [Dec 22] let a room: 3 nights' stay, to Ezekiel Crane\n" +
		"- [Dec 22] delivered: 2 loaves of bread\n" +
		"- [Dec 22] serviced the equipment at Ezekiel Crane's business\n" +
		"- [Dec 22] mended Ezekiel Crane's business\n" +
		"- [Dec 22] mended a customer's business\n" +
		"- [Dec 22] provided: 1 haircut\n"
	if !strings.Contains(got+"\n", want) {
		t.Errorf("snapshot = %q\nwant it to contain %q", got, want)
	}
}

// The durable rows of a sale say which service it was, and a sale of goods has no such key
// (LLM-1440). The court, the day note in llm-memory-api and the boot seed read it.
func TestDurableRows_NameTheService(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	rec := &recordingActionLogSink{}
	want := map[sim.ItemKind]any{"mending": "mending", "nights_stay": "room", "equipment_service": "wright_work", sim.BusinessRepairKind: "wright_work", "bread": nil}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		for kind, capability := range map[sim.ItemKind]string{"mending": sim.CapabilityMending, "nights_stay": "lodging",
			"equipment_service": sim.CapabilityEquipmentService, sim.BusinessRepairKind: sim.CapabilityBusinessRepair} {
			if world.ItemKinds == nil {
				world.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{}
			}
			world.ItemKinds[kind] = &sim.ItemKindDef{Name: kind, Capabilities: []string{"service", capability}}
		}
	})
	for kind, service := range want {
		before := len(rec.snapshot())
		invokeOnWorld(t, w, func(world *sim.World) {
			at := time.Now().UTC()
			handlePayResolvedActionLog(world, &sim.PayWithItemResolved{LedgerID: 7, BuyerID: "hannah", SellerID: "bob", ItemKind: kind, QtyPerConsumer: 1,
				Amount: 4, Charged: 4, TerminalState: sim.PayTerminalStateAccepted, At: at})
			handleOrderDeliveredActionLog(world, &sim.OrderDelivered{BuyerID: "hannah", SellerID: "bob", Item: kind, Qty: 1, Amount: 4, At: at})
		})
		rows := durableRowsExceptType(rec.snapshot()[before:], sim.ActionTypeSettled)
		if len(rows) != 2 {
			t.Fatalf("%s: rows = %+v, want paid and delivered", kind, rows)
		}
		for _, r := range rows {
			if got, has := r.Payload["service"]; got != service || has != (service != nil) {
				t.Errorf("%s: %s row has service %v, want %v", kind, r.ActionType, got, service)
			}
		}
	}
}
