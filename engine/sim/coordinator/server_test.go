package coordinator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// server_test.go — the running service, and villages that are only a WebSocket. The tests
// with two real engines are in cmd/engine.

// patience is how long a test waits for something that must happen. It is long because it
// only ends a test that fails.
const patience = 30 * time.Second

type service struct {
	*Server
	t    *testing.T
	url  string
	keys map[string]string
	// paints has, by the name of a village, its func(wire.Question) string: what follows the id
	// in its answer to the question for its map. Without it, it does not answer that one.
	paints sync.Map
	stop   func() // ends the service and waits for it
}

// startService runs a coordinator with Salem, Beverly and Lynn, and roads from Salem to
// the other two.
func startService(t *testing.T, change func(*limits)) *service {
	t.Helper()
	s := newService(t)
	if change != nil {
		change(&s.hub.limits)
	}
	s.serve("127.0.0.1:0")
	return s
}

// newService is startService before the start.
func newService(t *testing.T) *service {
	t.Helper()
	s := &service{t: t, Server: NewServer(newStore(t)), keys: map[string]string{}}
	for _, name := range []string{"Salem", "Beverly", "Lynn"} {
		s.keys[name] = invite(t, s.store, name)
	}
	for _, name := range []string{"Beverly", "Lynn"} {
		if _, err := s.store.JoinRoad(t.Context(), "Salem", name); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s *service) serve(address string) {
	s.t.Helper()
	listener, err := net.Listen("tcp", address)
	if err != nil {
		s.t.Fatal(err)
	}
	s.url = "ws://" + listener.Addr().String() + "/link"
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, listener) }()
	s.stop = sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			s.t.Error(err)
		}
	})
	s.t.Cleanup(func() { s.stop() })
	s.eventually("the service reads its database", func() bool {
		s.hub.mu.Lock()
		defer s.hub.mu.Unlock()
		return s.hub.ready
	})
}

func (s *service) eventually(what string, is func() bool) {
	s.t.Helper()
	for end := time.Now().Add(patience); !is(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			s.t.Fatalf("it did not happen: %s", what)
		}
	}
}

// change runs a command as the program does, and waits for the service.
func (s *service) change(f func() (string, error)) {
	s.t.Helper()
	if live, err := s.store.Confirm(s.t.Context(), patience, f); err != nil || !live {
		s.t.Fatal(live, err)
	}
}

func (s *service) part(a, b string) {
	s.t.Helper()
	s.change(func() (string, error) { return s.store.PartRoad(s.t.Context(), a, b) })
}

func (s *service) join(a, b string) {
	s.t.Helper()
	s.change(func() (string, error) { return s.store.JoinRoad(s.t.Context(), a, b) })
}

func (s *service) header(name, id string) http.Header {
	return http.Header{
		"Authorization":      {"Bearer " + s.keys[name]},
		wire.HeaderVillageID: {id},
		wire.HeaderReport:    {fmt.Sprintf(`{"name":%q}`, name)},
		wire.HeaderProtocol:  {wire.Protocol},
	}
}

// dial returns the reason when it is refused.
func (s *service) dial(h http.Header) (*websocket.Conn, string) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), patience)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, s.url, &websocket.DialOptions{HTTPHeader: h})
	if err == nil {
		conn.SetReadLimit(wire.MaxDelivered)
		s.t.Cleanup(func() { conn.CloseNow() })
		return conn, ""
	}
	if resp == nil {
		s.t.Fatal(err)
	}
	var r wire.Refusal
	body, _ := io.ReadAll(resp.Body)
	if json.Unmarshal(body, &r) != nil || r.Message == "" || statusFor(r.Refused) != resp.StatusCode {
		s.t.Errorf("status %d with %s", resp.StatusCode, body)
	}
	return nil, r.Refused
}

var ids = map[string]string{"Salem": salemID, "Beverly": beverlyID, "Lynn": lynnID}

