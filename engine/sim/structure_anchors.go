package sim

import (
	"hash/fnv"
	"log"
	"sort"
)

// structure_anchors.go — PR 4 structure-anchor layer.
//
// Carries v1's structure-anchor system (door / loiter pin / visitor
// slots) onto the v2 substrate. Reference for the v1 algorithms:
// shared/notes/codebase/salem/structure-lookups.
//
// SHARED-IDENTITY BRIDGE (option A, locked 2026-05-14). A building is
// represented by BOTH a Structure (interior rooms, the thing actors bind
// to via Inside/Home/WorkStructureID) AND a VillageObject (sprite
// placement, footprint, loiter offset, entry policy) that share the same
// UUID — i.e. for any building, its StructureID and VillageObjectID are
// the same string. The anchor data PR 4 needs (door offset, footprint,
// loiter offset) lives on the VillageObject and its Asset; it is NOT
// duplicated onto Structure. villageObjectForStructure crosses that
// bridge. v1 had a single village_object row per building, so this keeps
// one source of truth the same way v1 did.

// visitorSlotOffsets is the king's-move ring around a structure's loiter
// pin. An arriving visitor stands on one of these eight tiles; the pin
// tile itself is NOT a slot — it marks the gathering CENTRE. The order is
// fixed and load-bearing: pickVisitorSlot scans from a per-actor
// hash-derived start index through this slice in order, so changing the
// order changes which slot a given actor lands on.
var visitorSlotOffsets = [8]Position{
	{X: -1, Y: -1}, {X: 0, Y: -1}, {X: 1, Y: -1},
	{X: -1, Y: 0}, {X: 1, Y: 0},
	{X: -1, Y: 1}, {X: 0, Y: 1}, {X: 1, Y: 1},
}

// villageObjectForStructure resolves the shared-identity bridge: returns
// the VillageObject and its Asset for a building's StructureID. ok=false
// when no VillageObject shares the structure's ID, or its Asset is not in
// the catalog — callers treat that as "this structure has no usable
// placement" and fail the operation rather than guessing an anchor.
//
// MUST be called from inside a Command.Fn (reads w.VillageObjects,
// w.Assets). Unexported by design — see buildWalkGrid for the rationale.
func villageObjectForStructure(w *World, structureID StructureID) (*VillageObject, *Asset, bool) {
	vobj, ok := w.VillageObjects[VillageObjectID(structureID)]
	if !ok {
		return nil, nil, false
	}
	asset, ok := w.Assets[vobj.AssetID]
	if !ok {
		return nil, nil, false
	}
	return vobj, asset, true
}

// villageObjectForStructureOnly resolves the backing VillageObject for a
// structure WITHOUT validating the asset (ZBBS-WORK-342). Callers that
// only need the pixel anchor — e.g. derive the tile via
// vobj.Pos.Tile() for lodging placement (create_pc.go) or SceneBound
// origin (huddle_commands.go) — should use this rather than
// villageObjectForStructure, so an asset-catalog gap does not cascade
// into "PC spawned outdoors" or a wrong "no backing village object"
// error. Shared-Identity Bridge guarantees the VillageObject side, not
// the Asset side, so the asset gap is a meaningfully distinct substrate
// failure that the few asset-needing callers (footprint stamping, door
// resolution) should diagnose for themselves.
//
// MUST be called from inside a Command.Fn (reads w.VillageObjects).
// Unexported by design.
func villageObjectForStructureOnly(w *World, structureID StructureID) (*VillageObject, bool) {
	vobj, ok := w.VillageObjects[VillageObjectID(structureID)]
	if !ok {
		return nil, false
	}
	return vobj, true
}

