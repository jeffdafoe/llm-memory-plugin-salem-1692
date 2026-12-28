package sim

import (
	"testing"
	"time"
)

// closed_business_test.go — ZBBS-HOME-353 capture subscriber. White-box (package
// sim) so it can reach the unexported helpers and drive handleClosedBusinessOnArrival
// directly. The inside-structure arrival path (FinalStructureID set) needs no
// loiter geometry; one case exercises the loiter-visit path with the standard
// loiterObj fixture.

func cbWorld() *World {
	return &World{
		Actors:         make(map[ActorID]*Actor),
		Structures:     make(map[StructureID]*Structure),
		VillageObjects: make(map[VillageObjectID]*VillageObject),
		Assets:         map[AssetID]*Asset{"a": {ID: "a"}},
	}
}

func cbAgent(id ActorID, work StructureID, inside StructureID) *Actor {
	return &Actor{ID: id, Kind: KindNPCStateful, WorkStructureID: work, InsideStructureID: inside}
}

func arrivedInside(id ActorID, structure StructureID, at time.Time) *ActorArrived {
	return &ActorArrived{ActorID: id, FinalStructureID: structure, At: at}
}

func TestClosedBusiness_RecordsWhenKeeperAbsent(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	w.Structures["farm"] = &Structure{ID: "farm", DisplayName: "Ellis Farm"}
	// The farm has a worker (so it's a business) — but the worker is elsewhere.
	w.Actors["dairyer"] = cbAgent("dairyer", "farm", "general_store")
	// John arrives INSIDE the farm; no keeper present → remembered shut.
	john := cbAgent("john", "tavern", "farm")
	w.Actors["john"] = john

	handleClosedBusinessOnArrival(w, arrivedInside("john", "farm", now))

	if _, ok := john.Observed.At(ObservedStateKey{StructureID: "farm", Condition: ObservedClosed}); !ok {
		t.Fatalf("expected john to remember Ellis Farm shut, got %v", john.Observed)
	}
}

func TestClosedBusiness_NoRecordWhenKeeperPresent(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	w.Structures["farm"] = &Structure{ID: "farm", DisplayName: "Ellis Farm"}
	// The dairyer IS inside the farm → keeper present → not shut.
	w.Actors["dairyer"] = cbAgent("dairyer", "farm", "farm")
	john := cbAgent("john", "tavern", "farm")
	w.Actors["john"] = john

	handleClosedBusinessOnArrival(w, arrivedInside("john", "farm", now))

	if john.Observed.Len() != 0 {
		t.Fatalf("keeper present → no shut memory, got %v", john.Observed)
	}
}

func TestClosedBusiness_KeeperPresentClearsStaleMemory(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	w.Structures["farm"] = &Structure{ID: "farm", DisplayName: "Ellis Farm"}
	w.Actors["dairyer"] = cbAgent("dairyer", "farm", "farm") // present this time
	john := cbAgent("john", "tavern", "farm")
	john.Observed = NewObservedStates(map[ObservedStateKey]time.Time{
		{StructureID: "farm", Condition: ObservedClosed}: now.Add(-time.Hour),
	}) // stale memory
	w.Actors["john"] = john

	handleClosedBusinessOnArrival(w, arrivedInside("john", "farm", now))

	if _, ok := john.Observed.At(ObservedStateKey{StructureID: "farm", Condition: ObservedClosed}); ok {
		t.Fatalf("re-observing the farm attended must clear the stale shut memory, got %v", john.Observed)
	}
}

// TestClosedBusiness_AbedKeeperRecordsShut — LLM-126. A keeper bedded down AT its
// own business (innkeepers sleep at the inn) does not count as tending: keeperPresentAt
// gates on awake, so an arrival finds the desk shut and records ObservedClosed. The
// capture half of teaching the decaying memory keeper AVAILABILITY, not just presence
// — without it an abed inn read "attended" and the memory recorded the opposite of reality.
func TestClosedBusiness_AbedKeeperRecordsShut(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	w.Structures["inn"] = &Structure{ID: "inn", DisplayName: "Hannah's Inn"}
	// The keeper is INSIDE the inn but asleep → not tending.
	keeper := cbAgent("hannah", "inn", "inn")
	keeper.State = StateSleeping
	w.Actors["hannah"] = keeper
	lodger := cbAgent("ezekiel", "blacksmith", "inn")
	w.Actors["ezekiel"] = lodger

	handleClosedBusinessOnArrival(w, arrivedInside("ezekiel", "inn", now))

	if _, ok := lodger.Observed.At(ObservedStateKey{StructureID: "inn", Condition: ObservedClosed}); !ok {
		t.Fatalf("an abed keeper at the inn must read shut, got %v", lodger.Observed)
	}
}

// TestClosedBusiness_RestingKeeperStaysPresent — LLM-126. Only StateSleeping
// disqualifies a keeper; a keeper on a brief break (StateResting — take_break or
// dwell-credit at the counter) still counts as tending, so the business reads open.
// Preserves the deliberate "brief break = open, just quiet" intent.
func TestClosedBusiness_RestingKeeperStaysPresent(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	w.Structures["tavern"] = &Structure{ID: "tavern", DisplayName: "The Tavern"}
	keeper := cbAgent("john", "tavern", "tavern")
	keeper.State = StateResting
	w.Actors["john"] = keeper
	patron := cbAgent("ezekiel", "blacksmith", "tavern")
	w.Actors["ezekiel"] = patron

	handleClosedBusinessOnArrival(w, arrivedInside("ezekiel", "tavern", now))

	if patron.Observed.Len() != 0 {
		t.Fatalf("a resting keeper still counts as present → no shut memory, got %v", patron.Observed)
	}
}

