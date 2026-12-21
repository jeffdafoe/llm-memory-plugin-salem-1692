package sim_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// labor_walkin_stopped_test.go — LLM-1405. The scene is Nathaniel Cole's on
// 2026-12-18: he waited at the wait spot of the Ellis Farm (owner-only), Elizabeth
// Ellis came in and called him in, and she left again before he was inside. The
// farm then refused him, his walk stopped between the wait spot and the door, and
// nothing sent him back. Her next arrival did not call him in, because he was not
// at the wait spot, and the job lapsed.
//
// The world runs the real walks, the real locomotion ticker and the real labor
// subscribers, because the fault is in how the two meet: the ticker refuses the
// enter at a step, and the labor code must answer that stop.

const (
	wiWorker = sim.ActorID("nathaniel")
	wiOwner  = sim.ActorID("elizabeth")
	wiFarm   = sim.StructureID("ellis_farm")
	wiLabor  = sim.LaborID(1)
)

// The wait spot is 7 tiles below the door, so that the worker can be well on his
// way in, and away from the spot, while still outdoors.
const wiLoiterBelowDoor = 7

var (
	wiDoor    = sim.TilePos{X: 100, Y: 100}
	wiPin     = sim.TilePos{X: 100, Y: 100 + wiLoiterBelowDoor}
	wiOwnerAt = sim.TilePos{X: 115, Y: 110}
)

type walkInScene struct {
	t   *testing.T
	w   *sim.World
	now time.Time
}

// newWalkInScene seeds the farm, the two of them and the job as it stands once the
// worker is on his way: en route, for now, or booked when booked is set.
func newWalkInScene(t *testing.T, booked bool) *walkInScene {
	t.Helper()
	return newWalkInSceneFirst(t, booked, nil)
}

// newWalkInSceneFirst is newWalkInScene with first, when not nil, subscribed ahead
// of the labor subscribers, so that it sees each event before they do.
func newWalkInSceneFirst(t *testing.T, booked bool, first func(world *sim.World, e sim.Event)) *walkInScene {
	t.Helper()
	s := startWalkInWorld(t, wiActors(), nil, first)
	s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
		acc := s.now
		o := &sim.LaborOffer{
			ID: wiLabor, WorkerID: wiWorker, EmployerID: wiOwner,
			Reward: 10, DurationMin: 240, State: sim.LaborStateEnRoute,
			AcceptedAt: &acc, EnRouteDeadline: acc.Add(sim.LaborEnRouteWaitDefault),
		}
		if booked {
			o.StartsAt = acc
		}
		world.LaborLedger[wiLabor] = o
		return nil, nil
	}})
	return s
}

// wiActors is the two of them as the scene starts: the worker on his way, the owner
// away from her farm.
func wiActors() map[sim.ActorID]*sim.Actor {
	return map[sim.ActorID]*sim.Actor{
		wiWorker: {
			ID: wiWorker, DisplayName: "Nathaniel Cole", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			Pos:           sim.TilePos{X: wiPin.X + 4, Y: wiPin.Y + 4},
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
		wiOwner: {
			ID: wiOwner, DisplayName: "Elizabeth Ellis", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			WorkStructureID: wiFarm, Coins: 50,
			Pos:           wiOwnerAt,
			RecentActions: sim.NewRingBuffer[sim.Action](4),
		},
	}
}

// startWalkInWorld loads the farm with the given actors and labor contracts, wires
// the labor subscribers (first, when not nil, ahead of them) and runs the world.
func startWalkInWorld(t *testing.T, actors map[sim.ActorID]*sim.Actor, contracts map[sim.LaborID]*sim.LaborOffer, first func(world *sim.World, e sim.Event)) *walkInScene {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	doorX, doorY := 0, 0
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"farm-asset": {
			ID: "farm-asset", Category: "structure",
			DoorOffsetX: &doorX, DoorOffsetY: &doorY,
			FootprintLeft: 2, FootprintRight: 2, FootprintTop: 3,
		},
	})
	loiterX, loiterY := 0, wiLoiterBelowDoor
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(wiFarm): {
			ID: sim.VillageObjectID(wiFarm), AssetID: "farm-asset", DisplayName: "Ellis Farm",
			Pos:           sim.WorldPos{X: float64(wiDoor.X-sim.PadX) * sim.TileSize, Y: float64(wiDoor.Y-sim.PadY) * sim.TileSize},
			EntryPolicy:   sim.EntryPolicyOwner,
			LoiterOffsetX: &loiterX, LoiterOffsetY: &loiterY,
		},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		wiFarm: {ID: wiFarm, DisplayName: "Ellis Farm"},
	})
	handles.Actors.Seed(actors)
	if contracts != nil {
		handles.LaborContracts.Seed(contracts)
	}
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	if first != nil {
		w.Subscribe(sim.SubscriberFunc(first))
	}
	sim.RegisterLaborArrivalSubscriber(w)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() { cancel(); <-done })
	return &walkInScene{t: t, w: w, now: time.Now().UTC()}
}

