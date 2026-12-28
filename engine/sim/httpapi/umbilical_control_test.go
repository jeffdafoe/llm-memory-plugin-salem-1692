package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
)

// controlServer builds a Server over the seeded world with the umbilical AND
// control both enabled, returning the server (for direct world inspection) and
// its handler.
func controlServer(t *testing.T, perms map[string][]string) (*Server, http.Handler) {
	t.Helper()
	srv := NewServer(seededWorld(t), permAuth{perms})
	srv.SetTelemetry(telemetry.New(8))
	srv.SetControlEnabled(true)
	return srv, srv.Handler()
}

func postReq(t *testing.T, h http.Handler, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// TestUmbilicalControl_OffByDefault: with the umbilical enabled but control NOT
// enabled, the mutating routes are not registered (404), while the read routes
// still work. Proves the independent second opt-in.
func TestUmbilicalControl_OffByDefault(t *testing.T) {
	srv := NewServer(seededWorld(t), permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(8)) // umbilical on, control NOT enabled
	h := srv.Handler()

	for _, p := range []string{"/api/village/umbilical/nudge", "/api/village/umbilical/phase"} {
		if rec := postReq(t, h, p, "tok", `{}`); rec.Code != http.StatusNotFound {
			t.Errorf("%s with control disabled = %d, want 404", p, rec.Code)
		}
	}
	// Read surface unaffected.
	if rec := req(t, h, "/api/village/umbilical/state", "tok"); rec.Code != http.StatusOK {
		t.Errorf("state route = %d, want 200 (read unaffected by control flag)", rec.Code)
	}
}

func TestUmbilicalControl_GateEnforced(t *testing.T) {
	_, h := controlServer(t, nil) // authed, no plugins/administer
	for _, p := range []string{"/api/village/umbilical/nudge", "/api/village/umbilical/phase"} {
		if rec := postReq(t, h, p, "tok", `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s as non-operator = %d, want 403", p, rec.Code)
		}
		if rec := postReq(t, h, p, "", `{}`); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s with no token = %d, want 401", p, rec.Code)
		}
	}
}

// TestUmbilicalNudge_StampsWarrant: a nudge stamps an admin warrant on the
// target actor in the live (mem-backed, running) world — verified by reading
// the actor's warrant state back through the world command channel.
func TestUmbilicalNudge_StampsWarrant(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)

	rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", `{"actor_id":"hannah"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("nudge = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalNudgeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.ActorID != "hannah" || !out.Stamped {
		t.Errorf("response = %+v, want actor=hannah stamped=true", out)
	}
	if out.Directive {
		t.Errorf("bare nudge (no message) reported directive=true, want false")
	}

	// Confirm the warrant actually landed on the live actor.
	res, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.Actors["hannah"].WarrantedSince != nil, nil
	}})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if warranted, _ := res.(bool); !warranted {
		t.Error("hannah has no warrant after nudge — StampWarrant did not take effect")
	}
}

// TestUmbilicalNudge_Directive: a nudge carrying a message stamps an
// AdminDirectiveWarrantReason (WarrantKindImpulse) on the target — the operator
// directive that surfaces in the forced tick's perception as an in-world felt
// impulse (ZBBS-WORK-329). Verified by reading the live actor's warrant reason
// back through the world command channel.
func TestUmbilicalNudge_Directive(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)

	rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", `{"actor_id":"hannah","message":"return home and rest"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("directive nudge = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalNudgeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.Directive || !out.Stamped {
		t.Errorf("response = %+v, want stamped=true directive=true", out)
	}

	// Confirm the directive reason (with the message) landed on the live actor.
	res, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		for _, m := range world.Actors["hannah"].Warrants {
			if r, ok := m.Reason.(sim.AdminDirectiveWarrantReason); ok {
				return r.Message, nil
			}
		}
		return "", nil
	}})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if msg, _ := res.(string); msg != "return home and rest" {
		t.Errorf("warrant directive message = %q, want %q", msg, "return home and rest")
	}
}

