package villagelink

import (
	"context"
	"log"
	"math"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// incoming.go — what a coordinator can do to this village by what it sends (LLM-1638). Anybody
// can run a coordinator, so ours may be somebody else's, and that one may be broken into.
//
//   - Bytes: over the limit the reader waits, and TCP slows the sender down. They are counted
//     where they come out of the network, so no kind of frame goes past it. A frame counts once
//     more, because the work is for each frame and not for its bytes.
//   - Messages: each one becomes a command of the world, and the world makes a new snapshot of
//     itself after each command. So a flood of them could stop the village. Only so many go on
//     in a second. What is over it waits in a queue, in which the villages take turns, and when
//     it is full the one with the most messages loses one. So a village that floods us does not
//     push the messages of the others out.
//   - Questions: the answers take a fifth of one processor at the most.
//   - Lists: so many entries, and none that could be mixed up with another one.
//   - Its texts are cut, and only letters that can be printed go into a log or to a page. The log
//     gets so many lines in a minute.

const (
	// maxVillages is how many roads, and how many villages, one list may have.
	maxVillages = wire.MaxWishes
	// maxText is the most letters of a text that the coordinator wrote, and maxWord that of a
	// reason, which is one word.
	maxText, maxWord = 200, 40
	// linesPerMinute is how many lines the coordinator can make us write into the log, and one
	// more that says so.
	linesPerMinute = 20
	// answerShare: after an answer the next one waits so many times as long as the last one took.
	answerShare = 4
)

// Clean makes a text of the coordinator safe for a log and a page: what cannot be printed is left
// out, for example a line break or a sign that turns the direction, and the end is cut off.
func Clean(text string, most int) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, strings.ToValidUTF8(text, ""))
	if letters := []rune(text); len(letters) > most {
		text = string(letters[:most])
	}
	return text
}

// codeShape is a code that an owner can read to somebody else.
var codeShape = regexp.MustCompile(`^[0-9A-Z-]{4,20}$`)

// cleanRefusal is a copy that may be shown.
func cleanRefusal(r wire.Refusal) wire.Refusal {
	return wire.Refusal{Refused: Clean(r.Refused, maxWord), Message: Clean(r.Message, maxText), Code: Clean(r.Code, maxWord)}
}

// cleaned is cleanRefusal for a coordinator that has our key: it could write it into our log.
func (t *target) cleaned(r wire.Refusal) wire.Refusal {
	r.Refused, r.Message = t.withoutKey(r.Refused), t.withoutKey(r.Message)
	return cleanRefusal(r)
}

// withoutKey takes the key out of a text. What cannot be printed goes first: a key with such a
// letter in the middle would not be found, and be whole again afterwards.
func (t *target) withoutKey(text string) string {
	return strings.ReplaceAll(Clean(text, math.MaxInt), t.key.text(), "(key)")
}

// lineLimit keeps the log short.
type lineLimit struct {
	mu    sync.Mutex
	since time.Time
	lines int
}

// printf is log.Printf for something that the coordinator can bring about as often as it likes.
func (l *lineLimit) printf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); now.Sub(l.since) >= time.Minute {
		l.since, l.lines = now, 0
	}
	switch l.lines++; {
	case l.lines <= linesPerMinute:
		log.Printf(format, args...)
	case l.lines == linesPerMinute+1:
		log.Printf("village link: the coordinator makes too many lines here. The rest of this minute is left out")
	}
}

// budget is how much the coordinator may send. It belongs to the Link and not to a connection.
type budget struct {
	mu        sync.Mutex
	allowance wire.Allowance
	last      time.Time // when anything came in last: some bytes, or a frame out of them
}

// spend takes n bytes, and returns how long to wait.
func (b *budget) spend(n int, l limits) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.last = time.Now()
	return b.allowance.Spend(n, l.inRate, l.inBurst, b.last)
}

// since reports whether anything has come in after that moment.
func (b *budget) since(then time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.last.After(then)
}

