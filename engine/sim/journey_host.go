package sim

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"time"
)

// journey_host.go — LLM-1546: the part of the village that has a guest. See journey.go.

// Why a guest cannot come in. The words go to his home, and a player reads them there.
const (
	RefusedFull     = "full"           // guests_max_present
	RefusedToday    = "too_many_today" // guests_max_new_per_day
	RefusedTooMuch  = "too_much"       // coins or goods over what journey_terms said, or unknown goods
	RefusedName     = "name_taken"
	RefusedNoPlace  = "no_place" // no way into the village
	RefusedNoPerson = "unfit"    // his village sent something that is no person
	RefusedLogin    = "login_taken"
)

// waitingGuest is somebody who may come in as soon as his home says so.
type waitingGuest struct {
	body  JourneyBody
	since time.Time
}

// homeNumbers is the numbers of the journey_carries that his home has: of the last one that is
// saved there, and of the last one that it has heard. The second one is only for counting on.
type homeNumbers struct{ saved, newest int64 }

// carried is a journey_carries.
type carried struct {
	content string // what he had, to see if it is something else now
	number  int64
}

// termsForGuests is what a guest may bring.
func (w *World) termsForGuests() JourneyBody {
	kinds := slices.DeleteFunc(slices.Sorted(maps.Keys(w.ItemKinds)), w.staysAtHome)
	return JourneyBody{Kinds: kinds, MaxCoins: w.Settings.GuestMaxCoins, MaxGoods: w.Settings.GuestMaxGoods, Players: true}
}

// guestOn finds the guest of a trip: here, held, or gone home from it. nil if there is none.
func (w *World) guestOn(key tripKey) *Actor {
	for _, a := range w.everybody() {
		if a != nil && a.Guest != nil && a.guestKey() == key {
			return a
		}
	}
	return nil
}

// askLease asks his home if he may be here. The time counts from now.
func (w *World) askLease(key tripKey, now time.Time, step *JourneyStep) {
	j := &w.journeys
	if j.asks[key] == nil {
		j.asks[key] = map[string]time.Time{}
	}
	maps.DeleteFunc(j.asks[key], func(_ string, at time.Time) bool { return longestSince(at, now) >= LeaseTime })
	ask := newUUIDv4()
	j.asks[key][ask] = now
	j.said[saying{journeyLease, key}] = now
	step.say(key.village, journeyLease, JourneyBody{Trip: key.trip, Ask: ask})
}

// hasLease reports whether a guest may be active in this moment.
func (w *World) hasLease(key tripKey, now time.Time) bool {
	asked, ok := w.journeys.leases[key]
	return ok && longestSince(asked, now) < LeaseTime
}

// sayAtHost says what his home must know of a guest. saved is what the last save has of him,
// and live how he is now.
func (w *World) sayAtHost(saved, live *Actor, now time.Time, step *JourneyStep) {
	j, key := &w.journeys, saved.guestKey()
	if saved.isAway(AwayLeft) {
		if !saved.Away.Settled && !live.Away.Settled && j.due(journeyBack, key, sayEvery, now) {
			w.sayBack(saved, step)
		}
		return
	}
	if live.isAway(AwayLeft) {
		return // it is said after the save
	}
	every := leaseEvery
	if live.isAway(AwayHeld) {
		every = sayEvery
	}
	if j.due(journeyLease, key, every, now) {
		w.askLease(key, now, step)
	}
	w.sayCarries(saved, now, step)
}

func (w *World) sayBack(saved *Actor, step *JourneyStep) {
	coins, pack := carriedBy(saved)
	step.say(saved.Guest.VillageID, journeyBack, JourneyBody{Trip: saved.Guest.Trip, Coins: coins, Pack: w.goodsForTheRoad(pack), Needs: saved.Needs})
}

