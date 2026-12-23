package court

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm/memapi"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// live_test.go — LLM-1321, court days from the reading to the end, against a running
// world, a scripted Magistrate and a clock that the test moves. The rows are those of
// the walk table on the ticket.

const meetingHouse = sim.StructureID("019d9dd0-27db-728f-843a-5c9276b340d1")

func clock(hour, minute int) time.Time {
	return time.Date(2026, 12, 15, hour, minute, 0, 0, time.UTC)
}

// answer is one scripted model call.
type answer func(d *courtDayTest, req llm.Request) (llm.Response, error)

func tools(calls ...llm.RawToolCall) answer {
	return func(*courtDayTest, llm.Request) (llm.Response, error) { return llm.Response{ToolCalls: calls}, nil }
}

func summon(names ...string) answer {
	if names == nil {
		names = []string{}
	}
	return tools(call("s1", "summon", map[string]any{"names": names}))
}

const (
	rulingWords = "No ledger was ever kept in this village. There is no case."
	lastWords   = "Go home in peace."
)

// rules gives the ruling, and in the room his last words with it.
func rules() answer {
	return tools(call("r1", "rule", map[string]string{"result": "no_case", "words": rulingWords}),
		call("r2", "close_court", map[string]string{"words": lastWords}))
}

func fails(*courtDayTest, llm.Request) (llm.Response, error) {
	return llm.Response{}, errors.New("the model is down")
}

func prose(*courtDayTest, llm.Request) (llm.Response, error) {
	return llm.Response{Content: "I must think on it."}, nil
}

// takes lets the village clock run on while the model thinks.
func takes(long time.Duration, then answer) answer {
	return func(d *courtDayTest, req llm.Request) (llm.Response, error) {
		d.pass(long)
		return then(d, req)
	}
}

type spoken struct {
	who  string
	text string
	at   time.Time
}

// courtDayTest is a village on a court day. It is the runner's clock and its model.
type courtDayTest struct {
	t       *testing.T
	w       *sim.World
	r       *Runner
	records *fakeRecords
	cases   *fakeCases
	sink    *recordingSink

	mu       sync.Mutex
	now      time.Time
	script   []answer
	requests []llm.Request
	// persisted is the last answers of each session, which no call carries any more.
	persisted []llm.Request
	said      []string // the Magistrate's lines, with the time
	players   map[string]sim.ActorID
	news      map[string]int    // who was woken with a ruling
	seen      map[string]string // the first time a thing was seen: "call", "room", "no call", "no room"
	at        map[string]func() // what the test does at a time of day
	// answers is what people say when they are asked, by name, in turn: "" passes.
	// Somebody with nothing in it passes.
	answers map[string][]string
	spoken  []spoken // every line said in the village, whoever said it
	// shown is what each prompt with a question showed of the villager's own dealings.
	shown  []string
	always answer // what he does when the script is at its end
	// keeps are the requests that kept his cached prompt, and keep is what each one gets.
	keeps []kept
	keep  func(n int) (llm.CacheKept, error)
}

// kept is one request that kept the cached prompt of a session.
type kept struct {
	at  time.Time
	req llm.Request
}

func (d *courtDayTest) KeepCache(_ context.Context, req llm.Request, _ time.Duration) (llm.CacheKept, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.keeps = append(d.keeps, kept{d.now, req})
	if d.keep != nil {
		return d.keep(len(d.keeps))
	}
	return llm.CacheKept{Kept: true}, nil
}

// village gives the villagers their turns while a question of his stands, and lets the
// clock run: nothing else moves it, because the runner waits for the answer.
//
// The time goes by before the turn, never after it. An answer can end the question, and from
// that moment the runner moves the clock: with two of them at it, the time at which he does
// the next thing would be another one in each run (LLM-1344).
func (d *courtDayTest) village(ctx context.Context) {
	for ; ctx.Err() == nil; time.Sleep(200 * time.Microsecond) {
		if d.standing(ctx) == nil {
			continue
		}
		d.pass(2 * time.Second)
		asked := d.standing(ctx) // its time can be up now
		if asked == nil {
			continue
		}
		if asked.Turn != nil {
			d.turn(asked.Turn.ID, d.next(asked.Turn.Name))
			continue
		}
		// A player writes when the question is for them, or for the room.
		for name, id := range d.players {
			if words := d.next(name); words != "" {
				d.send(sim.SpeakTo(id, words, "", nil, false, d.time()))
			}
		}
	}
}

// standing is the question that stands now, or nil.
func (d *courtDayTest) standing(ctx context.Context) *sim.CourtStanding {
	res, err := d.w.SendContext(ctx, sim.CourtTestimony(0, d.time()))
	if err != nil {
		return nil // the court does not sit
	}
	return res.(sim.CourtTestimonyView).Standing
}

func (d *courtDayTest) next(name string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	all := d.answers[name]
	if len(all) == 0 {
		return ""
	}
	if d.answers[name] = all[1:]; len(all) == 1 {
		delete(d.answers, name)
	}
	return all[0]
}

