package sim

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// court_call.go — LLM-1322, the call to court. Before the Magistrate sits at the
// Meeting House, the villagers he names are summoned and everybody else is
// invited. The engine never walks anybody there: each of them gets a turn with
// the call in the prompt, and comes by their own move_to or does not.
//
// Three things happen while a call stands:
//
//   - tendCourtCall gives out the turns. It looks at the state every two seconds
//     instead of sending everything at the moment of the call, because many
//     villagers cannot take a turn just then (walking, at a meal, on a break), and
//     a turn can be dropped by the rate limit before it starts.
//   - The snapshot carries the call for each villager it concerns
//     (ActorSnapshot.CourtCall). perception/court_call.go turns it into text and
//     silences the cues that argue against it.
//   - A villager who is answering (answersCourt) is left alone by the engine's own
//     movers: no wake for work, no march home, no automatic bed.
//
// Held in memory only, like the Tavern party. After an engine restart there is no
// call, and everybody is an ordinary villager again.

const (
	// courtSummonsRepeat is how long after a turn a summoned villager, who has
	// neither come nor set out, is asked again.
	courtSummonsRepeat = 5 * time.Minute
	// courtLeadForActivity: a summoned villager finishes a timed activity first if
	// that leaves at least this long to walk to court.
	courtLeadForActivity = 5 * time.Minute
	// courtShortActivity: a drink, a harvest, the last minute of anything. The
	// summons waits for it however near the court is.
	courtShortActivity = time.Minute
	// MaxCourtMatterRunes caps the matter, which is one line in every prompt.
	MaxCourtMatterRunes = 300
	// TagMeetingHouse marks the Meeting House.
	TagMeetingHouse = "meeting-house"
)

var (
	ErrCourtCalled         = errors.New("the village is already called to court")
	ErrCourtNotCalled      = errors.New("nobody is called to court")
	ErrCourtNoMeetingHouse = errors.New("the Meeting House cannot be found")
	ErrCourtNoMatter       = errors.New("say what the matter is")
	ErrCourtMatterTooLong  = fmt.Errorf("the matter is longer than %d characters", MaxCourtMatterRunes)
	ErrCourtCallTimes      = errors.New("the court must sit later than now, and end later than it sits")
)

// courtCall is the call under way (World.courtCall); nil when there is none.
type courtCall struct {
	// CalledAt is when the call went out. It tells this call from any other (CourtEnd).
	CalledAt time.Time
	At       StructureID
	Matter   string
	SitsAt   time.Time
	Until    time.Time
	Summoned map[ActorID]struct{}
	// NotCalled is who was named and cannot be called: travelers, players,
	// scenery, and ids that are nobody.
	NotCalled []string
	// Seen is what the call knows of each villager it concerns, made on demand.
	Seen map[ActorID]*courtCalled
}

// courtCalled is one villager's part in the call.
type courtCalled struct {
	// Turns is how many turns with the call have started, LastTurn the latest.
	Turns    int
	LastTurn time.Time
	// Woken: a knock woke them for the summons.
	Woken bool
	// Came: they have been in the Meeting House since the call. AtSitting: they were
	// seen there while the court sat. Somebody who leaves in the two seconds between
	// the hour and the next look was not, and their summons stands: no harm.
	Came      bool
	AtSitting bool
	// Answered: they were there while the court sat, and have left. That ends a
	// summons.
	Answered bool
}

// CourtCallRequest is what CallToCourt is asked to do.
type CourtCallRequest struct {
	// Matter is one line of text: what the court hears.
	Matter string
	// Summoned is who the Magistrate would hear. It may be empty: then everybody
	// is only invited.
	Summoned []ActorID
	// SitsAt is when the court sits, Until when it must be over.
	SitsAt time.Time
	Until  time.Time
}

// CourtCallPerson is one person in a CourtCallReport.
type CourtCallPerson struct {
	ID   ActorID
	Name string
	// Where is "here" (in the Meeting House), "coming" (walking there), "asleep"
	// or "away".
	Where string
	// Turns is how many turns they have had with the call; 0 for a player or a
	// traveler.
	Turns int
	// Woken: a knock woke them for it.
	Woken bool
}

