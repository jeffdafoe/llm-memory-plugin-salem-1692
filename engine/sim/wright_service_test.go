package sim_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// wright_service_test.go — LLM-1092. The wright's two services through the real
// commands: a sale books an open order (no stone or nail check), the job is done
// on site (repair outside at the pin, equipment service inside), materials are
// drawn when the job lands, the balance is taken then, a lapse always refunds,
// and owners and hired hands may not mend in the window the wright owns.

const (
	wsHuddle = sim.HuddleID("hud-wright")
	wsScene  = sim.SceneID("scene-wright")
)

// buildWrightWorld seeds Lewis Walker (the wright: keeper and owner of a
// wright-tagged workshop) and Ezekiel Crane (owner of the Blacksmith, a
// structure-backed business with a loiter pin at (100,100)), both in one huddle.
// The Blacksmith starts due for both services: equipment use 150 (due at 100)
// and wear 200 (repair at 180, degrade at 270). Lewis holds no stone and no
// nails and 0 coins, the live case.
func buildWrightWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"nail":                 {Name: "nail", Category: sim.ItemCategoryMaterial, DisplayLabelSingular: "nail", DisplayLabelPlural: "nails"},
		sim.WhetstoneKind:      {Name: sim.WhetstoneKind, Category: sim.ItemCategoryMaterial, DisplayLabelSingular: "whetstone", DisplayLabelPlural: "whetstones"},
		"equipment_service":    {Name: "equipment_service", Capabilities: []string{"service", sim.CapabilityEquipmentService}},
		sim.BusinessRepairKind: {Name: sim.BusinessRepairKind, Capabilities: []string{"service", sim.CapabilityBusinessRepair}},
		"bread":                {Name: "bread", Category: sim.ItemCategoryFood},
	})
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"shop": {ID: "shop", Name: "Shop"},
	})
	zero := 0
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"stall": {
			ID: "stall", DisplayName: "Blacksmith", AssetID: "shop", CurrentState: "open",
			LoiterOffsetX: &zero, LoiterOffsetY: &zero, Pos: sim.WorldPos{X: 100, Y: 100},
			OwnerActorID: "ezekiel", Tags: []string{sim.TagBusiness}, Wear: 200, EquipmentUse: 150,
		},
		"workshop": {
			ID: "workshop", DisplayName: "Lewis's Workshop", AssetID: "shop", CurrentState: "open",
			LoiterOffsetX: &zero, LoiterOffsetY: &zero, Pos: sim.WorldPos{X: 900, Y: 900},
			OwnerActorID: "lewis", Tags: []string{sim.TagBusiness, sim.TagWright},
		},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"stall":    {ID: "stall", DisplayName: "Blacksmith", Tags: []string{sim.TagBusiness}},
		"workshop": {ID: "workshop", DisplayName: "Lewis's Workshop", Tags: []string{sim.TagBusiness, sim.TagWright}},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"lewis": {ID: "lewis", DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, State: sim.StateIdle,
			WorkStructureID: "workshop", Inventory: map[sim.ItemKind]int{}, CurrentHuddleID: wsHuddle,
			RecentActions: sim.NewRingBuffer[sim.Action](4)},
		"ezekiel": {ID: "ezekiel", DisplayName: "Ezekiel Crane", Kind: sim.KindNPCShared, State: sim.StateIdle,
			WorkStructureID: "stall", Coins: 50, Inventory: map[sim.ItemKind]int{"bread": 3}, CurrentHuddleID: wsHuddle,
			RecentActions: sim.NewRingBuffer[sim.Action](4)},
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
	now := time.Now().UTC()
	mustSend(t, w, func(world *sim.World) {
		world.Settings.StallWearPerCoin = 1
		world.Settings.StallWearRepairThreshold = 180
		world.Settings.StallWearDegradeThreshold = 270
		world.Settings.StallNailsPerRepair = 5
		world.Settings.StallRepairDurationSeconds = 900
		world.Settings.EquipmentServiceDueThreshold = 100
		world.Settings.EquipmentServiceDurationSeconds = 3600
		world.Settings.WrightServiceOrderHours = 24
		world.Huddles[wsHuddle] = &sim.Huddle{ID: wsHuddle, StartedAt: now,
			Members: map[sim.ActorID]struct{}{"lewis": {}, "ezekiel": {}}}
		world.Scenes[wsScene] = &sim.Scene{ID: wsScene, OriginAt: now, Bound: sim.NewUnboundedBound(),
			Huddles: map[sim.HuddleID]struct{}{wsHuddle: {}}}
		sim.RebuildIndicesForTest(world)
	})
	return w, func() { cancel(); <-done }
}

