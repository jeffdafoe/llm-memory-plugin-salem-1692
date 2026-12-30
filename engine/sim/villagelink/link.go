// Package villagelink is a village's connection to the coordinator, through which it
// reaches other villages (LLM-1543). The other end is package coordinator, and what they
// say is in coordinator/wire.
//
// Every village has a Link. Without a coordinator it connects to nobody, and its owner can join
// one while the engine runs (join.go). Anybody can run a coordinator, so there are limits for
// what comes in (incoming.go).
//
// The rule for the engine: the world never waits for the link. Send puts a message into a
// queue and returns at once, also when it cannot. What comes in is handled by a goroutine
// of the link.
//
// What the link promises to a caller is what the coordinator promises: a message arrives
// at most once, or not at all, and nobody says which. All that waits belongs to one
// connection and one session of a road, and is dropped with it. So whoever needs an answer
// sends again until there is one, and starts over when the session of the road is new.
package villagelink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// Config says who the village is.
type Config struct {
	VillageID string
	// VillageName is asked at each login, because a village without a coordinator can get another
	// name. It must not wait for the world. Nil: it has no name.
	VillageName func() string
	// VillageAddress is where this village is played, like https://village.example.com. "": it
	// cannot ask to join, and needs an invitation.
	VillageAddress string
	// StateDir is where the file with the key is. "": this engine can have no coordinator.
	StateDir string
	// Setting is the address of the coordinator that the database has (loadMembership).
	Setting string
	// AskEvery is the longest time between two tries while the owner of the coordinator has not
	// answered. It is for tests; 0 is the usual one.
	AskEvery time.Duration
	// Health fills in how the village is (all fields of the report but the name). It is
	// asked every few seconds, and must not wait for the world: a world that stands still
	// is one of the things that it tells. Nil: the village says nothing about it.
	Health func(*wire.Report)
	// OnRoads gets the whole list each time that the coordinator sends it, and an empty one
	// with linked false when the connection has ended. It must return at once.
	OnRoads func(roads []wire.Road, linked bool)
}

// Handler works on the messages of one kind. The next message waits until it returns, and
// so does the end of the link: when ctx ends it must return soon, and must have nothing
// left that still changes the world. The body comes from another village and may be
// anything.
type Handler func(ctx context.Context, m wire.Message)

// Why Send did not take a message.
var (
	// ErrImpassable: no open road to that village, or no link at all.
	ErrImpassable = errors.New("the road is impassable")
	ErrQueueFull  = errors.New("too many messages wait already")
	ErrTooBig     = fmt.Errorf("a message has at most %d bytes", wire.MaxFrame)
)

// limits are the times and sizes of the link. The tests make them smaller.
type limits struct {
	dial time.Duration
	// A dead line is found after at most ping + pong.
	ping, pong, write time.Duration
	// firstWait is how long the link waits after the first failure. The wait doubles up to
	// longestWait. It starts again from firstWait after a connection of at least steady.
	firstWait, longestWait, steady time.Duration
	// personWait is the wait after a refusal that only a person can put right, and askWait that
	// of a village that asks to join.
	personWait, askWait time.Duration
	// unanswered is how long a village asks, and look how often Run looks at the time.
	unanswered, look time.Duration
	// step is the time between two steps of a village that leaves, and goodbye how long it waits for
	// the answer of the coordinator (leave.go).
	step, goodbye time.Duration
	// queueFrames and queueBytes are how much may wait to go out. queueBytes is also how much of
	// what came in may wait, in at most inFrames messages, and inFramesOfOne from one village.
	queueFrames, queueBytes int
	inFrames, inFramesOfOne int
	rate, burst             int // see wire.Rate
	// inRate is how many bytes a second the reader takes, and inBurst how many at once after it
	// was quiet. handleRate is how many messages a second go on to the village, and handleBurst
	// how many at once (incoming.go).
	inRate, inBurst         int
	handleRate, handleBurst int
	// report is how often the link looks for something new to report.
	report time.Duration
	// decide is how long the coordinator has for the answer to a decision (own.go).
	decide time.Duration
}

