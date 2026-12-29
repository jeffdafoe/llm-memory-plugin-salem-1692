package coordinator

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// travelers.go — who is traveling (LLM-1604). The home of a traveler and the village that
// has him each tell their half, and the two are compared by the id of the journey.
//
// It is for somebody who looks, and nothing is decided by it. The villages repair what is
// wrong between themselves, and the home is the authority on its people (LLM-1546). Who
// travels is in memory only: in no table and no log. The daily numbers have no names.

var askTravelers = &question{name: wire.AskTravelers, most: 256 << 10, read: readTravelers, join: joinTravelers, keep: keepTravelers}

const (
	// maxKindsInPurse and maxKindLetters are for what a village says that somebody has. Nobody
	// has more than some 70 kinds of goods.
	maxKindsInPurse, maxKindLetters = 200, 60
	maxCoinsInPurse                 = 1 << 31
	// shownJourneys is how many a read shows, the faults first.
	shownJourneys = 1000
)

// allTravelers is the pieces of one answer (wire.Travelers) that are here.
type allTravelers struct {
	wire.Travelers
	seen map[[3]string]bool // the list, the village and the trip
}

// joinTravelers adds a piece. A journey is of one person, so it can be in a list only once.
func joinTravelers(before, piece any) (any, string, bool) {
	all, more := &allTravelers{seen: map[[3]string]bool{}}, piece.(wire.Travelers) // from readTravelers
	if before != nil {
		all = before.(*allTravelers)
	}
	first := func(list, village, trip string) bool {
		key := [3]string{list, village, trip}
		was := all.seen[key]
		all.seen[key] = true
		return !was || trip == ""
	}
	for _, t := range more.Away {
		if !first("away", t.Village, t.Trip) {
			return nil, "", false
		}
	}
	for _, t := range more.Guests {
		if !first("guest", t.Village, t.Trip) {
			return nil, "", false
		}
	}
	for _, e := range more.Ended {
		if !first("ended", e.Village, e.Trip) {
			return nil, "", false
		}
	}
	all.Away, all.Guests = append(all.Away, more.Away...), append(all.Guests, more.Guests...)
	all.Ended = append(all.Ended, more.Ended...)
	all.Refused, all.Overdue = more.Refused, more.Overdue
	return all, more.Next, true
}

// travels is what a village said last.
type travels struct {
	at           time.Time // zero: it never said anything
	away, guests []wire.Traveler
	// ended is the journeys of its people that ended in the last minutes. A village says each of
	// them for some minutes, so it comes in many answers. LLM-1640 reads it.
	ended []wire.Ended
	// journeys are those of its own people, for the numbers: key → a player. It is nil until
	// the first answer after a start of the service. That one only shows who is away already.
	journeys map[string]bool
	// run is the engine that said it, and refused and overdue its counts (wire.Travelers).
	run              string
	refused, overdue int

	// asked is the connection over which it was asked last, and problem is why there was no
	// good answer then, or "".
	asked   *link
	problem string
}

func keepTravelers(h *hub, l *link, answer any, problem string) {
	v := l.village
	v.travels.asked, v.travels.problem = l, problem
	if problem != "" {
		return // what it said last stays, with its time
	}
	said := answer.(*allTravelers)           // from joinTravelers
	if was := &v.travels; !was.at.IsZero() { // or it is not known what is counted already
		refused, overdue := said.Refused, said.Overdue
		if l.report.Run == was.run {
			refused, overdue = refused-was.refused, overdue-was.overdue
		}
		if refused > 0 {
			h.diary.count(v, numJourneysRefused, refused)
		}
		if overdue > 0 {
			h.diary.count(v, numJourneysOverdue, overdue)
		}
	}
	v.travels.run, v.travels.refused, v.travels.overdue = l.report.Run, said.Refused, said.Overdue
	now := map[string]bool{}
	for _, t := range said.Away {
		if t.Trip != "" {
			now["trip "+t.Trip+" to "+t.Village] = t.Player
		} else {
			now["person "+t.Person] = t.Player
		}
	}
	h.countJourneys(v, now)
	v.travels.at, v.travels.away, v.travels.guests, v.travels.journeys = h.diary.now().UTC(), said.Away, said.Guests, now
	v.travels.ended = said.Ended
}

