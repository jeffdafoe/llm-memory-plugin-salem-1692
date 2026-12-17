package perception

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// party_guest_hire_golden_test.go — LLM-1351: a guest at the Tavern party is not for
// hire now until it is over; what they may do is promise work for later (LLM-1352). The scene is 16 December 2026: Josiah Thorne, whose store is
// open until nine, sat in the Tavern at eight and hired Lewis Walker, the only fiddler,
// "come morning". Accepting a job starts the walk to it at once, so Lewis left for the
// empty store eight seconds after he came in.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "owner_at_party_hires_guest_for_morning_only",
			summary: "LLM-1351: Josiah Thorne, on shift and away from his open store, in the Tavern at 20:00 with Lewis " +
				"Walker, a worker who was called to the party. The golden pins a cue that offers the next opening only.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return partyHireSnapshot("josiah")
			},
		},
		perceptionScenario{
			name: "owner_at_party_can_hire_who_is_no_guest",
			summary: "LLM-1351: the same evening with Anne Walker beside them. She takes work for pay too and came of " +
				"her own accord. The offer_work cue names both, and says that Lewis can only promise work for the next opening.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, id, warrants := partyHireSnapshot("josiah")
				addAnneToPartyHire(snap)
				return snap, id, warrants
			},
		},
		perceptionScenario{
			name: "party_guest_is_not_asked_to_answer_a_work_offer",
			summary: "LLM-1351: Josiah offered Lewis a job a minute before Lewis was called to the party. accept_work " +
				"would be refused while it lasts, so the golden pins the absence of '## Work offers awaiting your decision'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, id, warrants := partyHireSnapshot("lewis")
				addPartyHireOffer(snap, "josiah")
				return snap, id, warrants
			},
		},
	)
}

// partyHireSnapshot puts Josiah Thorne (General Store, 9:00–21:00) and Lewis Walker, a
// worker and a guest of the party, in one conversation in the Tavern at 20:00.
func partyHireSnapshot(subject sim.ActorID) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const huddle = sim.HuddleID("h1")
	tavernPos, storePos := sim.WorldPos{X: 1600, Y: 1600}, sim.WorldPos{X: 320, Y: 320}
	person := func(a *sim.ActorSnapshot, knows ...string) *sim.ActorSnapshot {
		a.Kind, a.State = sim.KindNPCStateful, sim.StateIdle
		a.Pos, a.InsideStructureID, a.CurrentHuddleID = tavernPos.Tile(), "tavern", huddle
		a.Needs = map[sim.NeedKey]int{}
		a.Acquaintances = map[string]sim.Acquaintance{}
		for _, n := range knows {
			a.Acquaintances[n] = sim.Acquaintance{}
		}
		return a
	}
	return &sim.Snapshot{
		PublishedAt:          time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC),
		LocalMinuteOfDay:     intPtr(20 * 60),
		LodgingBedtimeMinute: 1320,
		NeedThresholds:       sim.NeedThresholds{},
		Assets:               emptyAssetSet,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"josiah": person(&sim.ActorSnapshot{
				DisplayName: "Josiah Thorne", Role: "storekeeper", WorkStructureID: "store", Coins: 120,
				ScheduleStartMin: intPtr(540), ScheduleEndMin: intPtr(1260),
			}, "Lewis Walker", "Anne Walker"),
			// Below the seek-work ceiling, so it is the party alone that keeps him from asking.
			"lewis": person(&sim.ActorSnapshot{
				DisplayName: "Lewis Walker", Role: "laborer", HomeStructureID: "walker_residence", Coins: 12,
				AttributeSlugs: []string{sim.AttrFiddler, sim.AttrWorker}, PartyAt: "tavern",
			}, "Josiah Thorne"),
		},
		Structures: map[sim.StructureID]*sim.Structure{
			"store":            plainStructure("store", "General Store"),
			"tavern":           plainStructure("tavern", "Tavern"),
			"walker_residence": plainStructure("walker_residence", "Walker Residence"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"tavern": {ID: "tavern", DisplayName: "Tavern", Pos: tavernPos, Tags: []string{sim.VisitorTagTavern}},
			"store":  {ID: "store", DisplayName: "General Store", Pos: storePos},
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddle: {ID: huddle, StructureID: "tavern", Members: map[sim.ActorID]struct{}{"josiah": {}, "lewis": {}}},
		},
		ItemKinds: foodDrinkCatalog(),
	}, subject, nil
}

func addAnneToPartyHire(snap *sim.Snapshot) {
	anne := *snap.Actors["lewis"]
	anne.DisplayName, anne.PartyAt = "Anne Walker", ""
	anne.AttributeSlugs = []string{sim.AttrWorker}
	snap.Actors["anne"] = &anne
	snap.Huddles["h1"].Members["anne"] = struct{}{}
}

