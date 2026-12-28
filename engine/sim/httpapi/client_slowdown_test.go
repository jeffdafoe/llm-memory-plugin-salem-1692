package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// slowdownBody is a record as the client sends it (client/scripts/slowdown.gd), with
// every string at its longest there.
var slowdownBody = `{"kind":"slowdown","detail":{"what":"slow","end":"recovered","fps":8.2,"normal_fps":22,"seconds":14.3,` +
	`"worst_ms":412,"missed":2,"place":"` + strings.Repeat("P", 40) + `","tile_x":-42,"tile_y":25,"weather":"snowstorm","phase":"night",` +
	`"zoom":0.4,"trees":31,"window":"` + strings.Repeat("w", 40) + `","during":"turning the device","device":"tablet",` +
	`"system":"web_linuxbsd","width":1200,"height":1920,"gpu":"` + strings.Repeat("g", 80) + `"}}`

func TestClientEvent_Slowdown(t *testing.T) {
	store := &fakeClientEventStore{}
	h := pcWorldServer(t, store)
	if rec := postBody(t, h, "/api/village/client-event", "tok", slowdownBody, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("slowdown = %d, want 204; body=%s", rec.Code, rec.Body.String())
	}
	if len(store.inserted) != 1 || store.inserted[0].Kind != "slowdown" || store.inserted[0].ActorID != "pc-op" {
		t.Fatalf("stored = %+v, want the slowdown with the player's character", store.inserted)
	}
}

func slowdownAt(at time.Time, user, detail string) sim.ClientEvent {
	return sim.ClientEvent{At: at, Username: user, Kind: "slowdown", Detail: []byte(detail)}
}

func TestSlowdownPlaces(t *testing.T) {
	noon := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	got := slowdownPlaces([]sim.ClientEvent{
		slowdownAt(noon.Add(5*time.Minute), "jeff", `{"what":"freeze","place":"near Sawmill","device":"computer","worst_ms":1500}`),
		slowdownAt(noon.Add(4*time.Minute), "wendy", `{"what":"slow","place":"Tavern","device":"tablet","fps":9.5,"worst_ms":300}`),
		slowdownAt(noon.Add(3*time.Minute), "wendy", `{"what":"slow","place":"Tavern","device":"tablet","fps":7.1,"worst_ms":900}`),
		slowdownAt(noon.Add(2*time.Minute), "wendy", `{"what":"freeze","place":"Tavern","device":"tablet","worst_ms":1200}`),
		slowdownAt(noon.Add(1*time.Minute), "wendy", `{"what":"slow","place":"Inn","device":"tablet","fps":8}`),
		slowdownAt(noon, "jeff", `{"what":"slow","place":"Inn","device":"computer","fps":20}`),
		// What a client claims can be anything.
		slowdownAt(noon, "jeff", `{"place":7,"fps":"fast","device":null}`),
		slowdownAt(noon, "jeff", ``),
		slowdownAt(noon, "jeff", `{"device":"tablet","place":"Tavern","worst_ms":1e999}`),
	})
	want := []string{
		"Tavern: 3 slowdowns, all on the tablet",
		"unknown: 3 slowdowns, all on an unknown device",
		"Inn: 2 slowdowns (1 computer, 1 tablet)",
		"near Sawmill: 1 slowdown, on the computer",
	}
	if len(got) != len(want) {
		t.Fatalf("places = %+v, want %d", got, len(want))
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Errorf("place %d = %q, want %q", i, got[i].Text, want[i])
		}
	}
	tavern := got[0]
	if tavern.Slowdowns != 3 || tavern.Freezes != 1 || tavern.LowestFPS != 7.1 || tavern.WorstMS != 1200 ||
		tavern.Players["wendy"] != 3 || !tavern.LastAt.Equal(noon.Add(4*time.Minute)) {
		t.Errorf("tavern = %+v", tavern)
	}
}

// The list by place comes with kind=slowdown only, and from the whole window and
// not from the rows on the page.
func TestUmbilicalClientEvents_SlowdownPlaces(t *testing.T) {
	store := &fakeClientEventStore{rows: []sim.ClientEvent{
		slowdownAt(time.Now(), "wendy", `{"place":"Tavern","device":"tablet"}`),
		slowdownAt(time.Now(), "wendy", `{"place":"Tavern","device":"tablet"}`),
	}}
	h := clientEventServer(t, operatorPerms, store)
	read := func(path string) map[string]json.RawMessage {
		t.Helper()
		rec := req(t, h, path, "tok")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d; body=%s", path, rec.Code, rec.Body.String())
		}
		var out map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out
	}

	out := read("/api/village/umbilical/client-events?kind=slowdown&limit=1")
	if string(out["returned"]) != "1" || !strings.Contains(string(out["places"]), `"text":"Tavern: 2 slowdowns, all on the tablet"`) {
		t.Errorf("returned = %s, places = %s; want one row and both in the list", out["returned"], out["places"])
	}
	if len(store.limits) != 2 || store.limits[1] != slowdownPlacesMaxRows+1 {
		t.Errorf("limits asked = %v, want the page's and then the list's", store.limits)
	}
	if _, there := out["places_capped"]; there {
		t.Error("places_capped with two rows")
	}
	if _, there := read("/api/village/umbilical/client-events?kind=frame_rate")["places"]; there {
		t.Error("another kind has a list by place")
	}

	store.rows = nil
	if got := string(read("/api/village/umbilical/client-events?kind=slowdown")["places"]); got != "[]" {
		t.Errorf("places with no slowdowns = %s, want []", got)
	}
	store.rows = make([]sim.ClientEvent, slowdownPlacesMaxRows+1)
	if got := string(read("/api/village/umbilical/client-events?kind=slowdown")["places_capped"]); got != "true" {
		t.Errorf("places_capped = %s, want true", got)
	}
}
