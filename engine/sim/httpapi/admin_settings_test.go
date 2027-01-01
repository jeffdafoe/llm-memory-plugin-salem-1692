package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const settingsRoute = "/api/village/admin/settings"

// testNightWatch puts one game in test for the length of a test.
func testNightWatch(t *testing.T) {
	t.Helper()
	old := sim.GamesInTest
	sim.GamesInTest = []string{"night-watch"}
	t.Cleanup(func() { sim.GamesInTest = old })
}

// An admin reads the window and changes a setting. Nobody else can (LLM-1666).
func TestSettingsWindow(t *testing.T) {
	testNightWatch(t)
	w := seededWorld(t)
	seedAdmin(t, w, "pc-tester", "tester")
	inWorld(t, w, func(w *sim.World) { w.Settings.TestGames = "night-watch:tester" }) // else one is left out
	srv := NewServer(w, okAuth{})
	srv.SetSettingDefaults(map[string]string{"visitor_max_concurrent": "2"})
	set := func(key, value string) (int, string) {
		t.Helper()
		body, err := json.Marshal(umbilicalSettingSetRequest{Key: key, Value: value})
		if err != nil {
			t.Fatal(err)
		}
		rec := post(t, srv, settingsRoute, string(body))
		return rec.Code, rec.Body.String()
	}
	read := func() (SettingsDTO, map[string]SettingDTO) {
		t.Helper()
		rec := req(t, srv.Handler(), settingsRoute, testToken)
		var out SettingsDTO
		if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("%d, %v: %s", rec.Code, err, rec.Body)
		}
		byKey := map[string]SettingDTO{}
		for _, one := range out.Settings {
			byKey[one.Key] = one
		}
		return out, byKey
	}

	window, all := read()
	if len(all) != len(sim.SettingKeys()) || len(window.Sections) != len(sim.SettingSections) {
		t.Errorf("%d settings and %d sections", len(all), len(window.Sections))
	}
	for _, section := range window.Sections {
		for _, key := range section.Keys {
			if all[key].Name == "" {
				t.Errorf("%s is in %s without a name", key, section.Name)
			}
		}
	}
	if one := all["visitor_max_concurrent"]; one.Default != "2" || one.Kind != "int" || one.Unit != "NPCs" || one.TakesEffect != "immediately" {
		t.Errorf("%+v", one)
	}
	if !all["village_name"].Fixed || !all["village_id"].Fixed || !all["coordinator_address"].Fixed || !all["agent_ticks_paused"].Opposite {
		t.Error("what is fixed, or the other way round")
	}

	if status, body := set("visitor_max_concurrent", "5"); status != http.StatusOK || !strings.Contains(body, `"value":"5"`) {
		t.Errorf("%d %s", status, body)
	}
	if status, body := set(sim.PrivacyPolicySettingKey, strings.Repeat("<", 20000)); status != http.StatusOK {
		t.Errorf("%d %.200s", status, body)
	}
	if _, all := read(); all["visitor_max_concurrent"].Value != "5" || len(all[sim.PrivacyPolicySettingKey].Value) != 20000 {
		t.Error("the changes are not there")
	}
	for key, value := range map[string]string{
		"visitor_max_concurrent": "many", "no_such_key": "1", "village_name": "Lynn", " village_name ": "Lynn",
		"village_id": "x", "coordinator_address": "wss://example.com/link", "world_dawn_time": "banana",
	} {
		if status, body := set(key, value); status != http.StatusBadRequest || !strings.Contains(body, "error") {
			t.Errorf("%s = %s: %d %s", key, value, status, body)
		}
	}

	if rec := post(t, srv, settingsRoute, `{"key":"privacy_policy"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("without a value: %d", rec.Code)
	}
	if _, all := read(); all[sim.PrivacyPolicySettingKey].Value == "" {
		t.Error("the policy is gone")
	}

	stranger := seededWorld(t)
	seedPC(t, stranger, "pc-tester", "tester", 1, 1)
	srv = NewServer(stranger, okAuth{})
	if status, _ := set("visitor_max_concurrent", "5"); status != http.StatusForbidden {
		t.Errorf("a player who is no admin: %d", status)
	}
	if rec := req(t, srv.Handler(), settingsRoute, testToken); rec.Code != http.StatusForbidden {
		t.Errorf("a player who is no admin reads: %d", rec.Code)
	}
	if rec := req(t, srv.Handler(), settingsRoute, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a login: %d", rec.Code)
	}
}

// What open games must hear at once goes out once for each change, with the values after it.
func TestSettingsWindowTellsOpenGames(t *testing.T) {
	w := seededWorld(t)
	seedAdmin(t, w, "pc-tester", "tester")
	srv := NewServer(w, okAuth{})
	var frames []any
	inWorld(t, w, func(w *sim.World) {
		w.Settings.ZoomMinAdmin, w.Settings.ZoomMinRegular = 0.1, 0.3
		w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
			if frame, ok := TranslateEvent(e); ok {
				frames = append(frames, frame.Data)
			}
		}))
	})
	for _, tc := range []struct {
		body string
		want []any
	}{
		{`{"key":"world_zoom_min_regular","value":"0.25"}`, []any{zoomSettingsChangedWireDTO{ZoomMinAdmin: 0.1, ZoomMinRegular: 0.25}}},
		{`{"key":"agent_ticks_paused","value":"true"}`, []any{agentTicksPausedChangedWireDTO{AgentTicksPaused: true}}},
		{`{"key":"constable_wage_per_day","value":"16"}`, nil},
		{`{"key":"world_zoom_min_admin","value":"0"}`, nil}, // refused
	} {
		inWorld(t, w, func(*sim.World) { frames = nil })
		post(t, srv, settingsRoute, tc.body)
		inWorld(t, w, func(*sim.World) {
			if !reflect.DeepEqual(frames, tc.want) {
				t.Errorf("%s: %#v, want %#v", tc.body, frames, tc.want)
			}
		})
	}
}

// An admin who may not open every game in test does not read of one in the window: no key, no name.
func TestSettingsWindowIsSilentAboutTestGames(t *testing.T) {
	testNightWatch(t)
	w := seededWorld(t)
	seedAdmin(t, w, "pc-tester", "tester")
	h := NewServer(w, okAuth{}).Handler()
	for value, told := range map[string]bool{"": false, "night-watch:ann": false, "night-watch:ann, night-watch:tester": true, "night-watch:*": true} {
		inWorld(t, w, func(w *sim.World) { w.Settings.TestGames = value })
		body := strings.ToLower(req(t, h, settingsRoute, testToken).Body.String())
		if !strings.Contains(body, "world_zoom_min_admin") {
			t.Fatalf("no settings: %.200s", body)
		}
		for _, words := range []string{"test_games", "night-watch", "game in test"} {
			if strings.Contains(body, words) != told {
				t.Errorf("value %q: %q is there: %v", value, words, !told)
			}
		}
	}
}
