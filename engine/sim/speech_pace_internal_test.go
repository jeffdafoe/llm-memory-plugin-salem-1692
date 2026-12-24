package sim

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// speech_pace_internal_test.go — LLM-1533. A villager answers another one when the last
// bubble of the line they answer is up. The clock is the test's, and a turn starts when
// EvaluateReactors gives it, as on the live village.

type paceTest struct {
	t       *testing.T
	w       *World
	now     time.Time
	begun   time.Time
	started map[ActorID]time.Duration // when each one's first turn started
	speech  uint64
}

// newPaceTest: villagers in one room, and a player who watches when watched is set.
func newPaceTest(t *testing.T, watched bool, names ...ActorID) *paceTest {
	t.Helper()
	w := NewWorld(Repository{})
	now := time.Date(2026, 12, 24, 23, 0, 0, 0, time.UTC)
	w.tickAdmission = alwaysAdmit{}
	w.Settings.ReactorJitterMin, w.Settings.ReactorJitterMax = time.Second, 4*time.Second
	w.Actors = map[ActorID]*Actor{}
	for _, id := range names {
		w.Actors[id] = &Actor{ID: id, DisplayName: string(id), Kind: KindNPCStateful, State: StateIdle, LLMAgent: string(id)}
	}
	if watched {
		seen := now.Add(time.Hour)
		w.Actors["jeff"] = &Actor{ID: "jeff", DisplayName: "Jeff", Kind: KindPC, LastPCSeenAt: &seen, LastPCActivityAt: &seen}
	}
	return &paceTest{t: t, w: w, now: now, begun: now, started: map[ActorID]time.Duration{}}
}

// says has from say a line of n characters. Everybody in heard is woken by it, and to is
// the one it is said to, if any.
func (p *paceTest) says(from ActorID, n int, to ActorID, heard ...ActorID) {
	p.speech++
	for _, id := range heard {
		p.warrant(id, WarrantMeta{TriggerActorID: from, OccurredAt: p.now, SourceEventID: EventID(p.speech), Reason: NPCSpeechWarrantReason{
			SpeechID: SpeechID(p.speech), Speaker: from, Excerpt: strings.Repeat("a", n), Addressed: id == to,
		}})
	}
}

func (p *paceTest) warrant(id ActorID, m WarrantMeta) {
	p.t.Helper()
	if !tryStampWarrant(p.w, p.w.Actors[id], m, p.now) {
		p.t.Fatalf("%s is not woken", id)
	}
}

// pass moves the clock on as the evaluator does, and notes whose turn starts.
func (p *paceTest) pass(long time.Duration) {
	p.t.Helper()
	for end := p.now.Add(long); p.now.Before(end); {
		p.now = p.now.Add(250 * time.Millisecond)
		if _, err := EvaluateReactors(p.now).Fn(p.w); err != nil {
			p.t.Fatal(err)
		}
		for id, a := range p.w.Actors {
			if _, noted := p.started[id]; a.TickInFlight && !noted {
				p.started[id] = p.now.Sub(p.begun)
			}
		}
	}
}

// want checks that id's turn started when the wait was over: the jitter of 1 to 4 seconds
// after it, and a step or two of the evaluator.
func (p *paceTest) want(id ActorID, wait time.Duration) {
	p.t.Helper()
	got, ok := p.started[id]
	if !ok {
		p.t.Errorf("%s never gets a turn, want one after %v", id, wait)
	} else if got < wait || got > wait+5*time.Second {
		p.t.Errorf("%s: the turn starts after %v, want %v and a moment", id, got, wait)
	}
}

func TestSpeechLastBubble(t *testing.T) {
	for n, want := range map[int]time.Duration{0: 0, 40: 0, 180: 0, 181: 10 * time.Second, 300: 10 * time.Second, 301: 18856 * time.Millisecond, 400: 20 * time.Second, 543: 30 * time.Second, 954: 55424 * time.Millisecond} {
		line := strings.Repeat("é", n)
		if got := speechLastBubbleAfter(line); got != want {
			t.Errorf("%d characters: the last bubble after %v, want %v", n, got, want)
		} else if got > CourtReadingTime(line) {
			t.Errorf("%d characters: the last bubble comes after the line is read", n)
		}
	}
}

