package court

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// keep_test.go — LLM-1507: what he has read stays in the provider's cache from the
// reading to the close.

// The provider's cache begins with the list of tools, so one list goes with every call of
// a live session: in the reading, in the room, in a second session after a call that
// failed, and on the open floor.
func TestOneListOfToolsInALiveCourt(t *testing.T) {
	for _, floor := range []bool{false, true} {
		d := newCourtDay(t,
			tools(call("a1", "ask_about_goods", map[string]string{"name": "ledger"})),
			summon("Josiah Thorne"),
			tools(call("b1", "say", map[string]string{"words": "Good day."})),
			fails,
			tools(call("b2", "say", map[string]string{"words": "We go on."})),
			rules(),
		)
		d.change(func(w *sim.World) { w.Settings.CourtFloor = floor })
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne", "Lewis Walker")
		d.tick()
		if len(d.requests) != 6 {
			t.Fatalf("floor %v: %d model calls, want 6", floor, len(d.requests))
		}
		names := map[string]bool{}
		for _, tool := range d.requests[0].Tools {
			names[tool.Name] = true
		}
		for _, want := range []string{"read_record", "summon", "say", "call_on", "rule", "close_court"} {
			if !names[want] {
				t.Errorf("floor %v: the list lacks %s", floor, want)
			}
		}
		if names["hear_floor"] != floor || names["open_case"] != floor {
			t.Errorf("floor %v: the tools of the open floor: %v", floor, names)
		}
		for i, r := range d.requests {
			if !reflect.DeepEqual(r.Tools, d.requests[0].Tools) {
				t.Errorf("floor %v: call %d has another list of tools than the first", floor, i+1)
			}
		}
	}
}

// Every tool is on the list all the time, so one that is not for this part of the session
// is refused, with the reason and with what he can do instead. Nothing is done.
func TestToolsOfTheOtherPartAreRefused(t *testing.T) {
	d := newCourtDay(t,
		tools(
			call("a1", "say", map[string]string{"words": "Order!"}),
			call("a2", "call_on", map[string]string{"name": "Josiah Thorne", "words": "Speak."}),
			call("a3", "ask_room", map[string]string{"words": "Who saw it?"}),
			call("a4", "wait", map[string]int{"seconds": 60}),
			call("a5", "rule", map[string]string{"result": "no_case", "words": rulingWords}),
			call("a6", "close_court", map[string]string{"words": lastWords}),
			call("a7", "hear_floor", map[string]string{"words": "Who is next?"}),
			call("a8", "open_case", map[string]any{"brought_by": "Josiah Thorne", "parties": []string{"Josiah Thorne"}, "complaint": "x", "when": "now"}),
			call("a9", "dance", map[string]string{}),
		),
		summon("Josiah Thorne"),
		tools(call("b1", "summon", map[string]any{"names": []string{"Lewis Walker"}})),
		rules(),
	)
	d.change(func(w *sim.World) { w.Settings.CourtFloor = true })
	id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne", "Lewis Walker")
	d.tick()
	if len(d.requests) != 4 {
		t.Fatalf("%d model calls, want 4", len(d.requests))
	}
	answers := map[string]string{}
	for _, r := range d.requests {
		for _, m := range r.Messages {
			if m.Role == llm.RoleTool {
				answers[m.ToolCallID] = m.Content
			}
		}
	}
	for _, id := range []string{"a1", "a2", "a3", "a4", "a6", "a7", "a8"} {
		if got := answers[id]; !strings.HasPrefix(got, "[refused] The court has not sat yet") || !strings.Contains(got, "summon") {
			t.Errorf("%s in the reading: %q", id, got)
		}
	}
	if got := answers["a5"]; !strings.HasPrefix(got, "[refused] The ruling is for the room") {
		t.Errorf("rule in the reading: %q", got)
	}
	if got := answers["a9"]; !strings.HasPrefix(got, "[error] There is no tool named") {
		t.Errorf("an unknown tool: %q", got)
	}
	if got := answers["b1"]; !strings.HasPrefix(got, "[refused] Your reading is over") {
		t.Errorf("summon in the room: %q", got)
	}
	if c := d.courtCase(id); c.Status != sim.CourtCaseStatusRuled || d.said[0] != aloud {
		t.Errorf("the case %s, said aloud: %q", c.Status, d.said)
	}
}

