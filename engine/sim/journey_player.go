package sim

import (
	"encoding/json"
	"errors"
	"log"
	"maps"
	"slices"
	"time"
)

// journey_player.go — LLM-1552: a player goes to another village and comes home: the part of
// his own village. What makes a journey safe is the same as for a villager (journey.go). What
// is different:
//
//   - He goes from the sign for that village, by his own word, and comes home when he likes.
//   - He takes his whole purse and pack. What the other village does not take stays at home.
//   - He plays there with the page of that village, so his browser must get in. His password
//     is for his home only. So his home makes a door code, and he takes it there
//     (guest_door.go).
//
// The code itself is known to his browser and to nobody else: this village sends only its
// hash over the road, and forgets the code.

var (
	ErrNotAtSign      = errors.New("you do not stand at the sign for the road there")
	ErrTakesNoPlayers = errors.New("the other village does not take players yet")
	ErrNoVillageTakes = errors.New("no other village takes a guest with your name")
	ErrNotThereYet    = errors.New("the other village has not said yet that you are there")
	ErrCalledHome     = errors.New("you are on your way home")
	ErrNoAddress      = errors.New("it is not known where the other village is played")
	ErrEnoughForToday = errors.New("you have been on the road enough for one day")
	ErrBeginsAtHome   = errors.New("you are a guest here, and every journey begins at home")
)

const (
	// knockTime is how long a door code is asked for. The player waits for it.
	knockTime = 20 * time.Second
	// knockEvery is how often the other village is asked for it.
	knockEvery = 3 * time.Second
	// journeyEndKept is how long a player can read how his journey ended.
	journeyEndKept = time.Hour
)

// JourneyPlan is what a player takes with him to another village, and what stays at home.
type JourneyPlan struct {
	VillageID, VillageName string
	Coins, StayCoins       int
	Goods, Stay            []ActorInventoryRow // by kind
}

// How a journey of a player ended.
const (
	EndBack    = "back"    // he came home
	EndRefused = "refused" // the other village did not let him in: Reason
	EndSilent  = "silent"  // it did not say any more where he was
)

// JourneyEnd is how the last journey of a player ended, for him to read. In memory only.
type JourneyEnd struct {
	At                     time.Time
	VillageID, VillageName string
	How, Reason            string
	// What he had and could not bring home: over the limits, or a good that is unknown here.
	LostCoins int
	Lost      []ActorInventoryRow
	// MoreLost: and other goods, that this village has no name for, or too many to list.
	MoreLost bool
}

// playerOf finds the character of somebody who lives here, in the village or away.
func (w *World) playerOf(login string) *Actor {
	for _, a := range w.everybody() {
		if login != "" && a != nil && a.Kind == KindPC && a.LoginUsername == login {
			return a
		}
	}
	return nil
}

// planJourney checks all that a player needs to go to a village, and divides what he has.
func (w *World) planJourney(login, villageID string, now time.Time) (*Actor, JourneyPlan, error) {
	plan := JourneyPlan{VillageID: villageID, VillageName: w.villageNamed(villageID)}
	a := w.playerOf(login)
	switch {
	case a == nil:
		return nil, plan, ErrPCNotFound
	case a.Guest != nil:
		return nil, plan, ErrBeginsAtHome
	case a.Away != nil:
		return nil, plan, ErrPlayerAway
	}
	if err := w.JourneyTo(villageID); err != nil {
		return nil, plan, err
	}
	sign := w.SignTo(villageID, a.Pos)
	if sign == nil || a.InsideStructureID != "" || a.MoveIntent != nil || a.Pos.Chebyshev(sign.Pos.Tile()) > guestSignReach {
		return nil, plan, ErrNotAtSign
	}
	terms, ok := w.journeysNow(now).terms[villageID]
	switch {
	case !ok:
		return nil, plan, ErrNoTerms
	case !terms.Players:
		return nil, plan, ErrTakesNoPlayers
	case !nameForAGuest(a.DisplayName) || !loginShape.MatchString(a.LoginUsername):
		return nil, plan, ErrNoVillageTakes
	}
	if reason := keptFromLeaving(w, a, now); reason != "" {
		return nil, plan, ErrCannotGo{Name: a.DisplayName, Reason: reason}
	}
	if len(w.journeysOfTheDay(a.ID, now)) >= w.Settings.PlayerJourneysPerDay {
		return nil, plan, ErrEnoughForToday
	}

	plan.Coins = min(a.Coins, max(0, terms.MaxCoins), max(0, w.Settings.JourneyMaxCoins))
	plan.StayCoins = a.Coins - plan.Coins
	knows := map[ItemKind]bool{}
	for _, kind := range terms.Kinds {
		knows[kind] = true
	}
	most := max(0, min(terms.MaxGoods, w.Settings.JourneyMaxGoods))
	for _, kind := range slices.Sorted(maps.Keys(a.Inventory)) {
		has, takes := a.Inventory[kind], 0
		if knows[kind] && w.ItemKinds[kind] != nil && !w.staysAtHome(kind) && len(plan.Goods) < maxKindsCarried {
			takes = min(has, most)
		}
		if takes > 0 {
			plan.Goods = append(plan.Goods, ActorInventoryRow{ItemKind: string(kind), Quantity: takes})
		}
		if has > takes {
			plan.Stay = append(plan.Stay, ActorInventoryRow{ItemKind: string(kind), Quantity: has - takes})
		}
	}
	return a, plan, nil
}

