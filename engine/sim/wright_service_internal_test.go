package sim

import (
	"testing"
	"time"
)

// wright_service_internal_test.go — LLM-1092. The pure rules behind the wright's
// services: who the village's wright is, when a repair is reserved for him, and
// that a hired hand is not woken to do work the wright owns.

func TestVillageWrightID(t *testing.T) {
	work := map[ActorID]StructureID{"lewis": "workshop", "joe": "mill"}
	workOf := func(id ActorID) (StructureID, bool) {
		s, ok := work[id]
		return s, ok
	}
	t.Run("the keeper of a wright workshop who works there", func(t *testing.T) {
		objects := map[VillageObjectID]*VillageObject{
			"workshop": {ID: "workshop", OwnerActorID: "lewis", Tags: []string{TagBusiness, TagWright}},
		}
		if got := VillageWrightID(objects, workOf); got != "lewis" {
			t.Fatalf("got %q, want lewis", got)
		}
	})
	t.Run("an owner who works elsewhere is no wright", func(t *testing.T) {
		objects := map[VillageObjectID]*VillageObject{
			"workshop": {ID: "workshop", OwnerActorID: "joe", Tags: []string{TagWright}},
		}
		if got := VillageWrightID(objects, workOf); got != "" {
			t.Fatalf("got %q, want none", got)
		}
	})
	t.Run("no wright tag, no wright", func(t *testing.T) {
		objects := map[VillageObjectID]*VillageObject{
			"workshop": {ID: "workshop", OwnerActorID: "lewis", Tags: []string{TagBusiness}},
		}
		if got := VillageWrightID(objects, workOf); got != "" {
			t.Fatalf("got %q, want none", got)
		}
	})
	t.Run("an unowned workshop, no wright", func(t *testing.T) {
		objects := map[VillageObjectID]*VillageObject{
			"workshop": {ID: "workshop", Tags: []string{TagWright}},
		}
		if got := VillageWrightID(objects, workOf); got != "" {
			t.Fatalf("got %q, want none", got)
		}
	})
}

// TestRepairReservedForWright tables decision 2: the owner may not mend between
// the repair and degrade thresholds while the village has a wright, except at
// the wright's own workshop.
func TestRepairReservedForWright(t *testing.T) {
	shop := func(wear int, tags ...string) *VillageObject {
		return &VillageObject{ID: "shop", OwnerActorID: "o", Tags: append([]string{TagBusiness}, tags...), Wear: wear}
	}
	rows := []struct {
		name   string
		stall  *VillageObject
		wright bool
		want   bool
	}{
		{"below repair", shop(179), true, false},
		{"at repair, wright present", shop(180), true, true},
		{"one below degrade", shop(269), true, true},
		{"at degrade: the owner may mend", shop(270), true, false},
		{"past degrade", shop(400), true, false},
		{"in the window, no wright", shop(200), false, false},
		{"the wright's own workshop", shop(200, TagWright), true, false},
		{"no business", nil, true, false},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			if got := RepairReservedForWright(r.stall, 180, 270, r.wright); got != r.want {
				t.Fatalf("got %v, want %v", got, r.want)
			}
		})
	}
}

// A hired hand is not woken to mend in the window the wright owns: the repair
// tool would refuse him.
func TestMaybeStampHiredRepairWarrant_SkipsWrightWindow(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	build := func(wear int, withWright bool) (*World, *Actor, *Actor) {
		employer := &Actor{ID: "prudence", Kind: KindNPCStateful}
		worker := &Actor{ID: "hand", Kind: KindNPCShared}
		lewis := &Actor{ID: "lewis", Kind: KindNPCShared, WorkStructureID: "workshop"}
		tags := []string{TagBusiness}
		if withWright {
			tags = append(tags, TagWright)
		}
		w := &World{
			Actors: map[ActorID]*Actor{"prudence": employer, "hand": worker, "lewis": lewis},
			VillageObjects: map[VillageObjectID]*VillageObject{
				"shop":     {ID: "shop", OwnerActorID: "prudence", Tags: []string{TagBusiness}, Wear: wear},
				"workshop": {ID: "workshop", OwnerActorID: "lewis", Tags: tags},
			},
			Settings: WorldSettings{StallWearRepairThreshold: 180, StallWearDegradeThreshold: 270},
		}
		return w, worker, employer
	}
	t.Run("in the window with a wright: not woken", func(t *testing.T) {
		w, worker, employer := build(200, true)
		maybeStampHiredRepairWarrant(w, worker, employer, now)
		if hasHiredRepairWarrant(worker.Warrants) {
			t.Fatalf("the hand was woken to mend work the wright owns; warrants=%+v", worker.Warrants)
		}
	})
	t.Run("degraded: woken", func(t *testing.T) {
		w, worker, employer := build(300, true)
		maybeStampHiredRepairWarrant(w, worker, employer, now)
		if !hasHiredRepairWarrant(worker.Warrants) {
			t.Fatalf("a degraded business must still wake the hand; warrants=%+v", worker.Warrants)
		}
	})
	t.Run("no wright: woken", func(t *testing.T) {
		w, worker, employer := build(200, false)
		maybeStampHiredRepairWarrant(w, worker, employer, now)
		if !hasHiredRepairWarrant(worker.Warrants) {
			t.Fatalf("with no wright the hand mends as before; warrants=%+v", worker.Warrants)
		}
	})
}