// computeLoiterTile resolves a structure's loiter pin — the gathering
// CENTRE tile, not a stand-on tile. Resolution order matches v1's
// effectiveLoiterTile (engine/village_objects.go):
//
//  1. Per-instance loiter offset, when both axes are set on the
//     VillageObject (the editor sets them as a pair — a dragged pin).
//  2. Else the asset's door: one tile outside the footprint, straight out
//     from the door through the wall it opens on (doorLoiterTile).
//  3. Else (0, FootprintBottom + 2) — two tiles below the visible
//     footprint. A road obstacle (a fallen tree, the broken log) takes
//     (0, FootprintBottom) instead, the bottom row of the log itself
//     (LLM-1239). A walk ends on the first tile within a tile of the pin
//     (arrivedAtDestination), and the drawn axe reaches only about a
//     tile and a half, so a hand must stop on the row just below the
//     log, never a row further down. With the pin on the log, the ring
//     row above it and the pin's own row are footprint (unwalkable), and
//     the ring's walkable tiles are that one row. The site rule keeps it
//     open.
//
// Pure function (no world access) so a future v2 editor port can share
// the exact computation the engine uses — the green loiter pin the
// editor draws then lands precisely where the engine parks visitors.
//
// Precondition: vobj and asset must both be non-nil — the function
// dereferences both and intentionally does not guard against nil (a nil
// here is bad data, not a runtime condition; a silent zero-position
// fallback would hide it). Production callers reach it through
// villageObjectForStructure, which guarantees both are non-nil.
func computeLoiterTile(vobj *VillageObject, asset *Asset) Position {
	anchor := vobj.Pos.Tile()
	switch {
	case vobj.LoiterOffsetX != nil && vobj.LoiterOffsetY != nil:
		return Position{X: anchor.X + *vobj.LoiterOffsetX, Y: anchor.Y + *vobj.LoiterOffsetY}
	case asset.DoorOffsetX != nil && asset.DoorOffsetY != nil:
		return doorLoiterTile(anchor, asset)
	case vobj.IsRoadObstacle():
		return Position{X: anchor.X, Y: anchor.Y + asset.FootprintBottom}
	case vobj.IsRoadSign():
		// Around the post itself. Two tiles to the south would be off the land for a sign
		// at its southern edge (LLM-1545).
		return anchor
	default:
		return Position{X: anchor.X, Y: anchor.Y + asset.FootprintBottom + 2}
	}
}

// doorLoiterTile is the loiter pin of a building with a door and no
// per-instance offset: one tile outside the footprint, in line with the door,
// past the wall its corridor opens through (doorExitSide) — south of a front
// door, west of the Medium houses' side door, north of the Tiny houses' back
// door. A door already outside the footprint keeps the tile south of it. Every
// building's footprint takes the ground row below its drawn base, so a pin one
// tile south of the door itself sat inside the footprint and parked visitors
// in the doorway, counted as inside.
func doorLoiterTile(anchor Position, asset *Asset) Position {
	x, y := anchor.X+*asset.DoorOffsetX, anchor.Y+*asset.DoorOffsetY
	minX, maxX := anchor.X-asset.FootprintLeft, anchor.X+asset.FootprintRight
	minY, maxY := anchor.Y-asset.FootprintTop, anchor.Y+asset.FootprintBottom
	if x < minX || x > maxX || y < minY || y > maxY {
		return Position{X: x, Y: y + 1}
	}
	switch doorExitSide(x, y, minX, maxX, minY, maxY) {
	case "w":
		return Position{X: minX - 1, Y: y}
	case "e":
		return Position{X: maxX + 1, Y: y}
	case "n":
		return Position{X: x, Y: minY - 1}
	default:
		return Position{X: x, Y: maxY + 1}
	}
}

// footprintContains reports whether tile p lies in the placement's footprint
// rectangle — the one buildWalkGrid stamps and structureContainingTile
// attributes "inside" by.
func footprintContains(vobj *VillageObject, asset *Asset, p Position) bool {
	anchor := vobj.Pos.Tile()
	return p.X >= anchor.X-asset.FootprintLeft && p.X <= anchor.X+asset.FootprintRight &&
		p.Y >= anchor.Y-asset.FootprintTop && p.Y <= anchor.Y+asset.FootprintBottom
}

// EffectiveLoiterOffset returns the resolved loiter offset in TILE units
// relative to the object's anchor tile, applying the same per-instance →
// door-offset → footprint fallback as computeLoiterTile. This is the offset the
// object read DTO ships (effective_loiter_offset_x/y) and the
// object_loiter_offset_changed event carries, so the editor renders its loiter
// pin exactly where the engine parks visitors — single source of truth, no
// client-side reimplementation of the fallback formula (ZBBS-HOME-289).
//
// asset may be nil (a dangling asset_id): the full door/footprint fallback can't
// run, so it returns the per-instance override if present, else (0, 0). One bad
// asset reference must not break the objects read or the event.
//
// The nil-asset branch deliberately mirrors computeLoiterTile's BOTH-or-nothing
// gate (case 1 requires both axes set): a one-axis-only override is treated as
// "no override" — the same way the real resolver treats it — and resolves to the
// (0, 0) best-effort here rather than a per-axis blend. Honoring a partial
// override would diverge from where the engine actually parks visitors and break
// the single-source-of-truth invariant. (A partial override isn't reachable via
// the set-loiter-offset route, which enforces both-or-neither; it only arises
// from direct/loaded world state.)
func EffectiveLoiterOffset(vobj *VillageObject, asset *Asset) (int, int) {
	if asset == nil {
		if vobj.LoiterOffsetX != nil && vobj.LoiterOffsetY != nil {
			return *vobj.LoiterOffsetX, *vobj.LoiterOffsetY
		}
		return 0, 0
	}
	pin := computeLoiterTile(vobj, asset)
	anchor := vobj.Pos.Tile()
	return pin.X - anchor.X, pin.Y - anchor.Y
}