// countJourneys compares who is away now with who was away at the answer before.
func (h *hub) countJourneys(v *village, now map[string]bool) {
	before := v.travels.journeys
	who := map[bool]string{false: "villagers", true: "players"}
	if before != nil {
		for journey, player := range now {
			if _, was := before[journey]; !was {
				h.diary.count(v, numJourneysStarted+who[player], 1)
			}
		}
		for journey, player := range before {
			if _, is := now[journey]; !is {
				h.diary.count(v, numJourneysEnded+who[player], 1)
			}
		}
	}
	if len(now) > 0 {
		h.diary.of(dayOf(h.diary.now()), v.Name, "").add(numbers{numMostAway: float64(len(now))})
	}
}

// goodPurse checks what a village says that somebody has. nil is fine: it does not say.
func goodPurse(p *wire.Purse) bool {
	if p == nil {
		return true
	}
	if p.Coins < 0 || p.Coins > maxCoinsInPurse || len(p.Goods) > maxKindsInPurse {
		return false
	}
	for kind, n := range p.Goods {
		if kind == "" || len(kind) > maxKindLetters || n < 0 || n > maxCoinsInPurse {
			return false
		}
	}
	return true
}

// readTravelers checks one piece of what a village said: it can be anything.
func readTravelers(answer json.RawMessage) (any, bool) {
	var said wire.Travelers
	// A list that is missing is not an empty one: it would look as if all were back.
	if json.Unmarshal(answer, &said) != nil || said.Away == nil || said.Guests == nil ||
		min(said.Refused, said.Overdue) < 0 || max(said.Refused, said.Overdue) > 1e6 ||
		said.Next != "" && !idShape.MatchString(said.Next) {
		return nil, false
	}
	for i := range said.Ended {
		e := &said.Ended[i]
		id, err := villagename.ParseID(e.Village)
		if err != nil || !idShape.MatchString(e.Trip) || !goodPurse(e.Took) || !goodPurse(e.Brought) ||
			e.How != "back" && e.How != "refused" && e.How != "silent" {
			return nil, false
		}
		e.Village = id
	}
	for i, list := range [][]wire.Traveler{said.Away, said.Guests} {
		guests := i == 1
		for i := range list {
			t := &list[i]
			if t.Village != "" {
				id, err := villagename.ParseID(t.Village)
				if err != nil {
					return nil, false
				}
				t.Village = id
			}
			if n := utf8.RuneCountInString(t.Name); n == 0 || n > 100 ||
				t.Trip != "" && !idShape.MatchString(t.Trip) || !idShape.MatchString(t.Person) ||
				guests && (t.Trip == "" || t.Village == "") || // of a guest both are known
				!goodPurse(t.Took) || !goodPurse(t.Has) {
				return nil, false
			}
		}
	}
	return said, true
}

// What the two halves of a journey make.
const (
	stateThere    = "there"      // both know him
	stateOnTheWay = "on_the_way" // only his home does, or he was lost on the way
	stateOnlyHost = "only_host"  // his home does not: he could be in two places
	stateConflict = "conflict"   // both know the journey, but of two different people
	stateUnknown  = "unknown"    // one of the two cannot be asked, so nothing can be said
)

// Journey is one journey, for whoever looks.
type Journey struct {
	State string `json:"state"`
	// Fault: the two villages do not agree, and not only for the short time that is normal,
	// because the two answers are not from the same moment.
	Fault        bool      `json:"fault"`
	DiffersSince time.Time `json:"differs_since,omitzero"`
	Message      string    `json:"message,omitempty"`
	Name         string    `json:"name"`
	Player       bool      `json:"player"`
	From         string    `json:"from"` // the name of his village, "" if it is not known here
	To           string    `json:"to"`   // where he goes or is, the same
	Since        time.Time `json:"since,omitzero"`
	Trip         string    `json:"trip,omitempty"`
	// Held: he is held still in the other village (wire.Traveler).
	Held bool `json:"held,omitempty"`
}