func (s *walkInScene) do(cmd sim.Command) any {
	s.t.Helper()
	res, err := s.w.Send(cmd)
	if err != nil {
		s.t.Fatalf("command: %v", err)
	}
	return res
}

func (s *walkInScene) read(fn func(world *sim.World) any) any {
	s.t.Helper()
	return s.do(sim.Command{Fn: func(world *sim.World) (any, error) { return fn(world), nil }})
}

// holds reports whether cond is true of the world now.
func (s *walkInScene) holds(cond func(world *sim.World) bool) bool {
	s.t.Helper()
	return s.read(func(world *sim.World) any { return cond(world) }).(bool)
}

// tickUntil runs locomotion ticks until cond holds, and fails the test after limit
// ticks.
func (s *walkInScene) tickUntil(what string, limit int, cond func(world *sim.World) bool) {
	s.t.Helper()
	for i := 0; i < limit; i++ {
		if s.holds(cond) {
			return
		}
		s.do(sim.EvaluateLocomotion(s.now))
	}
	if !s.holds(cond) {
		s.t.Fatalf("%s: not reached in %d ticks; %s", what, limit, s.describe())
	}
}

func (s *walkInScene) describe() string {
	s.t.Helper()
	return s.read(func(world *sim.World) any {
		o := world.LaborLedger[wiLabor]
		wk, ow := world.Actors[wiWorker], world.Actors[wiOwner]
		walk := "none"
		if wk.MoveIntent != nil {
			walk = string(wk.MoveIntent.Destination.Kind)
		}
		return "job " + string(o.State) + ", waiting " + boolWord(o.EnRouteWaiting) +
			"; worker at " + fmt.Sprint(wk.Pos) + " inside " + quoteOrNone(wk.InsideStructureID) + " walk " + walk +
			"; owner at " + fmt.Sprint(ow.Pos) + " inside " + quoteOrNone(ow.InsideStructureID)
	}).(string)
}