// effectiveLoiterTile resolves the loiter pin for a building by its
// StructureID, crossing the shared-identity bridge. ok=false when the
// structure has no VillageObject placement (see villageObjectForStructure).
//
// MUST be called from inside a Command.Fn. Unexported by design.
func effectiveLoiterTile(w *World, structureID StructureID) (Position, bool) {
	vobj, asset, ok := villageObjectForStructure(w, structureID)
	if !ok {
		return Position{}, false
	}
	return computeLoiterTile(vobj, asset), true
}

// assetHasDoor reports whether an asset declares a usable door — BOTH door
// offsets set. The single door/doorless rule, shared so structureEntryTile
// (returns ok=false without a door) and ActorAtWorkpost (counts loiter proximity
// as at-post only WITHOUT one) can't drift on what "has a door" means. A partial /
// malformed asset with only one offset set is treated as doorless, matching
// structureEntryTile's original `DoorOffsetX == nil || DoorOffsetY == nil` rule.
func assetHasDoor(asset *Asset) bool {
	return asset != nil && asset.DoorOffsetX != nil && asset.DoorOffsetY != nil
}

// ActorAtWorkpost reports whether an actor standing at (insideStructureID, pos)
// is physically at workStructureID's work post: INSIDE it for a building with a
// door, or at its loiter pin for a doorless market stall (whose staff pin IS the
// post — there is no interior to enter). Empty workStructureID (a workless
// employer) is never a post.
//
// Pure over its map inputs so the live world (w.VillageObjects, w.Assets, from
// inside a Command.Fn) and the published snapshot (snap.VillageObjects,
// snap.Assets) call the SAME "at post" definition — mirrors the
// ResolveLoiteringObject dual-caller pattern. This shared definition is
// load-bearing for LLM-268: the laboring off-post move_to gate + return cue are
// computed snapshot-side in perception, while the return-to-post backstop that
// wakes a marooned worker is computed world-side; they must not disagree on what
// counts as at-post, or the backstop would wake a worker whose move_to is still
// stripped (a wasted tick), or vice versa. The world-side actorAtWorkpost
// delegates here so there is one implementation.
func ActorAtWorkpost(objects map[VillageObjectID]*VillageObject, assets map[AssetID]*Asset, insideStructureID StructureID, pos TilePos, workStructureID StructureID) bool {
	if workStructureID == "" {
		return false
	}
	if insideStructureID == workStructureID {
		return true
	}
	vobj, ok := objects[VillageObjectID(workStructureID)]
	if !ok || vobj == nil {
		return false
	}
	asset, ok := assets[vobj.AssetID]
	if !ok || asset == nil {
		return false
	}
	// A structure WITH a door must be entered — loitering at the door is not
	// at-post. Only a doorless stall counts loiter proximity as at-post.
	if assetHasDoor(asset) {
		return false
	}
	return pos.Chebyshev(computeLoiterTile(vobj, asset)) <= LoiterAttributionTiles
}

// ActorAtObjectPin reports whether an actor standing at pos is AT the village
// object objID — within LoiterAttributionTiles of that object's OWN loiter pin
// (computeLoiterTile: per-instance override, else door offset, else footprint
// fallback). Object-keyed and direct: it asks about the one place named, and no
// neighbour can answer for it.
//
// Use this whenever you know WHICH place you mean. Reach for ResolveLoiteringObject
// only for the inverse question — "which place is he at?" — where nothing is named
// and the nearest candidate wins. Answering a known-place question with the
// nearest-scan lets a closer neighbour shadow the place actually asked about.
//
// The distinction that makes this necessary (LLM-550): a caller holding a place id
// may also hold a TILE it associates with that place — a pathing goal, a cached
// destination — and comparing against that tile is not the same question. Route
// stops carry a WalkTo chosen for being *walkable*, which sits off the object's
// anchor whenever the anchor itself is not; a constable stood squarely at the PW
// Apothecary read as 2 tiles from the route's tile and his round could never
// finish. The object's own pin is the only tile that means "this place".
//
// Pure over its map inputs so the live world and the published snapshot share one
// definition — the ResolveLoiteringObject / ActorAtWorkpost dual-caller pattern.
//
// Deliberately says nothing about interiors. A door-backed building is entered,
// and whether standing at its door counts is the CALLER's question, not this
// one's — see the note on ActorAtWorkpost, which answers no for a workpost, and
// actorPostureAtStructure, which answers yes for mere presence. Those two
// genuinely differ and are not reconciled here.
func ActorAtObjectPin(objects map[VillageObjectID]*VillageObject, assets map[AssetID]*Asset, pos TilePos, objID VillageObjectID) bool {
	pin, ok := ObjectLoiterPin(objects, assets, objID)
	return ok && pos.Chebyshev(pin) <= LoiterAttributionTiles
}