var defaultLimits = limits{
	dial: 30 * time.Second, // the coordinator asks an old connection first, for 10 seconds
	ping: 20 * time.Second, pong: 20 * time.Second, write: 20 * time.Second,
	firstWait: time.Second, longestWait: time.Minute, steady: time.Minute,
	personWait: 5 * time.Minute, askWait: 30 * time.Second,
	unanswered: 14 * 24 * time.Hour, look: time.Minute,
	step: 5 * time.Second, goodbye: 30 * time.Second,
	queueFrames: 64, queueBytes: 4 << 20, inFrames: 256, inFramesOfOne: 64,
	rate: wire.Rate, burst: wire.Burst,
	// Four villages that all send as fast as they may.
	inRate: 4 * wire.Rate, inBurst: 4 * wire.Burst,
	// One command with the new snapshot takes 3 to 6 ms on our server, with 51 people and 699
	// things in the village (measured 2026-12-29), so this is a tenth of the world's time. Five
	// guests need about one message a second.
	handleRate: 20, handleBurst: 40,
	report: 5 * time.Second,
	decide: 20 * time.Second, // the coordinator gives the database 15
}

// Link is the connection, and stays the same through all reconnections.
type Link struct {
	config    Config
	limits    limits
	handlers  map[string]Handler
	answerers map[string]func(have string) (any, error) // questions.go
	refused   func(context.Context, wire.Refused)
	// wishes and onVillages: see wishes.go.
	wishes     func() (villages []string, known bool)
	onVillages func([]wire.Village)
	// onEnd, onChange, between, callHome and saveVillage: see OnEnd, OnChange, SetBetween and
	// SetHomeward.
	onEnd       []func()
	onChange    func(ctx context.Context, address string, leaving bool) error
	between     func(ctx context.Context) (Between, error)
	callHome    func(ctx context.Context, since time.Time) (done bool, err error)
	saveVillage func(ctx context.Context) error

	// For join.go and leave.go. Only Run uses unsaved, unsynced, untold and goodbye. unsaved and
	// untold: what is now is not in the file yet, or the world does not know it. unsynced: the last
	// write of the file had an error, also when the new one is there.
	orders   chan order
	heard    chan struct{} // has room for one value: "there is news"
	over     chan struct{} // closed when Run has ended
	unsaved  bool
	unsynced bool
	untold   bool
	goodbye  farewell
	clock    func() time.Time
	toDisk   func(dir string, m membership) error

	mu      sync.Mutex
	changed chan struct{} // closed at the next change of status
	status  Status
	session *session // nil: not connected
	// member and target are written by Run only, with the lock. So Run reads them without it.
	member membership
	target *target // nil: nothing to connect to
	code   string  // see Membership
	news   news
	// requests and requestsTold: see Requests.
	requests     []wire.Request
	requestsTold bool

	// These outlive a connection, or a new one would make each of them full again.
	allowance  wire.Allowance // only the writer uses it
	arrived    budget         // in bytes
	handled    wire.Allowance // only the worker, in messages
	lines      lineLimit
	complained time.Time // see leftOut
	nextAnswer time.Time // only the goroutine that answers questions uses it
}

// session is one connection.
type session struct {
	out       chan message
	outBytes  int           // under Link.mu
	in        arrivals      // under Link.mu
	came      chan struct{} // has room for one value: "there is something in in"
	questions chan wire.Question
	// takesWishes is closed when the first list of the villages has come.
	takesWishes chan struct{}
	listed      sync.Once
	decisions   chan decision   // own.go
	pending     *pending        // under Link.mu
	over        <-chan struct{} // closed when the connection ends
}

type message struct {
	size  int
	frame []byte // out
	in    any    // in: wire.Message or wire.Refused
}