// sayCarries tells his home what he has, if that is not what the home has saved. The number
// goes on from the last one that the home has, which it says with each lease: then it is
// right also when this village comes from a backup.
func (w *World) sayCarries(saved *Actor, now time.Time, step *JourneyStep) {
	j, key := &w.journeys, saved.guestKey()
	homeHas, ok := j.numbers[key]
	if !ok {
		return // no lease in this process yet
	}
	coins, pack := carriedBy(saved)
	b := JourneyBody{Trip: key.trip, Coins: coins, Pack: w.goodsForTheRoad(pack)}
	content, err := json.Marshal(b)
	if err != nil {
		log.Printf("sim/journey: what %s has cannot be told: %v", saved.DisplayName, err)
		return
	}
	last := j.carries[key]
	if last.content != string(content) {
		last = carried{content: string(content), number: max(last.number, homeHas.saved, homeHas.newest) + 1}
		j.carries[key] = last
		delete(j.said, saying{journeyCarries, key})
	}
	if last.number > homeHas.saved && j.due(journeyCarries, key, sayEvery, now) {
		b.Carries = last.number
		step.say(key.village, journeyCarries, b)
	}
}

// hostHears works on what the home of a guest says.
func (w *World) hostHears(from, kind string, b JourneyBody, now time.Time, step *JourneyStep) {
	j, key := &w.journeys, tripKey{from, b.Trip}
	a := w.guestOn(key)
	switch kind {
	case journeyGuest:
		w.hearGuest(a, key, b, now, step)
	case journeyLeased:
		asked, ok := j.asks[key][b.Ask]
		if !ok || longestSince(asked, now) >= LeaseTime {
			return // an answer to a question that nobody asks any more
		}
		if last, ok := j.leases[key]; !ok || asked.After(last) {
			j.leases[key] = asked
		}
		j.numbers[key] = homeNumbers{saved: b.Carries, newest: b.Newest}
		if waits, ok := j.waiting[key]; ok && a == nil {
			if step.Dress = w.dressFor(key, waits.body, now); step.Dress != nil {
				return // GuestDressed lets him in
			}
			delete(j.waiting, key)
			w.letIn(key, waits.body, nil, now, step)
		} else if a.isAway(AwayHeld) {
			w.letGoOn(a, now)
		}
	case journeyCarried:
		if has := j.numbers[key]; has.saved < b.Carries && b.Carries <= j.carries[key].number {
			has.saved = b.Carries
			j.numbers[key] = has
		}
	case journeyClosed:
		delete(j.waiting, key)
		switch {
		case a == nil:
		case !a.isAway(AwayLeft):
			w.sendGuestOff(a, true, now)
		case !a.Away.Settled:
			a.Away.Settled = true
			j.save = true
		}
	case journeyDoor:
		w.hearDoor(a, key, b, now, step)
	case journeyRecall:
		switch {
		case a == nil || a.isAway(AwayLeft):
		case a.isAway(AwayHeld):
			w.sendGuestOff(a, false, now)
		default:
			w.callHome(a, now)
		}
	}
}

// hearGuest answers a journey_guest: he is on his way here.
func (w *World) hearGuest(a *Actor, key tripKey, b JourneyBody, now time.Time, step *JourneyStep) {
	j := &w.journeys
	if a != nil {
		saved := j.saved[a.ID]
		if saved == nil || saved.guestKey() != key || saved.isAway(AwayLeft) != a.isAway(AwayLeft) {
			return // it is said after the save
		}
		if a.isAway(AwayLeft) {
			// He was here and has left. Also when his home has said that it knows: then it
			// comes from a backup, and has forgotten that he came back.
			w.sayBack(saved, step)
			return
		}
		step.say(key.village, journeyIn, JourneyBody{Trip: key.trip})
		return
	}
	in, err := w.arrivalFrom(key, b, now)
	if err == nil {
		id, _ := GuestActorID(in.Mark.VillageID, in.Mark.HomeActorID) // checked by arrivalFrom
		if other := w.anyActor(id); other != nil && other.Guest != nil && !other.isAway(AwayLeft) {
			// He is still here on another journey, and nobody is on two at once. So that one is
			// over at his home. It says so when it is asked, and then he can come in.
			if j.due(journeyLease, other.guestKey(), sayEvery, now) {
				w.askLease(other.guestKey(), now, step)
			}
			return
		}
		if err = w.roomForGuest(id, now); err == nil {
			err = in.hasRoomForName(w, id)
		}
	}
	if err != nil {
		w.refuseGuest(key, b, err, now, step)
		return
	}
	wait := 0
	for other := range j.waiting {
		if other != key && other.village == key.village {
			wait++
		}
	}
	if wait >= maxWaitingGuests {
		return // he is told of again
	}
	j.waiting[key] = waitingGuest{b, now}
	w.askLease(key, now, step)
}

