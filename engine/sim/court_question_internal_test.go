package sim

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// court_question_internal_test.go — LLM-1328. The rows are those of the walk table on
// the ticket. courtTest is a court that sits, with a clock the test moves; a villager's
// turn is played by hand, step by step, as the reactor and the harness do it.

type courtTest struct {
	t    *testing.T
	w    *World
	now  time.Time
	sink *recordingActionLogSink
}

// newCourtTest: the Magistrate is in the Meeting House with Gideon, Elizabeth and John.
func newCourtTest(t *testing.T) *courtTest {
	t.Helper()
	w, sink := courtRoomWorld(t)
	w.tickAdmission = alwaysAdmit{}
	w.Settings.ReactorJitterMin, w.Settings.ReactorJitterMax = time.Millisecond, 2*time.Millisecond
	for _, a := range w.Actors {
		a.LLMAgent = string(a.ID)
	}
	c := &courtTest{t: t, w: w, now: courtNoon, sink: sink}
	mustCourt(t, w, EnterCourt(c.now))
	return c
}

// player puts a player with a live client in the room.
func (c *courtTest) player(id ActorID, name string) *Actor {
	seen := c.now.Add(time.Hour)
	return addCourtActor(c.w, &Actor{ID: id, DisplayName: name, Kind: KindPC, LastPCSeenAt: &seen}, true)
}

// pass moves the clock on in steps of the world's two-second tick.
func (c *courtTest) pass(long time.Duration) {
	c.t.Helper()
	for end := c.now.Add(long); c.now.Before(end); {
		c.now = c.now.Add(min(2*time.Second, end.Sub(c.now)))
		mustCourt(c.t, c.w, EvaluateFamiliarTick(c.now))
	}
}

// ask puts the question, and lets the room read it: nobody has the turn before that.
func (c *courtTest) ask(ask CourtAsk) CourtAsked {
	c.t.Helper()
	asked := mustCourt(c.t, c.w, AskInCourt(ask, c.now)).(CourtAsked)
	if q := c.w.courtRoom.Question; q != nil {
		c.now = q.NextAt
		mustCourt(c.t, c.w, EvaluateFamiliarTick(c.now))
	}
	return asked
}

func (c *courtTest) callOn(name string) CourtAsked {
	c.t.Helper()
	return c.ask(CourtAsk{Text: "What did you see?", To: name})
}

// begin starts the turn that id is waiting for, and reports whether there was one. The
// prompt is not built yet.
func (c *courtTest) begin(id ActorID) bool {
	c.t.Helper()
	c.now = c.now.Add(time.Second) // past the wake's jitter
	mustCourt(c.t, c.w, EvaluateReactors(c.now))
	return c.w.Actors[id].TickInFlight
}

// prompt builds the prompt, and returns the question as it shows it.
func (c *courtTest) prompt(id ActorID) *CourtQuestionSnapshot {
	c.t.Helper()
	claim := mustCourt(c.t, c.w, ClaimTickScope(id, c.w.Actors[id].TickAttemptID)).(TickScopeClaim)
	if claim.Busy {
		c.t.Fatalf("%s: somebody else has the conversation", id)
	}
	return claim.Snapshot.Actors[id].CourtQuestion
}

// turn is begin and prompt.
func (c *courtTest) turn(id ActorID) *CourtQuestionSnapshot {
	c.t.Helper()
	if !c.begin(id) {
		c.t.Fatalf("%s gets no turn", id)
	}
	return c.prompt(id)
}

func (c *courtTest) end(id ActorID, status TickTerminalStatus) {
	c.t.Helper()
	mustCourt(c.t, c.w, CompleteReactorTick(id, c.w.Actors[id].TickAttemptID, TickResult{TerminalStatus: status}, c.now))
}

func (c *courtTest) says(id ActorID, text, to string) {
	c.t.Helper()
	mustCourt(c.t, c.w, SpeakTo(id, text, to, nil, false, c.now))
}

// answers is a whole turn: prompt, one line, end.
func (c *courtTest) answers(id ActorID, text string) {
	c.t.Helper()
	c.turn(id)
	c.says(id, text, "")
	c.end(id, TickStatusSuccess)
}

func (c *courtTest) passes(id ActorID) {
	c.t.Helper()
	c.turn(id)
	c.end(id, TickStatusDone)
}

// over returns the reply, or nil while the question stands.
func over(asked CourtAsked) *CourtReply {
	select {
	case r := <-asked.Reply:
		return &r
	default:
		return nil
	}
}

// outcome writes a reply on one line: why it ended, each person with what came, and who
// was not asked.
func outcome(r *CourtReply) string {
	if r == nil {
		return "stands"
	}
	var parts []string
	for _, a := range r.Answers {
		s := a.Who.Name + " " + string(a.Outcome)
		if len(a.Words) > 0 {
			s += " " + strings.Join(a.Words, " / ")
		}
		parts = append(parts, s)
	}
	out := string(r.End) + ": " + strings.Join(parts, "; ")
	if len(r.NotAsked) > 0 {
		out += " | not asked: " + courtNames(r.NotAsked)
	}
	return out
}

func (c *courtTest) want(asked CourtAsked, want string) {
	c.t.Helper()
	if got := outcome(over(asked)); got != want {
		c.t.Errorf("the question: %s\n want: %s", got, want)
	}
}

// nothingLeft checks that no question stands and nobody waits for a turn to answer one.
func (c *courtTest) nothingLeft() {
	c.t.Helper()
	if c.w.courtRoom != nil && c.w.courtRoom.Question != nil {
		c.t.Error("a question still stands")
	}
	for id, a := range c.w.Actors {
		if hasCourtQuestionWarrant(a.Warrants) {
			c.t.Errorf("%s still has a wake for a question", id)
		}
	}
}

// --- one person is called on ---------------------------------------------

func TestCourtPersonAnswers(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	if asked.To == nil || asked.To.ID != "john" || courtNames(asked.HeardBy) != "Constable Gideon Marsh, Elizabeth Ellis, John Ellis" {
		t.Errorf("asked = %+v", asked)
	}
	if got := warranted(c.w); got != "john" {
		t.Errorf("turns wait for %q, want John alone", got)
	}
	q := c.turn("john")
	if q == nil || q.Text != "What did you see?" || q.ToRoom {
		t.Fatalf("his prompt shows %+v", q)
	}
	if elizabeth := c.w.buildPublishedSnapshot().Actors["elizabeth"]; elizabeth.CourtQuestion != nil {
		t.Error("Elizabeth sees the question as hers")
	}
	c.want(asked, "stands")
	c.says("john", "I saw him take the shovel.", "")
	c.want(asked, "done: John Ellis answered I saw him take the shovel.")
	c.end("john", TickStatusSuccess)
	c.nothingLeft()
	h := c.w.Huddles[c.w.Actors["john"].CurrentHuddleID]
	if last := h.RecentUtterances[len(h.RecentUtterances)-1]; last.Text != "I saw him take the shovel." || len(h.Members) != 4 {
		t.Errorf("the room heard %+v, %d there", last, len(h.Members))
	}
	if got := warranted(c.w); got != "" {
		t.Errorf("turns for %q after the answer, want none", got)
	}
}

