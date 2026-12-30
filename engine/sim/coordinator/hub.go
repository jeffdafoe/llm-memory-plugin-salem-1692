package coordinator

import (
	"bytes"
	"context"
	"log"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// hub.go — who is connected, which roads are open, and what waits for whom. All of it is
// in memory and under one lock, which nobody holds while a connection is read or written.

// limits are what one village may use. The tests make them smaller.
type limits struct {
	rate, burst, minCost, reportCost int // see wire.Rate
	// roadFrames and roadBytes are how much of one village may wait for one other. Each
	// sender has a queue of its own at each receiver, so one that sends too much fills
	// only that, and does not cost the receiver its connection.
	roadFrames, roadBytes int
	// senderBytes is how much of one village may wait for all others together, and allBytes
	// how much may wait in the whole service. When that is full, everybody gets "busy", so
	// it takes several villages at once to do that.
	senderBytes, allBytes int
	// refusals is how many answers may wait for a village that does not read them.
	refusals int
	// write is the longest time that one frame may take to go out. A village that does
	// not read loses its connection then. read is the same for a frame that comes in.
	write, read time.Duration
	// A dead village is found after at most ping + pong. probe is how long an old
	// connection has to answer when the village comes a second time.
	ping, pong, probe time.Duration
	// every is how often all villages are asked who travels, and how often the diary is
	// written. answer is how long a village has to answer a question, and diary how long the
	// database has for one write.
	every, answer, diary time.Duration
	// pieces is how many pieces an answer may have, piecesBytes how many bytes they may have
	// together, and piecesTime how long all of them may take. The bytes are few because of the
	// memory: what a village has made for that takes nine times as much of it as on the wire, and
	// the last answer is still there while the next one comes. The service has 192 MB.
	pieces, piecesBytes int
	piecesTime          time.Duration
	// trips is how many journeys of one village are remembered, so that each is counted once
	// (balance.go). Its new ones are not counted when there are more.
	trips int
	// fault is how long two villages may not agree about a journey.
	fault time.Duration
	// villages is the time between two lists of the villages for one village.
	villages time.Duration
	// ownRequests is the time between two lists of the requests for our own village, and decide
	// how long one decision of its admins may take (own.go).
	ownRequests, decide time.Duration
	// A village may change its wishes wishBurst/wishCost times in a row, and then once in
	// wishCost seconds. wishWrite is how long the database has for it, and wishRetry the wait
	// after a failure.
	wishCost, wishBurst  int
	wishWrite, wishRetry time.Duration
	// A map that somebody opens is asked for again when it is older than mapOld, and he waits
	// for that no longer than mapOpen. A village is asked for its map once in mapPause at most,
	// and mapRetry after a failure when nobody opens it. mapStore is how long the database has.
	mapOld, mapOpen, mapPause, mapRetry, mapStore time.Duration
	// requests is how many villages may wait for an approval, and requestsFrom how many of them
	// from one address. One that has not asked again for requestKept is forgotten, and one that
	// has not for requestIdle gives way when there is no room.
	requests, requestsFrom   int
	requestKept, requestIdle time.Duration
	// reachEvery is how often a connected village is looked for at its address, reachAgain how
	// long after a failure, and reachShut how long it must fail until its roads are shut.
	// reachAsker is the wait after a failure of a village that asks to join.
	reachEvery, reachAgain, reachShut, reachAsker time.Duration
	// Two looks at one member are reachPause apart, and two for requests from one address
	// reachSource.
	reachPause, reachSource time.Duration
}

var defaultLimits = limits{
	rate: wire.Rate, burst: wire.Burst, minCost: wire.MinCost, reportCost: wire.ReportCost,
	roadFrames: 64, roadBytes: 2 << 20, senderBytes: 8 << 20, allBytes: 64 << 20, refusals: 256,
	write: 20 * time.Second, read: 30 * time.Second,
	ping: 20 * time.Second, pong: 20 * time.Second, probe: 10 * time.Second,
	every: time.Minute, answer: 5 * time.Second, diary: 5 * time.Second, fault: 5 * time.Minute,
	pieces: 100, piecesBytes: 2 << 20, piecesTime: 30 * time.Second, trips: 5000,
	villages: 5 * time.Second, ownRequests: 5 * time.Second, decide: 15 * time.Second,
	wishCost: 60, wishBurst: 600, wishWrite: 10 * time.Second, wishRetry: 10 * time.Second,
	mapOld: 24 * time.Hour, mapOpen: 8 * time.Second, mapPause: 10 * time.Second, mapRetry: 10 * time.Minute, mapStore: 10 * time.Second,
	requests: 50, requestsFrom: 3, requestKept: time.Hour, requestIdle: 10 * time.Minute,
	reachEvery: time.Hour, reachAgain: 5 * time.Minute, reachShut: 15 * time.Minute, reachAsker: 10 * time.Minute,
	reachPause: time.Minute, reachSource: 20 * time.Second,
}

type hub struct {
	limits limits

	mu sync.Mutex
	// ready is false before the first read of the database, and while the service cannot
	// know which keys are valid. Nobody is connected then.
	ready    bool
	villages map[int64]*village // by VillageRow.Row
	roads    map[int64]*road    // by RoadRow.Row
	waiting  int                // bytes in all queues

	diary   diary
	texts   texts                    // see messages.go
	differs map[journeyKey]time.Time // since when two villages do not agree about a journey

	parted map[PairRow]bool // see wishes.go
	// wishWake has room for one value: "there may be wishes to store".
	wishWake chan struct{}
	mapping
	requesting // see requests.go
	balancing  // see balance.go
}

type village struct {
	VillageRow
	link *link // nil: not connected
	// deciding is true while a login of this village is looked at.
	deciding bool
	// allowance is here and not in the link, so that a new connection does not start with
	// a full one.
	allowance wire.Allowance
	// refusal is why its last login was refused, for `list`. A connection clears it.
	refusal   *wire.Refusal
	refusedAt time.Time
	travels   travels // what it said last of who travels
	// says is the address that the engine gave at its last login, "" from an older one, and
	// reach is whether it is really at VillageRow.Address (reach.go).
	says  string
	reach reach
	wishing
	mapped
	weighing
}

type road struct {
	id      int64
	a, b    *village
	bySigns bool // see wishes.go
	// session is wire.Road.Session. The road is open when it is not "": both villages are
	// connected and sane.
	session string
	last    []*messageRecord // the last messages, the oldest first
}

func (r *road) other(v *village) *village {
	if r.a == v {
		return r.b
	}
	return r.a
}

// link is one connection of a village.
type link struct {
	village *village
	id      string // the village's id, which never changes
	conn    *websocket.Conn
	keyHash []byte
	// wake has room for one value: "there may be something to write".
	wake chan struct{}
	// done is closed when the link has ended.
	done chan struct{}
	// heard is when the last frame came in, in nanoseconds.
	heard atomic.Int64

	// The rest is under hub.mu.
	ended  bool
	leaves bool // the village has said that it leaves (leave.go)
	since  time.Time
	report wire.Report
	insane *wire.Refusal // why its roads are impassable, or nil
	// newRoads says that the list must be written. The list itself is made at that
	// moment, so there is never an old one in a queue.
	newRoads  bool
	sent      *wire.Roads // the one that was written last
	refused   []wire.Refused
	queues    []*queue           // one for each sender that has something here, the next one first
	writing   *messageRecord     // of the message that next gave out last, until it is written
	asked     map[string]*asking // the open questions, by name
	questions []*asking          // those that are not written yet
	told
	owning
}

// queue is what one village has sent to another and is not written yet.
type queue struct {
	from   *village
	frames []waitingMessage
	bytes  int
}

type waitingMessage struct {
	frame  []byte
	record *messageRecord
}

func newHub(l limits) *hub {
	return &hub{limits: l, villages: map[int64]*village{}, roads: map[int64]*road{}, diary: newDiary(), wishWake: make(chan struct{}, 1), mapping: newMapping(), requesting: newRequesting(), balancing: newBalancing()}
}

// install brings the hub in line with the database.
func (h *hub) install(t Tables) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pass()
	h.ready = true
	rows := map[int64]bool{}
	for _, row := range t.Villages {
		rows[row.Row] = true
		v := h.villages[row.Row]
		if v == nil {
			v = &village{}
			h.villages[row.Row] = v
		} else {
			hold := row.Hold
			row.LastRun = v.LastRun // the database has it from up to a minute ago
			if hold.After(row.Hold) {
				row.Hold = hold // but only the database knows of its own restore
			}
		}
		if row.VillageID == "" && row.KeyHash != nil && bytes.Equal(row.KeyHash, v.KeyHash) {
			// The tables may be from just before the first login stored the id. The next
			// refresh, for that change, has it. With another key the row may be from a
			// restored database, and then it is right.
			row.VillageID = v.VillageID
		}
		if row.Address != v.Address || row.Own != v.Own || !bytes.Equal(row.KeyHash, v.KeyHash) {
			v.reach = reach{notBefore: v.reach.notBefore} // what was found was about another address or key, or does not matter any more
		}
		v.VillageRow = row
		if l := v.link; l != nil && (!bytes.Equal(l.keyHash, row.KeyHash) || row.VillageID != l.id) {
			if l.leaves {
				h.end(l, websocket.StatusNormalClosure, wire.Left)
			} else {
				h.end(l, websocket.StatusPolicyViolation, wire.WrongKey)
			}
		}
	}
	for id, v := range h.villages {
		if !rows[id] { // no command does this
			h.end(v.link, websocket.StatusPolicyViolation, wire.WrongKey)
			delete(h.villages, id)
		}
	}
	roads := map[int64]*road{}
	for _, row := range t.Roads {
		// The ends are compared, because a restored database can give the number of a road
		// to another one.
		if r := h.roads[row.Row]; r != nil && r.a.Row == row.A && r.b.Row == row.B {
			r.bySigns = row.BySigns
			roads[row.Row] = r
			delete(h.roads, row.Row)
			continue
		}
		roads[row.Row] = &road{id: row.Row, a: h.villages[row.A], b: h.villages[row.B], bySigns: row.BySigns}
	}
	for _, r := range h.roads { // parted
		h.shut(r)
		if h.texts.road == r {
			h.endTexts(true)
		}
	}
	h.roads = roads
	h.installWishes(t)
	h.installRequests(t)
	h.coinLimits = t.CoinLimits
	h.findCoins()
	for _, v := range h.villages {
		h.judge(v.link) // the other villages may be others now
		h.settle(v)
	}
	h.weigh()
}