// maxWaitingGuests is how many of one village can wait for a lease at once.
const maxWaitingGuests = 20

// sayForWaiting asks again for the guests who wait, and forgets who has waited too long.
func (w *World) sayForWaiting(now time.Time, open map[string]bool, step *JourneyStep) {
	j := &w.journeys
	maps.DeleteFunc(j.waiting, func(_ tripKey, g waitingGuest) bool { return now.Sub(g.since) >= LeaseTime })
	for key := range j.waiting {
		if open[key.village] && j.due(journeyLease, key, sayEvery, now) {
			w.askLease(key, now, step)
		}
	}
}

// refusal is a reason for a journey_refused.
type refusal struct{ reason, message string }

func (r refusal) Error() string { return r.message }

func (w *World) refuseGuest(key tripKey, b JourneyBody, err error, now time.Time, step *JourneyStep) {
	// He goes home when he hears this, without a wait. So an answer that is still on its way
	// to an older ask may not let him in any more.
	delete(w.journeys.waiting, key)
	delete(w.journeys.asks, key)
	reason := RefusedNoPerson
	var why refusal
	switch {
	case errors.As(err, &why):
		reason = why.reason
	case errors.Is(err, ErrDisplayNameTaken):
		reason = RefusedName
	case errors.Is(err, ErrLoginTaken):
		reason = RefusedLogin
	}
	// Another village can send any number of these.
	if w.journeys.due("log", tripKey{village: key.village}, sayEvery, now) {
		log.Printf("sim/journey: %.60q from %s cannot come in: %v", b.Name, w.villageNamed(key.village), err)
	}
	step.say(key.village, journeyRefused, JourneyBody{Trip: key.trip, Reason: reason})
}

// arrivalFrom reads a journey_guest and checks it. The name of his village is the one that
// the coordinator gave us, and not one that he brings.
func (w *World) arrivalFrom(key tripKey, b JourneyBody, now time.Time) (GuestArrival, error) {
	in := GuestArrival{
		Mark:   GuestMark{VillageID: key.village, VillageName: w.villageNamed(key.village), HomeActorID: b.Person, Trip: key.trip},
		Name:   b.Name,
		Sprite: b.Look,
		Coins:  b.Coins,
		Nights: min(max(b.Nights, 1), MaxGuestNights),
		Shop:   b.Shop, // GuestArrives leaves out one that cannot stand in a prompt
		Login:  b.Login,
	}
	if w.Sprites[in.Sprite] == nil || w.Sprites[in.Sprite].IsAnimal() {
		in.Sprite = w.anySpriteOfAPerson()
	}
	if b.Login != "" && in.Sprite != "" && !playerMayWear(w, "", w.Sprites[in.Sprite]) {
		in.Sprite = w.anySpriteForAPlayer() // not that of somebody who lives here
	}
	var over []ActorInventoryRow
	in.Pack, over = w.goodsFromTheRoad(b.Pack, w.Settings.GuestMaxGoods, now)
	if len(over) > 0 || b.Coins > w.Settings.GuestMaxCoins {
		return in, refusal{RefusedTooMuch, fmt.Sprintf("they bring too much: %d coins, %q", b.Coins, goodsInWords(over))}
	}
	return in.check(w)
}

