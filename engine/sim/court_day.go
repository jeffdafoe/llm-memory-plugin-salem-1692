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

// court_day.go — LLM-1321, a day with a court. With the setting court_live on, the
// Magistrate does not rule from Salem Town: he comes to the Meeting House and gives
// his ruling there.
//
// The day has four moments, all counted from the sitting time:
//
//	Reads  (11:30)  the docket closes, and he reads the record in private
//	Calls  (11:40)  the village is called (court_call.go)
//	Sits   (noon)   he comes into the room (court_room.go)
//	Closes (12:45)  the latest moment at which he leaves
//
// The court runner (engine/sim/court) goes through them and holds his session. This
// file says when they are and which cases they are for, and has the two steps that
// only the world can take in one piece: a ruling given in the room, and the limit.

const (
	// DefaultCourtReadingLead is how long before the sitting he starts to read. A case
	// brought later than that is for the next court.
	DefaultCourtReadingLead = 30 * time.Minute
	// DefaultCourtCallLead is how long before the sitting the village is called.
	DefaultCourtCallLead = 20 * time.Minute
	// DefaultCourtLimit is how long the court may sit.
	DefaultCourtLimit = 45 * time.Minute
	// maxCourtSpan bounds each of the three. The session lasts from the reading to the
	// end of the court, and memory-api gives him back only the last 4 hours of it.
	maxCourtSpan = 90 * time.Minute
)

// CourtDay is one court: its moments and the cases it is for, oldest first.
type CourtDay struct {
	Reads  time.Time
	Calls  time.Time
	Sits   time.Time
	Closes time.Time
	Cases  []*CourtCase
	// Forced: an operator called it. It then does not depend on the setting.
	Forced bool
	// Pace is how long things take in the room. The court keeps it to its end.
	Pace CourtPace
}

// courtSpans are the three settings as they are used: a zero is the default, and
// the call always comes after the reading has started and before the court sits.
func courtSpans(s *WorldSettings) (reading, call, limit time.Duration) {
	span := func(v, def, least, most time.Duration) time.Duration {
		if v <= 0 {
			v = def
		}
		return min(max(v, least), most)
	}
	reading = span(s.CourtReadingLead, DefaultCourtReadingLead, 2*time.Minute, maxCourtSpan)
	call = span(s.CourtCallLead, DefaultCourtCallLead, time.Minute, reading-time.Minute)
	limit = span(s.CourtLimit, DefaultCourtLimit, time.Minute, maxCourtSpan)
	return reading, call, limit
}

// courtLive reports whether the Magistrate comes to the village: the setting is on,
// and there is a Meeting House to come to. Every text that says where the court sits
// asks this, so the village is never told of a court that cannot be held.
func courtLive(w *World) bool {
	if !w.Settings.CourtLive {
		return false
	}
	at, ok := courtMeetingHouse(w)
	if !ok {
		return false
	}
	_, ok = structureEntryTile(w, at)
	return ok
}

// courtDocketLead is how long before a sitting its docket closes: at the start of
// his reading when he comes to the village, and at the sitting itself when not.
func courtDocketLead(w *World) time.Duration {
	if !courtLive(w) {
		return 0
	}
	reading, _, _ := courtSpans(&w.Settings)
	return reading
}

// courtHeardAt is the sitting at which a case filed at t is heard. CourtCasesToHear
// and CourtDayDue draw the same line, so what the village is told is what happens.
func courtHeardAt(w *World, t time.Time) time.Time {
	return NextCourtSittingAfter(w.Settings.CourtSittingTime, worldLocation(w), t.Add(courtDocketLead(w)))
}

// CourtDayDue replies with the *CourtDay to hold now: the Magistrate comes to the
// village, the time is between the start of the reading and the sitting, and a case
// is waiting. Otherwise nil. After the sitting it is always nil: a court that was cut
// off by an engine restart is not held again, and its cases are heard in silence
// (CourtCasesToHear).
func CourtDayDue(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if !courtLive(w) {
			return (*CourtDay)(nil), nil
		}
		reading, call, limit := courtSpans(&w.Settings)
		sits := NextCourtSittingAfter(w.Settings.CourtSittingTime, worldLocation(w), now)
		day := &CourtDay{Reads: sits.Add(-reading), Calls: sits.Add(-call), Sits: sits, Closes: sits.Add(limit), Pace: courtPace(&w.Settings)}
		if now.Before(day.Reads) {
			return (*CourtDay)(nil), nil
		}
		day.Cases = pendingCourtCases(w, func(c *CourtCase) bool { return c.FiledAt.Before(day.Reads) })
		if len(day.Cases) == 0 {
			return (*CourtDay)(nil), nil // he comes only on a day with a case
		}
		return day, nil
	}}
}

