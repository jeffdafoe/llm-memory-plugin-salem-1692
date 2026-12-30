package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// A player who is called home (LLM-1638): what his page hears when the fog begins, when it is opened
// in between, when it lifts, and when it has missed that (F5).
func TestThePageOfAGuestInTheFog(t *testing.T) {
	w := guestWorld(t)
	cookie := withSession(t, w)
	srv := NewServer(w, tokenAuth{})
	srv.SetTravel(func() {}, func(context.Context) error { return nil })
	h := srv.Handler()
	me := func() (int, pcMeResponse, string) {
		t.Helper()
		rec := guestRequest(h, "POST", "/api/village/pc/me", "", nil, cookie)
		var got pcMeResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return rec.Code, got, rec.Body.String()
	}
	if _, got, body := me(); got.Guest == nil || got.Guest.Called != nil || strings.Contains(body, "called") {
		t.Errorf("before: %s", body)
	}
	var said []sim.Event
	inWorld(t, w, func(w *sim.World) {
		w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
			switch e.(type) {
			case *sim.GuestCalled, *sim.GuestWentHome:
				said = append(said, e)
			}
		}))
		if _, err := sim.SendGuestHome(jeffHere, time.Now()).Fn(w); err != nil {
			t.Error(err)
		}
	})
	if status, got, body := me(); status != http.StatusOK || !got.Exists || got.Guest.Called == nil || got.Guest.Called.ClosesAt.Sub(got.Guest.Called.BeganAt) != 5*time.Minute {
		t.Errorf("in the fog: %d %s", status, body)
	}

	// He goes. A guest who is held is sent off at once.
	reader := newGuestReader(w, "jeff@salem")
	inWorld(t, w, func(w *sim.World) {
		if _, err := sim.CallEverybodyHome(time.Now().Add(-time.Hour), time.Now()).Fn(w); err != nil {
			t.Error(err)
		}
	})
	status, _, body := me()
	if status != http.StatusUnauthorized || !strings.Contains(body, `"code":"guest_over"`) || !strings.Contains(body, `"village":"Salem"`) || !strings.Contains(body, `"address":"https://salem.example.com"`) {
		t.Errorf("when it has missed the end: %d %s", status, body)
	}
	if len(said) != 2 {
		t.Fatalf("%d events", len(said))
	}
	for i, want := range []string{`{"type":"guest_called","data":{"began_at":"`, `{"type":"guest_home","data":{"village":"Salem","address":"https://salem.example.com"}}`} {
		frame, ok := TranslateEvent(said[i])
		if !ok || !frame.Private || frame.Target != "jeff@salem" || frame.ForActor != jeffHere {
			t.Errorf("not for him alone: %+v", frame)
		}
		data, err := json.Marshal(frame)
		if err != nil || !strings.HasPrefix(string(data), want) || !strings.HasSuffix(string(data), `"village":"Salem","address":"https://salem.example.com"}}`) {
			t.Errorf("%s, %v", data, err)
		}
		// By now he has left the village, and there are no names for him any more.
		if seen, ok := reader.frame(data); ok != (i == 1) || ok && string(seen) != string(data) {
			t.Errorf("he gets %q, %v", seen, ok)
		}
	}
}