func boolWord(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func quoteOrNone(id sim.StructureID) string {
	if id == "" {
		return "none"
	}
	return string(id)
}

func wiJob(world *sim.World) *sim.LaborOffer { return world.LaborLedger[wiLabor] }

func wiWorkerStill(world *sim.World) bool { return world.Actors[wiWorker].MoveIntent == nil }

func wiOwnerIn(world *sim.World) bool {
	ow := world.Actors[wiOwner]
	return ow.InsideStructureID == wiFarm && ow.MoveIntent == nil
}

// workerWaits walks the worker to the farm with the owner out: he waits at the spot.
func (s *walkInScene) workerWaits() {
	s.t.Helper()
	s.do(sim.MoveActor(wiWorker, sim.NewStructureVisitDestination(wiFarm), false, s.now))
	s.tickUntil("worker waits at the wait spot", 60, func(world *sim.World) bool {
		return wiWorkerStill(world) && wiJob(world).EnRouteWaiting
	})
}

// ownerComesIn walks the owner into her farm, which calls the waiting worker in.
func (s *walkInScene) ownerComesIn() {
	s.t.Helper()
	s.do(sim.MoveActor(wiOwner, sim.NewStructureEnterDestination(wiFarm), false, s.now))
	s.tickUntil("owner inside her farm", 80, wiOwnerIn)
}

// ownerGoesOut walks the owner out of her farm, toward where she came from.
func (s *walkInScene) ownerGoesOut() {
	s.t.Helper()
	s.do(sim.MoveActor(wiOwner, sim.NewPositionDestination(sim.Position{X: wiOwnerAt.X, Y: wiOwnerAt.Y}), false, s.now))
	s.tickUntil("owner out of her farm", 10, func(world *sim.World) bool {
		return world.Actors[wiOwner].InsideStructureID == ""
	})
}

// The 12-18 sequence: the owner calls the worker in and leaves before he is inside,
// then comes back. The worker must go back to the wait spot, wait, and start the job
// when she comes back. On main the walk in stopped and stayed stopped, and the job
// never started.
func TestLaborWalkIn_OwnerLeavesBeforeWorkerIsInside(t *testing.T) {
	for _, tc := range []struct {
		name   string
		booked bool
	}{{"for now", false}, {"booked", true}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newWalkInScene(t, tc.booked)
			s.workerWaits()
			s.ownerComesIn()
			if !s.holds(func(world *sim.World) bool {
				wk := world.Actors[wiWorker]
				return wk.MoveIntent != nil && wk.MoveIntent.Destination.Kind == sim.MoveDestinationStructureEnter
			}) {
				t.Fatalf("owner's arrival did not call the worker in; %s", s.describe())
			}
			// The call-in clears the wait record, so seeing it again below proves a
			// second arrival at the spot.
			if s.holds(func(world *sim.World) bool { return wiJob(world).EnRouteWaiting }) {
				t.Fatalf("the call-in must clear EnRouteWaiting; %s", s.describe())
			}
			// He is well on his way in, away from the spot, and still outdoors.
			s.tickUntil("worker on his way in", 6, func(world *sim.World) bool {
				return world.Actors[wiWorker].Pos.Chebyshev(wiPin) >= 2
			})
			s.ownerGoesOut()
			if !s.holds(func(world *sim.World) bool {
				return world.Actors[wiWorker].InsideStructureID == "" && wiJob(world).State == sim.LaborStateEnRoute
			}) {
				t.Fatalf("setup: the worker must still be outside with the job en route when the owner leaves; %s", s.describe())
			}

			s.tickUntil("worker back at the wait spot, waiting", 40, func(world *sim.World) bool {
				return wiWorkerStill(world) && wiJob(world).EnRouteWaiting
			})
			if !s.holds(func(world *sim.World) bool {
				wk := world.Actors[wiWorker]
				return wk.InsideStructureID == "" && wk.Pos.Chebyshev(wiPin) <= sim.LoiterAttributionTiles
			}) {
				t.Fatalf("the worker must wait outdoors at the spot; %s", s.describe())
			}

			s.ownerComesIn()
			s.tickUntil("job starts", 40, func(world *sim.World) bool {
				return wiJob(world).State == sim.LaborStateWorking
			})
			if !s.holds(func(world *sim.World) bool {
				wk := world.Actors[wiWorker]
				return wk.InsideStructureID == wiFarm && wk.State == sim.StateLaboring
			}) {
				t.Errorf("the job started but the worker is not laboring inside; %s", s.describe())
			}
		})
	}
}

// Walk table: the owner leaves once the worker is inside. The job has begun, the
// worker keeps his grant, and nothing walks him anywhere.
func TestLaborWalkIn_OwnerLeavesAfterWorkerIsInside(t *testing.T) {
	s := newWalkInScene(t, false)
	s.workerWaits()
	s.ownerComesIn()
	s.tickUntil("job starts", 40, func(world *sim.World) bool {
		return wiJob(world).State == sim.LaborStateWorking
	})
	s.ownerGoesOut()
	for i := 0; i < 5; i++ {
		s.do(sim.EvaluateLocomotion(s.now))
	}
	if !s.holds(func(world *sim.World) bool {
		wk := world.Actors[wiWorker]
		return wiJob(world).State == sim.LaborStateWorking && wk.InsideStructureID == wiFarm && wk.MoveIntent == nil
	}) {
		t.Errorf("the job must go on with the worker inside after the owner leaves; %s", s.describe())
	}
}

