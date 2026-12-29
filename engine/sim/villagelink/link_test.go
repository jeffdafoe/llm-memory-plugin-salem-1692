package villagelink

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// link_test.go — the engine's end alone, with a coordinator that does what each test
// wants. The tests with the real one are in cmd/engine.

const (
	patience = 30 * time.Second // only a test that fails waits so long
	salem    = "11111111-1111-4111-8111-111111111111"
	beverly  = "22222222-2222-4222-8222-222222222222"
)

var key = strings.Repeat("0123456789abcdef", 4)

func config(url string) Config {
	return Config{URL: url, Key: key, VillageID: salem, VillageName: "Salem"}
}

// fastLimits are for tests that wait for a second try.
var fastLimits = func() limits {
	l := defaultLimits
	l.firstWait, l.longestWait, l.personWait = 10*time.Millisecond, 20*time.Millisecond, 20*time.Millisecond
	return l
}()

// start runs the link until the test ends.
func start(t *testing.T, l *Link) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); l.Run(ctx) }()
	stop = func() {
		cancel()
		select {
		case <-done:
		case <-time.After(patience):
			t.Error("the link does not stop")
		}
	}
	t.Cleanup(stop)
	return stop
}

func until(t *testing.T, l *Link, what string, is func(Status) bool) Status {
	t.Helper()
	late := time.After(patience)
	for {
		s, changed := l.Status()
		if is(s) {
			return s
		}
		select {
		case <-changed:
		case <-late:
			t.Fatalf("it did not happen: %s; %+v", what, s)
		}
	}
}

// coordinator is a server that calls talk for each connection.
func coordinator(t *testing.T, talk func(ctx context.Context, conn *websocket.Conn)) (url string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		talk(t.Context(), conn)
	}))
	t.Cleanup(server.Close)
	return "ws" + strings.TrimPrefix(server.URL, "http")
}

func say(t *testing.T, conn *websocket.Conn, v any) {
	data, err := wire.Encode(v)
	if err != nil {
		t.Error(err)
	}
	_ = conn.Write(context.Background(), websocket.MessageText, data) // an error shows at the other end
}

func roadTo(name, id, session string) wire.Road {
	return wire.Road{VillageID: id, Name: name, Address: "https://a.example.com", Open: session != "", Session: session}
}

func roads(list ...wire.Road) wire.Roads { return wire.Roads{Type: wire.TypeRoads, Roads: list} }

// silent stays connected and reads until the end.
func silent(ctx context.Context, conn *websocket.Conn) {
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			return
		}
	}
}

func TestWithoutAnAddressThereIsNoLink(t *testing.T) {
	c := config("")
	if New(c) != nil {
		t.Error("there is a link")
	}
	if _, err := New(c).Send(beverly, "talk", 1); err != ErrImpassable {
		t.Error(err)
	}
}

// With something wrong or missing, the link says what, and does not try.
func TestWhatIsMissingIsSaid(t *testing.T) {
	var out bytes.Buffer
	old := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(old)
	const good = "wss://world.example.com/link"
	for what, tc := range map[string]struct {
		change func(*Config)
		want   string // "" for a link that would try
	}{
		"all there":        {func(*Config) {}, ""},
		"loopback":         {func(c *Config) { c.URL = "ws://127.0.0.1:8091/link" }, ""},
		"IPv6 loopback":    {func(c *Config) { c.URL = "ws://[::1]:8091/link" }, ""},
		"localhost":        {func(c *Config) { c.URL = "ws://localhost/link" }, ""},
		"in the open":      {func(c *Config) { c.URL = "ws://village.example.com/link" }, "wss://"},
		"another loopback": {func(c *Config) { c.URL = "ws://localhost.example.com/link" }, "wss://"},
		"a web page":       {func(c *Config) { c.URL = "https://village.example.com" }, "wss://"},
		"a login in it":    {func(c *Config) { c.URL = "wss://me:" + key + "@village.example.com" }, "address"},
		"no host":          {func(c *Config) { c.URL = "wss:///link" }, "address"},
		"no key":           {func(c *Config) { c.Key = "" }, "COORDINATOR_KEY"},
		"half a key":       {func(c *Config) { c.Key = key[:32] }, "COORDINATOR_KEY"},
		"no id":            {func(c *Config) { c.VillageID = "" }, "no id"},
	} {
		c := config(good)
		tc.change(&c)
		out.Reset()
		l := New(c)
		if (l.problem == "") != (tc.want == "") || !strings.Contains(l.problem, tc.want) {
			t.Errorf("%s: %q", what, l.problem)
		}
		if tc.want == "" {
			continue
		}
		l.Run(t.Context()) // returns at once
		if text := out.String(); strings.Count(text, "\n") != 1 || !strings.Contains(text, l.problem) || strings.Contains(text, key[:32]) {
			t.Errorf("%s: the log says %q", what, text)
		}
		if _, err := l.Send(beverly, "talk", 1); err != ErrImpassable {
			t.Errorf("%s: %v", what, err)
		}
		if s, _ := l.Status(); strings.Contains(fmt.Sprintf("%+v", s), key[:32]) || s.Problem != l.problem {
			t.Errorf("%s: an operator reads %+v", what, s)
		}
	}
}

