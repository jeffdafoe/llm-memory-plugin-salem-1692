package main

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/httpapi"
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
	// looks stores the look of a player who comes in. Nil without a database.
	looks httpapi.SpriteWriter
	// goods stores the goods of other villages in the catalog. Nil without a database.
	goods interface {
		LearnItemKinds(context.Context, []sim.ItemKindDef) error
	}
	// saveNow makes a checkpoint, like the periodic one.
	saveNow func(context.Context) error
	// wake has room for one value: "a save is wanted".
	wake chan struct{}
	// hurry has room for one value too: "somebody waits for what the journeys have to say".
	hurry chan struct{}
	// one lets one command through at a time, together with what it says: the other village
	// must hear things in the order in which they happened here.
	one        sync.Mutex
	complained time.Time // under one
}

func newJourneyKeeper(world *sim.World, link *villagelink.Link, saveNow func(context.Context) error) *journeyKeeper {
	k := &journeyKeeper{world: world, link: link, saveNow: saveNow, wake: make(chan struct{}, 1), hurry: make(chan struct{}, 1)}
	for _, kind := range sim.JourneyKinds {
		link.Handle(kind, k.hear)
	}
	return k
}

// atItsTurn gives a command the time of the moment in which the world works on it, and not of
// that in which it was sent. A world that was busy for long would else take an answer that is
// too old for a good one.
func atItsTurn(cmd func(now time.Time) sim.Command) sim.Command {
	return sim.Command{Fn: func(w *sim.World) (any, error) { return cmd(time.Now()).Fn(w) }}
}

func (k *journeyKeeper) hear(ctx context.Context, m wire.Message) {
	b, err := sim.ReadJourney(m.Kind, m.Body) // here, and not on the time of the world
	if err != nil {
		k.one.Lock()
		defer k.one.Unlock()
		k.complain(err)
		return
	}
	k.do(ctx, atItsTurn(func(now time.Time) sim.Command { return sim.HearJourneyBody(m.From, m.Kind, b, now) }))
}

// complain writes down that a message was no message: one line in a minute, for there can be
// many. It needs one.
func (k *journeyKeeper) complain(err error) {
	if time.Since(k.complained) >= time.Minute {
		k.complained = time.Now()
		log.Printf("engine: journeys: %v", err)
	}
}

// saved must run after each good save.
func (k *journeyKeeper) saved(ctx context.Context, cp *sim.CheckpointSnapshot) {
	k.do(ctx, atItsTurn(func(now time.Time) sim.Command { return sim.JourneysSaved(cp, now) }))
}

// do runs a command of the journeys and says what it wants to say. What does not go out is
// said again later, so an error of the link is nothing.
func (k *journeyKeeper) do(ctx context.Context, cmd sim.Command) {
	k.one.Lock()
	defer k.one.Unlock()
	for next := &cmd; next != nil; {
		next = k.step(ctx, *next)
	}
}

// lookPatience is how long the database has to store a look, or goods of another village. The leases wait for it.
const lookPatience = 5 * time.Second

