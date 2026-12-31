package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// own_notes_test.go — LLM-1374. Each test is a row, or a few, of the table of
// states in the ticket: what is new in the scene, what was shown today, and how
// the search or the model call ends.

// ownNotesSearch is one search the engine made.
type ownNotesSearch struct {
	namespace, query, prefix string
	limit                    int
	deadline                 bool
}

// scriptedOwnNotes answers every search with the same hits, or with err.
type scriptedOwnNotes struct {
	mu       sync.Mutex
	hits     []llm.MemoryHit
	err      error
	searches []ownNotesSearch
}

func (s *scriptedOwnNotes) SearchOwnNotes(ctx context.Context, namespace, query, prefix string, limit int) ([]llm.MemoryHit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, deadline := ctx.Deadline()
	s.searches = append(s.searches, ownNotesSearch{namespace, query, prefix, limit, deadline})
	return s.hits, s.err
}

// queries are the queries since the last call.
func (s *scriptedOwnNotes) queries() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var q []string
	for _, one := range s.searches {
		q = append(q, one.query)
	}
	s.searches = nil
	return strings.Join(q, " | ")
}

func noteHit(slug, topic, text string, score float64) llm.MemoryHit {
	return llm.MemoryHit{
		SourceFile: "memory/" + slug, Heading: "## " + topic, ChunkText: "## " + topic + "\n\n" + text,
		Similarity: score, CreatedAt: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC),
	}
}

// ownNotesBench is Gideon, a villager with his own namespace, whose scene each
// turn the test sets.
type ownNotesBench struct {
	t      *testing.T
	h      *Harness
	search *scriptedOwnNotes
	snap   *sim.Snapshot
}

func newOwnNotesBench(t *testing.T, hits ...llm.MemoryHit) *ownNotesBench {
	t.Helper()
	search := &scriptedOwnNotes{hits: hits}
	h, err := NewHarness(HarnessConfig{Client: llm.NewFakeClient(), Registry: NewRegistry(), OwnNotes: search})
	if err != nil {
		t.Fatal(err)
	}
	return &ownNotesBench{t: t, h: h, search: search, snap: &sim.Snapshot{
		OwnNotesEnabled: true, OwnNotesMinScorePct: 60,
		LocalDateUTC: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC),
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"gideon": {DisplayName: "Gideon Marsh", Kind: sim.KindNPCStateful, LLMAgent: "zbbs-gideon-marsh"},
		},
	}}
}

// at is a scene: a place, and the people there, all of them known by name.
func at(place string, names ...string) perception.SurroundingsView {
	s := perception.SurroundingsView{StructureName: place}
	for _, n := range names {
		s.HuddleMembers = append(s.HuddleMembers, perception.HuddleMember{ID: sim.ActorID(n), DisplayName: n, Acquainted: true})
	}
	return s
}

// look is one turn up to the model call. It returns the topics shown.
func (b *ownNotesBench) look(s perception.SurroundingsView) (topics string, commit func()) {
	b.t.Helper()
	b.snap.AtTick++
	snap := *b.snap // every turn has a snapshot of its own, which does not change
	return b.lookIn(&snap, s)
}

// lookIn is look with a snapshot of its own.
func (b *ownNotesBench) lookIn(snap *sim.Snapshot, s perception.SurroundingsView) (topics string, commit func()) {
	notes, commit := b.h.ownNotesFor(context.Background(), snap, "gideon", snap.Actors["gideon"], perception.Payload{Surroundings: s})
	var got []string
	for _, n := range notes {
		got = append(got, n.Topic)
	}
	return strings.Join(got, ", "), commit
}

// turn is a turn the model answered. It returns the search made and the topics shown.
func (b *ownNotesBench) turn(s perception.SurroundingsView) (query, topics string) {
	b.t.Helper()
	topics, commit := b.look(s)
	if commit == nil {
		b.t.Fatal("the turn has nothing to record")
	}
	commit()
	return b.search.queries(), topics
}

func (b *ownNotesBench) want(s perception.SurroundingsView, query, topics string) {
	b.t.Helper()
	gotQuery, gotTopics := b.turn(s)
	if gotQuery != query {
		b.t.Errorf("at %q: searched %q, want %q", s.StructureName, gotQuery, query)
	}
	if gotTopics != topics {
		b.t.Errorf("at %q: showed %q, want %q", s.StructureName, gotTopics, topics)
	}
}

