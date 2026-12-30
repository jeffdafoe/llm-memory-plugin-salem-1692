package sim

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"time"
)

// away_travel.go — LLM-1542: going away and coming back. What it means to be away, and how
// it is saved, is in away.go.
//
// Each of the two is one command on the world goroutine, so nobody ever sees a person who
// is half gone: a save is made of the world before the command or after it. Two commands
// for one person run one after the other, and the second finds nobody to send.

// ErrNotAVillager: only somebody who lives here goes and comes by these commands. Players
// and guests of other villages have ways of their own (LLM-1552, LLM-1546).
var ErrNotAVillager = errors.New("only a villager who lives here can be sent away or brought back")

// ErrNotAway: nobody of this id is on a journey.
var ErrNotAway = errors.New("nobody of this id is away from the village")

// ErrCannotGo says what keeps a villager in the village, for the operator.
type ErrCannotGo struct {
	Name   string
	Reason string
}

func (e ErrCannotGo) Error() string { return e.Name + " cannot go: " + e.Reason }

// AwayPerson is somebody who is not in the village, as the snapshot and the operator see
// him. The snapshot shares it, so it is never changed.
type AwayPerson struct {
	ID              ActorID
	DisplayName     string
	Kind            ActorKind
	Status          AwayStatus
	Since           time.Time
	WorkStructureID StructureID
	HomeStructureID StructureID
	RoomAccess      map[RoomAccessKey]*RoomAccess // the rooms that stay his
	Coins           int                           // the purse he took
	Pack            []AwayGoods                   // the goods he took
	Guest           *GuestMark                    // where he is from, for a guest who has gone home or is held
	Trip            *Trip                         // which journey of our own person, and where to. nil without another village
	Settled         bool                          // the home of a guest who has gone knows it
	CalledHome      bool                          // his home has called him, and he is not back yet
	Login           string                        // of a player
	There           bool                          // the other village has said that he is there
	Took            *Purse                        // what he had when he left; nil when this engine did not see that
	Own             *Purse                        // what a guest who is held has: it is in his own row, and not with him
	BackBy          time.Time                     // when his home can have him back without a word from there, as long as it allows him nothing more
}

// keptFromLeaving is what keeps a villager in the village, in words for the operator, or
// "". Each is something that needs him here and ends by itself, so nothing keeps anybody
// home for good.
//
// Three things are deliberately not on the list. Lodgers: a player's room is renewed every
// night by itself, so the keeper of an inn could never go (keeperIsAway has what becomes of
// them). A room he rents: it stays his until his nights are over. A batch he has begun: it
// waits, as it does each night.
func keptFromLeaving(w *World, a *Actor, now time.Time) string {
	for _, o := range w.Orders {
		if o != nil && o.State == OrderStateReady && orderInvolves(o, a.ID) {
			return fmt.Sprintf("order %d (%s) is open", o.ID, o.Item)
		}
	}
	for _, o := range w.LaborLedger {
		if o == nil || (o.WorkerID != a.ID && o.EmployerID != a.ID) {
			continue
		}
		if o.State == LaborStateBooked || o.State == LaborStateEnRoute || o.State == LaborStateWorking {
			return fmt.Sprintf("job %d is not done", o.ID)
		}
	}
	for _, d := range w.WageDebts {
		if d != nil && (d.WorkerID == a.ID || d.EmployerID == a.ID) {
			return fmt.Sprintf("the wages of job %d are not paid", d.LaborID)
		}
	}
	for _, c := range w.CourtCases {
		if c != nil && c.Status == CourtCaseStatusPending && c.Involves(a.ID) {
			return "a court case is not heard yet"
		}
	}
	for _, e := range w.SummonErrands {
		if e != nil && (e.SummonerID == a.ID || e.MessengerID == a.ID || e.TargetID == a.ID) {
			return "somebody has been sent for, and that is not over"
		}
	}
	switch {
	case courtCallFor(w, a, now) != nil || atCourt(w, a):
		return "the court calls"
	case a.PendingSummon != nil:
		return "somebody waits for them at a meeting place"
	case actorAsleepAt(a, now):
		return "asleep"
	case RouteInFlight(w, a.ID):
		return "out on a round"
	case a.SourceActivity != nil:
		return "in the middle of something"
	}
	return ""
}

