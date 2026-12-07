package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
)

// umbilical_admin_bridge_test.go — LLM-1268. The editor's object and NPC admin
// routes, run for an operator through /api/village/umbilical/admin/*.

const bridgeBase = "/api/village/umbilical/admin/"

// TestUmbilicalAdminBridge_OperatorPlacesAndSetsUp walks the slice-3 shape end
// to end with an operator token and NO admin actor in the world: place a
// building, make it a structure, tag it, give it an owner, and make it an NPC's
// workplace. Each step is the editor's own handler; the operator has no actor,
// so every step passing proves the bridge carried the authority.
func TestUmbilicalAdminBridge_OperatorPlacesAndSetsUp(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)

	rec := postReq(t, h, bridgeBase+"object/create", "tok", `{"asset_id":"asset-x","x":320,"y":320}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("object/create = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var created adminObjectCreateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if created.PlacedBy != "op" {
		t.Errorf("placed_by = %q, want the operator %q", created.PlacedBy, "op")
	}

	steps := []struct{ path, body string }{
		{"object/promote-to-structure", `{"object_id":"` + created.ID + `","display_name":"Bloomery","tags":["business"]}`},
		{"object/add-tag", `{"object_id":"` + created.ID + `","tag":"wholesaler"}`},
		{"object/set-owner", `{"object_id":"` + created.ID + `","owner_actor_id":"hannah"}`},
		{"npc/set-work-structure", `{"npc_id":"hannah","structure_id":"` + created.ID + `"}`},
		{"npc/set-display-name", `{"npc_id":"hannah","display_name":"Hannah Reid"}`},
	}
	for _, s := range steps {
		if rec := postReq(t, h, bridgeBase+s.path, "tok", s.body); rec.Code != http.StatusOK {
			t.Fatalf("%s = %d, want 200; body=%s", s.path, rec.Code, rec.Body.String())
		}
	}

	// Copy what the checks need on the world goroutine and assert here: a
	// t.Fatalf inside Send would exit that goroutine before it replies.
	type seen struct {
		placed, isStructure, hasHannah bool
		tags                           []string
		owner, structName, work, name  string
	}
	res, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		var out seen
		if obj := world.VillageObjects[sim.VillageObjectID(created.ID)]; obj != nil {
			out.placed = true
			out.tags = slices.Clone(obj.Tags)
			out.owner = string(obj.OwnerActorID)
		}
		if st := world.Structures[sim.StructureID(created.ID)]; st != nil {
			out.isStructure, out.structName = true, st.DisplayName
		}
		if a := world.Actors["hannah"]; a != nil {
			out.hasHannah, out.work, out.name = true, string(a.WorkStructureID), a.DisplayName
		}
		return out, nil
	}})
	if err != nil {
		t.Fatalf("read world: %v", err)
	}
	got := res.(seen)
	if !got.placed || !got.isStructure || !got.hasHannah {
		t.Fatalf("placed=%v structure=%v hannah=%v, want all true", got.placed, got.isStructure, got.hasHannah)
	}
	if !slices.Contains(got.tags, "wholesaler") {
		t.Errorf("object tags = %v, want wholesaler", got.tags)
	}
	if got.owner != "hannah" {
		t.Errorf("owner = %q, want hannah", got.owner)
	}
	if got.structName != "Bloomery" {
		t.Errorf("structure name = %q, want Bloomery", got.structName)
	}
	if got.work != created.ID || got.name != "Hannah Reid" {
		t.Errorf("hannah work=%q name=%q, want %q / Hannah Reid", got.work, got.name, created.ID)
	}
}

// TestUmbilicalAdminBridge_EditorValidationStillApplies: the bridge skips only
// the admin-actor check. A bad body still gets the editor handler's answer.
func TestUmbilicalAdminBridge_EditorValidationStillApplies(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	cases := []struct {
		path, body string
		want       int
	}{
		{"object/create", `{"x":1,"y":1}`, http.StatusBadRequest},                                  // no asset
		{"object/move", `{"object_id":"ghost","x":1,"y":2}`, http.StatusNotFound},                  // no such object
		{"object/move", `{"object_id":"obj1","x":99999999,"y":0}`, http.StatusUnprocessableEntity}, // off the map
		{"npc/set-display-name", `{"npc_id":"nobody","display_name":"X"}`, http.StatusNotFound},    // no such NPC
		{"object/move", `{"object_id":"obj1","x":1,"y":2}{}`, http.StatusBadRequest},               // trailing JSON
	}
	for _, c := range cases {
		if rec := postReq(t, h, bridgeBase+c.path, "tok", c.body); rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d; body=%s", c.path, c.body, rec.Code, c.want, rec.Body.String())
		}
	}
}

// TestUmbilicalAdminBridge_Gated: every bridge route is a control route (absent
// unless control is enabled) and operator-only. The operator's grant does not
// leak to the editor's own route, which still requires an admin actor.
func TestUmbilicalAdminBridge_Gated(t *testing.T) {
	routes := (&Server{}).umbilicalAdminBridgeRoutes()
	if len(routes) == 0 {
		t.Fatal("no bridge routes")
	}

	readOnly := NewServer(seededWorld(t), permAuth{operatorPerms})
	readOnly.SetTelemetry(telemetry.New(4))
	_, nonOp := controlServer(t, nil)
	for _, rt := range routes {
		if !rt.control {
			t.Errorf("%s is not a control route", rt.path)
		}
		if rec := postReq(t, readOnly.Handler(), rt.path, "tok", `{}`); rec.Code != http.StatusNotFound {
			t.Errorf("%s with control disabled = %d, want 404", rt.path, rec.Code)
		}
		if rec := postReq(t, nonOp, rt.path, "tok", `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s as a non-operator = %d, want 403", rt.path, rec.Code)
		}
		if rec := postReq(t, nonOp, rt.path, "", `{}`); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s with no token = %d, want 401", rt.path, rec.Code)
		}
	}

	_, h := controlServer(t, operatorPerms)
	if rec := postReq(t, h, "/api/village/admin/object/move", "tok", `{"object_id":"obj1","x":1,"y":2}`); rec.Code != http.StatusForbidden {
		t.Errorf("editor route as an operator with no admin actor = %d, want 403", rec.Code)
	}
}

