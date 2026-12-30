package sim

import (
	"cmp"
	"errors"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// visit_days.go — LLM-1550: a villager who was in another village knows at home where he was
// and whom he met.
//
// What he did and heard there is in the log of the host, and what was said and dealt between
// him and each person is there with him. The host sends it home, one message for each day:
//
//	host                                   home
//	the day is over, SAVE
//	   visit_day ------------------------>  his nightly log (llm-memory-api, under the village)
//	                                        the facts, for his impressions; SAVE
//	   <--------------------- visit_day_had
//
// It is said again until it is answered, like every message of a journey (journey.go), and it
// can come twice, or days after he is back. Both villages keep the visit with the last day
// that is done (VillageVisit). The home keeps no log of its own: if llm-memory-api does not
// take it, nothing is taken, and the host says it again.
//
// A day is a day of UTC, because the nightly push has such days (simpush).
//
// What the messages have in them is in visit_day_body.go. The walk table is on LLM-1550.

const (
	// VisitDayKind is the message with a day of a visit. Not one of JourneyKinds: it is big,
	// and work outside of the world belongs to it.
	VisitDayKind = "visit_day"
	// VisitDayHad is the answer.
	VisitDayHad = "visit_day_had"

	visitDayFormat = "2006-01-02"
	// visitDayEvery is how often a day without an answer is said again.
	visitDayEvery = 5 * time.Minute
	// visitKept is how long a visit is known after its end, for days that come late.
	visitKept = 7 * 24 * time.Hour
	// maxKnownElsewhere is how many people of one other village are kept whom ours have met
	// there and who were never here.
	maxKnownElsewhere = 100
)

// neverHere stands for the trip of somebody who was never here: one of our villagers has met
// him in his village. No journey has this id.
const neverHere = "00000000-0000-0000-0000-000000000000"

// VillageVisit is a stay of a villager in another village. Actor.Visits has those of the last
// days: for one of our own the villages where he was, and for a guest his stays here. The list
// is never changed in place, only replaced, so copies share it.
type VillageVisit struct {
	Trip                   string
	VillageID, VillageName string // the other village; for a guest his own
	Began                  time.Time
	Ended                  time.Time // zero while it goes on
	// LetIn is when his home first allowed the other village to have him. Only at home.
	LetIn time.Time
	// Told is the last day of it that the home has, "2026-12-29", or "".
	Told string
	// Met is whom he met on it, with their ids here. Only at home.
	Met []ActorID
}

// lastDay is the day on which it ended, or "".
func (v VillageVisit) lastDay() string {
	if v.Ended.IsZero() {
		return ""
	}
	return v.Ended.UTC().Format(visitDayFormat)
}

// nextDay is the first day that is not told, whether it is over or not.
func (v VillageVisit) nextDay() string {
	last, err := time.Parse(visitDayFormat, v.Told)
	if err != nil {
		return v.Began.UTC().Format(visitDayFormat)
	}
	return last.AddDate(0, 0, 1).Format(visitDayFormat)
}

// visitOn is the place of a visit in the list, or -1. Also for a nil actor.
func (a *Actor) visitOn(trip string) int {
	if a == nil {
		return -1
	}
	return slices.IndexFunc(a.Visits, func(v VillageVisit) bool { return v.Trip == trip })
}

// setVisit replaces the visit of this trip, or adds it.
func (a *Actor) setVisit(v VillageVisit) {
	visits := slices.Clone(a.Visits)
	if i := a.visitOn(v.Trip); i >= 0 {
		visits[i] = v
	} else {
		visits = append(visits, v)
	}
	a.Visits = visits
}

// beginVisit notes that one of our villagers is in another village. With the first lease that
// we give for him, and not when he goes: until then that village does not have him, and has
// nothing to tell of him. A player remembers it himself.
func (w *World) beginVisit(a *Actor, now time.Time) {
	t := a.Away.Trip
	if !isAgentNPC(a) || a.visitOn(t.ID) >= 0 {
		return
	}
	a.setVisit(VillageVisit{Trip: t.ID, VillageID: t.VillageID, VillageName: t.VillageName, Began: a.Away.Since.UTC().Truncate(time.Microsecond),
		LetIn: now.UTC().Truncate(time.Microsecond)})
	w.journeys.save = true
}

func (a *Actor) endVisit(trip string, now time.Time) {
	if i := a.visitOn(trip); i >= 0 && a.Visits[i].Ended.IsZero() {
		v := a.Visits[i]
		v.Ended = now.UTC().Truncate(time.Microsecond) // as the database keeps it
		a.setVisit(v)
	}
}

func (a *Actor) dropVisit(trip string) {
	a.Visits = slices.DeleteFunc(slices.Clone(a.Visits), func(v VillageVisit) bool { return v.Trip == trip })
}

// forgetOldVisits drops the visits for which no late day will be taken any more.
func (w *World) forgetOldVisits(now time.Time) {
	isOld := func(v VillageVisit) bool { return !v.Ended.IsZero() && now.Sub(v.Ended) >= visitKept }
	for _, a := range w.everybody() {
		if a == nil || !slices.ContainsFunc(a.Visits, isOld) {
			continue
		}
		all := a.Visits
		a.Visits = slices.DeleteFunc(slices.Clone(all), func(v VillageVisit) bool {
			// One that ended on the day on which another one began goes together with it: the log
			// of that day has both (DayToTell.Before).
			return isOld(v) && !slices.ContainsFunc(all, func(next VillageVisit) bool {
				return next.Trip != v.Trip && !isOld(next) && next.Began.UTC().Format(visitDayFormat) == v.lastDay()
			})
		})
	}
}

// --- at the host -------------------------------------------------------------

// DayToTell is a day of a guest that is over, and that his home does not have.
type DayToTell struct {
	Guest     ActorID
	To        string // his village
	Trip, Day string
	// From and Until are the part of the day in which he was here on this visit. Before is the
	// parts of earlier visits on the same day: llm-memory-api keeps one log for a village and a
	// day, and this one replaces theirs.
	From, Until time.Time
	Before      []timeSpan
	// Names puts the names in it into those that he knows. FullName is his own here.
	Names    *ReaderNames
	FullName string
	People   []VisitPerson
}

type timeSpan struct{ from, until time.Time }

func (s timeSpan) has(at time.Time) bool { return !at.Before(s.from) && at.Before(s.until) }

// partOf is the part of the day that begins at start in which this visit went on.
func (v VillageVisit) partOf(start time.Time) timeSpan {
	s := timeSpan{start, start.AddDate(0, 0, 1)}
	if s.from.Before(v.Began) {
		s.from = v.Began
	}
	if !v.Ended.IsZero() && s.until.After(v.Ended) {
		s.until = v.Ended
	}
	return s
}

// LogFrom is the beginning of what his home must have of the log.
func (d DayToTell) LogFrom() time.Time {
	if len(d.Before) > 0 {
		return d.Before[0].from
	}
	return d.From
}

// DaysToTell returns what the homes of our guests must hear now, at most one day for each
// guest. It is time for a day when it is over AND a save has been made since: a crash cannot
// undo then what his home hears.
func DaysToTell(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		j := w.journeysNow(now)
		today := now.UTC().Format(visitDayFormat)
		if j.today != today {
			// All days before this one are over with this save or a later one.
			j.today, j.todayFrom = today, w.Environment.SaveNumber
		}
		open := w.roadsPassable()
		var out []DayToTell
		for _, id := range slices.Sorted(maps.Keys(j.saved)) {
			saved, live := j.saved[id], w.anyActor(id)
			if !saved.GuestIsVillager() || live == nil || !open[saved.Guest.VillageID] {
				continue
			}
			if d, ok := w.dayToTell(saved, live, today, now); ok {
				out = append(out, d)
			}
		}
		return out, nil
	}}
}

