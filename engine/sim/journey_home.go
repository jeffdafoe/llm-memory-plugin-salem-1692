package sim

import (
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// journey_home.go — LLM-1546: the part of the traveler's own village. See journey.go.

// ErrNoTerms: the other village has not said yet what a guest may bring. It is asked as soon
// as the road is open, so this lasts some seconds.
var ErrNoTerms = errors.New("the other village has not said yet what a guest may bring")

// ErrNights: a journey is for 1 to MaxGuestNights nights.
var ErrNights = fmt.Errorf("a journey is for 1 to %d nights", MaxGuestNights)

// StartJourney sends a villager to another village. He takes coins and goods as with
// SendAway. What the other village does not know or does not let in stays at home, and so
// does what is over our own limit for the way back.
//
// He means to stay for 1 to MaxGuestNights nights. The road must be open. It does not check that he stands at the sign (World.SignTo).
func StartJourney(id ActorID, villageID string, nights, coins int, goods []ActorInventoryRow, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if a := w.Actors[id]; a != nil && !mayBeSentAway(a) {
			return nil, ErrNotAVillager // a player goes by himself (StartPlayerJourney)
		}
		if err := w.JourneyTo(villageID); err != nil {
			return nil, err
		}
		if nights < 1 || nights > MaxGuestNights {
			return nil, ErrNights
		}
		j := w.journeysNow(now)
		terms, ok := j.terms[villageID]
		if !ok {
			return nil, ErrNoTerms
		}
		if a := w.Actors[id]; a != nil && !nameForAGuest(a.DisplayName) {
			return nil, ErrCannotGo{Name: a.DisplayName, Reason: "no village takes a guest with this name"}
		}
		letsIn := w.lettingIn(villageID, terms)
		most := min(terms.MaxGoods, w.Settings.JourneyMaxGoods)
		var take []ActorInventoryRow
		for _, row := range goods {
			kind, ok := resolveItemKind(w, row.ItemKind)
			if !ok {
				return nil, fmt.Errorf("%w: %q", ErrUnknownItemKind, row.ItemKind)
			}
			if row.Quantity > most {
				row.Quantity = most
			}
			if row.Quantity != 0 && len(take) < maxKindsCarried && letsIn(kind) { // below zero is for SendAway to refuse
				take = append(take, row)
			}
		}
		if _, err := SendAway(id, min(coins, max(0, terms.MaxCoins), w.Settings.JourneyMaxCoins), take, now.UTC()).Fn(w); err != nil {
			return nil, err
		}
		a := w.AwayActors[id]
		w.beginTrip(a, villageID, nights, now)
		return w.awayPerson(a), nil
	}}
}

// beginTrip gives somebody who has just gone away his journey.
func (w *World) beginTrip(a *Actor, villageID string, nights int, now time.Time) {
	j := w.journeysNow(now)
	a.Away.Trip = &Trip{ID: newUUIDv4(), VillageID: villageID, VillageName: w.villageNamed(villageID), Nights: nights, HeardAt: now.UTC()}
	j.unleased[a.Away.Trip.ID] = true
	took := purseOf(a.Away.Coins, a.Away.Pack)
	j.took[a.Away.Trip.ID] = &took
	j.save = true
	delete(j.ends, a.ID)
	log.Printf("sim/journey: %s (%s) goes to %s, trip %s", a.DisplayName, a.ID, a.Away.Trip.VillageName, a.Away.Trip.ID)
}

// nameForAGuest reports whether another village takes a guest of this name.
func nameForAGuest(name string) bool {
	return utf8.RuneCountInString(name) <= MaxGuestNameLen && playerNameSpelled(name) && !hasWordOf(name)
}

// traveler finds one of our own people by his trip, or nil.
func traveler(people map[ActorID]*Actor, key tripKey) *Actor {
	for _, a := range people {
		if t := a.trip(); t != nil && t.ID == key.trip && t.VillageID == key.village {
			return a
		}
	}
	return nil
}

