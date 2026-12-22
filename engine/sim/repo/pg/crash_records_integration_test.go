package pg

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
)

// crash_records_integration_test.go — LLM-1370, real pg. Purses and packs are saved at
// the checkpoint, but a row of agent_action_log is written at once. After a crash the
// village goes back to the last save, and the rows written since then tell of things
// that the purses no longer know. The next start marks them `undone`: they stay in the
// table, and whoever counts coins skips them.

const (
	crashPlayer = sim.ActorID("11111111-aaaa-4aaa-8aaa-000000001370")
	crashKeeper = sim.ActorID("22222222-bbbb-4bbb-8bbb-000000001370")
	crashGuest  = sim.ActorID("33333333-cccc-4ccc-8ccc-000000001370")
	crashTavern = sim.StructureID("44444444-dddd-4ddd-8ddd-000000001370")
)

// crashVillage is a saved village with a tavern and three people in one conversation.
// w is the running copy. log is its action log, whose rows reach the table only at
// flush, so a test decides which of them were written when the engine died.
type crashVillage struct {
	t    *testing.T
	f    *integrationFixture
	repo sim.Repository
	w    *sim.World
	log  *ActionLogRepo
	now  time.Time
}

func newCrashVillage(t *testing.T) *crashVillage {
	t.Helper()
	f := newFixture(t)
	if _, err := f.Pool.Exec(t.Context(),
		`INSERT INTO item_kind (name, display_label, category) VALUES ('stew', 'Stew', 'food'), ('nail', 'Nail', 'material') ON CONFLICT DO NOTHING`,
	); err != nil {
		t.Fatalf("seed item_kind: %v", err)
	}
	v := &crashVillage{t: t, f: f, repo: NewRepository(f.Pool), now: time.Now().UTC().Truncate(time.Microsecond)}

	w := checkpointableWorld(v.repo)
	w.VillageObjects = map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(crashTavern): {ID: sim.VillageObjectID(crashTavern), AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen},
	}
	w.Structures = map[sim.StructureID]*sim.Structure{crashTavern: {ID: crashTavern, DisplayName: "Tavern"}}
	w.Actors = map[sim.ActorID]*sim.Actor{
		crashPlayer: {ID: crashPlayer, DisplayName: "Jefferey", LoginUsername: "jeff", Kind: sim.KindPC, State: sim.StateIdle,
			Coins: 20, Inventory: map[sim.ItemKind]int{}, InsideStructureID: crashTavern},
		crashKeeper: {ID: crashKeeper, DisplayName: "Hannah Boggs", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle,
			Coins: 20, Inventory: map[sim.ItemKind]int{"stew": 5}, InsideStructureID: crashTavern},
		crashGuest: {ID: crashGuest, DisplayName: "Lewis Walker", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateLaboring,
			Coins: 20, Inventory: map[sim.ItemKind]int{}, InsideStructureID: crashTavern},
	}
	// A job that ends, and a paid order that runs out, in one hour.
	started, ends := v.now.Add(-time.Hour), v.now.Add(time.Hour)
	w.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: {
		ID: 1, WorkerID: crashGuest, EmployerID: crashKeeper, State: sim.LaborStateWorking, Reward: 5, DurationMin: 120,
		CreatedAt: started, AcceptedAt: &started, WorkStartedAt: &started, WorkingUntil: &ends,
	}}
	w.Orders = map[sim.OrderID]*sim.Order{1: {
		ID: 1, LedgerID: 1, State: sim.OrderStateReady, Item: "nail", Qty: 1, Amount: 6,
		BuyerID: crashGuest, SellerID: crashKeeper, ConsumerIDs: []sim.ActorID{crashGuest},
		CreatedAt: started, ReadyBy: night(started), ExpiresAt: ends,
	}}
	v.w = w
	v.save()
	v.crash()
	return v
}

// crash drops the running village, with every row that was not flushed, and starts the
// engine from the last save, wired as cmd/engine does it.
func (v *crashVillage) crash() {
	v.t.Helper()
	v.log = NewActionLogRepo(v.f.Pool)
	v.repo.ActionLog = v.log
	w, err := LoadWorld(v.t.Context(), v.repo, true /*requireAllImpl*/)
	if err != nil {
		v.t.Fatalf("LoadWorld: %v", err)
	}
	cascade.RegisterActionLog(v.t.Context(), w)
	v.w = w
	scene := v.do(sim.CreateScene("test", sim.NewStructureBound(crashTavern), v.now)).(sim.SceneID)
	for _, id := range []sim.ActorID{crashPlayer, crashKeeper, crashGuest} {
		v.do(sim.JoinHuddle(id, crashTavern, scene, v.now))
	}
}

