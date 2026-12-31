package sim

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"
)

// journey.go — LLM-1546: a person goes to another village and comes back, and is never in two
// villages at once, never lost and never robbed. Also when an engine dies in the middle, when
// messages come late, twice or not at all, and when a village is restored from a backup.
//
// His own village (home) decides where he is. The other one (host) has him as a guest.
//
//	home                                  host
//	SendAway, a trip, SAVE
//	   journey_guest ------------------->
//	   <------------------- journey_lease    may he be here?
//	   journey_leased ------------------>    he comes in, SAVE
//	   <---------------------- journey_in
//	   <------------------- journey_lease    each minute, one list of all guests from there
//	   <----------------- journey_carries    after each save in which somebody has something else
//	   <-------------------- journey_back    he has left, SAVED
//	   he is home, SAVE
//	   journey_closed ------------------>
//
// Four rules make it safe:
//
//  1. A village says only what it has saved. All messages are made from World.journeys.saved,
//     the people of the last good save, and not from the world. So a crash cannot take back
//     something that the other village has heard.
//  2. What needs an answer is said again until the answer is there. So each message can come
//     twice, or after the matter is over, and must do no harm then.
//  3. Whatever the host says of a trip that is not open at home, the answer is
//     journey_closed. Then the host takes him out.
//  4. A guest is here on a lease that the host must ask for. It is good for LeaseTime from the
//     moment of the ask. When it is over he is taken out of the world and held still. The home
//     takes him back by itself no sooner than HomeWait after its last answer.
//
// The home's part is in journey_home.go, the host's in journey_host.go, what is said in lists
// in journey_lists.go, and what a person carries over the road in journey_goods.go. Nothing here
// knows of a network: the engine (cmd/engine/village_journeys.go) gives the messages to the link.
// The walk tables are on LLM-1546 and LLM-1641.

const (
	// LeaseTime is how long an answer of his home is good for, from the moment of the ask.
	LeaseTime = 10 * time.Minute
	// HomeWait is how long after its last answer the home may take him back by itself. The
	// lease began before that answer, so it always ends first. The rest is for a host whose
	// world is slow. It is also the wait after a restore (wire.RestoreWait).
	HomeWait = 15 * time.Minute
	// SilentHost is when a villager comes home by himself, because the other village has not
	// said anything of him for so long.
	SilentHost = 48 * time.Hour // and when a guest who is held is sent home, if there is a road again
	// JourneyTick is how often TendJourneys runs.
	JourneyTick = 5 * time.Second

	leaseEvery = time.Minute      // how often the host asks for the guests who are here
	sayEvery   = 15 * time.Second // and how often anything else is said again
)

// The limits, when the owner has set none (settings with the same names). One of our villagers
// has some tens of coins, and an invented merchant up to 200.
const (
	DefaultGuestsMaxPresent     = 5
	DefaultGuestsMaxNewPerDay   = 20
	DefaultGuestMaxCoins        = 300
	DefaultGuestMaxGoods        = 40
	DefaultJourneyMaxCoins      = 500
	DefaultJourneyMaxGoods      = 60
	DefaultPlayerJourneysPerDay = 6
)

// The kinds of the messages. They must fit the coordinator's rule for a kind.
const (
	journeyGuest    = "journey_guest"     // home: he is on his way, with all that he has
	journeyLeased   = "journey_leased"    // home: who of a list may be there (journey_lists.go)
	journeyClosed   = "journey_closed"    // home: he is not on this trip
	journeyRecall   = "journey_recall"    // home: send him back
	journeyLease    = "journey_lease"     // host: may these be here?
	journeyIn       = "journey_in"        // host: he is here
	journeyRefused  = "journey_refused"   // host: he cannot come in
	journeyCarries  = "journey_carries"   // host: what some have now
	journeyBack     = "journey_back"      // host: he has left, with all that he has
	journeyAskTerms = "journey_ask_terms" // home: what may a guest bring?
	journeyTerms    = "journey_terms"     // host: this
	journeyDoor     = "journey_door"      // home: this code opens the door for him (journey_player.go)
	journeyDoorOpen = "journey_door_open" // host: it does
)