// step runs one command, and returns the one that must follow it, or nil.
func (k *journeyKeeper) step(ctx context.Context, cmd sim.Command) *sim.Command {
	res, err := k.world.SendContext(ctx, cmd)
	if err != nil {
		if ctx.Err() == nil {
			k.complain(err)
		}
		return nil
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
	if learn := step.Learn; learn != nil {
		stored := false
		if k.goods != nil {
			storing, cancel := context.WithTimeout(ctx, lookPatience)
			err := k.goods.LearnItemKinds(storing, learn.Goods)
			cancel()
			if stored = err == nil; !stored {
				log.Printf("engine: journeys: goods of another village are not stored: %v", err)
			}
		}
		then := atItsTurn(func(now time.Time) sim.Command { return sim.GoodsLearned(*learn, stored, now) })
		return &then
	}
	if step.Dress == nil {
		return nil
	}
	dress, saved := *step.Dress, false
	if k.looks != nil {
		storing, cancel := context.WithTimeout(ctx, lookPatience)
		err := k.looks.UpsertRigSprite(storing, dress.Sprite)
		cancel()
		if saved = err == nil; !saved {
			log.Printf("engine: journeys: the look of a guest is not stored: %v", err)
		}
	}
	then := atItsTurn(func(now time.Time) sim.Command { return sim.GuestDressed(dress, saved, now) })
	return &then
}

// idle reports whether the journeys have nothing to do: the village has no coordinator, nobody is
// between two villages, and nothing from another one is kept for anybody. Then the world need not be asked every few seconds, in all the
// villages that are alone.
func idle(world *sim.World, link *villagelink.Link) bool {
	return !link.InUse() && !world.AnybodyBetweenVillages() && !world.GoodsKept()
}

// lockOne is one.Lock that ends with ctx.
func (k *journeyKeeper) lockOne(ctx context.Context) error {
	for !k.one.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}

// callEverybodyHome is one step of a village that leaves its coordinator. What it wants to say goes
// out at once.
func (k *journeyKeeper) callEverybodyHome(ctx context.Context, since time.Time) (done bool, err error) {
	if err := k.lockOne(ctx); err != nil {
		return false, err
	}
	defer k.one.Unlock()
	res, err := k.world.SendContext(ctx, atItsTurn(func(now time.Time) sim.Command { return sim.CallEverybodyHome(since, now) }))
	if err != nil {
		return false, err
	}
	k.Hurry()
	return res.(bool), nil
}

// between is who is between two villages, for a village that wants to leave its coordinator. It
// waits for its turn: a player whose look is just being stored could come in after the answer.
func (k *journeyKeeper) between(ctx context.Context) (villagelink.Between, error) {
	if err := k.lockOne(ctx); err != nil {
		return villagelink.Between{}, err
	}
	defer k.one.Unlock()
	b := villagelink.Between{Away: []villagelink.Traveler{}, Guests: []villagelink.Traveler{}}
	people, err := k.world.WhoIsBetweenVillages(ctx)
	if err != nil {
		return b, err
	}
	for _, p := range people {
		who := villagelink.Traveler{Name: p.Name, Village: p.Village}
		if p.Guest {
			b.Guests = append(b.Guests, who)
		} else {
			b.Away = append(b.Away, who)
		}
	}
	return b, nil
}

// Hurry lets the journeys say at once what they have to say, and save at once: a player waits.
func (k *journeyKeeper) Hurry() {
	select {
	case k.hurry <- struct{}{}:
	default:
	}
}

// run tends the journeys until ctx ends. The saves have a goroutine of their own: one that
// hangs may not keep a guest here whose lease is over.
func (k *journeyKeeper) run(ctx context.Context) {
	if k.link.InUse() {
		// The coordinator opens no road before the first save after a start (wire.CannotSave), and the
		// periodic one comes a minute later. After an upgrade the people wait for that.
		select {
		case k.wake <- struct{}{}:
		default:
		}
	}
	var saves sync.WaitGroup
	saves.Go(func() { k.runSaves(ctx) })
	defer saves.Wait()
	ticker := time.NewTicker(sim.JourneyTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			k.world.BeatJourneys()
			if !idle(k.world, k.link) {
				k.do(ctx, atItsTurn(sim.TendJourneys))
			}
		case <-k.hurry:
			k.do(ctx, atItsTurn(sim.TendJourneys))
		}
	}
}

// runSaves makes the saves that the journeys ask for.
func (k *journeyKeeper) runSaves(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-k.wake:
		}
		if err := k.saveNow(ctx); err != nil && ctx.Err() == nil {
			log.Printf("engine: journeys: the save failed, the next one comes by itself: %v", err)
		}
		select { // whoever wants one meanwhile leaves a value in wake
		case <-ctx.Done():
			return
		case <-time.After(savesApart):
		}
	}
}
