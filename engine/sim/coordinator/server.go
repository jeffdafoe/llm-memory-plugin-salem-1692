// Package coordinator is the service that connects villages (LLM-1543). It knows who may
// connect and which villages have a road, tells each village which of its roads are open,
// and relays messages. Anybody can run one; a village needs none to run.
//
//   - wire: the messages.
//   - store.go, stamp.go: the database, the commands' changes, and a restored backup.
//   - hub.go: who is connected, and what waits for whom.
//   - server.go: the connections.
//   - umbilical.go, history.go: the routes for whoever runs it, and what was done.
//   - diary.go: what happened, and the numbers of each day.
//   - messages.go: the last messages of each road.
//   - questions.go, travelers.go: what it asks a village, and who is traveling.
//   - balance.go: what travelers carry in and out, and whether a village makes coins.
//   - umbilical_watch.go: the routes for the last four.
//   - wishes.go: the list of the villages, and the roads that their signs make.
//   - maps.go, umbilical_maps.go: the last map of each village.
//   - requests.go, reach.go: villages that ask to join, and whether a village is at its address.
//   - own.go: the village on the same server, whose admins decide about these in the game.
//   - leave.go: a village leaves by its own will.
//   - local.go: what the commands on the server ask of the running service.
//
// Its owner may read what goes through it, but it writes no message down, neither in the
// database nor in the log. The limits are there because another village may be broken
// into: it must not harm more than itself.
//
// This package must not import package sim: see villagename.
package coordinator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// Server is the running service.
type Server struct {
	store     *Store
	hub       *hub
	umbilical *umbilical // nil: switched off

	// strangers counts the logins with a key that is not known, for one line in the log
	// each minute at most. Both are under the hub's lock.
	strangers    int
	strangersLog time.Time

	outside *http.Client // for the addresses of the villages (reach.go)
	host    string       // see CalledAt
}

func NewServer(store *Store) *Server {
	return &Server{store: store, hub: newHub(defaultLimits), outside: newOutside(dialPublic)}
}

// CalledAt says where the villages connect to, like wss://world.example.com/link. The proof that a
// village is at its address is for this host name only (wire.Proof), so a village must join with
// it and with no other name of the same server. Call it before Serve.
func (s *Server) CalledAt(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return errors.New("the address of the coordinator must be like wss://world.example.com/link")
	}
	s.host = strings.ToLower(strings.TrimSuffix(u.Host, ":443"))
	return nil
}

// LookWith sets the client with which the service looks for the villages at their addresses, and
// takes the pauses between two looks away. It is for a test, whose villages have no address in
// the internet. Call it before Serve.
func (s *Server) LookWith(c *http.Client) {
	s.outside = c
	s.hub.limits.reachSource, s.hub.limits.reachPause = 0, 0
}

// Serve runs until ctx ends.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		s.store.watch(ctx, s.refresh)
	}()
	s.hub.mu.Lock()
	s.hub.diary.happened(eventStarted, "", "", "", "")
	s.hub.mu.Unlock()
	minutes := make(chan struct{})
	go func() {
		defer close(minutes)
		s.eachMinute(ctx)
	}()
	wishes := make(chan struct{})
	go func() {
		defer close(wishes)
		s.keepWishes(ctx)
	}()
	maps := make(chan struct{})
	go func() {
		defer close(maps)
		s.keepMaps(ctx)
	}()
	reaching := make(chan struct{})
	go func() {
		defer close(reaching)
		s.keepReaching(ctx)
	}()
	deciding := make(chan struct{})
	go func() {
		defer close(deciding)
		s.keepDeciding(ctx)
	}()
	local := make(chan struct{})
	go func() {
		defer close(local)
		s.serveLocal(ctx)
	}()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /link", s.handleLink)
	mux.HandleFunc("GET /states", s.handleStates)
	if s.umbilical != nil {
		s.umbilical.register(mux)
	}
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    8 << 10,
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	log.Printf("coordinator: listening on %s", listener.Addr())
	var err error
	select {
	case err = <-served:
	case <-ctx.Done():
	}
	cancel()
	<-watching // or a last refresh could open the hub again
	s.hub.fence(websocket.StatusGoingAway, "the coordinator stops")
	// Answers on their way get a moment. A connection that never sent a request would hold
	// this up, so the rest is cut off then.
	stop, cancelStop := context.WithTimeout(context.Background(), time.Second)
	defer cancelStop()
	if server.Shutdown(stop) != nil {
		_ = server.Close()
	}
	<-minutes
	<-wishes
	<-maps
	<-reaching
	<-deciding
	<-local
	// With the ends of the connections. It waits only as long as one write may take.
	_ = s.hub.writeDiary(context.Background(), s.store.pool)
	return err
}

