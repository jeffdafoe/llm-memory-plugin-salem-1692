package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// labor_booking_commands_test.go — LLM-1352, the evening of 16 December through the real
// tools' commands: Josiah and Lewis in the Tavern, and a job for the morning.

func bookingFixture(t *testing.T) (*sim.World, func()) {
	t.Helper()
	w, stop := buildLaborWorld(t, offerHuddle, offerScene, []laborActor{
		{id: "josiah", displayName: "Josiah Thorne", coins: 40, huddleID: offerHuddle, workStruct: "store", insideStruct: "tavern"},
		{id: "lewis", displayName: "Lewis Walker", coins: 5, huddleID: offerHuddle, worker: true, insideStruct: "tavern"},
	})
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		opens, closes := 9*60, 21*60
		world.Settings.Location = time.UTC
		world.Actors["josiah"].ScheduleStartMin, world.Actors["josiah"].ScheduleEndMin = &opens, &closes
		return nil, nil
	}}); err != nil {
		stop()
		t.Fatal(err)
	}
	return w, stop
}

// offerState reads one offer, with where Lewis is.
func offerState(t *testing.T, w *sim.World, id sim.LaborID) (o *sim.LaborOffer, lewis sim.Actor) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		o, lewis = sim.CloneLaborOffer(world.LaborLedger[id]), *world.Actors["lewis"]
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	return o, lewis
}

// TestComeMorningIsBooked: either side may make the offer, and the accept moves nobody.
func TestComeMorningIsBooked(t *testing.T) {
	evening := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	opening := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		offer    func() sim.Command
		answerer sim.ActorID
	}{
		{"the owner offers", func() sim.Command {
			return sim.OfferWorkStarting("josiah", "Lewis Walker", 10, nil, 240, sim.LaborStartNextOpening, evening)
		}, "lewis"},
		{"the hand asks", func() sim.Command {
			return sim.SolicitWorkStarting("lewis", "Josiah Thorne", 10, nil, 240, sim.LaborStartNextOpening, evening)
		}, "josiah"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := bookingFixture(t)
			defer stop()
			if _, err := w.Send(tc.offer()); err != nil {
				t.Fatal(err)
			}
			res, err := w.Send(sim.AcceptWork(tc.answerer, 1, evening.Add(time.Minute)))
			if err != nil {
				t.Fatal(err)
			}
			got := res.(sim.LaborAcceptResult)
			if got.State != sim.LaborStateBooked || got.StartsWhen != "tomorrow at 9 in the morning" {
				t.Fatalf("accept = %q, starts %q; want booked for tomorrow at 9", got.State, got.StartsWhen)
			}
			o, lewis := offerState(t, w, 1)
			if o.State != sim.LaborStateBooked || !o.StartsAt.Equal(opening) || !o.EnRouteDeadline.IsZero() {
				t.Errorf("offer = %q starts %v deadline %v, want booked for %v and no deadline", o.State, o.StartsAt, o.EnRouteDeadline, opening)
			}
			if lewis.MoveIntent != nil || lewis.CurrentHuddleID != offerHuddle || lewis.State == sim.StateLaboring {
				t.Errorf("Lewis was moved by a promise for the morning: walk %v, huddle %q, state %q", lewis.MoveIntent, lewis.CurrentHuddleID, lewis.State)
			}
			// The half hour that voided labor 38 and 39.
			if _, err := w.Send(sim.EvaluateLaborLedgerSweep(evening.Add(45 * time.Minute))); err != nil {
				t.Fatal(err)
			}
			if o, _ := offerState(t, w, 1); o.State != sim.LaborStateBooked {
				t.Errorf("after 45 minutes the booking is %q", o.State)
			}
		})
	}
}

// TestOfferAnsweredAfterTheOpening: offered for the opening at a minute before it and
// accepted a minute after, it is a job for now.
func TestOfferAnsweredAfterTheOpening(t *testing.T) {
	w, stop := bookingFixture(t)
	defer stop()
	before := time.Date(2026, 12, 17, 8, 59, 0, 0, time.UTC)
	if _, err := w.Send(sim.OfferWorkStarting("josiah", "Lewis Walker", 10, nil, 240, sim.LaborStartNextOpening, before)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Send(sim.AcceptWork("lewis", 1, before.Add(2*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if o, _ := offerState(t, w, 1); o.State != sim.LaborStateEnRoute || !o.StartsAt.IsZero() {
		t.Errorf("state = %q starts %v, want en_route and no later start", o.State, o.StartsAt)
	}
}

// TestAcceptAsksAgainWhenTheWorkBegins: what held when the offer was made may not hold
// when it is answered, up to three minutes later. Nobody is sent off then.
func TestAcceptAsksAgainWhenTheWorkBegins(t *testing.T) {
	beforeClosing := time.Date(2026, 12, 16, 20, 59, 0, 0, time.UTC)
	noon := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	addBooking := func(startsAt time.Time) func(world *sim.World) {
		return func(world *sim.World) {
			world.LaborLedger[77] = &sim.LaborOffer{ID: 77, WorkerID: "lewis", EmployerID: "hannah",
				State: sim.LaborStateBooked, DurationMin: 240, StartsAt: startsAt}
		}
	}
	cases := []struct {
		name      string
		start     sim.LaborStart
		at        time.Time
		meanwhile func(world *sim.World)
		want      sim.LaborLedgerState
	}{
		{"for now, and the shop shuts", sim.LaborStartNow, beforeClosing, nil, sim.LaborStateFailedUnavailable},
		{"for the morning, and the shop shuts", sim.LaborStartNextOpening, beforeClosing, nil, sim.LaborStateBooked},
		{"for now, and another job is promised too soon after it", sim.LaborStartNow, noon, addBooking(noon.Add(4 * time.Hour)), sim.LaborStateFailedUnavailable},
		{"for now, and another is promised for tomorrow", sim.LaborStartNow, noon, addBooking(noon.Add(21 * time.Hour)), sim.LaborStateEnRoute},
		{"for the morning, and the hand has promised it elsewhere", sim.LaborStartNextOpening, noon, addBooking(noon.Add(21 * time.Hour)), sim.LaborStateFailedUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := bookingFixture(t)
			defer stop()
			if _, err := w.Send(sim.OfferWorkStarting("josiah", "Lewis Walker", 10, nil, 240, tc.start, tc.at)); err != nil {
				t.Fatal(err)
			}
			if tc.meanwhile != nil {
				if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { tc.meanwhile(world); return nil, nil }}); err != nil {
					t.Fatal(err)
				}
			}
			res, err := w.Send(sim.AcceptWork("lewis", 1, tc.at.Add(2*time.Minute)))
			if err != nil {
				t.Fatal(err)
			}
			if got := res.(sim.LaborAcceptResult).State; got != tc.want {
				t.Errorf("accept = %q, want %q", got, tc.want)
			}
		})
	}
}
