package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// wage_debts_integration_test.go — LLM-1536, real pg. What is owed is still owed after a
// restart, with the purses that go with it, and a bad row does not stop the start.

func TestIntegration_WageDebt_SurvivesAndIsPaidAcrossARestart(t *testing.T) {
	v := newNoticeVillage(t)
	const owes, owed = noticeAwake, noticeSleeper
	since := v.now.Add(-time.Hour).Truncate(time.Microsecond)
	v.do(func(w *sim.World) {
		w.WageDebts = map[sim.LaborID]*sim.WageDebt{
			145: {LaborID: 145, EmployerID: owes, WorkerID: owed, Coins: 6, Goods: []sim.ItemKindQty{{Kind: "milk", Qty: 2}}, Since: since},
			// Nobody can pay it: the worker is not in the village.
			146: {LaborID: 146, EmployerID: owes, WorkerID: "gone", Coins: 3, Since: since},
		}
	})
	debt := func(when string, coins, purse int) {
		t.Helper()
		v.do(func(w *sim.World) {
			d := w.WageDebts[145]
			if len(w.WageDebts) != 1 || d == nil || d.Coins != coins || len(d.Goods) != 1 || d.Goods[0] != (sim.ItemKindQty{Kind: "milk", Qty: 2}) ||
				d.EmployerID != owes || d.WorkerID != owed || !d.Since.Equal(since) {
				t.Errorf("%s: debts %+v, want one of %d coins and 2 milk", when, w.WageDebts, coins)
			}
			if got := w.Actors[owes].Coins; got != purse {
				t.Errorf("%s: the employer has %d coins, want %d", when, got, purse)
			}
		})
	}
	pay := func(coins int) {
		t.Helper()
		v.do(func(w *sim.World) { // side by side in one conversation, which a restart ends
			w.Actors[owes].CurrentHuddleID, w.Actors[owed].CurrentHuddleID = "h1", "h1"
		})
		v.send(sim.PayWage(owes, 145, coins, nil, "", false, v.now))
		v.do(func(w *sim.World) { w.Actors[owes].CurrentHuddleID, w.Actors[owed].CurrentHuddleID = "", "" })
	}

	v.restart()
	debt("after a restart", 6, 30)
	pay(4)
	debt("after a part of it", 2, 26)
	v.crash()
	debt("after a crash that undid the payment", 6, 30)
	pay(4)
	v.restart()
	debt("after a restart that kept it", 2, 26)

	pay(2)
	v.do(func(w *sim.World) { w.Actors[owes].Goods.Set("milk", 3) })
	v.do(func(w *sim.World) {
		w.Actors[owes].CurrentHuddleID, w.Actors[owed].CurrentHuddleID = "h1", "h1"
	})
	v.send(sim.PayWage(owes, 145, 0, []sim.PayItemInput{{Item: "milk", Qty: 2}}, "", false, v.now))
	v.do(func(w *sim.World) { w.Actors[owes].CurrentHuddleID, w.Actors[owed].CurrentHuddleID = "", "" })
	v.restart()
	v.do(func(w *sim.World) {
		if a, b := w.Actors[owes].Goods.Count("milk"), w.Actors[owed].Goods.Count("milk"); a != 1 || b != 2 || len(w.WageDebts) != 0 {
			t.Errorf("after the goods: %d and %d milk, debts %+v; want 1, 2 and none", a, b, w.WageDebts)
		}
	})
	var rows int
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT count(*) FROM wage_debt`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d rows left (%v), want none: a paid debt must not come back", rows, err)
	}
}

// A row that cannot be a job's does not stop the start.
func TestIntegration_WageDebt_ABadRowIsLeftOut(t *testing.T) {
	v := newNoticeVillage(t)
	v.exec(`INSERT INTO wage_debt (labor_id, employer_id, worker_id, coins, goods, since) VALUES
		(145, $1, $2, 6, '[]', now()), (-1, $1, $2, 6, '[]', now()), (7, $1, $2, 6, '{"kind":"milk"}', now())`,
		string(noticeAwake), string(noticeSleeper))
	v.crash()
	v.do(func(w *sim.World) {
		if len(w.WageDebts) != 1 || w.WageDebts[145] == nil {
			t.Errorf("debts %+v, want number 145 alone", w.WageDebts)
		}
	})
}

// TestIntegration_WageDebt_CrashAfterThePayment: the rows of a late payment reach the table,
// and the engine dies before it saves. The purse, the debt and the record then go back
// together: nobody counts the payment, and paid again it counts once (LLM-1370).
func TestIntegration_WageDebt_CrashAfterThePayment(t *testing.T) {
	v := newCrashVillage(t)
	v.w.WageDebts = map[sim.LaborID]*sim.WageDebt{145: {LaborID: 145, EmployerID: crashKeeper, WorkerID: crashGuest, Coins: 6, Since: v.now}}
	v.save()
	v.crash()
	check := func(when string, purse, owed, received, inCourt int) {
		t.Helper()
		left := 0
		if d := v.w.WageDebts[145]; d != nil {
			left = d.Coins
		}
		got := v.w.CoinDealingsFor(crashGuest, crashKeeper, v.now.Add(time.Minute))
		if v.w.Actors[crashKeeper].Coins != purse || left != owed || got.ReceivedTotal != received || got.ReceivedUnaccountedTotal() != 0 {
			t.Errorf("%s: purse %d, owed %d, received %d (%d unaccounted); want %d, %d, %d (0)", when,
				v.w.Actors[crashKeeper].Coins, left, got.ReceivedTotal, got.ReceivedUnaccountedTotal(), purse, owed, received)
		}
		rows, err := v.log.LoadPersonEvents(t.Context(), crashGuest, "Lewis Walker", v.now.Add(-time.Hour), v.now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, r := range rows {
			if r.Kind == sim.ActionTypeSettled || r.Kind == sim.ActionTypePaid {
				n++
			}
		}
		if n != inCourt {
			t.Errorf("%s: the court reads %d payments in the worker's record, want %d", when, n, inCourt)
		}
	}
	v.do(sim.PayWage(crashKeeper, 145, 4, nil, "", false, v.now))
	v.flush()
	check("paid", 16, 2, 4, 1)
	v.crash()
	check("after the crash", 20, 6, 0, 0)
	v.do(sim.PayWage(crashKeeper, 145, 4, nil, "", false, v.now))
	v.flush()
	v.save()
	v.crash()
	check("paid again and saved", 16, 2, 4, 1)
}

// The same with goods: packs, debt and record go back together.
func TestIntegration_WageDebt_CrashAfterThePaymentInGoods(t *testing.T) {
	v := newCrashVillage(t)
	v.w.WageDebts = map[sim.LaborID]*sim.WageDebt{145: {LaborID: 145, EmployerID: crashKeeper, WorkerID: crashGuest, Goods: []sim.ItemKindQty{{Kind: "nail", Qty: 2}}, Since: v.now}}
	v.w.Actors[crashKeeper].Goods.Set("nail", 5)
	v.save()
	v.crash()
	check := func(when string, keeper, guest, owed, inCourt int) {
		t.Helper()
		left := 0
		if d := v.w.WageDebts[145]; d != nil {
			left = d.Goods[0].Qty
		}
		rows, err := v.log.LoadPersonEvents(t.Context(), crashGuest, "Lewis Walker", v.now.Add(-time.Hour), v.now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, r := range rows {
			if r.Kind == sim.ActionTypeSettled || r.Kind == sim.ActionTypePaid {
				n++
			}
		}
		if a, b := v.w.Actors[crashKeeper].Goods.Count("nail"), v.w.Actors[crashGuest].Goods.Count("nail"); a != keeper || b != guest || left != owed || n != inCourt {
			t.Errorf("%s: %d and %d nails, %d owed, %d payments in court; want %d, %d, %d, %d", when, a, b, left, n, keeper, guest, owed, inCourt)
		}
	}
	v.do(sim.PayWage(crashKeeper, 145, 0, []sim.PayItemInput{{Item: "nail", Qty: 1}}, "", false, v.now))
	v.flush()
	check("paid", 4, 1, 1, 1)
	v.crash()
	check("after the crash", 5, 0, 2, 0)
}

// A ruling keeps the wages that it settled, for its texts after a restart.
func TestIntegration_CourtCase_KeepsTheSettledWages(t *testing.T) {
	v := newCrashVillage(t)
	want := sim.CourtSettledWage{LaborID: 145, Owed: "6 coins", Since: "2026-12-24T16:36:56.123456Z"}
	v.w.CourtCases = map[sim.CourtCaseID]*sim.CourtCase{"case-00001536": {
		ID: "case-00001536", FiledAt: v.now, FiledByID: crashGuest, FiledByName: "Lewis Walker", Complaint: "My wage.", Status: sim.CourtCaseStatusRuled,
		Parties: []sim.CourtParty{{ActorID: crashGuest, Name: "Lewis Walker"}, {ActorID: crashKeeper, Name: "Hannah Boggs"}},
		RuledAt: v.now, Result: sim.CourtResultPay, PayerID: crashKeeper, PayeeID: crashGuest, AmountOrdered: 6, AmountPaid: 2, Words: "Pay.",
		SettledWages: []sim.CourtSettledWage{want},
	}}
	v.save()
	v.crash()
	c := v.w.CourtCases["case-00001536"]
	if c == nil || len(c.SettledWages) != 1 || c.SettledWages[0] != want {
		t.Errorf("after a restart: %+v", c)
	}
}

// The boot seed of the coin record reads the marker off the real row.
func TestIntegration_WageDebt_SeedReadsTheMarker(t *testing.T) {
	v := newNoticeVillage(t)
	v.exec(`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name)
		VALUES ($1, now(), 'agent', 'paid', jsonb_build_object('recipient', 'Prudence Ward', 'recipient_actor_id', $2::text, 'amount', 4, 'wage_labor_id', 145), 'ok', 'John Ellis')`,
		string(noticeAwake), string(noticeSleeper))
	rows, err := NewCoinRecordsRepo(v.f.Pool).LoadPaymentsSince(t.Context(), v.now.Add(-time.Hour))
	if err != nil || len(rows) != 1 || rows[0].WageLaborID != "145" {
		t.Fatalf("rows %+v, err %v", rows, err)
	}
}
