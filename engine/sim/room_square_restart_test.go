package sim

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// room_square_restart_test.go — LLM-1250. At boot everyone goes back to the
// square the checkpoint saved for them, with the work they were at there, when
// it is still theirs to hold; anyone else gets a fresh square as on entering.
// The Tavern's common room: door (14,6), keeper's place (17,5), keeper's way in
// (10,3), seats west (11,6) and east (13,6), the hearth (13,4) with the "pot"
// chore, and plain floor at (2,4).

// savedAt gives an actor the square, room and chore a checkpoint saved.
func savedAt(a *Actor, x, y int, room, chore string) *Actor {
	a.RoomSquare = &roomlayout.Square{X: x, Y: y}
	a.RoomSquareRoom = room
	a.RoomChore = chore
	return a
}

// loadWorldWith puts the actors inside the Tavern and runs the boot placement.
func loadWorldWith(actors ...*Actor) *World {
	w, _ := squareWorld(actors...)
	w.actorsByStructure[squareTavern] = map[ActorID]struct{}{}
	for _, a := range actors {
		if a.InsideStructureID == squareTavern {
			w.actorsByStructure[squareTavern][a.ID] = struct{}{}
		}
	}
	w.placeRoomSquaresOnLoad()
	return w
}

func inTavern(id ActorID, kind ActorKind) *Actor {
	return &Actor{ID: id, Kind: kind, InsideStructureID: squareTavern}
}

func wantSquare(t *testing.T, who string, a *Actor, x, y int) {
	t.Helper()
	if a.RoomSquare == nil || *a.RoomSquare != (roomlayout.Square{X: x, Y: y}) {
		t.Errorf("%s at %v, want (%d,%d)", who, a.RoomSquare, x, y)
	}
}

// A player on a seat, a guest on plain floor and the keeper at the pot all
// stay where they were. Each would get another square fresh: the player the
// door, the guest a station, the keeper their place.
func TestPlaceRoomSquaresOnLoadKeepsSavedSquares(t *testing.T) {
	keeper := savedAt(inTavern("zz-john", KindNPCStateful), 13, 4, "", "pot")
	keeper.WorkStructureID = squareTavern
	keeper.RoomChoreUntil = time.Now().Add(time.Minute)
	pc := savedAt(inTavern("zz-jeff", KindPC), 11, 6, "", "")
	guest := savedAt(inTavern("aa-silas", KindNPCStateful), 2, 4, "", "")
	loadWorldWith(keeper, pc, guest)

	wantSquare(t, "player", pc, 11, 6)
	wantSquare(t, "guest", guest, 2, 4)
	wantSquare(t, "keeper", keeper, 13, 4)
	if keeper.RoomChore != "pot" {
		t.Errorf("keeper's chore = %q, want pot", keeper.RoomChore)
	}
	// The time at the work is not saved: the first chore sweep picks new work.
	if !keeper.RoomChoreUntil.IsZero() {
		t.Errorf("keeper's RoomChoreUntil = %v, want zero", keeper.RoomChoreUntil)
	}
}

// The keeper's way in is open floor only for the keeper: saved there, the
// keeper keeps it (a guest's test, Walkable, would refuse it), and would
// otherwise go to their place.
func TestPlaceRoomSquaresOnLoadKeepsKeeperOnTheirWayIn(t *testing.T) {
	plan := roomlayout.For(string(squareTavern))
	way := plan.KeeperDoor.Square
	keeper := savedAt(inTavern("zz-john", KindNPCStateful), way.X, way.Y, "", "")
	keeper.WorkStructureID = squareTavern
	guest := savedAt(inTavern("aa-silas", KindNPCStateful), way.X, way.Y, "", "")
	loadWorldWith(keeper, guest)

	wantSquare(t, "keeper", keeper, way.X, way.Y)
	if guest.RoomSquare == nil || *guest.RoomSquare == way {
		t.Errorf("guest saved on the keeper's way in now at %v, want a square of their own", guest.RoomSquare)
	}
}

