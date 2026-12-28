package perception

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// labor_booking_golden_test.go — LLM-1352: Josiah Thorne (General Store, 9 to 21) and Lewis
// Walker agree in the Tavern on work for the morning. Each scene pins what one of them
// reads: the choice, the offer, the promise overnight, and the hour it is due.

const bookedWhen = "tomorrow at 9 in the morning"

func init() {
	scene := func(name, summary string, subject sim.ActorID, setup func(snap *sim.Snapshot)) perceptionScenario {
		return perceptionScenario{name: name, summary: summary, build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
			snap := bookingScene(20*60 + 5)
			setup(snap)
			return snap, subject, nil
		}}
	}
	perceptionScenarios = append(perceptionScenarios,
		scene("owner_in_tavern_may_hire_now_or_for_morning",
			"LLM-1352: at 20:05 the store is open and Josiah is in the Tavern. The hiring cue names both starts, and what "+
				"each does: now sends the hand to the store, next_opening is tomorrow at 9.",
			leftShopJosiah, func(*sim.Snapshot) {}),
		scene("owner_hires_for_morning_hand_promised_elsewhere",
			"LLM-1352: the same, but Lewis has promised tomorrow morning to another shop. A job for now still fits before "+
				"it, so the golden pins a cue with that start only.",
			leftShopJosiah, func(snap *sim.Snapshot) {
				snap.Actors["hannah"] = &sim.ActorSnapshot{DisplayName: "Hannah Boggs", WorkStructureID: "inn"}
				book(snap, "hannah", 13*time.Hour)
			}),
		scene("hand_asks_for_work_now_or_for_morning",
			"LLM-1352: Lewis with the choice on his side: he asks Josiah, outside the Tavern. The golden pins both starts in the asking cue.",
			leftShopLewis, func(snap *sim.Snapshot) {
				for _, id := range []sim.ActorID{leftShopLewis, leftShopJosiah} {
					snap.Actors[id].InsideStructureID = ""
				}
			}),
		scene("hand_offered_work_for_morning",
			"LLM-1352: Josiah has offered Lewis a job for the next opening. The golden pins that it begins tomorrow at 9, and "+
				"that nothing sends him off tonight.",
			leftShopLewis, func(snap *sim.Snapshot) { offerForMorning(snap, leftShopJosiah) }),
		scene("owner_asked_for_work_for_morning",
			"LLM-1352: Lewis has asked Josiah for the same job. The golden pins the same time on the owner's side.",
			leftShopJosiah, func(snap *sim.Snapshot) { offerForMorning(snap, leftShopLewis) }),
		scene("hand_promised_for_morning",
			"LLM-1352: the job is agreed. The golden pins that Lewis reads when he begins and that his time is his own until then.",
			leftShopLewis, func(snap *sim.Snapshot) { book(snap, leftShopJosiah, 13*time.Hour) }),
		scene("owner_promised_a_hand_for_morning",
			"LLM-1352: the same evening for Josiah: who comes, when, what he owes, and that he must be there.",
			leftShopJosiah, func(snap *sim.Snapshot) { book(snap, leftShopJosiah, 13*time.Hour) }),
		scene("hand_late_for_promised_work",
			"LLM-1352: the opening has passed and Lewis has not set out yet, because he sees to something first. The golden pins that he is expected.",
			leftShopLewis, func(snap *sim.Snapshot) { book(snap, leftShopJosiah, -time.Hour) }),
		perceptionScenario{
			name: "hand_up_early_for_promised_work",
			summary: "LLM-1414: Lewis is up at 6:30 for the job that begins at 7, two and a half hours before his own shift, and he is " +
				"parched. The golden pins that he reads his thirst and when he is expected, and that nothing offers him his bed.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return upEarlyScene(), leftShopLewis, []sim.WarrantMeta{{Reason: sim.NeedThresholdWarrantReason{Need: "thirst"}}}
			},
		},
		perceptionScenario{
			name: "hand_out_before_dawn_for_promised_work",
			summary: "LLM-1415: Lewis has drunk and is outdoors at 6:31, before dawn, with the job at 7. The golden pins that he reads when " +
				"he is expected and that his time is his own until then, and that no line sends him home.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return outBeforeDawnScene(), leftShopLewis, nil
			},
		},
		perceptionScenario{
			name: "hand_in_own_shop_after_hours_before_promised_work",
			summary: "LLM-1415: 22:40, Lewis is still in his own Workshop after his hours, and he is expected at Josiah's store at 23. The " +
				"golden pins that his home is named as a place he may go to, and that no line sends him there.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				const shop = sim.StructureID("lewis_workshop")
				snap := outBeforeDawnScene()
				snap.PublishedAt = time.Date(2026, 12, 16, 22, 40, 0, 0, time.UTC)
				snap.LocalMinuteOfDay, snap.LodgingBedtimeMinute = intPtr(22*60+40), 22*60
				snap.Structures[shop] = plainStructure(shop, "Lewis's Workshop")
				lewis := snap.Actors[leftShopLewis]
				lewis.WorkStructureID, lewis.InsideStructureID = shop, shop
				book(snap, leftShopJosiah, time.Hour)
				return snap, leftShopLewis, nil
			},
		},
		scene("owner_waits_for_promised_hand",
			"LLM-1352: the same for Josiah: the hand is still to come.",
			leftShopJosiah, func(snap *sim.Snapshot) { book(snap, leftShopJosiah, -time.Hour) }),
	)
}

