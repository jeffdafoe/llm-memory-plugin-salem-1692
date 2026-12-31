package sim

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// field_change.go — LLM-1668. A field that stands is made larger or smaller, or is moved, as one
// thing.
//
// WHAT STANDS IS KEPT. A plant that is still inside of the new outline stays, with its id, its
// stock and its age. New ones are sown only on ground that was not the field's before, and those
// outside of the outline go. New ground gets the crop that stands nearest to it, so a field of
// several crops goes on on each side with what is there.
//
// THE FENCE IS LAID AGAIN. The pictures of the zigzag depend on odd and even tiles, and the gate
// needs its place again. A piece that a neighbor's fence uses too stays for that one.
//
// THE PLAN SEES THE VILLAGE WITHOUT THE FIELD (without), so that the field is not in its own way.
// Then all the rules of a new field hold (field_plan.go).

// FieldChange is what the owner of the village has drawn over a field that stands.
type FieldChange struct {
	FieldID string
	// Key is that of the field that he saw (StandingField). With another one now, somebody has
	// changed the field meanwhile, and Shift would move the plants to a wrong place.
	Key string
	// Shift is how far the whole field is moved. The new outline is on the land after that.
	Shift    TileOffset
	From, To TilePos
}

// StandingField is a field as it stands.
type StandingField struct {
	FieldID string
	Outline Area // the line of its fence, or without one the ground that its plants stand on
	Crops   []PlantedCrop
	Fence   AssetID       // "" without one
	Owner   ActorID       // of its plants
	Key     string        // stands for its parts, their places and the owner, and not for what grows on them
	Farmer  string        // the owner's name
	Takers  []FieldFarmer // to whom it can be given (field_give.go)

	plants  []*VillageObject
	crib    *VillageObject
	gate    *VillageObject
	fenced  bool // a gate alone counts too
	planted Area // the smallest rectangle around the plants
	own     []VillageObjectID
}

// findField looks for the parts of a field.
func findField(w *World, fieldID string) (StandingField, error) {
	f := StandingField{FieldID: fieldID}
	var plants, pieces []TilePos
	for _, id := range objectsTagged(w, FieldTagPrefix+fieldID) {
		obj := w.VillageObjects[id]
		asset := w.Assets[obj.AssetID]
		switch {
		case isCropAsset(asset):
			f.plants, plants, f.own = append(f.plants, obj), append(plants, obj.Pos.Tile()), append(f.own, id)
			f.Owner = obj.OwnerActorID
		case isFenceAsset(asset):
			f.Fence, f.fenced, pieces = asset.ID, true, append(pieces, obj.Pos.Tile())
			if len(FenceRunIDsOf(obj)) < 2 {
				f.own = append(f.own, id)
			}
		case isFenceGateAsset(asset):
			f.fenced, f.gate, f.own = true, obj, append(f.own, id)
		case f.crib == nil && asset != nil && ShowsItsStore(asset) && holdsCorn(obj):
			f.crib = obj
		}
	}
	if fieldID == "" || len(plants) == 0 {
		return f, ErrFieldNotFound
	}
	f.planted = around(plants)
	f.Outline = f.planted
	if f.Fence != "" {
		// Pieces can have been taken away by hand, and the plants are always inside.
		f.Outline = around(append(pieces, TilePos{X: f.planted.X - 1, Y: f.planted.Y - 1}, TilePos{X: f.planted.X + f.planted.W, Y: f.planted.Y + f.planted.H}))
	}
	f.Crops = countCrops(f.plants)
	key := fnv.New64a()
	for _, id := range objectsTagged(w, FieldTagPrefix+fieldID) {
		fmt.Fprintln(key, id, w.VillageObjects[id].Pos, w.VillageObjects[id].OwnerActorID)
	}
	f.Key = fmt.Sprintf("%016x", key.Sum64())
	return f, nil
}

// around is the smallest rectangle with all of tiles in it.
func around(tiles []TilePos) Area {
	a, b := tiles[0], tiles[0]
	for _, t := range tiles {
		a, b = TilePos{X: min(a.X, t.X), Y: min(a.Y, t.Y)}, TilePos{X: max(b.X, t.X), Y: max(b.Y, t.Y)}
	}
	return Area{X: a.X, Y: a.Y, W: b.X - a.X + 1, H: b.Y - a.Y + 1}
}

// countCrops counts plants by their crop, in the order of the editor's list.
func countCrops(plants ...[]*VillageObject) []PlantedCrop {
	var out []PlantedCrop
	for _, crop := range fieldCrops {
		n := 0
		for _, obj := range slices.Concat(plants...) {
			if its, _ := cropOfPlant(obj.AssetID); its.Item == crop.Item {
				n++
			}
		}
		if n > 0 {
			out = append(out, PlantedCrop{Crop: crop.Item, Name: crop.Name, Plants: n})
		}
	}
	return out
}

