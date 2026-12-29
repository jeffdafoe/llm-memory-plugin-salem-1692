package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// village_minds.go — LLM-1549: between the link and the minds of the villagers who are in
// another village. What is in the messages is in handlers/mind_road.go, and who may ask for
// whom in sim/traveler_mind.go. This file waits for answers, at the host, and lets the calls
// run beside the link, at home: a handler of the link must return at once, or the leases of
// the journeys wait behind a call to a model.

const (
	// mindsAtOnce is for how many trips one other village may ask at the same time.
	mindsAtOnce = 8
	// callsInLine is how many messages about one trip may wait. A good host has two at most:
	// what the last tools of a turn said, and the first call of the next one.
	callsInLine = 3
)

// errNoAnswer: the road is shut, or the coordinator did not take the call.
var errNoAnswer = errors.New("no answer will come")

type mindKeeper struct {
	link   *villagelink.Link
	status func() (villagelink.Status, <-chan struct{}) // of the link
	home   *handlers.HomeMind

	mu      sync.Mutex
	waiting map[string]waitingMind // at the host: by the id of the call
	lines   map[mindLine][]mindMessage
	running sync.WaitGroup
}

type waitingMind struct {
	village, session string
	// answer has room for one value, and is closed when none will come.
	answer chan handlers.MindAnswer
}

// mindLine is the calls about one trip, which are worked on one after the other.
type mindLine struct{ village, trip string }

type mindMessage struct {
	wire.Message
	at time.Time
	// ctx is that of the connection on which it came. When that has ended, nobody can get the
	// answer any more.
	ctx context.Context
}

func newMindKeeper(world *sim.World, link *villagelink.Link, client llm.Client, searcher llm.MemorySearcher, writer llm.MemoryWriter) (*mindKeeper, error) {
	find := func(ctx context.Context, village, trip, turn string, look bool) (sim.TravelerMind, error) {
		res, err := world.SendContext(ctx, atItsTurn(func(now time.Time) sim.Command {
			return sim.TravelerThinks(village, trip, turn, look, now)
		}))
		if err != nil {
			return sim.TravelerMind{}, err
		}
		return res.(sim.TravelerMind), nil
	}
	home, err := handlers.NewHomeMind(client, searcher, writer, find)
	if err != nil {
		return nil, err
	}
	k := &mindKeeper{link: link, status: link.Status, home: home, waiting: map[string]waitingMind{}, lines: map[mindLine][]mindMessage{}}
	link.Handle(wire.MindCall, k.called)
	link.Handle(wire.MindResults, k.called)
	link.Handle(wire.MindAnswer, k.answered)
	link.OnRefused(func(_ context.Context, r wire.Refused) { k.end(r.ID, r.To, "", nil) })
	return k, nil
}

// Ask implements handlers.MindRoad.
func (k *mindKeeper) Ask(ctx context.Context, village string, call handlers.MindCall) (handlers.MindAnswer, error) {
	status, changed := k.status()
	session := openSession(status, village)
	mine := waitingMind{village: village, session: session, answer: make(chan handlers.MindAnswer, 1)}
	// Under the lock, or the answer could be here before anybody waits for it.
	k.mu.Lock()
	id, err := k.link.SendIn(village, session, wire.MindCall, call)
	if err != nil {
		k.mu.Unlock()
		if errors.Is(err, villagelink.ErrTooBig) {
			return k.home.TooBig(handlers.MindAnswer{}), nil
		}
		return handlers.MindAnswer{}, err
	}
	k.waiting[id] = mine
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		defer k.mu.Unlock()
		delete(k.waiting, id)
	}()
	for {
		select {
		case answer, ok := <-mine.answer:
			if !ok {
				return handlers.MindAnswer{}, errNoAnswer
			}
			return answer, nil
		case <-ctx.Done():
			return handlers.MindAnswer{}, ctx.Err()
		case <-changed:
			// With a new session of the road, all that was on its way is lost.
			if status, changed = k.status(); openSession(status, village) != session {
				return handlers.MindAnswer{}, errNoAnswer
			}
		}
	}
}

// openSession is the session of the open road to a village, or "".
func openSession(s villagelink.Status, village string) string {
	i := slices.IndexFunc(s.Roads, func(r wire.Road) bool { return r.Open && r.VillageID == village })
	if i < 0 {
		return ""
	}
	return s.Roads[i].Session
}