// fakeVillage is a connected village that reads all it gets.
type fakeVillage struct {
	*websocket.Conn
	t      *testing.T
	name   string
	in     chan any // wire.Roads, wire.Message, wire.Refused; closed at the end
	over   error    // why the connection has ended. To be read after in is closed
	roads  map[string]wire.Road
	insane *wire.Refusal
	n      int
	// says is its answer to who is traveling, as JSON. Without it, it does not answer. The
	// questions that it got are in asks, if a test wants to answer them itself.
	says atomic.Pointer[string]
	asks chan wire.Question
	// list is the last list of the villages.
	list atomic.Pointer[wire.Villages]
	// requests is the last list of the requests, and decided the answers to its decisions.
	requests atomic.Pointer[wire.Requests]
	lists    atomic.Int32 // how many of them came
	decided  chan wire.Decided
}

func (s *service) connect(name string) *fakeVillage {
	s.t.Helper()
	conn, refused := s.dial(s.header(name, ids[name]))
	if refused != "" {
		s.t.Fatalf("%s was refused: %s", name, refused)
	}
	v := &fakeVillage{Conn: conn, t: s.t, name: name, in: make(chan any, 1000), asks: make(chan wire.Question, 1000), decided: make(chan wire.Decided, 1000)}
	go func() {
		defer close(v.in)
		for {
			_, frame, err := conn.Read(context.Background())
			if err != nil {
				v.over = err
				return
			}
			var kind struct{ Type string }
			_ = json.Unmarshal(frame, &kind)
			switch kind.Type {
			case wire.TypeRoads:
				v.in <- decode[wire.Roads](s.t, frame)
			case wire.TypeMessage:
				v.in <- decode[wire.Message](s.t, frame)
			case wire.TypeRefused:
				v.in <- decode[wire.Refused](s.t, frame)
			case wire.TypeVillages:
				list := decode[wire.Villages](s.t, frame)
				v.list.Store(&list)
			case wire.TypeRequests:
				list := decode[wire.Requests](s.t, frame)
				v.requests.Store(&list)
				v.lists.Add(1)
			case wire.TypeDecided:
				v.decided <- decode[wire.Decided](s.t, frame)
			case wire.TypeQuestion:
				q := decode[wire.Question](s.t, frame)
				if q.Question == wire.AskMap {
					if paint, ok := s.paints.Load(name); ok {
						_ = v.write(`{"type":"answer","id":"` + q.ID + `",` + paint.(func(wire.Question) string)(q) + `}`)
					}
					continue
				}
				v.asks <- q // first, so that who has the answer finds the question here
				if says := v.says.Load(); says != nil {
					_ = v.write(answerTo(q.ID, *says))
				}
			default:
				s.t.Errorf("%s got %s", name, frame)
			}
		}
	}()
	if _, first := v.next().(wire.Roads); !first {
		s.t.Errorf("the first frame for %s is not its roads", name)
	}
	return v
}

func decode[T any](t *testing.T, frame []byte) T {
	var v T
	if err := json.Unmarshal(frame, &v); err != nil {
		t.Error(err)
	}
	return v
}

// next is the next frame, or nil when the connection has ended.
func (v *fakeVillage) next() any {
	v.t.Helper()
	select {
	case got := <-v.in:
		if list, ok := got.(wire.Roads); ok {
			v.roads, v.insane = map[string]wire.Road{}, list.Insane
			for _, r := range list.Roads {
				v.roads[r.Name] = r
			}
		}
		return got
	case <-time.After(patience):
		v.t.Fatalf("%s got nothing", v.name)
		return nil
	}
}

// until reads until a road is as it should be.
func (v *fakeVillage) until(what string, is func() bool) {
	v.t.Helper()
	for !is() {
		if v.next() == nil {
			v.t.Fatalf("%s lost its connection before: %s", v.name, what)
		}
	}
}