// CourtCallReport says how a call stands.
type CourtCallReport struct {
	// CalledAt is when the call went out.
	CalledAt time.Time
	At       StructureID
	Matter   string
	SitsAt   time.Time
	Until    time.Time
	// Summoned is everybody who was summoned, also those who have come and gone.
	// Invited is every other villager who was told, and, until the court sits,
	// those awake who are still to be told. Both are by name.
	Summoned []CourtCallPerson
	Invited  []CourtCallPerson
	// Present is everyone awake in the Meeting House and Coming everyone walking
	// there, called or not: players and travelers too, scenery never.
	Present []CourtCallPerson
	Coming  []CourtCallPerson
	// NotCalled is who was named in the request and cannot be called.
	NotCalled []string
}

// CourtCallSnapshot is the call as it concerns one villager at one publish. It is
// never changed after that, so copies of a snapshot may share it.
type CourtCallSnapshot struct {
	At     StructureID
	Matter string
	SitsAt time.Time
	// SitsMinute is SitsAt as the village clock's minute of the day.
	SitsMinute int
	// Summoned: the Magistrate would hear them, and the summons still stands. If
	// not, they are invited.
	Summoned bool
	// Here: in the Meeting House, and not on the way out. Coming: walking there.
	Here   bool
	Coming bool
	// Over: the Magistrate has left, and they are still there (court_after.go). Nothing
	// calls them away yet. Only At, Here and Free are set with it.
	Over bool
	// Free, with Over: the talk after the court is over too, and their day calls them
	// again (LLM-1332).
	Free bool
}

// Answering reports whether the villager is summoned, at the court, or on the way
// to it. Everything that would send them somewhere else is then silent. Somebody
// only invited, who has not set out, still weighs it against their duties. Somebody who
// was let go after the court is an ordinary villager again.
func (c *CourtCallSnapshot) Answering() bool {
	return c != nil && !c.Free && (c.Summoned || c.Here || c.Coming)
}

// IsOver reports whether the Magistrate has left already.
func (c *CourtCallSnapshot) IsOver() bool { return c != nil && c.Over }

// CourtCallWarrantReason is why a villager gets a turn: the call itself, or word
// that it is over.
type CourtCallWarrantReason struct {
	Summoned bool
	// Woken: a knock woke them for this turn.
	Woken bool
	// Again: they have had the summons before and have not set out.
	Again bool
	// Over: the call has ended. Sat tells a court that sat from one that did not.
	Over bool
	Sat  bool
	// Left, with Over: they were there when the Magistrate left (court_after.go).
	Left bool
	// Free, with Over: the talk after the court is over, and they are let go.
	Free bool
}

func (CourtCallWarrantReason) isWarrantReason()  {}
func (CourtCallWarrantReason) Kind() WarrantKind { return WarrantKindCourtCall }

// DedupDiscriminator is 0: the same call may wake the same villager again.
func (CourtCallWarrantReason) DedupDiscriminator() uint64 { return 0 }

// CallToCourt calls the village to the Meeting House. Summoned sleepers are woken
// here; the turns follow from tendCourtCall. Returns a CourtCallReport.
func CallToCourt(req CourtCallRequest, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if w.courtCall != nil {
				return nil, ErrCourtCalled
			}
			// One line, whatever came in: the matter must not open a section of the prompt.
			matter := strings.Join(strings.Fields(req.Matter), " ")
			if matter == "" {
				return nil, ErrCourtNoMatter
			}
			if utf8.RuneCountInString(matter) > MaxCourtMatterRunes {
				return nil, ErrCourtMatterTooLong
			}
			if !req.SitsAt.After(now) || !req.Until.After(req.SitsAt) {
				return nil, ErrCourtCallTimes
			}
			at, ok := courtMeetingHouse(w)
			if !ok {
				return nil, ErrCourtNoMeetingHouse
			}
			c := &courtCall{
				CalledAt: now,
				At:       at,
				Matter:   matter,
				SitsAt:   req.SitsAt,
				Until:    req.Until,
				Summoned: map[ActorID]struct{}{},
				Seen:     map[ActorID]*courtCalled{},
			}
			// Nobody is told of the last court once this one is called.
			withdrawCourtWakes(w)
			w.courtAfter = nil
			w.courtCall = c
			for _, id := range req.Summoned {
				a := w.Actors[id]
				if !courtMayCall(a) {
					name := string(id)
					if a != nil {
						name = a.DisplayName
					}
					if !slices.Contains(c.NotCalled, name) {
						c.NotCalled = append(c.NotCalled, name)
					}
					continue
				}
				c.Summoned[id] = struct{}{}
				if actorAsleepAt(a, now) {
					wakeNPC(w, a, now)
					c.seen(id).Woken = true
				}
			}
			log.Printf("sim/court_call: called to %s, %d summoned, sits %s: %q", at, len(c.Summoned), c.SitsAt.Format(time.RFC3339), matter)
			tendCourtCall(w, now)
			return courtCallReport(w, now), nil
		},
	}
}

