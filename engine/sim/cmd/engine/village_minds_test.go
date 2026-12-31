package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/handlers"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// recorder is on the line of a village, and keeps every byte that its engine receives from
// other villages.
type recorder struct {
	url string
	mu  sync.Mutex
	got bytes.Buffer
}

func recordLine(t *testing.T, url string) *recorder {
	t.Helper()
	address, path, _ := strings.Cut(strings.TrimPrefix(url, "ws://"), "/")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	r := &recorder{url: "ws://" + listener.Addr().String() + "/" + path}
	go func() {
		for {
			engine, err := listener.Accept()
			if err != nil {
				return
			}
			coordinator, err := net.Dial("tcp", address)
			if err != nil {
				engine.Close()
				continue
			}
			go func() { _, _ = io.Copy(coordinator, engine); coordinator.Close() }()
			go func() { _, _ = io.Copy(io.MultiWriter(engine, r), coordinator); engine.Close() }()
		}
	}()
	return r
}

func (r *recorder) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.got.Write(b)
}

func (r *recorder) has(words string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return bytes.Contains(r.got.Bytes(), []byte(words))
}

// What the traveler has at home. He says the first one aloud, and nobody may hear of the others.
const (
	noteSaid    = "TAMARACK"
	noteUnsaid  = "BONESET"
	aboutHim    = "QUILLWORT"
	hisThought  = "SASSAFRAS"
	whatHeWrote = "MARJORAM"
)

// travelersHome is the memory-api of Salem. When a traveler is asked, he looks into his
// memory, makes a note, and says what he found, if somebody can hear him.
type travelersHome struct {
	promptReader
	mu       sync.Mutex
	travels  map[string]bool // by id
	asked    []llm.Request
	searched []string
	saved    []string
	kept     []llm.PersistRequest
	slow     chan struct{} // if not nil, a traveler's agent answers when it is closed
	began    chan struct{}
}

func (h *travelersHome) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	h.mu.Lock()
	if !h.travels[req.SimActorID] {
		h.mu.Unlock()
		return h.promptReader.Complete(ctx, req)
	}
	h.asked = append(h.asked, req)
	slow, round := h.slow, len(req.Messages)
	h.mu.Unlock()
	if slow != nil {
		h.began <- struct{}{}
		select {
		case <-slow:
		case <-ctx.Done():
			return llm.Response{}, &llm.Error{Class: llm.ErrorContextCancelled, Message: "too late", Cause: ctx.Err()}
		}
	}
	do := func(name string, args map[string]string) (llm.Response, error) {
		raw, _ := json.Marshal(args)
		return llm.Response{Content: hisThought, ToolCalls: []llm.RawToolCall{{ID: "call_" + name, Name: name, Arguments: raw}}}, nil
	}
	speaks := slices.ContainsFunc(req.Tools, func(t llm.ToolSpec) bool { return t.Name == "speak" })
	switch {
	case slow != nil: // for TestAMindOnTheWay: at once something that Beverly would hear
		return do("speak", map[string]string{"text": noteSaid})
	case !speaks || req.Messages[0].Role == llm.RoleTool:
		return do("done", nil)
	case round == 1:
		return do("recall", map[string]string{"query": "the well"})
	case round == 3:
		return do("memorize", map[string]string{"topic": "John Ellis", "body": whatHeWrote})
	}
	return do("speak", map[string]string{"text": "At home they call it the " + noteSaid + " well."})
}

func (h *travelersHome) SearchMemory(_ context.Context, s llm.MemorySearch) ([]llm.MemoryHit, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.searched = append(h.searched, s.Namespace+" "+s.SlugPrefix)
	return []llm.MemoryHit{{Heading: "## the well", ChunkText: noteSaid + " and " + noteUnsaid}}, nil
}

func (h *travelersHome) SaveNote(_ context.Context, namespace, slug, _, _, _ string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.saved = append(h.saved, namespace+" "+slug)
	return nil
}

func (h *travelersHome) PersistToolResults(_ context.Context, req llm.PersistRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.kept = append(h.kept, req)
	return nil
}

