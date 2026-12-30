package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// runLink runs a link until the test ends.
func runLink(t *testing.T, link *villagelink.Link) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); link.Run(ctx) }()
	t.Cleanup(func() { stop(); <-done })
}

// The owner joins, reads the code, and leaves. An operator can do the same, and more. LLM-1638.
func TestTheOwnerJoinsACoordinator(t *testing.T) {
	refusal := wire.Refusal{Refused: wire.Waiting, Message: "not yet", Code: "K7QM-2XRD"}
	keys := make(chan string, 1000)
	coordinator := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys <- strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		w.WriteHeader(http.StatusForbidden)
		if r.Header.Get(wire.HeaderAddress) == "" { // the village leaves, and nobody knows this key
			_ = json.NewEncoder(w).Encode(wire.Refusal{Refused: wire.WrongKey, Message: "the key is not valid"})
			return
		}
		_ = json.NewEncoder(w).Encode(refusal)
	}))
	defer coordinator.Close()
	address := "ws" + strings.TrimPrefix(coordinator.URL, "http")
	host := strings.TrimPrefix(address, "ws://")

	link := villagelink.New(villagelink.Config{
		StateDir: t.TempDir(), VillageID: "00000000-0000-4000-8000-000000000001", VillageName: func() string { return "Salem" },
		VillageAddress: "https://salem.example.com", AskEvery: 20 * time.Millisecond,
	})
	var home atomic.Bool
	link.SetBetween(func(context.Context) (villagelink.Between, error) {
		return villagelink.Between{Away: []villagelink.Traveler{{Name: "Josiah Thorne", Village: "Beverly"}}}, nil
	})
	link.SetHomeward(func(context.Context, time.Time) (bool, error) { return home.Load(), nil }, nil)
	runLink(t, link)
	w := seededWorld(t)
	seedAdmin(t, w, "the-admin", "op")
	srv := NewServer(w, permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(8))
	srv.SetControlEnabled(true)
	srv.SetVillageLink(link)
	h := srv.Handler()

	const editor, umbilical = "/api/village/admin/coordinator/", "/api/village/umbilical/coordinator/"
	all := "" // every answer, to look for the key in it
	read := func() (out CoordinatorDTO) {
		t.Helper()
		one, two := req(t, h, "/api/village/coordinator", "tok"), req(t, h, "/api/village/umbilical/coordinator", "tok")
		all += one.Body.String() + two.Body.String()
		if one.Code != http.StatusOK || two.Code != http.StatusOK {
			t.Fatal(one.Code, two.Code)
		}
		if err := json.Unmarshal(one.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	post := func(path, body string, status int, code string) string {
		t.Helper()
		rec := postReq(t, h, path, "tok", body)
		all += rec.Body.String()
		if rec.Code != status || code != "" && !strings.Contains(rec.Body.String(), `"code":"`+code+`"`) {
			t.Errorf("%s %s: %d %s", path, body, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	check := func(query string) *httptest.ResponseRecorder { return req(t, h, wire.AddressCheckPath+query, "") }

	if got := strings.TrimSpace(req(t, h, "/api/village/coordinator", "tok").Body.String()); got != `{"contract_version":2,"state":"none","coordinator":"","code":"","since":null,"linked":false,"message":"This village has no coordinator. Enter the address of one, and it can be connected with other villages.","answer_read":true,"ask_again_at":null,"travelers":{"away":[],"guests":[]},"leaving":null,"requests":null}` {
		t.Errorf("without a coordinator: %s", got)
	}
	if rec := check("?nonce=abc"); rec.Code != http.StatusNotFound {
		t.Errorf("a proof without a coordinator: %d", rec.Code)
	}
	for _, body := range []string{`{"address":""}`, `{"address":"http://world.example.com"}`, `{"address":"10.0.0.5"}`, `{"address":"world.example.com/x"}`, `{}`} {
		post(editor+"join", body, http.StatusUnprocessableEntity, "address")
	}
	post(editor+"join", `{`, http.StatusBadRequest, "")
	// Only an operator may name this same machine, or give a key.
	post(editor+"join", `{"address":"`+address+`"}`, http.StatusUnprocessableEntity, "address")
	post(umbilical+"join", `{"address":"`+address+`","key":"abc"}`, http.StatusUnprocessableEntity, "key")
	post(editor+"ask-again", `{}`, http.StatusConflict, "not_now")

	post(umbilical+"join", `{"address":"`+address+`"}`, http.StatusOK, "")
	key := <-keys
	var out CoordinatorDTO
	for late := time.Now().Add(30 * time.Second); out.Code == ""; time.Sleep(5 * time.Millisecond) {
		if out = read(); time.Now().After(late) {
			t.Fatalf("no code: %+v", out)
		}
	}
	if out.State != "asking" || out.Coordinator != host || out.Code != refusal.Code || out.Since == nil || out.Linked || !out.AnswerRead ||
		out.Message != "Waiting for the owner of "+host+". Send them this code." {
		t.Errorf("it waits: %+v", out)
	}
	post(editor+"join", `{"address":"world.example.com"}`, http.StatusConflict, "not_now")
	if got := req(t, h, "/api/village/connections", "tok").Body.String(); !strings.Contains(got, `"link":"none"`) || !strings.Contains(got, "Waiting for the owner of") {
		t.Errorf("the connections: %s", got)
	}
	// It can still get another name, because nobody knows it yet.
	if rec := postReq(t, h, "/api/village/umbilical/settings/set", "tok", `{"key":"village_name","value":"Lynn"}`); rec.Code != http.StatusOK {
		t.Errorf("a new name while it asks: %d", rec.Code)
	}
	if rec := postReq(t, h, "/api/village/umbilical/settings/set", "tok", `{"key":"coordinator_address","value":"wss://x.example.com/link"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("the address as a setting: %d", rec.Code)
	}

	hash, err := wire.HashKey(key)
	if err != nil {
		t.Fatal(err)
	}
	var proof wire.AddressCheck
	if rec := check("?nonce=abc"); json.Unmarshal(rec.Body.Bytes(), &proof) != nil || proof.Proof != wire.Proof(hash, host, "abc") {
		t.Errorf("the proof: %d %s", rec.Code, rec.Body)
	}
	for _, query := range []string{"", "?nonce=", "?nonce=" + strings.Repeat("a", 500)} {
		if rec := check(query); rec.Code != http.StatusNotFound {
			t.Errorf("%.20s: %d", query, rec.Code)
		}
	}

	post(editor+"seen", `{}`, http.StatusOK, "")
	inWorld(t, w, func(w *sim.World) {
		w.AwayActors = map[sim.ActorID]*sim.Actor{"josiah": {ID: "josiah", DisplayName: "Josiah Thorne", Kind: sim.KindNPCShared,
			Away: &sim.AwayRecord{Status: sim.AwayTraveling, Since: time.Now(), Trip: &sim.Trip{ID: "44444444-4444-4444-8444-444444444444", VillageID: "00000000-0000-4000-8000-000000000002", VillageName: "Beverly"}}}}
	})
	const josiah = `{"away":[{"name":"Josiah Thorne","village":"Beverly"}],"guests":[]}`
	if body := req(t, h, "/api/village/coordinator", "tok").Body.String(); !strings.Contains(body, `"travelers":`+josiah) || !strings.Contains(body, `"leaving":null`) {
		t.Errorf("before it leaves: %s", body)
	}
	if body := post(editor+"leave", `{}`, http.StatusOK, ""); !strings.Contains(body, `"state":"leaving"`) || !strings.Contains(body, josiah[1:]) || !strings.Contains(body, `"leaving":{"until":"20`) {
		t.Errorf("it leaves: %s", body)
	}
	post(umbilical+"join", `{"address":"world.example.com"}`, http.StatusConflict, "not_now")
	if rec := postReq(t, h, "/api/village/umbilical/settings/set", "tok", `{"key":"village_name","value":"Lynn"}`); rec.Code != http.StatusConflict {
		t.Errorf("another name while it leaves: %d %s", rec.Code, rec.Body)
	}
	home.Store(true)
	for late := time.Now().Add(60 * time.Second); link.Membership().State != villagelink.None; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(late) {
			t.Fatal("it never leaves")
		}
	}
	if out := read(); out.State != "none" || out.Coordinator != "" || out.Code != "" || out.Leaving != nil {
		t.Errorf("after it left: %+v", out)
	}
	all += req(t, h, "/api/village/umbilical/settings", "tok").Body.String() + req(t, h, "/api/village/umbilical/village-link", "tok").Body.String()
	if strings.Contains(all, key) {
		t.Error("the key is in an answer")
	}

	// Nobody else may do or read any of this.
	for name, h := range map[string]http.Handler{"without a login": h, "a player": NewServer(seededWorld(t), permAuth{nil}).Handler()} {
		token := map[string]string{"without a login": "", "a player": "tok"}[name]
		for _, path := range []string{"join", "leave", "ask-again", "seen", "decide"} {
			if rec := postReq(t, h, editor+path, token, `{"address":"world.example.com"}`); rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
				t.Errorf("%s: %s %d", name, path, rec.Code)
			}
		}
		if rec := req(t, h, "/api/village/coordinator", token); rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
			t.Errorf("%s: it reads the state: %d", name, rec.Code)
		}
	}
}

// Each state has a sentence for the owner, and what the coordinator says is marked as its own.
func TestCoordinatorWords(t *testing.T) {
	now := time.Now()
	failed := func(word string) villagelink.Status {
		return villagelink.Status{LastFailure: &villagelink.Failure{Refused: word, Message: word + ": its own words"}}
	}
	seen := map[string]string{}
	for _, tc := range []struct {
		what   string
		m      villagelink.Membership
		status villagelink.Status
		want   string // a part of it
	}{
		{"none", villagelink.Membership{State: villagelink.None}, villagelink.Status{}, "has no coordinator"},
		{"asking", villagelink.Membership{State: villagelink.Asking}, villagelink.Status{}, "is asking world.example.com"},
		{"nobody there", villagelink.Membership{State: villagelink.Asking}, failed(""), "Is the address right?"},
		{"waiting", villagelink.Membership{State: villagelink.Asking}, failed(wire.Waiting), "Send them this code"},
		{"checking", villagelink.Membership{State: villagelink.Asking}, failed(wire.Checking), "is looking whether"},
		{"unreachable", villagelink.Membership{State: villagelink.Asking}, failed(wire.Unreachable), "cannot reach this village"},
		{"another village", villagelink.Membership{State: villagelink.Asking}, failed(wire.AnotherVillage), "did not find it there"},
		{"name taken", villagelink.Membership{State: villagelink.Asking}, failed(wire.NameTaken), "is called Salem already"},
		{"full", villagelink.Membership{State: villagelink.Asking}, failed(wire.Full), "Too many villages"},
		{"in use", villagelink.Membership{State: villagelink.Joined}, failed(wire.InUse), "a copy of this server"},
		{"cannot save", villagelink.Membership{State: villagelink.Asking}, failed(wire.CannotSave), "after the next save"},
		{"a backup", villagelink.Membership{State: villagelink.Joined}, failed(wire.Restored), "A backup was restored"},
		{"an older one", villagelink.Membership{State: villagelink.Asking}, failed(wire.WrongKey), "an older coordinator"},
		{"the key is gone", villagelink.Membership{State: villagelink.Joined}, failed(wire.WrongKey), "does not know the key"},
		{"another word", villagelink.Membership{State: villagelink.Asking}, failed("from the future"), "The coordinator says: from the future: its own words"},
		{"joined, not yet", villagelink.Membership{State: villagelink.Joined}, villagelink.Status{}, "is connecting to"},
		{"joined, no line", villagelink.Membership{State: villagelink.Joined}, failed(""), "tries again by itself"},
		{"restored there", villagelink.Membership{State: villagelink.Joined, Code: "K7QM-2XRD"}, failed(wire.Waiting), "approve it again"},
		{"connected", villagelink.Membership{State: villagelink.Joined}, villagelink.Status{Linked: true}, "is connected to world.example.com"},
		{"insane", villagelink.Membership{State: villagelink.Joined}, villagelink.Status{Linked: true, Insane: &wire.Refusal{Message: "x"}}, "impassable. The coordinator says: x"},
		{"no id", villagelink.Membership{State: villagelink.Joined}, villagelink.Status{Problem: "this village has no id"}, "has no id"},
		{"refused today", villagelink.Membership{State: villagelink.Declined, AskAgainAt: now.Add(time.Hour)}, villagelink.Status{}, "a day after that"},
		{"refused", villagelink.Membership{State: villagelink.Declined, AskAgainAt: now.Add(-time.Hour)}, villagelink.Status{}, "You can ask again."},
		{"ended", villagelink.Membership{State: villagelink.Ended}, villagelink.Status{}, "has ended the connection"},
		{"unanswered", villagelink.Membership{State: villagelink.Unanswered}, villagelink.Status{}, "two weeks"},
		{"lost", villagelink.Membership{State: villagelink.Lost}, villagelink.Status{}, "has lost its key"},
	} {
		if tc.m.State != villagelink.None {
			tc.m.Address = "wss://world.example.com/link"
		}
		got := coordinatorWords(tc.m, tc.status, "Salem", now)
		if !strings.Contains(got, tc.want) || !strings.HasSuffix(got, ".") && !strings.HasSuffix(got, "?") && !strings.Contains(got, "says:") {
			t.Errorf("%s: %q", tc.what, got)
		}
		if other, twice := seen[got]; twice {
			t.Errorf("%s and %s have the same words", tc.what, other)
		}
		seen[got] = tc.what
	}
}

// Without a coordinator the routes for players who travel are there, and say that there is no
// road: a player who is away when the village loses its coordinator must be able to call himself
// home.
func TestTheTravelRoutesAreAlwaysThere(t *testing.T) {
	srv := NewServer(seededWorld(t), permAuth{operatorPerms})
	srv.SetVillageLink(villagelink.New(villagelink.Config{}))
	srv.SetTravel(func() {}, func(context.Context) error { return nil })
	h := srv.Handler()
	for _, path := range []string{"journey/return", "journey/home", "journey/door"} {
		if rec := postReq(t, h, "/api/village/pc/"+path, "tok", `{}`); rec.Code == http.StatusNotFound && !strings.Contains(rec.Body.String(), `"code"`) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
}

// What the owner reads of a village that leaves, or has left.
func TestTheWordsOfLeaving(t *testing.T) {
	const address = "wss://world.example.com/link"
	for want, m := range map[string]villagelink.Membership{
		"This village is leaving world.example.com. Whoever is between two villages is called home first.": {State: villagelink.Leaving, Address: address, AnswerRead: true},
		"world.example.com has not confirmed that this village has left. The key may still be valid there, but nobody has it any more.": {
			State: villagelink.None, Unconfirmed: address},
		"This village has no coordinator. Enter the address of one, and it can be connected with other villages.": {
			State: villagelink.None, Unconfirmed: address, AnswerRead: true},
	} {
		if got := coordinatorWords(m, villagelink.Status{}, "Salem", time.Now()); got != want {
			t.Errorf("%s: %q", m.State, got)
		}
	}
}
