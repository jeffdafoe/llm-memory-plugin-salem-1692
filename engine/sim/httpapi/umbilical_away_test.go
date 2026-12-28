package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestUmbilicalAway walks the operator's three routes (LLM-1542) over the seeded world:
// hannah is a villager with 25 coins, bram is a player.
func TestUmbilicalAway(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)
	const base = "/api/village/umbilical/away"
	list := func() []awayPersonDTO {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, base, nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out awayListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("GET away = %d %s", rec.Code, rec.Body)
		}
		return out.People
	}
	post := func(path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := postReq(t, h, base+path, "tok", body)
		if rec.Code != want {
			t.Errorf("POST away%s %s = %d %s, want %d", path, body, rec.Code, rec.Body, want)
		}
		return rec
	}

	if got := list(); len(got) != 0 {
		t.Errorf("away at the start: %+v", got)
	}
	post("/send", `{}`, http.StatusBadRequest)
	post("/send", `{"actor_id":"nobody"}`, http.StatusNotFound)
	post("/send", `{"actor_id":"bram"}`, http.StatusUnprocessableEntity)
	post("/send", `{"actor_id":"hannah","coins":26}`, http.StatusUnprocessableEntity)
	post("/send", `{"actor_id":"hannah","items":[{"item_kind":"moon","qty":1}]}`, http.StatusUnprocessableEntity)
	post("/return", `{}`, http.StatusBadRequest)
	post("/return", `{"actor_id":"hannah"}`, http.StatusNotFound)

	rec := post("/send", `{"actor_id":"hannah","coins":10}`, http.StatusOK)
	var sent awayPersonDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &sent); err != nil || sent.ActorID != "hannah" || sent.Coins != 10 || sent.Status != "away" || sent.Items == nil || sent.Since.IsZero() {
		t.Errorf("sent: %+v (%v)", sent, err)
	}
	if got := list(); len(got) != 1 || got[0].ActorID != "hannah" || got[0].Coins != 10 {
		t.Errorf("away now: %+v", got)
	}
	post("/send", `{"actor_id":"hannah"}`, http.StatusConflict)

	post("/return", `{"actor_id":"hannah"}`, http.StatusOK)
	res, err := srv.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) { return w.Actors["hannah"].Coins, nil }})
	if err != nil || res != 25 {
		t.Errorf("she is back with %v coins (%v), want 25", res, err)
	}
	if got := list(); len(got) != 0 {
		t.Errorf("away at the end: %+v", got)
	}
}
