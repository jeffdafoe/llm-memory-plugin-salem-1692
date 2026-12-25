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