// journeysOfTheDay is when a player began the journeys of the last 24 hours. What he brings
// home is the word of the other village, and its limit is for one journey. So without this one
// a player and a village that lies could make as many coins as they like. In memory only, as
// letIn: neither of the two can make the engine restart.
func (w *World) journeysOfTheDay(id ActorID, now time.Time) []time.Time {
	j := w.journeysNow(now)
	j.began24[id] = slices.DeleteFunc(j.began24[id], func(at time.Time) bool { return now.Sub(at) >= 24*time.Hour })
	return j.began24[id]
}

// PlanPlayerJourney is what a player would take to another village, or why he cannot go. It
// changes nothing.
func PlanPlayerJourney(login, villageID string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		_, plan, err := w.planJourney(login, villageID, now)
		return plan, err
	}}
}

// StartPlayerJourney sends a player to the village whose sign he stands at.
func StartPlayerJourney(login, villageID string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, plan, err := w.planJourney(login, villageID, now)
		if err != nil {
			return plan, err
		}
		take := make(map[ItemKind]int, len(plan.Goods))
		for _, g := range plan.Goods {
			take[ItemKind(g.ItemKind)] = g.Quantity
		}
		w.goAway(a, plan.Coins, take, now.UTC())
		w.beginTrip(a, villageID, 1, now) // the nights are for a villager
		w.journeys.began24[a.ID] = append(w.journeysOfTheDay(a.ID, now), now)
		return plan, nil
	}}
}

// CallPlayerHome brings a player home who is in another village. He walks to the road there,
// for some minutes at most. Or he is here at once, when he cannot be active there any more.
func CallPlayerHome(login string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.playerOf(login)
		if a == nil || a.trip() == nil {
			return nil, ErrNotAway
		}
		return BringBack(a.ID, now).Fn(w)
	}}
}

// knock is a door code that a player waits for, until the other village knows it.
type knock struct {
	hash   string
	since  time.Time
	opened chan struct{} // closed when the other village has said that it does
}

// Doorway is where a player gets in with his code, as soon as Opened is closed.
type Doorway struct {
	Address string
	Opened  <-chan struct{}
}

// AskDoor asks the village in which a player is to open its door for a code. hash is that of
// the code (SecretHash). It replaces the one that he asked for before.
func AskDoor(login, hash string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, j := w.playerOf(login), w.journeysNow(now)
		t := a.trip()
		if t == nil {
			return nil, ErrNotAway
		}
		address := w.VillageAddress(t.VillageID)
		switch {
		case j.recalled[t.ID]:
			return nil, ErrCalledHome
		case !w.RoadsOpenNow()[t.VillageID]:
			return nil, ErrRoadImpassable
		case !j.there[t.ID]:
			return nil, ErrNotThereYet
		case address == "":
			return nil, ErrNoAddress
		}
		k := &knock{hash: hash, since: now, opened: make(chan struct{})}
		j.knocks[t.ID] = k
		delete(j.said, saying{journeyDoor, tripKey{t.VillageID, t.ID}})
		return Doorway{Address: address, Opened: k.opened}, nil
	}}
}

func (w *World) sayKnock(key tripKey, now time.Time, step *JourneyStep) {
	j := &w.journeys
	if k := j.knocks[key.trip]; now.Sub(k.since) >= knockTime {
		delete(j.knocks, key.trip)
	} else if j.due(journeyDoor, key, knockEvery, now) {
		step.say(key.village, journeyDoor, JourneyBody{Trip: key.trip, Door: k.hash})
	}
}

func (w *World) hearDoorOpen(t *Trip, b JourneyBody) {
	if k := w.journeys.knocks[t.ID]; k != nil && k.hash == b.Door {
		close(k.opened)
		delete(w.journeys.knocks, t.ID)
	}
}