// TestWrightMaterialPerJob — equipment draws the whetstones per service; a repair
// draws the owner's nail count, defaulted when unset.
func TestWrightMaterialPerJob(t *testing.T) {
	eq := WrightService{Capability: CapabilityEquipmentService}
	rep := WrightService{Capability: CapabilityBusinessRepair}
	if got := WrightMaterialPerJob(eq, 5); got != WhetstonesPerService {
		t.Errorf("equipment = %d, want %d", got, WhetstonesPerService)
	}
	if got := WrightMaterialPerJob(rep, 7); got != 7 {
		t.Errorf("repair = %d, want 7", got)
	}
	if got := WrightMaterialPerJob(rep, 0); got != DefaultStallNailsPerRepair {
		t.Errorf("repair unset = %d, want the default %d", got, DefaultStallNailsPerRepair)
	}
}

// TestAccrueStallWear_NoOwnerWarrantInWrightWindow — LLM-1092: crossing the
// repair threshold no longer wakes the owner to mend while the village has a
// wright, because StartRepair refuses him there. With no wright, or when the
// crossing lands straight past degrade, the owner is woken as before.
func TestAccrueStallWear_NoOwnerWarrantInWrightWindow(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	addWright := func(w *World) {
		w.Actors["lewis"] = &Actor{ID: "lewis", Kind: KindNPCShared, WorkStructureID: "workshop"}
		w.VillageObjects["workshop"] = &VillageObject{ID: "workshop", OwnerActorID: "lewis", Tags: []string{TagBusiness, TagWright}}
	}
	t.Run("into the window with a wright: not woken", func(t *testing.T) {
		w, owner, stall := stallTestWorld(1, 180, 270, 175)
		addWright(w)
		accrueStallWear(w, owner, producerSale(10), now) // 175 -> 185
		if stall.Wear != 185 {
			t.Fatalf("Wear = %d, want 185", stall.Wear)
		}
		if hasStallRepairWarrant(owner) {
			t.Error("the owner was woken to mend work the wright owns")
		}
	})
	t.Run("into the window with no wright: woken", func(t *testing.T) {
		w, owner, _ := stallTestWorld(1, 180, 270, 175)
		accrueStallWear(w, owner, producerSale(10), now)
		if !hasStallRepairWarrant(owner) {
			t.Error("with no wright the owner mends as before and must be woken")
		}
	})
	t.Run("straight past degrade with a wright: woken", func(t *testing.T) {
		w, owner, _ := stallTestWorld(1, 180, 270, 175)
		addWright(w)
		accrueStallWear(w, owner, producerSale(100), now) // 175 -> 275, degraded: the owner may mend
		if !hasStallRepairWarrant(owner) {
			t.Error("a business that lands past degrade is the owner's to mend; he must be woken")
		}
	})
}