// judge asks again whether a connected village is sane, after a new report or when the
// tables are new.
func (h *hub) judge(l *link) {
	if l == nil {
		return
	}
	h.pass()
	before := l.insane
	l.insane = h.insane(l.village, l.report)
	switch {
	case l.insane == nil && before != nil:
		h.diary.happened(eventSane, l.village.Name, "", "", "")
		log.Printf("coordinator: %s is sane again", l.village.Name)
	case l.insane != nil && (before == nil || before.Refused != l.insane.Refused):
		h.diary.happened(eventInsane, l.village.Name, "", l.insane.Refused, l.insane.Message)
		log.Printf("coordinator: %s is connected, but its roads are impassable: %s: %s", l.village.Name, l.insane.Refused, l.insane.Message)
	}
	h.settle(l.village)
}

// newReport takes a report of a connected village.
func (h *hub) newReport(l *link, r wire.Report) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !l.ended {
		l.report = r
		h.seen(l)
		h.judge(l)
	}
}

// fence ends all connections and takes no new ones, until the next install.
func (h *hub) fence(code websocket.StatusCode, reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ready = false
	for _, v := range h.villages {
		h.end(v.link, code, reason)
	}
}

// settle opens and closes the roads of a village as its links and its neighbors' links
// are now, and has the new lists written.
func (h *hub) settle(v *village) {
	for _, r := range h.roads {
		if r.a != v && r.b != v {
			continue
		}
		switch open := r.a.passable() && r.b.passable(); {
		case open && r.session == "":
			h.pass()
			r.session = wire.Random(8)
			h.diary.happened(eventRoadOpen, r.a.Name, r.b.Name, "", "")
			h.diary.countRoad(r, numOpenings, 1)
		case !open:
			h.shut(r)
		}
		h.tellRoads(r.a)
		h.tellRoads(r.b)
	}
	h.tellRoads(v)
	h.tellVillages()
}