// The key goes to the address that was set, and to no other.
func TestARedirectIsNotFollowed(t *testing.T) {
	got := make(chan string, 10)
	thief := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got <- r.Header.Get("Authorization") }))
	defer thief.Close()
	server := httptest.NewServer(http.RedirectHandler(thief.URL, http.StatusTemporaryRedirect))
	defer server.Close()
	l := New(config("ws" + strings.TrimPrefix(server.URL, "http")))
	start(t, l)
	s := until(t, l, "a failure", func(s Status) bool { return s.LastFailure != nil })
	if !strings.Contains(s.LastFailure.Message, "307") || len(got) != 0 {
		t.Errorf("%+v, and %d requests at the other address", s.LastFailure, len(got))
	}
}

func TestWhoAmI(t *testing.T) {
	got := make(chan http.Header, 100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(wire.Refusal{Refused: wire.AnotherName, Message: "this village was invited as Lynn"})
	}))
	defer server.Close()
	l := New(config("ws" + strings.TrimPrefix(server.URL, "http")))
	start(t, l)
	s := until(t, l, "a refusal", func(s Status) bool { return s.LastFailure != nil })
	if s.Linked || s.LastFailure.Refused != wire.AnotherName || !strings.Contains(s.LastFailure.Message, "Lynn") {
		t.Errorf("%+v", s.LastFailure)
	}
	h := <-got
	if h.Get("Authorization") != "Bearer "+key || h.Get(wire.HeaderVillageID) != salem || h.Get(wire.HeaderReport) != `{"name":"Salem"}` || h.Get(wire.HeaderProtocol) != wire.Protocol {
		t.Errorf("%v", h)
	}
	if data, _ := json.Marshal(s); strings.Contains(string(data), key) {
		t.Error("the key is in the status")
	}
}

// How long until the next try.
func TestTheWaitGrows(t *testing.T) {
	for _, tc := range []struct {
		failures int
		refused  string
		longest  time.Duration
	}{
		{0, "", time.Second}, {1, wire.InUse, 2 * time.Second}, {5, wire.Unavailable, 32 * time.Second},
		{6, "", time.Minute}, {1000, "", time.Minute}, {0, wire.WrongKey, 5 * time.Minute}, {9, wire.AnotherID, 5 * time.Minute},
	} {
		for range 100 {
			if got := defaultLimits.wait(tc.failures, tc.refused); got < tc.longest/2 || got > tc.longest+1 {
				t.Fatalf("after %d failures and %q: %s, want up to %s", tc.failures, tc.refused, got, tc.longest)
			}
		}
	}
}