// ObjectLoiterPin returns the tile that IS the place, for village object objID —
// the one tile that means "here" for anything standing about outside it, and the
// centre pickVisitorSlot rings when parking an arrival. ok=false when the object or
// its asset is missing.
//
// Exported because a place's own tile is a value worth reading, not an implementation
// detail (LLM-550). It is what the umbilical stop DTO ships beside `walk_to`, and the
// gap between those two numbers is what made a live bug legible: a route's WalkTo is
// merely a walkable tile NEAR the object, and when the two differ by more than
// LoiterAttributionTiles anything comparing against WalkTo stops recognising the
// place. Being able to read both side by side turns that from an inference into a
// glance.
func ObjectLoiterPin(objects map[VillageObjectID]*VillageObject, assets map[AssetID]*Asset, objID VillageObjectID) (Position, bool) {
	if objID == "" {
		return Position{}, false
	}
	vobj, ok := objects[objID]
	if !ok || vobj == nil {
		return Position{}, false
	}
	asset, ok := assets[vobj.AssetID]
	if !ok || asset == nil {
		return Position{}, false
	}
	return computeLoiterTile(vobj, asset), true
}

// effectiveObjectLoiterTile resolves the loiter pin for a bare village object
// by its VillageObjectID — the object-keyed sibling of effectiveLoiterTile. A
// bare named prop (a well, a shade tree) has no Structure entry, so it resolves
// the pin directly via computeLoiterTile rather than crossing the structure
// bridge. ok=false when the object or its asset is missing from the world.
//
// MUST be called from inside a Command.Fn. Unexported by design.
func effectiveObjectLoiterTile(w *World, objID VillageObjectID) (Position, bool) {
	vobj, ok := w.VillageObjects[objID]
	if !ok || vobj == nil {
		return Position{}, false
	}
	asset, ok := w.Assets[vobj.AssetID]
	if !ok || asset == nil {
		return Position{}, false
	}
	return computeLoiterTile(vobj, asset), true
}

// ResolveMoveTargetTile returns the goal tile an actor's current MoveIntent
// is walking toward, resolved grid-free for operator introspection (the
// umbilical /agent view). Best-effort by destination kind:
//
//   - Position       → the exact target tile.
//   - StructureEnter → the door tile (structureEntryTile).
//   - StructureVisit → the loiter pin (effectiveLoiterTile) — the CENTRE the
//     eight visitor slots ring. The exact slot needs a live WalkGrid; the pin
//     is enough to show where the actor is headed and whether the target is
//     off-grid (the locomotion-debug use case this exists for).
//   - ObjectVisit → the object's loiter pin (effectiveObjectLoiterTile) — the
//     object-keyed analogue of the StructureVisit case for a bare prop.
//
// ok=false when the actor has no MoveIntent, or a structure target has no
// resolvable placement / door. MUST be called from inside a Command.Fn (the
// structure resolvers read w.VillageObjects / w.Assets).
func ResolveMoveTargetTile(w *World, a *Actor) (TilePos, bool) {
	if a == nil || a.MoveIntent == nil {
		return TilePos{}, false
	}
	dest := a.MoveIntent.Destination
	switch dest.Kind {
	case MoveDestinationPosition, MoveDestinationCart:
		if dest.Position == nil {
			return TilePos{}, false
		}
		return *dest.Position, true
	case MoveDestinationStructureEnter:
		if dest.StructureID == nil {
			return TilePos{}, false
		}
		return structureEntryTile(w, *dest.StructureID)
	case MoveDestinationStructureVisit:
		if dest.StructureID == nil {
			return TilePos{}, false
		}
		return effectiveLoiterTile(w, *dest.StructureID)
	case MoveDestinationObjectVisit:
		if dest.ObjectID == nil {
			return TilePos{}, false
		}
		return effectiveObjectLoiterTile(w, *dest.ObjectID)
	default:
		return TilePos{}, false
	}
}

