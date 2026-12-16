package court

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// live.go — LLM-1321, a court with people in it. holdCourt goes through one court day
// (sim/court_day.go has its times): he reads each case in private and names the people
// he wants, the village is called, he comes into the Meeting House at noon, hears each
// matter before the people there (hearing.go), and leaves.
//
// Each case is one session from the reading to the close, so what he read is still in
// front of him at noon. Between the two nothing of the session runs: its time limit
// counts only while he is at work, and the wait is in this court's own goroutine, so
// the runner's ticker goes on.
//
// Nothing here is saved. If the engine restarts before noon, the next tick finds the
// day still due and starts it again. After noon it is not due any more, and the cases
// that have no ruling are heard without an audience (Runner.sit).

const (
	// maxReadingRounds bounds the reading. readingTimeout keeps one slow case from
	// holding up the call for the others.
	maxReadingRounds = 16
	readingTimeout   = 5 * time.Minute
	// readingTries is how often a reading is started before the case goes without a
	// live court.
	readingTries = 2
	// entrance is how long the room window takes to walk him from his door to the pulpit.
	entrance = 6 * time.Second
	// aftermath is how long he stays when his last words have been read.
	aftermath = 10 * time.Second
	// partingLimit bounds the wait for the world to let him go.
	partingLimit = 5 * time.Minute
	// lateCheck is how often he looks whether somebody is still on the way.
	lateCheck = 10 * time.Second
	// standingCheck is how often a court that waits looks whether it is still on.
	standingCheck = 30 * time.Second
)

// ErrNotPreparing is returned by CallOff when there is no live court to call off, and
// ErrInRoom when the Magistrate has come in already.
var (
	ErrNotPreparing = errors.New("court: no court in the Meeting House is being prepared")
	ErrInRoom       = errors.New("court: the Magistrate is in the Meeting House already; send him away instead")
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
	r.startCourt(day)
	r.mu.Unlock()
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
	r.startCourt(day)
	r.mu.Unlock()
	return caseIDs(day.Cases), nil
}

func caseIDs(cases []*sim.CourtCase) []sim.CourtCaseID {
	ids := make([]sim.CourtCaseID, 0, len(cases))
	for _, c := range cases {
		ids = append(ids, c.ID)
	}
	return ids
}

// startCourt runs holdCourt in the background. The caller holds r.mu. From here until he
// comes in, the court can be called off: that ends before, the context of everything that
// prepares it.
func (r *Runner) startCourt(day *sim.CourtDay) {
	before, cancel := context.WithCancel(r.ctx)
	r.sitting, r.callOff = true, cancel
	go func() {
		defer func() {
			cancel()
			r.mu.Lock()
			r.sitting, r.inRoom, r.callOff = false, false, nil
			r.mu.Unlock()
		}()
		r.holdCourt(before, day)
	}()
}

// CallOff ends a live court that is being prepared: the reading stops, and those who were
// called hear that it will not sit. The cases stay on the docket and go the ordinary way
// from there. Once he has come in it is refused.
func (r *Runner) CallOff() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.callOff == nil {
		if r.inRoom {
			return ErrInRoom
		}
		return ErrNotPreparing
	}
	log.Printf("court: the court is called off")
	r.callOff()
	r.callOff = nil
	return nil
}

// comeIn is the moment after which the court cannot be called off any more. False: it has
// been, or the engine stops.
func (r *Runner) comeIn(before context.Context) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if before.Err() != nil {
		return false
	}
	r.callOff, r.inRoom = nil, true
	return true
}