// JourneyKinds is every kind that HearJourney knows.
var JourneyKinds = []string{
	journeyGuest, journeyLeased, journeyClosed, journeyRecall, journeyLease,
	journeyIn, journeyRefused, journeyCarries, journeyBack, journeyAskTerms, journeyTerms,
	journeyDoor, journeyDoorOpen, VisitDayHad,
}

// JourneyBody is the body of every message. Each kind uses a part of it. What comes from
// another village can be anything.
type JourneyBody struct {
	Trip string `json:"trip,omitempty"`

	// Who he is: journey_guest.
	Person ActorID  `json:"person,omitempty"` // his id at home
	Name   string   `json:"name,omitempty"`   // as at home
	Look   SpriteID `json:"look,omitempty"`
	Nights int      `json:"nights,omitempty"` // how long he means to stay
	Shop   string   `json:"shop,omitempty"`   // the name of his shop
	// A player: his login at home, and the layers of his look (wardrobe.go).
	Login  string          `json:"login,omitempty"`
	Layers json.RawMessage `json:"layers,omitempty"`

	// What he has: journey_guest, journey_back.
	Coins int             `json:"coins,omitempty"`
	Pack  []JourneyGoods  `json:"pack,omitempty"`
	Needs map[NeedKey]int `json:"needs,omitempty"`

	// Ask is a random value of one journey_lease. Its journey_leased has it too, so the host
	// knows which list it was, and when it asked.
	Ask string `json:"ask,omitempty"`
	// Trips is the list of a journey_lease. Here: they are guests whom the host has saved, and
	// nobody who waits to come in.
	Trips []string `json:"trips,omitempty"`
	Here  bool     `json:"here,omitempty"`
	// May and Heard have a letter and a number for each line of that list: journey_leased. The
	// number is that of the last word about his goods that the home has heard.
	May   string  `json:"may,omitempty"`
	Heard []int64 `json:"heard,omitempty"`
	// Goods is what some of the guests have now: journey_carries.
	Goods []TripGoods `json:"goods,omitempty"`
	// Reason is why he is refused, one of the Refused words of journey_host.go.
	Reason string `json:"reason,omitempty"`
	// Fog: he has not walked, a fog has brought him home (guest_fog.go): journey_back.
	Fog bool `json:"fog,omitempty"`
	// Day is the day of a visit that is saved at home: visit_day_had (visit_days.go).
	Day string `json:"day,omitempty"`

	// journey_terms: what a guest may bring.
	Kinds []ItemKind `json:"kinds,omitempty"` // shared goods, the same in every village
	// OwnKinds are the goods of the village that says this: somebody can bring one of them back.
	// VillageGoods is how many kinds he may bring that belong to any other village (LLM-1683).
	// An engine from before that says neither, and does not know such goods.
	OwnKinds     []ItemKind `json:"own_kinds,omitempty"`
	VillageGoods int        `json:"village_goods,omitempty"`
	MaxCoins     int        `json:"max_coins,omitempty"`
	MaxGoods     int        `json:"max_goods,omitempty"` // of each kind
	// Players: this village takes players too. One from before LLM-1552 does not say it, and
	// would let him in as a villager.
	Players bool `json:"players,omitempty"`

	// Door is the hash of a door code: journey_door, journey_door_open.
	Door string `json:"door,omitempty"`
}

// JourneyMessage is a message to another village.
type JourneyMessage struct {
	To, Kind string
	Body     JourneyBody
}

// JourneyStep is what the engine has to do after one of the journey commands.
type JourneyStep struct {
	Say []JourneyMessage
	// Save: somebody waits for the next save, so it should not wait for its minute.
	Save bool
	// Dress is the look of a player who may come in. Its row must be in the database before
	// the world has somebody who wears it. Then GuestDressed lets him in.
	Dress *GuestDress
	// Learn are goods of other villages that this one does not know yet. They must be in the
	// database before the world has one of them. Then GoodsLearned goes on with the message that
	// brought them (journey_village_goods.go).
	Learn *GoodsToLearn
}

// tripKey names a trip. The village belongs to it: another village could use the same id.
type tripKey struct{ village, trip string }

