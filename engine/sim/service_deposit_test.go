package sim_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// service_deposit_test.go — LLM-1428: when a deposit counts, and the seller's cue
// after a posted price is taken with one. What the seller reads about an offer is in
// perception/service_deposit_test.go.

// TestDepositHonored: the rule accept charges by and the seller's offer line shows by.
func TestDepositHonored(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{
		"equipment_service":    {Capabilities: []string{"service", sim.CapabilityEquipmentService}},
		sim.BusinessRepairKind: {Capabilities: []string{"service", sim.CapabilityBusinessRepair}},
		"mending":              {Capabilities: []string{"service", sim.CapabilityMending}},
		"nights_stay":          {Capabilities: []string{"service", "lodging"}},
		"nail":                 {},
	}
	bread := []sim.ItemKindQty{{Kind: "bread", Qty: 1}}
	for _, tc := range []struct {
		name       string
		entry      *sim.PayLedgerEntry
		commission bool
		want       bool
	}{
		{"goods to be made", &sim.PayLedgerEntry{ItemKind: "nail", Amount: 16, Deposit: 8}, true, true},
		{"goods from the shelf", &sim.PayLedgerEntry{ItemKind: "nail", Amount: 16, Deposit: 8}, false, false},
		{"goods to be made, no deposit", &sim.PayLedgerEntry{ItemKind: "nail", Amount: 16}, true, false},
		{"equipment service", &sim.PayLedgerEntry{ItemKind: "equipment_service", Amount: 16, Deposit: 8}, false, true},
		{"business repair", &sim.PayLedgerEntry{ItemKind: sim.BusinessRepairKind, Amount: 16, Deposit: 8}, false, true},
		{"work, no deposit", &sim.PayLedgerEntry{ItemKind: "equipment_service", Amount: 16}, false, false},
		{"work, the deposit is the price", &sim.PayLedgerEntry{ItemKind: "equipment_service", Amount: 16, Deposit: 16}, false, false},
		{"work, the deposit is above the price", &sim.PayLedgerEntry{ItemKind: "equipment_service", Amount: 16, Deposit: 20}, false, false},
		{"work, a gift", &sim.PayLedgerEntry{ItemKind: "equipment_service", Amount: 16, Deposit: 8, IsGift: true}, false, false},
		{"work, paid partly in goods", &sim.PayLedgerEntry{ItemKind: "equipment_service", Amount: 16, Deposit: 8, PayItems: bread}, false, false},
		{"mending", &sim.PayLedgerEntry{ItemKind: "mending", Amount: 16, Deposit: 8}, false, false},
		{"a room", &sim.PayLedgerEntry{ItemKind: "nights_stay", Amount: 16, Deposit: 8}, false, false},
		{"no offer", nil, true, false},
	} {
		if got := sim.DepositHonored(kinds, tc.entry, tc.commission); got != tc.want {
			t.Errorf("%s: DepositHonored = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestQuoteTakeHandover_WorkWithDeposit: the wright's cue after his posted price is
// taken with a deposit says that the deposit is for work.
func TestQuoteTakeHandover_WorkWithDeposit(t *testing.T) {
	for _, item := range []sim.ItemKind{sim.BusinessRepairKind, "equipment_service"} {
		t.Run(string(item), func(t *testing.T) {
			w, done := buildWrightWorld(t)
			defer done()
			cue, state := takeQuoteHandover(t, w, "lewis", "ezekiel", "Lewis Walker", item, 16, sim.PayWithItemOpts{Deposit: 8})
			if state != sim.OrderStateReady || cue.Deposit != 8 || cue.Amount != 16 || cue.Service != sim.ServiceWrightWork {
				t.Errorf("order %q, cue %+v; want an open order, 8 of 16 coins down, for work", state, cue)
			}
		})
	}
}

// TestSettledOffer_WorkDone: the job is finished while the sale is still recent, and the
// owner has only 3 coins left for the rest. "Recently settled offers" then says that the
// work is done and what he paid at the sale. It does not say that he paid the whole
// price, or that he has something in his pack.
func TestSettledOffer_WorkDone(t *testing.T) {
	for _, tc := range []struct {
		name    string
		deposit int
		paid    string
		left    int // of his 3 coins, after the job
	}{
		{"deposit", 8, "a deposit of 8 coins", 0},
		{"paid in full", 0, "16 coins", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, done := buildWrightWorld(t)
			defer done()
			id := bookWrightJob(t, w, "equipment_service", 16, tc.deposit)
			mustSend(t, w, func(world *sim.World) { world.Actors["ezekiel"].Coins = 3 })
			giveLewis(t, w, sim.WhetstoneKind, 1)
			standInside(t, w)
			if _, err := w.Send(sim.StartEquipmentService("lewis")); err != nil {
				t.Fatalf("StartEquipmentService: %v", err)
			}
			forceComplete2h(t, w)
			if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateDelivered {
				t.Fatalf("order = %+v, want the job done", o)
			}
			if got := coinsOf(t, w, "ezekiel"); got != tc.left {
				t.Errorf("ezekiel has %d coins after the job, want %d", got, tc.left)
			}

			prompt := perception.Render(perception.Build(w.Published(), "ezekiel", nil), perception.DefaultRenderConfig())
			text := prompt.Text + prompt.EphemeralText
			var line string
			for _, l := range strings.Split(text, "\n") {
				if strings.Contains(l, fmt.Sprintf("(offer id %d)", id)) {
					line = l
				}
			}
			want := fmt.Sprintf("accepted your offer — you paid %s for 1 equipment_service; the work is done now. "+
				"That deal is done — don't offer for it again (offer id %d).", tc.paid, id)
			if !strings.HasSuffix(line, want) {
				t.Errorf("line = %q\nwant it to end %q", line, want)
			}
		})
	}
}