// eachMinute does what is done all the time, until ctx ends. Nothing else waits for it.
func (s *Server) eachMinute(ctx context.Context) {
	ticker := time.NewTicker(s.hub.limits.every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.minute(ctx)
		}
	}
}

func (s *Server) minute(ctx context.Context) {
	h := s.hub
	// First, because a village that does not answer takes some seconds. It logs what went
	// wrong, and the next minute tries again.
	_ = h.writeDiary(ctx, s.store.pool)
	h.askAll(ctx, askTravelers)
	h.mu.Lock()
	h.journeys() // or a difference would begin only when somebody looks
	h.weigh()
	h.endTexts(false)
	h.forgetRequests(h.diary.now())
	h.mu.Unlock()
}

// refresh reads the database into the hub, and returns the stamp that it has now.
func (s *Server) refresh(ctx context.Context) (string, error) {
	t, err := s.store.Load(ctx)
	if err != nil {
		// Without the database nobody can change anything either, so the hub goes on with
		// what it has. Without the stamp file it is not known if the keys are good.
		var bad *stampError
		if errors.As(err, &bad) {
			s.hub.fence(websocket.StatusTryAgainLater, wire.Unavailable)
		}
		return "", err
	}
	if err := s.readBalances(ctx); err != nil {
		return "", err
	}
	s.hub.install(t)
	return t.Stamp, nil
}

var statusOf = map[string]int{
	wire.WrongKey:    http.StatusUnauthorized,
	wire.Version:     http.StatusUpgradeRequired,
	wire.BadRequest:  http.StatusBadRequest,
	wire.AnotherID:   http.StatusForbidden,
	wire.InUse:       http.StatusConflict,
	wire.Unavailable: http.StatusServiceUnavailable,
}

func refuse(w http.ResponseWriter, r wire.Refusal) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusFor(r.Refused))
	_ = json.NewEncoder(w).Encode(r)
}

func statusFor(reason string) int {
	if status, ok := statusOf[reason]; ok {
		return status
	}
	return http.StatusForbidden // a sanity check
}

// State is what the running service knows of a village, for `list` and the umbilical.
type State struct {
	Connected bool      `json:"connected"`
	Since     time.Time `json:"since,omitzero"` // of the connection or of the refusal; zero for neither
	// Reason is why the roads of a connected village are impassable, or why the last login
	// of another one was refused.
	Reason *wire.Refusal `json:"reason,omitempty"`
}

// state needs the hub's lock.
func (v *village) state() State {
	if v.link != nil {
		return State{Connected: true, Since: v.link.since, Reason: v.link.insane}
	}
	return State{Since: v.refusedAt, Reason: v.refusal}
}

// handleStates answers `list`, which is another program. It has no login. nginx passes only
// /link and the routes of the umbilical on, so nobody outside the server can ask.
func (s *Server) handleStates(w http.ResponseWriter, _ *http.Request) {
	h := s.hub
	states := map[string]State{}
	h.mu.Lock()
	for _, v := range h.villages {
		states[v.Name] = v.state()
	}
	h.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(states)
}

// login is one request for a connection.
type login struct {
	village *village
	row     VillageRow // the village's row when the login began
	keyHash []byte
	id      string
	address string // where the village says that it is played; "" from an older engine
	report  wire.Report
	old     *link // the connection that the village has already, or nil
}

// handleLink is one connection from the login to its end.
func (s *Server) handleLink(w http.ResponseWriter, r *http.Request) {
	in, refusal := s.check(r)
	if refusal != nil {
		refuse(w, *refusal)
		return
	}
	l, refusal := s.connect(w, r, in)
	if l != nil {
		s.run(l)
		return
	}
	s.hub.mu.Lock()
	in.village.deciding = false
	if refusal != nil {
		s.hub.refused(in.village, refusal)
	}
	s.hub.mu.Unlock()
	if refusal != nil {
		refuse(w, *refusal)
	}
}

