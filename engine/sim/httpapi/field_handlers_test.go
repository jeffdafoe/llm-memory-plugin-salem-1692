package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const fieldRoute = "/api/village/admin/field"

const wheatAsset = "019e5f00-c401-7a10-9e00-000000000576"

// fieldServer is the owner's server on open grass, with a farmer of wheat, the wheat, a fence
// and a gate. post asks a field route.
func fieldServer(t *testing.T) (*Server, *landStore, func(path, body string, want int) map[string]any) {
	t.Helper()
	srv, store, _, _ := ownerServer(t)
	seedFenceAsset(t, srv.world)
	inWorld(t, srv.world, func(w *sim.World) {
		clear(w.VillageObjects)
		stock, hours := 2, 168
		wheat := &sim.Asset{ID: wheatAsset, Name: "Wheat", Category: "crops", DefaultState: "growth-6", AnchorX: 0.5, AnchorY: 0.85,
			RefreshDefaults: []*sim.ObjectRefresh{{GatherItem: "wheat", AvailableQuantity: &stock, MaxQuantity: &stock, RefreshMode: sim.RefreshModePeriodic, RefreshPeriodHours: &hours}}}
		for i := 1; i <= 6; i++ {
			tag := fmt.Sprintf("growth-%d", i)
			wheat.States = append(wheat.States, sim.AssetState{ID: sim.AssetStateID(1000 + i), State: tag, Tags: []string{tag}})
		}
		w.Assets[wheat.ID] = wheat
		w.Assets[sim.AssetFenceGate] = &sim.Asset{ID: sim.AssetFenceGate, Name: "Ranch Fence Gate", Category: "fence", DefaultState: "default",
			FootprintLeft: 2, FootprintRight: 1, States: []sim.AssetState{{ID: 1010, State: "default", Tags: []string{sim.TagFenceGate}}}}
		w.Actors["hannah"].Kind = sim.KindNPCShared
		w.Actors["hannah"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "wheat", Source: sim.RestockSourceForage, Max: 30}}}
	})
	h := srv.Handler()
	return srv, store, func(path, body string, want int) map[string]any {
		t.Helper()
		rec := postReq(t, h, fieldRoute+path, "tok", body)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != want {
			t.Errorf("POST %s %s = %d %.300s, want %d", path, body, rec.Code, rec.Body, want)
		}
		return out
	}
}

func layBody(x int, dry bool) string {
	return fmt.Sprintf(`{"crop":"wheat","farmer":"hannah","fence":"fence","x1":%d,"y1":10,"x2":%d,"y2":21,"dry_run":%v}`, x, x+11, dry)
}

func objectCount(t *testing.T, srv *Server) (n int) {
	inWorld(t, srv.world, func(w *sim.World) { n = len(w.VillageObjects) })
	return n
}