// Status is what an operator can read about the link. The key is not in it.
type Status struct {
	Address string `json:"address,omitempty"`
	// Problem says why the engine does not even try: this village has no id.
	Problem string `json:"problem,omitempty"`
	Linked  bool   `json:"linked"`
	// Since is when the present connection began, or when the last one ended.
	Since *time.Time `json:"since,omitempty"`
	// LastFailure is why the last try failed or the last connection ended. Refused is one
	// of the reasons in package wire if the coordinator refused.
	LastFailure *Failure `json:"last_failure,omitempty"`
	// Insane is why the coordinator holds all roads of this village shut although it is
	// linked, or nil.
	Insane *wire.Refusal `json:"insane,omitempty"`
	// Roads is empty without a link: all roads are impassable then.
	Roads []wire.Road `json:"roads"`
	// The counts are since the engine started. Dropped is what came in and had no handler
	// or no room.
	Sent     int `json:"sent"`
	Received int `json:"received"`
	Refused  int `json:"refused"`
	Dropped  int `json:"dropped"`
}

type Failure struct {
	At      time.Time `json:"at"`
	Refused string    `json:"refused,omitempty"`
	Message string    `json:"message"`
	code    string    // see Membership
}

func (f *Failure) Error() string { return f.Message }

// New makes the Link of a village, also of one without a coordinator: it can get one while the
// engine runs (join.go). It reads the file, and nothing runs before Run. The caller gives the
// address in Membership to the setting coordinator_address, which follows the file.
func New(c Config) *Link {
	l := &Link{
		config: c, limits: defaultLimits, handlers: map[string]Handler{}, answerers: map[string]func(string) (any, error){},
		changed: make(chan struct{}), orders: make(chan order), heard: make(chan struct{}, 1), over: make(chan struct{}),
		clock: time.Now, toDisk: writeFile,
	}
	if c.AskEvery > 0 {
		l.limits.askWait = c.AskEvery
	}
	l.status.Roads = []wire.Road{}
	l.member = loadMembership(c.StateDir, c.Setting)
	l.status.Address = l.member.Address
	return l
}

// Handle sets the handler of a kind. Call it before Run.
func (l *Link) Handle(kind string, h Handler) { l.handlers[kind] = h }

// SetHealth sets Config.Health, for a caller that has it only later. Call it before Run.
func (l *Link) SetHealth(f func(*wire.Report)) { l.config.Health = f }

// OnEnd adds something that must end with a connection to a coordinator, besides the handlers: f
// waits for it. Call it before Run.
func (l *Link) OnEnd(f func()) { l.onEnd = append(l.onEnd, f) }

// OnChange sets who hears of another coordinator, or of none (""), and that the village leaves it.
// Nothing goes on before f has returned nil. Call it before Run.
func (l *Link) OnChange(f func(ctx context.Context, address string, leaving bool) error) {
	l.onChange = f
}

// SetBetween sets who says which people are between two villages now. The answer must have in it
// what all earlier messages did. Call it before Run.
func (l *Link) SetBetween(f func(ctx context.Context) (Between, error)) { l.between = f }

func (l *Link) villageName() string {
	if l.config.VillageName == nil {
		return ""
	}
	return l.config.VillageName()
}

// report is the present report as JSON, which can also be compared.
func (l *Link) report() string {
	r := wire.Report{Name: l.villageName()}
	if l.config.Health != nil {
		l.config.Health(&r)
	}
	data, err := wire.Encode(r)
	if err != nil { // it has only a name and numbers
		panic(err)
	}
	return string(data)
}

// OnRefused sets who hears of a message that the coordinator did not take. It runs like a
// Handler. Call it before Run.
func (l *Link) OnRefused(f func(context.Context, wire.Refused)) { l.refused = f }

// keepConnecting connects, and connects again, until ctx ends. When it returns, no handler runs.
func (l *Link) keepConnecting(ctx context.Context, t *target) {
	failures, logged := 0, ""
	for {
		began, name := time.Now(), l.villageName()
		report := l.report()
		linked, err := l.connect(ctx, t, report)
		if ctx.Err() != nil {
			return
		}
		failure := l.fail(t, err)
		l.told(func(n *news) { n.refused = failure.Refused })
		if linked {
			logged = "" // it was good in between
			if time.Since(began) >= l.limits.steady {
				failures = 0
			}
		}
		// The same trouble is written down once and not at each try.
		if text := failure.Refused + failure.Message; text != logged {
			l.lines.printf("village link: no connection: %q. All roads are impassable. Trying again", failure.Message)
			logged = text
		}
		wait := l.limits.wait(failures, failure.Refused)
		failures++
		var other func() bool // what makes it worth to try at once
		switch failure.Refused {
		case "": // nothing that the village reports has to do with it
		case wire.Waiting, wire.Checking, wire.Unreachable, wire.AnotherVillage, wire.Full, wire.NameTaken, wire.AnotherName:
			other = func() bool { return l.villageName() != name }
		default: // after a start this is the first save
			other = func() bool { return l.report() != report }
		}
		if !l.pause(ctx, wait, other) {
			return
		}
	}
}

