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

// reconcileDance changes the couples when their time is up, the music moves or
// it stops. It runs on the familiar tick, after the music is worked out.
// MUST be called from inside a Command.Fn.
func reconcileDance(w *World, now time.Time) {
	at := w.music.StructureID
	if at == w.dance.At && (at == "" || now.Before(w.dance.Until)) {
		return
	}
	danced := clearDanceFloor(w, w.dance.At)
	w.dance = danceTurn{At: at, Until: now.Add(danceLength)}
	if at != "" {
		fillDanceFloor(w, at, danced, now)
	}
}

// clearDanceFloor sends the dancers back among the guests, and returns them.
// One who is eating or at a task stays where they are.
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

// fillDanceFloor brings out couples, and leaves at least half the idle guests to
// watch. Those who have just danced go last.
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
	floor := roomPlan(w, at).Places(roomlayout.UseDance)
	couples := min(len(floor)/2, (len(idle)+2)/4)
	for i := range couples * 2 {
		walkInRoom(w, idle[i], floor[i])
	}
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