func (v *fakeVillage) untilOpen(name string) {
	v.t.Helper()
	v.until(name+" is open", func() bool { return v.roads[name].Open })
}

func (v *fakeVillage) untilShut(name string) {
	v.t.Helper()
	v.until(name+" is impassable", func() bool { return !v.roads[name].Open })
}

// ended reads until the connection is gone.
func (v *fakeVillage) ended() {
	v.t.Helper()
	for v.next() != nil {
	}
}

func (v *fakeVillage) write(frame string) error {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	return v.Write(ctx, websocket.MessageText, []byte(frame))
}

// send sends a message with a JSON body over a road, and returns its id.
func (v *fakeVillage) send(road wire.Road, body string) string {
	v.t.Helper()
	v.n++
	id := fmt.Sprintf("%s-%d", v.name, v.n)
	if err := v.write(frameTo(road, id, body)); err != nil {
		v.t.Fatal(err)
	}
	return id
}

func answerTo(id, answer string) string {
	return fmt.Sprintf(`{"type":"answer","id":%q,"answer":%s}`, id, answer)
}

func frameTo(road wire.Road, id, body string) string {
	return fmt.Sprintf(`{"type":"send","to":%q,"session":%q,"id":%q,"kind":"talk","body":%s}`, road.VillageID, road.Session, id, body)
}

// getsMessage reads past the roads.
func (v *fakeVillage) getsMessage() wire.Message {
	v.t.Helper()
	for {
		switch got := v.next().(type) {
		case wire.Roads:
		case wire.Message:
			return got
		default:
			v.t.Fatalf("%s got %+v and not a message", v.name, got)
		}
	}
}

func (v *fakeVillage) getsRefusal(id, reason string) {
	v.t.Helper()
	for {
		switch got := v.next().(type) {
		case wire.Roads:
		case wire.Refused:
			if got.ID != id || got.Reason != reason {
				v.t.Errorf("%s got %+v, want %s for %s", v.name, got, reason, id)
			}
			return
		default:
			v.t.Fatalf("%s got %+v and not a refusal", v.name, got)
		}
	}
}

func TestWhoGetsNoConnection(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem := s.connect("Salem")
	s.change(func() (string, error) { return s.store.Revoke(t.Context(), "Lynn") })
	with := func(name, id, header, value string) http.Header {
		h := s.header(name, id)
		h.Set(header, value)
		return h
	}
	for what, tc := range map[string]struct {
		header http.Header
		want   string
	}{
		"no key":                 {http.Header{}, wire.WrongKey},
		"an unknown key":         {with("Beverly", beverlyID, "Authorization", "Bearer "+wire.NewKey()), wire.WrongKey},
		"a key without Bearer":   {with("Beverly", beverlyID, "Authorization", "Basic "+s.keys["Beverly"]), wire.WrongKey},
		"a revoked key":          {s.header("Lynn", lynnID), wire.WrongKey},
		"another version":        {with("Beverly", beverlyID, wire.HeaderProtocol, "2"), wire.Version},
		"no id":                  {with("Beverly", beverlyID, wire.HeaderVillageID, ""), wire.BadRequest},
		"another name":           {with("Beverly", beverlyID, wire.HeaderReport, `{"name":"Rowley"}`), wire.AnotherName},
		"a neighbor's name":      {with("Beverly", beverlyID, wire.HeaderReport, `{"name":"Salem"}`), wire.NameTaken},
		"no report":              {with("Beverly", beverlyID, wire.HeaderReport, ""), wire.BadRequest},
		"the id of a neighbor":   {s.header("Beverly", salemID), wire.AnotherID},
		"another id than before": {s.header("Salem", lynnID), wire.AnotherID},
		"Salem without its key":  {with("Salem", salemID, "Authorization", "Bearer "+wire.NewKey()), wire.WrongKey},
	} {
		if _, got := s.dial(tc.header); got != tc.want {
			t.Errorf("%s: %q, want %q", what, got, tc.want)
		}
	}
	// Nothing of this kept Beverly out, and nobody has pushed Salem out.
	s.connect("Beverly")
	salem.untilOpen("Beverly")
}