// pause waits before the next try, or until other says that something is different now (nil:
// nothing can be). It returns false at the end of ctx.
func (l *Link) pause(ctx context.Context, wait time.Duration, other func() bool) bool {
	over := time.After(wait)
	ticker := time.NewTicker(l.limits.report)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-over:
			return true
		case <-ticker.C:
			if other != nil && other() {
				return true
			}
		}
	}
}

// wait is how long to wait after a failure, when there were so many before it.
func (l limits) wait(failures int, refused string) time.Duration {
	longest := l.longestWait
	switch refused {
	case wire.WrongKey, wire.Version, wire.BadRequest, wire.NameTaken, wire.AnotherName, wire.AnotherID, wire.Full, wire.Declined, wire.Revoked:
		longest = l.personWait
	case wire.Waiting, wire.Checking, wire.Unreachable, wire.AnotherVillage:
		// The coordinator forgets a request that has not come for an hour.
		longest = l.askWait
	default:
		if failures < 30 { // more would overflow
			longest = min(longest, l.firstWait<<failures)
		}
	}
	// A random part, because after a restart of the coordinator all villages come at once.
	return longest/2 + rand.N(longest/2+1)
}

func (l *Link) fail(t *target, err error) *Failure {
	f, ok := err.(*Failure)
	if !ok {
		f = &Failure{Message: Clean(t.withoutKey(err.Error()), maxText)} // it can have the coordinator's last words in it
	}
	f.At = time.Now().UTC()
	l.update(func() { l.status.LastFailure, l.code = f, f.code })
	return f
}

// update changes the status under the lock, and wakes whoever waits for a change.
func (l *Link) update(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f()
	close(l.changed)
	l.changed = make(chan struct{})
}

// Status is the state now, and a channel that is closed at the next change.
func (l *Link) Status() (Status, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.status
	s.Roads = slices.Clone(s.Roads)
	return s, l.changed
}

