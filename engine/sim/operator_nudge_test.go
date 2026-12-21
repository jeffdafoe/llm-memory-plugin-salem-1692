package sim

import (
	"strings"
	"testing"
	"time"
)

// operator_nudge_test.go — LLM-1354. A nudge to a sleeper wakes him, and he gets the
// turn it asks for. The turns go through EvaluateReactors and the bedtimes through
// the real sleep sweeps.

// nudgeNight is 23:10: off shift, and past the 22:00 bedtime.
var nudgeNight = time.Date(2026, 12, 16, 23, 10, 0, 0, time.UTC)

func nudgeLodger() *Actor {
	a := lodgerNPC("lewis", nudgeNight.Add(72*time.Hour))
	a.State = StateIdle
	return a
}

func nudgeVillage(people ...*Actor) *World {
	w := courtVillage(people...)
	w.Structures["inn"] = &Structure{ID: "inn", DisplayName: "Inn", Rooms: []*Room{
		{ID: 1, StructureID: "inn", Kind: RoomKindPrivate, Name: "bedroom_1"},
	}}
	return w
}

func mustNudge(t *testing.T, w *World, id ActorID, reason WarrantReason, now time.Time) NudgeResult {
	t.Helper()
	res, err := NudgeActor(id, reason, now).Fn(w)
	if err != nil {
		t.Fatalf("NudgeActor: %v", err)
	}
	return res.(NudgeResult)
}

// sleepSweep runs the wake, heal and bed passes of one sleep tick.
func sleepSweep(t *testing.T, w *World, now time.Time) {
	t.Helper()
	for _, c := range []Command{WakeExpiredNPCSleepers(now), ExpireEndedBreaks(now), HealOrphanedRestStates(), AutoBedAtHomeNPCs(now)} {
		if _, err := c.Fn(w); err != nil {
			t.Fatalf("sleep sweep: %v", err)
		}
	}
}

// turnsOf is the warrants of every turn id starts at now.
func turnsOf(t *testing.T, w *World, id ActorID, now time.Time) [][]WarrantMeta {
	t.Helper()
	var got [][]WarrantMeta
	for _, due := range reactorTurns(t, w, now) {
		if due.ActorID == id {
			got = append(got, due.Warrants)
		}
	}
	return got
}

var (
	bareNudge  = BasicWarrantReason{K: WarrantKindAdmin}
	tavernUrge = AdminDirectiveWarrantReason{Message: "go to the Tavern"}
)

func TestNudgeWakesASleeperForHisTurn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		who    func() *Actor
		reason WarrantReason
	}{
		{"his own bed, no message", func() *Actor { return courtVillager("lewis", "home") }, bareNudge},
		{"his own bed, a message", func() *Actor { return courtVillager("lewis", "home") }, tavernUrge},
		{"a rented room, a message", nudgeLodger, tavernUrge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := tc.who()
			w := nudgeVillage(a)
			sleepSweep(t, w, nudgeNight.Add(-time.Hour))
			if a.SleepingUntil == nil {
				t.Fatal("the sweep did not bed him, so this test shows nothing")
			}
			until := *a.SleepingUntil

			got := mustNudge(t, w, a.ID, tc.reason, nudgeNight)
			if !got.Stamped || !got.WasAsleep || !got.Woken || got.SleepingUntil == nil || !got.SleepingUntil.Equal(until) {
				t.Errorf("result = %+v, want stamped, asleep, woken, until %v", got, until)
			}
			if actorAsleepAt(a, nudgeNight) || a.InsideRoomID != 0 {
				t.Errorf("state %q, until %v, room %d after the nudge, want up", a.State, a.SleepingUntil, a.InsideRoomID)
			}

			// Two sleep ticks pass before a full queue lets the turn start.
			sleepSweep(t, w, nudgeNight.Add(30*time.Second))
			sleepSweep(t, w, nudgeNight.Add(90*time.Second))
			if a.SleepingUntil != nil {
				t.Fatal("put back to bed before his turn")
			}
			turns := turnsOf(t, w, a.ID, nudgeNight.Add(100*time.Second))
			if len(turns) != 1 || len(turns[0]) != 1 || turns[0][0].Reason != tc.reason {
				t.Fatalf("turns = %+v, want one that carries the nudge", turns)
			}

			// He stayed where he was, so the next sleep tick puts him to bed again.
			sleepSweep(t, w, nudgeNight.Add(150*time.Second))
			if a.SleepingUntil == nil {
				t.Error("kept out of bed after his turn")
			}
		})
	}
}