func (w *World) dayToTell(saved, live *Actor, today string, now time.Time) (DayToTell, bool) {
	j := &w.journeys
	for _, v := range saved.Visits {
		if i := live.visitOn(v.Trip); i >= 0 {
			v.Told = max(v.Told, live.Visits[i].Told) // days in this form sort by their text
		}
		day, last := v.nextDay(), v.lastDay()
		switch {
		case last != "" && (day > last || now.Sub(v.Ended) >= visitKept):
			continue // all is told, or it is too late
		case last == "" && (day >= today || j.savedNumber <= j.todayFrom):
			return DayToTell{}, false
		}
		if !j.due(VisitDayKind, tripKey{v.VillageID, v.Trip}, visitDayEvery, now) {
			return DayToTell{}, false
		}
		start, _ := time.Parse(visitDayFormat, day) // nextDay made it
		part := v.partOf(start)
		d := DayToTell{Guest: saved.ID, To: v.VillageID, Trip: v.Trip, Day: day, From: part.from, Until: part.until}
		for _, earlier := range saved.Visits {
			if earlier.Trip == v.Trip {
				break // they are in their order
			}
			if part := earlier.partOf(start); part.from.Before(part.until) {
				d.Before = append(d.Before, part)
			}
		}
		// Everybody who is here now, and he among those who have gone. Without his names nothing
		// goes out: he would mix up the people of the two villages for good.
		if d.Names = NamesSeenBy(w.buildPublishedSnapshot(), saved.ID); d.Names == nil {
			return DayToTell{}, false
		}
		d.FullName = saved.DisplayName
		d.People = w.peopleOfTheDay(saved, d)
		return d, true
	}
	return DayToTell{}, false
}

