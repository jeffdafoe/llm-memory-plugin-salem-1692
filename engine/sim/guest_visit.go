package sim

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// guest_visit.go — LLM-1547: the stay of a guest from another village.
//
// In a trial with the real model a guest who was only given full names took the people here
// for visitors in his own village. So his prompt says where he is, since when and until
// when, and how he goes home (perception/guest_scene.go). This file has what the world keeps
// for that, and what it does with him while he is here:
//
//   - he is woken at a steady pace (paceGuests), as the invented travelers are;
//   - "home" and "work" are in his own village, and the road leads there (answerFromAfar);
//   - an id of a place counts only when this village has shown it to him
//     (MoveToShownDestination), because his places at home have the same ids;
//   - when he leaves, his open orders and jobs are closed (closeGuestBusiness).
//
// Who decides that a guest may come, and that he has gone, is LLM-1546.

// GuestVisit is one stay. It is a part of GuestMark, and never changed in place either.
// Since and LeavesOn are zero for a guest from before LLM-1547; his prompt then says less.
type GuestVisit struct {
	Since    time.Time // when he came in
	LeavesOn time.Time // daybreak of the morning on which he means to go home
	Shop     string    // the name of his shop at home, "General Store", or ""
	Count    int       // which visit this is, from 1
}

const (
	// MaxGuestNights is the longest stay that a village may ask for.
	MaxGuestNights = 3
	// maxGuestShopLen is the longest name of a shop that is taken.
	maxGuestShopLen = 40
	// guestNightPace is the pace of a guest who is awake at night. He has nowhere to go
	// then, and each turn costs his home a call to a model.
	guestNightPace = 30 * time.Minute
)

// guestShopName is the name of his shop at home as his village sent it, or "" for one that
// cannot stand in a prompt. A strange name of a shop is no reason to refuse the man.
func guestShopName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxGuestShopLen || !playerNameSpelled(name) {
		return ""
	}
	return name
}

// guestLeavesOn is daybreak after so many nights, counted from the date on which he comes. So
// somebody who comes in the small hours stays that day too.
func guestLeavesOn(w *World, now time.Time, nights int) time.Time {
	dawn, _, ok := worldDawnDuskMinutes(w)
	loc := w.Settings.Location
	if !ok || loc == nil {
		return now.Add(time.Duration(nights) * 24 * time.Hour)
	}
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day()+nights, dawn/60, dawn%60, 0, 0, loc).UTC()
}

// MeansToLeave reports whether his last morning has come. False for somebody who is no guest.
func (g *GuestMark) MeansToLeave(now time.Time) bool {
	return g != nil && !g.Visit.LeavesOn.IsZero() && !now.Before(g.Visit.LeavesOn)
}

// roadHomeUnsigned is what a guest calls his way home in a village that has no sign for it.
const roadHomeUnsigned = "the road home"

// RoadHome is the way home of a guest as move_to takes it, "the Salem road", and the sign
// that stands there. Without a sign it is nil, and he walks to a road at the edge of the map.
func RoadHome(objects map[VillageObjectID]*VillageObject, g *GuestMark, from TilePos) (string, *VillageObject) {
	signs := RoadSigns(objects)
	signs = slices.DeleteFunc(signs, func(o *VillageObject) bool { return !slices.Contains(o.LeadsTo, g.VillageID) })
	sign := nearestSign(signs, from)
	if sign == nil || sign.DisplayName == "" {
		return roadHomeUnsigned, sign
	}
	return WithDefiniteArticle(sign.DisplayName), sign
}

// GuestAtRoadHome reports whether a guest stands where his road home begins: beside the sign
// for his village, or on the edge of the map when there is no sign. World goroutine.
func GuestAtRoadHome(w *World, a *Actor) bool {
	if a == nil || a.Guest == nil || a.MoveIntent != nil || a.InsideStructureID != "" {
		return false
	}
	if _, sign := RoadHome(w.VillageObjects, a.Guest, a.Pos); sign != nil {
		return a.Pos.Chebyshev(sign.Pos.Tile()) <= guestSignReach
	}
	return isRoadOut(w, a.Pos)
}

// isRoadOut reports whether a tile is road at the edge of the map, as walkRoadHome picks one
// (pickEdgeTileReaching).
func isRoadOut(w *World, p TilePos) bool {
	if !w.Terrain.Whole() {
		return false
	}
	b, ok := w.Terrain.At(p.X, p.Y)
	if !ok || b != TerrainDirt && b != TerrainCobblestone {
		return false
	}
	land := w.Terrain.Area
	return min(p.X-land.X, p.Y-land.Y, land.X+land.W-1-p.X, land.Y+land.H-1-p.Y) < VisitorEdgeScanMaxDepth
}