func TestAMessageArrives(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem := s.connect("Salem")
	if r := salem.roads["Beverly"]; r != (wire.Road{Name: "Beverly", Address: "https://beverly.example.com"}) || len(salem.roads) != 2 {
		t.Errorf("roads before anybody came: %+v", salem.roads)
	}
	beverly := s.connect("Beverly")
	beverly.untilOpen("Salem")
	salem.untilOpen("Beverly")
	if a, b := salem.roads["Beverly"], beverly.roads["Salem"]; a.Session != b.Session || a.VillageID != beverlyID || b.VillageID != salemID || len(beverly.roads) != 1 {
		t.Errorf("the two ends of the road: %+v, %+v", a, b)
	}
	id := salem.send(salem.roads["Beverly"], `{"say": "Good day <you> & \u00e9"}`)
	got := beverly.getsMessage()
	if got.From != salemID || got.ID != id || got.Kind != "talk" || got.Session != beverly.roads["Salem"].Session || string(got.Body) != `{"say":"Good day <you> & \u00e9"}` {
		t.Errorf("got %+v with %s", got, got.Body)
	}
	for i := range 50 { // in their order
		salem.send(salem.roads["Beverly"], fmt.Sprint(i))
	}
	for i := range 50 {
		if got := beverly.getsMessage(); string(got.Body) != fmt.Sprint(i) {
			t.Fatalf("message %d is %s", i, got.Body)
		}
	}
}

// The largest frame, all of characters that JSON may write longer, still fits the receiver.
func TestTheLargestMessageArrives(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	beverly, salem := s.connect("Beverly"), s.connect("Salem")
	salem.untilOpen("Beverly")
	room := wire.MaxFrame - len(frameTo(salem.roads["Beverly"], "Salem-1", `""`))
	salem.send(salem.roads["Beverly"], `"`+strings.Repeat("<", room)+`"`)
	if got := beverly.getsMessage(); len(got.Body) != room+2 {
		t.Errorf("%d bytes, want %d", len(got.Body), room+2)
	}
	// One byte more costs the sender its connection, and nobody else.
	_ = salem.write(frameTo(salem.roads["Beverly"], "Salem-2", `"`+strings.Repeat("<", room+1)+`"`))
	salem.ended()
	beverly.untilShut("Salem")
	s.connect("Salem")
	beverly.untilOpen("Salem")
}

func TestAnImpassableRoadIsRefusedAtOnce(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem, beverly, lynn := s.connect("Salem"), s.connect("Beverly"), s.connect("Lynn")
	salem.untilOpen("Beverly")
	salem.untilOpen("Lynn")
	beverly.untilOpen("Salem")
	road := beverly.roads["Salem"]
	for _, r := range []wire.Road{
		{VillageID: lynnID, Session: road.Session},                                 // connected, but no road from Beverly
		{VillageID: lynnID, Session: salem.roads["Lynn"].Session},                  // a road of others
		{VillageID: beverlyID, Session: road.Session},                              // itself
		{VillageID: "44444444-4444-4444-8444-444444444444", Session: road.Session}, // nobody
		{VillageID: salemID, Session: "0123456789abcdef"},                          // another session
	} {
		beverly.getsRefusal(beverly.send(r, `1`), wire.Impassable)
	}
	salem.send(salem.roads["Lynn"], `"first"`)
	if got := lynn.getsMessage(); string(got.Body) != `"first"` {
		t.Errorf("Lynn got %s", got.Body)
	}
	lynn.CloseNow()
	salem.untilShut("Lynn")
	salem.getsRefusal(salem.send(wire.Road{VillageID: lynnID, Session: "0123456789abcdef"}, `1`), wire.Impassable)
	// Nobody got any of these, and the road that is open still is.
	beverly.send(road, `"last"`)
	if got := salem.getsMessage(); string(got.Body) != `"last"` {
		t.Errorf("Salem got %s", got.Body)
	}
}