// keptAt is the times at which the cached prompt of the session with this scene was kept.
func (d *courtDayTest) keptAt(scene string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, k := range d.keeps {
		if k.req.SceneID == scene {
			out = append(out, k.at.Format("15:04:05"))
		}
	}
	return out
}

// From the reading at 11:30 to noon the cache is used every four minutes, with the request
// of the session, and the call at noon comes less than five minutes after the last one.
func TestTheCacheIsKeptUntilTheCourtSits(t *testing.T) {
	d := newCourtDay(t, summon("Josiah Thorne"), rules())
	d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne", "Lewis Walker")
	d.tick()
	want := []string{"11:34:00", "11:38:00", "11:42:00", "11:46:00", "11:50:00", "11:54:00", "11:58:00"}
	if got := d.keptAt(d.requests[0].SceneID); !slices.Equal(got, want) || len(d.keeps) != len(want) {
		t.Errorf("kept at %v (%d in all), want %v", got, len(d.keeps), want)
	}
	for _, k := range d.keeps {
		first := d.requests[0]
		if k.req.Model != first.Model || k.req.StableContext != first.StableContext || k.req.SimActorName != first.SimActorName || !reflect.DeepEqual(k.req.Tools, first.Tools) {
			t.Fatal("the cache is kept with another request than his own")
		}
	}
}

// The second matter waits until the first one is finished, and its cache is kept as long.
// The first one is let go when it is finished.
func TestTheCacheOfTheSecondMatterIsKept(t *testing.T) {
	d := newCourtDay(t,
		summon(), summon(),
		tools(call("b1", "say", map[string]string{"words": "Good day."}), call("b2", "wait", map[string]int{"seconds": 180})),
		tools(call("b3", "wait", map[string]int{"seconds": 180})),
		tools(call("b4", "wait", map[string]int{"seconds": 180})),
		rules(),
		tools(call("c1", "say", map[string]string{"words": "The next."}), call("c2", "wait", map[string]int{"seconds": 180})),
		tools(call("c3", "wait", map[string]int{"seconds": 180})),
		rules(),
	)
	d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	d.file(clock(9, 5), "The hen was stolen.", "Lewis Walker")
	d.tick()
	first, second := d.requests[0].SceneID, d.requests[1].SceneID
	if first == second || d.requests[2].SceneID != first || d.requests[6].SceneID != second {
		t.Fatal("not the two sessions this test is about")
	}
	inRoom := func(scene string) (n int, last string) {
		for _, at := range d.keptAt(scene) {
			if at >= "12:00:00" {
				n, last = n+1, at
			}
		}
		return n, last
	}
	// He speaks at least every three minutes in the first one, which needs no help then.
	if n, _ := inRoom(first); n != 0 {
		t.Errorf("the cache of the first matter was kept %d times in the room", n)
	}
	if n, last := inRoom(second); n < 2 || last > "12:12:00" {
		t.Errorf("the cache of the second matter was kept %d times while it waited, last at %s", n, last)
	}
}

