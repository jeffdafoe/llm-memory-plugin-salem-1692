package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// go_home_parity_test.go — LLM-1415: a villager who is up for a job he has promised is not
// told to go home. Two rules say "go home" off shift: the engine asks for a turn
// (shiftDutyTarget, over the World) and the prompt gives the line (buildDutySteer, over the
// Snapshot). This table builds both from one fixture and reads both. It is in sim_test, like
// turn_in_parity_test.go, because only this package sees the two sides.

// ghDuty is what one side asks of him. The zero value is nothing.
type ghDuty struct {
	to     sim.StructureID
	toWork bool
	// rest is the line for a villager without a home: find a place for the night. It names
	// no place, and the engine has no duty for it.
	rest bool
	// hours is the line in the morning before his shift: when his work begins. It asks nothing.
	hours bool
}

func TestGoHomeDutyAndCueYieldToAPromisedJob(t *testing.T) {
	const lead = 30 * time.Minute
	home, inn, shop := ghDuty{to: "home"}, ghDuty{to: "inn"}, ghDuty{to: "shop", toWork: true}
	none, rest, hours := ghDuty{}, ghDuty{rest: true}, ghDuty{hours: true}
	at := func(hour, minute int) time.Time { return time.Date(2026, 12, 17, hour, minute, 0, 0, time.UTC) }
	job := func(state sim.LaborLedgerState, starts time.Time) *sim.LaborOffer {
		return &sim.LaborOffer{ID: 1, WorkerID: "lewis", EmployerID: "josiah", State: state, StartsAt: starts, DurationMin: 240}
	}
	seven := job(sim.LaborStateBooked, at(7, 0))

	lodger := func(a *sim.Actor) {
		expires := at(23, 59)
		a.HomeStructureID = ""
		a.RoomAccess = map[sim.RoomAccessKey]*sim.RoomAccess{
			{RoomID: 1, Source: sim.AccessSourceLedger}: {RoomID: 1, Source: sim.AccessSourceLedger, Active: true, ExpiresAt: &expires},
		}
	}
	// The line for a villager without a home comes only while he is still at his own post.
	homelessAtPost := func(a *sim.Actor) { a.HomeStructureID, a.InsideStructureID = "", "shop" }
	noHours := func(a *sim.Actor) { a.ScheduleStartMin, a.ScheduleEndMin = nil, nil }
	need := func(key sim.NeedKey) func(*sim.Actor) {
		return func(a *sim.Actor) { a.Needs[key] = 20 }
	}
	inside := func(id sim.StructureID) func(*sim.Actor) {
		return func(a *sim.Actor) { a.InsideStructureID = id }
	}
	both := func(f, g func(*sim.Actor)) func(*sim.Actor) { return func(a *sim.Actor) { f(a); g(a) } }

	// Lewis is outdoors, his own shift is 9 to 19 at his shop, dawn is at 7 and dusk at 19.
	cases := []struct {
		name   string
		now    time.Time
		job    *sim.LaborOffer
		setup  func(*sim.Actor)
		engine ghDuty
		cue    ghDuty
	}{
		{"outdoors before dawn, a job at 7", at(6, 31), seven, nil, none, none},
		{"the same, nothing promised", at(6, 31), nil, nil, home, home},
		{"the first minute of the lead", at(6, 30), seven, nil, none, none},
		{"the minute before the lead", at(6, 29), seven, nil, home, home},
		{"in the Tavern", at(6, 31), seven, inside("tavern"), none, none},
		{"at home", at(6, 31), seven, inside("home"), none, none},
		{"no posted hours", at(6, 31), seven, noHours, none, none},
		{"no posted hours, nothing promised", at(6, 31), nil, noHours, home, home},
		{"the job is the other man's", at(6, 31), &sim.LaborOffer{ID: 1, WorkerID: "josiah", EmployerID: "lewis",
			State: sim.LaborStateBooked, StartsAt: at(7, 0)}, nil, home, home},

		{"a lodger", at(6, 31), seven, lodger, none, none},
		{"a lodger, nothing promised", at(6, 31), nil, lodger, inn, inn},
		{"no home, at his own post", at(6, 31), seven, homelessAtPost, none, none},
		{"no home, nothing promised", at(6, 31), nil, homelessAtPost, none, rest},

		// Red tiredness still sends him home. A red need of any kind silences the cue (HOME-362).
		{"tired out", at(6, 31), seven, need("tiredness"), home, none},
		{"a lodger, tired out", at(6, 31), seven, both(lodger, need("tiredness")), inn, none},
		{"parched", at(6, 31), seven, need("thirst"), none, none},
		{"parched, nothing promised", at(6, 31), nil, need("thirst"), home, none},

		{"called off", at(6, 31), job(sim.LaborStateCalledOff, at(7, 0)), nil, home, home},
		{"void", at(6, 31), job(sim.LaborStateFailedUnavailable, at(6, 0)), nil, home, home},
		{"done", at(6, 31), job(sim.LaborStateCompleted, at(5, 0)), nil, home, home},

		// The shop opened at 6, so these are past the start and still before dawn.
		{"held past the opening", at(6, 10), job(sim.LaborStateBooked, at(6, 0)), nil, none, none},
		{"held past the opening, parched", at(6, 10), job(sim.LaborStateBooked, at(6, 0)), need("thirst"), none, none},
		{"sent to the job", at(6, 10), job(sim.LaborStateEnRoute, at(6, 0)), nil, none, none},
		{"at the job", at(6, 10), job(sim.LaborStateWorking, at(6, 0)), inside("store"), none, none},

		{"after his own shift, a job at 23", at(22, 40), job(sim.LaborStateBooked, at(23, 0)), nil, none, none},
		{"after his own shift, more than the lead before it", at(22, 20), job(sim.LaborStateBooked, at(23, 0)), nil, home, home},
		{"after his own shift, nothing promised", at(22, 40), nil, nil, home, home},

		// Neither the morning before his shift nor his shift is the way home.
		{"after dawn", at(7, 40), job(sim.LaborStateBooked, at(8, 0)), nil, none, hours},
		{"on his own shift, away from his post", at(9, 40), job(sim.LaborStateBooked, at(10, 0)), nil, shop, shop},
		{"on his own shift, nothing promised", at(9, 40), nil, nil, shop, shop},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			minute := func(m int) *int { return &m }
			lewis := &sim.Actor{
				ID: "lewis", DisplayName: "Lewis Walker", Kind: sim.KindNPCStateful, State: sim.StateIdle,
				HomeStructureID: "home", WorkStructureID: "shop", Needs: map[sim.NeedKey]int{},
				ScheduleStartMin: minute(9 * 60), ScheduleEndMin: minute(19 * 60),
				Attributes: map[string][]byte{sim.AttrWorker: nil},
			}
			if tc.setup != nil {
				tc.setup(lewis)
			}
			thresholds := sim.NeedThresholds{"thirst": 18, "hunger": 18, "tiredness": 18}
			w := &sim.World{
				Settings: sim.WorldSettings{
					Location: time.UTC, DawnTime: "07:00", DuskTime: "19:00", LodgingBedtimeHour: 22,
					LaborBookingWakeLead: lead, NeedThresholds: thresholds,
				},
				Actors: map[sim.ActorID]*sim.Actor{
					"lewis":  lewis,
					"josiah": {ID: "josiah", DisplayName: "Josiah Thorne", Kind: sim.KindNPCStateful, WorkStructureID: "store"},
				},
				Structures: map[sim.StructureID]*sim.Structure{
					"home":   {ID: "home", DisplayName: "Walker Residence"},
					"shop":   {ID: "shop", DisplayName: "Workshop"},
					"store":  {ID: "store", DisplayName: "General Store"},
					"tavern": {ID: "tavern", DisplayName: "Tavern"},
					"inn": {ID: "inn", DisplayName: "Inn", Rooms: []*sim.Room{
						{ID: 1, StructureID: "inn", Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
					}},
				},
				LaborLedger: map[sim.LaborID]*sim.LaborOffer{},
			}
			if tc.job != nil {
				w.LaborLedger[1] = tc.job
			}
			nowMin := tc.now.Hour()*60 + tc.now.Minute()

			to, toWork, _ := sim.ExportedShiftDutyTarget(w, lewis, nowMin, tc.now)
			if got := (ghDuty{to: to, toWork: toWork}); got != tc.engine {
				t.Errorf("the engine asks %+v of him, want %+v", got, tc.engine)
			}

			snap := &sim.Snapshot{
				PublishedAt: tc.now, LocalMinuteOfDay: &nowMin,
				DawnMinute: 7 * 60, DuskMinute: 19 * 60, DawnDuskMinuteOK: true, LodgingBedtimeMinute: 22 * 60,
				NeedThresholds: thresholds, LaborBookingWakeLead: lead, LaborLedger: w.LaborLedger, Structures: w.Structures,
				Actors: map[sim.ActorID]*sim.ActorSnapshot{
					"lewis": {
						DisplayName: lewis.DisplayName, Kind: lewis.Kind, State: lewis.State, Needs: lewis.Needs,
						InsideStructureID: lewis.InsideStructureID, HomeStructureID: lewis.HomeStructureID, WorkStructureID: lewis.WorkStructureID,
						ScheduleStartMin: lewis.ScheduleStartMin, ScheduleEndMin: lewis.ScheduleEndMin,
						RoomAccess: lewis.RoomAccess, AttributeSlugs: []string{sim.AttrWorker},
					},
					"josiah": {DisplayName: "Josiah Thorne", Kind: sim.KindNPCStateful, WorkStructureID: "store"},
				},
			}
			var got ghDuty
			if v := perception.Build(snap, "lewis", nil).DutySteer; v != nil {
				got = ghDuty{to: v.TargetID, toWork: v.ToWork, rest: v.TargetID == "" && !v.PreShift, hours: v.PreShift}
				if v.PreShift && (v.ShiftStartMin == nil || *v.ShiftStartMin != 9*60) {
					t.Errorf("the line names the start of his shift as %v, want 9:00", v.ShiftStartMin)
				}
			}
			if got != tc.cue {
				t.Errorf("the prompt asks %+v of him, want %+v", got, tc.cue)
			}
		})
	}
}
