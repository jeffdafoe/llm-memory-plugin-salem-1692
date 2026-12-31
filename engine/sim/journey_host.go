package sim

import (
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
	RefusedLeaving  = "leaving" // this village leaves its coordinator
)

// waitingGuest is somebody who may come in as soon as his home says so.
type waitingGuest struct {
	body  JourneyBody
	since time.Time
}

// carried is what his home was told last of the goods of a guest.
type carried struct {
	content string // what he had, to see if it is something else now
	number  int64
}

// termsForGuests is what a guest from a village may bring.
func (w *World) termsForGuests(village string) JourneyBody {
	var kinds, own []ItemKind
	for _, kind := range slices.Sorted(maps.Keys(w.ItemKinds)) {
		switch def := w.ItemKinds[kind]; {
		case w.staysAtHome(kind) || def.Learned():
		case def.OfVillage:
			own = append(own, kind)
		default:
			kinds = append(kinds, kind)
		}
	}
	others := 0
	if w.Settings.ForeignGoods {
		// Not which of them we know already: when there is no room left, those stay at home too.
		others = min((&lesson{w: w}).roomFor(village), maxKindsCarried)
	}
	return JourneyBody{Kinds: kinds, OwnKinds: own, VillageGoods: others, MaxCoins: w.Settings.GuestMaxCoins, MaxGoods: w.Settings.GuestMaxGoods, Players: true}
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

// askLease asks the home of one person if he may be here. The guests who are here are in the
// lists (sayLists).
func (w *World) askLease(key tripKey, now time.Time, step *JourneyStep) {
	w.journeys.said[saying{journeyLease, key}] = now
	w.askLeases(key.village, []string{key.trip}, false, now, step)
}

// hasLease reports whether a guest may be active in this moment.
func (w *World) hasLease(key tripKey, now time.Time) bool {
	asked, ok := w.journeys.leases[key]
	return ok && longestSince(asked, now) < LeaseTime
}

// sayAtHost adds what his home must know of a guest: a line in the list, or that he has left.
// saved is what the last save has of him, and live how he is now.
func (w *World) sayAtHost(singles []single, guests map[string]*hereFrom, saved, live *Actor, step *JourneyStep) []single {
	key := saved.guestKey()
	switch {
	case saved.isAway(AwayLeft):
		if !saved.Away.Settled && !live.Away.Settled {
			return append(singles, single{saying{journeyBack, key}, func() { w.sayBack(saved, step) }})
		}
	case live.isAway(AwayLeft): // it is said after the save
	default:
		from := guests[key.village]
		if from == nil {
			from = &hereFrom{}
			guests[key.village] = from
		}
		from.trips = append(from.trips, key.trip)
		from.held = from.held || live.isAway(AwayHeld)
	}
	return singles
}

func (w *World) sayBack(saved *Actor, step *JourneyStep) {
	coins, pack := carriedBy(saved)
	step.say(saved.Guest.VillageID, journeyBack, JourneyBody{Trip: saved.Guest.Trip, Coins: coins, Pack: w.goodsForTheRoad(pack, map[string]string{}), Needs: saved.Needs,
		Fog: w.journeys.inFog[saved.guestKey()]})
}

// hostHears works on what the home of a guest says.
func (w *World) hostHears(from, kind string, b JourneyBody, now time.Time, step *JourneyStep) {
	key := tripKey{from, b.Trip}
	a := w.guestOn(key)
	switch kind {
	case journeyGuest:
		w.hearGuest(a, key, b, now, step)
	case journeyClosed:
		w.guestIsClosed(a, key, now)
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

// guestIsClosed is the word of his home that he is not on this trip. a is nil if he is not known.
func (w *World) guestIsClosed(a *Actor, key tripKey, now time.Time) {
	delete(w.journeys.waiting, key)
	switch {
	case a == nil:
	case !a.isAway(AwayLeft):
		w.sendGuestOff(a, true, now)
	case !a.Away.Settled:
		a.Away.Settled = true
		w.journeys.save = true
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

// sayForWaiting adds the guests who wait, and forgets who has waited too long.
func (w *World) sayForWaiting(singles []single, now time.Time, open map[string]bool, step *JourneyStep) []single {
	j := &w.journeys
	maps.DeleteFunc(j.waiting, func(_ tripKey, g waitingGuest) bool { return now.Sub(g.since) >= LeaseTime })
	for key := range j.waiting {
		if open[key.village] {
			singles = append(singles, single{saying{journeyLease, key}, func() { w.askLease(key, now, step) }})
		}
	}
	return singles
}

// refusal is a reason for a journey_refused.
type refusal struct{ reason, message string }

func (r refusal) Error() string { return r.message }

func (w *World) refuseGuest(key tripKey, b JourneyBody, err error, now time.Time, step *JourneyStep) {
	// He goes home when he hears this, without a wait. So an answer that is still on its way
	// to an older ask may not let him in any more.
	delete(w.journeys.waiting, key)
	w.journeys.forgetAsks(key)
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
	if b.Login != "" {
		in.Sprite = "" // a player has a look of his own, made of layers (dressFor)
	}
	var over []ActorInventoryRow
	var strange []JourneyGoods
	why := ""
	in.Pack, strange, over = w.goodsFromTheRoad(b.Pack, w.Settings.GuestMaxGoods, now)
	for _, g := range strange {
		if why == "" { // refuseGuest writes it down, and not more often than it may
			why = "; one good cannot come in: " + w.whyStrange(key.village, g.Of)
		}
		over = append(over, ActorInventoryRow{ItemKind: string(g.Kind), Quantity: g.Qty})
	}
	for kind, qty := range in.Pack.Kinds() {
		if !w.Settings.ForeignGoods && w.ItemKinds[kind].Learned() {
			over = append(over, ActorInventoryRow{ItemKind: string(kind), Quantity: qty})
		}
	}
	if len(over) > 0 || b.Coins > w.Settings.GuestMaxCoins {
		return in, refusal{RefusedTooMuch, fmt.Sprintf("they bring too much: %d coins, %q%s", b.Coins, goodsInWords(over), why)}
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
	case w.leaving.on:
		return refusal{RefusedLeaving, "this village leaves its coordinator"}
	case present >= w.Settings.GuestsMaxPresent:
		return refusal{RefusedFull, fmt.Sprintf("%d guests are here", present)}
	case today >= w.Settings.GuestsMaxNewPerDay:
		return refusal{RefusedToday, fmt.Sprintf("%d guests have come in a day", today)}
	}
	return nil
}

// letIn puts a guest into the village. All is checked once more: he has waited. look is that
// of a player, which is in the database, and nil for a villager.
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
	if err == nil && look != nil {
		w.InstallSprite(look)
		in.Sprite = look.ID
	}
	if err == nil {
		_, err = GuestArrives(in, now.UTC()).Fn(w)
	}
	if err != nil {
		w.refuseGuest(key, b, err, now, step)
		return
	}
	needsFromTheRoad(w.Actors[id], b.Needs)
	if look != nil {
		w.showWhatHeHolds(w.Actors[id], look, now)
	}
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
	w.forgetGone(now)
	for _, a := range w.sortedGuests() {
		if a.isAway(AwayHeld) && now.Sub(a.Away.Since) >= SilentHost {
			w.sendGuestOff(a, false, now)
		}
	}
}

// tendGuests holds the guests whose lease is over, and sends off those who must go.
func (w *World) tendGuests(now time.Time) {
	j := &w.journeys
	w.endLongStays(now)
	for _, a := range w.sortedGuests() {
		key := a.guestKey()
		goes, going := j.leaving[key]
		switch {
		case a.isAway(AwayHeld):
		case !w.hasLease(key, now):
			w.hold(a, now)
		case going && !now.Before(goes) && w.roadsPassable()[key.village]:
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
	maps.DeleteFunc(j.asks, func(_ string, ask *leaseAsk) bool { return longestSince(ask.at, now) >= LeaseTime })
	maps.DeleteFunc(j.leases, func(key tripKey, _ time.Time) bool { return forget(key) })
	maps.DeleteFunc(j.numbers, func(key tripKey, _ int64) bool { return forget(key) })
	maps.DeleteFunc(j.carries, func(key tripKey, _ carried) bool { return forget(key) })
	maps.DeleteFunc(j.leaving, func(key tripKey, _ time.Time) bool { return forget(key) })
	maps.DeleteFunc(j.fogs, func(id ActorID, _ GuestFog) bool { return w.Actors[id] == nil })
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
	delete(w.journeys.fogs, a.ID)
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
		// A player goes when he says so (GoHome): he can walk to the sign to read it.
		if a.GuestIsPlayer() {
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
		// Not here, because whoever moves him still has him in hand. TendJourneys does it. One for
		// whom the fog came has been faster than that.
		w.journeysNow(e.At).leaving[a.guestKey()] = e.At
		delete(w.journeys.fogs, a.ID)
	}))
}

// sendGuestOff ends the visit of a guest who is here or held. settled: his home knows it, and
// has him already.
func (w *World) sendGuestOff(a *Actor, settled bool, now time.Time) {
	if w.endVisitOf(a, settled, now) && a.GuestIsPlayer() {
		w.emit(&GuestWentHome{ActorID: a.ID, Login: a.LoginUsername, Village: a.Guest.VillageName, Address: w.VillageAddress(a.Guest.VillageID)})
	}
}

// endVisitOf is sendGuestOff without a word to a player. false: he is still here.
func (w *World) endVisitOf(a *Actor, settled bool, now time.Time) bool {
	j := w.journeysNow(now)
	fog, session := w.inTheFog(a, now), a.GuestSession
	if _, err := GuestLeaves(a.ID, now.UTC()).Fn(w); err != nil {
		log.Printf("sim/journey: %s does not leave: %v", a.DisplayName, err) // he is a guest and here
		return false
	}
	if fog {
		j.inFog[a.guestKey()] = true
	}
	if session != "" {
		j.gone[session] = GuestGone{Village: a.Guest.VillageName, Address: w.VillageAddress(a.Guest.VillageID), At: now}
	}
	delete(j.fogs, a.ID)
	a.Away.Settled = settled
	j.save = true
	return true
}

// knownRefusal is the reason of a journey_refused as one of our words. The other village can
// send any text.
func knownRefusal(reason string) string {
	switch reason {
	case RefusedFull, RefusedToday, RefusedTooMuch, RefusedName, RefusedNoPlace, RefusedLogin, RefusedLeaving:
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