// journeys is what the world keeps of the journeys, in memory only. World goroutine.
type journeys struct {
	// saved is the people of the last good save who are on a journey or were on one in the last
	// days: our own, the guests who are here, and the guests who have left. They are copies, and
	// nobody changes them. savedNumber is the number of that save.
	saved       map[ActorID]*Actor
	savedNumber int64
	// began is the first time that anything was asked of the journeys in this process.
	began    time.Time
	sessions map[string]string    // the last known session of the road to a village
	said     map[saying]time.Time // when something was said last
	save     bool

	// At home, by trip:
	answered map[string]time.Time // the last journey_leased
	unleased map[string]bool      // began in this process, and no journey_leased went out yet
	there    map[string]bool      // the host has said in this session that he is there
	recalled map[string]bool
	terms    map[string]JourneyBody     // journey_terms, by village
	refused  int                        // journeys that the host refused
	overdue  int                        // journeys that ended without a journey_back
	knocks   map[string]*knock          // the door code that a player waits for
	ends     map[ActorID]JourneyEnd     // how the last journey of a player ended, for an hour
	began24  map[ActorID][]time.Time    // when each player began a journey, of the last 24 hours
	turns    map[ActorID]*travelerTurns // by person, see traveler_mind.go
	took     map[string]*Purse          // what each one took with him, see journey_ended.go
	ended    []EndedTrip                // the oldest first; never changed in place

	// At the host:
	asks    map[string]*leaseAsk  // each journey_lease that has no answer yet, by its Ask
	listed  map[string]time.Time  // when the list for a village went out last
	askNow  map[string]bool       // the road to it has opened again since
	leases  map[tripKey]time.Time // the moment of the newest ask that was answered
	waiting map[tripKey]waitingGuest
	numbers map[tripKey]int64 // the number of the last goods that his home has heard
	letIn   []time.Time       // when guests came in, of the last 24 hours
	carries map[tripKey]carried
	silent  map[tripKey]mindSilence // see traveler_mind.go
	// today is the day of UTC as DaysToTell has last seen it, and todayFrom the number of the
	// newest save then. Any later save has all of the days before.
	today     string
	todayFrom int64
	leaving   map[tripKey]time.Time // when he goes, wherever he is then
	fogs      map[ActorID]GuestFog  // of those who are called home and are still here
	inFog     map[tripKey]bool      // who has gone home in it, for journey_back
	gone      map[string]GuestGone  // by the hash of his session, see GuestGone
	doors     map[string]door       // by the hash of the code
	answers   map[string]answers    // by village
	lists     map[string]answers    // the same for lists, see listsPerMinute
}

// answersPerMinute is how many messages one village can make us say in a minute. All villages
// share our end of the link, and one that floods us may not keep the leases of the others from
// going out. What is not said now is asked again.
const answersPerMinute = 300

// answers is how many there were in the minute that began at since.
type answers struct {
	since time.Time
	n     int
}

// within counts n messages of a village, and reports whether it is still within its limit for
// this minute.
func within(limit int, counts map[string]answers, village string, n int, now time.Time) bool {
	a := counts[village]
	if a.since.IsZero() || longestSince(a.since, now) >= time.Minute {
		a = answers{since: now}
	}
	a.n += n
	counts[village] = a
	return a.n <= limit
}

// saying is one thing that is said again and again.
type saying struct {
	kind string
	tripKey
}

func (w *World) journeysNow(now time.Time) *journeys {
	j := &w.journeys
	if j.began.IsZero() {
		j.began = now
		j.sessions, j.said = map[string]string{}, map[saying]time.Time{}
		j.answered, j.unleased, j.there = map[string]time.Time{}, map[string]bool{}, map[string]bool{}
		j.recalled, j.terms = map[string]bool{}, map[string]JourneyBody{}
		j.took = map[string]*Purse{}
		j.asks, j.leases = map[string]*leaseAsk{}, map[tripKey]time.Time{}
		j.waiting, j.numbers = map[tripKey]waitingGuest{}, map[tripKey]int64{}
		j.listed, j.askNow, j.lists = map[string]time.Time{}, map[string]bool{}, map[string]answers{}
		j.carries, j.leaving = map[tripKey]carried{}, map[tripKey]time.Time{}
		j.fogs, j.inFog, j.gone = map[ActorID]GuestFog{}, map[tripKey]bool{}, map[string]GuestGone{}
		j.knocks, j.ends, j.doors = map[string]*knock{}, map[ActorID]JourneyEnd{}, map[string]door{}
		j.began24, j.answers = map[ActorID][]time.Time{}, map[string]answers{}
		j.turns, j.silent = map[ActorID]*travelerTurns{}, map[tripKey]mindSilence{}
	}
	return j
}

