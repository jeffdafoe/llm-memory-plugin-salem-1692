package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_enroute_check_test.go — LLM-1407. The scene is Nathaniel Cole's on
// 2026-12-18: a workless worker took a job at the Ellis Farm (owner-only), came to
// it, found Elizabeth Ellis out, and walked off. Nothing woke him after that, and
// his next turn was the lapse notice 29 minutes later. The seek-work sweep skipped
// him because he held a job, and the idle backstop waits 30 minutes, as long as the
// en-route deadline.
//
// The world is the LLM-1405 farm scene (labor_walkin_stopped_test.go) with real
// walks and the real labor subscribers. Nothing here runs the reactor, so a test
// plays his turns itself (takeTurn).

// ecAway is where the worker goes when he walks off: well clear of the wait spot.
var ecAway = sim.TilePos{X: wiPin.X + 12, Y: wiPin.Y + 6}

// newEnRouteCheckScene is the farm scene with the worker a workless worker (the
// worker attribute, no workplace), on his way to the job: en route, for now, or
// booked when booked is set.
func newEnRouteCheckScene(t *testing.T, booked bool) *walkInScene {
	t.Helper()
	actors := wiActors()
	actors[wiWorker].Attributes = map[string][]byte{sim.AttrWorker: {}}
	s := startWalkInWorld(t, actors, nil, nil)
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

// walkOff walks the worker away from the farm and lets him stop there.
func (s *walkInScene) walkOff() {
	s.t.Helper()
	s.do(sim.MoveActor(wiWorker, sim.NewPositionDestination(sim.Position{X: ecAway.X, Y: ecAway.Y}), false, s.now))
	s.tickUntil("worker stands away from the farm", 60, wiWorkerStill)
}

// takeTurn plays a turn of the worker at `at`: what woke him is consumed, and his
// last turn is now.
func (s *walkInScene) takeTurn(at time.Time) {
	s.t.Helper()
	s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
		wk := world.Actors[wiWorker]
		wk.WarrantedSince = nil
		wk.WarrantDueAt = nil
		wk.Warrants = nil
		t := at
		wk.LastTickedAt = &t
		return nil, nil
	}})
}

// sweep runs the seek-work sweep at `at`.
func (s *walkInScene) sweep(at time.Time) {
	s.t.Helper()
	s.do(sim.EvaluateSeekWorkBackstop(at))
}

// workerWarrantKinds is the kinds of the worker's pending warrants.
func (s *walkInScene) workerWarrantKinds() []string {
	s.t.Helper()
	return s.read(func(world *sim.World) any {
		var out []string
		for _, m := range world.Actors[wiWorker].Warrants {
			out = append(out, string(m.Kind()))
		}
		return out
	}).([]string)
}

// sweepUntilWoken runs the sweep every 30 s from `from` until the worker holds the
// en-route check, and returns when. ok is false when nothing woke him before `until`.
func (s *walkInScene) sweepUntilWoken(from, until time.Time) (time.Time, bool) {
	s.t.Helper()
	for at := from; at.Before(until); at = at.Add(30 * time.Second) {
		s.sweep(at)
		for _, k := range s.workerWarrantKinds() {
			if k == "enroute_check" {
				return at, true
			}
		}
	}
	return time.Time{}, false
}

// The 12-18 sequence: he waits at the shut farm, walks off, and stands. Before the
// deadline the sweep must wake him. On main it never did.
func TestEnRouteCheck_WorkerWhoWalkedOffIsWoken(t *testing.T) {
	for _, tc := range []struct {
		name   string
		booked bool
	}{{"for now", false}, {"booked", true}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newEnRouteCheckScene(t, tc.booked)
			s.workerWaits()
			s.walkOff()
			s.takeTurn(s.now) // his arrival where he stopped gave him a turn
			deadline := s.now.Add(sim.LaborEnRouteWaitDefault)
			at, ok := s.sweepUntilWoken(s.now, deadline)
			if !ok {
				t.Fatalf("no en-route check before the deadline; kinds=%v; %s", s.workerWarrantKinds(), s.describe())
			}
			if wait := at.Sub(s.now); wait > 2*time.Minute {
				t.Errorf("first wake %v after he stopped, want about 90 s", wait)
			}
		})
	}
}