// The world is not running, so a command is called directly on this goroutine.
func (v *crashVillage) do(c sim.Command) any {
	v.t.Helper()
	res, err := c.Fn(v.w)
	if err != nil {
		v.t.Fatal(err)
	}
	return res
}

func (v *crashVillage) snapshot() *sim.CheckpointSnapshot { return v.w.BuildCheckpointSnapshot() }

func (v *crashVillage) commit(cp *sim.CheckpointSnapshot) {
	v.t.Helper()
	if err := SaveWorld(v.t.Context(), v.repo, cp); err != nil {
		v.t.Fatalf("SaveWorld: %v", err)
	}
}

func (v *crashVillage) save() { v.t.Helper(); v.commit(v.snapshot()) }

// flush writes the rows that wait in the queue, as the writer goroutine does.
func (v *crashVillage) flush() { drainActionLog(v.t.Context(), v.log) }

// pay is a bare payment of a player to the keeper.
func (v *crashVillage) pay(coins int) {
	v.t.Helper()
	v.do(sim.Pay(crashPlayer, "Hannah Boggs", coins, "a song", v.now))
}

// paidToKeeper is what the keeper's coin record holds from the player.
func (v *crashVillage) paidToKeeper() int {
	return v.w.CoinDealingsFor(crashKeeper, crashPlayer, v.now.Add(time.Minute)).ReceivedTotal
}

// rows counts the log's rows with one result.
func (v *crashVillage) rows(result string) int {
	v.t.Helper()
	var n int
	if err := v.f.Pool.QueryRow(v.t.Context(), `SELECT count(*) FROM agent_action_log WHERE result = $1`, result).Scan(&n); err != nil {
		v.t.Fatal(err)
	}
	return n
}

// crashPayments is every way coin passes between two villagers.
var crashPayments = []struct {
	name         string
	kind         sim.ActionType
	payer, payee sim.ActorID
	coins        int
	at           time.Duration // after the village's now
	act          func(v *crashVillage, at time.Time)
}{
	{"bare payment", sim.ActionTypePaid, crashPlayer, crashKeeper, 3, 0, func(v *crashVillage, at time.Time) {
		v.do(sim.Pay(crashPlayer, "Hannah Boggs", 3, "a song", at))
	}},
	{"sale without an order", sim.ActionTypePaid, crashGuest, crashKeeper, 4, 0, func(v *crashVillage, at time.Time) {
		v.w.SetOrderlessSettlementSink(v.repo.Orders)
		h := v.w.Actors[crashGuest].CurrentHuddleID
		var scene sim.SceneID
		for id, s := range v.w.Scenes {
			if _, ok := s.Huddles[h]; ok {
				scene = id
			}
		}
		id := sim.LedgerID(500 + v.rows("undone")) // the sale made again gets its own number
		v.w.PayLedger[id] = &sim.PayLedgerEntry{
			ID: id, BuyerID: crashGuest, SellerID: crashKeeper, ItemKind: "stew", Qty: 1, Amount: 4, ConsumeNow: true,
			State: sim.PayLedgerStatePending, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute), SceneID: scene, HuddleID: h,
		}
		v.do(sim.AcceptPay(crashKeeper, id, at))
	}},
	{"wage", sim.ActionTypeLabored, crashKeeper, crashGuest, 5, 2 * time.Hour, func(v *crashVillage, at time.Time) {
		v.do(sim.EvaluateLaborLedgerSweep(at))
	}},
	{"refund of an order that ran out", sim.ActionTypeRefunded, crashKeeper, crashGuest, 6, 2 * time.Hour, func(v *crashVillage, at time.Time) {
		v.do(sim.EvaluateOrderSweep(at))
	}},
}