// Tell implements handlers.MindRoad.
func (k *mindKeeper) Tell(village string, call handlers.MindCall) {
	_, _ = k.link.Send(village, wire.MindResults, call)
}

func (k *mindKeeper) answered(_ context.Context, m wire.Message) {
	var answer handlers.MindAnswer
	if json.Unmarshal(m.Body, &answer) != nil {
		k.end(m.ID, m.From, m.Session, nil)
		return
	}
	k.end(m.ID, m.From, m.Session, &answer)
}

// end gives an answer to whoever waits for it, once. nil: there is none. session is that of the
// answer, or "" if the coordinator says it.
func (k *mindKeeper) end(id, village, session string, answer *handlers.MindAnswer) {
	k.mu.Lock()
	defer k.mu.Unlock()
	w, ok := k.waiting[id]
	if !ok || w.village != village || session != "" && session != w.session {
		return // too late, a second time, or from somebody who was not asked
	}
	delete(k.waiting, id)
	if answer != nil {
		w.answer <- *answer
		return
	}
	close(w.answer)
}

// called puts a call of another village behind those about the same trip.
func (k *mindKeeper) called(ctx context.Context, m wire.Message) {
	var is struct {
		Trip string `json:"trip"`
	}
	_ = json.Unmarshal(m.Body, &is) // HomeMind says what is wrong with it
	// In its usual spelling, or one trip would have two lines. All that is no trip has one.
	trip, _ := villagename.ParseID(is.Trip)
	line := mindLine{m.From, trip}
	k.mu.Lock()
	defer k.mu.Unlock()
	waits, works := k.lines[line]
	at := 0
	for other := range k.lines {
		if other.village == m.From {
			at++
		}
	}
	if len(waits) >= callsInLine || !works && at >= mindsAtOnce {
		if m.Kind == wire.MindCall {
			_ = k.link.Reply(m, wire.MindAnswer, k.home.Busy(m.Body))
		}
		return
	}
	k.lines[line] = append(waits, mindMessage{m, time.Now(), ctx})
	if !works {
		k.running.Go(func() { k.work(line) })
	}
}

// work answers the calls about one trip until none is left.
func (k *mindKeeper) work(line mindLine) {
	for {
		k.mu.Lock()
		waits := k.lines[line]
		if len(waits) == 0 {
			delete(k.lines, line)
			k.mu.Unlock()
			return
		}
		m := waits[0]
		k.lines[line] = waits[1:]
		k.mu.Unlock()
		k.do(m)
	}
}

func (k *mindKeeper) do(m mindMessage) {
	ctx, cancel := context.WithDeadline(m.ctx, m.at.Add(handlers.MindBudget))
	defer cancel()
	ctx, done := k.whileOpen(ctx, m.From, m.Session)
	defer done()
	if ctx.Err() != nil {
		return // it waited too long, and nobody can get an answer
	}
	if m.Kind == wire.MindResults {
		k.home.Hear(ctx, m.From, m.Body)
		return
	}
	answer := k.home.Answer(ctx, m.From, m.Body)
	if err := k.link.Reply(m.Message, wire.MindAnswer, answer); errors.Is(err, villagelink.ErrTooBig) {
		log.Printf("engine: an answer for a villager who is away cannot be sent: %v", err)
		_ = k.link.Reply(m.Message, wire.MindAnswer, k.home.TooBig(answer))
	}
}

// whileOpen is a context that ends with this session of the road. Nobody gets the answer then,
// so his agent need not be asked. done must be called.
func (k *mindKeeper) whileOpen(ctx context.Context, village, session string) (_ context.Context, done func()) {
	ctx, cancel := context.WithCancel(ctx)
	status, changed := k.status()
	if openSession(status, village) != session {
		cancel()
		return ctx, cancel
	}
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for openSession(status, village) == session {
			select {
			case <-ctx.Done():
				return
			case <-changed:
				status, changed = k.status()
			}
		}
		cancel()
	}()
	return ctx, func() { cancel(); <-watched }
}

// wait returns when no call is worked on any more. Call it when the link has ended.
func (k *mindKeeper) wait() { k.running.Wait() }
