package pg

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// change_notices_integration_test.go — LLM-1373, real pg. What a villager has not been
// told yet is told after a restart, once, and the same way.

const (
	noticeSleeper  = sim.ActorID("11111111-aaaa-4aaa-8aaa-000000001373")
	noticeAwake    = sim.ActorID("22222222-bbbb-4bbb-8bbb-000000001373")
	noticeTraveler = sim.ActorID("vstr-00001373")
)

// milkWords is the item catalog behind the wage of the sample unpaid job.
var milkWords = map[sim.ItemKind]*sim.ItemKindDef{"milk": {DisplayLabelSingular: "jug of milk", DisplayLabelPlural: "jugs of milk"}}

// noticeKindSamples has one payload of every kind, with a value in every field, and its
// saved form. The saved form is pinned: rows written by the engine of yesterday must
// stay readable.
var noticeKindSamples = map[sim.NoticeKind]struct {
	data   sim.NoticeData
	loaded sim.NoticeData // when it differs from data
	stored string
}{
	sim.NoticeKindBookingLapsed: {
		data:   sim.BookingLapsedChange{Role: sim.BookingRoleKeeper, InnName: "the Inn", CounterpartyName: "Lewis Walker", Nights: 2, Amount: 8, Refunded: 5, Deposit: true, Forfeited: true},
		stored: `{"role":"keeper","inn_name":"the Inn","counterparty_name":"Lewis Walker","nights":2,"amount":8,"refunded":5,"deposit":true,"forfeited":true}`,
	},
	// The number of the job is not saved.
	sim.NoticeKindLaborUnpaid: {
		data:   sim.NewLaborUnpaidChange(milkWords, 7, "employer", "Lewis Walker", 5, []sim.ItemKindQty{{Kind: "milk", Qty: 2}, {Kind: "cheese", Qty: 1}}),
		loaded: sim.NewLaborUnpaidChange(milkWords, 0, "employer", "Lewis Walker", 5, []sim.ItemKindQty{{Kind: "milk", Qty: 2}, {Kind: "cheese", Qty: 1}}),
		stored: `{"role":"employer","counterparty_name":"Lewis Walker","reward":5,"reward_items":[{"kind":"milk","qty":2},{"kind":"cheese","qty":1}]}`,
	},
	sim.NoticeKindLaborLapsed: {
		data:   sim.LaborLapsedChange{LaborID: 7, Text: "Lewis Walker never came to the work he had promised you."},
		loaded: sim.LaborLapsedChange{Text: "Lewis Walker never came to the work he had promised you."},
		stored: `{"text":"Lewis Walker never came to the work he had promised you."}`,
	},
	sim.NoticeKindEstateRateCollected: {
		data:   sim.EstateRateCollectedChange{Coins: 20, CollectedBy: "Constable Gideon Marsh", At: time.Date(2026, 12, 16, 14, 3, 5, 123456789, time.UTC)},
		stored: `{"coins":20,"collected_by":"Constable Gideon Marsh","at":"2026-12-16T14:03:05.123456789Z"}`,
	},
	sim.NoticeKindLodgingEnded: {
		data:   sim.LodgingEndedChange{InnName: "the Tavern", RoomID: 7, ExpiresAt: time.Date(2026, 12, 16, 11, 0, 0, 0, time.UTC)},
		stored: `{"inn_name":"the Tavern","room_id":7,"expires_at":"2026-12-16T11:00:00Z"}`,
	},
	sim.NoticeKindOrderLapsed: {
		data:   sim.OrderLapsedChange{Role: sim.OrderRoleBuyer, Lot: "5 shovels", CounterpartyName: "Ezekiel Crane", Amount: 10, Refunded: 6, Deposit: true, Forfeited: true, Service: true, NotNeeded: true, ByCart: true},
		stored: `{"role":"buyer","lot":"5 shovels","counterparty_name":"Ezekiel Crane","amount":10,"refunded":6,"deposit":true,"forfeited":true,"service":true,"not_needed":true,"by_cart":true}`,
	},
	sim.NoticeKindOrderReady: {
		data:   sim.OrderReadyChange{MessengerName: "Lewis Walker", SellerName: "Ezekiel Crane", Goods: "5 shovels", Plural: true, Place: "the Blacksmith", BalanceDue: 4},
		stored: `{"messenger_name":"Lewis Walker","seller_name":"Ezekiel Crane","goods":"5 shovels","plural":true,"place":"the Blacksmith","balance_due":4}`,
	},
	sim.NoticeKindOrderErrandFailed: {
		data:   sim.OrderErrandFailedChange{MessengerName: "Lewis Walker", BuyerName: "John Ellis", Goods: "5 shovels", Plural: true, Why: sim.OrderErrandAtCourt, GoodsThere: true, Told: true},
		stored: `{"messenger_name":"Lewis Walker","buyer_name":"John Ellis","goods":"5 shovels","plural":true,"why":"at_court","goods_there":true,"told":true}`,
	},
	sim.NoticeKindTownBoughtWood: {
		data:   sim.TownBoughtWoodChange{Goods: "12 bundles of firewood", Place: "the Meeting House", Use: "the fire in the Meeting House", Coins: 24, DriverName: "Enos Garrick"},
		stored: `{"goods":"12 bundles of firewood","place":"the Meeting House","use":"the fire in the Meeting House","coins":24,"driver_name":"Enos Garrick"}`,
	},
	sim.NoticeKindTownWoodTaken: {
		data:   sim.TownWoodTakenChange{Who: "Elizabeth Ellis", Goods: "10 bundles of firewood"},
		stored: `{"who":"Elizabeth Ellis","goods":"10 bundles of firewood"}`,
	},
	sim.NoticeKindTownWoodMissing: {
		data:   sim.TownWoodMissingChange{Goods: "10 bundles of firewood"},
		stored: `{"goods":"10 bundles of firewood"}`,
	},
	sim.NoticeKindTownWoodTaken: {
		data:   sim.TownWoodTakenChange{Who: "Elizabeth Ellis", Goods: "10 bundles of firewood"},
		stored: `{"who":"Elizabeth Ellis","goods":"10 bundles of firewood"}`,
	},
	sim.NoticeKindTownWoodMissing: {
		data:   sim.TownWoodMissingChange{Goods: "10 bundles of firewood"},
		stored: `{"goods":"10 bundles of firewood"}`,
	},
	sim.NoticeKindCartLoadBrought: {
		data:   sim.CartLoadBroughtChange{Role: sim.OrderRoleBuyer, DriverName: "Enos Garrick", SellerName: "Jotham Garrick", BuyerName: "Hannah Boggs", Goods: "12 bundles of firewood", Place: "the Inn", Coins: 6, ToHouse: true},
		stored: `{"role":"buyer","driver_name":"Enos Garrick","seller_name":"Jotham Garrick","buyer_name":"Hannah Boggs","goods":"12 bundles of firewood","place":"the Inn","coins":6,"to_house":true}`,
	},
	sim.NoticeKindOrderBrought: {
		data:   sim.OrderBroughtChange{Role: sim.OrderRoleSeller, MessengerName: "Lewis Walker", SellerName: "Ezekiel Crane", BuyerName: "John Ellis", Goods: "5 shovels", Plural: true},
		stored: `{"role":"seller","messenger_name":"Lewis Walker","seller_name":"Ezekiel Crane","buyer_name":"John Ellis","goods":"5 shovels","plural":true}`,
	},
	sim.NoticeKindSignGone: {
		data:   sim.SignGoneChange{Road: "Beverly road"},
		stored: `{"road":"Beverly road"}`,
	},
	sim.NoticeKindJourneyOff: {
		data:   sim.JourneyOffChange{Text: "You meant to go to Beverly, but at the signpost you turned back: the road could not be passed."},
		stored: `{"text":"You meant to go to Beverly, but at the signpost you turned back: the road could not be passed."}`,
	},
	sim.NoticeKindJourneyFog: {
		data:   sim.JourneyFogChange{Village: "Beverly", There: true},
		stored: `{"village":"Beverly","there":true}`,
	},
	sim.NoticeKindGoodsKept: {
		data:   sim.GoodsKeptChange{Village: "Beverly"},
		stored: `{"village":"Beverly"}`,
	},
	sim.NoticeKindOperatorNews: {
		data:   sim.NewOperatorNewsChange("Word has come from the selectmen: the town has raised your wage as constable."),
		stored: `{"text":"Word has come from the selectmen: the town has raised your wage as constable."}`,
	},
}

