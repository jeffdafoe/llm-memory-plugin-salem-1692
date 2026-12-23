package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// labor_busy_test.go — LLM-1498 through the real commands: a hire and a timed job of the
// worker's own do not run at once, whichever came first.

// hiredBy puts a job of Ezekiel's for Lewis in the ledger, in the given state.
func hiredBy(t *testing.T, w *sim.World, worker sim.ActorID, state sim.LaborLedgerState, startsAt time.Time) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		until := time.Now().UTC().Add(4 * time.Hour)
		world.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: {ID: 1, WorkerID: worker, EmployerID: "ezekiel",
			State: state, DurationMin: 240, Reward: 4, WorkingUntil: &until, StartsAt: startsAt,
			ExpiresAt: time.Now().UTC().Add(time.Minute)}}
	})
}

func TestHiredWrightStartsNoPaidJob(t *testing.T) {
	jobs := map[string]struct {
		item  sim.ItemKind
		start func(sim.ActorID) sim.Command
		stand func(*testing.T, *sim.World)
		need  sim.ItemKind
	}{
		"equipment": {"equipment_service", sim.StartEquipmentService, standInside, sim.WhetstoneKind},
		"repair":    {sim.BusinessRepairKind, sim.StartRepair, standOutside, sim.NailItemKind},
	}
	for name, job := range jobs {
		for state, refused := range map[sim.LaborLedgerState]bool{
			sim.LaborStateEnRoute: true, sim.LaborStateWorking: true,
			sim.LaborStatePending: false, sim.LaborStateBooked: false, sim.LaborStateCompleted: false,
		} {
			t.Run(name+"/"+string(state), func(t *testing.T) {
				w, done := buildWrightWorld(t)
				defer done()
				id := bookWrightJob(t, w, job.item, 10, 0)
				job.stand(t, w)
				giveLewis(t, w, job.need, 5)
				hiredBy(t, w, "lewis", state, time.Now().UTC().Add(20*time.Hour))
				_, err := w.Send(job.start("lewis"))
				if !refused {
					if err != nil {
						t.Fatalf("err = %v, want the job started", err)
					}
					return
				}
				wantModelFacing(t, err, "you have taken a hired job")
				if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateReady {
					t.Errorf("order = %+v, want it still open", o)
				}
			})
		}
	}
}

func TestHiredHandDoesNotBakeThroughTheJob(t *testing.T) {
	for _, tc := range []struct {
		name     string
		state    sim.LaborLedgerState
		startsIn time.Duration // from 16:00; dusk is three hours off
		postless bool
		refused  bool
	}{
		{"sent to the job", sim.LaborStateEnRoute, 0, false, true},
		{"at the job and off the post", sim.LaborStateWorking, 0, false, true},
		{"at a job that holds her nowhere", sim.LaborStateWorking, 0, true, false},
		{"booked before dusk", sim.LaborStateBooked, time.Hour, false, true},
		{"booked for the morning", sim.LaborStateBooked, 17 * time.Hour, false, false},
		{"an offer not answered", sim.LaborStatePending, 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, cancel, now := buildBakeTestWorld(t)
			defer cancel()
			hiredBy(t, w, "alice", tc.state, now.Add(tc.startsIn))
			mustSend(t, w, func(world *sim.World) {
				until := now.Add(2 * time.Hour)
				world.LaborLedger[1].WorkingUntil = &until
				ezekiel := &sim.Actor{ID: "ezekiel", DisplayName: "Ezekiel Crane", Kind: sim.KindNPCStateful, WorkStructureID: "smithy"}
				if tc.postless {
					ezekiel.WorkStructureID = ""
				}
				world.Actors["ezekiel"] = ezekiel
				if tc.state == sim.LaborStateWorking {
					world.Actors["alice"].LaboringUntil = &until
				}
			})
			_, err := w.Send(sim.StartOrJoinBake("alice", "", false, now))
			if !tc.refused {
				if err != nil {
					t.Errorf("err = %v, want her at the bread", err)
				}
				return
			}
			if err == nil || err.Error() != sim.BakeRefusedHired {
				t.Errorf("err = %v, want %q", err, sim.BakeRefusedHired)
			}
			if homeBakeSession(t, w) != nil {
				t.Error("the household's bake began all the same")
			}
		})
	}
}