// A turn that never starts must not keep him up all night.
func TestNudgeHoldEndsWithoutATurn(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	executeNPCSleep(w, a, nudgeNight.Add(-time.Hour))
	mustNudge(t, w, a.ID, tavernUrge, nudgeNight)

	sleepSweep(t, w, nudgeNight.Add(10*time.Minute-time.Second))
	if a.SleepingUntil != nil {
		t.Fatal("back to bed inside the hold")
	}
	sleepSweep(t, w, nudgeNight.Add(10*time.Minute))
	if a.SleepingUntil == nil {
		t.Error("still kept up when the hold is over")
	}
}

// A turn that is put back before the prompt is built (another turn has the
// conversation) gives the nudge back, and he is still up for the next one.
func TestNudgeHoldOutlastsATurnPutBack(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	executeNPCSleep(w, a, nudgeNight.Add(-time.Hour))
	mustNudge(t, w, a.ID, tavernUrge, nudgeNight)

	due := nudgeNight.Add(10 * time.Second)
	var started *ReactorTickDue
	w.subscribers = []EventSubscriber{SubscriberFunc(func(_ *World, e Event) {
		if d, ok := e.(*ReactorTickDue); ok {
			started = d
		}
	})}
	if _, err := EvaluateReactors(due).Fn(w); err != nil {
		t.Fatal(err)
	}
	if started == nil || len(started.Warrants) != 1 || started.Warrants[0].Reason != tavernUrge {
		t.Fatalf("turn = %+v, want one with the nudge", started)
	}
	sleepSweep(t, w, due.Add(time.Second))
	if a.SleepingUntil != nil {
		t.Fatal("put to bed in the middle of his turn")
	}
	back := TickResult{TerminalStatus: TickStatusStale, StaleStage: StaleStageScopeBusy, UnaddressedWarrants: started.Warrants}
	if _, err := CompleteReactorTick(a.ID, a.TickAttemptID, back, due.Add(2*time.Second)).Fn(w); err != nil {
		t.Fatal(err)
	}
	sleepSweep(t, w, due.Add(3*time.Second))
	if a.SleepingUntil != nil {
		t.Error("put to bed with the nudge still to be answered")
	}
	turns := turnsOf(t, w, a.ID, due.Add(20*time.Second))
	if len(turns) != 1 || len(turns[0]) != 1 || turns[0][0].Reason != tavernUrge {
		t.Errorf("turns after it = %+v, want one with the nudge", turns)
	}
}

// Nudged while up at bedtime: the sweep would put him to bed before the turn just the
// same.
func TestNudgeHoldsAnAwakeVillagerUp(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	got := mustNudge(t, w, a.ID, tavernUrge, nudgeNight)
	if !got.Stamped || got.WasAsleep || got.Woken || got.SleepingUntil != nil {
		t.Errorf("result = %+v, want stamped and nothing about sleep", got)
	}
	sleepSweep(t, w, nudgeNight.Add(30*time.Second))
	if a.SleepingUntil != nil {
		t.Fatal("put to bed before his turn")
	}
	if n := len(turnsOf(t, w, a.ID, nudgeNight.Add(40*time.Second))); n != 1 {
		t.Errorf("%d turns, want 1", n)
	}
}

