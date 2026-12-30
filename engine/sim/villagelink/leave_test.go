package villagelink

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// leave_test.go — this village leaves (LLM-1638, part 3): the rows L1, L5 to L8, L10 and S1 to S4 of
// the walk table, as far as they are of the link. Who is called home, and when, is in cmd/engine.

// hasLeft waits until the village has no coordinator, and looks that nothing is left of it.
func (l *Link) hasLeft(t *testing.T, o *owner, dir string) Membership {
	t.Helper()
	m := l.is(t, None)
	if m.Address != "" || m.Code != "" || l.InUse() {
		t.Errorf("after it has left: %+v", m)
	}
	if f := onDisk(t, dir); f.State != None || f.Key != "" || f.Address != "" {
		t.Errorf("the file: %+v", f)
	}
	if !o.quiet() {
		t.Error("it goes on asking")
	}
	if _, err := l.Send(beverly, "talk", 1); err != ErrImpassable {
		t.Errorf("a message after that: %v", err)
	}
	return m
}

// letsGo is a coordinator that knows how a village leaves. frames is what it got.
func (o *owner) letsGo(frames chan<- string, answer func(conn *websocket.Conn)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.talk = func(ctx context.Context, conn *websocket.Conn) {
		for {
			_, frame, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var f struct{ Type, Kind string }
			_ = json.Unmarshal(frame, &f)
			frames <- f.Type + f.Kind
			if f.Type == wire.TypeLeave {
				o.says(wire.Refusal{Refused: wire.WrongKey, Message: "the key is not valid"})
				answer(conn)
				return
			}
		}
	}
}

func saysLeft(conn *websocket.Conn) { _ = conn.Close(websocket.StatusNormalClosure, wire.Left) }

// steps is the world of a village that leaves. What it does is written down, in its order.
type steps struct {
	mu           sync.Mutex
	did          []string
	away, noSave bool
}

func (s *steps) set(f func()) { s.mu.Lock(); defer s.mu.Unlock(); f() }

func (s *steps) all() []string { s.mu.Lock(); defer s.mu.Unlock(); return append([]string{}, s.did...) }

func (s *steps) of(l *Link) {
	did := func(what string) {
		if n := len(s.did); n == 0 || s.did[n-1] != what { // each once in a row
			s.did = append(s.did, what)
		}
	}
	l.OnChange(func(_ context.Context, address string, leaving bool) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		did(map[bool]string{true: "leaving", false: "at " + HostOf(address)}[leaving])
		return nil
	})
	l.SetHomeward(func(_ context.Context, since time.Time) (bool, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if since.IsZero() {
			return false, errors.New("since when?")
		}
		if s.away {
			did("called")
			return false, nil
		}
		did("all home")
		return true, nil
	}, func(context.Context) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.noSave {
			did("not saved")
			return errors.New("the disk is full")
		}
		did("saved")
		return nil
	})
}

func (s *steps) wait(t *testing.T, what string) {
	t.Helper()
	for late := time.Now().Add(patience); ; time.Sleep(time.Millisecond) {
		if did := s.all(); len(did) > 0 && did[len(did)-1] == what {
			return
		}
		if time.Now().After(late) {
			t.Fatalf("it never did %q, only %q", what, s.all())
		}
	}
}

func joined(t *testing.T, o *owner) (l *Link, dir string) {
	t.Helper()
	dir = t.TempDir()
	k, _ := NewKey(key)
	must(t, writeFile(dir, membership{State: Joined, Address: o.url, Key: k, Since: time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC), AnswerRead: true}))
	l, _ = quick(salemIn(dir))
	return l, dir
}

