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

// pc_attention_test.go — LLM-1642: the list and the letters on the wire. bram is alice's
// and an admin, cara is bob's.

func attentionServer(t *testing.T) (*sim.World, http.Handler) {
	t.Helper()
	w := triggerWorld(t)
	at := time.Date(2026, 12, 30, 14, 2, 11, 0, time.UTC)
	onWorld(t, w, func(world *sim.World) {
		world.Actors["bram"].IsAdmin = true
		world.SetAttention(sim.AttentionLine{Kind: sim.AttentionJoinRequests, For: sim.ToAdmins, Title: "Beverly would like to join your coordinator",
			Text: "Waits for your answer.", Items: []string{"K7QM-2XRD"}, At: at, Opens: sim.AttentionTarget{What: "join_requests"}}, at)
		world.SetAttention(sim.AttentionLine{Kind: "horse", For: sim.ToPlayer("bram"), Title: "Your horse needs to be fed",
			Items: []string{"h1"}, At: at.Add(-time.Hour), Opens: sim.AttentionTarget{What: "place", X: 0, Y: 4}}, at)
		world.SendLetter("bram", sim.Letter{Kind: sim.LetterRuling, Title: "First", Body: "one"}, at)
		world.SendLetter("bram", sim.Letter{Kind: sim.LetterRuling, Title: "Second", Body: "two"}, at.Add(time.Minute))
		world.SendLetter("cara", sim.Letter{Kind: sim.LetterRuling, Title: "Of Cara", Body: "secret"}, at)
	})
	return w, NewServer(w, loginAuth{}).Handler()
}

func postAttention(t *testing.T, h http.Handler, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/village/pc/"+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

type attentionReply struct {
	Attention *attentionWireDTO `json:"attention"`
}

func attentionIn(t *testing.T, rec *httptest.ResponseRecorder) *attentionWireDTO {
	t.Helper()
	var out attentionReply
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out.Attention == nil {
		t.Fatalf("%d %s (%v)", rec.Code, rec.Body, err)
	}
	return out.Attention
}

func TestPCMe_CarriesAttention(t *testing.T) {
	w, h := attentionServer(t)
	a := attentionIn(t, postAttention(t, h, "me", "alice", ""))
	ids := w.Published().Attention.Players["bram"].Letters
	got, _ := json.Marshal(a.Lines)
	want := fmt.Sprintf(`[{"kind":"join_requests","title":"Beverly would like to join your coordinator","text":"Waits for your answer.","at":"2026-12-30T14:02:11Z","waits":true,"new":["K7QM-2XRD"],"opens":{"what":"join_requests"}},`+
		`{"kind":"horse","title":"Your horse needs to be fed","text":"","at":"2026-12-30T13:02:11Z","waits":true,"new":["h1"],"opens":{"what":"place","x":0,"y":4}},`+
		`{"kind":"letters","title":"You have 2 new letters","text":"The newest: Second","at":"2026-12-30T14:03:11Z","waits":true,"new":["%s","%s"],"opens":{"what":"letters"}}]`, ids[1].ID, ids[0].ID)
	if string(got) != want {
		t.Errorf("lines\n%s\nwant\n%s", got, want)
	}
	if a.Run == "" || a.Rev != w.Published().Attention.Rev {
		t.Errorf("run %q, rev %d", a.Run, a.Rev)
	}
	if b := attentionIn(t, postAttention(t, h, "me", "bob", "")); len(b.Lines) != 1 || b.Lines[0].Kind != "letters" {
		t.Errorf("bob: %+v, want only his letter", b)
	}
	if rec := postAttention(t, h, "me", "nobody", ""); strings.Contains(rec.Body.String(), `"attention"`) {
		t.Errorf("without a character: %s", rec.Body)
	}
}

func TestPCAttention_SeenReadKeep(t *testing.T) {
	w, h := attentionServer(t)
	of := func(id sim.ActorID) []sim.PlayerLetter { return w.Published().Attention.Players[id].Letters }
	first, theirs := of("bram")[0].ID, of("cara")[0].ID

	a := attentionIn(t, postAttention(t, h, "attention/seen", "alice", `{"seen":{"join_requests":["K7QM-2XRD"],"letters":["`+first+`","`+theirs+`"],"new_kind":["x"]}}`))
	if len(a.Lines[0].New) != 0 || len(a.Lines[1].New) != 1 || len(a.Lines[2].New) != 1 {
		t.Errorf("seen: %+v", a.Lines)
	}
	a = attentionIn(t, postAttention(t, h, "letters/read", "alice", `{"ids":["`+first+`","`+theirs+`"]}`))
	if a.Lines[2].Title != "You have a new letter" || !of("cara")[0].ReadAt.IsZero() {
		t.Errorf("read: %+v, and cara's %+v", a.Lines, of("cara")[0])
	}
	attentionIn(t, postAttention(t, h, "letters/keep", "alice", `{"id":"`+first+`","keep":true}`))

	var list lettersResponse
	rec := getAs(t, h, "/api/village/pc/letters", "alice")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(list.Letters) != 2 || list.Letters[0].Title != "Second" || list.Letters[0].Read || list.Letters[0].Kept ||
		!list.Letters[1].Read || !list.Letters[1].Kept || list.Letters[1].Body != "one" || list.Rev != w.Published().Attention.Rev {
		t.Errorf("letters %+v", list)
	}

	for _, c := range []struct {
		path, token, body string
		status            int
		code              string
	}{
		{"letters/keep", "alice", `{"id":"` + theirs + `","keep":true}`, 404, `"code":"gone"`},
		{"letters/keep", "alice", `{"id":"` + first + `"}`, 400, ""},
		{"letters/keep", "alice", `{"keep":true}`, 400, ""},
		{"letters/read", "alice", `{"ids":["a"]} {}`, 400, ""},
		{"letters/read", "alice", `{"letters":[]}`, 400, ""},
		{"attention/seen", "alice", `nonsense`, 400, ""},
		{"attention/seen", "nobody", `{"seen":{}}`, 404, "no character"},
		{"attention/seen", "", `{"seen":{}}`, 401, ""},
	} {
		if rec := postAttention(t, h, c.path, c.token, c.body); rec.Code != c.status || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%s %s as %q: %d %s, want %d %s", c.path, c.body, c.token, rec.Code, rec.Body, c.status, c.code)
		}
	}
	if rec := getAs(t, h, "/api/village/pc/letters", "nobody"); rec.Code != 404 {
		t.Errorf("letters of nobody: %d", rec.Code)
	}
	if rec := getAs(t, h, "/api/village/pc/letters", ""); rec.Code != 401 {
		t.Errorf("letters without a login: %d", rec.Code)
	}
}

