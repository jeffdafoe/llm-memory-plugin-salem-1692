package sim

import (
	"cmp"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"slices"
	"strings"
	"time"
)

// field_give.go — LLM-1668. A field that stands is given to another farmer.
//
// All of its plants get the new owner in one step, and the crib too. The new farmer knows them at
// once, and the old one forgets them, so neither needs a restart of the engine.
//
// THE FORAGE LINE COMES WITH IT. Whoever has no line for a crop never harvests it (harvests), and
// only an operator can set one by hand. So the new farmer gets one for each crop of the field, with
// the limit that the old one has. The old one keeps his: without plants of his own it sends him
// nowhere, and with it he can get a field again.
//
// WHO CAN HAVE IT: a villager with a place of work. Somebody who buys or makes one of the crops
// cannot. A villager has one line for each good, so the miller would stop buying wheat.

// ErrFieldTaker is a villager who cannot have the field.
var ErrFieldTaker = errors.New("this villager cannot have the field")

// GivenField is the part of a FieldPlan that says what a field brings to the new farmer.
type GivenField struct {
	From, To string // names; From is "" for a field that was nobody's
	Lines    []GivenLine
	// Crib says what becomes of the crib of the field: it "goes" with it, or "stays" with the old
	// farmer, who has other corn. "" when it has none. A new one is in FieldPlan.Crib.
	Crib    string
	Baskets int // of corn in a crib that goes
	// Key stands for the field as it is and for all of this but the baskets. GiveField wants it back:
	// what becomes of the crib hangs on other corn too, of which the field's own key knows nothing.
	Key string

	to    ActorID
	fresh []ItemKind // the lines that the new farmer did not have
}

// GivenLine is how much of a crop the new farmer will keep at most.
type GivenLine struct {
	Name string
	Max  int
}

// hereOrAway is somebody of the village, also while he is in another one, nil for nobody.
func (w *World) hereOrAway(id ActorID) *Actor { return cmp.Or(w.Actors[id], w.AwayActors[id]) }

// canTake says if a could be the farmer of a field with these crops.
func canTake(w *World, a *Actor, crops []PlantedCrop) bool {
	if a == nil || !isAgentNPC(a) || a.VisitorState != nil || w.VillageObjects[VillageObjectID(a.WorkStructureID)] == nil {
		return false
	}
	_, hasPlace := findRestockAddSlug(a)
	for _, crop := range crops {
		if harvests(a, crop.Crop) {
			continue
		}
		if !hasPlace || a.RestockPolicy != nil && slices.ContainsFunc(a.RestockPolicy.Restock, func(e RestockEntry) bool { return e.Item == crop.Crop }) {
			return false
		}
	}
	return true
}