// What a village may not send ends its connection.
func TestABadFrameEndsTheConnection(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	beverly := s.connect("Beverly")
	good := frameTo(wire.Road{VillageID: beverlyID, Session: "0123456789abcdef"}, "a", `1`)
	for what, frame := range map[string]string{
		"no JSON":         `hello`,
		"two values":      good + good,
		"a sender":        strings.Replace(good, `{`, `{"from":"`+lynnID+`",`, 1),
		"another type":    strings.Replace(good, `"send"`, `"roads"`, 1),
		"no receiver":     strings.Replace(good, beverlyID, "", 1),
		"no session":      strings.Replace(good, "0123456789abcdef", "", 1),
		"a long id":       strings.Replace(good, `"a"`, `"`+strings.Repeat("a", 65)+`"`, 1),
		"a break in kind": strings.Replace(good, `talk`, `talk\n`, 1),
		"no body":         strings.Replace(good, `,"body":1`, ``, 1),
		"bytes":           strings.Replace(good, `1}`, "\"\xff\"}", 1),
	} {
		salem := s.connect("Salem")
		salem.untilOpen("Beverly")
		beverly.untilOpen("Salem") // before the end, or she may get only the last list
		if err := salem.write(frame); err != nil {
			t.Error(err)
		}
		salem.ended()
		beverly.untilShut("Salem")
		if t.Failed() {
			t.Fatal(what)
		}
	}
}

// Rows D3 to D5 and O8, O9: a village goes and comes back.
func TestTheRoadIsShutWhileAVillageIsAway(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem, beverly := s.connect("Salem"), s.connect("Beverly")
	salem.untilOpen("Beverly")
	first := salem.roads["Beverly"]
	beverly.CloseNow() // as a crash does
	salem.untilShut("Beverly")
	if r := salem.roads["Beverly"]; r.Session != "" || r.VillageID != beverlyID {
		t.Errorf("the impassable road: %+v", r)
	}
	beverly = s.connect("Beverly")
	salem.untilOpen("Beverly")
	if salem.roads["Beverly"].Session == first.Session {
		t.Error("the session did not change")
	}
	salem.getsRefusal(salem.send(first, `"old"`), wire.Impassable)
	salem.send(salem.roads["Beverly"], `"new"`)
	if got := beverly.getsMessage(); string(got.Body) != `"new"` {
		t.Errorf("got %s", got.Body)
	}
}

// Row D7: the coordinator goes and comes back.
func TestTheServiceStartsAgain(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem, beverly := s.connect("Salem"), s.connect("Beverly")
	salem.untilOpen("Beverly")
	s.stop()
	salem.ended()
	beverly.ended()
	s.Server = NewServer(s.store)
	s.serve("127.0.0.1:0")
	salem, _ = s.connect("Salem"), s.connect("Beverly")
	salem.untilOpen("Beverly")
}

