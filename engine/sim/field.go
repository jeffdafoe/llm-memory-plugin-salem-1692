package sim

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
)

// field.go — LLM-1635. Laying a field, putting a fence around one that stands, and removing
// either. What a field looks like is worked out in field_plan.go.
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
	return Command{Fn: func(w *World) (any, error) {
		now := time.Now().UTC()
		p, err := planField(w, spec, placedBy, now)
		if err != nil {
			return nil, err
		}
		return lay(w, p, now)
	}}
}

// PlanFieldFence is the plan of a fence around a field that stands, for the preview.
func PlanFieldFence(fieldID string, fence AssetID, placedBy string) Command {
	return Command{Fn: func(w *World) (any, error) {
		return planFieldFence(w, fieldID, fence, placedBy, time.Now().UTC())
	}}
}

// FenceField puts a fence with a gate around a field that stands, all of it or nothing.
func FenceField(fieldID string, fence AssetID, placedBy string) Command {
	return Command{Fn: func(w *World) (any, error) {
		now := time.Now().UTC()
		p, err := planFieldFence(w, fieldID, fence, placedBy, now)
		if err != nil {
			return nil, err
		}
		return lay(w, p, now)
	}}
}

// lay puts what p has into the village.
func lay(w *World, p *FieldPlan, now time.Time) (*FieldPlan, error) {
	if len(p.Problems) > 0 {
		return nil, ErrFieldRefused{Plan: p}
	}
	laid := p.Parts()
	for _, obj := range laid {
		w.VillageObjects[obj.ID] = obj
		seedOwnedSource(w.Actors[obj.OwnerActorID], obj.ID, obj, now)
	}
	announceLaid(w, laid, now)
	if p.fenceAsset != nil {
		joinFenceRun(w, p.fenceAsset, p.occupied, p.fresh, p.shared, []string{FieldTagPrefix + p.FieldID, FenceRunTagPrefix + p.FieldID}, now)
	}
	return p, nil
}

// Parts is everything that the plan lays.
func (p *FieldPlan) Parts() []*VillageObject {
	parts := slices.Concat(p.Plants, p.Fence)
	for _, one := range []*VillageObject{p.Gate, p.Crib} {
		if one != nil {
			parts = append(parts, one)
		}
	}
	return parts
}

// objectsPerEvent is how many objects one event tells of. An event for each would be
// hundreds in one step of the world, and a page that is open in a browser is given up when 64
// wait for it (clientSendBuffer in httpapi/hub.go).
const objectsPerEvent = 50

func announceLaid(w *World, laid []*VillageObject, now time.Time) {
	for some := range slices.Chunk(laid, objectsPerEvent) {
		evt := &VillageObjectsLaid{At: now}
		for _, obj := range some {
			evt.Objects = append(evt.Objects, CloneVillageObject(obj))
		}
		w.emit(evt)
	}
}

func announceRemoved(w *World, removed []VillageObjectID, now time.Time) {
	for some := range slices.Chunk(removed, objectsPerEvent) {
		w.emit(&VillageObjectsRemoved{ObjectIDs: slices.Clone(some), At: now})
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
			if otherCornField(w, obj.OwnerActorID, fieldID) != nil {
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

// otherCornField is a plant with a harvest that belongs to owner and not to the field, nil
// when there is none.
func otherCornField(w *World, owner ActorID, fieldID string) *VillageObject {
	for _, id := range slices.Sorted(maps.Keys(w.VillageObjects)) {
		obj := w.VillageObjects[id]
		if obj != nil && owner != "" && obj.OwnerActorID == owner && !obj.HasTag(FieldTagPrefix+fieldID) &&
			w.Assets[obj.AssetID] != nil && givesHarvest(w.Assets[obj.AssetID]) {
			return obj
		}
	}
	return nil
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
	return Command{Fn: func(w *World) (any, error) {
		now := time.Now().UTC()
		out, parts, crib, err := fieldRemoval(w, fieldID)
		if err != nil {
			return nil, err
		}
		if crib != nil {
			moveToField(w, crib, fieldID, otherCornField(w, crib.OwnerActorID, fieldID), now)
		}
		removed, _, err := removeFenceRun(w, fieldID, now) // takes the gate too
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
		return out, nil
	}}
}

// moveToField gives a part of a field that goes away to the field of plant.
func moveToField(w *World, part *VillageObject, from string, plant *VillageObject, now time.Time) {
	part.Tags = slices.DeleteFunc(part.Tags, func(t string) bool { return t == FieldTagPrefix+from })
	for _, t := range plant.Tags {
		if strings.HasPrefix(t, FieldTagPrefix) && !part.HasTag(t) {
			part.Tags = append(part.Tags, t)
		}
	}
	w.emit(&VillageObjectTagsUpdated{ObjectID: part.ID, Tags: append([]string{}, part.Tags...), At: now})
}

// RemoveFieldFence takes the fence and the gate of a field away and leaves the plants. The
// result is a RemovedField with what went and what a neighbor's fence keeps.
func RemoveFieldFence(fieldID string) Command {
	return Command{Fn: func(w *World) (any, error) {
		now := time.Now().UTC()
		var out RemovedField
		for _, id := range objectsTagged(w, FenceRunTagPrefix+fieldID) {
			out.Gate = out.Gate || isFenceGateAsset(w.Assets[w.VillageObjects[id].AssetID])
		}
		removed, released, err := removeFenceRun(w, fieldID, now)
		if err != nil {
			return nil, err
		}
		announceRemoved(w, removed, now)
		out.Fence, out.Kept = len(removed), len(released)
		if out.Gate {
			out.Fence--
		}
		return out, nil
	}}
}
