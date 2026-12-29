package coordinator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// own_test.go — the village on the coordinator's own server hears of the requests, and decides
// (LLM-1638, part 4): the rows R7, R8, R15, R19 and B5 of the walk tables, and what happens when
// another village becomes the own one.

// startOwnGate is startGate with Salem as our own village.
func startOwnGate(t *testing.T, change func(*limits)) *gate {
	t.Helper()
	g := newGate(t)
	g.hub.limits.ownRequests, g.hub.limits.reportCost = 0, 1
	if change != nil {
		change(&g.hub.limits)
	}
	g.serve("127.0.0.1:0")
	g.own("Salem")
	return g
}

func (g *gate) own(name string) {
	g.t.Helper()
	g.change(func() (string, error) { return g.store.SetOwn(g.t.Context(), name) })
}

// hears waits until the last list of the requests is this: the names with what is known of
// them, "none", or "not own" for null.
func (v *fakeVillage) hears(want string) {
	v.t.Helper()
	got := "nothing"
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		list := v.requests.Load()
		switch {
		case list == nil:
			continue
		case list.Requests == nil:
			got = "not own"
		case len(list.Requests) == 0:
			got = "none"
		default:
			var all []string
			for _, r := range list.Requests {
				all = append(all, strings.TrimSpace(r.Name+" "+r.Known))
			}
			got = strings.Join(all, ", ")
		}
		if got == want {
			return
		}
	}
	v.t.Fatalf("%s heard %q, want %q", v.name, got, want)
}

func decideFrame(id, code string, approve bool, known ...string) string {
	data, _ := json.Marshal(wire.Decide{Type: wire.TypeDecide, ID: id, Code: code, Approve: approve, Known: strings.Join(known, ""), By: "jeff"})
	return string(data)
}

// decides sends a decision and returns the problem.
func (v *fakeVillage) decides(code string, approve bool, known ...string) string {
	v.t.Helper()
	v.n++
	id := fmt.Sprint("d", v.n)
	if err := v.write(decideFrame(id, code, approve, known...)); err != nil {
		v.t.Fatal(err)
	}
	return v.answered(id, code)
}

func (v *fakeVillage) answered(id, code string) string {
	v.t.Helper()
	select {
	case d := <-v.decided:
		if d.ID != id || d.Code != code {
			v.t.Errorf("the answer to %s about %s is %+v", id, code, d)
		}
		return d.Problem
	case <-time.After(patience):
		v.t.Fatalf("no answer to %s", id)
		return ""
	}
}

func TestTheOwnVillageDecides(t *testing.T) {
	t.Parallel()
	g := startOwnGate(t, nil)
	beverly := g.connect("Beverly")
	salem := g.connect("Salem")
	salem.hears("none")
	rowley, ipswich := newTown("Rowley", rowleyID), newTown("Ipswich", ipswichID)
	first, second := g.waits(rowley), g.waits(ipswich)
	salem.hears("Rowley, Ipswich")
	if r := salem.requests.Load().Requests[0]; r.Code != first || r.Address != rowley.address || r.Since.IsZero() || time.Since(r.Since) > patience {
		t.Errorf("%+v", r)
	}

	// The same list after a restart (R3), when the villages have asked again.
	g = g.again()
	g.hub.limits.ownRequests = 0
	beverly = g.connect("Beverly")
	salem = g.connect("Salem")
	salem.hears("none")
	g.waits(rowley)
	g.waits(ipswich)
	salem.hears("Rowley, Ipswich")

	if problem := salem.decides("0000-0000", true); !strings.Contains(problem, "no village asks with this code") { // R15
		t.Errorf("a code that nobody has: %q", problem)
	}
	if problem := salem.decides(first, true); problem != "" {
		t.Fatal(problem)
	}
	salem.hears("Ipswich")
	if problem := salem.decides(first, true); problem != "" { // R7
		t.Errorf("a second approval: %q", problem)
	}
	if problem := salem.decides(first, false); !strings.Contains(problem, "approved already") { // R8
		t.Errorf("a refusal after the approval: %q", problem)
	}
	if problem := salem.decides(second, false); problem != "" {
		t.Error(problem)
	}
	salem.hears("none")
	if a, b := g.login(rowley), g.login(ipswich); a != "" || b != wire.Declined {
		t.Errorf("after it: %q, %q", a, b)
	}
	history, err := g.store.History(t.Context(), 1<<60)
	if err != nil || history[0].Action != "refuse" || history[1].Action != "approve" || history[0].Who != "jeff, in the village Salem" || history[1].Who != "jeff, in the village Salem" {
		t.Errorf("%v, %+v", err, history[:2])
	}
	if beverly.requests.Load() != nil {
		t.Error("Beverly has heard who asks")
	}
}

