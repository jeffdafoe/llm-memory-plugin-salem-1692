package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// pc_tray_test.go — LLM-1702: what the route takes. What is said: sim/store_guest_test.go.
func TestTrayRoute(t *testing.T) {
	w := seededWorld(t)
	seedPC(t, w, "pc-tester", "tester", 10, 10)
	h := NewServer(w, permAuth{operatorPerms}).Handler()
	for body, want := range map[string]int{
		`{"moment":"sat","begun":true}`:    http.StatusOK,
		`{"moment":"flew","begun":true}`:   http.StatusBadRequest,
		`{"moment":"sat","tray":"golden"}`: http.StatusBadRequest,
		`{}`:                               http.StatusBadRequest,
	} {
		rec := postReq(t, h, "/api/village/pc/tray", "tok", body)
		if rec.Code != want {
			t.Errorf("%s: %d %s, want %d", body, rec.Code, rec.Body, want)
		}
		// Out of the store nobody says a thing to it.
		if want == http.StatusOK && !strings.Contains(rec.Body.String(), `"line":""`) {
			t.Errorf("%s: %s", body, rec.Body)
		}
	}
}
