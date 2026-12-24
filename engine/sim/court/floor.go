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

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// floor.go — LLM-1329, the open floor. After the last ruling of the day he may hear what
// the people in the room would bring him: a question, a grievance. He opens it with
// hear_floor, which comes back to him as soon as somebody has said something, answers, and
// goes on with it in the same way. The world gives the turns (sim/court_floor.go).
//
// It belongs to the session of the last matter. He has the record of the day in front of
// him there, and a new session would have to read it again at full price. So a matter that
// he opens with open_case and hears at once is heard in this session too: it takes the
// place of the one before (session.info.Case), and `rule` is for it from then on. After its
// ruling the floor goes on.
//
// The floor has a time and a number of steps of its own. A matter that he hears at once
// uses the steps, but not the time: the floor ends as much later as the matter took. The
// court's limit ends both. If he gives such a matter no ruling, it waits for the next
// court, like the ones he sets down for it.

const (
	// leastFloor is the time the court must still have for the floor to be opened.
	leastFloor = 2 * time.Minute
	// floorReserve is kept free of turns at its end, so that he can answer the last one, and
	// so are floorReserveRounds of his steps: one to answer, one to close.
	floorReserve       = time.Minute
	floorReserveRounds = 2
	// leastMatter and leastMatterRounds are what is needed to hear another matter at once:
	// to read it aloud, ask the two sides, and rule.
	leastMatter       = 5 * time.Minute
	leastMatterRounds = 8
	// caseSaveTimeout bounds the write of a new case. The room waits.
	caseSaveTimeout = 3 * time.Second
)

// The two moments at which a matter from the floor can be heard, as he names them.
const (
	whenNow  = "now"
	whenNext = "next_court"
)

// notRuledAloud is what the room hears when he gives a matter from the floor no ruling.
const notRuledAloud = "The court gives no ruling on this matter today. It stays open, and is heard when the court sits next. The court is closed."

