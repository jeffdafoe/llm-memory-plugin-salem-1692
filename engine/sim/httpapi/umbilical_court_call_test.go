package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The call itself is pinned in sim; here the routes: their codes and their JSON.
func TestUmbilicalCourtCall(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)
	_, gated := controlServer(t, nil)
	const call = "/api/village/umbilical/court/call"
	const body = `{"names":["Josiah"],"matter":"Bent pins."}`
	check := func(name string, rec *httptest.ResponseRecorder, want int) {
		t.Helper()
		if rec.Code != want {
			t.Errorf("%s = %d, want %d; body=%s", name, rec.Code, want, rec.Body.String())
		}
	}
	get := func(h http.Handler) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, call, nil)
		r.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	check("not an operator", postReq(t, gated, call, "tok", body), http.StatusForbidden)
	check("not an operator, end", postReq(t, gated, call+"/end", "tok", `{}`), http.StatusForbidden)
	check("not an operator, read", get(gated), http.StatusForbidden)
	check("no minutes", postReq(t, h, call, "tok", `{"matter":"x","minutes":0}`), http.StatusBadRequest)
	check("too many minutes", postReq(t, h, call, "tok", `{"matter":"x","sits_minutes":121}`), http.StatusBadRequest)
	check("no Meeting House", postReq(t, h, call, "tok", `{"matter":"x"}`), http.StatusConflict)
	check("nothing to end", postReq(t, h, call+"/end", "tok", `{}`), http.StatusConflict)
	if rec := get(h); rec.Code != http.StatusOK || rec.Body.String() != "{\"called\":false}\n" {
		t.Errorf("no call: %d %s", rec.Code, rec.Body.String())
	}

	if _, err := srv.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		w.Structures["meeting_house"] = &sim.Structure{ID: "meeting_house", DisplayName: "Meeting House"}
		w.VillageObjects["meeting_house"] = &sim.VillageObject{ID: "meeting_house", Tags: []string{sim.TagMeetingHouse}}
		w.Actors["josiah"] = &sim.Actor{ID: "josiah", DisplayName: "Josiah", Kind: sim.KindNPCStateful, InsideStructureID: "meeting_house"}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	check("no matter", postReq(t, h, call, "tok", `{}`), http.StatusUnprocessableEntity)
	check("an unknown name", postReq(t, h, call, "tok", `{"names":["Nobody"],"matter":"x"}`), http.StatusUnprocessableEntity)
	check("the call", postReq(t, h, call, "tok", body), http.StatusOK)
	check("a second call", postReq(t, h, call, "tok", body), http.StatusConflict)
	var got struct {
		Called bool `json:"called"`
		courtCallResponse
	}
	rec := get(h)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("%v in %s", err, rec.Body.String())
	}
	if !got.Called || got.StructureID != "meeting_house" || got.Matter != "Bent pins." || len(got.Summoned) != 1 ||
		got.Summoned[0].Name != "Josiah" || got.Summoned[0].Where != "here" || len(got.Present) != 1 || got.NotCalled == nil || got.Coming == nil {
		t.Errorf("the call reads %s", rec.Body.String())
	}
	if d := got.Until.Sub(got.SitsAt).Minutes(); d != defaultCourtSitsMinutes {
		t.Errorf("it may sit %v minutes, want %d", d, defaultCourtSitsMinutes)
	}
	check("the end", postReq(t, h, call+"/end", "tok", `{}`), http.StatusOK)
	check("ended already", postReq(t, h, call+"/end", "tok", `{}`), http.StatusConflict)
}