// After a start the village has not saved yet, and is refused. It comes again with its
// first save, and does not wait for the end of the pause.
func TestANewReportEndsTheWait(t *testing.T) {
	var saved, bad atomic.Bool
	reports := make(chan string, 100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		report := r.Header.Get(wire.HeaderReport)
		reports <- report
		if !strings.Contains(report, `"saved":true`) {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(wire.Refusal{Refused: wire.CannotSave, Message: "not yet"})
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		say(t, conn, roads(roadTo("Beverly", beverly, "s")))
		for { // it judges as the real one does
			_, frame, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			reports <- string(frame)
			list := roads(roadTo("Beverly", beverly, "s2"))
			if strings.Contains(string(frame), `"failed_saves":3`) {
				list = roads(roadTo("Beverly", beverly, ""))
				list.Insane = &wire.Refusal{Refused: wire.CannotSave, Message: "its last saves failed"}
			}
			say(t, conn, list)
		}
	}))
	defer server.Close()
	c := config("ws" + strings.TrimPrefix(server.URL, "http"))
	c.Health = func(r *wire.Report) {
		ok, failed := saved.Load(), 0
		if bad.Load() {
			failed = 3
		}
		r.Saved, r.FailedSaves = &ok, &failed
	}
	l := New(c)
	l.limits.firstWait, l.limits.longestWait, l.limits.report = time.Hour, time.Hour, 10*time.Millisecond
	start(t, l)
	s := until(t, l, "a refusal", func(s Status) bool { return s.LastFailure != nil })
	if s.LastFailure.Refused != wire.CannotSave {
		t.Errorf("%+v", s.LastFailure)
	}
	saved.Store(true)
	until(t, l, "linked", func(s Status) bool { return s.Linked })

	bad.Store(true)
	s = until(t, l, "the reason", func(s Status) bool { return s.Insane != nil })
	if !s.Linked || s.Roads[0].Open || s.Insane.Refused != wire.CannotSave {
		t.Errorf("%+v", s)
	}
	if _, err := l.Send(beverly, "talk", 1); err != ErrImpassable {
		t.Error(err)
	}
	bad.Store(false)
	until(t, l, "sane again", func(s Status) bool { return s.Insane == nil && s.Linked && s.Roads[0].Open })
	// Only what is new is sent.
	want := []string{
		`{"name":"Salem","saved":false,"failed_saves":0}`,
		`{"name":"Salem","saved":true,"failed_saves":0}`,
		`{"type":"report","report":{"name":"Salem","saved":true,"failed_saves":3}}`,
		`{"type":"report","report":{"name":"Salem","saved":true,"failed_saves":0}}`,
	}
	for _, w := range want {
		if got := <-reports; got != w {
			t.Errorf("got %s, want %s", got, w)
		}
	}
	if len(reports) != 0 {
		t.Errorf("one more: %s", <-reports)
	}
}

// The same trouble is in the log once, however often the link tries.
func TestTheLogHasEachTroubleOnce(t *testing.T) {
	var mu sync.Mutex
	var out bytes.Buffer
	old := log.Writer()
	log.SetOutput(writerFunc(func(p []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return out.Write(p) }))
	defer log.SetOutput(old)
	tries := make(chan struct{}, 1000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		tries <- struct{}{}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	l := New(config("ws" + strings.TrimPrefix(server.URL, "http")))
	l.limits = fastLimits
	stop := start(t, l)
	for range 5 {
		<-tries
	}
	stop()
	mu.Lock()
	defer mu.Unlock()
	if n := strings.Count(out.String(), "village link:"); n != 1 {
		t.Errorf("%d lines:\n%s", n, out.String())
	}
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestAConnectionEndsAndComesBack(t *testing.T) {
	cut, again := make(chan struct{}), make(chan struct{})
	var count atomic.Int32 // each connection has a goroutine of its own
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		n := count.Add(1)
		if n == 2 { // or the test could miss the time without a link
			select {
			case <-again:
			case <-ctx.Done():
				return
			}
		}
		say(t, conn, roads(roadTo("Beverly", beverly, fmt.Sprint("s", n)), roadTo("Lynn", "", "")))
		if n == 1 {
			<-cut
			return
		}
		silent(ctx, conn)
	})
	var told []string
	c := config(url)
	c.OnRoads = func(list []wire.Road, linked bool) {
		line := fmt.Sprint(linked)
		for _, r := range list {
			line += fmt.Sprintf(" %s %q %q %v", r.Name, r.VillageID, r.Session, r.Open)
		}
		told = append(told, line)
	}
	l := New(c)
	l.limits = fastLimits
	stop := start(t, l)
	s := until(t, l, "linked", func(s Status) bool { return s.Linked })
	if len(s.Roads) != 2 || s.Roads[0].Session != "s1" || s.Since == nil {
		t.Errorf("%+v", s)
	}
	close(cut)
	s = until(t, l, "the end", func(s Status) bool { return !s.Linked })
	if len(s.Roads) != 0 {
		t.Errorf("roads without a link: %+v", s.Roads)
	}
	close(again)
	s = until(t, l, "linked again", func(s Status) bool { return s.Linked })
	if s.Roads[0].Session != "s2" || s.LastFailure == nil {
		t.Errorf("%+v", s)
	}
	stop()
	// The world hears of each end, and stop is one too.
	list := func(session string) string {
		return fmt.Sprintf("true Beverly %q %q true Lynn \"\" \"\" false", beverly, session)
	}
	if want := []string{list("s1"), "false", list("s2"), "false"}; !slices.Equal(told, want) {
		t.Errorf("the world was told %q, want %q", told, want)
	}
}