// bookingScene has both in the Tavern at a minute of 16 December, with nothing agreed.
func bookingScene(minute int) *sim.Snapshot {
	snap, _, _ := leftShopSnapshot(leftShopRun().inTavern, false)
	snap.PublishedAt = time.Date(2026, 12, 16, minute/60, minute%60, 0, 0, time.UTC)
	snap.LocalMinuteOfDay = &minute
	snap.SeekWorkCoinCeiling = 100
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{}
	snap.Actors[leftShopLewis].AttributeSlugs = []string{sim.AttrWorker}
	return snap
}

// upEarlyScene has Lewis at home at 6:30, before dawn, with a job from 7 at Josiah's store.
func upEarlyScene() *sim.Snapshot {
	const home = sim.StructureID("walker_home")
	snap := bookingScene(6*60 + 30)
	snap.LaborBookingWakeLead = sim.DefaultLaborBookingWakeLead
	snap.NeedThresholds = sim.NeedThresholds{"thirst": 18, "hunger": 18, "tiredness": 18}
	snap.Structures[home] = plainStructure(home, "Walker Residence")
	snap.Huddles = nil
	lewis, josiah := snap.Actors[leftShopLewis], snap.Actors[leftShopJosiah]
	lewis.CurrentHuddleID, josiah.CurrentHuddleID = "", ""
	lewis.HomeStructureID, lewis.InsideStructureID = home, home
	lewis.ScheduleStartMin, lewis.ScheduleEndMin = intPtr(9*60), intPtr(19*60)
	lewis.Needs = map[sim.NeedKey]int{"thirst": 20}
	josiah.InsideStructureID, josiah.ScheduleStartMin = leftShopStore, intPtr(7*60)
	book(snap, leftShopJosiah, time.Hour)
	return snap
}

// outBeforeDawnScene is upEarlyScene a minute later: he has drunk, and he is outdoors.
func outBeforeDawnScene() *sim.Snapshot {
	snap := upEarlyScene()
	snap.PublishedAt = snap.PublishedAt.Add(time.Minute)
	snap.LocalMinuteOfDay = intPtr(6*60 + 31)
	lewis := snap.Actors[leftShopLewis]
	lewis.InsideStructureID, lewis.Needs = "", map[sim.NeedKey]int{}
	return snap
}

// startsIn is the whole hour `in` from the scene's clock.
func startsIn(snap *sim.Snapshot, in time.Duration) time.Time {
	return snap.PublishedAt.Truncate(time.Hour).Add(in)
}

func book(snap *sim.Snapshot, employer sim.ActorID, in time.Duration) {
	snap.LaborLedger[39] = &sim.LaborOffer{
		ID: 39, WorkerID: leftShopLewis, EmployerID: employer, Reward: 10, DurationMin: 240,
		State: sim.LaborStateBooked, StartsAt: startsIn(snap, in),
	}
}

func offerForMorning(snap *sim.Snapshot, by sim.ActorID) {
	snap.LaborLedger[39] = &sim.LaborOffer{
		ID: 39, WorkerID: leftShopLewis, EmployerID: leftShopJosiah, InitiatedBy: by, Reward: 10, DurationMin: 240,
		State: sim.LaborStatePending, HuddleID: "h1", StartsAt: startsIn(snap, 13*time.Hour),
		CreatedAt: snap.PublishedAt, ExpiresAt: snap.PublishedAt.Add(3 * time.Minute),
	}
}

func bookingPrompt(snap *sim.Snapshot, subject sim.ActorID) string {
	return combinedPrompt(Render(Build(snap, subject, nil), DefaultRenderConfig()))
}