// What is new in the scene decides whether there is a search, and what for.
func TestOwnNotes_SearchesOnlyForWhatIsNew(t *testing.T) {
	b := newOwnNotesBench(t)
	b.want(at("General Store", "Josiah Thorne"), "Josiah Thorne, General Store", "")
	b.want(at("General Store", "Josiah Thorne"), "", "")                                              // nothing new
	b.want(at("General Store", "Josiah Thorne", "Hannah Boggs"), "Hannah Boggs", "")                  // somebody comes in
	b.want(at("General Store", "Hannah Boggs"), "", "")                                               // somebody leaves
	b.want(at("General Store", "Josiah Thorne", "Hannah Boggs"), "Josiah Thorne", "")                 // and is back
	b.want(at("", "Hannah Boggs"), "", "")                                                            // on the road with her
	b.want(at("Mill", "Hannah Boggs"), "Mill", "")                                                    // the two arrive
	b.want(at(""), "", "")                                                                            // on the road alone
	b.want(at("Mill"), "Mill", "")                                                                    // back at the mill, alone
	b.want(perception.SurroundingsView{NearbyStructureName: "Ellis Farm"}, "Ellis Farm", "")          // outdoors by a place
	b.want(perception.SurroundingsView{NearbyStructureName: "Ellis Farm", StructureName: ""}, "", "") // still there
}

// Outside a conversation, the people in earshot count. Joining them in one does
// not make them new.
func TestOwnNotes_PeopleInEarshotCount(t *testing.T) {
	b := newOwnNotesBench(t)
	near := at("Mill", "Joseph Scott")
	near.CoPresent, near.HuddleMembers = near.HuddleMembers, nil
	b.want(near, "Joseph Scott, Mill", "")
	b.want(at("Mill", "Joseph Scott"), "", "")
}

// Somebody he does not know by name is not looked up, and is new once he does.
func TestOwnNotes_AStrangerIsNotLookedUp(t *testing.T) {
	b := newOwnNotesBench(t)
	s := at("Inn", "Silas Withrow")
	s.HuddleMembers[0].Acquainted = false
	b.want(s, "Inn", "")
	b.want(at("Inn", "Silas Withrow"), "Silas Withrow", "")
}

// In a crowd, a search has at most four names. The others have theirs next turn.
func TestOwnNotes_ACrowdIsLookedUpOverSomeTurns(t *testing.T) {
	b := newOwnNotesBench(t)
	crowd := at("Tavern", "A", "B", "C", "D", "E", "F")
	b.want(crowd, "A, B, C, D, Tavern", "")
	b.want(crowd, "E, F", "")
	b.want(crowd, "", "")
}

// The search is his own memorize notes only, with a deadline.
func TestOwnNotes_SearchIsHisOwnNotes(t *testing.T) {
	b := newOwnNotesBench(t)
	b.look(at("Mill"))
	if got, want := b.search.searches[0], (ownNotesSearch{"zbbs-gideon-marsh", "Mill", "memory/", 40, true}); got != want {
		t.Errorf("searched %+v, want %+v", got, want)
	}
	// A villager of a shared agent has his notes under his own name.
	b.snap.Actors["gideon"] = &sim.ActorSnapshot{DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, LLMAgent: "salem-vendor"}
	b.look(at("Mill"))
	if got, want := b.search.searches[1], (ownNotesSearch{"salem-vendor", "Mill", "lewis-walker/memory/", 40, true}); got != want {
		t.Errorf("searched %+v, want %+v", got, want)
	}
}

// Nobody is looked up with the setting off, without a searcher, or for an actor
// with no notes of its own. For the nameless shared villager a search would read
// everybody's notes.
func TestOwnNotes_NoSearch(t *testing.T) {
	for name, change := range map[string]func(b *ownNotesBench){
		"the setting is off": func(b *ownNotesBench) { b.snap.OwnNotesEnabled = false },
		"no searcher":        func(b *ownNotesBench) { b.h.ownNotes = nil },
		"no agent":           func(b *ownNotesBench) { b.snap.Actors["gideon"].LLMAgent = " " },
		"a player":           func(b *ownNotesBench) { b.snap.Actors["gideon"].Kind = sim.KindPC },
		"a shared villager with no name": func(b *ownNotesBench) {
			b.snap.Actors["gideon"] = &sim.ActorSnapshot{DisplayName: "??", Kind: sim.KindNPCShared, LLMAgent: "salem-vendor"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9))
			change(b)
			topics, commit := b.look(at("Mill", "Joseph Scott"))
			if q := b.search.queries(); q != "" || topics != "" || commit != nil {
				t.Errorf("searched %q, showed %q, records %v; want none", q, topics, commit != nil)
			}
		})
	}
}

