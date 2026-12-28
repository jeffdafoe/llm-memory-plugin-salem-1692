package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

// An admin edits an asset while others ask for the assets, the objects, the map and
// their own player (LLM-1617). Run it with -race: Go then reports every place where one
// goroutine reads what another writes with no order between them.
//
// Without -race it still finds a half-done edit: each edit gives the same number to every
// side of the footprint and to both parts of the door, so an answer with two different
// numbers was read in the middle of one.
//
// It does not depend on timing: no reader stops before many edits were made, and the
// edits go on until every reader has stopped. So each of them reads during the edits.
func TestAssetEditsWhileRequestsRead(t *testing.T) {
	const asset, state = sim.AssetID("asset-x"), "lit"
	const readsEach, editsEach = 25, 25
	_, w, h := mapServer(t)

	edit := func(n int) {
		t.Helper()
		door := &n
		if n == 5 {
			door = nil // a cleared door is what a reader could trip over
		}
		tag := sim.AddAssetStateTag(asset, state, "aaa")
		if n%2 == 0 {
			tag = sim.RemoveAssetStateTag(asset, state, "aaa")
		}
		full := 1
		for _, cmd := range []sim.Command{
			sim.SetAssetFootprint(asset, n, n, n, n),
			sim.SetAssetDoorOffset(asset, door, door),
			sim.SetAssetStandOffset(asset, door, door),
			sim.SetAssetVisibleWhenInside(asset, n%2 == 0),
			tag,
			sim.SetAssetRefreshDefaults(asset, []*sim.ObjectRefresh{{Attribute: "hunger", Amount: -n, MaxQuantity: &full, AvailableQuantity: &full, RefreshMode: sim.RefreshModeContinuous}}),
		} {
			if _, err := w.Send(cmd); err != nil {
				t.Fatalf("edit %d: %v", n, err)
			}
		}
	}

	// ask gets an answer and fills it into the given value. It reports false for a bad one.
	ask := func(method, path string, into any) bool {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
			return false
		}
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Errorf("%s: %v", path, err)
			return false
		}
		return true
	}
	// These three find the edited asset, or the Tavern that is made of it, and check that
	// no edit is in the answer by half.
	readAsset := func() (found AssetDTO, ok bool) {
		var all []AssetDTO
		if !ask(http.MethodGet, "/api/village/assets", &all) {
			return found, false
		}
		for _, a := range all {
			if a.ID == string(asset) {
				found, ok = a, true
			}
		}
		f, x, y := found.Footprint, found.DoorOffsetX, found.DoorOffsetY
		switch {
		case !ok:
			t.Errorf("%s is not among the assets", asset)
		case f.Left != f.Right || f.Left != f.Top || f.Left != f.Bottom:
			t.Errorf("half of an edit: footprint %+v", f)
		case (x == nil) != (y == nil) || (x != nil && *x != *y):
			t.Error("half of an edit: the parts of the door differ")
		}
		return found, ok
	}
	readObject := func() (found ObjectDTO, ok bool) {
		var all []ObjectDTO
		if !ask(http.MethodGet, "/api/village/objects", &all) {
			return found, false
		}
		for _, o := range all {
			if o.ID == "obj1" && o.AssetID == string(asset) {
				return o, true
			}
		}
		t.Error("the Tavern is not among the objects")
		return found, false
	}
	readOnMap := func() (found villagemap.Thing, ok bool) {
		var all VillageMapDTO
		if !ask(http.MethodGet, adminMap, &all) {
			return found, false
		}
		for _, thing := range all.Names {
			if thing.ID == "obj1" {
				found, ok = thing, true
			}
		}
		// The Tavern stands on tile (0,0).
		area, door := found.Area, found.Door
		switch {
		case !ok:
			t.Error("the Tavern is not on the map")
		case area.W != area.H || area.X != area.Y || area.W != 1-2*area.X:
			t.Errorf("half of an edit: on the map the Tavern has %+v", area)
		case door != nil && door.X != door.Y:
			t.Errorf("half of an edit: on the map the door is at %+v", *door)
		}
		return found, ok
	}
	// pc/me looks which named object the player stands at, and reads the asset for it.
	readMe := func() bool { return ask(http.MethodPost, "/api/village/pc/me", &struct{}{}) }

	// First with nobody else there: each route shows the edit that was just made.
	shows := func(n, loiterX, loiterY int) {
		t.Helper()
		edit(n)
		a, _ := readAsset()
		o, _ := readObject()
		m, _ := readOnMap()
		if a.Footprint.Left != n || o.EffectiveLoiterOffsetX != loiterX || o.EffectiveLoiterOffsetY != loiterY || m.Area.W != 2*n+1 {
			t.Errorf("after edit %d: footprint %+v, loiter (%d,%d), on the map %+v", n, a.Footprint, o.EffectiveLoiterOffsetX, o.EffectiveLoiterOffsetY, m.Area)
		}
		if n == 5 {
			if a.DoorOffsetX != nil || m.Door != nil {
				t.Errorf("after edit %d there is still a door", n)
			}
		} else if a.DoorOffsetX == nil || *a.DoorOffsetX != n || m.Door == nil || m.Door.X != n {
			t.Errorf("after edit %d the door is not where it was put", n)
		}
	}
	shows(5, 0, 7) // no door: people stand two tiles below the footprint
	shows(3, 4, 3) // a door in the south-east corner: one tile to the east of it, outside
	if t.Failed() {
		return
	}

	readers := []func() bool{
		func() bool { _, ok := readAsset(); return ok },
		func() bool { _, ok := readObject(); return ok },
		func() bool { _, ok := readOnMap(); return ok },
		readMe,
	}
	var done sync.WaitGroup
	var reading, edits atomic.Int32
	reading.Store(int32(len(readers)))
	for _, read := range readers {
		done.Go(func() {
			defer reading.Add(-1)
			for i := 0; i < readsEach || edits.Load() < editsEach; i++ {
				if !read() {
					return
				}
			}
		})
	}
	// Also when an edit ends the test with Fatal: let the readers go, and wait for them.
	defer func() {
		edits.Store(editsEach)
		done.Wait()
	}()
	for n := 0; reading.Load() > 0; n++ {
		edit(n%7 + 1)
		edits.Add(1)
	}
}
