package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
)

// browser is a player's browser at one village: his login there, or the cookie of a guest.
type browser struct {
	e      *connected
	login  string
	cookie string
}

// calls sends a request as the page of that village does. It returns the status and the answer,
// and keeps the cookie.
func (b *browser) calls(method, path, body string) (int, map[string]any) {
	b.e.t.Helper()
	req, err := http.NewRequestWithContext(b.e.t.Context(), method, b.e.url+"/api/village/"+path, strings.NewReader(body))
	if err != nil {
		b.e.t.Fatal(err)
	}
	req.Header.Set("Origin", b.e.url)
	if b.login != "" {
		req.Header.Set("Authorization", "Bearer "+b.login)
	}
	if b.cookie != "" {
		req.Header.Set("Cookie", b.cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.e.t.Fatalf("%s %s: %v", b.e.name, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	for _, c := range resp.Cookies() {
		if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" || c.Expires.After(time.Now()) || c.MaxAge > 0 {
			b.e.t.Errorf("the cookie is %+v", c)
		}
		if b.cookie = c.Name + "=" + c.Value; c.MaxAge < 0 {
			b.cookie = ""
		}
	}
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

// until calls pc/me until it says what is wanted.
func (b *browser) until(what string, is func(me map[string]any) bool) map[string]any {
	b.e.t.Helper()
	var me map[string]any
	for late := time.Now().Add(linkPatience); time.Now().Before(late); time.Sleep(20 * time.Millisecond) {
		if _, me = b.calls("POST", "pc/me", ""); is(me) {
			return me
		}
	}
	b.e.t.Fatalf("%s: it did not happen: %s; %v", b.e.name, what, me)
	return nil
}

func inside(me map[string]any, of, field string) any {
	in, _ := me[of].(map[string]any)
	return in[field]
}

// LLM-1552: Wendy of Salem plays in Beverly, with two real engines, the real coordinator, and
// nothing but the routes that her browser uses. Her login of Salem is unknown in Beverly, the
// code works once, and the cookie ends with the journey.
func TestAPlayerInAnotherVillage(t *testing.T) {
	t.Parallel()
	two := newTwoVillages(t)
	salem := startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	beverly := startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	salem.untilWorldKnows(beverly.id, true)
	beverly.untilWorldKnows(salem.id, true)
	salem.putSign(beverly.id)
	beverly.putSign(salem.id)

	home := &browser{e: salem, login: "wendy"}
	if status, out := home.calls("POST", "pc/create", `{"character_name":"Wendy Cole"}`); status != 200 {
		t.Fatal(status, out)
	}
	if status, out := home.calls("POST", "pc/outfit", `{"layers":[{"sheet":"res://assets/characters/layers/body.png","ramps":{"skin":4}},{"sheet":"res://assets/characters/layers/shirt.png","ramps":{"c4":25}}]}`); status != 200 {
		t.Fatal(status, out)
	}
	toSign := func(e *connected, other string, who sim.ActorID) {
		ask(e, func(w *sim.World) (any, error) {
			at := w.SignTo(other, sim.TilePos{}).Pos.Tile()
			return sim.SetActorPosition(who, sim.TilePos{X: at.X, Y: at.Y + 1}, time.Now()).Fn(w)
		})
	}
	there := `{"village_id":"` + beverly.id + `"}`
	if status, out := home.calls("POST", "pc/journey/start", there); status != 422 || out["code"] != "not_at_sign" {
		t.Errorf("from the inn: %d %v", status, out)
	}
	me := home.until("she is there", func(me map[string]any) bool { return me["exists"] == true })
	who := sim.ActorID(me["actor_id"].(string))
	toSign(salem, beverly.id, who)

	for late := time.Now().Add(linkPatience); ; time.Sleep(50 * time.Millisecond) { // the terms come in some seconds
		status, out := home.calls("GET", "pc/journey/plan?village_id="+beverly.id, "")
		if status == 200 {
			if out["village"] != "Beverly" || out["coins"] != 100.0 || out["stay_coins"] != 0.0 || len(out["stay"].([]any)) != 1 {
				t.Errorf("the plan is %v", out)
			}
			break
		}
		if out["code"] != "try_again" || time.Now().After(late) {
			t.Fatal(status, out)
		}
	}
	began := time.Now()
	if status, out := home.calls("POST", "pc/journey/start", there); status != 200 {
		t.Fatal(status, out)
	}
	if me := home.until("she is on her way", func(me map[string]any) bool { return me["away"] != nil }); me["exists"] != false || inside(me, "away", "village") != "Beverly" {
		t.Errorf("at home she reads %v", me)
	}
	home.until("Beverly has her", func(me map[string]any) bool { return inside(me, "away", "state") == "there" })
	t.Logf("she was there after %s", time.Since(began).Round(10*time.Millisecond))

	// The door.
	knock := func() string {
		t.Helper()
		status, out := home.calls("POST", "pc/journey/door", "")
		address, _ := out["address"].(string)
		code, ok := strings.CutPrefix(address, "https://beverly.example.com/#door=")
		if status != 200 || !ok {
			t.Fatalf("no door: %d %v", status, out)
		}
		return `{"code":"` + code + `"}`
	}
	stranger, guest := &browser{e: beverly}, &browser{e: beverly}
	if status, _ := stranger.calls("POST", "pc/me", ""); status != 401 {
		t.Errorf("without a login Beverly answers %d", status)
	}
	code := knock()
	if status, out := (&browser{e: salem}).calls("POST", "guest/enter", code); status != 401 || out["code"] != "door_shut" {
		t.Errorf("the code in her own village: %d %v", status, out)
	}
	if status, out := guest.calls("POST", "guest/enter", code); status != 200 || out["login_username"] != "wendy@salem" || guest.cookie == "" {
		t.Fatal(status, out)
	}
	if status, out := stranger.calls("POST", "guest/enter", code); status != 401 || out["code"] != "door_shut" || stranger.cookie != "" {
		t.Errorf("the code a second time: %d %v", status, out)
	}

	// She plays.
	me = guest.until("she is in Beverly", func(me map[string]any) bool { return me["exists"] == true })
	if me["character_name"] != "Wendy Cole" || me["login_username"] != "wendy@salem" || me["coins"] != 100.0 || inside(me, "guest", "village") != "Salem" ||
		inside(me, "guest", "address") != "https://salem.example.com" || me["sprite_id"] == nil || me["story"] != nil {
		t.Errorf("in Beverly she reads %v", me)
	}
	here := sim.ActorID(me["actor_id"].(string))
	x, y := int(me["x"].(float64)), int(me["y"].(float64))
	walked := false
	for i := range 25 { // up to two tiles away on any side: the sign, a fence or the edge can be in the way
		if walked || i == 12 { // 12 is where she stands
			continue
		}
		step, _ := json.Marshal(map[string]any{"destination": map[string]any{"kind": "position", "position": map[string]int{"x": x + i%5 - 2, "y": y + i/5 - 2}}})
		status, _ := guest.calls("POST", "pc/move", string(step))
		walked = status == 200
	}
	if !walked {
		t.Error("she cannot walk")
	}
	ctx, cancel := context.WithTimeout(t.Context(), linkPatience)
	defer cancel()
	live, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(beverly.url, "http")+"/api/village/events",
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {beverly.url}, "Cookie": {guest.cookie}}})
	if err != nil {
		t.Fatal(err)
	}
	live.SetReadLimit(-1)
	defer live.CloseNow()
	var seen struct{ Journeys []coordinator.Journey }
	two.look("/api/travelers", &seen)
	if len(seen.Journeys) != 1 || !seen.Journeys[0].Player || seen.Journeys[0].State != "there" {
		t.Errorf("the coordinator sees %+v, want a player", seen.Journeys)
	}

	// C4b: a session that was thrown out stays out when Beverly crashes at once, and nothing is
	// answered that is not saved.
	thief := &browser{e: beverly, cookie: guest.cookie}
	beverly.diskFull.Store(true)
	if status, out := guest.calls("POST", "guest/logout", ""); status != 503 || guest.cookie == "" {
		t.Errorf("a logout that is not saved: %d %v", status, out)
	}
	unsaved := &browser{e: beverly}
	if status, out := unsaved.calls("POST", "guest/enter", knock()); status != 503 || out["code"] != "not_saved" || unsaved.cookie != "" {
		t.Errorf("an entry that is not saved: %d %v", status, out)
	}
	beverly.diskFull.Store(false)
	if status, out := guest.calls("POST", "guest/enter", knock()); status != 200 {
		t.Fatal(status, out)
	}
	beverly.diskFull.Store(true) // so the end of the engine saves nothing, as a crash
	beverly.stop()
	beverly = startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	guest.e, stranger.e, thief.e = beverly, beverly, beverly
	if status, out := thief.calls("POST", "pc/me", ""); status != 401 || out["code"] != "guest_over" {
		t.Errorf("after the crash the old cookie is good again: %d %v", status, out)
	}
	guest.until("the new cookie is good after the crash", func(me map[string]any) bool { return me["exists"] == true })

	// Beverly starts again: she waits for the word of her home, and goes on with her cookie.
	beverly.stop() // with a save
	beverly = startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	guest.e, stranger.e = beverly, beverly
	if _, me := guest.calls("POST", "pc/me", ""); me["exists"] != true && inside(me, "guest", "held") != true {
		t.Errorf("after the restart she reads %v", me)
	}
	guest.until("she goes on", func(me map[string]any) bool { return me["exists"] == true })
	live, _, err = websocket.Dial(ctx, "ws"+strings.TrimPrefix(beverly.url, "http")+"/api/village/events",
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {beverly.url}, "Cookie": {guest.cookie}}})
	if err != nil {
		t.Fatal(err)
	}
	live.SetReadLimit(-1)
	defer live.CloseNow()

	// She goes home. The cookie is worth nothing from that moment.
	kept := &browser{e: beverly, cookie: guest.cookie}
	toSign(beverly, salem.id, here)
	if status, out := guest.calls("POST", "pc/journey/home", ""); status != 200 || out["address"] != "https://salem.example.com" {
		t.Fatal(status, out)
	}
	if guest.cookie != "" {
		t.Error("her browser keeps the cookie")
	}
	if status, out := kept.calls("GET", "agents", ""); status != 401 || out["code"] != "guest_over" {
		t.Errorf("the old cookie: %d %v", status, out)
	}
	home.until("she is home", func(me map[string]any) bool {
		return me["exists"] == true && me["coins"] == 100.0 && inside(me, "journey_end", "how") == "back"
	})
	for {
		if _, _, err := live.Read(ctx); err != nil {
			if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
				t.Errorf("the live connection ends with %v", err)
			}
			break
		}
	}
}