// goes sends one of the villagers of Salem to Beverly, and waits until he is there.
func goes(t *testing.T, salem, beverly *connected, home *travelersHome, fits func(*sim.Actor) bool) (who, guest sim.ActorID, name, agent string) {
	t.Helper()
	for late := time.Now().Add(linkPatience); who == ""; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(late) {
			t.Fatal("nobody can go")
		}
		who = ask(salem, func(w *sim.World) (sim.ActorID, error) {
			for id, a := range w.Actors {
				if !fits(a) {
					continue
				}
				if _, err := sim.StartJourney(id, beverly.id, 1, 3, nil, time.Now()).Fn(w); err == nil {
					name, agent = a.DisplayName, a.LLMAgent
					return id, nil
				} else if errors.Is(err, sim.ErrNoTerms) {
					return "", nil
				}
			}
			return "", nil
		})
	}
	home.mu.Lock()
	home.travels[string(who)] = true
	home.mu.Unlock()
	guest, err := sim.GuestActorID(salem.id, who)
	if err != nil {
		t.Fatal(err)
	}
	beverly.eventually(name+" comes in", func(w *sim.World) bool { return w.Actors[guest] != nil })
	return who, guest, name, agent
}

// meets puts a guest beside somebody of Beverly, wakes him, and waits until he has spoken.
func (e *connected) meets(guest sim.ActorID) {
	e.t.Helper()
	ask(e, func(w *sim.World) (bool, error) {
		for _, a := range w.Actors {
			if a.Guest == nil && a.VisitorState == nil && a.LLMAgent != "" && a.InsideStructureID != "" && a.CurrentHuddleID == "" && a.State == sim.StateIdle {
				g := w.Actors[guest]
				g.Pos, g.InsideStructureID, g.InsideRoomID, g.MoveIntent = a.Pos, a.InsideStructureID, a.InsideRoomID, nil
				_, err := sim.NudgeActor(guest, sim.BasicWarrantReason{K: sim.WarrantKindAdmin}, time.Now()).Fn(w)
				return true, err
			}
		}
		return false, errors.New("nobody of Beverly is inside a house")
	})
}

func (h *travelersHome) of(who sim.ActorID) (asked []llm.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.asked {
		if r.SimActorID == string(who) {
			asked = append(asked, r)
		}
	}
	return asked
}