// The owner chooses, looks, lays, puts another fence there and removes the field.
func TestAdminField(t *testing.T) {
	srv, store, post := fieldServer(t)
	rec := req(t, srv.Handler(), fieldRoute+"/options", "tok")
	var options fieldOptionsDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &options); err != nil || len(options.Crops) != 3 || len(options.Crops[0].Farmers) != 1 ||
		options.Crops[0].Farmers[0].ID != "hannah" || len(options.Crops[2].Farmers) != 0 || len(options.Fences) != 1 {
		t.Fatalf("the options are %d %s", rec.Code, rec.Body)
	}
	look := post("/lay", layBody(10, true), http.StatusOK)
	if objectCount(t, srv) != 0 || len(store.writes) != 0 || look["dry_run"] != true {
		t.Errorf("the look has changed something: %v", store.writes)
	}
	laid := post("/lay", layBody(10, false), http.StatusOK)
	parts := laid["parts"].([]any)
	if objectCount(t, srv) != len(parts) || laid["ground"] != nil || !slices.Equal(store.writes, []string{"save"}) {
		t.Errorf("laid %d parts, %d are there, the ground %v, writes %v", len(parts), objectCount(t, srv), laid["ground"], store.writes)
	}
	if fmt.Sprint(look["parts"]) != fmt.Sprint(laid["parts"]) || fmt.Sprint(look["earth"]) != fmt.Sprint(laid["earth"]) {
		t.Error("the look was not what is laid")
	}
	live := srv.world.Published().Terrain
	for _, one := range laid["earth"].([]any) {
		tile := one.(map[string]any)
		x, y := int(tile["x"].(float64)), int(tile["y"].(float64))
		if in, _ := live.At(x, y); in != sim.TerrainDirt || store.land.Data[store.land.Index(x, y)] != sim.TerrainDirt {
			t.Fatalf("the ground at %d, %d is %d", x, y, in)
		}
	}
	if on, _ := live.At(10, 10); on != sim.TerrainLightGrass {
		t.Errorf("under the fence is %d", on)
	}

	id := fmt.Sprintf(`{"field_id":%q`, laid["field_id"])
	if out := post("/fence", id+`,"fence":"fence","dry_run":true}`, http.StatusOK); fmt.Sprint(out["problems"]) == "[]" {
		t.Error("a second fence is no problem")
	}
	if out := post("/delete", id+`,"only_fence":true,"dry_run":true}`, http.StatusOK); out["fence"] != 40.0 || out["plants"] != 0.0 {
		t.Errorf("asked for only the fence: %v", out)
	}
	if out := post("/delete", id+`,"only_fence":true}`, http.StatusOK); out["fence"] != 40.0 || out["gate"] != true || out["plants"] != 0.0 {
		t.Errorf("only the fence: %v", out)
	}
	post("/delete", id+`,"only_fence":true,"dry_run":true}`, http.StatusNotFound)
	if out := post("/fence", id+`,"fence":"fence"}`, http.StatusOK); out["plants"] != 0.0 || len(out["parts"].([]any)) < 40 {
		t.Errorf("the fence again: %v", out)
	}
	if out := post("/delete", id+`,"dry_run":true}`, http.StatusOK); out["plants"] != laid["plants"] || objectCount(t, srv) == 0 {
		t.Errorf("asked before the removal: %v", out)
	}
	post("/delete", id+`}`, http.StatusOK)
	if n := objectCount(t, srv); n != 0 || len(store.writes) != 1 {
		t.Errorf("%d things are left, writes %v; the earth stays", n, store.writes)
	}
	post("/delete", id+`}`, http.StatusNotFound)
	post("/fence", id+`,"fence":"fence"}`, http.StatusNotFound)
}

// What is refused changes nothing, also not the ground.
func TestAdminField_Refused(t *testing.T) {
	srv, store, post := fieldServer(t)
	inWorld(t, srv.world, func(w *sim.World) { w.Terrain.Data[w.Terrain.Index(15, 15)] = sim.TerrainDeepWater })
	out := post("/lay", layBody(10, false), http.StatusConflict)
	if problems, _ := out["problems"].([]any); out["code"] != "refused" || len(problems) != 1 || !strings.Contains(fmt.Sprint(problems), "Water") {
		t.Errorf("on water: %v", out)
	}
	if out := post("/lay", strings.Replace(layBody(30, false), "hannah", "the-owner", 1), http.StatusConflict); out["code"] != "farmer" {
		t.Errorf("for somebody who harvests nothing: %v", out)
	}
	for _, body := range []string{`{`, `{"crop":"wheat","farmer":"hannah","x1":1,"y1":1,"x2":9}`,
		strings.Replace(layBody(30, false), "wheat", "tobacco", 1), strings.Replace(layBody(30, false), `"fence":"fence"`, `"fence":"nothing"`, 1)} {
		post("/lay", body, http.StatusBadRequest)
	}
	if objectCount(t, srv) != 0 || len(store.writes) != 0 {
		t.Errorf("%d things, writes %v", objectCount(t, srv), store.writes)
	}

	inWorld(t, srv.world, func(w *sim.World) { w.Actors["the-owner"].IsAdmin = false })
	for _, path := range []string{"/lay", "/make", "/look", "/change", "/give", "/undo", "/fence", "/delete"} {
		post(path, layBody(30, false), http.StatusForbidden)
	}
	if rec := req(t, srv.Handler(), fieldRoute+"/options", "tok"); rec.Code != http.StatusForbidden {
		t.Errorf("the options for no admin: %d", rec.Code)
	}
	for _, path := range []string{"/lay", "/make", "/look", "/change", "/give", "/undo", "/fence", "/delete"} {
		if rec := postReq(t, srv.Handler(), fieldRoute+path, "", layBody(30, false)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without a login: %d", path, rec.Code)
		}
	}
}

