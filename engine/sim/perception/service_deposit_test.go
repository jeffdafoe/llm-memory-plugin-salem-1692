package perception

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// service_deposit_test.go — LLM-1428: what a seller of work reads about a deposit is
// what accepting the offer brings him. TestOfferIsCommissionShaped_MatchesAccept
// (deposit_wording_test.go) does the same for goods.

// buildServiceWorld runs a world with Hannah, who owns a worn Inn and wears a worn
// shirt, and Lewis, whose workshop is set up for all three trades: the wright's work,
// mending and a room to let. One seller for all of them keeps the cases alike; the
// item in the offer picks the trade.
func buildServiceWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	service := func(name sim.ItemKind, label string, capabilities ...string) *sim.ItemKindDef {
		return &sim.ItemKindDef{Name: name, DisplayLabel: label, DisplayLabelSingular: label, DisplayLabelPlural: label,
			Capabilities: append([]string{"service"}, capabilities...)}
	}
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"equipment_service":    service("equipment_service", "equipment service", sim.CapabilityEquipmentService),
		sim.BusinessRepairKind: service(sim.BusinessRepairKind, "business repair", sim.CapabilityBusinessRepair),
		"mending":              service("mending", "mending", sim.CapabilityMending),
		"nights_stay":          service("nights_stay", "night's stay", "lodging"),
		"shirt":                {Name: "shirt", DisplayLabelSingular: "shirt", DisplayLabelPlural: "shirts", WearMinutes: 600},
		"bread":                {Name: "bread", DisplayLabelSingular: "loaf of bread", DisplayLabelPlural: "loaves of bread"},
		sim.MendThreadKind:     {Name: sim.MendThreadKind, DisplayLabelSingular: "thread", DisplayLabelPlural: "thread"},
	})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"shop": {ID: "shop", Category: "structure"}})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"inn": {ID: "inn", DisplayName: "Inn"},
		"workshop": {ID: "workshop", DisplayName: "Lewis's Workshop", Rooms: []*sim.Room{
			{ID: 1, StructureID: "workshop", Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
		}},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"inn": {ID: "inn", DisplayName: "Inn", AssetID: "shop", Pos: sim.WorldPos{X: 640, Y: 640},
			OwnerActorID: "hannah", Tags: []string{sim.TagBusiness}, Wear: 200, EquipmentUse: 150},
		"workshop": {ID: "workshop", DisplayName: "Lewis's Workshop", AssetID: "shop", Pos: sim.WorldPos{X: 160, Y: 160},
			OwnerActorID: "lewis", Tags: []string{sim.TagBusiness, sim.TagWright, sim.TagMending}},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"hannah": {
			ID: "hannah", DisplayName: "Hannah Boggs", Kind: sim.KindNPCShared, State: sim.StateIdle, Coins: 50,
			InsideStructureID: "workshop", WorkStructureID: "inn",
			Goods:         sim.GoodsOf(map[sim.ItemKind]int{"shirt": 1, "bread": 1}).WithGarmentWear(map[sim.ItemKind]int{"shirt": 300}),
			Acquaintances: map[string]sim.Acquaintance{"Lewis Walker": {}},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
		"lewis": {
			ID: "lewis", DisplayName: "Lewis Walker", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			InsideStructureID: "workshop", WorkStructureID: "workshop",
			Goods:         sim.GoodsOf(map[sim.ItemKind]int{sim.MendThreadKind: 4}),
			Acquaintances: map[string]sim.Acquaintance{"Hannah Boggs": {}},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	send(t, w, func(world *sim.World) (any, error) {
		world.Settings.EquipmentServiceDueThreshold = 100
		world.Settings.StallWearRepairThreshold = 180
		world.Settings.StallWearDegradeThreshold = 270
		world.Settings.WrightServiceOrderHours = 24
		return nil, nil
	})
	return w, func() { cancel(); <-done }
}

// serviceDepositCase is one offer from Hannah to Lewis for 16 coins.
type serviceDepositCase struct {
	name     string
	item     sim.ItemKind
	deposit  int
	barter   bool // a loaf of bread is part of the payment
	inDays   int  // a room booked this many days ahead
	paidNow  int  // the coins accept takes from Hannah
	refused  bool // accept does not make the sale
	wantLine string
}

var serviceDepositCases = []serviceDepositCase{
	{name: "equipment service, 8 down", item: "equipment_service", deposit: 8, paidNow: 8,
		wantLine: "Hannah Boggs offers 16 coins for 1 equipment service (offer id 77) — 8 down now as a deposit, and up to 8 more to come from them when the work is done, as much as they have then"},
	{name: "business repair, 5 down", item: sim.BusinessRepairKind, deposit: 5, paidNow: 5,
		wantLine: "Hannah Boggs offers 16 coins for 1 business repair (offer id 77) — 5 down now as a deposit, and up to 11 more to come from them when the work is done, as much as they have then"},
	{name: "equipment service, no deposit", item: "equipment_service", paidNow: 16,
		wantLine: "Hannah Boggs offers 16 coins for 1 equipment service (offer id 77)"},
	{name: "equipment service, deposit is the price", item: "equipment_service", deposit: 16, paidNow: 16,
		wantLine: "Hannah Boggs offers 16 coins for 1 equipment service (offer id 77)"},
	{name: "equipment service, deposit above the price", item: "equipment_service", deposit: 20, paidNow: 16,
		wantLine: "Hannah Boggs offers 16 coins for 1 equipment service (offer id 77)"},
	{name: "equipment service, paid partly in bread", item: "equipment_service", deposit: 8, barter: true, refused: true,
		wantLine: "Hannah Boggs offers 1 loaf of bread and 16 coins for 1 equipment service (offer id 77)"},
	{name: "mending, 8 down", item: "mending", deposit: 8, paidNow: 16,
		wantLine: "Hannah Boggs offers 16 coins for 1 mending (offer id 77)"},
	{name: "a room tonight, 8 down", item: "nights_stay", deposit: 8, paidNow: 16,
		wantLine: "Hannah Boggs offers 16 coins for 1 night's stay (offer id 77)"},
	{name: "a room booked ahead, 8 down", item: "nights_stay", deposit: 8, inDays: 1, paidNow: 16,
		wantLine: "Hannah Boggs offers 16 coins for 1 night's stay, booked ahead for tomorrow night (offer id 77)"},
}

// offerService puts the offer on the ledger of a live world. It is written there
// directly: the pay tool refuses some of these shapes before they reach a seller, and
// the line must agree with accept on all of them.
func (tc serviceDepositCase) offerService(t *testing.T) (*sim.World, func(), time.Time) {
	t.Helper()
	w, stop := buildServiceWorld(t)
	now := time.Now().UTC()
	send(t, w, func(world *sim.World) (any, error) { return sim.EnsureColocatedHuddle("hannah", now).Fn(world) })
	send(t, w, func(world *sim.World) (any, error) {
		world.Settings.Location = time.UTC // ReadyBy below is a UTC date
		e := &sim.PayLedgerEntry{
			ID: 77, BuyerID: "hannah", SellerID: "lewis", ItemKind: tc.item, Qty: 1, Amount: 16, Deposit: tc.deposit,
			ConsumerIDs: []sim.ActorID{"hannah"}, State: sim.PayLedgerStatePending,
			ReadyBy:  now.Truncate(24*time.Hour).AddDate(0, 0, tc.inDays),
			HuddleID: world.Actors["hannah"].CurrentHuddleID, CreatedAt: now, ExpiresAt: now.Add(3 * time.Minute),
		}
		if tc.barter {
			e.PayItems = []sim.ItemKindQty{{Kind: "bread", Qty: 1}}
		}
		world.PayLedger[77] = e
		return nil, nil
	})
	return w, stop, now
}

// TestServiceOffer_DepositMatchesAccept: Lewis reads a deposit exactly when accepting
// takes only the deposit from Hannah's purse, and the whole line is pinned so that a
// deposit that counts for nothing is not hinted at either.
func TestServiceOffer_DepositMatchesAccept(t *testing.T) {
	for _, tc := range serviceDepositCases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, now := tc.offerService(t)
			defer stop()
			section := promptSection(combinedPrompt(Render(Build(w.Published(), "lewis", nil), DefaultRenderConfig())), "## Offers awaiting your decision")
			if !strings.Contains(section, "1. "+tc.wantLine+"\n") {
				t.Errorf("want the line\n%s\ngot\n%s", tc.wantLine, section)
			}

			type outcome struct {
				state sim.PayLedgerState
				err   error
				paid  int
			}
			got := send(t, w, func(world *sim.World) (any, error) {
				before := world.Actors["hannah"].Coins
				st, err := sim.AcceptPay("lewis", 77, now).Fn(world) // a refusal is an outcome here, not a test error
				state, _ := st.(sim.PayLedgerState)
				return outcome{state: state, err: err, paid: before - world.Actors["hannah"].Coins}, nil
			}).(outcome)
			if sold := got.state == sim.PayLedgerStateAccepted; sold == tc.refused || got.paid != tc.paidNow {
				t.Errorf("accept left state %q (%v) and took %d coins; want refused=%v and %d coins", got.state, got.err, got.paid, tc.refused, tc.paidNow)
			}
			readsDeposit := strings.Contains(section, "as a deposit")
			if tookPart := got.paid > 0 && got.paid < 16; readsDeposit != tookPart {
				t.Errorf("the line shows a deposit = %v, but accept took %d of 16 coins", readsDeposit, got.paid)
			}
		})
	}
}