// TestUmbilicalAdminBridge_GrantNeedsTheBridge: adminCommand skips the
// admin-actor check only for a request the bridge marked. Called directly with
// an operator's request, the editor handler still refuses.
func TestUmbilicalAdminBridge_GrantNeedsTheBridge(t *testing.T) {
	srv, _ := controlServer(t, operatorPerms)
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"object_id":"obj1","x":1,"y":2}`))
	req = req.WithContext(context.WithValue(req.Context(), userCtxKey, &AuthUser{Username: "op", Realms: []string{"salem"}, Permissions: operatorPerms}))
	rec := httptest.NewRecorder()
	srv.handleAdminObjectMove(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("unbridged handler = %d, want 403", rec.Code)
	}
}

// TestUmbilicalAdminBridge_ManifestAndAudit: each bridge route is listed in the
// manifest, and a call writes an audit line that carries nothing from the body.
func TestUmbilicalAdminBridge_ManifestAndAudit(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	r := httptest.NewRequest(http.MethodGet, "/api/village/umbilical", nil)
	r.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest = %d", rec.Code)
	}
	for _, rt := range (&Server{}).umbilicalAdminBridgeRoutes() {
		if !strings.Contains(rec.Body.String(), rt.path) {
			t.Errorf("manifest lacks %s", rt.path)
		}
	}

	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	// A rejected call: the object does not exist, and its made-up id must not
	// reach the log either.
	rec = postReq(t, h, bridgeBase+"object/move", "tok", `{"object_id":"secret-ghost","x":12.5,"y":20}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("move of a missing object = %d, want 404", rec.Code)
	}
	line := buf.String()
	want := `operator="op" action="admin.object/move" attempt bytes=44`
	if !strings.Contains(line, want) {
		t.Errorf("audit line = %q, want it to contain %q", line, want)
	}
	for _, leaked := range []string{"secret-ghost", "12.5"} {
		if strings.Contains(line, leaked) {
			t.Errorf("audit line carries body text %q: %q", leaked, line)
		}
	}
}

// TestUmbilicalAdminBridge_MarkIgnoredOffTheBridge: the operator mark only means
// something to the bridged handlers. A handler outside the bridge (the phase
// switch) gates through adminCommand, which never reads it, so even a marked
// request from a caller with no admin actor is refused.
func TestUmbilicalAdminBridge_MarkIgnoredOffTheBridge(t *testing.T) {
	srv, _ := controlServer(t, operatorPerms)
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"phase":"day"}`))
	ctx := context.WithValue(req.Context(), userCtxKey, &AuthUser{Username: "op", Realms: []string{"salem"}, Permissions: operatorPerms})
	req = req.WithContext(context.WithValue(ctx, operatorBridgeKey{}, true))
	rec := httptest.NewRecorder()
	srv.handleAdminPhase(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("marked request to an unbridged handler = %d, want 403", rec.Code)
	}
}

// TestUmbilicalAdminBridge_OperatorDressesAVillager: npc/outfit through the
// bridge, as an operator with no admin actor. The handler runs two gated world
// commands (the dressability check and the save); the villager wearing the new
// sprite proves both took the operator's grant.
func TestUmbilicalAdminBridge_OperatorDressesAVillager(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)
	writer := &fakeSpriteWriter{world: srv.world}
	srv.SetSpriteWriter(writer)

	rec := postReq(t, h, bridgeBase+"npc/outfit", "tok", adminOutfitBody("hannah"))
	if rec.Code != http.StatusOK {
		t.Fatalf("npc/outfit = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	want := sim.OutfitSpriteID("hannah")
	if len(writer.written) != 1 || writer.written[0].ID != want {
		t.Fatalf("written = %+v, want one row %s", writer.written, want)
	}
	snap := srv.world.Published()
	if a := snap.Actors["hannah"]; a == nil || a.SpriteID != want || snap.Sprites[want] == nil {
		t.Fatalf("hannah not dressed in %s", want)
	}
}