// bookWrightJob has Ezekiel offer for the service (deposit 0 = full prepay) and
// Lewis accept, and returns the order id.
func bookWrightJob(t *testing.T, w *sim.World, item sim.ItemKind, amount, deposit int) sim.OrderID {
	t.Helper()
	at := time.Now().UTC()
	res, err := w.Send(sim.PayWithItem("ezekiel", "Lewis Walker", string(item), 1, amount, false, nil, nil, 0, 0, "", at,
		sim.PayWithItemOpts{Deposit: deposit}))
	if err != nil {
		t.Fatalf("PayWithItem %s: %v", item, err)
	}
	ledger := res.(sim.PayWithItemResult).LedgerID
	if _, err := w.Send(sim.AcceptPay("lewis", ledger, at)); err != nil {
		t.Fatalf("AcceptPay %s: %v", item, err)
	}
	return sim.OrderID(ledger)
}

// orderOf reads a copy of the order off the live world (nil when gone).
func orderOf(t *testing.T, w *sim.World, id sim.OrderID) *sim.Order {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		if o := world.Orders[id]; o != nil {
			return sim.CloneOrder(o), nil
		}
		return (*sim.Order)(nil), nil
	}})
	if err != nil {
		t.Fatalf("orderOf: %v", err)
	}
	return res.(*sim.Order)
}

func coinsOf(t *testing.T, w *sim.World, id sim.ActorID) int {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { return world.Actors[id].Coins, nil }})
	if err != nil {
		t.Fatalf("coinsOf: %v", err)
	}
	return res.(int)
}

func objectOf(t *testing.T, w *sim.World, id sim.VillageObjectID) sim.VillageObject {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { return *world.VillageObjects[id], nil }})
	if err != nil {
		t.Fatalf("objectOf: %v", err)
	}
	return res.(sim.VillageObject)
}

// standOutside puts Lewis on the Blacksmith's pin, outside; standInside puts him
// inside the structure, off the pin (so only "inside" can admit him).
func standOutside(t *testing.T, w *sim.World) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		a := world.Actors["lewis"]
		a.Pos = sim.WorldPos{X: 100, Y: 100}.Tile()
		a.InsideStructureID = ""
	})
}

func standInside(t *testing.T, w *sim.World) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		a := world.Actors["lewis"]
		a.Pos = sim.WorldPos{X: 500, Y: 500}.Tile()
		a.InsideStructureID = "stall"
	})
}

func giveLewis(t *testing.T, w *sim.World, kind sim.ItemKind, n int) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) { world.Actors["lewis"].Inventory[kind] = n })
}

func wantModelFacing(t *testing.T, err error, fragment string) {
	t.Helper()
	var mfe sim.ModelFacingError
	if err == nil || !errors.As(err, &mfe) || !strings.Contains(err.Error(), fragment) {
		t.Fatalf("err = %v, want a model-facing error containing %q", err, fragment)
	}
}

// A wright with no stone and no coin can take a job: the sale books an open
// order, charges the deposit, and resets nothing (the live Lewis Walker case).
func TestWrightSale_StonelessWrightBooksDepositOrder(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	before := time.Now().UTC()
	id := bookWrightJob(t, w, "equipment_service", 10, 4)

	o := orderOf(t, w, id)
	if o == nil || o.State != sim.OrderStateReady {
		t.Fatalf("order = %+v, want a Ready order", o)
	}
	if o.Deposit != 4 || sim.OrderBalanceDue(o) != 6 {
		t.Errorf("deposit %d / balance %d, want 4 / 6", o.Deposit, sim.OrderBalanceDue(o))
	}
	if got := coinsOf(t, w, "ezekiel"); got != 46 {
		t.Errorf("ezekiel coins = %d, want 46 (only the deposit taken)", got)
	}
	if got := coinsOf(t, w, "lewis"); got != 4 {
		t.Errorf("lewis coins = %d, want 4", got)
	}
	if got := objectOf(t, w, "stall").EquipmentUse; got != 150 {
		t.Errorf("equipment use = %d, want 150 (nothing done at the sale)", got)
	}
	want := before.Add(24 * time.Hour)
	if o.ExpiresAt.Before(want) || o.ExpiresAt.After(want.Add(time.Minute)) {
		t.Errorf("ExpiresAt = %v, want about %v (the 24-hour service window)", o.ExpiresAt, want)
	}
}

