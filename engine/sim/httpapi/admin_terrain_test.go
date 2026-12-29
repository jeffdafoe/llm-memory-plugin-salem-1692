package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1618: an admin of the village, who is no operator, makes the land bigger from the
// editor. The handlers are those of the umbilical (umbilical_terrain_test.go); these tests are
// about who gets in, and about what only the editor reads.

const adminLandRoute = "/api/village/admin/terrain"

// ownerServer is landServer for the village's admin without an operator's right.
func ownerServer(t *testing.T) (*Server, *landStore, func(path, body string, want int) map[string]any, func() umbilicalLandDTO) {
	t.Helper()
	srv, store, post, read := landServerFor(t, map[string][]string{}, adminLandRoute)
	seedAdmin(t, srv.world, "the-owner", "op")
	return srv, store, post, read
}

func TestAdminTerrain(t *testing.T) {
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer()) // the one of before, which is read here
	log.SetOutput(&logged)
	srv, store, post, read := ownerServer(t)
	h := srv.Handler()
	if rec := postReq(t, h, landRoute+"/grow", "tok", `{}`); rec.Code != http.StatusForbidden {
		t.Errorf("he is an operator: %d", rec.Code)
	}
	before := read()
	body := func(base string, dry bool) string {
		return fmt.Sprintf(`{"side":"north","count":20,"base":%q,"dry_run":%v}`, base, dry)
	}
	try := post("/grow", body(before.Version, true), http.StatusOK)
	if fmt.Sprint(try["land"]) != "map[h:224 w:260 x:-100 y:-156]" || fmt.Sprint(try["signs"]) != "[]" || read().Version != before.Version || len(store.writes) != 0 {
		t.Errorf("the dry run: %v", try)
	}
	if out := post("/undo-grow", fmt.Sprintf(`{"base":%q,"dry_run":true}`, before.Version), http.StatusConflict); out["code"] != "no_growth" {
		t.Errorf("without a growth: %v", out)
	}
	if out := post("/grow", fmt.Sprintf(`{"side":"east","count":1000,"base":%q,"dry_run":true}`, before.Version), http.StatusBadRequest); out["code"] != "too_large" {
		t.Errorf("a thousand columns: %v", out)
	}
	grown := post("/grow", body(before.Version, false), http.StatusOK)
	if out := post("/grow", body(before.Version, false), http.StatusConflict); out["code"] != "changed" || out["version"] != grown["version"] {
		t.Errorf("on the old land: %v", out)
	}

	// The brush paints a road on the new land, and saves it as always.
	land := slices.Clone(store.land.Data)
	for x := 60; x < 90; x++ {
		land[store.land.Index(x, -150)] = sim.TerrainDirt
	}
	if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", fmt.Sprintf(`{"width":260,"height":224,"data":%q,"base":%q}`,
		base64.StdEncoding.EncodeToString(land), grown["version"])); rec.Code != http.StatusOK {
		t.Fatalf("the road: %d %s", rec.Code, rec.Body)
	}
	now := read()
	if tileOf(now, 70, -150) != "1" {
		t.Error("there is no road on the new land")
	}

	// Somebody is there, and somebody else is on his way.
	stand := func(at, to sim.TilePos) {
		inWorld(t, srv.world, func(w *sim.World) {
			w.Actors["hannah"].Pos, w.Actors["hannah"].MoveIntent = at, nil
			w.Actors["the-owner"].MoveIntent = &sim.MoveIntent{Destination: sim.NewPositionDestination(to)}
		})
	}
	stand(sim.TilePos{X: 70, Y: -150}, sim.TilePos{X: 3, Y: -140})
	undo := fmt.Sprintf(`{"base":%q}`, now.Version)
	out := post("/undo-grow", undo, http.StatusConflict)
	way, _ := out["in_the_way"].([]any)
	if out["code"] != "in_use" || len(way) != 2 {
		t.Fatalf("the refusal: %v", out)
	}
	coming := map[string]any{}
	for _, one := range way {
		one := one.(map[string]any)
		coming[fmt.Sprint(one["kind"], " ", one["id"])] = one["coming"]
	}
	if fmt.Sprint(coming) != "map[person hannah:false person the-owner:true]" {
		t.Errorf("in the way: %v", way)
	}
	stand(sim.TilePos{X: 9, Y: 3}, sim.TilePos{X: 3, Y: 3})
	// The database gives the time in its own zone, and the client reads it as UTC.
	if at := fmt.Sprint(post("/undo-grow", strings.Replace(undo, "}", `,"dry_run":true}`, 1), http.StatusOK)["grown_at"]); !strings.HasSuffix(at, "Z") {
		t.Errorf("grown at %s", at)
	}
	if out := post("/undo-grow", undo, http.StatusOK); out["version"] != before.Version || out["grown_by"] != "op" || read().Version != before.Version {
		t.Errorf("taken back: %v", out)
	}
	if text := logged.String(); strings.Contains(text, "umbilical AUDIT: operator=\"op\"") || !strings.Contains(text, `admin AUDIT: admin="op" action="terrain.undo-grow"`) {
		t.Errorf("written down: %s", text)
	}
}