// turn is one villager's turn, from the prompt that shows the question to its end.
func (d *courtDayTest) turn(id sim.ActorID, words string) {
	now := d.time()
	d.change(func(w *sim.World) {
		a := w.Actors[id]
		switch words {
		case walksOut:
			to := sim.StructureID("home")
			a.MoveIntent = &sim.MoveIntent{Destination: sim.MoveDestination{StructureID: &to}}
			return
		case noTurn:
			return
		}
		attempt := sim.TickAttemptID(fmt.Sprintf("%s-%d", id, now.UnixNano()))
		a.TickInFlight, a.TickAttemptID = true, attempt
		turn := []sim.Command{sim.ClaimTickScope(id, attempt)}
		status := sim.TickStatusDone
		if words != "" {
			turn = append(turn, sim.SpeakTo(id, words, "", nil, false, now))
			status = sim.TickStatusSuccess
		}
		for _, cmd := range append(turn, sim.CompleteReactorTick(id, attempt, sim.TickResult{TerminalStatus: status}, now)) {
			res, err := cmd.Fn(w)
			if err != nil {
				d.t.Errorf("%s answers %q: %v", id, words, err)
			}
			if claim, ok := res.(sim.TickScopeClaim); ok && claim.Snapshot != nil && claim.Snapshot.Actors[id].CourtQuestion != nil {
				line := string(id)
				for _, with := range claim.Snapshot.Actors[id].CourtQuestion.Dealings {
					line += " | " + strings.Join(with.Lines, " / ")
				}
				d.mu.Lock()
				d.shown = append(d.shown, line)
				d.mu.Unlock()
			}
		}
	})
}

// What somebody does instead of an answer: walksOut, or noTurn, when the engine gives
// them no turn at all.
const (
	walksOut = "-"
	noTurn   = "..."
)

func (d *courtDayTest) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	d.mu.Lock()
	req.Messages = slices.Clone(req.Messages)
	d.requests = append(d.requests, req)
	if len(d.script) == 0 {
		always := d.always
		d.mu.Unlock()
		if always != nil {
			return always(d, req)
		}
		return llm.Response{}, errors.New("the script is at its end")
	}
	next := d.script[0]
	d.script = d.script[1:]
	d.mu.Unlock()
	return next(d, req)
}

// set puts the clock to t, and passes none of the time between.
func (d *courtDayTest) set(t time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.now = t
}

func (d *courtDayTest) time() time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.now
}

// pass moves the clock, and runs the world's two-second tick as it goes.
func (d *courtDayTest) pass(long time.Duration) {
	end := d.time().Add(long)
	for d.time().Before(end) {
		d.mu.Lock()
		step := min(end.Sub(d.now), 10*time.Second)
		d.now = d.now.Add(step)
		now := d.now
		key := now.Format("15:04")
		do := d.at[key]
		delete(d.at, key)
		d.mu.Unlock()
		if do != nil {
			do()
		}
		d.send(sim.EvaluateFamiliarTick(now))
		d.look()
		if d.r != nil {
			d.r.keepCaches(d.r.ctx) // what keepLoop does by the real clock
		}
	}
}

// look notes when the call and the court begin and end.
func (d *courtDayTest) look() {
	now := d.time()
	_, err := d.w.Send(sim.CourtCallStatus(now))
	room := d.send(sim.CourtRoom(now)).(sim.CourtRoomView)
	// When a question ends because its time is up, the village and the runner can both be here.
	d.mu.Lock()
	defer d.mu.Unlock()
	note := func(on bool, begun, ended string) {
		if on && d.seen[begun] == "" {
			d.seen[begun] = now.Format("15:04")
		}
		if !on && d.seen[begun] != "" && d.seen[ended] == "" {
			d.seen[ended] = now.Format("15:04")
		}
	}
	note(err == nil, "call", "no call")
	note(room.Sitting, "room", "no room")
}

func (d *courtDayTest) send(cmd sim.Command) any {
	d.t.Helper()
	res, err := d.w.Send(cmd)
	if err != nil {
		d.t.Errorf("command at %s: %v", d.time().Format("15:04:05"), err)
	}
	return res
}

func (d *courtDayTest) change(fn func(w *sim.World)) {
	d.t.Helper()
	d.send(sim.Command{Fn: func(w *sim.World) (any, error) { fn(w); return nil, nil }})
}

// file brings a case, and returns its id.
func (d *courtDayTest) file(at time.Time, complaint string, parties ...string) sim.CourtCaseID {
	d.t.Helper()
	return d.send(sim.FileCourtCase("gideon", parties, complaint, at, true)).(sim.CourtFileResult).Case.ID
}

func (d *courtDayTest) courtCase(id sim.CourtCaseID) *sim.CourtCase {
	d.t.Helper()
	for _, c := range d.send(sim.CourtCaseList()).([]*sim.CourtCase) {
		if c.ID == id {
			return c
		}
	}
	d.t.Fatalf("no case %s", id)
	return nil
}

// tick runs the runner's minute, and waits until what it started is over.
func (d *courtDayTest) tick() {
	d.t.Helper()
	d.r.tick()
	d.idle()
}

func (d *courtDayTest) idle() {
	d.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		d.r.mu.Lock()
		busy := d.r.sitting
		d.r.mu.Unlock()
		if !busy {
			d.look()
			return
		}
		if time.Now().After(deadline) {
			d.t.Fatal("the court does not end")
		}
	}
}

// restart is a new runner on the same village: the old one's sessions are gone.
func (d *courtDayTest) restart() {
	d.r = &Runner{ctx: d.r.ctx, w: d.w, client: d, records: d.records, notes: d.r.notes, cases: d.cases,
		lastAttempt: map[sim.CourtCaseID]time.Time{}, begun: map[sim.CourtCaseID]bool{}, now: d.time,
		sleep: func(ctx context.Context, long time.Duration) error { d.pass(long); return ctx.Err() }}
}