// sayAtHome adds what the other village must know of one of our people who is there.
func (w *World) sayAtHome(singles []single, a *Actor, now time.Time, step *JourneyStep) []single {
	j, t := &w.journeys, a.Away.Trip
	key := tripKey{t.VillageID, t.ID}
	switch {
	case !j.there[t.ID]:
		return append(singles, single{saying{journeyGuest, key}, func() {
			coins, pack := carriedBy(a)
			step.say(t.VillageID, journeyGuest, JourneyBody{
				Trip: t.ID, Person: a.ID, Name: a.DisplayName, Look: a.SpriteID,
				Coins: coins, Pack: w.goodsForTheRoad(pack, map[string]string{}), Needs: a.Needs,
				Nights: t.Nights, Shop: w.shopOf(a), Login: a.LoginUsername, Layers: w.lookForTheRoad(a),
			})
		}})
	case j.recalled[t.ID]:
		return append(singles, single{saying{journeyRecall, key}, func() {
			step.say(t.VillageID, journeyRecall, JourneyBody{Trip: t.ID})
		}})
	case j.knocks[t.ID] != nil:
		w.sayKnock(key, now, step) // a player waits for it
	}
	return singles
}

// shopOf is the name of the place that he keeps, or "".
func (w *World) shopOf(a *Actor) string {
	if s := w.Structures[a.WorkStructureID]; s != nil && a.WorkStructureID != a.HomeStructureID {
		return s.DisplayName
	}
	return ""
}

// homeHears works on what the host says of one of our people.
func (w *World) homeHears(from, kind string, b JourneyBody, now time.Time, step *JourneyStep) {
	j, key := &w.journeys, tripKey{from, b.Trip}
	a, saved := traveler(w.AwayActors, key), traveler(j.saved, key)
	if a == nil {
		// He is not on this trip: he is home, or this village comes from a backup and knows
		// nothing of it, or the other one made it up. If he has just come home, the answer
		// waits for the save (JourneysSaved): after a crash he would be there again.
		if saved == nil {
			step.say(from, journeyClosed, JourneyBody{Trip: b.Trip})
		}
		return
	}
	t := a.Away.Trip
	t.HeardAt = now.UTC()
	switch kind {
	case journeyIn:
		j.there[t.ID] = true
	case journeyDoorOpen:
		w.hearDoorOpen(t, b)
	case journeyRefused:
		// He is not there, so he can be here at once.
		j.refused++
		log.Printf("sim/journey: %s does not let %s in: %.40q", t.VillageName, a.DisplayName, b.Reason)
		w.journeyEnded(a, JourneyEnd{How: EndRefused, Reason: knownRefusal(b.Reason)}, now)
		if days := j.began24[a.ID]; len(days) > 0 && t.Carries == 0 { // he has what he took, so this was no journey
			j.began24[a.ID] = days[:len(days)-1]
		}
		if i := a.visitOn(t.ID); i >= 0 && a.Visits[i].Told == "" && t.Carries == 0 {
			a.dropVisit(t.ID)
		}
		if b.Reason == RefusedTooMuch {
			delete(j.terms, from) // they are not what they were, so it is asked again
		}
		w.comeHome(a, EndRefused, a.Away.Coins, a.Away.Pack, a.Away.Kept, now)
		if isAgentNPC(a) {
			w.tellRefused(a, t.VillageName, knownRefusal(b.Reason), now)
		}
	case journeyBack:
		coins, pack, kept, lost := w.whatComesHome(a, b, now)
		w.journeyEnded(a, JourneyEnd{How: EndBack, Fog: b.Fog, LostCoins: max(b.Coins, 0) - coins, Lost: lost, Kept: len(kept)}, now)
		needsFromTheRoad(a, b.Needs)
		w.comeHome(a, EndBack, coins, pack, kept, now)
		if b.Fog {
			w.tellOfFog(a, t.VillageName, true, now)
		}
	}
}

// whatComesHome is what the host says that he has, as far as we take it. What is over the
// limit for one journey, or unknown here, is left out with a line in the log. It is never an
// error: he must be able to come home. kept are goods of a village that have no entry here. They
// are his all the same, and wait for one.
func (w *World) whatComesHome(a *Actor, b JourneyBody, now time.Time) (int, Goods, []KeptGood, []ActorInventoryRow) {
	coins := min(max(b.Coins, 0), w.Settings.JourneyMaxCoins)
	pack, strange, lost := w.goodsFromTheRoad(b.Pack, w.Settings.JourneyMaxGoods, now)
	var kept []KeptGood
	for _, g := range strange {
		kept = append(kept, KeptGood{JourneyGoods: g, From: a.Away.Trip.VillageID})
	}
	over := goodsInWords(lost)
	if coins != b.Coins {
		over = append(over, fmt.Sprintf("%d coins", b.Coins-coins))
	}
	if len(over) > 0 && w.journeys.due("log", tripKey{a.Away.Trip.VillageID, b.Trip}, sayEvery, now) {
		log.Printf("sim/journey: not taken from %s, whom %s has on trip %s: %s",
			a.DisplayName, a.Away.Trip.VillageName, b.Trip, strings.Join(over, ", "))
	}
	return coins, pack, kept, lost
}

