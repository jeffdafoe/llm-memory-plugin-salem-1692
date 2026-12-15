package sim

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// court_day_internal_test.go — LLM-1321: when a live court is held and for which cases,
// what the village is told about it, the limit, and a ruling given in the room.

// courtDayWorld is courtRoomWorld in UTC, with the live court on and noon at noon.
func courtDayWorld(t *testing.T) (*World, *recordingActionLogSink) {
	t.Helper()
	w, sink := courtRoomWorld(t)
	w.Settings.Location = time.UTC
	w.Settings.CourtSittingTime = "12:00"
	w.Settings.CourtLive = true
	w.CourtCases = map[CourtCaseID]*CourtCase{}
	return w, sink
}

func courtClock(hour, minute int) time.Time {
	return time.Date(2026, 12, 15, hour, minute, 0, 0, time.UTC)
}

func dueDay(t *testing.T, w *World, now time.Time) *CourtDay {
	t.Helper()
	return mustCourt(t, w, CourtDayDue(now)).(*CourtDay)
}

func TestCourtDayDue(t *testing.T) {
	w, _ := courtDayWorld(t)
	if day := dueDay(t, w, courtClock(11, 35)); day != nil {
		t.Fatalf("a court with no case: %+v", day)
	}
	second := fileCase(t, w, "gideon", []string{"John Ellis"}, courtClock(10, 0), true)
	first := fileCase(t, w, "gideon", []string{"Elizabeth Ellis"}, courtClock(9, 0), true)
	fileCase(t, w, "gideon", []string{"Anne Walker"}, courtClock(11, 30), true) // too late for today

	for _, tc := range []struct {
		at   time.Time
		want bool
	}{
		{courtClock(11, 29), false},
		{courtClock(11, 30), true},
		{courtClock(11, 59), true},  // an engine that restarts just before noon
		{courtClock(12, 0), false},  // after the hour they are heard in silence
		{courtClock(12, 30), false}, // and a court that was cut off is not held again
	} {
		if day := dueDay(t, w, tc.at); (day != nil) != tc.want {
			t.Errorf("at %s: due %v, want %v", tc.at.Format("15:04"), day != nil, tc.want)
		}
	}
	day := dueDay(t, w, courtClock(11, 31))
	if !day.Reads.Equal(courtClock(11, 30)) || !day.Calls.Equal(courtClock(11, 40)) || !day.Sits.Equal(courtClock(12, 0)) || !day.Closes.Equal(courtClock(12, 45)) || day.Forced {
		t.Errorf("the day = %+v", day)
	}
	if len(day.Cases) != 2 || day.Cases[0].ID != first.ID || day.Cases[1].ID != second.ID {
		t.Errorf("cases = %+v, want the two brought before 11:30, oldest first", day.Cases)
	}

	w.Settings.CourtLive = false
	if dueDay(t, w, courtClock(11, 31)) != nil {
		t.Error("a live court is due with the setting off")
	}
	w.Settings.CourtLive = true
	delete(w.Structures, meetingHouseID)
	if dueDay(t, w, courtClock(11, 31)) != nil || mustCourt(t, w, CourtIsLive()).(bool) {
		t.Error("a live court is due without a Meeting House")
	}
}

func TestCourtSpans(t *testing.T) {
	m := time.Minute
	for _, tc := range []struct{ reading, call, limit, wantReading, wantCall, wantLimit time.Duration }{
		{0, 0, 0, 30 * m, 20 * m, 45 * m},
		{60 * m, 15 * m, 30 * m, 60 * m, 15 * m, 30 * m},
		{10 * m, 20 * m, 45 * m, 10 * m, 9 * m, 45 * m}, // the call cannot come before the reading
		{m, m, 24 * time.Hour, 2 * m, m, 90 * m},
	} {
		r, c, l := courtSpans(&WorldSettings{CourtReadingLead: tc.reading, CourtCallLead: tc.call, CourtLimit: tc.limit})
		if r != tc.wantReading || c != tc.wantCall || l != tc.wantLimit {
			t.Errorf("spans(%v, %v, %v) = %v, %v, %v", tc.reading, tc.call, tc.limit, r, c, l)
		}
	}
}