// newCourtDay is 11:30 on a day with the live court on. Constable Gideon Marsh and
// Josiah Thorne are in the Meeting House, Lewis Walker is at home.
func newCourtDay(t *testing.T, script ...answer) *courtDayTest {
	t.Helper()
	return newCourtDayWith(t, nil, script...)
}

// newCourtDayWith has one more person in the Meeting House.
func newCourtDayWith(t *testing.T, guest *sim.Actor, script ...answer) *courtDayTest {
	t.Helper()
	repo, seeds := mem.NewRepository()
	two := 2
	seeds.Assets.Seed(map[sim.AssetID]*sim.Asset{"house": {ID: "house", DoorOffsetX: &two, DoorOffsetY: &two}})
	objects, structures := map[sim.VillageObjectID]*sim.VillageObject{}, map[sim.StructureID]*sim.Structure{}
	for i, id := range []sim.StructureID{meetingHouse, "home"} {
		objects[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id), AssetID: "house", Pos: sim.WorldPos{X: 320 * float64(i+1), Y: 320}}
		structures[id] = &sim.Structure{ID: id, DisplayName: string(id)}
	}
	seeds.VillageObjects.Seed(objects)
	seeds.Structures.Seed(structures)
	person := func(id sim.ActorID, name string, in sim.StructureID) *sim.Actor {
		return &sim.Actor{ID: id, DisplayName: name, Kind: sim.KindNPCStateful, LLMAgent: string(id), State: sim.StateIdle, InsideStructureID: in, Coins: 20,
			Inventory: map[sim.ItemKind]int{}, Attributes: map[string][]byte{}}
	}
	gideon := person("gideon", "Constable Gideon Marsh", meetingHouse)
	gideon.Attributes[sim.AttrConstable] = nil
	people := map[sim.ActorID]*sim.Actor{
		"gideon": gideon,
		"josiah": person("josiah", "Josiah Thorne", meetingHouse),
		"lewis":  person("lewis", "Lewis Walker", "home"),
	}
	if guest != nil {
		guest.InsideStructureID = meetingHouse
		people[guest.ID] = guest
	}
	seeds.Actors.Seed(people)
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	d := &courtDayTest{t: t, w: w, script: script, records: &fakeRecords{}, cases: &fakeCases{}, sink: &recordingSink{}, now: clock(11, 30),
		news: map[string]int{}, seen: map[string]string{}, at: map[string]func(){}, answers: map[string][]string{}, players: map[string]sim.ActorID{}}
	if guest != nil && guest.Kind == sim.KindPC {
		d.players[guest.DisplayName] = guest.ID
	}
	w.SetActionLogSink(d.sink)
	w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
		if s, ok := e.(*sim.Spoke); ok {
			d.mu.Lock()
			if s.SpeakerID == sim.MagistrateActorID {
				d.said = append(d.said, s.Text)
			}
			d.spoken = append(d.spoken, spoken{string(s.SpeakerID), s.Text, s.At})
			d.mu.Unlock()
		}
	}))
	go w.Run(ctx)
	go d.village(ctx)
	d.change(func(w *sim.World) {
		w.Settings.Location = time.UTC
		w.Settings.CourtSittingTime = "12:00"
		w.Settings.CourtLive = true
	})
	d.r = &Runner{ctx: ctx, notes: &fakeNotes{notes: map[string]string{}}}
	d.restart()
	return d
}

// told lists who has the news of a ruling waiting for their next turn.
func (d *courtDayTest) told() string {
	d.t.Helper()
	res := d.send(sim.Command{Fn: func(w *sim.World) (any, error) {
		var out []string
		for id, a := range w.Actors {
			if slices.ContainsFunc(a.Warrants, func(m sim.WarrantMeta) bool { return m.Kind() == sim.WarrantKindCourtRuled }) {
				out = append(out, string(id))
			}
		}
		slices.Sort(out)
		return strings.Join(out, ", "), nil
	}})
	return res.(string)
}

func (d *courtDayTest) wantSeen(want string) {
	d.t.Helper()
	got := fmt.Sprintf("call %s-%s, room %s-%s", d.seen["call"], d.seen["no call"], d.seen["room"], d.seen["no room"])
	if got != want {
		d.t.Errorf("the day went: %s; want: %s", got, want)
	}
}

func lastText(req llm.Request) string { return req.Messages[len(req.Messages)-1].Content }

const aloud = `The court is open. Constable Gideon Marsh brings this complaint, concerning Josiah Thorne, Lewis Walker: "The ledger was stolen."`

