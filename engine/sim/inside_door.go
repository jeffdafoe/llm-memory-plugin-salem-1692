package sim

import (
	"log"
	"time"
)

// inside_door.go — LLM-1244. Someone inside a structure stands on its door
// tile: the one tile of the footprint the walk grid leaves walkable
// (buildWalkGrid), and where every walk out starts (MoveActor's FindPath runs
// from actor.Pos, and so does every locomotion step). When the structure's door
// moves — a migration that changes the asset under a placement or its door
// offset, applied while the engine is down; an editor change to the door
// offset; the placement moved — the people inside kept the old door tile. That
// tile can now be inside the footprint and impassable, so no walk can start
// from it and they cannot leave (the Inn, 2026-12-06, LLM-1241: "no path from
// (129,130)").
//
// A walk heading IN needs nothing: each locomotion step re-resolves its goal
// (resolvePathTarget) and plans again from where the walker stands, so it goes
// to the new door.

// moveInsideActorsToDoors puts every actor attributed inside one of the
// structures in scope (nil: every structure), but not standing on its current
// door tile, onto that tile. A walker too: the next locomotion step plans its
// walk again from the door. An actor inside a structure with no door (a stall),
// or whose structure has no placement, is left where it is: there is no door
// tile to put them on.
//
// Attribution does not change: the door tile is part of the same footprint, so
// the actor is still inside the same structure. announce sends ActorTeleported
// for each actor moved, so connected clients snap them (the npc_arrived frame);
// the boot pass runs before any client connects and passes false.
//
// MUST be called from inside a Command.Fn, or in the single-threaded boot window.
func moveInsideActorsToDoors(w *World, scope map[StructureID]bool, announce bool, now time.Time) {
	for _, actor := range w.Actors {
		if actor == nil || actor.InsideStructureID == "" {
			continue
		}
		if scope != nil && !scope[actor.InsideStructureID] {
			continue
		}
		door, ok := structureEntryTile(w, actor.InsideStructureID)
		if !ok || actor.Pos == door {
			continue
		}
		from := actor.Pos
		actor.Pos = door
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
}

// structuresOfAsset returns the structures whose placement uses asset id: the
// buildings an edit to that asset's door moves the door of.
func structuresOfAsset(w *World, id AssetID) map[StructureID]bool {
	out := map[StructureID]bool{}
	for vid, vobj := range w.VillageObjects {
		if vobj == nil || vobj.AssetID != id {
			continue
		}
		if _, ok := w.Structures[StructureID(vid)]; ok {
			out[StructureID(vid)] = true
		}
	}
	return out
}