// TestUmbilicalNudge_News: form "news" records the message as an operator_news
// change notice and stamps the bare admin force, never the urge (LLM-1398).
func TestUmbilicalNudge_News(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)
	const news = "Word has come from the selectmen: your wage is raised."

	rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", `{"actor_id":"hannah","form":"news","message":"Word has come from the selectmen:\nyour wage is raised."}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("news nudge = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalNudgeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.Stamped || !out.News || out.Directive || out.Form != "news" {
		t.Errorf("response = %+v, want stamped, news, form=news, directive=false", out)
	}

	type state struct {
		lines []string
		kinds []sim.WarrantKind
	}
	res, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		var st state
		a := world.Actors["hannah"]
		for _, n := range a.Notices {
			if n.Data.Kind() == sim.NoticeKindOperatorNews {
				st.lines = append(st.lines, n.Data.Line())
			}
		}
		for _, m := range a.Warrants {
			st.kinds = append(st.kinds, m.Kind())
		}
		return st, nil
	}})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	st := res.(state)
	if len(st.lines) != 1 || st.lines[0] != news {
		t.Errorf("operator_news notices = %q, want [%q] (cleaned of the line break)", st.lines, news)
	}
	for _, k := range st.kinds {
		if k == sim.WarrantKindImpulse {
			t.Errorf("warrants %v carry an urge", st.kinds)
		}
	}
}

// TestUmbilicalNudge_DefaultFormIsTheUrge: no form, or form "urge", is the nudge
// as it was, and records no notice.
func TestUmbilicalNudge_DefaultFormIsTheUrge(t *testing.T) {
	for _, body := range []string{
		`{"actor_id":"hannah","message":"go to the well"}`,
		`{"actor_id":"hannah","message":"go to the well","form":"urge"}`,
	} {
		srv, h := controlServer(t, operatorPerms)
		rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d, want 200; body=%s", body, rec.Code, rec.Body.String())
		}
		var out umbilicalNudgeResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if !out.Stamped || !out.Directive || out.News || out.Form != "urge" {
			t.Errorf("%s: response = %+v, want stamped, directive, form=urge, news=false", body, out)
		}
		res, _ := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			return len(world.Actors["hannah"].Notices), nil
		}})
		if n, _ := res.(int); n != 0 {
			t.Errorf("%s: %d notices, want 0", body, n)
		}
	}
}

func TestUmbilicalNudge_BadInput(t *testing.T) {
	_, h := controlServer(t, operatorPerms)

	if rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", `{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("missing actor_id = %d, want 400", rec.Code)
	}
	// Unknown actor → the command rejects → 422.
	if rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", `{"actor_id":"nobody"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown actor = %d, want 422", rec.Code)
	}
	// LLM-1398: an unknown form, and a news form with no text, are refused.
	if rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", `{"actor_id":"hannah","form":"rumor","message":"x"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown form = %d, want 400", rec.Code)
	}
	for _, body := range []string{
		`{"actor_id":"hannah","form":"news"}`,
		`{"actor_id":"hannah","form":"news","message":" \n\t "}`,
	} {
		if rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", body, rec.Code)
		}
	}
	if rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", `{"actor_id":"nobody","form":"news","message":"x"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("news to an unknown actor = %d, want 422", rec.Code)
	}
}