func TestCourtPersonPasses(t *testing.T) {
	for _, status := range []TickTerminalStatus{TickStatusDone, TickStatusSuccess} {
		c := newCourtTest(t)
		asked := c.callOn("John Ellis")
		c.turn("john")
		c.end("john", status)
		c.want(asked, "done: John Ellis passed")
		c.nothingLeft()
	}
}

// A lost turn is given once more. Lost twice, or nothing at the limit: nothing came.
func TestCourtTurnLost(t *testing.T) {
	for _, status := range []TickTerminalStatus{TickStatusFailedAfterRender, TickStatusFailedBeforeRender, TickStatusStale, TickStatusUnknown} {
		c := newCourtTest(t)
		asked := c.callOn("John Ellis")
		c.turn("john")
		c.end("john", status)
		c.want(asked, "stands")
		c.now = c.now.Add(10 * time.Second) // past the gap between two turns
		c.answers("john", "I saw him.")
		c.want(asked, "done: John Ellis answered I saw him.")

		asked = c.callOn("John Ellis")
		for range courtTurnTries {
			c.now = c.now.Add(10 * time.Second)
			c.turn("john")
			c.end("john", status)
		}
		c.want(asked, "done: John Ellis silent")
		c.nothingLeft()
	}
}

// A turn that fails before its prompt is built has shown nothing. It puts its wake back.
func TestCourtTurnFailsBeforeItsPrompt(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	john := c.w.Actors["john"]
	wakes := slices.Clone(john.Warrants)
	if !c.begin("john") {
		t.Fatal("no turn")
	}
	mustCourt(t, c.w, CompleteReactorTick("john", john.TickAttemptID, TickResult{TerminalStatus: TickStatusFailedBeforeRender, UnaddressedWarrants: wakes}, c.now))
	c.want(asked, "stands")
	c.now = c.now.Add(10 * time.Second)
	c.answers("john", "I saw him.")
	c.want(asked, "done: John Ellis answered I saw him.")
}

// What the caller gets is theirs: the court keeps its own copy.
func TestCourtReplyIsACopy(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	asked.To.Name = "changed"
	c.answers("john", "I saw him.")
	reply := over(asked)
	reply.To.Name, reply.Answers[0].Who.Name, reply.Answers[0].Words[0] = "changed", "changed", "changed"
	for range 2 {
		kept := mustCourt(t, c.w, CourtTestimony(0, c.now)).(CourtTestimonyView).Reply
		if kept.ID != asked.ID || kept.To.Name != "John Ellis" || outcome(kept) != "done: John Ellis answered I saw him." {
			t.Errorf("the court's copy: %+v", kept)
		}
		kept.To.Name, kept.Answers[0].Words[0] = "changed", "changed"
	}

	// The same while a question stands.
	c.now = c.now.Add(10 * time.Second)
	asked = c.ask(CourtAsk{Text: "Anybody?", Turns: 2})
	c.answers("gideon", "I did.")
	for range 2 {
		standing := mustCourt(t, c.w, CourtTestimony(0, c.now)).(CourtTestimonyView).Standing
		if len(standing.Answers) != 1 || standing.Answers[0].Words[0] != "I did." {
			t.Fatalf("the standing question: %+v", standing)
		}
		standing.Answers[0].Words[0] = "changed"
	}

	// And a new record shows nothing of the case before.
	mustCourt(t, c.w, WithdrawCourtQuestion(asked.ID, c.now))
	mustCourt(t, c.w, ClearCourtTestimony(c.now))
	if view := mustCourt(t, c.w, CourtTestimony(0, c.now)).(CourtTestimonyView); view.Reply != nil || len(view.Lines) != 0 || view.Last == 0 {
		t.Errorf("after the record was cleared: %+v", view)
	}
}

// A player gives the last answer that was needed while a villager has the turn.
func TestCourtPlayerSaysEnough(t *testing.T) {
	for _, tc := range []struct {
		name string
		then func(c *courtTest)
		want string
	}{
		{"his wake still waits", func(c *courtTest) { c.says("jeff", "It was me.", "") },
			"enough: Jefferey answered It was me. | not asked: Constable Gideon Marsh, Elizabeth Ellis, John Ellis"},
		{"his turn has begun, with no prompt yet", func(c *courtTest) {
			c.begin("gideon")
			c.says("jeff", "It was me.", "")
			if q := c.prompt("gideon"); q != nil {
				t.Errorf("he is still asked: %+v", q)
			}
			c.end("gideon", TickStatusDone)
		}, "enough: Jefferey answered It was me. | not asked: Constable Gideon Marsh, Elizabeth Ellis, John Ellis"},
		{"he reads the question", func(c *courtTest) {
			c.turn("gideon")
			c.says("jeff", "It was me.", "")
			c.says("gideon", "I saw him.", "")
			c.end("gideon", TickStatusSuccess)
		}, "enough: Constable Gideon Marsh answered I saw him.; Jefferey answered It was me. | not asked: Elizabeth Ellis, John Ellis"},
		{"he reads the question, and his turn is lost", func(c *courtTest) {
			c.turn("gideon")
			c.says("jeff", "It was me.", "")
			c.end("gideon", TickStatusFailedAfterRender)
		}, "enough: Constable Gideon Marsh silent; Jefferey answered It was me. | not asked: Elizabeth Ellis, John Ellis"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCourtTest(t)
			c.player("jeff", "Jefferey")
			asked := c.ask(CourtAsk{Text: "Who was it?", Enough: 1})
			tc.then(c)
			c.pass(courtPlayerPause)
			c.want(asked, tc.want)
			c.nothingLeft()
		})
	}
}