// Walk table: the owner calls him in, leaves, and does not come back. He waits at
// the spot, and the deadline ends the job as before. Which lapse line a booked job
// gets is not changed by LLM-1405 and is not asserted here (the booking watch in
// this scene never saw the job before its start).
func TestLaborWalkIn_OwnerLeavesAndStaysAway(t *testing.T) {
	for _, tc := range []struct {
		name   string
		booked bool
	}{{"for now", false}, {"booked", true}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newWalkInScene(t, tc.booked)
			s.workerWaits()
			s.ownerComesIn()
			s.tickUntil("worker on his way in", 6, func(world *sim.World) bool {
				return world.Actors[wiWorker].Pos.Chebyshev(wiPin) >= 2
			})
			s.ownerGoesOut()
			s.tickUntil("worker back at the wait spot, waiting", 40, func(world *sim.World) bool {
				return wiWorkerStill(world) && wiJob(world).EnRouteWaiting
			})

			deadline := s.read(func(world *sim.World) any { return wiJob(world).EnRouteDeadline }).(time.Time)
			s.do(sim.EvaluateLaborLedgerSweep(deadline.Add(time.Second)))
			if !s.holds(func(world *sim.World) bool {
				wk := world.Actors[wiWorker]
				return wiJob(world).State == sim.LaborStateFailedUnavailable && wk.State != sim.StateLaboring && wk.LaborID == 0
			}) {
				t.Errorf("past the deadline the job must end unbegun; %s", s.describe())
			}
		})
	}
}

// Walk table: which stops send the worker back. Only a refused walk in to the
// employer's own shop, with the owner away, does. Every other stop stays as it was,
// for the en-route deadline to settle. Each case emits one ActorMoveStopped in the
// real world and reads whether a new walk was issued (the actor's attempt counter).
// The first case is the control: it shows that a walk can start here, so a case
// that issues none is a real "no".
func TestLaborWalkIn_WhichStopsSendTheWorkerBack(t *testing.T) {
	cases := []struct {
		name     string
		ownerIn  bool
		actor    sim.ActorID
		reason   sim.MoveStoppedReason
		dest     sim.MoveDestination
		stale    bool // the stop names an older walk than the one he is on
		wantWalk bool
	}{
		{"refused walk in, owner away", false, wiWorker, sim.MoveStoppedInvalidated, sim.NewStructureEnterDestination(wiFarm), false, true},
		{"refused walk in, owner at her post", true, wiWorker, sim.MoveStoppedInvalidated, sim.NewStructureEnterDestination(wiFarm), false, false},
		{"blocked path", false, wiWorker, sim.MoveStoppedBlocked, sim.NewStructureEnterDestination(wiFarm), false, false},
		{"unreachable", false, wiWorker, sim.MoveStoppedUnreachable, sim.NewStructureEnterDestination(wiFarm), false, false},
		{"his own stop", false, wiWorker, sim.MoveStoppedCancelled, sim.NewStructureEnterDestination(wiFarm), false, false},
		{"a visit, not a walk in", false, wiWorker, sim.MoveStoppedInvalidated, sim.NewStructureVisitDestination(wiFarm), false, false},
		{"a walk in to another place", false, wiWorker, sim.MoveStoppedInvalidated, sim.NewStructureEnterDestination("tavern"), false, false},
		{"the owner's own stop", false, wiOwner, sim.MoveStoppedInvalidated, sim.NewStructureEnterDestination(wiFarm), false, false},
		{"a stop of a walk already replaced", false, wiWorker, sim.MoveStoppedInvalidated, sim.NewStructureEnterDestination(wiFarm), true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newWalkInScene(t, false)
			s.workerWaits()
			if tc.ownerIn {
				s.ownerComesIn()
			}
			walked := s.emitStop(tc.actor, tc.reason, tc.dest, tc.stale)
			if walked != tc.wantWalk {
				t.Errorf("new walk issued = %v, want %v; %s", walked, tc.wantWalk, s.describe())
			}
			if tc.wantWalk && !s.holds(func(world *sim.World) bool {
				mi := world.Actors[wiWorker].MoveIntent
				return mi != nil && mi.Destination.Kind == sim.MoveDestinationStructureVisit &&
					mi.Destination.StructureID != nil && *mi.Destination.StructureID == wiFarm
			}) {
				t.Errorf("the walk must go to the farm's wait spot; %s", s.describe())
			}
		})
	}
}

