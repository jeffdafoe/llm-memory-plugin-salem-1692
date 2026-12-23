package sim

import (
	"sort"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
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
	takeStage(w, w.Actors[w.music.ActorID])
	for id, a := range w.Actors {
		if _, ok := a.Attributes[AttrFiddler]; ok && id != w.music.ActorID {
			leaveStage(w, a)
		}
	}
}

// takeStage: whoever plays walks to the room's stage (LLM-1213) and stays there
// until a meal, which they eat at a seat, or a task, which stops the music. With
// someone else on the stage, or no stage, they play from where they are.
func takeStage(w *World, a *Actor) {
	if stage := stageOf(w, a); stage != nil && (a.RoomSquare == nil || *a.RoomSquare != stage.Square) {
		walkInRoom(w, a, stage.Square)
	}
}

// leaveStage: a fiddler on the stage who is not playing walks back among the
// guests, once they are done eating or with a task and there is a place for them.
// A task that began on the stage is done there: nobody at one is moved. Looked at
// every pass, so it needs no memory of who played last. A hired hand is moved.
func leaveStage(w *World, a *Actor) {
	if stage := stageOf(w, a); stage != nil && a.RoomSquare != nil && *a.RoomSquare == stage.Square {
		if sq := pickRoomSquare(w, a, false); sq != nil {
			walkInRoom(w, a, *sq)
		}
	}
}

// stageOf is the stage in the room a is in, or nil: none there, or a is eating
// or busy and stays where they are.
func stageOf(w *World, a *Actor) *roomlayout.Station {
	if a == nil || handsBusy(a) {
		return nil
	}
	layout := actorRoomPlan(w, a)
	if layout == nil {
		return nil
	}
	return layout.StationFor(roomlayout.UseFiddle)
}

// handsBusy: a is eating or drinking, or at a timed task (LLM-1478: servicing the
// Tavern's coppers, stoking its fire), and has no hand free for a fiddle.
func handsBusy(a *Actor) bool {
	return eatingOrDrinking(a) || a.SourceActivity != nil
}

// musicNow is the playing fiddler, by id when there are several, so the answer
// does not flicker with the map order. One who is hired plays when the work is done
// (Jeff, 2026-12-23). That is not in handsBusy: a hired hand is free to move about
// the room, so they leave the stage when the work begins.
func musicNow(w *World, now time.Time) Music {
	if w.Phase != PhaseNight && w.party == nil {
		return Music{}
	}
	var players []ActorID
	for id, a := range w.Actors {
		if _, ok := a.Attributes[AttrFiddler]; ok && isAgentNPC(a) && !handsBusy(a) &&
			WorkerWorkingOffer(w.LaborLedger, id) == nil && inTavernRoom(w, a, now) {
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
