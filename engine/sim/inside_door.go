package sim

import (
	"log"
	"sort"
	"time"
)

// inside_door.go — LLM-1244. Someone inside a structure stands on its door
// tile: the one tile of the footprint the walk grid leaves walkable
// (buildWalkGrid), and where every walk out starts (MoveActor's FindPath runs
// from actor.Pos). When the structure's door moves — a migration that changes
// the asset under a placement or its door offset, applied while the engine is
// down; an editor change to the door offset; the placement moved — the people
// inside kept the old door tile. That tile can now be inside the footprint and
// impassable, so no walk can start from it and they cannot leave (the Inn,
// 2026-12-06, LLM-1241: "no path from (129,130)").

// moveInsideActorsToDoors puts every actor attributed inside a structure, but
// not standing on its current door tile, onto that tile, and returns their ids
// (sorted). An actor inside a structure with no door (a stall), or whose
// structure has no placement, is left where it is: there is no door tile to
// put them on. An actor on a walk is left too: its path was planned from where
// it stood and the walk carries it out.
//
// Attribution does not change: the door tile is part of the same footprint, so
// the actor is still inside the same structure. announce sends ActorTeleported
// for each actor moved, so connected clients snap them (the npc_arrived frame);
// the boot pass runs before any client connects and passes false.
//
// MUST be called from inside a Command.Fn, or in the single-threaded boot window.
func moveInsideActorsToDoors(w *World, announce bool, now time.Time) []ActorID {
	var moved []ActorID
	for _, actor := range w.Actors {
		if actor == nil || actor.InsideStructureID == "" || actor.MoveIntent != nil {
			continue
		}
		door, ok := structureEntryTile(w, actor.InsideStructureID)
		if !ok || actor.Pos == door {
			continue
		}
		from := actor.Pos
		actor.Pos = door
		moved = append(moved, actor.ID)
		log.Printf("sim/inside_door: %s (%s) inside %q moved from (%d,%d) to its door tile (%d,%d)",
			actor.DisplayName, actor.ID, actor.InsideStructureID, from.X, from.Y, door.X, door.Y)
		if announce {
			w.emit(&ActorTeleported{
				ActorID:           actor.ID,
				FromPosition:      from,
				ToPosition:        door,
				InsideStructureID: actor.InsideStructureID,
				At:                now,
			})
		}
	}
	sort.Slice(moved, func(i, j int) bool { return moved[i] < moved[j] })
	return moved
}