// noticeVillage is a running village with a sleeper, somebody awake and a traveler. Its
// engine can be stopped with a last checkpoint (restart) or without one (crash).
type noticeVillage struct {
	t    *testing.T
	f    *integrationFixture
	repo sim.Repository
	w    *sim.World
	stop func()
	now  time.Time
	due  map[sim.ActorID]*sim.ReactorTickDue // the turns that the reactor began
}

func newNoticeVillage(t *testing.T) *noticeVillage {
	t.Helper()
	f := newFixture(t)
	// The start puts the wage of an unpaid job in words again, from this catalog.
	milk := milkWords["milk"]
	if _, err := f.Pool.Exec(t.Context(), `INSERT INTO item_kind (name, display_label, category, display_label_singular, display_label_plural)
		VALUES ('milk', 'Milk', 'drink', $1, $2)
		ON CONFLICT (name) DO UPDATE SET display_label_singular = $1, display_label_plural = $2`, milk.DisplayLabelSingular, milk.DisplayLabelPlural); err != nil {
		t.Fatalf("seed the milk: %v", err)
	}
	v := &noticeVillage{t: t, f: f, repo: NewRepository(f.Pool), now: time.Now().UTC()}
	w := checkpointableWorld(v.repo)
	wake := v.now.Add(8 * time.Hour)
	w.Actors = map[sim.ActorID]*sim.Actor{
		noticeSleeper: {ID: noticeSleeper, DisplayName: "Prudence Ward", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName,
			State: sim.StateSleeping, SleepingUntil: &wake},
		noticeAwake: {ID: noticeAwake, DisplayName: "John Ellis", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName,
			State: sim.StateIdle, Coins: 30},
		noticeTraveler: {ID: noticeTraveler, DisplayName: "Silas Thorne", Kind: sim.KindNPCShared, LLMAgent: sim.VisitorAgentName,
			State: sim.StateIdle,
			VisitorState: &sim.VisitorState{Archetype: "peddler", Origin: "Boston", Disposition: "weary",
				ExpiresAt: v.now.Add(24 * time.Hour), Phase: sim.VisitorPhasePresent}},
	}
	if err := SaveWorld(t.Context(), v.repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	v.start()
	t.Cleanup(func() { v.stop() })
	return v
}

// start loads the world from the last checkpoint and runs it.
func (v *noticeVillage) start() {
	v.t.Helper()
	w, err := LoadWorld(v.t.Context(), v.repo, true /*requireAllImpl*/)
	if err != nil {
		v.t.Fatalf("LoadWorld: %v", err)
	}
	due := map[sim.ActorID]*sim.ReactorTickDue{}
	w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, evt sim.Event) {
		if d, ok := evt.(*sim.ReactorTickDue); ok {
			due[d.ActorID] = d
		}
	}))
	v.due = due
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	v.w = w
	v.stop = func() { cancel(); <-done }
}

