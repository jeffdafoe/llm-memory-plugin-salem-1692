package sim

import (
	"cmp"
	"errors"
	"slices"
	"time"
)

// field_undo.go — LLM-1668. The last changes of the field tool can be taken back, the newest
// first.
//
// Each command of the tool runs in fieldCommand, which compares the village before with the
// village after it and remembers what it took away, moved or tagged, and what it added. So the
// commands need not know how to undo themselves. To take a step back is to put that right again.
//
// WHAT HAS HAPPENED SINCE STAYS. A plant that stood all the time keeps its stock of now, and only
// goes back to its place. One that was removed comes back with the stock that it had then.
//
// NOT EVERYTHING COMES BACK. The earth stays bare, as after a removal. When a thing of the step was
// changed in another way since, the step cannot be taken back any more. The list is not kept over a
// restart of the engine.

// MaxFieldSteps is how many changes can be taken back.
const MaxFieldSteps = 10

// Errors of UndoField.
var (
	ErrNoFieldStep   = errors.New("there is nothing to take back")
	ErrFieldStepLost = errors.New("something of it was changed in another way since, so it cannot be taken back any more")
)

// fieldStep is one change of the field tool.
type fieldStep struct {
	id, what string
	// before has the objects that it removed or changed, as they were. after has those that it
	// added or changed, as it left them.
	before, after map[VillageObjectID]*VillageObject
}

// FieldStep names the change that would be taken back next. ID is "" when there is none.
type FieldStep struct {
	ID   string
	What string // "Field changed (wheat and carrots)"
}

// UndoneField is what UndoField did, or would do.
type UndoneField struct {
	What       string
	Go, Return int // plants
	Baskets    int // of corn in a crib that goes
}

// samePlacing says if a tool of the editor has left an object as it is. The stock and the look
// change by themselves.
func samePlacing(a, b *VillageObject) bool {
	same := func(x, y *int) bool { return x == y || x != nil && y != nil && *x == *y }
	return a.Pos == b.Pos && a.OwnerActorID == b.OwnerActorID && a.AttachedTo == b.AttachedTo && slices.Equal(a.Tags, b.Tags) &&
		same(a.LoiterOffsetX, b.LoiterOffsetX) && same(a.LoiterOffsetY, b.LoiterOffsetY)
}

// fieldCommand is a command of the field tool that can be taken back. what says in a word or two
// what it does. fieldID is the field, "" for one that is only made by it.
func fieldCommand(what, fieldID string, do func(w *World) (any, error)) Command {
	return Command{Fn: func(w *World) (any, error) {
		was := make(map[VillageObjectID]*VillageObject, len(w.VillageObjects))
		for id, obj := range w.VillageObjects {
			was[id] = CloneVillageObject(obj)
		}
		f, _ := findField(w, fieldID)
		out, err := do(w)
		if err != nil {
			return out, err
		}
		step := fieldStep{id: newUUIDv4(), what: what, before: map[VillageObjectID]*VillageObject{}, after: map[VillageObjectID]*VillageObject{}}
		for id, old := range was {
			if old == nil {
				continue
			}
			switch obj := w.VillageObjects[id]; {
			case obj == nil:
				step.before[id] = old
			case !samePlacing(old, obj):
				step.before[id], step.after[id] = old, CloneVillageObject(obj)
			}
		}
		for id, obj := range w.VillageObjects {
			if obj != nil && was[id] == nil {
				step.after[id] = CloneVillageObject(obj)
			}
		}
		crops := f.Crops
		if len(crops) == 0 { // it is a new one: all of its plants are in the step
			crops = countCrops(sortedObjects(step.after))
		}
		if names := cropNames(crops); names != "" {
			step.what += " (" + names + ")"
		}
		w.fieldSteps = append(w.fieldSteps, step)
		w.fieldSteps = slices.Clone(w.fieldSteps[max(0, len(w.fieldSteps)-MaxFieldSteps):])
		return out, nil
	}}
}