// roomForGuest reports whether one more guest may come. Everybody who was here in the last
// day has a row, so a restart does not begin a new day. A row has only his last visit, so one
// person who comes again and again is counted by letIn.
func (w *World) roomForGuest(id ActorID, now time.Time) error {
	present, today := 0, 0
	for other, a := range w.everybody() {
		if a == nil || a.Guest == nil {
			continue
		}
		if !a.isAway(AwayLeft) && other != id {
			present++
		}
		if now.Sub(a.Guest.Visit.Since) < 24*time.Hour {
			today++
		}
	}
	j := w.journeysNow(now)
	j.letIn = slices.DeleteFunc(j.letIn, func(at time.Time) bool { return now.Sub(at) >= 24*time.Hour })
	today = max(today, len(j.letIn))
	switch {
	case present >= w.Settings.GuestsMaxPresent:
		return refusal{RefusedFull, fmt.Sprintf("%d guests are here", present)}
	case today >= w.Settings.GuestsMaxNewPerDay:
		return refusal{RefusedToday, fmt.Sprintf("%d guests have come in a day", today)}
	}
	return nil
}

// letIn puts a guest into the village. All is checked once more: he has waited. look is that
// of a player, or nil.
func (w *World) letIn(key tripKey, b JourneyBody, look *Sprite, now time.Time, step *JourneyStep) {
	in, err := w.arrivalFrom(key, b, now)
	var id ActorID
	if err == nil {
		id, _ = GuestActorID(in.Mark.VillageID, in.Mark.HomeActorID)
		err = w.roomForGuest(id, now)
	}
	if err == nil {
		if _, ok := arrivalPlace(w, &Actor{ID: id}, key.village); !ok {
			err = refusal{RefusedNoPlace, "no way leads into the village"}
		}
	}
	if err == nil {
		_, err = GuestArrives(in, now.UTC()).Fn(w)
	}
	if err != nil {
		w.refuseGuest(key, b, err, now, step)
		return
	}
	needsFromTheRoad(w.Actors[id], b.Needs)
	w.putOnLook(w.Actors[id], look, now)
	w.journeys.letIn = append(w.journeys.letIn, now)
	w.journeys.save = true
}

// anySpriteOfAPerson is the look of somebody whose own look this village does not have: the
// same one each time.
func (w *World) anySpriteOfAPerson() SpriteID {
	for _, id := range slices.Sorted(maps.Keys(w.Sprites)) {
		if !w.Sprites[id].IsAnimal() {
			return id
		}
	}
	return ""
}

// anySpriteForAPlayer is anySpriteOfAPerson among those that a player may have.
func (w *World) anySpriteForAPlayer() SpriteID {
	for _, id := range slices.Sorted(maps.Keys(w.Sprites)) {
		if playerMayWear(w, "", w.Sprites[id]) {
			return id
		}
	}
	return w.anySpriteOfAPerson()
}

// afterEndedLeases puts the end of the leases before a command of the world. TendJourneys does
// the same, but it waits for its turn like every other command. After a long stop of the whole
// machine there can be others before it, and his home may have him back by then.
func afterEndedLeases(fn func(*World) (any, error)) func(*World) (any, error) {
	return func(w *World) (any, error) {
		now := time.Now()
		for key := range w.journeys.leases {
			if w.hasLease(key, now) {
				continue
			}
			if a := w.guestOn(key); a != nil && a.Away == nil {
				w.hold(a, now)
			}
			delete(w.journeys.leases, key)
		}
		return fn(w)
	}
}

// tendHeldGuests sends home whoever has been held for so long that no word will come: the road
// may be gone for good. By now his home has him back, or he can go back with what he has as
// soon as there is a road. The ticker of the roads calls it, which runs in every village.
func (w *World) tendHeldGuests(now time.Time) {
	for _, a := range w.sortedGuests() {
		if a.isAway(AwayHeld) && now.Sub(a.Away.Since) >= SilentHost {
			w.sendGuestOff(a, false, now)
		}
	}
}