func TestCourtTurnHung(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	c.turn("john")
	john := c.w.Actors["john"]
	john.TickInFlight, john.TickAttemptID, john.promptScope = false, "", "" // the engine clears a turn that hangs
	// Another turn of his, whose prompt is not built, speaks before the next look.
	john.TickInFlight, john.TickAttemptID = true, "another"
	c.says("john", "Good day to you all.", "")
	c.want(asked, "stands")
	john.TickInFlight, john.TickAttemptID = false, ""
	c.pass(2 * time.Second)
	if got := c.w.courtRoom.Question.Turn.Lost; got != 1 || !hasCourtQuestionWarrant(john.Warrants) {
		t.Errorf("after a hung turn: %d lost, wakes %+v; want one lost and a new wake", got, john.Warrants)
	}
	c.pass(CourtVillagerWait)
	c.want(asked, "time: John Ellis silent")
	c.nothingLeft()
}

// Every try to speak was refused: they wanted to say something, so it is no pass.
func TestCourtTurnOutOfTries(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	c.turn("john")
	c.end("john", TickStatusBudgetForced)
	c.want(asked, "done: John Ellis silent")
	c.nothingLeft()
}

func TestCourtTurnAtTheLimit(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	c.turn("john") // and he thinks, and thinks
	c.pass(CourtVillagerWait - 2*time.Second)
	c.want(asked, "stands")
	c.pass(2 * time.Second)
	c.want(asked, "time: John Ellis silent")
	c.nothingLeft()

	// His words come too late. Everybody hears them, and they are kept as words that
	// nobody asked for, also when the court asks the next person by then.
	next := c.callOn("Elizabeth Ellis")
	c.says("john", "It was him.", "Elizabeth Ellis")
	c.want(next, "stands")
	if l := c.w.courtRoom.Testimony.Lines; l[len(l)-1].Text != "It was him." || l[len(l)-1].Asked {
		t.Errorf("the record ends with %+v", l[len(l)-1])
	}
	c.end("john", TickStatusSuccess)
	c.answers("elizabeth", "I was not there.")
	c.want(next, "done: Elizabeth Ellis answered I was not there.")
}

// The court has only so long left: the question ends then, whoever is asked (LLM-1327).
func TestCourtQuestionCutShort(t *testing.T) {
	c := newCourtTest(t)
	c.player("jeff", "Jeff")
	for _, tc := range []struct{ to, want string }{
		{"John Ellis", "time: John Ellis silent"},
		{"Jeff", "time: Jeff silent"},
		{"", "time: Constable Gideon Marsh silent; Jeff silent | not asked: Elizabeth Ellis, John Ellis"},
	} {
		asked := c.ask(CourtAsk{Text: "Well?", To: tc.to, Until: c.now.Add(CourtReadingTime("Well?") + 20*time.Second)})
		c.pass(18 * time.Second)
		if r := over(asked); r != nil {
			t.Fatalf("%q: over too early: %s", tc.to, outcome(r))
		}
		c.pass(4 * time.Second)
		c.want(asked, tc.want)
		c.nothingLeft()
	}
}

// An operator has opened another court meanwhile.
func TestCourtQuestionForAnotherCourt(t *testing.T) {
	c := newCourtTest(t)
	since := c.w.courtRoom.Since
	if _, err := AskInCourt(CourtAsk{Text: "Well?", To: "John Ellis", Since: since.Add(-time.Minute)}, c.now).Fn(c.w); !errors.Is(err, ErrCourtNotSitting) || c.w.courtRoom.Question != nil {
		t.Errorf("a question for the court before: %v", err)
	}
	c.ask(CourtAsk{Text: "Well?", To: "John Ellis", Since: since})
}

func TestCourtPersonLeaves(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	c.turn("john")
	c.w.Actors["john"].MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("tavern")} // move_to
	c.end("john", TickStatusDone)
	c.want(asked, "done: John Ellis left")
	c.nothingLeft()

	// Gone from the village while it thinks: an operator deletes the villager.
	asked = c.callOn("Elizabeth Ellis")
	c.turn("elizabeth")
	leaveHuddleBeforeRemoval(c.w, c.w.Actors["elizabeth"], c.now)
	setActorInsideStructure(c.w, c.w.Actors["elizabeth"], "")
	delete(c.w.Actors, "elizabeth")
	c.pass(2 * time.Second)
	c.want(asked, "done: Elizabeth Ellis left")

	// Falls asleep before the turn begins.
	asked = c.callOn("Constable Gideon Marsh")
	c.w.Actors["gideon"].State = StateSleeping
	c.pass(2 * time.Second)
	c.want(asked, "done: Constable Gideon Marsh asleep")
	c.nothingLeft()
}

func TestCourtCallOnRefusals(t *testing.T) {
	c := newCourtTest(t)
	addCourtActor(c.w, &Actor{ID: "john2", DisplayName: "John Proctor", Kind: KindNPCShared, LLMAgent: "x"}, true)
	addCourtActor(c.w, &Actor{ID: "hannah", DisplayName: "Hannah Boggs", Kind: KindNPCShared, LLMAgent: "x"}, true).State = StateSleeping
	stale := c.now.Add(-time.Hour)
	addCourtActor(c.w, &Actor{ID: "gone", DisplayName: "Closed Tab", Kind: KindPC, LastPCSeenAt: &stale}, true)
	c.pass(2 * time.Second)
	for _, tc := range []struct {
		name, to, text, want string
	}{
		{"two of one first name", "John", "Speak.", `"John" can be John Ellis or John Proctor; say the whole name`},
		{"not in the room", "Anne Walker", "Speak.", `nobody called "Anne Walker" is in the room`},
		{"asleep in the room", "Hannah", "Speak.", "Hannah Boggs is here, asleep"},
		{"a player whose client is gone", "Closed Tab", "Speak.", `nobody called "Closed Tab" is in the room`},
		{"himself", "Magistrate", "Speak.", `nobody called "Magistrate" is in the room`},
		{"no words", "John Ellis", " ", ErrCourtLineEmpty.Error()},
		{"too many words", "John Ellis", strings.Repeat("a", CourtLineMaxRunes+1), ErrCourtLineTooLong.Error()},
	} {
		_, err := AskInCourt(CourtAsk{Text: tc.text, To: tc.to}, c.now).Fn(c.w)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: %v, want %s", tc.name, err, tc.want)
		}
	}
	if len(c.w.courtRoom.Testimony.Lines) != 0 || c.w.Actors["hannah"].State != StateSleeping {
		t.Error("a refused question was said aloud, or woke somebody")
	}
	// The whole name goes before the first name of another, and a last name is enough.
	asked := c.callOn("Proctor")
	if asked.To.ID != "john2" {
		t.Errorf("asked %+v", asked.To)
	}
	// One question at a time, whoever it is for. The first is unchanged.
	for _, again := range []CourtAsk{{Text: "And you?", To: "John Ellis"}, {Text: "Anybody?"}} {
		if _, err := AskInCourt(again, c.now).Fn(c.w); !errors.Is(err, ErrCourtAsking) {
			t.Errorf("a second question: %v", err)
		}
	}
	if _, err := ClearCourtTestimony(c.now).Fn(c.w); !errors.Is(err, ErrCourtAsking) {
		t.Errorf("a new record while a question stands: %v", err)
	}
	c.answers("john2", "I know nothing of it.")
	c.want(asked, "done: John Proctor answered I know nothing of it.")

	mustCourt(t, c.w, LeaveCourt(c.now))
	for what, cmd := range map[string]Command{"ask": AskInCourt(CourtAsk{Text: "Anybody?"}, c.now), "testimony": CourtTestimony(0, c.now), "clear": ClearCourtTestimony(c.now)} {
		if _, err := cmd.Fn(c.w); !errors.Is(err, ErrCourtNotSitting) {
			t.Errorf("%s with no court: %v", what, err)
		}
	}
}