func TestVillagerWaitsForTheLine(t *testing.T) {
	t.Run("a short line holds nobody back", func(t *testing.T) {
		p := newPaceTest(t, true, "anne", "john")
		p.says("anne", 150, "john", "john")
		p.pass(20 * time.Second)
		p.want("john", 0)
	})
	t.Run("a long line", func(t *testing.T) {
		p := newPaceTest(t, true, "anne", "john")
		p.says("anne", 543, "john", "john")
		p.pass(time.Minute)
		p.want("john", 30*time.Second)
	})
	t.Run("nobody is watching", func(t *testing.T) {
		p := newPaceTest(t, false, "anne", "john")
		p.says("anne", 543, "john", "john")
		p.pass(20 * time.Second)
		p.want("john", 0)
	})
	t.Run("she goes on, and the bubble shows one line after the other", func(t *testing.T) {
		p := newPaceTest(t, true, "anne", "john")
		p.says("anne", 200, "john", "john") // read after 13.2 s
		p.pass(5 * time.Second)
		p.says("anne", 200, "john", "john")
		p.pass(time.Minute)
		p.want("john", 23200*time.Millisecond)
	})
	t.Run("she never stops, and he gets his turn", func(t *testing.T) {
		p := newPaceTest(t, true, "anne", "john")
		for range 12 {
			p.says("anne", 900, "john", "john")
			p.pass(10 * time.Second)
		}
		p.want("john", maxSpeechWait)
	})
	t.Run("the longest line comes before its wake is stale", func(t *testing.T) {
		p := newPaceTest(t, true, "anne", "john")
		p.w.Settings.MaxWarrantAge = 30 * time.Second
		p.says("anne", 1000, "john", "john")
		p.pass(time.Minute)
		p.want("john", 26*time.Second)
	})
}

// What cannot wait ends the wait, also in the middle of it.
func TestWhatDoesNotWaitForTheLine(t *testing.T) {
	for name, m := range map[string]WarrantMeta{
		"a player's words": {TriggerActorID: "jeff", Reason: PCSpeechWarrantReason{SpeechID: 99, Speaker: "jeff", Excerpt: strings.Repeat("a", 900)}},
		"an operator":      {TriggerActorID: "john", Force: true, Reason: AdminDirectiveWarrantReason{Message: "Go."}},
		"an offer":         {TriggerActorID: "anne", Reason: BasicWarrantReason{K: WarrantKindPayOffer}},
		"a need":           {TriggerActorID: "john", Reason: BasicWarrantReason{K: WarrantKindNeedThreshold}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPaceTest(t, true, "anne", "john")
			p.says("anne", 900, "john", "john")
			p.pass(10 * time.Second)
			if len(p.started) > 0 {
				t.Fatalf("a turn before the line is said: %v", p.started)
			}
			p.warrant("john", m)
			p.pass(20 * time.Second)
			p.want("john", 10*time.Second)
		})
	}
	t.Run("restocking and an idle moment can wait", func(t *testing.T) {
		p := newPaceTest(t, true, "anne", "john")
		p.warrant("john", WarrantMeta{TriggerActorID: "john", Reason: BasicWarrantReason{K: WarrantKindRestock}})
		p.warrant("john", WarrantMeta{TriggerActorID: "john", Reason: BasicWarrantReason{K: WarrantKindIdleBackstop}})
		p.says("anne", 400, "john", "john")
		p.pass(time.Minute)
		p.want("john", 20*time.Second)
	})
}

// A full Tavern, as on the evening of 2026-12-16: Anne tells John a long tale while the
// others greet each other. Each waits only for the line they answer.
func TestFullTavernTalksOnDuringATale(t *testing.T) {
	names := []ActorID{"anne", "john", "joseph", "moses", "josiah", "elizabeth", "gideon", "lewis", "ezekiel", "prudence", "abraham"}
	p := newPaceTest(t, true, names...)
	p.says("anne", 954, "john", "john") // the last bubble after 55 s
	// Short greetings all the while. John hears them too, and none is for him.
	for i := range 20 {
		from, to := names[2+i%8], names[3+i%8]
		if a := p.w.Actors[to]; a.TickInFlight {
			a.TickInFlight = false // the turn before this one is over
		}
		p.says(from, 170, to, to)
		p.says(from, 900, to, "john")
		p.pass(2 * time.Second)
	}
	p.pass(30 * time.Second)
	p.want("john", 55*time.Second)
	for _, id := range names[3:] {
		if got, ok := p.started[id]; !ok || got > 25*time.Second {
			t.Errorf("%s has to wait for a tale that is told to John: %v (%v)", id, got, ok)
		}
	}

	// A line for the whole room wakes everybody, and when it is said they do not all
	// start in the same moment.
	p = newPaceTest(t, true, names...)
	p.says("anne", 400, "", names[1:]...)
	p.pass(time.Minute)
	moments := map[string]bool{}
	for _, id := range names[1:] {
		p.want(id, 20*time.Second)
		moments[fmt.Sprint(p.started[id])] = true
	}
	if len(moments) < 3 {
		t.Errorf("ten people answer in %d moments", len(moments))
	}
}