// guestSignReach is how near to the sign he has to be. People stand on the 8 tiles around a
// sign, and a little farther off when those are taken.
const guestSignReach = 3

// walkRoadHome sends a guest to where his road home begins.
func walkRoadHome(w *World, a *Actor, spokenAs string, now time.Time) (any, error) {
	if _, sign := RoadHome(w.VillageObjects, a.Guest, a.Pos); sign != nil {
		return moveToObjectLabeled(a.ID, sign.ID, spokenAs, now).Fn(w)
	}
	if GuestAtRoadHome(w, a) {
		return MoveActorResult{}, TerminalNoOpError{Msg: fmt.Sprintf(
			"you are already at %q — you're right where you meant to be; nothing more to do here.", spokenAs)}
	}
	if m := a.MoveIntent; m != nil && m.Destination.Kind == MoveDestinationPosition && m.Destination.Position != nil && isRoadOut(w, *m.Destination.Position) {
		return MoveActorResult{}, TerminalNoOpError{Msg: fmt.Sprintf(
			"you are already on your way to %q — keep walking; you'll arrive shortly.", spokenAs)}
	}
	grid, err := buildWalkGrid(w)
	if err != nil {
		return MoveActorResult{}, err
	}
	here := a.Pos
	edge, ok := pickEdgeTileReaching(w, grid, inputsRandOrDefault(nil), func(c GridPoint) bool { return FindPath(grid, here, c) != nil })
	if !ok {
		return MoveActorResult{}, fmt.Errorf("you find no road out of the village from here")
	}
	return MoveActor(a.ID, NewPositionDestination(edge), true, now).Fn(w)
}

// answerFromAfar is the answer to a guest who names something of his own village: his home,
// his work, or the road there. matched is false for any other word and for everybody who
// lives here. It runs after the names of real places, so a place that is called so wins.
//
// "Home" is an answer in words while he means to stay, or one word would end his visit. On
// his last morning it is what he should do, and he walks.
func answerFromAfar(w *World, a *Actor, name string, now time.Time) (res any, matched bool, err error) {
	if a.Guest == nil {
		return nil, false, nil
	}
	home := a.Guest.VillageName
	what := ""
	switch said := strings.ToLower(stripLeadingArticle(strings.TrimSpace(name))); said {
	case "road home", "way home", strings.ToLower(home), strings.ToLower(home) + " road", "road to " + strings.ToLower(home):
		res, err = walkRoadHome(w, a, name, now)
		return res, true, err
	case "home", "my home", "my house":
		what = "home"
	case "work", "my work", "my workplace", "my post", "my shop", "my store", "my stall":
		what = "work"
	default:
		return nil, false, nil
	}
	if a.Guest.MeansToLeave(now) {
		res, err = walkRoadHome(w, a, name, now)
		return res, true, err
	}
	road, _ := RoadHome(w.VillageObjects, a.Guest, a.Pos)
	return nil, true, fmt.Errorf("your %s is in %s, and this is %s, another village. When you mean to go back, take %s (destination: %s)",
		what, home, VillageNameOr(w.Settings.VillageName), road, road)
}

// MoveToShownDestination is MoveToDestination for a guest. shown is all that he has read in
// this turn. An id that is not in it as a destination can only be from his memory of his own
// village, where the General Store has the same id as ours: in a trial he went "to his store"
// that way. A name is no such trap, because he reads the names of the places here.
func MoveToShownDestination(actorID ActorID, destination, shown string, shownObjects []VillageObjectID, remembered RememberedPlaces, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		target := strings.TrimSpace(destination)
		a := w.Actors[actorID]
		_, structure := w.Structures[StructureID(target)]
		_, object := w.VillageObjects[VillageObjectID(target)]
		if a != nil && a.Guest != nil && (structure || object) && !shownAsDestination(shown, target) {
			return MoveActorResult{}, noPlaceForGuest(w, a, target, now)
		}
		return MoveToDestination(actorID, destination, shownObjects, remembered, now).Fn(w)
	}}
}

// shownAsDestination reports whether a text offers this id as a place to walk to. Every cue of
// the engine writes it as "(destination: ...)" or as "move_to with destination "..."".
func shownAsDestination(text, id string) bool {
	return strings.Contains(text, "(destination: "+id+")") || strings.Contains(text, `destination "`+id+`"`)
}