// TestBothSidesReadTheSameStart: the offer, the promise, and whoever reads it name one time.
func TestBothSidesReadTheSameStart(t *testing.T) {
	for _, by := range []sim.ActorID{leftShopJosiah, leftShopLewis} {
		answerer := leftShopLewis
		if by == leftShopLewis {
			answerer = leftShopJosiah
		}
		snap := bookingScene(20*60 + 5)
		offerForMorning(snap, by)
		for _, id := range []sim.ActorID{by, answerer} {
			if out := bookingPrompt(snap, id); !strings.Contains(out, bookedWhen) {
				t.Errorf("offer by %s: %s does not read when it begins", by, id)
			} else if strings.Contains(out, "as soon as you accept") || strings.Contains(out, "there now") {
				t.Errorf("offer by %s: %s reads that it begins now", by, id)
			}
		}
	}
	snap := bookingScene(20*60 + 5)
	book(snap, leftShopJosiah, 13*time.Hour)
	for _, id := range []sim.ActorID{leftShopJosiah, leftShopLewis} {
		if out := bookingPrompt(snap, id); !strings.Contains(out, bookedWhen) {
			t.Errorf("agreed: %s does not read when it begins", id)
		}
	}
}

// TestUpEarlyHandIsNotOfferedHisBed: in the lead time the evening cue is gone, and the minute
// before it, or with the promise called off, the same scene has it (LLM-1414).
func TestUpEarlyHandIsNotOfferedHisBed(t *testing.T) {
	offered := func(change func(snap *sim.Snapshot)) bool {
		snap := upEarlyScene()
		change(snap)
		return Build(snap, leftShopLewis, nil).TurnInChoice != nil
	}
	if offered(func(*sim.Snapshot) {}) {
		t.Error("he is offered his bed half an hour before his promised job")
	}
	if !offered(func(snap *sim.Snapshot) { snap.PublishedAt = snap.PublishedAt.Add(-time.Minute) }) {
		t.Error("before the lead time his bed should still be on offer")
	}
	if !offered(func(snap *sim.Snapshot) { snap.LaborLedger[39].State = sim.LaborStateCalledOff }) {
		t.Error("with the promise called off his bed should be on offer")
	}
}

// TestPromisedHandIsOfferedNothingItMustRefuse: an hour before his booked job neither cue
// draws him into another, and the day before he may still take one for now.
func TestPromisedHandIsOfferedNothingItMustRefuse(t *testing.T) {
	cases := []struct {
		name       string
		in         time.Duration
		now, later bool
	}{
		{"an hour before", time.Hour, false, false},
		{"due already", -time.Hour, false, false},
		{"tomorrow", 13 * time.Hour, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := bookingScene(20*60 + 5)
			book(snap, "hannah", tc.in)
			p := Build(snap, leftShopJosiah, nil)
			if len(p.HireNow) > 0 != tc.now || len(p.HireLater) > 0 != tc.later {
				t.Errorf("Josiah may hire now=%v later=%v, want %v %v", p.HireNow, p.HireLater, tc.now, tc.later)
			}
			if got := len(p.HireableWorkers) > 0; got != (tc.now || tc.later) {
				t.Errorf("the tool is on offer = %v", got)
			}
			for _, id := range []sim.ActorID{leftShopLewis, leftShopJosiah} {
				snap.Actors[id].InsideStructureID = ""
			}
			lewis := Build(snap, leftShopLewis, nil)
			if lewis.CanSolicitWork != (tc.now || tc.later) || lewis.SolicitNow != tc.now || lewis.SolicitLater != tc.later {
				t.Errorf("Lewis may ask=%v now=%v later=%v", lewis.CanSolicitWork, lewis.SolicitNow, lewis.SolicitLater)
			}
			if !tc.now && len(lewis.SeekWorkPlaces) > 0 {
				t.Error("Lewis is sent to look for other work")
			}
		})
	}
}