// Every change reaches the own village, whoever makes it.
func TestTheListFollows(t *testing.T) {
	t.Parallel()
	g := startOwnGate(t, nil)
	salem := g.connect("Salem")
	rowley := newTown("Rowley", rowleyID)
	code := g.waits(rowley)
	salem.hears("Rowley")
	rowley.name = "New Rowley" // R14
	if g.waits(rowley) == code {
		t.Error("another name has the same code")
	}
	salem.hears("New Rowley")
	rowley.report = `,"saved":false`
	if got := g.login(rowley); got != wire.CannotSave {
		t.Errorf("it cannot save, and reads %q", got)
	}
	salem.hears("none")
	rowley.report = ""
	code = g.waits(rowley)
	salem.hears("New Rowley")
	if err := g.decides(code, false); err != nil { // by a command, or on the dashboard
		t.Fatal(err)
	}
	salem.hears("none")

	// One that has not asked for a while is forgotten.
	g.waits(newTown("Ipswich", ipswichID))
	salem.hears("Ipswich")
	g.hub.mu.Lock()
	g.hub.forgetRequests(time.Now().Add(2 * time.Hour))
	g.hub.mu.Unlock()
	salem.hears("none")

	// One that was revoked says so.
	g.connect("Beverly") // so that its id is known
	g.change(func() (string, error) { return g.store.Revoke(t.Context(), "Beverly") })
	g.waits(newTown("Beverly", beverlyID))
	salem.hears("Beverly revoked")
}

// Only our own village decides, also when it became that a moment ago.
func TestAnotherVillageBecomesTheOwnOne(t *testing.T) {
	t.Parallel()
	g := startOwnGate(t, nil)
	salem, beverly := g.connect("Salem"), g.connect("Beverly")
	code := g.waits(newTown("Rowley", rowleyID))
	salem.hears("Rowley")
	g.own("Beverly")
	salem.hears("not own")
	beverly.hears("Rowley")
	// What was on its way is refused, and costs no connection.
	if problem := salem.decides(code, true); problem != notOwn {
		t.Errorf("Salem decides after it: %q", problem)
	}
	g.own("Salem")
	salem.hears("Rowley")
	beverly.hears("not own")
	g.own("Beverly")
	beverly.hears("Rowley")
	if problem := beverly.decides(code, true); problem != "" {
		t.Error(problem)
	}

	// Lynn was never told, so she knows nothing of codes.
	lynn := g.connect("Lynn")
	before, _ := g.store.History(t.Context(), 1<<60)
	if err := lynn.write(decideFrame("x", g.waits(newTown("Ipswich", ipswichID)), true)); err != nil {
		t.Fatal(err)
	}
	lynn.ended()
	if after, _ := g.store.History(t.Context(), 1<<60); len(after) != len(before) || g.seen() != "Ipswich" {
		t.Error("Lynn has decided")
	}
}