// check does the checks that need only memory. If all is well it marks the village as
// deciding, and nobody else can log in as this village until connect has made the connection,
// or until the caller takes that back.
func (s *Server) check(r *http.Request) (login, *wire.Refusal) {
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	in := login{}
	in.keyHash, _ = wire.HashKey(key) // nil for a key of a wrong shape, which nobody has
	id, idErr := villagename.ParseID(r.Header.Get(wire.HeaderVillageID))
	in.id, in.address = id, r.Header.Get(wire.HeaderAddress)
	reportErr := json.Unmarshal([]byte(r.Header.Get(wire.HeaderReport)), &in.report)

	h := s.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.ready {
		return in, &wire.Refusal{Refused: wire.Unavailable, Message: "the coordinator is not ready"}
	}
	for _, v := range h.villages {
		if in.keyHash != nil && bytes.Equal(v.KeyHash, in.keyHash) {
			in.village, in.row, in.old = v, v.VillageRow, v.link
		}
	}
	v := in.village
	if v == nil && in.address != "" && in.keyHash != nil {
		no := func(reason, message string) (login, *wire.Refusal) {
			return in, &wire.Refusal{Refused: reason, Message: message}
		}
		switch {
		case r.Header.Get(wire.HeaderProtocol) != wire.Protocol:
			return no(wire.Version, "the coordinator speaks version "+wire.Protocol)
		case idErr != nil:
			return no(wire.BadRequest, "the village id is not a UUID")
		case reportErr != nil:
			return no(wire.BadRequest, "the report of the village is not the JSON that it should be")
		}
		return in, h.asksToJoin(in, source(r.Header.Get("X-Real-IP")), h.diary.now())
	}
	if v == nil {
		h.diary.happened(eventRefused, "", "", wire.WrongKey, "a login without a valid key")
		s.strangers++
		if time.Since(s.strangersLog) >= time.Minute {
			log.Printf("coordinator: refused %d connections without a valid key", s.strangers)
			s.strangers, s.strangersLog = 0, time.Now()
		}
		return in, &wire.Refusal{Refused: wire.WrongKey, Message: "the key is not valid"}
	}
	no := func(reason, message string) (login, *wire.Refusal) {
		refusal := &wire.Refusal{Refused: reason, Message: message}
		h.refused(v, refusal)
		return in, refusal
	}
	switch {
	case r.Header.Get(wire.HeaderProtocol) != wire.Protocol:
		return no(wire.Version, "the coordinator speaks version "+wire.Protocol)
	case idErr != nil:
		return no(wire.BadRequest, "the village id is not a UUID")
	case reportErr != nil:
		return no(wire.BadRequest, "the report of the village is not the JSON that it should be")
	case v.VillageID != "" && v.VillageID != id:
		return no(wire.AnotherID, "this invitation belongs to a village with another id")
	case v.deciding:
		return no(wire.InUse, "another connection of this village is just coming in")
	}
	if insane := h.insane(v, in.report); insane != nil {
		h.refused(v, insane)
		return in, insane
	}
	v.deciding = true
	return in, nil
}

// refused writes down why a village did not get a connection. It needs the hub's lock.
func (h *hub) refused(v *village, r *wire.Refusal) {
	log.Printf("coordinator: refused a connection of %s: %s: %s", v.Name, r.Refused, r.Message)
	v.refusal, v.refusedAt = r, time.Now()
	h.diary.happened(eventRefused, v.Name, "", r.Refused, r.Message)
	h.diary.count(v, numRefusals, 1)
}

