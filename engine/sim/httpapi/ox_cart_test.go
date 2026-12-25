package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// What the routes refuse before the village is asked; the trips are pinned in sim.
func TestUmbilicalOxCart(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	_, gated := controlServer(t, nil)
	const cart = "/api/village/umbilical/ox-cart"
	for _, tc := range []struct {
		name       string
		h          http.Handler
		path, body string
		want       int
	}{
		{"no place", h, "/place", `{"facing":"east"}`, http.StatusBadRequest},
		{"no such way", h, "/place", `{"x":100,"y":100,"facing":"up"}`, http.StatusBadRequest},
		{"no cart to take away", h, "/remove", `{}`, http.StatusConflict},
		{"no cart to load", h, "/load", `{"wood":1}`, http.StatusConflict},
		{"nobody named", h, "/drive", `{"x":1,"y":1}`, http.StatusBadRequest},
		{"nowhere to go", h, "/drive", `{"actor_id":"amos"}`, http.StatusBadRequest},
		{"half a tile", h, "/drive", `{"actor_id":"amos","x":3}`, http.StatusBadRequest},
		{"a tile and an object", h, "/drive", `{"actor_id":"amos","x":3,"y":3,"object_id":"inn"}`, http.StatusBadRequest},
		{"no such man", h, "/drive", `{"actor_id":"nobody","x":3,"y":3}`, http.StatusNotFound},
		{"no such object", h, "/drive", `{"actor_id":"nobody","object_id":"nothing"}`, http.StatusNotFound},
		{"not an operator", gated, "/place", `{"x":1,"y":1,"facing":"east"}`, http.StatusForbidden},
		{"not an operator, drive", gated, "/drive", `{"actor_id":"amos","x":1,"y":1}`, http.StatusForbidden},
	} {
		if rec := postReq(t, tc.h, cart+tc.path, "tok", tc.body); rec.Code != tc.want {
			t.Errorf("%s = %d, want %d; body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestOxCartOnTheWire(t *testing.T) {
	c := &sim.OxCart{At: sim.Position{X: 12, Y: 34}, Facing: "west", Driver: "amos", Wood: 3, Boards: 1}
	for name, tc := range map[string]struct {
		cart *sim.OxCart
		want string
	}{
		"on the road": {c, `{"ox_cart":{"x":12,"y":34,"facing":"west","driver":"amos","wood":3,"boards":1}}`},
		"gone":        {nil, `{"ox_cart":null}`},
	} {
		f, ok := TranslateEvent(&sim.OxCartChanged{Cart: tc.cart, At: time.Now()})
		if got, _ := json.Marshal(f.Data); !ok || f.Type != "ox_cart_changed" || string(got) != tc.want {
			t.Errorf("%s: %s %s, want %s", name, f.Type, got, tc.want)
		}
	}
	snap := &sim.Snapshot{}
	if dto := worldStateFromSnapshot(snap); dto.OxCart != nil {
		t.Errorf("a village without a cart: %+v", dto.OxCart)
	}
	snap.Environment.OxCart = c
	if dto := worldStateFromSnapshot(snap); dto.OxCart == nil || dto.OxCart.Facing != "west" {
		t.Errorf("the world read: %+v", dto.OxCart)
	}
}

// The way it came is on the world read, for a client that comes late, and not in the
// frame of every step.
func TestOxCartTrailIsOnTheWorldReadOnly(t *testing.T) {
	land := &sim.Terrain{Data: make([]byte, sim.MapW*sim.MapH)}
	for i := range land.Data {
		land.Data[i] = sim.TerrainDirt
	}
	w := &sim.World{Terrain: land, Actors: map[sim.ActorID]*sim.Actor{"amos": {ID: "amos", Kind: sim.KindNPCStateful, Pos: sim.Position{X: 101, Y: 103}}}}
	now := time.Now()
	for _, cmd := range []sim.Command{
		sim.PlaceOxCart(sim.Position{X: 100, Y: 100}, "east", now), sim.DriveOxCart("amos", sim.Position{X: 130, Y: 100}, now),
		sim.EvaluateLocomotion(now), sim.EvaluateLocomotion(now), sim.EvaluateLocomotion(now), sim.EvaluateLocomotion(now),
	} {
		if _, err := cmd.Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	snap := &sim.Snapshot{}
	snap.Environment.OxCart = w.Environment.OxCart
	if got := worldStateFromSnapshot(snap).OxCart.Trail; len(got) != 2 || got[0] != (tilePointDTO{X: 100, Y: 100}) {
		t.Errorf("after two tiles the world read says it came over %+v", got)
	}
	f, _ := TranslateEvent(&sim.OxCartChanged{Cart: w.Environment.OxCart, At: now})
	if got := f.Data.(oxCartChangedWireDTO).OxCart.Trail; got != nil {
		t.Errorf("the frame has the trail too: %+v", got)
	}
}