// SendAway takes a villager out of the village with a purse and a pack out of what he has.
// The rest of his coins and goods stays in his row at home. goods has one row for each
// kind. Everything is checked before anything changes.
func SendAway(id ActorID, coins int, goods []ActorInventoryRow, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if w.AwayActors[id] != nil {
			return nil, ErrCannotGo{Name: w.AwayActors[id].DisplayName, Reason: "already away"}
		}
		a := w.Actors[id]
		if a == nil {
			return nil, ErrActorNotFound
		}
		if !mayBeSentAway(a) {
			return nil, ErrNotAVillager
		}
		if reason := keptFromLeaving(w, a, now); reason != "" {
			return nil, ErrCannotGo{Name: a.DisplayName, Reason: reason}
		}
		if coins < 0 || coins > a.Coins {
			return nil, fmt.Errorf("%w: %d coins of %d", ErrHoldingsUnderflow, coins, a.Coins)
		}
		take := make(map[ItemKind]int, len(goods))
		for _, row := range goods {
			kind, ok := resolveItemKind(w, row.ItemKind)
			if !ok {
				return nil, fmt.Errorf("%w: %q", ErrUnknownItemKind, row.ItemKind)
			}
			if take[kind] != 0 || row.Quantity <= 0 {
				return nil, ErrInvalidInventory
			}
			if row.Quantity > a.Inventory[kind] {
				return nil, fmt.Errorf("%w: %d %s of %d", ErrHoldingsUnderflow, row.Quantity, kind, a.Inventory[kind])
			}
			take[kind] = row.Quantity
		}

		w.goAway(a, coins, take, now)
		return w.awayPerson(a), nil
	}}
}

// mayBeSentAway reports whether this is a villager who can leave the village by the word of an
// operator, or by his own.
func mayBeSentAway(a *Actor) bool {
	return isAgentNPC(a) && !a.FromElsewhere() && a.FamiliarOf == "" && !IsMagistrateActorID(a.ID)
}

// goAway takes somebody out of the village with what he takes. The caller has checked all.
func (w *World) goAway(a *Actor, coins int, take map[ItemKind]int, now time.Time) {
	takeOutOfTheVillage(w, a, now)
	a.Away = packUp(a, coins, take, now)
	w.AwayActors[a.ID] = a
	log.Printf("sim/away: %s (%s) goes away with %d coins and %d kinds of goods", a.DisplayName, a.ID, coins, len(take))
}

// takeOutOfTheVillage ends what he is doing and takes him out of World.Actors. The caller
// puts him into World.AwayActors in the same command, with a.Away set.
func takeOutOfTheVillage(w *World, a *Actor, now time.Time) {
	// First out of what he is doing, while he can still be looked up: those who listen
	// to these events read him (as in DeleteActor and removeVisitor).
	if a.MoveIntent != nil {
		to, attempt := a.MoveIntent.Destination, a.MoveIntent.AttemptID
		a.MoveIntent = nil
		emitMoveStopped(w, a, to, MoveStoppedCancelled, attempt, now)
	}
	clearActiveRoute(w, a.ID)
	putOutLantern(w, a, now) // a candle does not burn down in a pack
	leaveHuddleBeforeRemoval(w, a, now)
	w.emit(&ActorDeparted{
		ActorID:               a.ID,
		DisplayName:           a.DisplayName,
		LastInsideStructureID: a.InsideStructureID,
		LastPosition:          a.Pos,
		At:                    now,
	})
	setActorInsideStructure(w, a, "")
	delete(w.outdoorActors, a.ID)
	delete(w.Actors, a.ID)

	// Last, because the events above can wake him or give him something to answer.
	clearStateOfBeingHere(a)
}