func TestClosedBusiness_OwnWorkplaceExcluded(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	w.Structures["tavern"] = &Structure{ID: "tavern", DisplayName: "Tavern"}
	john := cbAgent("john", "tavern", "tavern") // arriving at his OWN workplace
	w.Actors["john"] = john

	handleClosedBusinessOnArrival(w, arrivedInside("john", "tavern", now))

	if john.Observed.Len() != 0 {
		t.Fatalf("an actor never records its own workplace as shut, got %v", john.Observed)
	}
}

func TestClosedBusiness_NonBusinessIgnored(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	// A residence: a structure with NO worker → not a business → never "shut".
	w.Structures["cottage"] = &Structure{ID: "cottage", DisplayName: "A Cottage"}
	john := cbAgent("john", "tavern", "cottage")
	w.Actors["john"] = john

	handleClosedBusinessOnArrival(w, arrivedInside("john", "cottage", now))

	if john.Observed.Len() != 0 {
		t.Fatalf("a workerless residence is not a business, got %v", john.Observed)
	}
}

func TestClosedBusiness_NonAgentIgnored(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	w.Structures["farm"] = &Structure{ID: "farm", DisplayName: "Ellis Farm"}
	w.Actors["dairyer"] = cbAgent("dairyer", "farm", "general_store")
	pc := &Actor{ID: "pc", Kind: KindPC, InsideStructureID: "farm"}
	w.Actors["pc"] = pc

	handleClosedBusinessOnArrival(w, arrivedInside("pc", "farm", now))

	if pc.Observed.Len() != 0 {
		t.Fatalf("PCs don't accrue shut memory, got %v", pc.Observed)
	}
}

func TestClosedBusiness_StaleArrivalIgnored(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	w.Structures["farm"] = &Structure{ID: "farm", DisplayName: "Ellis Farm"}
	w.Actors["dairyer"] = cbAgent("dairyer", "farm", "general_store")
	// Event says farm, but john has already moved on (InsideStructureID != farm).
	john := cbAgent("john", "tavern", "tavern")
	w.Actors["john"] = john

	handleClosedBusinessOnArrival(w, arrivedInside("john", "farm", now))

	if john.Observed.Len() != 0 {
		t.Fatalf("a superseded arrival (current structure != event) must not record, got %v", john.Observed)
	}
}

// TestClosedBusiness_VisitPathResolvesViaLoiter covers the StructureVisit arrival
// (FinalStructureID empty, actor stands at the loiter slot outside). Structures
// share their id with their village_object placement, so the loiter-resolved
// object id is the structure id — the John-Ellis owner-only-farm path.
func TestClosedBusiness_VisitPathResolvesViaLoiter(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	at := WorldToTile(0, 0)
	x, y := 0, 0
	// Object "farm" placed so its loiter pin sits on the arrival tile.
	w.VillageObjects["farm"] = &VillageObject{
		ID: "farm", DisplayName: "Ellis Farm", AssetID: "a",
		Pos: WorldPos{X: 0, Y: 0}, LoiterOffsetX: &x, LoiterOffsetY: &y,
	}
	w.Structures["farm"] = &Structure{ID: "farm", DisplayName: "Ellis Farm"}
	w.Actors["dairyer"] = cbAgent("dairyer", "farm", "general_store") // worker elsewhere
	w.Actors["dairyer"].Pos = Position{X: 50, Y: 50}
	john := cbAgent("john", "tavern", "") // outdoors at the slot
	john.Pos = at
	w.Actors["john"] = john

	// Visit arrival: FinalStructureID empty, FinalPosition at the loiter slot.
	handleClosedBusinessOnArrival(w, &ActorArrived{ActorID: "john", FinalPosition: at, At: now})

	if _, ok := john.Observed.At(ObservedStateKey{StructureID: "farm", Condition: ObservedClosed}); !ok {
		t.Fatalf("visit to the keeperless farm (via loiter resolution) must record shut, got %v", john.Observed)
	}
}

// TestClosedBusiness_StaleVisitArrivalIgnored covers the visit-path event-
// freshness guard: a superseded StructureVisit arrival (empty FinalStructureID)
// must not record when the actor has since moved away from the arrival position.
func TestClosedBusiness_StaleVisitArrivalIgnored(t *testing.T) {
	w := cbWorld()
	now := time.Now()
	at := WorldToTile(0, 0)
	x, y := 0, 0
	w.VillageObjects["farm"] = &VillageObject{
		ID: "farm", DisplayName: "Ellis Farm", AssetID: "a",
		Pos: WorldPos{X: 0, Y: 0}, LoiterOffsetX: &x, LoiterOffsetY: &y,
	}
	w.Structures["farm"] = &Structure{ID: "farm", DisplayName: "Ellis Farm"}
	w.Actors["dairyer"] = cbAgent("dairyer", "farm", "general_store")
	// John has moved on: he's now at a different tile, not the farm loiter slot.
	john := cbAgent("john", "tavern", "")
	john.Pos = WorldToTile(500, 500)
	w.Actors["john"] = john

	// The stale event still carries the old farm-slot position.
	handleClosedBusinessOnArrival(w, &ActorArrived{ActorID: "john", FinalPosition: at, At: now})

	if john.Observed.Len() != 0 {
		t.Fatalf("a superseded visit arrival (actor moved away) must not record, got %v", john.Observed)
	}
}
