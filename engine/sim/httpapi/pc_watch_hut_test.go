package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// A player climbs up, every page that loads meanwhile reads who is up there, and they come down.
func TestHandlePCWatchHut(t *testing.T) {
	w := seededWorld(t)
	seedPC(t, w, "pc-tester", "tester", 10, 10)
	seedOuthouse(t, w, "hut", 11, 10, false)
	seedOuthouse(t, w, "barrel", 9, 10, false)
	inWorld(t, w, func(w *sim.World) { w.VillageObjects["hut"].Tags = []string{sim.TagWatchHut} })
	srv := NewServer(w, okAuth{})
	const route = "/api/village/pc/watch-hut"
	watchedBy := func() string {
		t.Helper()
		inWorld(t, w, func(*sim.World) {}) // the snapshot is made after a command
		objects := objectsFromSnapshot(w.Published(), nil)
		return objects[slices.IndexFunc(objects, func(o ObjectDTO) bool { return o.ID == "hut" })].WatchedBy
	}
	for _, tc := range []struct {
		body string
		code int
		who  string
	}{
		{`{}`, http.StatusBadRequest, ""},
		{`{"object_id":"hut","moment":"jump"}`, http.StatusBadRequest, ""},
		{`{"object_id":"hut","moment":"play","x":1}`, http.StatusBadRequest, ""},
		{`{"object_id":"barrel","moment":"play"}`, http.StatusUnprocessableEntity, ""},
		{`{"object_id":"hut","moment":"play"}`, http.StatusOK, "pc-tester"},
		{`{"object_id":"hut","moment":"over","sheaves":21}`, http.StatusBadRequest, "pc-tester"},
		{`{"object_id":"hut","moment":"over","sheaves":-1}`, http.StatusBadRequest, "pc-tester"},
		{`{"object_id":"hut","moment":"over"}`, http.StatusOK, "pc-tester"},
		{`{"object_id":"hut","moment":"play"}`, http.StatusOK, "pc-tester"},
		{`{"object_id":"hut","moment":"down"}`, http.StatusOK, ""},
	} {
		if rec := post(t, srv, route, tc.body); rec.Code != tc.code {
			t.Errorf("%s: status %d %s, want %d", tc.body, rec.Code, rec.Body, tc.code)
		}
		if got := watchedBy(); got != tc.who {
			t.Errorf("after %s: watched by %q, want %q", tc.body, got, tc.who)
		}
	}
	seedPC(t, w, "pc-other", "other", 11, 10)
	inWorld(t, w, func(world *sim.World) { sim.TouchPCInput(world, "pc-other", world.Published().PublishedAt) })
	if _, err := w.Send(sim.PlayInWatchHut("pc-other", "hut", w.Published().PublishedAt)); err != nil {
		t.Fatal(err)
	}
	if rec := post(t, srv, route, `{"object_id":"hut","moment":"play"}`); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Somebody is up there already") {
		t.Errorf("in use: %d %s", rec.Code, rec.Body)
	}
}

// The end of a watch is answered with what it brought.
func TestHandlePCWatchHut_Pay(t *testing.T) {
	w := seededWorld(t)
	seedPC(t, w, "pc-tester", "tester", 10, 10)
	seedOuthouse(t, w, "hut", 11, 10, false)
	inWorld(t, w, func(w *sim.World) {
		w.VillageObjects["hut"].Tags = []string{sim.TagWatchHut}
		w.VillageObjects["hut"].OwnerActorID = ""
		w.Environment.TownChest = 500
	})
	srv := NewServer(w, okAuth{})
	for _, tc := range [][2]string{
		{`{"object_id":"hut","moment":"play"}`, `{}`},
		{`{"object_id":"hut","moment":"over","sheaves":10}`, `{"coins":6,"words":"The town pays you 6 coins."}`},
		{`{"object_id":"hut","moment":"over","sheaves":10}`, `{"coins":6,"words":"The town pays you 6 coins."}`},
		{`{"object_id":"hut","moment":"down"}`, `{}`},
	} {
		if rec := post(t, srv, "/api/village/pc/watch-hut", tc[0]); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != tc[1] {
			t.Errorf("%s: %d %s, want %s", tc[0], rec.Code, rec.Body, tc[1])
		}
	}
}

func TestTranslateWatchHutChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.WatchHutChanged{ObjectID: "hut", ActorID: "pc", Move: sim.WatchHutFell})
	if want := (watchHutChangedWireDTO{"hut", "pc", "fell"}); !ok || frame.Type != "watch_hut_changed" || frame.Data != want {
		t.Errorf("frame = %+v, %v", frame, ok)
	}
}
