package court

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// hearing.go — LLM-1327, one matter before the people in the Meeting House. He runs the
// court: he opens it, calls on people, asks the room, looks at the record, rules, hears
// those it concerns and closes it, in the order he chooses. The engine does not walk him
// through the parts. It does four things:
//
//   - The complaint is read aloud. It follows his first words, or comes before whatever
//     else he does first, so that it is never left out (open).
//   - The pace. A line waits until the room has read the one before (quiet).
//   - The time. Each answer he gets has the village time, who came and went, and what
//     was said without being asked (news). When the time or his rounds are used up, only
//     the record and the ruling are left to him.
//   - The end, when he does not close the court himself.
//
// After the last ruling he may open the floor (floor.go), and then hear another matter in
// the same session.
//
// The ruling counts in the moment he gives it (sim.RuleInCourt). Nothing after it asks
// him for one again.
//
// The world keeps the hard limit by itself (sim/court_day.go endCourtAtLimit), so the
// people are let go also when a model call hangs. He then finishes without them.

const (
	// hearingTries is how often a hearing is started in the room: a model call that failed
	// gets one more session, with the people still there.
	hearingTries = 2
	// leastTime is the time a new matter, or a second session, needs to be worth it.
	leastTime = 3 * time.Minute
	// rulingReserve is kept free of questions at the end of a matter, for the ruling.
	rulingReserve = 3 * time.Minute
	// openingRounds is how many calls he has to open the court. The people have come to
	// hear the complaint, and after that the engine opens it for him.
	openingRounds = 4
	// leastAfterRuling is how long those it concerns have after a ruling at the least,
	// when another matter waits and this one has used up its time.
	leastAfterRuling = 2 * time.Minute
	// leastQuestion is the shortest time in which somebody can answer, when the question
	// has been read.
	leastQuestion = 20 * time.Second
	// lastRounds is how many calls he still has for the record and the ruling when the
	// time for questions is over. roundsWarning is when he hears that they run out.
	lastRounds    = 6
	roundsWarning = 10
	// roundsAfterRuling is how many he has for those it concerns and for the close.
	roundsAfterRuling = 12
	// maxAsides bounds what is told at once of what people say without being asked.
	maxAsides = 12
	// maxSayRunes bounds one say. It is read aloud in lines.
	maxSayRunes = 2000
	// maxWait is the longest quiet moment.
	maxWait = 3 * time.Minute
)

// errNoRuling: his time and his last rounds are used up. Another session has no time
// either.
var errNoRuling = errors.New("no ruling in the time there was")

// errNotRecorded: he ruled, and the world did not take it.
var errNotRecorded = errors.New("the ruling could not be recorded")

// hearing is one matter while the court sits on it.
type hearing struct {
	// since tells this court from another that an operator could have opened meanwhile.
	since time.Time
	// first: it is the first of this court. more is how many wait after it.
	first bool
	more  int
	pace  sim.CourtPace
	// begins and end are the matter's own time. closes is the court's.
	begins time.Time
	end    time.Time
	closes time.Time

	// read: the complaint has been read aloud.
	read bool
	// presides: he is there and can speak, as of the last look. people is who was there.
	presides bool
	people   []sim.CourtPerson
	// heardTo is the last line of the hearing he has been told of, asides what people said
	// without being asked since then.
	heardTo int
	asides  []string

	// rounds counts his calls in the room, for this matter and after it. At roundLimit only
	// the ruling on the matter is left.
	rounds     int
	roundLimit int
	// final: no more questions, and left calls for the record and the ruling.
	final bool
	left  int
	// closeBy is when the engine closes the court after the ruling, lastRound the number
	// of his last call before that.
	closeBy   time.Time
	lastRound int
	closed    bool

	// The open floor (floor.go). floorEnds is when it is over, zero until he opens it.
	// floorLast is the number of his last call on it, 0 until he opens it or hears a matter
	// that was brought to him. floorOpen: it goes on now. brought: the matter before the court
	// is such a matter.
	floorEnds time.Time
	floorLast int
	floorOpen bool
	brought   bool
	// unsaved: the case he has opened last could not be saved yet (saveCase).
	unsaved bool
}