func TestPCLetterKeep_TheFiftyFirst(t *testing.T) {
	w, h := attentionServer(t)
	onWorld(t, w, func(world *sim.World) {
		for range sim.MaxKeptLetters {
			world.SendLetter("cara", sim.Letter{Kind: sim.LetterRuling, Title: "T", Body: "B"}, time.Now())
		}
	})
	letters := w.Published().Attention.Players["cara"].Letters
	for i, l := range letters {
		rec := postAttention(t, h, "letters/keep", "bob", `{"id":"`+l.ID+`","keep":true}`)
		if want := i < sim.MaxKeptLetters; (rec.Code == 200) != want {
			t.Fatalf("number %d: %d %s", i+1, rec.Code, rec.Body)
		}
		if i == sim.MaxKeptLetters && (rec.Code != 409 || !strings.Contains(rec.Body.String(), `"code":"full"`)) {
			t.Errorf("one too many: %d %s", rec.Code, rec.Body)
		}
	}
}

func TestTranslateEvent_AttentionChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.AttentionChanged{ActorID: "bram", Login: "alice", View: sim.AttentionView{Run: "r", Rev: 7}})
	if !ok || !frame.Private || frame.Target != "alice" || frame.ForActor != "bram" {
		t.Fatalf("frame %+v", frame)
	}
	if b, _ := json.Marshal(frame); string(b) != `{"type":"attention_changed","data":{"run":"r","rev":7,"lines":[]}}` {
		t.Errorf("wire %s", b)
	}
}

func TestUmbilicalAttention_NoTexts(t *testing.T) {
	w, _ := attentionServer(t)
	rec := httptest.NewRecorder()
	NewServer(w, loginAuth{}).handleUmbilicalAttention(rec, nil)
	body := rec.Body.String()
	if !strings.Contains(body, `"items":["K7QM-2XRD"]`) || !strings.Contains(body, `{"actor_id":"bram","letters":2,"unread":2,"kept":0,"kinds":{"ruling":2},"seen":0}`) {
		t.Errorf("body %s", body)
	}
	if strings.Contains(body, "secret") || strings.Contains(body, "Of Cara") {
		t.Errorf("the words of a letter: %s", body)
	}
}
