package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
)

// The control world has no tavern with a keeper in it, so a call is refused; the
// party itself is pinned in sim.
func TestUmbilicalTavernGather(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	_, gated := controlServer(t, nil)
	const gather = "/api/village/umbilical/tavern/gather"
	for _, tc := range []struct {
		name       string
		h          http.Handler
		path, body string
		want       int
	}{
		{"no tavern", h, gather, `{}`, http.StatusConflict},
		{"too many guests", h, gather, `{"guests":40}`, http.StatusBadRequest},
		{"no time at all", h, gather, `{"minutes":0}`, http.StatusBadRequest},
		{"more minutes than a Duration holds", h, gather, `{"minutes":307445736}`, http.StatusBadRequest},
		{"nobody named", h, gather + "/invite", `{"name":" "}`, http.StatusBadRequest},
		{"no party to invite to", h, gather + "/invite", `{"name":"Hannah"}`, http.StatusConflict},
		{"not an operator, invite", gated, gather + "/invite", `{"name":"Hannah"}`, http.StatusForbidden},
		{"nothing to end", h, gather + "/end", `{}`, http.StatusConflict},
		{"not an operator", gated, gather, `{}`, http.StatusForbidden},
		{"not an operator, end", gated, gather + "/end", `{}`, http.StatusForbidden},
	} {
		if rec := postReq(t, tc.h, tc.path, "tok", tc.body); rec.Code != tc.want {
			t.Errorf("%s = %d, want %d; body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

// What an invitation answers while a party is under way. Everyone is in the tavern
// already; the walk there is pinned in sim.
func TestUmbilicalTavernInvite(t *testing.T) {
	const gather = "/api/village/umbilical/tavern/gather"
	people := map[sim.ActorID]*sim.Actor{
		"keeper": {ID: "keeper", DisplayName: "John Ellis", Kind: sim.KindNPCStateful, WorkStructureID: "alehouse", BusinessownerState: &sim.BusinessownerState{}},
		"lewis":  {ID: "lewis", DisplayName: "Lewis Walker", Kind: sim.KindNPCStateful, Attributes: map[string][]byte{sim.AttrFiddler: nil}},
		"ruth":   {ID: "ruth", DisplayName: "Ruth Hale", Kind: sim.KindNPCStateful},
		"jeff":   {ID: "jeff", DisplayName: "Jeff", Kind: sim.KindPC},
	}
	for _, a := range people {
		a.InsideStructureID = "alehouse"
	}
	repo, handles := mem.NewRepository()
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{"alehouse": {ID: "alehouse", DisplayName: "Alehouse"}})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{"alehouse": {ID: "alehouse", Tags: []string{sim.VisitorTagTavern}}})
	handles.Actors.Seed(people)
	world, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go world.Run(ctx)
	if _, err := world.Send(sim.StartTavernParty(1, time.Hour, time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(world, permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(8))
	srv.SetControlEnabled(true)
	h := srv.Handler()
	for _, tc := range []struct {
		name, body string
		want       int
		says       string
	}{
		{"a guest already", `{"name":"Lewis Walker"}`, http.StatusOK, `"outcome":"already_guest"`},
		{"in the room", `{"name":"ruth hale"}`, http.StatusOK, `"outcome":"here"`},
		{"a player", `{"name":"Jeff"}`, http.StatusConflict, "Jeff cannot come to the Tavern: only a villager"},
		{"an unknown name", `{"name":"Nobody"}`, http.StatusUnprocessableEntity, "Nobody"},
	} {
		rec := postReq(t, h, gather+"/invite", "tok", tc.body)
		if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.says) {
			t.Errorf("%s = %d %s, want %d with %s", tc.name, rec.Code, rec.Body.String(), tc.want, tc.says)
		}
	}
}

func TestUmbilicalTavernInviteInManifest(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	rec := req(t, h, "/api/village/umbilical", "tok")
	var dto UmbilicalManifestDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("manifest = %d: %v", rec.Code, err)
	}
	if !manifestRouteKeys(dto)["POST /api/village/umbilical/tavern/gather/invite"] {
		t.Error("the invitation is not in the manifest")
	}
}