// TestIntegration_CrashUndoesThePayment pays, lets the row reach the table and loads the
// save from before it. The coins are back, so nobody may count the payment: not the two
// villagers, not the court, not the night's note. The row is still there. Done again and
// saved, it counts once.
func TestIntegration_CrashUndoesThePayment(t *testing.T) {
	for _, p := range crashPayments {
		t.Run(p.name, func(t *testing.T) {
			v := newCrashVillage(t)
			at := v.now.Add(p.at)
			name := func(id sim.ActorID) string { return v.w.Actors[id].DisplayName }
			purse := v.w.Actors[p.payer].Coins

			check := func(when string, want int) {
				t.Helper()
				if got := v.w.CoinDealingsFor(p.payer, p.payee, at.Add(time.Minute)); got.PaidCount != want || got.PaidTotal != want*p.coins {
					t.Errorf("%s: the payer's coin record holds %d payment(s) of %d coins, want %d", when, got.PaidCount, got.PaidTotal, want)
				}
				if got := purse - v.w.Actors[p.payer].Coins; got != want*p.coins {
					t.Errorf("%s: %d coins have left the purse, want %d", when, got, want*p.coins)
				}
				from, to := at.Add(-time.Hour), at.Add(time.Hour)
				count := func(read string, kinds []sim.ActionType, err error) {
					t.Helper()
					if err != nil {
						t.Fatalf("%s: %s: %v", when, read, err)
					}
					n := 0
					for _, k := range kinds {
						if k == p.kind {
							n++
						}
					}
					if n != want {
						t.Errorf("%s: %s returns %d %s row(s), want %d", when, read, n, p.kind, want)
					}
				}
				dayKinds := func(events []sim.SimDayEvent) (out []sim.ActionType) {
					for _, e := range events {
						out = append(out, e.Kind)
					}
					return out
				}
				between, err := v.log.LoadDealingsBetween(t.Context(), p.payer, p.payee, name(p.payer), name(p.payee), from, to, 100)
				count("the court's read of both", dayKinds(between), err)
				own, err := v.log.LoadDealings(t.Context(), []sim.ActorID{p.payer, p.payee}, from, to)
				var ownKinds []sim.ActionType
				for _, r := range own {
					ownKinds = append(ownKinds, r.Kind)
				}
				count("the court's read of their trades", ownKinds, err)
				writer := p.payer // the row of a wage is the worker's
				if p.kind == sim.ActionTypeLabored {
					writer = p.payee
				}
				day, err := v.log.LoadDayEvents(t.Context(), writer, from, to)
				count("the day's note", dayKinds(day), err)
			}

			p.act(v, at)
			v.flush()
			v.crash()
			check("after the crash", 0)
			if v.rows("undone") == 0 {
				t.Error("after the crash: no row is kept as undone")
			}

			p.act(v, at)
			v.flush()
			v.save()
			v.crash()
			check("done again and saved", 1)
		})
	}
}

// TestIntegration_CrashMarksOnlyWhatTheSaveDoesNotHold walks the moments at which the
// engine can die. Each case pays, saves and flushes in its own order and then crashes.
// saved is what the last save holds, so it is also what the record must count.
func TestIntegration_CrashMarksOnlyWhatTheSaveDoesNotHold(t *testing.T) {
	for _, tc := range []struct {
		name  string
		run   func(v *crashVillage)
		saved int
	}{
		{"a graceful stop: everything is saved", func(v *crashVillage) { v.pay(1); v.flush(); v.pay(2); v.save(); v.flush() }, 3},
		{"just after a save", func(v *crashVillage) { v.pay(1); v.flush(); v.save() }, 1},
		{"just before a save", func(v *crashVillage) { v.pay(1); v.flush(); v.save(); v.pay(2); v.flush() }, 1},
		{"between a snapshot and its commit", func(v *crashVillage) {
			v.pay(1)
			v.flush()
			v.save()
			v.pay(2)
			v.snapshot() // never committed
			v.flush()
		}, 1},
		{"a payment after the snapshot, written before its commit", func(v *crashVillage) {
			v.pay(1)
			cp := v.snapshot()
			v.pay(2)
			v.flush()
			v.commit(cp)
		}, 1},
		{"a payment in the snapshot, written after its commit", func(v *crashVillage) { v.pay(1); v.save(); v.flush() }, 1},
		{"rows still in the queue", func(v *crashVillage) { v.pay(1); v.flush(); v.save(); v.pay(2) }, 1},
		{"two crashes, no save between them", func(v *crashVillage) {
			v.pay(1)
			v.flush()
			v.save()
			v.pay(2)
			v.flush()
			v.crash()
			v.pay(4)
			v.flush()
		}, 1},
		{"two crashes, a save between them", func(v *crashVillage) {
			v.pay(1)
			v.flush()
			v.save()
			v.pay(2)
			v.flush()
			v.crash()
			v.pay(4)
			v.save()
			v.flush()
		}, 5},
		{"a start that is cut off and made again", func(v *crashVillage) {
			v.pay(1)
			v.flush()
			v.save()
			v.pay(2)
			v.flush()
			v.crash()
		}, 1},
		{"a clock that jumped back before the crash", func(v *crashVillage) {
			v.pay(1)
			v.flush()
			v.save()
			v.now = v.now.Add(-time.Hour)
			v.pay(2)
			v.flush()
			v.now = v.now.Add(time.Hour)
		}, 1},
		{"a clock that jumped back after the crash", func(v *crashVillage) {
			v.pay(1)
			v.flush()
			v.save()
			v.pay(2)
			v.flush()
			v.crash()
			v.now = v.now.Add(-time.Hour)
			v.pay(4)
			v.save()
			v.flush()
			v.now = v.now.Add(time.Hour)
		}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newCrashVillage(t)
			tc.run(v)
			v.crash()
			if got := v.paidToKeeper(); got != tc.saved {
				t.Errorf("the record counts %d coins, want %d", got, tc.saved)
			}
			if left := v.w.Actors[crashPlayer].Coins; left != 20-tc.saved {
				t.Errorf("the purse holds %d coins, want %d", left, 20-tc.saved)
			}
			// A second start must not judge the rows again in another way.
			ok, undone := v.rows("ok"), v.rows("undone")
			v.crash()
			if got := v.paidToKeeper(); got != tc.saved || v.rows("ok") != ok || v.rows("undone") != undone {
				t.Errorf("after one more start: %d coins, rows ok %d undone %d; want %d, %d, %d", got, v.rows("ok"), v.rows("undone"), tc.saved, ok, undone)
			}
		})
	}
}

