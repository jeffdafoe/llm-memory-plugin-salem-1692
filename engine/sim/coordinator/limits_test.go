package coordinator

import (
	"context"
	"fmt"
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
		v := &village{VillageRow: VillageRow{Row: int64(i), Name: name, VillageID: ids[name]}, tokens: float64(l.burst)}
		v.link = &link{village: v, id: v.VillageID, wake: make(chan struct{}, 1), done: make(chan struct{})}
		h.villages[v.Row] = v
		links = append(links, v.link)
	}
	for i, ends := range [][2]int{{0, 1}, {1, 2}, {0, 2}} {
		h.roads[int64(i)] = &road{id: int64(i), a: links[ends[0]].village, b: links[ends[1]].village}
	}
	for _, l := range links {
		h.settle(l.village)
		h.next(l) // its roads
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
	h, a, b, c := testHub(limits{roadFrames: 10, roadBytes: 1000, allBytes: 10000, refusals: 5})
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
	h, a, b, c := testHub(limits{roadFrames: 10, roadBytes: 1000, allBytes: 1500, refusals: 2})
	for i, tc := range []struct {
		from, to *link
		refused  int
	}{
		{a, b, 0}, {a, b, 0}, {a, b, 1}, // the third is over the bytes of the road
		{c, b, 0}, {c, a, 1}, // over those of the service
	} {
		if got := h.sendTest(tc.from, tc.to, big); got != tc.refused {
			t.Errorf("%d: %d answers, want %d", i, got, tc.refused)
		}
	}
	// Too many answers that nobody reads.
	if m := (wire.Send{To: "nobody"}); !h.send(a, m, nil) || h.send(a, m, nil) {
		t.Error("the limit of the answers")
	}
	// What is dropped does not count any more (rows D4, D5, O5, O7).
	for _, r := range h.roads {
		h.shut(r)
	}
	if h.waiting != 0 || h.next(b) != nil && h.next(b) != nil {
		t.Errorf("%d bytes wait after the roads were shut", h.waiting)
	}
}

func TestTheAllowanceOfAVillage(t *testing.T) {
	h, a, _, _ := testHub(limits{rate: 100, burst: 1000})
	now := time.Unix(1000, 0)
	a.village.filled = now
	for i, tc := range []struct {
		after time.Duration
		cost  int
		wait  time.Duration
	}{
		{0, 1000, 0},
		{0, 200, 2 * time.Second},
		{0, 0, 2 * time.Second}, // a new connection does not help
		{time.Second, 0, time.Second},
		{2 * time.Second, 0, 0},
		{time.Hour, 1100, time.Second}, // it does not save up more than the burst
	} {
		now = now.Add(tc.after)
		if got := h.spend(a.village, tc.cost, now); got != tc.wait {
			t.Errorf("%d: it waits %s, want %s", i, got, tc.wait)
		}
	}
	// The promise in readLoop: a pong is not held up for longer than the ping allows.
	l := defaultLimits
	if longest := time.Duration(wire.MaxFrame/l.rate) * time.Second; longest > l.pong/4 {
		t.Errorf("the longest wait is %s, and a ping ends after %s", longest, l.pong)
	}
}

// The same over real connections: a village that sends all the time is slowed down, keeps
// its connection, and loses nothing. The pings are fast, to come between.
func TestAVillageThatSendsTooMuchIsSlowedDown(t *testing.T) {
	t.Parallel()
	const frames, size = 60, 4 << 10
	s := startService(t, func(l *limits) {
		l.rate, l.burst, l.minCost = 100<<10, size, size
		l.ping, l.pong = 20*time.Millisecond, patience
	})
	salem, beverly := s.connect("Salem"), s.connect("Beverly")
	salem.untilOpen("Beverly")
	began := time.Now()
	for range frames {
		salem.send(salem.roads["Beverly"], `"`+strings.Repeat("x", size)+`"`)
	}
	for range frames {
		beverly.getsMessage()
	}
	// All but the burst and the last had to wait, 40 ms each.
	if took, least := time.Since(began), (frames-3)*40*time.Millisecond; took < least {
		t.Errorf("it took %s, and should take %s", took, least)
	}
}

// A receiver that does not read loses its connection, and nobody waits for it.
func TestAReceiverThatDoesNotRead(t *testing.T) {
	t.Parallel()
	s := startService(t, func(l *limits) {
		l.write = 500 * time.Millisecond
		l.rate, l.burst = 100<<20, 100<<20
		l.roadBytes, l.allBytes = 40<<20, 80<<20
		l.ping = time.Hour // or the ping finds it first
	})
	salem, lynn := s.connect("Salem"), s.connect("Lynn")
	if _, refused := s.dial(s.header("Beverly", beverlyID)); refused != "" {
		t.Fatal(refused)
	}
	salem.untilOpen("Beverly")
	salem.untilOpen("Lynn")
	toBeverly, toLynn := salem.roads["Beverly"], salem.roads["Lynn"]
	big := `"` + strings.Repeat("x", 500<<10) + `"`
	for range 30 { // more than the buffers of the system take
		salem.send(toBeverly, big)
	}
	salem.send(toLynn, `"through"`)
	if got := lynn.getsMessage(); string(got.Body) != `"through"` {
		t.Error("Lynn got something else")
	}
	salem.untilShut("Beverly")
	if salem.roads["Lynn"] != toLynn {
		t.Error("the road to Lynn changed")
	}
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
