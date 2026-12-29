package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// guest_names_test.go — LLM-1552: what stands on the screen of a player from Salem in Beverly.

const jeffHere = sim.ActorID("7e57ab1e-0000-5000-8000-000000000001")

// guestWorld is Beverly with its John Ellis, Salem's John Ellis, Jeff Cole of Salem with the
// login "jeff@salem", and a player who has given himself the name "npc".
func guestWorld(t *testing.T) *sim.World {
	t.Helper()
	w := seededWorld(t)
	from := &sim.GuestMark{VillageID: "11111111-1111-4111-8111-111111111111", VillageName: "Salem"}
	add := func(id sim.ActorID, name, login string, kind sim.ActorKind, guest *sim.GuestMark) {
		_, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
			w.Settings.VillageName = "Beverly"
			w.Actors[id] = &sim.Actor{ID: id, DisplayName: name, LoginUsername: login, Kind: kind, Guest: guest, State: sim.StateIdle,
				InsideStructureID: "tavern", CurrentHuddleID: "talk", Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{}}
			w.Huddles["talk"] = &sim.Huddle{ID: "talk", StructureID: "tavern", Members: map[sim.ActorID]struct{}{"john": {}, "john-salem": {}, "npc": {}, jeffHere: {}}}
			return nil, nil
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
	add("john", "John Ellis", "", sim.KindNPCShared, nil)
	add("npc", "npc", "npc", sim.KindPC, nil)
	add("john-salem", "John Ellis of Salem", "", sim.KindNPCShared, from)
	add(jeffHere, "Jeff Cole of Salem", "jeff@salem", sim.KindPC, from)
	_, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		now := time.Now().UTC()
		for _, e := range []sim.ActionLogEntry{
			{ActorID: "john", ActionType: sim.ActionTypeSpoke, Text: "I am John Ellis, and that is John Ellis of Salem."},
			{ActorID: "john", ActionType: sim.ActionTypePaid, CounterpartyName: "John Ellis of Salem", Amount: 2},
		} {
			e.OccurredAt, e.HuddleID, e.StructureID = now, "talk", "tavern"
			if _, err := sim.AppendActionLogEntry(e).Fn(w); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func asPlayer(t *testing.T, srv *Server, method, path, login, body string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+login)
	srv.Handler().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestAGuestReadsTheNamesAsHeKnowsThem(t *testing.T) {
	srv := NewServer(guestWorld(t), tokenAuth{})
	_, body := asPlayer(t, srv, http.MethodPost, "/api/village/pc/me", "jeff@salem", "")
	var me pcMeResponse
	if err := json.Unmarshal([]byte(body), &me); err != nil {
		t.Fatal(err, body)
	}
	if me.CharacterName != "Jeff Cole" || me.LoginUsername != "jeff@salem" || me.ActorID != string(jeffHere) {
		t.Errorf("he is %q, %q, %q", me.CharacterName, me.LoginUsername, me.ActorID)
	}
	with := map[string]string{}
	for _, m := range me.HuddleMembers {
		with[m.Name] = m.Kind
	}
	if len(with) != 3 || with["John Ellis of Beverly"] != "npc" || with["John Ellis"] != "npc" || with["npc of Beverly"] != "pc" {
		t.Errorf("with him are %v", with)
	}
	if len(me.RecentSpeech) != 2 || me.RecentSpeech[0].SpeakerName != "John Ellis of Beverly" || me.RecentSpeech[0].Kind != "speech_npc" ||
		me.RecentSpeech[0].Text != "I am John Ellis, and that is John Ellis of Salem." ||
		me.RecentSpeech[1].Text != "John Ellis of Beverly pays John Ellis 2 coins." {
		t.Errorf("he heard %+v", me.RecentSpeech)
	}

	// Everybody else reads what he always read.
	if _, body := asPlayer(t, srv, http.MethodPost, "/api/village/pc/me", "npc", ""); !strings.Contains(body, `"name":"John Ellis"`) || strings.Contains(body, "Beverly") {
		t.Errorf("a player who lives here reads %s", body)
	}
}

// Every read of a player, as a whole: Beverly's John Ellis never stands there with the name of
// Jeff's neighbor, unless somebody says it.
func TestNoRouteShowsAGuestABareName(t *testing.T) {
	srv := NewServer(guestWorld(t), tokenAuth{})
	for _, path := range []string{"world", "agents", "objects", "rooms", "agent-drivers", "pc/quotes", "items", "npc-behaviors"} {
		status, ours := asPlayer(t, srv, http.MethodGet, "/api/village/"+path, "npc", "")
		same, his := asPlayer(t, srv, http.MethodGet, "/api/village/"+path, "jeff@salem", "")
		if status != http.StatusOK || same != status {
			t.Errorf("%s: %d, and %d for a guest", path, status, same)
		}
		if path == "agents" && !strings.Contains(his, `"display_name":"John Ellis of Beverly"`) {
			t.Errorf("he reads %s", his)
		}
		if strings.Count(his, "John Ellis of Beverly") != strings.Count(ours, `"John Ellis"`) || strings.Contains(his, "John Ellis of Salem") {
			t.Errorf("%s: he reads\n%s\nwhere others read\n%s", path, his, ours)
		}
		if strings.Contains(his, `"kind":"npc of`) {
			t.Errorf("%s: a word of the engine became a name", path)
		}
	}
}

// The words of a refusal have names too, and the status stays.
func TestAGuestReadsARefusalWithHisNames(t *testing.T) {
	srv := NewServer(guestWorld(t), tokenAuth{})
	status, body := asPlayer(t, srv, http.MethodPost, "/api/village/pc/pay", "jeff@salem", `{"seller":"John Ellis of Ipswich","item":"ale","qty":1,"amount":1}`)
	if status < 400 || strings.Contains(body, "of Salem") {
		t.Errorf("%d %s", status, body)
	}
	if status, _ := asPlayer(t, srv, http.MethodGet, "/api/village/agents", "wendy@salem", ""); status != http.StatusForbidden {
		t.Errorf("somebody with the login of a guest who is not here: %d", status)
	}
}

// He leaves while his payment is on its way. It is done, so the answer must say so.
func TestAGuestWhoLeavesReadsWhatHeDid(t *testing.T) {
	w := guestWorld(t)
	srv := NewServer(w, tokenAuth{})
	answer := func(body, kind string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.forGuest(rec, httptest.NewRequest(http.MethodPost, "/api/village/pc/pay", nil), "jeff@salem", func(rw http.ResponseWriter, _ *http.Request) {
			_, _ = w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { delete(w.Actors, jeffHere); return nil, nil }})
			rw.Header().Set("Content-Type", kind)
			rw.Header().Set("Content-Length", "7")
			rw.WriteHeader(http.StatusCreated)
			_, _ = rw.Write([]byte(body))
		})
		return rec
	}
	if rec := answer(`{"paid":"John Ellis"}`, "application/json"); rec.Code != http.StatusCreated || rec.Body.String() != `{"paid":"John Ellis of Beverly"}` || rec.Header().Get("Content-Length") != "" {
		t.Errorf("%d %s %v", rec.Code, rec.Body, rec.Header())
	}
	ran := false
	rec := httptest.NewRecorder()
	srv.forGuest(rec, httptest.NewRequest(http.MethodPost, "/api/village/pc/pay", nil), "jeff@salem", func(http.ResponseWriter, *http.Request) { ran = true })
	if ran || rec.Code != http.StatusForbidden {
		t.Errorf("he is not here, and the command ran %v, %d", ran, rec.Code)
	}
	w = guestWorld(t)
	srv = NewServer(w, tokenAuth{})
	if rec := answer("John Ellis has it", "text/plain"); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "Ellis") || !strings.Contains(rec.Header().Get("Content-Type"), "json") {
		t.Errorf("an answer that is no JSON: %d %s", rec.Code, rec.Body)
	}
}