// When a request that keeps the cache is sent, and what its answer changes. now is the time
// since his last call started.
func TestWhenTheCacheIsKept(t *testing.T) {
	const m, s = time.Minute, time.Second
	down := &llm.Error{Class: llm.ErrorTransport, Message: "down"}
	old := &llm.Error{Class: llm.ErrorMalformed, Message: "memapi: status 404"}
	spent := &llm.Error{Class: llm.ErrorBudgetExceeded, Message: "spent"}
	busy := &llm.Error{Class: llm.ErrorRateLimited, Message: "busy"}
	type reply struct {
		kept llm.CacheKept
		err  error
	}
	ok := reply{kept: llm.CacheKept{Kept: true}}
	for _, c := range []struct {
		name    string
		looks   []time.Duration
		replies []reply
		sent    []time.Duration
	}{
		{"not before four minutes", []time.Duration{0, m, 4*m - s}, nil, nil},
		{"every four minutes", []time.Duration{4 * m, 4*m + 10*s, 8*m - s, 8 * m, 12 * m}, []reply{ok, ok, ok}, []time.Duration{4 * m, 8 * m, 12 * m}},
		{"not when it can be gone already", []time.Duration{4*m + 45*s, 6 * m, 30 * m}, nil, nil},
		{"the engine did not look for a while", []time.Duration{4 * m, 9 * m}, []reply{ok}, []time.Duration{4 * m}},
		{"a failure is tried again while there is time", []time.Duration{4 * m, 4*m + 10*s, 4*m + 20*s, 8 * m, 8*m + 20*s}, []reply{{err: down}, {err: busy}, ok, ok}, []time.Duration{4 * m, 4*m + 10*s, 4*m + 20*s, 8*m + 20*s}},
		{"and then not any more", []time.Duration{4 * m, 4*m + 40*s, 4*m + 50*s, 5 * m}, []reply{{err: down}, {err: down}}, []time.Duration{4 * m, 4*m + 40*s}},
		{"an older memory-api", []time.Duration{4 * m, 4*m + 10*s, 8 * m}, []reply{{err: old}}, []time.Duration{4 * m}},
		{"the budget is spent", []time.Duration{4 * m, 4*m + 10*s, 8 * m}, []reply{{err: spent}}, []time.Duration{4 * m}},
		{"no cache for this agent", []time.Duration{4 * m, 4*m + 10*s, 8 * m}, []reply{{kept: llm.CacheKept{Reason: "no_cache"}}}, []time.Duration{4 * m}},
	} {
		t.Run(c.name, func(t *testing.T) {
			now := clock(11, 30)
			client := &keepClient{}
			r := &Runner{ctx: context.Background(), client: client, now: func() time.Time { return now }}
			ses := &session{r: r, cached: cachedPrompt{of: "case-1"}}
			r.keepCached(ses)
			r.keepCaches(r.ctx) // he has made no call yet
			call := func() (llm.Response, error) { return llm.Response{}, nil }
			ses.cached.use(r.time, call)
			start := now
			for _, look := range c.looks {
				now = start.Add(look)
				client.keep = func() (llm.CacheKept, error) {
					if len(c.replies) <= len(client.sent) {
						t.Errorf("one more was sent, at %s", look)
						return llm.CacheKept{}, nil
					}
					re := c.replies[len(client.sent)]
					client.sent = append(client.sent, look)
					return re.kept, re.err
				}
				r.keepCaches(r.ctx)
			}
			if !slices.Equal(client.sent, c.sent) {
				t.Errorf("sent at %v, want %v", client.sent, c.sent)
			}
		})
	}
}

type keepClient struct {
	llm.Client
	sent   []time.Duration
	within []time.Duration
	keep   func() (llm.CacheKept, error)
}

func (k *keepClient) KeepCache(_ context.Context, _ llm.Request, within time.Duration) (llm.CacheKept, error) {
	k.within = append(k.within, within)
	return k.keep()
}

// slowKeeper answers only when it is told to, by scene.
type slowKeeper struct {
	llm.Client
	asked   chan string
	release chan bool
}

func (k *slowKeeper) KeepCache(_ context.Context, req llm.Request, _ time.Duration) (llm.CacheKept, error) {
	k.asked <- req.SceneID
	<-k.release
	return llm.CacheKept{Kept: true}, nil
}

// Two sessions for which it is time at once: the second one does not wait for a slow
// answer to the first.
func TestTwoCachesAreKeptAtOnce(t *testing.T) {
	now := clock(11, 30)
	client := &slowKeeper{asked: make(chan string), release: make(chan bool)}
	r := &Runner{ctx: context.Background(), client: client, now: func() time.Time { return now }}
	for _, scene := range []string{"one", "two"} {
		ses := &session{r: r, sceneID: scene}
		ses.cached.use(r.time, func() (llm.Response, error) { return llm.Response{}, nil })
		r.keepCached(ses)
	}
	now = now.Add(keepEvery)
	done := make(chan bool)
	go func() { r.keepCaches(r.ctx); close(done) }()
	for range 2 {
		select {
		case <-client.asked:
		case <-time.After(5 * time.Second):
			t.Fatal("the second session waits for the first one's answer")
		}
	}
	close(client.release)
	<-done
}

