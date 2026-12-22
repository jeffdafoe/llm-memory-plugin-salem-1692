package sim

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

// court_floor.go — LLM-1329, the open floor. When the last ruling of the day is given, the
// Magistrate may open the floor: for a while anybody in the Meeting House can bring him
// something. Until then only the constable could reach the court.
//
// He opens it and goes on with it by asking (CourtAsk.Floor): the villagers get the floor
// one after the other, each of them once, and the question is over as soon as one of them
// has said something, so that he can answer before the next one speaks. A player has no
// turns. They speak when they like, and what they say ends the question in the same way.
// A player has the floor once too: after that their words still reach him, but stop
// nothing, or one who talks on and on would keep it from everybody else.
//
// If something needs a ruling he opens a case (OpenCourtCase). It is an ordinary case from
// then on, with the person who brought it in the place of the constable. He hears it at
// once, and the floor waits meanwhile, or it goes on the docket for the next court.
//
// The state is in the court's room, in memory. A case is saved with the docket.

const (
	// DefaultCourtFloorTime is how long the floor is open at the most.
	DefaultCourtFloorTime = 15 * time.Minute
	// DefaultCourtFloorRounds is how many answers of his model it may take, the matters
	// that he hears at once included.
	DefaultCourtFloorRounds = 40
	// maxCourtFloorRounds keeps a whole session below the 500 rows of it that memory-api
	// gives back to him (maxCourtRounds).
	maxCourtFloorRounds = 60
	// DefaultCourtFloorCases is how many cases he may open in one court. Each one that is
	// set down brings him back on the next day.
	DefaultCourtFloorCases = 2
	maxCourtFloorCases     = 5
)

var (
	// ErrCourtFloorHeard: everybody in the room has had the floor already.
	ErrCourtFloorHeard = errors.New("everybody in the room has had the floor")
	// ErrCourtNotRuled: the floor waits for the ruling on the matter before the court.
	ErrCourtNotRuled = errors.New("a matter is before the court, and has no ruling yet")
)

// courtFloorText tells a player that they can speak to him now. The client shows it as a
// line in the talk panel that nobody else sees.
const courtFloorText = "The Magistrate has opened the floor. If you have a question for him, or something to bring before him, say it aloud here, and he will hear you."

// courtFloor is the open floor of a court (courtRoom.Floor); nil until he opens it.
type courtFloor struct {
	Since time.Time
	// Open is false while he hears a matter that was brought on it.
	Open bool
	// Had is who has had the floor, Told which players know that it is open.
	Had  map[ActorID]struct{}
	Told map[ActorID]struct{}
}

// floorOpen reports whether the floor is open at this moment.
func (c *courtRoom) floorOpen() bool {
	return c != nil && c.Floor != nil && c.Floor.Open
}

// hadFloor notes that id has had their turn with a question to the floor.
func (c *courtRoom) hadFloor(q *courtQuestion, id ActorID) {
	if q.Ask.Floor && c != nil && c.Floor != nil {
		c.Floor.Had[id] = struct{}{}
	}
}

// openCourtFloor opens the floor, or opens it again after a matter that he has heard.
func openCourtFloor(c *courtRoom, now time.Time) {
	if c.Floor == nil {
		c.Floor = &courtFloor{Since: now, Had: map[ActorID]struct{}{}, Told: map[ActorID]struct{}{}}
	}
	c.Floor.Open = true
}

// tellPlayersOfFloor tells each player in the room once that the floor is open, also one
// who comes in later. MUST be called from inside a Command.Fn.
func tellPlayersOfFloor(w *World, now time.Time) {
	c := w.courtRoom
	if !c.floorOpen() || !courtPresides(w, now) {
		return
	}
	for _, p := range courtPeople(w, now) {
		if _, told := c.Floor.Told[p.ID]; !p.Player || told {
			continue
		}
		c.Floor.Told[p.ID] = struct{}{}
		tellPlayerOfCourt(w, p.ID, courtFloorText, now)
	}
}