// ecPacing is the worker's pacing fields and the job they pace.
type ecPacing struct {
	level int
	next  *time.Time
	job   sim.LaborID
}

func (s *walkInScene) pacing() ecPacing {
	s.t.Helper()
	return s.read(func(world *sim.World) any {
		wk := world.Actors[wiWorker]
		var next *time.Time
		if wk.SeekWorkNextWarrantAt != nil {
			n := *wk.SeekWorkNextWarrantAt
			next = &n
		}
		return ecPacing{level: wk.SeekWorkBackoffLevel, next: next, job: wk.SeekWorkEnRouteJob}
	}).(ecPacing)
}

func (s *walkInScene) hasEnRouteCheck() bool {
	s.t.Helper()
	for _, k := range s.workerWarrantKinds() {
		if k == "enroute_check" {
			return true
		}
	}
	return false
}

// Walk table: at the wait spot he is told to stay put, and the owner's arrival calls
// him in. The check never wakes him there, for the whole wait.
func TestEnRouteCheck_NotAtTheWaitSpot(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.workerWaits()
	s.takeTurn(s.now)
	if _, ok := s.sweepUntilWoken(s.now, s.now.Add(sim.LaborEnRouteWaitDefault)); ok {
		t.Fatalf("woken at the wait spot; %s", s.describe())
	}
}

// Walk table: away from the farm with the owner back at her post. Her arrival does
// not call him in (he is not at the spot), so the check is what wakes him, and his
// line then tells him to make his way there.
func TestEnRouteCheck_AwayWithOwnerAtPost(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.workerWaits()
	s.walkOff()
	s.ownerComesIn()
	if !s.holds(func(world *sim.World) bool {
		return wiWorkerStill(world) && wiJob(world).State == sim.LaborStateEnRoute
	}) {
		t.Fatalf("setup: the owner's arrival must not move a worker away from the spot; %s", s.describe())
	}
	s.takeTurn(s.now)
	if _, ok := s.sweepUntilWoken(s.now, s.now.Add(5*time.Minute)); !ok {
		t.Fatalf("not woken with the owner back at her post; %s", s.describe())
	}
}

// Walk table: the pacing. The first wake comes 90 s after he is first found standing
// away, and each next one twice as long after the last: 3, 6 and 12 minutes.
func TestEnRouteCheck_Pacing(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.workerWaits()
	s.walkOff()
	s.takeTurn(s.now)
	from := s.now
	want := []time.Duration{90 * time.Second, 3 * time.Minute, 6 * time.Minute, 12 * time.Minute}
	for i, gap := range want {
		at, ok := s.sweepUntilWoken(from, from.Add(31*time.Minute))
		if !ok {
			t.Fatalf("wake %d: none; %s", i+1, s.describe())
		}
		if got := at.Sub(from); got != gap {
			t.Errorf("wake %d came %v after the last, want %v", i+1, got, gap)
		}
		s.takeTurn(at)
		from = at
	}
}

// Walk table: no wake within 90 s of his last turn, even once the pacing is due.
func TestEnRouteCheck_NotJustAfterATurn(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.workerWaits()
	s.walkOff()
	s.takeTurn(s.now)
	s.sweep(s.now) // first found standing away: the first wake is due at +90 s
	s.takeTurn(s.now.Add(80 * time.Second))
	at, ok := s.sweepUntilWoken(s.now.Add(90*time.Second), s.now.Add(10*time.Minute))
	if !ok {
		t.Fatalf("never woken; %s", s.describe())
	}
	if want := s.now.Add(180 * time.Second); !at.Equal(want) {
		t.Errorf("woken %v after he stopped, want %v (the first sweep 90 s after his turn at +80 s)", at.Sub(s.now), want.Sub(s.now))
	}
}