// TestUmbilicalGrant covers the /grant route's coin path + status mappings
// against the seeded world (hannah = NPC, bram = PC). The full item-delta matrix
// (add/remove/delete-on-zero/floor/dup) lives at the command level in
// sim/holdings_commands_test.go; here we pin the HTTP contract.
func TestUmbilicalGrant(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)

	// Coin credit to an NPC, echoed back as the post-mutation balance. Grant is a
	// delta: hannah seeds with 25 coins (seededWorld, LLM-70), so +25 lands at 50.
	rec := postReq(t, h, "/api/village/umbilical/grant", "tok", `{"actor_id":"hannah","coins":25}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("grant coins = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalGrantResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Coins != 50 {
		t.Errorf("response coins=%d, want 50 (25 seed + 25 grant)", out.Coins)
	}
	// Confirm it landed on the live actor.
	res, _ := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.Actors["hannah"].Coins, nil
	}})
	if coins, _ := res.(int); coins != 50 {
		t.Errorf("live hannah coins=%d after grant, want 50 (25 seed + 25 grant)", coins)
	}

	// PC target works — the thing the editor's SetActorInventory can't do.
	if rec := postReq(t, h, "/api/village/umbilical/grant", "tok", `{"actor_id":"bram","coins":10}`); rec.Code != http.StatusOK {
		t.Errorf("grant to PC = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	// Empty grant (no coins, no items) → 400.
	if rec := postReq(t, h, "/api/village/umbilical/grant", "tok", `{"actor_id":"hannah"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("empty grant = %d, want 400", rec.Code)
	}
	// Missing actor_id → 400.
	if rec := postReq(t, h, "/api/village/umbilical/grant", "tok", `{"coins":5}`); rec.Code != http.StatusBadRequest {
		t.Errorf("missing actor_id = %d, want 400", rec.Code)
	}
	// Unknown actor → 404.
	if rec := postReq(t, h, "/api/village/umbilical/grant", "tok", `{"actor_id":"ghost","coins":5}`); rec.Code != http.StatusNotFound {
		t.Errorf("unknown actor = %d, want 404", rec.Code)
	}
	// Unknown item kind → 422 (fails resolution regardless of catalog state).
	if rec := postReq(t, h, "/api/village/umbilical/grant", "tok", `{"actor_id":"hannah","items":[{"item_kind":"dragon-egg","qty":1}]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown item = %d, want 422", rec.Code)
	}
}

func TestUmbilicalSettle(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)
	// Warrant hannah so there's something to settle.
	_, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		now := time.Now()
		world.Actors["hannah"].WarrantedSince = &now
		world.Actors["hannah"].WarrantDueAt = &now
		return nil, nil
	}})
	if err != nil {
		t.Fatalf("warrant hannah: %v", err)
	}

	rec := postReq(t, h, "/api/village/umbilical/settle", "tok", `{"actor_id":"hannah"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("settle = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalSettleResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.WasWarranted {
		t.Errorf("was_warranted = false, want true")
	}
	// Confirm the warrant is actually cleared on the live actor.
	res, _ := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.Actors["hannah"].WarrantedSince == nil, nil
	}})
	if cleared, _ := res.(bool); !cleared {
		t.Error("hannah still warranted after settle")
	}

	if rec := postReq(t, h, "/api/village/umbilical/settle", "tok", `{"actor_id":"nobody"}`); rec.Code != http.StatusNotFound {
		t.Errorf("settle unknown actor = %d, want 404", rec.Code)
	}
}

func TestUmbilicalRotate(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	rec := postReq(t, h, "/api/village/umbilical/rotate", "tok", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rotate = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalRotateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// seededWorld has no rotation-tagged objects → 0 flips, but a valid result.
	if out.ObjectsAffected != 0 {
		t.Errorf("objects_affected = %d, want 0 (no rotation objects seeded)", out.ObjectsAffected)
	}
}

func TestUmbilicalNeedThreshold(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)
	// Configure a threshold so there's a tunable key (mem-loaded world may have none).
	_, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.NeedThresholds = sim.NeedThresholds{"tiredness": 20}
		return nil, nil
	}})
	if err != nil {
		t.Fatalf("seed threshold: %v", err)
	}

	// Valid tune.
	rec := postReq(t, h, "/api/village/umbilical/settings/need-threshold", "tok", `{"need":"tiredness","value":15}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("tune = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	res, _ := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.Settings.NeedThresholds["tiredness"], nil
	}})
	if v, _ := res.(int); v != 15 {
		t.Errorf("threshold after tune = %d, want 15", v)
	}

	// Out of range → 400.
	if rec := postReq(t, h, "/api/village/umbilical/settings/need-threshold", "tok", `{"need":"tiredness","value":99}`); rec.Code != http.StatusBadRequest {
		t.Errorf("out-of-range = %d, want 400", rec.Code)
	}
	// Unknown (unconfigured) need → 400.
	if rec := postReq(t, h, "/api/village/umbilical/settings/need-threshold", "tok", `{"need":"ennui","value":10}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown need = %d, want 400", rec.Code)
	}
}

