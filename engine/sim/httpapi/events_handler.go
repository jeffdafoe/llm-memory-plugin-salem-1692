package httpapi

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// acceptOptions configure the upgrade of the GET /api/village/events request
// to a WebSocket.
//
// The authorization gate is the token verify in handleEvents, which runs before
// the upgrade (see eventsToken). The origin check is defense in depth on top of
// that.
//
// Subprotocols names the one protocol the server answers with. A browser closes
// the connection if it offered protocols and the answer names none of them. A
// client that offers none gets no protocol header back.
//
// The unset origin fields are the policy we want: coder/websocket's Accept allows
// a request with no Origin header and one whose Origin host matches the request
// Host (case-insensitive), and refuses any other Origin with 403. A browser sets
// Origin to the page's origin; the web-export Godot client connects to its own
// origin (wss from window.location.origin), so same-host passes. A cross-origin
// website's Origin does NOT match the request Host and is refused — without this,
// any site the user visits could open a WS to a locally running engine. Native
// Godot builds send no Origin header (Origin is a browser concept), so they pass.
// Do not set InsecureSkipVerify or OriginPatterns here. Compression stays off
// (the default).
var acceptOptions = &websocket.AcceptOptions{
	Subprotocols: []string{eventsSubprotocol},
}

// eventsSubprotocol is the name a client offers in Sec-WebSocket-Protocol, with
// its session token as the next name: "bearer, <token>".
const eventsSubprotocol = "bearer"

// eventsToken is the session token of a GET /api/village/events request. The
// game in a browser sends the session cookie. A client without one sends its
// token as a subprotocol, because WebSocket clients cannot all set an
// Authorization header. A token in the URL is ignored: URLs are written to logs.
func (s *Server) eventsToken(r *http.Request) string {
	// A list header can come as several lines; together they are one list.
	names := strings.Split(strings.Join(r.Header.Values("Sec-WebSocket-Protocol"), ","), ",")
	for i, name := range names {
		if strings.TrimSpace(name) == eventsSubprotocol && i+1 < len(names) {
			if token := strings.TrimSpace(names[i+1]); !strings.HasPrefix(token, guestToken) {
				return token
			}
			return ""
		}
	}
	return s.tokenOf(r)
}

