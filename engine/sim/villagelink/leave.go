package villagelink

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// leave.go — this village leaves its coordinator (LLM-1638). It takes some seconds, or about 20
// minutes while somebody is between two villages and the others do not answer.
//
//  1. The state is Leaving, in the file too, so that it goes on after a new start of the engine.
//  2. The world is told. From then on nobody can go or come in any more.
//  3. Everybody is called home, again and again, until nobody is between two villages. How, and what
//     may never happen, is the world's part (sim/journey_leave.go).
//  4. The village is saved, with everybody at home. Before that nothing goes on: after a crash
//     somebody would be away again, and nobody could call him.
//  5. The coordinator is told, and answers by closing the connection (wire.Leave).
//  6. The state is None.
//
// Only Run does any of it, one step at a time, so whatever else it has to do goes on in between.
// Each step can be done twice: after a new start all of them come again.

// ErrLeaving: nothing else can begin before that is done.
var ErrLeaving = errors.New("this village is just leaving its coordinator. Wait until that is done")

// Between is who is between two villages: our own people who are away, and guests.
type Between struct {
	Away   []Traveler `json:"away"`
	Guests []Traveler `json:"guests"`
}

// Traveler is one of them. Village is the other one of the two.
type Traveler struct {
	Name    string `json:"name"`
	Village string `json:"village"`
}

// farewell is what Run remembers of step 3 to 5. After a new start it begins again.
type farewell struct {
	saved  bool      // step 4 is done
	synced bool      // and the state Leaving is on the disk for certain
	began  time.Time // when step 5 began, by the steady clock
	on     *session  // the connection on which the coordinator was told last
	// left: the key is not good any more, so nobody need be told, and nobody can be.
	left bool
}

// SetHomeward sets who calls everybody home, and who saves the village. call is asked again and
// again; since is when the leaving began. It returns true when nobody is between two villages any
// more, and nothing is waited for. Call it before Run.
func (l *Link) SetHomeward(call func(ctx context.Context, since time.Time) (done bool, err error), save func(ctx context.Context) error) {
	l.callHome, l.saveVillage = call, save
}

// Leave begins to leave the coordinator, or forgets it at once when there is nothing to do for
// that. Nobody can call it off.
func (l *Link) Leave(ctx context.Context) error {
	return l.order(ctx, l.leave)
}

func (l *Link) leave(ctx context.Context) error {
	m := l.member
	switch m.State {
	case None, Leaving:
		return nil
	case Joined:
	default:
		// It has no roads, so nobody can go away or come in now. But somebody can still be away
		// from the time when it had some.
		l.halt()
		nobody, err := l.nobodyBetween(ctx)
		if err == nil && nobody {
			// The last one may have come home a moment ago. After a crash before the next save he would
			// be away again, and nobody would call him any more.
			if err := l.saveForGood(ctx); err != nil {
				log.Printf("village link: the village cannot be saved, so it does not leave now: %v", err)
				l.resume(ctx)
				return ErrNotStored
			}
			return l.become(ctx, membership{State: None, Since: l.now(), AnswerRead: true})
		}
		l.resume(ctx)
		if err != nil {
			return err // nobody knows it, so all stays as it is
		}
	}
	// The connection stays: the people come home through it.
	m.State, m.Since, m.AnswerRead = Leaving, l.now(), true
	if !l.store(m) {
		return ErrNotStored
	}
	l.set(m)
	l.goodbye = farewell{}
	log.Printf("village link: this village leaves the coordinator %s", HostOf(m.Address))
	l.tellWorld(ctx) // if it does not take it now, it hears it in the next step, before anything else
	return nil       // Run goes on with it
}

func (l *Link) nobodyBetween(ctx context.Context) (bool, error) {
	if l.between == nil {
		return true, nil
	}
	ctx, cancel := context.WithTimeout(ctx, worldPatience)
	defer cancel()
	b, err := l.between(ctx)
	return len(b.Away)+len(b.Guests) == 0, err
}