// TestUmbilicalSetNeeds covers the /set-needs control route (ZBBS-HOME-384)
// against the seeded world (hannah = NPC, bram = PC): absolute per-need values
// with unlisted needs untouched, the omitted-needs zero-all shortcut, the status
// mappings, and the need/value validation.
func TestUmbilicalSetNeeds(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)
	seed := func() {
		_, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors["hannah"].Needs = map[sim.NeedKey]int{"hunger": sim.NeedMax, "thirst": sim.NeedMax, "tiredness": sim.NeedMax}
			world.Actors["bram"].Needs = map[sim.NeedKey]int{"hunger": 10, "thirst": 10, "tiredness": 10}
			return nil, nil
		}})
		if err != nil {
			t.Fatalf("seed needs: %v", err)
		}
	}
	seed()

	// Absolute set on one actor: hunger→20, thirst→5; tiredness untouched; bram untouched.
	rec := postReq(t, h, "/api/village/umbilical/set-needs", "tok", `{"actor_id":"hannah","needs":{"hunger":20,"thirst":5}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("set hannah = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalSetNeedsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Set != 1 || len(out.Actors) != 1 || out.Actors[0].ID != "hannah" {
		t.Fatalf("response = %+v, want 1 actor (hannah)", out)
	}
	res, _ := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		hn := world.Actors["hannah"].Needs
		return []int{hn["hunger"], hn["thirst"], hn["tiredness"], world.Actors["bram"].Needs["hunger"]}, nil
	}})
	v, _ := res.([]int)
	if v[0] != 20 || v[1] != 5 || v[2] != sim.NeedMax || v[3] != 10 {
		t.Errorf("after set = hannah h/t/z=%d/%d/%d bram.hunger=%d, want 20/5/%d/10", v[0], v[1], v[2], v[3], sim.NeedMax)
	}

	// Zero-all shortcut (omitted needs): every actor's needs → 0.
	seed()
	rec = postReq(t, h, "/api/village/umbilical/set-needs", "tok", `{"all":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("zero-all = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode all: %v", err)
	}
	if out.Set != 2 {
		t.Errorf("zero-all = %d actors, want 2", out.Set)
	}
	res, _ = srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return []int{world.Actors["hannah"].Needs["tiredness"], world.Actors["bram"].Needs["hunger"]}, nil
	}})
	v, _ = res.([]int)
	if v[0] != 0 || v[1] != 0 {
		t.Errorf("after zero-all = hannah.tiredness=%d bram.hunger=%d, want 0/0", v[0], v[1])
	}

	// Explicit empty needs map behaves as the zero-all shortcut (differs from
	// omitted only at the JSON shape; both decode to an empty map).
	seed()
	if rec := postReq(t, h, "/api/village/umbilical/set-needs", "tok", `{"actor_id":"hannah","needs":{}}`); rec.Code != http.StatusOK {
		t.Fatalf("explicit empty needs = %d, want 200", rec.Code)
	}
	res, _ = srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return []int{world.Actors["hannah"].Needs["hunger"]}, nil
	}})
	if v, _ := res.([]int); v[0] != 0 {
		t.Errorf("explicit empty needs: hannah.hunger=%d, want 0", v[0])
	}

	// Validation: no target → 400; both targets → 400; unknown actor → 404;
	// unknown need → 400; out-of-range values → 400; non-integer value → 400.
	for _, tc := range []struct {
		body string
		want int
	}{
		{`{}`, http.StatusBadRequest},
		{`{"actor_id":"hannah","all":true}`, http.StatusBadRequest},
		{`{"actor_id":"nobody"}`, http.StatusNotFound},
		{`{"actor_id":"hannah","needs":{"sleepiness":1}}`, http.StatusBadRequest},
		{`{"actor_id":"hannah","needs":{"hunger":99}}`, http.StatusBadRequest},
		{`{"actor_id":"hannah","needs":{"hunger":-1}}`, http.StatusBadRequest},
		{`{"actor_id":"hannah","needs":{"hunger":20.5}}`, http.StatusBadRequest},
	} {
		if rec := postReq(t, h, "/api/village/umbilical/set-needs", "tok", tc.body); rec.Code != tc.want {
			t.Errorf("set-needs %s = %d, want %d", tc.body, rec.Code, tc.want)
		}
	}
}