// ForceCourtDay replies with a *CourtDay that starts now and sits after in, for every
// pending case. An operator's test: it asks nothing of the setting or the clock.
func ForceCourtDay(in time.Duration, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		at, ok := courtMeetingHouse(w)
		if ok {
			_, ok = structureEntryTile(w, at)
		}
		if !ok {
			return nil, ErrCourtNoHouse
		}
		_, _, limit := courtSpans(&w.Settings)
		sits := now.Add(in)
		return &CourtDay{
			Reads: now, Calls: now, Sits: sits, Closes: sits.Add(limit), Forced: true, Pace: courtPace(&w.Settings),
			Cases: pendingCourtCases(w, func(*CourtCase) bool { return true }),
		}, nil
	}}
}

// CourtIsLive replies with whether the Magistrate comes to the village (courtLive).
func CourtIsLive() Command {
	return Command{Fn: func(w *World) (any, error) { return courtLive(w), nil }}
}

// CourtCallMatter is the matter as the call tells it: whom it concerns and who brought
// it. Never the complaint, for the reason the notice boards leave it out: it can name a
// suspect, and the court has not read anything yet. The village hears it at the sitting.
func CourtCallMatter(cases []*CourtCase) string {
	parts := make([]string, 0, len(cases))
	for _, c := range cases {
		parts = append(parts, "a complaint brought by "+c.FiledByName+", concerning "+joinCourtNames(courtPartyNames(c.Parties)))
	}
	matter := strings.Join(parts, "; and ") + "."
	if utf8.RuneCountInString(matter) > MaxCourtMatterRunes {
		return fmt.Sprintf("%d complaints brought before the court.", len(cases))
	}
	return matter
}

// CourtSummons is whom the Magistrate wants at the Meeting House.
type CourtSummons struct {
	People []CourtVillager
	// Cannot is who was named and cannot be sent for: a player decides alone.
	Cannot []string
}

// CourtMaySummon resolves the names the Magistrate gave. Replies with a CourtSummons.
// A name nobody answers to is a ModelFacingError, so that he can correct it.
func CourtMaySummon(names []string) Command {
	return Command{Fn: func(w *World) (any, error) {
		var out CourtSummons
		seen := map[ActorID]bool{}
		for _, n := range names {
			a, err := courtResidentByName(w, n)
			if err != nil {
				return nil, err
			}
			if seen[a.ID] {
				continue
			}
			seen[a.ID] = true
			if courtMayCall(a) {
				out.People = append(out.People, CourtVillager{ID: a.ID, Name: a.DisplayName})
			} else {
				out.Cannot = append(out.Cannot, a.DisplayName)
			}
		}
		return out, nil
	}}
}

// OpenCourt brings the Magistrate in, as EnterCourt does, for a court that is over at
// until, for cases. If an operator has brought him in already, the court goes on with him
// there. Replies with a CourtRoomView; its Since tells this court from any other (CourtEnd).
func OpenCourt(until, now time.Time, cases ...CourtCaseID) Command {
	return Command{Fn: func(w *World) (any, error) {
		if !now.Before(until) {
			return nil, ErrCourtNotSitting // its time is up before it began
		}
		if _, err := EnterCourt(now).Fn(w); err != nil && !errors.Is(err, ErrCourtSitting) {
			return nil, err
		}
		w.courtRoom.Until = until
		w.courtRoom.Cases = cases
		return courtRoomView(w, now), nil
	}}
}

// CourtEnd names the court to end: the room by when he came in (CourtRoomView.Since),
// the call by when it went out (CourtCallReport.CalledAt). A zero is none. An operator
// can have ended either and begun another meanwhile, and that one is not the runner's to
// end.
type CourtEnd struct {
	RoomSince time.Time
	CalledAt  time.Time
}

// RiseCourt ends the court: the Magistrate leaves, and the call ends. One command for
// both, so that the people there hear of it once (court_after.go). It does not matter if
// either is over already.
func RiseCourt(end CourtEnd, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		if c := w.courtRoom; c != nil && c.Since.Equal(end.RoomSince) {
			if _, err := LeaveCourt(now).Fn(w); err != nil {
				return nil, err
			}
		}
		if c := w.courtCall; c != nil && c.CalledAt.Equal(end.CalledAt) {
			endCourtCall(w, now)
		}
		return nil, nil
	}}
}

// CourtAttendance is the room as the Magistrate sees it: who is there, and where each
// of the people he sent for is.
type CourtAttendance struct {
	Room CourtRoomView
	// Where is "here", "coming", "asleep" or "away" for each id asked for.
	Where map[ActorID]string
	// Coming is everybody on the way there, by name.
	Coming []string
}