// holdCourt holds one court from the reading to the end. Whatever happens, when it
// returns the Magistrate is gone and the call is over.
func (r *Runner) holdCourt(before context.Context, day *sim.CourtDay) {
	log.Printf("court: the Magistrate reads %d matter(s) for the court at %s", len(day.Cases), day.Sits.Format(time.RFC3339))
	var read []*session
	for _, c := range day.Cases {
		s, err := r.readCase(before, c.ID, day)
		if err != nil {
			// He would fail before the people too, so nobody is called for nothing.
			log.Printf("court: the budget of the Magistrate is spent; there is no court in the Meeting House today")
			return
		}
		if s != nil {
			defer s.persistTrailing() // at the end of the court, not of this loop
			read = append(read, s)
		}
	}
	if len(read) == 0 {
		log.Printf("court: nothing is ready for the court; what is pending is heard without an audience")
		return
	}

	if !r.awaitStanding(before, day, day.Calls) {
		return
	}
	var end sim.CourtEnd
	end.CalledAt = r.callVillage(read, day)
	rise := func() {
		if _, err := r.w.SendContext(r.ctx, sim.RiseCourt(end, r.time())); err != nil && r.ctx.Err() == nil {
			log.Printf("court: rise: %v", err)
		}
	}
	// defer runs when the function returns, on every path, also the early ones.
	defer func() {
		rise()
		log.Printf("court: the court is over")
	}()
	if !r.awaitStanding(before, day, day.Sits) || !r.comeIn(before) {
		return
	}

	if res, err := r.w.SendContext(r.ctx, sim.OpenCourt(day.Closes, r.time(), caseIDs(day.Cases)...)); err != nil {
		// The cases are read. They are ruled on all the same, and word goes out.
		log.Printf("court: he cannot come into the Meeting House: %v", err)
	} else {
		room, _ := res.(sim.CourtRoomView)
		end.RoomSince = room.Since
		if !r.rest(r.ctx, r.time().Add(entrance)) || !r.awaitLate(day) {
			return
		}
	}
	var last *session
	for i, s := range read {
		if r.ctx.Err() != nil {
			return
		}
		if i > 0 && day.Closes.Sub(r.time()) < leastTime {
			// Too late to begin another matter before the people. They are let go, and he
			// hears it without them.
			r.partWith(last, noMoreRulingsAloud)
			rise()
		}
		last = s
		if err := r.hearInCourt(s, day, end.RoomSince, i == 0, len(read)-1-i); err != nil {
			// The budget is spent. What is left stays on the docket, and is tried each hour.
			r.mu.Lock()
			for _, rest := range read[i+1:] {
				r.lastAttempt[rest.info.Case.ID] = r.time()
			}
			r.mu.Unlock()
			break
		}
	}
	r.partWith(last, "")
}

// partWith says words, if there are any, and stays until the room has read the last line.
// When his time is up meanwhile, the world has him say so and go by itself
// (endCourtAtLimit), and this waits for that instead of cutting him short.
func (r *Runner) partWith(s *session, words string) {
	if words != "" {
		_ = s.speak(r.ctx, words, "") // with nobody presiding there is nobody to tell
	}
	s.look(r.ctx, nil)
	if s.h.presides && s.quiet(r.ctx) {
		r.rest(r.ctx, r.time().Add(aftermath))
	}
	for until := r.time().Add(partingLimit); r.time().Before(until); {
		room := s.look(r.ctx, nil).Room
		if !room.Closing || !r.rest(r.ctx, r.time().Add(2*time.Second)) {
			return
		}
	}
}

// awaitLate waits for people who are on their way, for as long as the setting says but no
// longer than a third of the court's time. False: the engine stops.
func (r *Runner) awaitLate(day *sim.CourtDay) bool {
	until := r.time().Add(min(day.Pace.LateWait, day.Closes.Sub(day.Sits)/3))
	for {
		res, err := r.w.SendContext(r.ctx, sim.CourtAttendanceOf(nil, r.time()))
		if err != nil {
			return false
		}
		there, _ := res.(sim.CourtAttendance)
		now := r.time()
		if len(there.Coming) == 0 || !there.Room.Presides() || !now.Before(until) {
			return true
		}
		next := now.Add(lateCheck)
		if next.After(until) {
			next = until
		}
		if !r.rest(r.ctx, next) {
			return false
		}
	}
}

// readCase is the first part of a session: he reads the record in private and names the
// people he wants. The error is only for a spent budget, which concerns every case. nil when the case is not for this court: it has a ruling on record,
// the model failed, or the court is called off (before has ended).
func (r *Runner) readCase(before context.Context, id sim.CourtCaseID, day *sim.CourtDay) (*session, error) {
	for try := 1; ; try++ {
		left := day.Sits.Sub(r.time())
		if left <= 0 || before.Err() != nil {
			return nil, nil
		}
		ctx, cancel := context.WithTimeout(before, min(readingTimeout, left))
		if r.recordedRulingFinished(ctx, id) {
			cancel()
			return nil, nil
		}
		s := r.newSession(ctx, id, day)
		if s == nil {
			cancel()
			return nil, nil
		}
		s.reading, s.tools, s.nudge = true, readingTools, readingNudge
		s.tell(readingText)
		err := s.converse(ctx, maxReadingRounds)
		s.reading = false
		cancel()
		// Out of rounds, or nothing but prose: he has read, and names nobody.
		if err == nil || errors.Is(err, errNoAnswer) {
			log.Printf("court: %s: read in %d rounds, wants %d villager(s)", id, s.rounds, len(s.wanted))
			return s, nil
		}
		s.persistTrailing()
		log.Printf("court: %s: reading: %v", id, err)
		if budgetSpent(err) {
			return nil, err
		}
		if try == readingTries || !r.time().Before(day.Calls) || before.Err() != nil {
			return nil, nil
		}
	}
}

// awaitStanding waits until t. It returns false when there will be no court after all:
// the engine stops, or an operator has called it off or switched the live court off.
func (r *Runner) awaitStanding(before context.Context, day *sim.CourtDay, t time.Time) bool {
	for {
		if before.Err() != nil {
			return false
		}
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
		if !r.rest(before, next) {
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