// courtTools are his tools on a day with a live court: those of the room, and summon for
// the reading before it. They stay the same from the first call of the reading to the
// close, also when one is refused at the moment (session.notNow): with another list of
// tools the model provider cannot reuse what it has read of the session, and reads all of
// it again at full price (LLM-1507). floorTools are the same with the open floor
// (floor.go), for a court that may have one.
var courtTools = func() []llm.ToolSpec {
	out := []llm.ToolSpec{
		{
			Name:        "say",
			Description: "Say something aloud, to the room or to one person in it. Everybody there hears it either way. Nobody answers it: to hear somebody, use call_on or ask_room. Your first say opens the matter, and the complaint is read aloud right after it.",
			Schema: json.RawMessage(`{
            "type": "object",
            "properties": {
                "words": {"type": "string", "maxLength": 2000},
                "to":    {"type": "string", "description": "Optional. The person in the room you say it to."}
            },
            "required": ["words"],
            "additionalProperties": false
        }`),
		},
		{
			Name:        "call_on",
			Description: "Call on one person in the room and hear what they say. Your words are spoken aloud, and the room waits for the answer: some seconds for a villager, up to two minutes for a newcomer, who has to type. They may also keep silent or walk out. You can call on the same person again.",
			Schema: json.RawMessage(`{
            "type": "object",
            "properties": {
                "name":  {"type": "string"},
                "words": {"type": "string", "maxLength": 1000, "description": "What you say to them, as you would say it aloud."}
            },
            "required": ["name", "words"],
            "additionalProperties": false
        }`),
		},
		{
			Name:        "ask_room",
			Description: "Ask everybody in the room. The villagers get a turn one after the other, and most of them have nothing to say; newcomers may speak while it lasts. It ends when a few have answered, and takes up to four minutes.",
			Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"words": {"type": "string", "maxLength": 1000, "description": "The question, as you would say it aloud."}},
            "required": ["words"],
            "additionalProperties": false
        }`),
		},
		{
			Name:        "wait",
			Description: "Let a quiet moment pass, for instance while you weigh the matter or when somebody is about to come in. The room waits with you.",
			Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"seconds": {"type": "integer", "minimum": 10, "maximum": 180}},
            "required": ["seconds"],
            "additionalProperties": false
        }`),
		},
	}
	for _, t := range toolSpecs {
		if t.Name == "rule" {
			t.Description = strings.Replace(t.Description, "It is final and ends the hearing.", "It is final and counts at once. You can still hear those it concerns after it, and you finish with close_court.", 1)
		}
		out = append(out, t)
	}
	return append(out, summonTool, llm.ToolSpec{
		Name:        "close_court",
		Description: "Say your last words on this matter and finish it, after the ruling. If it is the last matter of the day, the court is closed and you leave. If another one waits, the court goes on to it.",
		Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"words": {"type": "string", "maxLength": 2000}},
            "required": ["words"],
            "additionalProperties": false
        }`),
	})
}()

// hearInCourt is the second part of a session: the matter before the people. more is how
// many matters wait after it. The error is only for what concerns those too: the model's
// budget is spent, with or without a ruling on this one.
func (r *Runner) hearInCourt(s *session, day *sim.CourtDay, since time.Time, first bool, more int) error {
	id := s.info.Case.ID
	now := r.time()
	// Without a ruling, the next try is an hour after the end of this one.
	defer func() {
		r.mu.Lock()
		r.lastAttempt[id] = r.time()
		r.mu.Unlock()
	}()

	h := &hearing{since: since, first: first, more: more, pace: day.Pace, roundLimit: day.Pace.Rounds, begins: now, end: day.Closes, closes: day.Closes}
	left := max(0, day.Closes.Sub(now))
	if more > 0 {
		h.end = now.Add(left / time.Duration(more+1)) // an equal share for each
	}
	// The time he has in the room, and as long as a hearing without an audience after it.
	ctx, cancel := context.WithTimeout(r.ctx, left+sessionTimeout)
	defer cancel()

	s.enter(h)
	s.look(ctx, nil)
	if !first {
		s.listen(ctx) // what was said in the matter before is not news in this one
		h.asides = nil
	}
	// After this matter nothing more is asked of him in this session. s can be another one by
	// then, so the function reads it at the end and not now.
	defer func() { r.letGoCached(s) }()
	wanted := s.wanted
	for try := 1; ; try++ {
		s.tell(s.roomText(ctx, wanted, try > 1))
		err := s.hold(ctx)
		spent := budgetSpent(err)
		if s.ruled {
			switch {
			case spent && more > 0:
				_ = s.speak(ctx, noMoreRulingsAloud, "") // with nobody presiding there is nobody to tell
			case !h.closed && more == 0:
				_ = s.speak(ctx, closedAloud, "")
			}
			if spent {
				return err
			}
			return nil
		}
		if h.brought {
			s.leaveForNextCourt(ctx, err)
			if spent {
				return err
			}
			return nil
		}
		log.Printf("court: %s: no ruling in court: %v", id, err)
		// With the budget spent, another session would fail at its first call.
		if try < hearingTries && !spent && !errors.Is(err, errNoRuling) && h.presides && h.end.Sub(r.time()) >= leastTime {
			// The people hear what the matter is, whatever comes of the second session.
			if err := s.open(ctx, "", ""); err != nil {
				log.Printf("court: %s: open: %v", id, err)
			}
			// A ruling that is on record must be finished, never asked for again.
			if r.recordedRulingFinished(r.ctx, id) {
				return nil
			}
			again := r.newSession(r.ctx, id, day)
			if again == nil {
				// Not pending any more: the ruling was applied, but its answer came too late.
				return nil
			}
			defer again.persistTrailing()
			again.enter(h)
			r.letGoCached(s)
			r.keepCached(again)
			s = again
			continue
		}
		if r.newSession(r.ctx, id, day) == nil {
			return nil // as above
		}
		words := noRulingAloud
		if spent && more > 0 {
			words = noMoreRulingsAloud
		}
		if err := s.open(ctx, "", ""); err == nil {
			_ = s.speak(ctx, words, "")
		}
		if h.read {
			r.mu.Lock()
			r.begun[id] = true
			r.mu.Unlock()
		}
		if spent {
			return err
		}
		return nil
	}
}

// enter takes the session into the room.
func (s *session) enter(h *hearing) {
	s.h, s.nudge, s.prose = h, courtNudge, 0
}

// toolsOfDay is the one list of tools for a session. day is the live court it is for, nil
// for a hearing without an audience.
func toolsOfDay(day *sim.CourtDay) []llm.ToolSpec {
	switch {
	case day == nil:
		return toolSpecs
	case day.Pace.Floor:
		return floorTools
	}
	return courtTools
}

// notNow says why a tool on his list is not for this part of the session, or "".
func (s *session) notNow(tool string) string {
	if s.reading {
		switch tool {
		case "rule":
			// A ruling given in private would end the case before the village has come to
			// hear it.
			return "[refused] The ruling is for the room, when the court sits. Name the people you want there with summon."
		case "say", "call_on", "ask_room", "wait", "close_court", "hear_floor", "open_case":
			return "[refused] The court has not sat yet, and nobody hears you: " + tool + " is for the room. Read what you still need, then name the people you want there with summon."
		}
		return ""
	}
	if tool == "summon" {
		return "[refused] Your reading is over, and nobody else can be sent for today. Hear those who have come."
	}
	return ""
}

// budgetSpent: memory-api refuses the Magistrate's calls until his budget is new again.
func budgetSpent(err error) bool {
	var failed *llm.Error
	return errors.As(err, &failed) && failed.Class == llm.ErrorBudgetExceeded
}

// hold gives him the floor until the matter is finished: closed by him, or at the end of
// his time. With a ruling, an error is only a call that failed after it.
func (s *session) hold(ctx context.Context) error {
	h := s.h
	for {
		if s.aborted {
			return errNotRecorded
		}
		if h.closed || (s.ruled && (!h.presides || h.rounds >= h.lastRound || !s.r.time().Before(h.closeBy))) {
			return nil
		}
		if !s.ruled && h.final {
			if h.left == 0 {
				return errNoRuling
			}
			h.left--
		}
		h.rounds++
		if err := s.round(ctx); err != nil {
			if s.ruled {
				log.Printf("court: %s: after the ruling: %v", s.info.Case.ID, err)
			}
			return err
		}
		if !h.read && h.rounds >= openingRounds && h.presides {
			if err := s.open(ctx, "", ""); err == nil {
				s.tell(openedForHim)
			}
		}
		if news := s.news(ctx); news != "" {
			s.tell(news)
		}
	}
}

// look sees who is in the room, and whether he can still speak to them.
func (s *session) look(ctx context.Context, ids []sim.ActorID) sim.CourtAttendance {
	res, err := s.r.w.SendContext(ctx, sim.CourtAttendanceOf(ids, s.r.time()))
	if err != nil {
		log.Printf("court: %s: who is in the room: %v", s.info.Case.ID, err)
		return sim.CourtAttendance{}
	}
	there, _ := res.(sim.CourtAttendance)
	if !there.Room.Since.Equal(s.h.since) {
		there.Room = sim.CourtRoomView{} // another court, which is not his
	}
	s.h.presides, s.h.people = there.Room.Presides(), there.Room.People
	return there
}

// listen notes what was said since the last time without being asked for. An answer to him
// is in the result of his question already.
func (s *session) listen(ctx context.Context) {
	h := s.h
	res, err := s.inRoom(ctx, sim.CourtTestimony(h.heardTo, s.r.time()))
	if err != nil {
		return // the court is over
	}
	view := res.(sim.CourtTestimonyView)
	for _, l := range view.Lines {
		if !l.Asked && !sim.IsMagistrateActorID(l.ID) {
			h.asides = append(h.asides, personName(h.people, l.ID, l.Name)+": "+sim.QuoteWords(l.Text))
		}
	}
	h.heardTo = view.Last
	if over := len(h.asides) - maxAsides; over > 0 {
		h.asides = h.asides[over:]
	}
}

// roomText is what he is told when the matter comes before the court: who is there, and
// what he can do. again: the first session broke off.
func (s *session) roomText(ctx context.Context, wanted []sim.CourtVillager, again bool) string {
	h := s.h
	if res, err := s.r.w.SendContext(ctx, sim.CourtCallStatus(s.r.time())); err == nil {
		call, _ := res.(sim.CourtCallReport)
		logCall(call)
	}
	ids := make([]sim.ActorID, 0, len(wanted))
	for _, v := range wanted {
		ids = append(ids, v.ID)
	}
	there := s.look(ctx, ids)
	if !h.presides {
		h.final, h.left = true, maxRounds
		return renderInRoom(there, wanted, h, nil)
	}
	var said []sim.CourtLine
	if again {
		h.asides = nil // all of it is in what was said
		if res, err := s.inRoom(ctx, sim.CourtTestimony(0, s.r.time())); err == nil {
			view := res.(sim.CourtTestimonyView)
			said, h.heardTo = view.Lines, view.Last
		}
	}
	text := renderInRoom(there, wanted, h, said)
	if again {
		text += " " + secondSession
	} else {
		text += " Some time has passed since you read the record, and you may look again at anything that could have changed."
	}
	return text + "\n\n" + renderTime(h, s.r.time(), s.location(), false)
}

// news is what he is told after each of his steps: the time, who came and went, what was
// said without being asked, and what is left to do. It also notes when the time for
// questions is over.
func (s *session) news(ctx context.Context) string {
	h := s.h
	before, presided := h.people, h.presides
	s.look(ctx, nil)
	if h.closed || (s.ruled && !h.presides) {
		return ""
	}
	now := s.r.time()
	if !h.presides {
		if presided {
			h.final, h.left = true, lastRounds
			return courtRisen
		}
		return ""
	}
	if !s.ruled && !h.final && (h.rounds >= h.roundLimit || !now.Before(h.end)) {
		h.final, h.left = true, lastRounds
	}
	s.listen(ctx)
	var b strings.Builder
	b.WriteString(renderTime(h, now, s.location(), s.ruled))
	b.WriteString(renderComings(before, h.people))
	if len(h.asides) > 0 {
		b.WriteString("\nSaid without being asked: " + strings.Join(h.asides, " "))
		h.asides = nil
	}
	return b.String()
}

func (s *session) location() *time.Location {
	if s.info.Location != nil {
		return s.info.Location
	}
	return time.Local
}

// quiet waits until the room has had time to read the last line, and a ruling has been
// said to its end. False: ctx ended.
func (s *session) quiet(ctx context.Context) bool {
	for {
		res, err := s.inRoom(ctx, sim.CourtFreeAt(s.r.time()))
		if err != nil {
			return errors.Is(err, sim.ErrCourtNotSitting) // then there is nobody to wait for
		}
		free, _ := res.(time.Time)
		if !free.After(s.r.time()) {
			return true
		}
		if !s.r.rest(ctx, free) {
			return false
		}
	}
}

// inRoom sends a command that is for this court and no other.
func (s *session) inRoom(ctx context.Context, cmd sim.Command) (any, error) {
	return s.r.w.SendContext(ctx, sim.InCourtSince(s.h.since, cmd))
}

// speak says text aloud, in as many lines as it needs, each when the one before has been
// read. The first error ends it.
func (s *session) speak(ctx context.Context, text, to string) error {
	for _, line := range sim.CourtSpeech(text) {
		if !s.quiet(ctx) {
			return ctx.Err()
		}
		if _, err := s.inRoom(ctx, sim.SayInCourt(line, to, s.r.time())); err != nil {
			return err
		}
	}
	return nil
}

// open puts the matter before the people, once: with his own words, or with the standard
// ones when he has given none, and then the complaint. The hearing's record begins with
// the complaint, which every villager who is asked sees first.
func (s *session) open(ctx context.Context, words, to string) error {
	h := s.h
	if h.read {
		return nil
	}
	if words != "" {
		if err := s.speak(ctx, words, to); err != nil {
			return err
		}
	}
	s.listen(ctx)
	if !s.quiet(ctx) {
		return ctx.Err()
	}
	if _, err := s.inRoom(ctx, sim.ClearCourtTestimony(s.r.time())); err != nil && !errors.Is(err, sim.ErrCourtNotSitting) {
		log.Printf("court: %s: a new record: %v", s.info.Case.ID, err)
	}
	lead := ""
	if words == "" {
		lead = "The court turns to the next matter. "
		if h.first {
			lead = "The court is open. "
		}
	}
	if err := s.speak(ctx, lead+complaintAloud(s.info.Case), ""); err != nil {
		return err
	}
	h.read = true
	return nil
}

// mayAct says why he cannot speak now, or "".
func (s *session) mayAct() string {
	h := s.h
	switch {
	case !h.presides:
		return "[refused] The court is not sitting any more, and nobody is there to hear you. Give your ruling with rule; it is sent to everyone the matter concerns."
	case !s.ruled && (h.final || !s.r.time().Before(h.end)):
		return "[refused] There is no time left for that. Give your ruling now with rule."
	}
	return ""
}

// refused turns an error from the room into an answer to him. Nothing was said aloud.
func (s *session) refused(ctx context.Context, err error) string {
	var absent sim.ErrCourtAbsent
	var asleep sim.ErrCourtAsleep
	var shared sim.ErrCourtShared
	switch {
	case errors.Is(err, sim.ErrCourtNotSitting):
		s.h.presides = false
		if s.ruled {
			return "[refused] The court is not sitting any more."
		}
		if !s.h.final {
			s.h.final, s.h.left = true, lastRounds
		}
		return s.mayAct()
	case errors.As(err, &absent):
		s.look(ctx, nil)
		return "[refused] " + capitalize(err.Error()) + ". " + renderPeople(s.h.people)
	case errors.As(err, &asleep), errors.As(err, &shared),
		errors.Is(err, sim.ErrCourtLineEmpty), errors.Is(err, sim.ErrCourtLineTooLong),
		errors.Is(err, sim.ErrCourtAsking), errors.Is(err, sim.ErrCourtSpeaking):
		return "[refused] " + capitalize(err.Error()) + "."
	}
	log.Printf("court: %s: %v", s.info.Case.ID, err)
	return "[error] It could not be said just now."
}

// say speaks to the room or to one person.
func (s *session) say(ctx context.Context, words, to string) string {
	if no := s.mayAct(); no != "" {
		return no
	}
	words = strings.TrimSpace(words)
	if words == "" {
		return "[refused] There are no words to say."
	}
	if n := utf8.RuneCountInString(words); n > maxSayRunes {
		return fmt.Sprintf("[refused] That is %d characters; say at most %d at once.", n, maxSayRunes)
	}
	if !s.h.read {
		if err := s.open(ctx, words, to); err != nil {
			return s.refused(ctx, err)
		}
		return "[ok] You have said it, and then the complaint was read aloud in your voice."
	}
	if err := s.speak(ctx, words, to); err != nil {
		return s.refused(ctx, err)
	}
	return "[ok] You have said it."
}

// timeLeft is how long something can take now without taking the time for the ruling, or,
// after it, for the close.
func (s *session) timeLeft() time.Duration {
	h := s.h
	if s.ruled {
		return h.closeBy.Sub(s.r.time())
	}
	return h.end.Sub(s.r.time()) - min(rulingReserve, h.end.Sub(h.begins)/6)
}

// ask calls on one person, or asks the room when to is empty, and waits for what comes.
func (s *session) ask(ctx context.Context, words, to string) string {
	if no := s.mayAct(); no != "" {
		return no
	}
	if err := s.open(ctx, "", ""); err != nil {
		return s.refused(ctx, err)
	}
	var dealings map[sim.ActorID][]sim.CourtDealings
	if !s.h.floorOpen { // there he asks about no matter that has people in it
		dealings = s.ownDealings(ctx)
	}
	if !s.quiet(ctx) {
		return "[error] It could not be said just now."
	}
	if s.timeLeft() < sim.CourtReadingTime(words)+leastQuestion { // they answer when it has been read
		if s.ruled {
			return "[refused] There is no time left for an answer. Close the court."
		}
		return "[refused] There is no time left for an answer. Come to your ruling."
	}
	reply, err := sim.AskCourtAndWait(ctx, s.r.w, sim.CourtAsk{Text: words, To: to, Since: s.h.since, Until: s.r.time().Add(s.timeLeft()), Dealings: dealings}, s.r.time)
	if err != nil {
		return s.refused(ctx, err)
	}
	return renderReply(reply)
}

// ownDealings is what each villager will read of their own trades with those whom the matter
// concerns, when they are asked (LLM-1331). It is read again for each question, so that a
// payment he has ordered meanwhile is in it. Without it the question is asked all the same.
func (s *session) ownDealings(ctx context.Context) map[sim.ActorID][]sim.CourtDealings {
	ctx, cancel := context.WithTimeout(ctx, dealingsTimeout)
	defer cancel()
	c, now := s.info.Case, s.r.time()
	ids := []sim.ActorID{c.FiledByID}
	for _, p := range c.Parties {
		ids = append(ids, p.ActorID)
	}
	for _, e := range s.info.Roster {
		ids = append(ids, e.ID)
	}
	slices.Sort(ids)
	rows, err := s.r.records.LoadDealings(ctx, slices.Compact(ids), sim.CourtDealingsSince(now, s.location()), now)
	if err != nil {
		log.Printf("court: %s: the dealings of those in the room: %v", c.ID, err)
		return nil
	}
	res, err := s.r.w.SendContext(ctx, sim.CourtOwnDealings(c.ID, rows, now))
	if err != nil {
		log.Printf("court: %s: the dealings of those in the room: %v", c.ID, err)
		return nil
	}
	out, _ := res.(map[sim.ActorID][]sim.CourtDealings)
	return out
}

// wait lets a quiet moment pass.
func (s *session) wait(ctx context.Context, seconds int) string {
	if no := s.mayAct(); no != "" {
		return no
	}
	long := min(max(time.Duration(seconds)*time.Second, 10*time.Second), maxWait, s.timeLeft())
	if long <= 0 {
		return "[refused] There is no time left to wait."
	}
	s.r.rest(ctx, s.r.time().Add(long))
	return fmt.Sprintf("[ok] The room has waited %d seconds.", int(long/time.Second))
}

// closeCourt is his last word on the matter.
func (s *session) closeCourt(ctx context.Context, words string) string {
	if !s.ruled {
		return "[refused] The matter has no ruling yet. Give it with rule first; a matter that cannot be proved is no_case."
	}
	if strings.TrimSpace(words) == "" {
		words = closedAloud
	}
	if err := s.speak(ctx, words, ""); err != nil && !errors.Is(err, sim.ErrCourtNotSitting) {
		log.Printf("court: %s: his last words: %v", s.info.Case.ID, err)
	}
	s.h.closed = true
	return "[ok] The matter is finished."
}

// ruledInCourt notes the ruling, and how long he has after it: from the moment at which
// its words have been said.
func (s *session) ruledInCourt(words string) {
	h := s.h
	var spoken time.Duration
	for _, line := range sim.CourtSpeech(words) {
		spoken += sim.CourtReadingTime(line)
	}
	said := s.r.time().Add(spoken)
	h.closeBy = said.Add(h.pace.AfterRuling)
	if least := said.Add(leastAfterRuling); h.more > 0 && h.closeBy.After(h.end) {
		// The next matter waits, and its time has begun.
		h.closeBy = h.end
		if h.closeBy.Before(least) {
			h.closeBy = least
		}
	}
	h.lastRound = h.rounds + roundsAfterRuling
	if h.brought {
		s.backToFloor(said)
	}
	if h.closeBy.After(h.closes) {
		h.closeBy = h.closes
	}
}

func personName(people []sim.CourtPerson, id sim.ActorID, name string) string {
	if slices.ContainsFunc(people, func(p sim.CourtPerson) bool { return p.ID == id && p.Player }) {
		return name + " (a newcomer)"
	}
	return name
}