func TestTheFramesOfAGuest(t *testing.T) {
	w := guestWorld(t)
	g := newGuestReader(w, "jeff@salem")
	if newGuestReader(w, "npc") != nil {
		t.Error("a player who lives here is read to like a guest")
	}
	for _, c := range []struct{ frame, want string }{
		{`{"type":"npc_spoke","data":{"text":"John Ellis is here","speaker_name":"John Ellis","n":12345678901234567890}}`,
			`{"data":{"n":12345678901234567890,"speaker_name":"John Ellis of Beverly","text":"John Ellis is here"},"type":"npc_spoke"}`},
		{`{"type":"room_event","data":{"actor_name":"npc","kind":"peer_arrival","text":"John Ellis arrives at the Inn, and says \"John Ellis is here\"."}}`,
			`{"data":{"actor_name":"npc of Beverly","kind":"peer_arrival","text":"John Ellis of Beverly arrives at the Inn, and says \"John Ellis is here\"."},"type":"room_event"}`},
		{`{"type":"pay_resolved","data":{"goods":"ale","message":"Not to John Ellis.","consumers":["John Ellis of Salem"]}}`,
			`{"data":{"consumers":["John Ellis"],"goods":"ale","message":"Not to John Ellis."},"type":"pay_resolved"}`},
		{`{"type":"noticeboard_content_changed","data":{"content_text":"John Ellis sells ale."}}`,
			`{"data":{"content_text":"John Ellis of Beverly sells ale."},"type":"noticeboard_content_changed"}`},
	} {
		if got, ok := g.frame([]byte(c.frame)); !ok || string(got) != c.want {
			t.Errorf("he gets\n%s\nwant\n%s", got, c.want)
		}
	}

	// Somebody new comes in: the frame is there before the snapshot that has him.
	frame, _ := json.Marshal(WireFrame{Type: "npc_created", Data: map[string]string{"id": "new", "display_name": "Ann Pike"}})
	go func() {
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
			w.Actors["new"] = &sim.Actor{ID: "new", DisplayName: "Ann Pike", Kind: sim.KindPC, LoginUsername: "ann", State: sim.StateIdle}
			return nil, nil
		}})
	}()
	if got, ok := g.frame(frame); !ok || !strings.Contains(string(got), `"Ann Pike of Beverly"`) {
		t.Errorf("somebody new is %s", got)
	}

	if got, ok := g.frame([]byte(`{"type":"npc_created","data":{"id":"never","display_name":"Ann Pike"}}`)); ok {
		t.Errorf("somebody whom no snapshot has: %s", got)
	}

	// He is held or has left: nothing more goes out.
	_, _ = w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { delete(w.Actors, jeffHere); return nil, nil }})
	if got, ok := g.frame([]byte(`{"type":"hello","data":{}}`)); ok {
		t.Errorf("he is not here and gets %s", got)
	}
	if _, ok := newGuestReader(w, "jeff@salem").frame([]byte(`[`)); ok {
		t.Error("a broken frame goes out")
	}
}