// fieldTakers is everybody to whom the field can be given.
func fieldTakers(w *World, f StandingField) []FieldFarmer {
	var out []FieldFarmer
	for id, a := range w.Actors {
		if id != f.Owner && canTake(w, a, f.Crops) {
			out = append(out, FieldFarmer{ID: id, Name: a.DisplayName})
		}
	}
	slices.SortFunc(out, func(a, b FieldFarmer) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return out
}

// forageLimit is how much of item a gathers at most, 0 without a line.
func forageLimit(a *Actor, item ItemKind) int {
	if a != nil && a.RestockPolicy != nil {
		for _, e := range a.RestockPolicy.ForageEntries() {
			if e.Item == item {
				return e.Cap()
			}
		}
	}
	return 0
}

// planGiveField works out what the new farmer gets. key is that of the field as it was seen, or of
// an earlier plan (GivenField.Key).
//
// MUST be called from inside a Command.Fn (reads world maps, and gives the new farmer the crib for
// the time of the look).
func planGiveField(w *World, fieldID, key string, to ActorID, placedBy string, now time.Time) (*FieldPlan, error) {
	f, err := findField(w, fieldID)
	if err != nil {
		return nil, err
	}
	taker, old := w.Actors[to], w.hereOrAway(f.Owner)
	if to == f.Owner || !canTake(w, taker, f.Crops) {
		if key != f.Key {
			return nil, ErrFieldChanged // it may be his already
		}
		return nil, ErrFieldTaker
	}
	p := &FieldPlan{FieldID: fieldID, Outline: f.Outline, Crops: f.Crops, Given: &GivenField{To: taker.DisplayName, to: to}}
	if old != nil {
		p.Given.From = old.DisplayName
	}
	for _, crop := range f.Crops {
		limit := forageLimit(taker, crop.Crop)
		if limit == 0 {
			its, _ := fieldCropOf(crop.Crop)
			limit = cmp.Or(forageLimit(old, crop.Crop), its.Carry)
			p.Given.fresh = append(p.Given.fresh, crop.Crop)
		}
		p.Given.Lines = append(p.Given.Lines, GivenLine{Name: crop.Name, Max: limit})
	}
	site, err := newFieldSite(w)
	if err != nil {
		return nil, err
	}
	var tiles []TilePos
	for _, plant := range f.plants {
		tiles = append(tiles, plant.Pos.Tile())
	}
	canCome := site.checkFarmer(p, site.grid, tiles, taker)

	if f.crib != nil && f.crib.OwnerActorID == f.Owner { // that of somebody else stays as it is
		p.Given.Crib = "goes"
		if _, other := otherCornField(w, f.Owner, fieldID); other && f.Owner != "" {
			p.Given.Crib = "stays"
		} else {
			row, _ := gatherableSupply(f.crib)
			p.Given.Baskets = *row.AvailableQuantity
		}
	}
	if slices.ContainsFunc(f.Crops, func(c PlantedCrop) bool { return c.Crop == CornItem }) && canCome {
		// The corn is asked for as if the field were given already.
		given := f.plants
		if p.Given.Crib == "goes" {
			given = append(slices.Clone(given), f.crib)
		}
		w.asOwnedBy(to, given, func() {
			p.Gate = f.gate // the crib stands beside it
			site.planCrib(p, taker, placedBy, now)
			p.Gate = nil
		})
	}
	sum := fnv.New64a()
	fmt.Fprint(sum, f.Key, to, p.Given.Crib, p.Given.Lines, p.Given.fresh)
	if p.Crib != nil {
		fmt.Fprint(sum, p.Crib.AssetID, p.Crib.Pos)
	}
	p.Given.Key = fmt.Sprintf("%016x", sum.Sum64())
	if key != f.Key && key != p.Given.Key {
		return nil, ErrFieldChanged
	}
	return p, nil
}

// asOwnedBy calls look with the objects as if they were somebody's, and gives each back to whom it
// belongs. Nobody sees them in between: the world does one step at a time.
func (w *World) asOwnedBy(owner ActorID, objects []*VillageObject, look func()) {
	was := make([]ActorID, len(objects))
	for i, obj := range objects {
		was[i], obj.OwnerActorID = obj.OwnerActorID, owner
	}
	defer func() {
		for i, obj := range objects {
			obj.OwnerActorID = was[i]
		}
	}()
	look()
}

// PlanGiveField is the plan of GiveField, for the preview. It changes nothing.
func PlanGiveField(fieldID, key string, to ActorID, placedBy string) Command {
	return Command{Fn: func(w *World) (any, error) {
		return planGiveField(w, fieldID, key, to, placedBy, time.Now().UTC())
	}}
}

// GiveField gives a field to another farmer. key is that of the plan (GivenField.Key).
func GiveField(fieldID, key string, to ActorID, placedBy string) Command {
	return fieldCommand("Field given away", fieldID, func(w *World) (any, error) {
		now := time.Now().UTC()
		p, err := planGiveField(w, fieldID, key, to, placedBy, now)
		if err != nil {
			return nil, err
		}
		if key != p.Given.Key {
			return nil, ErrFieldChanged // the key of the field alone says nothing of what was shown
		}
		if len(p.Problems) > 0 {
			return nil, ErrFieldRefused{Plan: p}
		}
		f, err := findField(w, fieldID)
		if err != nil {
			return nil, err
		}
		taker := w.Actors[to]
		for i, line := range p.Given.Lines {
			if crop := f.Crops[i].Crop; slices.Contains(p.Given.fresh, crop) {
				if err := upsertRestockEntry(taker, crop, RestockSourceForage, line.Max); err != nil {
					return nil, fmt.Errorf("the forage line for %s: %w", crop, err) // canTake has looked for its place
				}
			}
		}
		RebuildRestockPolicy(taker)

		news := objectNews{places: true}
		parts := f.plants
		switch p.Given.Crib {
		case "goes":
			parts = append(slices.Clone(parts), f.crib)
		case "stays":
			leaveCrib(w, f.crib, fieldID)
			news.add(f.crib)
		}
		for _, obj := range parts {
			setOwner(w, obj, to, now)
			news.add(obj)
		}
		p.putUp(w, &news, now)
		news.tell(w, now)
		return p.detached(), nil
	})
}

// setOwner gives obj to somebody else, "" for nobody. The new owner knows it at once, and the old
// one does not know it any more, or he would go there from memory.
func setOwner(w *World, obj *VillageObject, to ActorID, now time.Time) {
	if obj.OwnerActorID != to {
		if old := w.hereOrAway(obj.OwnerActorID); old != nil {
			delete(old.KnownPlaces, PlaceRef(obj.ID)) // on a nil map this does nothing
		}
	}
	obj.OwnerActorID = to
	seedOwnedSource(w.hereOrAway(to), obj.ID, obj, now)
}

// leaveCrib takes a crib out of a field that goes away without it. Its farmer has other corn, and
// it is then part of that field. Beside corn that is in no field the crib is in none either, and
// also not in a field that has a crib already: a field has one at most (findField).
func leaveCrib(w *World, crib *VillageObject, fieldID string) {
	crib.Tags = slices.DeleteFunc(crib.Tags, func(t string) bool { return t == FieldTagPrefix+fieldID })
	tag, _ := otherCornField(w, crib.OwnerActorID, fieldID)
	if tag == "" || crib.HasTag(tag) {
		return
	}
	if other, err := findField(w, strings.TrimPrefix(tag, FieldTagPrefix)); err == nil && other.crib == nil {
		crib.Tags = append(crib.Tags, tag)
	}
}

// linesTaken is the lines that a step gave, for its undo.
type linesTaken struct {
	actor ActorID
	max   map[ItemKind]int
}

func linesOf(out any) linesTaken {
	p, _ := out.(*FieldPlan)
	if p == nil || p.Given == nil {
		return linesTaken{}
	}
	lines := linesTaken{actor: p.Given.to, max: map[ItemKind]int{}}
	for i, line := range p.Given.Lines {
		if crop := p.Crops[i].Crop; slices.Contains(p.Given.fresh, crop) {
			lines.max[crop] = line.Max
		}
	}
	return lines
}

// takeBack takes the lines away again, but for one that somebody has set otherwise since.
func (l linesTaken) takeBack(w *World) {
	a := w.hereOrAway(l.actor)
	for item, limit := range l.max {
		if forageLimit(a, item) != limit {
			continue
		}
		if _, err := dropRestockEntry(a, item); err != nil {
			log.Printf("sim/field: the forage line for %s of %s stays: %v", item, a.DisplayName, err)
		}
	}
	if a != nil && len(l.max) > 0 {
		RebuildRestockPolicy(a)
	}
}

// givenWords ends the name of a step with whom it was given to: "to Hannah Boggs".
func givenWords(out any) string {
	if p, _ := out.(*FieldPlan); p != nil && p.Given != nil {
		return " to " + strings.TrimSpace(p.Given.To)
	}
	return ""
}
