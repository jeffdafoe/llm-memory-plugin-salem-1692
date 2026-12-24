package httpapi

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// WireFrame is the envelope every WS message uses: a type discriminator plus
// an optional data payload. It matches the v1 client's {type, data} dispatch
// shape (event_client.gd _handle_message), so the client's existing frame
// router needs no envelope rewrite. The hello frame and every translated
// event are WireFrames.
type WireFrame struct {
	Type string `json:"type"`
	Data any    `json:"data,omitempty"`
	// Target is the login the frame is for (LLM-881). Empty = every client.
	// Not on the wire: the hub delivers a targeted frame only to the sockets of
	// that login.
	Target string `json:"-"`
	// Private says the frame is for one player (LLM-1530), so an empty Target
	// must never be read as "every client". The hub then takes the login from
	// ForActor, and drops the frame when there is none. Neither is on the wire.
	// onlyFor sets both; the hub calls it itself for a selfAddressed payload.
	Private  bool        `json:"-"`
	ForActor sim.ActorID `json:"-"`
}

// onlyFor marks frame as being for the player actorID and nobody else. The
// events carry the actor and not the login, and a translator is pure, so
// Hub.Handle looks the login up.
func onlyFor(actorID sim.ActorID, frame WireFrame) WireFrame {
	frame.Private = true
	frame.ForActor = actorID
	return frame
}

// selfAddressed is a payload that itself says whether it is for one player, and
// for which. Go matches the method set, so a pointer to the payload counts too.
type selfAddressed interface {
	privateTo() (actorID sim.ActorID, private bool)
}

// hubFrame is one marshalled frame on its way to the hub goroutine, with the
// login it is for ("" = every client).
type hubFrame struct {
	data   []byte
	target string
}

// EventTranslator maps an in-world sim.Event to a client-facing WireFrame.
// ok=false means the event has no client representation and is dropped — the
// common case, since most events are engine-internal (per-tile ActorMoved,
// warrant plumbing, cascade bookkeeping). It is invoked from Hub.Handle, which
// runs ON THE WORLD GOROUTINE, so a translator MUST be pure and non-blocking:
// build the frame from the event and return. The concrete event→frame
// vocabulary is filled in by a later slice; the hub is vocabulary-agnostic.
type EventTranslator func(evt sim.Event) (WireFrame, bool)

const (
	// broadcastBuffer bounds the world→hub frame queue. Hub.Handle (world
	// goroutine) does a non-blocking send onto it; if the hub goroutine falls
	// this far behind, frames are dropped (logged) rather than stalling the
	// world goroutine on client fan-out. Each queued frame is tiny and the hub
	// goroutine only forwards to per-client buffered channels, so this rarely
	// fills outside pathological slow-consumer storms.
	broadcastBuffer = 256
	// clientSendBuffer bounds one client's outbound queue. A client that can't
	// drain this fast is evicted (slow-consumer eviction in Hub.Run) so a
	// single stuck socket can't back-pressure the hub or the world.
	clientSendBuffer = 64
	// regBuffer sizes the register/unregister channels. Small — these are
	// connect/disconnect events, not a hot path.
	regBuffer = 16
	// registerWait bounds how long handleEvents waits for Run to accept a new
	// client. Run answers in microseconds while it runs, so this only matters
	// when the hub is not running; the handler then closes the socket instead
	// of holding the upgraded connection forever.
	registerWait = 5 * time.Second
	// maxClientsPerLogin bounds the open connections of one login (LLM-1451).
	// Each browser tab holds one, and one whose network died still counts until
	// its ping fails, about a minute later.
	maxClientsPerLogin = 10
)