func TestABadDecisionEndsTheConnection(t *testing.T) {
	t.Parallel()
	g := startOwnGate(t, nil)
	for what, frame := range map[string]string{
		"nobody":            `{"type":"decide","id":"a","code":"K7QM-2XRD","approve":true}`,
		"no id":             `{"type":"decide","code":"K7QM-2XRD","approve":true,"by":"jeff"}`,
		"a line break":      `{"type":"decide","id":"a","code":"K7QM-2XRD","approve":true,"by":"je\nff"}`,
		"a turned text":     `{"type":"decide","id":"a","code":"K7QM-2XRD","approve":true,"by":"je\u202eff"}`,
		"a long name":       `{"type":"decide","id":"a","code":"K7QM-2XRD","approve":true,"by":"` + strings.Repeat("j", maxBy+1) + `"}`,
		"a long code":       `{"type":"decide","id":"a","code":"` + strings.Repeat("0", 1000) + `","approve":true,"by":"jeff"}`,
		"no approve":        `{"type":"decide","id":"a","code":"K7QM-2XRD","by":"jeff"}`,
		"approve is null":   `{"type":"decide","id":"a","code":"K7QM-2XRD","approve":null,"by":"jeff"}`,
		"approve is a word": `{"type":"decide","id":"a","code":"K7QM-2XRD","approve":"yes","by":"jeff"}`,
	} {
		salem := g.connect("Salem")
		if err := salem.write(frame); err != nil {
			t.Fatal(err)
		}
		salem.ended()
		if len(salem.decided) != 0 {
			t.Errorf("%s: it was answered", what)
		}
	}
}

