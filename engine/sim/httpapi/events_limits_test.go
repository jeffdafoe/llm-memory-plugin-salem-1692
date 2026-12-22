package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// The limits on live connections, and the check of a login while its connection
// is open (LLM-1451).

// newLimitsServer runs a hub behind a server with the given authenticator.
// adjust (may be nil) changes the hub before anything reads it.
func newLimitsServer(t *testing.T, auth Authenticator, translate EventTranslator, adjust func(*Hub)) (*httptest.Server, *Server, *Hub) {
	t.Helper()
	hub := NewHub(translate)
	if adjust != nil {
		adjust(hub)
	}
	startHub(t, hub)
	srv := NewServer(seededWorld(t), auth)
	srv.SetEventsHub(hub)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, srv, hub
}

// dialStatus is the HTTP status that a try to connect as token gets.
func dialStatus(t *testing.T, ts *httptest.Server, token string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/village/events"
	conn, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{Subprotocols: []string{"bearer", token}})
	if conn != nil {
		t.Cleanup(func() { _ = conn.CloseNow() })
	}
	if resp == nil {
		t.Fatalf("no response: %v", err)
	}
	return resp.StatusCode
}

// expectClosed reads conn until the server closes it, and checks the reason.
// It returns the types of the frames that came before.
func expectClosed(t *testing.T, conn *websocket.Conn, reason string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var types []string
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			if got := websocket.CloseStatus(err); got != websocket.StatusPolicyViolation || !strings.Contains(err.Error(), reason) {
				t.Fatalf("connection ended with %v, want a policy violation %q", err, reason)
			}
			return types
		}
		var f WireFrame
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatalf("unmarshal frame %q: %v", data, err)
		}
		types = append(types, f.Type)
	}
}

// connectAs opens a connection and waits for its hello, so the hub has it.
func connectAs(t *testing.T, ts *httptest.Server, token string) *websocket.Conn {
	t.Helper()
	conn := dialEventsAs(t, ts, token)
	if f := readFrame(t, conn); f.Type != "hello" {
		t.Fatalf("first frame %q, want hello", f.Type)
	}
	return conn
}

func isConnected(hub *Hub, login string) bool {
	_, ok := hub.ConnectedLogins()[login]
	return ok
}

// A login at its limit gets its new connection and loses the oldest one. The
// others, and other players, notice nothing, and the login stays present.
func TestConnectionLimitClosesOldest(t *testing.T) {
	ts, _, hub := newLimitsServer(t, tokenAuth{}, fixedTranslator, func(h *Hub) { h.maxPerLogin = 3 })
	ben := connectAs(t, ts, "ben") // the oldest of all, but not ann's
	var ann []*websocket.Conn
	for i := 0; i < 3; i++ {
		ann = append(ann, connectAs(t, ts, "ann"))
	}
	if got := hub.Stats(); got.ClientsConnected != 4 || got.ClientsOverLimit != 0 {
		t.Fatalf("at the limit: %+v, want 4 connected and none closed", got)
	}

	ann = append(ann, connectAs(t, ts, "ann"))
	expectClosed(t, ann[0], "too many connections")
	if got := hub.Stats(); got.ClientsConnected != 4 || got.ClientsOverLimit != 1 {
		t.Errorf("past the limit: %+v, want 4 connected and 1 closed", got)
	}
	if !isConnected(hub, "ann") {
		t.Error("ann is not connected any more")
	}
	for _, conn := range append(ann[1:], ben) {
		broadcastUntilReceived(t, conn, hub, "test_event")
	}

	// The closed connection's own unregister must not count twice.
	for _, conn := range ann {
		_ = conn.CloseNow()
	}
	waitForConnectedLogin(t, hub, "ann", false)
	waitConnected(t, hub, 1)
	if !isConnected(hub, "ben") {
		t.Error("ben is not connected any more")
	}
}