// TestAskingCueTellsTheEmployersApart: each of two employers here can keep one start only,
// and the cue gives each their own.
func TestAskingCueTellsTheEmployersApart(t *testing.T) {
	snap := bookingScene(21*60 + 30) // the store is shut, and Josiah is away from it
	for _, id := range []sim.ActorID{leftShopLewis, leftShopJosiah} {
		snap.Actors[id].InsideStructureID = ""
	}
	anne := *snap.Actors[leftShopJosiah]
	anne.DisplayName, anne.WorkStructureID = "Anne Walker", ""
	snap.Actors["anne"] = &anne
	snap.Actors[leftShopLewis].Acquaintances["Anne Walker"] = sim.Acquaintance{}
	snap.Huddles["h1"].Members["anne"] = struct{}{}
	out := bookingPrompt(snap, leftShopLewis)
	for _, want := range []string{"Anne Walker can take you on only now.", "Josiah Thorne can take you on only for their next opening."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

// TestPendingOfferPastItsOpeningReadsAsNow: an accept would begin it now, and so it says.
func TestPendingOfferPastItsOpeningReadsAsNow(t *testing.T) {
	snap := bookingScene(20*60 + 5)
	offerForMorning(snap, leftShopJosiah)
	snap.LaborLedger[39].StartsAt = snap.PublishedAt.Add(-time.Minute)
	if out := bookingPrompt(snap, leftShopLewis); !strings.Contains(out, "there now") || strings.Contains(out, "beginning today") {
		t.Errorf("the offer does not read as one for now:\n%s", out)
	}
}

// TestDealForTheMorningIsNotOfferedTwice: the two who have agreed read no cue to agree again.
func TestDealForTheMorningIsNotOfferedTwice(t *testing.T) {
	snap := bookingScene(20*60 + 5)
	book(snap, leftShopJosiah, 13*time.Hour)
	for _, id := range []sim.ActorID{leftShopLewis, leftShopJosiah} {
		snap.Actors[id].InsideStructureID = ""
	}
	if p := Build(snap, leftShopJosiah, nil); len(p.HireableWorkers) > 0 {
		t.Error("Josiah is told to hire Lewis again")
	}
	if p := Build(snap, leftShopLewis, nil); p.CanSolicitWork {
		t.Error("Lewis is told to ask Josiah again")
	}
}

// TestHiringCueFitsAJobWhereTheyStand: four hours fit before the promised job to the
// minute when both are in the shop, and not when the hand must go there first.
func TestHiringCueFitsAJobWhereTheyStand(t *testing.T) {
	for _, inShop := range []bool{true, false} {
		snap := bookingScene(10 * 60)
		book(snap, "hannah", 4*time.Hour)
		if inShop {
			for _, id := range []sim.ActorID{leftShopLewis, leftShopJosiah} {
				snap.Actors[id].InsideStructureID = leftShopStore
			}
		}
		if got := len(Build(snap, leftShopJosiah, nil).HireNow) > 0; got != inShop {
			t.Errorf("both in the shop = %v: may hire now = %v", inShop, got)
		}
	}
}

// TestTheMorningAfterABooking runs the real walks: a booked job comes back from a restart,
// the opening sends Lewis from the Tavern to the store, he waits at its door, Josiah
// comes, and the work begins.
func TestTheMorningAfterABooking(t *testing.T) {
	opening := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	evening := opening.Add(-13 * time.Hour)
	repo, handles := mem.NewRepository()
	grass := make([]byte, sim.StartMapW*sim.StartMapH)
	for i := range grass {
		grass[i] = sim.TerrainLightGrass
	}
	handles.Terrain.Seed(&sim.Terrain{Area: sim.StartArea(), Data: grass})
	handles.Assets.Seed(leftShopAssets())
	handles.VillageObjects.Seed(leftShopObjects())
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		leftShopStore:  plainStructure(leftShopStore, "General Store"),
		leftShopTavern: plainStructure(leftShopTavern, "Tavern"),
	})
	person := func(id sim.ActorID, name string, x int) *sim.Actor {
		return &sim.Actor{
			ID: id, DisplayName: name, Kind: sim.KindNPCStateful, State: sim.StateIdle, Coins: 50,
			Pos: sim.TilePos{X: x, Y: 112}, RecentActions: sim.NewRingBuffer[sim.Action](4),
		}
	}
	josiah := person(leftShopJosiah, "Josiah Thorne", 130)
	josiah.WorkStructureID = leftShopStore
	josiah.ScheduleStartMin, josiah.ScheduleEndMin = intPtr(9*60), intPtr(21*60)
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		leftShopLewis: person(leftShopLewis, "Lewis Walker", 125), leftShopJosiah: josiah,
	})
	handles.LaborContracts.Seed(map[sim.LaborID]*sim.LaborOffer{39: {
		ID: 39, WorkerID: leftShopLewis, EmployerID: leftShopJosiah, Reward: 10, DurationMin: 240,
		State: sim.LaborStateBooked, CreatedAt: evening, AcceptedAt: &evening, StartsAt: opening,
	}})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	w.Settings.Location = time.UTC
	sim.RegisterLaborArrivalSubscriber(w)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	do := func(cmd sim.Command) {
		t.Helper()
		if _, err := w.Send(cmd); err != nil {
			t.Fatal(err)
		}
	}
	walkTo := func(who sim.ActorID) (to sim.StructureID) {
		do(sim.Command{Fn: func(world *sim.World) (any, error) {
			if m := world.Actors[who].MoveIntent; m != nil && m.Destination.StructureID != nil {
				to = *m.Destination.StructureID
			}
			return nil, nil
		}})
		return to
	}
	job := func() (o sim.LaborOffer) {
		do(sim.Command{Fn: func(world *sim.World) (any, error) { o = *world.LaborLedger[39]; return nil, nil }})
		return o
	}
	finishWalks := func(at time.Time) {
		for i := 0; i < 400 && (walkTo(leftShopLewis) != "" || walkTo(leftShopJosiah) != ""); i++ {
			do(sim.EvaluateLocomotion(at))
		}
	}

	do(sim.EvaluateLaborLedgerSweep(opening.Add(-time.Minute)))
	if to := walkTo(leftShopLewis); to != "" || job().State != sim.LaborStateBooked {
		t.Fatalf("before the opening he walks to %q, job %q", to, job().State)
	}
	do(sim.EvaluateLaborLedgerSweep(opening))
	if to := walkTo(leftShopLewis); to != leftShopStore {
		t.Fatalf("at the opening he walks to %q, want the store", to)
	}
	finishWalks(opening.Add(time.Minute))
	if o := job(); o.State != sim.LaborStateEnRoute || !o.EnRouteWaiting {
		t.Fatalf("at the shut store: %q waiting %v, want him waiting at the door", o.State, o.EnRouteWaiting)
	}
	do(sim.MoveActor(leftShopJosiah, sim.NewStructureEnterDestination(leftShopStore), false, opening.Add(2*time.Minute)))
	finishWalks(opening.Add(10 * time.Minute))
	if o := job(); o.State != sim.LaborStateWorking {
		t.Fatalf("with Josiah in: %q, want working", o.State)
	}
}