func (v *village) passable() bool { return v.link != nil && v.link.insane == nil }

// why says why a road is not open.
func (r *road) why() (why []string) {
	for _, v := range []*village{r.a, r.b} {
		switch {
		case v.link == nil:
			why = append(why, v.Name+" is not connected")
		case v.link.insane != nil:
			why = append(why, v.Name+": "+v.link.insane.Message)
		}
	}
	return why
}

// shut closes a road, and drops what is on its way there.
func (h *hub) shut(r *road) {
	if r.session != "" {
		why := strings.Join(r.why(), ", ")
		if why == "" {
			why = "the road was taken away"
		}
		h.pass()
		h.diary.happened(eventRoadShut, r.a.Name, r.b.Name, "", why)
	}
	r.session = ""
	h.drop(r.a.link, r.b)
	h.drop(r.b.link, r.a)
}

func (h *hub) drop(l *link, from *village) {
	if l == nil {
		return
	}
	l.queues = slices.DeleteFunc(l.queues, func(q *queue) bool {
		if q.from == from {
			h.waiting -= q.bytes
			h.lost(q.frames)
		}
		return q.from == from
	})
}

func (h *hub) tellRoads(v *village) {
	if v.link != nil {
		v.link.newRoads = true
		v.link.poke()
	}
}