// At most two notes, best first, none under the cutoff and none that is empty.
func TestOwnNotes_BestTwoOverTheCutoff(t *testing.T) {
	b := newOwnNotesBench(t,
		noteHit("blank", "Blank", "  ", 0.95), noteHit("a", "A", "a", 0.9), noteHit("b", "B", "b", 0.6), noteHit("c", "C", "c", 0.6))
	b.want(at("Mill"), "Mill", "A, B")

	b = newOwnNotesBench(t, noteHit("a", "A", "a", 0.59))
	b.want(at("Mill"), "Mill", "")
	b.snap.OwnNotesMinScorePct = 50 // an operator's change holds from the next arrival
	b.want(at("Inn"), "Inn", "A")
}

// A note is shown once a day. The next arrival gets the next best ones, and the
// next day starts again.
func TestOwnNotes_NoRepeatTheSameDay(t *testing.T) {
	b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9), noteHit("b", "B", "b", 0.8), noteHit("c", "C", "c", 0.7))
	b.want(at("Mill"), "Mill", "A, B")
	b.want(at("Mill"), "", "")
	b.want(at("Inn"), "Inn", "C")
	b.want(at("Mill"), "Mill", "")
	b.snap.LocalDateUTC = b.snap.LocalDateUTC.AddDate(0, 0, 1)
	b.want(at("Mill"), "", "") // midnight alone is no arrival
	b.want(at("Inn"), "Inn", "A, B")
}

// The model call failed: he saw nothing, so the retry is the same turn again.
func TestOwnNotes_AFailedTurnIsLookedUpAgain(t *testing.T) {
	b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9))
	if topics, _ := b.look(at("Mill")); topics != "A" {
		t.Fatalf("showed %q, want A", topics)
	}
	b.search.queries()
	b.want(at("Mill"), "Mill", "A")
}

// Two turns of one villager overlap: the world gave up on the one at the Mill, and
// the one at the Inn began after it. Whichever is recorded last, the scene is the
// Inn and the notes of both are shown for today.
func TestOwnNotes_TwoTurnsOfOneVillager(t *testing.T) {
	for _, millLast := range []bool{true, false} {
		b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9))
		_, mill := b.look(at("Mill"))
		b.search.hits = []llm.MemoryHit{noteHit("b", "B", "b", 0.9)}
		_, inn := b.look(at("Inn"))
		if millLast {
			inn()
			mill()
		} else {
			mill()
			inn()
		}
		b.search.queries()
		b.search.hits = []llm.MemoryHit{noteHit("a", "A", "a", 0.9), noteHit("b", "B", "b", 0.9)}
		b.want(at("Inn"), "", "")
		b.want(at("Mill"), "Mill", "")
	}
}

// The old turn's worker was held up: it looks, and is recorded, after the new turn
// is done. Its snapshot still says that it is the older one, of today or of
// yesterday.
func TestOwnNotes_AnOldTurnThatLooksLate(t *testing.T) {
	for _, days := range []int{0, 1} {
		b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9))
		old := *b.snap
		b.snap.LocalDateUTC = b.snap.LocalDateUTC.AddDate(0, 0, days)
		b.want(at("Inn"), "Inn", "A")
		_, mill := b.lookIn(&old, at("Mill"))
		mill()
		b.search.queries()
		b.want(at("Inn"), "", "")
		b.want(at("Tavern"), "Tavern", "") // A was shown today, at the Inn
	}
}

// A question before the court has a time limit: no search, and the scene is still
// new on the next turn.
func TestOwnNotes_NotForAQuestionInCourt(t *testing.T) {
	b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9))
	s := at("Meeting House")
	notes, commit := b.h.ownNotesFor(context.Background(), b.snap, "gideon", b.snap.Actors["gideon"],
		perception.Payload{Surroundings: s, CourtQuestion: &perception.CourtQuestionView{}})
	if q := b.search.queries(); q != "" || notes != nil || commit != nil {
		t.Errorf("searched %q, showed %v, records %v; want none", q, notes, commit != nil)
	}
	b.want(s, "Meeting House", "A")
}