// CourtNewsNarrated is word from the court for one player, who has no prompt that could
// carry it: the floor is open, a ruling was given, coins have moved by his order, or a
// matter that concerns them waits for him. TranslateEvent sends it as a private line.
type CourtNewsNarrated struct {
	EventBase
	ActorID ActorID
	Text    string
	At      time.Time
}

func (CourtNewsNarrated) isSimEvent() {}

// tellPlayerOfCourt sends text to the player id. For a villager it does nothing: they read
// of the court in their prompt. MUST be called from inside a Command.Fn.
func tellPlayerOfCourt(w *World, id ActorID, text string, now time.Time) {
	if a := w.Actors[id]; a != nil && a.Kind == KindPC && text != "" {
		w.emit(&CourtNewsNarrated{ActorID: id, Text: text, At: now})
	}
}

// CourtFloorCase is a matter that somebody brought on the floor, as the Magistrate puts it.
// The names are as he gave them.
type CourtFloorCase struct {
	// Since is the court it is for, by when it began (InCourtSince).
	Since     time.Time
	BroughtBy string
	Parties   []string
	Complaint string
	// HearNow: he hears it at once. If not, it is for the next court.
	HearNow bool
	// Limit is how many cases this court may open.
	Limit int
}

// CourtCaseOpened is the reply to OpenCourtCase.
type CourtCaseOpened struct {
	Case *CourtCase
	// When says when a case for the next court is heard ("tomorrow at noon").
	When string
}

// OpenCourtCase puts a matter from the floor on the docket. Replies with a CourtCaseOpened.
// What he can correct comes back as a ModelFacingError, and then nothing has happened.
//
// With HearNow the case is before the court from this moment: the hearing's record begins
// again, and everything that goes by whether he has ruled goes by this matter now.
func OpenCourtCase(q CourtFloorCase, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		endCourtAtLimit(w, now)
		c := w.courtRoom
		if !courtPresides(w, now) || !c.Since.Equal(q.Since) {
			return nil, ErrCourtNotSitting
		}
		switch {
		case c.Ruling != nil:
			return nil, ErrCourtSpeaking
		case c.Question != nil:
			return nil, ErrCourtAsking
		case !c.Ruled:
			return nil, ErrCourtNotRuled
		case c.Opened >= q.Limit:
			return nil, ModelFacingError{Msg: fmt.Sprintf("this court has opened %d new matters already, and takes no more. Answer this one here as well as you can, or tell them that the constable can bring it before the court another day.", c.Opened)}
		}
		bringer, err := courtResidentByName(w, q.BroughtBy)
		if err != nil {
			return nil, err
		}
		complaint, err := courtComplaint(q.Complaint)
		if err != nil {
			return nil, err
		}
		parties, err := courtPartiesByName(w, q.Parties)
		if err != nil {
			return nil, err
		}
		if len(parties) == 1 && parties[0].ActorID != bringer.ID {
			// A matter between the two. A ruling can move coins only between parties.
			parties = append([]CourtParty{{ActorID: bringer.ID, Name: bringer.DisplayName}}, parties...)
		}
		if same := pendingCaseOfSamePeople(w, bringer.ID, parties); same != nil {
			return nil, ModelFacingError{Msg: fmt.Sprintf("a matter between the same people is open already, brought by %s: %q. One case is enough for it. If this is something else, it can be brought when that one has its ruling.", same.FiledByName, same.Complaint)}
		}

		made := newCourtCase(w, bringer, parties, complaint, now)
		made.FromFloor = true
		c.Opened++
		if q.HearNow {
			c.Now = made.ID
			c.Cases = append(slices.Clone(c.Cases), made.ID)
			c.Testimony = courtTestimony{Last: c.Testimony.Last}
			c.LastReply, c.Ruled = nil, false
			if c.Floor != nil {
				c.Floor.Open = false
			}
		}
		recordCourtCase(w, made, bringer, now)
		log.Printf("sim/court_floor: %s brought %s on the open floor, concerning %s: %q, heard now: %v",
			bringer.DisplayName, made.ID, joinCourtNames(courtPartyNames(parties)), complaint, q.HearNow)

		sitting := CourtSittingPhrase(w.Settings.CourtSittingTime)
		hearing := courtHearingFor(courtHeardAt(w, now), now, worldLocation(w))
		if !q.HearNow {
			here := courtPeople(w, now) // the room hears it said aloud
			for _, id := range courtRecipients(made) {
				if !slices.ContainsFunc(here, func(p CourtPerson) bool { return p.ID == id }) {
					tellPlayerOfCourt(w, id, CourtSetDownLine(made, id, hearing, sitting, courtLive(w)), now)
				}
			}
		}
		return CourtCaseOpened{Case: made.Clone(), When: courtWhen(hearing, sitting)}, nil
	}}
}

