package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// guest_login_test.go — LLM-1552: the cookie of a guest. The code itself, and when a session
// is good, are in cmd/engine/players_rows_test.go.

// refuses is an Authenticator that must not see the session of a guest.
type refuses struct {
	t    *testing.T
	seen []string
}

func (a *refuses) Verify(token string) VerifyResult {
	a.seen = append(a.seen, token)
	if token == "" {
		return VerifyResult{Reason: "missing"}
	}
	return VerifyResult{Valid: true, User: &AuthUser{Username: token, Realms: []string{"salem"}, Permissions: operatorPerms}}
}

// guestRequest is one of a page of this village, with cookies.
func guestRequest(srv http.Handler, method, path, body string, change func(*http.Request), cookies ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://beverly.example.com"+path, strings.NewReader(body))
	req.Header.Set("Origin", "http://beverly.example.com")
	for _, c := range cookies {
		req.Header.Add("Cookie", c)
	}
	if change != nil {
		change(req)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func codeOf(rec *httptest.ResponseRecorder) string {
	var body struct{ Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body.Code
}

// withSession gives the guest of guestWorld a session, and Beverly a road.
func withSession(t *testing.T, w *sim.World) (cookie string) {
	t.Helper()
	secret := sim.NewSecret()
	w.SetVillageRoads([]sim.VillageRoad{{VillageID: "11111111-1111-4111-8111-111111111111", Name: "Salem", Open: true, Session: "1", Address: "https://salem.example.com"}}, true)
	inWorld(t, w, func(w *sim.World) { w.Actors[jeffHere].GuestSession = sim.SecretHash(secret) })
	return guestCookie + "=" + secret
}

func inWorld(t *testing.T, w *sim.World, f func(*sim.World)) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { f(w); return nil, nil }}); err != nil {
		t.Fatal(err)
	}
}

func TestTheCookieOfAGuest(t *testing.T) {
	w := guestWorld(t)
	cookie := withSession(t, w)
	others := &refuses{t: t}
	srv := NewServer(w, others)
	srv.SetTravel(func() {}, func(context.Context) error { return nil })
	h := srv.Handler()
	const me = "/api/village/pc/me"

	rec := guestRequest(h, "POST", me, "", nil, cookie)
	var got pcMeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body, err)
	}
	if !got.Exists || got.CharacterName != "Jeff Cole" || got.LoginUsername != "jeff@salem" || got.CanEdit || got.Guest == nil ||
		got.Guest.Village != "Salem" || got.Guest.Address != "https://salem.example.com" || !got.Guest.RoadOpen || got.Guest.Held {
		t.Errorf("he reads %s", rec.Body)
	}

	for _, c := range []struct {
		what    string
		change  func(*http.Request)
		cookies []string
		status  int
		code    string
	}{
		{"another site", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example.com") }, []string{cookie}, 401, ""},
		{"no origin", func(r *http.Request) { r.Header.Del("Origin") }, []string{cookie}, 401, ""},
		{"a page that shows somebody else", func(r *http.Request) { r.Header.Set(playerHeader, "npc") }, []string{cookie}, 401, ""},
		{"a cookie that is no session", nil, []string{guestCookie + "=" + sim.NewSecret()}, 401, "guest_over"},
		{"the hash in place of the cookie", nil, []string{guestCookie + "=" + sim.SecretHash(strings.TrimPrefix(cookie, guestCookie+"="))}, 401, "guest_over"},
		{"an empty cookie", nil, []string{guestCookie + "="}, 401, "guest_over"},
		{"the session as a bearer", func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+guestToken+strings.TrimPrefix(cookie, guestCookie+"="))
		}, nil, 401, ""},
		{"with an account here too, the guest goes first", nil, []string{cookie, sessionCookie + "=npc"}, 200, ""},
		{"and when the visit is over he is told", nil, []string{guestCookie + "=x", sessionCookie + "=npc"}, 401, "guest_over"},
	} {
		rec := guestRequest(h, "POST", me, "", c.change, c.cookies...)
		if rec.Code != c.status || codeOf(rec) != c.code {
			t.Errorf("%s: %d %s", c.what, rec.Code, rec.Body)
		}
		if gone := strings.Contains(rec.Header().Get("Set-Cookie"), guestCookie+"=; Path=/; Max-Age=0"); gone != (c.code == "guest_over") {
			t.Errorf("%s: the cookie is deleted %v: %q", c.what, gone, rec.Header().Get("Set-Cookie"))
		}
	}
	for _, token := range others.seen {
		if token != "" && token != "npc" {
			t.Errorf("llm-memory was asked for %q", token)
		}
	}

	// No right, whatever his row says.
	inWorld(t, w, func(w *sim.World) { w.Actors[jeffHere].IsAdmin = true })
	for _, path := range []string{"GET /api/village/admin/settings", "GET /api/village/activity/recent", "GET /api/village/roads", "POST /api/village/admin/phase"} {
		method, path, _ := strings.Cut(path, " ")
		if rec := guestRequest(h, method, path, `{"phase":"day"}`, nil, cookie); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d for a guest", path, rec.Code)
		}
	}
	for _, path := range []string{"pc/create", "pc/outfit"} {
		if rec := guestRequest(h, "POST", "/api/village/"+path, `{"character_name":"Mad Max"}`, nil, cookie); rec.Code < 400 {
			t.Errorf("%s: %d for a guest", path, rec.Code)
		}
	}
	if rec := guestRequest(h, "POST", "/api/village/pc/journey/start", `{"village_id":"11111111-1111-4111-8111-111111111111"}`, nil, cookie); codeOf(rec) != "guest" {
		t.Errorf("he goes on to a third village: %d %s", rec.Code, rec.Body)
	}
}

