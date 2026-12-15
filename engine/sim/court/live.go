package court

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// live.go — LLM-1321, a court with people in it. holdCourt goes through one court day
// (sim/court_day.go has its times): he reads each case in private and names the people
// he wants, the village is called, he comes into the Meeting House at noon, the
// complaint is read aloud, and he rules there.
//
// Each case is one session from the reading to the ruling, so what he read is still in
// front of him at noon. Between the two nothing of the session runs: its time limit
// counts only while he is at work, and the wait is in this court's own goroutine, so
// the runner's ticker goes on.
//
// Nothing here is saved. If the engine restarts before noon, the next tick finds the
// day still due and starts it again. After noon it is not due any more, and the cases
// that have no ruling are heard without an audience (Runner.sit).

const (
	// maxReadingRounds bounds the reading, so that some of the session's maxRounds are
	// left for the ruling. readingTimeout keeps one slow case from holding up the call
	// for the others.
	maxReadingRounds = 16
	readingTimeout   = 5 * time.Minute
	// readingTries is how often a reading is started before the case goes without a
	// live court, and hearingTries how often a hearing in the room is.
	readingTries = 2
	hearingTries = 2
	// entrance is how long the room window takes to walk him from the door to the front.
	entrance = 6 * time.Second
	// aftermath is how long he stays after his last words.
	aftermath = 10 * time.Second
	// standingCheck is how often a court that waits looks whether it is still on.
	standingCheck = 30 * time.Second
)

