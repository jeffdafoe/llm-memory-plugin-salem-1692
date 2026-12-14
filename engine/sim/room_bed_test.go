package sim

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// room_bed_test.go — LLM-782. A home has its house type's plan: people inside
// get squares as in the Tavern; someone going to sleep takes a free bed and is
// drawn there; past the beds they sleep in the loft (no square); waking, they
// get up onto the floor. A lodger in a private room holds no bed.

const homeID StructureID = "home-cole"

// homeWorld: a world with one home placed as a Red House (Medium) — a bed and
// a straw pallet.
func homeWorld(actors ...*Actor) (*World, *[]Event) {
	w, events := squareWorld(actors...)
	w.Assets = map[AssetID]*Asset{"red-medium": {ID: "red-medium", Name: "Red House (Medium)"}}
	w.VillageObjects = map[VillageObjectID]*VillageObject{VillageObjectID(homeID): {ID: VillageObjectID(homeID), AssetID: "red-medium"}}
	// A home's common room, as the live seed gives every residence, and a
	// private one for the upstairs case.
	w.Structures = map[StructureID]*Structure{homeID: {ID: homeID, DisplayName: "Cole Residence", Rooms: []*Room{
		{ID: homeCommonRoom, Kind: RoomKindCommon}, {ID: homePrivateRoom, Kind: RoomKindPrivate}}}}
	return w, events
}

const (
	homeCommonRoom  RoomID = 10
	homePrivateRoom RoomID = 7
)

func bedSquares(plan *roomlayout.Layout) map[roomlayout.Square]bool {
	beds := map[roomlayout.Square]bool{}
	for _, st := range plan.Stations {
		for _, u := range st.Use {
			if u == roomlayout.UseSleep {
				beds[st.Square] = true
			}
		}
	}
	return beds
}

func TestHomeSleepersTakeBedsThenTheLoft(t *testing.T) {
	now := time.Date(2026, 10, 15, 2, 0, 0, 0, time.UTC)
	family := []*Actor{outdoors("silence", KindNPCStateful), outdoors("lewis", KindNPCStateful), outdoors("anne", KindNPCStateful)}
	w, events := homeWorld(family...)
	plan := roomPlan(w, homeID)
	if plan == nil || plan.Art != "home_red_medium" {
		t.Fatalf("the home resolves to %v, want the Red House (Medium) plan", plan)
	}
	beds := bedSquares(plan)
	if len(beds) != 2 {
		t.Fatalf("harness: the plan has %d beds, want 2", len(beds))
	}
	for _, a := range family {
		setActorInsideStructure(w, a, homeID)
		if a.RoomSquare == nil || beds[*a.RoomSquare] {
			t.Fatalf("%s awake at %v, want a square that is not a bed", a.ID, a.RoomSquare)
		}
	}

	// The first two to sleep take the two beds, and the frames say so.
	before := *family[0].RoomSquare
	held := map[roomlayout.Square]bool{}
	for _, a := range family[:2] {
		*events = nil
		if !executeNPCSleep(w, a, now) {
			t.Fatalf("%s did not go to sleep", a.ID)
		}
		if a.RoomSquare == nil || !beds[*a.RoomSquare] || held[*a.RoomSquare] {
			t.Fatalf("%s asleep at %v, want a free bed", a.ID, a.RoomSquare)
		}
		held[*a.RoomSquare] = true
		if !hasSquareChange(*events, a.ID, a.RoomSquare) {
			t.Errorf("no bed frame for %s: %#v", a.ID, *events)
		}
	}
	// The third finds both beds taken: the loft, no square.
	executeNPCSleep(w, family[2], now)
	if family[2].RoomSquare != nil {
		t.Errorf("the third sleeper holds %v, want none (the loft)", family[2].RoomSquare)
	}

	// While they sleep, someone takes the square they had.
	taker := outdoors("hope", KindNPCStateful)
	w.Actors[taker.ID] = taker
	w.outdoorActors[taker.ID] = struct{}{}
	setActorInsideStructure(w, taker, homeID)
	if taker.RoomSquare != nil && *taker.RoomSquare != before {
		if walkInRoom(w, taker, before) == nil {
			t.Fatalf("harness: %s could not take %v", taker.ID, before)
		}
	}
	if taker.RoomSquare == nil || *taker.RoomSquare != before {
		t.Fatalf("harness: %s at %v, want the sleeper's old %v", taker.ID, taker.RoomSquare, before)
	}

	// Waking, a sleeper gets up out of bed onto the floor — a square of their
	// own, not the one taken meanwhile.
	*events = nil
	wakeNPC(w, family[0], time.Now())
	if family[0].RoomSquare == nil || beds[*family[0].RoomSquare] {
		t.Errorf("woken onto %v, want the floor", family[0].RoomSquare)
	}
	if family[0].RoomSquare != nil && *family[0].RoomSquare == *taker.RoomSquare {
		t.Errorf("woken onto %v, which %s holds", *family[0].RoomSquare, taker.ID)
	}
	if !hasSquareChange(*events, family[0].ID, family[0].RoomSquare) {
		t.Errorf("no get-up frame: %#v", *events)
	}
	// The one from the loft comes down onto the floor too.
	wakeNPC(w, family[2], time.Now())
	if family[2].RoomSquare == nil || beds[*family[2].RoomSquare] {
		t.Errorf("down from the loft onto %v, want the floor", family[2].RoomSquare)
	}

	// Nobody awake is ever put on a bed, however full the room.
	for i := 0; i < 12; i++ {
		a := outdoors(ActorID("guest-"+string(rune('a'+i))), KindNPCStateful)
		w.Actors[a.ID] = a
		w.outdoorActors[a.ID] = struct{}{}
		setActorInsideStructure(w, a, homeID)
		if a.RoomSquare != nil && beds[*a.RoomSquare] {
			t.Fatalf("awake %s put on the bed %v", a.ID, *a.RoomSquare)
		}
	}
}