// Several crops in one field, and one field made of plants that stand already (LLM-1668).
func TestAdminField_SeveralCrops(t *testing.T) {
	srv, _, post := fieldServer(t)
	inWorld(t, srv.world, func(w *sim.World) {
		carrots := *w.Assets[wheatAsset]
		carrots.ID, carrots.Name = "019e5f00-c401-7a10-9e00-000000000603", "Carrots"
		stock, hours := 3, 168
		carrots.RefreshDefaults = []*sim.ObjectRefresh{{GatherItem: "carrots", AvailableQuantity: &stock, MaxQuantity: &stock, RefreshMode: sim.RefreshModePeriodic, RefreshPeriodHours: &hours}}
		w.Assets[carrots.ID] = &carrots
	})
	beds := func(x2 string) string {
		return strings.Replace(layBody(10, false), `"dry_run"`, `"beds":[{"crop":"carrots","x1":11,"y1":11`+x2+`,"y2":20}],"dry_run"`, 1)
	}
	if out := post("/lay", beds(`,"x2":14`), http.StatusConflict); out["code"] != "farmer" {
		t.Errorf("Hannah harvests no carrots: %v", out)
	}
	inWorld(t, srv.world, func(w *sim.World) {
		policy := w.Actors["hannah"].RestockPolicy
		policy.Restock = append(policy.Restock, sim.RestockEntry{Item: "carrots", Source: sim.RestockSourceForage, Max: 30})
	})
	post("/lay", beds(``), http.StatusBadRequest) // a corner is missing
	out := post("/lay", beds(`,"x2":14`), http.StatusOK)
	crops, _ := out["crops"].([]any)
	if len(crops) != 2 || crops[0].(map[string]any)["crop"] != "wheat" || crops[1].(map[string]any)["name"] != "Carrots" ||
		crops[0].(map[string]any)["plants"].(float64)+crops[1].(map[string]any)["plants"].(float64) != out["plants"] {
		t.Errorf("the crops are %v of %v plants", crops, out["plants"])
	}

	// The same plants again, as if somebody had placed them by hand.
	post("/delete", fmt.Sprintf(`{"field_id":%q,"only_fence":true}`, out["field_id"]), http.StatusOK)
	var plant sim.VillageObjectID
	inWorld(t, srv.world, func(w *sim.World) {
		for id, o := range w.VillageObjects {
			o.Tags, plant = nil, id
		}
	})
	body := fmt.Sprintf(`{"object_id":%q,"dry_run":`, plant)
	look := post("/make", body+`true}`, http.StatusOK)
	if look["plants"] != out["plants"] || look["field_id"] != "" || fmt.Sprint(look["crops"]) != fmt.Sprint(out["crops"]) {
		t.Errorf("it would be %v", look)
	}
	if out := post("/make", body+`false,"key":"another"}`, http.StatusConflict); out["code"] != "changed" {
		t.Errorf("other plants than he was asked about: %v", out)
	}
	made := post("/make", body+fmt.Sprintf(`false,"key":%q}`, look["key"]), http.StatusOK)
	if made["plants"] != out["plants"] || made["field_id"] == "" {
		t.Errorf("it is %v", made)
	}
	if out := post("/make", body+`false}`, http.StatusConflict); out["error"] != sim.ErrNoLoosePlant.Error() {
		t.Errorf("a second time: %v", out)
	}
	post("/fence", fmt.Sprintf(`{"field_id":%q,"fence":"fence"}`, made["field_id"]), http.StatusOK)
}

