package sim

import (
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"slices"
	"time"
)

// journey_lists.go — LLM-1641: what goes over the road each minute goes as one list for each
// pair of villages, and not as a message for each guest. A message is a command of the world,
// and the world makes a new snapshot of everybody after each command.
//
//	host                                          home
//	journey_lease    {ask, trips}  ------------>  may these be here?
//	   <------------  journey_leased {ask, may, heard}    one letter and one number for each trip
//	journey_carries  {goods}  ----------------->  what those have now of whom that is not known
//
// The rules of journey.go do not change. Each guest has a yes and a clock of his own, and a list
// is only the way in which they travel:
//
//   - A yes belongs to a line of a list that this village made itself and still has. Whoever came
//     in later has no line, so no yes can be his.
//   - The whole list goes over each time, and never a change of it. So there is nothing that the
//     two villages could remember in two ways after a crash or a restore.
//   - Goods go over once. The answer to the next list says which number the home has heard last. If
//     that is lower than ours, they are said again.
//
// Whoever waits to come in is asked for alone, because he stands at the door in this moment.

const (
	// linesInList is how many guests one list has. After a restart of the host all of them go on
	// in one command of the world, which takes some 20 milliseconds for so many.
	linesInList = 500
	// maxLinesHeard is how many lines a list of another village may have.
	maxLinesHeard = 2000
	// goodsInMessage is when a message with goods is full, in bytes. One person can have more
	// (maxWornCarried), and then he has a message of his own.
	goodsInMessage = 128 << 10

	// What is said at once has a limit. There is room for 64 messages in the link, and after a
	// break everything is due in one moment. What does not go out now is said later: whoever has
	// waited longest goes first, so everybody has his turn.
	//
	// The pieces for one village go out together. So one with more than 10,000 guests goes before
	// the others, and over the limit.
	listsAtOnce            = 20
	goodsAtOnce            = 20
	singlesAtOnce          = 20 // messages about one person
	singlesAtOnceToVillage = 10

	// listsPerMinute is how many lists, and messages with goods, one village may send us.
	listsPerMinute = 300
)

// The letters of a journey_leased.
const (
	mayBeHere = 'y'
	isClosed  = 'c' // he is not on this trip, as journey_closed
	notNow    = 'n' // no yes, and nothing else to say. So is every letter that we do not know
)

// TripGoods is what one person has on his trip: a line of journey_carries.
type TripGoods struct {
	Trip string `json:"trip"`
	// Carries is the number of this word about him. A lower one is older.
	Carries int64          `json:"carries"`
	Coins   int            `json:"coins,omitempty"`
	Pack    []JourneyGoods `json:"pack,omitempty"`
}

// leaseAsk is a journey_lease that has no answer yet.
type leaseAsk struct {
	village string
	trips   []string // in the order of the list. "" is somebody who was refused since
	at      time.Time
	here    bool // these are guests, and nobody who waits to come in
}

// askLeases asks the home of some people if they may be here. The time counts from now.
func (w *World) askLeases(village string, trips []string, here bool, now time.Time, step *JourneyStep) {
	ask := newUUIDv4()
	w.journeys.asks[ask] = &leaseAsk{village: village, trips: slices.Clone(trips), at: now, here: here}
	step.say(village, journeyLease, JourneyBody{Ask: ask, Trips: trips, Here: here})
}

// forgetAsks takes somebody out of all lists that wait for an answer: he was refused, and his
// home has him back as soon as it hears that. A yes that is on its way may not let him in.
func (j *journeys) forgetAsks(key tripKey) {
	for _, ask := range j.asks {
		if ask.village != key.village {
			continue
		}
		for i, trip := range ask.trips {
			if trip == key.trip {
				ask.trips[i] = ""
			}
		}
	}
}

// hereFrom is what a list needs to know of the guests from one village.
type hereFrom struct {
	trips []string
	held  bool // one of them is held, and waits for a yes
}

// sayLists sends each home the list of its people who are here, when it is time for that.
func (w *World) sayLists(guests map[string]*hereFrom, now time.Time, step *JourneyStep) {
	j := &w.journeys
	noAnswer := map[string]bool{}
	for _, ask := range j.asks {
		if ask.here && ask.at.Equal(j.listed[ask.village]) {
			noAnswer[ask.village] = true
		}
	}
	var due []string
	for _, village := range slices.Sorted(maps.Keys(guests)) {
		every := leaseEvery
		if guests[village].held || noAnswer[village] {
			every = sayEvery
		}
		if last, ok := j.listed[village]; !ok || j.askNow[village] || now.Sub(last) >= every {
			due = append(due, village)
		}
	}
	slices.SortStableFunc(due, func(a, b string) int { return j.listed[a].Compare(j.listed[b]) })
	said := 0
	for _, village := range due {
		trips := guests[village].trips
		pieces := (len(trips) + linesInList - 1) / linesInList
		if said > 0 && said+pieces > listsAtOnce {
			continue // the next time, and then before the others
		}
		said += pieces
		// Whoever has the oldest lease goes first. If there is no room for the end of a long list,
		// it is not the same people who miss it each time.
		slices.SortStableFunc(trips, func(a, b string) int {
			return j.leases[tripKey{village, a}].Compare(j.leases[tripKey{village, b}])
		})
		j.listed[village] = now
		delete(j.askNow, village)
		for piece := range slices.Chunk(trips, linesInList) {
			w.askLeases(village, piece, true, now, step)
		}
	}
}