// Walk table: a walk pauses the check and keeps the level and the due time. He is
// not woken while he walks. When he stops, the wake already due comes once his
// arrival turn is 90 s old, and the kept level sets the delay after it.
func TestEnRouteCheck_WalkPausesAndKeepsLevel(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.workerWaits()
	s.walkOff()
	s.takeTurn(s.now)
	at, ok := s.sweepUntilWoken(s.now, s.now.Add(5*time.Minute))
	if !ok {
		t.Fatalf("no first wake; %s", s.describe())
	}
	s.takeTurn(at)
	before := s.pacing()
	if before.level != 1 {
		t.Fatalf("level after the first wake = %d, want 1", before.level)
	}

	// He walks on. Each sweep during the walk, past the time the next wake was
	// due, holds him.
	s.do(sim.MoveActor(wiWorker, sim.NewPositionDestination(sim.Position{X: ecAway.X + 8, Y: ecAway.Y}), false, at))
	late := before.next.Add(time.Minute)
	s.sweep(late)
	if s.hasEnRouteCheck() {
		t.Fatalf("woken while he walks; %s", s.describe())
	}
	if p := s.pacing(); p.level != before.level || !p.next.Equal(*before.next) {
		t.Errorf("the walk changed the pacing: level %d next %v, want %d %v", p.level, p.next, before.level, before.next)
	}
	s.tickUntil("worker stops again", 60, wiWorkerStill)
	s.takeTurn(late) // his arrival where he stopped
	at2, ok := s.sweepUntilWoken(late, late.Add(10*time.Minute))
	if !ok {
		t.Fatalf("not woken after the walk; %s", s.describe())
	}
	if gap := at2.Sub(late); gap != 90*time.Second {
		t.Errorf("woken %v after his arrival turn, want 90 s (the next wake was already due)", gap)
	}
	if p := s.pacing(); p.level != 2 {
		t.Errorf("level after the second wake = %d, want 2 (the walk kept it)", p.level)
	}
}

// Walk table: the job ends and the check stops. Begun (working), lapsed or called
// off: no more checks, and the pacing is cleared so seek-work starts from its base.
func TestEnRouteCheck_StopsWhenTheJobEnds(t *testing.T) {
	for _, end := range []sim.LaborLedgerState{sim.LaborStateExpired, sim.LaborStateCalledOff, sim.LaborStateFailedUnavailable} {
		t.Run(string(end), func(t *testing.T) {
			s := newEnRouteCheckScene(t, false)
			s.workerWaits()
			s.walkOff()
			s.takeTurn(s.now)
			at, ok := s.sweepUntilWoken(s.now, s.now.Add(5*time.Minute))
			if !ok {
				t.Fatalf("no first wake; %s", s.describe())
			}
			s.takeTurn(at)
			s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
				wiJob(world).State = end
				return nil, nil
			}})
			s.sweep(at.Add(time.Hour))
			if s.hasEnRouteCheck() {
				t.Errorf("an en-route check after the job ended")
			}
			if p := s.pacing(); p.job != 0 || p.level != 0 {
				t.Errorf("pacing after the job ended: job %d level %d, want 0 0", p.job, p.level)
			}
		})
	}

	t.Run("working", func(t *testing.T) {
		s := newEnRouteCheckScene(t, false)
		s.workerWaits()
		s.walkOff()
		s.takeTurn(s.now)
		if _, ok := s.sweepUntilWoken(s.now, s.now.Add(5*time.Minute)); !ok {
			t.Fatalf("no first wake; %s", s.describe())
		}
		s.takeTurn(s.now.Add(5 * time.Minute))
		s.ownerComesIn()
		s.workerStartsJob()
		s.sweep(s.now.Add(time.Hour))
		if s.hasEnRouteCheck() {
			t.Errorf("an en-route check while he works")
		}
		if p := s.pacing(); p.job != 0 {
			t.Errorf("pacing still holds job %d after the job began", p.job)
		}
	})
}

