package sim

import (
	"cmp"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

// field.go — LLM-1635. Laying a field, making one of plants that stand already (LLM-1668),
// putting a fence around one that stands, and removing either. What a field looks like is worked out in field_plan.go.
//
// A FIELD IS A TAG. Every part of it, the plants, the pieces of the fence, the gate and the
// crib, carries field:<id>. There is no list of fields anywhere else, so a part that is moved
// or removed by hand needs nothing more.
//
// THE FENCE OF A FIELD IS A FENCE RUN WITH THE FIELD'S ID (fence.go): its pieces and the gate
// also carry fence-run:<id>. So removing that run takes the fence away and leaves the plants,
// and a piece that a neighbor's fence uses too stays for it.
//
// ALL OR NOTHING. Each command plans first and changes the village only when the plan has no
// problem. The ground is not part of it: the land is saved apart from the objects, so the
// HTTP route paints it after the field stands (httpapi/field_handlers.go).

// FieldTagPrefix starts the tag that all parts of one field carry.
const FieldTagPrefix = "field:"

// ErrFieldNotFound: nothing carries the field's tag, or no plant does.
var ErrFieldNotFound = errors.New("field not found")

// ErrFieldRefused is a field that cannot be laid. Plan says why.
type ErrFieldRefused struct{ Plan *FieldPlan }

func (e ErrFieldRefused) Error() string {
	texts := make([]string, len(e.Plan.Problems))
	for i, p := range e.Plan.Problems {
		texts[i] = p.Text
	}
	return "the field cannot be laid: " + strings.Join(texts, " ")
}

// FieldOption is a crop that can be laid, and who can have a field of it.
type FieldOption struct {
	Crop    ItemKind
	Name    string
	Farmers []FieldFarmer
}

// FieldFarmer is a villager who harvests a crop.
type FieldFarmer struct {
	ID   ActorID
	Name string
}

// FieldFence is a fence that a field can have.
type FieldFence struct {
	ID   AssetID
	Name string
}

// FieldOptions lists what there is to choose from. Pure over a published snapshot.
func FieldOptions(snap *Snapshot) (crops []FieldOption, fences []FieldFence) {
	for _, crop := range fieldCrops {
		option := FieldOption{Crop: crop.Item, Name: crop.Name}
		for id, a := range snap.Actors {
			if harvests(&Actor{Kind: a.Kind, RestockPolicy: a.RestockPolicy}, crop.Item) {
				option.Farmers = append(option.Farmers, FieldFarmer{ID: id, Name: a.DisplayName})
			}
		}
		slices.SortFunc(option.Farmers, func(a, b FieldFarmer) int {
			return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
		})
		crops = append(crops, option)
	}
	for id, asset := range snap.Assets {
		if asset != nil && fenceAssetCheck(asset) == nil {
			fences = append(fences, FieldFence{ID: id, Name: asset.Name})
		}
	}
	slices.SortFunc(fences, func(a, b FieldFence) int {
		if (a.ID == AssetZigzagFence) != (b.ID == AssetZigzagFence) { // the first choice
			if a.ID == AssetZigzagFence {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return crops, fences
}

// PlanField is the plan of a new field, for the preview. It changes nothing. The result is a
// *FieldPlan, with a problem or without.
func PlanField(spec FieldSpec, placedBy string) Command {
	return Command{Fn: func(w *World) (any, error) {
		return planField(w, spec, placedBy, time.Now().UTC())
	}}
}

// LayField lays a new field, all of it or nothing: with a problem it is ErrFieldRefused. A
// second press on the button finds the plants of the first one there and is refused. The
// farmer knows the field at once.
func LayField(spec FieldSpec, placedBy string) Command {
	return fieldCommand("Field laid", "", func(w *World) (any, error) {
		now := time.Now().UTC()
		p, err := planField(w, spec, placedBy, now)
		if err != nil {
			return nil, err
		}
		return lay(w, p, now)
	})
}

// PlanFieldFence is the plan of a fence around a field that stands, for the preview.
func PlanFieldFence(fieldID string, fence AssetID, placedBy string) Command {
	return Command{Fn: func(w *World) (any, error) {
		return planFieldFence(w, fieldID, fence, placedBy, time.Now().UTC())
	}}
}

// FenceField puts a fence with a gate around a field that stands, all of it or nothing.
func FenceField(fieldID string, fence AssetID, placedBy string) Command {
	return fieldCommand("Fence put up", fieldID, func(w *World) (any, error) {
		now := time.Now().UTC()
		p, err := planFieldFence(w, fieldID, fence, placedBy, now)
		if err != nil {
			return nil, err
		}
		return lay(w, p, now)
	})
}

// lay puts what p has into the village.
func lay(w *World, p *FieldPlan, now time.Time) (*FieldPlan, error) {
	if len(p.Problems) > 0 {
		return nil, ErrFieldRefused{Plan: p}
	}
	var news objectNews
	p.putUp(w, &news, now)
	news.tell(w, now)
	return p.detached(), nil
}

// putUp puts the new things of p into the village and tells of them. What it does to a fence that
// stands goes into news.
func (p *FieldPlan) putUp(w *World, news *objectNews, now time.Time) {
	laid := p.Parts()
	for _, obj := range laid {
		w.VillageObjects[obj.ID] = obj
		seedOwnedSource(w.Actors[obj.OwnerActorID], obj.ID, obj, now)
	}
	announceLaid(w, laid, now)
	if p.fenceAsset != nil {
		joinFenceRun(w, news, p.fenceAsset, p.occupied, p.fresh, p.shared, []string{FieldTagPrefix + p.FieldID, FenceRunTagPrefix + p.FieldID})
	}
}

// detached is the plan with copies of its objects. The objects themselves belong to the
// village now and change with it, while the caller reads the plan outside of the world's
// goroutine.
func (p *FieldPlan) detached() *FieldPlan {
	clones := func(objects []*VillageObject) []*VillageObject {
		var out []*VillageObject
		for _, obj := range objects {
			out = append(out, CloneVillageObject(obj))
		}
		return out
	}
	return &FieldPlan{FieldID: p.FieldID, Crops: p.Crops, Outline: p.Outline, Plants: clones(p.Plants), Fence: clones(p.Fence),
		Gate: CloneVillageObject(p.Gate), Crib: CloneVillageObject(p.Crib), Earth: p.Earth, Problems: p.Problems, Warnings: p.Warnings,
		Kept: clones(p.Kept), Gone: p.Gone, CribStands: p.CribStands}
}

// Parts is everything new that the plan lays.
func (p *FieldPlan) Parts() []*VillageObject {
	parts := slices.Concat(p.Plants, p.Fence)
	if p.Gate != nil {
		parts = append(parts, p.Gate)
	}
	if p.Crib != nil && !p.CribStands {
		parts = append(parts, p.Crib)
	}
	return parts
}

// plantReach is how far a plant may stand from the next one of the same field, in pixels each
// way: three tiles. In the old fields of the village it is two at most.
const plantReach = 96

// ErrNoLoosePlant is a thing that MakeField cannot begin with: it is no plant of a field crop, or
// it is part of a field already.
var ErrNoLoosePlant = errors.New("this is no plant that a field can be made of")

// ErrFieldChanged: the field, or the plants for one, are not as the owner of the village has seen
// them.
var ErrFieldChanged = errors.New("the field has been changed a moment ago")

// MadeField is what MakeField made one field of, or would make.
type MadeField struct {
	FieldID string // "" when nothing was done
	Crops   []PlantedCrop
	Plants  []VillageObjectID
	Key     string // stands for exactly these plants
}

// loosePlants is the plant with this id and all that stand with it: plants of a field crop with
// the same owner, each within plantReach of another one, and in no field yet. They may be of
// several crops, as Moses James's wheat and carrots are. It stops at one more than a field may
// have.
func loosePlants(w *World, id VillageObjectID) ([]*VillageObject, error) {
	first := w.VillageObjects[id]
	if first == nil {
		return nil, ErrNoLoosePlant
	}
	loose := map[VillageObjectID]*VillageObject{}
	for _, obj := range w.VillageObjects {
		if obj == nil || obj.OwnerActorID != first.OwnerActorID || obj.AttachedTo != "" || slices.ContainsFunc(obj.Tags, func(t string) bool { return strings.HasPrefix(t, FieldTagPrefix) }) {
			continue
		}
		if _, ok := cropOfPlant(obj.AssetID); ok {
			loose[obj.ID] = obj
		}
	}
	if loose[id] == nil {
		return nil, ErrNoLoosePlant
	}
	delete(loose, id)
	found := []*VillageObject{first}
	for i := 0; i < len(found); i++ { // found grows meanwhile
		for other, obj := range loose {
			if len(found) > MaxFieldPlants {
				return found, nil // too many, whatever else there is
			}
			if math.Abs(obj.Pos.X-found[i].Pos.X) <= plantReach && math.Abs(obj.Pos.Y-found[i].Pos.Y) <= plantReach {
				found = append(found, obj)
				delete(loose, other)
			}
		}
	}
	slices.SortFunc(found, func(a, b *VillageObject) int { return cmp.Compare(a.ID, b.ID) })
	return found, nil
}

// planMakeField says what MakeField would take in. With too many or too few it is
// ErrFieldRefused, as for a new field.
func planMakeField(w *World, id VillageObjectID) (MadeField, []*VillageObject, error) {
	var out MadeField
	plants, err := loosePlants(w, id)
	if err != nil {
		return out, nil, err
	}
	refused := &FieldPlan{}
	switch n := len(plants); {
	case n < minFieldPlants:
		refused.problem(fieldTooSmall, fmt.Sprintf("Too few plants for a field: %d.", n))
	case n > MaxFieldPlants:
		refused.problem(fieldTooLarge, fmt.Sprintf("More than %d plants stand here together, and a field has no more than that.", MaxFieldPlants))
	}
	if len(refused.Problems) > 0 {
		return out, nil, ErrFieldRefused{Plan: refused}
	}
	for _, crop := range fieldCrops {
		planted := PlantedCrop{Crop: crop.Item, Name: crop.Name}
		for _, obj := range plants {
			if its, _ := cropOfPlant(obj.AssetID); its.Item == crop.Item {
				planted.Plants++
			}
		}
		if planted.Plants > 0 {
			out.Crops = append(out.Crops, planted)
		}
	}
	key := fnv.New64a()
	for _, obj := range plants {
		out.Plants = append(out.Plants, obj.ID)
		fmt.Fprintln(key, obj.ID)
	}
	out.Key = fmt.Sprintf("%016x", key.Sum64())
	return out, plants, nil
}

// PlanMakeField says what MakeField would make one field of. The result is a MadeField.
func PlanMakeField(id VillageObjectID) Command {
	return Command{Fn: func(w *World) (any, error) {
		out, _, err := planMakeField(w, id)
		return out, err
	}}
}

// MakeField makes one field of plants that stand together and are in none: the plant with this
// id and its neighbors (loosePlants). They get the tag, and people stand right below each plant
// as in a new field (sowBed), or the last rows could not be harvested once a fence is around
// them. Everything else about them stays.
//
// key is the Key of PlanMakeField. With another one than now, a plant has come or gone since the
// question, and it is ErrFieldChanged.
func MakeField(id VillageObjectID, key string) Command {
	return fieldCommand("Plants made a field", "", func(w *World) (any, error) {
		out, plants, err := planMakeField(w, id)
		if err != nil {
			return nil, err
		}
		if key != out.Key {
			return nil, ErrFieldChanged
		}
		out.FieldID = newUUIDv4()
		news := objectNews{places: true}
		for _, obj := range plants {
			obj.Tags = append(obj.Tags, FieldTagPrefix+out.FieldID)
			standAtPlant(obj)
			news.add(obj)
		}
		news.tell(w, time.Now().UTC())
		return out, nil
	})
}

// standAtPlant lets who harvests a plant stand at it. Two tiles south of it, where people stand
// by default, is outside of the fence for the last rows.
func standAtPlant(plant *VillageObject) {
	if len(plant.Refreshes) > 0 {
		x, y := 0, 1
		plant.LoiterOffsetX, plant.LoiterOffsetY = &x, &y
	}
}

// RemovedField is what RemoveField took away, or would take.
type RemovedField struct {
	Plants, Fence int
	Gate, Crib    bool
	Baskets       int  // of corn in that crib
	CribStays     bool // because the farmer has another field of corn
	Kept          int  // pieces of the fence that a neighbor's fence uses too
}

// fieldRemoval sorts the parts of a field for its removal.
func fieldRemoval(w *World, fieldID string) (out RemovedField, parts []VillageObjectID, crib *VillageObject, err error) {
	ids := objectsTagged(w, FieldTagPrefix+fieldID)
	if fieldID == "" || len(ids) == 0 {
		return out, nil, nil, ErrFieldNotFound
	}
	for _, id := range ids {
		if _, ok := w.Structures[StructureID(id)]; ok {
			return out, nil, nil, ErrVillageObjectIsStructure
		}
		obj := w.VillageObjects[id]
		asset := w.Assets[obj.AssetID]
		switch {
		case isFenceAsset(asset):
			if slices.ContainsFunc(FenceRunIDsOf(obj), func(run string) bool { return run != fieldID }) {
				out.Kept++
			} else {
				out.Fence++
			}
		case isFenceGateAsset(asset):
			out.Gate = true
			parts = append(parts, id)
		case asset != nil && ShowsItsStore(asset) && holdsCorn(obj):
			if _, other := otherCornField(w, obj.OwnerActorID, fieldID); other {
				out.CribStays, crib = true, obj
				continue
			}
			out.Crib = true
			row, _ := gatherableSupply(obj)
			out.Baskets += *row.AvailableQuantity
			parts = append(parts, id)
		default:
			if isCropAsset(asset) {
				out.Plants++
			}
			parts = append(parts, id)
		}
	}
	return out, parts, crib, nil
}

// otherCornField says if owner has corn with a harvest that is not part of the field, and
// gives the tag of the field that it is in. tag is "" when all of that corn was placed by hand
// and is in no field.
func otherCornField(w *World, owner ActorID, fieldID string) (tag string, ok bool) {
	if owner == "" {
		return "", false
	}
	for _, id := range slices.Sorted(maps.Keys(w.VillageObjects)) {
		obj := w.VillageObjects[id]
		if obj == nil || obj.OwnerActorID != owner || obj.HasTag(FieldTagPrefix+fieldID) ||
			w.Assets[obj.AssetID] == nil || !givesHarvest(w.Assets[obj.AssetID]) {
			continue
		}
		ok = true
		for _, t := range obj.Tags {
			if strings.HasPrefix(t, FieldTagPrefix) {
				return t, true
			}
		}
	}
	return "", ok
}

// CheckRemoveField says what RemoveField would take away, for the question before it.
func CheckRemoveField(fieldID string) Command {
	return Command{Fn: func(w *World) (any, error) {
		out, _, _, err := fieldRemoval(w, fieldID)
		return out, err
	}}
}

// RemoveField takes a field away as one thing. A piece of the fence that another fence uses
// too stays and joins that one. The crib stays when the farmer has another field of corn,
// because it is the only place that corn goes to (cribOf); it is then part of that field. The
// earth stays bare. What the villagers knew of the parts, they know no more.
func RemoveField(fieldID string) Command {
	return fieldCommand("Field removed", fieldID, func(w *World) (any, error) {
		now := time.Now().UTC()
		out, parts, crib, err := fieldRemoval(w, fieldID)
		if err != nil {
			return nil, err
		}
		if crib != nil {
			// Beside corn that is in no field the crib is in none either.
			crib.Tags = slices.DeleteFunc(crib.Tags, func(t string) bool { return t == FieldTagPrefix+fieldID })
			if tag, _ := otherCornField(w, crib.OwnerActorID, fieldID); tag != "" && !crib.HasTag(tag) {
				crib.Tags = append(crib.Tags, tag)
			}
			w.emit(&VillageObjectTagsUpdated{ObjectID: crib.ID, Tags: append([]string{}, crib.Tags...), At: now})
		}
		var news objectNews
		removed, _, err := removeFenceRun(w, &news, fieldID) // takes the gate too
		if err != nil && !errors.Is(err, ErrFenceRunNotFound) {
			return nil, err
		}
		for _, id := range parts {
			if w.VillageObjects[id] != nil {
				removed = append(removed, deleteObjectCascade(w, id)...)
			}
		}
		forgetPlaces(w, removed)
		announceRemoved(w, removed, now)
		news.tell(w, now)
		return out, nil
	})
}

// fieldFence counts the fence of a field for its removal.
func fieldFence(w *World, fieldID string) (out RemovedField, err error) {
	ids := objectsTagged(w, FenceRunTagPrefix+fieldID)
	if fieldID == "" || len(ids) == 0 {
		return out, ErrFenceRunNotFound
	}
	for _, id := range ids {
		obj := w.VillageObjects[id]
		switch {
		case isFenceGateAsset(w.Assets[obj.AssetID]):
			out.Gate = true
		case len(FenceRunIDsOf(obj)) > 1:
			out.Kept++
		default:
			out.Fence++
		}
	}
	return out, nil
}

// CheckRemoveFieldFence says what RemoveFieldFence would take away.
func CheckRemoveFieldFence(fieldID string) Command {
	return Command{Fn: func(w *World) (any, error) { return fieldFence(w, fieldID) }}
}

// RemoveFieldFence takes the fence and the gate of a field away and leaves the plants. The
// result is a RemovedField with what went and what a neighbor's fence keeps.
func RemoveFieldFence(fieldID string) Command {
	return fieldCommand("Fence removed", fieldID, func(w *World) (any, error) {
		now := time.Now().UTC()
		out, err := fieldFence(w, fieldID)
		if err != nil {
			return nil, err
		}
		var news objectNews
		removed, _, err := removeFenceRun(w, &news, fieldID)
		if err != nil {
			return nil, err
		}
		announceRemoved(w, removed, now)
		news.tell(w, now)
		return out, nil
	})
}