// longestSince and shortestSince measure by two clocks, when both times have both: the
// steady one, which nobody can set, and the one on the wall, which goes on while the machine
// sleeps. For the end of a lease the longer time counts, and for the right to take him back
// the shorter one. So a clock that is wrong can only make them wait.
func longestSince(t, now time.Time) time.Duration {
	return max(now.Sub(t), now.Round(0).Sub(t.Round(0))) // Round(0) takes the steady clock off
}

func shortestSince(t, now time.Time) time.Duration {
	return min(now.Sub(t), now.Round(0).Sub(t.Round(0)))
}

// trip is his journey to another village, or nil. Also for a nil actor.
func (a *Actor) trip() *Trip {
	if a == nil || a.Away == nil {
		return nil
	}
	return a.Away.Trip
}

func (a *Actor) isAway(status AwayStatus) bool {
	return a != nil && a.Away != nil && a.Away.Status == status
}

// guestKey is the trip on which a guest is, or was.
func (a *Actor) guestKey() tripKey { return tripKey{a.Guest.VillageID, a.Guest.Trip} }

// onJourney picks the people whom journeys.saved has: those on a journey, and those whose visit
// is not long ago.
func onJourney(everybody ...map[ActorID]*Actor) map[ActorID]*Actor {
	out := map[ActorID]*Actor{}
	for _, people := range everybody {
		for id, a := range people {
			if a != nil && (a.Guest != nil || a.trip() != nil || len(a.Visits) > 0) {
				out[id] = a
			}
		}
	}
	return out
}

// loadJourneys is a part of FinalizeLoad: what was loaded is what is saved.
func (w *World) loadJourneys() {
	saved := onJourney(w.Actors, w.AwayActors)
	for id, a := range saved {
		saved[id] = CloneActor(a)
	}
	w.journeys = journeys{saved: saved, savedNumber: w.Environment.SaveNumber}
}

// JourneysSaved must run after each good save, with what was saved. It answers what waited
// for the save. cp may not be changed any more.
//
// The rows that waited for this save (held_rows.go) go to the action log in the same command.
// So whoever sees by savedNumber that a day may be told finds all its rows given to the log.
func JourneysSaved(cp *CheckpointSnapshot, now time.Time) Command {
	saved, haveRows := onJourney(cp.Actors, cp.AwayActors), actorsWithRows(cp.Actors, cp.AwayActors)
	return Command{Fn: func(w *World) (any, error) {
		w.releaseRows(haveRows)
		j := w.journeysNow(now)
		before := j.saved
		j.saved, j.savedNumber = saved, cp.Environment.SaveNumber
		var step JourneyStep
		for _, id := range slices.Sorted(maps.Keys(before)) {
			if t := before[id].trip(); t != nil && (saved[id].trip() == nil || saved[id].trip().ID != t.ID) {
				step.say(t.VillageID, journeyClosed, JourneyBody{Trip: t.ID}) // he is home
			}
		}
		goods, names := map[string][]TripGoods{}, map[string]string{}
		for _, id := range slices.Sorted(maps.Keys(saved)) {
			is, was := saved[id], before[id]
			if is.Guest != nil && !is.isAway(AwayLeft) && (was == nil || was.Guest == nil || was.guestKey() != is.guestKey()) {
				step.say(is.Guest.VillageID, journeyIn, JourneyBody{Trip: is.Guest.Trip})
			}
			// Only a save can change what may be told of his goods. They go before the list, so
			// the answer to that says that they were heard.
			if g := w.goodsToTell(w.anyActor(id), false, names); g != nil {
				goods[is.Guest.VillageID] = append(goods[is.Guest.VillageID], *g)
			}
			for _, v := range is.Visits {
				if i := was.visitOn(v.Trip); is.Guest == nil && v.Told != "" && (i < 0 || was.Visits[i].Told < v.Told) {
					step.say(v.VillageID, VisitDayHad, JourneyBody{Trip: v.Trip, Day: v.Told})
				}
			}
		}
		said := 0
		for _, village := range slices.Sorted(maps.Keys(goods)) {
			said += sayGoods(village, goods[village], goodsAtOnce-said, &step)
		}
		w.sayWhatIsDue(now, &step)
		return w.finishStep(step), nil
	}}
}