// TestUmbilicalSetNeeds_RestWindow covers the tiredness/rest-window coupling
// (carried from HOME-383 into HOME-384, extended HOME-410): setting tiredness to
// 0 ends the rest — clears BreakUntil/SleepingUntil AND resets the StateResting
// macro-state to idle — while setting a non-zero tiredness leaves the rest alone.
func TestUmbilicalSetNeeds_RestWindow(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)
	// Seed maxed needs + an active break window on hannah.
	seed := func() {
		_, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
			until := time.Now().Add(time.Hour)
			a := world.Actors["hannah"]
			a.Needs = map[sim.NeedKey]int{"hunger": sim.NeedMax, "thirst": sim.NeedMax, "tiredness": sim.NeedMax}
			a.BreakUntil = &until
			a.SleepingUntil = &until
			a.State = sim.StateResting
			return nil, nil
		}})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	// tiredness → 0 clears the rest windows; hunger left untouched.
	seed()
	if rec := postReq(t, h, "/api/village/umbilical/set-needs", "tok", `{"actor_id":"hannah","needs":{"tiredness":0}}`); rec.Code != http.StatusOK {
		t.Fatalf("set tiredness 0 = %d, want 200", rec.Code)
	}
	res, _ := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["hannah"]
		return []any{a.Needs["tiredness"], a.Needs["hunger"], a.BreakUntil == nil, a.SleepingUntil == nil, a.State == sim.StateIdle}, nil
	}})
	v, _ := res.([]any)
	if v[0].(int) != 0 || v[1].(int) != sim.NeedMax || v[2] != true || v[3] != true || v[4] != true {
		t.Errorf("set tiredness 0: tiredness=%v hunger=%v breakNil=%v sleepNil=%v stateIdle=%v, want 0/%d/true/true/true", v[0], v[1], v[2], v[3], v[4], sim.NeedMax)
	}

	// Non-zero tiredness leaves the rest window alone.
	seed()
	if rec := postReq(t, h, "/api/village/umbilical/set-needs", "tok", `{"actor_id":"hannah","needs":{"tiredness":5}}`); rec.Code != http.StatusOK {
		t.Fatalf("set tiredness 5 = %d, want 200", rec.Code)
	}
	res, _ = srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["hannah"]
		return []any{a.Needs["tiredness"], a.BreakUntil != nil, a.State == sim.StateResting}, nil
	}})
	v, _ = res.([]any)
	if v[0].(int) != 5 || v[1] != true || v[2] != true {
		t.Errorf("set tiredness 5: tiredness=%v breakStillSet=%v stillResting=%v, want 5/true/true", v[0], v[1], v[2])
	}
}

