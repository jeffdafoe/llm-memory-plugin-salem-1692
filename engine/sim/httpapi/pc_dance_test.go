package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// pc_dance_test.go — LLM-1355. The rules of the dance are tested in the sim package
// (dance_internal_test.go); these cover the HTTP surface.

// With no music there is no question after a walk, and a yes is refused in words.
func TestHandlePCDance_NoMusic(t *testing.T) {
	w := seededWorld(t)
	seedTavernPC(t, w, "tester")
	srv := NewServer(w, okAuth{})
	rec := post(t, srv, "/api/village/pc/move_inside", `{"square": [6, 7]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("the walk: status = %d; body=%s", rec.Code, rec.Body.String())
	}
	var walk pcMoveInsideResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &walk); err != nil || walk.MayDance || walk.Square != (roomlayout.Square{X: 6, Y: 7}) {
		t.Errorf("the walk: %+v (%v), want [6,7] and no question", walk, err)
	}
	rec = post(t, srv, "/api/village/pc/dance", `{}`)
	var said map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &said)
	if rec.Code != http.StatusUnprocessableEntity || said["error"] != sim.ErrDanceRefused.Error() {
		t.Errorf("a yes: status = %d, %v, want 422 and why", rec.Code, said)
	}
}

func TestHandlePCDance_PCNotFound(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	if rec := post(t, srv, "/api/village/pc/dance", `{}`); rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

// A yes at a dance brings one of the villagers.
func TestHandlePCDance(t *testing.T) {
	repo, seeds := mem.NewRepository()
	people := map[sim.ActorID]*sim.Actor{}
	for i, id := range []sim.ActorID{"player", "lewis", "anne", "moses"} {
		at := roomlayout.Square{X: 5 + i, Y: 7}
		people[id] = &sim.Actor{ID: id, DisplayName: string(id), Kind: sim.KindNPCStateful, LLMAgent: string(id), State: sim.StateIdle,
			InsideStructureID: tavernRoom, RoomSquare: &at, Needs: map[sim.NeedKey]int{}}
	}
	people["lewis"].Attributes = map[string][]byte{sim.AttrFiddler: nil}
	people["player"].Kind, people["player"].LLMAgent, people["player"].LoginUsername = sim.KindPC, "", "tester"
	seeds.Actors.Seed(people)
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.Run(ctx)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Phase = sim.PhaseNight
		world.VillageObjects[sim.VillageObjectID(tavernRoom)] = &sim.VillageObject{ID: sim.VillageObjectID(tavernRoom), Tags: []string{sim.VisitorTagTavern}}
		return sim.EvaluateFamiliarTick(time.Now().UTC()).Fn(world)
	}}); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(w, okAuth{})
	rec := post(t, srv, "/api/village/pc/move_inside", `{"square": [6, 7]}`)
	var walk pcMoveInsideResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &walk); err != nil || !walk.MayDance {
		t.Fatalf("the walk: status %d, %s, want the question", rec.Code, rec.Body.String())
	}
	rec = post(t, srv, "/api/village/pc/dance", `{}`)
	var out pcDanceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out.Partner != "anne" && out.Partner != "moses" {
		t.Fatalf("a yes: status %d, %s, want anne or moses", rec.Code, rec.Body.String())
	}
}