// The job lands inside the accept, and its balance comes out of the purse that was to pay
// the wage: the pay is judged after it.
func TestAcceptLandsAFinishedJobBeforeItJudgesThePay(t *testing.T) {
	for purse, want := range map[int]sim.LaborLedgerState{10: sim.LaborStateFailedUnavailable, 11: sim.LaborStateWorking} {
		w, done := buildWrightWorld(t)
		defer done()
		id := bookWrightJob(t, w, "equipment_service", 10, 4) // 6 still owed
		standInside(t, w)
		giveLewis(t, w, sim.WhetstoneKind, 1)
		mustSend(t, w, func(world *sim.World) {
			world.Actors["lewis"].Attributes = map[string][]byte{sim.AttrWorker: nil}
			world.Actors["ezekiel"].Coins, world.Actors["ezekiel"].InsideStructureID = purse, "stall"
			open, shut := 0, 24*60
			world.Actors["ezekiel"].ScheduleStartMin, world.Actors["ezekiel"].ScheduleEndMin = &open, &shut
		})
		at := time.Now().UTC()
		res, err := w.Send(sim.OfferWork("ezekiel", "Lewis Walker", 5, nil, 240, at))
		if err != nil {
			t.Fatalf("OfferWork: %v", err)
		}
		if _, err := w.Send(sim.StartEquipmentService("lewis")); err != nil {
			t.Fatalf("StartEquipmentService: %v", err)
		}
		labor := res.(sim.LaborOfferResult).ID
		if _, err := w.Send(sim.AcceptWork("lewis", labor, at.Add(time.Minute))); err == nil {
			t.Fatal("he took the job in the middle of the equipment")
		}
		mustSend(t, w, func(world *sim.World) { world.Actors["lewis"].SourceActivity.Until = at.Add(time.Minute) })
		res, err = w.Send(sim.AcceptWork("lewis", labor, at.Add(time.Minute)))
		if err != nil {
			t.Fatalf("AcceptWork: %v", err)
		}
		if got := res.(sim.LaborAcceptResult).State; got != want {
			t.Errorf("a purse of %d: %s, want %s", purse, got, want)
		}
		if o := orderOf(t, w, id); o == nil || o.State != sim.OrderStateDelivered {
			t.Errorf("order = %+v, want it delivered", o)
		}
	}
}

// Anne asks for work and turns to a short task. When it is over, Prudence has a turn for the
// offer: the first one if she has not had it, and else a second, though her first turn took
// the first wake up. She may still be in that turn, or have ended it.
func TestEmployerIsWokenWhenTheTaskIsOver(t *testing.T) {
	for _, tc := range []struct {
		name       string
		when       string
		stillThere bool // Anne is still in the conversation
		want       int
	}{
		{"before her first turn", "before", true, 1}, // the first wake, and no second beside it
		{"in the middle of her turn", "during", true, 1},
		{"after her turn", "after", true, 1},
		{"Anne has gone", "after", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildLaborWorld(t, "h1", "sc1", []laborActor{
				{id: "anne", displayName: "Anne Walker", huddleID: "h1", worker: true},
				{id: "prudence", displayName: "Prudence Ward", huddleID: "h1", coins: 50},
			})
			defer stop()
			mustSend(t, w, func(world *sim.World) { handlers.RegisterLaborHandlers(world) })
			now := time.Now().UTC()
			if _, err := w.Send(sim.SolicitWork("anne", "Prudence Ward", 5, nil, 240, now)); err != nil {
				t.Fatal(err)
			}
			turn := func(at time.Time) sim.TickAttemptID {
				t.Helper()
				if _, err := w.Send(sim.EvaluateReactors(at)); err != nil {
					t.Fatal(err)
				}
				var id sim.TickAttemptID
				mustSend(t, w, func(world *sim.World) {
					if p := world.Actors["prudence"]; p.TickInFlight {
						id = p.TickAttemptID
					}
				})
				return id
			}
			offersWaking := func() (n int) {
				for _, k := range warrantKindsOf(t, w, "prudence") {
					if k == sim.WarrantKindLaborOffer {
						n++
					}
				}
				return n
			}

			mustSend(t, w, func(world *sim.World) {
				world.Actors["anne"].SourceActivity = &sim.SourceActivity{Kind: sim.SourceActivityStoke, StartedAt: now, Until: now.Add(30 * time.Second)}
			})
			var first sim.TickAttemptID
			if tc.when != "before" {
				if first = turn(now.Add(20 * time.Second)); first == "" || offersWaking() != 0 {
					t.Fatalf("setup: first turn %q, %d wakes left; want her in a turn that took the wake up", first, offersWaking())
				}
			}
			end := func(at time.Time) {
				if _, err := w.Send(sim.CompleteReactorTick("prudence", first, sim.TickResult{TerminalStatus: sim.TickStatusDone}, at)); err != nil {
					t.Fatal(err)
				}
			}
			if tc.when == "after" {
				end(now.Add(25 * time.Second))
			}
			if !tc.stillThere {
				mustSend(t, w, func(world *sim.World) { world.Actors["anne"].CurrentHuddleID = "" })
			}
			completeAt(t, w, now.Add(31*time.Second))
			if tc.when == "during" {
				end(now.Add(32 * time.Second))
			}
			if got := offersWaking(); got != tc.want {
				t.Fatalf("%d wakes for the offer when the task is over, want %d", got, tc.want)
			}
			if tc.want == 0 {
				return
			}
			if turn(now.Add(90*time.Second)) == "" {
				t.Error("the wake gave her no turn")
			}
			if got := perception.PendingLaborOffers(perception.Build(w.Published(), "prudence", nil)); len(got) != 1 {
				t.Errorf("in that turn %d offers await her answer, want 1", len(got))
			}
		})
	}
}
