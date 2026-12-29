package sim

import (
	"fmt"
	"log"
	"maps"
	"slices"
	"time"
)

// away.go — LLM-1542: people who belong to the village's record and are not in it.
//
// A villager or a player can be away on a journey, and a guest from another village can
// have gone home. Such a person is not in World.Actors but in World.AwayActors, a map of
// its own. About 200 loops go over World.Actors, so nothing can see, wake, tax or trade
// with somebody who is away, and none of those loops has to know that this exists.
//
// He is still in every save. The checkpoint deletes each `actor` row that it did not
// write, and the foreign keys then delete his memories, his relationships and his lines in
// the action log with it. That is why "just take him out of the map" would forget him.
//
// Two rules follow for new code:
//
//   - A loop that decides what happens IN the village uses World.Actors.
//   - A check that must agree with the database, which has everybody in one table, and a
//     look-up of who somebody IS, use World.everybody or World.anyActor: is this name
//     taken, is this room let, who was it that these coins came from.

// AwayStatus says why a person whose row the village keeps is not in it. The words are
// those of the column actor.presence, which says 'here' for everybody else.
type AwayStatus string

const (
	// AwayTraveling is one of our own people on a journey. He comes back.
	AwayTraveling AwayStatus = "away"
	// AwayLeft is a guest from another village who has gone home. His row stays, so that
	// the people here remember him.
	AwayLeft AwayStatus = "left"
	// AwayHeld is a guest whose home has not said lately that he may be here (journey.go).
	// He is out of the village until it does. What is his is in his own row, as when he is
	// here, and his orders, his jobs, his room and his sleep wait.
	AwayHeld AwayStatus = "held"
)

// AwayRecord is what the village keeps about a person's absence. Actor.Away points to it
// exactly while he is in World.AwayActors, and is nil for everybody in World.Actors.
//
// The actor's own Coins and Inventory are what he LEFT at home. What he took is here, so
// nobody can mix up the two, and his home can say at any time what is on the road.
type AwayRecord struct {
	Status AwayStatus
	Since  time.Time
	Coins  int
	Pack   []AwayGoods // by kind, each kind once
	// Trip is his journey to another village, nil for somebody whom an operator took out of
	// the village without one.
	Trip *Trip
	// Settled: the home of a guest who has left knows it. Until then it is told again.
	Settled bool
}

// Trip is a journey of one of our own people, as his home keeps it (journey.go).
type Trip struct {
	ID                     string    // a random UUID
	VillageID, VillageName string    // where he is
	Nights                 int       // how long he means to stay there
	Carries                int64     // the number of the last `carries` that was taken into Coins and Pack
	HeardAt                time.Time // when that village last said anything of him
}

// AwayGoods is one kind of good in the pack of a person who is away.
type AwayGoods struct {
	Kind   ItemKind
	Qty    int
	Worn   []int    // the wear left on each worn one among them, as takeStock returns it
	Bought Purchase // who it was bought of; zero when not known (bought_from.go)
}

// Clone copies the record with its goods. nil stays nil.
func (r *AwayRecord) Clone() *AwayRecord {
	if r == nil {
		return nil
	}
	cp := *r
	if r.Trip != nil {
		trip := *r.Trip
		cp.Trip = &trip
	}
	cp.Pack = slices.Clone(r.Pack)
	for i := range cp.Pack {
		cp.Pack[i].Worn = slices.Clone(cp.Pack[i].Worn)
	}
	return &cp
}

// everybody is World.Actors together with World.AwayActors, for a check that must agree
// with the database. Read it only: with nobody away it IS World.Actors.
func (w *World) everybody() map[ActorID]*Actor {
	if len(w.AwayActors) == 0 {
		return w.Actors
	}
	all := maps.Clone(w.Actors)
	maps.Copy(all, w.AwayActors)
	return all
}

// anyActor finds a person whether he is in the village or away, or nil.
func (w *World) anyActor(id ActorID) *Actor {
	if a := w.Actors[id]; a != nil {
		return a
	}
	return w.AwayActors[id]
}

// PlaceLoadedActors puts everybody who was loaded where he belongs: into the village, or
// among those who are away. Both loaders call it. The actors table is always read as a
// whole: the loaders of the child tables stop the start at a row whose parent they do not
// have, so a WHERE that leaves out the away people would do just that.
func (w *World) PlaceLoadedActors(loaded map[ActorID]*Actor) {
	w.Actors = make(map[ActorID]*Actor, len(loaded))
	w.AwayActors = make(map[ActorID]*Actor)
	for id, a := range loaded {
		if a != nil && a.Guest != nil && a.Away == nil {
			// Nobody knows yet if his home still has him on this journey. He may have been
			// taken home while this village was down (journey.go).
			a.Away = &AwayRecord{Status: AwayHeld, Since: time.Now().UTC()}
		}
		if a != nil && a.Away != nil {
			w.AwayActors[id] = a
		} else {
			w.Actors[id] = a
		}
	}
}

// settleAwayActorsOnLoad gives the people who are away what the start gives to those who
// are here, so that somebody who comes home after a restart is the man who left. Part of
// FinalizeLoad.
//
// His row can hold a place in the village although he is not in it: an engine from before
// this column, started again after a rollback, does not know that he is away and lets him
// walk about. So the state that belongs to being here is cleared again.
func (w *World) settleAwayActorsOnLoad() {
	w.DropAwayHuddleMembers()
	for _, a := range w.AwayActors {
		if a.isAway(AwayHeld) {
			clearStateOfHeld(a)
		} else {
			clearStateOfBeingHere(a)
		}
		fillMissingNeeds(a)
		w.dropLostHomes(a)
	}
}