// summonTool is what he answers the reading with.
var summonTool = llm.ToolSpec{
	Name:        "summon",
	Description: "Name the villagers you want at the Meeting House when the court sits. This ends your reading: the next thing you hear is the court itself. Each one named is told that you would hear them, is woken if asleep, is asked again until the court sits, and then comes or stays away by their own choice. They need not be parties to the matter. Everyone else who is awake is invited anyway. An empty list is fine when you need nobody.",
	Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"names": {"type": "array", "items": {"type": "string"}}},
            "required": ["names"],
            "additionalProperties": false
        }`),
}

// readingTools are his tools in private: everything that reads, his bench book, and
// summon in the place of rule.
var readingTools = func() []llm.ToolSpec {
	var out []llm.ToolSpec
	for _, t := range toolSpecs {
		if t.Name != "rule" {
			out = append(out, t)
		}
	}
	return append(out, summonTool)
}()

// time is the court's clock, in UTC.
func (r *Runner) time() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now().UTC()
}

// rest waits until t. It returns false when ctx ended first.
func (r *Runner) rest(ctx context.Context, t time.Time) bool {
	d := t.Sub(r.time())
	if d <= 0 {
		return ctx.Err() == nil
	}
	if r.sleep != nil {
		return r.sleep(ctx, d) == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// openCourtDay starts the live court that is due now, if there is one. False: there is
// none, or something else is being heard.
func (r *Runner) openCourtDay() (bool, error) {
	if r.ctx.Err() != nil {
		return false, nil
	}
	res, err := r.w.SendContext(r.ctx, sim.CourtDayDue(r.time()))
	if err != nil {
		if r.ctx.Err() != nil {
			return false, nil
		}
		return false, err
	}
	day, _ := res.(*sim.CourtDay)
	if day == nil {
		return false, nil
	}
	r.mu.Lock()
	if r.sitting || r.heldCourt.Equal(day.Sits) {
		r.mu.Unlock()
		return false, nil
	}
	r.heldCourt = day.Sits
	r.sitting = true
	r.mu.Unlock()
	r.startCourt(day)
	return true, nil
}

// SitLive holds a court in the Meeting House for every pending case, in after from now:
// the operator's test. He reads at once, and the village is called when he has read. It
// works with the live court switched off. Runs in the background; the ids of the cases
// are returned, none when there is nothing to hear.
func (r *Runner) SitLive(in time.Duration) ([]sim.CourtCaseID, error) {
	res, err := r.w.SendContext(r.ctx, sim.ForceCourtDay(in, r.time()))
	if err != nil {
		return nil, err
	}
	day, _ := res.(*sim.CourtDay)
	r.mu.Lock()
	if r.sitting {
		r.mu.Unlock()
		return nil, ErrSitting
	}
	if len(day.Cases) == 0 {
		r.mu.Unlock()
		return nil, nil
	}
	r.sitting = true
	r.mu.Unlock()
	ids := make([]sim.CourtCaseID, 0, len(day.Cases))
	for _, c := range day.Cases {
		ids = append(ids, c.ID)
	}
	r.startCourt(day)
	return ids, nil
}

// startCourt runs holdCourt in the background. The caller has set sitting.
func (r *Runner) startCourt(day *sim.CourtDay) {
	go func() {
		defer func() {
			r.mu.Lock()
			r.sitting = false
			r.mu.Unlock()
		}()
		r.holdCourt(day)
	}()
}

// holdCourt holds one court from the reading to the end. Whatever happens, when it
// returns the Magistrate is gone and the call is over.
func (r *Runner) holdCourt(day *sim.CourtDay) {
	log.Printf("court: the Magistrate reads %d matter(s) for the court at %s", len(day.Cases), day.Sits.Format(time.RFC3339))
	var read []*session
	for _, c := range day.Cases {
		if s := r.readCase(c.ID, day); s != nil {
			defer s.persistTrailing() // at the end of the court, not of this loop
			read = append(read, s)
		}
	}
	if len(read) == 0 {
		log.Printf("court: nothing is ready for the court; what is pending is heard without an audience")
		return
	}

	if !r.awaitStanding(day, day.Calls) {
		return
	}
	var end sim.CourtEnd
	end.CalledAt = r.callVillage(read, day)
	// defer runs when the function returns, on every path, also the early ones.
	defer func() {
		if _, err := r.w.SendContext(r.ctx, sim.RiseCourt(end, r.time())); err != nil && r.ctx.Err() == nil {
			log.Printf("court: rise: %v", err)
		}
		log.Printf("court: the court is over")
	}()
	if !r.awaitStanding(day, day.Sits) {
		return
	}

	if res, err := r.w.SendContext(r.ctx, sim.OpenCourt(day.Closes, r.time())); err != nil {
		// The cases are read. They are ruled on all the same, and word goes out.
		log.Printf("court: he cannot come into the Meeting House: %v", err)
	} else {
		room, _ := res.(sim.CourtRoomView)
		end.RoomSince = room.Since
		if !r.rest(r.ctx, r.time().Add(entrance)) {
			return
		}
	}
	for i, s := range read {
		if r.ctx.Err() != nil {
			return
		}
		r.hearInCourt(s, day, i == 0)
	}
}

// readCase is the first part of a session: he reads the record in private and names the
// people he wants. nil when the case is not for this court: it has a ruling on record,
// or the model failed.
func (r *Runner) readCase(id sim.CourtCaseID, day *sim.CourtDay) *session {
	for try := 1; ; try++ {
		left := day.Sits.Sub(r.time())
		if left <= 0 {
			return nil
		}
		ctx, cancel := context.WithTimeout(r.ctx, min(readingTimeout, left))
		if r.recordedRulingFinished(ctx, id) {
			cancel()
			return nil
		}
		s := r.newSession(ctx, id, day)
		if s == nil {
			cancel()
			return nil
		}
		s.reading, s.tools, s.nudge = true, readingTools, readingNudge
		s.tell(readingText)
		err := s.converse(ctx, maxReadingRounds)
		s.reading = false
		cancel()
		// Out of rounds, or nothing but prose: he has read, and names nobody.
		if err == nil || errors.Is(err, errNoAnswer) {
			log.Printf("court: %s: read in %d rounds, wants %d villager(s)", id, s.rounds, len(s.wanted))
			return s
		}
		s.persistTrailing()
		log.Printf("court: %s: reading: %v", id, err)
		if try == readingTries || !r.time().Before(day.Calls) || r.ctx.Err() != nil {
			return nil
		}
	}
}

// awaitStanding waits until t. It returns false when there will be no court after all:
// the engine stops, or an operator has switched the live court off meanwhile.
func (r *Runner) awaitStanding(day *sim.CourtDay, t time.Time) bool {
	for {
		if !day.Forced {
			live, err := r.w.SendContext(r.ctx, sim.CourtIsLive())
			if err != nil {
				return false
			}
			if on, _ := live.(bool); !on {
				log.Printf("court: the live court is switched off; there is no court today")
				return false
			}
		}
		now := r.time()
		if !now.Before(t) {
			return true
		}
		next := now.Add(standingCheck)
		if next.After(t) {
			next = t
		}
		if !r.rest(r.ctx, next) {
			return false
		}
	}
}

// callVillage sends the call for all the cases at once, and returns when it went out.
// Zero: there is no call of ours to end later. The court then sits with whoever is there.
func (r *Runner) callVillage(read []*session, day *sim.CourtDay) time.Time {
	req := sim.CourtCallRequest{SitsAt: day.Sits, Until: day.Closes}
	var cases []*sim.CourtCase
	for _, s := range read {
		cases = append(cases, s.info.Case)
		for _, v := range s.wanted {
			req.Summoned = append(req.Summoned, v.ID)
		}
	}
	req.Matter = sim.CourtCallMatter(cases)
	res, err := r.w.SendContext(r.ctx, sim.CallToCourt(req, r.time()))
	if err != nil {
		log.Printf("court: the village is not called: %v", err)
		return time.Time{}
	}
	call, _ := res.(sim.CourtCallReport)
	return call.CalledAt
}

// hearInCourt is the second part of a session: the complaint is read aloud, he is told
// who is there, and he rules. If the model fails he gets one more session, from the
// start, with the people still in the room.
func (r *Runner) hearInCourt(s *session, day *sim.CourtDay, first bool) {
	id := s.info.Case.ID
	r.mu.Lock()
	r.lastAttempt[id] = r.time() // without a ruling, the next try is in an hour
	r.mu.Unlock()

	wanted := s.wanted
	s.say(r.ctx, complaintAloud(s.info.Case, first))
	for try := 1; ; try++ {
		ctx, cancel := context.WithTimeout(r.ctx, sessionTimeout)
		s.tools, s.nudge = toolSpecs, nudgeText
		s.tell(r.roomText(ctx, s, wanted, try > 1))
		err := s.converse(ctx, maxRounds-s.rounds)
		cancel()
		if s.ruled {
			r.rest(r.ctx, s.speakUntil.Add(aftermath))
			return
		}
		log.Printf("court: %s: no ruling in court: %v", id, err)
		if try == hearingTries {
			break
		}
		// A ruling that is on record must be finished, never asked for again.
		if r.recordedRulingFinished(r.ctx, id) {
			return
		}
		again := r.newSession(r.ctx, id, day)
		if again == nil {
			// Not pending any more: the ruling was applied, but its answer came too late.
			return
		}
		again.speakUntil = s.speakUntil
		defer again.persistTrailing()
		s = again
	}
	if still := r.newSession(r.ctx, id, day); still == nil {
		return
	}
	s.say(r.ctx, noRulingAloud)
	r.rest(r.ctx, s.speakUntil)
}

// roomText tells him that the court sits and who is there.
func (r *Runner) roomText(ctx context.Context, s *session, wanted []sim.CourtVillager, again bool) string {
	if res, err := r.w.SendContext(ctx, sim.CourtCallStatus(r.time())); err == nil {
		call, _ := res.(sim.CourtCallReport)
		logCall(call)
	}
	ids := make([]sim.ActorID, 0, len(wanted))
	for _, v := range wanted {
		ids = append(ids, v.ID)
	}
	var there sim.CourtAttendance
	if res, err := r.w.SendContext(ctx, sim.CourtAttendanceOf(ids, r.time())); err != nil {
		log.Printf("court: %s: who is in the room: %v", s.info.Case.ID, err)
	} else {
		there, _ = res.(sim.CourtAttendance)
	}
	return renderInRoom(there.Room, wanted, there.Where, again)
}

// logCall writes down who was called and who came. The call itself is gone after the
// court, and this is how a court day is judged afterwards.
func logCall(call sim.CourtCallReport) {
	list := func(in []sim.CourtCallPerson) string {
		out := make([]string, 0, len(in))
		for _, p := range in {
			out = append(out, fmt.Sprintf("%s (%s, %d turns)", p.Name, p.Where, p.Turns))
		}
		return strings.Join(out, ", ")
	}
	log.Printf("court: summoned: %s; invited: %s; in the room: %s", list(call.Summoned), list(call.Invited), list(call.Present))
}

// say speaks lines aloud in the room, each when the one before has been heard. With
// nobody presiding, because the court's time is up or he never came in, nothing is said.
func (s *session) say(ctx context.Context, texts ...string) {
	for _, text := range texts {
		for _, line := range sim.CourtSpeech(text) {
			if !s.r.rest(ctx, s.speakUntil) {
				return
			}
			if _, err := s.r.w.SendContext(ctx, sim.SayInCourt(line, "", s.r.time())); err != nil {
				if !errors.Is(err, sim.ErrCourtNotSitting) {
					log.Printf("court: %s: say: %v", s.info.Case.ID, err)
				}
				return
			}
			s.heard(line)
		}
	}
}

// heard notes how long the room needs for a line that was just said. A player reads it.
func (s *session) heard(line string) {
	d := time.Duration(utf8.RuneCountInString(line)) * 50 * time.Millisecond
	s.speakUntil = s.r.time().Add(min(max(d, 4*time.Second), 75*time.Second))
}

// summon notes whom he wants. They are sent for when the village is called.
func (s *session) summon(ctx context.Context, names []string) string {
	res, err := s.r.w.SendContext(ctx, sim.CourtMaySummon(names))
	if err != nil {
		return refusal(err) + " Nobody is sent for yet; name them all again."
	}
	got, _ := res.(sim.CourtSummons)
	s.named = true
	// A second call in the same answer adds to the first.
	for _, v := range got.People {
		known := false
		for _, w := range s.wanted {
			known = known || w.ID == v.ID
		}
		if !known {
			s.wanted = append(s.wanted, v)
		}
	}
	var b strings.Builder
	b.WriteString("[ok] ")
	if len(got.People) == 0 {
		b.WriteString("Nobody is sent for; the village is invited.")
	} else {
		who := make([]string, 0, len(got.People))
		for _, v := range got.People {
			who = append(who, v.Name)
		}
		b.WriteString("Sent for: " + strings.Join(who, ", ") + ".")
	}
	if len(got.Cannot) > 0 {
		b.WriteString(" " + strings.Join(got.Cannot, ", ") + " cannot be sent for: newcomers read of the court on the notice boards and come if they like.")
	}
	return b.String()
}
