package villagemap

import "github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"

// The groups of the asset catalog that the map draws in a way of their own.
const (
	categoryStructure = "structure"
	categorySign      = "sign"
	categoryFence     = "fence"
	categoryTree      = "tree"
	categoryBush      = "bush"
	categoryCrops     = "crops"
	categoryWater     = "water-features"
)

// FromVillage makes the input for a map out of the engine's data. Give it the parts of a
// published snapshot (sim.Snapshot), never those of the running world, which only the
// world's own goroutine may read.
//
// The assets of a snapshot are the world's own, and an admin who drags a door or a
// footprint in the editor changes them in place. A map that is drawn in that moment can
// have the old size of a building in one direction and the new one in the other. The
// next map is right. LLM-1617 is to end this for all readers of the assets.
//
// People are not in it. A player's camp is left out too, because it shows where the
// player lives and sleeps, and this map also goes to the coordinator.
func FromVillage(
	terrain *sim.Terrain,
	assets map[sim.AssetID]*sim.Asset,
	objects map[sim.VillageObjectID]*sim.VillageObject,
	structures map[sim.StructureID]*sim.Structure,
) (*Village, error) {
	if terrain == nil {
		return nil, ErrNoLand
	}
	things := make([]Thing, 0, len(objects))
	for id, o := range objects {
		if o == nil || o.AttachedTo != "" || isCamp(o) {
			continue // what is attached to an object stands on that object's tiles
		}
		a := assets[o.AssetID]
		if a == nil {
			continue
		}
		// A building and its placed object have the same id (structure_anchors.go).
		_, enterable := structures[sim.StructureID(id)]
		kind, ok := kindOf(o, a, enterable)
		if !ok {
			continue
		}
		at := o.Pos.Tile()
		t := Thing{
			ID: string(id), Name: o.DisplayName, Kind: kind,
			// The same tiles that the walk grid blocks (sim/pathfind.go).
			Area: Rect{
				X: at.X - a.FootprintLeft, Y: at.Y - a.FootprintTop,
				W: a.FootprintLeft + 1 + a.FootprintRight, H: a.FootprintTop + 1 + a.FootprintBottom,
			},
		}
		if t.Name == "" {
			t.Name = a.Name
		}
		// Each read once: an edit between a check for nil and the use must not matter.
		if dx, dy := a.DoorOffsetX, a.DoorOffsetY; kind == KindBuilding && dx != nil && dy != nil {
			t.Door = &Tile{X: at.X + *dx, Y: at.Y + *dy}
		}
		things = append(things, t)
	}
	return New(landOf(terrain), things)
}

// landOf is the only place here that knows how large the land is. With a size for each
// village (LLM-1611) it comes from the village.
func landOf(t *sim.Terrain) Land {
	return Land{W: sim.MapW, H: sim.MapH, Tiles: t.Data}
}

// kindOf sorts an object into the kinds that the map knows. ok is false for what is too
// small to matter, such as a fern or a pebble.
func kindOf(o *sim.VillageObject, a *sim.Asset, enterable bool) (kind Kind, ok bool) {
	switch {
	case a.IsPassage:
		return KindBridge, true
	case a.Category == categoryStructure:
		return KindBuilding, true
	case o.IsWell():
		return KindWell, true
	case a.Category == categorySign:
		return KindSign, true
	case enterable:
		return KindPlace, true
	case a.Category == categoryTree:
		return KindTree, true
	case a.Category == categoryBush:
		return KindBush, true
	case a.Category == categoryCrops:
		return KindCrop, true
	case a.Category == categoryFence:
		return KindFence, true
	case a.Category == categoryWater:
		return "", false // rocks and reeds in a pond would only hide the water
	case a.IsObstacle:
		return KindThing, true
	}
	return "", false
}

// isCamp reports whether an object is a piece of a player's camp (sim/camp.go).
func isCamp(o *sim.VillageObject) bool {
	switch o.AssetID {
	case sim.TentAssetID, sim.CampFireAssetID, sim.CampStoolAssetID, sim.CampWoodpileAssetID:
		return true
	}
	return false
}