// Connections that arrive at the same time do not get past the limit.
func TestConnectionLimitUnderRace(t *testing.T) {
	const limit, opened = 5, 40
	ts, _, hub := newLimitsServer(t, tokenAuth{}, dropTranslator, func(h *Hub) { h.maxPerLogin = limit })
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/village/events"

	var most atomic.Int64
	stop := make(chan struct{})
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for {
			select {
			case <-stop:
				return
			default:
				most.Store(max(most.Load(), hub.Stats().ClientsConnected))
			}
		}
	}()
	conns := make([]*websocket.Conn, opened)
	var wg sync.WaitGroup
	for i := range conns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{Subprotocols: []string{"bearer", "ann"}})
			if err != nil {
				t.Errorf("dial %d: %v", i, err)
				return
			}
			conns[i] = conn
			// The hello comes only after the hub took the connection. One that
			// was closed again at once gets none.
			_, _, _ = conn.Read(ctx)
		}()
	}
	wg.Wait()
	close(stop)
	<-watched
	if got := hub.Stats(); got.ClientsConnected != limit || got.ClientsOverLimit != opened-limit {
		t.Errorf("%+v, want %d connected and %d closed", got, limit, opened-limit)
	}
	if got := most.Load(); got > limit {
		t.Errorf("%d connections at one time, want at most %d", got, limit)
	}
	for _, conn := range conns {
		if conn != nil {
			_ = conn.CloseNow()
		}
	}
	waitForConnectedLogin(t, hub, "ann", false)
	waitConnected(t, hub, 0)
}

// A connection the hub closes for a cause does not get the frames that still
// wait in its queue. The test plays the hub.
func TestClosedConnectionDropsQueuedFrames(t *testing.T) {
	ts, hub := newIdleHubServer(t, nil)
	conn := dialEvents(t, ts)
	c := takeRegistration(t, hub)
	c.regState.Store(regAccepted)
	for i := 0; i < 5; i++ {
		c.send <- []byte(`{"type":"npc_spoke"}`)
	}
	c.cause.Store(closeLoginEnded)
	close(c.send)
	close(c.registered)
	if types := expectClosed(t, conn, "login ended"); len(types) != 0 {
		t.Errorf("got the frames %v after the login ended, want none", types)
	}
}

// The same with a write pump that is already stuck in a write, because the peer
// does not read: the frames behind that one are not sent when the peer reads
// again.
func TestClosedConnectionDropsFramesBehindAStuckWrite(t *testing.T) {
	const frames = 40
	ts, hub := newIdleHubServer(t, nil)
	conn := dialEvents(t, ts)
	conn.SetReadLimit(-1)
	c := takeRegistration(t, hub)
	startHub(t, hub)
	hub.register <- c
	waitAccepted(t, c)
	big := []byte(`{"type":"` + strings.Repeat("x", 1<<20) + `"}`) // more than the socket buffers hold
	for i := 0; i < frames; i++ {
		hub.broadcast <- hubFrame{data: big}
	}
	// The pump is stuck when the queue stops getting shorter.
	deadline := time.Now().Add(5 * time.Second)
	for last := -1; len(hub.broadcast) > 0 || len(c.send) != last; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the write pump did not get stuck")
		}
		last = len(c.send)
	}
	hub.loginEnded <- c
	waitForConnectedLogin(t, hub, "tester", false)
	queued := len(c.send)
	if queued == 0 {
		t.Fatal("the socket took every frame, so this test shows nothing")
	}
	// The pump has taken the hello and all that is not in the queue. The last
	// one it took is the write it is stuck in, which may still arrive.
	want := 1 + frames - queued
	if types := expectClosed(t, conn, "login ended"); len(types) != want {
		t.Errorf("got %d frames, want the %d from before the login ended", len(types), want)
	}
}

// A client that does not drain its queue leaves the set once, and its own late
// unregister does not count its login down a second time.
func TestSlowClientIsRemovedOnce(t *testing.T) {
	hub := NewHub(fixedTranslator)
	startHub(t, hub)
	slow := &client{login: "ann", send: make(chan []byte, 1), registered: make(chan struct{})}
	good := &client{login: "ann", send: make(chan []byte, 8), registered: make(chan struct{})}
	hub.register <- slow
	waitAccepted(t, slow)
	hub.register <- good
	waitAccepted(t, good)
	hub.Handle(nil, nil)
	hub.Handle(nil, nil)
	waitConnected(t, hub, 1)
	hub.unregister <- slow
	hub.loginEnded <- slow
	probe := &client{login: "ben", send: make(chan []byte, 1), registered: make(chan struct{})}
	hub.register <- probe
	waitAccepted(t, probe)
	if !isConnected(hub, "ann") {
		t.Error("ann is not connected any more, but one connection is still open")
	}
	if got := hub.Stats(); got.ClientsConnected != 2 || got.ClientsEvicted != 1 || got.ClientsLoginEnded != 0 {
		t.Errorf("%+v, want 2 connected, 1 evicted, 0 logins ended", got)
	}
}

