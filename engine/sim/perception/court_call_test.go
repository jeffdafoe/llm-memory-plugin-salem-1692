package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// court_call_test.go — LLM-1322, the call to court in the prompt.

const courtHouseID = sim.StructureID("meeting_house")

// withCourtClock gives a fixture that has no publish time or no buildings what the
// call needs.
func withCourtClock(snap *sim.Snapshot) {
	if snap.PublishedAt.IsZero() {
		snap.PublishedAt = time.Date(2026, 12, 16, 16, 40, 0, 0, time.UTC)
	}
	if snap.Structures == nil {
		snap.Structures = map[sim.StructureID]*sim.Structure{}
	}
}

// withCourtCall puts a call on the scenario's subject, for noon with the clock at
// 11:40, or ten past noon when the court sits already.
func withCourtCall(snap *sim.Snapshot, id sim.ActorID, c sim.CourtCallSnapshot, sitting bool) {
	withCourtClock(snap)
	c.At, c.SitsMinute = courtHouseID, 720
	c.Matter = "Anne Walker says that Josiah Thorne sold her a paper of bent pins, and will not give the coins back."
	c.SitsAt = snap.PublishedAt.Add(20 * time.Minute)
	if sitting {
		c.SitsAt = snap.PublishedAt.Add(-10 * time.Minute)
	}
	// No rooms: plainStructure's all have the same id, and a lodger would be looked
	// for in this one.
	snap.Structures[courtHouseID] = &sim.Structure{ID: courtHouseID, DisplayName: "Meeting House"}
	snap.Actors[id].CourtCall = &c
}

// keeperCalled is Josiah at his store at 11:40, out of ale with the only seller
// elsewhere: the post says "stay" or "go and fetch it", and the call says "come".
func keeperCalled(c sim.CourtCallSnapshot) func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		snap, id, _ := keeperAloneAtPostOnShift()
		now := 700
		snap.LocalMinuteOfDay = &now
		withCourtCall(snap, id, c, false)
		return snap, id, []sim.WarrantMeta{{TriggerActorID: id, Reason: sim.CourtCallWarrantReason{Summoned: c.Summoned}}}
	}
}

func handCalled(c sim.CourtCallSnapshot) func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		snap, id, _ := laboringWorkerAtPostEmployerPresent()
		withCourtCall(snap, id, c, false)
		return snap, id, []sim.WarrantMeta{{TriggerActorID: id, Reason: sim.CourtCallWarrantReason{Summoned: c.Summoned}}}
	}
}