// Rows O5, O7 and O10: the commands work on what is connected.
func TestCommandsWorkOnLiveConnections(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem, beverly, lynn := s.connect("Salem"), s.connect("Beverly"), s.connect("Lynn")
	salem.untilOpen("Beverly")
	salem.untilOpen("Lynn")
	toLynn := salem.roads["Lynn"]

	// Parted and joined at once: the list may never say "impassable", but the session is new.
	old := salem.roads["Beverly"]
	s.part("Salem", "Beverly")
	s.join("Salem", "Beverly")
	salem.until("a new session", func() bool { r := salem.roads["Beverly"]; return r.Open && r.Session != old.Session })
	salem.getsRefusal(salem.send(old, `1`), wire.Impassable)

	s.change(func() (string, error) {
		return s.store.SetAddress(t.Context(), "Beverly", "https://new.example.com")
	})
	salem.until("the new address", func() bool { return salem.roads["Beverly"].Address == "https://new.example.com" })

	s.change(func() (string, error) { return s.store.Revoke(t.Context(), "Beverly") })
	beverly.ended()
	salem.untilShut("Beverly")
	if _, got := s.dial(s.header("Beverly", beverlyID)); got != wire.WrongKey {
		t.Errorf("the revoked key: %q", got)
	}
	s.change(func() (stamp string, err error) {
		s.keys["Beverly"], stamp, err = s.store.Rekey(t.Context(), "Beverly")
		return stamp, err
	})
	beverly = s.connect("Beverly")
	salem.untilOpen("Beverly")
	s.change(func() (string, error) { _, stamp, err := s.store.Rekey(t.Context(), "Beverly"); return stamp, err })
	beverly.ended()

	// None of it touched the others.
	if salem.roads["Lynn"] != toLynn {
		t.Errorf("the road to Lynn: %+v, before %+v", salem.roads["Lynn"], toLynn)
	}
	salem.send(toLynn, `"still"`)
	if got := lynn.getsMessage(); string(got.Body) != `"still"` {
		t.Errorf("Lynn got %s", got.Body)
	}
}

// Row O4: the key is revoked after it was checked, and before there is a connection.
func TestARevocationDuringTheLogin(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	s.connect("Beverly").CloseNow() // its id is stored
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		in, refusal := s.check(r)
		if refusal != nil {
			t.Errorf("%+v", refusal)
			return
		}
		if live, err := s.store.Confirm(r.Context(), patience, func() (string, error) { return s.store.Revoke(r.Context(), "Beverly") }); err != nil || !live {
			t.Error(live, err)
		}
		if l, _ := s.Server.connect(w, r, in); l != nil {
			t.Error("the revoked key has a connection")
		}
	}))
	defer slow.Close()
	s.url = "ws" + strings.TrimPrefix(slow.URL, "http")
	conn, refused := s.dial(s.header("Beverly", beverlyID))
	if refused != "" {
		t.Fatal(refused)
	}
	ctx, cancel := context.WithTimeout(t.Context(), patience)
	defer cancel()
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Errorf("the connection ends with %v", err)
	}
}

// Row R3: the backup is put back while the service runs.
func TestARestoreUnderTheRunningServiceEndsAllConnections(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem := s.connect("Salem")
	restoreFromBefore(t, s.store, func() {
		s.change(func() (string, error) { return s.store.Revoke(t.Context(), "Lynn") })
	})
	if _, err := s.store.JoinRoad(t.Context(), "Beverly", "Lynn"); err != nil { // any command
		t.Fatal(err)
	}
	salem.ended()
	for _, name := range []string{"Salem", "Beverly", "Lynn"} {
		if _, got := s.dial(s.header(name, ids[name])); got != wire.WrongKey {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// Rows O1, O3 and R6: a copy of a village on a second server.
func TestACopyIsRefusedWhileTheFirstAnswers(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem := s.connect("Salem")
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if _, got := s.dial(s.header("Salem", salemID)); got != wire.InUse {
				t.Errorf("a copy: %q", got)
			}
		})
	}
	wg.Wait()
	s.connect("Beverly")
	salem.untilOpen("Beverly") // the first one is still there

	// Somebody who connects and says nothing does not hold up the end of the service.
	silent, err := net.Dial("tcp", strings.TrimSuffix(strings.TrimPrefix(s.url, "ws://"), "/link"))
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	s.stop()
}

