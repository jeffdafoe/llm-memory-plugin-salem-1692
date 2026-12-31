package main

import (
	"context"
	"log"
	"maps"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// village_days.go — LLM-1550: between the link and the days of the villagers who are in another
// village. What is said and when is in sim/visit_days.go. Here is the work outside of the
// world: the host reads the log of the day from its database, and the home gives it to
// llm-memory-api. Both can take seconds, so none of it runs in a handler of the link.

const (
	// daysTick is how often the host looks for a day to tell.
	daysTick = 10 * time.Second
	// dayPushLasts is how long the home waits for llm-memory-api.
	dayPushLasts = 40 * time.Second
	// dayRest is how long nothing is taken from a village after llm-memory-api did not take a
	// day of it. A good host says it again in five minutes.
	dayRest = time.Minute
	// daysInLine is how many days may wait at home, one of each village.
	daysInLine = 8
)

// visitLog reads what a guest did and heard here. It is pg.SimPushStore.
type visitLog interface {
	DayEvents(ctx context.Context, id sim.ActorID, from, until time.Time) ([]sim.SimDayEvent, error)
}

// visitPush gives a day in another village to llm-memory-api. It is simpush.HTTPPoster.
type visitPush interface {
	PostVisitDay(ctx context.Context, agent, slugPrefix, name, day, village string, events []sim.SimDayEvent) error
}

type dayKeeper struct {
	// do runs a command of the world at its turn, and send puts a message on the road.
	do   func(context.Context, func(now time.Time) sim.Command) (any, error)
	send func(to, kind string, body any) error
	idle func() bool
	// written waits until the writer of the log is done with the rows that the world has given to
	// it, so that log finds them in the table. It is pg.ActionLogRepo.Written.
	written func(context.Context) error
	log     visitLog
	push    visitPush

	line chan wire.Message // at home
	mu   sync.Mutex
	// waits has the villages with a day in the line, and rest until when nothing is taken from
	// one.
	waits  map[string]bool
	rest   map[string]time.Time
	logged time.Time // when pause wrote a line last
}

func newDayKeeper(world *sim.World, link *villagelink.Link, days visitLog, written func(context.Context) error, push visitPush) *dayKeeper {
	k := &dayKeeper{
		do: func(ctx context.Context, cmd func(time.Time) sim.Command) (any, error) {
			return world.SendContext(ctx, atItsTurn(cmd))
		},
		send: func(to, kind string, body any) error {
			_, err := link.Send(to, kind, body)
			return err
		},
		idle:    func() bool { return idle(world, link) },
		written: written, log: days, push: push,
		line: make(chan wire.Message, daysInLine), waits: map[string]bool{}, rest: map[string]time.Time{},
	}
	link.Handle(sim.VisitDayKind, k.hear)
	link.OnEnd(k.drop)
	return k
}

// drop forgets the days that wait, when the village has another coordinator or none. The host
// says them again.
func (k *dayKeeper) drop() {
	for {
		select {
		case m := <-k.line:
			k.mu.Lock()
			delete(k.waits, m.From)
			k.mu.Unlock()
		default:
			return
		}
	}
}

// run works until ctx ends.
func (k *dayKeeper) run(ctx context.Context) {
	var parts sync.WaitGroup
	defer parts.Wait()
	parts.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-k.line:
				k.take(ctx, m)
				k.mu.Lock()
				delete(k.waits, m.From)
				k.mu.Unlock()
			}
		}
	})
	ticker := time.NewTicker(daysTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !k.idle() {
				k.tell(ctx)
			}
		}
	}
}

// tell says the days that are due, at the host. What does not go out is said again later.
func (k *dayKeeper) tell(ctx context.Context) {
	res, err := k.do(ctx, sim.DaysToTell)
	if err != nil {
		return // the engine stops
	}
	days, _ := res.([]sim.DayToTell)
	if len(days) == 0 {
		return
	}
	// The save came first, but the log has a writer of its own, which can be behind. What it
	// has not written now would be missing at his home for good.
	if err := k.written(ctx); err != nil {
		return // the engine stops
	}
	for _, d := range days {
		events, err := k.log.DayEvents(ctx, d.Guest, d.LogFrom(), d.Until)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("engine: the day %s of the guest %s: %v", d.Day, d.Guest, err)
			}
			continue
		}
		if err := k.send(d.To, sim.VisitDayKind, d.Tell(events)); err != nil {
			log.Printf("engine: the day %s of the guest %s cannot be sent now: %v", d.Day, d.Guest, err)
		}
	}
}

// hear puts a day into the line. If there is no room, the host says it again.
func (k *dayKeeper) hear(_ context.Context, m wire.Message) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.waits[m.From] || time.Now().Before(k.rest[m.From]) {
		return
	}
	select {
	case k.line <- m:
		k.waits[m.From] = true
	default:
	}
}

// take works on a day of one of our villagers.
func (k *dayKeeper) take(ctx context.Context, m wire.Message) {
	d, err := sim.ParseVisitDay(m.Body)
	if err != nil {
		k.pause(m.From, err)
		return
	}
	res, err := k.do(ctx, func(now time.Time) sim.Command { return sim.CheckVisitDay(m.From, d.Trip, d.Day, now) })
	if err != nil {
		k.pause(m.From, err)
		return
	}
	is := res.(sim.VisitDayCheck)
	if is.Had {
		_ = k.send(m.From, sim.VisitDayHad, sim.JourneyBody{Trip: d.Trip, Day: d.Day})
	}
	if !is.Take {
		return
	}
	// The log first. It can be given twice without harm, and the facts cannot.
	if events := d.Log(is); len(events) > 0 {
		pushCtx, cancel := context.WithTimeout(ctx, dayPushLasts)
		err := k.push.PostVisitDay(pushCtx, is.Agent, is.SlugPrefix, is.Name, d.Day, is.Village, events)
		cancel()
		if err != nil {
			k.pause(m.From, err)
			return
		}
	}
	if _, err := k.do(ctx, func(now time.Time) sim.Command { return sim.TakeVisitDay(m.From, d.Trip, d.Day, d.People, now) }); err != nil {
		k.pause(m.From, err)
	}
}

// pause takes nothing from this village for a while.
func (k *dayKeeper) pause(village string, why error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	// There can be many villages, and invented ones.
	if now.Sub(k.logged) >= 10*time.Second {
		k.logged = now
		log.Printf("engine: a day of a visit from the village %s is not taken: %v", village, why)
	}
	maps.DeleteFunc(k.rest, func(_ string, until time.Time) bool { return now.After(until) })
	k.rest[village] = now.Add(dayRest)
}
