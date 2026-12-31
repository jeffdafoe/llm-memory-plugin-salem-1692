package cascade

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log_labor_unpaid_test.go — LLM-1014. A finished job the employer
// cannot pay at the completion sweep writes a labor_unpaid ring entry and
// durable row for BOTH parties, and nothing that reads as a paid wage. Driven
// through the real sweep (sim.EvaluateLaborLedgerSweep over a Working offer past
// its window) with the two LaborResolved subscribers registered, so the rows
// come from the production settle path.

// sweepLaborOffer subscribes the two labor action-log handlers, seeds hannah as
// the worker on a Working offer from bob (4 coins and 2 porridge) that is past
// its window, sets bob's purse, lets adjust change the seeded actors, and runs
// one completion sweep.
func sweepLaborOffer(t *testing.T, w *sim.World, employerCoins int, adjust func(worker, employer *sim.Actor)) time.Time {
	t.Helper()
	now := time.Now().UTC()
	started := now.Add(-45 * time.Minute)
	until := now.Add(-time.Minute)
	invokeOnWorld(t, w, func(world *sim.World) {
		world.Subscribe(sim.SubscriberFunc(handleLaborResolvedActionLog))
		world.Subscribe(sim.SubscriberFunc(handleLaborUnpaidActionLog))
		world.LaborLedger[7] = &sim.LaborOffer{
			ID: 7, WorkerID: "hannah", EmployerID: "bob", Reward: 4,
			RewardItems: []sim.ItemKindQty{{Kind: "porridge", Qty: 2}}, DurationMin: 45,
			State: sim.LaborStateWorking, HuddleID: "h1",
			AcceptedAt: &started, WorkStartedAt: &started, WorkingUntil: &until,
		}
		worker := world.Actors["hannah"]
		worker.State = sim.StateLaboring
		worker.LaborID = 7
		worker.LaboringUntil = &until
		employer := world.Actors["bob"]
		employer.Coins = employerCoins
		employer.Goods = sim.GoodsOf(map[sim.ItemKind]int{"porridge": 2})
		if adjust != nil {
			adjust(worker, employer)
		}
	})
	if _, err := w.Send(sim.EvaluateLaborLedgerSweep(now)); err != nil {
		t.Fatalf("EvaluateLaborLedgerSweep: %v", err)
	}
	return now
}

func TestLaborUnpaidFinish_WritesBothPartiesRows(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	// bob holds the porridge but only 3 of the 4 coins: the all-or-nothing
	// re-check resolves the finished job unpaid.
	sweepLaborOffer(t, w, 3, nil)

	invokeOnWorld(t, w, func(world *sim.World) {
		if got := world.LaborLedger[7].State; got != sim.LaborStateFailedUnavailable {
			t.Fatalf("offer state = %q, want failed_unavailable (the unpaid finish)", got)
		}
		if world.Actors["bob"].Coins != 3 || world.Actors["hannah"].Coins != 0 {
			t.Errorf("coins moved: bob %d hannah %d, want 3 and 0", world.Actors["bob"].Coins, world.Actors["hannah"].Coins)
		}
	})

	wantWorker := "You finished the work for Bob, but Bob could not pay the 2 porridge and 4 coins agreed for it."
	wantEmployer := "Hannah finished the work for you, but you could not pay the 2 porridge and 4 coins agreed for it."
	ring := ringEntriesOfType(readActionLog(t, w), sim.ActionTypeLaborUnpaid)
	if len(ring) != 2 {
		t.Fatalf("labor_unpaid ring entries = %+v, want 2", ring)
	}
	byActor := map[sim.ActorID]sim.ActionLogEntry{}
	for _, e := range ring {
		byActor[e.ActorID] = e
		if e.HuddleID != "" {
			t.Errorf("ring entry for %s has HuddleID %q, want none", e.ActorID, e.HuddleID)
		}
		if e.Amount != 4 {
			t.Errorf("ring entry for %s Amount = %d, want the agreed 4", e.ActorID, e.Amount)
		}
	}
	if e := byActor["hannah"]; e.Text != wantWorker || e.CounterpartyName != "Bob" {
		t.Errorf("worker ring entry = %+v\nwant text %q", e, wantWorker)
	}
	if e := byActor["bob"]; e.Text != wantEmployer || e.CounterpartyName != "Hannah" {
		t.Errorf("employer ring entry = %+v\nwant text %q", e, wantEmployer)
	}

	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeLaborUnpaid)
	if len(rows) != 2 {
		t.Fatalf("durable labor_unpaid rows = %d, want 2", len(rows))
	}
	for _, r := range rows {
		if r.HuddleID != "" || r.Source != "engine" {
			t.Errorf("row = %+v, want no huddle and source engine", r)
		}
		p := r.Payload
		if p["labor_id"] != uint64(7) || p["amount"] != 4 || p["duration_min"] != 45 || p["reward_items"] == nil {
			t.Errorf("payload = %+v", p)
		}
		// The magistrates' paired read finds this row by counterparty_actor_id
		// only (LLM-1100). Any key outside this set could let it in through
		// another arm of that query (employer, payer, recipient, worker and their
		// ids), and employer_actor_id is what the coin seed reads as a paid wage.
		allowed := map[string]bool{"labor_id": true, "role": true, "counterparty": true, "counterparty_actor_id": true,
			"amount": true, "duration_min": true, "reward_items": true, "text": true}
		for k := range p {
			if !allowed[k] {
				t.Errorf("payload carries %q, outside the labor_unpaid key set: %+v", k, p)
			}
		}
		switch r.ActorID {
		case "hannah":
			if r.SpeakerName != "Hannah" || p["role"] != "worker" || p["counterparty"] != "Bob" ||
				p["counterparty_actor_id"] != "bob" || p["text"] != wantWorker {
				t.Errorf("worker row = %+v", r)
			}
		case "bob":
			if r.SpeakerName != "Bob" || p["role"] != "employer" || p["counterparty"] != "Hannah" ||
				p["counterparty_actor_id"] != "hannah" || p["text"] != wantEmployer {
				t.Errorf("employer row = %+v", r)
			}
		default:
			t.Errorf("row for unexpected actor %q", r.ActorID)
		}
	}

	// Nothing that reads as a paid wage: no labored or settled row, no coin record.
	for _, typ := range []sim.ActionType{sim.ActionTypeLabored, sim.ActionTypeSettled} {
		if n := len(durableRowsOfType(rec.snapshot(), typ)); n != 0 {
			t.Errorf("%s rows = %d, want 0 on an unpaid finish", typ, n)
		}
		if n := len(ringEntriesOfType(readActionLog(t, w), typ)); n != 0 {
			t.Errorf("%s ring entries = %d, want 0 on an unpaid finish", typ, n)
		}
	}
	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		if d := snap.CoinDealingsFor("bob", "hannah", time.Now().UTC().Add(time.Minute)); d.PaidCount != 0 || d.PaidTotal != 0 {
			t.Errorf("bob->hannah coin record = %+v, want nothing", d)
		}
	})
}