// journeyKey has both villages in it. A village can tell only its own half, so with a false
// trip it makes a false journey of its own, and does not change one of two others.
type journeyKey struct{ home, host, trip string }

// notAsked is why the answer of a village does not count now, or "".
func (h *hub) notAsked(v *village) string {
	switch t := &v.travels; {
	case v.link == nil:
		return v.Name + " is not connected"
	case t.asked != v.link:
		return v.Name + " has not been asked yet"
	case t.problem != "":
		return fmt.Sprintf("%s gave no good answer (%s)", v.Name, t.problem)
	}
	return ""
}

// journeys puts the two halves together, faults first.
func (h *hub) journeys() []Journey {
	byID := map[string]*village{}
	for _, v := range h.villages {
		if v.VillageID != "" {
			byID[v.VillageID] = v
		}
	}
	type halves struct{ home, host *wire.Traveler }
	all := map[journeyKey]*halves{}
	half := func(key journeyKey) *halves {
		if all[key] == nil {
			all[key] = &halves{}
		}
		return all[key]
	}
	list := []Journey{}
	for id, v := range byID {
		for i := range v.travels.away {
			t := &v.travels.away[i]
			if t.Trip == "" || t.Village == "" {
				// It cannot be compared.
				list = append(list, Journey{
					State: stateUnknown, Message: v.Name + " does not say which journey it is, or where to",
					Name: t.Name, Player: t.Player, From: v.Name, Since: t.Since, Trip: t.Trip,
				})
				continue
			}
			half(journeyKey{id, t.Village, t.Trip}).home = t
		}
		for i := range v.travels.guests {
			t := &v.travels.guests[i]
			half(journeyKey{t.Village, id, t.Trip}).host = t
		}
	}
	now := h.diary.now().UTC()
	differs := map[journeyKey]time.Time{}
	for key, both := range all {
		home, host := byID[key.home], byID[key.host]
		t := both.home // whose word goes first
		if t == nil {
			t = both.host
		}
		j := Journey{Name: t.Name, Player: t.Player, Since: t.Since, Trip: t.Trip}
		if both.host != nil {
			j.Held = both.host.Held
			if j.Since.IsZero() {
				j.Since = both.host.Since
			}
		}
		missing := ""
		for _, end := range []struct {
			v    *village
			name *string
		}{{home, &j.From}, {host, &j.To}} {
			why := "the other village is not known here"
			if end.v != nil {
				*end.name = end.v.Name
				why = h.notAsked(end.v)
			}
			if missing == "" {
				missing = why
			}
		}
		switch {
		case missing != "":
			j.State, j.Message = stateUnknown, missing
		case both.home != nil && both.host != nil && both.home.Person != both.host.Person:
			j.State, j.Message = stateConflict, j.To+" says that this is the journey of "+both.host.Name
		case both.home != nil && both.host != nil:
			j.State = stateThere
		case both.home != nil:
			j.State, j.Message = stateOnTheWay, "only "+j.From+" knows of this journey"
		default:
			j.State, j.Message = stateOnlyHost, "only "+j.To+" knows of this journey"
		}
		// When nothing can be said, the time starts again: after a break the two need a
		// moment to put things right.
		if j.State != stateThere && j.State != stateUnknown {
			since, before := h.differs[key]
			if !before {
				since = now
			}
			differs[key] = since
			j.DiffersSince = since
			j.Fault = now.Sub(since) >= h.limits.fault
		}
		list = append(list, j)
	}
	h.differs = differs
	slices.SortFunc(list, func(a, b Journey) int {
		if a.Fault != b.Fault {
			if a.Fault {
				return -1
			}
			return 1
		}
		return cmp.Or(a.Since.Compare(b.Since), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Trip, b.Trip))
	})
	return list
}
