package sim

import (
	"sort"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// fiddle.go — LLM-1205. A villager who carries AttrFiddler plays the fiddle in
// the Tavern at night, while somebody else in the common room can hear it. The
// engine only says who is playing and where: each client plays the tune (muffled
// outside and upstairs), and the people in the room read it in their prompt.
//
// Nothing is stored: World.music is worked out again every familiar tick, so a
// restart finds the same player within a second or two. The fiddler walks to the
// room's place for it, and stops to eat.

// AttrFiddler is the presence-only attribute of a villager who plays the fiddle
// (migration LLM-1205 gives it to Lewis Walker).
const AttrFiddler = "fiddler"

// Music is who is playing and the building they play in; the zero value is
// silence.
type Music struct {
	ActorID     ActorID
	StructureID StructureID
}

// MusicChanged is emitted when the music starts, stops or changes hands.
type MusicChanged struct {
	EventBase
	Music Music
}

func (MusicChanged) isSimEvent() {}

// reconcileMusic works out who is playing now and tells the clients on a change.
// MUST be called from inside a Command.Fn.
func reconcileMusic(w *World, now time.Time) {
	if next := musicNow(w, now); next != w.music {
		w.music = next
		w.emit(&MusicChanged{Music: next})
	}
	walkToFiddle(w, w.Actors[w.music.ActorID])
}

// walkToFiddle: the fiddler goes to the room's place for playing, and plays from
// where they are while someone stands on it.
func walkToFiddle(w *World, a *Actor) {
	if a == nil {
		return
	}
	if layout := actorRoomPlan(w, a); layout != nil {
		if st := layout.StationFor(roomlayout.UseFiddle); st != nil && (a.RoomSquare == nil || *a.RoomSquare != st.Square) {
			walkInRoom(w, a, st.Square)
		}
	}
}

// musicNow is the playing fiddler, by id when there are several, so the answer
// does not flicker with the map order.
func musicNow(w *World, now time.Time) Music {
	if w.Phase != PhaseNight {
		return Music{}
	}
	var players []ActorID
	for id, a := range w.Actors {
		if _, ok := a.Attributes[AttrFiddler]; ok && isAgentNPC(a) && roomDriftIdle(a, a.InsideStructureID) && inTavernRoom(w, a, now) {
			players = append(players, id)
		}
	}
	sort.Slice(players, func(i, j int) bool { return players[i] < players[j] })
	for _, id := range players {
		at := w.Actors[id].InsideStructureID
		for other := range w.actorsByStructure[at] {
			b := w.Actors[other]
			if other != id && b != nil && (b.Kind == KindPC || isAgentNPC(b)) && inTavernRoom(w, b, now) {
				return Music{ActorID: id, StructureID: at}
			}
		}
	}
	return Music{}
}

// inTavernRoom reports whether a is up and about in a tavern's common room.
func inTavernRoom(w *World, a *Actor, now time.Time) bool {
	if a.InsideStructureID == "" || actorIsResting(a, now) || audienceRoomScope(w, a) != 0 {
		return false
	}
	o := w.VillageObjects[VillageObjectID(a.InsideStructureID)]
	return o != nil && o.HasTag(VisitorTagTavern)
}