func TestUmbilicalControl_NewRoutesGated(t *testing.T) {
	paths := []string{
		"/api/village/umbilical/settle",
		"/api/village/umbilical/rotate",
		"/api/village/umbilical/settings/need-threshold",
		"/api/village/umbilical/settings/huddle-loop",
		"/api/village/umbilical/set-needs",
		"/api/village/umbilical/set-position",
	}
	// Umbilical on but control NOT enabled → 404.
	srv := NewServer(seededWorld(t), permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(4))
	off := srv.Handler()
	for _, p := range paths {
		if rec := postReq(t, off, p, "tok", `{}`); rec.Code != http.StatusNotFound {
			t.Errorf("%s control-disabled = %d, want 404", p, rec.Code)
		}
	}
	// Control on but non-operator → 403.
	_, nonOp := controlServer(t, nil)
	for _, p := range paths {
		if rec := postReq(t, nonOp, p, "tok", `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s non-operator = %d, want 403", p, rec.Code)
		}
	}
}

func TestUmbilicalPhase_Flips(t *testing.T) {
	_, h := controlServer(t, operatorPerms)

	// seededWorld starts at night; force day.
	rec := postReq(t, h, "/api/village/umbilical/phase", "tok", `{"phase":"day"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("phase = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalPhaseResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.From != "night" || out.To != "day" {
		t.Errorf("transition = %s→%s, want night→day", out.From, out.To)
	}

	// Bad phase → 400.
	if rec := postReq(t, h, "/api/village/umbilical/phase", "tok", `{"phase":"dusk"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad phase = %d, want 400", rec.Code)
	}
}

// TestUmbilicalSetPosition_Teleports: the happy path — hannah teleports from
// her seeded tile (3,4) to the walkable dirt tile (0,0), the response reports
// the displacement, and the live actor's position + inside attribution moved.
func TestUmbilicalSetPosition_Teleports(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)

	rec := postReq(t, h, "/api/village/umbilical/set-position", "tok", `{"actor_id":"hannah","x":0,"y":0}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("set-position = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalSetPositionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.ActorID != "hannah" || out.FromX != 3 || out.FromY != 4 || out.X != 0 || out.Y != 0 {
		t.Errorf("response = %+v, want hannah (3,4)→(0,0)", out)
	}
	// Tile (0,0) is owned by no structure footprint, so the seeded
	// InsideStructureID ("tavern") reconciles to outdoors.
	if out.InsideStructureID != "" {
		t.Errorf("InsideStructureID = %q, want empty (outdoors)", out.InsideStructureID)
	}

	res, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["hannah"]
		return []any{a.Pos, a.InsideStructureID}, nil
	}})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	v, _ := res.([]any)
	if v[0].(sim.Position) != (sim.Position{X: 0, Y: 0}) || v[1].(sim.StructureID) != "" {
		t.Errorf("live actor = pos %v inside %q, want (0,0) outdoors", v[0], v[1])
	}
}

// TestUmbilicalSetPosition_Validation covers the rejection matrix: missing
// actor_id / missing coordinates (400), unknown actor (404), and an
// unwalkable target — the seeded deep-water tile (2,1) — refused (422)
// without moving the actor.
func TestUmbilicalSetPosition_Validation(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)

	cases := []struct {
		name string
		body string
		want int
	}{
		{"missing actor_id", `{"x":0,"y":0}`, http.StatusBadRequest},
		{"missing y", `{"actor_id":"hannah","x":0}`, http.StatusBadRequest},
		{"missing x and y", `{"actor_id":"hannah"}`, http.StatusBadRequest},
		{"unknown actor", `{"actor_id":"ghost","x":0,"y":0}`, http.StatusNotFound},
		{"unwalkable water tile", `{"actor_id":"hannah","x":2,"y":1}`, http.StatusUnprocessableEntity},
		{"out of bounds", `{"actor_id":"hannah","x":-105,"y":0}`, http.StatusUnprocessableEntity},
	}
	for _, c := range cases {
		if rec := postReq(t, h, "/api/village/umbilical/set-position", "tok", c.body); rec.Code != c.want {
			t.Errorf("%s = %d, want %d; body=%s", c.name, rec.Code, c.want, rec.Body.String())
		}
	}

	// None of the rejected calls moved her off the seeded tile.
	res, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return world.Actors["hannah"].Pos, nil
	}})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if pos, _ := res.(sim.Position); pos != (sim.Position{X: 3, Y: 4}) {
		t.Errorf("hannah moved to %v by a rejected set-position", pos)
	}
}

// TestUmbilicalNudge_DeclinedAtANonDeliberatingActor: nudging a PC stamps
// nothing — tryStampWarrant's agent-kind gate rejects it — and the response must
// say so. Stamped used to be computed BEFORE the stamp ("did this actor have an
// open cycle"), so this reported true while no warrant existed, telling an
// operator their nudge had landed when it had not (LLM-542).
func TestUmbilicalNudge_DeclinedAtANonDeliberatingActor(t *testing.T) {
	srv, h := controlServer(t, operatorPerms)

	rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", `{"actor_id":"bram"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("nudge = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out umbilicalNudgeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Stamped {
		t.Error("stamped=true for a PC nudge — the funnel declined it, nothing was stamped")
	}

	// Both halves: no open cycle AND no warrant retained without one. Checking
	// only WarrantedSince would pass on a warrant banked outside a cycle
	// (code_review).
	type warrantState struct {
		hasCycle bool
		count    int
	}
	res, err := srv.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		a := world.Actors["bram"]
		return warrantState{hasCycle: a.WarrantedSince != nil, count: len(a.Warrants)}, nil
	}})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	state, _ := res.(warrantState)
	if state.hasCycle {
		t.Error("bram (a PC) has an open warrant cycle after the nudge")
	}
	if state.count != 0 {
		t.Errorf("bram (a PC) holds %d warrants after the nudge, want 0", state.count)
	}
}