// Past the limit a player's connect is refused with 429 before the upgrade, for
// that player only. A refused token does not count against anyone.
func TestConnectRateLimit(t *testing.T) {
	backend := newLoginBackend(t)
	ts, srv, hub := newLimitsServer(t, backend.verifier(), dropTranslator, nil)
	backend.set("bad", "invalid")
	if got := dialStatus(t, ts, "bad"); got != http.StatusUnauthorized {
		t.Fatalf("bad token = %d, want 401", got)
	}
	limiter := srv.pcConnectLimiter
	if limiter.max != pcConnectRateMax || limiter.window != pcRateWindow {
		t.Errorf("limit %d per %v, want %d per %v", limiter.max, limiter.window, pcConnectRateMax, pcRateWindow)
	}
	limiter.mu.Lock()
	limiter.max = 2
	limiter.mu.Unlock()
	// Two logins of one player count together.
	backend.set("phone", "as:ann")
	for _, token := range []string{"ann", "phone"} {
		if got := dialStatus(t, ts, token); got != http.StatusSwitchingProtocols {
			t.Fatalf("connect as %s = %d, want 101", token, got)
		}
	}
	for _, token := range []string{"ann", "phone"} {
		if got := dialStatus(t, ts, token); got != http.StatusTooManyRequests {
			t.Errorf("connect as %s past the limit = %d, want 429", token, got)
		}
	}
	waitConnected(t, hub, 2)
	if got := dialStatus(t, ts, "ben"); got != http.StatusSwitchingProtocols {
		t.Errorf("another player's connect = %d, want 101", got)
	}

	limiter.mu.Lock()
	limiter.seen["ann"].start = time.Now().Add(-pcRateWindow)
	limiter.mu.Unlock()
	if got := dialStatus(t, ts, "ann"); got != http.StatusSwitchingProtocols {
		t.Errorf("connect a minute later = %d, want 101", got)
	}
}

// A good answer that names no player opens no connection.
func TestConnectNeedsAPlayerName(t *testing.T) {
	backend := newLoginBackend(t)
	ts, _, hub := newLimitsServer(t, backend.verifier(), dropTranslator, nil)
	backend.set("nobody", "as:")
	if got := dialStatus(t, ts, "nobody"); got != http.StatusServiceUnavailable {
		t.Errorf("connect without a name = %d, want 503", got)
	}
	if got := hub.Stats().ClientsConnected; got != 0 {
		t.Errorf("%d connected, want 0", got)
	}
}

// loginBackend plays llm-memory's verify route. A token is good and names the
// login of the same name, until set gives it another answer: "invalid",
// "realm", "service", or "as:" and another login.
type loginBackend struct {
	url     string
	mu      sync.Mutex
	answers map[string]string
	asked   map[string]int
	hold    chan struct{} // not nil: answers wait until it is closed
}

func newLoginBackend(t *testing.T) *loginBackend {
	t.Helper()
	b := &loginBackend{answers: map[string]string{}, asked: map[string]int{}}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		b.mu.Lock()
		b.asked[in.Token]++
		answer, hold := b.answers[in.Token], b.hold
		b.mu.Unlock()
		if hold != nil {
			<-hold
		}
		out := map[string]any{"valid": true, "agent": in.Token, "realms": []string{"salem"}}
		switch answer {
		case "invalid":
			out = map[string]any{"valid": false}
		case "realm":
			out["realms"] = []string{"other"}
		case "service":
			w.WriteHeader(http.StatusInternalServerError)
			out = map[string]any{"valid": false}
		}
		if name, ok := strings.CutPrefix(answer, "as:"); ok {
			out["agent"] = name
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(ts.Close)
	b.url = ts.URL
	return b
}

// verifier is the real one, with a cache that holds answers for a moment only.
func (b *loginBackend) verifier() *TokenVerifier {
	return NewTokenVerifier(b.url, time.Millisecond)
}

func (b *loginBackend) set(token, answer string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.answers[token] = answer
}

// waitAsked waits for n more questions about token.
func (b *loginBackend) waitAsked(t *testing.T, token string, n int) {
	t.Helper()
	count := func() int {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.asked[token]
	}
	want := count() + n
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if count() >= want {
			return
		}
	}
	t.Fatalf("token %q was not checked %d more times", token, n)
}

