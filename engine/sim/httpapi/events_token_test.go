package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// The live connection takes the session token from the browser's cookie, or from
// Sec-WebSocket-Protocol for a client without cookies. The answer names the
// protocol the client offered, or none if it offered none: a browser closes the
// connection on any other answer.
func TestEventsToken(t *testing.T) {
	const own = "own" // replaced by the server's own origin
	cookie := sessionCookie + "=alice"
	cases := []struct {
		name     string
		query    string
		offered  []string
		cookie   string
		origin   string
		status   int
		login    string
		protocol string
	}{
		{"cookie", "", nil, cookie, own, http.StatusSwitchingProtocols, "alice", ""},
		{"cookie from another site", "", nil, cookie, "https://llm-memory.test", http.StatusUnauthorized, "", ""},
		{"cookie without an origin", "", nil, cookie, "", http.StatusUnauthorized, "", ""},
		{"header", "", []string{"bearer", "alice"}, "", "", http.StatusSwitchingProtocols, "alice", "bearer"},
		{"header wins over the cookie", "", []string{"bearer", "bob"}, cookie, own, http.StatusSwitchingProtocols, "bob", "bearer"},
		{"URL only", "?token=alice", nil, "", own, http.StatusUnauthorized, "", ""},
		{"no token", "", nil, "", "", http.StatusUnauthorized, "", ""},
		{"name without a token", "", []string{"bearer"}, "", "", http.StatusUnauthorized, "", ""},
		{"token without the name", "", []string{"alice"}, "", "", http.StatusUnauthorized, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hub := NewHub(dropTranslator)
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			go hub.Run(ctx)
			srv := NewServer(seededWorld(t), loginAuth{})
			srv.SetEventsHub(hub)
			ts := httptest.NewServer(srv.Handler())
			t.Cleanup(ts.Close)

			dialCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/village/events" + c.query
			header := http.Header{}
			if c.cookie != "" {
				header.Set("Cookie", c.cookie)
			}
			if c.origin == own {
				header.Set("Origin", ts.URL)
			} else if c.origin != "" {
				header.Set("Origin", c.origin)
			}
			conn, resp, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{Subprotocols: c.offered, HTTPHeader: header})
			if conn != nil {
				t.Cleanup(func() { _ = conn.CloseNow() })
			}
			if resp == nil {
				t.Fatalf("no response: %v", err)
			}
			if resp.StatusCode != c.status {
				t.Fatalf("status %d, want %d (err %v)", resp.StatusCode, c.status, err)
			}
			if conn == nil {
				return
			}
			if conn.Subprotocol() != c.protocol {
				t.Errorf("protocol %q, want %q", conn.Subprotocol(), c.protocol)
			}
			waitConnected(t, hub, 1)
			if _, ok := hub.ConnectedLogins()[c.login]; !ok {
				t.Errorf("connected logins %v, want %q", hub.ConnectedLogins(), c.login)
			}
		})
	}
}