// R19: while the database does not answer, the messages go on, the admin reads that it is not
// stored, and too many decisions are refused at once.
func TestDecisionsWithoutTheDatabase(t *testing.T) {
	t.Parallel()
	g := startOwnGate(t, func(l *limits) { l.decide = time.Second })
	salem, beverly := g.connect("Salem"), g.connect("Beverly")
	salem.untilOpen("Beverly")
	code := g.waits(newTown("Rowley", rowleyID))
	tx, err := g.store.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	free := sync.OnceFunc(func() { _ = tx.Rollback(context.Background()) })
	t.Cleanup(free)
	if _, err := tx.Exec(t.Context(), `SELECT stamp FROM state FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	const many = 20
	for i := range many {
		if err := salem.write(decideFrame(fmt.Sprint(i), code, true)); err != nil {
			t.Fatal(err)
		}
	}
	salem.send(salem.roads["Beverly"], `"hello"`)
	if m := beverly.getsMessage(); string(m.Body) != `"hello"` {
		t.Errorf("Beverly got %s", m.Body)
	}
	answered := map[string]bool{}
	next := func() wire.Decided {
		t.Helper()
		select {
		case d := <-salem.decided:
			if answered[d.ID] {
				t.Errorf("%s was answered twice", d.ID)
			}
			answered[d.ID] = true
			return d
		case <-time.After(patience):
			t.Fatalf("only %d answers", len(answered))
			panic("not reached")
		}
	}
	busy := 0
	for ; ; busy++ {
		d := next()
		if d.Problem != tooMany {
			if d.ID != "0" || d.Problem != unsure {
				t.Errorf("the first decision: %+v", d)
			}
			break
		}
	}
	if busy < many-10 {
		t.Errorf("%d of %d were refused at once", busy, many)
	}
	free()
	// The others get their turn, and the first of them lets Rowley in.
	for range many - busy - 1 {
		if d := next(); d.Problem != "" {
			t.Errorf("after it: %+v", d)
		}
	}
	salem.hears("none")
}

// What waits is dropped when the village loses its connection or the right.
func TestADecisionThatWaited(t *testing.T) {
	g := newGate(t) // it does not run
	h := g.hub
	h.ready = true
	v := &village{VillageRow: VillageRow{Name: "Salem", Own: true}}
	l := &link{village: v, wake: make(chan struct{}, 1), done: make(chan struct{})}
	v.link = l
	d := ownDecision{l, wire.Decide{ID: "a", Code: "K7QM-2XRD", Approve: true, By: "jeff"}}
	if problem, done := g.decideFor(t.Context(), d); !done || !strings.Contains(problem, "no village asks") {
		t.Errorf("as usual: %q, %v", problem, done)
	}
	v.Own = false
	if problem, done := g.decideFor(t.Context(), d); !done || problem != notOwn {
		t.Errorf("without the right: %q, %v", problem, done)
	}
	v.Own, l.ended = true, true
	if _, done := g.decideFor(t.Context(), d); done {
		t.Error("nobody waits for this one")
	}
}

// The owner ends the connection of a village while the same village asks with another key. The
// code stays, so an admin whose page is older could take that back without knowing it.
func TestAVillageIsRevokedWhileItAsks(t *testing.T) {
	t.Parallel()
	g := startOwnGate(t, nil)
	salem := g.connect("Salem")
	g.connect("Beverly").CloseNow()
	beverly := newTown("Beverly", beverlyID)
	g.web.put(beverly.address, beverly.key)
	g.eventually("it is away", func() bool { return g.login(beverly) != wire.InUse })
	code := g.waits(beverly)
	salem.hears("Beverly member")
	if problem := salem.decides(code, true); !strings.Contains(problem, "has just changed") {
		t.Errorf("an admin who took it for a new village: %q", problem)
	}
	g.change(func() (string, error) { return g.store.Revoke(t.Context(), "Beverly") })
	salem.hears("Beverly revoked")
	if problem := salem.decides(code, true, wire.KnownMember); !strings.Contains(problem, "has just changed") {
		t.Errorf("from an older page: %q", problem)
	}
	if v, _ := load(t, g.store).Village("Beverly"); v.RevokedAt == nil {
		t.Error("it is not revoked any more")
	}
	if problem := salem.decides(code, true, wire.KnownRevoked); problem != "" {
		t.Error(problem)
	}
}

// Somebody asks as our own village, from another address, and the owner approves it.
func TestAnotherAddressIsNotOurOwnVillage(t *testing.T) {
	t.Parallel()
	g := startOwnGate(t, nil)
	for _, tc := range []struct {
		address string
		own     bool
	}{{"https://salem.example.com", true}, {"https://ipswich.example.com", false}} {
		g.own("Salem")
		if v, _ := load(t, g.store).Village("Salem"); v.VillageID == "" {
			g.connect("Salem").CloseNow() // so that its id is known
		}
		salem := newTown("Salem", salemID)
		salem.address = tc.address
		g.web.put(salem.address, salem.key)
		g.eventually("it is away", func() bool { return g.login(salem) != wire.InUse })
		if err := g.decides(g.waits(salem), true); err != nil {
			t.Fatal(err)
		}
		if v, _ := load(t, g.store).Village("Salem"); v.Own != tc.own || v.Address != tc.address {
			t.Errorf("%+v", v)
		}
	}
	history, err := g.store.History(t.Context(), 1<<60)
	if err != nil || !strings.Contains(history[0].About, "not the coordinator's own village any more") {
		t.Errorf("%v, %+v", err, history[0])
	}
}

// The right is taken away in the database while the decision waits there, and the hub does not
// know it yet.
func TestTheRightEndsDuringADecision(t *testing.T) {
	t.Parallel()
	for what, change := range map[string]string{
		"another village is the own one": `UPDATE village SET own = false`,
		"its key has ended":              `UPDATE village SET key_hash = NULL WHERE own`,
	} {
		for _, approve := range []bool{true, false} {
			g := startOwnGate(t, nil)
			salem := g.connect("Salem")
			code := g.waits(newTown("Rowley", rowleyID))
			tx, err := g.store.pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			free := sync.OnceFunc(func() { _ = tx.Rollback(context.Background()) })
			t.Cleanup(free)
			if _, err := tx.Exec(t.Context(), `SELECT stamp FROM state FOR UPDATE`); err != nil {
				t.Fatal(err)
			}
			if err := salem.write(decideFrame("a", code, approve)); err != nil {
				t.Fatal(err)
			}
			g.eventually("the decision waits for the database", func() bool {
				g.hub.mu.Lock()
				defer g.hub.mu.Unlock()
				for _, r := range g.hub.requests {
					return r.deciding
				}
				return false
			})
			if _, err := tx.Exec(t.Context(), change); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			// A village without a key can lose its connection before the answer.
			g.eventually("the decision ends", func() bool {
				g.hub.mu.Lock()
				defer g.hub.mu.Unlock()
				for _, r := range g.hub.requests {
					return !r.deciding
				}
				return true
			})
			if strings.Contains(change, "own = false") {
				if problem := salem.answered("a", code); problem != notOwn {
					t.Errorf("%s, approve %v: %q", what, approve, problem)
				}
			}
			if g.seen() == "" {
				t.Errorf("%s, approve %v: the request is gone", what, approve)
			}
			if history, err := g.store.History(t.Context(), 1<<60); err != nil || history[0].Action == "approve" || history[0].Action == "refuse" {
				t.Errorf("%s, approve %v: %v, %+v", what, approve, err, history[0])
			}
		}
	}
}

// A village that does not read its answers loses the connection, also when nothing more comes
// from it.
func TestTheAnswersAreNotRead(t *testing.T) {
	g := newGate(t) // it does not run
	h := g.hub
	h.ready, h.limits.refusals = true, 1
	v := &village{VillageRow: VillageRow{Name: "Salem", Own: true}}
	l := &link{village: v, conn: closedConn(t), wake: make(chan struct{}, 1), done: make(chan struct{}), owning: owning{decided: []wire.Decided{{}}}}
	v.link = l
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); g.keepDeciding(ctx) }()
	h.decisions <- ownDecision{l, wire.Decide{ID: "a", Code: "K7QM-2XRD", By: "jeff"}}
	select {
	case <-l.done:
	case <-time.After(patience):
		t.Error("it is still connected")
	}
	cancel()
	<-done
}

// Requests that come and go do not keep the own village busy.
func TestTheRequestsDoNotFlood(t *testing.T) {
	t.Parallel()
	g := startOwnGate(t, func(l *limits) { l.ownRequests = 500 * time.Millisecond })
	salem := g.connect("Salem")
	salem.hears("none")
	began := time.Now()
	for i := range 5 {
		v := newTown("Rowley", rowleyID)
		v.from = fmt.Sprintf("198.51.100.%d", i+1)
		if err := g.decides(g.waits(v), false); err != nil {
			t.Fatal(err)
		}
	}
	g.waits(newTown("Ipswich", ipswichID))
	salem.hears("Ipswich")
	took := time.Since(began)
	if took < 400*time.Millisecond {
		t.Errorf("a new list after %s", took)
	}
	if n, most := int(salem.lists.Load()), 2+int(took/(500*time.Millisecond)); n > most {
		t.Errorf("%d lists in %s", n, took)
	}
	// But that it is not our own any more is said at once.
	g.waits(newTown("Rowley", rowleyID))
	salem.hears("Ipswich, Rowley")
	began = time.Now()
	g.own("Beverly")
	g.eventually("null", func() bool { return salem.requests.Load().Requests == nil })
	if took := time.Since(began); took > 400*time.Millisecond {
		t.Errorf("null after %s", took)
	}
}

// The longest list fits into a frame of the relay.
func TestTheLongestListOfRequests(t *testing.T) {
	list := wire.Requests{Type: wire.TypeRequests}
	for range wire.MaxRequests {
		list.Requests = append(list.Requests, wire.Request{
			Code: "K7QM-2XRD", Name: strings.Repeat("é", 40), Address: strings.Repeat("a", 300), Since: time.Now().UTC(), Known: wire.KnownSameKey,
		})
	}
	if frame, err := wire.Encode(list); err != nil || len(frame) > wire.MaxFrame {
		t.Errorf("%d bytes, %v", len(frame), err)
	}
}