// single is a message about one person that is said again until it has an answer.
type single struct {
	saying
	say func()
}

// saySingles says those that are due. The villages take turns, and of each one whoever has
// waited longest goes first.
func (w *World) saySingles(all []single, now time.Time) {
	j := &w.journeys
	all = slices.DeleteFunc(all, func(s single) bool {
		last, ok := j.said[s.saying]
		return ok && now.Sub(last) < sayEvery
	})
	slices.SortStableFunc(all, func(a, b single) int { return j.said[a.saying].Compare(j.said[b.saying]) })
	turns, before := make([][]single, singlesAtOnceToVillage), map[string]int{}
	for _, s := range all {
		if turn := before[s.village]; turn < len(turns) {
			turns[turn] = append(turns[turn], s)
			before[s.village]++
		}
	}
	all = slices.Concat(turns...)
	for _, s := range all[:min(len(all), singlesAtOnce)] {
		j.said[s.saying] = now
		s.say()
	}
}

// byTrip is everybody of our own who is on a journey to a village, by trip.
func byTrip(people map[ActorID]*Actor, village string) map[string]*Actor {
	out := map[string]*Actor{}
	for _, a := range people {
		if t := a.trip(); t != nil && t.VillageID == village {
			out[t.ID] = a
		}
	}
	return out
}

// guestsByTrip is every guest from a village, also those who have left, by trip.
func (w *World) guestsByTrip(village string) map[string]*Actor {
	out := map[string]*Actor{}
	for _, people := range []map[ActorID]*Actor{w.Actors, w.AwayActors} {
		for _, a := range people {
			if a != nil && a.Guest != nil && a.Guest.VillageID == village {
				out[a.Guest.Trip] = a
			}
		}
	}
	return out
}

// homeHearsList answers a journey_lease: a letter and a number for each line.
func (w *World) homeHearsList(from string, b JourneyBody, now time.Time, step *JourneyStep) error {
	if b.Ask == "" || len(b.Trips) == 0 {
		return fmt.Errorf("a %s without a question", journeyLease)
	}
	j := &w.journeys
	away, saved := byTrip(w.AwayActors, from), byTrip(j.saved, from)
	may, heard := make([]byte, len(b.Trips)), make([]int64, len(b.Trips))
	for i, trip := range b.Trips {
		a := away[trip]
		if a == nil {
			// As homeHears: he is home, or nobody here knows this trip. If he has just come home,
			// the word for it waits for the save. After a crash he would be on his journey again,
			// with the goods of that number.
			if may[i] = isClosed; saved[trip] != nil {
				may[i], heard[i] = notNow, saved[trip].Away.Trip.Carries
			}
			continue
		}
		t := a.Away.Trip
		t.HeardAt = now.UTC()
		if b.Here {
			j.there[t.ID] = true
		}
		// What is heard and not saved yet counts too. If this engine dies before the save, the
		// road has a new session, and the host reads the lower number then.
		heard[i] = t.Carries
		if saved[trip] == nil || j.recalled[t.ID] { // it cannot know of him yet, or he must come home
			may[i] = notNow
			continue
		}
		may[i] = mayBeHere
		j.answered[t.ID] = now
		delete(j.unleased, t.ID)
		w.beginVisit(a, now) // or neverLetIn takes him back
	}
	step.say(from, journeyLeased, JourneyBody{Ask: b.Ask, May: string(may), Heard: heard})
	return nil
}

// hostHearsAnswer works on a journey_leased.
func (w *World) hostHearsAnswer(from string, b JourneyBody, now time.Time, step *JourneyStep) {
	j := &w.journeys
	ask := j.asks[b.Ask]
	// An answer that does not fit its question line by line could give a yes to the wrong man.
	if ask == nil || ask.village != from || len(b.May) != len(ask.trips) || len(b.Heard) != len(ask.trips) {
		return
	}
	delete(j.asks, b.Ask)
	if longestSince(ask.at, now) >= LeaseTime {
		return
	}
	guests := w.guestsByTrip(from)
	var again []TripGoods
	names := map[string]string{}
	for i, trip := range ask.trips {
		if trip == "" {
			continue
		}
		key, a := tripKey{from, trip}, guests[trip]
		if b.May[i] == isClosed {
			w.guestIsClosed(a, key, now)
			continue
		}
		j.numbers[key] = max(b.Heard[i], 0)
		if b.May[i] == mayBeHere {
			if last, ok := j.leases[key]; !ok || ask.at.After(last) {
				j.leases[key] = ask.at
			}
			if waits, ok := j.waiting[key]; ok && a == nil {
				// He was asked for alone, so there is one Dress at the most.
				if step.Dress = w.dressFor(key, waits.body, now); step.Dress == nil { // else GuestDressed lets him in
					delete(j.waiting, key)
					w.letIn(key, waits.body, nil, now, step)
				}
				continue
			}
			if a.isAway(AwayHeld) && !w.leaving.on { // or he is sent off (CallEverybodyHome)
				w.letGoOn(a, now)
			}
		}
		if g := w.goodsToTell(a, true, names); g != nil {
			again = append(again, *g)
		}
	}
	sayGoods(from, again, goodsAtOnce, step)
}