// oneFrame is called by the reader for each frame, and waits when there were too many.
func (l *Link) oneFrame(ctx context.Context) {
	if wait := l.arrived.spend(wire.MinCost, l.limits); wait > 0 {
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// slowConn is a connection that is read only as fast as the budget allows. The library for the
// WebSocket reads from it, below all that it does with the frames.
type slowConn struct {
	net.Conn
	link   *Link
	closed chan struct{}
	once   sync.Once
}

func (c *slowConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		if wait := c.link.arrived.spend(n, c.link.limits); wait > 0 {
			select {
			case <-c.closed:
			case <-time.After(wait):
			}
		}
	}
	return n, err
}

func (c *slowConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

// client is the HTTP client for the login, whose connection is then the link.
func (l *Link) client() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true // it is for one login
	dial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &slowConn{Conn: conn, link: l, closed: make(chan struct{})}, nil
	}
	return &http.Client{
		Transport: transport,
		// A redirect is not followed: the key would go to another server.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// known counts the entries of a list, to find those that could be taken for one another.
type known struct{ ids, names map[string]int }

// doubles counts how often each id and each name is in a list of n entries.
func doubles(n int, entry func(int) (id, name string)) known {
	k := known{map[string]int{}, map[string]int{}}
	for i := range n {
		id, name := entry(i)
		if id, err := villagename.ParseID(id); err == nil {
			k.ids[id]++
		}
		k.names[villagename.Key(name)]++
	}
	return k
}

// good reports whether an entry may stay. Of two with one name or one id both go: their logins
// and the folders of the notes would be the same, and nobody can say which is the right one. Our
// own name and id belong to nobody else. id is "" for a village that never connected.
func (l *Link) good(k known, id, name string) bool {
	parsed, err := villagename.Parse(name)
	if err != nil || parsed != name || k.names[villagename.Key(name)] > 1 || villagename.Key(name) == villagename.Key(l.villageName()) {
		return false
	}
	return id == "" || k.ids[id] == 1 && id != l.config.VillageID
}

// goodRoads is the list without the entries that the village cannot use.
func (l *Link) goodRoads(list []wire.Road) []wire.Road {
	k := doubles(len(list), func(i int) (string, string) { return list[i].VillageID, list[i].Name })
	out := []wire.Road{}
	for _, r := range list {
		if id, err := villagename.ParseID(r.VillageID); err == nil {
			r.VillageID = id // in its usual spelling
		} else if r.VillageID != "" {
			continue
		}
		if len(out) == maxVillages || !l.good(k, r.VillageID, r.Name) || Clean(r.Session, maxText) != r.Session {
			continue
		}
		r.Address = Clean(r.Address, maxAddress)
		out = append(out, r)
	}
	l.leftOut("roads", len(list)-len(out))
	return out
}

// maxAddress is the most letters of the address of a village (package coordinator has the same).
const maxAddress = 300

// goodVillages is goodRoads for the list of the villages.
func (l *Link) goodVillages(list []wire.Village) []wire.Village {
	k := doubles(len(list), func(i int) (string, string) { return list[i].ID, list[i].Name })
	out := []wire.Village{}
	for _, v := range list {
		id, err := villagename.ParseID(v.ID)
		if err != nil || len(out) == maxVillages || !l.good(k, id, v.Name) {
			continue
		}
		v.ID = id
		out = append(out, v)
	}
	l.leftOut("villages", len(list)-len(out))
	return out
}

// leftOut writes it down, once in a minute. Only the reader calls it.
func (l *Link) leftOut(what string, n int) {
	if n == 0 || time.Since(l.complained) < time.Minute {
		return
	}
	l.complained = time.Now()
	l.lines.printf("village link: %d %s in the list of the coordinator are left out: a bad name, id, address or code, one that is there twice, our own, or too many", n, what)
}

// arrivals is the messages that wait for the worker. All of it needs Link.mu.
type arrivals struct {
	waiting  []message
	bytes    int
	villages map[string]*sender
	turns    int
}

// sender is a village of which something waits, or is worked on.
type sender struct {
	messages, bytes int
	turn            int // when it had its last turn, or when it came
}

// from is the village that a message is from, or "" for a word of the coordinator.
func (m message) from() string {
	if in, ok := m.in.(wire.Message); ok {
		return in.From
	}
	return ""
}

// add takes a message. It returns how many messages are lost by that: this one when its village
// has too much here already, or the last ones of the villages with the most.
func (a *arrivals) add(m message, l limits) (lost int) {
	if a.villages == nil {
		a.villages = map[string]*sender{}
	}
	of := a.villages[m.from()]
	if of == nil {
		of = &sender{turn: a.turns} // not before those who wait already
	}
	if of.messages >= l.inFramesOfOne || of.bytes+m.size > l.queueBytes/2 {
		return 1
	}
	fits := func(a *arrivals) bool { return len(a.waiting) < l.inFrames && a.bytes+m.size <= l.queueBytes }
	if !fits(a) {
		// On a copy, or others could lose their messages for one that has no room all the same.
		rest := a.clone()
		for !fits(rest) {
			most := rest.mostOf()
			if most < 0 {
				return 1
			}
			if with := rest.villages[rest.waiting[most].from()]; with.messages <= of.messages+1 && with.bytes <= of.bytes+m.size {
				return 1 // nobody has more than this one
			}
			gone := rest.waiting[most]
			rest.waiting = slices.Delete(rest.waiting, most, most+1)
			rest.done(gone)
			lost++
		}
		*a = *rest
		if there := a.villages[m.from()]; there != nil {
			of = there
		}
	}
	a.villages[m.from()] = of
	a.waiting = append(a.waiting, m)
	a.bytes += m.size
	of.messages++
	of.bytes += m.size
	return lost
}

func (a *arrivals) clone() *arrivals {
	c := &arrivals{waiting: slices.Clone(a.waiting), bytes: a.bytes, turns: a.turns, villages: map[string]*sender{}}
	for village, of := range a.villages {
		same := *of
		c.villages[village] = &same
	}
	return c
}

// mostOf is the last message of the village that has the most, or -1.
func (a *arrivals) mostOf() int {
	most := -1
	for i, m := range a.waiting {
		if most < 0 {
			most = i
			continue
		}
		this, that := a.villages[m.from()], a.villages[a.waiting[most].from()]
		if this == that || this.messages > that.messages || this.messages == that.messages && this.bytes > that.bytes {
			most = i
		}
	}
	return most
}

// next is the oldest message of the village that has waited longest for its turn. The message
// stays counted until done, because it is still in memory.
func (a *arrivals) next() (message, bool) {
	at := -1
	for i, m := range a.waiting {
		if at < 0 || a.villages[m.from()].turn < a.villages[a.waiting[at].from()].turn {
			at = i
		}
	}
	if at < 0 {
		return message{}, false
	}
	m := a.waiting[at]
	a.waiting = slices.Delete(a.waiting, at, at+1)
	a.turns++
	a.villages[m.from()].turn = a.turns
	return m, true
}

func (a *arrivals) done(m message) {
	of := a.villages[m.from()]
	a.bytes -= m.size
	of.bytes -= m.size
	if of.messages--; of.messages == 0 {
		delete(a.villages, m.from())
	}
}