// A full prepay is an order too, for the repair as for equipment.
func TestWrightSale_FullPrepayRepairBooksOrder(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	o := orderOf(t, w, id)
	if o == nil || o.State != sim.OrderStateReady || o.Deposit != 0 || sim.OrderBalanceDue(o) != 0 {
		t.Fatalf("order = %+v, want a fully paid Ready order", o)
	}
	if got := coinsOf(t, w, "ezekiel"); got != 34 {
		t.Errorf("ezekiel coins = %d, want 34", got)
	}
	if got := objectOf(t, w, "stall").Wear; got != 200 {
		t.Errorf("wear = %d, want 200 (nothing done at the sale)", got)
	}
}

func TestWrightSale_Refusals(t *testing.T) {
	at := time.Now().UTC()
	offer := func(w *sim.World, item sim.ItemKind, payItems []sim.PayItemInput) error {
		amount := 10
		if payItems != nil {
			amount = 0
		}
		_, err := w.Send(sim.PayWithItem("ezekiel", "Lewis Walker", string(item), 1, amount, false, nil, payItems, 0, 0, "", at))
		return err
	}
	t.Run("goods in payment", func(t *testing.T) {
		w, done := buildWrightWorld(t)
		defer done()
		err := offer(w, "equipment_service", []sim.PayItemInput{{Item: "bread", Qty: 2}})
		if err == nil || !strings.Contains(err.Error(), "paid in coin") {
			t.Fatalf("err = %v, want the coins-only refusal", err)
		}
	})
	t.Run("an order already open", func(t *testing.T) {
		w, done := buildWrightWorld(t)
		defer done()
		bookWrightJob(t, w, "equipment_service", 10, 0)
		err := offer(w, "equipment_service", nil)
		if err == nil || !strings.Contains(err.Error(), "already paid") {
			t.Fatalf("err = %v, want the open-order refusal", err)
		}
		// The other service is a separate job and stays sellable.
		if err := offer(w, sim.BusinessRepairKind, nil); err != nil {
			t.Fatalf("a repair beside an open equipment order: %v", err)
		}
	})
	t.Run("nothing due", func(t *testing.T) {
		w, done := buildWrightWorld(t)
		defer done()
		mustSend(t, w, func(world *sim.World) {
			world.VillageObjects["stall"].EquipmentUse = 50
			world.VillageObjects["stall"].Wear = 100
		})
		if err := offer(w, "equipment_service", nil); err == nil || !strings.Contains(err.Error(), "isn't due") {
			t.Fatalf("equipment err = %v, want the not-due refusal", err)
		}
		if err := offer(w, sim.BusinessRepairKind, nil); err == nil || !strings.Contains(err.Error(), "isn't worn enough") {
			t.Fatalf("repair err = %v, want the not-worn refusal", err)
		}
	})
	t.Run("not the wright", func(t *testing.T) {
		w, done := buildWrightWorld(t)
		defer done()
		mustSend(t, w, func(world *sim.World) { world.VillageObjects["workshop"].Tags = []string{sim.TagBusiness} })
		if err := offer(w, "equipment_service", nil); err == nil || !strings.Contains(err.Error(), "not the keeper of a wright") {
			t.Fatalf("err = %v, want the not-a-wright refusal", err)
		}
	})
}

// A service order is work, not goods: deliver_order refuses it and says where
// the work is done.
func TestWrightOrder_DeliverOrderRefuses(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, "equipment_service", 10, 0)
	_, err := w.Send(sim.DeliverOrder("lewis", id, time.Now().UTC()))
	wantModelFacing(t, err, "go inside the Blacksmith")
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateReady {
		t.Errorf("order after a refused deliver_order = %+v, want still Ready", o)
	}
}