// A saved square that is no longer theirs to hold is dropped for a fresh one:
// a wall, the keeper's place for a guest, a square of another room, a chore no
// longer in the plan, a chore the plan moved to another square, a sleeper's
// square that is not a bed, and a bench between its sitters, which was plain
// floor before the furniture was pieces (LLM-1385).
func TestPlaceRoomSquaresOnLoadDropsSquaresNoLongerHeld(t *testing.T) {
	plan := roomlayout.For(string(squareTavern))
	keeper := savedAt(inTavern("zz-john", KindNPCStateful), 13, 4, "", "gone")
	keeper.WorkStructureID = squareTavern
	pc := savedAt(inTavern("zz-jeff", KindPC), 0, 0, "", "")
	onKeepersPlace := savedAt(inTavern("aa-silas", KindNPCStateful), 17, 5, "", "")
	otherRoom := savedAt(inTavern("aa-anne", KindNPCStateful), 2, 4, "hall", "")
	sleeper := savedAt(inTavern("aa-ruth", KindNPCStateful), 11, 6, "", "")
	sleeper.State = StateSleeping
	// The pot is still in the plan, but at (13,4): a release moved it (LLM-1260).
	movedChore := savedAt(inTavern("aa-ben", KindNPCStateful), 2, 4, "", "pot")
	onBench := savedAt(inTavern("aa-mary", KindNPCStateful), 4, 4, "", "")
	loadWorldWith(keeper, pc, onKeepersPlace, otherRoom, sleeper, movedChore, onBench)

	wantSquare(t, "keeper", keeper, plan.Keeper.Square.X, plan.Keeper.Square.Y)
	if keeper.RoomChore != "" {
		t.Errorf("keeper's chore = %q, want none", keeper.RoomChore)
	}
	wantSquare(t, "player", pc, plan.Door.Square.X, plan.Door.Square.Y)
	if onKeepersPlace.RoomSquare == nil || *onKeepersPlace.RoomSquare == plan.Keeper.Square {
		t.Errorf("guest saved on the keeper's place now at %v, want a square of their own", onKeepersPlace.RoomSquare)
	}
	if otherRoom.RoomSquare == nil || *otherRoom.RoomSquare == (roomlayout.Square{X: 2, Y: 4}) || otherRoom.RoomSquareRoom != "" {
		t.Errorf("guest saved in the hall now at %v in %q, want a fresh square of the common room", otherRoom.RoomSquare, otherRoom.RoomSquareRoom)
	}
	if onBench.RoomSquare == nil || *onBench.RoomSquare == (roomlayout.Square{X: 4, Y: 4}) {
		t.Errorf("guest saved on the far bench between its sitters now at %v, want a square of their own", onBench.RoomSquare)
	}
	if movedChore.RoomChore != "" {
		t.Errorf("guest saved stirring the pot at (2,4) still at chore %q, want none", movedChore.RoomChore)
	}
	// The Tavern's common room has no beds: a sleeper there is not drawn.
	if sleeper.RoomSquare != nil {
		t.Errorf("sleeper at %v, want none", sleeper.RoomSquare)
	}
}

// A square two people saved goes to the first in boot order, and a fresh
// square never takes one someone saved: the player with no square does not get
// the door another player was saved on.
func TestPlaceRoomSquaresOnLoadSavedSquareGoesToOne(t *testing.T) {
	plan := roomlayout.For(string(squareTavern))
	fresh := inTavern("aa-ann", KindPC)
	atDoor := savedAt(inTavern("zz-jeff", KindPC), plan.Door.Square.X, plan.Door.Square.Y, "", "")
	first := savedAt(inTavern("aa-silas", KindNPCStateful), 2, 4, "", "")
	second := savedAt(inTavern("bb-anne", KindNPCStateful), 2, 4, "", "")
	loadWorldWith(fresh, atDoor, first, second)

	wantSquare(t, "player saved at the door", atDoor, plan.Door.Square.X, plan.Door.Square.Y)
	if fresh.RoomSquare == nil || *fresh.RoomSquare == plan.Door.Square {
		t.Errorf("player with no saved square at %v, want a square other than the door", fresh.RoomSquare)
	}
	wantSquare(t, "first guest", first, 2, 4)
	if second.RoomSquare == nil || *second.RoomSquare == (roomlayout.Square{X: 2, Y: 4}) {
		t.Errorf("second guest at %v, want a square of their own", second.RoomSquare)
	}
}

// The checkpoint gets its own copy of the square: it writes it off the world
// goroutine.
func TestCloneActorCopiesRoomSquare(t *testing.T) {
	a := savedAt(inTavern("zz-jeff", KindPC), 11, 6, "", "")
	cp := CloneActor(a)
	if cp.RoomSquare == a.RoomSquare {
		t.Fatal("clone shares the live actor's RoomSquare pointer")
	}
	if *cp.RoomSquare != *a.RoomSquare {
		t.Errorf("clone square = %v, want %v", cp.RoomSquare, a.RoomSquare)
	}
}