// tendGuests holds the guests whose lease is over, and sends off those who must go.
func (w *World) tendGuests(now time.Time) {
	j := &w.journeys
	for _, a := range w.sortedGuests() {
		key := a.guestKey()
		goes, going := j.leaving[key]
		switch {
		case a.isAway(AwayHeld):
		case !w.hasLease(key, now):
			w.hold(a, now)
		case going && !now.Before(goes) && w.RoadsOpenNow()[key.village]:
			w.sendGuestOff(a, false, now)
		}
	}
	known := map[tripKey]bool{}
	for _, a := range w.sortedGuests() {
		known[a.guestKey()] = true
	}
	for key := range j.waiting {
		known[key] = true
	}
	maps.DeleteFunc(j.doors, func(_ string, d door) bool { return !known[d.trip] || longestSince(d.at, now) >= doorRemembered })
	forget := func(key tripKey) bool { return !known[key] }
	maps.DeleteFunc(j.asks, func(key tripKey, _ map[string]time.Time) bool { return forget(key) })
	maps.DeleteFunc(j.leases, func(key tripKey, _ time.Time) bool { return forget(key) })
	maps.DeleteFunc(j.numbers, func(key tripKey, _ homeNumbers) bool { return forget(key) })
	maps.DeleteFunc(j.carries, func(key tripKey, _ carried) bool { return forget(key) })
	maps.DeleteFunc(j.leaving, func(key tripKey, _ time.Time) bool { return forget(key) })
	maps.DeleteFunc(j.said, func(s saying, at time.Time) bool { return now.Sub(at) >= time.Hour })
}

// hold takes a guest out of the world, because his home does not say that he may be here. It
// may have taken him back.
func (w *World) hold(a *Actor, now time.Time) {
	until := a.SavedRest().SleepingUntil
	takeOutOfTheVillage(w, a, now.UTC())
	if until != nil {
		a.State, a.SleepingUntil = StateSleeping, until // as clearStateOfHeld
	}
	a.Away = &AwayRecord{Status: AwayHeld, Since: now.UTC()}
	w.AwayActors[a.ID] = a
	delete(w.journeys.leaving, a.guestKey())
	log.Printf("sim/journey: %s is held still: no word from home for %s", a.DisplayName, LeaseTime)
}

// goOnSleeping puts a guest who was held asleep to bed again, in a room of this inn that is
// paid for. If his time to wake has come, or he has no such room any more, he is awake.
func (w *World) goOnSleeping(a *Actor, until, now time.Time) {
	room, ok := npcSleepRoomAt(w, a, a.InsideStructureID, now)
	if a.InsideStructureID == "" || !ok || !until.After(now) {
		return
	}
	a.InsideRoomID, a.State, a.SleepingUntil, a.LastTirednessRecoveryAt = room, StateSleeping, &until, &now
	bedRoomSquare(w, a)
	refreshStructureOccupancyState(w, a.InsideStructureID)
}

// letGoOn puts a guest who was held back to where he stood, and to his work or his sleep.
func (w *World) letGoOn(a *Actor, now time.Time) {
	delete(w.AwayActors, a.ID)
	a.Away = nil
	slept := a.SleepingUntil
	a.State, a.SleepingUntil = StateIdle, nil
	comeInWhereHeStands(w, a, now.UTC())
	for _, o := range w.LaborLedger {
		if o != nil && o.State == LaborStateWorking && o.WorkerID == a.ID {
			a.State, a.LaborID, a.LaboringUntil = StateLaboring, o.ID, clonePtr(o.WorkingUntil)
		}
	}
	// A player who is connected is awake, and one who is not is put to bed again by the sweep
	// for players who are offline.
	if slept != nil && a.LaborID == 0 && !a.GuestIsPlayer() { // nobody does both
		w.goOnSleeping(a, *slept, now.UTC())
	}
	requestNoticeTurn(w, a, now.UTC())
	log.Printf("sim/journey: %s goes on", a.DisplayName)
}