// Who gets a turn before the court although ordinary talk would give none.
func TestCourtReachesTheBusy(t *testing.T) {
	later := courtNoon.Add(2 * time.Hour)
	for _, tc := range []struct {
		name  string
		busy  func(w *World, a *Actor)
		after func(a *Actor) bool // what stays as it was, or ends
	}{
		{"on a break, which ends", func(_ *World, a *Actor) { a.State, a.BreakUntil = StateResting, &later },
			func(a *Actor) bool { return a.State != StateResting && a.BreakUntil == nil }},
		{"eating, and the meal goes on", func(_ *World, a *Actor) {
			a.SourceActivity = &SourceActivity{Kind: SourceActivityBake, Until: later}
		}, func(a *Actor) bool { return a.SourceActivity != nil }},
		{"hired and at work, and the job goes on", func(w *World, a *Actor) {
			w.Actors["boss"] = &Actor{ID: "boss", DisplayName: "Boss", Kind: KindNPCStateful, WorkStructureID: meetingHouseID}
			a.State, a.LaboringUntil = StateLaboring, &later
			w.LaborLedger = map[LaborID]*LaborOffer{1: {ID: 1, WorkerID: a.ID, EmployerID: "boss", State: LaborStateWorking, WorkingUntil: &later}}
		}, func(a *Actor) bool { return a.State == StateLaboring && a.LaboringUntil != nil }},
		{"in urgent need", func(_ *World, a *Actor) { a.Needs = map[NeedKey]int{"thirst": NeedMax} },
			func(a *Actor) bool { return a.Needs["thirst"] == NeedMax }},
		{"a traveler", func(_ *World, a *Actor) { a.VisitorState = &VisitorState{} },
			func(a *Actor) bool { return a.VisitorState != nil }},
		{"had a turn a moment ago, and the limits are used up", func(w *World, a *Actor) {
			w.Settings.MaxReactorTicksPerActorPerMinute = 1
			w.SetAgentRateLimits(map[string]AgentRateLimit{a.LLMAgent: {Cap: 1, Window: time.Minute}})
			recordReactorTick(a, courtNoon, 1)
			recordAgentTick(w, a.LLMAgent, courtNoon)
		}, func(*Actor) bool { return true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCourtTest(t)
			john := c.w.Actors["john"]
			tc.busy(c.w, john)
			// The twin: an ordinary line to him gives no turn now, so the test proves something.
			if tc.name != "in urgent need" && tc.name != "a traveler" {
				tryStampWarrant(c.w, john, WarrantMeta{TriggerActorID: "elizabeth", Reason: BasicWarrantReason{K: WarrantKindHuddlePeerJoined}}, c.now)
				if c.begin("john") {
					t.Fatal("he gets an ordinary turn; the test proves nothing")
				}
				clearWarrants(c.w)
			}
			asked := c.callOn("John Ellis")
			c.answers("john", "I saw nothing.")
			c.want(asked, "done: John Ellis answered I saw nothing.")
			if !tc.after(john) {
				t.Errorf("after the turn: %+v", john)
			}
		})
	}
}

// A turn that began before the question does not answer it, whatever is said in it.
func TestCourtAsksInTheMiddleOfATurn(t *testing.T) {
	c := newCourtTest(t)
	john := c.w.Actors["john"]
	nudge := func() {
		tryStampWarrant(c.w, john, WarrantMeta{TriggerActorID: "john", Force: true, Reason: BasicWarrantReason{K: WarrantKindAdmin}}, c.now)
	}
	nudge()
	if q := c.turn("john"); q != nil {
		t.Fatalf("a question before there is one: %+v", q)
	}
	asked := c.callOn("John Ellis")
	c.says("john", "Good day, Elizabeth.", "")
	c.end("john", TickStatusSuccess)
	c.want(asked, "stands")
	c.answers("john", "I saw him.")
	c.want(asked, "done: John Ellis answered I saw him.")

	// Begun before the question, but its prompt is built after: it shows the question,
	// so it is the turn to answer, and no second one follows.
	c.now = c.now.Add(10 * time.Second)
	nudge()
	if !c.begin("john") {
		t.Fatal("no turn")
	}
	asked = c.callOn("John Ellis")
	if q := c.prompt("john"); q == nil {
		t.Fatal("the prompt does not show the question")
	}
	c.says("john", "I told you all.", "")
	c.end("john", TickStatusSuccess)
	c.want(asked, "done: John Ellis answered I told you all.")
	c.nothingLeft()
}

// An answer may name whom it likes: it is said to the court, and gives nobody a turn.
func TestCourtAnswerNamesPeople(t *testing.T) {
	c := newCourtTest(t)
	var heard []*Spoke
	c.w.Subscribe(SubscriberFunc(func(w *World, e Event) {
		if s, ok := e.(*Spoke); ok && s.SpeakerID != MagistrateActorID {
			heard = append(heard, s)
			if who := SpeechListeners(w, s); len(who) != 0 {
				t.Errorf("%q gives a turn to %v", s.Text, who)
			}
		}
	}))
	for _, words := range []string{"Anne. I saw Anne by the well.", "Elizabeth, you know it is true!"} {
		asked := c.callOn("John Ellis")
		c.answers("john", words)
		c.want(asked, "done: John Ellis answered "+words)
		if last := heard[len(heard)-1]; last.AddressedID != MagistrateActorID {
			t.Errorf("%q is said to %q, want the Magistrate", words, last.AddressedID)
		}
		c.now = c.now.Add(10 * time.Second)
	}
	// The twin: the same words in an ordinary turn are refused, since Anne is not here.
	if _, err := SpeakTo("john", "Anne. I saw Anne by the well.", "", nil, true, c.now).Fn(c.w); err == nil {
		t.Error("the check on absent names is off; the test proves nothing")
	}
}

