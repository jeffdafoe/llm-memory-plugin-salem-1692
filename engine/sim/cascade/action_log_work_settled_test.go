package cascade

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log_work_settled_test.go — LLM-1428. The wright's own record of a sale. The
// work is done later, so the line must not say that it was bought and done, and a
// deposit must not read as the price.
func TestSellerSettled_WrightWorkIsOrderedNotBought(t *testing.T) {
	for _, tc := range []struct {
		name    string
		deposit int
		charged int
		due     int
		want    string
	}{
		{"deposit", 8, 8, 8, "Alice ordered 1 equipment service from you and paid 8 coins down, with up to 8 coins more to come from them when the work is done, as much as they have then."},
		{"paid in full", 0, 16, 0, "Alice ordered 1 equipment service from you and paid 16 coins in advance."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, rec, stop := buildSellerSaleWorld(t, 0)
			defer stop()
			at := time.Now().UTC()
			// Make the smith a wright, and give Alice a business whose equipment is due.
			invokeOnWorld(t, w, func(world *sim.World) {
				world.Settings.EquipmentServiceDueThreshold = 100
				world.ItemKinds["equipment_service"] = &sim.ItemKindDef{Name: "equipment_service",
					DisplayLabelSingular: "equipment service", DisplayLabelPlural: "equipment services",
					Capabilities: []string{"service", sim.CapabilityEquipmentService}}
				world.VillageObjects["forge"] = &sim.VillageObject{ID: "forge", OwnerActorID: "smith",
					Tags: []string{sim.TagBusiness, sim.TagWright}}
				world.VillageObjects["shop"] = &sim.VillageObject{ID: "shop", OwnerActorID: "alice",
					Tags: []string{sim.TagBusiness}, EquipmentUse: 150}
			})
			seedPendingOffer(t, w, sim.PayLedgerEntry{
				ID: 1, BuyerID: "alice", SellerID: "smith", ItemKind: "equipment_service", Qty: 1, Amount: 16, Deposit: tc.deposit,
				ConsumerIDs: []sim.ActorID{"alice"},
				State:       sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute),
				SceneID: "sc1", HuddleID: "h1",
			})
			if _, err := w.Send(sim.AcceptPay("smith", 1, at)); err != nil {
				t.Fatalf("AcceptPay: %v", err)
			}

			e, r := sellerSettled(t, w, rec, "smith")
			if e.Text != tc.want || e.Amount != tc.charged {
				t.Errorf("seller ring entry = %+v\nwant text %q", e, tc.want)
			}
			p := r.Payload
			if p["settlement"] != "commission" || p["amount"] != tc.charged || p["balance_due"] != tc.due || p["text"] != tc.want {
				t.Errorf("seller payload = %+v", p)
			}
			buyerPaidOnly(t, w, rec, "alice", "smith", tc.charged)
			noCoinFromSeller(t, w, "alice", tc.charged, at)
		})
	}
}