// A field that stands is looked at, made larger and moved, and all of it is taken back.
func TestAdminField_ChangeAndUndo(t *testing.T) {
	srv, store, post := fieldServer(t)
	laid := post("/lay", layBody(10, false), http.StatusOK)
	id := fmt.Sprint(laid["field_id"])
	stands := post("/look", fmt.Sprintf(`{"field_id":%q}`, id), http.StatusOK)
	was, _ := json.Marshal(stands["outline"])
	if string(was) != `{"h":12,"w":12,"x":10,"y":10}` || stands["fence"] != "fence" || len(stands["crops"].([]any)) != 1 {
		t.Fatalf("it stands as %v", stands)
	}
	key := fmt.Sprint(stands["key"])
	body := func(key string, dry bool) string {
		return fmt.Sprintf(`{"field_id":%q,"key":%q,"dx":3,"dy":1,"x1":13,"y1":11,"x2":30,"y2":22,"dry_run":%v}`, id, key, dry)
	}
	look := post("/change", body(key, true), http.StatusOK)
	if len(store.writes) != 1 || look["undo"] != nil || look["new"].(float64) < 10 || look["gone"] != 0.0 || look["plants"].(float64) != laid["plants"].(float64)+look["new"].(float64) {
		t.Errorf("the look: %v plants, %v new, %v gone, writes %v", look["plants"], look["new"], look["gone"], store.writes)
	}
	if out := post("/change", body("another", false), http.StatusConflict); out["code"] != "changed" {
		t.Errorf("a field that was changed: %v", out)
	}
	for _, bad := range []string{strings.Replace(body(key, false), `"x1":13,`, "", 1)} {
		post("/change", bad, http.StatusBadRequest)
	}
	post("/change", strings.Replace(body(key, false), id, "nothing", 1), http.StatusNotFound)
	done := post("/change", body(key, false), http.StatusOK)
	if fmt.Sprint(done["parts"]) != fmt.Sprint(look["parts"]) || len(store.writes) != 2 || done["ground"] != nil {
		t.Errorf("the look was not what happened, writes %v, ground %v", store.writes, done["ground"])
	}
	on, _ := srv.world.Published().Terrain.At(28, 17)
	if on != sim.TerrainDirt {
		t.Errorf("the new ground is %d", on)
	}

	for _, want := range []string{"Field changed (wheat)", "Field laid (wheat)"} {
		var options fieldOptionsDTO
		if err := json.Unmarshal(req(t, srv.Handler(), fieldRoute+"/options", "tok").Body.Bytes(), &options); err != nil || options.Undo == nil || options.Undo.What != want {
			t.Fatalf("to undo: %+v, want %q", options.Undo, want)
		}
		undo := fmt.Sprintf(`{"id":%q,"dry_run":`, options.Undo.ID)
		if out := post("/undo", undo+`true}`, http.StatusOK); out["what"] != want || out["go"].(float64) < 10 {
			t.Errorf("asked before the undo: %v", out)
		}
		post("/undo", undo+`false}`, http.StatusOK)
		if out := post("/undo", undo+`false}`, http.StatusConflict); out["code"] != "changed" && out["code"] != "undo_lost" {
			t.Errorf("the same undo again: %v", out)
		}
	}
	if n := objectCount(t, srv); n != 0 {
		t.Errorf("%d things are left", n)
	}
}

func TestAdminField_Give(t *testing.T) {
	srv, _, post := fieldServer(t)
	laid := post("/lay", layBody(10, false), http.StatusOK)
	inWorld(t, srv.world, func(w *sim.World) {
		w.Actors["ann"] = &sim.Actor{ID: "ann", DisplayName: "Ann", Kind: sim.KindNPCShared, WorkStructureID: "her-shop", Attributes: map[string][]byte{"herbalist": []byte(`{}`)}}
	})
	stands := post("/look", fmt.Sprintf(`{"field_id":%q}`, laid["field_id"]), http.StatusOK)
	if len(stands["takers"].([]any)) != 0 {
		t.Errorf("without her place of work it is offered to %v", stands["takers"])
	}
	inWorld(t, srv.world, func(w *sim.World) {
		w.VillageObjects["her-shop"] = &sim.VillageObject{ID: "her-shop", AssetID: "gone", Pos: sim.TilePos{X: 30, Y: 5}.Center()}
	})
	stands = post("/look", fmt.Sprintf(`{"field_id":%q}`, laid["field_id"]), http.StatusOK)
	if takers := fmt.Sprint(stands["takers"]); takers != "[map[id:ann name:Ann]]" || stands["farmer"] == "" {
		t.Fatalf("it can be given to %s, it is of %v", takers, stands["farmer"])
	}
	body := func(to string, dry bool) string {
		return fmt.Sprintf(`{"field_id":%q,"key":%q,"farmer":%q,"dry_run":%v}`, laid["field_id"], stands["key"], to, dry)
	}
	look := post("/give", body("ann", true), http.StatusOK)
	given := look["given"].(map[string]any)
	if given["to"] != "Ann" || fmt.Sprint(given["lines"]) != "[map[max:30 name:Wheat]]" || look["undo"] != nil {
		t.Errorf("the look: %v", look)
	}
	if out := post("/give", body("the-owner", false), http.StatusConflict); out["code"] != "farmer" {
		t.Errorf("to a player: %v", out)
	}
	if out := post("/give", body("ann", false), http.StatusConflict); out["code"] != "changed" {
		t.Errorf("without a look at what she gets: %v", out)
	}
	stands["key"] = given["key"]
	if out := post("/give", body("ann", false), http.StatusOK); out["undo"] == nil || out["given"] == nil {
		t.Errorf("given: %v", out)
	}
	if out := post("/give", body("ann", false), http.StatusConflict); out["code"] != "changed" {
		t.Errorf("a second press: %v", out)
	}
}

