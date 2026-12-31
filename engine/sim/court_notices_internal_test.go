package sim

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// court_notices_internal_test.go — LLM-706: the magistrates' notices — the
// neutral hearing notice, the short-form ruling per result, the notice window,
// and the order on the board.

func ruleCase(t *testing.T, w *World, id CourtCaseID, r CourtRuling, at time.Time) {
	t.Helper()
	if _, err := ApplyCourtRuling(id, r, at).Fn(w); err != nil {
		t.Fatalf("ApplyCourtRuling: %v", err)
	}
}

func TestCourtNoticeLines_HearingNoticeNamesThePartiesNotTheComplaint(t *testing.T) {
	w, _ := courtWorld()
	fileCase(t, w, "gideon", []string{"Josiah Thorne"}, courtMorning, false)
	lines := CourtNoticeLines(w, courtMorning)
	want := []string{
		"A matter concerning Josiah Thorne goes before the magistrates in Salem Town at noon on 3 October.",
		"Their word will be posted here once given.",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
	if strings.Contains(strings.Join(lines, " "), "ledger") {
		t.Fatalf("the complaint leaked onto the board: %q", lines)
	}
}

// TestCourtHearingNotice_DateIsTheVillageDate — the board and the ticker name
// the sitting's date in the village's calendar, not UTC's. An 11 PM sitting in
// New York falls on the next UTC day, so a UTC date would read a day late.
func TestCourtHearingNotice_DateIsTheVillageDate(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("no tzdata: %v", err)
	}
	w, _ := courtWorld()
	w.Settings.Location = ny
	w.Settings.CourtSittingTime = "23:00"
	// 9 PM on 2 October in New York, 01:00 on 3 October UTC.
	filed := time.Date(2026, 10, 3, 1, 0, 0, 0, time.UTC)
	fileCase(t, w, "gideon", []string{"Josiah Thorne"}, filed, false)
	want := "A matter concerning Josiah Thorne goes before the magistrates in Salem Town at 11 o'clock in the evening on 2 October."

	if lines := CourtNoticeLines(w, filed); len(lines) != 2 || lines[0] != want {
		t.Fatalf("board lines = %q, want first line %q", lines, want)
	}
	docket, _, _ := courtDocketForSnapshot(w, filed)
	ticker := CourtTickerLines(&Snapshot{CourtDocket: docket, CourtSittingTime: w.Settings.CourtSittingTime})
	if len(ticker) != 1 || ticker[0].Text != want {
		t.Fatalf("ticker = %+v, want %q", ticker, want)
	}
}

// TestCourtHearingNotice_FiledAfterTheSittingNamesTomorrow — a matter brought
// after today's sitting is heard the next day, and the notice says so.
func TestCourtHearingNotice_FiledAfterTheSittingNamesTomorrow(t *testing.T) {
	w, _ := courtWorld()
	afternoon := courtMorning.Add(6 * time.Hour)
	fileCase(t, w, "gideon", []string{"Josiah Thorne"}, afternoon, false)
	lines := CourtNoticeLines(w, afternoon)
	if len(lines) != 2 || !strings.HasSuffix(lines[0], " at noon on 4 October.") {
		t.Fatalf("lines = %q, want the sitting on 4 October", lines)
	}
}