// TestIntegration_CrashLeavesRowsWithoutANumber: the rows from before LLM-1370 have no
// number, so the first start after the migration marks nothing, whatever the save says.
func TestIntegration_CrashLeavesRowsWithoutANumber(t *testing.T) {
	v := newCrashVillage(t)
	v.pay(3)
	v.flush()
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE agent_action_log SET durable_seq = NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE world_state SET durable_log_seq = 0`); err != nil {
		t.Fatal(err)
	}
	v.crash()
	if n := v.rows("undone"); n != 0 || v.paidToKeeper() != 3 {
		t.Errorf("%d rows marked undone and %d coins counted, want 0 and 3", n, v.paidToKeeper())
	}
}

// TestIntegration_CrashKeepsTheCourtsRowsOnlyForASavedCase: recovery finishes a ruling
// from its rows, so they stay good while the save has the case. Without the case nothing
// is ever recovered, and the payment must not be counted. (The recovery itself:
// TestIntegration_Court_CrashBetweenRulingAndCheckpoint.)
func TestIntegration_CrashKeepsTheCourtsRowsOnlyForASavedCase(t *testing.T) {
	v := newCrashVillage(t)
	c := &sim.CourtCase{ID: "case-00001370", FiledAt: v.now, FiledByID: crashKeeper, FiledByName: "Hannah Boggs",
		Parties: []sim.CourtParty{{ActorID: crashPlayer, Name: "Jefferey"}, {ActorID: crashKeeper, Name: "Hannah Boggs"}}, Complaint: "the bill", Status: sim.CourtCaseStatusPending}
	if err := NewCourtCasesRepo(v.f.Pool).SaveOpenedCase(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	row := func(kind sim.ActionType, key string, id sim.CourtCaseID) {
		payload := map[string]any{key: string(id)}
		if kind == sim.ActionTypePaid {
			payload["amount"], payload["recipient"], payload["recipient_actor_id"] = 2, "Hannah Boggs", string(crashKeeper)
		}
		v.w.AppendActionLogDurable(sim.DurableActionLogRow{ActorID: crashPlayer, OccurredAt: v.now, ActionType: kind, Payload: payload, SpeakerName: "Jefferey", Source: "engine"})
	}
	for _, id := range []sim.CourtCaseID{c.ID, "case-0000lost"} {
		row(sim.ActionTypeBroughtCase, "case_id", id)
		row(sim.ActionTypeRuled, "case_id", id)
		row(sim.ActionTypePaid, "court_case_id", id)
	}
	v.flush()
	v.crash()
	if v.rows("ok") != 3 || v.rows("undone") != 3 {
		t.Errorf("rows ok %d, undone %d; want the saved case's 3 good and the lost case's 3 undone", v.rows("ok"), v.rows("undone"))
	}
	if got := v.paidToKeeper(); got != 2 {
		t.Errorf("the record counts %d coins, want the 2 that recovery will move", got)
	}
	for id, want := range map[sim.CourtCaseID]bool{c.ID: true, "case-0000lost": false} {
		rec, found, err := v.log.LoadCourtRecord(t.Context(), id)
		if err != nil || found != want || (len(rec.Payments) == 1) != want {
			t.Errorf("the court's record of %s: found %v with %d payment(s) (%v), want %v", id, found, len(rec.Payments), err, want)
		}
	}
}

// TestIntegration_CrashUndoesWhatTheStartItselfDid: an order ran out while the engine was
// down, so the start gives the coins back and writes that down before the first save. If
// the engine dies before that save, the next start gives them back again. The refund
// counts once.
func TestIntegration_CrashUndoesWhatTheStartItselfDid(t *testing.T) {
	v := newCrashVillage(t)
	if _, err := v.f.Pool.Exec(t.Context(), `UPDATE pay_ledger SET expires_at = now() - interval '1 hour' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	check := func(when string, good, undone int) {
		t.Helper()
		if d := v.w.CoinDealingsFor(crashGuest, crashKeeper, v.now.Add(time.Hour)); d.ReceivedRefundCount != 1 || d.ReceivedRefundTotal != 6 {
			t.Errorf("%s: the record holds %d refund(s) of %d coins, want 1 of 6", when, d.ReceivedRefundCount, d.ReceivedRefundTotal)
		}
		if got := v.w.Actors[crashGuest].Coins; got != 26 {
			t.Errorf("%s: the buyer has %d coins, want 26", when, got)
		}
		for result, want := range map[string]int{"ok": good, "undone": undone} {
			var n int
			if err := v.f.Pool.QueryRow(t.Context(), `SELECT count(*) FROM agent_action_log WHERE action_type = 'refunded' AND result = $1`, result).Scan(&n); err != nil || n != want {
				t.Errorf("%s: %d refunds are %s (%v), want %d", when, n, result, err, want)
			}
		}
	}
	v.crash() // the start that gives the coins back
	v.flush()
	check("after the first start", 1, 0)
	v.crash()
	v.flush()
	check("after a crash before the first save", 1, 1)
	v.save()
	v.crash()
	v.flush()
	check("after a save", 1, 1)
}