// Somebody takes his right away while the database is read.
func TestAdminTerrain_NoAdminAnyMore(t *testing.T) {
	srv, store, post, _ := ownerServer(t)
	grown := post("/grow", fmt.Sprintf(`{"side":"north","count":5,"base":%q}`, store.land.Version()), http.StatusOK)["version"].(string)
	store.writes = nil
	for _, dry := range []bool{true, false} {
		store.reading = func() { inWorld(t, srv.world, func(w *sim.World) { w.Actors["the-owner"].IsAdmin = false }) }
		post("/undo-grow", fmt.Sprintf(`{"base":%q,"dry_run":%v}`, grown, dry), http.StatusForbidden)
		inWorld(t, srv.world, func(w *sim.World) { w.Actors["the-owner"].IsAdmin = true })
	}
	if srv.world.Published().Terrain.Version() != grown || len(store.writes) != 0 {
		t.Errorf("the growth was taken back; the database got %v", store.writes)
	}
	// The refusal is no failure: the next change is taken.
	store.reading = nil
	post("/undo-grow", fmt.Sprintf(`{"base":%q}`, grown), http.StatusOK)
}

// A road sign that a growth leaves behind is in the answer.
func TestAdminTerrain_Signs(t *testing.T) {
	srv, _, post, read := ownerServer(t)
	inWorld(t, srv.world, func(w *sim.World) {
		w.VillageObjects["post"] = &sim.VillageObject{ID: "post", DisplayName: "Beverly road", LeadsTo: []string{"x"}, Pos: sim.TilePos{X: 53, Y: -133}.Center()}
	})
	version := read().Version
	for body, want := range map[string]string{
		`"side":"north","count":20`: "[map[id:post name:Beverly road x:53 y:-133]]",
		`"side":"north","count":5`:  "[]", // still near the end of the road
		`"side":"south","count":20`: "[]",
	} {
		if out := post("/grow", fmt.Sprintf(`{%s,"base":%q,"dry_run":true}`, body, version), http.StatusOK); fmt.Sprint(out["signs"]) != want {
			t.Errorf("%s: %v, want %s", body, out["signs"], want)
		}
	}
}

func TestAdminTerrain_WhoMayNot(t *testing.T) {
	bodies := func(version string) map[string]string {
		return map[string]string{
			"/grow":      fmt.Sprintf(`{"side":"north","count":5,"base":%q}`, version),
			"/paint":     fmt.Sprintf(`{"x":0,"y":0,"rows":["1"],"base":%q}`, version),
			"/undo-grow": fmt.Sprintf(`{"base":%q}`, version),
		}
	}
	for name, become := range map[string]func(a *sim.Actor){
		"a player":                           func(a *sim.Actor) { a.IsAdmin = false },
		"an admin of the village he is from": func(a *sim.Actor) { a.Guest = &sim.GuestMark{} },
	} {
		t.Run(name, func(t *testing.T) {
			srv, store, post, _ := ownerServer(t)
			inWorld(t, srv.world, func(w *sim.World) { become(w.Actors["the-owner"]) })
			if rec := req(t, srv.Handler(), adminLandRoute, "tok"); rec.Code != http.StatusForbidden {
				t.Errorf("reads the land: %d", rec.Code)
			}
			for path, body := range bodies(store.land.Version()) {
				post(path, body, http.StatusForbidden)
			}
			// The live village is asked too: the snapshot at the door can be one command old.
			for path, handler := range map[string]http.HandlerFunc{"/grow": srv.handleLandGrow, "/paint": srv.handleLandPaint, "/undo-grow": srv.handleLandUndoGrow} {
				r := httptest.NewRequest(http.MethodPost, adminLandRoute+path, strings.NewReader(bodies(store.land.Version())[path]))
				rec := httptest.NewRecorder()
				handler(rec, r.WithContext(context.WithValue(r.Context(), userCtxKey, &AuthUser{Username: "op"})))
				if rec.Code != http.StatusForbidden {
					t.Errorf("%s past the door: %d %s", path, rec.Code, rec.Body)
				}
			}
			if len(store.writes) != 0 {
				t.Errorf("the database got %v", store.writes)
			}
		})
	}
}