// hearDayHad takes the answer of his home.
func (w *World) hearDayHad(from string, b JourneyBody, now time.Time) {
	for _, a := range w.everybody() {
		if a == nil || a.Guest == nil || a.Guest.VillageID != from {
			continue
		}
		i := a.visitOn(b.Trip)
		if i < 0 {
			continue
		}
		v := a.Visits[i]
		// Only for the day that was said: else a day could be skipped.
		if b.Day != v.nextDay() || b.Day > now.UTC().Format(visitDayFormat) {
			return
		}
		v.Told = b.Day
		a.setVisit(v)
		// The next one need not wait.
		delete(w.journeys.said, saying{VisitDayKind, tripKey{from, b.Trip}})
		return
	}
}

// --- at home -----------------------------------------------------------------

// ErrVisitDay: this is no day of a visit of one of ours.
var ErrVisitDay = errors.New("not a day of a visit of one of our villagers")

// VisitDayCheck is what the home does with a day that has come.
type VisitDayCheck struct {
	// Had: it is saved here already, or nobody waits for it. The host need not say it again.
	Had bool
	// Take: it is new. Else it is here, and the answer comes with the next save.
	Take bool

	// Whose day it is, for the nightly push.
	Agent, SlugPrefix, Name string
	Village                 string // the name of the village where he was
	// OurNames are the names of our own people, in small letters.
	OurNames map[string]bool
}

// CheckVisitDay looks what is to be done with a day of a visit. It changes nothing.
func CheckVisitDay(from, trip, day string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, v := w.visitorOn(from, trip)
		if a == nil {
			// Forgotten, or we come from a backup. The host must not say it for ever.
			return VisitDayCheck{Had: true}, nil
		}
		if v.beforeLetIn(day) {
			// An honest host has no such day, but for a clock that is behind. It is not taken,
			// and answered: else the host would never come to the next one.
			return VisitDayCheck{Had: true}, nil
		}
		if day <= v.Told {
			saved := w.journeys.saved[a.ID]
			i := -1
			if saved != nil {
				i = saved.visitOn(trip)
			}
			return VisitDayCheck{Had: i >= 0 && day <= saved.Visits[i].Told}, nil
		}
		if err := v.takes(day, now); err != nil {
			return VisitDayCheck{}, err
		}
		out := VisitDayCheck{Take: true, Agent: a.LLMAgent, Name: a.DisplayName, Village: v.VillageName, OurNames: map[string]bool{}}
		out.SlugPrefix, _ = MemoryPartition(a.Kind, a.DisplayName)
		for _, p := range w.everybody() {
			if p != nil && !p.FromElsewhere() && p.DisplayName != "" {
				out.OurNames[strings.ToLower(p.DisplayName)] = true
			}
		}
		return out, nil
	}}
}

