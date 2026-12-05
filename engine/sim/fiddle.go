package sim

import (
	"sort"
	"time"
)

// fiddle.go — LLM-1205. A villager who carries AttrFiddler plays the fiddle in
// the Tavern at night (or at a party there, LLM-1214), while somebody else in the
// common room can hear it. The engine only says who is playing and where: each
// client plays the tune (muffled outside and upstairs), and the people in the room
// read it in their prompt.
//
// Nothing is stored: World.music is worked out again every familiar tick, so a
// restart finds the same player within a second or two.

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
}

// musicNow is the playing fiddler, by id when there are several, so the answer
// does not flicker with the map order.
func musicNow(w *World, now time.Time) Music {
	if w.Phase != PhaseNight && w.party == nil {
		return Music{}
	}
	var players []ActorID
	for id, a := range w.Actors {
		if _, ok := a.Attributes[AttrFiddler]; ok && isAgentNPC(a) && inTavernRoom(w, a, now) {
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
