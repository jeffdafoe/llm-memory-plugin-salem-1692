package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// An admin edits an asset while others ask for the assets, the objects, the map and
// their own player (LLM-1617). Run it with -race: Go then reports every place where one
// goroutine reads what another writes with no order between them.
//
// Without -race it still finds a half-done edit: each edit gives the same number to every
// side of the footprint and to both parts of the door, so an answer with two different
// numbers was read in the middle of one.
//
// It does not depend on timing. The edits go on until each reader has had its answers,
// so reads and edits always overlap, however slow the machine is.
func TestAssetEditsWhileRequestsRead(t *testing.T) {
	const asset, state = sim.AssetID("asset-x"), "lit"
	const readsEach = 25
	_, w, h := mapServer(t)

	edit := func(n int) {
		t.Helper()
		door := &n
		if n%5 == 0 {
			door = nil // a cleared door is what a reader could trip over
		}
		tag := sim.AddAssetStateTag(asset, state, "aaa")
		if n%2 == 0 {
			tag = sim.RemoveAssetStateTag(asset, state, "aaa")
		}
		low := 1
		for _, cmd := range []sim.Command{
			sim.SetAssetFootprint(asset, n, n, n, n),
			sim.SetAssetDoorOffset(asset, door, door),
			sim.SetAssetStandOffset(asset, door, door),
			sim.SetAssetVisibleWhenInside(asset, n%2 == 0),
			tag,
			sim.SetAssetRefreshDefaults(asset, []*sim.ObjectRefresh{{Attribute: "hunger", Amount: -1 - n, MaxQuantity: &low, AvailableQuantity: &low, RefreshMode: sim.RefreshModeContinuous}}),
		} {
			if _, err := w.Send(cmd); err != nil {
				t.Fatalf("edit %d: %v", n, err)
			}
		}
	}
	edit(1) // the seeded sides are not all the same

	assetsAreWhole := func(body []byte) {
		var assets []AssetDTO
		if err := json.Unmarshal(body, &assets); err != nil {
			t.Error(err)
			return
		}
		for _, a := range assets {
			if a.ID != string(asset) {
				continue
			}
			if f := a.Footprint; f.Left != f.Right || f.Left != f.Top || f.Left != f.Bottom {
				t.Errorf("half of an edit: footprint %+v", f)
			}
			if x, y := a.DoorOffsetX, a.DoorOffsetY; (x == nil) != (y == nil) || (x != nil && *x != *y) {
				t.Error("half of an edit: the parts of the door differ")
			}
		}
	}
	routes := []struct {
		method, path string
		check        func(body []byte)
	}{
		{http.MethodGet, "/api/village/assets", assetsAreWhole},
		{http.MethodGet, "/api/village/objects", nil},
		{http.MethodGet, adminMap, nil},
		{http.MethodPost, "/api/village/pc/me", nil},
	}

	var readers sync.WaitGroup
	var reading atomic.Int32
	reading.Store(int32(len(routes)))
	for _, route := range routes {
		readers.Go(func() {
			defer reading.Add(-1)
			for range readsEach {
				r := httptest.NewRequest(route.method, route.path, nil)
				r.Header.Set("Authorization", "Bearer tok")
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				if rec.Code != http.StatusOK {
					t.Errorf("%s = %d %s", route.path, rec.Code, rec.Body)
					return
				}
				if route.check != nil {
					route.check(rec.Body.Bytes())
				}
			}
		})
	}
	// A failed edit ends the test with Fatal, which must not leave the readers behind.
	defer readers.Wait()
	for n := 2; reading.Load() > 0; n++ {
		edit(n%7 + 1)
	}
}