// TestAVillagerThinksAtHome is LLM-1549 with two real engines, the real coordinator and a
// memory-api of the test's own. A villager with an agent of his own and one of a shared agent
// are in Beverly, look into their memory, make a note, and say something out of it.
//
// The proof for the host: the recorder has every byte that its engine got from outside, and
// its own model was never asked for a guest. The only thing of theirs that is in there is what
// they said aloud.
func TestAVillagerThinksAtHome(t *testing.T) {
	t.Parallel()
	two := newTwoVillages(t)
	home := &travelersHome{promptReader: promptReader{kinds: map[string]int{}, spoken: map[string]int{}}, travels: map[string]bool{}}
	here := &hostsModel{promptReader: promptReader{kinds: map[string]int{}, spoken: map[string]int{}}}
	line := recordLine(t, two.url)
	salem := startVillageWith(t, two.salemDSN, two.url, two.keys["Salem"], home)
	beverly := startVillageWith(t, two.beverlyDSN, line.url, two.keys["Beverly"], here)
	salem.untilWorldKnows(beverly.id, true)
	beverly.untilWorldKnows(salem.id, true)
	salem.putSign(beverly.id)
	beverly.putSign(salem.id)
	secrets := []string{noteUnsaid, aboutHim, hisThought, whatHeWrote, "call_recall", "call_memorize", two.keys["Salem"]}

	for _, kind := range []sim.ActorKind{sim.KindNPCStateful, sim.KindNPCShared} {
		ask(salem, func(w *sim.World) (bool, error) { // who he is
			for _, a := range w.Actors {
				if a.Kind == sim.KindNPCShared {
					a.Narrative = &sim.NarrativeState{AboutMe: "I keep to my work. " + aboutHim}
				}
			}
			return true, nil
		})
		who, guest, name, agent := goes(t, salem, beverly, home, func(a *sim.Actor) bool { return a.Kind == kind && a.VisitorState == nil && a.Coins >= 3 })
		secrets = append(secrets, `"`+agent+`"`)
		beverly.meets(guest)
		beverly.eventually(name+" speaks from his own memory", func(w *sim.World) bool { return saidBy(w, guest, noteSaid) })

		prefix, _ := sim.MemoryPartition(kind, name)
		asked := home.of(who)
		first := asked[0]
		if first.Model != agent || first.SimActorName != name || strings.Contains(first.SimActorName, " of ") {
			t.Errorf("%s is asked as %q for %q", first.Model, first.SimActorName, name)
		}
		if has := strings.Contains(first.StableContext, aboutHim); has != (kind == sim.KindNPCShared) {
			t.Errorf("%s: who he is: %q", name, first.StableContext)
		}
		if !strings.Contains(first.EphemeralContext, "from Salem, and you are away from home. This is Beverly") {
			t.Errorf("%s does not read where he is: %.300q", name, first.EphemeralContext)
		}
		home.mu.Lock()
		if !slices.Contains(home.searched, agent+" "+prefix) {
			t.Errorf("%s searched in %q", name, home.searched)
		}
		if !slices.ContainsFunc(home.saved, func(at string) bool { return strings.HasPrefix(at, agent+" "+prefix+"villages/beverly/memory/") }) {
			t.Errorf("the notes of %s are in %q", name, home.saved)
		}
		home.mu.Unlock()
		// What his last tool said comes home too, into the same scene.
		for late := time.Now().Add(linkPatience); ; time.Sleep(20 * time.Millisecond) {
			home.mu.Lock()
			kept := slices.ContainsFunc(home.kept, func(p llm.PersistRequest) bool {
				return p.Model == agent && p.SceneID == first.SceneID && p.Results[0].ID == "call_speak"
			})
			all := slices.Clone(home.kept)
			home.mu.Unlock()
			if kept {
				break
			}
			if time.Now().After(late) {
				t.Fatalf("what the last tool said to %s is not in his history: %+v", name, all)
			}
		}
		comesHomeAgain(t, salem, beverly, who, guest, name, agent+"|"+prefix)
	}

	if !line.has("mind_answer") || !line.has(noteSaid) {
		t.Error("the recorder does not have what he said, so it proves nothing")
	}
	for _, secret := range secrets {
		if line.has(secret) {
			t.Errorf("the engine of Beverly has got %q", secret)
		}
	}
	here.mu2.Lock()
	defer here.mu2.Unlock()
	for _, r := range here.asked {
		if strings.HasSuffix(r.SimActorName, " of Salem") || r.Model == "" {
			t.Errorf("Beverly's own model was asked for %q", r.SimActorName)
		}
		for _, secret := range secrets[:4] {
			if strings.Contains(r.StableContext+r.EphemeralContext+r.Messages[0].Content, secret) {
				t.Errorf("a prompt of %s in Beverly has %q", r.SimActorName, secret)
			}
		}
	}
	// M11: far below what fits into a frame. A crowd or a full pack can make it larger.
	var sent struct {
		Messages []struct {
			Kind  string
			Bytes int
		}
	}
	two.look("/api/messages?a=Salem&b=Beverly&limit=300", &sent)
	largest := 0
	for _, m := range sent.Messages {
		if m.Kind == wire.MindCall {
			largest = max(largest, m.Bytes)
		}
	}
	t.Logf("the largest call has %d bytes", largest)
	if largest == 0 || largest > wire.MaxFrame/4 {
		t.Errorf("the largest call has %d bytes", largest)
	}
	var numbers struct{ Days []coordinator.Day }
	two.look("/api/daily", &numbers)
	n := map[string]float64{}
	for _, v := range numbers.Days[0].Villages {
		if v.Name == "Salem" {
			n = v.Numbers
		}
	}
	if n["mind_calls"] < 2 || n["mind_answers"] < 2 || n["mind_answers"] > n["mind_calls"] || n["most_mind_ms"] > n["mind_ms"] {
		t.Errorf("the numbers of Salem: %v", n)
	}
}