// Equipment service is done inside: refused from the pin, started inside, the
// stone drawn only when the job lands, the balance collected then.
func TestWrightJob_EquipmentServiceInside(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, "equipment_service", 10, 4)

	standOutside(t, w)
	giveLewis(t, w, sim.WhetstoneKind, 1)
	_, err := w.Send(sim.StartEquipmentService("lewis"))
	wantModelFacing(t, err, "go inside the business")

	standInside(t, w)
	giveLewis(t, w, sim.WhetstoneKind, 0)
	_, err = w.Send(sim.StartEquipmentService("lewis"))
	wantModelFacing(t, err, "takes 1 whetstone")

	giveLewis(t, w, sim.WhetstoneKind, 1)
	res, err := w.Send(sim.StartEquipmentService("lewis"))
	if err != nil {
		t.Fatalf("StartEquipmentService: %v", err)
	}
	if sr := res.(sim.SourceActivityStartResult); !sr.Started || sr.Kind != sim.SourceActivityService || sr.ObjectID != "stall" {
		t.Fatalf("start = %+v, want a service job at the Blacksmith", sr)
	}
	if got := inventoryOf(t, w, "lewis", sim.WhetstoneKind); got != 1 {
		t.Errorf("whetstones = %d at start, want 1 (drawn only when the job lands)", got)
	}
	// The job runs an hour: the 60-second sweep must not land it early.
	if n := completeAt(t, w, time.Now().UTC().Add(30*time.Minute)); n != 0 {
		t.Fatalf("completed %d at 30 minutes, want 0 (an hour-long job)", n)
	}
	if n := forceComplete2h(t, w); n != 1 {
		t.Fatalf("completed = %d, want 1", n)
	}
	if got := inventoryOf(t, w, "lewis", sim.WhetstoneKind); got != 0 {
		t.Errorf("whetstones = %d after the job, want 0", got)
	}
	if got := objectOf(t, w, "stall").EquipmentUse; got != 0 {
		t.Errorf("equipment use = %d after the job, want 0", got)
	}
	if got := coinsOf(t, w, "ezekiel"); got != 40 {
		t.Errorf("ezekiel coins = %d, want 40 (4 down, 6 at the end)", got)
	}
	if got := coinsOf(t, w, "lewis"); got != 10 {
		t.Errorf("lewis coins = %d, want 10", got)
	}
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateDelivered {
		t.Errorf("order = %+v, want it delivered", o)
	}
}

// Repair is done at the business — outside at its pin, or inside a walk-in
// the wright may enter (Jeff, 2026-12-02: the owner's own AtBusiness rule, so a
// move_to that walks him in does not strand the job). Away from the business it
// is refused, and the nails are drawn only when it lands.
func TestWrightJob_RepairAtBusiness(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	giveLewis(t, w, sim.NailItemKind, 7)
	conditions := businessConditions(t, w, "stall")

	// Away from the business: no job here.
	mustSend(t, w, func(world *sim.World) {
		a := world.Actors["lewis"]
		a.Pos = sim.WorldPos{X: 900, Y: 900}.Tile()
		a.InsideStructureID = ""
	})
	if _, err := w.Send(sim.StartRepair("lewis")); err == nil {
		t.Fatal("StartRepair away from the Blacksmith started; repair is on-site work")
	}

	// Inside the business: starts (then cancelled, so the outside case can run).
	standInside(t, w)
	if res, err := w.Send(sim.StartRepair("lewis")); err != nil {
		t.Fatalf("StartRepair inside: %v", err)
	} else if sr := res.(sim.SourceActivityStartResult); !sr.Started || sr.ObjectID != "stall" {
		t.Fatalf("start inside = %+v, want a repair at the Blacksmith", sr)
	}
	mustSend(t, w, func(world *sim.World) { world.Actors["lewis"].SourceActivity = nil })

	standOutside(t, w)
	res, err := w.Send(sim.StartRepair("lewis"))
	if err != nil {
		t.Fatalf("StartRepair outside: %v", err)
	}
	if sr := res.(sim.SourceActivityStartResult); !sr.Started || sr.Kind != sim.SourceActivityRepair || sr.ObjectID != "stall" {
		t.Fatalf("start = %+v, want a repair at the Blacksmith", sr)
	}
	if got := inventoryOf(t, w, "lewis", sim.NailItemKind); got != 7 {
		t.Errorf("nails = %d at start, want 7 (drawn only when the job lands)", got)
	}
	if n := forceComplete(t, w); n != 1 {
		t.Fatalf("completed = %d, want 1", n)
	}
	if got := inventoryOf(t, w, "lewis", sim.NailItemKind); got != 2 {
		t.Errorf("nails = %d after the job, want 2", got)
	}
	if got := objectOf(t, w, "stall").Wear; got != 0 {
		t.Errorf("wear = %d after the job, want 0", got)
	}
	if got := conditions(); len(got) != 1 || got[0] != "" {
		t.Errorf("announced conditions %q, want one: sound again", got)
	}
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateDelivered {
		t.Errorf("order = %+v, want it delivered", o)
	}
}

