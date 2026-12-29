package httpapi

import (
	"context"
	"log"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// The keepalive defaults NewHub copies into Hub.writeWait and Hub.pingPeriod
// (tests shorten the Hub fields).
const (
	// writeWait bounds a single data-frame write, and one whole ping: sending
	// the ping frame and waiting for its pong.
	writeWait = 10 * time.Second
	// pingPeriod is how often pingLoop pings. A peer that stops answering is
	// closed when a ping does not complete within writeWait, so a dead peer is
	// found at most pingPeriod + writeWait (about 64s) after its last pong.
	pingPeriod = 54 * time.Second
	// loginCheckPeriod is the longest time between two checks of a connection's
	// login (LLM-1451). It bounds how long a connection outlives a logout or a
	// password change, together with the time the token cache holds an answer.
	loginCheckPeriod = 5 * time.Minute
	// guestCheckPeriod is that for a guest from another village (LLM-1552). It costs one look
	// into the snapshot.
	guestCheckPeriod = 4 * time.Second
)

// maxMessageSize caps inbound frames. Clients are read-only this slice (they
// send nothing), so anything inbound is unexpected — cap it small. A larger
// message closes the connection with 1009.
const maxMessageSize = 512

// client is one connected WebSocket. The hub goroutine is the only sender on
// send; the write pump is the only goroutine that writes data frames to conn.
// The read pump exists only to detect a closed connection and to handle control
// frames — clients send no application messages this slice. The ping loop is a
// third goroutine (coder/websocket allows a ping beside a write), so its ticks
// and pong waits run apart from the write pump: waiting for a pong never holds
// up data. The ping frame itself still shares coder's frame-write lock with data
// writes, so a slow data write can delay sending it; that delay counts against
// the same writeWait bound. The login loop is a fourth goroutine, because a
// question to llm-memory can take 15 seconds and must not delay a ping.
type client struct {
	hub  *Hub
	conn *websocket.Conn
	send chan []byte
	// readDone is closed when the read pump exits, which happens on every way
	// the connection ends; it stops the ping loop.
	readDone chan struct{}
	// registered is closed by Hub.Run after it has put the client in its set and
	// counted its login. It is the hub's acknowledgement: handleEvents starts the
	// pumps only after it closes, so the read pump's unregister can never reach
	// the hub before the register it undoes (LLM-1004).
	registered chan struct{}
	// regState settles who owns a queued registration when the handler stops
	// waiting for the hub: the hub accepts the client, or the handler abandons
	// it, never both. It moves once, from regPending to regAccepted (Hub.Run)
	// or to regAbandoned (abandon). An atomic compare-and-swap decides the race,
	// so neither side has to wait for the other.
	regState atomic.Int32
	// seq numbers the clients in the order the hub accepted them, so that the
	// hub can find the oldest one of a login. Only Hub.Run touches it.
	seq uint64
	// cause is why the hub closed this connection, or nil. The hub sets it
	// before it closes send. Once it is set, the write pump sends no more of the
	// queued frames.
	cause atomic.Pointer[closeCause]
	// token is the session token handleEvents verified before the upgrade.
	// loginLoop asks auth about it again while the connection is open.
	token string
	auth  Authenticator
	// guest translates the names in the frames for a guest from another village, and is nil for
	// everybody else (guest_names.go). Only the write pump uses it.
	guest *guestReader
	// login is the verified principal's username (from the token's AuthUser).
	// The hub refcounts it in connectedLogins so the PC presence heartbeat
	// (LLM-342) can tell which PCs currently hold a live socket. Empty when the
	// token resolved to no principal name — such a client is never tracked.
	login string
}

// closeCause is what the close frame of a connection the hub closed says.
type closeCause struct {
	code   websocket.StatusCode
	reason string
}

var (
	// closeSlow has no code and no reason: the peer does not read anyway.
	closeSlow       = &closeCause{code: websocket.StatusNoStatusRcvd}
	closeOverLimit  = &closeCause{code: websocket.StatusPolicyViolation, reason: "too many connections"}
	closeLoginEnded = &closeCause{code: websocket.StatusPolicyViolation, reason: "login ended"}
)

// The values of client.regState.
const (
	regPending   int32 = iota // queued, not yet decided
	regAccepted               // Hub.Run put the client in its set
	regAbandoned              // the handler gave up and closed the socket
)

// abandon marks a client the hub has not accepted yet as given up, so that
// Hub.Run skips it if it takes the registration later. It returns false if the
// hub accepted the client first; the hub then owns it, and the caller must
// start the pumps so that the read pump unregisters it in the normal way.
func (c *client) abandon() bool {
	return c.regState.CompareAndSwap(regPending, regAbandoned)
}

// readPump drains (and discards) inbound frames. Reading is also what handles
// control frames: coder/websocket answers a ping, matches a pong to the waiting
// Ping call, and answers a close frame, all inside Read (its own control
// replies give up and close the connection after 5s). On any read error —
// including a normal close or a close from the ping goroutine — it unregisters
// the client and closes the socket. Runs in its own goroutine, started only
// after the hub has acknowledged the registration, so the hub always has the
// client by the time this unregister arrives. The unregister send selects on
// hub.done so a disconnect racing hub shutdown can't block forever.
func (c *client) readPump() {
	defer func() {
		close(c.readDone)
		select {
		case c.hub.unregister <- c:
		case <-c.hub.done:
		}
		c.conn.CloseNow()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	for {
		// No context deadline: in coder/websocket a read whose context ends
		// closes the connection. Liveness comes from the pings instead.
		if _, _, err := c.conn.Read(context.Background()); err != nil {
			return
		}
	}
}

// writePump is the single data-frame writer to conn: it drains send, writing
// each frame as a text message. It exits when send is closed (the hub evicted
// or unregistered the client) or a write fails. Runs in its own goroutine.
//
// When the hub closes the connection for a cause, the frames still in the queue
// are not sent. The hub no longer counts the connection, so a peer that reads
// one frame every few seconds must not keep the socket open for minutes. And a
// login that has ended must not get what is left.
func (c *client) writePump() {
	defer c.conn.CloseNow()
	for msg := range c.send {
		if c.cause.Load() != nil {
			break
		}
		if c.guest != nil {
			seen, ok := c.guest.frame(msg)
			if !ok {
				continue
			}
			if c.cause.Load() != nil { // the translation can wait for a moment
				break
			}
			msg = seen
		}
		// A write that misses its deadline closes the connection, which ends
		// the read pump too.
		ctx, cancel := context.WithTimeout(context.Background(), c.hub.writeWait)
		err := c.conn.Write(ctx, websocket.MessageText, msg)
		cancel()
		if err != nil {
			return
		}
	}
	// Hub closed the channel — send a close frame, with an empty payload if there
	// is no cause (StatusNoStatusRcvd is written as no payload). Close then waits
	// up to 5s for the peer's close reply before it closes the socket.
	code, reason := websocket.StatusNoStatusRcvd, ""
	cause := c.cause.Load()
	if cause != nil {
		code, reason = cause.code, cause.reason
	}
	_ = c.conn.Close(code, reason)
	if cause == closeOverLimit {
		// Logged here, because a log write must not hold up the hub, and after
		// the close, because it must not hold up that either.
		log.Printf("httpapi: closed the oldest live connection of %q: %s", c.login, reason)
	}
}

// loginLoop asks again and again whether the login of the connection still
// holds, and has the hub close the connection when it does not (LLM-1451). The
// token was checked only once, before the upgrade, and the connection receives
// everything said in the village. Runs in its own goroutine, so a slow answer
// holds up neither the hub nor the world. It returns when the read pump exits or
// the hub stops; a question on its way at that moment ends first (authVerifyTimeout).
func (c *client) loginLoop() {
	for {
		// A random wait in the second half of the period spreads the checks out:
		// after an engine restart all the players connect within seconds.
		half := c.hub.loginCheckPeriod / 2
		if c.guest != nil {
			half = min(half, guestCheckPeriod/2)
		}
		wait := time.NewTimer(half + rand.N(half))
		select {
		case <-c.readDone:
			wait.Stop()
			return
		case <-c.hub.done:
			wait.Stop()
			return
		case <-wait.C:
		}
		res := c.auth.Verify(c.token)
		if loginHolds(res, c.login) {
			continue
		}
		select {
		case c.hub.loginEnded <- c:
			log.Printf("httpapi: closed a live connection of %q: its login ended (%q)", c.login, res.Reason)
		case <-c.readDone:
		case <-c.hub.done:
		}
		return
	}
}

// loginHolds reports whether a connection opened as login may stay open after
// this answer about its token. "service" is no answer about the login:
// llm-memory restarts or is busy, and that must not empty the village.
func loginHolds(res VerifyResult, login string) bool {
	if res.Valid {
		// A token does not change its owner today. If one ever did, the connection
		// would keep the old player present and get the frames meant for them.
		return loginName(res) == login
	}
	return res.Reason == "service"
}

// loginName is the login a good answer names, or "" if it names none.
func loginName(res VerifyResult) string {
	if res.User == nil {
		return ""
	}
	return res.User.Username
}

// pingLoop pings every pingPeriod. Each ping (sending the frame and waiting for
// the pong) must complete within writeWait; if it does not, the peer is treated
// as dead and the connection is closed (the read pump then unregisters the
// client). It returns when the read pump exits; a ping in flight at that moment
// ends when the closed connection or its writeWait context ends it. Runs in its
// own goroutine.
func (c *client) pingLoop() {
	ticker := time.NewTicker(c.hub.pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-c.readDone:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), c.hub.writeWait)
			err := c.conn.Ping(ctx)
			cancel()
			if err != nil {
				c.conn.CloseNow()
				return
			}
		}
	}
}