// --- the end of the court --------------------------------------------------

func TestCourtEndsInTheMiddle(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(c *courtTest)
	}{
		{"he leaves", func(c *courtTest) { mustCourt(c.t, c.w, LeaveCourt(c.now)) }},
		{"its time is up", func(c *courtTest) {
			c.w.courtRoom.Until = c.now.Add(3 * time.Second)
			c.pass(30 * time.Second) // he says so, and goes
		}},
		{"the runner closes it", func(c *courtTest) {
			mustCourt(c.t, c.w, RiseCourt(CourtEnd{RoomSince: c.w.courtRoom.Since}, c.now))
		}},
		{"he is deleted", func(c *courtTest) {
			leaveHuddleBeforeRemoval(c.w, c.w.Actors[MagistrateActorID], c.now)
			setActorInsideStructure(c.w, c.w.Actors[MagistrateActorID], "")
			delete(c.w.Actors, MagistrateActorID)
			c.pass(2 * time.Second)
		}},
	} {
		for _, when := range []string{"before the turn", "while he thinks"} {
			t.Run(tc.name+", "+when, func(t *testing.T) {
				c := newCourtTest(t)
				asked := c.callOn("John Ellis")
				if when == "while he thinks" {
					c.turn("john")
				}
				tc.end(c)
				c.want(asked, "over: John Ellis silent")
				if c.w.courtRoom != nil {
					t.Fatal("the court still sits")
				}
				c.nothingLeft()
				if when == "while he thinks" {
					// He can still say it to the room. It moves nothing.
					c.says("john", "I saw him.", "")
					c.end("john", TickStatusSuccess)
				}
				c.nothingLeft()
			})
		}
	}
}

// A turn that failed puts its wakes back. When the question is over by then, that wake
// starts no turn.
func TestCourtOldWakeStartsNoTurn(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	if !c.begin("john") {
		t.Fatal("no turn")
	}
	john := c.w.Actors["john"]
	wake := WarrantMeta{TriggerActorID: MagistrateActorID, Force: true, Reason: CourtQuestionWarrantReason{ID: asked.ID, Question: "What did you see?"}}
	mustCourt(t, c.w, WithdrawCourtQuestion(asked.ID, c.now))
	mustCourt(t, c.w, CompleteReactorTick("john", john.TickAttemptID, TickResult{TerminalStatus: TickStatusFailedBeforeRender, UnaddressedWarrants: []WarrantMeta{wake}}, c.now))
	if !hasCourtQuestionWarrant(john.Warrants) {
		t.Fatal("the failed turn did not put its wake back; the test proves nothing")
	}
	c.now = c.now.Add(10 * time.Second)
	if c.begin("john") {
		t.Error("a turn for a question that is over")
	}
	c.nothingLeft()
	// And none in the middle of the next question, which is for somebody else.
	next := c.callOn("Elizabeth Ellis")
	reopenWarrants(c.w, john, []WarrantMeta{wake}, c.now)
	c.answers("elizabeth", "I saw him.")
	if john.TickInFlight {
		t.Error("John has a turn for Elizabeth's question")
	}
	c.want(next, "done: Elizabeth Ellis answered I saw him.")
	// Nor does it stand for the next question to himself.
	reopenWarrants(c.w, john, []WarrantMeta{wake}, c.now)
	again := c.callOn("John Ellis")
	if len(john.Warrants) != 1 || john.Warrants[0].Reason.(CourtQuestionWarrantReason).ID != again.ID {
		t.Errorf("his wakes = %+v, want the one for question %d", john.Warrants, again.ID)
	}
}

func TestCourtConversationEndedByAnOperator(t *testing.T) {
	c := newCourtTest(t)
	asked := c.callOn("John Ellis")
	mustCourt(t, c.w, ConcludeHuddle(c.w.Actors["john"].CurrentHuddleID, c.now))
	clearWarrants(c.w)
	c.pass(2 * time.Second)
	c.answers("john", "I saw him.")
	c.want(asked, "done: John Ellis answered I saw him.")
}

func TestWithdrawCourtQuestion(t *testing.T) {
	c := newCourtTest(t)
	first := c.callOn("John Ellis")
	mustCourt(t, c.w, WithdrawCourtQuestion(first.ID, c.now))
	c.want(first, "withdrawn: John Ellis silent")
	c.nothingLeft()
	second := c.callOn("Elizabeth Ellis")
	mustCourt(t, c.w, WithdrawCourtQuestion(first.ID, c.now))
	c.want(second, "stands")
	mustCourt(t, c.w, LeaveCourt(c.now))
	mustCourt(t, c.w, WithdrawCourtQuestion(second.ID, c.now)) // no court: nothing to do
}

// --- players ---------------------------------------------------------------

func TestCourtPlayerAnswers(t *testing.T) {
	c := newCourtTest(t)
	c.player("jeff", "Jefferey")
	asked := c.callOn("Jefferey")
	if got := warranted(c.w); got != "" {
		t.Errorf("turns for %q, want none: the court waits for the player", got)
	}
	c.pass(time.Minute)
	c.says("jeff", "I saw him", "")
	c.pass(courtPlayerPause - 2*time.Second)
	c.says("jeff", "by the well.", "")
	c.pass(courtPlayerPause - 2*time.Second)
	c.want(asked, "stands")
	c.pass(2 * time.Second)
	c.want(asked, "done: Jefferey answered I saw him / by the well.")
}

func TestCourtPlayerSaysNothing(t *testing.T) {
	c := newCourtTest(t)
	jeff := c.player("jeff", "Jefferey")
	asked := c.callOn("Jefferey")
	c.pass(CourtPlayerWait - 2*time.Second)
	c.want(asked, "stands")
	c.pass(2 * time.Second)
	c.want(asked, "time: Jefferey silent")

	// The client is closed in the middle.
	asked = c.callOn("Jefferey")
	seen := c.now
	jeff.LastPCSeenAt = &seen
	c.pass(DefaultPCPresenceStaleAfter)
	c.want(asked, "stands")
	c.pass(2 * time.Second)
	c.want(asked, "done: Jefferey silent")

	// Walks out.
	live := c.now.Add(time.Hour)
	jeff.LastPCSeenAt = &live
	asked = c.callOn("Jefferey")
	jeff.MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("tavern")}
	c.pass(2 * time.Second)
	c.want(asked, "done: Jefferey left")
}