// Someone asleep in a private room (a lodger, a keeper in their quarters) is
// upstairs: no bed in the room below, even when one is free. Someone asleep
// with the common room as their room — every live villager asleep at home
// (LLM-782 live trigger: Trinity and Purity Fox, inside_room_id 10) — is in
// this room and takes a bed.
func TestPrivateRoomSleeperHoldsNoBed(t *testing.T) {
	a := outdoors("ruth", KindNPCStateful)
	w, _ := homeWorld(a)
	setActorInsideStructure(w, a, homeID)
	a.State = StateSleeping
	a.InsideRoomID = homePrivateRoom
	if sq := pickRoomSquare(w, a, false); sq != nil {
		t.Errorf("a sleeper in a private room got %v", *sq)
	}
	a.InsideRoomID = homeCommonRoom
	if sq := pickRoomSquare(w, a, false); sq == nil || !roomPlan(w, homeID).IsBed(*sq) {
		t.Errorf("a sleeper in the common room got %v, want a bed", sq)
	}
}

// After a restart, villagers asleep at home with the common room as their room
// are put in bed (the live seed shape).
func TestPlaceRoomSquaresOnLoadCommonRoomSleepers(t *testing.T) {
	trinity := &Actor{ID: "trinity", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom, State: StateSleeping}
	purity := &Actor{ID: "purity", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom, State: StateSleeping}
	w, _ := homeWorld(trinity, purity)
	w.actorsByStructure[homeID] = map[ActorID]struct{}{"trinity": {}, "purity": {}}
	w.placeRoomSquaresOnLoad()
	plan := roomPlan(w, homeID)
	for _, a := range []*Actor{trinity, purity} {
		if a.RoomSquare == nil || !plan.IsBed(*a.RoomSquare) {
			t.Errorf("%s asleep at %v after a restart, want a bed", a.ID, a.RoomSquare)
		}
	}
	if trinity.RoomSquare != nil && purity.RoomSquare != nil && *trinity.RoomSquare == *purity.RoomSquare {
		t.Error("two sleepers share a bed")
	}
}