// A nudge that he slept through comes along with the one that wakes him.
func TestNudgeWakesHimForOneAlreadyWaiting(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	earlier := AdminDirectiveWarrantReason{Message: "bring the fiddle"}
	tryStampWarrant(w, a, WarrantMeta{Force: true, Reason: earlier}, nudgeNight.Add(-2*time.Hour))
	executeNPCSleep(w, a, nudgeNight.Add(-time.Hour))
	if n := len(turnsOf(t, w, a.ID, nudgeNight.Add(-time.Minute))); n != 0 {
		t.Fatalf("%d turns while asleep, want 0: sleep yields to no waiting warrant", n)
	}

	if got := mustNudge(t, w, a.ID, tavernUrge, nudgeNight); !got.Woken {
		t.Fatalf("result = %+v, want woken", got)
	}
	turns := turnsOf(t, w, a.ID, nudgeNight.Add(5*time.Second))
	if len(turns) != 1 || len(turns[0]) != 2 || turns[0][0].Reason != earlier || turns[0][1].Reason != tavernUrge {
		t.Errorf("turns = %+v, want one with both nudges", turns)
	}
}

// A break is not sleep. The nudge ends it when the turn starts, as before.
func TestNudgeOnABreak(t *testing.T) {
	a := courtVillager("lewis", "store")
	until := nudgeNight.Add(time.Hour)
	a.State, a.BreakUntil = StateResting, &until
	w := nudgeVillage(a)
	if got := mustNudge(t, w, a.ID, bareNudge, nudgeNight); !got.Stamped || got.WasAsleep || got.Woken {
		t.Errorf("result = %+v, want stamped and not asleep", got)
	}
	if a.BreakUntil == nil {
		t.Error("the break is over before the turn")
	}
	if n := len(turnsOf(t, w, a.ID, nudgeNight.Add(5*time.Second))); n != 1 || a.BreakUntil != nil {
		t.Errorf("%d turns, break until %v, want 1 turn and the break over", n, a.BreakUntil)
	}
}

// Whoever takes no turn is not woken for one.
func TestNudgeLeavesOthersAsleep(t *testing.T) {
	for _, tc := range []struct {
		name string
		mark func(*Actor)
	}{
		{"a player", func(a *Actor) { a.Kind = KindPC }},
		{"a decorative", func(a *Actor) { a.Kind = KindDecorative }},
		{"a visitor sent away", func(a *Actor) { a.VisitorState = &VisitorState{DepartCause: VisitorDepartCauseOperator} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := courtVillager("lewis", "home")
			until := nudgeNight.Add(8 * time.Hour)
			a.State, a.SleepingUntil = StateSleeping, &until
			tc.mark(a)
			w := nudgeVillage(a)
			got := mustNudge(t, w, a.ID, tavernUrge, nudgeNight)
			if got.Stamped || got.Woken || !got.WasAsleep || got.SleepingUntil == nil {
				t.Errorf("result = %+v, want asleep, not stamped, not woken", got)
			}
			if a.State != StateSleeping || a.SleepingUntil == nil || len(a.Warrants) != 0 {
				t.Errorf("state %q, until %v, %d warrants, want him left asleep", a.State, a.SleepingUntil, len(a.Warrants))
			}
		})
	}
}

// The Tavern party's urge is the same warrant kind, and keeps nobody out of bed, not
// even right after a nudge that has had its turn.
func TestPartyUrgeHoldsNobodyUp(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	mustNudge(t, w, a.ID, tavernUrge, nudgeNight)
	if n := len(turnsOf(t, w, a.ID, nudgeNight.Add(5*time.Second))); n != 1 {
		t.Fatalf("%d turns, want 1", n)
	}
	pull(w, a, "you would go home", nudgeNight.Add(10*time.Second))
	if !hasOperatorNudgeWarrant(a.Warrants) {
		t.Fatal("the urge was not stamped, so this test shows nothing")
	}
	sleepSweep(t, w, nudgeNight.Add(30*time.Second))
	if a.SleepingUntil == nil {
		t.Error("the party's urge kept him up")
	}
}