// withFloorSetting is a scenario in a village where the Magistrate may open the floor after
// his last ruling (the setting court_floor, LLM-1329).
func withFloorSetting(build func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta)) func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		snap, id, warrants := build()
		snap.CourtFloor = true
		return snap, id, warrants
	}
}

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "keeper_summoned_to_court",
			summary: "LLM-1322: Josiah Thorne at his store at 11:40, summoned by the Magistrate for noon. The section names the " +
				"Meeting House with its id and the matter; no line keeps him at his post.",
			build: keeperCalled(sim.CourtCallSnapshot{Summoned: true}),
		},
		perceptionScenario{
			name: "keeper_invited_to_court",
			summary: "LLM-1322: the same keeper, only invited. The gentler section stands beside 'stay and look after your " +
				"work', and he weighs the two.",
			build: keeperCalled(sim.CourtCallSnapshot{}),
		},
		perceptionScenario{
			name: "keeper_summoned_to_a_court_with_a_floor",
			summary: "LLM-1510: the summoned keeper, with court_floor on. After the matter he reads that the Magistrate may hear " +
				"people with a matter of their own when he has ruled. The scenarios without 'floor' have the setting off.",
			build: withFloorSetting(keeperCalled(sim.CourtCallSnapshot{Summoned: true})),
		},
		perceptionScenario{
			name:    "keeper_invited_to_a_court_with_a_floor",
			summary: "LLM-1510: the invited keeper, with court_floor on. The same sentence, and he still may go on with his own day.",
			build:   withFloorSetting(keeperCalled(sim.CourtCallSnapshot{})),
		},
		perceptionScenario{
			name: "hired_hand_summoned_to_court",
			summary: "LLM-1322: Silence Walker on a job at the Tavern, summoned. Her line says that the job runs on and still " +
				"pays, in place of 'stay with it'.",
			build: handCalled(sim.CourtCallSnapshot{Summoned: true}),
		},
		perceptionScenario{
			name: "keeper_let_go_after_the_court",
			summary: "LLM-1332: the court is over and the talk after it too. Josiah is on shift and his store stands empty. His " +
				"duty is back in the prompt, and the section says that a goodbye alone takes him nowhere: in the first live " +
				"court he said one and then stood there for eight minutes.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, id, _ := keeperCalled(sim.CourtCallSnapshot{Here: true, Over: true, Free: true})()
				snap.Actors[id].InsideStructureID = courtHouseID
				return snap, id, []sim.WarrantMeta{{TriggerActorID: id, Reason: sim.CourtCallWarrantReason{Over: true, Sat: true, Free: true}}}
			},
		},
		perceptionScenario{
			name: "keeper_waiting_in_the_meeting_house",
			summary: "LLM-1322: the summoned keeper has come, and the court sits in a while. On shift and away from his post, he " +
				"is told that nothing calls him away, and nothing does.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, id, _ := keeperCalled(sim.CourtCallSnapshot{Summoned: true, Here: true})()
				snap.Actors[id].InsideStructureID = courtHouseID
				return snap, id, []sim.WarrantMeta{{TriggerActorID: id, Reason: sim.ArrivalWarrantReason{AtStructureID: courtHouseID}, SourceEventID: 1}}
			},
		},
	)
}

// courtSteers are the lines that send somebody elsewhere or hold them where they
// are. None may stand beside a summons, or in the Meeting House while the call
// stands.
var courtSteers = []string{
	dutySteerStayMarker,
	dutySteerToPostMarker,
	dutySteerFetchMarker,
	"Your working hours are over",
	"the tavern is open of an evening",
	"Stay with it until it's done",
	"Head back there with move_to",
	"follow after them with move_to",
	"make your way to their workplace",
	"whenever you wish",
	"head home after you close",
	"call move_to now",
	"## Restocking",
	"## Nails to mend your business",
	"## " + ownForageSection,
	"## Free sources you can gather from",
	"## Your cows",
	"## The evening draws in",
	"more places on your round",
	"Call bake",
	"Work you've been paid for:",
	"No one hires for the town's works",
	"would set you right",
	"You could buy one and put it up at home",
	"come back and stoke the fire",
	"Use move_to to reach a supplier",
	"if you wish to stay on, see the keeper to renew",
}

// The invariant, over the matrix as it stands.
func TestGoldensCourtSummonsIsTheOnlySteer(t *testing.T) {
	seen := 0
	for _, sc := range perceptionScenarios {
		out := renderScenario(sc)
		if !strings.Contains(out, "## The Magistrate has sent for you") && !strings.Contains(out, "## The Magistrate's court") {
			continue
		}
		seen++
		for _, s := range courtSteers {
			if strings.Contains(out, s) {
				t.Errorf("%s: %q stands beside the court", sc.name, s)
			}
		}
	}
	if seen < 3 {
		t.Fatalf("%d scenarios carry a summons or the wait in the room, want at least 3", seen)
	}
}