// TestPartyGuestMayPromiseWork — LLM-1352: the evening that started both tickets. Josiah
// may ask Lewis for the morning, and Lewis is asked to answer.
func TestPartyGuestMayPromiseWork(t *testing.T) {
	snap, _, _ := partyHireSnapshot("josiah")
	p := Build(snap, "josiah", nil)
	if !slices.Contains(p.HireLater, "lewis") || slices.Contains(p.HireNow, "lewis") {
		t.Errorf("Josiah may hire Lewis now %v, later %v; want later only", p.HireNow, p.HireLater)
	}
	addPartyHireOffer(snap, "josiah")
	snap.LaborLedger[39].StartsAt = snap.PublishedAt.Add(13 * time.Hour)
	if got := Build(snap, "lewis", nil).LaborOffersForMe; len(got) != 1 || got[0].StartsWhen != "tomorrow at 9 in the morning" {
		t.Errorf("Lewis is asked %+v, want the offer for the morning", got)
	}
	// What he reads: the offer and the tools to answer it, until it runs out.
	asked := func(what string, want bool) {
		t.Helper()
		out := combinedPrompt(Render(Build(snap, "lewis", nil), DefaultRenderConfig()))
		if got := strings.Contains(out, "Respond with accept_work or decline_work"); got != want {
			t.Errorf("%s: Lewis is asked to answer = %v, want %v", what, got, want)
		}
		if got := subjectHasLaborOfferToAnswer(snap, "lewis"); got != want {
			t.Errorf("%s: an answer is owed = %v, want %v", what, got, want)
		}
	}
	asked("for the morning", true)
	snap.LaborLedger[39].ExpiresAt = snap.PublishedAt
	asked("for the morning, run out", false)
	addPartyHireOffer(snap, "josiah")
	asked("for now", false)
}

// addPartyHireOffer puts a job for Lewis at Josiah's on the table, offered by `by`.
func addPartyHireOffer(snap *sim.Snapshot, by sim.ActorID) {
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{39: {
		ID: 39, WorkerID: "lewis", EmployerID: "josiah", InitiatedBy: by, State: sim.LaborStatePending,
		Reward: 10, DurationMin: 240, HuddleID: "h1",
		CreatedAt: snap.PublishedAt.Add(-time.Minute), ExpiresAt: snap.PublishedAt.Add(2 * time.Minute),
	}}
}

// TestPartyGuestIsNotForHire walks who is for hire, and which offers are put to whom,
// as a villager becomes a guest and stops being one.
func TestPartyGuestIsNotForHire(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(lewis *sim.ActorSnapshot)
		free   bool
	}{
		{"a guest in the room", func(*sim.ActorSnapshot) {}, false},
		{"a guest still on his way in", func(l *sim.ActorSnapshot) {
			l.InsideStructureID, l.MoveDestKind, l.MoveDestStructureID = "", sim.MoveDestinationStructureEnter, "tavern"
		}, false},
		{"on his way in, not called", func(l *sim.ActorSnapshot) {
			l.PartyAt = ""
			l.InsideStructureID, l.MoveDestKind, l.MoveDestStructureID = "", sim.MoveDestinationStructureEnter, "tavern"
		}, true},
		{"in the room, not called", func(l *sim.ActorSnapshot) { l.PartyAt = "" }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, _, _ := partyHireSnapshot("josiah")
			tc.mutate(snap.Actors["lewis"])
			if got := slices.Contains(Build(snap, "josiah", nil).HireNow, "lewis"); got != tc.free {
				t.Errorf("Lewis named to Josiah as a hand for now = %v, want %v", got, tc.free)
			}
			// An offer on the table, from either side, put to whoever owes the answer.
			for by, responder := range map[sim.ActorID]sim.ActorID{"josiah": "lewis", "lewis": "josiah"} {
				addPartyHireOffer(snap, by)
				if got := len(Build(snap, responder, nil).LaborOffersForMe) > 0; got != tc.free {
					t.Errorf("the offer %s made is put to %s = %v, want %v", by, responder, got, tc.free)
				}
			}
		})
	}
}

// A guest is not told to ask for work, wherever he stands. Off the evening window and
// outside the Tavern nothing but the party silences him.
func TestPartyGuestIsNotToldToAskForWork(t *testing.T) {
	for _, guest := range []bool{true, false} {
		snap, _, _ := partyHireSnapshot("lewis")
		snap.LocalMinuteOfDay = intPtr(10 * 60)
		lewis := snap.Actors["lewis"]
		lewis.InsideStructureID = ""
		if !guest {
			lewis.PartyAt = ""
		}
		if got := Build(snap, "lewis", nil).CanSolicitWork; got == guest {
			t.Errorf("guest = %v: CanSolicitWork = %v", guest, got)
		}
	}
}

// An offer nobody can take up does not keep the one who would answer it from asking for
// work of his own.
func TestPartyGuestsOfferLeavesTheOtherFreeToAsk(t *testing.T) {
	snap, _, _ := partyHireSnapshot("josiah")
	addPartyHireOffer(snap, "lewis")
	josiah := snap.Actors["josiah"]
	josiah.AttributeSlugs, josiah.Coins = []string{sim.AttrWorker}, 5
	if !Build(snap, "josiah", nil).CanSolicitWork {
		t.Error("Josiah is held back by an offer his prompt does not show")
	}
	snap.Actors["lewis"].PartyAt = ""
	if Build(snap, "josiah", nil).CanSolicitWork {
		t.Error("control: with no party Josiah owes Lewis an answer first")
	}
}

// TestGoldensPartyGuestIsNotForHire holds every scenario to the rule.
func TestGoldensPartyGuestIsNotForHire(t *testing.T) {
	guests := 0
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		p := Build(snap, id, warrants)
		guest := func(who sim.ActorID) bool { return snap.Actors[who] != nil && snap.Actors[who].PartyAt != "" }
		if guest(id) {
			guests++
			if p.CanSolicitWork {
				t.Errorf("scenario %q: a guest is told to ask for work", sc.name)
			}
		}
		for _, worker := range p.HireNow {
			if guest(worker) {
				t.Errorf("scenario %q: guest %s is named as a hand for hire now", sc.name, worker)
			}
		}
		for _, o := range p.LaborOffersForMe {
			if guest(o.Worker) && o.StartsWhen == "" {
				t.Errorf("scenario %q: offer %d for guest %s awaits a decision", sc.name, o.LaborID, o.Worker)
			}
		}
	}
	if guests == 0 {
		t.Error("no scenario has a guest as its subject")
	}
}