func (v *noticeVillage) save() {
	v.t.Helper()
	if _, err := sim.CheckpointNow(v.t.Context(), v.w, func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
		return SaveWorld(ctx, v.repo, cp)
	}); err != nil {
		v.t.Fatalf("checkpoint: %v", err)
	}
}

func (v *noticeVillage) crash()   { v.t.Helper(); v.stop(); v.start() }
func (v *noticeVillage) restart() { v.t.Helper(); v.save(); v.crash() }

func (v *noticeVillage) send(c sim.Command) any {
	v.t.Helper()
	res, err := v.w.Send(c)
	if err != nil {
		v.t.Fatal(err)
	}
	return res
}

func (v *noticeVillage) do(fn func(w *sim.World)) {
	v.t.Helper()
	v.send(sim.Command{Fn: func(w *sim.World) (any, error) { fn(w); return nil, nil }})
}

func (v *noticeVillage) record(id sim.ActorID, data sim.NoticeData, at time.Time) {
	v.t.Helper()
	v.do(func(w *sim.World) {
		if !sim.RecordChangeNotice(w, w.Actors[id], data, at) {
			v.t.Errorf("RecordChangeNotice refused a %T", data)
		}
	})
}

// inbox is a copy of what the villager has not been told yet.
func (v *noticeVillage) inbox(id sim.ActorID) (notices []sim.ChangeNotice, more sim.NoticeOverflow, asked bool) {
	v.t.Helper()
	v.do(func(w *sim.World) {
		a := w.Actors[id]
		notices = append(notices, a.Notices...)
		more = a.NoticeOverflow
		for _, m := range a.Warrants {
			asked = asked || m.Kind() == sim.WarrantKindChangeNotice
		}
	})
	return notices, more, asked
}

func (v *noticeVillage) wantInbox(when string, id sim.ActorID, want int) {
	v.t.Helper()
	if got, _, _ := v.inbox(id); len(got) != want {
		v.t.Errorf("%s: %s has %d notice(s) waiting, want %d: %+v", when, id, len(got), want, got)
	}
}

// rows is the number of saved notices.
func (v *noticeVillage) rows() int {
	v.t.Helper()
	var n int
	if err := v.f.Pool.QueryRow(v.t.Context(), `SELECT count(*) FROM change_notice`).Scan(&n); err != nil {
		v.t.Fatal(err)
	}
	return n
}

func (v *noticeVillage) exec(sql string, args ...any) {
	v.t.Helper()
	if _, err := v.f.Pool.Exec(v.t.Context(), sql, args...); err != nil {
		v.t.Fatal(err)
	}
}

func (v *noticeVillage) wake(at time.Time) {
	v.t.Helper()
	v.send(sim.WakeExpiredNPCSleepers(at))
}

