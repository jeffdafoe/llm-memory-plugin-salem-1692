package sim

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// room_store_test.go — LLM-1702. The Tavern's store room, behind the blanket on the stage:
// a player on the list goes in while somebody of the village is there; to anybody else, and
// at any other time, it is a shut store.

const storeRoom RoomID = 17

// storeWorld: the Tavern with its store room, two players downstairs and two villagers, with
// "ann" on the list.
func storeWorld(t *testing.T) *World {
	t.Helper()
	player := func(id ActorID) *Actor {
		a := outdoors(id, KindPC)
		a.LoginUsername = string(id)
		return a
	}
	w, _ := upstairsWorldAt(upTavern, player("ann"), player("ben"), outdoors("guest", KindNPCShared), outdoors("lewis", KindNPCShared))
	st := w.Structures[upTavern]
	st.Rooms = append(st.Rooms, &Room{ID: storeRoom, StructureID: upTavern, Kind: RoomKindStore, Name: "store"})
	w.Settings.TestGames = "tray:ann, night-watch:*"
	w.Huddles, w.actorsByHuddle = map[HuddleID]*Huddle{}, map[HuddleID]map[ActorID]struct{}{}
	for _, id := range []ActorID{"ann", "ben", "guest", "lewis"} {
		setActorInsideStructure(w, w.Actors[id], upTavern)
	}
	return w
}

func TestStoreOpensToAPlayerOnTheListWhileSomebodyIsThere(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	w := storeWorld(t)
	if _, err := goRoom(t, w, "ann", "store", now); refusedLine(err) != roomRefusedStore {
		t.Errorf("into the empty store: %v, want %q", err, roomRefusedStore)
	}

	setActorRoom(w, w.Actors["guest"], storeRoom)
	if _, err := goRoom(t, w, "ben", "store", now); refusedLine(err) != roomRefusedStore {
		t.Errorf("a player who is not on the list: %v, want %q", err, roomRefusedStore)
	}
	if canEnterRoom(w, w.Actors["lewis"], storeRoom, now) {
		t.Error("another villager may go in")
	}
	in, err := goRoom(t, w, "ann", "store", now)
	if err != nil {
		t.Fatalf("a player on the list: %v", err)
	}
	door := roomlayout.ForRoom(string(upTavern), "store").Door.Square
	if in.Room != "store" || in.Square == nil || *in.Square != door {
		t.Errorf("went to %q %v, want the store's way in %v", in.Room, in.Square, door)
	}
	if audienceRoomScope(w, w.Actors["ann"]) != storeRoom {
		t.Error("what is said in the store is heard in the Tavern")
	}

	// The villager goes: she can still walk out, but not back in. Her own being there, or
	// another player's, does not open it.
	setActorRoom(w, w.Actors["guest"], 0)
	if canEnterRoom(w, w.Actors["ann"], storeRoom, now) {
		t.Error("the store is open for the player who is in it alone")
	}
	out, err := goRoom(t, w, "ann", "common", now)
	if err != nil {
		t.Fatalf("out of the store: %v", err)
	}
	blanket := roomlayout.For(string(upTavern)).Way("store").Square
	if out.Room != "" || out.Square == nil || *out.Square != blanket {
		t.Errorf("came out at %q %v, want the blanket %v", out.Room, out.Square, blanket)
	}
}

// Nobody is put at the blanket, or wanders to it: whoever stands there is going through.
func TestNobodyIsPutAtTheBlanket(t *testing.T) {
	plan := roomlayout.For(string(upTavern))
	blanket := plan.Way("store").Square
	if !plan.SetAside(blanket) {
		t.Error("the blanket is not set aside")
	}
	taken := map[roomlayout.Square]bool{}
	for {
		s, ok := plan.Place(roomlayout.RoleGuest, "someone", taken)
		if !ok {
			break
		}
		if s == blanket {
			t.Fatalf("guest %d was put at the blanket", len(taken)+1)
		}
		taken[s] = true
	}
}