// visitorOn finds one of our own people by the trip of a visit, or nil.
func (w *World) visitorOn(village, trip string) (*Actor, VillageVisit) {
	for _, a := range w.everybody() {
		if a == nil || a.Guest != nil {
			continue
		}
		if i := a.visitOn(trip); i >= 0 && a.Visits[i].VillageID == village {
			return a, a.Visits[i]
		}
	}
	return nil, VillageVisit{}
}

// beforeLetIn reports whether the other village did not have him yet on this day.
func (v VillageVisit) beforeLetIn(day string) bool {
	return !v.LetIn.IsZero() && day < v.LetIn.UTC().Format(visitDayFormat)
}

// takes reports whether this can be a day of the visit. After its end one more day is taken:
// the host can have sent him off a little later than we took him back.
//
// It need not be the next day. A host says them in their order, so a gap comes only when this
// village comes from a backup that knows less than was answered. The days after the gap are
// still good, and nobody says the lost ones again.
func (v VillageVisit) takes(day string, now time.Time) error {
	at, err := time.Parse(visitDayFormat, day)
	if err != nil || day < v.Began.UTC().Format(visitDayFormat) || at.After(now.Add(time.Hour)) {
		return ErrVisitDay
	}
	if !v.Ended.IsZero() && at.After(v.Ended.Add(24*time.Hour)) {
		return ErrVisitDay
	}
	return nil
}

// TakeVisitDay keeps the people and the facts of a day whose log llm-memory-api has. The
// answer goes out after the next save (JourneysSaved).
func TakeVisitDay(from, trip, day string, people []VisitPerson, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, v := w.visitorOn(from, trip)
		if a == nil || day <= v.Told || v.beforeLetIn(day) {
			return nil, nil // it came twice at once
		}
		if err := v.takes(day, now); err != nil {
			return nil, err
		}
		start, _ := time.Parse(visitDayFormat, day)
		met := slices.Clone(v.Met)
		for _, p := range people[:min(len(people), maxVisitPeople)] {
			if id, ok := w.metElsewhere(a, v, p, start, now); ok && !slices.Contains(met, id) {
				met = append(met, id)
			}
		}
		v.Told, v.Met = day, met
		a.setVisit(v)
		w.journeysNow(now).save = true
		w.wantImpressions()
		log.Printf("sim/journey: the day %s of %s in %s is here. He has met %d people", day, a.DisplayName, v.VillageName, len(met))
		return nil, nil
	}}
}

// metElsewhere keeps what was between one of our villagers and somebody whom he met in another
// village on the day that began at start.
func (w *World) metElsewhere(a *Actor, v VillageVisit, p VisitPerson, start, now time.Time) (ActorID, bool) {
	peer := w.personElsewhere(cmp.Or(p.Village, v.VillageID), v.VillageID, p, now)
	if peer == nil {
		return "", false
	}
	rel := a.Relationships[peer.ID]
	if rel == nil {
		if a.Relationships == nil {
			a.Relationships = map[ActorID]*Relationship{}
		}
		rel = &Relationship{CreatedAt: now.UTC()}
		a.Relationships[peer.ID] = rel
	}
	last := start
	for _, f := range p.facts(start) {
		// The impressions of a villager with an agent of his own are written there, from the
		// log. Only the deals are kept for him: they stand in his prompt when he is home.
		if a.Kind == KindNPCShared || f.Kind != InteractionSpoke && f.Kind != InteractionHeard {
			rel.addFact(f)
		}
		rel.InteractionCount++
		last = f.At
	}
	if last.Before(v.Began) {
		last = v.Began
	}
	if rel.LastInteractionAt == nil || rel.LastInteractionAt.Before(last) {
		rel.LastInteractionAt = &last
	}
	rel.UpdatedAt = now.UTC()
	if p.Known {
		if _, known := a.Acquaintances[peer.DisplayName]; !known {
			if a.Acquaintances == nil {
				a.Acquaintances = map[string]Acquaintance{}
			}
			a.Acquaintances[peer.DisplayName] = Acquaintance{FirstInteractedAt: last}
		}
	}
	return peer.ID, true
}