// The whole day: the reading at 11:30, the call at 11:40, he comes in at noon, the
// complaint and the ruling are said aloud, he goes.
func TestLiveCourt(t *testing.T) {
	d := newCourtDay(t,
		tools(call("a1", "ask_about_goods", map[string]string{"name": "ledger"})),
		summon("Josiah Thorne", "Lewis Walker"),
		rules(),
	)
	id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne", "Lewis Walker")
	d.tick()

	if c := d.courtCase(id); c.Status != sim.CourtCaseStatusRuled || c.Words != rulingWords || !c.InPerson {
		t.Fatalf("the case = %+v", c)
	}
	d.wantSeen("call 11:40-12:00, room 12:00-12:00")
	if !slices.Equal(d.said, []string{aloud, rulingWords, lastWords}) {
		t.Errorf("said aloud: %q", d.said)
	}
	if got := d.told(); got != "lewis" {
		t.Errorf("woken with the ruling: %q, want only Lewis, who was not there", got)
	}
	if got := sinkKinds(d.sink); got["ruled:gideon"] != 1 || got["ruled:josiah"] != 1 || got["ruled:lewis"] != 1 {
		t.Errorf("memory rows: %v", got)
	}

	// One session: one scene, one opening, everything he read still in front of him.
	if len(d.requests) != 3 {
		t.Fatalf("%d model calls, want 3", len(d.requests))
	}
	reading, noon := d.requests[0], d.requests[2]
	if reading.SceneID == "" || noon.SceneID != reading.SceneID || noon.StableContext != reading.StableContext {
		t.Error("the ruling is in another session than the reading")
	}
	for _, want := range []string{"The ledger was stolen.", "At noon you come into the Meeting House", "called at 11:40 in the morning", "until 12:45 in the afternoon at the latest"} {
		if !strings.Contains(reading.StableContext, want) {
			t.Errorf("the opening lacks %q:\n%s", want, reading.StableContext)
		}
	}
	has := func(req llm.Request, tool string) bool {
		return slices.ContainsFunc(req.Tools, func(s llm.ToolSpec) bool { return s.Name == tool })
	}
	if !has(reading, "rule") || !has(reading, "summon") || !has(noon, "rule") || !has(noon, "summon") {
		t.Error("the tools are not the same in the two parts of the session")
	}
	// The room is in the answer to summon: that call had none yet, and memory-api takes
	// answers or a message, not both.
	if last := noon.Messages[len(noon.Messages)-1]; last.Role != llm.RoleTool || last.ToolCallID != "s1" {
		t.Errorf("the last message at noon = %+v", last)
	}
	text := lastText(noon)
	for _, want := range []string{"Sent for: Josiah Thorne, Lewis Walker.", "In the room: Constable Gideon Marsh, Josiah Thorne.", "You sent for Lewis Walker, who has not come."} {
		if !strings.Contains(text, want) {
			t.Errorf("at noon he is told, without %q:\n%s", want, text)
		}
	}
}

