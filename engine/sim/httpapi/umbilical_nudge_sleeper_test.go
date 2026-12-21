package httpapi

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1354: what the nudge route does to a sleeper, and what it tells the operator.

func putToSleep(t *testing.T, srv *Server, id sim.ActorID, until time.Time) {
	t.Helper()
	if _, err := srv.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		a := w.Actors[id]
		a.State, a.SleepingUntil = sim.StateSleeping, &until
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
}

func isAsleep(t *testing.T, srv *Server, id sim.ActorID) bool {
	t.Helper()
	res, err := srv.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		a := w.Actors[id]
		return a.State == sim.StateSleeping || a.SleepingUntil != nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return res.(bool)
}

func TestUmbilicalNudge_Sleeper(t *testing.T) {
	until := time.Now().Add(8 * time.Hour).UTC().Truncate(time.Second)
	for _, tc := range []struct {
		name, actor, message, form string
		asleep                     bool
		want                       umbilicalNudgeResponse
	}{
		{"a sleeper, no message", "hannah", "", "", true,
			umbilicalNudgeResponse{Stamped: true, Form: "urge", WasAsleep: true, Woken: true, SleepingUntil: &until}},
		{"a sleeper, a message", "hannah", "go to the Tavern", "", true,
			umbilicalNudgeResponse{Stamped: true, Directive: true, Form: "urge", WasAsleep: true, Woken: true, SleepingUntil: &until}},
		// LLM-1398: the news form wakes a sleeper the same way.
		{"a sleeper, news", "hannah", "Word has come of a raise.", "news", true,
			umbilicalNudgeResponse{Stamped: true, Form: "news", News: true, WasAsleep: true, Woken: true, SleepingUntil: &until}},
		{"awake", "hannah", "", "", false, umbilicalNudgeResponse{Stamped: true, Form: "urge"}},
		{"a sleeping player", "bram", "", "", true, umbilicalNudgeResponse{Form: "urge", WasAsleep: true, SleepingUntil: &until}},
		{"a sleeping player, news", "bram", "Word has come of a raise.", "news", true,
			umbilicalNudgeResponse{Form: "news", WasAsleep: true, SleepingUntil: &until}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, h := controlServer(t, operatorPerms)
			if tc.asleep {
				putToSleep(t, srv, sim.ActorID(tc.actor), until)
			}
			body, _ := json.Marshal(umbilicalNudgeRequest{ActorID: tc.actor, Message: tc.message, Form: tc.form})
			rec := postReq(t, h, "/api/village/umbilical/nudge", "tok", string(body))
			if rec.Code != http.StatusOK {
				t.Fatalf("nudge = %d, want 200; body=%s", rec.Code, rec.Body.String())
			}
			tc.want.ActorID = tc.actor
			want, _ := json.Marshal(tc.want)
			if got := strings.TrimSpace(rec.Body.String()); got != string(want) {
				t.Errorf("answer = %s, want %s", got, want)
			}
			if got, want := isAsleep(t, srv, sim.ActorID(tc.actor)), tc.asleep && !tc.want.Woken; got != want {
				t.Errorf("asleep after the nudge = %v, want %v", got, want)
			}
		})
	}
}

func TestUmbilicalNudge_SaysThatItWakes(t *testing.T) {
	_, h := controlServer(t, operatorPerms)

	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	postReq(t, h, "/api/village/umbilical/nudge", "tok", `{"actor_id":"hannah"}`)
	if !strings.Contains(logs.String(), `action="nudge" actor="hannah" wakes_sleeper=true`) {
		t.Errorf("audit line does not say that a nudge wakes a sleeper: %s", logs.String())
	}

	var m UmbilicalManifestDTO
	if err := json.Unmarshal(req(t, h, "/api/village/umbilical", "tok").Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	for _, r := range m.Routes {
		if strings.HasSuffix(r.Path, "/nudge") {
			if !strings.Contains(r.Summary, "wakes a sleeping villager") {
				t.Errorf("manifest line = %q, want what happens to a sleeper", r.Summary)
			}
			// LLM-1398: the summary names both forms of the message.
			for _, want := range []string{`form "urge"`, `form "news"`, "operator_news"} {
				if !strings.Contains(r.Summary, want) {
					t.Errorf("manifest line = %q, want it to name %s", r.Summary, want)
				}
			}
			return
		}
	}
	t.Error("no nudge route in the manifest")
}