// TendJourneys does what time brings: it ends leases, sends home whoever must go, and says
// again what has no answer. The engine calls it each JourneyTick while it has a link.
func TendJourneys(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		w.journeysNow(now)
		w.tendGuests(now)
		var step JourneyStep
		w.tendVillageGoods(now, &step)
		w.sayWhatIsDue(now, &step)
		return w.finishStep(step), nil
	}}
}

// HearJourneyBody works on a message from another village, which ReadJourney has read. The error
// is for the log.
func HearJourneyBody(from, kind string, body JourneyBody, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		j := w.journeysNow(now)
		if w.isStranger(from) {
			return JourneyStep{}, fmt.Errorf("a %s from a village behind an old sign", kind)
		}
		w.openRoads()
		if kind == journeyLease || kind == journeyCarries {
			// Counted before the work, because a list can be long. A village that brings many people
			// has used up its answers, and the lists of those who are here may not wait for that.
			limit, counts := answersPerMinute, j.answers
			if isList(kind, body) {
				limit, counts = listsPerMinute, j.lists
			}
			if !within(limit, counts, from, 1, now) {
				return JourneyStep{}, nil
			}
			return w.hearJourney(from, kind, body, now)
		}
		step, err := w.hearJourney(from, kind, body, now)
		if len(step.Say) > 0 && !within(answersPerMinute, j.answers, from, len(step.Say), now) {
			step.Say = nil
		}
		return step, err
	}}
}

func (w *World) hearJourney(from, kind string, b JourneyBody, now time.Time) (JourneyStep, error) {
	if learn := w.toLearn(from, kind, b, now); learn != nil {
		return w.finishStep(JourneyStep{Learn: learn}), nil
	}
	return w.workOnJourney(from, kind, b, now)
}

// workOnJourney is hearJourney when all goods in the message are known that can be.
func (w *World) workOnJourney(from, kind string, b JourneyBody, now time.Time) (JourneyStep, error) {
	j := w.journeysNow(now)
	var step JourneyStep
	switch kind {
	case journeyAskTerms:
		step.say(from, journeyTerms, w.termsForGuests(from))
		return w.finishStep(step), nil
	case journeyTerms:
		j.terms[from] = b
		return w.finishStep(step), nil
	case journeyLease:
		err := w.homeHearsList(from, b, now, &step)
		return w.finishStep(step), err
	case journeyLeased:
		w.hostHearsAnswer(from, b, now, &step)
		return w.finishStep(step), nil
	case journeyCarries:
		w.homeHearsGoods(from, b.Goods, now)
		return w.finishStep(step), nil
	}
	trip, err := ParseVillageID(b.Trip) // it has the rule for the shape of a UUID
	if err != nil || trip == neverHere {
		return JourneyStep{}, fmt.Errorf("a %s without a trip", kind)
	}
	b.Trip = trip
	switch kind {
	case journeyIn, journeyRefused, journeyBack, journeyDoorOpen:
		w.homeHears(from, kind, b, now, &step)
	case journeyGuest, journeyClosed, journeyRecall, journeyDoor:
		w.hostHears(from, kind, b, now, &step)
	case VisitDayHad:
		w.hearDayHad(from, b, now)
	default:
		return JourneyStep{}, fmt.Errorf("a journey message of the kind %q", kind)
	}
	return w.finishStep(step), nil
}

func (s *JourneyStep) say(to, kind string, b JourneyBody) {
	s.Say = append(s.Say, JourneyMessage{To: to, Kind: kind, Body: b})
}

// finishStep leaves out what cannot go over the road now, and takes the wish for a save.
func (w *World) finishStep(step JourneyStep) JourneyStep {
	open := w.roadsPassable()
	step.Say = slices.DeleteFunc(step.Say, func(m JourneyMessage) bool { return !open[m.To] })
	step.Save, w.journeys.save = w.journeys.save, false
	return step
}

// due reports whether it is time to say something, and takes it as said.
func (j *journeys) due(kind string, key tripKey, every time.Duration, now time.Time) bool {
	s := saying{kind, key}
	if last, ok := j.said[s]; ok && now.Sub(last) < every {
		return false
	}
	j.said[s] = now
	return true
}