// handleEvents authenticates, upgrades the connection to a WebSocket, and
// registers it with the hub. The token (see eventsToken) is verified BEFORE the
// upgrade — an unauthenticated client gets a plain HTTP auth error and is
// never upgraded, registered, or sent the hello frame. On connect the client is
// queued a hello frame (contract version), then receives the live event stream
// until it disconnects.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	token := s.eventsToken(r)
	res := s.auth.Verify(token)
	if !res.Valid {
		writeAuthError(w, res.Reason)
		return
	}
	// The verified principal's login, refcounted by the hub for the PC presence
	// heartbeat (LLM-342). A valid token always names one. An answer without a
	// name is not a usable answer: no limit per player could hold.
	login := loginName(res)
	if login == "" {
		writeAuthError(w, "service")
		return
	}
	// Each connect runs a world command (the stamp below). Counted per player,
	// so it comes after the token check, and before the upgrade, so a refused
	// client gets a plain 429. The game tries again every 3 seconds.
	if !s.pcConnectLimiter.allow(login) {
		writeError(w, http.StatusTooManyRequests, "too many connections, wait a moment")
		return
	}
	conn, err := websocket.Accept(w, r, acceptOptions)
	if err != nil {
		// Accept has already written an error response to w.
		log.Printf("httpapi: WS upgrade: %v", err)
		return
	}
	// Reject a connection that arrives after the hub has shut down — no
	// goroutine would ever service it. This is only a fast path: the hub can
	// still shut down after this check, and the wait for the hub's
	// acknowledgement below is what handles that.
	select {
	case <-s.hub.done:
		_ = conn.CloseNow()
		return
	default:
	}
	c := &client{
		hub:        s.hub,
		conn:       conn,
		send:       make(chan []byte, clientSendBuffer),
		readDone:   make(chan struct{}),
		registered: make(chan struct{}),
		token:      token, // already verified above
		auth:       s.auth,
		login:      login,
		guest:      newGuestReader(s.world, login),
	}
	// Queue the hello frame before registering so it is the first data frame
	// the write pump sends (the channel is FIFO and has room). Any broadcast
	// that arrives after registration is queued behind it. (A pong or close
	// reply from the read pump can still go out before it.)
	if hello, err := json.Marshal(helloFrame()); err == nil {
		c.send <- hello
	}
	// One deadline covers both waits below. Run answers in microseconds while it
	// runs, so the deadline only fires when the hub is not running. Without it
	// the handler would hold the upgraded connection forever: after the upgrade
	// a peer disconnect does not end the request context, and no read pump runs
	// yet to notice it.
	deadline := time.NewTimer(s.hub.registerWait)
	defer deadline.Stop()
	// Registration is a blocking channel send. Guard it so a full register
	// buffer, a hub whose Run hasn't started, or a hub that shut down between
	// the check above and here can't wedge the handler after the upgrade. On
	// failure no pump exists, so the handler closes the socket itself.
	select {
	case s.hub.register <- c:
	case <-s.hub.done:
		_ = conn.CloseNow()
		return
	case <-r.Context().Done():
		_ = conn.CloseNow()
		return
	case <-deadline.C:
		log.Printf("httpapi: WS registration for %q timed out (register queue full)", login)
		_ = conn.CloseNow()
		return
	}
	// A successful send only puts c in the channel's buffer; the hub has not
	// taken it yet. Start the pumps only after the hub accepts it (LLM-1004).
	// If the pumps started earlier, a peer that drops at once could queue its
	// unregister before the hub took the register, and the hub could take the
	// two in either order. Taken in the wrong order, the dead client stays
	// registered and its login keeps the PC present. If the hub shuts down
	// first, it never takes the register, never closes this client's send
	// channel, and the socket must be closed here.
	accepted := false
	select {
	case <-c.registered:
		accepted = true
	case <-s.hub.done:
		// Also reached when the hub took c and then shut down (both channels
		// closed, and select picks one at random). That is safe: Run's shutdown
		// has closed c.send and cleared the login counts, and no pump runs.
		_ = conn.CloseNow()
		return
	case <-r.Context().Done():
	case <-deadline.C:
	}
	if !accepted {
		// The handler stops waiting (request ended or deadline passed). If the
		// hub has not claimed c yet, abandon it: Run will skip it.
		if c.abandon() {
			log.Printf("httpapi: WS registration for %q abandoned before the hub accepted it", login)
			_ = conn.CloseNow()
			return
		}
		// The hub claimed c first and owns it now, so serve it like any other
		// client. Run closes c.registered in the same register case as the
		// claim, so this wait is short.
		select {
		case <-c.registered:
		case <-s.hub.done:
			_ = conn.CloseNow()
			return
		}
	}
	// The hub has accepted c. It took the register before it can take any
	// unregister the read pump sends, because Run handles one channel message
	// at a time and the accept happens inside its register case.
	go c.writePump()
	go c.readPump()
	go c.pingLoop()
	go c.loginLoop()
	// Stamp presence immediately on connect (LLM-342). The heartbeat only
	// re-stamps on its next tick, so a freshly connected or reconnected PC —
	// whose LastPCSeenAt is nil (never attached this session) or already stale
	// — could be swept from its huddle in the gap before the first tick, the
	// very ejection this ticket removes. Synchronous like the old /pc/me stamp,
	// on the still-live request context; a no-op login or a caller with no PC
	// stamps nothing.
	// LLM-466: one command stamps both halves, so registration is a single
	// transition — a scan can't observe a socket-fresh, activity-nil PC in
	// between. Opening a client is itself an input, so the connect starts a
	// fresh eco-mode audience horizon (and dismisses any candle prompt this
	// PC was left holding). The ACTIVITY half is deliberately absent from the
	// heartbeat's path: a stamp that renewed itself every 15s for as long as
	// a tab existed is the bug this ticket fixes.
	if login != "" {
		logins := map[string]struct{}{login: {}}
		if _, err := s.world.SendContext(r.Context(), sim.StampPCConnected(logins, time.Now().UTC())); err != nil {
			log.Printf("httpapi: initial presence/activity stamp for %q failed: %v", login, err)
		}
	}
}
