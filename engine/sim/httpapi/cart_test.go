package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// What the routes refuse before the village is asked; the trips are pinned in sim.
func TestUmbilicalCart(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	_, gated := controlServer(t, nil)
	const cart = "/api/village/umbilical/cart"
	for _, tc := range []struct {
		name       string
		h          http.Handler
		path, body string
		want       int
	}{
		{"no place", h, "/place", `{"id":"c","kind":"ox","facing":"east"}`, http.StatusBadRequest},
		{"no name", h, "/place", `{"kind":"ox","x":100,"y":100,"facing":"east"}`, http.StatusBadRequest},
		{"no such kind", h, "/place", `{"id":"c","kind":"goat","x":100,"y":100,"facing":"east"}`, http.StatusBadRequest},
		{"no such way", h, "/place", `{"id":"c","kind":"ox","x":100,"y":100,"facing":"up"}`, http.StatusBadRequest},
		{"no such load", h, "/place", `{"id":"c","kind":"horse","x":100,"y":100,"facing":"east","load":{"keg":5}}`, http.StatusBadRequest},
		{"no cart to take away", h, "/remove", `{"id":"c"}`, http.StatusConflict},
		{"no cart to load", h, "/load", `{"id":"c","load":{"wood":1}}`, http.StatusConflict},
		{"nobody named", h, "/drive", `{"id":"c","x":1,"y":1}`, http.StatusBadRequest},
		{"nowhere to go", h, "/drive", `{"id":"c","actor_id":"amos"}`, http.StatusBadRequest},
		{"half a tile", h, "/drive", `{"id":"c","actor_id":"amos","x":3}`, http.StatusBadRequest},
		{"a tile and an object", h, "/drive", `{"id":"c","actor_id":"amos","x":3,"y":3,"object_id":"inn"}`, http.StatusBadRequest},
		{"no such man", h, "/drive", `{"id":"c","actor_id":"nobody","x":3,"y":3}`, http.StatusNotFound},
		{"no such object", h, "/drive", `{"id":"c","actor_id":"nobody","object_id":"nothing"}`, http.StatusNotFound},
		{"no cart to send out", h, "/round", `{"id":"c"}`, http.StatusConflict},
		{"not an operator, round", gated, "/round", `{"id":"c"}`, http.StatusForbidden},
		{"not an operator", gated, "/place", `{"id":"c","kind":"ox","x":1,"y":1,"facing":"east"}`, http.StatusForbidden},
		{"not an operator, drive", gated, "/drive", `{"id":"c","actor_id":"amos","x":1,"y":1}`, http.StatusForbidden},
	} {
		if rec := postReq(t, tc.h, cart+tc.path, "tok", tc.body); rec.Code != tc.want {
			t.Errorf("%s = %d, want %d; body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestCartOnTheWire(t *testing.T) {
	c := &sim.Cart{ID: "c", Kind: sim.CartKindOx, At: sim.Position{X: -88, Y: -102}, Facing: "west", Driver: "amos", Load: sim.CartLoad{"wood": 3, "boards": 1}}
	for name, tc := range map[string]struct {
		cart *sim.Cart
		want string
	}{
		"on the road":   {c, `{"id":"c","cart":{"id":"c","kind":"ox","x":-88,"y":-102,"facing":"west","driver":"amos","load":{"boards":1,"wood":3}}}`},
		"for the night": {&sim.Cart{ID: "c", Kind: sim.CartKindOx, At: sim.Position{X: -99, Y: -134}, Facing: "west", Unhitched: true}, `{"id":"c","cart":{"id":"c","kind":"ox","x":-99,"y":-134,"facing":"west","unhitched":true}}`},
		"gone":          {nil, `{"id":"c","cart":null}`},
	} {
		f, ok := TranslateEvent(&sim.CartChanged{ID: "c", Cart: tc.cart, At: time.Now()})
		if got, _ := json.Marshal(f.Data); !ok || f.Type != "cart_changed" || string(got) != tc.want {
			t.Errorf("%s: %s %s, want %s", name, f.Type, got, tc.want)
		}
	}
	snap := &sim.Snapshot{}
	if dto := worldStateFromSnapshot(snap); len(dto.Carts) != 0 {
		t.Errorf("a village without a cart: %+v", dto.Carts)
	}
	snap.Environment.Carts = map[sim.CartID]*sim.Cart{"c": c}
	if dto := worldStateFromSnapshot(snap); len(dto.Carts) != 1 || dto.Carts[0].Facing != "west" {
		t.Errorf("the world read: %+v", dto.Carts)
	}
}

// The way it came is on the world read, for a client that comes late, and not in the
// frame of every step.
func TestCartTrailIsOnTheWorldReadOnly(t *testing.T) {
	land := &sim.Terrain{Area: sim.StartArea(), Data: make([]byte, sim.StartMapW*sim.StartMapH)}
	for i := range land.Data {
		land.Data[i] = sim.TerrainDirt
	}
	w := &sim.World{Terrain: land, Actors: map[sim.ActorID]*sim.Actor{"amos": {ID: "amos", Kind: sim.KindNPCStateful, Pos: sim.Position{X: 1, Y: -33}}}}
	now := time.Now()
	for _, cmd := range []sim.Command{
		sim.PlaceCart(sim.Cart{ID: "c", Kind: sim.CartKindOx, At: sim.Position{X: 0, Y: -36}, Facing: "east"}, now), sim.DriveCart("amos", "c", sim.Position{X: 30, Y: -36}, now),
		sim.EvaluateLocomotion(now), sim.EvaluateLocomotion(now), sim.EvaluateLocomotion(now), sim.EvaluateLocomotion(now),
	} {
		if _, err := cmd.Fn(w); err != nil {
			t.Fatal(err)
		}
	}
	snap := &sim.Snapshot{}
	snap.Environment.Carts = w.Environment.Carts
	if got := worldStateFromSnapshot(snap).Carts[0].Trail; len(got) != 2 || got[0] != (tilePointDTO{X: 0, Y: -36}) {
		t.Errorf("after two tiles the world read says it came over %+v", got)
	}
	f, _ := TranslateEvent(&sim.CartChanged{ID: "c", Cart: w.Environment.Carts["c"], At: now})
	if got := f.Data.(cartChangedWireDTO).Cart.Trail; got != nil {
		t.Errorf("the frame has the trail too: %+v", got)
	}
}