// callHome lets a guest walk to the road. He goes when he is there, and after walkHome from
// wherever he is.
func (w *World) callHome(a *Actor, now time.Time) {
	j, key := &w.journeys, a.guestKey()
	if _, going := j.leaving[key]; going {
		return
	}
	j.leaving[key] = now.Add(walkHome)
	if GuestAtRoadHome(w, a) {
		j.leaving[key] = now
	} else if _, err := walkRoadHome(w, a, roadHomeUnsigned, now.UTC()); err != nil {
		log.Printf("sim/journey: %s cannot walk to the road: %v", a.DisplayName, err)
	}
}

// SendGuestHome is the operator's way to end a visit. He is on his way then, not gone.
func SendGuestHome(id ActorID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.anyActor(id)
		if a == nil || a.Guest == nil || a.isAway(AwayLeft) {
			return nil, ErrNotAGuest
		}
		w.journeysNow(now)
		if a.isAway(AwayHeld) {
			w.sendGuestOff(a, false, now)
		} else {
			w.callHome(a, now)
		}
		return AwayPerson{ID: a.ID, DisplayName: a.DisplayName, Kind: a.Kind, Status: AwayLeft, Since: a.Guest.Visit.Since, Guest: a.Guest, CalledHome: true}, nil
	}}
}

// RegisterJourneys lets a guest go home who has walked to the road home. Call it before the
// world runs.
func RegisterJourneys(w *World) {
	w.Subscribe(SubscriberFunc(func(w *World, evt Event) {
		e, ok := evt.(*ActorArrived)
		if !ok {
			return
		}
		a := w.Actors[e.ActorID]
		if a == nil || a.Guest == nil {
			return
		}
		// A player goes when he says so (GoHome): he can walk to the sign to read it. Unless he
		// was called home.
		if _, called := w.journeys.leaving[a.guestKey()]; a.GuestIsPlayer() && !called {
			return
		}
		// He came in at this place too, and he can pass it. Only a walk that was to end here
		// is his way home (walkRoadHome).
		if _, sign := RoadHome(w.VillageObjects, a.Guest, e.FinalPosition); sign != nil {
			if e.DestObjectID != sign.ID {
				return
			}
		} else if e.DestObjectID != "" || e.DestStructureID != "" || !isRoadOut(w, e.FinalPosition) {
			return
		}
		// Not here, because whoever moves him still has him in hand. TendJourneys does it.
		w.journeysNow(e.At).leaving[a.guestKey()] = e.At
	}))
}

// sendGuestOff ends the visit of a guest who is here or held. settled: his home knows it, and
// has him already.
func (w *World) sendGuestOff(a *Actor, settled bool, now time.Time) {
	if _, err := GuestLeaves(a.ID, now.UTC()).Fn(w); err != nil {
		log.Printf("sim/journey: %s does not leave: %v", a.DisplayName, err) // he is a guest and here
		return
	}
	a.Away.Settled = settled
	w.journeys.save = true
}

// knownRefusal is the reason of a journey_refused as one of our words. The other village can
// send any text.
func knownRefusal(reason string) string {
	switch reason {
	case RefusedFull, RefusedToday, RefusedTooMuch, RefusedName, RefusedNoPlace, RefusedLogin:
		return reason
	}
	return RefusedNoPerson
}

// hereOrHeld finds somebody whose orders and jobs are still open: he is here, or he is a guest
// who is held.
func (w *World) hereOrHeld(id ActorID) *Actor {
	if a := w.Actors[id]; a != nil || !w.isHeld(id) {
		return a
	}
	return w.AwayActors[id]
}

// isHeld reports whether somebody is a guest who is held. His orders and jobs wait.
func (w *World) isHeld(ids ...ActorID) bool {
	return slices.ContainsFunc(ids, func(id ActorID) bool { return w.AwayActors[id].isAway(AwayHeld) })
}