// comesHomeAgain is LLM-1550 in the same two engines: he goes, and his home has his day in
// Beverly, out of the log in Beverly's database, and reads that he was there.
func comesHomeAgain(t *testing.T, salem, beverly *connected, who, guest sim.ActorID, name, agent string) {
	t.Helper()
	ask(beverly, func(w *sim.World) (bool, error) {
		_, err := sim.SendGuestHome(guest, time.Now()).Fn(w)
		if a, sign := w.Actors[guest], w.SignTo(salem.id, sim.TilePos{}); err == nil && a != nil && sign != nil {
			_, err = sim.SetActorPosition(guest, sim.TilePos{X: sign.Pos.Tile().X, Y: sign.Pos.Tile().Y + 1}, time.Now()).Fn(w)
		}
		return true, err
	})
	if ask(beverly, func(w *sim.World) (bool, error) { return w.Actors[guest] != nil, nil }) {
		ask(beverly, func(w *sim.World) (bool, error) { // he need not walk for this test
			_, err := sim.GuestLeaves(guest, time.Now()).Fn(w)
			return true, err
		})
	}
	salem.eventually(name+" is home", func(w *sim.World) bool { return w.Actors[who] != nil })
	today := ""
	salem.eventually("his day in Beverly is home", func(w *sim.World) bool {
		v := w.Actors[who].Visits
		if len(v) == 1 {
			today = v[0].Told
		}
		return today != ""
	})
	// The last day that came can be one of somebody else: a host says a day again when the
	// answer takes long, and the answer waits for a save.
	salem.days.mu.Lock()
	days := slices.Clone(salem.days.got)
	salem.days.mu.Unlock()
	got := ""
	for _, day := range days {
		if strings.HasPrefix(day, agent+"|"+name+"|Beverly|"+today+": ") {
			got = day
		}
	}
	if got == "" {
		t.Errorf("llm-memory-api of Salem has no day of %s: %q", name, days)
	} else if !strings.Contains(got, name+" spoke At home they call it the "+noteSaid+" well.") || strings.Contains(got, name+" of Salem") {
		t.Errorf("llm-memory-api of Salem has %q", got)
	}
	snap := salem.world.Published()
	if v := snap.Actors[who].LastVisit(); v == nil || v.VillageName != "Beverly" {
		t.Errorf("his last visit is %+v", v)
	} else if met := snap.Actors[who].MetOn(v, snap); len(met) == 0 || !strings.HasSuffix(met[0].Name, " of Beverly") {
		t.Errorf("he has met %+v", met)
	}
	beverly.eventually("Beverly knows that the day is saved", func(w *sim.World) bool {
		v := w.AwayActors[guest].Visits
		return len(v) == 1 && v[0].Told == today
	})
}

// hostsModel is the model of the village that has the guests.
type hostsModel struct {
	promptReader
	mu2   sync.Mutex
	asked []llm.Request
}

func (m *hostsModel) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	m.mu2.Lock()
	m.asked = append(m.asked, req)
	m.mu2.Unlock()
	return m.promptReader.Complete(ctx, req)
}

// What can happen while the home works on a call. The turn in Beverly ends then, and does not
// wait for the 90 seconds, so nobody there waits for him. The answer that the agent gives later
// is not heard there.
func TestAMindOnTheWay(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		happens func(*testing.T, twoVillages, *connected, sim.ActorID)
		ends    bool // at once, or with the answer
	}{
		"the home stops (M3)": {func(_ *testing.T, _ twoVillages, salem *connected, _ sim.ActorID) { salem.stop() }, true},
		"the road is another one (M2)": {func(t *testing.T, two twoVillages, _ *connected, _ sim.ActorID) {
			two.command(func() (string, error) { return two.store.PartRoad(t.Context(), "Salem", "Beverly") })
			two.command(func() (string, error) { return two.store.JoinRoad(t.Context(), "Salem", "Beverly") })
		}, true},
		"he is called home (M9)": {func(_ *testing.T, _ twoVillages, salem *connected, who sim.ActorID) {
			ask(salem, func(w *sim.World) (bool, error) { _, err := sim.BringBack(who, time.Now()).Fn(w); return true, err })
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			two := newTwoVillages(t)
			home := &travelersHome{
				promptReader: promptReader{kinds: map[string]int{}, spoken: map[string]int{}}, travels: map[string]bool{},
				slow: make(chan struct{}), began: make(chan struct{}, 100),
			}
			salem := startVillageWith(t, two.salemDSN, two.url, two.keys["Salem"], home)
			beverly := startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
			salem.untilWorldKnows(beverly.id, true)
			beverly.untilWorldKnows(salem.id, true)
			salem.putSign(beverly.id)
			beverly.putSign(salem.id)
			who, guest, _, _ := goes(t, salem, beverly, home, func(a *sim.Actor) bool { return a.Kind == sim.KindNPCStateful && a.Coins >= 3 })
			beverly.meets(guest)
			select {
			case <-home.began:
			case <-time.After(linkPatience):
				t.Fatal("his agent is not asked")
			}
			thinks := func(w *sim.World) bool { return w.Actors[guest] != nil && w.Actors[guest].TickInFlight }
			if !ask(beverly, func(w *sim.World) (bool, error) { return thinks(w), nil }) {
				t.Fatal("no turn of his is on its way")
			}
			at := time.Now()
			c.happens(t, two, salem, who)
			if c.ends {
				beverly.eventually("his turn ends", func(w *sim.World) bool { return !thinks(w) })
				if took := time.Since(at); took > 30*time.Second {
					t.Errorf("it took %s", took)
				}
			}
			close(home.slow)
			beverly.eventually("his turn ends", func(w *sim.World) bool { return !thinks(w) })
			// Whoever is called home still speaks while the fog closes (LLM-1638).
			if heard := ask(beverly, func(w *sim.World) (bool, error) { return saidBy(w, guest, noteSaid), nil }); heard == c.ends {
				t.Errorf("the answer was heard: %v", heard)
			}
		})
	}
}