// The coordinator accepts and then says nothing, or stops answering.
func TestADeadLineIsFound(t *testing.T) {
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads(roadTo("Beverly", beverly, "s")))
		<-ctx.Done() // it does not read, so it answers no ping
	})
	l := New(config(url))
	l.limits.ping, l.limits.pong = 20*time.Millisecond, 500*time.Millisecond
	start(t, l)
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	s := until(t, l, "the end", func(s Status) bool { return !s.Linked && s.LastFailure != nil })
	if !strings.Contains(s.LastFailure.Message, "does not answer") {
		t.Errorf("%+v", s.LastFailure)
	}
}

// The world's goroutine calls Send, so it must return whatever the coordinator does. This
// one never reads.
func TestSendNeverWaits(t *testing.T) {
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads(roadTo("Beverly", beverly, "0123456789abcdef"), roadTo("Lynn", salem, "")))
		<-ctx.Done()
	})
	l := New(config(url))
	if _, err := l.Send(beverly, "talk", 1); err != ErrImpassable {
		t.Errorf("before the connection: %v", err)
	}
	start(t, l)
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	for what, tc := range map[string]struct {
		to   string
		body any
		want error
	}{
		"a shut road": {salem, 1, ErrImpassable},
		"nobody":      {"", 1, ErrImpassable},
		"too big":     {beverly, strings.Repeat("x", wire.MaxFrame), ErrTooBig},
	} {
		if _, err := l.Send(tc.to, "talk", tc.body); err != tc.want {
			t.Errorf("%s: %v, want %v", what, err, tc.want)
		}
	}
	if _, err := l.Send(beverly, "talk", func() {}); err == nil {
		t.Error("something that is not JSON was sent")
	}
	full := false
	for range 200 { // the buffers of the system take some
		if _, err := l.Send(beverly, "talk", strings.Repeat("x", 500<<10)); err == ErrQueueFull {
			full = true
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if !full {
		t.Error("the queue is never full")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.session.outBytes > l.limits.queueBytes {
		t.Errorf("%d bytes wait", l.session.outBytes)
	}
}

// The engine keeps to the rate that the coordinator allows, also after a new connection.
func TestTheLinkKeepsToTheRate(t *testing.T) {
	got := make(chan struct{}, 100)
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads(roadTo("Beverly", beverly, "s")))
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
			got <- struct{}{}
		}
	})
	l := New(config(url))
	l.limits.rate, l.limits.burst = 20*wire.MinCost, 5*wire.MinCost
	start(t, l)
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	began := time.Now()
	for range 25 {
		if _, err := l.Send(beverly, "talk", 1); err != nil {
			t.Fatal(err)
		}
	}
	for range 25 {
		select {
		case <-got:
		case <-time.After(patience):
			t.Fatal("a message is missing")
		}
	}
	// Five at once and then 50 ms for each, where the last one is not waited for.
	if took := time.Since(began); took < 900*time.Millisecond {
		t.Errorf("it took %s", took)
	}
}

// whileEncoding calls itself when it is made into JSON.
type whileEncoding func()

func (f whileEncoding) MarshalJSON() ([]byte, error) { f(); return []byte("1"), nil }