// LLM-1528: where the village has a sawmill the wright's repair takes boards too. He is
// told of them at the accept, cannot start without them, and both are drawn at the end.
func TestWrightJob_RepairTakesBoards(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	mustSend(t, w, func(world *sim.World) { world.Settings.StallBoardsPerRepair = 2 })
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 22, 0)
	giveLewis(t, w, sim.NailItemKind, 5)
	giveLewis(t, w, sim.BoardItemKind, 1)
	standOutside(t, w)
	mustSend(t, w, func(world *sim.World) {
		job, ok := sim.WrightJobTakenFor(world, "lewis", sim.LedgerID(id))
		if !ok || job.Need != 2 || job.Have != 1 || job.Noun != "board" || job.Takes != "5 nails and 2 board" {
			t.Errorf("job taken = %+v, %v; want 1 of 2 boards, and 5 nails", job, ok)
		}
	})
	_, err := w.Send(sim.StartRepair("lewis"))
	wantModelFacing(t, err, "the work takes 2 board and you have 1")

	giveLewis(t, w, sim.BoardItemKind, 3)
	if _, err := w.Send(sim.StartRepair("lewis")); err != nil {
		t.Fatalf("StartRepair with both: %v", err)
	}
	forceComplete(t, w)
	if nails, boards := inventoryOf(t, w, "lewis", sim.NailItemKind), inventoryOf(t, w, "lewis", sim.BoardItemKind); nails != 0 || boards != 1 {
		t.Errorf("%d nails and %d boards after the job, want 0 and 1", nails, boards)
	}
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateDelivered {
		t.Errorf("order = %+v, want it delivered", o)
	}
}

// A board that he parts with during the work: nothing lands and nothing is drawn, also
// not the nails, which he has.
func TestWrightJob_RepairLandsWithAllOrNothing(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	mustSend(t, w, func(world *sim.World) { world.Settings.StallBoardsPerRepair = 2 })
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 22, 0)
	giveLewis(t, w, sim.NailItemKind, 5)
	giveLewis(t, w, sim.BoardItemKind, 2)
	standOutside(t, w)
	if _, err := w.Send(sim.StartRepair("lewis")); err != nil {
		t.Fatalf("StartRepair: %v", err)
	}
	giveLewis(t, w, sim.BoardItemKind, 1)
	forceComplete(t, w)
	if nails, boards := inventoryOf(t, w, "lewis", sim.NailItemKind), inventoryOf(t, w, "lewis", sim.BoardItemKind); nails != 5 || boards != 1 {
		t.Errorf("%d nails and %d boards, want 5 and 1", nails, boards)
	}
	if got := objectOf(t, w, "stall").Wear; got != 200 {
		t.Errorf("wear = %d, want 200", got)
	}
	if o := orderOf(t, w, id); o == nil || o.State == sim.OrderStateDelivered || o.State == sim.OrderStateExpired {
		t.Errorf("order = %+v, want it open", o)
	}
}

// An owner whose business is badly worn mends it with nails alone: a village without a
// board to sell must not leave him stuck (LLM-446).
func TestOwnerRepair_TakesNoBoards(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	mustSend(t, w, func(world *sim.World) {
		world.Settings.StallBoardsPerRepair = 2
		world.VillageObjects["stall"].Wear = 300
		world.Actors["ezekiel"].Inventory[sim.NailItemKind] = 5
		world.Actors["ezekiel"].Pos = sim.WorldPos{X: 100, Y: 100}.Tile()
	})
	if _, err := w.Send(sim.StartRepair("ezekiel")); err != nil {
		t.Fatalf("owner StartRepair without a board: %v", err)
	}
	forceComplete(t, w)
	if got := objectOf(t, w, "stall").Wear; got != 0 {
		t.Errorf("wear = %d, want 0", got)
	}
}

// The balance is taken wherever the owner is, up to what he holds: a shortfall
// is the wright's loss, no debt, and the work still lands.
func TestWrightJob_BalanceShortfallNoDebt(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 6)
	mustSend(t, w, func(world *sim.World) {
		world.Actors["ezekiel"].Coins = 3
		world.Actors["ezekiel"].CurrentHuddleID = "" // away from the job
	})
	giveLewis(t, w, sim.NailItemKind, 5)
	standOutside(t, w)
	if _, err := w.Send(sim.StartRepair("lewis")); err != nil {
		t.Fatalf("StartRepair: %v", err)
	}
	forceComplete(t, w)
	if got := coinsOf(t, w, "ezekiel"); got != 0 {
		t.Errorf("ezekiel coins = %d, want 0 (paid what he had, never below)", got)
	}
	if got := coinsOf(t, w, "lewis"); got != 9 {
		t.Errorf("lewis coins = %d, want 9 (6 down + 3 of the 10 owed)", got)
	}
	if got := objectOf(t, w, "stall").Wear; got != 0 {
		t.Errorf("wear = %d, want 0 (the work lands either way)", got)
	}
	if o := orderOf(t, w, id); o != nil && o.State != sim.OrderStateDelivered {
		t.Errorf("order state = %s, want delivered", o.State)
	}
}

