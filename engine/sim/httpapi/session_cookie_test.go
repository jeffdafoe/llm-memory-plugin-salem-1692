package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A browser's session cookie works only for the village's own pages. A page on
// llm-memory.net is the same site to SameSite, so its requests carry the cookie
// too.
func TestSessionCookie(t *testing.T) {
	srv := NewServer(seededWorld(t), loginAuth{})
	ask := func(method, path string, headers map[string]string) int {
		r := httptest.NewRequest(method, "http://village.test"+path, nil)
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("Cookie", sessionCookie+"=alice")
		for name, value := range headers {
			r.Header.Set(name, value)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, r)
		return rec.Code
	}
	for _, c := range []struct {
		name    string
		method  string
		headers map[string]string
		status  int
	}{
		{"POST from the game", "POST", map[string]string{"Origin": "https://village.test"}, 200},
		{"GET from the game", "GET", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200},
		{"POST from the dashboard's site", "POST", map[string]string{"Origin": "https://llm-memory.test", "Sec-Fetch-Site": "same-site"}, 401},
		{"GET from the dashboard's site", "GET", map[string]string{"Sec-Fetch-Site": "same-site"}, 401},
		{"POST from the game's host without TLS", "POST", map[string]string{"Origin": "http://village.test"}, 401},
		{"POST from a sandboxed page", "POST", map[string]string{"Origin": "null"}, 401},
		{"no sign of where it comes from", "GET", nil, 401},
		{"a page that shows this player", "GET", map[string]string{"Sec-Fetch-Site": "same-origin", playerHeader: "alice"}, 200},
		{"a page that shows another player", "GET", map[string]string{"Sec-Fetch-Site": "same-origin", playerHeader: "bob"}, 401},
		{"a broken Authorization header", "GET", map[string]string{"Sec-Fetch-Site": "same-origin", "Authorization": "Basic x"}, 401},
	} {
		path := "/api/village/world"
		if c.method == http.MethodPost {
			path = "/api/village/pc/me"
		}
		if got := ask(c.method, path, c.headers); got != c.status {
			t.Errorf("%s: %d, want %d", c.name, got, c.status)
		}
	}
}