// connect makes one connection and stays until it ends. linked is true if the coordinator
// took it.
func (l *Link) connect(ctx context.Context, t *target, report string) (linked bool, err error) {
	conn, err := l.dial(ctx, t, report)
	if err != nil {
		return false, err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(wire.MaxDelivered)

	// All goroutines of the connection end with this context, and the first one that ends
	// for a reason ends the others. Its cause is that reason.
	ctx, end := context.WithCancelCause(ctx)
	s := &session{
		out: make(chan message, l.limits.queueFrames), came: make(chan struct{}, 1),
		questions: make(chan wire.Question, maxQuestions), takesWishes: make(chan struct{}),
		decisions: make(chan decision), over: ctx.Done(),
	}
	var running sync.WaitGroup
	defer func() {
		end(err)
		conn.CloseNow() // or a write would go on
		wasLinked := false
		l.update(func() {
			now := time.Now().UTC()
			if l.session != nil {
				l.status.Since = &now
				wasLinked = true
			}
			l.session, l.status.Linked, l.status.Roads, l.status.Insane = nil, false, []wire.Road{}, nil
			l.requests, l.requestsTold = nil, l.requestsTold && l.requests == nil
		})
		if wasLinked && l.config.OnRoads != nil {
			l.config.OnRoads(nil, false)
		}
		if l.onVillages != nil {
			l.onVillages(nil)
		}
		running.Wait()
	}()
	running.Go(func() { end(l.write(ctx, conn, s)) })
	running.Go(func() { end(l.ping(ctx, conn)) })
	running.Go(func() { end(l.keepReporting(ctx, conn, report)) })
	running.Go(func() { end(l.keepWishing(ctx, conn, s)) })
	running.Go(func() { end(l.keepDeciding(ctx, conn, s)) })
	running.Go(func() { l.work(ctx, s) })
	running.Go(func() { end(l.answer(ctx, conn, s)) })
	err = l.read(ctx, conn, s)
	if cause := context.Cause(ctx); cause != nil {
		err = cause
	}
	l.mu.Lock()
	linked = l.session != nil
	l.mu.Unlock()
	return linked, err
}

func (l *Link) dial(ctx context.Context, t *target, report string) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, l.limits.dial)
	defer cancel()
	header := http.Header{
		"Authorization":      {"Bearer " + t.key.text()},
		wire.HeaderVillageID: {l.config.VillageID},
		wire.HeaderReport:    {report},
		wire.HeaderProtocol:  {wire.Protocol},
	}
	// With the address an unknown key is a request to join. A village that leaves may not make one
	// by mistake, when the coordinator has ended the key already.
	if l.config.VillageAddress != "" && l.Membership().State != Leaving {
		header.Set(wire.HeaderAddress, l.config.VillageAddress)
	}
	conn, resp, err := websocket.Dial(ctx, t.address, &websocket.DialOptions{
		HTTPClient: l.client(),
		HTTPHeader: header,
		// Each ping makes us write an answer, so it counts like a frame. The reader calls this.
		OnPingReceived: func(ctx context.Context, _ []byte) bool { l.oneFrame(ctx); return true },
		OnPongReceived: func(ctx context.Context, _ []byte) { l.oneFrame(ctx) },
	})
	if err == nil {
		return conn, nil
	}
	if resp == nil || resp.StatusCode == http.StatusSwitchingProtocols {
		return nil, err
	}
	var r wire.Refusal
	body, _ := io.ReadAll(resp.Body)
	if json.Unmarshal(body, &r) == nil && r.Refused != "" {
		r = t.cleaned(r)
		f := &Failure{Refused: r.Refused, Message: r.Refused + ": " + r.Message}
		if r.Refused == wire.Waiting && codeShape.MatchString(r.Code) {
			f.code = r.Code
		}
		return nil, f
	}
	// Not the coordinator: a web server in front of it, or another address.
	return nil, fmt.Errorf("the address answers with HTTP status %d", resp.StatusCode)
}

func (l *Link) read(ctx context.Context, conn *websocket.Conn, s *session) error {
	for {
		_, frame, err := conn.Read(ctx)
		if err != nil {
			// Looked at here, because a writer can fail before the reader returns, and then his
			// error is the one that counts for the connection.
			var closed websocket.CloseError
			if errors.As(err, &closed) && closed.Reason == wire.Left {
				l.told(func(n *news) { n.left = true })
			}
			return err
		}
		l.oneFrame(ctx)
		var kind struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(frame, &kind); err != nil {
			return errors.New("the coordinator sent something that is not JSON")
		}
		switch kind.Type {
		case wire.TypeRoads:
			var list wire.Roads
			if err := json.Unmarshal(frame, &list); err != nil {
				return errors.New("the coordinator sent a list of roads that cannot be read")
			}
			l.setRoads(s, list)
		case wire.TypeVillages:
			var list wire.Villages
			if err := json.Unmarshal(frame, &list); err != nil {
				return errors.New("the coordinator sent a list of villages that cannot be read")
			}
			l.setVillages(s, l.goodVillages(list.Villages))
		case wire.TypeRequests:
			var list wire.Requests
			if err := json.Unmarshal(frame, &list); err != nil {
				return errors.New("the coordinator sent a list of requests that cannot be read")
			}
			l.setRequests(list.Requests)
		case wire.TypeDecided:
			var d wire.Decided
			if err := json.Unmarshal(frame, &d); err != nil {
				return errors.New("the coordinator sent an answer to a decision that cannot be read")
			}
			l.decided(s, d)
		case wire.TypeMessage:
			var m wire.Message
			if err := json.Unmarshal(frame, &m); err != nil {
				return errors.New("the coordinator sent a message that cannot be read")
			}
			l.take(s, message{size: len(frame), in: m}, l.handlers[m.Kind] != nil)
		case wire.TypeRefused:
			var r wire.Refused
			if err := json.Unmarshal(frame, &r); err != nil {
				return errors.New("the coordinator sent an answer that cannot be read")
			}
			l.update(func() { l.status.Refused++ })
			l.take(s, message{size: len(frame), in: r}, l.refused != nil)
		case wire.TypeQuestion:
			var q wire.Question
			if err := json.Unmarshal(frame, &q); err != nil {
				return errors.New("the coordinator sent a question that cannot be read")
			}
			s.asked(q)
		}
		// Any other type is from a newer coordinator, and not for this engine.
	}
}