// A lapsed service deposit always goes back to the owner — never forfeit to the
// wright, though a service is "always held" to the forfeit rule.
func TestWrightOrder_LapseRefundsDeposit(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, "equipment_service", 10, 4)
	sink := withLapseSink(t, w)
	if _, err := w.Send(sim.EvaluateOrderSweep(time.Now().UTC().Add(25 * time.Hour))); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateExpired {
		t.Fatalf("order = %+v, want expired", o)
	}
	if got := coinsOf(t, w, "ezekiel"); got != 50 {
		t.Errorf("ezekiel coins = %d, want 50 (the deposit came back)", got)
	}
	if got := coinsOf(t, w, "lewis"); got != 0 {
		t.Errorf("lewis coins = %d, want 0", got)
	}
	// LLM-1101: the rows carry what the court's third-person line needs: the
	// role, the business as the lot, and the service marker.
	requireServiceLapseRows(t, sink, false)
}

// requireServiceLapseRows checks both parties' order_lapsed rows of a wright
// service lapse at the Blacksmith (lewis the wright, ezekiel the owner).
func requireServiceLapseRows(t *testing.T, sink *lapseSink, notNeeded bool) {
	t.Helper()
	for id, role := range map[sim.ActorID]string{"lewis": sim.OrderRoleSeller, "ezekiel": sim.OrderRoleBuyer} {
		rows := sink.lapsed(id)
		if len(rows) != 1 {
			t.Fatalf("%s order_lapsed rows = %+v, want one", id, rows)
		}
		p := rows[0].Payload
		if p["role"] != role || p["lot"] != "the Blacksmith" || p["service"] != true || p["not_needed"] != notNeeded {
			t.Errorf("%s payload role / lot / service / not_needed = %v / %v / %v / %v, want %s / the Blacksmith / true / %v",
				id, p["role"], p["lot"], p["service"], p["not_needed"], role, notNeeded)
		}
	}
}

// The sweep does not lapse an order while the wright is doing the job.
func TestWrightOrder_SweepSparesJobInFlight(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, "equipment_service", 10, 0)
	giveLewis(t, w, sim.WhetstoneKind, 1)
	standInside(t, w)
	if _, err := w.Send(sim.StartEquipmentService("lewis")); err != nil {
		t.Fatalf("StartEquipmentService: %v", err)
	}
	if _, err := w.Send(sim.EvaluateOrderSweep(time.Now().UTC().Add(25 * time.Hour))); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateReady {
		t.Fatalf("order = %+v, want still Ready under a job in flight", o)
	}
}

// The owner mends his degraded business himself (allowed past degrade): the
// wright's open repair order has no job left and closes with a full refund.
func TestWrightOrder_OwnerSelfRepairClosesOrder(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	sink := withLapseSink(t, w)
	mustSend(t, w, func(world *sim.World) {
		world.VillageObjects["stall"].Wear = 300 // degraded: the owner may mend it himself
		world.Actors["ezekiel"].Inventory[sim.NailItemKind] = 5
		world.Actors["ezekiel"].Pos = sim.WorldPos{X: 100, Y: 100}.Tile()
	})
	if _, err := w.Send(sim.StartRepair("ezekiel")); err != nil {
		t.Fatalf("owner StartRepair at degrade: %v", err)
	}
	forceComplete(t, w)
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateExpired {
		t.Fatalf("order = %+v, want closed (expired) once the job was gone", o)
	}
	if got := coinsOf(t, w, "ezekiel"); got != 50 {
		t.Errorf("ezekiel coins = %d, want 50 (the 16 came back)", got)
	}
	// LLM-1101: the work was no longer needed, and the rows say so.
	requireServiceLapseRows(t, sink, true)
}