// A line said to them counts, and not the one of somebody else that woke them first.
func TestVillagerWaitsForTheLineSaidToThem(t *testing.T) {
	p := newPaceTest(t, true, "anne", "joseph", "john")
	p.says("anne", 900, "joseph", "john")
	p.pass(3 * time.Second)
	p.says("joseph", 100, "john", "john")
	p.pass(time.Minute)
	p.want("john", 3*time.Second)
}

// In court the first turn waits until the question has been read, and the time to answer
// begins then.
func TestCourtQuestionIsReadFirst(t *testing.T) {
	long := strings.Repeat("Tell the court what you saw. ", 18) // about 30 seconds
	read := CourtReadingTime(strings.TrimSpace(long))
	for _, to := range []string{"John Ellis", ""} {
		c := newCourtTest(t)
		asked := mustCourt(t, c.w, AskInCourt(CourtAsk{Text: long, To: to}, c.now)).(CourtAsked)
		begun := c.now
		for c.now.Before(begun.Add(read - 2*time.Second)) {
			c.pass(2 * time.Second)
			mustCourt(t, c.w, EvaluateReactors(c.now))
			for id, a := range c.w.Actors {
				if a.TickInFlight || hasCourtQuestionWarrant(a.Warrants) {
					t.Fatalf("%q: %s has the turn after %v, and the question needs %v", to, id, c.now.Sub(begun), read)
				}
			}
		}
		c.pass(4 * time.Second)
		if c.w.courtRoom.Question == nil || c.w.courtRoom.Question.Turn == nil {
			t.Fatalf("%q: nobody has the turn when it has been read", to)
		}
		if to != "" {
			c.pass(CourtVillagerWait - 6*time.Second)
			c.answers("john", "I saw him.")
			c.want(asked, "done: John Ellis answered I saw him.")
		}
	}

	// So has a player, who can also speak before that.
	c := newCourtTest(t)
	c.player("jeff", "Jeff")
	asked := mustCourt(t, c.w, AskInCourt(CourtAsk{Text: long, To: "Jeff"}, c.now)).(CourtAsked)
	c.pass(read + CourtPlayerWait - 4*time.Second)
	if r := over(asked); r != nil {
		t.Fatalf("over too early: %s", outcome(r))
	}
	c.pass(6 * time.Second)
	c.want(asked, "time: Jeff silent")
}

// Ten villagers share one agent, and its rate can make a turn wait for a place. The time
// in which they heard a long line out does not make their wake stale there.
func TestHearingALineOutDoesNotLoseTheTurn(t *testing.T) {
	p := newPaceTest(t, true, "anne", "john")
	p.w.SetAgentRateLimits(map[string]AgentRateLimit{"john": {Cap: 2, Window: time.Minute}})
	full := func() { // others of the same agent take every place
		recordAgentTick(p.w, "john", p.now)
		recordAgentTick(p.w, "john", p.now)
	}
	p.says("anne", 954, "john", "john") // the last bubble after 55 s
	p.pass(50 * time.Second)
	full()
	p.pass(50 * time.Second)
	full()
	p.pass(70 * time.Second)
	p.want("john", 160*time.Second)
}

// The court's time ends before the question has been read: nobody gets the turn, and the
// one who asked is not left waiting.
func TestCourtQuestionCutShortWhileItIsRead(t *testing.T) {
	for _, to := range []string{"John Ellis", ""} {
		c := newCourtTest(t)
		asked := mustCourt(t, c.w, AskInCourt(CourtAsk{Text: strings.Repeat("Speak. ", 60), To: to, Until: c.now.Add(10 * time.Second)}, c.now)).(CourtAsked)
		c.pass(12 * time.Second)
		if r := over(asked); r == nil || r.End != CourtEndTime {
			t.Errorf("%q: %s", to, outcome(r))
		}
		c.nothingLeft()
	}
}