// floorTools are courtTools and the two that the open floor needs.
var floorTools = func() []llm.ToolSpec {
	out := slices.Clone(courtTools)
	for i := range out {
		if out[i].Name == "rule" {
			out[i].Description += " After open_case with when \"now\" it is for that matter."
		}
	}
	return append(out,
		llm.ToolSpec{
			Name:        "hear_floor",
			Description: "Open the floor after the last ruling of the day, and go on with it. Your words are spoken aloud to the whole room. Then the villagers who have not had the floor yet get it one after the other: most let it pass, and as soon as one of them, or a newcomer, has said something, you hear it and nobody else gets a turn until you go on. Answer with say, ask back with call_on, look at the record, or open a case; then call hear_floor again for the next. You are told when everybody has had the floor.",
			Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"words": {"type": "string", "maxLength": 1000, "description": "What you say to open the floor, or to ask who is next, as you would say it aloud."}},
            "required": ["words"],
            "additionalProperties": false
        }`),
		},
		llm.ToolSpec{
			Name:        "open_case",
			Description: "Open a case for a matter that somebody has brought you after the last ruling, when it needs a ruling of its own. With when \"now\", the court turns to it at once, before the same people: the complaint is read aloud in your voice, and you hear it and rule on it like any other, and go on with the floor after it. With \"next_court\", it is set down for the next day the court sits: the room is told so, and you read it and send for people then. Two people with the same matter make one case.",
			Schema: json.RawMessage(`{
            "type": "object",
            "properties": {
                "brought_by": {"type": "string", "description": "The villager or newcomer who brought it to you."},
                "parties":    {"type": "array", "items": {"type": "string"}, "minItems": 1, "maxItems": 4, "description": "Everybody the matter is between, by name, the one who brought it too if it is their own matter. A ruling can order coin only from one of these to another."},
                "complaint":  {"type": "string", "maxLength": 600, "description": "What the matter is, in your own words, to be read aloud: what is said to have happened, to whom, and when."},
                "when":       {"type": "string", "enum": ["now", "next_court"]}
            },
            "required": ["brought_by", "parties", "complaint", "when"],
            "additionalProperties": false
        }`),
		})
}()

// renderFloorDay tells him, before the court sits, what the floor is for.
func renderFloorDay(pace sim.CourtPace) string {
	return fmt.Sprintf(`
### The open floor
When the last ruling of the day is given and those it concerns have had their word, you may open the floor with hear_floor. This is the time in which the village can speak with you: anybody in the room, villager or newcomer, may bring you a question or a grievance. Otherwise only the constable can reach this court.

Most will have nothing. What somebody does bring can be confused, half remembered, or made up on the spot, because a small model that is given a turn before a judge likes to have something to say. It can also be real, and something nobody has listened to before. You have the record to tell the two apart, and the whole room hears how you answer. Often an answer is all that is needed: what the record shows, said aloud, ends a rumor better than silence does. If something needs a ruling, open a case for it with open_case, and choose whether you hear it at once or at the next court, when you can read in private first and send for the people. You can open %[1]s in one court. earlier_rulings shows what the court has settled before.

The floor lasts %[2]d minutes at the most, not counting a matter you hear in between, and it ends with the court. It is yours to give: leave it out, or close it early, as you see fit.
`, caseCount(pace.FloorCases), int(pace.FloorTime/time.Minute))
}

func caseCount(n int) string {
	if n == 1 {
		return "1 case"
	}
	return fmt.Sprintf("up to %d cases", n)
}

// renderFloorTime is what he is told with the time after the last ruling.
func renderFloorTime(h *hearing, loc *time.Location) string {
	ends := clockProse(h.closeBy, loc)
	left := ""
	if n := h.lastRound - h.rounds; n <= roundsWarning {
		left = fmt.Sprintf(" You have %d more steps.", max(n, 0))
		if n == 1 {
			left = " You have 1 more step."
		}
	}
	switch {
	case h.floorOpen:
		return " The floor is open until " + ends + " at the latest; then the court is closed for you. Close it yourself with close_court when nothing is left." + left
	case h.floorEnds.IsZero():
		return " The ruling is given. Hear those it concerns if they have something to say. Then open the floor with hear_floor, or close the court with close_court. At " + ends + " it is closed for you." + left
	}
	return " The ruling is given. Hear those it concerns if they have something to say. Then go on with the floor (hear_floor), or close the court with close_court. At " + ends + " it is closed for you." + left
}

// noFloor says why he cannot hear the floor or open a case now, or "".
func (s *session) noFloor() string {
	h := s.h
	switch {
	case !h.presides:
		return "[refused] The court is not sitting any more."
	case !s.ruled:
		return "[refused] A matter is before the court. Give your ruling on it first."
	case h.more > 0:
		return "[refused] Another matter waits for this court. What else people would bring you comes after the last ruling of the day. Finish this matter with close_court."
	}
	return ""
}

// floorSpan is until when, and until which of his calls, the floor lasts: as it is now, or
// as it would be if it were opened at this moment.
func (h *hearing) floorSpan(now time.Time) (ends time.Time, last int) {
	ends, last = h.floorEnds, h.floorLast
	if ends.IsZero() {
		ends = earlier(now.Add(h.pace.FloorTime), h.closes)
	}
	if last == 0 {
		last = h.rounds + h.pace.FloorRounds
	}
	return ends, last
}

// hearFloor opens the floor with his words, or goes on with it, and waits until somebody
// has said something or everybody had a turn.
func (s *session) hearFloor(ctx context.Context, words string) string {
	h := s.h
	if no := s.noFloor(); no != "" {
		return no
	}
	if !s.quiet(ctx) {
		return "[error] It could not be said just now."
	}
	// The hearing's record can begin again with it, and then what he has not been told yet
	// would be gone.
	s.listen(ctx)
	now := s.r.time()
	if h.floorEnds.IsZero() && h.closes.Sub(now) < leastFloor {
		return "[refused] The court's time is nearly up, and it is too late to open the floor. Close the court."
	}
	ends, last := h.floorSpan(now)
	until := ends.Add(-floorReserve)
	if until.Sub(now) < sim.CourtReadingTime(words)+leastQuestion || last-h.rounds < floorReserveRounds {
		return "[refused] There is no time left to hear anybody else. Answer what was brought to you, and close the court."
	}
	reply, err := sim.AskCourtAndWait(ctx, s.r.w, sim.CourtAsk{Text: words, Floor: true, Since: h.since, Until: until}, s.r.time)
	if errors.Is(err, sim.ErrCourtFloorHeard) {
		return "[refused] Everybody in the room has had the floor, so nothing was said. A newcomer can still speak up at any time. When nothing is left to answer, close the court."
	}
	if err != nil {
		return s.refused(ctx, err)
	}
	// Now the floor says how long he stays, also if those the ruling concerns had more time.
	h.floorOpen, h.floorEnds, h.floorLast = true, ends, last
	h.closeBy, h.lastRound = ends, last
	return renderReply(reply)
}

// openCase opens a case for somebody who brought him a matter: to hear it at once, or for
// the next court.
func (s *session) openCase(ctx context.Context, q sim.CourtFloorCase, when string) string {
	h := s.h
	if no := s.noFloor(); no != "" {
		return no
	}
	switch strings.TrimSpace(when) {
	case whenNow:
		q.HearNow = true
	case whenNext:
	default:
		return "[refused] Say when it is heard: \"now\" or \"next_court\"."
	}
	if !s.quiet(ctx) {
		return "[error] The case could not be opened just now."
	}
	s.listen(ctx) // as in hearFloor
	now := s.r.time()
	_, last := h.floorSpan(now)
	if q.HearNow && (h.closes.Sub(now) < leastMatter || last-h.rounds < leastMatterRounds) {
		return "[refused] It is too late to hear another matter today. Set it down for the next court (when: \"next_court\"), or answer it as it is."
	}
	q.Since, q.Limit = h.since, h.pace.FloorCases
	res, err := s.r.w.SendContext(ctx, sim.OpenCourtCase(q, now))
	if err != nil {
		var mfe sim.ModelFacingError
		if errors.As(err, &mfe) {
			return refusal(err)
		}
		return s.refused(ctx, err)
	}
	opened := res.(sim.CourtCaseOpened)
	s.saveCase(ctx, opened.Case)
	if !q.HearNow {
		said := fmt.Sprintf("The matter that %s brings, concerning %s, is set down for the next court, %s.",
			opened.Case.FiledByName, strings.Join(opened.Case.Concerning(), ", "), opened.When)
		told := "[ok] The case is open and waits for the next court, " + opened.When + ". Word of it goes to those it concerns."
		if err := s.speak(ctx, said, ""); err != nil {
			log.Printf("court: %s: set down, not said aloud: %v", opened.Case.ID, err)
			return told + " It could not be said aloud."
		}
		return told + " The room has heard it from you."
	}

	// From here on this is the matter before the court.
	s.info.Case, s.ruled = opened.Case, false
	h.brought, h.floorOpen, h.final = true, false, false
	h.begins, h.end, h.roundLimit, h.floorLast = now, h.closes, last, last
	h.read = true
	if err := s.speak(ctx, complaintAloud(opened.Case), ""); err != nil {
		return "[ok] The case is open, but it could not be read aloud. " + s.refused(ctx, err)
	}
	return fmt.Sprintf("[ok] The matter is before the court, and the complaint was read aloud in your voice. It is between %s. Hear them, ask whom you like, read the record, and give your ruling with rule, which is for this matter now.", partyNames(opened.Case))
}

// saveCase writes a case that he has just opened. It can have its ruling before the next
// checkpoint, and the recovery after a crash needs the case itself on record. If the write
// fails, it is tried once more just before the ruling (session.rule). The checkpoint saves
// the case in any event.
func (s *session) saveCase(ctx context.Context, c *sim.CourtCase) {
	ctx, cancel := context.WithTimeout(ctx, caseSaveTimeout)
	defer cancel()
	err := s.r.cases.SaveOpenedCase(ctx, c)
	if s.h.unsaved = err != nil; err != nil {
		log.Printf("court: %s: the case is not saved yet: %v", c.ID, err)
	}
}

// backToFloor goes back to the floor after the ruling on a matter that was brought on it.
// Its words are said at said. If the floor was not open yet, its time has not begun.
func (s *session) backToFloor(said time.Time) {
	h := s.h
	h.brought = false
	h.lastRound = max(h.floorLast, h.rounds+lastRounds)
	if !h.floorEnds.IsZero() {
		h.floorEnds = earlier(h.floorEnds.Add(said.Sub(h.begins)), h.closes)
		h.closeBy = later(h.closeBy, h.floorEnds)
	}
}

// leaveForNextCourt closes the court when a matter from the floor has no ruling. It is not
// tried again now: the next court hears it, with a reading of its own before.
func (s *session) leaveForNextCourt(ctx context.Context, err error) {
	id := s.info.Case.ID
	log.Printf("court: %s: no ruling on a matter from the floor: %v", id, err)
	words := notRuledAloud
	// The ruling can have been applied although its answer came too late.
	if res, err := s.r.w.SendContext(s.r.ctx, sim.CourtSessionContext(id)); err == nil {
		if info, _ := res.(sim.CourtSessionInfo); info.Case != nil && info.Case.Status != sim.CourtCaseStatusPending {
			words = closedAloud
		}
	}
	if words == notRuledAloud {
		s.r.mu.Lock()
		s.r.begun[id] = true
		s.r.mu.Unlock()
	}
	_ = s.speak(ctx, words, "") // with nobody presiding there is nobody to tell
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