// Hub fans world events out to all connected WebSocket clients.
//
// It implements sim.EventSubscriber. Handle runs synchronously on the world
// goroutine after each event's mutation lands; it translates the event to a
// WireFrame, marshals it ONCE, and hands the bytes to the hub goroutine via a
// non-blocking send — never touching a socket itself (the bus contract forbids
// blocking I/O on the world goroutine). Run, in its own goroutine, owns the
// client set (so no mutex guards it) and forwards each frame to every client's
// buffered send channel. Per-client write pumps (client.writePump) are the only
// goroutines that write data frames to a socket.
type Hub struct {
	translate  EventTranslator
	broadcast  chan hubFrame
	register   chan *client
	unregister chan *client
	// loginEnded takes the clients whose token no longer holds (see
	// client.loginLoop). Unbuffered: a client gives up when it disconnects.
	loginEnded chan *client
	// done is closed when Run returns. Read pumps select on it so a client
	// disconnecting during shutdown doesn't block forever sending to
	// unregister after the hub goroutine has already exited.
	done chan struct{}

	// Delivery counters (WORK-434), surfaced via Stats() on /umbilical/state.
	// framesBroadcast / framesDropped are touched on the WORLD goroutine (Handle);
	// the clients* ones on the HUB goroutine (Run). Stats() reads
	// them from an HTTP-handler goroutine, so all are atomic. Cumulative
	// since engine start (clientsConnected is the live count), reset on restart —
	// in-memory, no durability need, same posture as the telemetry/error rings.
	framesBroadcast   atomic.Uint64
	framesDropped     atomic.Uint64
	clientsEvicted    atomic.Uint64
	clientsOverLimit  atomic.Uint64
	clientsLoginEnded atomic.Uint64
	clientsConnected  atomic.Int64

	// undeliverable records the private frames dropped because no login could be
	// found for them; it feeds the private_event_undeliverable alarm.
	undeliverable undeliverableHealth

	// connectedLogins refcounts the login of every live WS client (LLM-342), so
	// the PC presence heartbeat (sim.RunPCPresenceHeartbeat) can tell which PCs
	// currently hold a socket. Refcounted because one player may hold several
	// sockets (multiple tabs); a login stays present until its last socket drops.
	// Mutated only under mu — written from the hub goroutine (register, and
	// every way a client leaves the set), read from the heartbeat goroutine via
	// ConnectedLogins. Separate from the mutex-free clients map, which the hub
	// goroutine owns exclusively; only this cross-goroutine view needs the lock.
	mu              sync.Mutex
	connectedLogins map[string]int

	// writeWait and pingPeriod are the per-client keepalive timings (see the
	// constants of the same names in client.go). NewHub sets the defaults;
	// tests shorten them before any client connects. Read-only after that.
	writeWait  time.Duration
	pingPeriod time.Duration
	// registerWait is the registration deadline (the constant of the same
	// name). Tests shorten it the same way.
	registerWait time.Duration
	// maxPerLogin and loginCheckPeriod are maxClientsPerLogin and the constant
	// loginCheckPeriod in client.go. Tests change them the same way.
	maxPerLogin      int
	loginCheckPeriod time.Duration
}

// NewHub builds a hub that translates events via translate. Panics on a nil
// translator — a wiring bug that should fail loudly at startup.
func NewHub(translate EventTranslator) *Hub {
	if translate == nil {
		panic("httpapi: NewHub requires a non-nil translator")
	}
	return &Hub{
		translate:        translate,
		broadcast:        make(chan hubFrame, broadcastBuffer),
		register:         make(chan *client, regBuffer),
		unregister:       make(chan *client, regBuffer),
		loginEnded:       make(chan *client),
		done:             make(chan struct{}),
		connectedLogins:  make(map[string]int),
		writeWait:        writeWait,
		pingPeriod:       pingPeriod,
		registerWait:     registerWait,
		maxPerLogin:      maxClientsPerLogin,
		loginCheckPeriod: loginCheckPeriod,
	}
}

// trackLogin increments the refcount for a connecting client's login. An empty
// login (a token that resolved to no principal name) is never tracked.
func (h *Hub) trackLogin(login string) {
	if login == "" {
		return
	}
	h.mu.Lock()
	h.connectedLogins[login]++
	h.mu.Unlock()
}

// untrackLogin decrements the refcount for a disconnecting client's login,
// deleting the entry when its last socket drops. The inverse of trackLogin;
// empty logins were never tracked, so they no-op.
func (h *Hub) untrackLogin(login string) {
	if login == "" {
		return
	}
	h.mu.Lock()
	if h.connectedLogins[login] <= 1 {
		delete(h.connectedLogins, login)
	} else {
		h.connectedLogins[login]--
	}
	h.mu.Unlock()
}

// ConnectedLogins snapshots the set of logins that currently hold at least one
// live WS client. Safe to call from any goroutine; the PC presence heartbeat
// reads it each tick to refresh those PCs' LastPCSeenAt (LLM-342). Satisfies
// sim.ConnectedPCSource.
func (h *Hub) ConnectedLogins() map[string]struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]struct{}, len(h.connectedLogins))
	for login := range h.connectedLogins {
		out[login] = struct{}{}
	}
	return out
}