// TestServeHandover_WorkDeposit: Lewis's line when Hannah takes his posted price with a
// deposit says the rest comes with the work. For goods it stays "still to settle".
func TestServeHandover_WorkDeposit(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    sim.ServeHandoverWarrantReason
		want string
	}{
		{"work", sim.ServeHandoverWarrantReason{ItemKind: "equipment_service", Qty: 1, Amount: 16, Deposit: 8, Service: sim.ServiceWrightWork, PaidAhead: true},
			"1. Hannah Boggs paid you a deposit of 8 coins for 1 equipment_service, with up to 8 more to come from them when the work is done, as much as they have then. Answer them with a word.\n"},
		{"one coin down", sim.ServeHandoverWarrantReason{ItemKind: "equipment_service", Qty: 1, Amount: 16, Deposit: 1, Service: sim.ServiceWrightWork, PaidAhead: true},
			"1. Hannah Boggs paid you a deposit of 1 coin for 1 equipment_service, with up to 15 more to come from them when the work is done, as much as they have then. Answer them with a word.\n"},
		{"work paid in full", sim.ServeHandoverWarrantReason{ItemKind: "equipment_service", Qty: 1, Amount: 16, Service: sim.ServiceWrightWork, PaidAhead: true},
			"1. Hannah Boggs paid you 16 coins in advance for 1 equipment_service. Answer them with a word.\n"},
		{"goods", sim.ServeHandoverWarrantReason{ItemKind: "shovel", Qty: 3, Amount: 18, Deposit: 5, PaidAhead: true},
			"1. Hannah Boggs paid you a deposit of 5 coins for 3 shovel; the other 13 are still to settle. Answer them with a word.\n"},
	} {
		if got := renderServeHandoverWarrantLine(1, "Hannah Boggs", tc.r, nil, nil); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// settledSection is what Hannah reads in "## Recently settled offers"; "" when the
// section is not there.
func settledSection(w *sim.World) string {
	out := combinedPrompt(Render(Build(w.Published(), "hannah", nil), DefaultRenderConfig()))
	if !strings.Contains(out, "## Recently settled offers") {
		return ""
	}
	return promptSection(out, "## Recently settled offers")
}

// TestSettledOffer_WorkOrderedThenLapsed: Hannah reads that the work is still to come,
// and nothing more about it once the order has lapsed. The finished job is in
// sim/service_deposit_test.go, which can land one. Goods keep their own lines
// (TestRenderRecentlyResolvedOffersFromMe_DeliveryPending).
func TestSettledOffer_WorkOrderedThenLapsed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		deposit int
		paid    string
	}{
		{"deposit", 8, "a deposit of 8 coins"},
		{"paid in full", 0, "16 coins"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop, now := serviceDepositCase{item: "equipment_service", deposit: tc.deposit}.offerService(t)
			defer stop()
			send(t, w, func(world *sim.World) (any, error) { return sim.AcceptPay("lewis", 77, now).Fn(world) })
			want := "1. Lewis Walker accepted your offer — you paid " + tc.paid + " for 1 equipment service; the work is still to be done, " +
				"and you need not be there for it. You've already ordered it, so don't offer for it again (offer id 77)."
			if section := settledSection(w); !strings.Contains(section, want) {
				t.Errorf("after the sale, want the line\n%s\ngot\n%s", want, section)
			}

			send(t, w, func(world *sim.World) (any, error) { return sim.EvaluateOrderSweep(now.Add(25 * time.Hour)).Fn(world) })
			// The order has lapsed, and the sale itself is still recent enough for a line.
			snap := w.Published()
			if o := snap.Orders[77]; o == nil || o.State != sim.OrderStateExpired {
				t.Fatalf("order = %+v, want it expired", o)
			}
			if e := snap.PayLedger[77]; e == nil || e.State != sim.PayLedgerStateAccepted || snap.PublishedAt.Sub(e.ResolvedAt) > recentlyResolvedOfferWindow {
				t.Fatalf("ledger entry = %+v, want an accepted sale inside the window", e)
			}
			if section := settledSection(w); section != "" {
				t.Errorf("an order that lapsed must not say it is ordered or done:\n%s", section)
			}
		})
	}
}