// Every text that says when a case is heard agrees with when it is heard, on both sides
// of the moment the docket closes, with the live court on and off.
func TestCourtTextsAgreeWithTheDocket(t *testing.T) {
	for _, tc := range []struct {
		live  bool
		filed time.Time
		today bool
	}{
		{true, courtClock(11, 29), true},
		{true, courtClock(11, 30), false},
		{true, courtClock(11, 45), false},
		{false, courtClock(11, 45), true},
		{false, courtClock(12, 0), false},
	} {
		w, _ := courtDayWorld(t)
		w.Settings.CourtLive = tc.live
		res, err := FileCourtCase("gideon", []string{"John Ellis"}, "the ledger was taken", tc.filed, false).Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		name := tc.filed.Format("15:04")
		filed := res.(CourtFileResult)
		if got := strings.Contains(filed.Message, "today at noon"); got != tc.today {
			t.Errorf("live %v, %s: the constable is told %q", tc.live, name, filed.Message)
		}
		docket, _, _ := courtDocketForSnapshot(w, tc.filed)
		if got := docket[0].Hearing == CourtHearingToday; got != tc.today {
			t.Errorf("live %v, %s: his section says %s", tc.live, name, docket[0].Hearing)
		}
		day := "16 December"
		if tc.today {
			day = "15 December"
		}
		if lines := CourtNoticeLines(w, tc.filed); !strings.Contains(lines[0], day) {
			t.Errorf("live %v, %s: the board says %q", tc.live, name, lines[0])
		}
		// Heard in silence at noon, when no live court has taken it.
		if got := len(mustCourt(t, w, CourtCasesToHear(courtClock(12, 1), false)).([]*CourtCase)) == 1; got != tc.today {
			t.Errorf("live %v, %s: to hear after noon: %v", tc.live, name, got)
		}
		if tc.live {
			if got := dueDay(t, w, courtClock(11, 50)) != nil; got != tc.today {
				t.Errorf("%s: in today's court: %v", name, got)
			}
		}
	}
}

// Where the court sits, in each text the world writes.
func TestLiveCourtTexts(t *testing.T) {
	w, _ := courtDayWorld(t)
	res := mustCourt(t, w, FileCourtCase("gideon", []string{"John Ellis"}, "the ledger was taken", courtClock(9, 0), false)).(CourtFileResult)
	if want := "The matter is put before the Magistrate. He hears it today at noon at the Meeting House, and gives his ruling there."; res.Message != want {
		t.Errorf("filed: %q", res.Message)
	}
	want := []string{
		"The Magistrate comes to the Meeting House at noon on 15 December to hear a matter concerning John Ellis. All are welcome.",
		"His ruling will be posted here once given.",
	}
	if got := CourtNoticeLines(w, courtClock(9, 0)); !slices.Equal(got, want) {
		t.Errorf("the board: %q", got)
	}
	snap := &Snapshot{CourtSittingTime: "12:00", CourtLive: true}
	snap.CourtDocket, _, _ = courtDocketForSnapshot(w, courtClock(9, 0))
	if got := CourtTickerLines(snap); len(got) != 1 || got[0].Text != want[0] {
		t.Errorf("the ticker: %+v", got)
	}

	ruleCase(t, w, res.Case.ID, CourtRuling{Result: CourtResultNoCase, Words: "There is no case."}, courtClock(12, 5))
	want = []string{"The Magistrate has ruled on the matter concerning John Ellis.", "He found no case. The matter is closed."}
	if got := CourtNoticeLines(w, courtClock(12, 6)); !slices.Equal(got, want) {
		t.Errorf("the board after the ruling: %q", got)
	}
	c := w.CourtCases[res.Case.ID]
	for _, text := range []string{
		CourtRulingNarration(c, "john", true), CourtRulingStandingLine(c, "gideon", "15 December", true), strings.Join(want, " "),
	} {
		if strings.Contains(text, "Salem Town") || strings.Contains(strings.ToLower(text), "magistrates") || strings.Contains(text, "before them") {
			t.Errorf("the old court is still in %q", text)
		}
	}
	if got := CourtRulingStandingLine(c, "gideon", "15 December", true); !strings.HasPrefix(got, "On 15 December the Magistrate ruled on the matter you brought before him (") {
		t.Errorf("the standing line: %q", got)
	}
}