// TestHiringCueNamesOnlyStartsThatWork covers the starts of an owner without a shop, of one
// whose shop never shuts, and of two hands who differ.
func TestHiringCueNamesOnlyStartsThatWork(t *testing.T) {
	const nowText, laterText = "pass starts as now", "next_opening"
	noShop := bookingScene(20*60 + 5)
	noShop.Actors[leftShopJosiah].WorkStructureID = ""
	if out := strings.ToLower(bookingPrompt(noShop, leftShopJosiah)); !strings.Contains(out, nowText) || strings.Contains(out, laterText) {
		t.Error("an owner without a shop must be offered a job for now only")
	}
	neverShuts := bookingScene(20*60 + 5)
	neverShuts.Actors[leftShopJosiah].ScheduleStartMin, neverShuts.Actors[leftShopJosiah].ScheduleEndMin = intPtr(0), intPtr(24*60)
	if out := bookingPrompt(neverShuts, leftShopJosiah); strings.Contains(out, laterText) {
		t.Error("a shop that never shuts has no next opening")
	}
	two := bookingScene(20*60 + 5)
	anne := *two.Actors[leftShopLewis]
	anne.DisplayName = "Anne Walker"
	two.Actors["anne"] = &anne
	two.Actors[leftShopJosiah].Acquaintances["Anne Walker"] = sim.Acquaintance{}
	two.Huddles["h1"].Members["anne"] = struct{}{}
	book(two, "hannah", 13*time.Hour)
	out := bookingPrompt(two, leftShopJosiah)
	if !strings.Contains(out, "Say in starts when the work begins") ||
		!strings.Contains(out, "Lewis Walker has other work promised, and can only do a job that starts now") ||
		strings.Contains(out, "Anne Walker has other work promised") {
		t.Errorf("the cue does not tell the two hands apart:\n%s", out)
	}
}

// TestBookedWorkAtCourtIsAFact: neither line draws somebody away from the Magistrate.
func TestBookedWorkAtCourtIsAFact(t *testing.T) {
	for _, id := range []sim.ActorID{leftShopLewis, leftShopJosiah} {
		snap := bookingScene(20*60 + 5)
		book(snap, leftShopJosiah, -time.Hour)
		snap.Structures["meeting_house"] = plainStructure("meeting_house", "Meeting House")
		snap.Actors[id].CourtCall = &sim.CourtCallSnapshot{At: "meeting_house", Here: true, Summoned: true}
		out := bookingPrompt(snap, id)
		if !strings.Contains(out, "It has not begun yet") || strings.Contains(out, "they expect you there") {
			t.Errorf("%s at court reads more than a fact", id)
		}
	}
}