// Loiter-attribution tolerances, in king's-move (Chebyshev) tiles. Ported
// from v1's two reverse-lookup callers, which shared the loiter-pin formula
// but used different radii:
//   - LoiterAttributionTiles (1): v1 resolveLoiteringStructure — "standing
//     AT" a pin (object-refresh arrival, dwell still-here, the NPC "you are
//     at X" perception line). Chebyshev <= 1 = the pin tile or its 8
//     king's-move visitor slots — the exact inverse of pickVisitorSlot.
//   - AudienceScopeTiles (2): v1 actorStructureScope outdoor audience scope —
//     its 64px ring (= 2 tiles) for the conversational/talk-panel scope a
//     loitering PC hears.
const (
	LoiterAttributionTiles = 1
	AudienceScopeTiles     = 2
	// OutdoorEarshotTiles (ZBBS-HOME-437) is the Chebyshev radius within
	// which open-ground speech reaches a bystanding PC. Matches the client's
	// OUTDOOR_SPEECH_RANGE filter and httpapi's outdoor roster radius
	// (pcOutdoorRosterTiles references this) so "near enough to hear" agrees
	// across the speech audience, the talk roster, and the client.
	OutdoorEarshotTiles = 6
)

// ResolveLoiteringObject returns the id of the NAMED village object whose
// loiter pin (computeLoiterTile) is closest to actorTile within maxCheb
// king's-move tiles, or ("", false) when none qualifies. This is the v2 port
// of v1's resolveLoiteringStructure (engine/village_objects.go:184) — the
// inverse of pickVisitorSlot: given the tile an actor occupies, identify which
// loiter pin owns it.
//
// "Named" (DisplayName != "") mirrors v1's `display_name IS NOT NULL` filter,
// so it matches any named building OR prop a visitor can stand at (a well, a
// shade oak) — NOT only Structure-bridged buildings. An object whose asset_id
// doesn't resolve in the catalog is skipped (v1 JOINed asset, so an
// unresolvable asset never matched).
//
// Ties (equal Chebyshev distance) break by the smallest VillageObjectID so the
// result is deterministic regardless of the map's random iteration order (v1's
// `ORDER BY chebyshev_dist LIMIT 1` left exact ties to Postgres; v2 pins it).
//
// Pure over its inputs so both the live world (pass w.VillageObjects, w.Assets
// from inside a Command.Fn) and the published snapshot (snap.VillageObjects +
// the reference asset catalog) can call it — the read surface (pc/me audience
// scope) reads the snapshot; the in-engine consumers (object-refresh, dwell,
// NPC-route arrival) read the live world.
func ResolveLoiteringObject(objects map[VillageObjectID]*VillageObject, assets map[AssetID]*Asset, actorTile TilePos, maxCheb int) (VillageObjectID, bool) {
	var bestID VillageObjectID
	bestDist := 0
	found := false
	for id, vobj := range objects {
		if !vobj.Attributable() {
			continue
		}
		asset, ok := assets[vobj.AssetID]
		if !ok || asset == nil {
			continue
		}
		d := computeLoiterTile(vobj, asset).Chebyshev(actorTile)
		if d > maxCheb {
			continue
		}
		if !found || d < bestDist || (d == bestDist && id < bestID) {
			bestID, bestDist, found = id, d, true
		}
	}
	return bestID, found
}

// resolveLoiteringObject is the live-world convenience wrapper over
// ResolveLoiteringObject. MUST be called from inside a Command.Fn (reads
// w.VillageObjects / w.Assets).
func resolveLoiteringObject(w *World, actorTile TilePos, maxCheb int) (VillageObjectID, bool) {
	return ResolveLoiteringObject(w.VillageObjects, w.Assets, actorTile, maxCheb)
}

// ActorPlace answers "which place is this actor at?" for an actor who may be
// indoors: the building it is inside, else the named object whose loiter pin
// owns its tile (ResolveLoiteringObject, LoiterAttributionTiles). The pin sits
// OUTSIDE the footprint, past the door, and an interior tile can be further
// from it than the tolerance — the Tavern's inside tiles are two from its pin,
// the Blacksmith's four — so the pin alone never answers for someone inside.
// InsideStructureID is the inside signal; buildings share one id across
// Structures and VillageObjects, so it is returned as the object id.
//
// Pure over its inputs, like ResolveLoiteringObject, so the live world and a
// published snapshot both call it.
func ActorPlace(objects map[VillageObjectID]*VillageObject, assets map[AssetID]*Asset, insideStructureID StructureID, actorTile TilePos) (VillageObjectID, bool) {
	if insideStructureID != "" {
		return VillageObjectID(insideStructureID), true
	}
	return ResolveLoiteringObject(objects, assets, actorTile, LoiterAttributionTiles)
}

// actorPlace is the live-world wrapper over ActorPlace. MUST be called from
// inside a Command.Fn.
func actorPlace(w *World, a *Actor) (VillageObjectID, bool) {
	return ActorPlace(w.VillageObjects, w.Assets, a.InsideStructureID, a.Pos)
}