// prompt renders what a turn of the villager would read now.
func (v *noticeVillage) prompt(id sim.ActorID, warrants []sim.WarrantMeta) perception.RenderedPrompt {
	return perception.Render(perception.Build(v.w.Published(), id, warrants), perception.DefaultRenderConfig())
}

// turn lets the reactor begin the villager's next turn. It returns the prompt and the
// function that ends the turn with an answer. It fails when nothing asks for a turn.
func (v *noticeVillage) turn(id sim.ActorID, at time.Time) (perception.RenderedPrompt, func()) {
	v.t.Helper()
	v.send(sim.EvaluateReactors(at))
	// One pass of the reactor begins the turn of everybody who waits for one.
	var due *sim.ReactorTickDue
	v.do(func(*sim.World) {
		due = v.due[id]
		delete(v.due, id)
	})
	if due == nil {
		v.t.Fatalf("no turn began for %s at %v", id, at)
	}
	p := v.prompt(id, due.Warrants)
	return p, func() {
		v.t.Helper()
		v.send(sim.CompleteReactorTick(id, due.AttemptID,
			sim.TickResult{TerminalStatus: sim.TickStatusSuccess, ShownNotices: p.ShownNotices}, at.Add(5*time.Second)))
	}
}

// noticeSection cuts the notice section out of a prompt, "" when there is none.
func noticeSection(text string) string {
	_, rest, ok := strings.Cut(text, "## While you ")
	if !ok {
		return ""
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	return strings.TrimSpace(section)
}

// syncBuffer is a log writer that other goroutines may use.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func captureLog(t *testing.T) *syncBuffer {
	t.Helper()
	var buf syncBuffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

// TestNoticeSamples_CoverEveryKindAndField: a kind without a sample, and a field without
// a value in its sample, would go past the round trip below.
func TestNoticeSamples_CoverEveryKindAndField(t *testing.T) {
	for _, kind := range sim.NoticeKinds() {
		s, ok := noticeKindSamples[kind]
		if !ok {
			t.Errorf("kind %q has no sample with its saved form", kind)
			continue
		}
		if s.data.Kind() != kind {
			t.Errorf("the sample for %q is a %q", kind, s.data.Kind())
		}
		rv := reflect.ValueOf(s.data)
		for i := range rv.NumField() {
			if rv.Field(i).IsZero() {
				t.Errorf("the sample for %q has no value in %s", kind, rv.Type().Field(i).Name)
			}
		}
	}
	if len(noticeKindSamples) != len(sim.NoticeKinds()) {
		t.Errorf("%d samples for %d kinds", len(noticeKindSamples), len(sim.NoticeKinds()))
	}
}

// TestIntegration_Notices_EveryKindIsToldAfterARestart: for a sleeper, somebody awake and
// a traveler, the first turn after the restart reads what it would have read without it.
// The answered turn clears it, also over the next restart.
func TestIntegration_Notices_EveryKindIsToldAfterARestart(t *testing.T) {
	for kind, s := range noticeKindSamples {
		t.Run(string(kind), func(t *testing.T) {
			v := newNoticeVillage(t)
			people := []sim.ActorID{noticeSleeper, noticeAwake, noticeTraveler}
			before := map[sim.ActorID]string{}
			for _, id := range people {
				v.record(id, s.data, v.now.Add(-3*time.Hour))
				before[id] = noticeSection(v.prompt(id, nil).Text)
				if !strings.Contains(before[id], s.data.Line()) {
					t.Fatalf("%s: the line is not in the prompt before the restart:\n%s", id, before[id])
				}
			}

			v.restart()

			var stored string
			if err := v.f.Pool.QueryRow(t.Context(), `SELECT data::text FROM change_notice WHERE actor_id = $1 AND kind = $2`,
				string(noticeSleeper), string(kind)).Scan(&stored); err != nil {
				t.Fatalf("read the saved row: %v", err)
			}
			if stored != s.stored {
				t.Errorf("saved form:\n got %s\nwant %s", stored, s.stored)
			}
			want := s.loaded
			if want == nil {
				want = s.data
			}
			for _, id := range people {
				got, _, asked := v.inbox(id)
				if len(got) != 1 || !reflect.DeepEqual(got[0].Data, want) {
					t.Fatalf("%s: inbox after the restart = %+v, want %+v", id, got, want)
				}
				if got[0].ID == 0 {
					t.Errorf("%s: the notice came back without an id, so no turn can clear it", id)
				}
				if asked != (id != noticeSleeper) {
					t.Errorf("%s: a turn was asked for = %v", id, asked)
				}
			}

			at := map[sim.ActorID]time.Time{
				noticeAwake: v.now.Add(time.Minute), noticeTraveler: v.now.Add(time.Minute), noticeSleeper: v.now.Add(9 * time.Hour),
			}
			for _, id := range []sim.ActorID{noticeAwake, noticeTraveler, noticeSleeper} {
				if id == noticeSleeper {
					v.wake(at[id].Add(-time.Minute))
				}
				p, answer := v.turn(id, at[id])
				if got := noticeSection(p.Text); got != before[id] {
					t.Errorf("%s: the first turn after the restart reads\n%s\nwant\n%s", id, got, before[id])
				}
				answer()
				v.wantInbox("after the answer", id, 0)
			}
			v.restart()
			for _, id := range people {
				v.wantInbox("after the second restart", id, 0)
			}
			if n := v.rows(); n != 0 {
				t.Errorf("%d saved notice(s) left, want none", n)
			}
		})
	}
}

// TestIntegration_Notices_ReadThenStopped: a notice that was read is not told again after
// a graceful stop. After a crash before the next checkpoint it is, once (accepted).
func TestIntegration_Notices_ReadThenStopped(t *testing.T) {
	v := newNoticeVillage(t)
	data := noticeKindSamples[sim.NoticeKindOrderReady].data
	v.record(noticeAwake, data, v.now)
	v.save()
	_, answer := v.turn(noticeAwake, v.now.Add(time.Minute))
	answer()
	v.wantInbox("read", noticeAwake, 0)

	v.crash()
	v.wantInbox("read, then a crash", noticeAwake, 1)
	_, answer = v.turn(noticeAwake, v.now.Add(time.Minute))
	answer()

	v.restart()
	v.wantInbox("read, then a graceful stop", noticeAwake, 0)
	if _, _, asked := v.inbox(noticeAwake); asked {
		t.Error("a turn was asked for with nothing to tell")
	}
}

// TestIntegration_Notices_StoppedInTheMiddleOfTheTurn: a turn that has not answered when
// the engine stops has told nobody.
func TestIntegration_Notices_StoppedInTheMiddleOfTheTurn(t *testing.T) {
	v := newNoticeVillage(t)
	v.record(noticeAwake, noticeKindSamples[sim.NoticeKindOrderReady].data, v.now)
	p, _ := v.turn(noticeAwake, v.now.Add(time.Minute))
	v.restart()
	again, _ := v.turn(noticeAwake, v.now.Add(time.Minute))
	if noticeSection(p.Text) == "" || noticeSection(again.Text) != noticeSection(p.Text) {
		t.Errorf("after the restart the turn reads\n%s\nwant\n%s", noticeSection(again.Text), noticeSection(p.Text))
	}
}

// TestIntegration_Notices_WhoCannotTakeATurn: a sleeper whose wake time passed during the
// stop, and somebody whose break outlasts the turn that the start asked for. The end of
// the rest asks again.
func TestIntegration_Notices_WhoCannotTakeATurn(t *testing.T) {
	v := newNoticeVillage(t)
	data := noticeKindSamples[sim.NoticeKindOrderReady].data
	breakEnd := v.now.Add(30 * time.Minute)
	v.do(func(w *sim.World) {
		w.Actors[noticeAwake].State = sim.StateResting
		w.Actors[noticeAwake].BreakUntil = &breakEnd
	})
	v.record(noticeSleeper, data, v.now)
	v.record(noticeAwake, data, v.now)
	v.save()
	v.stop()
	v.exec(`UPDATE actor SET sleeping_until = now() - interval '1 hour' WHERE sleeping_until IS NOT NULL`)
	v.start()

	if _, _, asked := v.inbox(noticeSleeper); asked {
		t.Error("the start asked for a turn of somebody who still sleeps")
	}
	if _, _, asked := v.inbox(noticeAwake); !asked {
		t.Error("the start asked for no turn of somebody on a break")
	}
	v.wake(v.now.Add(time.Minute))
	if p, _ := v.turn(noticeSleeper, v.now.Add(2*time.Minute)); noticeSection(p.Text) == "" {
		t.Error("the waking turn does not tell the notice")
	}

	v.send(sim.EvaluateReactors(v.now.Add(10 * time.Minute)))
	if _, _, asked := v.inbox(noticeAwake); asked {
		t.Fatal("the asked-for turn did not go stale during the break, so the test shows nothing")
	}
	v.do(func(*sim.World) {
		if v.due[noticeAwake] != nil {
			t.Error("a turn began during the break")
		}
	})
	v.send(sim.ExpireEndedBreaks(breakEnd.Add(time.Second)))
	if p, _ := v.turn(noticeAwake, breakEnd.Add(time.Minute)); noticeSection(p.Text) == "" {
		t.Error("the turn after the break does not tell the notice")
	}
}

// TestIntegration_Notices_AsleepAndAwakeHeadings: the flag from the moment of the change
// comes back, so the heading still says who slept through it.
func TestIntegration_Notices_AsleepAndAwakeHeadings(t *testing.T) {
	v := newNoticeVillage(t)
	data := noticeKindSamples[sim.NoticeKindOrderReady].data
	v.record(noticeSleeper, data, v.now)
	v.record(noticeAwake, data, v.now)
	v.restart()
	for id, want := range map[sim.ActorID]string{noticeSleeper: "## While you slept\n", noticeAwake: "## While you were not looking\n"} {
		if text := v.prompt(id, nil).Text; !strings.Contains(text, want) {
			t.Errorf("%s: no %q in\n%s", id, strings.TrimSpace(want), text)
		}
	}
}

// TestIntegration_Notices_CrashTakesChangeAndNoticeTogether runs a real change, an order
// that lapses. A crash before the checkpoint undoes it and its notices. When the sweep
// finds it again, it is told once. An older saved notice stays in front of it.
func TestIntegration_Notices_CrashTakesChangeAndNoticeTogether(t *testing.T) {
	v := newCrashVillage(t)
	late := v.now.Add(2 * time.Hour)
	parties := []sim.ActorID{crashGuest, crashKeeper}
	kinds := func(id sim.ActorID) string {
		var out []string
		for _, n := range v.w.Actors[id].Notices {
			out = append(out, string(n.Kind()))
		}
		return strings.Join(out, " ")
	}
	want := func(when, notices string) {
		t.Helper()
		for _, id := range parties {
			if got := kinds(id); got != notices {
				t.Errorf("%s: %s has the notices %q, want %q", when, id, got, notices)
			}
		}
	}

	purse := v.w.Actors[crashGuest].Coins
	v.do(sim.EvaluateOrderSweep(late))
	want("the order lapsed", "order_lapsed")
	if v.w.Actors[crashGuest].Coins == purse {
		t.Fatal("the lapse moved no coins, so the test shows nothing")
	}

	v.crash()
	want("crash before the checkpoint", "")
	if got := v.w.Actors[crashGuest].Coins; got != purse {
		t.Errorf("after the crash the purse holds %d, want %d: the lapse is undone", got, purse)
	}

	// An older notice, and the order now runs out while the engine is down.
	for _, id := range parties {
		sim.RecordChangeNotice(v.w, v.w.Actors[id], noticeKindSamples[sim.NoticeKindOrderReady].data, v.now.Add(-time.Hour))
	}
	v.save()
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE pay_ledger SET expires_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	v.crash()
	want("lapsed while the engine was down", "order_ready order_lapsed")
	v.save()
	v.crash()
	want("the next start", "order_ready order_lapsed")
}

// TestIntegration_Notices_BrokenRows: what the engine cannot read is dropped with a log
// line that names the villager and the kind. The start goes on, the other notices are
// there, and the next checkpoint clears the bad rows away.
func TestIntegration_Notices_BrokenRows(t *testing.T) {
	v := newNoticeVillage(t)
	v.record(noticeAwake, noticeKindSamples[sim.NoticeKindOrderReady].data, v.now)
	v.save()
	for i, bad := range []struct{ actor, kind, data string }{
		{string(noticeAwake), "fell_in_the_well", `{"depth":4}`},
		{string(noticeAwake), "", `null`},
		{string(noticeAwake), "estate_rate_collected", `null`},
		{string(noticeAwake), "labor_unpaid", `[1,2]`},
		{string(noticeAwake), "labor_unpaid", `{"role":"worker","counterparty_name":"A","reward":"five"}`},
		{string(noticeAwake), "labor_unpaid", `{"role":"worker","counterparty_name":"A","reward":5,"reward_items":[{"kind":"milk"}]}`},
		{string(noticeAwake), "labor_lapsed", `{}`},
		{string(noticeAwake), "labor_lapsed", `{"text":""}`},
		{string(noticeAwake), "booking_lapsed", `"a string"`},
		{string(noticeAwake), "lodging_ended", `{"inn_name":"the Inn","room_id":7,"expires_at":"soon"}`},
		{string(noticeAwake), "order_brought", `{"role":null,"messenger_name":"A","seller_name":"B","buyer_name":"C","goods":"D"}`},
		{string(noticeAwake), "order_lapsed", `{"role":"buyer","lot":"a nail"}`},
		{string(noticeAwake), "more_happened", `{"dropped":0}`},
		{string(noticeAwake), "more_happened", `7`},
		{"33333333-cccc-4ccc-8ccc-000000001373", "order_ready", `{}`}, // nobody has this id
	} {
		v.exec(`INSERT INTO change_notice (position, actor_id, kind, occurred_at, asleep, data) VALUES ($1, $2, $3, now(), false, $4::json)`,
			100+i, bad.actor, bad.kind, bad.data)
	}
	v.record(noticeSleeper, noticeKindSamples[sim.NoticeKindOrderLapsed].data, v.now) // not saved: the crash loses it

	buf := captureLog(t)
	v.crash()
	logged := buf.String()
	got, more, _ := v.inbox(noticeAwake)
	if len(got) != 1 || got[0].Kind() != sim.NoticeKindOrderReady {
		t.Errorf("inbox = %+v, want only the good notice", got)
	}
	if more != (sim.NoticeOverflow{}) {
		t.Errorf("more-happened marker = %+v, want none", more)
	}
	if n := strings.Count(logged, "dropping a saved notice"); n != 15 {
		t.Errorf("%d log lines for 15 bad rows:\n%s", n, logged)
	}
	for _, want := range []string{
		`John Ellis (` + string(noticeAwake) + `), kind "fell_in_the_well": unknown kind`,
		`John Ellis (` + string(noticeAwake) + `), kind "labor_unpaid"`,
		`kind "labor_lapsed": no value for "text"`,
		`kind "order_brought": no value for "role"`,
		`kind "order_ready": nobody here to tell (33333333-cccc-4ccc-8ccc-000000001373)`,
	} {
		if !strings.Contains(logged, want) {
			t.Errorf("no log line with %q in:\n%s", want, logged)
		}
	}
	v.save()
	if n := v.rows(); n != 1 {
		t.Errorf("%d rows after the next checkpoint, want only the good one", n)
	}
}

// TestIntegration_Notices_NeverBlockACheckpoint: a notice that cannot be written is left
// out, and text that jsonb would refuse is taken.
func TestIntegration_Notices_NeverBlockACheckpoint(t *testing.T) {
	v := newNoticeVillage(t)
	odd := sim.LaborLapsedChange{Text: "a zero byte \x00, bad UTF-8 \xff, <b> &  "}
	v.record(noticeAwake, odd, v.now)
	v.record(noticeAwake, sim.LodgingEndedChange{InnName: "the Inn", RoomID: 7, ExpiresAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}, v.now)
	v.record(noticeAwake, sim.OrderReadyChange{Goods: "nails"}, time.Date(-6000, 1, 1, 0, 0, 0, 0, time.UTC))
	buf := captureLog(t)
	v.restart()
	for _, kind := range []string{"lodging_ended", "order_ready"} {
		if want := fmt.Sprintf("cannot save a notice of John Ellis (%s), kind %q", noticeAwake, kind); !strings.Contains(buf.String(), want) {
			t.Errorf("no log line with %q in:\n%s", want, buf.String())
		}
	}
	got, _, _ := v.inbox(noticeAwake)
	if len(got) != 1 || got[0].Data.Line() != strings.ToValidUTF8(odd.Text, "�") {
		t.Errorf("inbox = %+v, want the odd text", got)
	}
}

// TestIntegration_Notices_FullInbox: 32 notices come back in their order, with the marker
// for the ones that did not fit, and one answered turn clears them all.
func TestIntegration_Notices_FullInbox(t *testing.T) {
	v := newNoticeVillage(t)
	line := func(i int) sim.LaborLapsedChange {
		return sim.LaborLapsedChange{Text: fmt.Sprintf("Thing %d happened.", i)}
	}
	for i := range sim.MaxNoticesPerActor + 3 {
		// All at one moment: only the order of the inbox tells which came first.
		v.record(noticeAwake, line(i), v.now)
	}
	before := noticeSection(v.prompt(noticeAwake, nil).Text)
	v.restart()

	got, more, _ := v.inbox(noticeAwake)
	if len(got) != sim.MaxNoticesPerActor || more.Dropped != 3 {
		t.Fatalf("%d notices and %d dropped, want %d and 3", len(got), more.Dropped, sim.MaxNoticesPerActor)
	}
	ids := map[sim.NoticeID]bool{0: true, more.ID: true}
	if more.ID == 0 {
		t.Error("the marker has no id")
	}
	for i, n := range got {
		if n.Data != sim.NoticeData(line(i+3)) {
			t.Errorf("notice %d is %+v, want %+v", i, n.Data, line(i+3))
		}
		if ids[n.ID] {
			t.Errorf("notice %d has the id %d, which is not its own", i, n.ID)
		}
		ids[n.ID] = true
	}
	p, answer := v.turn(noticeAwake, v.now.Add(time.Minute))
	if section := noticeSection(p.Text); section != before || !strings.Contains(section, "More happened than you can call to mind just now.") {
		t.Errorf("the turn reads\n%s\nwant\n%s", section, before)
	}
	answer()
	v.restart()
	got, more, _ = v.inbox(noticeAwake)
	if len(got) != 0 || more != (sim.NoticeOverflow{}) {
		t.Errorf("after the answer: %d notices, marker %+v", len(got), more)
	}
}

// TestIntegration_Notices_LongStop: the 48 hours count from the change. The stop is made
// long by moving the saved times back.
func TestIntegration_Notices_LongStop(t *testing.T) {
	v := newNoticeVillage(t)
	old, fresh := sim.LaborLapsedChange{Text: "Too old."}, sim.LaborLapsedChange{Text: "Still news."}
	v.record(noticeAwake, old, v.now.Add(-2*time.Hour))
	v.record(noticeAwake, fresh, v.now.Add(-30*time.Minute))
	v.record(noticeSleeper, old, v.now.Add(-2*time.Hour))
	v.do(func(w *sim.World) {
		w.Actors[noticeSleeper].NoticeOverflow = sim.NoticeOverflow{ID: 999, Dropped: 2, At: v.now.Add(-2 * time.Hour)}
	})
	v.save()
	v.stop()
	v.exec(`UPDATE change_notice SET occurred_at = occurred_at - interval '47 hours'`)
	v.start()

	got, _, asked := v.inbox(noticeAwake)
	if len(got) != 1 || got[0].Data != sim.NoticeData(fresh) || !asked {
		t.Errorf("inbox = %+v (a turn asked for: %v), want only the younger notice and a turn", got, asked)
	}
	got, more, _ := v.inbox(noticeSleeper)
	if len(got) != 0 || more != (sim.NoticeOverflow{}) {
		t.Errorf("the sleeper has %+v and the marker %+v, want nothing", got, more)
	}
}

// TestIntegration_Notices_TravelerGone: his stay ended while the engine was down. His
// notices go with him.
func TestIntegration_Notices_TravelerGone(t *testing.T) {
	v := newNoticeVillage(t)
	v.record(noticeTraveler, noticeKindSamples[sim.NoticeKindOrderReady].data, v.now)
	v.save()
	v.stop()
	v.exec(`UPDATE visitor SET expires_at = now() - interval '1 hour'`)
	v.start()
	v.save()
	if n := v.rows(); n != 0 {
		t.Errorf("%d saved notice(s) for a traveler who is gone, want none", n)
	}
}

// TestIntegration_Notices_EstateRateStandingLine: the turn that tells of the collection
// leaves the standing line out, also when the two times came back with different
// precision. The turn after it has the line again.
func TestIntegration_Notices_EstateRateStandingLine(t *testing.T) {
	v := newNoticeVillage(t)
	at := time.Now().UTC().Truncate(time.Microsecond).Add(-789 * time.Nanosecond)
	paid := sim.EstateRatePaid{Coins: 20, CollectedBy: "Constable Gideon Marsh", At: at}
	v.do(func(w *sim.World) { w.Actors[noticeAwake].EstateRatePaid = &paid })
	v.record(noticeAwake, sim.EstateRateCollectedChange{Coins: 20, CollectedBy: "Constable Gideon Marsh", At: at}, at)
	v.restart()

	standing := sim.EstateRatePaidLine(paid)
	p, answer := v.turn(noticeAwake, v.now.Add(time.Minute))
	if noticeSection(p.Text) == "" || strings.Contains(p.EphemeralText, standing) {
		t.Errorf("the notice turn must tell the collection once:\n%s\n%s", p.Text, p.EphemeralText)
	}
	answer()
	if p := v.prompt(noticeAwake, nil); !strings.Contains(p.EphemeralText, standing) {
		t.Errorf("the standing line is missing on the turn after:\n%s", p.EphemeralText)
	}
}

// TestIntegration_Notices_JobNumberUsedAgain: after a restart a new job can get the number
// of an old one. The saved notice about the old job must not hide the notice about it.
func TestIntegration_Notices_JobNumberUsedAgain(t *testing.T) {
	v := newNoticeVillage(t)
	unpaid := &sim.LaborResolved{LaborID: 1, WorkerID: noticeSleeper, EmployerID: noticeAwake, Reward: 50,
		TerminalState: sim.LaborTerminalStateFailedUnavailable, WorkPerformed: true, At: v.now}
	lapsed := &sim.LaborResolved{LaborID: 1, WorkerID: noticeSleeper, EmployerID: noticeAwake, Reward: 5,
		TerminalState: sim.LaborTerminalStateFailedUnavailable, Lapse: &sim.BookingLapse{}, At: v.now}
	tell := func() {
		v.do(func(w *sim.World) {
			for range 2 { // a doubled subscriber tells nobody twice
				sim.RecordLaborUnpaidNotices(w, unpaid)
				sim.RecordLaborLapseNotices(w, lapsed)
			}
		})
	}
	tell()
	v.wantInbox("first job", noticeSleeper, 2)
	v.restart()
	tell()
	v.wantInbox("another job with the same number", noticeSleeper, 4)
}