// connect does the checks that take time, and then makes and registers the connection. It
// returns neither a link nor a refusal when the request has had its answer already. Without a
// link the village is still marked as deciding.
func (s *Server) connect(w http.ResponseWriter, r *http.Request, in login) (*link, *wire.Refusal) {
	h := s.hub
	if in.row.VillageID == "" {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		err := s.store.tieID(ctx, in.row, in.id)
		cancel()
		switch {
		case errors.Is(err, errIDTaken):
			return nil, &wire.Refusal{Refused: wire.AnotherID, Message: "this village id belongs to another invitation"}
		case errors.Is(err, errKeyGone):
			return nil, &wire.Refusal{Refused: wire.WrongKey, Message: "the key is not valid"}
		case err != nil:
			log.Printf("coordinator: store the id of %s: %v", in.row.Name, err)
			return nil, &wire.Refusal{Refused: wire.Unavailable, Message: "the coordinator cannot store the village's id now"}
		}
		h.mu.Lock()
		in.village.VillageID = in.id // the next refresh brings it too
		h.mu.Unlock()
	}
	if in.old != nil {
		// After a crash or a lost line the service can hold a dead connection for a while.
		// To refuse the new one then would lock the village out.
		if in.old.alive(r.Context(), h.limits.probe) {
			return nil, &wire.Refusal{Refused: wire.InUse, Message: "this village is connected already. Does a copy of it run somewhere?"}
		}
		if r.Context().Err() != nil { // the new one is gone, which says nothing about the old one
			return nil, &wire.Refusal{Refused: wire.Unavailable, Message: "the request ended"}
		}
		h.endLink(in.old, websocket.StatusPolicyViolation, "it did not answer, and the village came again")
	}
	conn, err := websocket.Accept(w, r, nil) // writes the answer itself, also when it fails
	if err != nil {
		log.Printf("coordinator: %s did not get a connection: %v", in.row.Name, err)
		return nil, nil
	}
	conn.SetReadLimit(wire.MaxFrame)
	v := in.village
	l := &link{village: v, id: in.id, conn: conn, keyHash: in.keyHash, report: in.report, since: time.Now(), wake: make(chan struct{}, 1), done: make(chan struct{})}
	h.mu.Lock()
	defer h.mu.Unlock()
	// The key may have been revoked since the login began.
	if !h.ready || h.villages[v.Row] != v || !bytes.Equal(v.KeyHash, in.keyHash) {
		go conn.Close(websocket.StatusPolicyViolation, wire.WrongKey)
		return nil, nil
	}
	h.pass()
	v.link = l
	// In the same step as the link. The neighbors hear of the link now, so a village that has
	// lost it already and comes again must find a link to ask, and not a login under way. Nobody
	// may do it later: by then the mark can be that of the next login.
	v.deciding = false
	h.diary.happened(eventConnected, v.Name, "", "", "")
	h.diary.count(v, numConnections, 1)
	v.VillageID = in.id // an older refresh may have taken it away again
	v.says = in.address
	if v.says == "" {
		v.reach = reach{notBefore: v.reach.notBefore} // an older engine does not know the question
	}
	v.reach.again = true // what was found before counts until then
	h.wakeReach()
	v.refusal = nil
	log.Printf("coordinator: %s is connected", v.Name)
	h.seen(l)
	h.judge(l) // the other villages may be others than at the check
	h.wantMap(v)
	h.tellOwn()
	return l, nil
}

// run reads the connection until it ends. Writing and pinging have goroutines of their own.
func (s *Server) run(l *link) {
	go s.writeLoop(l)
	go s.pingLoop(l)
	code, err := s.readLoop(l)
	reason := err.Error()
	if len(reason) > 120 { // a close frame has room for 123 bytes
		reason = strings.ToValidUTF8(reason[:120], "")
	}
	s.hub.endLink(l, code, reason)
}

func (s *Server) readLoop(l *link) (websocket.StatusCode, error) {
	cost := 0
	for {
		// A village that sends too much is not refused: the service reads its next frame
		// later, and TCP then slows the village down. The longest wait is that for one
		// largest frame, two seconds.
		if wait := s.hub.spend(l.village, cost, time.Now()); wait > 0 {
			select {
			case <-time.After(wait):
			case <-l.done:
				return websocket.StatusNormalClosure, errors.New("ended")
			}
		}
		kind, frame, err := readFrame(l.conn, s.hub.limits.read)
		if err != nil {
			return websocket.StatusPolicyViolation, err
		}
		l.heard.Store(time.Now().UnixNano())
		cost = max(len(frame), s.hub.limits.minCost)
		parsed, err := parseFrame(kind, frame)
		if err != nil {
			return websocket.StatusPolicyViolation, err
		}
		var m wire.Send
		switch parsed := parsed.(type) {
		case wire.Reported:
			cost = s.hub.limits.reportCost
			s.hub.newReport(l, parsed.Report)
			continue
		case wire.Answer:
			s.hub.answered(l, parsed)
			continue
		case wire.Wishes:
			cost = max(cost, s.hub.limits.reportCost)
			s.hub.wished(l, parsed)
			continue
		case wire.Decide:
			cost = max(cost, s.hub.limits.reportCost)
			if err := s.hub.decides(l, parsed); err != nil {
				return websocket.StatusPolicyViolation, err
			}
			continue
		case wire.Leave:
			s.leaves(l) // it ends the connection, and the next read says so
			continue
		case wire.Send:
			m = parsed
		}
		out, err := wire.Encode(wire.Message{
			Type: wire.TypeMessage, From: l.id, Session: m.Session, ID: m.ID, Kind: m.Kind, Body: m.Body,
		})
		if err != nil {
			return websocket.StatusInternalError, err
		}
		if !s.hub.send(l, m, out) {
			return websocket.StatusPolicyViolation, errors.New("it does not read the answers")
		}
	}
}