func TestCourtCallMatter(t *testing.T) {
	w, _ := courtDayWorld(t)
	a := fileCase(t, w, "gideon", []string{"John Ellis", "Elizabeth Ellis"}, courtClock(9, 0), true)
	b := fileCase(t, w, "gideon", []string{"Anne Walker"}, courtClock(10, 0), true)
	if got, want := CourtCallMatter([]*CourtCase{a}), "a complaint brought by Constable Gideon Marsh, concerning John Ellis and Elizabeth Ellis."; got != want {
		t.Errorf("one: %q", got)
	}
	two := CourtCallMatter([]*CourtCase{a, b})
	if !strings.Contains(two, "John Ellis and Elizabeth Ellis; and a complaint") || !strings.HasSuffix(two, "concerning Anne Walker.") {
		t.Errorf("two: %q", two)
	}
	if strings.Contains(two, "ledger") {
		t.Errorf("the complaint is in the call: %q", two)
	}
	if got := CourtCallMatter([]*CourtCase{a, a, a, a, a}); got != "5 complaints brought before the court." || utf8.RuneCountInString(got) > MaxCourtMatterRunes {
		t.Errorf("too many to name: %q", got)
	}
}

func TestCourtMaySummon(t *testing.T) {
	w, _ := courtDayWorld(t)
	addCourtActor(w, &Actor{ID: "wendy", DisplayName: "Wendy", Kind: KindPC}, false)
	got := mustCourt(t, w, CourtMaySummon([]string{"John Ellis", "Gideon Marsh", "john ellis", "Wendy"})).(CourtSummons)
	if len(got.People) != 2 || got.People[0].ID != "john" || got.People[1].ID != "gideon" || !slices.Equal(got.Cannot, []string{"Wendy"}) {
		t.Errorf("summons = %+v", got)
	}
	var mfe ModelFacingError
	if _, err := CourtMaySummon([]string{"John Ellis", "Goody Nobody"}).Fn(w); !errors.As(err, &mfe) {
		t.Errorf("an unknown name: %v, want a refusal he can correct", err)
	}
}

// The court's own limit: he goes and the call ends on the world's tick, whatever the
// runner is doing, and the people get one turn with the news.
func TestCourtEndsAtItsLimit(t *testing.T) {
	w, _ := courtDayWorld(t)
	closes := courtClock(12, 45)
	mustCourt(t, w, CallToCourt(CourtCallRequest{Matter: "x", Summoned: []ActorID{"john"}, SitsAt: courtClock(12, 0), Until: closes}, courtClock(11, 40)))
	view := mustCourt(t, w, OpenCourt(closes, courtClock(12, 0))).(CourtRoomView)
	if !view.Sitting {
		t.Fatal("he has not come in")
	}
	evaluateFamiliars(w, closes.Add(-time.Second))
	if w.courtRoom == nil || w.courtCall == nil {
		t.Fatal("the court ended before its limit")
	}
	clearWarrants(w)
	evaluateFamiliars(w, closes)
	if w.courtRoom != nil || w.courtCall != nil || w.Actors[MagistrateActorID] != nil {
		t.Fatalf("after the limit: room %v, call %v, the Magistrate %v", w.courtRoom, w.courtCall, w.Actors[MagistrateActorID])
	}
	if got := warranted(w); got != "elizabeth, gideon, john" {
		t.Errorf("told that it is over: %q", got)
	}
	// Nothing left to end: the runner says so too, some time later.
	mustCourt(t, w, RiseCourt(CourtEnd{RoomSince: view.Since, CalledAt: courtClock(11, 40)}, closes.Add(time.Minute)))
}

