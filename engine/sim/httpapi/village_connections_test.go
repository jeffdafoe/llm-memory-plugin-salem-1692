package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// connectionsServer is the village of roadServer with a link that says hello as the
// coordinator does and then stays. The world hears nothing of it: the test tells it.
func connectionsServer(t *testing.T, w *sim.World, first ...any) http.Handler {
	t.Helper()
	srv := NewServer(w, permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(8))
	srv.SetControlEnabled(true)
	if first != nil {
		server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if refusal, is := first[0].(wire.Refusal); is {
				rw.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(rw).Encode(refusal)
				return
			}
			conn, err := websocket.Accept(rw, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()
			for _, frame := range first {
				data, _ := wire.Encode(frame)
				_ = conn.Write(r.Context(), websocket.MessageText, data)
			}
			_, _, _ = conn.Read(r.Context())
		}))
		t.Cleanup(server.Close)
		link := joinedLink(t, "ws"+strings.TrimPrefix(server.URL, "http")+"/link")
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); link.Run(ctx) }()
		t.Cleanup(func() { stop(); <-done })
		for late := time.After(30 * time.Second); ; {
			s, changed := link.Status()
			if s.Linked || s.LastFailure != nil {
				break
			}
			select {
			case <-changed:
			case <-late:
				t.Fatal("the link says nothing")
			}
		}
		srv.SetVillageLink(link)
	}
	return srv.Handler()
}