func TestLiveCourtTheRoom(t *testing.T) {
	leave := func(d *courtDayTest, ids ...sim.ActorID) {
		d.change(func(w *sim.World) {
			for _, id := range ids {
				w.Actors[id].State = sim.StateSleeping // nobody sleeping is part of the room
				until := clock(20, 0)
				w.Actors[id].SleepingUntil = &until
			}
		})
	}
	t.Run("nobody comes", func(t *testing.T) {
		d := newCourtDay(t, summon(), rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		leave(d, "gideon", "josiah")
		d.tick()
		if !strings.Contains(lastText(d.requests[1]), "Nobody is in the room.") || d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 3 {
			t.Errorf("told %q, said %q", lastText(d.requests[1]), d.said)
		}
		if got := d.told(); got != "gideon, josiah" {
			t.Errorf("woken with the ruling: %q", got)
		}
	})
	t.Run("a player is there", func(t *testing.T) {
		seen := clock(12, 10)
		d := newCourtDayWith(t, &sim.Actor{ID: "wendy", DisplayName: "Wendy", Kind: sim.KindPC, State: sim.StateIdle, LastPCSeenAt: &seen}, summon("Wendy"), rules())
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.tick()
		text := lastText(d.requests[1])
		if !strings.Contains(text, "Wendy (a newcomer)") || !strings.Contains(text, "Wendy cannot be sent for") {
			t.Errorf("he is told %q", text)
		}
	})
	t.Run("words too long for one line", func(t *testing.T) {
		long := strings.TrimSpace(strings.Repeat("There was no ledger in this village and none was taken. ", 25)) // 1399 characters
		d := newCourtDay(t, summon(), tools(call("r1", "rule", map[string]string{"result": "no_case", "words": long}),
			call("r2", "close_court", map[string]string{"words": lastWords})))
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.tick()
		if len(d.said) != 4 || strings.Join(d.said[1:3], " ") != long || d.said[3] != lastWords || d.courtCase(id).Words != long {
			t.Errorf("said in %d lines", len(d.said))
		}
	})
	t.Run("a ruling he must correct", func(t *testing.T) {
		d := newCourtDay(t, summon(), tools(call("r0", "rule", map[string]string{"result": "found_for", "found_for": "Lewis Walker", "words": "x"})), rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.tick()
		if len(d.said) != 3 || d.said[1] != rulingWords || d.courtCase(id).Status != sim.CourtCaseStatusRuled {
			t.Errorf("said %q", d.said)
		}
	})
}

// What can go wrong in the reading.
func TestLiveCourtReading(t *testing.T) {
	const dayWithCourt = "call 11:40-12:00, room 12:00-12:00"
	repeat := func(n int, a answer) []answer {
		out := make([]answer, n)
		for i := range out {
			out[i] = a
		}
		return out
	}
	look := tools(call("a1", "look_in_purse", map[string]string{"person": "Josiah Thorne"}))
	for _, tc := range []struct {
		name   string
		script []answer
		calls  int
		scenes int
	}{
		{"the model fails once", []answer{fails, summon(), rules()}, 3, 2},
		{"he answers in prose", append(repeat(maxNudges+1, prose), rules()), maxNudges + 2, 1},
		{"he uses up his rounds", append(repeat(maxReadingRounds, look), rules()), maxReadingRounds + 1, 1},
		{"he names somebody unknown", []answer{summon("Goody Nobody"), summon("Josiah Thorne"), rules()}, 3, 1},
		{"he rules too early", []answer{rules(), summon(), rules()}, 3, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newCourtDay(t, tc.script...)
			id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
			d.at["11:45"] = func() {
				if d.courtCase(id).Status != sim.CourtCaseStatusPending {
					t.Error("ruled before the court sat")
				}
			}
			d.tick()
			d.wantSeen(dayWithCourt)
			scenes := map[string]bool{}
			for _, r := range d.requests {
				scenes[r.SceneID] = true
			}
			if len(d.requests) != tc.calls || len(scenes) != tc.scenes || d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 3 {
				t.Errorf("%d calls in %d sessions, %s, said %q", len(d.requests), len(scenes), d.courtCase(id).Status, d.said)
			}
			// He is told of the room in the last message, whatever came before it.
			if last := d.requests[len(d.requests)-1]; !strings.Contains(lastText(last), "The court sits, and you stand") {
				t.Errorf("at noon the last message is %+v", last.Messages[len(last.Messages)-1])
			}
		})
	}

	t.Run("the model is down: heard in silence at noon", func(t *testing.T) {
		d := newCourtDay(t, fails, fails, rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.tick()
		d.pass(time.Minute)
		d.tick() // the same court is not started again
		if len(d.requests) != 2 {
			t.Fatalf("%d calls before noon, want 2", len(d.requests))
		}
		d.pass(clock(11, 59).Sub(d.time()))
		d.tick()
		if len(d.requests) != 2 {
			t.Fatal("heard before noon")
		}
		d.pass(2 * time.Minute)
		d.tick()
		d.wantSeen("call -, room -")
		if d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 0 || d.told() != "gideon, josiah" {
			t.Errorf("%s, said %q, told %q", d.courtCase(id).Status, d.said, d.told())
		}
	})
	t.Run("not done at noon", func(t *testing.T) {
		d := newCourtDay(t)
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.set(clock(12, 0).Add(-50 * time.Millisecond))
		d.r.client = stuckClient{}
		d.tick()
		d.wantSeen("call -, room -")
		if d.courtCase(id).Status != sim.CourtCaseStatusPending {
			t.Error("ruled by nobody")
		}
	})
	t.Run("one call of the model hangs", func(t *testing.T) {
		d := newCourtDay(t, func(d *courtDayTest, _ llm.Request) (llm.Response, error) {
			d.pass(readingTimeout) // the context of this reading has ended
			return llm.Response{}, context.DeadlineExceeded
		}, summon(), rules())
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.tick()
		d.wantSeen("call 11:40-12:00, room 12:00-12:00")
	})
	t.Run("it takes longer than until the call", func(t *testing.T) {
		d := newCourtDay(t, takes(17*time.Minute, summon()), rules())
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.tick()
		d.wantSeen("call 11:47-12:00, room 12:00-12:00")
	})
}

// stuckClient never answers before its context ends.
type stuckClient struct{}

func (stuckClient) Complete(ctx context.Context, _ llm.Request) (llm.Response, error) {
	<-ctx.Done()
	return llm.Response{}, ctx.Err()
}

// The model fails with the people in the room.
func TestLiveCourtFailsAtNoon(t *testing.T) {
	t.Run("once", func(t *testing.T) {
		d := newCourtDay(t, summon("Josiah Thorne"), fails, rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne", "Lewis Walker")
		d.tick()
		if d.courtCase(id).Status != sim.CourtCaseStatusRuled || !slices.Equal(d.said, []string{aloud, rulingWords, lastWords}) {
			t.Errorf("%s, said %q", d.courtCase(id).Status, d.said)
		}
		again := d.requests[2]
		if !strings.Contains(lastText(again), "- Magistrate: "+sim.QuoteWords(aloud)) {
			t.Errorf("he is not told what the room has heard: %q", lastText(again))
		}
		if again.SceneID == d.requests[1].SceneID || len(again.Messages) != 1 || !strings.Contains(lastText(again), "In the room: Constable Gideon Marsh, Josiah Thorne.") || !strings.Contains(lastText(again), "This is a second session") {
			t.Errorf("the second session starts with %q", lastText(again))
		}
	})
	t.Run("twice", func(t *testing.T) {
		d := newCourtDay(t, summon(), fails, fails, rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne", "Lewis Walker")
		d.tick()
		if d.courtCase(id).Status != sim.CourtCaseStatusPending || !slices.Equal(d.said, []string{aloud, noRulingAloud}) {
			t.Errorf("%s, said %q", d.courtCase(id).Status, d.said)
		}
		d.wantSeen("call 11:40-12:00, room 12:00-12:00") // nobody waits until 12:45 for nothing
		// As today: tried again after an hour, in silence.
		d.pass(30 * time.Minute)
		d.tick()
		if len(d.requests) != 3 {
			t.Fatalf("%d calls within the hour, want 3", len(d.requests))
		}
		d.pass(31 * time.Minute)
		d.tick()
		if !strings.Contains(lastText(d.requests[3]), "You began to hear it before the people") {
			t.Errorf("he is told %q", lastText(d.requests[3]))
		}
		if d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 2 {
			t.Errorf("after the hour: %s, said %q", d.courtCase(id).Status, d.said)
		}
	})
}

// At 12:45 the people are let go, also when he is in the middle of a case. He finishes
// it, and the next one, without them.
func TestLiveCourtLimit(t *testing.T) {
	d := newCourtDay(t, summon(), summon(), takes(50*time.Minute, rules()), rules())
	first := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne", "Lewis Walker")
	second := d.file(clock(10, 0), "The shovel was never made.", "Lewis Walker")
	d.tick()
	d.wantSeen("call 11:40-12:45, room 12:00-12:45")
	if d.courtCase(first).Status != sim.CourtCaseStatusRuled || d.courtCase(second).Status != sim.CourtCaseStatusRuled || d.courtCase(first).InPerson {
		t.Errorf("the cases: %+v, %+v", d.courtCase(first), d.courtCase(second))
	}
	if len(d.said) != 1 || !strings.HasPrefix(d.said[0], "The court's time is up") {
		t.Errorf("said %q", d.said)
	}
	if got := d.told(); got != "gideon, josiah, lewis" {
		t.Errorf("woken with the ruling: %q", got)
	}
	if last := d.requests[3]; !strings.Contains(lastText(last), "nobody is there to hear you") || last.SceneID != d.requests[1].SceneID {
		t.Errorf("the second case is told %q", lastText(last))
	}
}

func TestLiveCourtTwoCases(t *testing.T) {
	t.Run("both are read", func(t *testing.T) {
		d := newCourtDay(t, summon("Josiah Thorne"), summon("Lewis Walker", "Josiah Thorne"), rules(), rules())
		d.file(clock(10, 0), "The shovel was never made.", "Lewis Walker")
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne", "Lewis Walker")
		var call sim.CourtCallReport
		d.at["11:50"] = func() { call = d.send(sim.CourtCallStatus(d.time())).(sim.CourtCallReport) }
		d.tick()
		if len(call.Summoned) != 2 || !strings.Contains(call.Matter, "; and a complaint brought by") {
			t.Errorf("the call: %q for %d people", call.Matter, len(call.Summoned))
		}
		next := `The court turns to the next matter. Constable Gideon Marsh brings this complaint, concerning Lewis Walker: "The shovel was never made."`
		if !slices.Equal(d.said, []string{aloud, rulingWords, lastWords, next, rulingWords, lastWords}) {
			t.Errorf("said %q", d.said)
		}
		if d.requests[0].SceneID == d.requests[1].SceneID || d.requests[2].SceneID != d.requests[0].SceneID || d.requests[3].SceneID != d.requests[1].SceneID {
			t.Error("each case needs a session of its own, from the reading to the ruling")
		}
	})
	t.Run("one has no reading", func(t *testing.T) {
		d := newCourtDay(t, fails, fails, summon(), rules(), rules())
		silent := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		live := d.file(clock(10, 0), "The shovel was never made.", "Lewis Walker")
		d.tick()
		if d.courtCase(live).Status != sim.CourtCaseStatusRuled || d.courtCase(silent).Status != sim.CourtCaseStatusPending {
			t.Errorf("after the court: %s and %s", d.courtCase(live).Status, d.courtCase(silent).Status)
		}
		d.tick()
		if d.courtCase(silent).Status != sim.CourtCaseStatusRuled || len(d.said) != 3 {
			t.Errorf("the other: %s, said %q", d.courtCase(silent).Status, d.said)
		}
	})
	t.Run("one has a ruling on record", func(t *testing.T) {
		d := newCourtDay(t)
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.records.record = &sim.CourtRecord{Ruling: map[string]any{"result": "no_case", "words": recordedWords}, RuledAt: clock(8, 0),
			RuledFor: map[sim.ActorID]bool{"josiah": true, "gideon": true}}
		d.tick()
		d.wantSeen("call -, room -")
		if c := d.courtCase(id); c.Status != sim.CourtCaseStatusRuled || c.Words != recordedWords || len(d.requests) != 0 {
			t.Errorf("%+v after %d model calls", c, len(d.requests))
		}
	})
}

// An engine restart at each stage of the day. The new runner and the village know
// nothing of the old court.
func TestLiveCourtAfterARestart(t *testing.T) {
	t.Run("before noon", func(t *testing.T) {
		d := newCourtDay(t, summon(), rules())
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.set(clock(11, 52))
		d.tick()
		d.wantSeen("call 11:52-12:00, room 12:00-12:00")
	})
	for _, at := range []time.Time{clock(12, 0), clock(12, 20)} {
		t.Run("no ruling yet at "+at.Format("15:04"), func(t *testing.T) {
			d := newCourtDay(t, rules())
			id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
			d.set(at)
			d.tick()
			d.wantSeen("call -, room -")
			if d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 0 || d.told() != "gideon, josiah" {
				t.Errorf("%s, said %q, told %q", d.courtCase(id).Status, d.said, d.told())
			}
		})
	}
	t.Run("ruled and saved", func(t *testing.T) {
		d := newCourtDay(t, summon(), rules(), rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.tick()
		d.restart()
		d.tick()
		if c := d.courtCase(id); len(d.requests) != 2 || !c.InPerson || len(d.said) != 3 {
			t.Errorf("%+v after %d model calls, said %q", c, len(d.requests), d.said)
		}
	})
	t.Run("ruled in the room but not saved", func(t *testing.T) {
		d := newCourtDay(t, rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.set(clock(12, 5))
		d.change(func(w *sim.World) { w.Settings.CourtLive = false }) // as after a forced court
		d.records.record = &sim.CourtRecord{Ruling: map[string]any{"result": "no_case", "words": recordedWords, "in_person": true}, RuledAt: clock(12, 3),
			RuledFor: map[sim.ActorID]bool{"josiah": true, "gideon": true}}
		d.tick()
		if c := d.courtCase(id); c.Words != recordedWords || !c.InPerson || len(d.requests) != 0 || d.told() != "gideon, josiah" {
			t.Errorf("%+v after %d model calls, told %q", c, len(d.requests), d.told())
		}
	})
	t.Run("ruled but not saved", func(t *testing.T) {
		d := newCourtDay(t, rules())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.set(clock(12, 5))
		d.records.record = &sim.CourtRecord{Ruling: map[string]any{"result": "no_case", "words": recordedWords}, RuledAt: clock(12, 3),
			RuledFor: map[sim.ActorID]bool{"josiah": true, "gideon": true}}
		d.tick()
		if c := d.courtCase(id); c.Words != recordedWords || len(d.requests) != 0 || len(d.said) != 0 || len(sinkKinds(d.sink)) != 1 {
			t.Errorf("%+v after %d model calls, said %q, wrote %v", c, len(d.requests), d.said, sinkKinds(d.sink))
		}
	})
}

func TestLiveCourtSwitched(t *testing.T) {
	flip := func(d *courtDayTest, on bool) func() {
		return func() { d.change(func(w *sim.World) { w.Settings.CourtLive = on }) }
	}
	t.Run("off during the reading", func(t *testing.T) {
		d := newCourtDay(t, summon())
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.at["11:35"] = flip(d, false)
		d.tick()
		d.wantSeen("call -, room -")
		d.script = []answer{rules()}
		d.pass(clock(12, 1).Sub(d.time()))
		d.tick()
		if d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 0 {
			t.Errorf("not heard in silence at noon: %s, said %q", d.courtCase(id).Status, d.said)
		}
	})
	t.Run("off during the call", func(t *testing.T) {
		d := newCourtDay(t, summon())
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.at["11:50"] = flip(d, false)
		d.tick()
		d.wantSeen("call 11:40-11:50, room -")
	})
	t.Run("off while he sits", func(t *testing.T) {
		d := newCourtDay(t, summon(), takes(2*time.Minute, rules()))
		id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.at["12:01"] = flip(d, false)
		d.tick()
		if d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 3 || d.seen["no room"] == "" || d.seen["no call"] == "" {
			t.Errorf("%s, said %q, seen %v", d.courtCase(id).Status, d.said, d.seen)
		}
	})
	t.Run("off all day", func(t *testing.T) {
		d := newCourtDay(t, rules())
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		flip(d, false)()
		d.tick()
		if len(d.requests) != 0 {
			t.Error("he reads before noon")
		}
		d.set(clock(12, 0))
		d.tick()
		d.wantSeen("call -, room -")
		if len(d.requests) != 1 || len(d.said) != 0 || !strings.HasSuffix(strings.TrimSpace(d.requests[0].StableContext), "It is final.") || lastText(d.requests[0]) != openingText {
			t.Errorf("the hearing is not as before: %d calls, said %q, %q", len(d.requests), d.said, lastText(d.requests[0]))
		}
	})
	t.Run("on at 11:45", func(t *testing.T) {
		d := newCourtDay(t, summon(), rules())
		d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
		d.set(clock(11, 45))
		d.tick()
		d.wantSeen("call 11:45-12:00, room 12:00-12:00")
	})
}

// An operator brings him in by hand while the village waits, and the live court is
// switched off: that room is not the runner's to close.
func TestLiveCourtLeavesAnOperatorsRoom(t *testing.T) {
	d := newCourtDay(t, summon())
	d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	d.at["11:50"] = func() {
		d.send(sim.EnterCourt(d.time()))
		d.change(func(w *sim.World) { w.Settings.CourtLive = false })
	}
	d.tick()
	if d.seen["no call"] != "11:50" || d.seen["no room"] != "" {
		t.Errorf("seen %v: want the call ended and him still there", d.seen)
	}
}

// Through the real client, which sends only the newest turn: the answers to every call he
// made in the reading go out together at noon, with the room in the last of them, on the
// same scene. A hearing that failed starts on a new one. This memory-api is older than the
// request that keeps the cache: it is asked once, and the court goes on without it.
func TestLiveCourtOverTheWire(t *testing.T) {
	type sent struct {
		Message string                         `json:"message"`
		Results []struct{ ID, Content string } `json:"tool_call_results"`
		Scene   string                         `json:"scene_id"`
		Persist bool                           `json:"persist_only"`
	}
	var mu sync.Mutex
	var got []sent
	asked := 0
	replies := []string{
		`{"reply":{"tool_calls":[{"id":"a1","name":"look_in_purse","input":{"person":"Josiah Thorne"}},{"id":"a2","name":"summon","input":{"names":["Josiah Thorne"]}}]}}`,
		"",
		`{"reply":{"tool_calls":[{"id":"b1","name":"rule","input":{"result":"no_case","words":"There is no case."}},{"id":"b2","name":"close_court","input":{"words":"Go home."}}]}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var s sent
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/v1/chat/send" {
			asked++
			http.NotFound(w, r)
			return
		}
		if s.Persist {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		got = append(got, s)
		if reply := replies[min(len(got), len(replies))-1]; reply != "" {
			_, _ = w.Write([]byte(reply))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	d := newCourtDay(t)
	id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	d.r.client = memapi.NewClient(srv.URL, "key", memapi.WithPersistBackoffs([]time.Duration{0}))
	d.tick()
	if d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(got) != 3 {
		t.Fatalf("%s after %d calls", d.courtCase(id).Status, len(got))
	}
	if asked != 1 {
		t.Errorf("an older memory-api was asked %d times to keep the cache, want once", asked)
	}
	noon := got[1]
	if noon.Message != "" || len(noon.Results) != 2 || noon.Results[0].ID != "a1" || !strings.Contains(noon.Results[0].Content, "20 coins") ||
		noon.Results[1].ID != "a2" || !strings.Contains(noon.Results[1].Content, "Sent for: Josiah Thorne.") || !strings.Contains(noon.Results[1].Content, "The court sits, and") {
		t.Errorf("at noon the client sends %+v", noon)
	}
	if got[0].Scene == "" || noon.Scene != got[0].Scene || got[2].Scene == noon.Scene || len(got[2].Results) != 0 || !strings.Contains(got[2].Message, "The court sits, and") {
		t.Errorf("scenes %q, %q, %q; the second hearing starts with %q", got[0].Scene, noon.Scene, got[2].Scene, got[2].Message)
	}
}

// The operator's test court, with the setting off and at any hour.
func TestForcedCourt(t *testing.T) {
	d := newCourtDay(t, summon("Josiah Thorne"), rules())
	d.set(clock(15, 0))
	d.change(func(w *sim.World) { w.Settings.CourtLive = false })
	if ids, err := d.r.SitLive(10 * time.Minute); err != nil || len(ids) != 0 || d.r.sitting {
		t.Fatalf("with no case: %v, %v", ids, err)
	}
	id := d.file(clock(14, 59), "The ledger was stolen.", "Josiah Thorne")
	d.at["15:05"] = func() {
		if _, err := d.r.SitLive(time.Minute); !errors.Is(err, ErrSitting) {
			t.Errorf("a second court: %v", err)
		}
		if _, err := d.r.SitNow(); !errors.Is(err, ErrSitting) {
			t.Errorf("a silent hearing meanwhile: %v", err)
		}
	}
	ids, err := d.r.SitLive(10 * time.Minute)
	if err != nil || len(ids) != 1 || ids[0] != id {
		t.Fatalf("SitLive = %v, %v", ids, err)
	}
	d.idle()
	d.wantSeen("call 15:00-15:10, room 15:10-15:10")
	if d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 3 {
		t.Errorf("%s, said %q", d.courtCase(id).Status, d.said)
	}
	if opening := d.requests[0].StableContext; !strings.Contains(opening, "At 3:10 in the afternoon you come into") || !strings.Contains(opening, "The village is called as soon as you have read.") {
		t.Errorf("the opening:\n%s", opening)
	}
	d.change(func(w *sim.World) { delete(w.Structures, meetingHouse) })
	if _, err := d.r.SitLive(time.Minute); !errors.Is(err, sim.ErrCourtNoHouse) || d.r.sitting {
		t.Errorf("without a Meeting House: %v", err)
	}
}

// An operator has called the village and brought him in by hand. The court uses that. It
// sends him away at the end, and leaves the call, which it did not make.
func TestLiveCourtAfterAnOperator(t *testing.T) {
	d := newCourtDay(t, summon(), rules())
	id := d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	d.send(sim.CallToCourt(sim.CourtCallRequest{Matter: "x", SitsAt: clock(12, 0), Until: clock(13, 0)}, d.time()))
	d.send(sim.EnterCourt(d.time()))
	d.tick()
	if d.courtCase(id).Status != sim.CourtCaseStatusRuled || len(d.said) != 3 || d.seen["no room"] != "12:00" || d.seen["no call"] != "" {
		t.Errorf("%s, said %q, seen %v", d.courtCase(id).Status, d.said, d.seen)
	}
}

// A case brought while he reads is not for this court, and not for a hearing in silence
// after it. The next day's court has it.
func TestCaseBroughtDuringTheReading(t *testing.T) {
	d := newCourtDay(t, takes(6*time.Minute, summon()), rules(), summon(), rules())
	d.file(clock(9, 0), "The ledger was stolen.", "Josiah Thorne")
	var late sim.CourtCaseID
	d.at["11:33"] = func() {
		res := d.send(sim.FileCourtCase("gideon", []string{"Lewis Walker"}, "The shovel was never made.", d.time(), false)).(sim.CourtFileResult)
		if late = res.Case.ID; !strings.Contains(res.Message, "tomorrow at noon") {
			t.Errorf("the constable is told %q", res.Message)
		}
	}
	d.tick()
	d.pass(time.Hour)
	d.tick()
	if d.courtCase(late).Status != sim.CourtCaseStatusPending || len(d.requests) != 2 {
		t.Fatalf("the late case is %s after %d calls", d.courtCase(late).Status, len(d.requests))
	}
	d.set(clock(11, 30).AddDate(0, 0, 1))
	d.tick()
	if d.courtCase(late).Status != sim.CourtCaseStatusRuled || len(d.said) != 6 {
		t.Errorf("the next day: %s, said %q", d.courtCase(late).Status, d.said)
	}
}

func TestRenderInRoom(t *testing.T) {
	people := func(ids ...sim.ActorID) (out []sim.CourtVillager) {
		for _, id := range ids {
			out = append(out, sim.CourtVillager{ID: id, Name: strings.ToUpper(string(id))})
		}
		return out
	}
	room := sim.CourtRoomView{Sitting: true, People: []sim.CourtPerson{{ID: "ann", Name: "ANN"}}}
	there := sim.CourtAttendance{Room: room, Where: map[sim.ActorID]string{"ann": "here", "bob": "coming", "cy": "asleep", "dan": "away"}}
	got := renderInRoom(there, people("ann", "bob", "cy", "dan"), &hearing{first: true}, nil)
	for _, want := range []string{"In the room: ANN.", "BOB, who is still on the way.", "CY, who is asleep.", "DAN, who has not come."} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "sent for ANN") {
		t.Errorf("ANN is there:\n%s", got)
	}
}