// Walk table: the owner comes back while the worker is still on his way back to the
// spot. Her arrival does not find him at the spot, so his own arrival there, with
// her in, calls him in, and the job starts.
func TestLaborWalkIn_OwnerBackWhileWorkerWalksBack(t *testing.T) {
	s := newWalkInScene(t, false)
	s.workerWaits()
	s.ownerComesIn()
	s.tickUntil("worker on his way in", 6, func(world *sim.World) bool {
		return world.Actors[wiWorker].Pos.Chebyshev(wiPin) >= 4
	})
	s.ownerGoesOut()
	s.tickUntil("worker walking back to the spot", 5, func(world *sim.World) bool {
		mi := world.Actors[wiWorker].MoveIntent
		return mi != nil && mi.Destination.Kind == sim.MoveDestinationStructureVisit
	})
	s.do(sim.MoveActor(wiOwner, sim.NewStructureEnterDestination(wiFarm), false, s.now))
	s.tickUntil("owner inside her farm", 10, wiOwnerIn)
	if !s.holds(func(world *sim.World) bool {
		wk := world.Actors[wiWorker]
		return wk.MoveIntent != nil && wk.MoveIntent.Destination.Kind == sim.MoveDestinationStructureVisit &&
			wk.Pos.Chebyshev(wiPin) > sim.LoiterAttributionTiles
	}) {
		t.Fatalf("setup: the worker must still be walking back, away from the spot, when the owner is in; %s", s.describe())
	}
	s.tickUntil("job starts", 80, func(world *sim.World) bool {
		return wiJob(world).State == sim.LaborStateWorking
	})
}

// emitStop puts actor on a walk to dest, as the ticker holds it while it emits the
// stop, emits the stop (naming an older attempt when stale is set), and reports
// whether a subscriber issued a new walk.
func (s *walkInScene) emitStop(actor sim.ActorID, reason sim.MoveStoppedReason, dest sim.MoveDestination, stale bool) bool {
	s.t.Helper()
	return s.read(func(world *sim.World) any {
		a := world.Actors[actor]
		a.MoveAttemptCounter++
		a.MoveIntent = &sim.MoveIntent{Destination: dest, AttemptID: a.MoveAttemptCounter, BestRemaining: -1}
		stopped := a.MoveAttemptCounter
		if stale {
			stopped--
		}
		before := a.MoveAttemptCounter
		sim.EmitForTest(world, &sim.ActorMoveStopped{
			ActorID: actor, Position: a.Pos, Destination: dest,
			Reason: reason, MovementAttemptID: stopped, At: s.now,
		})
		return a.MoveAttemptCounter != before
	}).(bool)
}

// Walk table: the refusal must be the owner-only gate turning him away. With the
// owner away, a worker who may go in anyway, or a shop open to all, did not stop
// for that reason, and is not walked back.
func TestLaborWalkIn_OnlyTheOwnerOnlyRefusalCounts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(world *sim.World)
	}{
		{"he lives there", func(world *sim.World) { world.Actors[wiWorker].HomeStructureID = wiFarm }},
		{"the shop is open to all", func(world *sim.World) {
			world.VillageObjects[sim.VillageObjectID(wiFarm)].EntryPolicy = sim.EntryPolicyOpen
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newWalkInScene(t, false)
			s.workerWaits()
			s.do(sim.Command{Fn: func(world *sim.World) (any, error) { tc.setup(world); return nil, nil }})
			if s.emitStop(wiWorker, sim.MoveStoppedInvalidated, sim.NewStructureEnterDestination(wiFarm), false) {
				t.Errorf("a new walk was issued; %s", s.describe())
			}
		})
	}
}