// The hour can pass between two ticks: whatever comes first then finds the court over.
func TestNothingIsSaidAfterTheLimit(t *testing.T) {
	w, _ := courtDayWorld(t)
	closes := courtClock(12, 45)
	c := fileCase(t, w, "gideon", []string{"John Ellis"}, courtClock(9, 0), true)
	spoken := 0
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if _, ok := e.(*Spoke); ok {
			spoken++
		}
	}))
	mustCourt(t, w, OpenCourt(closes, courtClock(12, 0)))
	if _, err := SayInCourt("The next matter.", "", closes).Fn(w); !errors.Is(err, ErrCourtNotSitting) {
		t.Errorf("a line at the limit: %v", err)
	}
	mustCourt(t, w, OpenCourt(closes, courtClock(12, 1)))
	clearWarrants(w)
	if got := mustCourt(t, w, RuleInCourt(c.ID, CourtRuling{Result: CourtResultNoCase, Words: "There is no case."}, closes)).(CourtRulingApplied); got.Aloud {
		t.Error("a ruling at the limit was said aloud")
	}
	told := 0
	for _, id := range []ActorID{"gideon", "john"} {
		if slices.ContainsFunc(w.Actors[id].Warrants, func(m WarrantMeta) bool { return m.Kind() == WarrantKindCourtRuled }) {
			told++
		}
	}
	if told != 2 || spoken != 0 {
		t.Errorf("%d have the news, %d lines said; want 2 and 0", told, spoken)
	}
	if _, err := OpenCourt(closes, closes).Fn(w); !errors.Is(err, ErrCourtNotSitting) || w.courtRoom != nil {
		t.Errorf("a court that is over before it begins: %v", err)
	}
}

func TestCourtAttendance(t *testing.T) {
	w, _ := courtDayWorld(t)
	at := meetingHouseID
	until := courtClock(20, 0)
	addCourtActor(w, &Actor{ID: "lewis", DisplayName: "Lewis Walker", Kind: KindNPCShared}, false)
	w.Actors["lewis"].State, w.Actors["lewis"].SleepingUntil = StateSleeping, &until
	addCourtActor(w, &Actor{ID: "mary", DisplayName: "Mary Ellis", Kind: KindNPCShared}, false)
	w.Actors["anne"].MoveIntent = &MoveIntent{Destination: MoveDestination{StructureID: &at}}
	mustCourt(t, w, OpenCourt(courtClock(12, 45), courtClock(12, 0)))
	got := mustCourt(t, w, CourtAttendanceOf([]ActorID{"john", "anne", "lewis", "mary", "nobody"}, courtClock(12, 1))).(CourtAttendance)
	// No call stands: where they are does not depend on who called them.
	want := map[ActorID]string{"john": "here", "anne": "coming", "lewis": "asleep", "mary": "away"}
	if !maps.Equal(got.Where, want) || courtNames(got.Room.People) != "Constable Gideon Marsh, Elizabeth Ellis, John Ellis" {
		t.Errorf("attendance = %v, room %q", got.Where, courtNames(got.Room.People))
	}
}

// Brought in by an operator, he has no limit; a court that finds him there gives him one.
func TestOpenCourtTakesOverFromAnOperator(t *testing.T) {
	w, _ := courtDayWorld(t)
	mustCourt(t, w, EnterCourt(courtClock(11, 0)))
	evaluateFamiliars(w, courtClock(20, 0))
	if w.courtRoom == nil {
		t.Fatal("he left by himself")
	}
	mustCourt(t, w, OpenCourt(courtClock(20, 45), courtClock(20, 0)))
	evaluateFamiliars(w, courtClock(20, 45))
	if w.courtRoom != nil {
		t.Error("the court has no limit")
	}
}

