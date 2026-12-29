package coordinator

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// limits_test.go — another village may be broken into. What it does harms only itself.

// testHub has three villages that are connected, with a road between each two. Nobody
// writes what waits for them.
func testHub(l limits) (h *hub, a, b, c *link) {
	h = newHub(l)
	h.ready = true
	var links []*link
	for i, name := range []string{"Salem", "Beverly", "Lynn"} {
		v := &village{VillageRow: VillageRow{Row: int64(i), Name: name, VillageID: ids[name]}}
		v.link = &link{village: v, id: v.VillageID, report: wire.Report{Name: name}, wake: make(chan struct{}, 1), done: make(chan struct{})}
		h.villages[v.Row] = v
		links = append(links, v.link)
	}
	for i, ends := range [][2]int{{0, 1}, {1, 2}, {0, 2}} {
		h.roads[int64(i)] = &road{id: int64(i), a: links[ends[0]].village, b: links[ends[1]].village}
	}
	for _, l := range links {
		h.settle(l.village)
	}
	for _, l := range links {
		for h.next(l) != nil { // its roads, and the list of the villages
		}
	}
	return h, links[0], links[1], links[2]
}

func (h *hub) sendTest(from, to *link, body string) (answers int) {
	for _, r := range h.roads {
		if (r.a == from.village || r.b == from.village) && r.other(from.village) == to.village {
			h.send(from, wire.Send{ID: "x", To: to.id, Session: r.session}, []byte(body))
		}
	}
	return len(from.refused)
}

// A village that floods another fills only its own queue there. The next one waits for one
// message of it and not for all.
func TestAFloodDoesNotHoldUpTheOthers(t *testing.T) {
	h, a, b, c := testHub(limits{roadFrames: 10, roadBytes: 1000, senderBytes: 10000, allBytes: 10000, refusals: 5})
	for i := range 12 {
		if refused := h.sendTest(a, b, fmt.Sprint("a", i)); refused != max(0, i-9) {
			t.Fatalf("%d answers after message %d", refused, i)
		}
	}
	if h.sendTest(c, b, "c0")+h.sendTest(c, b, "c1") != 0 {
		t.Fatal("Lynn was refused because of Salem")
	}
	var got []string
	for f := h.next(b); f != nil; f = h.next(b) {
		got = append(got, string(f.([]byte)))
	}
	if s := strings.Join(got, " "); s != "a0 c0 a1 c1 a2 a3 a4 a5 a6 a7 a8 a9" {
		t.Error(s)
	}
	if h.waiting != 0 {
		t.Errorf("%d bytes wait", h.waiting)
	}
	if r := h.next(a).(wire.Refused); r.Reason != wire.Busy {
		t.Errorf("%+v", r)
	}
}

func TestWhatMayWaitHasALimit(t *testing.T) {
	big := strings.Repeat("x", 400)
	h, a, b, c := testHub(limits{roadFrames: 10, roadBytes: 1000, senderBytes: 1300, allBytes: 2200, refusals: 3})
	for i, tc := range []struct {
		from, to *link
		refused  int
	}{
		{a, b, 0}, {a, b, 0}, {a, b, 1}, // the third is over the bytes of the road
		{a, c, 1}, {a, c, 2}, // over those of the sender
		{c, b, 0}, {c, a, 0}, {b, a, 1}, // over those of the service
	} {
		if got := h.sendTest(tc.from, tc.to, big); got != tc.refused {
			t.Errorf("%d: %d answers, want %d", i, got, tc.refused)
		}
	}
	// Too many answers that nobody reads.
	if m := (wire.Send{To: "nobody"}); !h.send(a, m, nil) || h.send(a, m, nil) {
		t.Error("the limit of the answers")
	}
}