// TestIntegration_CrashAfterHoursWithoutASave: the saves failed all night, so thousands
// of rows are newer than the last one, in a log that is never trimmed. All are marked,
// and the query does not scan the table.
func TestIntegration_CrashAfterHoursWithoutASave(t *testing.T) {
	v := newCrashVillage(t)
	ctx := t.Context()
	v.pay(1)
	v.flush()
	v.save()
	const many = 20000
	for _, q := range []string{
		// The log of a year, without numbers, and then the night.
		`INSERT INTO agent_action_log (occurred_at, source, action_type, payload, result, speaker_name)
		 SELECT now() - interval '1 year', 'agent', 'spoke', '{"text":"hm"}'::jsonb, 'ok', 'Hannah Boggs' FROM generate_series(1, 200000)`,
		`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name, durable_seq)
		 SELECT '` + string(crashPlayer) + `', now(), 'player', 'paid', '{"amount":1,"recipient":"Hannah Boggs"}'::jsonb, 'ok', 'Jefferey', s.n + g
		   FROM generate_series(1, 20000) g, (SELECT durable_log_seq AS n FROM world_state) s`,
		`ANALYZE agent_action_log`,
	} {
		if _, err := v.f.Pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := v.f.Pool.Query(ctx, `EXPLAIN `+markUndoneActionsSQL)
	if err != nil {
		t.Fatal(err)
	}
	plan := ""
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan += line + "\n"
	}
	if strings.Contains(plan, "Seq Scan on agent_action_log") {
		t.Errorf("the start scans the whole log:\n%s", plan)
	}
	v.crash()
	if n := v.rows("undone"); n != many {
		t.Errorf("%d rows marked, want %d", n, many)
	}
	if got := v.paidToKeeper(); got != 1 {
		t.Errorf("the record counts %d coins, want 1", got)
	}
	// The next save does not bring the undone rows back.
	v.pay(2)
	v.save()
	v.flush()
	v.crash()
	if v.paidToKeeper() != 3 || v.rows("undone") != many {
		t.Errorf("after the next save: %d coins, %d undone; want 3 and %d", v.paidToKeeper(), v.rows("undone"), many)
	}
}