// DropAwayHuddleMembers takes the people who are away out of the saved conversations. This
// engine never saves one there. An engine from before actor.presence does, when it was
// started again after a rollback and let him walk about. pg.LoadWorld calls it before its
// check of the conversations, which stops the start at a member who is not in the village.
func (w *World) DropAwayHuddleMembers() {
	for hid, h := range w.Huddles {
		if h == nil {
			continue
		}
		for id := range w.AwayActors {
			if _, in := h.Members[id]; in {
				log.Printf("sim/away: %s is not in the village now, taking them out of the saved huddle %s", id, hid)
				delete(h.Members, id)
			}
		}
	}
}

// dropLostHomes clears a home or a workplace that is not there any more. For somebody in
// the village that is a broken database and stops the start. While a person is away it can
// simply happen, and must stop neither the start nor his return.
func (w *World) dropLostHomes(a *Actor) {
	if _, ok := w.Structures[a.HomeStructureID]; !ok && a.HomeStructureID != "" {
		log.Printf("sim/away: the home %s of %s (%s) is gone; he has none now", a.HomeStructureID, a.DisplayName, a.ID)
		a.HomeStructureID = ""
	}
	if _, ok := w.Structures[a.WorkStructureID]; !ok && a.WorkStructureID != "" {
		log.Printf("sim/away: the workplace %s of %s (%s) is gone; he has none now", a.WorkStructureID, a.DisplayName, a.ID)
		a.WorkStructureID = ""
	}
}

// fillMissingNeeds gives a the needs that the engine knows and his rows do not have,
// because the need is newer than they are. Zero is the right start for each: sated, warm.
func fillMissingNeeds(a *Actor) {
	if a.Needs == nil {
		a.Needs = make(map[NeedKey]int, len(Needs))
	}
	for _, n := range Needs {
		if _, ok := a.Needs[n.Key]; !ok {
			a.Needs[n.Key] = 0
		}
	}
}

// clearStateOfBeingHere takes from a everything that is only true of somebody in the
// village: where he stands, what he is doing, whom he waits for, and the turn that a model
// is thinking about. What is left is what he is and has: name, home, trade, stock, needs,
// memories, unread notices, a room he has paid for, a batch he has begun.
//
// An answer of the model that comes in later finds no turn in flight, and is dropped as
// stale (CompleteReactorTick, RunTickToolCommand), also when he is back by then.
func clearStateOfBeingHere(a *Actor) {
	resetReactorStateOnLoad(a)
	a.InsideStructureID, a.InsideRoomID, a.CurrentHuddleID = "", 0, ""
	a.RoomSquare, a.RoomSquareRoom, a.RoomChore = nil, "", ""
	a.RoomChoreUntil, a.RoomDriftAt = time.Time{}, time.Time{}
	a.State = StateIdle
	a.BreakUntil, a.SleepingUntil, a.KnockWake = nil, nil, nil
	a.OpenUntil, a.ClosedUntil = nil, nil
	a.LastTirednessRecoveryAt = nil
	a.LaborID, a.LaboringUntil = 0, nil
	a.SourceActivity = nil
	a.MoveIntent, a.ResumeDestination = nil, nil
	a.TravelPlan = nil
	a.GatherTargetObjectID, a.VisitTargetObjectID = "", ""
	a.HerdTargetID, a.HerdHoldUntil = "", time.Time{}
	a.PendingSummon, a.SummonRefusal = nil, nil
	a.RecentActions, a.LastSnapshot = nil, nil
	// A dwell credit names the bench or the well he sat at, with a foreign key. Were that
	// object removed while he is away, every save of the village would fail.
	a.DwellCredits = make(map[DwellCreditKey]*DwellCredit)
	a.rearmBursts = nil
	a.lastStrandedWarrantAt = time.Time{}
	if a.ProductionActivity != nil {
		// As after a restart: the first tick at his work sets the clock and counts nothing,
		// so the days of his absence are not days of work.
		a.ProductionActivity.LastProgressAt = time.Time{}
		a.ProductionNagAt = time.Time{}
	}
}

// clearStateOfHeld is clearStateOfBeingHere for a guest who is held. If he slept, his row
// keeps until when: he is held at each start of the engine, and must not stand about in the
// inn at night because of that. goOnSleeping has the rest of it.
func clearStateOfHeld(a *Actor) {
	until := a.SavedRest().SleepingUntil // also when a knock has just interrupted it
	clearStateOfBeingHere(a)
	if until != nil {
		a.State, a.SleepingUntil = StateSleeping, until
	}
}

// Everybody is all the people that this save must write: those in the village and those
// who are away. An actor row that is missing here is deleted by the save, with his
// memories.
//
// It refuses a person who is in both maps, or in the one that his record contradicts. Two
// copies of a man are two purses, and which one is saved would be chance.
func (cp *CheckpointSnapshot) Everybody() (map[ActorID]*Actor, error) {
	all := make(map[ActorID]*Actor, len(cp.Actors)+len(cp.AwayActors))
	for id, a := range cp.Actors {
		if a != nil && a.Away != nil {
			return nil, fmt.Errorf("actor %s (%s) is in the village and has an away record", id, a.DisplayName)
		}
		all[id] = a
	}
	for id, a := range cp.AwayActors {
		if _, both := all[id]; both {
			return nil, fmt.Errorf("actor %s is in the village and away at once", id)
		}
		if a == nil || a.Away == nil {
			return nil, fmt.Errorf("actor %s is among those who are away and has no away record", id)
		}
		all[id] = a
	}
	return all, nil
}
