package sim

import (
	"cmp"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// field_plan.go — LLM-1635. A field is laid as one thing: the owner of the village draws a
// rectangle in the editor and chooses the crop, the farmer and the fence. This file works out
// what that gives, and changes nothing. field.go lays it.
//
// ONE PLAN FOR BOTH. The preview in the editor and the command that lays the field ask the
// same planField, so the preview shows what will be laid, plant by plant. The client draws
// the parts that it is told and knows none of the rules here. The disorder of the plants is
// drawn by lot, but from the outline and the crop (fieldLots), so the same outline gives the
// same field each time it is asked for.
//
// THE OUTLINE is the line of the fence, and the plants stand inside of it. Without a fence
// the plants fill all of it.
//
// SEVERAL CROPS can stand in one field, behind one fence (LLM-1668). The first one fills the
// outline, and each FieldBed is a rectangle in it with another one. That is only for laying:
// it is not kept, because each plant is of its crop by its asset (cropOfPlant).
//
// WHAT IS IN THE WAY is a list of FieldProblem, and not an error, because the owner wants to
// see all of it at once. A plan with a problem is never laid. Trees, bushes, rocks and the
// like stay where they are, and the plants go around them.

// The assets of a field. Their ids are fixed in the migrations.
const (
	AssetZigzagFence AssetID = "16340000-0000-4000-8000-000000000001"
	AssetFenceGate   AssetID = "e2c34e96-14ef-487c-a6af-d2526d4c4526"
	AssetCornCrib    AssetID = "16230000-0000-4000-8000-000000000004"

	assetWheat   AssetID = "019e5f00-c401-7a10-9e00-000000000576"
	assetCarrots AssetID = "019e5f00-c401-7a10-9e00-000000000603"
	assetCorn    AssetID = "16230000-0000-4000-8000-000000000001"
	assetCorn2   AssetID = "16230000-0000-4000-8000-000000000002"
	assetCorn3   AssetID = "16230000-0000-4000-8000-000000000003"
	assetCorn4   AssetID = "16230000-0000-4000-8000-000000000006"
)

const (
	// MaxFieldSide is the longest side of an outline in tiles, and MaxFieldPlants the most
	// plants in one field. The fields of the village have 52 to 82.
	MaxFieldSide   = 48
	MaxFieldPlants = 250
	// minFieldPlants is what is still a field.
	minFieldPlants = 4
	// fieldFenceReach is how far from its plants the fence around a standing field may go on
	// each side, to get around a tree.
	fieldFenceReach = 4
	// cribReach is how far from the gate the crib may stand, in tiles.
	cribReach = 7
	// cribSize is how many baskets a crib holds, as Moses James's does.
	cribSize = 480
	// bedGap is how close plants of two beds may stand, in pixels each way.
	bedGap = 20
	// gateDrop is how far below the upper edge of its tile the gate's anchor lies, in pixels,
	// so that its posts stand on the line of the fence.
	gateDrop = 13
)

// fieldCrop is how one crop is laid out. The spacing and the disorder are those of the fields
// that stand in the village (LLM-576, LLM-603, LLM-1623c).
type fieldCrop struct {
	Item  ItemKind
	Name  string
	Grows string // for a sentence: "Wheat grows here"
	// Rows says that the plants stand in rows from west to east (corn). Otherwise they stand
	// in columns, each begun at another height.
	Rows bool
	// Between is the distance of the rows or columns, and Along that of the plants in one.
	Between, Along float64
	// Off is how far a plant may stand from its place, across and along.
	OffBetween, OffAlong float64
	// Carry is how much of it a farmer keeps at most, when nobody has said otherwise (field_give.go).
	Carry int
}

// fieldCrops is all that can be laid, in the order of the editor's list.
var fieldCrops = []fieldCrop{
	{Item: "wheat", Name: "Wheat", Grows: "Wheat grows", Between: 49, Along: 46, OffBetween: 3, OffAlong: 6, Carry: 30},
	{Item: "carrots", Name: "Carrots", Grows: "Carrots grow", Between: 22, Along: 39, OffBetween: 5, OffAlong: 8, Carry: 30},
	{Item: CornItem, Name: "Corn", Grows: "Corn grows", Rows: true, Between: 64, Along: 30, OffBetween: 4, OffAlong: 0, Carry: 10},
}

// cropOfPlant is the crop that a plant of asset is one of, false for anything else. Apple trees
// are in the category of the crops too, and are no field.
func cropOfPlant(asset AssetID) (fieldCrop, bool) {
	switch asset {
	case assetWheat:
		return fieldCropOf("wheat")
	case assetCarrots:
		return fieldCropOf("carrots")
	case assetCorn, assetCorn2, assetCorn3, assetCorn4:
		return fieldCropOf(CornItem)
	}
	return fieldCrop{}, false
}

// FieldCropOf is the crop that an asset is a plant of, "" for anything that a field is not made
// of.
func FieldCropOf(asset AssetID) ItemKind {
	crop, _ := cropOfPlant(asset)
	return crop.Item
}

// cornGap is the wider step that some plants of a corn row have after them.
const cornGap = 43

func fieldCropOf(item ItemKind) (fieldCrop, bool) {
	i := slices.IndexFunc(fieldCrops, func(c fieldCrop) bool { return c.Item == item })
	if i < 0 {
		return fieldCrop{}, false
	}
	return fieldCrops[i], true
}

// FieldSpec is what the owner of the village chose. From and To are two opposite corners.
type FieldSpec struct {
	Crop     ItemKind
	Beds     []FieldBed // the parts with another crop; a later one lies over an earlier one
	Farmer   ActorID    // of all of it
	Fence    AssetID    // "" for a field without a fence
	From, To TilePos
}

// FieldBed is a part of a field with a crop of its own: a rectangle, again by two opposite
// corners. What of it is outside of the field does not count.
type FieldBed struct {
	Crop     ItemKind
	From, To TilePos
}

// MaxFieldBeds is the most of them in one field.
const MaxFieldBeds = 12

// PlantedCrop is how many plants of a crop there are.
type PlantedCrop struct {
	Crop   ItemKind
	Name   string
	Plants int
}

// FieldProblem is one thing for which the field cannot be laid.
type FieldProblem struct {
	Code string
	Text string // a sentence for the owner of the village
	// Tiles is where it is, empty when it is no one place.
	Tiles []TilePos
}

// Codes of a FieldProblem.
const (
	fieldTooSmall  = "too_small"
	fieldTooLarge  = "too_large"
	fieldOffLand   = "off_land"
	fieldGround    = "ground"    // water, woods, a cobbled road
	fieldBuilding  = "building"  // a house
	fieldCropThere = "crop"      // another crop
	fieldThing     = "thing"     // anything else that was made or stands there for a while
	fieldOnLine    = "on_line"   // on the line of the fence
	fieldNoGate    = "no_gate"   // no room for the gate
	fieldNoCrib    = "no_crib"   // no room for the crib
	fieldCutsOff   = "cuts_off"  // a door or a well that nobody could get to any more
	fieldNoWay     = "no_way"    // the farmer cannot walk there
	fieldHasFence  = "has_fence" // the field has a fence already
)

// FieldPlan is a field as it would be laid. The objects are ready to be put into the village,
// and are not in it.
type FieldPlan struct {
	FieldID  string
	Crops    []PlantedCrop // each that has plants, in the order of the spec
	Outline  Area
	Plants   []*VillageObject
	Fence    []*VillageObject // the new pieces only
	Gate     *VillageObject   // nil without a fence
	Crib     *VillageObject   // nil when none is laid
	Earth    []TilePos        // the ground under the plants
	Problems []FieldProblem
	Warnings []string

	// For a change of a field that stands (field_change.go): the plants that stay, as they would
	// stand then, and those that would go. Plants has only the new ones. CribStands says that Crib
	// is the field's old one at the place that it would have.
	Kept       []*VillageObject
	Gone       []VillageObjectID
	CribStands bool

	Given *GivenField // of a field that gets another farmer (field_give.go)

	fenceAsset *Asset
	occupied   map[TilePos]*VillageObject // the tiles of the fence, new and old
	fresh      []TilePos
	shared     []*VillageObject
}

// Errors of a spec that no other place would make good.
var (
	ErrFieldCrop   = errors.New("no such crop")
	ErrFieldFarmer = errors.New("this villager does not harvest that crop")
	ErrFieldBeds   = fmt.Errorf("a field has at most %d parts with another crop", MaxFieldBeds)
)

// problem adds one. Twenty berry bushes are one problem with twenty tiles.
func (p *FieldPlan) problem(code, text string, at ...TilePos) {
	for i := range p.Problems {
		if p.Problems[i].Text == text {
			p.Problems[i].Tiles = append(p.Problems[i].Tiles, at...)
			return
		}
	}
	p.Problems = append(p.Problems, FieldProblem{Code: code, Text: text, Tiles: at})
}

// harvests says if a, who lives in the village, takes item from his fields to sell it.
func harvests(a *Actor, item ItemKind) bool {
	return a != nil && isAgentNPC(a) && slices.ContainsFunc(a.RestockPolicy.ForageEntries(), func(e RestockEntry) bool {
		return e.Item == item && e.Cap() > 0
	})
}

// fieldSite is the village as a plan sees it.
type fieldSite struct {
	w    *World
	grid *WalkGrid
	on   map[TilePos][]*VillageObject // what stands on a tile, by its footprint
}

func newFieldSite(w *World) (*fieldSite, error) {
	grid, err := buildWalkGrid(w)
	if err != nil {
		return nil, err
	}
	s := &fieldSite{w: w, grid: grid, on: map[TilePos][]*VillageObject{}}
	for _, id := range slices.Sorted(maps.Keys(w.VillageObjects)) {
		obj := w.VillageObjects[id]
		if obj == nil || obj.AttachedTo != "" {
			continue // an attached thing hangs on another one, which counts
		}
		for _, t := range footprintTiles(obj.Pos.Tile(), w.Assets[obj.AssetID]) {
			s.on[t] = append(s.on[t], obj)
		}
	}
	return s, nil
}

// footprintTiles is the tiles that a thing of asset covers when its anchor is on at.
func footprintTiles(at TilePos, asset *Asset) []TilePos {
	if asset == nil {
		return []TilePos{at}
	}
	var out []TilePos
	for y := at.Y - asset.FootprintTop; y <= at.Y+asset.FootprintBottom; y++ {
		for x := at.X - asset.FootprintLeft; x <= at.X+asset.FootprintRight; x++ {
			out = append(out, TilePos{X: x, Y: y})
		}
	}
	return out
}

// nameOf is what the owner of the village calls a thing. The four plants of a corn field are
// all corn.
func (s *fieldSite) nameOf(obj *VillageObject) string { return objectName(s.w, obj) }

func objectName(w *World, obj *VillageObject) string {
	if asset := w.Assets[obj.AssetID]; asset != nil {
		if givesHarvest(asset) || slices.Contains([]AssetID{assetCorn3, assetCorn4}, asset.ID) {
			return "Corn"
		}
		return obj.EffectiveDisplayName(asset.Name)
	}
	return cmp.Or(obj.OwnName(), "Something")
}

// isCropAsset says if asset is a plant of a field or an orchard.
func isCropAsset(asset *Asset) bool { return asset != nil && asset.Category == "crops" }

// staysInField says if obj may stand between the plants: what grows or lies there by itself.
func staysInField(obj *VillageObject, asset *Asset) bool {
	if asset == nil {
		return false
	}
	switch asset.Category {
	case "tree", "nature", "rock", "stumps-and-logs", "debris":
		return true
	case "bush":
		return obj.OwnerActorID == "" // somebody's berries are his crop
	}
	return false
}

// checkInside looks for what is in the way inside of the outline. mine is the field that
// stands there already, "" for a new one. The tiles of was are a field already, and what stands
// among its plants is in nobody's way.
func (s *fieldSite) checkInside(p *FieldPlan, inside Area, mine string, was Area) {
	seen := map[VillageObjectID]bool{}
	for i := range inside.Size() {
		t := inside.Tile(i)
		if was.Has(t.X, t.Y) {
			continue
		}
		if mine == "" {
			s.checkGround(p, t)
		}
		for _, obj := range s.on[t] {
			asset := s.w.Assets[obj.AssetID]
			if seen[obj.ID] || mine != "" && obj.HasTag(FieldTagPrefix+mine) || staysInField(obj, asset) {
				continue
			}
			seen[obj.ID] = true
			_, isStructure := s.w.Structures[StructureID(obj.ID)]
			switch {
			case isStructure || assetHasDoor(asset) || asset != nil && asset.Category == "structure":
				p.problem(fieldBuilding, s.nameOf(obj)+" is in the way.", t)
			case isCropAsset(asset) || asset != nil && asset.Category == "bush":
				p.problem(fieldCropThere, "Another crop grows here: "+s.nameOf(obj)+".", t)
			default:
				p.problem(fieldThing, s.nameOf(obj)+" is in the way.", t)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.w.Environment.Carts)) {
		for t := range cartStandsOn(s.w, s.w.Environment.Carts[id]) {
			if p.Outline.Has(t.X, t.Y) {
				p.problem(fieldThing, "A cart stands here now.", s.w.Environment.Carts[id].At)
				break
			}
		}
	}
	animals := 0
	for _, a := range s.w.Actors {
		if a != nil && inside.Has(a.Pos.X, a.Pos.Y) && !was.Has(a.Pos.X, a.Pos.Y) && actorIsGrazer(s.w, a) {
			animals++
		}
	}
	if animals > 0 && p.fenceAsset != nil {
		p.Warnings = append(p.Warnings, fmt.Sprintf("Grazing animals inside, which the fence would shut in: %d.", animals))
	}
}

// checkGround refuses ground on which nothing is sown.
func (s *fieldSite) checkGround(p *FieldPlan, t TilePos) bool {
	text := ""
	switch ground, on := s.w.Terrain.At(t.X, t.Y); {
	case !on:
		text = "The land of the village ends here."
	case ground == TerrainShallowWater || ground == TerrainDeepWater:
		text = "Water is in the way."
	case ground == TerrainThickWoods:
		text = "The thick woods are in the way."
	case ground == TerrainCobblestone:
		text = "A cobbled road is in the way."
	default:
		return true
	}
	p.problem(fieldGround, text, t)
	return false
}

// planFence puts the fence on the outline: its pieces, those that it shares with a fence that
// stands, and the gate. farmer is nil for a field that is nobody's.
func (s *fieldSite) planFence(p *FieldPlan, farmer *Actor, placedBy string, now time.Time) {
	p.occupied = fenceAssetTiles(s.w, p.fenceAsset.ID)
	corner := TilePos{X: p.Outline.X + p.Outline.W - 1, Y: p.Outline.Y + p.Outline.H - 1}
	blocked := map[TilePos]bool{}
	var line []TilePos
	seen := map[VillageObjectID]bool{}
	for _, t := range fenceRunTiles(TilePos{X: p.Outline.X, Y: p.Outline.Y}, corner) {
		if seg := p.occupied[t]; seg != nil {
			p.shared = append(p.shared, seg)
			continue
		}
		line = append(line, t)
		if !s.checkGround(p, t) {
			blocked[t] = true
			continue
		}
		for _, obj := range s.on[t] {
			blocked[t] = true
			if !seen[obj.ID] {
				seen[obj.ID] = true
				p.problem(fieldOnLine, "On the line of the fence: "+s.nameOf(obj)+".", t)
			}
		}
		if !blocked[t] && !s.grid.CanWalk(t.X, t.Y) {
			blocked[t] = true
			p.problem(fieldOnLine, "Something stands on the line of the fence.", t)
		}
	}

	// With the ring closed: where can people still get to? The gate has to open on that side.
	closed := &WalkGrid{Area: s.grid.Area, cost: slices.Clone(s.grid.cost)}
	for _, t := range line {
		closed.shut(t)
	}
	village := s.village(p)
	gate, tiles := s.gateSpot(p, line, blocked, village.ways(partsOf(closed), farmer), workTile(s.w, farmer))
	if gate == nil {
		p.problem(fieldNoGate, "There is no room for the gate, at the top or at the bottom.")
	} else {
		asset := s.w.Assets[AssetFenceGate]
		at := gate.Origin()
		at.Y += gateDrop
		p.Gate = newVillageObject(AssetFenceGate, asset, at, "", placedBy, asset.DefaultState)
		p.Gate.Tags = []string{FieldTagPrefix + p.FieldID, FenceRunTagPrefix + p.FieldID}
		line = slices.DeleteFunc(line, func(t TilePos) bool { return slices.Contains(tiles, t) })
	}

	p.fresh = line
	pieces := fencePiecesFor(s.w, p.fenceAsset, p.occupied, p.fresh, now)
	for _, t := range p.fresh {
		seg := newVillageObject(p.fenceAsset.ID, p.fenceAsset, fenceSegmentPos(t, p.fenceAsset), "", placedBy, pieces[t])
		seg.Tags = []string{FieldTagPrefix + p.FieldID, FenceRunTagPrefix + p.FieldID}
		p.occupied[t] = seg
		p.Fence = append(p.Fence, seg)
	}
	for _, name := range village.lost(partsOf(s.gridWith(p))) {
		p.problem(fieldCutsOff, "Nobody could get to "+name+" any more.")
	}
}

// checkFarmer refuses a field that the farmer cannot walk to from his work: he would be sent
// there again and again. It is asked of the land as it is, for a field behind a river, and
// again with all of the field laid. Without a place of work there is nothing to ask.
func (s *fieldSite) checkFarmer(p *FieldPlan, grid *WalkGrid, tiles []TilePos, farmer *Actor) bool {
	village := s.village(p)
	if len(village.from(village.parts, farmer)) == 0 || len(tiles) == 0 {
		return true
	}
	now := partsOf(grid)
	from := village.from(now, farmer)
	if slices.ContainsFunc(tiles, func(t TilePos) bool { return slices.Contains(from, now.at(t)) }) {
		return true
	}
	p.problem(fieldNoWay, "There is no way for "+farmer.DisplayName+" to walk here.")
	return false
}

// gridWith is the walk grid with what the plan lays.
func (s *fieldSite) gridWith(p *FieldPlan) *WalkGrid {
	g := &WalkGrid{Area: s.grid.Area, cost: slices.Clone(s.grid.cost)}
	for _, t := range p.fresh {
		g.shut(t)
	}
	if p.Crib != nil {
		for _, t := range footprintTiles(p.Crib.Pos.Tile(), s.w.Assets[AssetCornCrib]) {
			g.shut(t)
		}
	}
	return g
}

// shut makes a tile one that nobody can walk on.
func (g *WalkGrid) shut(t TilePos) {
	if g.Has(t.X, t.Y) {
		g.cost[g.Index(t.X, t.Y)] = 0
	}
}

// gateSpot finds the place of the gate: at the top or the bottom, because its picture shows
// it from the front, first on the side that is nearer to the farmer's work, and as near to
// the middle of that side as there is room. It gives the anchor's tile and all of its tiles.
func (s *fieldSite) gateSpot(p *FieldPlan, line []TilePos, blocked map[TilePos]bool, outside func(TilePos) bool, work *TilePos) (*TilePos, []TilePos) {
	asset := s.w.Assets[AssetFenceGate]
	if !isFenceGateAsset(asset) {
		return nil, nil
	}
	free := map[TilePos]bool{}
	for _, t := range line {
		free[t] = !blocked[t]
	}
	o := p.Outline
	top, bottom := o.Y, o.Y+o.H-1
	sides := []int{bottom, top}
	if work != nil {
		middle := func(y int) TilePos { return TilePos{X: o.X + o.W/2, Y: y} }
		if middle(top).Manhattan(*work) < middle(bottom).Manhattan(*work) {
			sides = []int{top, bottom}
		}
	}
	for _, y := range sides {
		out := 1 // the way out of the gate
		if y == top {
			out = -1
		}
		var spots []TilePos
		for x := o.X + 1 + asset.FootprintLeft; x+asset.FootprintRight <= o.X+o.W-2; x++ {
			spots = append(spots, TilePos{X: x, Y: y})
		}
		// The gate covers more tiles on the left of its anchor than on the right.
		off := func(t TilePos) int {
			return absInt(2*t.X + asset.FootprintRight - asset.FootprintLeft - (2*o.X + o.W - 1))
		}
		slices.SortStableFunc(spots, func(a, b TilePos) int { return cmp.Compare(off(a), off(b)) })
		for _, spot := range spots {
			tiles := footprintTiles(spot, asset)
			if !slices.ContainsFunc(tiles, func(t TilePos) bool {
				before, behind := TilePos{X: t.X, Y: t.Y + out}, TilePos{X: t.X, Y: t.Y - out}
				return !free[t] || !outside(before) || !s.grid.CanWalk(behind.X, behind.Y)
			}) {
				return &spot, tiles
			}
		}
	}
	return nil, nil
}

// villagePlaces is where people go: each door, and each named thing. It is made of the
// village as it stands, and says what a change would cut off.
type villagePlaces struct {
	parts landParts // of the land as it is
	ids   []VillageObjectID
	names []string
	tiles [][]TilePos // by place: getting to one of them is enough
	plant []bool      // by place: it is a plant of a field or an orchard
	in    [][]int32   // by place: the parts of the land from which it can be reached
}

// village collects the places. Named things that people stand beside count by the tiles
// around the spot where they stand, because any of those will do. The plants of the field p are
// left out: they are to be behind its fence.
func (s *fieldSite) village(p *FieldPlan) villagePlaces {
	v := villagePlaces{parts: partsOf(s.grid)}
	for _, id := range slices.Sorted(maps.Keys(s.w.VillageObjects)) {
		obj := s.w.VillageObjects[id]
		if obj == nil || obj.AttachedTo != "" || s.w.Assets[obj.AssetID] == nil {
			continue
		}
		asset := s.w.Assets[obj.AssetID]
		if isCropAsset(asset) && obj.HasTag(FieldTagPrefix+p.FieldID) {
			continue
		}
		var tiles []TilePos
		switch {
		case assetHasDoor(asset):
			tiles = []TilePos{obj.Pos.Tile().Add(TileOffset{DX: *asset.DoorOffsetX, DY: *asset.DoorOffsetY})}
		case obj.Attributable():
			pin := computeLoiterTile(obj, asset)
			for y := pin.Y - LoiterAttributionTiles; y <= pin.Y+LoiterAttributionTiles; y++ {
				for x := pin.X - LoiterAttributionTiles; x <= pin.X+LoiterAttributionTiles; x++ {
					tiles = append(tiles, TilePos{X: x, Y: y})
				}
			}
		default:
			continue
		}
		v.ids = append(v.ids, id)
		v.names = append(v.names, s.nameOf(obj))
		v.tiles = append(v.tiles, tiles)
		v.plant = append(v.plant, isCropAsset(asset))
		v.in = append(v.in, v.parts.of(tiles))
	}
	return v
}

// landParts numbers the parts of the land between which nobody can walk.
type landParts struct {
	land   Area
	number []int32   // by tile, from 1 on; 0 where nobody can walk
	size   []int     // by number, in tiles
	first  []TilePos // by number, one of its tiles
}

// partsOf numbers the parts of a grid. The world waits while it looks at the whole land, so
// the numbers are in one slice and not in a map: about a millisecond for the start's land.
func partsOf(grid *WalkGrid) landParts {
	p := landParts{land: grid.Area, number: make([]int32, len(grid.cost)), size: []int{0}, first: make([]TilePos, 1)}
	var next []TilePos
	for i, cost := range grid.cost {
		if cost == 0 || p.number[i] != 0 {
			continue
		}
		mine := int32(len(p.size))
		p.size, p.first = append(p.size, 0), append(p.first, grid.Tile(i))
		p.number[i] = mine
		for next = append(next, grid.Tile(i)); len(next) > 0; {
			t := next[len(next)-1]
			next = next[:len(next)-1]
			p.size[mine]++
			for _, n := range fenceNeighbourTiles(t) {
				if !grid.CanWalk(n.X, n.Y) {
					continue
				}
				if j := grid.Index(n.X, n.Y); p.number[j] == 0 {
					p.number[j] = mine
					next = append(next, n)
				}
			}
		}
	}
	return p
}

func (p landParts) at(t TilePos) int32 {
	if !p.land.Has(t.X, t.Y) {
		return 0
	}
	return p.number[p.land.Index(t.X, t.Y)]
}

// of lists the parts that tiles are in, each once.
func (p landParts) of(tiles []TilePos) []int32 {
	var in []int32
	for _, t := range tiles {
		if n := p.at(t); n != 0 && !slices.Contains(in, n) {
			in = append(in, n)
		}
	}
	return in
}

// left is what is left of the part was of the old land: the piece of it with the most places,
// and of pieces with as many the largest. 0 is nothing. Plants count only in a part that has
// nothing else: a hundred of them behind a fence are more than the houses of the village, and
// would make the field the village.
func (v villagePlaces) left(now landParts, was int32) int32 {
	places, plants := make([]int, len(now.size)), make([]int, len(now.size))
	others := false
	for i, tiles := range v.tiles {
		if !slices.Contains(v.in[i], was) {
			continue
		}
		others = others || !v.plant[i]
		for _, n := range now.of(tiles) {
			if v.plant[i] {
				plants[n]++
			} else {
				places[n]++
			}
		}
	}
	if !others {
		places = plants
	}
	best := 0
	for n := 1; n < len(now.size); n++ {
		// Nothing new can be walked on, so a piece is all of one old part.
		if v.parts.at(now.first[n]) != was {
			continue
		}
		if best == 0 || places[n] > places[best] || places[n] == places[best] && now.size[n] > now.size[best] {
			best = n
		}
	}
	return int32(best)
}

// lost names the places that nobody can get to any more from where they could before. Each
// part of the old land counts for itself: houses behind a river without a bridge have ways
// among them too. A well with a fence beside it can be in two parts, and must stay within
// reach from both.
func (v villagePlaces) lost(now landParts) []string {
	var names []string
	left := map[int32]int32{}
	for i, tiles := range v.tiles {
		for _, was := range v.in[i] {
			if _, known := left[was]; !known {
				left[was] = v.left(now, was)
			}
			if !slices.Contains(now.of(tiles), left[was]) && !slices.Contains(names, v.names[i]) {
				names = append(names, v.names[i])
			}
		}
	}
	return names
}

// ways says from which tiles of a changed land the field can be used: those that the farmer
// can walk to from his work. When that is not known, it is what is left of the part that the
// tile is in.
func (v villagePlaces) ways(now landParts, farmer *Actor) func(t TilePos) bool {
	if from := v.from(now, farmer); len(from) > 0 {
		return func(t TilePos) bool { return slices.Contains(from, now.at(t)) }
	}
	left := map[int32]int32{}
	return func(t TilePos) bool {
		was := v.parts.at(t)
		if _, known := left[was]; !known {
			left[was] = v.left(now, was)
		}
		return now.at(t) != 0 && now.at(t) == left[was]
	}
}

// from is the parts of a land in which the farmer's place of work can be reached, nil without
// one.
func (v villagePlaces) from(now landParts, farmer *Actor) []int32 {
	if farmer == nil {
		return nil
	}
	if i := slices.Index(v.ids, VillageObjectID(farmer.WorkStructureID)); i >= 0 {
		return now.of(v.tiles[i])
	}
	return nil
}

// workTile is where a works, or lives when he works nowhere.
func workTile(w *World, a *Actor) *TilePos {
	if a == nil {
		return nil
	}
	for _, id := range []StructureID{a.WorkStructureID, a.HomeStructureID} {
		if obj := w.VillageObjects[VillageObjectID(id)]; obj != nil {
			at := obj.Pos.Tile()
			return &at
		}
	}
	return nil
}

// fieldArea is the rectangle with two opposite corners, and false for one with a side that is
// longer than a field may be. It is asked before anything is laid out over it.
func fieldArea(a, b TilePos) (Area, bool) {
	west, east, north, south := min(a.X, b.X), max(a.X, b.X), min(a.Y, b.Y), max(a.Y, b.Y)
	// The first corner is checked against the longest side and not the difference taken, which
	// could be too large for an int.
	if east > west+MaxFieldSide-1 || south > north+MaxFieldSide-1 {
		return Area{X: west, Y: north}, false
	}
	return Area{X: west, Y: north, W: east - west + 1, H: south - north + 1}, true
}

// planField works out a new field. An error is a choice that no other outline would make
// good; everything that is in the way is in the plan's Problems.
//
// MUST be called from inside a Command.Fn (reads world maps).
func planField(w *World, spec FieldSpec, placedBy string, now time.Time) (*FieldPlan, error) {
	crop, ok := fieldCropOf(spec.Crop)
	if !ok {
		return nil, ErrFieldCrop
	}
	farmer := w.Actors[spec.Farmer]
	if !harvests(farmer, crop.Item) {
		return nil, ErrFieldFarmer
	}
	if len(spec.Beds) > MaxFieldBeds {
		return nil, ErrFieldBeds
	}
	beds := []sownBed{{crop: crop}}
	for _, bed := range spec.Beds {
		other, ok := fieldCropOf(bed.Crop)
		if !ok {
			return nil, ErrFieldCrop
		}
		beds = append(beds, sownBed{crop: other})
	}
	p := &FieldPlan{FieldID: newUUIDv4()}
	if spec.Fence != "" {
		asset := w.Assets[spec.Fence]
		if asset == nil {
			return nil, ErrUnknownAsset
		}
		if err := fenceAssetCheck(asset); err != nil {
			return nil, err
		}
		p.fenceAsset = asset
	}
	land := w.Terrain.Where()
	if !land.Has(spec.From.X, spec.From.Y) || !land.Has(spec.To.X, spec.To.Y) {
		p.problem(fieldOffLand, "The outline goes over the edge of the land.")
		return p, nil
	}
	if p.Outline, ok = fieldArea(spec.From, spec.To); !ok {
		p.problem(fieldTooLarge, fmt.Sprintf("Too large: a side has at most %d tiles.", MaxFieldSide))
		return p, nil
	}
	inside := p.Outline
	if p.fenceAsset != nil {
		inside = Area{X: inside.X + 1, Y: inside.Y + 1, W: inside.W - 2, H: inside.H - 2}
	}
	if inside.W < 2 || inside.H < 2 {
		p.problem(fieldTooSmall, "Too small for a field.")
		return p, nil
	}
	beds[0].area = inside
	for i, bed := range spec.Beds {
		beds[i+1].area = partOf(inside, bed.From, bed.To)
	}
	beds = bedsWithGround(beds, inside)
	for _, bed := range beds {
		if !harvests(farmer, bed.crop.Item) {
			return nil, ErrFieldFarmer
		}
	}
	site, err := newFieldSite(w)
	if err != nil {
		return nil, err
	}
	site.checkInside(p, inside, "", Area{})
	var tiles []TilePos
	for i := range inside.Size() {
		tiles = append(tiles, inside.Tile(i))
	}
	canCome := site.checkFarmer(p, site.grid, tiles, farmer)
	if p.fenceAsset != nil {
		opensTo := farmer
		if !canCome {
			opensTo = nil // said already; the preview shows a gate all the same
		}
		site.planFence(p, opensTo, placedBy, now)
	}
	site.sow(p, beds, inside, farmer, placedBy, now)
	switch n := len(p.Plants); {
	case n < minFieldPlants:
		p.problem(fieldTooSmall, "Too small for a field.")
	case n > MaxFieldPlants:
		p.problem(fieldTooLarge, fmt.Sprintf("Too large: %d plants, and a field has at most %d.", n, MaxFieldPlants))
	}
	if slices.ContainsFunc(p.Crops, func(c PlantedCrop) bool { return c.Crop == CornItem }) {
		site.planCrib(p, farmer, placedBy, now)
	}
	if canCome && (p.fenceAsset == nil || p.Gate != nil) {
		var planted []TilePos
		for _, o := range p.Plants {
			planted = append(planted, o.Pos.Tile())
		}
		site.checkFarmer(p, site.gridWith(p), planted, farmer)
	}
	return p, nil
}

// sownBed is a crop and its rectangle, which is empty when none of it is inside of the field.
type sownBed struct {
	crop fieldCrop
	area Area
}

// bedAt is the bed that a tile belongs to: the last one that covers it. The first bed is all of
// the field.
func bedAt(beds []sownBed, t TilePos) int {
	for i := len(beds) - 1; i > 0; i-- {
		if beds[i].area.Has(t.X, t.Y) {
			return i
		}
	}
	return 0
}

// bedsWithGround leaves out each bed that has no tile of its own, because it is outside of the
// field or later ones cover it. It counts for nothing then, not even for the lots. The first one,
// with the crop of the field, always stays.
func bedsWithGround(beds []sownBed, inside Area) []sownBed {
	has := make([]bool, len(beds))
	has[0] = true
	for i := range inside.Size() {
		has[bedAt(beds, inside.Tile(i))] = true
	}
	var out []sownBed
	for i, bed := range beds {
		if has[i] {
			out = append(out, bed)
		}
	}
	return out
}

// partOf is what of the rectangle with the corners a and b lies in area.
func partOf(area Area, a, b TilePos) Area {
	west, east := max(min(a.X, b.X), area.X), min(max(a.X, b.X), area.X+area.W-1)
	north, south := max(min(a.Y, b.Y), area.Y), min(max(a.Y, b.Y), area.Y+area.H-1)
	if east < west || south < north {
		return Area{}
	}
	return Area{X: west, Y: north, W: east - west + 1, H: south - north + 1}
}

// fieldLots draws the disorder of a field. The same outline and crops give the same lots.
func fieldLots(o Area, beds []sownBed) *rand.Rand {
	h := fnv.New64a()
	fmt.Fprint(h, o.X, o.Y, o.W, o.H, beds[0].crop.Item)
	for _, bed := range beds[1:] {
		fmt.Fprint(h, bed.area.X, bed.area.Y, bed.area.W, bed.area.H, bed.crop.Item)
	}
	return rand.New(rand.NewPCG(h.Sum64(), 1635))
}

// sow puts the plants inside, bed by bed, and the earth under them.
func (s *fieldSite) sow(p *FieldPlan, beds []sownBed, inside Area, farmer *Actor, placedBy string, now time.Time) {
	lots := fieldLots(p.Outline, beds)
	ground := make([][]TilePos, len(beds)) // the tiles of each bed
	for i := range inside.Size() {
		bed := bedAt(beds, inside.Tile(i))
		ground[bed] = append(ground[bed], inside.Tile(i))
	}
	for i, bed := range beds {
		before := len(p.Plants)
		s.sowBed(p, beds, i, lots, farmer, placedBy, now)
		sown := p.Plants[before:]
		if len(sown) == 0 {
			if i > 0 {
				p.problem(fieldTooSmall, "There is no room for "+strings.ToLower(bed.crop.Name)+" in the part that you drew.", ground[i]...)
			}
			continue
		}
		if n := slices.IndexFunc(p.Crops, func(c PlantedCrop) bool { return c.Crop == bed.crop.Item }); n >= 0 {
			p.Crops[n].Plants += len(sown)
		} else {
			p.Crops = append(p.Crops, PlantedCrop{Crop: bed.crop.Item, Name: bed.crop.Name, Plants: len(sown)})
		}
	}
	p.Earth = raggedEarth(inside, p.Plants, lots)
}

// raggedEarth is the ground under a field: all of inside, with an edge that has gaps where no
// plant stands, as that of the old fields has.
func raggedEarth(inside Area, plants []*VillageObject, lots *rand.Rand) []TilePos {
	planted := map[TilePos]bool{}
	for _, plant := range plants {
		planted[plant.Pos.Tile()] = true
	}
	var earth []TilePos
	for i := range inside.Size() {
		t := inside.Tile(i)
		edge := t.X == inside.X || t.Y == inside.Y || t.X == inside.X+inside.W-1 || t.Y == inside.Y+inside.H-1
		corner := (t.X == inside.X || t.X == inside.X+inside.W-1) && (t.Y == inside.Y || t.Y == inside.Y+inside.H-1)
		bare := lots.IntN(5) > 0
		if !edge || planted[t] || bare && !corner {
			earth = append(earth, t)
		}
	}
	return earth
}

// sowBed puts the plants of one bed inside, where no later bed lies over it.
func (s *fieldSite) sowBed(p *FieldPlan, beds []sownBed, mine int, lots *rand.Rand, farmer *Actor, placedBy string, now time.Time) {
	crop, others := beds[mine].crop, p.Plants
	for _, at := range fieldSpots(crop, beds[mine].area, lots, nil) {
		// The lots of a plant are drawn before it is asked if there is room, so that a tree
		// more or less does not change all the others.
		lot := drawPlant(lots)
		if bedAt(beds, at.Tile()) != mine || !s.roomForPlant(p, at) || slices.ContainsFunc(others, func(o *VillageObject) bool {
			return math.Abs(o.Pos.X-at.X) < bedGap && math.Abs(o.Pos.Y-at.Y) < bedGap
		}) {
			continue
		}
		s.plant(p, crop, at, lot, farmer.ID, placedBy, now)
	}
}

// plantLots is what is drawn for one plant.
type plantLots struct {
	kind, age float64
	period    int
	isShock   bool
}

func drawPlant(lots *rand.Rand) plantLots {
	kind, age := lots.Float64(), lots.Float64()
	return plantLots{kind, age, lots.IntN(5), lots.IntN(3) == 0}
}

// plant puts one new plant into the plan.
func (s *fieldSite) plant(p *FieldPlan, crop fieldCrop, at WorldPos, lot plantLots, owner ActorID, placedBy string, now time.Time) {
	id := assetWheat
	switch crop.Item {
	case "carrots":
		id = assetCarrots
	case CornItem:
		id = cornKind(lot.isShock, lot.kind)
	}
	asset := s.w.Assets[id]
	if asset == nil {
		return
	}
	plant := newVillageObject(id, asset, at, "", placedBy, asset.DefaultState)
	plant.OwnerActorID = owner
	plant.Tags = []string{FieldTagPrefix + p.FieldID}
	standAtPlant(plant)
	nameSourceFromAsset(nil, plant, asset)
	s.age(plant, asset, lot.kind, lot.age, lot.period, now)
	p.Plants = append(p.Plants, plant)
}

// cornKind is which of the four plants stands in one place. In autumn "Corn" and "Corn 2" are
// the shocks. One shock holds the stalks of many plants, so that is about every third.
func cornKind(isShock bool, lot float64) AssetID {
	switch {
	case isShock && lot < 0.7:
		return assetCorn
	case isShock:
		return assetCorn2
	case lot < 0.2:
		return assetCorn3
	}
	return assetCorn4
}

// fieldSpots is where the plants would stand if nothing were in the way, in world pixels. line
// is where one of the rows or columns is, across them. nil puts them all into the middle.
func fieldSpots(crop fieldCrop, inside Area, lots *rand.Rand, line *float64) []WorldPos {
	from, to := inside.Pixels()
	// A plant's anchor stays this far inside, so that it stands on the field's own tiles.
	from.X, to.X, from.Y, to.Y = from.X+10, to.X-10, from.Y+12, to.Y-4
	between, along := to.X-from.X, to.Y-from.Y
	if crop.Rows {
		between, along = along, between
	}
	lines := int(between/crop.Between) + 1
	first := (between - float64(lines-1)*crop.Between) / 2 // what is left over goes to both sides
	if line != nil {
		edge := from.X
		if crop.Rows {
			edge = from.Y
		}
		first = math.Mod(math.Mod(*line-edge, crop.Between)+crop.Between, crop.Between)
		lines = max(0, int(math.Floor((between-first)/crop.Between))+1)
	}
	either := func(most float64) float64 { return math.Round((2*lots.Float64() - 1) * most) }
	var spots []WorldPos
	for i := range lines {
		for a := lots.Float64() * crop.Along; a <= along; a += crop.Along {
			b, c := first+float64(i)*crop.Between+either(crop.OffBetween), a+either(crop.OffAlong)
			b, c = min(max(b, 0), between), min(max(c, 0), along)
			at := WorldPos{X: math.Round(from.X + b), Y: math.Round(from.Y + c)}
			if crop.Rows {
				at = WorldPos{X: math.Round(from.X + c), Y: math.Round(from.Y + b)}
				if lots.IntN(4) == 0 {
					a += cornGap - crop.Along
				}
			}
			spots = append(spots, at)
		}
	}
	return spots
}

// roomForPlant says if a plant can stand at at: not on or close to a tree or a rock, and not
// right behind the gate.
func (s *fieldSite) roomForPlant(p *FieldPlan, at WorldPos) bool {
	tile := at.Tile()
	if p.Gate != nil {
		gate := p.Gate.Pos.Tile()
		asset := s.w.Assets[AssetFenceGate]
		if tile.X >= gate.X-asset.FootprintLeft && tile.X <= gate.X+asset.FootprintRight && absInt(tile.Y-gate.Y) == 1 {
			return false
		}
	}
	return s.clearOfThings(at)
}

// clearOfThings says if nothing stands on the tile of at, or close to it.
func (s *fieldSite) clearOfThings(at WorldPos) bool {
	tile := at.Tile()
	if len(s.on[tile]) > 0 {
		return false
	}
	for y := tile.Y - 1; y <= tile.Y+1; y++ {
		for x := tile.X - 1; x <= tile.X+1; x++ {
			for _, obj := range s.on[TilePos{X: x, Y: y}] {
				if math.Abs(obj.Pos.X-at.X) < 24 && math.Abs(obj.Pos.Y-at.Y) < 20 {
					return false
				}
			}
		}
	}
	return true
}

// age makes a new plant one of a field that has stood for a while. A plant from the catalog
// is ripe (seedRefreshesFromDefaults), and a field of those would be a gift that then ripens
// on one day for ever. So one in eight is ripe, and the others were cut at some time in the
// last period. The periods differ as those of the old wheat do, from 120 to 216 hours of 168.
//
// Corn has no stock and follows the year. After the harvest has begun it is laid out as
// stubble, which is how the engine knows a plant that was husked (corn_harvest.go): a field
// that is laid in October gives nothing that autumn.
func (s *fieldSite) age(plant *VillageObject, asset *Asset, lot, age float64, period int, now time.Time) {
	for _, r := range plant.Refreshes {
		if !r.IsFinite() || r.RefreshPeriodHours == nil {
			continue
		}
		hours := max(1, *r.RefreshPeriodHours*(5+period)/7)
		r.RefreshPeriodHours = &hours
		if lot < 1.0/8 {
			continue
		}
		none := 0
		cut := now.Add(-time.Duration(age * 0.95 * float64(hours) * float64(time.Hour)))
		r.AvailableQuantity, r.LastRefreshAt = &none, &cut
	}
	if month, _ := realMonthDay(s.w, now); month >= time.October && givesHarvest(asset) {
		if husked := monthState(asset, time.December, seasonLooksNow(s.w, now)); husked != "" {
			plant.CurrentState = husked
		}
	}
	plant.CurrentState = cmp.Or(lookNow(s.w, plant, now), plant.CurrentState)
}

// planCrib puts a crib beside the gate when the farmer has none, and says when the corn is
// more than his cribs hold.
func (s *fieldSite) planCrib(p *FieldPlan, farmer *Actor, placedBy string, now time.Time) {
	room, baskets := 0, 0
	cribs := cribsOf(s.w, farmer.ID)
	if p.Crib != nil { // the field's own, which the plan has taken up
		row, _ := gatherableSupply(p.Crib)
		cribs = append(cribs, row)
	}
	for _, row := range cribs {
		room += *row.MaxQuantity
	}
	room = cmp.Or(room, cribSize)
	for _, obj := range slices.Concat(slices.Collect(maps.Values(s.w.VillageObjects)), p.Kept, p.Plants) {
		if obj != nil && obj.OwnerActorID == farmer.ID && s.w.Assets[obj.AssetID] != nil {
			baskets += mostHarvest(s.w.Assets[obj.AssetID])
		}
	}
	if baskets > room {
		p.Warnings = append(p.Warnings, fmt.Sprintf(
			"%s's crib holds %d baskets, and all of the corn is %d. What does not fit by December 1 is lost.", farmer.DisplayName, room, baskets))
	}
	if len(cribs) > 0 {
		return
	}
	asset := s.w.Assets[AssetCornCrib]
	if asset == nil {
		p.problem(fieldNoCrib, "The catalog has no crib.")
		return
	}
	spot := s.cribSpot(p, asset, farmer, nil)
	if spot == nil {
		p.problem(fieldNoCrib, "There is no room for the crib near the field.")
		return
	}
	crib := newVillageObject(AssetCornCrib, asset, spot.Center(), "", placedBy, asset.DefaultState)
	crib.OwnerActorID = farmer.ID
	crib.DisplayName = asset.Name
	crib.Tags = []string{FieldTagPrefix + p.FieldID}
	x, y := 0, 1
	crib.LoiterOffsetX, crib.LoiterOffsetY = &x, &y
	// Empty until the first harvest, and with no period: it never fills by itself.
	none, most := 0, cribSize
	crib.Refreshes = []*ObjectRefresh{{AvailableQuantity: &none, MaxQuantity: &most, RefreshMode: RefreshModePeriodic, GatherItem: CornItem}}
	crib.CurrentState = cmp.Or(lookNow(s.w, crib, now), crib.CurrentState)
	p.Crib = crib
}

// mostHarvest is what one plant of asset gives in an autumn.
func mostHarvest(asset *Asset) int {
	most := 0
	for i := range asset.States {
		most = max(most, harvestOf(asset, asset.States[i].State))
	}
	return most
}

// cribSpot finds the free place for the crib that is nearest to the gate, outside of the
// outline and out of the way through the gate. Without a gate it is the one nearest to the
// side of the field where the farmer works. wish is a place that is better than all of them, if
// it is free.
func (s *fieldSite) cribSpot(p *FieldPlan, asset *Asset, farmer *Actor, wish *TilePos) *TilePos {
	o, work := p.Outline, workTile(s.w, farmer)
	door := TilePos{X: o.X + o.W/2, Y: o.Y + o.H - 1}
	if top := (TilePos{X: door.X, Y: o.Y}); work != nil && top.Manhattan(*work) < door.Manhattan(*work) {
		door = top
	}
	var way []TilePos // through the gate: the crib stands beside it, and not before it
	if p.Gate != nil {
		door = p.Gate.Pos.Tile()
		for _, t := range footprintTiles(door, s.w.Assets[AssetFenceGate]) {
			for y := t.Y - cribReach - 1; y <= t.Y+cribReach+1; y++ {
				way = append(way, TilePos{X: t.X, Y: y})
			}
		}
	}
	reach := max(cribReach, o.W/2+asset.FootprintLeft+asset.FootprintRight+1)
	free := func(at TilePos) bool {
		// The tiles it covers and the row before it, where the farmer stands.
		tiles := footprintTiles(at, asset)
		for dx := -asset.FootprintLeft; dx <= asset.FootprintRight; dx++ {
			tiles = append(tiles, TilePos{X: at.X + dx, Y: at.Y + asset.FootprintBottom + 1})
		}
		return !slices.ContainsFunc(tiles, func(t TilePos) bool {
			return o.Has(t.X, t.Y) || !s.grid.CanWalk(t.X, t.Y) || len(s.on[t]) > 0 || slices.Contains(way, t)
		})
	}
	var spots []TilePos
	for y := door.Y - cribReach; y <= door.Y+cribReach; y++ {
		for x := door.X - reach; x <= door.X+reach; x++ {
			if at := (TilePos{X: x, Y: y}); free(at) {
				spots = append(spots, at)
			}
		}
	}
	slices.SortStableFunc(spots, func(a, b TilePos) int { return cmp.Compare(a.Manhattan(door), b.Manhattan(door)) })
	if wish != nil && free(*wish) {
		spots = slices.Insert(spots, 0, *wish)
	}
	village := s.village(p)
	for _, spot := range spots[:min(len(spots), 12)] { // each look walks over the whole land
		p.Crib = &VillageObject{Pos: spot.Center()}
		now := partsOf(s.gridWith(p))
		p.Crib = nil
		// The farmer stands before it.
		if len(village.lost(now)) == 0 && village.ways(now, farmer)(TilePos{X: spot.X, Y: spot.Y + asset.FootprintBottom + 1}) {
			return &spot
		}
	}
	return nil
}

// planFieldFence works out a fence with a gate around a field that stands already. The line
// is the shortest that nothing stands on: next to the plants, and further out on a side where
// a tree is in the way. Only the plants count for it. The crib carries the field's tag too,
// and stands outside.
//
// MUST be called from inside a Command.Fn (reads world maps).
func planFieldFence(w *World, fieldID string, fence AssetID, placedBy string, now time.Time) (*FieldPlan, error) {
	asset := w.Assets[fence]
	if asset == nil {
		return nil, ErrUnknownAsset
	}
	if err := fenceAssetCheck(asset); err != nil {
		return nil, err
	}
	f, err := findField(w, fieldID)
	if err != nil {
		return nil, err
	}
	farmer := w.Actors[f.Owner]
	plan := func(o Area) *FieldPlan {
		return &FieldPlan{FieldID: fieldID, Outline: o, fenceAsset: asset}
	}
	closest := Area{X: f.planted.X - 1, Y: f.planted.Y - 1, W: f.planted.W + 2, H: f.planted.H + 2}
	if f.fenced {
		p := plan(closest)
		p.problem(fieldHasFence, "This field has a fence already.")
		return p, nil
	}
	if closest.W > MaxFieldSide || closest.H > MaxFieldSide {
		p := plan(Area{X: closest.X, Y: closest.Y})
		p.problem(fieldTooLarge, "The plants stand too far from each other for a fence.")
		return p, nil
	}
	site, err := newFieldSite(w)
	if err != nil {
		return nil, err
	}

	// Every line that goes out by 0 to fieldFenceReach tiles on each of the four sides, from the
	// shortest on. Most have something on them, which is seen at once.
	const ways = fieldFenceReach + 1
	var lines []Area
	for i := range ways * ways * ways * ways {
		west, north, east, south := i%ways, i/ways%ways, i/ways/ways%ways, i/ways/ways/ways
		if line := (Area{X: closest.X - west, Y: closest.Y - north, W: closest.W + west + east, H: closest.H + north + south}); line.W <= MaxFieldSide && line.H <= MaxFieldSide {
			lines = append(lines, line)
		}
	}
	slices.SortStableFunc(lines, func(a, b Area) int { return cmp.Compare(a.W+a.H, b.W+b.H) })
	own := fenceAssetTiles(w, asset.ID)
	tries := 0
	for _, o := range lines {
		ring := fenceRunTiles(TilePos{X: o.X, Y: o.Y}, TilePos{X: o.X + o.W - 1, Y: o.Y + o.H - 1})
		if slices.ContainsFunc(ring, func(t TilePos) bool {
			return own[t] == nil && (len(site.on[t]) > 0 || !site.grid.CanWalk(t.X, t.Y))
		}) {
			continue
		}
		if tries++; tries > 12 { // each look walks over the whole land
			break
		}
		if p := plan(o); site.fenceStanding(p, farmer, placedBy, now) {
			return p, nil
		}
	}
	// None is free: say what stands on the closest one.
	p := plan(closest)
	site.fenceStanding(p, farmer, placedBy, now)
	return p, nil
}

// fenceStanding plans the fence of a field that stands, on the outline of p, and says if
// there is no problem with it.
func (s *fieldSite) fenceStanding(p *FieldPlan, farmer *Actor, placedBy string, now time.Time) bool {
	o := p.Outline
	s.checkInside(p, Area{X: o.X + 1, Y: o.Y + 1, W: o.W - 2, H: o.H - 2}, p.FieldID, Area{})
	s.planFence(p, farmer, placedBy, now)
	return len(p.Problems) == 0
}