// Decision 2: between the repair and degrade thresholds, with a wright in the
// village, the owner may not mend his business himself.
func TestOwnerRepair_ReservedForWright(t *testing.T) {
	ownerAtStall := func(t *testing.T, w *sim.World, wear int) {
		mustSend(t, w, func(world *sim.World) {
			world.VillageObjects["stall"].Wear = wear
			world.Actors["ezekiel"].Inventory[sim.NailItemKind] = 5
			world.Actors["ezekiel"].Pos = sim.WorldPos{X: 100, Y: 100}.Tile()
		})
	}
	t.Run("in the window with a wright: refused", func(t *testing.T) {
		w, done := buildWrightWorld(t)
		defer done()
		ownerAtStall(t, w, 200)
		_, err := w.Send(sim.StartRepair("ezekiel"))
		wantModelFacing(t, err, "the wright's trade")
		if got := inventoryOf(t, w, "ezekiel", sim.NailItemKind); got != 5 {
			t.Errorf("nails = %d, want 5 (a refused repair takes none)", got)
		}
	})
	t.Run("degraded: allowed", func(t *testing.T) {
		w, done := buildWrightWorld(t)
		defer done()
		ownerAtStall(t, w, 270)
		if _, err := w.Send(sim.StartRepair("ezekiel")); err != nil {
			t.Fatalf("owner repair at degrade: %v", err)
		}
	})
	t.Run("no wright in the village: allowed", func(t *testing.T) {
		w, done := buildWrightWorld(t)
		defer done()
		mustSend(t, w, func(world *sim.World) { world.VillageObjects["workshop"].Tags = []string{sim.TagBusiness} })
		ownerAtStall(t, w, 200)
		if _, err := w.Send(sim.StartRepair("ezekiel")); err != nil {
			t.Fatalf("owner repair with no wright: %v", err)
		}
	})
	t.Run("the wright's own workshop: allowed", func(t *testing.T) {
		w, done := buildWrightWorld(t)
		defer done()
		mustSend(t, w, func(world *sim.World) {
			world.VillageObjects["workshop"].Wear = 200
			world.Actors["lewis"].Inventory[sim.NailItemKind] = 5
			world.Actors["lewis"].Pos = sim.WorldPos{X: 900, Y: 900}.Tile()
		})
		if _, err := w.Send(sim.StartRepair("lewis")); err != nil {
			t.Fatalf("the wright mending his own workshop: %v", err)
		}
	})
}

// An open equipment order lets the wright go inside the owner's business; a
// repair order does not, and neither does no order.
func TestWrightJob_MembershipFollowsTheOrder(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	member := func() bool {
		res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			return sim.StructureMembershipAllowsForTest(world, world.Actors["lewis"], "stall", time.Now().UTC()), nil
		}})
		if err != nil {
			t.Fatalf("membership: %v", err)
		}
		return res.(bool)
	}
	if member() {
		t.Fatal("the wright is a member of the Blacksmith with no order")
	}
	bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	if member() {
		t.Fatal("a repair order let the wright inside; repair is outside work")
	}
	id := bookWrightJob(t, w, "equipment_service", 10, 0)
	if !member() {
		t.Fatal("an open equipment order did not let the wright inside")
	}
	if _, err := w.Send(sim.EvaluateOrderSweep(time.Now().UTC().Add(25 * time.Hour))); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateExpired {
		t.Fatalf("order = %+v, want expired", o)
	}
	if member() {
		t.Fatal("the wright stayed a member after the order closed")
	}
}

// completeAt runs the completion sweep at a given time.
func completeAt(t *testing.T, w *sim.World, at time.Time) int {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return sim.CompleteDueSourceActivities(world, at), nil
	}})
	if err != nil {
		t.Fatalf("completeAt: %v", err)
	}
	return res.(int)
}

// forceComplete2h lands windows up to two hours long (forceComplete covers one).
func forceComplete2h(t *testing.T, w *sim.World) int {
	t.Helper()
	return completeAt(t, w, time.Now().UTC().Add(2*time.Hour))
}

// TestWrightJobTakenFor — the accept that books a wright job is reported as
// the job, not a commission or a handover: the coin taken, the balance to come,
// the work and where, and what it takes against what he holds (LLM-1092).
func TestWrightJobTakenFor(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 6)
	giveLewis(t, w, sim.NailItemKind, 2)
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		job, ok := sim.WrightJobTakenFor(world, "lewis", sim.LedgerID(id))
		if !ok {
			return nil, fmt.Errorf("no job reported for order %d", id)
		}
		if _, isCommission := sim.CommissionTakenFor(world, "lewis", sim.LedgerID(id)); isCommission {
			return nil, fmt.Errorf("order %d also reads as a commission", id)
		}
		return job, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	job := res.(sim.WrightJobTaken)
	if job.Charged != 6 || job.BalanceDue != 10 || job.Need != 5 || job.Have != 2 || job.Noun != "nails" {
		t.Errorf("job = %+v, want charged 6, balance 10, need 5 nails, have 2", job)
	}
	if !strings.HasPrefix(job.Work, "mend ") {
		t.Errorf("job.Work = %q, want the repair phrase", job.Work)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		if _, ok := sim.WrightJobTakenFor(world, "ezekiel", sim.LedgerID(id)); ok {
			return nil, fmt.Errorf("the buyer is reported as the wright")
		}
		return nil, nil
	}}); err != nil {
		t.Error(err)
	}
}