// CourtAttendanceOf looks at the room and at the villagers ids in one moment. Replies
// with a CourtAttendance.
func CourtAttendanceOf(ids []ActorID, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		endCourtAtLimit(w, now)
		out := CourtAttendance{Where: map[ActorID]string{}}
		if w.courtRoom != nil {
			tendCourtRoom(w, now)
		}
		out.Room = courtRoomView(w, now)
		at, _ := courtMeetingHouse(w)
		for _, id := range ids {
			a := w.Actors[id]
			if a == nil {
				continue
			}
			here, coming := courtWhere(a, at)
			switch {
			case actorAsleepAt(a, now):
				out.Where[id] = "asleep"
			case here:
				out.Where[id] = "here"
			case coming:
				out.Where[id] = "coming"
			default:
				out.Where[id] = "away"
			}
		}
		for _, a := range w.Actors {
			if a == nil || a.Kind == KindDecorative || actorAsleepAt(a, now) {
				continue
			}
			if _, coming := courtWhere(a, at); coming {
				out.Coming = append(out.Coming, a.DisplayName)
			}
		}
		slices.Sort(out.Coming)
		return out, nil
	}}
}

const (
	// courtTimeUp is what he says at the limit, and courtStaysOpen what he adds when a
	// matter has no ruling yet.
	courtTimeUp    = "The court's time is up, and the court is closed."
	courtStaysOpen = " What has no ruling yet stays open, and word of the ruling will be sent."
	// courtLimitGrace is how long after the limit a line or a ruling may still go on.
	// The longest ruling takes less. It is there for what nobody has thought of.
	courtLimitGrace = 3 * time.Minute
	// courtParting is how long he stays when his last words have been read.
	courtParting = 5 * time.Second
)

// endCourtAtLimit closes the court when its time is up, whatever the runner is doing: it
// may be in the middle of a model call. Nothing is cut off in the middle: the room first
// reads the last line, and a ruling is said to its end. Then he says that the time is up,
// and goes when that is read. The call to court stands until he has gone
// (courtCallIsOver).
//
// It runs on the familiar tick, and before anything is said in the room, because the hour
// can pass between two ticks. MUST be called from inside a Command.Fn.
func endCourtAtLimit(w *World, now time.Time) {
	c := w.courtRoom
	if c == nil || c.Until.IsZero() || now.Before(c.Until) {
		return
	}
	if !c.Closing {
		if c.Question != nil {
			endCourtQuestion(w, c, CourtEndOver, now)
		}
		if (c.Ruling != nil || now.Before(c.QuietUntil)) && now.Before(c.Until.Add(courtLimitGrace)) {
			return
		}
		log.Printf("sim/court_day: the court's time is up")
		last := courtTimeUp
		if slices.ContainsFunc(c.Cases, func(id CourtCaseID) bool {
			return w.CourtCases[id] != nil && w.CourtCases[id].Status == CourtCaseStatusPending
		}) {
			last += courtStaysOpen
		}
		if c.Ruling != nil {
			endSpokenRuling(w, c, nil, now)
		}
		c.Closing = true
		if _, err := sayInCourt(w, last, "", now); err != nil {
			log.Printf("sim/court_day: his last words: %v", err)
		}
		if w.courtRoom != nil {
			c.QuietUntil = c.QuietUntil.Add(courtParting)
		}
		return
	}
	if now.Before(c.QuietUntil) {
		return
	}
	gatherCourt(w, now) // whoever came in since the last pass is there when he goes
	closeCourtRoom(w, now)
}

// courtSpokenRuling is a ruling that is being said in parts (courtRoom.Ruling). It counts
// already: ApplyCourtRuling ran with the first part. What is still to settle is who has
// heard all of it.
type courtSpokenRuling struct {
	CaseID CourtCaseID
	Rest   []string
	// Heard is who of those it concerns has been in the room since the first part.
	Heard []ActorID
}

// RuleInCourt is ApplyCourtRuling for a ruling given in the room. It counts at once: the
// case, the memory rows and the coins are settled in this command, so nothing that
// happens after it can lose the ruling. Nothing is said before it stands.
//
// The people there hear the words as speech, so those the matter concerns get no wake for
// it. Words too long for one line are said in parts, each when the one before has been
// read (tendSpokenRuling). Who leaves before the last part gets the news as the absent do.
//
// With nobody presiding (the limit has passed, an operator closed the court), or in
// another court than the one that began at since, it is an ordinary ruling, and word of it
// goes out to everyone concerned.
func RuleInCourt(since time.Time, caseID CourtCaseID, r CourtRuling, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		endCourtAtLimit(w, now)
		lines := CourtSpeech(r.Words)
		sayable := !slices.ContainsFunc(lines, func(l string) bool { _, err := courtLine(l); return err != nil })
		if !courtPresides(w, now) || !w.courtRoom.Since.Equal(since) || !sayable {
			return ApplyCourtRuling(caseID, r, now).Fn(w)
		}
		if w.courtRoom.Ruling != nil {
			return nil, ErrCourtSpeaking
		}
		gatherCourt(w, now) // whoever has come in hears this too
		c := w.courtRoom
		r.InPerson = true
		r.HeardBy = map[ActorID]bool{}
		for _, p := range courtPeople(w, now) {
			r.HeardBy[p.ID] = true
		}
		res, err := ApplyCourtRuling(caseID, r, now).Fn(w)
		if err != nil {
			return nil, err
		}
		applied := res.(CourtRulingApplied)
		spoken := &courtSpokenRuling{CaseID: caseID, Rest: lines}
		for _, id := range courtRecipients(applied.Case) {
			if r.HeardBy[id] {
				spoken.Heard = append(spoken.Heard, id)
			}
		}
		c.Ruled, c.Ruling = true, spoken
		c.QuietUntil = now
		tendSpokenRuling(w, now)
		applied.Aloud = true
		return applied, nil
	}}
}