// journeyEnded keeps how the journey of a player ended. Call it before comeHome.
func (w *World) journeyEnded(a *Actor, end JourneyEnd, now time.Time) {
	if a.Kind != KindPC {
		return
	}
	end.At, end.VillageID, end.VillageName = now.UTC(), a.Away.Trip.VillageID, a.Away.Trip.VillageName
	// The other village can write anything for a kind. The log has it.
	all := len(end.Lost)
	end.Lost = slices.DeleteFunc(end.Lost, func(g ActorInventoryRow) bool { return w.ItemKinds[ItemKind(g.ItemKind)] == nil || g.Quantity <= 0 })
	end.MoreLost = len(end.Lost) < all || all >= maxGoodsNotTaken
	w.journeysNow(now).ends[a.ID] = end
}

// tendPlayersOnTheRoad forgets what nobody waits for any more.
func (w *World) tendPlayersOnTheRoad(now time.Time) {
	j := w.journeysNow(now)
	maps.DeleteFunc(j.ends, func(_ ActorID, e JourneyEnd) bool { return now.Sub(e.At) >= journeyEndKept })
	maps.DeleteFunc(j.knocks, func(_ string, k *knock) bool { return now.Sub(k.since) >= knockTime })
}

// lookForTheRoad is the outfit that a player has chosen, for another village. nil for
// everybody who does not wear one of his own.
func (w *World) lookForTheRoad(a *Actor) json.RawMessage {
	if a.Kind != KindPC {
		return nil
	}
	return w.chosenOutfit(a.ID)
}

// GuestDress is the look of a player who may come in: his own row of npc_sprite here.
type GuestDress struct {
	Village, Trip string
	Sprite        *Sprite
}

// maxLayersBytes is the most that the layers of a look may have. Our own have some 1000.
const maxLayersBytes = 16 << 10

// dressFor makes the look of a player who may come in, or nil when there is none to make: then
// he comes in with the look of anybody. Nothing is made for somebody who will be refused, or
// his village could fill the table: those who are refused count for no limit.
func (w *World) dressFor(key tripKey, b JourneyBody, now time.Time) *GuestDress {
	if b.Login == "" || len(b.Layers) == 0 || len(b.Layers) > maxLayersBytes {
		return nil
	}
	in, err := w.arrivalFrom(key, b, now)
	if err != nil {
		return nil
	}
	id, err := GuestActorID(in.Mark.VillageID, in.Mark.HomeActorID)
	if err != nil || w.roomForGuest(id, now) != nil || in.hasRoomForName(w, id) != nil {
		return nil
	}
	if _, ok := arrivalPlace(w, &Actor{ID: id}, key.village); !ok {
		return nil
	}
	layers := OutfitAsKnownHere(b.Layers)
	if layers == nil {
		return nil
	}
	sprite, err := NewOutfitSprite(id, in.Name, layers)
	if err != nil {
		return nil
	}
	return &GuestDress{Village: key.village, Trip: key.trip, Sprite: sprite}
}

// GuestDressed lets a player in whose look is in the database now. saved is false when that
// went wrong: he comes in all the same, with the look of anybody.
func GuestDressed(d GuestDress, saved bool, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		j, key := w.journeysNow(now), tripKey{d.Village, d.Trip}
		var step JourneyStep
		if waits, ok := j.waiting[key]; ok && w.hasLease(key, now) && w.guestOn(key) == nil {
			delete(j.waiting, key)
			look := d.Sprite
			if !saved {
				look = nil
			}
			w.letIn(key, waits.body, look, now, &step)
		}
		return w.finishStep(step), nil
	}}
}

// putOnLook dresses a player who has just come in. He shows what he holds of it, as every
// player does (ReconcilePCOutfits).
func (w *World) putOnLook(a *Actor, look *Sprite, now time.Time) {
	if look == nil || look.ID != OutfitSpriteID(a.ID) {
		return
	}
	shown := pcShownSprite(a, look, look.Layers)
	w.InstallSprite(shown)
	a.SpriteID = shown.ID
	w.emit(&NPCSpriteChanged{ActorID: a.ID, Sprite: shown, At: now.UTC()})
}

// GoHome is the word of a guest who is a player, at the sign for his village.
func GoHome(login string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.playerOf(login)
		switch {
		case !a.GuestIsPlayer() || a.Away != nil:
			return nil, ErrNotAGuest
		case !GuestAtRoadHome(w, a):
			return nil, ErrNotAtSign
		case !w.RoadsOpenNow()[a.Guest.VillageID]:
			return nil, ErrRoadImpassable
		}
		home := a.Guest
		w.journeysNow(now)
		w.sendGuestOff(a, false, now)
		log.Printf("sim/journey: %s has gone home by the road", a.DisplayName)
		return home, nil
	}}
}