// A failed search shows nothing, and is not tried again until the next arrival.
func TestOwnNotes_AFailedSearchWaitsForTheNextArrival(t *testing.T) {
	b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9))
	b.search.hits, b.search.err = nil, errors.New("down")
	b.want(at("Mill"), "Mill", "")
	b.search.hits, b.search.err = []llm.MemoryHit{noteHit("a", "A", "a", 0.9)}, nil
	b.want(at("Mill"), "", "")
	b.want(at("Inn"), "Inn", "A")
}

// A search that hangs ends with the deadline, and the turn goes on.
func TestOwnNotes_AHangingSearchEnds(t *testing.T) {
	b := newOwnNotesBench(t)
	b.h.ownNotes = hangingOwnNotes{}
	start := time.Now()
	topics, commit := b.look(at("Mill"))
	if topics != "" || commit == nil {
		t.Errorf("showed %q, records %v; want nothing shown and the turn recorded", topics, commit != nil)
	}
	if took := time.Since(start); took > ownNotesTimeout+time.Second {
		t.Errorf("took %v, want about %v", took, ownNotesTimeout)
	}
}

type hangingOwnNotes struct{}

func (hangingOwnNotes) SearchOwnNotes(ctx context.Context, _, _, _ string, _ int) ([]llm.MemoryHit, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// The record of somebody who left the village goes the next day. One of today
// stays: he may have come after this turn's snapshot was taken.
func TestOwnNotes_ForgetsWhoIsGone(t *testing.T) {
	b := newOwnNotesBench(t)
	b.h.ownNotesSeen.actors["peddler"] = ownNotesSeen{place: "Inn", day: "2026-12-16"}
	b.h.ownNotesSeen.actors["tinker"] = ownNotesSeen{place: "Inn", day: "2026-12-17"}
	b.turn(at("Mill"))
	if _, there := b.h.ownNotesSeen.actors["peddler"]; there {
		t.Error("the peddler's record is still there")
	}
	if _, there := b.h.ownNotesSeen.actors["tinker"]; !there {
		t.Error("the tinker's record of today is gone")
	}
	if b.h.ownNotesSeen.actors["gideon"].place != "Mill" {
		t.Error("Gideon's own record is gone")
	}
}

// Workers run the turns of different villagers at the same time (for -race).
func TestOwnNotes_TurnsAtTheSameTime(t *testing.T) {
	b := newOwnNotesBench(t, noteHit("a", "A", "a", 0.9))
	for i := 0; i < 8; i++ {
		b.snap.Actors[sim.ActorID(fmt.Sprint(i))] = b.snap.Actors["gideon"]
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id sim.ActorID) {
			defer wg.Done()
			for _, place := range []string{"Mill", "Inn", "Tavern"} {
				_, commit := b.h.ownNotesFor(context.Background(), b.snap, id, b.snap.Actors[id], perception.Payload{Surroundings: at(place, "Joseph Scott")})
				commit()
			}
		}(sim.ActorID(fmt.Sprint(i)))
	}
	wg.Wait()
}