// Handle satisfies sim.EventSubscriber. It runs on the world goroutine after
// the emitting command's mutation lands. It translates + marshals the frame,
// then NON-BLOCKING sends the bytes to the hub goroutine: if the broadcast
// queue is full the frame is dropped (logged), because the world goroutine must
// never block on client delivery. A dropped frame is recovered by the client's
// REST resync on reconnect; live drops under extreme load are cosmetic for a
// read-only viewer.
//
// A private frame is given its player's login here, because this runs on the
// world goroutine and may read the world. It fails closed: with no login the
// frame is dropped and recorded, never broadcast.
func (h *Hub) Handle(w *sim.World, evt sim.Event) {
	frame, ok := h.translate(evt)
	if !ok {
		return
	}
	// Ask the payload here, not at each place that builds one, so that none can
	// forget it and broadcast. The payload also wins over a Target on the frame.
	if p, ok := frame.Data.(selfAddressed); ok {
		if actorID, private := p.privateTo(); private {
			frame = onlyFor(actorID, frame)
			frame.Target = ""
		}
	}
	if frame.Private && frame.Target == "" {
		login, reason := loginOf(w, frame.ForActor)
		if login == "" {
			h.undeliverable.record(time.Now().UTC(), frame, reason)
			return
		}
		frame.Target = login
	}
	data, err := json.Marshal(frame)
	if err != nil {
		log.Printf("httpapi: marshal WS frame (type=%q): %v", frame.Type, err)
		return
	}
	// Stop enqueueing once Run has shut down — there is no consumer, so frames
	// would only accumulate as dead drops. Checked first so a closed hub is
	// preferred over a not-yet-full broadcast buffer.
	select {
	case <-h.done:
		return
	default:
	}
	select {
	case h.broadcast <- hubFrame{data: data, target: frame.Target}:
		h.framesBroadcast.Add(1)
	default:
		h.framesDropped.Add(1)
		log.Printf("httpapi: WS broadcast buffer full, dropping frame (type=%q)", frame.Type)
	}
}

// Run owns the client set and fans broadcasts out to it. A targeted frame goes
// only to the clients whose login matches (every socket of that login). Start it in a goroutine
// BEFORE world.Run (the hub must also be Subscribed before Run). It returns when
// ctx is cancelled, signalling its done channel and closing every client's send
// channel so the write pumps emit a close frame and exit.
//
// Run MUST be called at most once per Hub: it closes h.done on return, so a
// second call would close an already-closed channel and panic. A stopped hub is
// permanently dead (build a fresh one) — same single-run posture as the engine's
// other lifecycle types (TickWorkerPool, the tickers).
//
// Every mutation of the clients map happens here, in this one goroutine, so the
// map needs no mutex. The world goroutine only ever does a channel send onto
// broadcast; HTTP-handler goroutines only ever send onto register/unregister.
//
// The same goroutine enforces the limit of open connections per login, so the
// count is exact however many connects arrive at once. (The socket of a client
// that was removed can take some seconds more to close.) A login over the limit
// loses its oldest connection; the new one is not refused. A player whose
// network drops again and again has dead connections that still count for about
// a minute, and refusing would lock that player out for that time.
func (h *Hub) Run(ctx context.Context) {
	clients := make(map[*client]struct{})
	var accepted uint64
	// remove takes c out of the set and has its write pump close the socket,
	// with cause as the reason (nil when the peer left by itself). It reports
	// false if c is not in the set, so that a client which two sides give up
	// is closed and uncounted exactly once.
	remove := func(c *client, cause *closeCause) bool {
		if _, ok := clients[c]; !ok {
			return false
		}
		delete(clients, c)
		// Before the close: the write pump looks at cause when send ends.
		c.cause.Store(cause)
		close(c.send)
		h.untrackLogin(c.login)
		h.clientsConnected.Store(int64(len(clients)))
		return true
	}
	defer func() {
		// No client is serviced after this point, so none counts as connected.
		// Clear the cross-goroutine view first: a client the hub accepted just
		// before it stopped may never send its unregister, and its login must not
		// keep a PC present. Done before done is closed, so anything that waits
		// on done sees the cleared counts.
		h.mu.Lock()
		clear(h.connectedLogins)
		h.mu.Unlock()
		h.clientsConnected.Store(0)
		// Signal read pumps first (so a concurrent unregister send unblocks via
		// done), then close sends so write pumps exit cleanly.
		close(h.done)
		for c := range clients {
			close(c.send)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case c := <-h.register:
			// The handler may have stopped waiting and closed the socket while
			// the registration sat in the buffer. The compare-and-swap fails in
			// that case and the client is dropped: nothing was counted for it.
			if c.regState.CompareAndSwap(regPending, regAccepted) {
				// Counted before the oldest one goes, so that the login does not
				// look disconnected in between.
				h.trackLogin(c.login)
				held := 0
				var oldest *client
				for other := range clients {
					if other.login == c.login {
						held++
						if oldest == nil || other.seq < oldest.seq {
							oldest = other
						}
					}
				}
				if held >= h.maxPerLogin && oldest != nil {
					remove(oldest, closeOverLimit)
					h.clientsOverLimit.Add(1)
				}
				accepted++
				c.seq = accepted
				clients[c] = struct{}{}
				h.clientsConnected.Store(int64(len(clients)))
				// Acknowledge the registration (LLM-1004). The handler waits
				// for this before it starts the client's pumps. From here on the
				// hub owns the client: an unregister, an eviction, or this
				// function's shutdown defer disposes of it.
				close(c.registered)
			}
		case c := <-h.unregister:
			// A no-op for a client the hub closed itself: its read pump still
			// unregisters it later.
			remove(c, nil)
		case c := <-h.loginEnded:
			if remove(c, closeLoginEnded) {
				h.clientsLoginEnded.Add(1)
			}
		case f := <-h.broadcast:
			for c := range clients {
				if f.target != "" && c.login != f.target {
					continue
				}
				select {
				case c.send <- f.data:
				default:
					// Slow consumer: evict. Closing send makes the write pump
					// emit a close frame and exit; the read pump then errors and
					// tries to unregister, which is a no-op (already deleted).
					remove(c, closeSlow)
					h.clientsEvicted.Add(1)
				}
			}
		}
	}
}