// setRoads takes a new list. The first one makes the link complete.
func (l *Link) setRoads(s *session, list wire.Roads) {
	roads := l.goodRoads(list.Roads)
	if list.Insane != nil {
		insane := l.target.cleaned(*list.Insane) // Run waits for the end of this goroutine before it takes the target away
		list.Insane = &insane
	}
	first := false
	var before *wire.Refusal
	l.update(func() {
		if l.session == nil {
			now := time.Now().UTC()
			l.session, l.status.Linked, l.status.Since = s, true, &now
			l.code = ""
			first = true
		}
		l.status.Roads = roads
		before, l.status.Insane = l.status.Insane, list.Insane
	})
	if first {
		l.told(func(n *news) { *n = news{linked: true} })
		l.lines.printf("village link: connected to the coordinator, %d roads", len(roads))
	}
	switch now := list.Insane; {
	case now != nil && (before == nil || before.Refused != now.Refused):
		l.lines.printf("village link: the coordinator holds all roads shut: %q", now.Refused+": "+now.Message)
	case now == nil && before != nil:
		l.lines.printf("village link: the coordinator opens the roads again")
	}
	if l.config.OnRoads != nil {
		l.config.OnRoads(slices.Clone(roads), true)
	}
}

// take puts what came in into the queue of the worker, or drops it. It does not wait: the
// reader also answers the pings.
func (l *Link) take(s *session, m message, wanted bool) {
	l.update(func() {
		if _, is := m.in.(wire.Message); is {
			l.status.Received++
		}
		if !wanted {
			l.status.Dropped++
			return
		}
		l.status.Dropped += s.in.add(m, l.limits)
	})
	select {
	case s.came <- struct{}{}:
	default: // the worker is awake already
	}
}

// work calls the handlers, one message after the other, and only so many in a second.
func (l *Link) work(ctx context.Context, s *session) {
	for {
		l.mu.Lock()
		m, ok := s.in.next()
		l.mu.Unlock()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-s.came:
			}
			continue
		}
		wait := l.handled.Spend(1, l.limits.handleRate, l.limits.handleBurst, time.Now())
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		// With both ready, select takes one at random. After the end nothing more may be handled.
		if ctx.Err() != nil {
			return
		}
		switch in := m.in.(type) {
		case wire.Message:
			// The road may have been shut since it came in.
			if l.has(s, in.From, in.Session) {
				l.handlers[in.Kind](ctx, in)
			}
		case wire.Refused:
			l.refused(ctx, in)
		}
		l.mu.Lock()
		s.in.done(m)
		l.mu.Unlock()
	}
}

// has reports whether the road to a village is open in this session.
func (l *Link) has(s *session, villageID, roadSession string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.session == s && slices.ContainsFunc(l.status.Roads, func(r wire.Road) bool {
		return r.Open && r.VillageID == villageID && r.Session == roadSession
	})
}

func (l *Link) write(ctx context.Context, conn *websocket.Conn, s *session) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-s.out:
			timeout, cancel := context.WithTimeout(ctx, l.limits.write)
			err := conn.Write(timeout, websocket.MessageText, m.frame)
			cancel()
			if err != nil {
				return fmt.Errorf("the coordinator does not take a message: %w", err)
			}
			l.update(func() {
				s.outBytes -= m.size
				l.status.Sent++
			})
			wait := l.allowance.Spend(max(m.size, wire.MinCost), l.limits.rate, l.limits.burst, time.Now())
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
	}
}

