package villagelink

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// join.go — how this village stands with a coordinator, and how that changes while the engine
// runs (LLM-1638). What the coordinator does with a request is in package coordinator
// (requests.go).
//
//   - To ask is to log in. The village makes a key and logs in with it, again and again, and the
//     login succeeds when the owner of the coordinator has approved it.
//   - Run is the only goroutine that changes anything here: the state, the file and the
//     connection. A route gives it an order and waits for its answer, and what the coordinator
//     says goes to it too. It is never the goroutine of the world: a handler of the link may be
//     waiting for the world, and Run waits for that handler before it goes on. The two would wait
//     for each other for ever.
//   - First the file and then the connection. So a crash in between leaves something that can be
//     gone on with.

const (
	// askAgainAfter is how long an admin waits after a refusal. It is a rule of this engine
	// alone, so that nobody nags.
	askAgainAfter = 24 * time.Hour
	// worldPatience is how long Run waits for the world, to take the setting or to say who is
	// between two villages. A world that stands still must not hold up all other orders.
	worldPatience = 10 * time.Second
)

// Why an order is not carried out. The words are for the admin.
var (
	ErrNotNow    = errors.New("this village has a coordinator already, or is asking one. Leave it first")
	ErrNothing   = errors.New("there is nothing to ask again now")
	ErrNoPlace   = errors.New("this engine has no place to keep the key (STATE_DIRECTORY)")
	ErrNoAddress = errors.New("this engine does not know the address of its own village (VILLAGE_ADDRESS)")
	ErrNoID      = errors.New("this village has no id")
	ErrNotStored = errors.New("the server could not store it, so nothing has changed. Try again")
	ErrStopped   = errors.New("the engine is stopping")
)

// ErrLeaveFirst: the village still has another coordinator.
type ErrLeaveFirst struct{ Host string }

func (e ErrLeaveFirst) Error() string {
	return fmt.Sprintf("this village belongs to %s. Leave it first, or ask it again", e.Host)
}

// ErrOldSigns: the road signs were set under another coordinator, where the ids that they lead to
// belonged to villages that the owner had chosen.
type ErrOldSigns struct{ Host string }

func (e ErrOldSigns) Error() string {
	if e.Host == "" { // the file is gone, and nobody knows it any more
		return "this village has road signs that lead to other villages, and nobody knows at which coordinator these are. Take them away first"
	}
	return fmt.Sprintf("the road signs of this village still lead to villages at %s. Take them away first, or join %s again", e.Host, e.Host)
}

// ErrTooEarly: the owner of the coordinator has refused the village a short time ago.
type ErrTooEarly struct{ At time.Time }

func (e ErrTooEarly) Error() string {
	return "the owner has refused this village. You can ask again a day after that"
}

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

// ErrTravelers: nobody can leave a coordinator while somebody is between two villages.
type ErrTravelers struct{ Between }

func (ErrTravelers) Error() string {
	return "somebody is between two villages. This village can leave when all of its people are home and no guest is here"
}

// Membership is what an admin can read of all this. The key is not in it.
type Membership struct {
	State   State
	Address string // of the coordinator, as from ParseAddress
	Since   time.Time
	// Code is what the owner of the coordinator needs to approve this village, or "" when none
	// is needed now.
	Code       string
	AnswerRead bool
	// AskAgainAt is when a refused village may ask again, or zero.
	AskAgainAt time.Time
}