// What nobody asked for is kept, and gives no turn while a question stands.
func TestCourtPlayerSpeaksUnasked(t *testing.T) {
	c := newCourtTest(t)
	c.player("jeff", "Jefferey")
	c.pass(2 * time.Second)
	var turns []ActorID
	c.w.Subscribe(SubscriberFunc(func(w *World, e Event) {
		if s, ok := e.(*Spoke); ok && s.SpeakerID == "jeff" {
			turns = append(turns, SpeechListeners(w, s)...)
		}
	}))
	asked := c.callOn("John Ellis")
	c.says("jeff", "Elizabeth, tell them!", "Elizabeth Ellis")
	if len(turns) != 0 {
		t.Errorf("a player's line gives a turn to %v while John is asked", turns)
	}
	c.want(asked, "stands")
	c.answers("john", "I saw him.")
	c.want(asked, "done: John Ellis answered I saw him.")
	view := mustCourt(t, c.w, CourtTestimony(0, c.now)).(CourtTestimonyView)
	var got []string
	for _, l := range view.Lines {
		got = append(got, fmt.Sprintf("%d %s %v: %s", l.N, l.Name, l.Asked, l.Text))
	}
	want := []string{"1 Magistrate false: What did you see?", "2 Jefferey false: Elizabeth, tell them!", "3 John Ellis true: I saw him."}
	if !slices.Equal(got, want) || view.Last != 3 || view.Standing != nil || outcome(view.Reply) != "done: John Ellis answered I saw him." {
		t.Errorf("the record: %q, last %d, standing %+v, reply %s", got, view.Last, view.Standing, outcome(view.Reply))
	}
	if view = mustCourt(t, c.w, CourtTestimony(2, c.now)).(CourtTestimonyView); len(view.Lines) != 1 || view.Lines[0].N != 3 {
		t.Errorf("since line 2: %+v", view.Lines)
	}
	// With no question, a line to somebody gives them a turn, as before.
	c.says("jeff", "Elizabeth, tell them!", "Elizabeth Ellis")
	if !slices.Equal(turns, []ActorID{"elizabeth"}) {
		t.Errorf("with no question, turns for %v, want Elizabeth", turns)
	}
}

// --- the room is asked -----------------------------------------------------

func TestCourtAsksTheRoom(t *testing.T) {
	c := newCourtTest(t)
	asked := c.ask(CourtAsk{Text: "Does anybody know more?"})
	if got := warranted(c.w); got != "gideon" || asked.To != nil {
		t.Fatalf("turns wait for %q, want the first alone", got)
	}
	if q := c.turn("gideon"); q == nil || !q.ToRoom {
		t.Errorf("his prompt shows %+v", q)
	}
	c.end("gideon", TickStatusDone)
	// After a pass the next turn comes at once.
	if got := warranted(c.w); got != "elizabeth" {
		t.Fatalf("after a pass turns wait for %q", got)
	}
	answer := "I heard a cart in the night, and it stood by the smithy a long while before it went."
	c.answers("elizabeth", answer)
	// After an answer, when the room could read it.
	if got := warranted(c.w); got != "" {
		t.Errorf("turns for %q before the room has read the answer", got)
	}
	view := mustCourt(t, c.w, CourtTestimony(0, c.now)).(CourtTestimonyView)
	if s := view.Standing; s == nil || s.Turn != nil || courtNames(s.Waiting) != "John Ellis" || len(s.Answers) != 2 {
		t.Errorf("standing = %+v", s)
	}
	c.pass(CourtReadingTime(answer) + time.Second)
	if got := warranted(c.w); got != "john" {
		t.Errorf("then turns for %q, want John", got)
	}
	c.passes("john")
	c.want(asked, "done: Constable Gideon Marsh passed; Elizabeth Ellis answered I heard a cart in the night, and it stood by the smithy a long while before it went.; John Ellis passed")
	c.nothingLeft()
}

// The order, the number of turns, and enough answers.
func TestCourtAsksTheRoomInOrder(t *testing.T) {
	c := newCourtTest(t)
	first := c.callOn("Constable Gideon Marsh")
	c.passes("gideon")
	c.want(first, "done: Constable Gideon Marsh passed")
	c.now = c.now.Add(10 * time.Second)

	// Gideon has had a turn in this hearing, so he is last, and there is none left for him.
	asked := c.ask(CourtAsk{Text: "Anybody?", Turns: 2})
	c.passes("elizabeth")
	c.passes("john")
	c.want(asked, "done: Elizabeth Ellis passed; John Ellis passed | not asked: Constable Gideon Marsh")
	c.now = c.now.Add(10 * time.Second)

	// Now his turn is the longest ago. One answer is enough.
	asked = c.ask(CourtAsk{Text: "Anybody?", Enough: 1})
	c.answers("gideon", "I know who did it.")
	c.want(asked, "enough: Constable Gideon Marsh answered I know who did it. | not asked: Elizabeth Ellis, John Ellis")
	c.nothingLeft()

	// A new record forgets who has had a turn.
	mustCourt(t, c.w, ClearCourtTestimony(c.now))
	c.now = c.now.Add(10 * time.Second)
	asked = c.ask(CourtAsk{Text: "Anybody?", Turns: 1})
	c.passes("gideon")
	c.want(asked, "done: Constable Gideon Marsh passed | not asked: Elizabeth Ellis, John Ellis")
}

func TestCourtAsksTheRoomWhichChanges(t *testing.T) {
	c := newCourtTest(t)
	asked := c.ask(CourtAsk{Text: "Anybody?"})
	c.w.Actors["elizabeth"].MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("tavern")}
	setActorInsideStructure(c.w, c.w.Actors["anne"], meetingHouseID) // comes in after the question
	c.passes("gideon")
	c.passes("john")
	c.want(asked, "done: Constable Gideon Marsh passed; Elizabeth Ellis left; John Ellis passed")
	c.nothingLeft()

	// She comes back. She has not been asked yet, so she is before those who have.
	c.w.Actors["elizabeth"].MoveIntent = nil
	c.pass(10 * time.Second)
	asked = c.ask(CourtAsk{Text: "Anybody?", Turns: 2})
	c.passes("anne")
	c.passes("elizabeth")
	c.want(asked, "done: Anne Walker passed; Elizabeth Ellis passed | not asked: Constable Gideon Marsh, John Ellis")
}