func TestCourtNoticeLines_RulingReplacesTheHearingNotice(t *testing.T) {
	w, _ := courtWorld()
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
	noon := courtMorning.Add(3 * time.Hour)
	ruleCase(t, w, c.ID, CourtRuling{Result: CourtResultNoCase, Words: "Josiah Thorne, and you, Constable Marsh: no ledger was ever kept."}, noon)
	lines := CourtNoticeLines(w, noon)
	want := []string{
		"The magistrates in Salem Town have ruled on the matter concerning Josiah Thorne and Lewis Walker.",
		"They found no case. The matter is closed.",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
}

func TestCourtNoticeLines_OutcomePerResult(t *testing.T) {
	cases := []struct {
		name   string
		ruling CourtRuling
		want   string
	}{
		{"found_for", CourtRuling{Result: CourtResultFoundFor, FoundFor: "Lewis Walker", Words: "w"}, "They found for Lewis Walker. The matter is closed."},
		{"pay", CourtRuling{Result: CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker", Amount: 5, Words: "w"}, "They ordered Josiah Thorne to hand Lewis Walker 5 coins. The matter is closed."},
		{"pay_one", CourtRuling{Result: CourtResultPay, Payer: "Josiah Thorne", Payee: "Lewis Walker", Amount: 1, Words: "w"}, "They ordered Josiah Thorne to hand Lewis Walker 1 coin. The matter is closed."},
		{"no_such_charge", CourtRuling{Result: CourtResultNoSuchCharge, Words: "This court hears no charge of witchcraft."}, "They would not hear it. The matter is closed."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, _ := courtWorld()
			c := fileCase(t, w, "gideon", []string{"Josiah Thorne", "Lewis Walker"}, courtMorning, false)
			ruleCase(t, w, c.ID, tc.ruling, courtMorning.Add(3*time.Hour))
			lines := CourtNoticeLines(w, courtMorning.Add(3*time.Hour))
			if len(lines) != 2 || lines[1] != tc.want {
				t.Fatalf("lines = %q, want second line %q", lines, tc.want)
			}
			if strings.Contains(strings.ToLower(strings.Join(lines, " ")), "witch") {
				t.Fatalf("the charge was posted: %q", lines)
			}
		})
	}
}

func TestCourtNoticeLines_RulingStandsThreeDays(t *testing.T) {
	w, _ := courtWorld()
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne"}, courtMorning, false)
	ruled := courtMorning.Add(3 * time.Hour)
	ruleCase(t, w, c.ID, CourtRuling{Result: CourtResultNoCase, Words: "w"}, ruled)
	if got := CourtNoticeLines(w, ruled.AddDate(0, 0, CourtRulingNoticeDays).Add(-time.Minute)); len(got) != 2 {
		t.Fatalf("a minute before the window closes: %q, want the ruling", got)
	}
	if got := CourtNoticeLines(w, ruled.AddDate(0, 0, CourtRulingNoticeDays)); len(got) != 0 {
		t.Fatalf("at the window's end: %q, want nothing", got)
	}
}

// TestCourtTickerLines_RulingRunsOneDay — LLM-1671: the ticker drops a ruling after a
// day, while the boards and the snapshot (which the prompts read) still have it. A
// hearing that waits stays on the ticker.
func TestCourtTickerLines_RulingRunsOneDay(t *testing.T) {
	w, _ := courtWorld()
	c := fileCase(t, w, "gideon", []string{"Josiah Thorne"}, courtMorning, false)
	ruled := courtMorning.Add(3 * time.Hour)
	ruleCase(t, w, c.ID, CourtRuling{Result: CourtResultNoCase, Words: "w"}, ruled)
	waiting := fileCase(t, w, "gideon", []string{"Lewis Walker"}, ruled.Add(time.Hour), false)

	for _, tc := range []struct {
		name string
		at   time.Time
		want []CourtCaseID
	}{
		{"just inside the day", ruled.Add(24*time.Hour - time.Second), []CourtCaseID{waiting.ID, c.ID}},
		{"at the end of the day", ruled.Add(24 * time.Hour), []CourtCaseID{waiting.ID}},
		{"just after the day", ruled.Add(24*time.Hour + time.Second), []CourtCaseID{waiting.ID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := &Snapshot{PublishedAt: tc.at, CourtSittingTime: "12:00"}
			snap.CourtDocket, _, snap.CourtRecentRulings = courtDocketForSnapshot(w, tc.at)
			var got []CourtCaseID
			for _, line := range CourtTickerLines(snap) {
				got = append(got, line.CaseID)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("ticker cases = %v, want %v", got, tc.want)
			}
			if len(snap.CourtRecentRulings) != 1 || snap.CourtRecentRulings[0].Case.ID != c.ID {
				t.Errorf("recent rulings = %+v, want the ruling", snap.CourtRecentRulings)
			}
			if board := strings.Join(CourtNoticeLines(w, tc.at), "\n"); !strings.Contains(board, "ruled on the matter concerning Josiah Thorne") {
				t.Errorf("the boards lost the ruling: %q", board)
			}
		})
	}
}

// TestPostNoticeboardWithPinned_SettlesOnAFrameThatFits — boards whose frames
// cannot show the whole-notice count: the fit re-picks until a frame holds the
// kept lines, and a board with no frame small enough is left untouched.
func TestPostNoticeboardWithPinned_SettlesOnAFrameThatFits(t *testing.T) {
	board := func(caps ...int) *World {
		var states []AssetState
		for i, c := range caps {
			states = append(states, AssetState{ID: AssetStateID(i + 1), State: fmt.Sprintf("cap%d", c),
				Tags: []string{TagNoticeBoard, TagRotatable, fmt.Sprintf("content-capacity-%d", c)}})
		}
		return &World{
			Assets:             map[AssetID]*Asset{"b": {ID: "b", States: states}},
			VillageObjects:     map[VillageObjectID]*VillageObject{"board": {ID: "board", AssetID: "b", CurrentState: fmt.Sprintf("cap%d", caps[len(caps)-1])}},
			NoticeboardContent: map[VillageObjectID]*NoticeboardContent{},
		}
	}
	four := []string{"well 1", "well 2", "court 1", "court 2"}

	// Frames 0 and 3: four lines pick 3, whole notices keep 2, no 2-slip frame,
	// so the next pass keeps none and posts the empty board.
	w := board(0, 3)
	if got := PostNoticeboardWithPinned(w, "board", four, nil, courtMorning); len(got) != 0 {
		t.Fatalf("posted %q, want nothing (no frame shows two lines)", got)
	}
	if got := w.VillageObjects["board"].CurrentState; got != "cap0" {
		t.Errorf("state = %q, want the empty frame", got)
	}

	// Frame 3 only: the kept two lines have no frame at all — leave the board be.
	w = board(3)
	if got := PostNoticeboardWithPinned(w, "board", four, nil, courtMorning); got != nil {
		t.Fatalf("posted %q, want nil", got)
	}
	if got := w.VillageObjects["board"].CurrentState; got != "cap3" {
		t.Errorf("state = %q, want the board untouched", got)
	}
}

func TestCourtNoticeLines_PendingFirstThenRulings(t *testing.T) {
	w, _ := courtWorld()
	old := fileCase(t, w, "gideon", []string{"Lewis Walker"}, courtMorning, false)
	ruleCase(t, w, old.ID, CourtRuling{Result: CourtResultNoCase, Words: "w"}, courtMorning.Add(3*time.Hour))
	fileCase(t, w, "gideon", []string{"Anne Walker"}, courtMorning.Add(5*time.Hour), false)
	lines := CourtNoticeLines(w, courtMorning.Add(6*time.Hour))
	if len(lines) != 4 || !strings.Contains(lines[0], "concerning Anne Walker goes before") || !strings.Contains(lines[2], "ruled on the matter concerning Lewis Walker") {
		t.Fatalf("lines = %q, want Anne's hearing then Lewis's ruling", lines)
	}
}

// ruledOn puts a ruled case straight into the world, so a test can choose its ID and
// its time (FileCourtCase makes the ID itself and allows only so many cases a day).
func ruledOn(w *World, id CourtCaseID, party string, at time.Time) {
	w.CourtCases[id] = &CourtCase{
		ID: id, Status: CourtCaseStatusRuled, Result: CourtResultNoCase,
		FiledAt: at.Add(-3 * time.Hour), RuledAt: at,
		Parties: []CourtParty{{Name: party}},
	}
}

// TestCourtNoticeLines_NewestRulingFirst — LLM-1685: a hearing still comes before every
// ruling, the newest ruling comes next, and two rulings of the same moment stand in the
// order of their IDs. World.CourtCases is a map, which Go walks in a random order, so
// without that tie-break the boards could change from one minute to the next.
func TestCourtNoticeLines_NewestRulingFirst(t *testing.T) {
	w, _ := courtWorld()
	now := courtMorning.Add(48 * time.Hour)
	ruledOn(w, "case-1", "Oldest", now.Add(-40*time.Hour))
	ruledOn(w, "case-3", "Same B", now.Add(-20*time.Hour))
	ruledOn(w, "case-2", "Same A", now.Add(-20*time.Hour))
	ruledOn(w, "case-0", "Newest", now.Add(-time.Hour))
	fileCase(t, w, "gideon", []string{"Anne Walker"}, now, false)

	want := []string{"Anne Walker", "Newest", "Same A", "Same B", "Oldest"}
	for range 20 { // enough walks of the map to catch an order that is only luck
		lines := CourtNoticeLines(w, now)
		if len(lines) != 2*len(want) {
			t.Fatalf("lines = %q, want two for each of %q", lines, want)
		}
		for i, name := range want {
			if !strings.Contains(lines[2*i], "concerning "+name) {
				t.Fatalf("notice %d = %q, want the one concerning %s", i+1, lines[2*i], name)
			}
		}
	}
}

// TestFullBoardKeepsTheNewestRulings — LLM-1685: four rulings on a board of five slips,
// as in the village on 2026-12-31. Two whole notices fit: the two newest.
func TestFullBoardKeepsTheNewestRulings(t *testing.T) {
	w, _ := courtWorld()
	var states []AssetState
	for i, c := range []int{0, 2, 3, 4, 5} { // the frames of the live board
		states = append(states, AssetState{ID: AssetStateID(i + 1), State: fmt.Sprintf("cap%d", c),
			Tags: []string{TagNoticeBoard, TagRotatable, fmt.Sprintf("content-capacity-%d", c)}})
	}
	w.Assets = map[AssetID]*Asset{"b": {ID: "b", States: states}}
	w.VillageObjects = map[VillageObjectID]*VillageObject{"board": {ID: "board", AssetID: "b", CurrentState: "cap0"}}
	w.NoticeboardContent = map[VillageObjectID]*NoticeboardContent{}

	now := courtMorning.Add(72 * time.Hour)
	ruledOn(w, "case-a", "Oldest", now.Add(-69*time.Hour))
	ruledOn(w, "case-b", "Second", now.Add(-45*time.Hour))
	ruledOn(w, "case-c", "Third", now.Add(-21*time.Hour))
	ruledOn(w, "case-d", "Newest", now.Add(-20*time.Hour))

	ruling := func(party string) []string {
		return []string{"The magistrates in Salem Town have ruled on the matter concerning " + party + ".", "They found no case. The matter is closed."}
	}
	// The crier reads out what PostNoticeboardWithPinned returns, so it stands for her part too.
	check := func(want []string) {
		t.Helper()
		posted := PostNoticeboardWithPinned(w, "board", TownNoticeLines(w, now), nil, now)
		if !slices.Equal(posted, want) {
			t.Fatalf("posted = %q, want %q", posted, want)
		}
		if got := w.NoticeboardContent["board"]; got == nil || got.Text != strings.Join(want, "\n") {
			t.Fatalf("board = %+v, want the posted lines", got)
		}
	}
	check(append(ruling("Newest"), ruling("Third")...))

	// A hearing takes the first place, and the one ruling left is still the newest.
	c := fileCase(t, w, "gideon", []string{"Anne Walker"}, now, false)
	hearing := courtHearingNoticeLines(c, w.Settings.CourtSittingTime, courtHeardAt(w, c.FiledAt), false)
	check(append(hearing, ruling("Newest")...))
}