// Membership is the state now.
func (l *Link) Membership() Membership {
	if l == nil {
		return Membership{State: None, AnswerRead: true}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	m := Membership{State: l.member.State, Address: l.member.Address, Since: l.member.Since, Code: l.code, AnswerRead: l.member.AnswerRead}
	if m.State == Declined {
		m.AskAgainAt = m.Since.Add(askAgainAfter)
	}
	return m
}

// InUse reports whether there is a coordinator that the village is connected to, or tries to be.
func (l *Link) InUse() bool { return l.Membership().State.tries() }

// Proof answers the coordinator's question whether this engine is really at its address. It is
// good at our own coordinator and at no other one. false: none is in use, so nobody asks that.
// Any goroutine may call it.
func (l *Link) Proof(nonce string) (proof string, ok bool) {
	if l == nil {
		return "", false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.target == nil {
		return "", false
	}
	hash, err := wire.HashKey(l.target.key.text())
	if err != nil {
		return "", false
	}
	return wire.Proof(hash, HostOf(l.target.address), nonce), true
}

// target is a coordinator to connect to. It never changes: another one is another value.
type target struct {
	address string
	key     Key
	stop    context.CancelFunc
	done    chan struct{} // closed when nothing of it runs any more
}

// news is what the coordinator has said since Run looked last. Under Link.mu.
type news struct {
	linked  bool   // it took the village
	refused string // and after that it refused it, with this reason
}

type order struct {
	do   func(ctx context.Context) error
	done chan error // has room for the answer
}

// order gives Run something to do, and waits. When ctx ends first, it is done all the same.
func (l *Link) order(ctx context.Context, do func(ctx context.Context) error) error {
	o := order{do, make(chan error, 1)}
	select {
	case l.orders <- o:
	case <-l.over:
		return ErrStopped
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-o.done:
		return err
	case <-l.over:
		select { // both can be ready
		case err := <-o.done:
			return err
		default:
			return ErrStopped
		}
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Join asks a coordinator to let this village in. address is from ParseAddress. key is from an
// invitation, or none: then the village makes one. With an invitation the owner of the
// coordinator has said yes already, so a new key can also take the place of the one in use.
func (l *Link) Join(ctx context.Context, address string, key Key) error {
	return l.order(ctx, func(ctx context.Context) error { return l.join(ctx, address, key) })
}

func (l *Link) join(ctx context.Context, address string, key Key) error {
	m := l.member // only Run writes it, so Run reads it without the lock
	invited := !key.none()
	switch {
	case l.config.StateDir == "":
		return ErrNoPlace
	case l.noID():
		return ErrNoID
	case m.State.tries() && (!invited || address != m.Address):
		return ErrNotNow
	case m.Address != "" && address != m.Address:
		return ErrLeaveFirst{HostOf(m.Address)}
	case !invited && l.config.VillageAddress == "":
		return ErrNoAddress
	case !invited && m.State == Declined && l.now().Before(m.Since.Add(askAgainAfter)):
		return ErrTooEarly{m.Since.Add(askAgainAfter)}
	case m.SignsOf != address && l.hasSigns():
		return ErrOldSigns{HostOf(m.SignsOf)}
	}
	if !invited {
		// A key that was refused is burnt. After a time without an answer it is still good, and
		// the owner of the coordinator sees the code that he may have got already.
		if key = m.Key; key.none() {
			var err error
			if key, err = NewKey(wire.NewKey()); err != nil {
				return err
			}
		}
	}
	return l.become(ctx, membership{State: Asking, Address: address, Key: key, Since: l.now(), AnswerRead: true, SignsOf: m.SignsOf})
}

func (l *Link) hasSigns() bool {
	if l.wishes == nil {
		return false
	}
	villages, known := l.wishes()
	return !known || len(villages) > 0
}

func (l *Link) noID() bool {
	_, err := villagename.ParseID(l.config.VillageID)
	return err != nil
}

// AskAgain asks the same coordinator once more, after it said no, ended the connection, or did
// not answer.
func (l *Link) AskAgain(ctx context.Context) error {
	return l.order(ctx, func(ctx context.Context) error {
		switch l.member.State {
		case Declined, Ended, Unanswered:
			return l.join(ctx, l.member.Address, Key{})
		}
		return ErrNothing
	})
}

// Seen says that an admin has read the last answer of the coordinator.
func (l *Link) Seen(ctx context.Context) error {
	return l.order(ctx, func(context.Context) error {
		if l.member.AnswerRead {
			return nil
		}
		m := l.member
		m.AnswerRead = true
		if !l.store(m) {
			return ErrNotStored
		}
		l.set(m)
		return nil
	})
}

// Leave forgets the coordinator. Nobody is called home by it, so it is refused while somebody is
// between two villages.
func (l *Link) Leave(ctx context.Context) error {
	return l.order(ctx, func(ctx context.Context) error {
		m := l.member
		if m.State == None {
			return nil
		}
		// First without touching anything, because the usual answer to an owner who comes too
		// early must not shut the roads.
		if err := l.nobodyBetween(ctx); err != nil {
			return err
		}
		l.halt()
		// All roads are shut now, so nobody can begin a journey or come in any more, and what the
		// last messages did has been done.
		if err := l.nobodyBetween(ctx); err != nil {
			l.resume(ctx)
			return err
		}
		return l.become(ctx, membership{State: None, Since: l.now(), AnswerRead: true, SignsOf: l.member.SignsOf})
	})
}

func (l *Link) nobodyBetween(ctx context.Context) error {
	if l.between == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, worldPatience)
	defer cancel()
	b, err := l.between(ctx)
	if err != nil {
		return err // nobody knows it, so the village stays
	}
	if len(b.Away)+len(b.Guests) > 0 {
		return ErrTravelers{b}
	}
	return nil
}

// become makes another membership out of this one: the old connection ends, the file is written,
// and the new connection begins. When the file cannot be written, all is as it was.
func (l *Link) become(ctx context.Context, m membership) error {
	l.halt()
	if !l.store(m) {
		l.resume(ctx)
		return ErrNotStored
	}
	moved := l.member.Address != m.Address
	l.set(m)
	log.Printf("village link: the coordinator is %q now, and the state %s", m.Address, m.State)
	l.resume(ctx)
	if moved {
		l.tellSetting(ctx)
	}
	return nil
}

// store writes the file. After an error it looks what is there: the new file can be in its place
// although the last sync failed. If the server then loses its power, the old one can be back, and
// the village goes on from there.
func (l *Link) store(m membership) bool {
	err := l.toDisk(l.config.StateDir, m)
	if err == nil {
		l.unsaved = false
		if m.State != Lost { // it is on the disk for certain, so what was kept is of no use any more
			tidy(l.config.StateDir)
		}
		return true
	}
	log.Printf("village link: the file of the coordinator cannot be written: %v", err)
	there, err := readFile(l.config.StateDir)
	return err == nil && there.State == m.State && there.Address == m.Address && there.Key.text() == m.Key.text() &&
		there.Since.Equal(m.Since) && there.AnswerRead == m.AnswerRead && there.SignsOf == m.SignsOf
}

func (l *Link) set(m membership) {
	l.update(func() {
		l.member = m
		l.status.Address = m.Address
	})
}

// tellSetting gives the address to the settings of the village, where everybody may read it. If
// the world does not take it now, Run tries again, and the next start does it too: see New.
func (l *Link) tellSetting(ctx context.Context) {
	if l.onAddress == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, worldPatience)
	defer cancel()
	err := l.onAddress(ctx, l.member.Address)
	if l.untold = err != nil; l.untold {
		log.Printf("village link: the setting coordinator_address is not written now: %v", err)
	}
}

// halt ends the connection, and returns when nothing of it runs any more.
func (l *Link) halt() {
	t := l.target
	if t == nil {
		return
	}
	t.stop()
	<-t.done
	for _, end := range l.onEnd {
		end()
	}
	l.update(func() {
		// It was let in, and Run has not looked since then: signs could be set there already.
		if l.news.linked {
			l.member.SignsOf = l.member.Address
		}
		l.target, l.code, l.news = nil, "", news{}
		l.requests, l.requestsTold = nil, false
	})
}

// resume connects, when the state is one in which the village has a coordinator.
func (l *Link) resume(ctx context.Context) {
	if l.target != nil || !l.member.State.tries() {
		return
	}
	if l.noID() {
		log.Printf("village link: NO CONNECTION to other villages: %v", ErrNoID)
		l.update(func() { l.status.Problem = ErrNoID.Error() })
		return
	}
	ctx, stop := context.WithCancel(ctx)
	t := &target{address: l.member.Address, key: l.member.Key, stop: stop, done: make(chan struct{})}
	l.update(func() { l.target, l.status.LastFailure, l.status.Since = t, nil, nil })
	go func() {
		defer close(t.done)
		l.keepConnecting(ctx, t)
	}()
}

// Run keeps the village connected with its coordinator, and carries out the orders, until ctx
// ends. When it returns, no handler runs. Call it once.
func (l *Link) Run(ctx context.Context) {
	defer close(l.over)
	defer l.halt()
	ticker := time.NewTicker(l.limits.look)
	defer ticker.Stop()
	l.resume(ctx)
	for ctx.Err() == nil { // with more than one ready, select takes one at random
		select {
		case <-ctx.Done():
			return
		case o := <-l.orders:
			l.hear()
			o.done <- o.do(ctx)
		case <-l.heard:
			l.hear()
		case <-ticker.C:
			l.hear()
			if m := l.member; m.State == Asking && l.now().Sub(m.Since) >= l.limits.unanswered {
				l.turn(Unanswered)
			}
			if l.unsaved && l.store(l.member) {
				l.unsaved = false
			}
			if l.untold {
				l.tellSetting(ctx)
			}
		}
	}
}

// hear works on what the coordinator has said.
func (l *Link) hear() {
	var said news
	l.mu.Lock()
	said, l.news = l.news, news{}
	l.mu.Unlock()
	if said.linked && l.member.State == Asking {
		l.turn(Joined)
	}
	if !l.member.State.tries() {
		return
	}
	switch said.refused {
	case wire.Declined:
		l.turn(Declined)
	case wire.Revoked:
		l.turn(Ended)
	}
}

// turn is a change that comes from the coordinator, or from the time. It has happened, so it
// counts also when the file cannot be written: that is tried again. If the engine starts before
// that, the village asks once more and hears the same.
func (l *Link) turn(to State) {
	m := l.member
	m.State, m.Since, m.AnswerRead = to, l.now(), false
	switch to {
	case Joined:
		m.SignsOf = m.Address
	case Declined, Ended:
		m.Key = Key{} // it is burnt
	}
	if !to.tries() {
		l.halt()
	}
	l.unsaved = !l.store(m)
	l.set(m)
	log.Printf("village link: the state with the coordinator %s is %s now", HostOf(m.Address), to)
}

// told takes what the coordinator said to the present target. It does not wait for Run, which may
// be waiting for the end of this target.
func (l *Link) told(f func(*news)) {
	l.mu.Lock()
	f(&l.news)
	l.mu.Unlock()
	select {
	case l.heard <- struct{}{}:
	default: // Run has not looked yet, and will see this too
	}
}

// now is the clock on the wall: since is from a file. Without the steady clock in it, so that
// two times can be compared.
func (l *Link) now() time.Time { return l.clock().UTC().Round(0).Truncate(time.Millisecond) }