// saidBy reports whether somebody has said something with this word in it.
func saidBy(w *sim.World, who sim.ActorID, word string) bool {
	for _, h := range w.Huddles {
		for _, u := range h.RecentUtterances {
			if u.SpeakerID == who && strings.Contains(u.Text, word) {
				return true
			}
		}
	}
	return false
}

// The first answer of the village that was asked counts, and nothing else (M4, M5, M6).
func TestMindKeeper_Answers(t *testing.T) {
	k := &mindKeeper{waiting: map[string]waitingMind{}, lines: map[mindLine][]mindMessage{}}
	w := waitingMind{village: "salem", session: "s", answer: make(chan handlers.MindAnswer, 1)}
	k.waiting["1"] = w
	session := "s"
	say := func(id, from, body string) {
		k.answered(t.Context(), wire.Message{ID: id, From: from, Session: session, Body: json.RawMessage(body)})
	}
	say("1", "ipswich", `{"turn":"wrong"}`)
	say("2", "salem", `{"turn":"wrong"}`)
	session = "another"
	say("1", "salem", `{"turn":"wrong"}`)
	session = "s"
	select {
	case a := <-w.answer:
		t.Fatalf("%+v", a)
	default:
	}
	say("1", "salem", `{"turn":"right"}`)
	say("1", "salem", `{"turn":"again"}`)
	if a := <-w.answer; a.Turn != "right" {
		t.Errorf("%+v", a)
	}
	select {
	case a, ok := <-w.answer:
		t.Errorf("a second answer: %+v %v", a, ok)
	default:
	}

	// One that cannot be read, and one that the coordinator did not take.
	for id, end := range map[string]func(){
		"3": func() { say("3", "salem", `[]`) },
		"4": func() { k.end("4", "salem", "", nil) },
	} {
		w := waitingMind{village: "salem", session: "s", answer: make(chan handlers.MindAnswer, 1)}
		k.waiting[id] = w
		end()
		if a, ok := <-w.answer; ok {
			t.Errorf("%s: %+v", id, a)
		}
	}
}

// Calls about one trip are worked on one after the other, in their order, and only so many may
// wait (M17). Those about another trip go on beside them.
func TestMindKeeper_Lines(t *testing.T) {
	holds, done := make(chan struct{}), make(chan string, 100)
	fake := llm.NewFakeClient()
	home, err := handlers.NewHomeMind(fake, fake, fake, func(ctx context.Context, _, trip, turn string, _ bool) (sim.TravelerMind, error) {
		if strings.HasPrefix(trip, "1") {
			<-holds
		}
		done <- trip[:1] + turn
		return sim.TravelerMind{}, sim.MindNotHere
	})
	if err != nil {
		t.Fatal(err)
	}
	// The road to Beverly is open in the session "s".
	open := villagelink.Status{Roads: []wire.Road{{VillageID: "beverly", Open: true, Session: "s"}}}
	k := &mindKeeper{
		home: home, waiting: map[string]waitingMind{}, lines: map[mindLine][]mindMessage{},
		status: func() (villagelink.Status, <-chan struct{}) { return open, nil },
	}
	session := "s"
	call := func(trip, turn string) {
		body, _ := json.Marshal(handlers.MindCall{Trip: strings.Repeat(trip, 8) + "-0000-4000-8000-000000000000", Turn: turn, Reads: "a"})
		k.called(t.Context(), wire.Message{From: "beverly", Session: session, Kind: wire.MindCall, Body: body})
	}
	call("1", "a")
	for { // until it is worked on, and the line is empty again
		k.mu.Lock()
		n := 0
		for _, l := range k.lines {
			n += len(l)
		}
		k.mu.Unlock()
		if n == 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	for _, turn := range []string{"b", "c", "d", "e", "f"} { // callsInLine of them
		call("1", turn)
	}
	call("2", "a")
	if got := <-done; got != "2a" {
		t.Errorf("%s: the other trip waits", got)
	}
	// From before the road was shut and opened again: it is not worked on.
	session = "older"
	call("3", "a")
	close(holds)
	k.wait()
	close(done)
	var got []string
	for d := range done {
		got = append(got, d)
	}
	if want := []string{"1a", "1b", "1c", "1d"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if len(k.lines) != 0 {
		t.Errorf("%d lines are left", len(k.lines))
	}
}