// noPlaceForGuest is the answer to a guest who names a place that is not here.
func noPlaceForGuest(w *World, a *Actor, target string, now time.Time) error {
	here := VillageNameOr(w.Settings.VillageName)
	places := ""
	if names, more := namedVillageDestinationsFor(w, a, target, moveToDestinationNameCap, now); len(names) > 0 {
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = fmt.Sprintf("%q", n)
		}
		places = " " + here + " has " + strings.Join(quoted, ", ")
		if more {
			places += " (and more)"
		}
		places += "; name one of those."
	}
	road, _ := RoadHome(w.VillageObjects, a.Guest, a.Pos)
	return fmt.Errorf("you know no place %q in %s.%s What you know from home is in %s, and %s leads there",
		target, here, places, a.Guest.VillageName, road)
}

// guestShutDoorMemory is how long a guest does not walk back to a door that he found shut.
const guestShutDoorMemory = time.Hour

// shutDoorForGuest is the answer to a guest who means to go back to a place that he found
// shut less than an hour ago, and that is still shut (LLM-1637). His prompt says so already,
// but in the trials he went all the same, to wait at the door. nil for everybody else, when
// somebody tends it again, and when he has a room or a job there.
func shutDoorForGuest(w *World, a *Actor, structureID StructureID, label string, now time.Time) error {
	if !a.GuestIsVillager() || !structureHasWorker(w, structureID) || businessTendedAt(w, structureID) {
		return nil
	}
	found, ok := a.Observed.At(ObservedStateKey{StructureID: structureID, Condition: ObservedClosed})
	if !ok || now.Sub(found) >= guestShutDoorMemory {
		return nil
	}
	if _, room := lodgerRoomAt(w, a, structureID, now); room || workerHasLiveJob(w, a.ID) {
		return nil
	}
	hours := ShutHoursPhrase(keeperShiftWindows(w, structureID, now), localMinuteOfDay(w, now))
	if hours == "" {
		hours = "just now, with no one tending it"
	}
	return fmt.Errorf("%q is shut %s, and you found it so not an hour ago. Stay where you are, or choose something else to do", label, hours)
}

// GuestPaceWarrantReason wakes a guest who has stood still for a while, so that he thinks
// about what to do with his day (paceGuests). Like VisitorRoundsWarrantReason it names no
// place and has no source event.
type GuestPaceWarrantReason struct {
	// GoingHome: his last morning has come. perception.Build sets it when the turn is built,
	// because the wake can be some time older.
	GoingHome bool
	// Called: he is called home, and the fog comes for him (guest_fog.go). Set in the same way.
	Called bool
}

func (GuestPaceWarrantReason) isWarrantReason()           {}
func (GuestPaceWarrantReason) Kind() WarrantKind          { return WarrantKindGuestPace }
func (GuestPaceWarrantReason) DedupDiscriminator() uint64 { return 0 }

// paceGuests wakes each guest who has been quiet for the pace of an invented traveler, or
// for longer at night. Nothing else wakes him for certain: he has no shift and no work here,
// and the idle and the work-seeking sweeps leave him to this one. Like the pacing of the
// travelers it does not stop while nobody watches, or he would stand here for days.
//
// While nothing changes for him, the pace slows down to one turn in half an hour, by the
// rule for every wake that brings nothing new (stale_wake.go).
//
// MUST run inside a Command.Fn on the world goroutine.
func paceGuests(w *World, now time.Time) (paced int) {
	pace := DefaultVisitorPaceInterval
	if guestNight(w, now) {
		pace = guestNightPace
	}
	for _, a := range w.Actors {
		if !a.GuestIsVillager() {
			continue
		}
		switch {
		case a.MoveIntent != nil, a.SourceActivity != nil,
			a.State == StateSleeping, a.State == StateResting, a.State == StateLaboring,
			a.WarrantedSince != nil, a.TickInFlight:
			continue
		}
		if quietLongerThan(w, a, now, pace) && !guestPaceIsStale(w, a, now) &&
			tryStampWarrant(w, a, WarrantMeta{TriggerActorID: a.ID, Reason: GuestPaceWarrantReason{}}, now) {
			paced++
		}
	}
	return paced
}