// callInThenOwnerOut runs the 12-18 sequence up to the refusal: he waits, she comes
// in and calls him in, he gets at least minAway tiles from the spot, she goes out.
func (s *walkInScene) callInThenOwnerOut(minAway int) {
	s.t.Helper()
	s.workerWaits()
	s.ownerComesIn()
	s.tickUntil("worker on his way in", 8, func(world *sim.World) bool {
		return world.Actors[wiWorker].Pos.Chebyshev(wiPin) >= minAway
	})
	s.ownerGoesOut()
}

// Walk table: another stop subscriber that runs first gives him a different walk.
// That walk is his current one; the labor subscriber leaves it alone, and the ticker
// keeps it.
func TestLaborWalkIn_EarlierSubscriberWalkKept(t *testing.T) {
	elsewhere := sim.Position{X: wiPin.X - 10, Y: wiPin.Y}
	var s *walkInScene
	s = newWalkInSceneFirst(t, false, func(world *sim.World, e sim.Event) {
		st, ok := e.(*sim.ActorMoveStopped)
		if !ok || st.ActorID != wiWorker {
			return
		}
		if _, err := sim.MoveActor(wiWorker, sim.NewPositionDestination(elsewhere), false, s.now).Fn(world); err != nil {
			t.Errorf("earlier subscriber's walk: %v", err)
		}
	})
	s.callInThenOwnerOut(2)
	s.tickUntil("worker on the earlier subscriber's walk", 5, func(world *sim.World) bool {
		mi := world.Actors[wiWorker].MoveIntent
		return mi != nil && mi.Destination.Kind == sim.MoveDestinationPosition
	})
}

// Walk table: the workplace, or only its placement, is removed while he walks in.
// The walk in becomes invalid, but not by the owner-only gate, and there is no spot
// to wait at: no walk is issued after the stop, and the deadline settles the job.
func TestLaborWalkIn_WorkplaceRemovedDuringWalkIn(t *testing.T) {
	for _, tc := range []struct {
		name       string
		dropRecord bool
	}{{"structure and placement", true}, {"placement only", false}} {
		t.Run(tc.name, func(t *testing.T) {
			var stopped sim.MovementAttemptID
			s := newWalkInSceneFirst(t, false, func(world *sim.World, e sim.Event) {
				if st, ok := e.(*sim.ActorMoveStopped); ok && st.ActorID == wiWorker {
					stopped = st.MovementAttemptID
				}
			})
			s.workerWaits()
			s.ownerComesIn()
			s.tickUntil("worker on his way in", 8, func(world *sim.World) bool {
				return world.Actors[wiWorker].Pos.Chebyshev(wiPin) >= 2
			})
			s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
				if tc.dropRecord {
					delete(world.Structures, wiFarm)
				}
				delete(world.VillageObjects, sim.VillageObjectID(wiFarm))
				return nil, nil
			}})
			for i := 0; i < 5; i++ {
				s.do(sim.EvaluateLocomotion(s.now))
			}
			if stopped == 0 {
				t.Fatalf("setup: his walk in did not stop; %s", s.describe())
			}
			if !s.holds(func(world *sim.World) bool {
				wk := world.Actors[wiWorker]
				return wk.MoveAttemptCounter == stopped && wk.MoveIntent == nil &&
					wiJob(world).State == sim.LaborStateEnRoute && !wiJob(world).EnRouteWaiting
			}) {
				t.Errorf("no walk may follow the stop (stopped attempt %d); %s", stopped, s.describe())
			}
		})
	}
}