// openRoads returns the villages to which a road is open, and starts over with each whose road
// has another session than before. Before a message is worked on too: else the next tick would
// take away again what the first messages of the new session have said.
func (w *World) openRoads() map[string]bool {
	j := &w.journeys
	open := map[string]bool{}
	if roads := w.neighbors.now.Load(); roads != nil {
		// A coordinator can invent villages without an end, so nothing is kept of those that are
		// not there any more.
		gone := func(village string) bool { _, there := roads.roads[village]; return !there }
		maps.DeleteFunc(j.sessions, func(village, _ string) bool { return gone(village) })
		maps.DeleteFunc(j.terms, func(village string, _ JourneyBody) bool { return gone(village) })
		maps.DeleteFunc(j.answers, func(village string, _ answers) bool { return gone(village) })
		maps.DeleteFunc(j.lists, func(village string, _ answers) bool { return gone(village) })
		maps.DeleteFunc(j.listed, func(village string, _ time.Time) bool { return gone(village) })
		maps.DeleteFunc(j.askNow, func(village string, _ bool) bool { return gone(village) })
		for village, r := range roads.roads {
			if !r.open || w.isStranger(village) {
				continue
			}
			open[village] = true
			if j.sessions[village] == r.session {
				continue
			}
			// The road was shut in between. What was on its way is lost, and the other village
			// may be another one now, from a backup. So everything is said again.
			j.sessions[village] = r.session
			maps.DeleteFunc(j.said, func(s saying, _ time.Time) bool { return s.village == village })
			for _, a := range w.AwayActors {
				if t := a.trip(); t != nil && t.VillageID == village {
					delete(j.there, t.ID)
				}
			}
			delete(j.terms, village)
			j.askNow[village] = true // it does not go before those who have waited longer
		}
	}
	return open
}

// sayWhatIsDue says all that waits for an answer, from what is saved.
func (w *World) sayWhatIsDue(now time.Time, step *JourneyStep) {
	j, open := &w.journeys, w.openRoads()
	guests := map[string]*hereFrom{}
	var singles []single
	for _, id := range slices.Sorted(maps.Keys(j.saved)) {
		saved, live := j.saved[id], w.anyActor(id)
		switch t := saved.trip(); {
		case t != nil && open[t.VillageID]:
			if on := live.trip(); on != nil && on.ID == t.ID { // or he is home, and waits for the save
				singles = w.sayAtHome(singles, saved, now, step)
			}
		case saved.Guest != nil && open[saved.Guest.VillageID]:
			if live != nil && live.Guest != nil && live.guestKey() == saved.guestKey() {
				singles = w.sayAtHost(singles, guests, saved, live, step)
			}
		}
	}
	singles = w.sayForWaiting(singles, now, open, step)
	w.sayLists(guests, now, step)
	w.saySingles(singles, now)
	for _, sign := range w.roadSigns() {
		for _, village := range sign.LeadsTo {
			if _, has := j.terms[village]; !has && open[village] && j.due(journeyAskTerms, tripKey{village: village}, 2*sayEvery, now) {
				step.say(village, journeyAskTerms, JourneyBody{})
			}
		}
	}
}

// villageNamed is the name of another village as the coordinator has it, or "".
func (w *World) villageNamed(id string) string {
	return cmp.Or(w.roadTo(w.neighbors.now.Load(), id).name, w.KnownVillages[id].Name)
}

// JourneyTicker is the name under which the ticker of the journeys is watched.
const JourneyTicker = "journeys"

// BeatJourneys says that this ticker is alive.
func (w *World) BeatJourneys() { w.beatTicker(JourneyTicker) }

// sortedGuests is every guest who is here or held, by id.
func (w *World) sortedGuests() []*Actor {
	var out []*Actor
	for _, a := range w.everybody() {
		if a != nil && a.Guest != nil && !a.isAway(AwayLeft) {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(x, y *Actor) int { return cmp.Compare(x.ID, y.ID) })
	return out
}

// journeyCounts is how many journeys of our own people were refused by the other village, and
// how many ended without a word from it, since the engine started.
func (w *World) journeyCounts() (refused, overdue int) {
	return w.journeys.refused, w.journeys.overdue
}