// CallToCourtByName is CallToCourt for an operator, who knows the villagers by
// name. A name nobody in the village answers to refuses the whole call.
func CallToCourtByName(req CourtCallRequest, names []string, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			for _, n := range names {
				a, err := courtResidentByName(w, n)
				if err != nil {
					return nil, err
				}
				req.Summoned = append(req.Summoned, a.ID)
			}
			return CallToCourt(req, now).Fn(w)
		},
	}
}

// EndCourtCall ends the call now and clears everything. Whoever is in the room or
// on the way there gets a turn with the news.
func EndCourtCall(now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if w.courtCall == nil {
				return nil, ErrCourtNotCalled
			}
			endCourtCall(w, now)
			return nil, nil
		},
	}
}

// CourtCallStatus reads how the call stands: a CourtCallReport, or
// ErrCourtNotCalled.
func CourtCallStatus(now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if w.courtCall == nil {
				return nil, ErrCourtNotCalled
			}
			return courtCallReport(w, now), nil
		},
	}
}

// courtMeetingHouse is the building the village is called to: the one the Magistrate
// sits in (meetingHouseID, court_room.go). In a village without that building it is
// the one tagged "meeting-house" that a constable keeps; without a constable the tag
// counts only when one building has it.
func courtMeetingHouse(w *World) (StructureID, bool) {
	if w.Structures[meetingHouseID] != nil {
		return meetingHouseID, true
	}
	var tagged []StructureID
	for id, o := range w.VillageObjects {
		if at := StructureID(id); o != nil && o.HasTag(TagMeetingHouse) && w.Structures[at] != nil {
			tagged = append(tagged, at)
		}
	}
	slices.Sort(tagged)
	for _, at := range tagged {
		for _, a := range w.Actors {
			if a != nil && a.WorkStructureID == at && ActorIsConstable(a) {
				return at, true
			}
		}
	}
	if len(tagged) == 1 {
		return tagged[0], true
	}
	return "", false
}

// courtMayCall reports whether the court can call them: a villager who lives here
// and takes turns. A player decides alone, a traveler is passing through.
func courtMayCall(a *Actor) bool {
	return a != nil && isAgentNPC(a) && courtCanHear(a)
}

// seen returns the record for id, making it on first use.
func (c *courtCall) seen(id ActorID) *courtCalled {
	g := c.Seen[id]
	if g == nil {
		g = &courtCalled{}
		c.Seen[id] = g
	}
	return g
}

// summons reports whether id is summoned and the summons still stands.
func (c *courtCall) summons(id ActorID) bool {
	if _, ok := c.Summoned[id]; !ok {
		return false
	}
	g := c.Seen[id]
	return g == nil || !g.Answered
}

// walkingTo reports whether a is on the way to the structure.
func walkingTo(a *Actor, at StructureID) bool {
	if a.MoveIntent == nil {
		return false
	}
	to := a.MoveIntent.Destination.StructureID
	return to != nil && *to == at
}

// courtWhere says whether a is in the Meeting House, or on the way there.
// InsideStructureID follows the tile they stand on, so somebody walking out is
// "inside" until they are through the door. They have left already.
func courtWhere(a *Actor, at StructureID) (here, coming bool) {
	if a.InsideStructureID == at {
		return a.MoveIntent == nil || walkingTo(a, at), false
	}
	return false, walkingTo(a, at)
}

// courtCallFor is the call as it concerns one villager now, or nil when it does
// not: there is none, it is past its time, they are nobody the court calls, they
// are invited and the court already sits without them, or they were there and left.
func courtCallFor(w *World, a *Actor, now time.Time) *CourtCallSnapshot {
	if here, free := staysAfterCourt(w, a); here && courtMayCall(a) {
		return &CourtCallSnapshot{At: w.courtAfter.At, Here: true, Over: true, Free: free}
	}
	c := w.courtCall
	if c == nil || courtCallIsOver(w, c, now) || !courtMayCall(a) {
		return nil
	}
	here, coming := courtWhere(a, c.At)
	summoned := c.summons(a.ID)
	if !summoned && !here && !coming {
		if g := c.Seen[a.ID]; !now.Before(c.SitsAt) || (g != nil && g.Came) {
			return nil
		}
	}
	return &CourtCallSnapshot{
		At:         c.At,
		Matter:     c.Matter,
		SitsAt:     c.SitsAt,
		SitsMinute: localMinuteOfDay(w, c.SitsAt),
		Summoned:   summoned,
		Here:       here,
		Coming:     coming,
	}
}