// The runner ends its own court, and not what an operator has begun.
func TestRiseCourtEndsOnlyItsOwn(t *testing.T) {
	for _, tc := range []struct {
		name       string
		end        CourtEnd
		room, call bool // what is still there afterwards
	}{
		{"both are its own", CourtEnd{RoomSince: courtClock(12, 0), CalledAt: courtClock(11, 40)}, false, false},
		{"the call is an operator's", CourtEnd{RoomSince: courtClock(12, 0)}, false, true},
		{"it never came to the room", CourtEnd{CalledAt: courtClock(11, 40)}, true, false},
		{"both were begun again, for the same hour", CourtEnd{RoomSince: courtClock(11, 50), CalledAt: courtClock(11, 35)}, true, true},
	} {
		w, _ := courtDayWorld(t)
		mustCourt(t, w, CallToCourt(CourtCallRequest{Matter: "x", SitsAt: courtClock(12, 0), Until: courtClock(13, 0)}, courtClock(11, 40)))
		mustCourt(t, w, OpenCourt(courtClock(12, 45), courtClock(12, 0)))
		mustCourt(t, w, RiseCourt(tc.end, courtClock(12, 5)))
		if (w.courtRoom != nil) != tc.room || (w.courtCall != nil) != tc.call {
			t.Errorf("%s: room %v, call %v", tc.name, w.courtRoom != nil, w.courtCall != nil)
		}
	}
}

// The people come to the building he comes to, also when it is not the one with the
// known id.
func TestCourtSitsWhereTheVillageIsCalled(t *testing.T) {
	w, _ := courtDayWorld(t)
	delete(w.Structures, meetingHouseID)
	placeInteriorShop(w, "new_house")
	w.VillageObjects["new_house"].Tags = []string{TagMeetingHouse}
	call := mustCourt(t, w, CallToCourt(CourtCallRequest{Matter: "x", SitsAt: courtClock(12, 0), Until: courtClock(13, 0)}, courtClock(11, 40))).(CourtCallReport)
	view := mustCourt(t, w, OpenCourt(courtClock(12, 45), courtClock(12, 0))).(CourtRoomView)
	if call.At != "new_house" || view.At != call.At || w.Actors[MagistrateActorID].InsideStructureID != call.At {
		t.Errorf("called to %s, he sits at %s", call.At, view.At)
	}
}

// Those who were there heard the ruling. The absent party gets the news. Everybody it
// concerns keeps the trail entry, the memory row and the closed case.
func TestRuleInCourt(t *testing.T) {
	w, sink := courtDayWorld(t)
	c := fileCase(t, w, "gideon", []string{"John Ellis", "Anne Walker"}, courtClock(9, 0), true)
	mustCourt(t, w, OpenCourt(courtClock(12, 45), courtClock(12, 0)))
	clearWarrants(w)
	sink.rows, w.ActionLog = nil, nil
	var said []string
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if s, ok := e.(*Spoke); ok && s.SpeakerID == MagistrateActorID {
			said = append(said, s.Text)
		}
	}))

	// Not a party: refused, and nothing is said or written.
	if _, err := RuleInCourt(c.ID, CourtRuling{Result: CourtResultFoundFor, FoundFor: "Elizabeth Ellis", Words: "x"}, courtClock(12, 2)).Fn(w); err == nil {
		t.Fatal("a ruling for somebody who is no party stands")
	}
	if len(said) != 0 || len(sink.rows) != 0 || w.CourtCases[c.ID].Status != CourtCaseStatusPending {
		t.Fatalf("a refused ruling: said %q, rows %d, case %s", said, len(sink.rows), w.CourtCases[c.ID].Status)
	}

	const words = "No ledger was ever kept here. There is no case."
	got := mustCourt(t, w, RuleInCourt(c.ID, CourtRuling{Result: CourtResultNoCase, Words: words}, courtClock(12, 3))).(CourtRulingApplied)
	if !slices.Equal(said, []string{words}) || !got.Aloud {
		t.Errorf("said %q, reported %v", said, got.Aloud)
	}
	if got := warranted(w); got != "anne" {
		t.Errorf("woken with the ruling: %q, want only Anne, who was not there", got)
	}
	ruled, trail := map[ActorID]string{}, map[ActorID]bool{}
	for _, r := range sink.rows {
		if r.ActionType == ActionTypeRuled {
			ruled[r.ActorID], _ = r.Payload["text"].(string)
		}
	}
	for _, e := range w.ActionLog {
		if e.ActionType == ActionTypeRuled {
			trail[e.ActorID] = true
		}
	}
	for id, lead := range map[ActorID]string{
		"john":   "At the Meeting House you heard the Magistrate rule on the matter Constable Gideon Marsh brought before him",
		"gideon": "At the Meeting House you heard the Magistrate rule on the matter you brought before him",
		"anne":   "Word has come from the Magistrate on the matter Constable Gideon Marsh brought before him",
	} {
		if !strings.HasPrefix(ruled[id], lead) || !strings.Contains(ruled[id], words) || !trail[id] {
			t.Errorf("%s: memory row %q, trail %v", id, ruled[id], trail[id])
		}
	}
	if len(ruled) != 3 {
		t.Errorf("%d memory rows, want 3: %v", len(ruled), ruled)
	}
	// The standing line says who ruled also with the setting off, as after a test.
	if line := CourtRulingStandingLine(w.CourtCases[c.ID], "john", "15 December", false); !strings.HasPrefix(line, "On 15 December the Magistrate ruled") {
		t.Errorf("the standing line: %q", line)
	}
	if _, err := RuleInCourt(c.ID, CourtRuling{Result: CourtResultNoCase, Words: "Again."}, courtClock(12, 4)).Fn(w); err == nil || len(said) != 1 {
		t.Errorf("ruled twice: %v, said %q", err, said)
	}
}