// The same, with a summons put on the subject of every scenario there is: no
// situation in the matrix has a line that argues with it. The count shows that the
// lines are there without the summons.
func TestCourtSummonsSilencesEveryScenario(t *testing.T) {
	without := map[string]int{}
	tested := 0
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		a := snap.Actors[id]
		if a == nil || a.VisitorState != nil || a.State == sim.StateSleeping || a.CourtCall != nil {
			continue
		}
		withCourtClock(snap)
		plain := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		withCourtCall(snap, id, sim.CourtCallSnapshot{Summoned: true}, false)
		out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		tested++
		if !strings.Contains(out, "## The Magistrate has sent for you") {
			t.Errorf("%s: no summons", sc.name)
		}
		for _, s := range courtSteers {
			if strings.Contains(plain, s) {
				without[s]++
			}
			if strings.Contains(out, s) {
				t.Errorf("%s: %q stands beside the summons", sc.name, s)
			}
		}
	}
	for _, s := range courtSteers {
		if without[s] == 0 {
			t.Errorf("no scenario has %q without a summons, so this test shows nothing for it", s)
		}
	}
	if tested < 300 {
		t.Errorf("only %d scenarios tested", tested)
	}
}

// The minutes after the court (LLM-1327), put on the subject of every scenario: nothing
// sends them away or calls them back yet. Only "whenever you wish" stays: they may go.
func TestAfterCourtNothingSendsThemAway(t *testing.T) {
	tested := 0
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		a := snap.Actors[id]
		if a == nil || a.VisitorState != nil || a.State == sim.StateSleeping || a.CourtCall != nil || a.AtCourt || a.CourtQuestion != nil {
			continue
		}
		withCourtClock(snap)
		withCourtCall(snap, id, sim.CourtCallSnapshot{Here: true, Over: true}, true)
		out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		tested++
		if strings.Count(out, "## The court is over\n") != 1 {
			t.Errorf("%s: no word that the court is over", sc.name)
		}
		for _, s := range courtSteers {
			if s != "whenever you wish" && strings.Contains(out, s) {
				t.Errorf("%s: %q stands in the minutes after the court", sc.name, s)
			}
		}
	}
	if tested < 300 {
		t.Errorf("only %d scenarios tested", tested)
	}
}

// Once they are let go, their own day is back: the section is added, also beside an urgent
// need, and not one other line of the prompt is different (LLM-1332).
func TestLetGoAfterCourtEverythingIsBack(t *testing.T) {
	tested := 0
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		a := snap.Actors[id]
		if a == nil || a.VisitorState != nil || a.State == sim.StateSleeping || a.CourtCall != nil || a.AtCourt || a.CourtQuestion != nil {
			continue
		}
		withCourtClock(snap)
		plain := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		withCourtCall(snap, id, sim.CourtCallSnapshot{Here: true, Over: true, Free: true}, true)
		p := Build(snap, id, warrants)
		out := combinedPrompt(Render(p, DefaultRenderConfig()))
		tested++
		var b strings.Builder
		renderCourtCall(&b, p.CourtCall)
		if b.Len() == 0 || strings.Replace(out, b.String(), "", 1) != plain {
			t.Errorf("%s: more than the section has changed, or there is none", sc.name)
		}
	}
	if tested < 300 {
		t.Errorf("only %d scenarios tested", tested)
	}
}

// An invitation adds its section and takes nothing away.
func TestCourtInvitationTakesNothingAway(t *testing.T) {
	tested := 0
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		a := snap.Actors[id]
		if a == nil || a.FromElsewhere() || a.CourtCall != nil { // the court calls nobody from elsewhere (courtCanHear)
			continue
		}
		withCourtClock(snap)
		plain := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		withCourtCall(snap, id, sim.CourtCallSnapshot{}, false)
		p := Build(snap, id, warrants)
		out := combinedPrompt(Render(p, DefaultRenderConfig()))
		if hasRedNeed(a, snap) {
			if p.CourtCall != nil {
				t.Errorf("%s: an urgent need, and still invited", sc.name)
			}
			continue
		}
		tested++
		i := strings.Index(out, "## The Magistrate holds court today")
		if i < 0 {
			t.Errorf("%s: no invitation", sc.name)
			continue
		}
		var b strings.Builder
		renderCourtCall(&b, p.CourtCall)
		if got := strings.Replace(out, b.String(), "", 1); got != plain {
			t.Errorf("%s: more than the section has changed", sc.name)
		}
	}
	if tested < 100 {
		t.Errorf("only %d scenarios tested", tested)
	}
}