// code_review round 1: deliver_order on a service order past its deadline (the
// sweep not yet run) lapses it with the refund rather than sending the wright
// off to do work the order no longer covers.
func TestWrightOrder_DeliverOrderAfterExpiryLapses(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, "equipment_service", 10, 0)
	_, err := w.Send(sim.DeliverOrder("lewis", id, time.Now().UTC().Add(25*time.Hour)))
	if err == nil || strings.Contains(err.Error(), "go inside") {
		t.Fatalf("deliver_order after expiry = %v, want the expiry refusal", err)
	}
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateExpired {
		t.Fatalf("order = %+v, want expired", o)
	}
	if got := coinsOf(t, w, "ezekiel"); got != 50 {
		t.Errorf("ezekiel coins = %d, want 50 (refunded)", got)
	}
}

// code_review round 1: a job whose order is past its deadline is not the job
// "repair" starts; a live order for the same business is taken instead, even
// when the stale one has the lower id.
func TestWrightJob_StaleOrderDoesNotTakeTheCall(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	stale := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	// Age the first order past its deadline without sweeping it, then book a
	// second one (the sale gate counts only Ready orders, so close the first's
	// gate by expiring it in place after the second is struck).
	mustSend(t, w, func(world *sim.World) {
		world.Orders[stale].State = sim.OrderStateExpired
	})
	live := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	mustSend(t, w, func(world *sim.World) {
		o := world.Orders[stale]
		o.State = sim.OrderStateReady
		o.ExpiresAt = time.Now().UTC().Add(-time.Minute)
	})
	if stale >= live {
		t.Fatalf("fixture: stale order %d must have the lower id than live %d", stale, live)
	}
	giveLewis(t, w, sim.NailItemKind, 5)
	standOutside(t, w)
	if _, err := w.Send(sim.StartRepair("lewis")); err != nil {
		t.Fatalf("StartRepair: %v", err)
	}
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.Actors["lewis"].SourceActivity.OrderID, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.(sim.OrderID); got != live {
		t.Errorf("job started on order %d, want the live order %d", got, live)
	}
}

// code_review round 1: standing where his own (sound) workshop's pin and a
// customer's business overlap, "repair" takes the paid job.
func TestWrightJob_RepairPrefersPaidJobOverSoundOwnWorkshop(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	giveLewis(t, w, sim.NailItemKind, 5)
	mustSend(t, w, func(world *sim.World) {
		// The workshop's pin on the Blacksmith's.
		world.VillageObjects["workshop"].Pos = sim.WorldPos{X: 100, Y: 100}
	})
	standOutside(t, w)
	if _, err := w.Send(sim.StartRepair("lewis")); err != nil {
		t.Fatalf("StartRepair: %v", err)
	}
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.Actors["lewis"].SourceActivity.OrderID, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.(sim.OrderID); got != id {
		t.Errorf("job order = %d, want %d (the paid repair)", got, id)
	}
}

// code_review round 2: deliver_order past the deadline does not expire an
// order the wright is mid-job on (the sweep's rule); the job then lands once.
func TestWrightOrder_DeliverOrderSparesJobInFlight(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	id := bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	giveLewis(t, w, sim.NailItemKind, 5)
	standOutside(t, w)
	if _, err := w.Send(sim.StartRepair("lewis")); err != nil {
		t.Fatalf("StartRepair: %v", err)
	}
	if _, err := w.Send(sim.DeliverOrder("lewis", id, time.Now().UTC().Add(25*time.Hour))); err == nil {
		t.Fatal("deliver_order on a service order succeeded")
	}
	if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateReady {
		t.Fatalf("order = %+v, want still Ready while the job runs", o)
	}
	if n := forceComplete(t, w); n != 1 {
		t.Fatalf("completed = %d, want 1", n)
	}
	if o := orderOf(t, w, id); o != nil && o.State != sim.OrderStateDelivered {
		t.Errorf("order = %+v, want delivered", o)
	}
}