// Walk table: the walk in stops while he is still within reach of the spot. He is
// walked back all the same, arrives at once, and waits.
func TestLaborWalkIn_StoppedNearTheSpot(t *testing.T) {
	s := newWalkInScene(t, false)
	// He waits south of the pin, so that his first steps in keep him near it.
	s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors[wiWorker].Pos = sim.TilePos{X: wiPin.X, Y: wiPin.Y + 1}
		return nil, nil
	}})
	s.workerWaits()
	s.do(sim.MoveActor(wiOwner, sim.NewStructureEnterDestination(wiFarm), false, s.now))
	s.tickUntil("owner inside her farm", 80, wiOwnerIn)
	s.do(sim.MoveActor(wiOwner, sim.NewPositionDestination(sim.Position{X: wiOwnerAt.X, Y: wiOwnerAt.Y}), false, s.now))
	stoppedNear := false
	for i := 0; i < 10; i++ {
		s.do(sim.EvaluateLocomotion(s.now))
		if s.holds(func(world *sim.World) bool {
			mi := world.Actors[wiWorker].MoveIntent
			return mi != nil && mi.Destination.Kind == sim.MoveDestinationStructureVisit
		}) {
			stoppedNear = s.holds(func(world *sim.World) bool {
				return world.Actors[wiWorker].Pos.Chebyshev(wiPin) <= sim.LoiterAttributionTiles
			})
			break
		}
	}
	if !stoppedNear {
		t.Fatalf("setup: his walk in must stop within reach of the spot; %s", s.describe())
	}
	s.tickUntil("worker waits again", 3, func(world *sim.World) bool {
		return wiWorkerStill(world) && wiJob(world).EnRouteWaiting
	})
}

// Walk table: the deadline passes while he walks back. The job ends; the walk back
// is not cancelled and finishes as an ordinary walk at the spot, and the owner's
// return starts nothing.
func TestLaborWalkIn_DeadlineDuringWalkBack(t *testing.T) {
	s := newWalkInScene(t, false)
	s.callInThenOwnerOut(4)
	s.tickUntil("worker walking back to the spot", 5, func(world *sim.World) bool {
		mi := world.Actors[wiWorker].MoveIntent
		return mi != nil && mi.Destination.Kind == sim.MoveDestinationStructureVisit
	})
	back := s.read(func(world *sim.World) any { return world.Actors[wiWorker].MoveIntent.AttemptID }).(sim.MovementAttemptID)
	s.now = s.read(func(world *sim.World) any { return wiJob(world).EnRouteDeadline }).(time.Time).Add(time.Second)
	s.do(sim.EvaluateLaborLedgerSweep(s.now))
	if !s.holds(func(world *sim.World) bool {
		mi := world.Actors[wiWorker].MoveIntent
		return wiJob(world).State == sim.LaborStateFailedUnavailable && mi != nil && mi.AttemptID == back
	}) {
		t.Fatalf("the sweep must end the job and leave the walk back as it is; %s", s.describe())
	}
	s.tickUntil("worker at the spot", 20, wiWorkerStill)
	if !s.holds(func(world *sim.World) bool {
		wk := world.Actors[wiWorker]
		return wk.MoveAttemptCounter == back && wk.InsideStructureID == "" && wk.Pos.Chebyshev(wiPin) <= sim.LoiterAttributionTiles
	}) {
		t.Fatalf("the walk back must finish at the spot; %s", s.describe())
	}
	s.ownerComesIn()
	for i := 0; i < 5; i++ {
		s.do(sim.EvaluateLocomotion(s.now))
	}
	if !s.holds(func(world *sim.World) bool {
		wk := world.Actors[wiWorker]
		return wiJob(world).State == sim.LaborStateFailedUnavailable && wk.MoveIntent == nil &&
			wk.InsideStructureID == "" && wk.State != sim.StateLaboring
	}) {
		t.Errorf("an ended job must not call him in or start; %s", s.describe())
	}
}