// Rows D4, D5, O5, O7: what waits on a road that is shut is dropped, and only that.
func TestAShutRoadDropsWhatWaits(t *testing.T) {
	h, a, b, c := testHub(limits{roadFrames: 10, roadBytes: 1000, senderBytes: 1000, allBytes: 1000, refusals: 1})
	for _, m := range []struct {
		from, to *link
		body     string
	}{{a, b, "a1"}, {c, b, "c1"}, {a, b, "a2"}, {b, a, "b1"}, {c, a, "c2"}} {
		h.sendTest(m.from, m.to, m.body)
	}
	for _, r := range h.roads {
		if r.a == a.village && r.b == b.village {
			h.shut(r)
		}
	}
	if h.waiting != 4 {
		t.Errorf("%d bytes wait, want those of c1 and c2", h.waiting)
	}
	rest := func(l *link) (got []string) {
		for f := h.next(l); f != nil; f = h.next(l) {
			if frame, is := f.([]byte); is { // and not the new roads
				got = append(got, string(frame))
			}
		}
		return got
	}
	if got := fmt.Sprint(rest(b), rest(a), h.waiting); got != "[c1] [c2] 0" {
		t.Error(got)
	}
	// The end of a link drops all that waits for it and from it.
	h.sendTest(a, c, "a3")
	h.sendTest(c, a, "c3")
	h.sendTest(c, b, "c4")
	c.conn = closedConn(t)
	h.end(c, websocket.StatusNormalClosure, "test")
	if h.waiting != 0 || len(a.queues)+len(b.queues)+len(c.queues) != 0 {
		t.Errorf("%d bytes wait", h.waiting)
	}
}

// closedConn is a connection for a hub that wants to close one.
func closedConn(t *testing.T) *websocket.Conn {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conn, err := websocket.Accept(w, r, nil); err == nil {
			_ = conn.CloseNow()
		}
	}))
	t.Cleanup(server.Close)
	conn, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

// The refresh that read the database just before a first login stored its id comes after it.
// And a restored database gives the number of a road to another one.
func TestAnOlderOrRestoredTable(t *testing.T) {
	h, a, b, c := testHub(limits{})
	hash := []byte("hash")
	var rows []VillageRow
	for _, l := range []*link{a, b, c} {
		l.keyHash, l.village.KeyHash = hash, hash
		row := l.village.VillageRow
		row.KeyHash = hash
		rows = append(rows, row)
	}
	roads := []RoadRow{{Row: 0, A: 0, B: 1}, {Row: 1, A: 1, B: 2}}
	rows[0].VillageID = ""
	h.install(Tables{Villages: rows, Roads: roads})
	if got := h.roadsOf(b.village); len(got) != 2 || got[1].VillageID != a.id || !got[1].Open {
		t.Errorf("the id of a connected village is gone: %+v", got)
	}
	// Also when the village has gone again.
	c.conn = closedConn(t)
	h.end(c, websocket.StatusNormalClosure, "test")
	rows[2].VillageID = ""
	h.install(Tables{Villages: rows, Roads: roads})
	if got := c.village.VillageID; got != lynnID {
		t.Errorf("the id of Lynn is %q", got)
	}
	before := h.roads[0].session
	roads[0].B = 2 // the same number, now from Salem to Lynn
	h.install(Tables{Villages: rows, Roads: roads})
	if r := h.roads[0]; r.b != c.village || r.session == before {
		t.Errorf("%+v", r)
	}
	if got := h.roadsOf(b.village); len(got) != 1 || got[0].Name != "Lynn" {
		t.Errorf("Beverly still has the road: %+v", got)
	}
	// A new key and no id: a restored database, and not an older one.
	rows[2].KeyHash = []byte("another")
	h.install(Tables{Villages: rows, Roads: roads})
	if got := c.village.VillageID; got != "" {
		t.Errorf("Lynn has the id %q from before", got)
	}
}

func TestTheAllowanceOfAVillage(t *testing.T) {
	h, a, _, _ := testHub(limits{rate: 100, burst: 1000})
	now := time.Unix(1000, 0)
	for i, tc := range []struct {
		after time.Duration
		cost  int
		wait  time.Duration
	}{
		{0, 1000, 0},
		{0, 200, 2 * time.Second},
		{0, 0, 2 * time.Second}, // what a new connection asks first
		{time.Second, 0, time.Second},
		{2 * time.Second, 0, 0},
		{time.Hour, 1100, time.Second}, // it does not save up more than the burst
	} {
		now = now.Add(tc.after)
		if got := h.spend(a.village, tc.cost, now); got != tc.wait {
			t.Errorf("%d: it waits %s, want %s", i, got, tc.wait)
		}
	}
	// A frame that is read slowly is still faster than the time for an answer.
	l := defaultLimits
	if longest := time.Duration(wire.MaxFrame/l.rate) * time.Second; longest > l.probe/4 {
		t.Errorf("the longest wait is %s, and a ping ends after %s", longest, l.probe)
	}
}