// TestIntegration_CrashUndoneRowsInTheTranscript: the operator still reads what was done
// before the crash, with the mark on it, and the number of an undone sale is not given
// out again.
func TestIntegration_CrashUndoneRowsInTheTranscript(t *testing.T) {
	v := newCrashVillage(t)
	huddle := string(v.w.Actors[crashPlayer].CurrentHuddleID)
	v.pay(1)
	v.save()
	v.pay(2)
	v.w.AppendActionLogDurable(sim.DurableActionLogRow{ActorID: crashPlayer, OccurredAt: v.now, ActionType: sim.ActionTypePaid,
		Payload: map[string]any{"amount": 1, "ledger_id": 7000}, SpeakerName: "Jefferey", HuddleID: sim.HuddleID(huddle), Source: "player"})
	v.flush()
	v.crash()
	got, err := v.log.LoadHuddleTranscript(t.Context(), huddle, 100)
	if err != nil {
		t.Fatal(err)
	}
	var marks []bool
	for _, r := range got {
		if r.ActionType == sim.ActionTypePaid {
			marks = append(marks, r.Undone)
		}
	}
	if !slices.Equal(marks, []bool{false, true, true}) {
		t.Errorf("undone marks of the payments = %v, want the saved one without and the others with", marks)
	}
	if id, err := NewOrdersRepo(v.f.Pool).MaxPaidActionLogLedgerID(t.Context()); err != nil || id != 7000 {
		t.Errorf("the highest sale number in the log = %d (%v), want 7000", id, err)
	}
}

// TestIntegration_UndoneRowsMigrationDownAndUp: the migration is taken back and made
// again on a database that holds one saved payment, one that a start has marked undone,
// and one that a crash undid and no start has seen. Only the saved one may count.
func TestIntegration_UndoneRowsMigrationDownAndUp(t *testing.T) {
	v := newCrashVillage(t)
	v.pay(1)
	v.save()
	v.pay(2)
	v.flush()
	v.crash()
	if v.rows("undone") == 0 {
		t.Fatal("nothing is undone")
	}
	v.pay(4)
	v.flush()
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"down", "up", "up"} {
		sql, err := os.ReadFile(filepath.Join(dir, "LLM-1370-undone-action-rows_"+file+".sql"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.f.Pool.Exec(t.Context(), string(sql)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	v.crash()
	if v.rows("failed") == 0 || v.paidToKeeper() != 1 {
		t.Errorf("%d rows kept as failed, %d coins counted; want some and 1", v.rows("failed"), v.paidToKeeper())
	}
}

// LLM-1429: the goods of a log entry are data in memory only. The log in memory starts
// empty after a restart and is not filled from the table, so no entry without its goods is
// ever shown. The table's row has the good by its key, as before.
func TestRestart_NoLogEntryWithoutItsGoods(t *testing.T) {
	v := newCrashVillage(t)
	keeper := v.w.Actors[crashKeeper]
	keeper.Needs = map[sim.NeedKey]int{"hunger": sim.NeedMax}
	stew := *v.w.ItemKinds["stew"]
	stew.Satisfies = []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 4}}
	stew.DisplayLabelSingular, stew.DisplayLabelPlural = "bowl of stew", "bowls of stew"
	v.w.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{"stew": &stew}

	v.do(sim.Consume(crashKeeper, "stew", 2, v.now))
	if n := len(v.w.ActionLog); n != 1 {
		t.Fatalf("%d entries after the meal, want 1", n)
	}
	if e := v.w.ActionLog[0]; e.Text != "2x stew" || e.ForWords(v.w.ItemKinds) != "2 bowls of stew" {
		t.Errorf("the entry stores %q and reads %q, want 2x stew and 2 bowls of stew", e.Text, e.ForWords(v.w.ItemKinds))
	}
	v.flush()
	v.save()
	v.crash()

	if n := len(v.w.ActionLog); n != 0 {
		t.Errorf("%d entries after the restart, want none", n)
	}
	rows, err := v.log.LoadDayEvents(t.Context(), crashKeeper, v.now.Add(-time.Hour), v.now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(rows, func(r sim.SimDayEvent) bool { return r.Kind == sim.ActionTypeConsumed })
	if i < 0 || rows[i].Payload["item"] != "stew" || rows[i].Payload["qty"] != float64(2) {
		t.Errorf("rows = %+v, want one meal of 2 with the key stew", rows)
	}
}