// A Completed job is unchanged: the worker's labored row and the employer's
// settled row, and no labor_unpaid entry or row for either side.
func TestLaborCompleted_WritesNoUnpaidRows(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	sweepLaborOffer(t, w, 10, nil)

	invokeOnWorld(t, w, func(world *sim.World) {
		if got := world.LaborLedger[7].State; got != sim.LaborStateCompleted {
			t.Fatalf("offer state = %q, want completed", got)
		}
	})
	if n := len(ringEntriesOfType(readActionLog(t, w), sim.ActionTypeLaborUnpaid)); n != 0 {
		t.Errorf("labor_unpaid ring entries = %d, want 0 on a paid job", n)
	}
	if n := len(durableRowsOfType(rec.snapshot(), sim.ActionTypeLaborUnpaid)); n != 0 {
		t.Errorf("labor_unpaid rows = %d, want 0 on a paid job", n)
	}
	if n := len(durableRowsOfType(rec.snapshot(), sim.ActionTypeLabored)); n != 1 {
		t.Errorf("labored rows = %d, want 1", n)
	}
	settled := durableRowsOfType(rec.snapshot(), sim.ActionTypeSettled)
	if len(settled) != 1 || settled[0].ActorID != "bob" {
		t.Errorf("settled rows = %+v, want bob's one wage row", settled)
	}
}

// A goods-only shortfall: bob has the coins but not the porridge. The whole
// wage goes unpaid (all-or-nothing) and both parties get their rows.
func TestLaborUnpaidFinish_GoodsShortfallWritesBothRows(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	sweepLaborOffer(t, w, 10, func(_, employer *sim.Actor) {
		employer.Goods = sim.Goods{}
	})

	invokeOnWorld(t, w, func(world *sim.World) {
		if got := world.LaborLedger[7].State; got != sim.LaborStateFailedUnavailable {
			t.Fatalf("offer state = %q, want failed_unavailable", got)
		}
		if world.Actors["bob"].Coins != 10 || world.Actors["hannah"].Coins != 0 {
			t.Errorf("coins moved: bob %d hannah %d, want 10 and 0", world.Actors["bob"].Coins, world.Actors["hannah"].Coins)
		}
	})
	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeLaborUnpaid)
	if len(rows) != 2 {
		t.Fatalf("labor_unpaid rows = %+v, want one per party", rows)
	}
}