// Walk table: the owner is back at her post while he is within reach of the spot,
// on his walk back but not yet arrived. Her arrival finds him at the workplace, but
// the call-in is a no-op: MoveToStructure does not re-issue a walk to the structure
// he is already walking to. His walk back arrives on the next tick, that arrival
// calls him in, and the job starts.
func TestLaborWalkIn_OwnerBackWhileWorkerInReach(t *testing.T) {
	s := newWalkInScene(t, false)
	s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors[wiWorker].Pos = sim.TilePos{X: wiPin.X, Y: wiPin.Y + 1}
		return nil, nil
	}})
	s.workerWaits()
	s.ownerComesIn()
	s.ownerGoesOut()
	s.tickUntil("worker walking back within reach of the spot", 10, func(world *sim.World) bool {
		wk := world.Actors[wiWorker]
		return wk.MoveIntent != nil && wk.MoveIntent.Destination.Kind == sim.MoveDestinationStructureVisit &&
			wk.Pos.Chebyshev(wiPin) <= sim.LoiterAttributionTiles
	})
	// She is back inside, in this same moment, before his walk back emits its arrival.
	keptWalkBack := s.read(func(world *sim.World) any {
		ow := world.Actors[wiOwner]
		ow.MoveIntent = nil
		ow.Pos = wiDoor
		sim.SetActorInsideStructure(world, ow, wiFarm)
		sim.EmitForTest(world, &sim.ActorArrived{
			ActorID: wiOwner, FinalPosition: sim.Position{X: wiDoor.X, Y: wiDoor.Y},
			FinalStructureID: wiFarm, DestStructureID: wiFarm, At: s.now,
		})
		mi := world.Actors[wiWorker].MoveIntent
		return mi != nil && mi.Destination.Kind == sim.MoveDestinationStructureVisit
	}).(bool)
	if !keptWalkBack {
		t.Fatalf("her arrival must leave his walk back as it is; %s", s.describe())
	}
	s.tickUntil("his arrival calls him in", 2, func(world *sim.World) bool {
		mi := world.Actors[wiWorker].MoveIntent
		return mi != nil && mi.Destination.Kind == sim.MoveDestinationStructureEnter
	})
	s.tickUntil("job starts", 20, func(world *sim.World) bool {
		return wiJob(world).State == sim.LaborStateWorking
	})
}

// Walk table: the engine restarts during the walk back. The checkpoint holds his
// live walk, which is the walk back and not the stopped walk in; the reloaded world
// resumes it, his arrival records the wait, and her return starts the job. The
// checkpoint's MoveIntent becomes the reloaded ResumeDestination here by hand, as the
// pg actor store does (encodeMoveDestination on save, ResumeDestination on load).
func TestLaborWalkIn_RestartDuringWalkBack(t *testing.T) {
	s := newWalkInScene(t, false)
	s.callInThenOwnerOut(4)
	s.tickUntil("worker walking back to the spot", 5, func(world *sim.World) bool {
		mi := world.Actors[wiWorker].MoveIntent
		return mi != nil && mi.Destination.Kind == sim.MoveDestinationStructureVisit
	})

	type saved struct {
		workerPos, ownerPos sim.TilePos
		walk                *sim.MoveIntent
		job                 *sim.LaborOffer
	}
	cp := s.read(func(world *sim.World) any {
		snap := world.BuildCheckpointSnapshot()
		return saved{
			workerPos: snap.Actors[wiWorker].Pos, ownerPos: snap.Actors[wiOwner].Pos,
			walk: snap.Actors[wiWorker].MoveIntent, job: snap.LaborContracts[wiLabor],
		}
	}).(saved)
	if cp.walk == nil || cp.walk.Destination.Kind != sim.MoveDestinationStructureVisit || cp.job == nil {
		t.Fatalf("the checkpoint must hold the walk back and the job: walk %+v job %+v", cp.walk, cp.job)
	}

	actors := wiActors()
	actors[wiWorker].Pos = cp.workerPos
	dest := cp.walk.Destination
	actors[wiWorker].ResumeDestination = &dest
	actors[wiOwner].Pos = cp.ownerPos
	r := startWalkInWorld(t, actors, map[sim.LaborID]*sim.LaborOffer{wiLabor: cp.job}, nil)
	r.do(sim.ResumeCheckpointedWalks(r.now))
	r.tickUntil("worker waits at the spot after the restart", 20, func(world *sim.World) bool {
		return wiWorkerStill(world) && wiJob(world).EnRouteWaiting
	})
	r.ownerComesIn()
	r.tickUntil("job starts after the restart", 20, func(world *sim.World) bool {
		return wiJob(world).State == sim.LaborStateWorking
	})
}