// The whole way, with somebody away and a save that fails at first (S1).
func TestAVillageLeavesItsCoordinator(t *testing.T) {
	logged(t)
	o, frames := newOwner(t, wire.Refusal{}), make(chan string, 100)
	o.letsGo(frames, saysLeft)
	l, dir := joined(t, o)
	world := &steps{away: true, noSave: true}
	world.of(l)
	start(t, l)
	until(t, l, "linked", func(s Status) bool { return s.Linked })

	must(t, l.Leave(t.Context()))
	if m := l.Membership(); m.State != Leaving || m.Address != o.url || !l.InUse() || onDisk(t, dir).State != Leaving || onDisk(t, dir).Key != key {
		t.Errorf("it leaves: %+v", m)
	}
	world.wait(t, "called")
	since := l.Membership().Since
	must(t, l.Leave(t.Context())) // a second time changes nothing
	if err := l.Join(t.Context(), o.url, Key{}); !errors.Is(err, ErrLeaving) {
		t.Errorf("a join meanwhile: %v", err)
	}
	if m := l.Membership(); m.State != Leaving || !m.Since.Equal(since) {
		t.Errorf("after a second order: %+v", m)
	}
	if s, _ := l.Status(); !s.Linked {
		t.Error("the connection is cut, and nobody can be called home")
	}
	world.set(func() { world.away = false })
	world.wait(t, "not saved")
	if n, _ := o.came(); n != 1 || len(frames) != 0 {
		t.Errorf("before the save it came %d times and sent %d frames", n, len(frames))
	}
	// The last word to another village goes out before the goodbye.
	if _, err := l.Send(beverly, "talk", 1); err != nil {
		t.Error(err)
	}
	world.set(func() { world.noSave = false })
	if m := l.hasLeft(t, o, dir); m.Unconfirmed != "" || !m.AnswerRead {
		t.Errorf("%+v", m)
	}
	if first, second := <-frames, <-frames; first != wire.TypeSend+"talk" || second != wire.TypeLeave {
		t.Errorf("the coordinator got %q and %q", first, second)
	}
	world.wait(t, "at ")
	want := []string{"leaving", "called", "all home", "not saved", "all home", "saved", "at "}
	got := world.all()
	for i := 0; i+1 < len(got); { // it tried the save more than once
		if i > 0 && got[i] == "not saved" && got[i-1] == "all home" && i+2 < len(got) && got[i+2] == "not saved" {
			got = append(got[:i], got[i+2:]...)
			continue
		}
		i++
	}
	if len(got) != len(want) {
		t.Fatalf("it did %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("it did %q, want %q", got, want)
		}
	}

	// And it can join again.
	o.says(waits)
	must(t, l.Join(t.Context(), o.url, Key{}))
	until(t, l, "the code", func(Status) bool { return l.Membership().Code != "" })
}

// L5 to L7b: the engine starts again while it leaves. L7: the coordinator has stored it, and nobody
// has heard that. Then a login with the address would be a new request.
func TestLeavingGoesOnAfterANewStart(t *testing.T) {
	logged(t)
	for what, refusal := range map[string]wire.Refusal{"the key is good": {}, "it has ended": {Refused: wire.WrongKey, Message: "not valid"}} {
		t.Run(what, func(t *testing.T) {
			o, frames := newOwner(t, refusal), make(chan string, 100)
			o.letsGo(frames, func(conn *websocket.Conn) { conn.CloseNow() }) // L7b: no word reaches us
			dir := t.TempDir()
			k, _ := NewKey(key)
			must(t, writeFile(dir, membership{State: Leaving, Address: o.url, Key: k, Since: time.Now().UTC().Add(-19 * time.Minute), AnswerRead: true}))
			l, _ := quick(salemIn(dir))
			world := &steps{away: true}
			world.of(l)
			start(t, l)
			world.wait(t, "called")
			if refusal.Refused != "" { // no link any more, and still nothing ends before all are home
				until(t, l, "the refusal", func(s Status) bool { return s.LastFailure != nil })
				time.Sleep(50 * time.Millisecond)
				if l.state() != Leaving {
					t.Errorf("it is %s with somebody away", l.state())
				}
			}
			world.set(func() { world.away = false })
			if m := l.hasLeft(t, o, dir); m.Unconfirmed != "" {
				t.Errorf("a key that the coordinator does not know any more: %+v", m)
			}
			o.mu.Lock()
			defer o.mu.Unlock()
			for _, h := range o.logins {
				if h.Get(wire.HeaderAddress) != "" {
					t.Error("it gives its address, and so asks to join")
				}
			}
		})
	}
}

// L8: the coordinator is gone, does not let us in, or is older and does not know the frame.
func TestTheCoordinatorDoesNotConfirm(t *testing.T) {
	logged(t)
	for what, o := range map[string]*owner{
		"refused": newOwner(t, wire.Refusal{Refused: wire.Restored, Message: "wait"}), "older": newOwner(t, wire.Refusal{}), "gone": {url: "ws://127.0.0.1:1/link"},
	} {
		t.Run(what, func(t *testing.T) {
			tries := make(chan struct{}, 1000)
			o.mu.Lock()
			o.talk = func(ctx context.Context, conn *websocket.Conn) {
				if _, _, err := conn.Read(ctx); err == nil {
					tries <- struct{}{}
					_ = conn.Close(websocket.StatusPolicyViolation, "a frame has a field that is missing or wrong")
				}
			}
			o.mu.Unlock()
			l, dir := joined(t, o)
			l.limits.goodbye = 200 * time.Millisecond
			start(t, l)
			must(t, l.Leave(t.Context()))
			if m := l.hasLeft(t, o, dir); m.Unconfirmed != o.url || m.AnswerRead || onDisk(t, dir).Unconfirmed != o.url {
				t.Errorf("%+v", m)
			}
			if what == "older" && len(tries) < 2 {
				t.Errorf("it said it %d times", len(tries))
			}
			must(t, l.Seen(t.Context()))
			if m := l.Membership(); !m.AnswerRead || m.State != None {
				t.Errorf("read: %+v", m)
			}
		})
	}
}