// goOnLeaving does the next steps, as far as they can be done now.
func (l *Link) goOnLeaving(ctx context.Context) {
	if l.member.State != Leaving {
		return
	}
	if l.untold {
		if l.tellWorld(ctx); l.untold {
			return
		}
	}
	g := &l.goodbye
	if !g.saved {
		if done, err := l.homeward(ctx); err != nil || !done {
			if err != nil && ctx.Err() == nil {
				l.lines.printf("village link: the world cannot call everybody home now, it is tried again: %v", err)
			}
			return
		}
		if err := l.saveForGood(ctx); err != nil {
			if ctx.Err() == nil {
				l.lines.printf("village link: everybody is at home, and the village cannot be saved, it is tried again: %v", err)
			}
			return
		}
		g.saved = true
	}
	// The file is written once more before the coordinator hears it, and also after a new start: the
	// engine before may have died when only the sync had failed. After a loss of power the old file
	// could be back then. With the state joined and a key that has ended the village would ask to join
	// again.
	if !g.synced {
		if !l.store(l.member) || l.unsynced {
			return
		}
		g.synced = true
	}
	over, confirmed := l.sayGoodbye(ctx)
	if !over || ctx.Err() != nil {
		return
	}
	m := membership{State: None, Since: l.now(), AnswerRead: confirmed}
	if !confirmed {
		m.Unconfirmed = l.member.Address
		log.Printf("village link: %s has not confirmed that this village has left. Its key may still be valid there", HostOf(m.Unconfirmed))
	}
	_ = l.become(ctx, m) // when it cannot be stored, the next step tries it again
}

func (l *Link) homeward(ctx context.Context) (done bool, err error) {
	if l.callHome == nil {
		return true, nil
	}
	ctx, cancel := context.WithTimeout(ctx, worldPatience)
	defer cancel()
	return l.callHome(ctx, l.member.Since)
}

func (l *Link) saveForGood(ctx context.Context) error {
	if l.saveVillage == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, savePatience)
	defer cancel()
	return l.saveVillage(ctx)
}

// savePatience is how long one try to save the village may take.
const savePatience = time.Minute

// sayGoodbye tells the coordinator. over is true when nothing more is to be waited for, and
// confirmed when the key is known to be of no use any more.
func (l *Link) sayGoodbye(ctx context.Context) (over, confirmed bool) {
	g := &l.goodbye
	if g.left || l.member.Key.none() {
		return true, true
	}
	l.mu.Lock()
	s := l.session
	l.mu.Unlock()
	if g.began.IsZero() {
		g.began = time.Now()
		if s == nil {
			// The next try could be a minute away. A new target tries at once.
			l.halt()
			l.resume(ctx)
		}
	}
	if s != nil && s != g.on && l.queueLeave(s) {
		g.on = s
	}
	return time.Since(g.began) >= l.limits.goodbye, false
}

// queueLeave puts the frame behind all that waits to go out: the last word to another village about
// somebody who is home now can be among that.
func (l *Link) queueLeave(s *session) bool {
	frame, err := wire.Encode(wire.Leave{Type: wire.TypeLeave})
	if err != nil {
		panic(err) // it is one word
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	select {
	case s.out <- message{size: len(frame), frame: frame}:
		s.outBytes += len(frame)
		return true
	default:
		return false // it is full, and the next step tries it again
	}
}

// hearWhileLeaving takes what the coordinator has said. A key that it does not know is as good as an
// answer: it has stored that we left, and the answer was lost. It is the same when its owner has
// ended the key meanwhile. The people who are still away come home by the clocks then.
func (l *Link) hearWhileLeaving(said news) {
	switch {
	case said.left:
	case said.refused == wire.WrongKey, said.refused == wire.Revoked, said.refused == wire.Declined:
	default:
		return
	}
	l.goodbye.left = true
	l.halt()
}