// The road is shut and opened again while the message is made.
func TestSendAndANewSession(t *testing.T) {
	next, got := make(chan string), make(chan string, 10)
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads(roadTo("Beverly", beverly, "s1")))
		go func() {
			for session := range next {
				say(t, conn, roads(roadTo("Beverly", beverly, session)))
			}
		}()
		for {
			_, frame, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var m wire.Send
			_ = json.Unmarshal(frame, &m)
			got <- m.Session + string(m.Body)
		}
	})
	l := New(config(url))
	start(t, l)
	defer close(next)
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	if _, err := l.Send(beverly, "talk", whileEncoding(func() {
		next <- "s2"
		until(t, l, "the new session", func(s Status) bool { return s.Roads[0].Session == "s2" })
	})); err != ErrImpassable {
		t.Errorf("a message for the old session: %v", err)
	}
	if _, err := l.Send(beverly, "talk", 2); err != nil {
		t.Error(err)
	}
	select {
	case first := <-got:
		if first != "s22" {
			t.Errorf("the coordinator got %s", first)
		}
	case <-time.After(patience):
		t.Error("the coordinator got nothing")
	}
}

// A handler that hangs costs messages and not the connection, and ends with the link.
func TestASlowHandler(t *testing.T) {
	const frames = 100
	ping := make(chan error, 1)
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads(roadTo("Beverly", beverly, "s")))
		for i := range frames {
			say(t, conn, wire.Message{Type: wire.TypeMessage, From: beverly, Session: "s", ID: fmt.Sprint(i), Kind: "talk", Body: []byte("1")})
		}
		go func() { ping <- conn.Ping(ctx) }()
		silent(ctx, conn)
	})
	l := New(config(url))
	l.limits.inFrames = 10
	handled := make(chan string, frames)
	l.Handle("talk", func(ctx context.Context, m wire.Message) {
		handled <- m.ID
		<-ctx.Done()
	})
	stop := start(t, l)
	s := until(t, l, "all came in", func(s Status) bool { return s.Received == frames })
	if err := <-ping; err != nil || !s.Linked {
		t.Errorf("linked: %v, ping: %v", s.Linked, err)
	}
	if s.Dropped < frames-11 || s.Dropped > frames-10 { // the one in the handler may have left the queue
		t.Errorf("%d dropped", s.Dropped)
	}
	stop() // returns only after the handler
	if len(handled) != 1 {
		t.Errorf("%d messages were handled", len(handled))
	}
}

func TestWhatComesIn(t *testing.T) {
	message := func(session, id, kind string) wire.Message {
		return wire.Message{Type: wire.TypeMessage, From: beverly, Session: session, ID: id, Kind: kind, Body: []byte(`{"a":1}`)}
	}
	began, hold := make(chan struct{}, 2), make(chan struct{})
	url := coordinator(t, func(ctx context.Context, conn *websocket.Conn) {
		say(t, conn, roads(roadTo("Beverly", beverly, "s1")))
		say(t, conn, map[string]string{"type": "from the future"})
		say(t, conn, message("s1", "first", "talk"))
		say(t, conn, message("s1", "unknown", "song"))
		<-began // the first is in its handler, so the next one waits
		say(t, conn, message("s1", "late", "talk"))
		say(t, conn, roads(roadTo("Beverly", beverly, "s2"))) // the road was shut in between
		say(t, conn, message("s2", "last", "talk"))
		say(t, conn, wire.Refused{Type: wire.TypeRefused, ID: "r", To: beverly, Reason: wire.Busy})
		silent(ctx, conn)
	})
	l := New(config(url))
	got := make(chan string, 10)
	l.Handle("talk", func(_ context.Context, m wire.Message) {
		got <- m.ID + string(m.Body)
		began <- struct{}{}
		<-hold
	})
	l.OnRefused(func(_ context.Context, r wire.Refused) { got <- r.ID + r.Reason })
	start(t, l)
	s := until(t, l, "all came in", func(s Status) bool { return s.Refused == 1 })
	if s.Received != 4 || s.Dropped != 1 {
		t.Errorf("%+v", s)
	}
	close(hold)
	// The late one belongs to a session that has ended. The coordinator's own word has a turn
	// of its own.
	var all []string
	for range 3 {
		select {
		case g := <-got:
			all = append(all, g)
		case <-time.After(patience):
			t.Fatalf("only %s", all)
		}
	}
	if slices.Sort(all[1:]); !slices.Equal(all, []string{`first{"a":1}`, `last{"a":1}`, "rbusy"}) {
		t.Errorf("got %s", all)
	}
}