// structureEntryTile returns the tile an actor must reach to count as
// "inside" structureID for a StructureEnter move: the structure's door
// tile (placement anchor + the asset's door offset).
//
// In v2's WalkGrid model the door tile is the sole walkable footprint
// tile — buildWalkGrid stamps the rest of the footprint impassable and
// carves a corridor only to the door — so the door tile is both the
// pathfinding goal and, once the actor stands on it, the tile-ownership
// signal that flips InsideStructureID.
//
// ok=false when the structure has no VillageObject placement, or its
// asset declares no door offset. A doorless structure cannot be entered;
// the caller rejects the StructureEnter (such a structure should be
// targeted with StructureVisit instead).
//
// This is the v2 form of the PR 4 design note's closestReachableInteriorTile
// helper — under the shared-identity bridge there is exactly one reachable
// interior tile (the door), so no "closest of many" search is needed.
//
// MUST be called from inside a Command.Fn. Unexported by design.
func structureEntryTile(w *World, structureID StructureID) (Position, bool) {
	vobj, asset, ok := villageObjectForStructure(w, structureID)
	if !ok {
		return Position{}, false
	}
	if !assetHasDoor(asset) {
		return Position{}, false
	}
	anchor := vobj.Pos.Tile()
	return Position{X: anchor.X + *asset.DoorOffsetX, Y: anchor.Y + *asset.DoorOffsetY}, true
}

// structureContainingTile returns the StructureID whose footprint
// contains pos, or ok=false when pos sits inside no structure's
// footprint. A "structure" here is a VillageObject that also has a
// Structure entry under the shared-identity bridge — trees, wells, and
// other placements that aren't structures never flip InsideStructureID.
//
// The footprint is the asset's per-side extent around the placement
// anchor (the same rectangle buildWalkGrid stamps). Linear in
// VillageObject count — fine at Salem scale; a tile→structure index can
// be added if it ever shows up in a profile.
//
// MUST be called from inside a Command.Fn (reads w.VillageObjects,
// w.Structures, w.Assets). Unexported by design.
func structureContainingTile(w *World, pos Position) (StructureID, bool) {
	for vobjID, vobj := range w.VillageObjects {
		sid := StructureID(vobjID)
		if _, isStructure := w.Structures[sid]; !isStructure {
			continue
		}
		asset, ok := w.Assets[vobj.AssetID]
		if !ok {
			continue
		}
		if footprintContains(vobj, asset, pos) {
			return sid, true
		}
	}
	return "", false
}

// pickVisitorSlot picks the tile an arriving visitor stands on: one of
// the eight visitorSlotOffsets around the structure's loiter pin.
//
// Selection is deterministic per actor — the same actor targeting the
// same structure always starts its scan from the same slot, so an actor
// re-resolving its destination tick after tick does not thrash between
// slots. From that hash-derived start, the eight slots are scanned in
// fixed order; the first slot that is both traversable (per grid) and
// not already occupied by another actor wins. When all eight are
// blocked, the loiter pin tile itself is the last resort — but only if
// the pin is itself stand-able (walkable and unoccupied), since
// returning an unwalkable or occupied tile would have resolvePathTarget
// report success on a destination the mover can never finish at.
//
// ok=false when the structure has no VillageObject placement, OR when
// every one of the eight slots AND the loiter pin are blocked — the
// caller (MoveActor / the ticker) treats that as a clean reject rather
// than accepting a move that can never make progress.
//
// The caller supplies the WalkGrid so the locomotion ticker can build it
// once per tick and reuse it across every moving actor rather than
// rebuilding per slot resolution. (This differs from the PR 4 design
// note's gridless signature; passing the grid in is the per-tick-replan
// model's natural shape.)
//
// MUST be called from inside a Command.Fn. Unexported by design.
func pickVisitorSlot(w *World, structureID StructureID, actor *Actor, grid *WalkGrid) (Position, bool) {
	if actor == nil {
		return Position{}, false
	}
	vobj, asset, ok := villageObjectForStructure(w, structureID)
	if !ok {
		return Position{}, false
	}
	// A visit stands OUTSIDE: a slot on the structure's own footprint (its door
	// tile or corridor, the only walkable ones) would attribute the visitor as
	// inside the building it was turned away from.
	inside := func(p Position) bool { return footprintContains(vobj, asset, p) }
	return pickVisitorSlotAtPin(w, computeLoiterTile(vobj, asset), actor, grid, nil, inside, counterTile(vobj, asset), string(structureID))
}