// LookAtField says how a field stands. The result is a StandingField.
func LookAtField(fieldID string) Command {
	return Command{Fn: func(w *World) (any, error) {
		f, err := findField(w, fieldID)
		if err != nil {
			return nil, err
		}
		out := StandingField{FieldID: f.FieldID, Outline: f.Outline, Crops: f.Crops, Fence: f.Fence, Owner: f.Owner, Key: f.Key, Takers: fieldTakers(w, f)}
		if farmer := w.hereOrAway(f.Owner); farmer != nil {
			out.Farmer = farmer.DisplayName
		}
		return out, nil
	}}
}

// without calls look with some objects out of the village, and puts them back. Nobody sees the
// village in between: the world does one step at a time.
func (w *World) without(ids []VillageObjectID, look func()) {
	out := map[VillageObjectID]*VillageObject{}
	for _, id := range ids {
		if obj := w.VillageObjects[id]; obj != nil {
			out[id] = obj
			delete(w.VillageObjects, id)
		}
	}
	defer func() {
		for id, obj := range out {
			w.VillageObjects[id] = obj
		}
	}()
	look()
}

// inner is what of an outline is planted.
func inner(outline Area, fenced bool) Area {
	if !fenced {
		return outline
	}
	return Area{X: outline.X + 1, Y: outline.Y + 1, W: outline.W - 2, H: outline.H - 2}
}