// readFrame waits as long as it takes for a frame to begin, and not longer than limit for
// the rest of it.
func readFrame(conn *websocket.Conn, limit time.Duration) (websocket.MessageType, []byte, error) {
	kind, r, err := conn.Reader(context.Background())
	if err != nil {
		return 0, nil, err
	}
	timer := time.AfterFunc(limit, func() { conn.CloseNow() })
	defer timer.Stop()
	frame, err := io.ReadAll(r)
	return kind, frame, err
}

var (
	idShape      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	kindShape    = regexp.MustCompile(`^[a-z_]{1,40}$`)
	sessionShape = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

// parseFrame reads a frame of a village: a wire.Reported, a wire.Answer, a wire.Wishes, a
// wire.Decide, a wire.Leave, or else a wire.Send. The errors do not repeat what was sent.
func parseFrame(kind websocket.MessageType, frame []byte) (any, error) {
	if kind != websocket.MessageText || !utf8.Valid(frame) {
		return nil, errors.New("a frame must be text")
	}
	if len(frame) <= maxReport {
		// Unknown fields are fine here: a newer engine has them.
		var r wire.Reported
		if json.Unmarshal(frame, &r) == nil && r.Type == wire.TypeReported {
			return r, nil
		}
	}
	var is struct {
		Type string `json:"type"`
	}
	isJSON := json.Unmarshal(frame, &is) == nil
	if isJSON && is.Type == wire.TypeWishes {
		return parseWishes(frame)
	}
	if isJSON && is.Type == wire.TypeDecide {
		return parseDecide(frame)
	}
	if isJSON && is.Type == wire.TypeLeave {
		return parseLeave(frame)
	}
	if isJSON && is.Type == wire.TypeAnswer {
		var a wire.Answer
		if json.Unmarshal(frame, &a) != nil {
			// A field has a wrong type. The others were read, so the question knows that this
			// was its answer.
			a.Problem, a.Answer = "", nil
		}
		return a, nil
	}
	return parseSend(frame)
}

// maxReport is the most bytes of a report.
const maxReport = 4 << 10

// parseSend checks all of a message but the body.
func parseSend(frame []byte) (wire.Send, error) {
	var m wire.Send
	dec := json.NewDecoder(bytes.NewReader(frame))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, errors.New("a frame is not the JSON that it should be")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return m, errors.New("a frame has more than one JSON value")
	}
	to, err := villagename.ParseID(m.To)
	if m.Type != wire.TypeSend || err != nil || to != m.To || !sessionShape.MatchString(m.Session) ||
		!idShape.MatchString(m.ID) || !kindShape.MatchString(m.Kind) || len(m.Body) == 0 {
		return m, errors.New("a frame has a field that is missing or wrong")
	}
	return m, nil
}

func (s *Server) writeLoop(l *link) {
	for {
		next := s.hub.next(l)
		if next == nil {
			select {
			case <-l.wake:
				continue
			case <-l.done:
				return
			}
		}
		frame, isFrame := next.([]byte)
		if !isFrame {
			var err error
			if frame, err = wire.Encode(next); err != nil {
				s.hub.endLink(l, websocket.StatusInternalError, err.Error())
				return
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), s.hub.limits.write)
		err := l.conn.Write(ctx, websocket.MessageText, frame)
		cancel()
		s.hub.wrote(l, err == nil)
		if err != nil {
			s.hub.endLink(l, websocket.StatusPolicyViolation, "it does not read what it gets")
			return
		}
	}
}

func (s *Server) pingLoop(l *link) {
	ticker := time.NewTicker(s.hub.limits.ping)
	defer ticker.Stop()
	for {
		select {
		case <-l.done:
			return
		case <-ticker.C:
		}
		if !l.alive(context.Background(), s.hub.limits.pong) {
			s.hub.endLink(l, websocket.StatusPolicyViolation, "it does not answer a ping")
			return
		}
	}
}