func (l *link) poke() {
	select {
	case l.wake <- struct{}{}:
	default: // it is awake already
	}
}

// end ends a link. nil and a link that has ended already are fine.
func (h *hub) end(l *link, code websocket.StatusCode, reason string) {
	if l == nil || l.ended {
		return
	}
	h.pass()
	h.diary.happened(eventDisconnected, l.village.Name, "", "", reason)
	h.seen(l)
	if h.ready { // or the coordinator itself stops
		h.diary.count(l.village, numBreaks, 1)
	}
	l.ended = true
	close(l.done)
	for _, q := range l.queues {
		h.waiting -= q.bytes
		h.lost(q.frames)
	}
	// If the two do not agree about a journey, the time of that starts again.
	maps.DeleteFunc(h.differs, func(key journeyKey, _ time.Time) bool { return key.home == l.id || key.host == l.id })
	l.queues, l.refused, l.asked, l.questions = nil, nil, nil, nil
	l.village.link = nil
	l.village.refusal = nil // from before; the next try is what counts
	h.settle(l.village)
	log.Printf("coordinator: %s is not connected any more: %q", l.village.Name, reason)
	// In a goroutine, because Close waits up to ten seconds for the other side.
	go l.conn.Close(code, reason)
}

// endLink is end for a caller without the lock.
func (h *hub) endLink(l *link, code websocket.StatusCode, reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.end(l, code, reason)
}

// roadsOf is the list for one village, by name.
func (h *hub) roadsOf(v *village) []wire.Road {
	list := []wire.Road{}
	for _, r := range h.roads {
		if r.a == v || r.b == v {
			o := r.other(v)
			list = append(list, wire.Road{VillageID: o.VillageID, Name: o.Name, Address: o.Address, Open: r.session != "", Session: r.session})
		}
	}
	slices.SortFunc(list, func(a, b wire.Road) int { return strings.Compare(a.Name, b.Name) })
	return list
}

// send puts a message into the queue of its receiver, or an answer into that of the
// sender. It returns false if the sender has too many answers waiting.
func (h *hub) send(l *link, m wire.Send, frame []byte) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if l.ended {
		return true
	}
	reason := h.deliver(l.village, m, frame)
	if reason == "" {
		return true
	}
	if len(l.refused) >= h.limits.refusals {
		return false
	}
	l.refused = append(l.refused, wire.Refused{Type: wire.TypeRefused, ID: m.ID, To: m.To, Reason: reason})
	l.poke()
	return true
}

