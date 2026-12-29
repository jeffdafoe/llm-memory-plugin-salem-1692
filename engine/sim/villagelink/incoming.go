package villagelink

import (
	"context"
	"log"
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
//   - Bytes: over the limit the reader waits, and TCP slows the sender down.
//   - Messages: each one becomes a command of the world, and the world makes a new snapshot of
//     itself after each command. So a flood of them could stop the village. Only so many go on
//     in a second. What is over it waits in a queue, in which each sender has a part of his own:
//     one village that floods us does not push the messages of the others out.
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
	// linesPerMinute is how many lines the coordinator can make us write into the log.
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

// cleanRefusal is a copy that may be shown.
func cleanRefusal(r wire.Refusal) wire.Refusal {
	return wire.Refusal{Refused: Clean(r.Refused, maxWord), Message: Clean(r.Message, maxText), Code: Clean(r.Code, maxWord)}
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

// slowDown is called by the reader for all that came in, and waits when it was too much. The
// connection does not end by that: see ping.
func (l *Link) slowDown(ctx context.Context, bytes int) {
	wait := l.arrived.Spend(max(bytes, wire.MinCost), l.limits.inRate, l.limits.inBurst, time.Now())
	if wait <= 0 {
		return
	}
	select {
	case <-ctx.Done():
	case <-time.After(wait):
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
	if err != nil || parsed != name || k.names[villagename.Key(name)] > 1 || villagename.Key(name) == villagename.Key(l.config.VillageName) {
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
	l.lines.printf("village link: %d %s in the list of the coordinator are left out: a bad name or id, one that is there twice, our own, or more than %d", n, what, maxVillages)
}

// arrivals is the messages that wait for the worker. All of it needs Link.mu.
type arrivals struct {
	waiting []message
	bytes   int
	from    map[string]int // how many messages wait, and how many bytes, by village
	size    map[string]int
}

// sender is the village that a message is from, or "" for a word of the coordinator.
func (m message) sender() string {
	if in, ok := m.in.(wire.Message); ok {
		return in.From
	}
	return ""
}

// add takes a message, or says that there is no room for it.
func (a *arrivals) add(m message, l limits) bool {
	from := m.sender()
	if len(a.waiting) >= l.inFrames || a.bytes+m.size > l.queueBytes ||
		a.from[from] >= l.inFramesOfOne || a.size[from] > 0 && a.size[from]+m.size > l.queueBytes/2 {
		return false
	}
	if a.from == nil {
		a.from, a.size = map[string]int{}, map[string]int{}
	}
	a.waiting = append(a.waiting, m)
	a.bytes += m.size
	a.from[from]++
	a.size[from] += m.size
	return true
}

// next is the oldest message. It stays counted until done, because it is still in memory.
func (a *arrivals) next() (message, bool) {
	if len(a.waiting) == 0 {
		return message{}, false
	}
	m := a.waiting[0]
	a.waiting = slices.Delete(a.waiting, 0, 1)
	return m, true
}

func (a *arrivals) done(m message) {
	from := m.sender()
	a.bytes -= m.size
	a.size[from] -= m.size
	if a.from[from]--; a.from[from] == 0 {
		delete(a.from, from)
		delete(a.size, from)
	}
}