// packUp moves coins and goods from what he has at home into a new away record.
func packUp(a *Actor, coins int, take map[ItemKind]int, now time.Time) *AwayRecord {
	r := &AwayRecord{Status: AwayTraveling, Since: now, Coins: coins}
	a.Coins -= coins
	for kind, qty := range take {
		bought := a.BoughtFrom[kind] // before takeStock, which forgets it with the last one
		r.Pack = append(r.Pack, AwayGoods{Kind: kind, Qty: qty, Worn: a.takeStock(kind, qty), Bought: bought})
	}
	// The order of a Go map is random. By kind, as the database gives them back.
	slices.SortFunc(r.Pack, func(x, y AwayGoods) int { return cmp.Compare(x.Kind, y.Kind) })
	return r
}

// BringBack puts a villager who is away into the village again, with what is in his purse
// and his pack. He comes in on the road, as a traveler does. Nothing is reckoned for the time
// he was gone: his needs and his batch are as he left them.
//
// Somebody who is in another village cannot be here as long as he may be there. Then that
// village is asked to send him home, and the answer has CalledHome. If it does not, he comes
// after HomeWait by himself (journey_home.go). A guest
// from another village is called to his home (guest_fog.go).
func BringBack(id ActorID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if a := w.anyActor(id); a != nil && a.Guest != nil && !a.isAway(AwayLeft) {
			return SendGuestHome(id, now).Fn(w)
		}
		a := w.AwayActors[id]
		if a == nil || a.Away == nil || a.Away.Status != AwayTraveling {
			return nil, ErrNotAway
		}
		if !isAgentNPC(a) && a.Away.Trip == nil {
			return nil, ErrNotAVillager // a player is away on a journey only
		}
		person := w.awayPerson(a)
		if t := a.Away.Trip; t != nil {
			if !w.mayTakeBack(t, now) {
				w.journeysNow(now).recalled[t.ID] = true
				person.CalledHome = true
				return person, nil
			}
			w.endOverdue(a, now)
			return person, nil
		}
		// The columns hold no more. A save would fail on the coins, and cut the goods.
		if a.Coins > math.MaxInt32-a.Away.Coins {
			return nil, ErrHoldingsOverflow
		}
		for _, g := range a.Away.Pack {
			if a.Inventory[g.Kind] > math.MaxInt16-g.Qty {
				return nil, ErrHoldingsOverflow
			}
		}
		w.putBackHome(a, a.Away.Coins, a.Away.Pack, "", now.UTC())
		return person, nil
	}}
}

// putBackHome puts one of our own people into the village, with this purse and pack on top of
// what stayed at home. The caller has checked that the columns can hold it.
func (w *World) putBackHome(a *Actor, coins int, pack []AwayGoods, villageID string, now time.Time) {
	gone := now.Sub(a.Away.Since)
	delete(w.AwayActors, a.ID)
	a.Coins += coins
	for _, g := range pack {
		a.putBack(g.Kind, g.Qty, g.Worn, g.Bought)
	}
	a.Away = nil

	clearStateOfBeingHere(a) // a room that ended while he was gone has asked him for a turn
	fillMissingNeeds(a)
	w.dropLostHomes(a)
	comeInByTheRoad(w, a, villageID, now)
	requestNoticeTurn(w, a, now) // what he was not told before he left
	log.Printf("sim/away: %s (%s) is back after %s", a.DisplayName, a.ID, gone.Round(time.Minute))
}

// comeInByTheRoad puts somebody who is not in the village at the sign for the village that
// he comes from, or on a road at the edge of the map (arrivalPlace).
func comeInByTheRoad(w *World, a *Actor, villageID string, now time.Time) {
	if at, ok := arrivalPlace(w, a, villageID); ok {
		a.Pos = at
	}
	comeInWhereHeStands(w, a, now)
}