// After the limit there is no room to speak in: the ruling goes out as news to all.
func TestRuleInCourtAfterTheCourtHasClosed(t *testing.T) {
	w, _ := courtDayWorld(t)
	c := fileCase(t, w, "gideon", []string{"John Ellis"}, courtClock(9, 0), true)
	got := mustCourt(t, w, RuleInCourt(c.ID, CourtRuling{Result: CourtResultNoCase, Words: "There is no case."}, courtClock(12, 50))).(CourtRulingApplied)
	if got.Aloud || got.Case.InPerson {
		t.Error("a ruling aloud in a closed court")
	}
	if got := warranted(w); got != "gideon, john" {
		t.Errorf("woken with the ruling: %q", got)
	}
}

func TestCourtSpeech(t *testing.T) {
	if got := CourtSpeech("  One\nline.  "); !slices.Equal(got, []string{"One line."}) {
		t.Errorf("short: %q", got)
	}
	sentence := strings.Repeat("word ", 79) + "end. " // 400 characters
	got := CourtSpeech(strings.Repeat(sentence, 4))
	if len(got) != 2 || !strings.HasSuffix(got[0], "end.") || strings.Join(got, " ") != strings.TrimSpace(strings.Repeat(sentence, 4)) {
		t.Errorf("four sentences: %d lines, the first ends %q", len(got), got[0][len(got[0])-10:])
	}
	quoted := strings.Repeat("word ", 150) + `he said "no" ` + strings.Repeat("word ", 20) + `and left." ` + strings.Repeat("word ", 100)
	if got := CourtSpeech(quoted); !strings.HasSuffix(got[0], `left."`) {
		t.Errorf("a quoted word is no end of a sentence: the first line ends %q", got[0][len(got[0])-12:])
	}
	for name, text := range map[string]string{"no sentence": strings.Repeat("word ", 300), "one word": strings.Repeat("é", 2500)} {
		lines := CourtSpeech(text)
		for _, l := range lines {
			if n := utf8.RuneCountInString(l); n == 0 || n > CourtLineMaxRunes {
				t.Errorf("%s: a line of %d characters", name, n)
			}
		}
		if strings.ReplaceAll(strings.Join(lines, ""), " ", "") != strings.ReplaceAll(text, " ", "") {
			t.Errorf("%s: words were lost", name)
		}
	}
}