func TestPlaceRoomSquaresOnLoadPutsSleepersInBed(t *testing.T) {
	sleeper := &Actor{ID: "anne", Kind: KindNPCStateful, InsideStructureID: homeID, State: StateSleeping}
	awake := &Actor{ID: "lewis", Kind: KindNPCStateful, InsideStructureID: homeID}
	w, _ := homeWorld(sleeper, awake)
	w.actorsByStructure[homeID] = map[ActorID]struct{}{"anne": {}, "lewis": {}}
	w.placeRoomSquaresOnLoad()
	beds := bedSquares(roomPlan(w, homeID))
	if sleeper.RoomSquare == nil || !beds[*sleeper.RoomSquare] {
		t.Errorf("after a restart the sleeper is at %v, want a bed", sleeper.RoomSquare)
	}
	if awake.RoomSquare == nil || beds[*awake.RoomSquare] {
		t.Errorf("after a restart the waker is at %v, want the floor", awake.RoomSquare)
	}
}

// LLM-1274: House West (Small)'s room (home_red_tiny) was mirrored, so a
// square saved before the deploy can mean the other thing after it. The
// old hearth square [1,3] is now the north bed and the old north bed [5,3]
// is now floor. At boot a resident saved standing at [1,3] must leave the
// bed, and a sleeper saved at [5,3] must be put in a bed.
func TestPlaceRoomSquaresOnLoadAfterMirroredRoom(t *testing.T) {
	oldHearth, oldBed := roomlayout.Square{X: 1, Y: 3}, roomlayout.Square{X: 5, Y: 3}
	awake := &Actor{ID: "abigail", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom, RoomSquare: &oldHearth}
	sleeper := &Actor{ID: "samuel", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom,
		State: StateSleeping, RoomSquare: &oldBed}
	w, _ := homeWorld(awake, sleeper)
	w.Assets = map[AssetID]*Asset{"house-west-small": {ID: "house-west-small", Name: "House West (Small)"}}
	w.VillageObjects[VillageObjectID(homeID)].AssetID = "house-west-small"
	w.actorsByStructure[homeID] = map[ActorID]struct{}{"abigail": {}, "samuel": {}}
	plan := roomPlan(w, homeID)
	if plan == nil || plan.Art != "home_red_tiny" || !plan.IsBed(oldHearth) || plan.IsBed(oldBed) || !plan.Walkable(oldBed) {
		t.Fatalf("plan %v: want home_red_tiny with a bed at %v and floor at %v", plan, oldHearth, oldBed)
	}
	w.placeRoomSquaresOnLoad()
	if awake.RoomSquare == nil || plan.IsBed(*awake.RoomSquare) || !plan.Walkable(*awake.RoomSquare) {
		t.Errorf("after a restart the resident awake is at %v, want the floor", awake.RoomSquare)
	}
	if sleeper.RoomSquare == nil || !plan.IsBed(*sleeper.RoomSquare) {
		t.Errorf("after a restart the sleeper is at %v, want a bed", sleeper.RoomSquare)
	}
}