// counterTile is the tile a customer at a market stall wants to be near: the
// stall's anchor, the front of its drawn counter. nil for any other building,
// whose visitors have no counter to stand at. A stall is a see-through structure
// with a place for its keeper to stand.
func counterTile(vobj *VillageObject, asset *Asset) *Position {
	if !asset.VisibleWhenInside || asset.StandOffsetX == nil || asset.StandOffsetY == nil {
		return nil
	}
	anchor := vobj.Pos.Tile()
	return &anchor
}

// pickObjectVisitorSlot is the object-keyed sibling of pickVisitorSlot: it
// picks a walkable, unoccupied stand-on tile around a village object's loiter
// pin so an actor can be routed TO that object. pickVisitorSlot resolves its
// pin through the structure bridge (effectiveLoiterTile); a bare named prop
// (a shade tree, a well) has no Structure entry, so this resolves the pin
// directly via computeLoiterTile instead.
//
// The returned tile sits within LoiterAttributionTiles of the pin (a king's-
// move slot is Chebyshev 1; the pin fallback is Chebyshev 0), so on arrival
// ApplyObjectRefreshAtArrival resolves back to this same object.
//
// ok=false when the object or its asset is missing from the world, or when
// every one of the eight slots AND the pin are blocked.
//
// MUST be called from inside a Command.Fn. Unexported by design.
func pickObjectVisitorSlot(w *World, objID VillageObjectID, actor *Actor, grid *WalkGrid) (Position, bool) {
	if actor == nil {
		return Position{}, false
	}
	vobj, ok := w.VillageObjects[objID]
	if !ok || vobj == nil {
		return Position{}, false
	}
	asset, ok := w.Assets[vobj.AssetID]
	if !ok || asset == nil {
		return Position{}, false
	}
	return pickObjectVisitorSlotAvoiding(w, objID, actor, grid, nil)
}

// pickObjectVisitorSlotAvoiding is pickObjectVisitorSlot with an additional
// reserved set: any slot already in reserved is rejected as if occupied. A
// caller resolving slots for MANY actors in one pass — before any of them has
// physically moved — uses this to keep two actors from being assigned the same
// tile (tileOccupiedByOtherActor only sees current positions, not the in-flight
// MoveIntents the pass has just issued). reserved may be nil (no reservations).
//
// MUST be called from inside a Command.Fn. Unexported by design.
func pickObjectVisitorSlotAvoiding(w *World, objID VillageObjectID, actor *Actor, grid *WalkGrid, reserved map[Position]struct{}) (Position, bool) {
	if actor == nil {
		return Position{}, false
	}
	vobj, ok := w.VillageObjects[objID]
	if !ok || vobj == nil {
		return Position{}, false
	}
	asset, ok := w.Assets[vobj.AssetID]
	if !ok || asset == nil {
		return Position{}, false
	}
	if vobj.IsRoadSign() {
		return pickSignSlot(w, vobj, actor, grid, reserved, func(p Position) bool { return FindPath(grid, actor.Pos, p) != nil })
	}
	pin := computeLoiterTile(vobj, asset)
	// Prefer the ring slots nearest the object itself. The default pin sits two
	// tiles below the object, so its ring spans three rows; without this an
	// actor's hash could put it on the far row, across whatever lies between
	// (a moat, a stream) from the thing it came to use (LLM-944).
	anchor := vobj.Pos.Tile()
	return pickVisitorSlotAtPin(w, pin, actor, grid, reserved, nil, &anchor, string(objID))
}