// tendSpokenRuling says the next part of a ruling when the room has read the one before.
// It runs on the familiar tick. MUST be called from inside a Command.Fn.
func tendSpokenRuling(w *World, now time.Time) {
	c := w.courtRoom
	if c == nil || c.Ruling == nil {
		return
	}
	s := c.Ruling
	here := courtPeople(w, now)
	var heard, gone []ActorID
	for _, id := range s.Heard {
		if slices.ContainsFunc(here, func(p CourtPerson) bool { return p.ID == id }) {
			heard = append(heard, id)
		} else {
			gone = append(gone, id)
		}
	}
	s.Heard = heard
	for _, id := range gone {
		wakeWithRuling(w, w.CourtCases[s.CaseID], id, now)
	}
	if now.Before(c.QuietUntil) {
		return
	}
	line := s.Rest[0]
	s.Rest = s.Rest[1:]
	if _, err := sayInCourt(w, line, "", now); err != nil {
		// Not possible: the room and every line were checked before the ruling.
		log.Printf("sim/court_day: %s: the ruling stands but was not said aloud: %v", s.CaseID, err)
		endSpokenRuling(w, c, nil, now)
		return
	}
	if len(s.Rest) == 0 {
		endSpokenRuling(w, c, s.Heard, now)
	}
}

// endSpokenRuling ends the saying of it. Whoever was there at the beginning and is not in
// heard gets the news instead.
func endSpokenRuling(w *World, c *courtRoom, heard []ActorID, now time.Time) {
	s := c.Ruling
	c.Ruling = nil
	for _, id := range s.Heard {
		if !slices.Contains(heard, id) {
			wakeWithRuling(w, w.CourtCases[s.CaseID], id, now)
		}
	}
}

// CourtSpeech cuts text into lines the Magistrate can say (CourtLineMaxRunes), each at
// the end of a sentence where there is one, else between two words. Never empty.
func CourtSpeech(text string) []string {
	rest := []rune(strings.Join(strings.Fields(text), " "))
	var out []string
	for len(rest) > CourtLineMaxRunes {
		cut := 0
		for i := CourtLineMaxRunes; i > 0 && cut == 0; i-- {
			if rest[i] == ' ' && endsSentence(rest[:i]) {
				cut = i
			}
		}
		if cut == 0 {
			cut = max(0, lastSpace(rest[:CourtLineMaxRunes+1]))
		}
		if cut == 0 {
			cut = CourtLineMaxRunes // one endless word
		}
		out = append(out, string(rest[:cut]))
		rest = []rune(strings.TrimSpace(string(rest[cut:])))
	}
	return append(out, string(rest))
}

// endsSentence: the text stops at a full stop, with or without a closing quote after it.
func endsSentence(r []rune) bool {
	for len(r) > 0 && strings.ContainsRune("\"'”’)", r[len(r)-1]) {
		r = r[:len(r)-1]
	}
	return len(r) > 0 && strings.ContainsRune(".!?", r[len(r)-1])
}

func lastSpace(r []rune) int {
	for i := len(r) - 1; i >= 0; i-- {
		if r[i] == ' ' {
			return i
		}
	}
	return -1
}

// pendingCourtCases lists clones of the cases waiting to be heard that match, oldest
// first.
func pendingCourtCases(w *World, match func(*CourtCase) bool) []*CourtCase {
	var out []*CourtCase
	for _, c := range w.CourtCases {
		if c != nil && c.Status == CourtCaseStatusPending && match(c) {
			out = append(out, c.Clone())
		}
	}
	slices.SortFunc(out, func(a, b *CourtCase) int {
		if n := a.FiledAt.Compare(b.FiledAt); n != 0 {
			return n
		}
		return strings.Compare(string(a.ID), string(b.ID))
	})
	return out
}