func TestCourtCallSection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		call      sim.CourtCallSnapshot
		sitting   bool
		red       bool
		has, hasN []string
	}{
		{"summoned", sim.CourtCallSnapshot{Summoned: true}, false, false,
			[]string{"holds his court at the Meeting House (destination: meeting_house) at noon", "bent pins", "Walk there (move_to)", "let it go unanswered"}, []string{"urgent"}},
		{"summoned, urgent need", sim.CourtCallSnapshot{Summoned: true}, false, true,
			[]string{"See to your urgent need first. Walk there"}, nil},
		{"summoned, on the way", sim.CourtCallSnapshot{Summoned: true, Coming: true}, false, false,
			[]string{"You are on your way there."}, []string{"unanswered"}},
		{"summoned, the court sits", sim.CourtCallSnapshot{Summoned: true}, true, false,
			[]string{"is holding his court at the Meeting House (destination: meeting_house) now"}, []string{"noon"}},
		{"invited", sim.CourtCallSnapshot{}, false, false,
			[]string{"at the Meeting House (destination: meeting_house) at noon, and all are welcome", "or go on with your own day"}, []string{"hear you"}},
		{"invited, on the way", sim.CourtCallSnapshot{Coming: true}, false, false, []string{"You are on your way there."}, []string{"You may walk"}},
		{"there, summoned", sim.CourtCallSnapshot{Summoned: true, Here: true}, false, false,
			[]string{"here, at the Meeting House, at noon", "He would hear you on it.", "or leave if you choose"}, []string{"destination"}},
		{"there, invited, the court sits", sim.CourtCallSnapshot{Here: true}, true, false,
			[]string{"here, at the Meeting House. The matter"}, []string{"noon", "hear you"}},
		{"there, urgent need", sim.CourtCallSnapshot{Here: true}, false, true, []string{"go and see to it, and come back"}, []string{"Nothing calls you away"}},
	} {
		snap, id, _ := keeperAloneAtPostOnShift()
		withCourtCall(snap, id, tc.call, tc.sitting)
		if tc.red {
			snap.Actors[id].Needs["hunger"] = sim.NeedMax
		}
		var b strings.Builder
		renderCourtCall(&b, Build(snap, id, nil).CourtCall)
		for _, s := range tc.has {
			if !strings.Contains(b.String(), s) {
				t.Errorf("%s: no %q in\n%s", tc.name, s, b.String())
			}
		}
		for _, s := range tc.hasN {
			if strings.Contains(b.String(), s) {
				t.Errorf("%s: %q in\n%s", tc.name, s, b.String())
			}
		}
	}
}