// workerStartsJob walks the worker back to the farm with the owner in, and lets the
// job begin.
func (s *walkInScene) workerStartsJob() {
	s.t.Helper()
	s.do(sim.MoveActor(wiWorker, sim.NewStructureVisitDestination(wiFarm), false, s.now))
	s.tickUntil("job starts", 80, func(world *sim.World) bool {
		return wiJob(world).State == sim.LaborStateWorking
	})
}

// Walk table: asleep or resting, he is not woken. Neither kind of wake is one that
// cuts a rest short, so a stamp would only waste the slot and the pacing.
func TestEnRouteCheck_NotAsleepOrResting(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(wk *sim.Actor, now time.Time)
	}{
		{"asleep", func(wk *sim.Actor, _ time.Time) { wk.State = sim.StateSleeping }},
		{"resting", func(wk *sim.Actor, _ time.Time) { wk.State = sim.StateResting }},
		{"on a break", func(wk *sim.Actor, now time.Time) { u := now.Add(time.Hour); wk.BreakUntil = &u }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newEnRouteCheckScene(t, false)
			s.workerWaits()
			s.walkOff()
			s.takeTurn(s.now)
			s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
				tc.set(world.Actors[wiWorker], s.now)
				return nil, nil
			}})
			if _, ok := s.sweepUntilWoken(s.now, s.now.Add(20*time.Minute)); ok {
				t.Errorf("woken while %s", tc.name)
			}
		})
	}
}

// Walk table: eco mode does not hold the check back. Nobody watches, yet an
// employer waits on him and the deadline voids the job.
func TestEnRouteCheck_EcoModeWakesAtFullSpeed(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.EcoEnabled = true
		return nil, nil
	}})
	if !s.holds(func(world *sim.World) bool { return !sim.AudienceActive(world, s.now) }) {
		t.Fatal("setup: eco must be engaged (no audience)")
	}
	s.workerWaits()
	s.walkOff()
	s.takeTurn(s.now)
	at, ok := s.sweepUntilWoken(s.now, s.now.Add(5*time.Minute))
	if !ok {
		t.Fatalf("not woken under eco; %s", s.describe())
	}
	if gap := at.Sub(s.now); gap != 90*time.Second {
		t.Errorf("first wake under eco %v after he stopped, want 90 s", gap)
	}
}

// Walk table: a new en-route job after an earlier one. The pacing the earlier job
// built up does not carry over: the new job's first check comes 90 s after he is
// found standing away, at the first level.
func TestEnRouteCheck_NewJobStartsFresh(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.workerWaits()
	s.walkOff()
	s.takeTurn(s.now)
	from := s.now
	for i := 0; i < 3; i++ {
		at, ok := s.sweepUntilWoken(from, from.Add(15*time.Minute))
		if !ok {
			t.Fatalf("wake %d: none; %s", i+1, s.describe())
		}
		s.takeTurn(at)
		from = at
	}
	if p := s.pacing(); p.level != 3 || p.job != wiLabor {
		t.Fatalf("setup: level %d job %d after three checks, want 3 and job %d", p.level, p.job, wiLabor)
	}

	// The first job is called off and he takes another for her, again en route.
	const second = sim.LaborID(2)
	s.do(sim.Command{Fn: func(world *sim.World) (any, error) {
		wiJob(world).State = sim.LaborStateCalledOff
		acc := from
		world.LaborLedger[second] = &sim.LaborOffer{
			ID: second, WorkerID: wiWorker, EmployerID: wiOwner,
			Reward: 10, DurationMin: 240, State: sim.LaborStateEnRoute,
			AcceptedAt: &acc, EnRouteDeadline: acc.Add(sim.LaborEnRouteWaitDefault),
		}
		return nil, nil
	}})
	at, ok := s.sweepUntilWoken(from.Add(2*time.Minute), from.Add(20*time.Minute))
	if !ok {
		t.Fatalf("no check for the new job; %s", s.describe())
	}
	if gap := at.Sub(from.Add(2 * time.Minute)); gap != 90*time.Second {
		t.Errorf("first check for the new job %v after he was found standing, want 90 s", gap)
	}
	if p := s.pacing(); p.level != 1 || p.job != second {
		t.Errorf("after the new job's first check: level %d job %d, want 1 and job %d", p.level, p.job, second)
	}
}