// keepReporting sends a new report when it is another one than the last.
func (l *Link) keepReporting(ctx context.Context, conn *websocket.Conn, last string) error {
	ticker := time.NewTicker(l.limits.report)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		now := l.report()
		if now == last {
			continue
		}
		last = now
		timeout, cancel := context.WithTimeout(ctx, l.limits.write)
		// It may come between two messages of the writer, not into one.
		err := conn.Write(timeout, websocket.MessageText, []byte(`{"type":"`+wire.TypeReported+`","report":`+now+`}`))
		cancel()
		if err != nil {
			return fmt.Errorf("the coordinator does not take a report: %w", err)
		}
	}
}

// ping asks whether the coordinator is there. The answer waits behind all that was sent before,
// and the reader may be slowing that down. So anything that came in since the question is an
// answer too.
func (l *Link) ping(ctx context.Context, conn *websocket.Conn) error {
	ticker := time.NewTicker(l.limits.ping)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		asked := time.Now()
		timeout, cancel := context.WithTimeout(ctx, l.limits.pong)
		err := conn.Ping(timeout)
		cancel()
		if errors.Is(err, context.DeadlineExceeded) && l.arrived.since(asked) && ctx.Err() == nil {
			continue
		}
		if err != nil {
			return fmt.Errorf("the coordinator does not answer: %w", err)
		}
	}
}

// Send puts a message to another village into the queue, and returns its id. It never
// waits, so the world's goroutine may call it. body becomes JSON, on the caller's time. A
// nil Link is a village without a connection.
func (l *Link) Send(villageID, kind string, body any) (id string, err error) {
	return l.send(villageID, "", kind, wire.Random(8), body)
}

// SendIn is Send for one session of the road, and no later one.
func (l *Link) SendIn(villageID, session, kind string, body any) (id string, err error) {
	if session == "" {
		return "", ErrImpassable
	}
	return l.send(villageID, session, kind, wire.Random(8), body)
}

// Reply is Send for the answer to a message: it gets the id of that message. So the one who
// waits for it knows it, and the coordinator can see how long it took (LLM-1549). It goes out
// only in the session in which the message came.
func (l *Link) Reply(to wire.Message, kind string, body any) error {
	_, err := l.send(to.From, to.Session, kind, to.ID, body)
	return err
}

// send puts a message into the queue. only is the session in which it may go, or "" for any.
func (l *Link) send(villageID, only, kind, id string, body any) (string, error) {
	s, session := l.roadTo(villageID)
	if s == nil || only != "" && only != session {
		return "", ErrImpassable
	}
	data, err := wire.Encode(body)
	if err != nil {
		return "", err
	}
	frame, err := wire.Encode(wire.Send{Type: wire.TypeSend, To: villageID, Session: session, ID: id, Kind: kind, Body: data})
	if err != nil {
		return "", err
	}
	if len(frame) > wire.MaxFrame {
		return "", ErrTooBig
	}
	// The lock was free while the JSON was made, and the road may be another one now.
	l.mu.Lock()
	defer l.mu.Unlock()
	if s2, session2 := l.openRoad(villageID); s2 != s || session2 != session {
		return "", ErrImpassable
	}
	if s.outBytes+len(frame) > l.limits.queueBytes {
		return "", ErrQueueFull
	}
	select {
	case s.out <- message{size: len(frame), frame: frame}:
		s.outBytes += len(frame)
		return id, nil
	default:
		return "", ErrQueueFull
	}
}

func (l *Link) roadTo(villageID string) (*session, string) {
	if l == nil {
		return nil, ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.openRoad(villageID)
}

// openRoad is the connection and the session of the open road to a village. The connection
// is nil if there is none. It needs the lock.
func (l *Link) openRoad(villageID string) (*session, string) {
	for _, r := range l.status.Roads {
		if r.Open && r.VillageID == villageID {
			return l.session, r.Session
		}
	}
	return nil, ""
}