// comeHome ends a journey. how is one of the End words. What he cannot hold is cut: the fresh ones
// first, so that a worn one stays the one that he had.
func (w *World) comeHome(a *Actor, how string, coins int, pack Goods, kept []KeptGood, now time.Time) {
	t, j := a.Away.Trip, w.journeysNow(now)
	if len(kept) > 0 {
		var over []ActorInventoryRow
		a.Kept, over = withKept(a.Kept, kept)
		log.Printf("sim/journey: %d kinds of goods are kept for %s, one of them because: %s", len(kept), a.DisplayName, w.whyStrange(t.VillageID, kept[0].Of))
		if len(over) > 0 {
			log.Printf("sim/journey: there is no room to keep %s", strings.Join(goodsInWords(over), ", "))
		}
		if isAgentNPC(a) {
			RecordChangeNotice(w, a, GoodsKeptChange{Village: t.VillageName}, now)
		}
	}
	coins = min(coins, max(0, math.MaxInt32-a.Coins))
	for kind, qty := range pack.Kinds() {
		pack.Spend(kind, qty-max(0, maxOfKind-a.Goods.Count(kind)))
	}
	a.endVisit(t.ID, now)
	w.tripEnded(t, how, purseOf(coins, pack), now)
	w.putBackHome(a, coins, pack, t.VillageID, now.UTC())
	delete(j.answered, t.ID)
	delete(j.unleased, t.ID)
	delete(j.there, t.ID)
	delete(j.recalled, t.ID)
	delete(j.knocks, t.ID)
	j.save = true
}

// mayTakeBack reports whether he can be here again without a word from the host, because he
// cannot be active there any more. Rule 4 in journey.go.
func (w *World) mayTakeBack(t *Trip, now time.Time) bool {
	if w.journeysNow(now).unleased[t.ID] {
		return true // nobody lets him in without a lease, and there was none
	}
	return shortestSince(w.lastYes(t), now) >= HomeWait
}

// lastYes is when his home last said that he may be there, or may have said it: the answers of the
// engine that ran before this one are not known.
func (w *World) lastYes(t *Trip) time.Time {
	if last, ok := w.journeys.answered[t.ID]; ok {
		return last
	}
	return w.journeys.began
}

// endOverdue brings him home without a word from the host, with what it said last that he
// has. In the fog, but for a villager who was never let in: he turned back on the road.
func (w *World) endOverdue(a *Actor, now time.Time) {
	t, never := a.Away.Trip, w.neverLetIn(a, now)
	there := !w.journeysNow(now).unleased[t.ID]
	if there {
		w.journeys.overdue++
	}
	log.Printf("sim/journey: %s comes home from %s without a word from there. The last one was at %s", a.DisplayName, t.VillageName, t.HeardAt.Format(time.DateTime))
	w.journeyEnded(a, JourneyEnd{How: EndSilent, Fog: there, Kept: len(a.Away.Kept)}, now)
	w.comeHome(a, EndSilent, a.Away.Coins, a.Away.Pack, a.Away.Kept, now)
	if never {
		w.turnBack(a, fmt.Sprintf("You set out for %s, but the road could not be passed, and you came home again.", t.VillageName), now)
	} else {
		w.tellOfFog(a, t.VillageName, there, now)
	}
}

// tendTravelers brings a villager home whom nobody has told of for two days, and everybody who
// was called home and whom the other village has not sent. The ticker of the roads calls it,
// which runs in every village.
func (w *World) tendTravelers(now time.Time) {
	w.tendPlayersOnTheRoad(now)
	w.forgetOldVisits(now)
	w.callOverdueHome(now)
	w.forgetEndedTrips(now)
	var overdue []*Actor
	for _, a := range w.AwayActors {
		t := a.trip()
		if t == nil || !w.mayTakeBack(t, now) {
			continue
		}
		if w.journeys.recalled[t.ID] || isAgentNPC(a) && now.Sub(t.HeardAt) >= SilentHost || w.neverLetIn(a, now) {
			overdue = append(overdue, a)
		}
	}
	for _, a := range overdue {
		w.endOverdue(a, now)
	}
}
