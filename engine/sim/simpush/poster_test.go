package simpush

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// poster_test.go — the HTTP half against an httptest server: request shape +
// auth header, the empty-events "[]" guard, and the non-fatal-vs-fatal status
// split.

// capture records what the test server received.
type capture struct {
	method string
	path   string
	auth   string
	body   []byte
}

// posterServer stands up an httptest server returning status, recording the
// request into *capture. Returns a poster pointed at it.
func posterServer(t *testing.T, status int, cap *capture) *HTTPPoster {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.method = r.Method
		cap.path = r.URL.Path
		cap.auth = r.Header.Get("Authorization")
		cap.body, _ = readAll(r)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return NewHTTPPoster(srv.URL, "engine-key-123", "America/New_York")
}

func readAll(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	buf := new(bytes.Buffer)
	_, err := buf.ReadFrom(r.Body)
	return buf.Bytes(), err
}

// TestPostDay_Success: a 2xx posts to the right path with the bearer token and
// a well-formed body, and the populated event maps onto the wire shape.
func TestPostDay_Success(t *testing.T) {
	cap := &capture{}
	p := posterServer(t, http.StatusOK, cap)

	at := time.Date(2026, 6, 3, 9, 30, 0, 0, time.UTC)
	events := []sim.SimDayEvent{{
		At:      at,
		Kind:    sim.ActionTypePaid,
		Payload: map[string]any{"recipient": "Bob", "amount": float64(3)},
		Speaker: "Ezekiel",
	}}
	// A shared-VA push carries the villager's slug prefix + display name.
	if err := p.PostDay(context.Background(), "salem-vendor", "ezekiel-crane/", "Ezekiel Crane", "2026-06-03", events); err != nil {
		t.Fatalf("PostDay: %v", err)
	}

	if cap.method != http.MethodPost {
		t.Errorf("method = %q, want POST", cap.method)
	}
	if cap.path != "/v1/sim/conversation-day" {
		t.Errorf("path = %q, want /v1/sim/conversation-day", cap.path)
	}
	if cap.auth != "Bearer engine-key-123" {
		t.Errorf("auth = %q, want Bearer engine-key-123", cap.auth)
	}

	var body struct {
		Agent      string `json:"agent"`
		SlugPrefix string `json:"slug_prefix"`
		Actor      string `json:"actor"`
		Day        string `json:"day"`
		Timezone   string `json:"timezone"`
		Events     []struct {
			At      time.Time      `json:"at"`
			Kind    string         `json:"kind"`
			Payload map[string]any `json:"payload"`
			Speaker string         `json:"speaker"`
		} `json:"events"`
	}
	if err := json.Unmarshal(cap.body, &body); err != nil {
		t.Fatalf("decode body: %v (raw=%s)", err, cap.body)
	}
	if body.Agent != "salem-vendor" || body.Day != "2026-06-03" {
		t.Errorf("envelope = {agent:%q day:%q}, want salem-vendor/2026-06-03", body.Agent, body.Day)
	}
	// The API labels the day's lines in the village's timezone (LLM-1346).
	if body.Timezone != "America/New_York" {
		t.Errorf("timezone = %q, want America/New_York", body.Timezone)
	}
	if body.SlugPrefix != "ezekiel-crane/" || body.Actor != "Ezekiel Crane" {
		t.Errorf("shared fields = {slug_prefix:%q actor:%q}, want ezekiel-crane//Ezekiel Crane", body.SlugPrefix, body.Actor)
	}
	if len(body.Events) != 1 {
		t.Fatalf("events len = %d, want 1", len(body.Events))
	}
	e := body.Events[0]
	if e.Kind != "paid" || e.Speaker != "Ezekiel" || e.Payload["recipient"] != "Bob" || !e.At.Equal(at) {
		t.Errorf("event = %+v, want kind=paid speaker=Ezekiel recipient=Bob at=%s", e, at)
	}
}