// goodsToTell is what the home of a guest must hear of his goods, from what is saved, or nil.
// With again true also what it was told already and has not heard. names is for goodsForTheRoad.
//
// The number goes on from the last one that his home has heard. So it is right also after a
// restart, when it is not known here for what that one stood.
func (w *World) goodsToTell(a *Actor, again bool, names map[string]string) *TripGoods {
	if a == nil || a.Guest == nil || a.isAway(AwayLeft) {
		return nil // journey_back has it all
	}
	j, key := &w.journeys, a.guestKey()
	saved := j.saved[a.ID]
	heard, ok := j.numbers[key]
	if !ok || saved == nil || saved.Guest == nil || saved.guestKey() != key || saved.isAway(AwayLeft) {
		return nil // no word of his home in this process yet, or he is not saved
	}
	coins, pack := carriedBy(saved)
	content, err := json.Marshal([]any{coins, pack})
	if err != nil {
		log.Printf("sim/journey: what %s has cannot be told: %v", saved.DisplayName, err)
		return nil
	}
	last := j.carries[key]
	switch {
	case last.content != string(content):
		last = carried{content: string(content), number: max(last.number, heard) + 1}
		j.carries[key] = last
	case !again || last.number <= heard:
		return nil
	}
	return &TripGoods{Trip: key.trip, Carries: last.number, Coins: coins, Pack: w.goodsForTheRoad(pack, names)}
}

// sayGoods puts goods into as few messages as there must be, and returns how many. What is over
// the limit is not said now: the answer to the next list shows that it was not heard.
func sayGoods(to string, goods []TripGoods, limit int, step *JourneyStep) (said int) {
	begin, size := 0, 0
	for i, g := range goods {
		line, err := json.Marshal(g)
		if err != nil {
			log.Printf("sim/journey: goods cannot be told: %v", err) // texts and numbers
			return said
		}
		if i > begin && (size+len(line) > goodsInMessage || i-begin >= linesInList) {
			if said >= limit {
				return said
			}
			step.say(to, journeyCarries, JourneyBody{Goods: goods[begin:i]})
			said++
			begin, size = i, 0
		}
		size += len(line) + 1
	}
	if begin < len(goods) && said < limit {
		step.say(to, journeyCarries, JourneyBody{Goods: goods[begin:]})
		said++
	}
	return said
}

// homeHearsGoods takes what our people have in another village now. It has no answer: the next
// journey_leased says what was heard. It asks for no save either, because nobody waits for one.
func (w *World) homeHearsGoods(from string, goods []TripGoods, now time.Time) {
	away := byTrip(w.AwayActors, from)
	for _, g := range goods {
		a := away[g.Trip]
		if a == nil {
			continue // the answer to the next list says that he is not there
		}
		delete(away, g.Trip) // each once in a message
		t := a.Away.Trip
		t.HeardAt = now.UTC()
		if g.Carries > t.Carries {
			a.Away.Coins, a.Away.Pack, a.Away.Kept, _ = w.whatComesHome(a, JourneyBody{Trip: g.Trip, Coins: g.Coins, Pack: g.Pack}, now)
			t.Carries = g.Carries
		}
	}
}

// isList reports whether a message counts for listsPerMinute, and not for the answers.
func isList(kind string, b JourneyBody) bool {
	return kind == journeyCarries || kind == journeyLease && (b.Here || len(b.Trips) > 1)
}

// readLists takes off a list of another village what no honest one sends (journey_read.go).
func readLists(kind string, b *JourneyBody) error {
	// A guest who waits is kept, and nothing that his kind of message does not have.
	if kind != journeyLease {
		b.Trips = nil
	}
	if kind != journeyLeased {
		b.May, b.Heard = "", nil
	}
	if kind != journeyCarries {
		b.Goods = nil
	}
	if n := max(len(b.Trips), len(b.May), len(b.Heard), len(b.Goods)); n > maxLinesHeard {
		return fmt.Errorf("a %s with %d lines", kind, n)
	}
	tooLong := func(trip string) bool { return len(trip) > maxWordRead }
	if slices.ContainsFunc(b.Trips, tooLong) || slices.ContainsFunc(b.Goods, func(g TripGoods) bool { return tooLong(g.Trip) }) {
		return fmt.Errorf("a %s with a trip that is too long", kind)
	}
	for i := range b.Goods {
		b.Goods[i].Pack = readPack(b.Goods[i].Pack)
	}
	return nil
}
