package sim

import (
	"fmt"
	"testing"
	"time"
)

// What a page has at the end is what stands in the village, also when an object changes twice
// or goes in the step, or a subscriber changes one between two groups.
func TestTellStatesTogether(t *testing.T) {
	now := time.Date(2027, time.January, 15, 17, 0, 0, 0, time.UTC)
	w := &World{VillageObjects: map[VillageObjectID]*VillageObject{}}
	objects := make([]*VillageObject, 120)
	for i := range objects {
		id := VillageObjectID(fmt.Sprint(i))
		objects[i] = &VillageObject{ID: id, CurrentState: "summer"}
		w.VillageObjects[id] = objects[i]
	}
	page := map[VillageObjectID]string{}
	groups, single := 0, 0
	w.Subscribe(SubscriberFunc(func(w *World, evt Event) {
		switch e := evt.(type) {
		case *VillageObjectStateChanged:
			if !e.Grouped {
				single++
				page[e.ObjectID] = e.ToState
			}
		case *VillageObjectsChanged:
			groups++
			for _, o := range e.Objects {
				page[o.ID] = o.State
			}
			if groups == 1 {
				setVillageObjectStateInline(w, objects[110], "burnt")
			}
		}
	}))
	func() {
		defer tellStatesTogether(w, now)()
		func() {
			defer tellStatesTogether(w, now)() // a step within the step
			setVillageObjectStateInline(w, objects[0], "autumn")
		}()
		if groups != 0 {
			t.Error("the inner step tells")
		}
		for _, obj := range objects {
			setVillageObjectStateInline(w, obj, "winter")
		}
		delete(w.VillageObjects, "5")
	}()
	if groups != 3 || single != 1 || len(page) != 119 || page["0"] != "winter" || page["110"] != "burnt" {
		t.Errorf("%d groups and %d single ones tell of %d objects, 0 is %s, 110 is %s", groups, single, len(page), page["0"], page["110"])
	}

	// After a panic the pages know of what has changed, and the next change is told by itself.
	func() {
		defer func() { _ = recover() }()
		defer tellStatesTogether(w, now)()
		setVillageObjectStateInline(w, objects[7], "stump")
		panic("in the middle")
	}()
	setVillageObjectStateInline(w, objects[8], "stump")
	if page["7"] != "stump" || page["8"] != "stump" || single != 2 {
		t.Errorf("after a panic: %s, %s, %d single ones", page["7"], page["8"], single)
	}
}