const keyOfTheVillage = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// joinedLink is the link of a village that has joined this coordinator. Nobody runs it yet.
func joinedLink(t *testing.T, address string) *villagelink.Link {
	t.Helper()
	dir := t.TempDir()
	file := fmt.Sprintf(`{"state":"joined","address":%q,"key":%q,"since":"2026-12-29T12:00:00Z","answer_read":true}`, address, keyOfTheVillage)
	if err := os.WriteFile(filepath.Join(dir, "coordinator.json"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	return villagelink.New(villagelink.Config{
		StateDir: dir, VillageID: "00000000-0000-4000-8000-000000000001", VillageName: func() string { return "Salem" }, VillageAddress: "https://salem.example.com",
	})
}

func TestConnections(t *testing.T) {
	h, w := roadServer(t)
	read := func(h http.Handler) string {
		t.Helper()
		editor, umbilical := req(t, h, "/api/village/connections", "tok"), req(t, h, "/api/village/umbilical/connections", "tok")
		if editor.Code != http.StatusOK || editor.Body.String() != umbilical.Body.String() {
			t.Fatalf("%d %s\n%d %s", editor.Code, editor.Body, umbilical.Code, umbilical.Body)
		}
		return strings.TrimSpace(editor.Body.String())
	}
	const contract = `{"contract_version":2,`

	// No coordinator: no list, and not an empty one.
	if got, want := read(h), contract+`"link":"none","message":"This village has no coordinator, so it cannot be connected with other villages.","villages":null,"connections":[]}`; got != want {
		t.Errorf("without a coordinator: %s", got)
	}

	set := func(h http.Handler, body string) (int, string) {
		t.Helper()
		rec := postReq(t, h, "/api/village/admin/object/set-leads-to", "tok", body)
		return rec.Code, rec.Body.String()
	}
	// The coordinator lists Beverly, Ipswich and Lynn. Beverly has a road, Ipswich a sign to us.
	const lynnID = "00000000-0000-4000-8000-000000000004"
	hello := wire.Roads{Type: wire.TypeRoads}
	linked := connectionsServer(t, w, hello)
	w.SetVillageList([]sim.ListedVillage{
		{VillageID: beverlyID, Name: "Beverly", Address: "https://beverly.example.com", Wants: true}, {VillageID: ipswichID, Name: "Ipswich", Online: true, Wants: true}, {VillageID: lynnID, Name: "Lynn", Online: true},
	})
	w.SetVillageRoads([]sim.VillageRoad{{VillageID: beverlyID, Name: "Beverly"}}, true)
	if code, body := set(linked, `{"object_id":"sign","village_ids":["`+beverlyID+`","`+lynnID+`"]}`); code != http.StatusOK || !strings.Contains(body, `"display_name":"Beverly and Lynn road"`) {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := set(linked, `{"object_id":"sign","village_ids":["00000000-0000-4000-8000-000000000009"]}`); code != http.StatusUnprocessableEntity || !strings.Contains(body, `"code":"unknown_village"`) || !strings.Contains(body, `"village_id":"00000000-0000-4000-8000-000000000009"`) {
		t.Errorf("nobody's id: %d %s", code, body)
	}
	var got ConnectionsDTO
	if err := json.Unmarshal([]byte(read(linked)), &got); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(got.Villages)
	if want := `[{"id":"` + ipswichID + `","name":"Ipswich","online":true,"address":""},{"id":"` + lynnID + `","name":"Lynn","online":true,"address":""},{"id":"` + beverlyID + `","name":"Beverly","online":false,"address":"https://beverly.example.com"}]`; got.Link != "linked" || got.Message != "" || string(data) != want {
		t.Errorf("the list: %q %q %s", got.Link, got.Message, data)
	}
	var states []string
	for _, c := range got.Connections {
		text := c.Name + " " + c.State
		if c.Sign != nil {
			if c.Sign.ID != "sign" || c.Sign.TileX != sim.StartArea().X+3 || c.Sign.TileY != 12 {
				t.Errorf("our sign: %+v", c.Sign)
			}
			text += " signed"
		}
		states = append(states, text)
	}
	if want := "Beverly offline signed, Ipswich wanted, Lynn waiting signed"; strings.Join(states, ", ") != want {
		t.Errorf("the connections: %q", states)
	}

	// L11 and L12: another coordinator, with a village that has the id of Beverly. The road stays
	// impassable until the owner says yes to what he has seen.
	inWorld(t, w, func(w *sim.World) { w.Settings.CoordinatorAddress = "wss://other.example.com/link" })
	w.SetVillageRoads(nil, true)
	w.SetVillageList([]sim.ListedVillage{{VillageID: beverlyID, Name: "Danvers", Address: "https://danvers.example.com", Online: true, Wants: true}})
	old := `"id":"` + beverlyID + `","name":"Beverly","state":"old_sign","online":true,"their_sign":true`
	if got := read(linked); !strings.Contains(got, old) || !strings.Contains(got, `"address":"https://danvers.example.com","listed_name":"Danvers"`) || !strings.Contains(got, `"name":"Lynn","state":"unknown"`) {
		t.Errorf("another coordinator: %s", got)
	}
	if wishes, _ := w.SignedVillages(); len(wishes) != 0 {
		t.Errorf("old signs are wishes: %v", wishes)
	}
	const again = "/api/village/admin/connections/open-again"
	for body, want := range map[string]struct {
		status int
		code   string
	}{
		`{"village_id":"` + beverlyID + `"}`:                                         {http.StatusBadRequest, ""},
		`{"village_id":"` + beverlyID + `","address":"https://beverly.example.com"}`: {http.StatusConflict, "changed"},
		`{"village_id":"` + lynnID + `","address":""}`:                               {http.StatusUnprocessableEntity, "unknown_village"},
		`{"village_id":"` + ipswichID + `","address":""}`:                            {http.StatusConflict, "no_sign"},
		`{"village_id":"x","address":""}`:                                            {http.StatusUnprocessableEntity, "unknown_village"},
	} {
		if rec := postReq(t, linked, again, "tok", body); rec.Code != want.status || want.code != "" && !strings.Contains(rec.Body.String(), `"code":"`+want.code+`"`) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	// To set the same sign once more is no yes.
	if code, body := set(linked, `{"object_id":"sign","village_ids":["`+beverlyID+`","`+lynnID+`"]}`); code != http.StatusOK || !strings.Contains(read(linked), old) {
		t.Errorf("the same sign again: %d %s", code, body)
	}
	rec := postReq(t, linked, again, "tok", `{"village_id":"`+beverlyID+`","address":"https://danvers.example.com"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Danvers","state":"opening"`) || strings.Contains(rec.Body.String(), "listed_name") {
		t.Errorf("the owner says yes: %d %s", rec.Code, rec.Body)
	}
	if wishes, _ := w.SignedVillages(); len(wishes) != 1 || wishes[0] != beverlyID {
		t.Errorf("after that the wishes are %v", wishes)
	}

	// The coordinator holds our roads shut; an old one; none now; and a refusal.
	insane := connectionsServer(t, w, wire.Roads{Type: wire.TypeRoads, Insane: &wire.Refusal{Refused: wire.CannotSave, Message: "it cannot save"}})
	if got := read(insane); !strings.Contains(got, `"link":"linked","message":"All roads of this village are impassable. The coordinator says: it cannot save"`) {
		t.Errorf("insane: %s", got)
	}
	w.SetVillageList(nil)
	if got := read(linked); !strings.Contains(got, `"link":"no_list"`) || !strings.Contains(got, `"villages":null`) || !strings.Contains(got, `"state":"unknown"`) {
		t.Errorf("an old coordinator: %s", got)
	}
	refused := connectionsServer(t, w, wire.Refusal{Refused: wire.WrongKey, Message: "the key is not valid"})
	if got := read(refused); !strings.Contains(got, `"link":"down"`) || !strings.Contains(got, `The coordinator says: wrong_key: the key is not valid`) || !strings.Contains(got, `"villages":null`) || !strings.Contains(got, `"state":"no_link"`) {
		t.Errorf("refused: %s", got)
	}
}