// Only the two forms of the call speak of the open floor, once, and only with the setting on.
// The wait in the room and the time after the court do not: in the room the Magistrate's own
// words open it, and people are held back there on purpose.
func TestCourtCallSpeaksOfTheFloor(t *testing.T) {
	const sentence = "\nWhen he has ruled, he may also hear people who have a matter of their own. "
	for _, tc := range []struct {
		name string
		call sim.CourtCallSnapshot
		has  bool
	}{
		{"summoned", sim.CourtCallSnapshot{Summoned: true}, true},
		{"summoned, on the way", sim.CourtCallSnapshot{Summoned: true, Coming: true}, true},
		{"invited", sim.CourtCallSnapshot{}, true},
		{"invited, on the way", sim.CourtCallSnapshot{Coming: true}, true},
		{"there, summoned", sim.CourtCallSnapshot{Summoned: true, Here: true}, false},
		{"there, invited", sim.CourtCallSnapshot{Here: true}, false},
		{"the court is over", sim.CourtCallSnapshot{Here: true, Over: true}, false},
		{"let go", sim.CourtCallSnapshot{Here: true, Over: true, Free: true}, false},
	} {
		for _, floor := range []bool{false, true} {
			for _, sitting := range []bool{false, true} {
				for _, red := range []bool{false, true} {
					snap, id, _ := keeperAloneAtPostOnShift()
					withCourtCall(snap, id, tc.call, sitting)
					snap.CourtFloor = floor
					if red {
						snap.Actors[id].Needs["hunger"] = sim.NeedMax
					}
					var b strings.Builder
					renderCourtCall(&b, Build(snap, id, nil).CourtCall)
					// An urgent need hides an invitation from somebody who has not set out.
					section := !red || tc.call.Answering() || tc.call.Over
					if got := b.Len() > 0; got != section {
						t.Errorf("%s, floor %v, sitting %v, urgent need %v: a section %v, want %v", tc.name, floor, sitting, red, got, section)
					}
					want := 0
					if tc.has && floor && section {
						want = 1
					}
					if want == 1 && red && tc.call.Summoned && !strings.Contains(b.String(), sentence+"See to your urgent need first. ") {
						t.Errorf("%s, sitting %v: the urgent need does not follow the floor in\n%s", tc.name, sitting, b.String())
					}
					if got := strings.Count(b.String(), sentence); got != want || strings.Count(b.String(), "of their own") != want {
						t.Errorf("%s, floor %v, sitting %v, urgent need %v: %d times, want %d, in\n%s", tc.name, floor, sitting, red, got, want, b.String())
					}
				}
			}
		}
	}
}

// Somebody who set out on an invitation has chosen: their post does not call them
// back on the road.
func TestCourtInvitationSetOut(t *testing.T) {
	build := func(coming bool) Payload {
		snap, id, _ := keeperAloneAtPostOnShift()
		a := snap.Actors[id]
		a.InsideStructureID = ""
		a.MoveDestKind, a.MoveDestStructureID = sim.MoveDestinationStructureEnter, courtHouseID
		withCourtCall(snap, id, sim.CourtCallSnapshot{Coming: coming}, false)
		return Build(snap, id, nil)
	}
	if p := build(false); p.DutySteer == nil || !p.DutySteer.ToWork {
		t.Fatalf("off his post he is not called back, so this test shows nothing: %+v", p.DutySteer)
	}
	if p := build(true); p.DutySteer != nil || p.DutyPending {
		t.Errorf("called back on the road: %+v, pending %v", p.DutySteer, p.DutyPending)
	}
}

// In the room, the wait is told until the Magistrate comes in; then his court is.
// Somebody still outside reads the summons either way.
func TestCourtWaitGivesWayToTheSitting(t *testing.T) {
	for _, here := range []bool{false, true} {
		for _, sits := range []bool{false, true} {
			snap, id, _ := keeperAloneAtPostOnShift()
			withCourtCall(snap, id, sim.CourtCallSnapshot{Summoned: true, Here: here}, sits)
			snap.Actors[id].AtCourt = here && sits
			out := combinedPrompt(Render(Build(snap, id, nil), DefaultRenderConfig()))
			sitting := strings.Contains(out, "## The court is sitting")
			waiting := strings.Contains(out, "## The Magistrate's court")
			sent := strings.Contains(out, "## The Magistrate has sent for you")
			if sitting != (here && sits) || waiting != (here && !sits) || sent == here {
				t.Errorf("here=%v sits=%v: sitting %v, waiting %v, sent for %v", here, sits, sitting, waiting, sent)
			}
			for _, s := range courtSteers {
				if strings.Contains(out, s) {
					t.Errorf("here=%v sits=%v: %q", here, sits, s)
				}
			}
		}
	}
}