// addFact puts a fact behind the others. Over the most that are kept, the oldest one goes.
func (rel *Relationship) addFact(f SalientFact) {
	rel.SalientFacts = append(rel.SalientFacts, f)
	if len(rel.SalientFacts) > MaxSalientFactsPerRelationship {
		rel.SalientFacts = rel.SalientFacts[1:]
		rel.DroppedFactCount++
	}
}

// NeverHere reports whether this person of another village was never here: he is kept because
// one of our villagers has met him there.
func (g *GuestMark) NeverHere() bool { return g != nil && g.Trip == neverHere }

// personElsewhere finds the person of another village in our record, or puts him there. He is
// like a guest who has gone home, with the id that he would have here, so when he comes on a
// visit people know him. nil: he cannot be kept.
//
// saidBy is the village that tells of him. Of a third village it tells only that somebody was
// there: it can change no name, and takes no place from those of whom his own village told.
func (w *World) personElsewhere(villageID, saidBy string, p VisitPerson, now time.Time) *Actor {
	village, err := ParseVillageName(w.villageNamed(villageID))
	if err != nil || villageID == w.Settings.VillageID || strings.EqualFold(village, VillageNameOr(w.Settings.VillageName)) {
		return nil // one of our own is no person of another village, whatever they say
	}
	home, err := villagename.ParseID(string(p.ID))
	if err != nil || !nameForAGuest(p.Name) {
		return nil
	}
	id, err := GuestActorID(villageID, ActorID(home))
	if err != nil {
		return nil
	}
	name, is := guestName(p.Name, village), w.anyActor(id)
	if is != nil && !is.Guest.NeverHere() {
		return is // he has been here, and said himself who he is
	}
	if villageID != saidBy {
		if is != nil {
			return is
		}
		if w.nameTakenElsewhere(name) || w.countElsewhere(villageID) >= maxKnownElsewhere {
			return nil
		}
	}
	if is == nil || is.DisplayName != name {
		if !w.nameElsewhereIsFree(name, id) {
			return nil
		}
	}
	if is != nil && is.DisplayName != name {
		w.forgetName(id, is.DisplayName)
	}
	if is == nil {
		is = &Actor{ID: id, Kind: KindNPCShared, SpriteID: w.anySpriteOfAPerson(), Facing: "south", Inventory: map[ItemKind]int{}}
		clearStateOfBeingHere(is)
		fillMissingNeeds(is)
		w.AwayActors[id] = is
	}
	is.DisplayName = name
	is.Guest = &GuestMark{VillageID: villageID, VillageName: village, HomeActorID: ActorID(home), Trip: neverHere}
	is.Away = &AwayRecord{Status: AwayLeft, Since: now.UTC(), Settled: true} // Since: when we last heard of him
	w.forgetTooManyElsewhere(villageID, id)
	return is
}

// nameElsewhereIsFree makes sure that only one person has the name. The database takes no
// second one. Somebody who was never here gives way: his village has been made anew, and has
// the same people with other ids.
func (w *World) nameElsewhereIsFree(name string, but ActorID) bool {
	for id, a := range w.everybody() {
		if a == nil || id == but || a.DisplayName != name {
			continue
		}
		if !a.Guest.NeverHere() {
			return false
		}
		w.forgetElsewhere(id)
	}
	return true
}

func (w *World) nameTakenElsewhere(name string) bool {
	for _, a := range w.everybody() {
		if a != nil && a.DisplayName == name {
			return true
		}
	}
	return false
}