// WSDeliveryStatsDTO is the WS event-hub delivery accounting, surfaced on
// /umbilical/state (UmbilicalStateDTO.ws). It gives an operator remote
// visibility into frame-drop / slow-consumer health without SSH to the box.
//
//   - frames_broadcast: client-facing frames the hub accepted onto the broadcast
//     queue (cumulative).
//   - frames_dropped: client-facing frames dropped because the broadcast queue
//     was full. The world goroutine never blocks on delivery, so an overrun is a
//     silent drop recovered only by the client's REST resync on reconnect. A
//     nonzero value after a stale-client report (e.g. a noticeboard not updating
//     live) is the confirming signal — low-frequency frames (a board flips ~twice
//     daily) don't self-heal from a drop the way frequent ones (lamp phase flips)
//     do.
//   - frames_undeliverable: private frames dropped because the engine found no
//     login for the player they were for (cumulative). Always a bug; it also
//     raises the private_event_undeliverable alarm (LLM-1530).
//   - clients_evicted: slow-consumer evictions — a client whose own send buffer
//     filled and was dropped (cumulative).
//   - clients_over_limit: connections closed because their login had opened more
//     than maxClientsPerLogin (cumulative).
//   - clients_login_ended: connections closed because their token stopped being
//     valid while they were open (cumulative).
//   - clients_connected: WS clients connected right now.
type WSDeliveryStatsDTO struct {
	FramesBroadcast     uint64 `json:"frames_broadcast"`
	FramesDropped       uint64 `json:"frames_dropped"`
	FramesUndeliverable uint64 `json:"frames_undeliverable"`
	ClientsEvicted      uint64 `json:"clients_evicted"`
	ClientsOverLimit    uint64 `json:"clients_over_limit"`
	ClientsLoginEnded   uint64 `json:"clients_login_ended"`
	ClientsConnected    int64  `json:"clients_connected"`
}

// Stats snapshots the hub's delivery counters. Safe to call from any goroutine
// (all fields atomic or behind their own mutex). The loads are independent, so
// the snapshot is near-consistent rather than a single atomic instant — fine for
// an operator health read.
func (h *Hub) Stats() WSDeliveryStatsDTO {
	return WSDeliveryStatsDTO{
		FramesBroadcast:     h.framesBroadcast.Load(),
		FramesDropped:       h.framesDropped.Load(),
		FramesUndeliverable: h.undeliverable.snapshot().total,
		ClientsEvicted:      h.clientsEvicted.Load(),
		ClientsOverLimit:    h.clientsOverLimit.Load(),
		ClientsLoginEnded:   h.clientsLoginEnded.Load(),
		ClientsConnected:    h.clientsConnected.Load(),
	}
}

// helloFrame is the first frame sent to every client on connect. It carries the
// contract version so the client can fail loudly on a mismatch (same rule as the
// REST surface). Sent per-connection, not broadcast.
func helloFrame() WireFrame {
	return WireFrame{
		Type: "hello",
		Data: map[string]any{"contract_version": ContractVersion},
	}
}