func TestCourtAsksTheRoomTimeIsUp(t *testing.T) {
	c := newCourtTest(t)
	asked := c.ask(CourtAsk{Text: "Anybody?", RoomWait: time.Minute})
	c.turn("gideon") // he hangs for his 45 seconds, and so does she, until the minute is over
	c.pass(50 * time.Second)
	if got := warranted(c.w); got != "elizabeth" {
		t.Errorf("after 50 seconds turns for %q, want Elizabeth", got)
	}
	c.pass(10 * time.Second)
	c.want(asked, "time: Constable Gideon Marsh silent; Elizabeth Ellis silent | not asked: John Ellis")
	c.nothingLeft()
}

func TestCourtAsksAnEmptyRoom(t *testing.T) {
	c := newCourtTest(t)
	for _, id := range []ActorID{"gideon", "elizabeth", "john"} {
		leaveHuddleBeforeRemoval(c.w, c.w.Actors[id], c.now)
		setActorInsideStructure(c.w, c.w.Actors[id], "")
	}
	asked := c.ask(CourtAsk{Text: "Anybody?"})
	c.want(asked, "done: ")
	if l := c.w.courtRoom.Testimony.Lines; len(l) != 1 || l[0].Text != "Anybody?" {
		t.Errorf("the record: %+v", l)
	}
}

// Players may speak all the while, and the court waits a minute for them.
func TestCourtAsksTheRoomWithPlayers(t *testing.T) {
	c := newCourtTest(t)
	c.player("jeff", "Jefferey")
	c.player("wendy", "Wendy")
	asked := c.ask(CourtAsk{Text: "Anybody?"})
	began := c.now
	c.turn("gideon")
	c.says("jeff", "I know something.", "") // in the middle of Gideon's turn
	c.end("gideon", TickStatusDone)
	// Nobody else gets a turn while the player may still be writing.
	if got := warranted(c.w); got != "" {
		t.Errorf("turns for %q while the player speaks", got)
	}
	c.pass(courtPlayerPause + 2*time.Second)
	c.passes("elizabeth")
	c.passes("john")
	c.pass(began.Add(CourtRoomPlayerWait - 2*time.Second).Sub(c.now))
	c.want(asked, "stands")
	c.pass(4 * time.Second)
	c.want(asked, "done: Constable Gideon Marsh passed; Elizabeth Ellis passed; John Ellis passed; Jefferey answered I know something.; Wendy silent")

	// Enough answers end the villagers' turns, not the players' minute.
	asked = c.ask(CourtAsk{Text: "And what of the cart?", Enough: 1})
	c.answers("gideon", "I saw a cart.")
	c.pass(20 * time.Second)
	c.want(asked, "stands")
	if got := warranted(c.w); got != "" {
		t.Errorf("turns for %q when the court has heard enough", got)
	}
	c.says("jeff", "It was mine.", "")
	c.pass(CourtRoomPlayerWait)
	c.want(asked, "enough: Constable Gideon Marsh answered I saw a cart.; Jefferey answered It was mine.; Wendy silent | not asked: Elizabeth Ellis, John Ellis")

	// When every player has spoken or gone, it does not wait for the minute.
	asked = c.ask(CourtAsk{Text: "Anybody else?", Turns: 1})
	c.passes("elizabeth")
	c.says("jeff", "No.", "")
	c.w.Actors["wendy"].MoveIntent = &MoveIntent{Destination: NewStructureEnterDestination("tavern")}
	c.pass(courtPlayerPause)
	c.want(asked, "done: Elizabeth Ellis passed; Jefferey answered No.; Wendy left | not asked: John Ellis, Constable Gideon Marsh")
}

// --- the record --------------------------------------------------------------

func TestCourtTestimonyInThePrompt(t *testing.T) {
	c := newCourtTest(t)
	complaint := "The complaint: " + strings.Repeat("c", 500)
	mustCourt(t, c.w, SayInCourt("The case before this one.", "", c.now))
	mustCourt(t, c.w, ClearCourtTestimony(c.now))
	mustCourt(t, c.w, SayInCourt(complaint, "", c.now))
	for i := range 12 {
		mustCourt(t, c.w, SayInCourt(fmt.Sprintf("Line %d.", i), "", c.now))
	}
	c.callOn("John Ellis")
	q := c.turn("john")
	if len(q.Testimony) != 14 || q.Testimony[0].Text != complaint || q.Testimony[13].Text != "What did you see?" || q.Gap {
		t.Fatalf("%d lines, gap %v; want the whole hearing and nothing of the case before", len(q.Testimony), q.Gap)
	}
	if h := c.w.Huddles[c.w.Actors["john"].CurrentHuddleID]; len(h.RecentUtterances) != MaxRecentUtterancesPerHuddle {
		t.Errorf("the conversation keeps %d lines", len(h.RecentUtterances))
	}
	c.says("john", "I saw him.", "")
	c.end("john", TickStatusSuccess)

	// More than fits: the first line and the newest, with the gap told.
	for i := range 20 {
		mustCourt(t, c.w, SayInCourt(fmt.Sprintf("%02d %s", i, strings.Repeat("x", 900)), "", c.now))
	}
	c.now = c.now.Add(10 * time.Second)
	c.callOn("John Ellis")
	q = c.turn("john")
	size := 0
	for _, l := range q.Testimony {
		size += len(l.Name) + len(l.Text)
	}
	if n := len(q.Testimony); !q.Gap || q.Testimony[0].Text != complaint || q.Testimony[n-1].Text != "What did you see?" || !strings.HasPrefix(q.Testimony[n-2].Text, "19 ") || size > courtTestimonyShownRunes || size < courtTestimonyShownRunes-1000 {
		t.Errorf("%d lines of %d characters, gap %v", n, size, q.Gap)
	}
	// The prompt's copy does not change with the record.
	before := len(q.Testimony)
	mustCourt(t, c.w, SayInCourt("Later.", "", c.now))
	if len(q.Testimony) != before || q.Testimony[before-1].Text != "What did you see?" {
		t.Error("a published snapshot has changed")
	}
}

func TestCourtTestimonyIsBounded(t *testing.T) {
	c := newCourtTest(t)
	for i := range maxCourtTestimonyLines + 10 {
		c.w.courtRoom.Testimony.add(CourtLine{Text: fmt.Sprint(i + 1)})
	}
	l := c.w.courtRoom.Testimony.Lines
	if len(l) != maxCourtTestimonyLines || l[0].N != 1 || l[1].N != 12 || l[len(l)-1].N != maxCourtTestimonyLines+10 {
		t.Errorf("%d lines: %+v, %+v … %+v", len(l), l[0], l[1], l[len(l)-1])
	}
}

// --- the caller waits outside the world --------------------------------------