// L10: the owner had ended the key, and somebody is still away. And a key that is lost.
func TestLeavingWithoutAKey(t *testing.T) {
	logged(t)
	for _, state := range []State{Ended, Declined, Lost} {
		o, dir := newOwner(t, wire.Refusal{}), t.TempDir()
		must(t, writeFile(dir, membership{State: state, Address: o.url, Since: time.Now().UTC(), AnswerRead: true}))
		l, _ := quick(salemIn(dir))
		world := &steps{away: true}
		world.of(l)
		l.SetBetween(func(context.Context) (Between, error) {
			return Between{Away: []Traveler{{"Josiah Thorne", "Beverly"}}}, nil
		})
		start(t, l)
		must(t, l.Leave(t.Context()))
		world.wait(t, "called")
		if l.state() != Leaving || l.InUse() {
			t.Errorf("from %s it is %s", state, l.state())
		}
		world.set(func() { world.away = false })
		l.hasLeft(t, o, dir)
		if n, _ := o.came(); n != 0 {
			t.Errorf("from %s it came %d times without a key", state, n)
		}
	}
}

// The engine died when only the sync of the file had failed. The next one does not know that, so it
// writes the file before it says goodbye.
func TestTheFileIsWrittenBeforeTheGoodbye(t *testing.T) {
	logged(t)
	o, frames := newOwner(t, wire.Refusal{}), make(chan string, 100)
	o.letsGo(frames, saysLeft)
	dir := t.TempDir()
	k, _ := NewKey(key)
	must(t, writeFile(dir, membership{State: Leaving, Address: o.url, Key: k, Since: time.Now().UTC(), AnswerRead: true}))
	l, _ := quick(salemIn(dir))
	var mu sync.Mutex
	fails := true
	l.toDisk = func(dir string, m membership) error {
		mu.Lock()
		defer mu.Unlock()
		if err := writeFile(dir, m); err != nil || !fails {
			return err
		}
		return errors.New("the sync failed")
	}
	start(t, l)
	until(t, l, "linked", func(s Status) bool { return s.Linked })
	time.Sleep(50 * time.Millisecond)
	if len(frames) != 0 {
		t.Error("it says goodbye")
	}
	mu.Lock()
	fails = false
	mu.Unlock()
	l.hasLeft(t, o, dir)
}

// Whoever leaves without the long way is saved too: the last one can have come home a moment ago.
func TestLeavingAtOnceSavesFirst(t *testing.T) {
	logged(t)
	o, dir := newOwner(t, wire.Refusal{}), t.TempDir()
	must(t, writeFile(dir, membership{State: Ended, Address: o.url, Since: time.Now().UTC(), AnswerRead: true}))
	l, _ := quick(salemIn(dir))
	world := &steps{noSave: true}
	world.of(l)
	start(t, l)
	if err := l.Leave(t.Context()); !errors.Is(err, ErrNotStored) || l.state() != Ended {
		t.Errorf("without a save: %v, and it is %s", err, l.state())
	}
	world.set(func() { world.noSave = false })
	must(t, l.Leave(t.Context()))
	if did := world.all(); l.state() != None || len(did) != 3 || did[1] != "saved" || did[2] != "at " {
		t.Errorf("it is %s, and did %q", l.state(), did)
	}
}

// S3: at the end the file cannot be written. The village stays as it is, and tries again.
func TestTheEndCannotBeStored(t *testing.T) {
	logged(t)
	o, frames := newOwner(t, wire.Refusal{}), make(chan string, 100)
	o.letsGo(frames, saysLeft)
	l, dir := joined(t, o)
	var mu sync.Mutex
	full := false
	l.toDisk = func(dir string, m membership) error {
		mu.Lock()
		defer mu.Unlock()
		if full && m.State == None {
			return fs.ErrPermission
		}
		return writeFile(dir, m)
	}
	full = true
	// The file is there at the beginning, but only its sync fails: nobody says goodbye before that is
	// good too, or the old file could be back after a loss of power.
	synced := false
	write := l.toDisk
	l.toDisk = func(dir string, m membership) error {
		mu.Lock()
		good := synced
		mu.Unlock()
		if err := write(dir, m); err != nil || good {
			return err
		}
		return errors.New("the sync failed")
	}
	start(t, l)
	must(t, l.Leave(t.Context()))
	time.Sleep(50 * time.Millisecond)
	if l.state() != Leaving || len(frames) != 0 {
		t.Errorf("it is %s, and has sent %d frames", l.state(), len(frames))
	}
	mu.Lock()
	synced = true
	mu.Unlock()
	if first := <-frames; first != wire.TypeLeave {
		t.Errorf("it sent %q", first)
	}
	time.Sleep(50 * time.Millisecond)
	if l.state() != Leaving || onDisk(t, dir).State != Leaving {
		t.Errorf("it is %s", l.state())
	}
	mu.Lock()
	full = false
	mu.Unlock()
	if m := l.hasLeft(t, o, dir); m.Unconfirmed != "" {
		t.Errorf("%+v", m)
	}
}