// A whole turn: the note is in the prompt of every call, the one after the
// self-state refresh too, and not in the part that is kept as history.
func TestHarness_OwnNotesOnEveryRoundOfTheTurn(t *testing.T) {
	r := NewRegistry()
	eatFn := func(in HandlerInput) (sim.Command, error) {
		return sim.Command{Fn: func(world *sim.World) (any, error) {
			world.Actors[in.ActorID].Goods.Spend("bread", 1)
			return sim.ConsumeResult{Kind: "bread", Requested: 1, Consumed: 1}, nil
		}}, nil
	}
	if err := r.RegisterCommit("eat", json.RawMessage(`{"type":"object"}`), passthroughDecode, eatFn, false); err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterTerminal("done"); err != nil {
		t.Fatal(err)
	}
	client := llm.NewFakeClient(
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c1", 0, "eat", `{}`)}}},
		llm.ScriptedTurn{Response: llm.Response{ToolCalls: []llm.RawToolCall{newToolCall("c2", 0, "done", `{}`)}}},
	)
	search := &scriptedOwnNotes{hits: []llm.MemoryHit{noteHit("a", "Bob and the shovel", "Bob owes me a shovel.", 0.9)}}
	f := newIntegrationFixtureWith(t, HarnessConfig{Client: client, Registry: r, OwnNotes: search})
	defer f.stop()

	now := time.Now()
	if _, err := f.world.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.OwnNotesEnabled = true
		world.Settings.OwnNotesMinScorePct = 60
		world.Actors["bob"] = &sim.Actor{ID: "bob", DisplayName: "Bob Hale", CurrentHuddleID: "h1"}
		alice := world.Actors["alice"]
		alice.Kind = sim.KindNPCStateful
		alice.LLMAgent = "zbbs-alice"
		alice.CurrentHuddleID = "h1"
		alice.Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": 3})
		alice.Acquaintances = map[string]sim.Acquaintance{"Bob Hale": {}}
		world.Huddles["h1"] = &sim.Huddle{ID: "h1", Members: map[sim.ActorID]struct{}{"alice": {}, "bob": {}}, StartedAt: now}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	seedDueWarrant(t, f.world, now)
	if _, err := f.world.Send(sim.EvaluateReactors(now)); err != nil {
		t.Fatal(err)
	}
	if rec := f.waitForTerminalTelemetry(t); rec.Kind == "failed" || rec.Kind == "stale" {
		t.Fatalf("tick did not complete cleanly: kind=%q", rec.Kind)
	}

	if got := search.queries(); got != "Bob Hale" {
		t.Errorf("searched %q, want one search for Bob Hale", got)
	}
	reqs := client.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests: got %d, want 2", len(reqs))
	}
	if reqs[0].EphemeralContext == reqs[1].EphemeralContext {
		t.Error("the self-state was not refreshed between the calls, so this does not test it")
	}
	for i, req := range reqs {
		if !strings.Contains(req.EphemeralContext, "Bob and the shovel: Bob owes me a shovel.") {
			t.Errorf("call %d has no note:\n%s", i+1, req.EphemeralContext)
		}
		for _, m := range req.Messages {
			if strings.Contains(m.Content, "shovel") {
				t.Errorf("call %d keeps the note as history: %q", i+1, m.Content)
			}
		}
	}
}

// The first call of the turn fails. The record must not say that he saw the note.
func TestHarness_OwnNotesAreNotRecordedWhenTheModelDoesNotAnswer(t *testing.T) {
	r := NewRegistry()
	if err := r.RegisterTerminal("done"); err != nil {
		t.Fatal(err)
	}
	client := llm.NewFakeClient(llm.ScriptedTurn{Err: &llm.Error{Class: llm.ErrorTransport, Message: "down"}})
	search := &scriptedOwnNotes{hits: []llm.MemoryHit{noteHit("a", "A", "a", 0.9)}}
	h, err := NewHarness(HarnessConfig{Client: client, Registry: r, OwnNotes: search})
	if err != nil {
		t.Fatal(err)
	}
	w, cancel := newHarnessWorld(t, "attempt-A")
	defer cancel()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Settings.OwnNotesEnabled = true
		alice := world.Actors["alice"]
		alice.Kind = sim.KindNPCStateful
		alice.LLMAgent = "zbbs-alice"
		alice.CurrentHuddleID = "h1"
		alice.Acquaintances = map[string]sim.Acquaintance{"Bob Hale": {}}
		world.Actors["bob"] = &sim.Actor{ID: "bob", DisplayName: "Bob Hale", CurrentHuddleID: "h1"}
		world.Huddles["h1"] = &sim.Huddle{ID: "h1", Members: map[sim.ActorID]struct{}{"alice": {}, "bob": {}}, StartedAt: time.Now()}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	warrants := []sim.WarrantMeta{{TriggerActorID: "bob", Reason: sim.BasicWarrantReason{K: sim.WarrantKindNPCSpoke}}}
	if res := h.RunTick(context.Background(), w, newTestJob("attempt-A", warrants)); res.ModelAnswered {
		t.Fatalf("the model answered: %+v", res)
	}
	if got := search.queries(); got != "Bob Hale" {
		t.Errorf("searched %q, want Bob Hale", got)
	}
	if n := len(h.ownNotesSeen.actors); n != 0 {
		t.Errorf("%d records, want none", n)
	}
}