// Row O2: the coordinator still holds a connection that is dead. This one is only silent:
// nobody reads it, so it answers no ping.
func TestADeadConnectionGivesWay(t *testing.T) {
	t.Parallel()
	s := startService(t, func(l *limits) { l.probe, l.ping = 100*time.Millisecond, time.Hour })
	beverly := s.connect("Beverly")
	if _, refused := s.dial(s.header("Salem", salemID)); refused != "" {
		t.Fatal(refused)
	}
	beverly.untilOpen("Salem")
	first := beverly.roads["Salem"]
	s.hub.mu.Lock()
	held := s.hub.ready && s.hub.roads != nil
	for _, v := range s.hub.villages {
		held = held && (v.Name != "Salem" || v.link != nil)
	}
	s.hub.mu.Unlock()
	if !held {
		t.Fatal("the dead connection is not held")
	}
	salem := s.connect("Salem")
	salem.untilOpen("Beverly")
	beverly.until("a new session", func() bool { r := beverly.roads["Salem"]; return r.Open && r.Session != first.Session })
}

// The same village comes twice at the same moment, and then again before anything else has
// happened with its new connection. The service is held at each of these places.
func TestALoginKeepsOthersOutOnlyUntilItIsConnected(t *testing.T) {
	t.Parallel()
	s := startService(t, func(l *limits) { l.probe, l.ping = 100*time.Millisecond, time.Hour })
	if _, refused := s.dial(s.header("Salem", salemID)); refused != "" { // dead: nobody reads it
		t.Fatal(refused)
	}
	s.eventually("the first login is over", func() bool {
		s.hub.mu.Lock()
		defer s.hub.mu.Unlock()
		for _, v := range s.hub.villages {
			if v.Name == "Salem" {
				return v.link != nil && !v.deciding
			}
		}
		return false
	})
	done := make(chan struct{})
	held := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		in, refusal := s.check(r)
		if refusal != nil {
			t.Errorf("%+v", refusal)
			return
		}
		if _, got := s.dial(s.header("Salem", salemID)); got != wire.InUse {
			t.Errorf("a second one while the first is looked at: %q", got)
		}
		l, refusal := s.Server.connect(w, r, in)
		if l == nil {
			t.Errorf("the dead connection did not give way: %+v", refusal)
			return
		}
		// Nobody reads this connection either, so it is as dead as the one before.
		if _, got := s.dial(s.header("Salem", salemID)); got != "" {
			t.Errorf("it is connected, and the next one is refused: %q", got)
		}
	}))
	defer held.Close()
	conn, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(held.URL, "http"), &websocket.DialOptions{HTTPHeader: s.header("Salem", salemID)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	<-done
}

// A good login that is no WebSocket gets no connection, and does not keep the village out.
func TestALoginWithoutAWebSocket(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http"+strings.TrimPrefix(s.url, "ws"), nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header = s.header("Salem", salemID)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("status %d", resp.StatusCode)
	}
	s.connect("Salem")
}

// Row D8: the line is cut, and nobody comes again.
func TestADeadConnectionIsFoundByItsPing(t *testing.T) {
	t.Parallel()
	s := startService(t, func(l *limits) { l.ping, l.pong = 50*time.Millisecond, 2*time.Second })
	beverly := s.connect("Beverly")
	if _, refused := s.dial(s.header("Salem", salemID)); refused != "" {
		t.Fatal(refused)
	}
	beverly.untilOpen("Salem")
	beverly.untilShut("Salem")
}