// LLM-1278: the medium homes' room (home_red_medium) was mirrored so its
// hearth sits under House West (Medium)'s chimney at the east end. Squares
// saved before the deploy are read on the mirrored plan at boot: the old
// hearth square [1,3] is now the bed, the old bed [5,3] is now floor (the
// hearth), and the old pallet [0,4] is now wall. A resident saved standing at
// [1,3] must leave the bed; sleepers saved at [5,3] and [0,4] must be put in
// the two beds.
func TestPlaceRoomSquaresOnLoadAfterMirroredMediumRoom(t *testing.T) {
	oldHearth, oldBed, oldPallet := roomlayout.Square{X: 1, Y: 3}, roomlayout.Square{X: 5, Y: 3}, roomlayout.Square{X: 0, Y: 4}
	awake := &Actor{ID: "silence", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom, RoomSquare: &oldHearth}
	sleeper := &Actor{ID: "lewis", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom,
		State: StateSleeping, RoomSquare: &oldBed}
	pallet := &Actor{ID: "anne", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom,
		State: StateSleeping, RoomSquare: &oldPallet}
	w, _ := homeWorld(awake, sleeper, pallet)
	w.Assets = map[AssetID]*Asset{"house-west-medium": {ID: "house-west-medium", Name: "House West (Medium)"}}
	w.VillageObjects[VillageObjectID(homeID)].AssetID = "house-west-medium"
	w.actorsByStructure[homeID] = map[ActorID]struct{}{"silence": {}, "lewis": {}, "anne": {}}
	plan := roomPlan(w, homeID)
	if plan == nil || plan.Art != "home_red_medium" || !plan.IsBed(oldHearth) || plan.IsBed(oldBed) || !plan.Walkable(oldBed) ||
		plan.Walkable(oldPallet) || plan.IsBed(oldPallet) {
		t.Fatalf("plan %v: want home_red_medium with a bed at %v, floor at %v and wall at %v", plan, oldHearth, oldBed, oldPallet)
	}
	w.placeRoomSquaresOnLoad()
	if awake.RoomSquare == nil || plan.IsBed(*awake.RoomSquare) || !plan.Walkable(*awake.RoomSquare) {
		t.Errorf("after a restart the resident awake is at %v, want the floor", awake.RoomSquare)
	}
	for _, a := range []*Actor{sleeper, pallet} {
		if a.RoomSquare == nil || !plan.IsBed(*a.RoomSquare) {
			t.Errorf("after a restart the sleeper %s is at %v, want a bed", a.ID, a.RoomSquare)
		}
	}
	if sleeper.RoomSquare != nil && pallet.RoomSquare != nil && *sleeper.RoomSquare == *pallet.RoomSquare {
		t.Error("two sleepers share a bed")
	}
}

// LLM-1276: the Thorne Residence moved from the Blue House (Small) to House
// South (Small), so its room changed from home_blue_small (its plan removed
// since, LLM-1300) to home_red_small. Squares saved in the blue room are read
// on the red plan at boot: one still floor on both ([3,4]) is kept; one that
// was floor in blue but is wall in red ([0,6]) is replaced by a floor square;
// a sleeper saved in the blue north bed ([5,4], wall in red) is put in a red
// bed.
func TestPlaceRoomSquaresOnLoadAfterBlueToRedRoom(t *testing.T) {
	kept, walled, oldBed := roomlayout.Square{X: 3, Y: 4}, roomlayout.Square{X: 0, Y: 6}, roomlayout.Square{X: 5, Y: 4}
	stays := &Actor{ID: "grace", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom, RoomSquare: &kept}
	moves := &Actor{ID: "visitor", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom, RoomSquare: &walled}
	sleeper := &Actor{ID: "josiah", Kind: KindNPCStateful, InsideStructureID: homeID, InsideRoomID: homeCommonRoom,
		State: StateSleeping, RoomSquare: &oldBed}
	w, _ := homeWorld(stays, moves, sleeper)
	w.Assets = map[AssetID]*Asset{"house-south-small": {ID: "house-south-small", Name: "House South (Small)"}}
	w.VillageObjects[VillageObjectID(homeID)].AssetID = "house-south-small"
	w.actorsByStructure[homeID] = map[ActorID]struct{}{"grace": {}, "visitor": {}, "josiah": {}}
	plan := roomPlan(w, homeID)
	if plan == nil || plan.Art != "home_red_small" || !plan.Walkable(kept) || plan.IsBed(kept) || plan.Walkable(walled) || plan.Walkable(oldBed) {
		t.Fatalf("plan %v: want home_red_small with floor at %v and wall at %v and %v", plan, kept, walled, oldBed)
	}
	w.placeRoomSquaresOnLoad()
	if stays.RoomSquare == nil || *stays.RoomSquare != kept {
		t.Errorf("after a restart the resident saved on %v is at %v, want the same square", kept, stays.RoomSquare)
	}
	if moves.RoomSquare == nil || *moves.RoomSquare == walled || !plan.Walkable(*moves.RoomSquare) || plan.IsBed(*moves.RoomSquare) {
		t.Errorf("after a restart the one saved on %v (wall now) is at %v, want a floor square", walled, moves.RoomSquare)
	}
	if sleeper.RoomSquare == nil || !plan.IsBed(*sleeper.RoomSquare) {
		t.Errorf("after a restart the sleeper saved in the blue bed %v is at %v, want a red bed", oldBed, sleeper.RoomSquare)
	}
}