func sortedObjects(objects map[VillageObjectID]*VillageObject) []*VillageObject {
	var out []*VillageObject
	for _, obj := range objects {
		if obj != nil {
			out = append(out, obj)
		}
	}
	slices.SortFunc(out, func(a, b *VillageObject) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// LastFieldStep is the change that UndoField would take back. The result is a FieldStep.
func LastFieldStep() Command {
	return Command{Fn: func(w *World) (any, error) {
		if len(w.fieldSteps) == 0 {
			return FieldStep{}, nil
		}
		last := w.fieldSteps[len(w.fieldSteps)-1]
		return FieldStep{ID: last.id, What: last.what}, nil
	}}
}

// planUndo looks if the newest step can be taken back, and says what that would do.
func planUndo(w *World, id string) (fieldStep, UndoneField, error) {
	if len(w.fieldSteps) == 0 {
		return fieldStep{}, UndoneField{}, ErrNoFieldStep
	}
	step := w.fieldSteps[len(w.fieldSteps)-1]
	if step.id != id {
		return step, UndoneField{}, ErrFieldChanged
	}
	out := UndoneField{What: step.what}
	var away []VillageObjectID // out of the way while the old places are looked at
	for oid, left := range step.after {
		now := w.VillageObjects[oid]
		if now == nil || !samePlacing(now, left) {
			w.fieldSteps = slices.Clone(w.fieldSteps[:len(w.fieldSteps)-1])
			return step, out, ErrFieldStepLost
		}
		if old := step.before[oid]; old == nil || old.Pos != left.Pos {
			away = append(away, oid)
		}
		if step.before[oid] == nil {
			if isCropAsset(w.Assets[now.AssetID]) {
				out.Go++
			} else if holdsCorn(now) {
				row, _ := gatherableSupply(now)
				out.Baskets += *row.AvailableQuantity
			}
		}
	}
	plan := &FieldPlan{}
	for _, obj := range sortedObjects(w.VillageObjects) {
		if step.after[obj.ID] == nil && step.after[obj.AttachedTo] != nil && step.before[obj.AttachedTo] == nil {
			// It would go with the thing that it hangs on, and nobody was asked about it.
			name := "Something"
			if asset := w.Assets[obj.AssetID]; asset != nil {
				name = obj.EffectiveDisplayName(asset.Name)
			}
			plan.problem(fieldThing, name+" was put onto a part of it since.", obj.Pos.Tile())
		}
	}
	var err error
	w.without(away, func() {
		var site *fieldSite
		if site, err = newFieldSite(w); err != nil {
			return
		}
		for _, old := range sortedObjects(step.before) {
			asset := w.Assets[old.AssetID]
			if step.after[old.ID] == nil && isCropAsset(asset) {
				out.Return++
			}
			if left := step.after[old.ID]; left != nil && left.Pos == old.Pos || old.AttachedTo != "" {
				continue // it stands there now, or hangs on something that does
			}
			for _, t := range footprintTiles(old.Pos.Tile(), asset) {
				site.checkOldPlace(plan, t, asset != nil && asset.IsObstacle)
			}
		}
	})
	if err != nil {
		return step, out, err
	}
	if len(plan.Problems) > 0 {
		return step, out, ErrFieldRefused{Plan: plan}
	}
	return step, out, nil
}

// checkOldPlace looks if a thing can come back to a tile. What grows there by itself may stand
// among plants, as it may in a new field.
func (s *fieldSite) checkOldPlace(p *FieldPlan, t TilePos, solid bool) {
	if !s.checkGround(p, t) {
		return
	}
	for _, obj := range s.on[t] {
		if solid || !staysInField(obj, s.w.Assets[obj.AssetID]) {
			p.problem(fieldThing, s.nameOf(obj)+" is in the way.", t)
		}
	}
}

// PlanUndoField says what UndoField would do. id is that of LastFieldStep.
func PlanUndoField(id string) Command {
	return Command{Fn: func(w *World) (any, error) {
		_, out, err := planUndo(w, id)
		return out, err
	}}
}

// UndoField takes the newest change of the field tool back, all of it or nothing. With another id
// than that of the newest one it is ErrFieldChanged: somebody has changed a field meanwhile.
func UndoField(id string) Command {
	return Command{Fn: func(w *World) (any, error) {
		step, out, err := planUndo(w, id)
		if err != nil {
			return nil, err
		}
		now := time.Now().UTC()
		// The fences that lose or get a piece choose their pictures again there and beside it.
		fences := map[AssetID][]TilePos{}
		touch := func(obj *VillageObject) {
			if isFenceAsset(w.Assets[obj.AssetID]) {
				at := obj.Pos.Tile()
				around := fenceNeighbourTiles(at)
				fences[obj.AssetID] = append(append(fences[obj.AssetID], at), around[:]...)
			}
		}
		news := objectNews{places: true}
		var removed []VillageObjectID
		for _, left := range sortedObjects(step.after) {
			touch(left)
			if step.before[left.ID] == nil && w.VillageObjects[left.ID] != nil {
				removed = append(removed, deleteObjectCascade(w, left.ID)...)
			}
		}
		var back []*VillageObject
		for _, old := range sortedObjects(step.before) {
			touch(old)
			obj := w.VillageObjects[old.ID]
			if obj == nil {
				obj = CloneVillageObject(old)
				w.VillageObjects[obj.ID] = obj
				back = append(back, obj)
			} else {
				obj.Pos, obj.OwnerActorID = old.Pos, old.OwnerActorID
				obj.Tags = append([]string{}, old.Tags...)
				obj.LoiterOffsetX, obj.LoiterOffsetY = copyIntPtr(old.LoiterOffsetX), copyIntPtr(old.LoiterOffsetY)
				news.add(obj)
			}
			seedOwnedSource(w.Actors[obj.OwnerActorID], obj.ID, obj, now)
		}
		for id, tiles := range fences {
			refenceTiles(w, &news, w.Assets[id], fenceAssetTiles(w, id), tiles)
		}
		for _, obj := range back { // time has gone on, and perhaps it snows
			obj.CurrentState = cmp.Or(lookNow(w, obj, now), obj.CurrentState)
		}
		w.fieldSteps = slices.Clone(w.fieldSteps[:len(w.fieldSteps)-1])
		forgetPlaces(w, removed)
		announceRemoved(w, removed, now)
		announceLaid(w, back, now)
		news.tell(w, now)
		return out, nil
	}}
}