// planFieldChange works out how a field would stand after a change.
//
// MUST be called from inside a Command.Fn (reads world maps, and takes the field out of them for
// the time of the look).
func planFieldChange(w *World, c FieldChange, placedBy string, now time.Time) (*FieldPlan, error) {
	f, err := findField(w, c.FieldID)
	if err != nil {
		return nil, err
	}
	if f.Key != c.Key {
		return nil, ErrFieldChanged
	}
	p := &FieldPlan{FieldID: c.FieldID, fenceAsset: w.Assets[f.Fence]}
	land := w.Terrain.Where()
	if !land.Has(c.From.X, c.From.Y) || !land.Has(c.To.X, c.To.Y) || absInt(c.Shift.DX) > land.W || absInt(c.Shift.DY) > land.H {
		p.problem(fieldOffLand, "The outline goes over the edge of the land.")
		return p, nil
	}
	var ok bool
	if p.Outline, ok = fieldArea(c.From, c.To); !ok {
		p.problem(fieldTooLarge, fmt.Sprintf("Too large: a side has at most %d tiles.", MaxFieldSide))
		return p, nil
	}
	inside := inner(p.Outline, p.fenceAsset != nil)
	if inside.W < 2 || inside.H < 2 {
		p.problem(fieldTooSmall, "Too small for a field.")
		return p, nil
	}
	own := f.own
	// The crib goes with a field that is moved, and out of the way of one that grows over it.
	crib := f.crib
	if crib != nil && c.Shift == (TileOffset{}) && !slices.ContainsFunc(footprintTiles(crib.Pos.Tile(), w.Assets[crib.AssetID]), func(t TilePos) bool { return p.Outline.Has(t.X, t.Y) }) {
		crib = nil
	}
	if crib != nil {
		own = append(slices.Clone(own), crib.ID)
	}
	for _, obj := range sortedObjects(w.VillageObjects) {
		if obj.AttachedTo != "" && slices.Contains(own, obj.AttachedTo) {
			// It would go with a piece of the old fence, or stay behind when its plant moves.
			p.problem(fieldThing, objectName(w, obj)+" hangs on a part of the field.", obj.Pos.Tile())
		}
	}
	w.without(own, func() {
		var site *fieldSite
		if site, err = newFieldSite(w); err == nil {
			site.replan(p, f, c.Shift, inside, crib, placedBy, now)
		}
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// replan fills p in. crib is the field's when it has to find a new place, nil otherwise.
func (s *fieldSite) replan(p *FieldPlan, f StandingField, shift TileOffset, inside Area, crib *VillageObject, placedBy string, now time.Time) {
	farmer := s.w.Actors[f.Owner]
	was := inner(f.Outline, p.fenceAsset != nil)
	s.checkInside(p, inside, "", was)
	var tiles []TilePos
	for i := range inside.Size() {
		tiles = append(tiles, inside.Tile(i))
	}
	canCome := s.checkFarmer(p, s.grid, tiles, farmer)
	if p.fenceAsset != nil {
		opensTo := farmer
		if !canCome {
			opensTo = nil // said already; the preview shows a gate all the same
		}
		s.planFence(p, opensTo, placedBy, now)
	}

	// Where the field's old ground comes to lie, and its plants on it.
	moved := Area{X: was.X + shift.DX, Y: was.Y + shift.DY, W: was.W, H: was.H}
	var stood []*VillageObject
	for _, obj := range f.plants {
		there := CloneVillageObject(obj)
		there.Pos.X += float64(shift.DX * TileSize)
		there.Pos.Y += float64(shift.DY * TileSize)
		stood = append(stood, there)
	}
	s.keepPlants(p, stood, inside, shift != TileOffset{})
	s.sowNewGround(p, stood, inside, moved, f.Owner, placedBy, now)
	p.Crops = countCrops(p.Kept, p.Plants)
	switch n := len(p.Kept) + len(p.Plants); {
	case n < minFieldPlants:
		p.problem(fieldTooSmall, "Too small for a field.")
	case n > MaxFieldPlants:
		p.problem(fieldTooLarge, fmt.Sprintf("Too large: %d plants, and a field has at most %d.", n, MaxFieldPlants))
	}

	if crib != nil {
		wish := crib.Pos.Tile().Add(shift)
		if spot := s.cribSpot(p, s.w.Assets[crib.AssetID], farmer, &wish); spot != nil {
			p.Crib, p.CribStands = CloneVillageObject(crib), true
			p.Crib.Pos.X += float64((spot.X - crib.Pos.Tile().X) * TileSize)
			p.Crib.Pos.Y += float64((spot.Y - crib.Pos.Tile().Y) * TileSize)
		} else {
			p.problem(fieldNoCrib, "There is no room for the crib near the field.")
		}
	}
	if farmer != nil && slices.ContainsFunc(countCrops(p.Plants), func(c PlantedCrop) bool { return c.Crop == CornItem }) {
		s.planCrib(p, farmer, placedBy, now)
	}
	if canCome && (p.fenceAsset == nil || p.Gate != nil) {
		var planted []TilePos
		for _, o := range slices.Concat(p.Kept, p.Plants) {
			planted = append(planted, o.Pos.Tile())
		}
		s.checkFarmer(p, s.gridWith(p), planted, farmer)
	}

	// The ground that was field stays as it is, but for its ragged edge, which is not the edge
	// any more.
	lots := changeLots(p)
	core := Area{X: moved.X + 1, Y: moved.Y + 1, W: moved.W - 2, H: moved.H - 2}
	for _, t := range raggedEarth(inside, slices.Concat(p.Kept, p.Plants), lots) {
		if shift != (TileOffset{}) || !core.Has(t.X, t.Y) {
			p.Earth = append(p.Earth, t)
		}
	}
}

// keepPlants sorts the plants into those that stay and those that go. When the field has moved, a
// plant that comes to stand on a tree or a rock goes to the nearest free place beside it.
func (s *fieldSite) keepPlants(p *FieldPlan, stood []*VillageObject, inside Area, moved bool) {
	var beside []*VillageObject
	for _, plant := range stood {
		switch at := plant.Pos.Tile(); {
		case !inside.Has(at.X, at.Y):
			p.Gone = append(p.Gone, plant.ID)
		case moved && !s.clearOfThings(plant.Pos):
			beside = append(beside, plant)
		default:
			p.Kept = append(p.Kept, plant)
		}
	}
	for _, plant := range beside {
		if spot := s.freeBeside(p, plant.Pos, inside); spot != nil {
			moved := *plant
			moved.Pos = *spot
			p.Kept = append(p.Kept, &moved)
		} else {
			p.Gone = append(p.Gone, plant.ID)
		}
	}
}

// freeBeside is the free place for a plant that is nearest to at, nil when there is none within
// three tiles.
func (s *fieldSite) freeBeside(p *FieldPlan, at WorldPos, inside Area) *WorldPos {
	const step, steps = 8, 3 * TileSize / 8
	var spots []WorldPos
	for y := -steps; y <= steps; y++ {
		for x := -steps; x <= steps; x++ {
			spots = append(spots, WorldPos{X: at.X + float64(x*step), Y: at.Y + float64(y*step)})
		}
	}
	slices.SortStableFunc(spots, func(a, b WorldPos) int { return cmp.Compare(farApart(a, at), farApart(b, at)) })
	for _, spot := range spots {
		if t := spot.Tile(); inside.Has(t.X, t.Y) && s.roomForPlant(p, spot) && !slices.ContainsFunc(p.Kept, func(o *VillageObject) bool {
			return math.Abs(o.Pos.X-spot.X) < bedGap && math.Abs(o.Pos.Y-spot.Y) < bedGap
		}) {
			return &spot
		}
	}
	return nil
}

// farApart is the square of the distance of two places.
func farApart(a, b WorldPos) float64 { return (a.X-b.X)*(a.X-b.X) + (a.Y-b.Y)*(a.Y-b.Y) }

// changeLots draws the disorder of the new ground, the same for the same change.
func changeLots(p *FieldPlan) *rand.Rand {
	h := fnv.New64a()
	fmt.Fprint(h, p.FieldID, p.Outline)
	return rand.New(rand.NewPCG(h.Sum64(), 1668))
}

// sowNewGround puts new plants on the ground that the field did not have: all of inside but old.
// stood is all of the old plants, also those that go, because they say which crop is nearest and
// where its rows run.
func (s *fieldSite) sowNewGround(p *FieldPlan, stood []*VillageObject, inside, old Area, owner ActorID, placedBy string, now time.Time) {
	nearest := func(at WorldPos) ItemKind {
		best := slices.MinFunc(stood, func(a, b *VillageObject) int { return cmp.Compare(farApart(a.Pos, at), farApart(b.Pos, at)) })
		crop, _ := cropOfPlant(best.AssetID)
		return crop.Item
	}
	lots := changeLots(p)
	for _, planted := range countCrops(stood) {
		crop, _ := fieldCropOf(planted.Crop)
		line := rowOf(crop, stood)
		for _, at := range fieldSpots(crop, inside, lots, &line) {
			lot := drawPlant(lots)
			if t := at.Tile(); old.Has(t.X, t.Y) || !s.roomForPlant(p, at) || nearest(at) != crop.Item {
				continue
			}
			if slices.ContainsFunc(slices.Concat(p.Kept, p.Plants), func(o *VillageObject) bool { return tooClose(crop, o, at) }) {
				continue
			}
			s.plant(p, crop, at, lot, owner, placedBy, now)
		}
	}
}

// tooClose says if a new plant of crop at at would stand in the way of o: closer than plants of
// one crop stand in their rows, or two crops beside each other.
func tooClose(crop fieldCrop, o *VillageObject, at WorldPos) bool {
	x, y := float64(bedGap), float64(bedGap)
	if its, _ := cropOfPlant(o.AssetID); its.Item == crop.Item {
		x, y = 0.7*crop.Between, 0.7*crop.Along
		if crop.Rows {
			x, y = y, x
		}
	}
	return math.Abs(o.Pos.X-at.X) < x && math.Abs(o.Pos.Y-at.Y) < y
}

// rowOf is where one of the rows or columns of the standing plants of a crop is, so that new ones
// go on in them. It is the middle of all of them on the circle of the distance between two rows.
func rowOf(crop fieldCrop, stood []*VillageObject) float64 {
	var sin, cos float64
	for _, o := range stood {
		if its, _ := cropOfPlant(o.AssetID); its.Item == crop.Item {
			across := o.Pos.X
			if crop.Rows {
				across = o.Pos.Y
			}
			y, x := math.Sincos(2 * math.Pi * across / crop.Between)
			sin, cos = sin+y, cos+x
		}
	}
	return math.Atan2(sin, cos) / (2 * math.Pi) * crop.Between
}

// PlanFieldChange is the plan of a change, for the preview. It changes nothing.
func PlanFieldChange(c FieldChange, placedBy string) Command {
	return Command{Fn: func(w *World) (any, error) {
		return planFieldChange(w, c, placedBy, time.Now().UTC())
	}}
}

// ChangeField makes a field larger or smaller, or moves it, all of it or nothing.
func ChangeField(c FieldChange, placedBy string) Command {
	return fieldCommand("Field changed", c.FieldID, func(w *World) (any, error) {
		now := time.Now().UTC()
		p, err := planFieldChange(w, c, placedBy, now)
		if err != nil {
			return nil, err
		}
		if len(p.Problems) > 0 {
			return nil, ErrFieldRefused{Plan: p}
		}
		news := objectNews{places: true}
		var removed []VillageObjectID
		if len(objectsTagged(w, FenceRunTagPrefix+c.FieldID)) > 0 {
			if removed, _, err = removeFenceRun(w, &news, c.FieldID); err != nil {
				return nil, err // nothing is removed yet
			}
		}
		for _, id := range p.Gone {
			removed = append(removed, deleteObjectCascade(w, id)...)
		}
		forgetPlaces(w, removed)
		announceRemoved(w, removed, now)
		stay := p.Kept
		if p.CribStands {
			stay = append(slices.Clone(stay), p.Crib)
		}
		for _, there := range stay {
			if obj := w.VillageObjects[there.ID]; obj != nil && obj.Pos != there.Pos {
				obj.Pos = there.Pos
				news.add(obj)
			}
		}
		p.putUp(w, &news, now)
		news.tell(w, now)
		return p.detached(), nil
	})
}

// cropNames is "wheat and carrots".
func cropNames(crops []PlantedCrop) string {
	var names []string
	for _, c := range crops {
		names = append(names, strings.ToLower(c.Name))
	}
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return strings.Join(names, "")
}