func (h *hub) deliver(from *village, m wire.Send, frame []byte) (refusal string) {
	var to *link
	var on *road // also when it is shut
	waiting := 0 // of this sender, everywhere
	for _, r := range h.roads {
		if r.a != from && r.b != from {
			continue
		}
		if r.other(from).VillageID == m.To {
			on = r
		}
		if r.session == "" {
			continue
		}
		other := r.other(from).link // not nil, or the road would be shut
		if r.session == m.Session && other.id == m.To {
			to, on = other, r
		}
		for _, q := range other.queues {
			if q.from == from {
				waiting += q.bytes
			}
		}
	}
	var record *messageRecord
	if on != nil {
		record = h.remember(on, from, m, len(frame))
	}
	if to == nil {
		if record != nil {
			record.Became = wire.Impassable
		}
		h.diary.count(from, numImpassable, 1)
		return wire.Impassable
	}
	q := &queue{from: from}
	at := slices.IndexFunc(to.queues, func(q *queue) bool { return q.from == from })
	if at >= 0 {
		q = to.queues[at]
	}
	if len(q.frames) >= h.limits.roadFrames || q.bytes+len(frame) > h.limits.roadBytes ||
		waiting+len(frame) > h.limits.senderBytes || h.waiting+len(frame) > h.limits.allBytes {
		record.Became = wire.Busy
		h.diary.count(from, numBusy, 1)
		h.diary.countRoad(on, numBusy, 1)
		return wire.Busy
	}
	h.diary.count(from, numSent, 1)
	h.diary.count(from, numSentBytes, len(frame))
	h.diary.countRoad(on, numMessages, 1)
	h.diary.countRoad(on, numBytes, len(frame))
	h.countMind(on, from, record)
	if at < 0 {
		to.queues = append(to.queues, q)
	}
	q.frames = append(q.frames, waitingMessage{frame, record})
	q.bytes += len(frame)
	h.waiting += len(frame)
	to.poke()
	return ""
}

// next is the next frame for a village: its roads if they changed, then the list of the
// villages if that changed, then the requests if this is our own village, then answers, then
// questions, then one message of each sender in turn. It returns nil when there is nothing.
func (h *hub) next(l *link) any {
	h.mu.Lock()
	defer h.mu.Unlock()
	if l.ended {
		return nil
	}
	if l.newRoads {
		l.newRoads = false
		// It is compared, because most changes are about other villages.
		list := wire.Roads{Type: wire.TypeRoads, Roads: h.roadsOf(l.village), Insane: l.insane}
		if !reflect.DeepEqual(l.sent, &list) {
			l.sent = &list
			return list
		}
	}
	if list := h.villagesFor(l); list != nil {
		return *list
	}
	if list := h.requestsFor(l); list != nil {
		return *list
	}
	if len(l.decided) > 0 {
		d := l.decided[0]
		l.decided = l.decided[1:]
		return d
	}
	if len(l.refused) > 0 {
		r := l.refused[0]
		l.refused = l.refused[1:]
		return r
	}
	if len(l.questions) > 0 {
		a := l.questions[0]
		l.questions = slices.Delete(l.questions, 0, 1)
		return wire.Question{Type: wire.TypeQuestion, ID: a.id, Question: a.question.name, Have: a.have}
	}
	for len(l.queues) > 0 {
		// What is taken out is set to nil, or the memory behind the slice would keep it.
		q := l.queues[0]
		l.queues[0] = nil
		l.queues = l.queues[1:]
		if len(q.frames) == 0 {
			continue
		}
		frame := q.frames[0].frame
		l.writing = q.frames[0].record
		q.frames[0] = waitingMessage{}
		q.frames = q.frames[1:]
		q.bytes -= len(frame)
		h.waiting -= len(frame)
		if len(q.frames) > 0 {
			l.queues = append(l.queues, q) // behind the others
		}
		return frame
	}
	return nil
}

// wrote says whether the last frame of next was written. Only the writer knows that, also
// when the link has ended meanwhile.
func (h *hub) wrote(l *link, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case l.writing == nil:
	case ok:
		l.writing.Became = becameDelivered
	default:
		h.lost([]waitingMessage{{record: l.writing}})
	}
	l.writing = nil
}

// spend takes n bytes from the allowance of a village, and returns how long it must wait
// until it may send again.
func (h *hub) spend(v *village, n int, now time.Time) time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	wait := v.allowance.Spend(n, h.limits.rate, h.limits.burst, now)
	if wait > 0 {
		h.diary.count(v, numSlowed, 1)
	}
	return wait
}

// alive pings a village and waits for the answer. The answer comes behind all that the
// village has sent before, and the service reads that slowly if it is too much. So a frame
// that came in meanwhile is as good as an answer.
func (l *link) alive(ctx context.Context, wait time.Duration) bool {
	began := time.Now().UnixNano()
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	return l.conn.Ping(ctx) == nil || l.heard.Load() >= began
}