// The same over real connections: a village that sends all the time is slowed down, keeps
// its connection, and loses nothing. All its frames are on their way at once, so the answer
// to a ping comes seconds later than allowed.
func TestAVillageThatSendsTooMuchIsSlowedDown(t *testing.T) {
	t.Parallel()
	const frames, size = 60, 4 << 10
	s := startService(t, func(l *limits) {
		l.rate, l.burst, l.minCost = 40<<10, size, size // 100 ms for each
		l.ping, l.pong = 50*time.Millisecond, 2*time.Second
	})
	salem, beverly := s.connect("Salem"), s.connect("Beverly")
	salem.untilOpen("Beverly")
	began := time.Now()
	var sent []string
	for range frames {
		sent = append(sent, salem.send(salem.roads["Beverly"], `"`+strings.Repeat("x", size)+`"`))
	}
	for _, id := range sent {
		if got := beverly.getsMessage(); got.ID != id {
			t.Fatalf("got %s, want %s", got.ID, id)
		}
	}
	// All but the burst and the last had to wait.
	if took, least := time.Since(began), (frames-3)*100*time.Millisecond; took < least {
		t.Errorf("it took %s, and should take %s", took, least)
	}
}

// While one receiver does not read, the others get their messages.
func TestNobodyWaitsForAReceiverThatDoesNotRead(t *testing.T) {
	t.Parallel()
	s, salem, lynn := withDeafBeverly(t, time.Hour)
	toLynn := salem.roads["Lynn"]
	salem.send(toLynn, `"through"`)
	if got := lynn.getsMessage(); string(got.Body) != `"through"` {
		t.Error("Lynn got something else")
	}
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	for _, v := range s.hub.villages {
		if v.Name == "Beverly" && (v.link == nil || len(v.link.queues) == 0) {
			t.Error("nothing waited for Beverly, so this shows nothing")
		}
	}
}

// It loses its connection after a while.
func TestAReceiverThatDoesNotReadIsCutOff(t *testing.T) {
	t.Parallel()
	_, salem, _ := withDeafBeverly(t, 200*time.Millisecond)
	toLynn := salem.roads["Lynn"]
	salem.untilShut("Beverly")
	if salem.roads["Lynn"] != toLynn {
		t.Error("the road to Lynn changed")
	}
}

// withDeafBeverly connects all three. Beverly does not read, and gets more than the
// buffers of the system take.
func withDeafBeverly(t *testing.T, write time.Duration) (s *service, salem, lynn *fakeVillage) {
	t.Helper()
	s = startService(t, func(l *limits) {
		l.write = write
		l.rate, l.burst = 100<<20, 100<<20
		l.roadBytes, l.senderBytes, l.allBytes = 40<<20, 80<<20, 80<<20
		l.ping = time.Hour // or the ping finds it first
	})
	salem, lynn = s.connect("Salem"), s.connect("Lynn")
	if _, refused := s.dial(s.header("Beverly", beverlyID)); refused != "" {
		t.Fatal(refused)
	}
	salem.untilOpen("Beverly")
	salem.untilOpen("Lynn")
	big := `"` + strings.Repeat("x", 500<<10) + `"`
	for range 30 {
		salem.send(salem.roads["Beverly"], big)
	}
	return s, salem, lynn
}

// A frame that never ends.
func TestAFrameMustEnd(t *testing.T) {
	t.Parallel()
	s := startService(t, func(l *limits) { l.read = 100 * time.Millisecond })
	beverly, salem := s.connect("Beverly"), s.connect("Salem")
	beverly.untilOpen("Salem")
	w, err := salem.Writer(context.Background(), websocket.MessageText)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(strings.Repeat(" ", 10<<10))); err != nil { // more than its buffer
		t.Fatal(err)
	}
	beverly.untilShut("Salem")
}