// Two editors, or two presses on the button, at one moment: one field.
func TestAdminField_Twice(t *testing.T) {
	srv, store, _ := fieldServer(t)
	h := srv.Handler()
	got := make(chan int, 2)
	for range 2 {
		go func() { got <- postReq(t, h, fieldRoute+"/lay", "tok", layBody(10, false)).Code }()
	}
	codes := []int{<-got, <-got}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) || len(store.writes) != 1 {
		t.Errorf("answers %v, writes %v", codes, store.writes)
	}
}

// The ground cannot be stored: the field stands, and the answer says that the earth is missing.
func TestAdminField_WithoutTheGround(t *testing.T) {
	for how, next := range map[string]string{"refuse": "", "away": "next start"} {
		srv, store, post := fieldServer(t)
		store.fail = func(string) string { return how }
		out := post("/lay", layBody(10, false), http.StatusOK)
		if out["ground"] == nil || objectCount(t, srv) != len(out["parts"].([]any)) {
			t.Errorf("%s: %v", how, out["ground"])
		}
		if on, _ := srv.world.Published().Terrain.At(15, 15); on != sim.TerrainLightGrass {
			t.Errorf("%s: the ground is %d", how, on)
		}
		store.fail = nil
		out = post("/lay", layBody(40, false), http.StatusOK)
		if said, _ := out["ground"].(string); !strings.Contains(said, next) || (said == "") != (next == "") {
			t.Errorf("%s: the next field says %q", how, said)
		}
	}
	// An answer that is lost, and land that is stored: nothing is missing.
	_, store, post := fieldServer(t)
	store.fail = func(string) string { return "lost" }
	if out := post("/lay", layBody(10, false), http.StatusOK); out["ground"] != nil {
		t.Errorf("lost: %v", out["ground"])
	}
}

// The pages get a field in a few frames, with all that they need to show it.
func TestFieldFrames(t *testing.T) {
	x, y := 0, 1
	frame, ok := TranslateEvent(&sim.VillageObjectsLaid{Objects: []*sim.VillageObject{{ID: "a", AssetID: wheatAsset, CurrentState: "growth-2", DisplayName: "Wheat",
		OwnerActorID: "hannah", Tags: []string{"field:f"}, Pos: sim.WorldPos{X: 5, Y: 6}, LoiterOffsetX: &x, LoiterOffsetY: &y}}})
	data, _ := json.Marshal(frame)
	for _, want := range []string{`"type":"objects_created"`, `"id":"a"`, `"current_state":"growth-2"`, `"display_name":"Wheat"`, `"field:f"`, `"owner":"hannah"`, `"effective_loiter_offset_y":1`} {
		if !ok || !strings.Contains(string(data), want) {
			t.Errorf("%s has no %s", data, want)
		}
	}
	frame, _ = TranslateEvent(&sim.VillageObjectsChanged{Objects: []sim.ChangedObject{{ID: "a", State: "h"}}})
	if data, _ := json.Marshal(frame); !strings.Contains(string(data), `{"objects":[{"id":"a","state":"h","tags":[]}]}`) {
		t.Errorf("changed: %s", data)
	}
	frame, _ = TranslateEvent(&sim.VillageObjectsChanged{Objects: []sim.ChangedObject{{ID: "a", State: "h", Place: &sim.ChangedPlace{Owner: "hannah", Pos: sim.WorldPos{X: 5, Y: 6}, LoiterOffsetX: &x, LoiterOffsetY: &y, EffectiveY: 1}}}})
	if data, _ := json.Marshal(frame); !strings.Contains(string(data), `"tags":[],"owner":"hannah","x":5,"y":6,"loiter_offset_x":0,"loiter_offset_y":1,"effective_loiter_offset_x":0,"effective_loiter_offset_y":1}`) {
		t.Errorf("another place: %s", data)
	}
	frame, _ = TranslateEvent(&sim.VillageObjectsRemoved{ObjectIDs: []sim.VillageObjectID{"a", "b"}})
	if data, _ := json.Marshal(frame); !strings.Contains(string(data), `{"ids":["a","b"]}`) {
		t.Errorf("removed: %s", data)
	}
}
