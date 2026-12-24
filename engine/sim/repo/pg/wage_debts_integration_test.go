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
	v.do(func(w *sim.World) { // the rest is in goods: take it off, so that nothing is owed
		delete(w.WageDebts, 145)
	})
	v.save()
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