func TestNudgeUnknownActor(t *testing.T) {
	if _, err := NudgeActor("nobody", bareNudge, nudgeNight).Fn(nudgeVillage()); err == nil {
		t.Error("no error for an unknown actor")
	}
}

// The news form of the nudge (LLM-1398). The constable's raise of 2026-12-18 is the
// case: news, not an urge.
const wageNews = "Word has come from the selectmen: the town has raised your wage as constable from twelve coins a day to sixteen."

func mustNudgeNews(t *testing.T, w *World, id ActorID, text string, now time.Time) NudgeResult {
	t.Helper()
	res, err := NudgeActorWithNews(id, NewOperatorNewsChange(text), now).Fn(w)
	if err != nil {
		t.Fatalf("NudgeActorWithNews: %v", err)
	}
	return res.(NudgeResult)
}

// newsWarrantKinds is the kinds of the warrants waiting on a, in order.
func newsWarrantKinds(list []WarrantMeta) []WarrantKind {
	var out []WarrantKind
	for _, m := range list {
		out = append(out, m.Kind())
	}
	return out
}

// The news is a change notice, and the warrant is the bare admin force: no urge.
func TestNudgeWithNewsRecordsTheNotice(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	at := nudgeNight.Add(-3 * time.Hour)
	got := mustNudgeNews(t, w, a.ID, wageNews, at)
	if !got.Stamped || !got.News || got.WasAsleep || got.Woken {
		t.Errorf("result = %+v, want stamped and news, nothing about sleep", got)
	}
	if len(a.Notices) != 1 {
		t.Fatalf("%d notices, want 1", len(a.Notices))
	}
	n := a.Notices[0]
	if n.Data.Kind() != NoticeKindOperatorNews || n.Data.Line() != wageNews || n.Asleep || !n.OccurredAt.Equal(at) {
		t.Errorf("notice = %+v, want the news, awake, at %v", n, at)
	}
	var force bool
	for _, m := range a.Warrants {
		if m.Kind() == WarrantKindImpulse {
			t.Errorf("an urge warrant waits beside the news: %+v", m)
		}
		if m.Kind() == WarrantKindAdmin && m.Force {
			force = true
		}
	}
	if !force {
		t.Errorf("warrants %v, want the bare admin force", newsWarrantKinds(a.Warrants))
	}
}

// A sleeper is woken, and his turn carries the force and the notice's own ask. He
// was up when the news came, so the notice is not one he slept through.
func TestNudgeWithNewsWakesASleeper(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	sleepSweep(t, w, nudgeNight.Add(-time.Hour))
	if a.SleepingUntil == nil {
		t.Fatal("the sweep did not bed him, so this test shows nothing")
	}
	got := mustNudgeNews(t, w, a.ID, wageNews, nudgeNight)
	if !got.Stamped || !got.News || !got.WasAsleep || !got.Woken {
		t.Fatalf("result = %+v, want stamped, news, asleep and woken", got)
	}
	if len(a.Notices) != 1 || a.Notices[0].Asleep {
		t.Errorf("notices = %+v, want one, recorded awake", a.Notices)
	}
	sleepSweep(t, w, nudgeNight.Add(30*time.Second))
	if a.SleepingUntil != nil {
		t.Fatal("put back to bed before his turn")
	}
	turns := turnsOf(t, w, a.ID, nudgeNight.Add(40*time.Second))
	if len(turns) != 1 {
		t.Fatalf("turns = %+v, want one", turns)
	}
	kinds := newsWarrantKinds(turns[0])
	if len(kinds) != 2 || kinds[0] != WarrantKindAdmin || kinds[1] != WarrantKindChangeNotice {
		t.Errorf("the turn carries %v, want [admin change_notice]", kinds)
	}
}