// memory-api gets the time after which it must not send the request any more: well before
// the engine stops waiting for it, and before the cache can be gone.
func TestTheTimeForOneRequest(t *testing.T) {
	now := clock(11, 30)
	client := &keepClient{keep: func() (llm.CacheKept, error) { return llm.CacheKept{}, errors.New("down") }}
	r := &Runner{ctx: context.Background(), client: client, now: func() time.Time { return now }}
	ses := &session{r: r}
	ses.cached.use(r.time, func() (llm.Response, error) { return llm.Response{}, nil })
	r.keepCached(ses)
	for _, age := range []time.Duration{4 * time.Minute, 4*time.Minute + 42*time.Second} {
		now = clock(11, 30).Add(age)
		r.keepCaches(r.ctx)
	}
	if !slices.Equal(client.within, []time.Duration{keepSend, 3 * time.Second}) || keepSend >= keepTimeout {
		t.Errorf("sent with %v", client.within)
	}
}

func TestTheCacheIsNotKeptForEver(t *testing.T) {
	now, sent := clock(11, 30), 0
	client := &keepClient{keep: func() (llm.CacheKept, error) { sent++; return llm.CacheKept{Kept: true}, nil }}
	r := &Runner{ctx: context.Background(), client: client, now: func() time.Time { return now }}
	ses := &session{r: r}
	r.keepCached(ses)
	wait := func(minutes int) {
		for range minutes * 6 {
			now = now.Add(10 * time.Second)
			r.keepCaches(r.ctx)
		}
	}
	ok := func() (llm.Response, error) { return llm.Response{}, nil }
	ses.cached.use(r.time, ok)
	if wait(300); sent != maxKeeps {
		t.Errorf("kept %d times in five hours, want %d", sent, maxKeeps)
	}
	// His own call begins a new count, and a call that failed leaves nothing to keep.
	sent = 0
	ses.cached.use(r.time, ok)
	if wait(9); sent != 2 {
		t.Errorf("kept %d times in the nine minutes after his next call, want 2", sent)
	}
	sent = 0
	ses.cached.use(r.time, func() (llm.Response, error) { return llm.Response{}, errors.New("down") })
	if wait(9); sent != 0 {
		t.Errorf("kept %d times after a call that failed", sent)
	}
	ses.cached.use(r.time, ok)
	r.letGoCached(ses)
	if wait(9); sent != 0 {
		t.Errorf("kept %d times after the session was let go", sent)
	}
}

// While he thinks, his own call uses the cache, and nothing goes out beside it. And his
// call waits for one that is under way.
func TestTheCacheIsNotKeptDuringHisOwnCall(t *testing.T) {
	now, sent := clock(11, 30), 0
	client := &keepClient{keep: func() (llm.CacheKept, error) { sent++; return llm.CacheKept{Kept: true}, nil }}
	r := &Runner{ctx: context.Background(), client: client, now: func() time.Time { return now }}
	ses := &session{r: r}
	r.keepCached(ses)
	ses.cached.use(r.time, func() (llm.Response, error) { return llm.Response{}, nil })
	now = now.Add(keepEvery)
	ses.cached.use(r.time, func() (llm.Response, error) {
		r.keepCaches(r.ctx)
		return llm.Response{}, nil
	})
	if sent != 0 {
		t.Errorf("%d went out during his call", sent)
	}

	now = now.Add(keepEvery)
	under, release, called := make(chan bool), make(chan bool), make(chan bool)
	client.keep = func() (llm.CacheKept, error) {
		close(under)
		<-release
		return llm.CacheKept{Kept: true}, nil
	}
	go r.keepCaches(r.ctx)
	<-under
	go func() {
		ses.cached.use(r.time, func() (llm.Response, error) { return llm.Response{}, nil })
		close(called)
	}()
	select {
	case <-called:
		t.Error("his call did not wait")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	<-called
}

// A client that cannot keep a cache is left alone, and a court that is over keeps none.
func TestNothingIsLeftToKeep(t *testing.T) {
	r := &Runner{ctx: context.Background(), client: struct{ llm.Client }{}}
	r.keepCached(&session{r: r})
	r.keepCaches(r.ctx)

	d := newCourtDay(t, summon(), rules())
	d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	d.tick()
	d.r.mu.Lock()
	defer d.r.mu.Unlock()
	if len(d.r.kept) != 0 {
		t.Errorf("%d sessions are still kept after the court", len(d.r.kept))
	}
}