func TestAGuestWhoIsHeldReadsWhy(t *testing.T) {
	w := guestWorld(t)
	cookie := withSession(t, w)
	srv := NewServer(w, tokenAuth{})
	srv.SetTravel(func() {}, func(context.Context) error { return nil })
	h := srv.Handler()
	hold := func(status sim.AwayStatus) {
		inWorld(t, w, func(w *sim.World) {
			a := w.Actors[jeffHere]
			if a == nil {
				a = w.AwayActors[jeffHere]
			}
			delete(w.Actors, jeffHere)
			a.Away = &sim.AwayRecord{Status: status, Since: time.Now()}
			w.AwayActors = map[sim.ActorID]*sim.Actor{jeffHere: a}
		})
	}
	hold(sim.AwayHeld)
	rec := guestRequest(h, "POST", "/api/village/pc/me", "", nil, cookie)
	var got pcMeResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || got.Exists || got.Guest == nil || !got.Guest.Held || got.Guest.HeldSince == nil || got.Guest.Village != "Salem" || !strings.Contains(got.Guest.Message, "thick fog") || got.LoginUsername != "jeff@salem" || got.Guest.Address == "" {
		t.Errorf("he reads %d %s", rec.Code, rec.Body)
	}
	for _, path := range []string{"GET /api/village/agents", "GET /api/village/world", "GET /api/village/terrain", "GET " + pcSeenPath, "POST /api/village/pc/speak", "POST /api/village/pc/journey/home"} {
		method, path, _ := strings.Cut(path, " ")
		if rec := guestRequest(h, method, path, `{"text":"hello"}`, nil, cookie); rec.Code != http.StatusForbidden || codeOf(rec) != "held" || strings.Contains(rec.Header().Get("Set-Cookie"), guestCookie) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	hold(sim.AwayLeft)
	if rec := guestRequest(h, "POST", "/api/village/pc/me", "", nil, cookie); rec.Code != 401 || codeOf(rec) != "guest_over" {
		t.Errorf("he has gone home: %d %s", rec.Code, rec.Body)
	}
}

func TestLogoutOfAGuest(t *testing.T) {
	w := guestWorld(t)
	cookie := withSession(t, w)
	srv := NewServer(w, tokenAuth{})
	srv.SetTravel(func() {}, func(context.Context) error { return nil })
	h := srv.Handler()
	if rec := guestRequest(h, "POST", "/api/village/guest/logout", "", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example.com") }, cookie); rec.Code != 401 {
		t.Errorf("another site logs him out: %d", rec.Code)
	}
	// A logout that is not saved is none: after a crash the cookie would be good again.
	saves, full := 0, true
	srv.saveVillage = func(context.Context) error {
		if saves++; full {
			return errors.New("the disk is full")
		}
		return nil
	}
	if rec := guestRequest(h, "POST", "/api/village/guest/logout", "", nil, cookie); rec.Code != 503 {
		t.Errorf("a logout that is not saved: %d", rec.Code)
	}
	if rec := guestRequest(h, "POST", "/api/village/pc/me", "", nil, cookie); rec.Code != 200 {
		t.Errorf("and he is logged in no more: %d", rec.Code)
	}
	full = false
	if rec := guestRequest(h, "POST", "/api/village/guest/logout", "", nil, cookie); saves != 2 || rec.Code != 200 || !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("%d %v", rec.Code, rec.Header())
	}
	if rec := guestRequest(h, "POST", "/api/village/pc/me", "", nil, cookie); codeOf(rec) != "guest_over" {
		t.Errorf("after the logout: %d %s", rec.Code, rec.Body)
	}
	if w.Published().Actors[jeffHere] == nil {
		t.Error("he has left the village")
	}
}