// startTurn starts a's turn at now through EvaluateReactors and returns it, with
// a's turn still in flight so CompleteReactorTick can finish it.
func startTurn(t *testing.T, w *World, a *Actor, now time.Time) *ReactorTickDue {
	t.Helper()
	var started *ReactorTickDue
	w.subscribers = []EventSubscriber{SubscriberFunc(func(_ *World, e Event) {
		if d, ok := e.(*ReactorTickDue); ok && d.ActorID == a.ID {
			started = d
		}
	})}
	if a.WarrantDueAt != nil {
		due := now
		a.WarrantDueAt = &due
	}
	if _, err := EvaluateReactors(now).Fn(w); err != nil {
		t.Fatal(err)
	}
	if started == nil {
		t.Fatalf("no turn at %v; warrants %v", now, newsWarrantKinds(a.Warrants))
	}
	return started
}

// An answered turn that showed the news clears it; a turn that failed after its
// prompt does not, and the notice asks for the next turn.
func TestNudgeWithNewsClearedByAnAnsweredTurn(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	at := nudgeNight.Add(-3 * time.Hour)
	mustNudgeNews(t, w, a.ID, wageNews, at)
	id := a.Notices[0].ID

	startTurn(t, w, a, at.Add(10*time.Second))
	failed := TickResult{TerminalStatus: TickStatusFailedAfterRender, ShownNotices: []NoticeID{id}}
	if _, err := CompleteReactorTick(a.ID, a.TickAttemptID, failed, at.Add(20*time.Second)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if len(a.Notices) != 1 {
		t.Fatalf("a failed turn cleared the news: %+v", a.Notices)
	}

	turn := startTurn(t, w, a, at.Add(time.Minute))
	if kinds := newsWarrantKinds(turn.Warrants); len(kinds) != 1 || kinds[0] != WarrantKindChangeNotice {
		t.Errorf("the next turn carries %v, want the notice's own ask", kinds)
	}
	done := TickResult{TerminalStatus: TickStatusDone, ShownNotices: []NoticeID{id}}
	if _, err := CompleteReactorTick(a.ID, a.TickAttemptID, done, at.Add(70*time.Second)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if len(a.Notices) != 0 || len(a.Warrants) != 0 {
		t.Errorf("after the answered turn: notices %+v, warrants %v, want none", a.Notices, newsWarrantKinds(a.Warrants))
	}
}

// Whoever the funnel declines gets no notice either, and stays asleep.
func TestNudgeWithNewsDeclined(t *testing.T) {
	for _, tc := range []struct {
		name string
		mark func(*Actor)
	}{
		{"a player", func(a *Actor) { a.Kind = KindPC }},
		{"a decorative", func(a *Actor) { a.Kind = KindDecorative }},
		{"a visitor sent away", func(a *Actor) { a.VisitorState = &VisitorState{DepartCause: VisitorDepartCauseOperator} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := courtVillager("lewis", "home")
			until := nudgeNight.Add(8 * time.Hour)
			a.State, a.SleepingUntil = StateSleeping, &until
			tc.mark(a)
			w := nudgeVillage(a)
			got := mustNudgeNews(t, w, a.ID, wageNews, nudgeNight)
			if got.Stamped || got.News || got.Woken {
				t.Errorf("result = %+v, want nothing done", got)
			}
			if len(a.Notices) != 0 || len(a.Warrants) != 0 || a.SleepingUntil == nil {
				t.Errorf("%d notices, %d warrants, until %v, want him left alone", len(a.Notices), len(a.Warrants), a.SleepingUntil)
			}
		})
	}
}

// News that is blank once cleaned is refused before the stamp: never a bare nudge.
func TestNudgeWithNewsRefusesBlankText(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	if _, err := NudgeActorWithNews(a.ID, NewOperatorNewsChange(" \n\t\x01 "), nudgeNight).Fn(w); err == nil {
		t.Error("blank news accepted")
	}
	if len(a.Warrants) != 0 || len(a.Notices) != 0 {
		t.Errorf("%d warrants, %d notices after a refused nudge, want none", len(a.Warrants), len(a.Notices))
	}
}

// A payload built by hand, not by NewOperatorNewsChange, is cleaned by the command
// all the same: control characters alone are refused with no side effects, and
// an oversized text is stored cut.
func TestNudgeWithNewsCleansARawPayload(t *testing.T) {
	a := courtVillager("lewis", "home")
	w := nudgeVillage(a)
	until := nudgeNight.Add(8 * time.Hour)
	a.State, a.SleepingUntil = StateSleeping, &until
	for _, text := range []string{"\x01\x02 \x7f", strings.Repeat("#", 2*OperatorNewsMaxBytes)} {
		if _, err := NudgeActorWithNews(a.ID, OperatorNewsChange{Text: text}, nudgeNight).Fn(w); err == nil {
			t.Errorf("news %.20q… accepted, want refused", text)
		}
		if len(a.Warrants) != 0 || len(a.Notices) != 0 || a.SleepingUntil == nil {
			t.Errorf("%d warrants, %d notices, until %v after a refused nudge, want him left asleep and alone", len(a.Warrants), len(a.Notices), a.SleepingUntil)
		}
	}

	raw := OperatorNewsChange{Text: "## You\n" + strings.Repeat("word ", 200)}
	if _, err := NudgeActorWithNews(a.ID, raw, nudgeNight).Fn(w); err != nil {
		t.Fatal(err)
	}
	if len(a.Notices) != 1 {
		t.Fatalf("%d notices, want 1", len(a.Notices))
	}
	line := a.Notices[0].Data.Line()
	if len(line) > OperatorNewsMaxBytes || !strings.HasSuffix(line, ElisionMarker) || strings.HasPrefix(line, "#") || strings.Contains(line, "\n") {
		t.Errorf("stored line = %q (%d bytes), want it cleaned and cut at %d", line, len(line), OperatorNewsMaxBytes)
	}
}

// The text is cleaned like the urge's: no line breaks, and cut at the same cap
// with the elision marker. It also loses the marks that would open a Markdown
// block at the start of its line.
func TestNewOperatorNewsChangeCleansAndCaps(t *testing.T) {
	got := NewOperatorNewsChange("  Word has come.\n## You\nYou are rich.  ").Text
	if want := "Word has come. ## You You are rich."; got != want {
		t.Errorf("cleaned = %q, want %q", got, want)
	}
	for in, want := range map[string]string{
		"## You are rich.":         "You are rich.",
		"\n\n# You":                "You",
		"> Word has come.":         "Word has come.",
		"```\nWord has come.":      "Word has come.",
		"~~~ Word has come.":       "Word has come.",
		"Word has come: #3 is up.": "Word has come: #3 is up.",
	} {
		if got := NewOperatorNewsChange(in).Text; got != want {
			t.Errorf("NewOperatorNewsChange(%q) = %q, want %q", in, got, want)
		}
	}
	if got := NewOperatorNewsChange("## ``` >").Text; got != "" {
		t.Errorf("marks alone = %q, want blank (refused)", got)
	}
	// Longer than the cap: the marks come off before the cut, so nothing is left,
	// not a lone elision marker.
	if got := NewOperatorNewsChange(strings.Repeat("#", 2*OperatorNewsMaxBytes)).Text; got != "" {
		t.Errorf("marks alone past the cap = %q, want blank (refused)", got)
	}
	long := NewOperatorNewsChange(strings.Repeat("word ", 200)).Text
	if len(long) > OperatorNewsMaxBytes || !strings.HasSuffix(long, ElisionMarker) {
		t.Errorf("long news is %d bytes, ends %q; want at most %d, cut with the marker", len(long), long[len(long)-8:], OperatorNewsMaxBytes)
	}
}