// runCourt lets the world run by itself, on its own clock, as in the engine.
func runCourt(t *testing.T) (*World, context.CancelFunc) {
	t.Helper()
	c := newCourtTest(t)
	w := NewWorld(Repository{})
	for id, s := range c.w.Structures {
		w.Structures[id] = s
	}
	for id, o := range c.w.VillageObjects {
		w.VillageObjects[id] = o
	}
	for id, a := range c.w.Assets {
		w.Assets[id] = a
	}
	for _, a := range []*Actor{{ID: "john", DisplayName: "John Ellis", Kind: KindNPCStateful, LLMAgent: "john"}} {
		addCourtActor(w, a, true)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.Run(ctx)
	if _, err := w.Send(EnterCourt(time.Now())); err != nil {
		t.Fatal(err)
	}
	return w, cancel
}

func standing(t *testing.T, w *World) bool {
	t.Helper()
	res, err := w.Send(Command{Fn: func(w *World) (any, error) { return w.courtRoom != nil && w.courtRoom.Question != nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	return res.(bool)
}

func TestAskCourtAndWait(t *testing.T) {
	w, stop := runCourt(t)
	type result struct {
		reply CourtReply
		err   error
	}
	ask := func(ctx context.Context) chan result {
		got := make(chan result, 1)
		go func() {
			r, err := AskCourtAndWait(ctx, w, CourtAsk{Text: "What did you see?", To: "John Ellis"}, time.Now)
			got <- result{r, err}
		}()
		for deadline := time.Now().Add(5 * time.Second); !standing(t, w); time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the question does not stand")
			}
		}
		return got
	}
	receive := func(got chan result) result {
		select {
		case r := <-got:
			return r
		case <-time.After(5 * time.Second):
			t.Fatal("the caller still waits")
			return result{}
		}
	}

	// The world goes on while the caller waits, and the answer reaches them.
	got := ask(context.Background())
	if _, err := w.Send(Command{Fn: func(w *World) (any, error) {
		w.courtRoom.Question.NextAt = time.Now() // the question has been read
		tendCourtQuestion(w, time.Now())
		john := w.Actors["john"]
		john.TickInFlight, john.TickAttemptID = true, "t1"
		if _, err := ClaimTickScope("john", "t1").Fn(w); err != nil {
			return nil, err
		}
		if _, err := SpeakTo("john", "I saw him.", "", nil, false, time.Now()).Fn(w); err != nil {
			return nil, err
		}
		return CompleteReactorTick("john", "t1", TickResult{TerminalStatus: TickStatusSuccess}, time.Now()).Fn(w)
	}}); err != nil {
		t.Fatal(err)
	}
	if r := receive(got); r.err != nil || outcome(&r.reply) != "done: John Ellis answered I saw him." {
		t.Errorf("%s (%v)", outcome(&r.reply), r.err)
	}

	// The caller gives up: the question goes with them.
	ctx, giveUp := context.WithCancel(context.Background())
	got = ask(ctx)
	giveUp()
	if r := receive(got); !errors.Is(r.err, context.Canceled) || outcome(&r.reply) != "withdrawn: John Ellis silent" {
		t.Errorf("%s (%v)", outcome(&r.reply), r.err)
	}
	if standing(t, w) {
		t.Error("the question stands although nobody waits for it")
	}

	// A refusal comes back as it is.
	if _, err := AskCourtAndWait(context.Background(), w, CourtAsk{Text: "And you?", To: "Nobody"}, time.Now); !errors.As(err, &ErrCourtAbsent{}) {
		t.Errorf("a question to somebody who is not there: %v", err)
	}

	// The engine stops while the caller waits on a context that hangs on it.
	ctx, giveUp = context.WithCancel(context.Background())
	got = ask(ctx)
	stop()
	giveUp()
	if r := receive(got); !errors.Is(r.err, context.Canceled) {
		t.Errorf("after the engine stopped: %v", r.err)
	}
}

// The room and the Magistrate wait, so the turn goes in the players' queue, past a full
// one of village turns.
func TestCourtQuestionGoesInThePlayersQueue(t *testing.T) {
	c := newCourtTest(t)
	c.callOn("John Ellis")
	if lane := WarrantCycleLane(c.w, c.w.Actors["john"].Warrants); lane != TickLanePlayer {
		t.Errorf("lane = %s", lane)
	}
}

// LLM-1331: the one who has the turn reads their own dealings, and nobody else's.
func TestCourtQuestionShowsTheirDealings(t *testing.T) {
	c := newCourtTest(t)
	own := func(text string) []CourtDealings {
		return []CourtDealings{{Name: "Josiah Thorne", Lines: []string{text}}}
	}
	c.ask(CourtAsk{Text: "Who knows of it?", Dealings: map[ActorID][]CourtDealings{"gideon": own("Gideon's"), "john": own("John's")}})
	got := map[ActorID]string{}
	for range 3 {
		if q := c.w.courtRoom.Question; q == nil || q.Turn == nil {
			t.Fatal("nobody has the turn")
		}
		id := c.w.courtRoom.Question.Turn.Who.ID
		got[id] = ""
		for _, d := range c.turn(id).Dealings {
			got[id] += d.Lines[0]
		}
		c.end(id, TickStatusDone)
	}
	if len(got) != 3 || got["gideon"] != "Gideon's" || got["john"] != "John's" || got["elizabeth"] != "" {
		t.Errorf("they read %v", got)
	}
	// The next question is for no matter, as when an operator asks by hand.
	c.pass(10 * time.Second)
	c.callOn("Gideon Marsh")
	if d := c.turn("gideon").Dealings; len(d) != 0 {
		t.Errorf("the dealings of the question before: %v", d)
	}
}

// The room's time for a line is the speech bubble's (LLM-1341). These are what
// speech_bubble.gd gave English text of these lengths on a desktop screen, each page for
// its own time: the court may be a little short of it, because a line that comes early
// waits in the bubble, but must not fall behind line after line.
func TestCourtReadingTimeFollowsTheBubble(t *testing.T) {
	for chars, bubble := range map[int]float64{80: 5.9, 160: 10, 200: 15, 300: 17.9, 500: 29.3, 800: 45.7, 1000: 56.9} {
		got := CourtReadingTime(strings.Repeat("é", chars)).Seconds()
		if got < bubble-2 || got > bubble+3 {
			t.Errorf("%d characters: %.1f s, the bubble needs %.1f s", chars, got, bubble)
		}
	}
	if got := CourtReadingTime("Aye."); got != 5*time.Second {
		t.Errorf("a word: %v, want the bubble's least time", got)
	}
}