// The worker-side receive guards: bob can pay, but hannah's purse or pack would
// overflow int. The sweep resolves unpaid and nothing moves, but the employer
// did not fail to pay, so neither "could not pay" line is written.
func TestLaborUnpaidFinish_ReceiveOverflowWritesNoRows(t *testing.T) {
	cases := map[string]func(worker, employer *sim.Actor){
		"coin purse": func(worker, _ *sim.Actor) { worker.Coins = math.MaxInt },
		"pack":       func(worker, _ *sim.Actor) { worker.Goods = sim.GoodsOf(map[sim.ItemKind]int{"porridge": math.MaxInt}) },
	}
	for name, adjust := range cases {
		t.Run(name, func(t *testing.T) {
			w, stop := buildActionLogCascadeWorld(t)
			defer stop()
			rec := &recordingActionLogSink{}
			invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

			var workerCoins int
			var workerPorridge int
			sweepLaborOffer(t, w, 10, func(worker, employer *sim.Actor) {
				adjust(worker, employer)
				workerCoins = worker.Coins
				workerPorridge = worker.Goods.Count("porridge")
			})

			invokeOnWorld(t, w, func(world *sim.World) {
				if got := world.LaborLedger[7].State; got != sim.LaborStateFailedUnavailable {
					t.Fatalf("offer state = %q, want failed_unavailable", got)
				}
				bob, hannah := world.Actors["bob"], world.Actors["hannah"]
				if bob.Coins != 10 || bob.Goods.Count("porridge") != 2 {
					t.Errorf("employer holdings changed: %d coins, %d porridge", bob.Coins, bob.Goods.Count("porridge"))
				}
				if hannah.Coins != workerCoins || hannah.Goods.Count("porridge") != workerPorridge {
					t.Errorf("worker holdings changed: %d coins, %d porridge", hannah.Coins, hannah.Goods.Count("porridge"))
				}
			})
			if n := len(ringEntriesOfType(readActionLog(t, w), sim.ActionTypeLaborUnpaid)); n != 0 {
				t.Errorf("labor_unpaid ring entries = %d, want 0", n)
			}
			if n := len(durableRowsOfType(rec.snapshot(), sim.ActionTypeLaborUnpaid)); n != 0 {
				t.Errorf("labor_unpaid rows = %d, want 0", n)
			}
		})
	}
}

// The consolidation prompt renders a labor_unpaid entry as a readable line.
func TestBuildSoulDaySnapshot_RendersLaborUnpaidLine(t *testing.T) {
	at := time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)
	line := "You finished the work for Bob, but Bob could not pay the 4 coins agreed for it."
	got := buildSoulDaySnapshot(sim.NarrativeCandidate{
		ActorID:   "hannah",
		ActorName: "Hannah",
		Events:    []sim.ActionLogEntry{{ActorID: "hannah", OccurredAt: at, ActionType: sim.ActionTypeLaborUnpaid, Text: line}},
	})
	if want := "- [Nov 30] labor_unpaid: " + line; !strings.Contains(got, want) {
		t.Errorf("snapshot = %q\nwant it to contain %q", got, want)
	}
}

// The employer is removed from the world mid-job. The real sweep resolves the
// job unpaid and the worker gets its ring entry and row, with the fallback name
// in the line and no counterparty id.
func TestLaborUnpaidFinish_EmployerGoneBeforeSweep(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	sweepLaborOffer(t, w, 10, func(_, employer *sim.Actor) {
		// sweepLaborOffer's adjust runs inside the seeding command, so the
		// removal lands before the sweep.
		delete(w.Actors, employer.ID)
	})

	ring := ringEntriesOfType(readActionLog(t, w), sim.ActionTypeLaborUnpaid)
	if len(ring) != 1 || ring[0].ActorID != "hannah" ||
		ring[0].Text != "You finished the work for your employer, but your employer could not pay the 2 porridge and 4 coins agreed for it." {
		t.Fatalf("ring = %+v, want the worker's entry only, with the fallback name", ring)
	}
	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeLaborUnpaid)
	if len(rows) != 1 || rows[0].ActorID != "hannah" {
		t.Fatalf("rows = %+v, want the worker's row only", rows)
	}
	if _, ok := rows[0].Payload["counterparty_actor_id"]; ok {
		t.Errorf("payload = %+v, want no counterparty_actor_id", rows[0].Payload)
	}
}

// LLM-1100. The employer is a traveler. The traveler's own row is skipped (its
// durable actor id is blanked), and the worker's row carries no
// counterparty_actor_id, because a traveler's id does not outlive the visit.
// The magistrates' paired read matches labor_unpaid rows by that id alone, so
// this row never reads as a dealing with a resident who shares the name.
func TestLaborUnpaidFinish_VisitorEmployerGivesTheWorkersRowNoID(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) { world.SetActionLogSink(rec) })

	sweepLaborOffer(t, w, 3, func(_, employer *sim.Actor) {
		employer.VisitorState = &sim.VisitorState{Archetype: "peddler", Phase: sim.VisitorPhaseMakingRounds}
	})

	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeLaborUnpaid)
	if len(rows) != 1 || rows[0].ActorID != "hannah" {
		t.Fatalf("rows = %+v, want the worker's row only", rows)
	}
	p := rows[0].Payload
	if p["counterparty"] != "Bob" {
		t.Errorf("payload = %+v, want counterparty Bob", p)
	}
	if _, ok := p["counterparty_actor_id"]; ok {
		t.Errorf("payload = %+v, want no counterparty_actor_id for a traveler", p)
	}
}
