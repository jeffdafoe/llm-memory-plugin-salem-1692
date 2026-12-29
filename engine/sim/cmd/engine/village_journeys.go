package main

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// village_journeys.go — LLM-1546: between the link to other villages and the journeys of the
// world. What is said and when, and all that makes it safe, is in sim/journey.go. Here a
// message of the link becomes a command of the world, and what the command wants to say goes
// into the link.

// savesApart is the shortest time between two saves that the journeys ask for. Without it
// another village could keep this one busy with saves.
const savesApart = 10 * time.Second

type journeyKeeper struct {
	world *sim.World
	link  *villagelink.Link
	// saveNow makes a checkpoint, like the periodic one.
	saveNow func(context.Context) error
	// wake has room for one value: "a save is wanted".
	wake chan struct{}
	// one lets one command through at a time, together with what it says: the other village
	// must hear things in the order in which they happened here.
	one        sync.Mutex
	complained time.Time // under one
}

func newJourneyKeeper(world *sim.World, link *villagelink.Link, saveNow func(context.Context) error) *journeyKeeper {
	k := &journeyKeeper{world: world, link: link, saveNow: saveNow, wake: make(chan struct{}, 1)}
	for _, kind := range sim.JourneyKinds {
		link.Handle(kind, k.hear)
	}
	return k
}

func (k *journeyKeeper) hear(ctx context.Context, m wire.Message) {
	// The time is taken before the world has its turn, which can be later. For a lease that is
	// the safe side: it begins no later than the ask, and the home answers no earlier.
	k.do(ctx, sim.HearJourney(m.From, m.Kind, m.Body, time.Now()))
}

// saved must run after each good save.
func (k *journeyKeeper) saved(ctx context.Context, cp *sim.CheckpointSnapshot) {
	k.do(ctx, sim.JourneysSaved(cp, time.Now()))
}

// do runs a command of the journeys and says what it wants to say. What does not go out is
// said again later, so an error of the link is nothing.
func (k *journeyKeeper) do(ctx context.Context, cmd sim.Command) {
	k.one.Lock()
	defer k.one.Unlock()
	res, err := k.world.SendContext(ctx, cmd)
	if err != nil {
		// A message that is no message: one line in a minute, for there can be many.
		if ctx.Err() == nil && time.Since(k.complained) >= time.Minute {
			k.complained = time.Now()
			log.Printf("engine: journeys: %v", err)
		}
		return
	}
	step := res.(sim.JourneyStep)
	for _, m := range step.Say {
		if _, err := k.link.Send(m.To, m.Kind, m.Body); errors.Is(err, villagelink.ErrTooBig) {
			log.Printf("engine: journeys: a %s cannot be sent: %v", m.Kind, err) // again and again, so it must be seen
		}
	}
	if step.Save {
		select {
		case k.wake <- struct{}{}:
		default:
		}
	}
}

// run tends the journeys until ctx ends.
func (k *journeyKeeper) run(ctx context.Context) {
	ticker := time.NewTicker(sim.JourneyTick)
	defer ticker.Stop()
	var last time.Time
	var again <-chan time.Time // nil, and so never ready, while no save waits for its time
	save := func() {
		again, last = nil, time.Now()
		if err := k.saveNow(ctx); err != nil && ctx.Err() == nil {
			log.Printf("engine: journeys: the save failed, the next one comes by itself: %v", err)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			k.world.BeatJourneys()
			k.do(ctx, sim.TendJourneys(time.Now()))
		case <-k.wake:
			if wait := savesApart - time.Since(last); wait > 0 {
				if again == nil {
					again = time.After(wait)
				}
				continue
			}
			save()
		case <-again:
			save()
		}
	}
}