// countElsewhere is how many people of a village are kept who were never here.
func (w *World) countElsewhere(villageID string) (n int) {
	for _, a := range w.AwayActors {
		if a.Guest.NeverHere() && a.Guest.VillageID == villageID {
			n++
		}
	}
	return n
}

func (w *World) forgetTooManyElsewhere(villageID string, but ActorID) {
	if w.countElsewhere(villageID) <= maxKnownElsewhere {
		return
	}
	var oldest *Actor
	for _, a := range w.AwayActors {
		if !a.Guest.NeverHere() || a.Guest.VillageID != villageID {
			continue
		}
		if a.ID != but && (oldest == nil || cmp.Or(a.Away.Since.Compare(oldest.Away.Since), cmp.Compare(a.ID, oldest.ID)) < 0) {
			oldest = a
		}
	}
	if oldest != nil {
		w.forgetElsewhere(oldest.ID)
	}
}

// forgetElsewhere takes somebody who was never here out of our record, and out of everybody's
// memory: a relationship with a person who has no row would stop every save.
func (w *World) forgetElsewhere(id ActorID) {
	name := w.AwayActors[id].DisplayName
	delete(w.AwayActors, id)
	for _, a := range w.everybody() {
		if a != nil {
			delete(a.Relationships, id)
		}
	}
	w.forgetName(id, name)
}

// forgetName takes a name that somebody elsewhere does not have any more from those whom our
// people know by name. Else the next one of that name would be an old acquaintance.
func (w *World) forgetName(id ActorID, name string) {
	for other, a := range w.everybody() {
		if a != nil && other != id {
			delete(a.Acquaintances, name)
		}
	}
}

// wantImpressions wakes the sweep that writes impressions, so that he has them soon.
func (w *World) wantImpressions() {
	select {
	case w.impressionsWanted <- struct{}{}:
	default:
	}
}

// ImpressionsWanted gets a value when impressions should be written before the next sweep.
func (w *World) ImpressionsWanted() <-chan struct{} { return w.impressionsWanted }

// --- for his prompt ----------------------------------------------------------

// LastVisit is the visit from which one of our villagers came home last, or nil.
func (s *ActorSnapshot) LastVisit() *VillageVisit {
	if s == nil || s.Guest != nil {
		return nil
	}
	var last *VillageVisit
	for i := range s.Visits {
		if v := &s.Visits[i]; !v.Ended.IsZero() && (last == nil || v.Ended.After(last.Ended)) {
			last = v
		}
	}
	return last
}

// MetOn returns the people of other villages whom he met on a visit, with whom he had most to
// do first.
func (s *ActorSnapshot) MetOn(v *VillageVisit, snap *Snapshot) []MetElsewhere {
	var out []MetElsewhere
	add := func(id ActorID, name string, g *GuestMark) {
		rel := s.Relationships[id]
		if g == nil || rel == nil || !slices.Contains(v.Met, id) {
			return
		}
		met := MetElsewhere{ID: id, Name: name, Bare: g.bareName(name), Impression: rel.SummaryText, times: rel.InteractionCount}
		for _, f := range rel.SalientFacts {
			if f.Kind != InteractionSpoke && f.Kind != InteractionHeard && !f.At.Before(v.Began) && f.At.Before(v.Ended.Add(5*time.Minute)) {
				met.Deals = append(met.Deals, f.Text)
			}
		}
		out = append(out, met)
	}
	for id, a := range snap.Actors {
		if a != nil {
			add(id, a.DisplayName, a.Guest)
		}
	}
	for _, p := range snap.Away {
		add(p.ID, p.DisplayName, p.Guest)
	}
	slices.SortFunc(out, func(x, y MetElsewhere) int {
		return cmp.Or(cmp.Compare(y.times, x.times), cmp.Compare(x.Name, y.Name))
	})
	return out
}

// MetElsewhere is somebody whom he met in another village.
type MetElsewhere struct {
	ID         ActorID
	Name, Bare string   // with his village, and without it
	Impression string   // or ""
	Deals      []string // of the visit, as he would tell them, for whom no impression is written yet
	times      int
}