// pendingCaseOfSamePeople finds a case that waits for a ruling and is about the same people,
// whichever of them brought it: two people who bring one matter make one case.
func pendingCaseOfSamePeople(w *World, bringer ActorID, parties []CourtParty) *CourtCase {
	// set is the people as a sorted list without repeats, so that two can be compared.
	set := func(parties []CourtParty, more ...ActorID) []ActorID {
		ids := slices.Clone(more)
		for _, p := range parties {
			ids = append(ids, p.ActorID)
		}
		slices.Sort(ids)
		return slices.Compact(ids)
	}
	for _, c := range pendingCourtCases(w, func(*CourtCase) bool { return true }) {
		if slices.Equal(set(c.Parties), set(parties)) || slices.Equal(set(c.Parties, c.FiledByID), set(parties, bringer)) {
			return c
		}
	}
	return nil
}

// courtHearsNow reports whether c was brought on the floor of the court that sits, and is
// before it at this moment, with no ruling yet. The boards and the prompts say when a case
// will be heard, and for this one that is now.
func courtHearsNow(w *World, c *CourtCase) bool {
	return w.courtRoom != nil && c != nil && w.courtRoom.Now == c.ID && c.Status == CourtCaseStatusPending
}

// CourtSetDownLine tells one of those whom a matter from the floor concerns that it waits
// for the court. Nobody hears of a case of the constable in this way: what he brings can
// name a suspect. This one was said aloud before the whole room.
func CourtSetDownLine(c *CourtCase, recipient ActorID, hearing CourtHearing, sitting string, live bool) string {
	court, theyHave, their := "the magistrates in Salem Town", "They have", "Their"
	if live {
		court, theyHave, their = "the Magistrate", "He has", "His"
	}
	var names []string
	for _, p := range c.Parties {
		if p.ActorID != recipient && p.ActorID != c.FiledByID {
			names = append(names, p.Name)
		}
	}
	others := joinCourtNames(names)
	var b strings.Builder
	if recipient == c.FiledByID {
		b.WriteString("You brought a matter before " + court)
		if others != "" {
			b.WriteString(", concerning " + others)
		}
	} else {
		b.WriteString(c.FiledByName + " brought a matter before " + court + " that concerns you")
		if others != "" {
			b.WriteString(" and " + others)
		}
	}
	b.WriteString(": " + QuoteWords(elideCourtText(c.Complaint, 300)) + " ")
	switch {
	case hearing == CourtHearingAwaiting:
		b.WriteString(theyHave + " not given the ruling on it yet. ")
	case live:
		b.WriteString("He hears it " + courtWhen(hearing, sitting) + " at the Meeting House. ")
	default:
		b.WriteString("They hear it " + courtWhen(hearing, sitting) + ". ")
	}
	b.WriteString(their + " ruling will end it.")
	return b.String()
}

// courtWhen is a hearing that is still to come, in words.
func courtWhen(hearing CourtHearing, sitting string) string {
	if hearing == CourtHearingToday {
		return "today at " + sitting
	}
	return "tomorrow at " + sitting
}