func fastLoginCheck(h *Hub) { h.loginCheckPeriod = 40 * time.Millisecond }

// A login that ends while its connection is open loses the connection and its
// presence. Another player's connection stays.
func TestLoginEndClosesConnection(t *testing.T) {
	for _, answer := range []string{"invalid", "realm", "as:someone-else"} {
		t.Run(answer, func(t *testing.T) {
			backend := newLoginBackend(t)
			ts, _, hub := newLimitsServer(t, backend.verifier(), dropTranslator, fastLoginCheck)
			ann, _ := connectAs(t, ts, "ann"), connectAs(t, ts, "ben")
			backend.waitAsked(t, "ann", 3)
			if got := hub.Stats().ClientsConnected; got != 2 {
				t.Fatalf("%d connected while both logins are good, want 2", got)
			}

			backend.set("ann", answer)
			expectClosed(t, ann, "login ended")
			waitForConnectedLogin(t, hub, "ann", false)
			backend.waitAsked(t, "ben", 2)
			if got := hub.Stats(); got.ClientsConnected != 1 || got.ClientsLoginEnded != 1 {
				t.Errorf("%+v, want 1 connected and 1 login ended", got)
			}
			if !isConnected(hub, "ben") {
				t.Error("ben is not connected any more")
			}
		})
	}
}

// A player who is logged in twice and logs out once loses only that connection,
// and stays present.
func TestLoginEndKeepsTheOtherLogin(t *testing.T) {
	backend := newLoginBackend(t)
	ts, _, hub := newLimitsServer(t, backend.verifier(), fixedTranslator, fastLoginCheck)
	backend.set("phone", "as:ann")
	phone, desk := connectAs(t, ts, "phone"), connectAs(t, ts, "ann")
	backend.set("phone", "invalid")
	expectClosed(t, phone, "login ended")
	waitConnected(t, hub, 1)
	backend.waitAsked(t, "ann", 2)
	if !isConnected(hub, "ann") {
		t.Error("ann is not connected any more, but one login still holds")
	}
	broadcastUntilReceived(t, desk, hub, "test_event")
}

// A check that gets no answer about the login keeps the connection, however
// often it fails, and the checks go on: a login that ended meanwhile is found.
func TestFailedLoginCheckKeepsConnection(t *testing.T) {
	backend := newLoginBackend(t)
	ts, _, hub := newLimitsServer(t, backend.verifier(), fixedTranslator, fastLoginCheck)
	conn := connectAs(t, ts, "ann")
	backend.set("ann", "service")
	backend.waitAsked(t, "ann", 6)
	broadcastUntilReceived(t, conn, hub, "test_event")
	if !isConnected(hub, "ann") || hub.Stats().ClientsLoginEnded != 0 {
		t.Fatalf("a failed check closed the connection: %+v", hub.Stats())
	}
	backend.set("ann", "invalid")
	expectClosed(t, conn, "login ended")
}

// An answer that takes long holds up neither the frames nor a disconnect.
func TestSlowLoginCheckHoldsUpNothing(t *testing.T) {
	backend := newLoginBackend(t)
	ts, _, hub := newLimitsServer(t, backend.verifier(), fixedTranslator, fastLoginCheck)
	conn := connectAs(t, ts, "ann")
	hold := make(chan struct{})
	defer close(hold)
	backend.mu.Lock()
	backend.hold = hold
	backend.mu.Unlock()
	backend.waitAsked(t, "ann", 1)
	broadcastUntilReceived(t, conn, hub, "test_event")
	_ = conn.CloseNow()
	waitForConnectedLogin(t, hub, "ann", false)
}