// Row D9 and O6: PostgreSQL goes away and comes back.
func TestWithoutTheDatabase(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem, lynn := s.connect("Salem"), s.connect("Lynn")
	salem.untilOpen("Lynn")
	name := s.store.pool.Config().ConnConfig.Database
	allow := func(yes bool) {
		pgtest.Exec(t, pgtest.Address(t, "postgres"), fmt.Sprintf(`ALTER DATABASE %s ALLOW_CONNECTIONS %v`, name, yes))
		pgtest.Exec(t, pgtest.Address(t, "postgres"), fmt.Sprintf(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '%s'`, name))
	}
	allow(false)
	salem.send(salem.roads["Lynn"], `"still"`)
	if got := lynn.getsMessage(); string(got.Body) != `"still"` {
		t.Errorf("Lynn got %s", got.Body)
	}
	lynn.CloseNow()
	salem.untilShut("Lynn")
	s.connect("Lynn") // which is known
	salem.untilOpen("Lynn")
	if _, got := s.dial(s.header("Beverly", beverlyID)); got != wire.Unavailable {
		t.Errorf("a first connection without the database: %q", got)
	}
	allow(true)
	s.store.pool.Reset()                                           // a command is a new program, without the connections that were cut
	if _, err := s.store.Revoke(t.Context(), "Lynn"); err != nil { // perhaps while nobody listens
		t.Fatal(err)
	}
	s.eventually("the service has the change", func() bool {
		_, got := s.dial(s.header("Lynn", lynnID))
		return got == wire.WrongKey
	})
	s.connect("Beverly")
}

// The service stops serving when it cannot read the stamp, and comes back.
func TestWithoutTheStampFile(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem := s.connect("Salem")
	file := filepath.Join(s.store.stateDir, stampFileName)
	// With the lock, so that the service does not read it just now.
	if err := s.store.locked(t.Context(), func(pgx.Tx, string) error {
		return errors.Join(os.Rename(file, file+"-away"), os.Mkdir(file, 0o700)) // a directory cannot be read as a file
	}); err != nil {
		t.Fatal(err)
	}
	pgtest.Exec(t, s.store.pool.Config().ConnString(), `SELECT pg_notify('`+changedChannel+`', '')`) // the service looks
	salem.ended()
	if _, got := s.dial(s.header("Salem", salemID)); got != wire.Unavailable {
		t.Errorf("a connection meanwhile: %q", got)
	}
	s.eventually("the file is back", func() bool { // the service tries to read it each second
		_ = os.Remove(file)
		return os.Rename(file+"-away", file) == nil
	})
	s.eventually("the service reads it again", func() bool {
		_, refused := s.dial(s.header("Salem", salemID))
		return refused == ""
	})
}

// Nothing secret and nothing that was said is in the log.
func TestTheLogHasNoKeyAndNoMessage(t *testing.T) {
	var out syncBuffer
	old := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(old)
	s := startService(t, nil)
	salem, beverly := s.connect("Salem"), s.connect("Beverly")
	salem.untilOpen("Beverly")
	// Also not while the texts are kept, and not who travels.
	s.hub.mu.Lock()
	s.hub.keepTexts(s.hub.roadBetween("Salem", "Beverly"))
	s.hub.mu.Unlock()
	says := `{"guests":[],"away":[{"trip":"t1","person":"p1","name":"The secret traveler","village":"` + beverlyID + `"}]}`
	salem.says.Store(&says)
	beverly.says.Store(&says)
	s.minute(t.Context())
	salem.send(salem.roads["Beverly"], `"a secret word"`)
	beverly.getsMessage()
	if err := salem.write(`{"a secret word": `); err != nil {
		t.Error(err)
	}
	salem.ended()
	h := s.header("Beverly", beverlyID)
	h.Set("Authorization", "Bearer "+s.keys["Salem"]+"0")
	s.dial(h)
	s.change(func() (string, error) { return s.store.Revoke(t.Context(), "Beverly") })
	s.stop()
	text := out.String()
	var tables string
	if err := s.store.pool.QueryRow(t.Context(), `SELECT concat((SELECT string_agg(e::text, ' ') FROM event e), (SELECT string_agg(d::text, ' ') FROM daily d), (SELECT string_agg(h::text, ' ') FROM history h))`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tables, "secret") || !strings.Contains(tables, "most_away") {
		t.Errorf("the database has:\n%s", tables)
	}
	for _, word := range []string{s.keys["Salem"], s.keys["Beverly"], "secret"} {
		if strings.Contains(text, word) {
			t.Errorf("the log has %q:\n%s", word, text)
		}
	}
	if !strings.Contains(text, "Salem is connected") {
		t.Errorf("this log shows nothing:\n%s", text)
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}