// TestPostDay_EmptyEventsIsArray: no events serializes as "events":[] (not
// null), which the API requires.
func TestPostDay_EmptyEventsIsArray(t *testing.T) {
	cap := &capture{}
	p := posterServer(t, http.StatusOK, cap)

	if err := p.PostDay(context.Background(), "salem-john", "", "", "2026-06-03", nil); err != nil {
		t.Fatalf("PostDay: %v", err)
	}
	if !bytes.Contains(cap.body, []byte(`"events":[]`)) {
		t.Errorf("body = %s, want events serialized as []", cap.body)
	}
	// A dedicated VA pushes an empty prefix + actor; omitempty keeps both out of
	// the body so a dedicated-VA push is byte-unchanged from before LLM-515.
	if bytes.Contains(cap.body, []byte("slug_prefix")) || bytes.Contains(cap.body, []byte(`"actor"`)) {
		t.Errorf("body = %s, want slug_prefix/actor omitted for an empty-prefix push", cap.body)
	}
}

// TestPostDay_NonFatalStatuses: 400 (non-sim) and 404 (unknown agent) are
// contract-expected — returned as the recognizable sentinels (not nil, not a
// hard error) so the dispatcher folds them into its per-day skip summary.
func TestPostDay_NonFatalStatuses(t *testing.T) {
	cases := []struct {
		status int
		want   error
	}{
		{http.StatusBadRequest, errSkippedNonSim},
		{http.StatusNotFound, errSkippedUnknown},
	}
	for _, tc := range cases {
		cap := &capture{}
		p := posterServer(t, tc.status, cap)
		if err := p.PostDay(context.Background(), "salem-x", "", "", "2026-06-03", nil); !errors.Is(err, tc.want) {
			t.Errorf("status %d: PostDay returned %v, want %v", tc.status, err, tc.want)
		}
	}
}

// TestPostDay_FatalStatus: a 5xx is a real error so the dispatcher leaves the
// cursor un-stamped and retries.
func TestPostDay_FatalStatus(t *testing.T) {
	cap := &capture{}
	p := posterServer(t, http.StatusInternalServerError, cap)
	if err := p.PostDay(context.Background(), "salem-x", "", "", "2026-06-03", nil); err == nil {
		t.Error("PostDay on 500 = nil, want an error")
	}
}

// A day in another village goes out with the name of that village, and his own name is the
// short one: as "Lewis Walker of Salem" he would get a file about himself (LLM-1550).
func TestPostVisitDay(t *testing.T) {
	cap := &capture{}
	p := posterServer(t, http.StatusOK, cap)
	at := time.Date(2026, 12, 29, 21, 0, 0, 0, time.UTC)
	events := []sim.SimDayEvent{{At: at, Kind: sim.ActionTypeSpoke, Speaker: "Lewis Walker", Payload: map[string]any{"text": "Good day"}}}
	if err := p.PostVisitDay(context.Background(), "salem-vendor", "lewis-walker/", "Lewis Walker", "2026-12-29", "Beverly", events); err != nil {
		t.Fatal(err)
	}
	want := `{"agent":"salem-vendor","slug_prefix":"lewis-walker/","actor":"Lewis Walker","day":"2026-12-29","timezone":"America/New_York","village":"Beverly","events":[{"at":"2026-12-29T21:00:00Z","kind":"spoke","payload":{"text":"Good day"},"speaker":"Lewis Walker"}]}`
	if string(cap.body) != want || cap.path != "/v1/sim/conversation-day" {
		t.Errorf("sent %s to %s, want %s", cap.body, cap.path, want)
	}
	for status, fails := range map[int]bool{http.StatusBadRequest: false, http.StatusNotFound: false, http.StatusInternalServerError: true} {
		if err := posterServer(t, status, &capture{}).PostVisitDay(context.Background(), "a", "", "A", "2026-12-29", "Beverly", events); (err != nil) != fails {
			t.Errorf("%d: %v", status, err)
		}
	}
	// A day at home has no village in it.
	if err := p.PostDay(context.Background(), "salem-vendor", "lewis-walker/", "Lewis Walker", "2026-12-29", events); err != nil || bytes.Contains(cap.body, []byte("village")) {
		t.Errorf("%v, sent %s", err, cap.body)
	}
}
