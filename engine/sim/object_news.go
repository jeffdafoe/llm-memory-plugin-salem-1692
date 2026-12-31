package sim

import (
	"slices"
	"time"
)

// object_news.go: how the pages hear of many objects that one step of the world lays, changes
// or removes (LLM-1635, LLM-1662).
//
// Each event of its own is a frame of its own, and a page is given up when 64 frames wait for
// it (clientSendBuffer in httpapi/hub.go). A season turns every tree in one step, and the
// largest fence is 400 pieces. So such a step tells of objectsPerEvent objects at a time: that
// is 16 frames when all 760 objects of a village change.

// objectsPerEvent is how many objects one event tells of.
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

// objectNews collects the objects that stand already and get another state, other tags or
// another place to stand at them in one step, for the pages to hear of together. The zero value is ready to use.
type objectNews struct {
	changed []*VillageObject
	has     map[VillageObjectID]bool
	places  bool // where they stand, where people stand at them, and whose they are is news too
}

func (n *objectNews) add(obj *VillageObject) {
	if n.has[obj.ID] {
		return
	}
	if n.has == nil {
		n.has = map[VillageObjectID]bool{}
	}
	n.has[obj.ID] = true
	n.changed = append(n.changed, obj)
}

// tell tells the pages how the collected objects are now. One that is gone since it was
// collected is left out. Each group is read only when its turn comes: a subscriber to the
// group before may have changed one of its objects again, and the older state must not go out
// after the newer one.
func (n *objectNews) tell(w *World, now time.Time) {
	standing := slices.DeleteFunc(n.changed, func(obj *VillageObject) bool { return w.VillageObjects[obj.ID] != obj })
	for some := range slices.Chunk(standing, objectsPerEvent) {
		evt := &VillageObjectsChanged{At: now}
		for _, obj := range some {
			evt.Objects = append(evt.Objects, ChangedObject{ID: obj.ID, State: obj.CurrentState, Tags: append([]string{}, obj.Tags...)})
			if n.places {
				place := &ChangedPlace{Owner: obj.OwnerActorID, Pos: obj.Pos, LoiterOffsetX: copyIntPtr(obj.LoiterOffsetX), LoiterOffsetY: copyIntPtr(obj.LoiterOffsetY)}
				place.EffectiveX, place.EffectiveY = EffectiveLoiterOffset(obj, w.Assets[obj.AssetID])
				evt.Objects[len(evt.Objects)-1].Place = place
			}
		}
		w.emit(evt)
	}
}

// tellStatesTogether is for a step that can change the state of many objects:
//
//	defer tellStatesTogether(w, now)()
//
// The call itself starts the collecting, and what it returns runs at the end of the step,
// also after a panic. In between setVillageObjectStateInline collects what it changes, and
// the pages hear of it in groups at the end. The subscribers in the engine still get each
// VillageObjectStateChanged at once.
//
// MUST be called from inside a Command.Fn.
func tellStatesTogether(w *World, now time.Time) (tell func()) {
	if w.stateNews != nil { // a step within such a step: the outer one tells
		return func() {}
	}
	news := &objectNews{}
	w.stateNews = news
	return func() {
		w.stateNews = nil
		news.tell(w, now)
	}
}