// guestPaceIsStale reports whether the last turn of this pace was in the same situation, and
// not long enough ago. In a trial about half of the calls of a free day were turns that said
// again that the Tavern is shut until three.
//
// EvaluateReactors has the same check, but it lets the wake wait until its time has come,
// whatever happens before. Here nothing is stamped, so he is woken as soon as the Tavern
// opens.
func guestPaceIsStale(w *World, a *Actor, now time.Time) bool {
	last := a.StaleWake[WarrantKindGuestPace]
	return w.Settings.staleWakeDecayEnabled() && last != nil &&
		now.Before(last.LastEmitAt.Add(staleWakeBackoff(w.Settings, last.Streak))) &&
		last.Fingerprint == actorSituationFingerprint(w, a, now)
}

// guestPaceChanges is what a guest who stands still could wait for: the morning on which he
// goes home, and the keeper of an inn or a tavern. It is a part of his situation in
// stale_wake.go.
func guestPaceChanges(w *World, a *Actor, now time.Time) string {
	var open []string
	for id, o := range w.VillageObjects {
		if o != nil && (o.HasTag(VisitorTagTavern) || structureIsLodging(w, StructureID(id))) && keeperPresentAt(w, StructureID(id)) {
			open = append(open, string(id))
		}
	}
	slices.Sort(open)
	return fmt.Sprint(a.Guest.MeansToLeave(now), open)
}

// guestNight is from the hour at which lodgers go to bed until dawn.
func guestNight(w *World, now time.Time) bool {
	dawn, _, ok := worldDawnDuskMinutes(w)
	return ok && minuteInShiftWindow(lodgerBedtimeMinute(w), dawn, localMinuteOfDay(w, now))
}

// closeGuestBusiness ends what is open between a guest and the people here, before he goes.
// His id is the same at his next visit, so whatever stayed open would find him then. The
// orders come first: what they give back to him can pay for the work.
//
// Offers that nobody has answered are not here: they end by themselves within minutes, and
// nobody can take one while he is not in the talk.
//
// MUST run on the world goroutine, while he is still in w.Actors.
func closeGuestBusiness(w *World, a *Actor, now time.Time) {
	expireVisitorOrdersAtDeparture(w, a.ID, now)

	var jobs []*LaborOffer
	for _, o := range w.LaborLedger {
		if o != nil && (o.WorkerID == a.ID || o.EmployerID == a.ID) && laborIsOpen(o.State) {
			jobs = append(jobs, o)
		}
	}
	slices.SortFunc(jobs, func(x, y *LaborOffer) int { return int(x.ID) - int(y.ID) })
	for _, o := range jobs {
		log.Printf("sim/guest: %s is leaving; job %d (%s) ends with him", a.ID, o.ID, o.State)
		endJobOfGuest(w, a, o, now)
	}

	// Wages that could not be paid when the work was done. Nobody can pay them while he is
	// away, and a restart would drop them then (rehydrateWageDebtsOnLoad). What the two think
	// of each other for it stays.
	for id, d := range w.WageDebts {
		if d != nil && (d.WorkerID == a.ID || d.EmployerID == a.ID) {
			log.Printf("sim/guest: %s is leaving; the unpaid wage of job %d is dropped", a.ID, id)
			delete(w.WageDebts, id)
		}
	}
}

func laborIsOpen(s LaborLedgerState) bool {
	return s == LaborStatePending || s == LaborStateBooked || s == LaborStateEnRoute || s == LaborStateWorking
}

func endJobOfGuest(w *World, a *Actor, o *LaborOffer, now time.Time) {
	switch {
	case o.State == LaborStatePending:
		finalizeLaborTerminal(w, o, LaborTerminalStateExpired, false, now)
	case o.State == LaborStateWorking && o.EmployerID == a.ID:
		// Somebody works for him. He pays what he promised and lets them go, or it is unpaid
		// work, as when any job ends.
		settleCompletedLabor(w, o, now)
	case o.State == LaborStateWorking:
		// He walks out of his own work, and is not paid.
		if a.LaborID == o.ID {
			a.LaborID, a.LaboringUntil = 0, nil
			if a.State == StateLaboring {
				a.State = StateIdle
			}
		}
		finalizeLaborTerminal(w, o, LaborTerminalStateFailedUnavailable, false, now)
	case !o.StartsAt.IsZero():
		// He had promised it for a later time, and may be on his way to it by now. The other
		// one is told that he has left, as whenever a promised job is not begun
		// (EvaluateLaborLedgerSweep).
		role := LaborRoleWorker
		if o.EmployerID == a.ID {
			role = LaborRoleEmployer
		}
		lapseBooking(w, o, BookingLapse{Outcome: BookingPartyGone, By: role}, now)
	default:
		finalizeLaborTerminal(w, o, LaborTerminalStateFailedUnavailable, false, now)
	}
}