// courtCallIsOver reports whether the call's time is up. While the Magistrate is in the
// room for a court with a limit of its own, it is not: he may still be giving a ruling
// (endCourtAtLimit).
func courtCallIsOver(w *World, c *courtCall, now time.Time) bool {
	if r := w.courtRoom; r != nil && r.At == c.At && !r.Until.IsZero() {
		return false
	}
	return !now.Before(c.Until)
}

// answersCourt reports whether a is summoned, at the court, on the way to it, or still
// there in the minutes after it and not let go yet. The engine then leaves them where they are and lets them
// walk where they chose.
func answersCourt(w *World, a *Actor, now time.Time) bool {
	return (w.courtCall != nil || w.courtAfter != nil) && courtCallFor(w, a, now).Answering()
}

// CourtSilencesKind reports whether a wake of this kind sends a villager to their
// work, home or on an errand, away from a court they are answering.
func CourtSilencesKind(k WarrantKind) bool {
	switch k {
	case WarrantKindShiftDuty, WarrantKindReturnToPost, WarrantKindConstableRounds,
		WarrantKindSeekWork, WarrantKindAtEase, WarrantKindTravelThought, WarrantKindRestock, WarrantKindFarmUpkeep,
		WarrantKindProductionChoice, WarrantKindStallRepair, WarrantKindStallRepairHired,
		WarrantKindHearthLow, WarrantKindHearthStokeHired, WarrantKindEnRouteCheck:
		return true
	}
	return false
}

// courtSilencesWarrant reports whether a wake of this kind is refused because a is
// answering the court. It is asked in tryStampWarrant, the one place every wake
// goes through. The producers ask again by themselves after the court, and the cues
// they point at stand until the work is done.
func courtSilencesWarrant(w *World, a *Actor, k WarrantKind, now time.Time) bool {
	return CourtSilencesKind(k) && answersCourt(w, a, now)
}

// tendCourtCall ends a call that is over, notes who has come and gone, and gives
// a turn to everybody who is due one. It runs on the familiar tick.
// MUST be called from inside a Command.Fn.
func tendCourtCall(w *World, now time.Time) {
	c := w.courtCall
	if c == nil {
		return
	}
	if courtCallIsOver(w, c, now) || w.Structures[c.At] == nil {
		endCourtCall(w, now)
		return
	}
	sits := !now.Before(c.SitsAt)
	for id, a := range w.Actors {
		if !courtMayCall(a) {
			continue
		}
		g := c.seen(id)
		if here, _ := courtWhere(a, c.At); here {
			g.Came, g.Answered = true, false
			g.AtSitting = g.AtSitting || sits
		} else if g.AtSitting {
			g.Answered = true
		}
		if a.TickInFlight || hasCourtCallWarrant(a.Warrants) || !courtTurnDue(w, c, a, now) {
			continue
		}
		summoned := c.summons(id)
		tryStampWarrant(w, a, WarrantMeta{
			TriggerActorID: id,
			Reason: CourtCallWarrantReason{
				Summoned: summoned,
				Woken:    g.Woken && g.Turns == 0,
				Again:    summoned && g.Turns > 0,
			},
		}, now)
	}
}

// courtTurnDue reports whether a should have a turn with the call now. It is asked
// twice: when the wake is stamped, and again when the turn would start
// (dropStaleCourtWakes), because a lot can change between the two.
func courtTurnDue(w *World, c *courtCall, a *Actor, now time.Time) bool {
	// On the way somewhere: they get it when they arrive.
	if courtCallIsOver(w, c, now) || actorAsleepAt(a, now) || a.MoveIntent != nil || RouteInFlight(w, a.ID) {
		return false
	}
	g := c.seen(a.ID)
	summoned, first := c.summons(a.ID), g.Turns == 0
	here, _ := courtWhere(a, c.At)
	if !now.Before(c.SitsAt) {
		// The court sits. Nobody is asked again; only a summons that has not
		// reached its villager yet still goes out.
		if !summoned || !first || here {
			return false
		}
	}
	if !first && (!summoned || here || now.Sub(g.LastTurn) < courtSummonsRepeat) {
		return false
	}
	// A summons comes before a rest or a long piece of work, once. If they go back
	// to it after that, it is their answer. An invitation waits.
	urgent := summoned && first
	if (a.State == StateResting || (a.BreakUntil != nil && a.BreakUntil.After(now))) && !urgent {
		return false
	}
	if act := a.SourceActivity; act != nil {
		lasts := act.Until.Sub(now) > courtShortActivity && act.Until.After(c.SitsAt.Add(-courtLeadForActivity))
		if !urgent || !lasts {
			return false
		}
	}
	// An invitation is nothing to somebody who is starving or worn out. A summons
	// goes out all the same, and its text puts the need first.
	return summoned || !anyNeedRedOrWorse(w, a)
}

