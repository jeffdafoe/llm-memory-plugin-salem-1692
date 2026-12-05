package sim

import (
	"math/rand/v2"
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// dance.go — LLM-1217. While the fiddle plays, idle guests come out on the
// Tavern's dance floor (the floor plan's "dance" places, two to a couple), and
// every so often other couples take their turn. The client draws whoever stands
// on such a place as dancing while the music plays, so a player who walks onto
// one dances too and nothing new is sent.

// danceLength is how long one set of couples keeps the floor.
const danceLength = 75 * time.Second

// danceTurn is the set on the floor now; the zero value is none. Nothing is
// stored: after a restart the next pass starts a new one.
type danceTurn struct {
	At    StructureID
	Until time.Time
}

// reconcileDance changes the couples when their time is up, or the music moves
// or stops. It runs on the familiar tick, after the music is worked out.
// MUST be called from inside a Command.Fn.
func reconcileDance(w *World, now time.Time) {
	at := w.music.StructureID
	if at != "" && at == w.dance.At && now.Before(w.dance.Until) || at == "" && w.dance.At == "" {
		return
	}
	danced := clearDanceFloor(w, w.dance.At)
	if at == "" {
		// Looked at again every pass until the floor is clear: a dancer may be
		// eating, or have nowhere to go.
		w.dance.Until = time.Time{}
		if !villagerOnDanceFloor(w, w.dance.At) {
			w.dance.At = ""
		}
		return
	}
	w.dance = danceTurn{At: at, Until: now.Add(danceLength)}
	fillDanceFloor(w, at, danced, now)
}

// clearDanceFloor sends the dancers back among the guests, and returns them.
// One who is eating or at a task, or has no free place to go, stays.
func clearDanceFloor(w *World, at StructureID) map[ActorID]bool {
	danced := map[ActorID]bool{}
	for id := range w.actorsByStructure[at] {
		a := w.Actors[id]
		if a == nil || !onDanceFloor(w, a) || !roomDriftIdle(a, at) {
			continue
		}
		danced[id] = true
		if sq := pickRoomSquare(w, a, false); sq != nil {
			walkInRoom(w, a, *sq)
		}
	}
	return danced
}

func villagerOnDanceFloor(w *World, at StructureID) bool {
	for id := range w.actorsByStructure[at] {
		if a := w.Actors[id]; a != nil && isAgentNPC(a) && onDanceFloor(w, a) {
			return true
		}
	}
	return false
}

// fillDanceFloor brings out a couple when two idle guests are in the room, and a
// second when six are. A player already on one of a couple's places gets a
// partner. Those who have just danced go last.
func fillDanceFloor(w *World, at StructureID, danced map[ActorID]bool, now time.Time) {
	var idle []*Actor
	for id := range w.actorsByStructure[at] {
		a := w.Actors[id]
		if a != nil && isAgentNPC(a) && id != w.music.ActorID && roomDriftIdle(a, at) && inTavernRoom(w, a, now) &&
			!playerSpokeWith(w, a, now) {
			idle = append(idle, a)
		}
	}
	rand.Shuffle(len(idle), func(i, j int) { idle[i], idle[j] = idle[j], idle[i] })
	slices.SortStableFunc(idle, func(a, b *Actor) int {
		switch {
		case danced[a.ID] == danced[b.ID]:
			return 0
		case danced[b.ID]:
			return -1
		}
		return 1
	})
	couples := 0
	if len(idle) >= 2 {
		couples = 1
	}
	if len(idle) >= 6 {
		couples = 2
	}
	floor := roomPlan(w, at).Places(roomlayout.UseDance)
	// The players' partners first, then couples on what is left of the floor.
	for _, partners := range []bool{true, false} {
		for i := 0; i+1 < len(floor); i += 2 {
			pair := floor[i : i+2]
			free := slices.DeleteFunc(slices.Clone(pair), func(sq roomlayout.Square) bool { return danceFloorHeld(w, at, sq) != nil })
			if len(idle) < len(free) {
				continue
			}
			if partners {
				if len(free) != 1 || !playerDancing(w, at, pair) {
					continue
				}
			} else if len(free) != 2 || couples == 0 {
				continue
			} else {
				couples--
			}
			for _, sq := range free {
				walkInRoom(w, idle[0], sq)
				idle = idle[1:]
			}
		}
	}
}

// danceFloorHeld is whoever in the building's common room has the square.
func danceFloorHeld(w *World, at StructureID, sq roomlayout.Square) *Actor {
	for id := range w.actorsByStructure[at] {
		if a := w.Actors[id]; a != nil && a.RoomSquareRoom == "" && a.RoomSquare != nil && *a.RoomSquare == sq {
			return a
		}
	}
	return nil
}

func playerDancing(w *World, at StructureID, pair []roomlayout.Square) bool {
	return slices.ContainsFunc(pair, func(sq roomlayout.Square) bool {
		a := danceFloorHeld(w, at, sq)
		return a != nil && a.Kind == KindPC
	})
}

// onDanceFloor reports whether a stands on one of the room's dance places.
func onDanceFloor(w *World, a *Actor) bool {
	layout := actorRoomPlan(w, a)
	return layout != nil && a.RoomSquare != nil && slices.Contains(layout.Places(roomlayout.UseDance), *a.RoomSquare)
}

// dancing reports whether a is on the floor while the fiddle plays there.
func dancing(w *World, a *Actor) bool {
	return w.music.StructureID != "" && a.InsideStructureID == w.music.StructureID && onDanceFloor(w, a)
}