// Walk table: the job lapses at its deadline through the real ledger sweep, with
// the worker still away. No check after that, and the pacing is cleared.
func TestEnRouteCheck_StopsWhenTheJobLapses(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.workerWaits()
	s.walkOff()
	s.takeTurn(s.now)
	deadline := s.read(func(world *sim.World) any { return wiJob(world).EnRouteDeadline }).(time.Time)
	if _, ok := s.sweepUntilWoken(s.now, deadline); !ok {
		t.Fatalf("no check before the deadline; %s", s.describe())
	}
	s.takeTurn(deadline)
	s.do(sim.EvaluateLaborLedgerSweep(deadline))
	if st := s.read(func(world *sim.World) any { return wiJob(world).State }).(sim.LaborLedgerState); st != sim.LaborStateFailedUnavailable {
		t.Fatalf("setup: the ledger sweep at the deadline left the job %q, want %q", st, sim.LaborStateFailedUnavailable)
	}
	// The lapse notice brings a turn of its own. Play it, so that what holds the
	// check back below is the lapse and not a pending turn or the recent-turn hold.
	s.takeTurn(deadline)
	if _, ok := s.sweepUntilWoken(deadline.Add(2*time.Minute), deadline.Add(30*time.Minute)); ok {
		t.Errorf("an en-route check after the job lapsed")
	}
	if p := s.pacing(); p.job != 0 {
		t.Errorf("pacing still holds job %d after the lapse", p.job)
	}
}

// Walk table: back at the wait spot after a check. He is not checked while he
// waits there, past the due time; the job, the level and the due time are kept, and
// when he walks off again the wake already due comes 90 s after his arrival turn.
func TestEnRouteCheck_BackAtTheSpotKeepsPacing(t *testing.T) {
	s := newEnRouteCheckScene(t, false)
	s.workerWaits()
	s.walkOff()
	s.takeTurn(s.now)
	at, ok := s.sweepUntilWoken(s.now, s.now.Add(5*time.Minute))
	if !ok {
		t.Fatalf("no first wake; %s", s.describe())
	}
	s.takeTurn(at)
	before := s.pacing()

	s.workerWaits()
	s.takeTurn(at)
	if _, ok := s.sweepUntilWoken(at, before.next.Add(10*time.Minute)); ok {
		t.Fatalf("checked at the wait spot; %s", s.describe())
	}
	if p := s.pacing(); p.job != before.job || p.level != before.level || !p.next.Equal(*before.next) {
		t.Errorf("the stay at the spot changed the pacing: %+v, want %+v", p, before)
	}

	back := before.next.Add(10 * time.Minute)
	s.walkOff()
	s.takeTurn(back)
	at2, ok := s.sweepUntilWoken(back, back.Add(10*time.Minute))
	if !ok {
		t.Fatalf("not checked after he left the spot again; %s", s.describe())
	}
	if gap := at2.Sub(back); gap != 90*time.Second {
		t.Errorf("checked %v after his arrival turn, want 90 s", gap)
	}
	if p := s.pacing(); p.level != before.level+1 {
		t.Errorf("level %d after the next check, want %d", p.level, before.level+1)
	}
}