func BenchmarkAFrameForAGuest(b *testing.B) {
	snap := &sim.Snapshot{VillageName: "Beverly", Actors: map[sim.ActorID]*sim.ActorSnapshot{
		jeffHere: {DisplayName: "Jeff Cole of Salem", Kind: sim.KindPC, Guest: &sim.GuestMark{VillageName: "Salem"}},
	}}
	for i := range 100 {
		snap.Actors[sim.ActorID(fmt.Sprint(i))] = &sim.ActorSnapshot{DisplayName: fmt.Sprintf("Name%d Last%d", i, i), Kind: sim.KindNPCShared}
	}
	b.Run("names", func(b *testing.B) {
		for b.Loop() {
			sim.NamesSeenBy(snap, jeffHere)
		}
	})
	names := sim.NamesSeenBy(snap, jeffHere)
	b.Run("frame", func(b *testing.B) {
		for b.Loop() {
			v, _ := decodeAny([]byte(`{"type":"npc_spoke","data":{"text":"Good day to you all.","speaker_name":"Name7 Last7","huddle_id":"7e57ab1e-0000-5000-8000-000000000001","at":"2026-12-29T10:00:00Z"}}`))
			_, _ = json.Marshal(seenByGuest(names, "npc_spoke", "", v))
		}
	})
}