// pickVisitorSlotAtPin is the shared ring-scan core behind pickVisitorSlot
// (structure-keyed) and pickObjectVisitorSlot (object-keyed). Given a resolved
// loiter pin, it scans the eight visitorSlotOffsets from a per-actor
// hash-derived start (so a re-resolving actor doesn't thrash between slots)
// and returns the first slot that is both traversable and unoccupied. When all
// eight are blocked, the pin tile itself is the last resort — but only if the
// pin is itself stand-able, since returning an unwalkable or occupied tile
// would have resolvePathTarget report success on a destination the mover can
// never finish at.
//
// label identifies the anchor (a structure or object id) in the all-blocked
// log lines. ok=false when every slot AND the pin are blocked.
//
// reserved, when non-nil, rejects any candidate already in the set — for a
// caller resolving slots for many actors in one pass before any has moved (see
// pickObjectVisitorSlotAvoiding). nil means no reservations (the per-tick
// single-actor callers).
//
// excluded, when non-nil, rejects any candidate (the pin fallback included) it
// reports true for — a structure visit excludes the structure's own footprint.
//
// toward, when non-nil, orders the eight slots nearest-first by Chebyshev
// distance to that tile before the scan; the hash rotation still breaks ties,
// so actors spread across slots at the same distance. An object visit passes
// the object's anchor tile (pickObjectVisitorSlotAvoiding), a stall visit its
// counter (counterTile). nil keeps the plain hash order (other structure visits).
//
// MUST be called from inside a Command.Fn. Unexported by design.
func pickVisitorSlotAtPin(w *World, pin Position, actor *Actor, grid *WalkGrid, reserved map[Position]struct{}, excluded func(Position) bool, toward *Position, label string) (Position, bool) {
	n := len(visitorSlotOffsets)
	start := int(hashActorID(actor.ID) % uint32(n))
	// The candidate slots in the actor's hash-rotated order.
	slots := make([]Position, n)
	for i := 0; i < n; i++ {
		off := visitorSlotOffsets[(start+i)%n]
		slots[i] = Position{X: pin.X + off.X, Y: pin.Y + off.Y}
	}
	if toward != nil {
		// SliceStable keeps the hash order among slots at the same distance,
		// so the tie-break is still per actor.
		sort.SliceStable(slots, func(i, j int) bool {
			return slots[i].Chebyshev(*toward) < slots[j].Chebyshev(*toward)
		})
	}
	for _, slot := range slots {
		if !grid.CanWalk(slot.X, slot.Y) {
			continue
		}
		if excluded != nil && excluded(slot) {
			continue
		}
		if tileOccupiedByOtherActor(w, slot, actor.ID) {
			continue
		}
		if _, taken := reserved[slot]; taken {
			continue
		}
		return slot, true
	}
	// All eight ring slots are blocked. Fall back to the loiter pin
	// itself — but only if it is actually stand-able. An unwalkable or
	// occupied pin returned here would be accepted by resolvePathTarget
	// and then soft-block forever at the final step; failing resolution
	// instead lets MoveActor reject cleanly.
	if _, pinTaken := reserved[pin]; !pinTaken && (excluded == nil || !excluded(pin)) &&
		grid.CanWalk(pin.X, pin.Y) && !tileOccupiedByOtherActor(w, pin, actor.ID) {
		log.Printf("pickVisitorSlotAtPin: all 8 visitor slots blocked for %s; "+
			"falling back to loiter pin %+v (admin should relocate the pin)", label, pin)
		return pin, true
	}
	log.Printf("pickVisitorSlotAtPin: all 8 visitor slots AND the loiter pin %+v are blocked "+
		"for %s; no visitor tile available (admin should relocate the pin)", pin, label)
	return Position{}, false
}

// hashActorID hashes an ActorID to a stable uint32 (FNV-1a over the raw
// ID bytes). pickVisitorSlot uses it to derive a per-actor starting slot
// — stable across ticks and process restarts, which is what keeps slot
// selection from thrashing.
func hashActorID(id ActorID) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return h.Sum32()
}

// tileOccupiedByOtherActor reports whether any actor other than exceptID
// currently stands on pos. Linear in actor count — fine at Salem scale (a
// few dozen actors); a position index would help if actor counts ever
// grow large.
//
// MUST be called from inside a Command.Fn (reads w.Actors). Unexported by
// design.
func tileOccupiedByOtherActor(w *World, pos Position, exceptID ActorID) bool {
	for id, a := range w.Actors {
		if id == exceptID {
			continue
		}
		if a.Pos.Equal(pos) {
			return true
		}
	}
	return false
}

// tileOccupiedByRestingOtherActor reports whether an actor OTHER than exceptID is
// at REST on pos — settled (no active MoveIntent) and physically outdoors
// (InsideStructureID == ""). It is the arrival-gate companion to
// tileOccupiedByOtherActor (LLM-380): a visitor must not come to rest stacked on a
// stationary loiterer, but two exclusions matter versus the stricter helper —
//
//   - A mover merely passing THROUGH the tile is not an occupant. Without the
//     MoveIntent skip, two visitors transiently sharing a loiter-radius tile would
//     each refuse arrival because the other is standing there, and neither could
//     become the first to settle — a mutual-arrival deadlock. Skipping movers lets
//     whichever is evaluated first settle; the other then sees a resting occupant
//     and re-picks its own free slot.
//   - An actor INSIDE a structure retains its last outdoor Pos, which is stale for
//     occupancy of an outdoor loiter tile — it is not physically standing there.
//
// pickVisitorSlot deliberately keeps using the stricter tileOccupiedByOtherActor
// for slot SELECTION: a tile a mover is walking onto should still not be handed out
// as another visitor's target.
func tileOccupiedByRestingOtherActor(w *World, pos Position, exceptID ActorID) bool {
	for id, a := range w.Actors {
		if id == exceptID || a == nil {
			continue
		}
		if a.MoveIntent != nil {
			continue
		}
		if a.InsideStructureID != "" {
			continue
		}
		if a.Pos.Equal(pos) {
			return true
		}
	}
	return false
}