// comeInWhereHeStands puts somebody who is not in the village at the tile that he has.
func comeInWhereHeStands(w *World, a *Actor, now time.Time) {
	w.Actors[a.ID] = a
	w.outdoorActors[a.ID] = struct{}{}
	// Without a road he stands where he left, and that can be inside a building.
	updateInsideStructureIDFromTileOwnership(w, a)
	w.emit(&NPCCreated{
		ActorID:           a.ID,
		DisplayName:       a.DisplayName,
		Kind:              a.Kind,
		LLMAgent:          a.LLMAgent,
		X:                 a.Pos.X,
		Y:                 a.Pos.Y,
		Facing:            a.Facing,
		Sprite:            w.Sprites[a.SpriteID],
		InsideStructureID: a.InsideStructureID,
		RoomSquare:        copyRoomSquare(a.RoomSquare),
		At:                now,
	})
}

// AwayPeople is a Command that lists everybody who is not in the village, by id. Without those
// who were never here (visit_days.go).
func AwayPeople() Command {
	return Command{Fn: func(w *World) (any, error) {
		return slices.DeleteFunc(awayPeople(w), func(p AwayPerson) bool { return p.Guest.NeverHere() }), nil
	}}
}

func awayPeople(w *World) []AwayPerson {
	out := make([]AwayPerson, 0, len(w.AwayActors))
	for _, a := range w.AwayActors {
		out = append(out, w.awayPerson(a))
	}
	slices.SortFunc(out, func(x, y AwayPerson) int { return cmp.Compare(x.ID, y.ID) })
	return out
}

// awayPerson copies what others may read of somebody who is away.
func (w *World) awayPerson(a *Actor) AwayPerson {
	r := a.Away.Clone()
	there, called := false, false
	var took, own *Purse
	var backBy time.Time
	if r.Trip != nil {
		there, called = w.journeys.there[r.Trip.ID], w.journeys.recalled[r.Trip.ID]
		took = w.journeys.took[r.Trip.ID]
		if !w.journeys.began.IsZero() && !w.journeys.unleased[r.Trip.ID] {
			backBy = w.lastYes(r.Trip).Add(HomeWait)
		}
	}
	if r.Status == AwayHeld {
		own = &Purse{Coins: a.Coins, Goods: cloneInventory(a)}
	}
	return AwayPerson{
		Took: took, Own: own, BackBy: backBy,
		Login: a.LoginUsername, There: there, CalledHome: called,
		ID: a.ID, DisplayName: a.DisplayName, Kind: a.Kind, Status: r.Status, Since: r.Since,
		WorkStructureID: a.WorkStructureID, HomeStructureID: a.HomeStructureID, RoomAccess: cloneRoomAccess(a.RoomAccess),
		Coins: r.Coins, Pack: r.Pack, Guest: a.Guest, Trip: r.Trip, Settled: r.Settled,
	}
}

// keeperIsAway reports whether the place has no keeper because he is on a journey.
//
// A player who has a room there keeps it without paying (RebookLodgersDue): there is
// nobody to take the coins, and without this he would lose his room because the
// innkeeper travels. A villager's room ends at checkout as always. He has nobody to buy
// the next night of, and finds another bed.
func keeperIsAway(w *World, at StructureID) bool {
	if _, keeper := keeperForStructure(w, at); keeper != nil {
		return false
	}
	for _, a := range w.AwayActors {
		if a.WorkStructureID == at && a.Away.Status == AwayTraveling {
			return true
		}
	}
	return false
}

// awayByName finds somebody who is on a journey by the name a villager uses for him, for
// an answer that is truer than "there is no one called that".
func awayByName(w *World, name string) *Actor {
	for _, a := range w.AwayActors {
		if a.Away.Status == AwayTraveling && summonTargetMatches(a.DisplayName, name) {
			return a
		}
	}
	return nil
}