// dropStaleCourtWakes takes off a's pending wakes what no longer fits the court.
// EvaluateReactors calls it before it looks at them.
//
// The call itself goes when it is no longer due: the court sits by now, an invited
// villager has grown hungry, they have set out. Nothing is lost: tendCourtCall asks
// every two seconds and sends it again when it is due. Word that a court is over
// always stands.
//
// Wakes for work, home and errands go when a is answering the court. They were
// waiting since before that, and a turn for them would say nothing about them.
func dropStaleCourtWakes(w *World, a *Actor, now time.Time) {
	c := w.courtCall
	// With no call, endCourtCall has withdrawn it from everybody.
	if c != nil && hasCourtCallWarrant(a.Warrants) && !courtTurnDue(w, c, a, now) {
		withdrawWakes(a, isCourtCallWake)
	}
	if answersCourt(w, a, now) {
		withdrawWakes(a, func(m WarrantMeta) bool { return CourtSilencesKind(m.Kind()) })
	}
}

// withdrawWakes takes the pending wakes that match off a. With none left, there is
// no turn to come.
func withdrawWakes(a *Actor, match func(WarrantMeta) bool) {
	if !slices.ContainsFunc(a.Warrants, match) {
		return
	}
	// A new list: the old one may be shared with a copy of the actor.
	kept := make([]WarrantMeta, 0, len(a.Warrants))
	for _, m := range a.Warrants {
		if !match(m) {
			kept = append(kept, m)
		}
	}
	if len(kept) == 0 {
		clearWarrant(a)
		return
	}
	a.Warrants = kept
}

// withdrawCourtWakes takes every pending wake of the court's off everybody, the
// call and word of the end alike.
func withdrawCourtWakes(w *World) {
	for _, a := range w.Actors {
		if a != nil {
			withdrawWakes(a, func(m WarrantMeta) bool { return m.Kind() == WarrantKindCourtCall })
		}
	}
}

// noteCourtTurn counts a turn that is starting, if its prompt is sure to show the
// call. Called by EvaluateReactors where it emits the turn: a wake that was dropped
// before that is not counted, so tendCourtCall sends it again.
//
// For a summoned villager that is every turn until they are there, whatever woke
// them: the section stands in all of them, and the no-op gate stays open for it. So
// the five minutes run from the last time they read it. For the others it is a turn
// with the court's own wake, or one for their arrival somewhere.
func noteCourtTurn(w *World, a *Actor, warrants []WarrantMeta, now time.Time) {
	noteCourtAfterTurn(w, a.ID, now)
	st := courtCallFor(w, a, now)
	if st == nil || st.Over || a.MoveIntent != nil {
		return
	}
	arrived := slices.ContainsFunc(warrants, func(m WarrantMeta) bool { return m.Kind() == WarrantKindArrived })
	if arrived && !st.Answering() && anyNeedRedOrWorse(w, a) {
		arrived = false // the invitation is left out of that prompt
	}
	if arrived || hasCourtCallWarrant(warrants) || (st.Summoned && !st.Here) {
		g := w.courtCall.seen(a.ID)
		g.Turns++
		g.LastTurn = now
	}
}

// reopensCourtWake reports whether a wake of a's failed turn may come back: always when
// it is not the court's. The call itself comes back only while it stands, and what
// noteCourtTurn counted for the turn is taken back, or the retry would not be due
// (dropStaleCourtWakes). After a new call everybody is asked anew, and nothing is
// counted yet. Word that the court is over does not come back once it is called again.
func reopensCourtWake(w *World, a *Actor, m WarrantMeta) bool {
	if m.Kind() != WarrantKindCourtCall {
		return true
	}
	if !isCourtCallWake(m) {
		return w.courtCall == nil
	}
	if w.courtCall == nil {
		return false
	}
	g := w.courtCall.seen(a.ID)
	if g.Turns == 0 {
		return false
	}
	g.Turns--
	return true
}

