package main

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// Between the link and the world (LLM-1546): a lease ends in time also when the engine is
// slow. The clock is synctest's.
func TestALeaseEndsInASlowEngine(t *testing.T) {
	const salem = "11111111-1111-4111-8111-111111111111"
	in := sim.GuestArrival{Name: "Tobias Reed", Mark: sim.GuestMark{
		VillageID: salem, VillageName: "Salem", HomeActorID: "33333333-3333-4333-8333-333333333333", Trip: "44444444-4444-4444-8444-444444444444",
	}}
	id, err := sim.GuestActorID(salem, in.Mark.HomeActorID)
	if err != nil {
		t.Fatal(err)
	}
	start := func(t *testing.T, saveNow func(context.Context) error) (*sim.World, *journeyKeeper) {
		repo, _ := mem.NewRepository()
		world, err := sim.LoadWorld(t.Context(), repo)
		if err != nil {
			t.Fatal(err)
		}
		world.Settings.VillageName, world.Settings.VillageID = "Beverly", "22222222-2222-4222-8222-222222222222"
		world.SetVillageRoads([]sim.VillageRoad{{VillageID: salem, Name: "Salem", Open: true, Session: "1"}}, true)
		link := villagelink.New(villagelink.Config{URL: "ws://127.0.0.1:1/link", Key: wire.NewKey(), VillageID: world.Settings.VillageID, VillageName: "Beverly"})
		if _, err := sim.GuestArrives(in, time.Now().UTC()).Fn(world); err != nil {
			t.Fatal(err)
		}
		go world.Run(t.Context())
		return world, newJourneyKeeper(world, link, saveNow)
	}
	is := func(t *testing.T, world *sim.World, when string, held bool) {
		t.Helper()
		got, err := world.Send(sim.Command{Fn: func(w *sim.World) (any, error) { return w.AwayActors[id] != nil, nil }})
		if err != nil {
			t.Fatal(err)
		}
		if got != held {
			t.Errorf("%s: he is held: %v", when, got)
		}
	}

	t.Run("a save hangs", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			hangs := make(chan struct{})
			world, k := start(t, func(ctx context.Context) error {
				close(hangs)
				<-ctx.Done()
				return ctx.Err()
			})
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); k.run(ctx) }()
			k.wake <- struct{}{}
			<-hangs
			is(t, world, "at first", false)
			time.Sleep(2 * sim.JourneyTick) // he has no lease
			is(t, world, "while the save hangs", true)
			cancel()
			<-done
		})
	})
	t.Run("the world is busy when the answer comes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			world, k := start(t, nil)
			run := func(cmd sim.Command) sim.JourneyStep {
				t.Helper()
				res, err := world.Send(cmd)
				if err != nil {
					t.Fatal(err)
				}
				return res.(sim.JourneyStep)
			}
			res, err := world.Send(sim.CheckpointSnapshotCommand())
			if err != nil {
				t.Fatal(err)
			}
			ask := ""
			for _, m := range run(sim.JourneysSaved(res.(*sim.CheckpointSnapshot), time.Now())).Say {
				if m.Kind == "journey_lease" {
					ask = m.Body.Ask
				}
			}
			run(sim.TendJourneys(time.Now()))
			is(t, world, "without an answer", true)
			yes, err := json.Marshal(sim.JourneyBody{Trip: in.Mark.Trip, Ask: ask})
			if err != nil || ask == "" {
				t.Fatal("no ask", err)
			}
			answer := func(busy time.Duration) {
				go func() {
					_, _ = world.Send(sim.Command{Fn: func(*sim.World) (any, error) { time.Sleep(busy); return nil, nil }})
				}()
				time.Sleep(time.Millisecond) // the world has begun with that
				k.hear(t.Context(), wire.Message{From: salem, Kind: "journey_leased", Body: yes})
			}
			answer(sim.LeaseTime)
			is(t, world, "with an answer that is too old when the world comes to it", true)

			// A new ask, and an answer in time. Then the whole machine stops for long, and the
			// first command after it is an ordinary one: he may not have a part in it.
			for _, m := range run(sim.TendJourneys(time.Now())).Say {
				if m.Kind == "journey_lease" {
					yes, _ = json.Marshal(sim.JourneyBody{Trip: in.Mark.Trip, Ask: m.Body.Ask})
				}
			}
			answer(0)
			is(t, world, "with a good answer", false)
			time.Sleep(sim.LeaseTime - time.Second)
			is(t, world, "just before the lease is over", false)
			time.Sleep(time.Second)
			is(t, world, "in the first command after it", true)
		})
	})
}