// A neighbor's messenger gives way to the Magistrate, not to his invitation.
func TestCourtSummonsOutranksAMessenger(t *testing.T) {
	for _, summoned := range []bool{false, true} {
		snap, id, _ := keeperAloneAtPostOnShift()
		withCourtCall(snap, id, sim.CourtCallSnapshot{Summoned: summoned}, false)
		stampSummons(snap.Actors[id], snap.PublishedAt)
		if p := Build(snap, id, nil); (p.SummonsForYou == nil) != summoned || p.CourtCall == nil {
			t.Errorf("summoned=%v: messenger %+v, court %+v", summoned, p.SummonsForYou, p.CourtCall)
		}
	}
}

// Whoever waits in the room is not told that the talk has gone on long enough and
// to turn to their own affairs.
func TestCourtWaitHasNoLeaveCoda(t *testing.T) {
	for _, here := range []bool{false, true} {
		p := Payload{TurnState: TurnStateView{ConversationRunLong: true}, CourtCall: &CourtCallView{Summoned: true, Here: here, Place: "Meeting House"}}
		out := Render(p, DefaultRenderConfig()).EphemeralText
		if got := strings.Contains(out, "turn to your own affairs"); got == here {
			t.Errorf("here=%v: the coda stands: %v", here, got)
		}
	}
}

func TestCourtCallWarrantLines(t *testing.T) {
	for r, want := range map[sim.CourtCallWarrantReason]string{
		{Summoned: true}:              "the Magistrate has sent for you",
		{Summoned: true, Woken: true}: "A knock at the door has woken you",
		{Summoned: true, Again: true}: "you have not set out",
		{}:                            "the Magistrate holds court today",
		{Over: true, Sat: true}:       "court is over",
		{Over: true}:                  "will not sit after all",
	} {
		for _, stands := range []bool{true, false} {
			snap, id, _ := keeperAloneAtPostOnShift()
			if stands {
				withCourtCall(snap, id, sim.CourtCallSnapshot{Summoned: r.Summoned}, false)
			}
			out := Render(Build(snap, id, []sim.WarrantMeta{{TriggerActorID: id, Reason: r}}), DefaultRenderConfig()).Text
			// The call itself is not told when it ended while the turn was starting.
			if got := strings.Contains(out, want); got != (stands || r.Over) {
				t.Errorf("%+v, the call stands %v: %q is there %v, in\n%s", r, stands, want, got, out)
			}
		}
	}
}

// Wakes for work that were waiting when the summons came are not told beside it;
// what was said to the villager is.
func TestCourtSummonsInAMixedTurn(t *testing.T) {
	for _, summoned := range []bool{false, true} {
		snap, id, _ := keeperAloneAtPostOnShift()
		withCourtCall(snap, id, sim.CourtCallSnapshot{Summoned: summoned}, false)
		warrants := []sim.WarrantMeta{
			{Reason: sim.ProductionChoiceWarrantReason{}},
			{Reason: sim.FarmUpkeepWarrantReason{}},
			{Reason: sim.NPCSpeechWarrantReason{SpeechID: 3, Speaker: "anne", Excerpt: "Good day to you."}},
			{Reason: sim.CourtCallWarrantReason{Summoned: summoned}},
		}
		out := Render(Build(snap, id, warrants), DefaultRenderConfig()).Text
		for _, s := range []string{"Your thoughts turn to your trade", "Your thoughts turn to the farm"} {
			if got := strings.Contains(out, s); got == summoned {
				t.Errorf("summoned=%v: %q is there: %v", summoned, s, got)
			}
		}
		if !strings.Contains(out, "Good day to you.") || !strings.Contains(out, "the Magistrate") {
			t.Errorf("summoned=%v: what was said, or the call, is missing in\n%s", summoned, out)
		}
		if len(warrants) != 4 || warrants[0].Kind() != sim.WarrantKindProductionChoice {
			t.Error("the caller's list is changed")
		}
	}
}