// isCourtCallWake reports whether m is the call itself, not word that it is over.
func isCourtCallWake(m WarrantMeta) bool {
	r, ok := m.Reason.(CourtCallWarrantReason)
	return ok && !r.Over
}

// hasCourtCallWarrant reports whether the call is among these wakes.
func hasCourtCallWarrant(list []WarrantMeta) bool {
	return slices.ContainsFunc(list, isCourtCallWake)
}

// hasCourtWarrant reports whether any of these wakes is the court's, the end of it
// too. It lets a hired hand be woken from a job (actorCanReactNow).
func hasCourtWarrant(list []WarrantMeta) bool {
	return slices.ContainsFunc(list, func(m WarrantMeta) bool { return m.Kind() == WarrantKindCourtCall })
}

// hasCourtSummonsWarrant reports whether any of these wakes is a summons, the one
// call that also ends a break or comes in the middle of a long piece of work.
func hasCourtSummonsWarrant(list []WarrantMeta) bool {
	return slices.ContainsFunc(list, func(m WarrantMeta) bool {
		r, ok := m.Reason.(CourtCallWarrantReason)
		return ok && r.Summoned && !r.Over
	})
}

// endCourtCall clears the call. Wakes not yet taken are withdrawn, or somebody
// would be told of a court that is over. Whoever is there or coming gets a turn
// with the news, and decides where to go: the engine turns nobody round. That turn
// is not tried again if it is lost: their work and their home call them anyway from
// now on. Those who were there when the Magistrate left are told by court_after.go.
func endCourtCall(w *World, now time.Time) {
	c := w.courtCall
	w.courtCall = nil
	for _, a := range w.Actors {
		if a != nil {
			withdrawWakes(a, isCourtCallWake)
		}
	}
	told := 0
	for _, a := range w.Actors {
		if !courtMayCall(a) || actorAsleepAt(a, now) {
			continue
		}
		if stays, _ := staysAfterCourt(w, a); stays {
			continue
		}
		if here, coming := courtWhere(a, c.At); !here && !coming {
			continue
		}
		if tryStampWarrant(w, a, WarrantMeta{
			TriggerActorID: a.ID,
			Reason:         CourtCallWarrantReason{Over: true, Sat: !now.Before(c.SitsAt)},
		}, now) {
			told++
		}
	}
	log.Printf("sim/court_call: ended, %d at the Meeting House or on the way", told)
}

// courtCallReport lists how everybody stands to the call, by name.
func courtCallReport(w *World, now time.Time) CourtCallReport {
	c := w.courtCall
	out := CourtCallReport{CalledAt: c.CalledAt, At: c.At, Matter: c.Matter, SitsAt: c.SitsAt, Until: c.Until, NotCalled: slices.Clone(c.NotCalled)}
	for id, a := range w.Actors {
		if a == nil || a.Kind == KindDecorative {
			continue
		}
		// A player whose client is gone is not there, wherever the character stands.
		if a.Kind == KindPC && PCPresenceStale(a.LastPCSeenAt, now, PCPresenceStaleAfter(w)) {
			continue
		}
		p := CourtCallPerson{ID: id, Name: a.DisplayName, Where: "away"}
		here, coming := courtWhere(a, c.At)
		switch {
		case actorAsleepAt(a, now):
			p.Where = "asleep"
		case here:
			p.Where = "here"
		case coming:
			p.Where = "coming"
		}
		if g := c.Seen[id]; g != nil {
			p.Turns, p.Woken = g.Turns, g.Woken
		}
		switch p.Where {
		case "here":
			out.Present = append(out.Present, p)
		case "coming":
			out.Coming = append(out.Coming, p)
		}
		if !courtMayCall(a) {
			continue
		}
		if _, ok := c.Summoned[id]; ok {
			out.Summoned = append(out.Summoned, p)
		} else if p.Turns > 0 || p.Where == "here" || p.Where == "coming" || (p.Where == "away" && now.Before(c.SitsAt)) {
			out.Invited = append(out.Invited, p)
		}
	}
	for _, l := range [][]CourtCallPerson{out.Summoned, out.Invited, out.Present, out.Coming} {
		slices.SortFunc(l, func(a, b CourtCallPerson) int {
			if n := strings.Compare(a.Name, b.Name); n != 0 {
				return n
			}
			return strings.Compare(string(a.ID), string(b.ID))
		})
	}
	return out
}