func TestTheDoor(t *testing.T) {
	w := guestWorld(t)
	srv := NewServer(w, tokenAuth{})
	srv.SetTravel(func() {}, func(context.Context) error { return nil })
	h := srv.Handler()
	enter := func(body string, change func(*http.Request)) *httptest.ResponseRecorder {
		return guestRequest(h, "POST", "/api/village/guest/enter", body, change)
	}
	before := w.Published().AtTick
	for body, status := range map[string]int{
		`{"code":"` + sim.NewSecret() + `"}`: 401, `{"code":"x"}`: 401, `{"code":""}`: 401, `{}`: 401, `[]`: 400, `{"code":"x"} {}`: 400, `{"code":"` + strings.Repeat("x", 2000) + `"}`: 400,
	} {
		if rec := enter(body, nil); rec.Code != status || rec.Header().Get("Set-Cookie") != "" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%.40s: %d %s %v", body, rec.Code, rec.Body, rec.Header())
		}
	}
	if now := w.Published().AtTick; now != before {
		t.Errorf("wrong codes have run %d commands", now-before)
	}
	for _, origin := range []string{"", "https://evil.example.com", "null"} {
		if rec := enter(`{"code":"`+sim.NewSecret()+`"}`, func(r *http.Request) { r.Header.Set("Origin", origin) }); rec.Code != 403 {
			t.Errorf("from %q: %d", origin, rec.Code)
		}
	}
}

// Without a coordinator nobody travels, and nothing of it is there, a cookie included.
func TestNothingIsOpenWithoutACoordinator(t *testing.T) {
	w := guestWorld(t)
	cookie := withSession(t, w)
	h := NewServer(w, &refuses{t: t}).Handler()
	for _, path := range []string{"GET pc/journey/plan", "POST pc/journey/start", "POST pc/journey/door", "POST pc/journey/return", "POST pc/journey/home", "POST guest/enter", "POST guest/logout"} {
		method, path, _ := strings.Cut(path, " ")
		if rec := guestRequest(h, method, "/api/village/"+path, `{}`, nil, sessionCookie+"=npc"); rec.Code != 404 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	if rec := guestRequest(h, "POST", "/api/village/pc/me", "", nil, cookie); rec.Code != 401 || codeOf(rec) != "" {
		t.Errorf("the cookie of a guest: %d %s", rec.Code, rec.Body)
	}
}

// Every route for travelers but the two of the door asks for a login.
func TestTheRoutesOfTravelersAskForALogin(t *testing.T) {
	srv := NewServer(guestWorld(t), &refuses{t: t})
	srv.SetTravel(func() {}, func(context.Context) error { return nil })
	h := srv.Handler()
	for _, path := range []string{"GET pc/journey/plan", "POST pc/journey/start", "POST pc/journey/door", "POST pc/journey/return", "POST pc/journey/home", "POST guest/logout", "POST pc/me"} {
		method, path, _ := strings.Cut(path, " ")
		if rec := guestRequest(h, method, "/api/village/"+path, `{}`, nil); rec.Code != 401 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}

func TestPCMeOfAPlayerWhoIsAway(t *testing.T) {
	w := guestWorld(t)
	srv := NewServer(w, tokenAuth{})
	const beverly = "22222222-2222-4222-8222-222222222222"
	since := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	inWorld(t, w, func(w *sim.World) {
		a := w.Actors["npc"]
		delete(w.Actors, "npc")
		a.Away = &sim.AwayRecord{Status: sim.AwayTraveling, Since: since, Trip: &sim.Trip{ID: "x", VillageID: beverly, VillageName: "Ipswich"}}
		w.AwayActors = map[sim.ActorID]*sim.Actor{"npc": a}
	})
	var got pcMeResponse
	_, body := asPlayer(t, srv, "POST", "/api/village/pc/me", "npc", "")
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if got.Exists || got.Away == nil || *got.Away != (pcAwayDTO{VillageID: beverly, Village: "Ipswich", State: "on_the_way", Since: since}) || got.CharacterName != "npc" {
		t.Errorf("he reads %s", body)
	}
	// Nobody else reads where he is by this route.
	if _, body := asPlayer(t, srv, "POST", "/api/village/pc/me", "wendy", ""); strings.Contains(body, "Ipswich") {
		t.Errorf("somebody else reads %s", body)
	}
	if status, body := asPlayer(t, srv, "POST", "/api/village/pc/create", "npc", `{"character_name":"Ann"}`); status != 409 {
		t.Errorf("he makes a second character: %d %s", status, body)
	}
}

// Every refusal has a code of its own meaning, and each reason has words.
func TestTheWordsOfRefusals(t *testing.T) {
	for _, r := range journeyRefusals {
		rec := httptest.NewRecorder()
		writeJourneyError(rec, r.err)
		if rec.Code != r.status || codeOf(rec) != r.code || r.code == "" {
			t.Errorf("%v: %d %s", r.err, rec.Code, rec.Body)
		}
	}
	reasons := []string{sim.RefusedFull, sim.RefusedToday, sim.RefusedTooMuch, sim.RefusedName, sim.RefusedLogin, sim.RefusedNoPlace, sim.RefusedNoPerson, sim.RefusedLeaving}
	for _, reason := range reasons {
		if refusedInWords[reason] == "" {
			t.Errorf("no words for %q", reason)
		}
	}
	for reason := range refusedInWords {
		if !slices.Contains(reasons, reason) {
			t.Errorf("%q is no reason", reason)
		}
	}
}