// TestWrightJobDoneNarration — the wright's completion beat names the job, the
// owner and what the balance came to, in the second person.
func TestWrightJobDoneNarration(t *testing.T) {
	equip := WrightService{Capability: CapabilityEquipmentService}
	repair := WrightService{Capability: CapabilityBusinessRepair}
	cases := []struct {
		name      string
		svc       WrightService
		due, paid int
		want      string
	}{
		{"repair, prepaid", repair, 0, 0, "You finish mending the Blacksmith for Ezekiel Crane; it is sound again."},
		{"equipment, balance paid", equip, 6, 6, "You finish servicing the equipment at the Blacksmith for Ezekiel Crane; it is in good order again. The 6 coins still owed came to you from Ezekiel Crane's purse."},
		{"repair, part of the balance", repair, 8, 3, "You finish mending the Blacksmith for Ezekiel Crane; it is sound again. Of the 8 coins still owed, Ezekiel Crane had only 3 to give."},
		{"repair, none of the balance", repair, 8, 0, "You finish mending the Blacksmith for Ezekiel Crane; it is sound again. Ezekiel Crane had none of the 8 coins still owed."},
	}
	for _, c := range cases {
		if got := wrightJobDoneNarration(c.svc, "Ezekiel Crane", "Blacksmith", c.due, c.paid); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// code_review round 1: one open order per SERVICE, not per catalog item — a
// second repair item conflicts with an open repair order, while an equipment
// order and a repair order coexist.
func TestOpenWrightOrderFor_ByCapability(t *testing.T) {
	w := &World{
		ItemKinds: map[ItemKind]*ItemKindDef{
			"equipment_service": {Name: "equipment_service", Capabilities: []string{"service", CapabilityEquipmentService}},
			BusinessRepairKind:  {Name: BusinessRepairKind, Capabilities: []string{"service", CapabilityBusinessRepair}},
			"patch_up":          {Name: "patch_up", Capabilities: []string{"service", CapabilityBusinessRepair}},
		},
		Orders: map[OrderID]*Order{
			7: {ID: 7, State: OrderStateReady, BuyerID: "ezekiel", SellerID: "lewis", Item: BusinessRepairKind},
		},
	}
	if openWrightOrderFor(w, "ezekiel", "patch_up") == nil {
		t.Error("a second repair item does not see the open repair order")
	}
	if openWrightOrderFor(w, "ezekiel", "equipment_service") != nil {
		t.Error("an equipment order is blocked by a repair order")
	}
}

// code_review round 1: with the owner's repair wake held back at the repair
// threshold (the wright's window), reaching degrade wakes him — from then on the
// mend is his own to do.
func TestAccrueStallWear_OwnerWokenAtDegradeAfterTheWrightsWindow(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	w, owner, _ := stallTestWorld(1, 180, 270, 175)
	w.Actors["lewis"] = &Actor{ID: "lewis", Kind: KindNPCShared, WorkStructureID: "workshop"}
	w.VillageObjects["workshop"] = &VillageObject{ID: "workshop", OwnerActorID: "lewis", Tags: []string{TagBusiness, TagWright}}
	accrueStallWear(w, owner, producerSale(10), now) // 175 -> 185: the wright's window, no wake
	if hasStallRepairWarrant(owner) {
		t.Fatal("woken at the repair threshold inside the wright's window")
	}
	accrueStallWear(w, owner, producerSale(90), now) // 185 -> 275: degraded, the owner's to mend
	if !hasStallRepairWarrant(owner) {
		t.Error("not woken at degrade, when the mend becomes the owner's own")
	}
}

// code_review round 2: the entry grant follows the seller's standing as the
// wright — a former keeper with a live order is not let in.
func TestWrightJobOrderAt_RequiresTheWright(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	w := &World{
		Actors: map[ActorID]*Actor{
			"lewis":   {ID: "lewis", WorkStructureID: "workshop"},
			"ezekiel": {ID: "ezekiel", WorkStructureID: "stall"},
		},
		VillageObjects: map[VillageObjectID]*VillageObject{
			"stall":    {ID: "stall", OwnerActorID: "ezekiel", Tags: []string{TagBusiness}, EquipmentUse: 150},
			"workshop": {ID: "workshop", OwnerActorID: "lewis", Tags: []string{TagBusiness, TagWright}},
		},
		ItemKinds: map[ItemKind]*ItemKindDef{
			"equipment_service": {Name: "equipment_service", Capabilities: []string{"service", CapabilityEquipmentService}},
		},
		Orders: map[OrderID]*Order{
			3: {ID: 3, State: OrderStateReady, BuyerID: "ezekiel", SellerID: "lewis", Item: "equipment_service",
				ExpiresAt: now.Add(time.Hour)},
		},
		Settings: WorldSettings{EquipmentServiceDueThreshold: 100},
	}
	if !wrightJobOrderAt(w, "lewis", "stall", now) {
		t.Fatal("the wright with a live order is not let in")
	}
	w.VillageObjects["workshop"].OwnerActorID = "someone-else"
	if wrightJobOrderAt(w, "lewis", "stall", now) {
		t.Error("a former keeper is still let in on his old order")
	}
}
