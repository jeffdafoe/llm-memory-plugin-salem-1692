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

// The live connection takes the session token from Sec-WebSocket-Protocol, and
// from the URL for game tabs opened before LLM-1135. The answer names the
// protocol the client offered, or none if it offered none: a browser closes the
// connection on any other answer.
func TestEventsToken(t *testing.T) {
	cases := []struct {
		name     string
		query    string
		offered  []string
		status   int
		login    string
		protocol string
	}{
		{"header", "", []string{"bearer", "alice"}, http.StatusSwitchingProtocols, "alice", "bearer"},
		{"URL", "?token=alice", nil, http.StatusSwitchingProtocols, "alice", ""},
		{"header wins over URL", "?token=bob", []string{"bearer", "alice"}, http.StatusSwitchingProtocols, "alice", "bearer"},
		{"no token", "", nil, http.StatusUnauthorized, "", ""},
		{"name without a token", "", []string{"bearer"}, http.StatusUnauthorized, "", ""},
		{"token without the name", "", []string{"alice"}, http.StatusUnauthorized, "", ""},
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
			conn, resp, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{Subprotocols: c.offered})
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