// The clients load each structure's plan: the Tavern its own, a home its house
// type's carrying the home's id and name. A structure with neither is left out.
func TestRoomPlansListsHomes(t *testing.T) {
	w, _ := homeWorld()
	w.Structures[squareTavern] = &Structure{ID: squareTavern, DisplayName: "Tavern"}
	w.Structures["well"] = &Structure{ID: "well", DisplayName: "Well"}
	snap := &Snapshot{Structures: w.Structures, VillageObjects: w.VillageObjects, Assets: w.Assets}
	plans := RoomPlans(snap)
	got := map[string]*roomlayout.Layout{}
	for _, p := range plans {
		got[p.StructureID] = p
	}
	if len(plans) != 2 || got[string(squareTavern)] == nil || got[string(homeID)] == nil {
		t.Fatalf("plans for %v, want the Tavern and the home", got)
	}
	home := got[string(homeID)]
	if home.Name != "Cole Residence" || home.Art != "home_red_medium" {
		t.Errorf("the home's plan is named %q with art %q", home.Name, home.Art)
	}
	// The shared plan itself is not changed by naming it for one home.
	if shared := roomlayout.Resolve("another-home", "Red House (Medium)"); shared.StructureID != "" || shared.Name == "Cole Residence" {
		t.Errorf("the shared plan was changed: %q %q", shared.StructureID, shared.Name)
	}
}

// LLM-1301: the Ironmaster's Cottage has a room of its own (home_ironmaster),
// one bed for its one man. Malcolm Reid in from the Bloomery stands on the
// floor; asleep at home, he is in the bed, and the frames say so.
func TestIronmasterSleepsInHisBed(t *testing.T) {
	now := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	malcolm := outdoors("malcolm", KindNPCStateful)
	w, events := homeWorld(malcolm)
	w.Assets = map[AssetID]*Asset{"ironmaster-cottage": {ID: "ironmaster-cottage", Name: "Ironmaster's Cottage"}}
	w.VillageObjects[VillageObjectID(homeID)].AssetID = "ironmaster-cottage"
	plan := roomPlan(w, homeID)
	if plan == nil || plan.Art != "home_ironmaster" {
		t.Fatalf("the cottage resolves to %v, want home_ironmaster", plan)
	}
	beds := bedSquares(plan)
	if len(beds) != 1 {
		t.Fatalf("harness: the cottage has %d beds, want 1", len(beds))
	}
	setActorInsideStructure(w, malcolm, homeID)
	if malcolm.RoomSquare == nil || beds[*malcolm.RoomSquare] || !plan.Walkable(*malcolm.RoomSquare) {
		t.Fatalf("Malcolm awake at %v, want a floor square (walkable, not the bed)", malcolm.RoomSquare)
	}
	*events = nil
	if !executeNPCSleep(w, malcolm, now) {
		t.Fatal("Malcolm did not go to sleep")
	}
	if malcolm.RoomSquare == nil || !beds[*malcolm.RoomSquare] {
		t.Fatalf("Malcolm asleep at %v, want the bed", malcolm.RoomSquare)
	}
	if !hasSquareChange(*events, malcolm.ID, malcolm.RoomSquare) {
		t.Errorf("no bed frame for Malcolm: %#v", *events)
	}
}
