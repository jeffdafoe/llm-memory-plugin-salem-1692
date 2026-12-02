package cascade

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// action_log_test.go — driver + subscriber tests for the action-log
// cascade slice. Each handler is tested directly (constructed event +
// invocation on the world goroutine via a Command), the compaction
// sweep is tested via runOneActionLogSweep, and the registration
// wiring is verified by driving a real sim.Speak through the world.

// buildActionLogCascadeWorld stands up a world with seeded actors +
// structures, runs it, and returns ready-to-test handles. The world
// goroutine is stopped by the returned cleanup.
func buildActionLogCascadeWorld(t *testing.T) (*sim.World, func()) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"hannah": {
			ID:              "hannah",
			DisplayName:     "Hannah",
			Kind:            sim.KindNPCShared,
			State:           sim.StateIdle,
			CurrentHuddleID: "h1",
			RecentActions:   sim.NewRingBuffer[sim.Action](4),
		},
		"bob": {
			ID:              "bob",
			DisplayName:     "Bob",
			Kind:            sim.KindNPCShared,
			State:           sim.StateIdle,
			CurrentHuddleID: "h1",
			RecentActions:   sim.NewRingBuffer[sim.Action](4),
		},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		"tavern": {ID: "tavern", DisplayName: "the tavern"},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"well": {ID: "well", DisplayName: "the well"},
	})

	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	return w, func() { cancel(); <-done }
}

// invokeOnWorld runs fn on the world goroutine inside a Command. Used
// to call subscriber handlers under their real concurrency model
// (state mutations must atomically observe pre-state).
func invokeOnWorld(t *testing.T, w *sim.World, fn func(*sim.World)) {
	t.Helper()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		fn(world)
		return nil, nil
	}}); err != nil {
		t.Fatalf("invokeOnWorld: %v", err)
	}
}

// readActionLog pulls the world's ActionLog slice off the goroutine.
func readActionLog(t *testing.T, w *sim.World) []sim.ActionLogEntry {
	t.Helper()
	v, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		out := make([]sim.ActionLogEntry, len(world.ActionLog))
		copy(out, world.ActionLog)
		return out, nil
	}})
	if err != nil {
		t.Fatalf("readActionLog: %v", err)
	}
	return v.([]sim.ActionLogEntry)
}

// --- TestHandleSpokeActionLog_AppendsEntry --------------------------
func TestHandleSpokeActionLog_AppendsEntry(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleSpokeActionLog(world, &sim.Spoke{
			SpeakerID:    "hannah",
			HuddleID:     "h1",
			RecipientIDs: []sim.ActorID{"bob"},
			Text:         "Good morrow, Bob.",
			At:           at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	e := got[0]
	if e.ActorID != "hannah" {
		t.Errorf("ActorID = %q, want hannah", e.ActorID)
	}
	if e.ActionType != sim.ActionTypeSpoke {
		t.Errorf("ActionType = %q, want %q", e.ActionType, sim.ActionTypeSpoke)
	}
	if e.HuddleID != "h1" {
		t.Errorf("HuddleID = %q, want h1", e.HuddleID)
	}
	if e.Text != "Good morrow, Bob." {
		t.Errorf("Text = %q, want %q", e.Text, "Good morrow, Bob.")
	}
	if !e.OccurredAt.Equal(at) {
		t.Errorf("OccurredAt = %v, want %v", e.OccurredAt, at)
	}
}

// --- TestHandlePaidActionLog_AppendsEntryAndDerivesHuddle -----------
// The Paid event doesn't carry HuddleID; the handler reads from the
// buyer's CurrentHuddleID at write time (mirrors v1's
// SELECT current_huddle_id FROM actor INSERT pattern).
func TestHandlePaidActionLog_AppendsEntryAndDerivesHuddle(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handlePaidActionLog(world, &sim.Paid{
			BuyerID:  "hannah",
			SellerID: "bob",
			Amount:   5,
			ForText:  "the ale",
			At:       at,
		})
	})

	got := ringEntriesOfType(readActionLog(t, w), sim.ActionTypePaid) // LLM-1019: the seller's settled entry rides beside it
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	e := got[0]
	if e.ActorID != "hannah" {
		t.Errorf("ActorID = %q, want hannah (buyer)", e.ActorID)
	}
	if e.ActionType != sim.ActionTypePaid {
		t.Errorf("ActionType = %q, want %q", e.ActionType, sim.ActionTypePaid)
	}
	if e.HuddleID != "h1" {
		t.Errorf("HuddleID = %q, want h1 (derived from buyer's CurrentHuddleID)", e.HuddleID)
	}
	if e.Text != "the ale" {
		t.Errorf("Text = %q, want %q", e.Text, "the ale")
	}
	// ZBBS-WORK-377: recipient (seller display name) + amount on the lean ring.
	if e.CounterpartyName != "Bob" {
		t.Errorf("CounterpartyName = %q, want Bob (seller)", e.CounterpartyName)
	}
	if e.Amount != 5 {
		t.Errorf("Amount = %d, want 5", e.Amount)
	}
}

// --- TestHandlePaidActionLog_UnknownBuyerHuddleEmpty ----------------
// Buyer not in world (defensive — emit fired but the lookup races):
// HuddleID stays "" rather than panicking.
func TestHandlePaidActionLog_UnknownBuyerHuddleEmpty(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	invokeOnWorld(t, w, func(world *sim.World) {
		handlePaidActionLog(world, &sim.Paid{
			BuyerID:  "ghost",
			SellerID: "bob",
			Amount:   1,
			ForText:  "?",
			At:       time.Now().UTC(),
		})
	})

	got := ringEntriesOfType(readActionLog(t, w), sim.ActionTypePaid) // LLM-1019: the seller's settled entry rides beside it
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].HuddleID != "" {
		t.Errorf("HuddleID = %q, want empty for unknown buyer", got[0].HuddleID)
	}
}

// --- TestHandlePayResolvedActionLog ---------------------------------
// ZBBS-HOME-434: an ACCEPTED ledger settle appends a buyer-side Paid row
// (the bridge that puts pay_with_item commerce into the action log — the
// Paid event only fires from the bare-coin path, which HOME-430 removed
// from NPC toolsets). Non-accepted terminals append nothing.
func TestHandlePayResolvedActionLog_AcceptedAppendsPaidRow(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{
			LedgerID:       77,
			BuyerID:        "hannah",
			SellerID:       "bob",
			ItemKind:       "ale",
			QtyPerConsumer: 1,
			Amount:         4,
			Charged:        4,
			TerminalState:  sim.PayTerminalStateAccepted,
			HuddleID:       "h1",
			At:             at,
		})
	})

	got := ringEntriesOfType(readActionLog(t, w), sim.ActionTypePaid) // LLM-1019: the seller's settled entry rides beside it
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	e := got[0]
	if e.ActorID != "hannah" {
		t.Errorf("ActorID = %q, want hannah (buyer)", e.ActorID)
	}
	if e.ActionType != sim.ActionTypePaid {
		t.Errorf("ActionType = %q, want %q", e.ActionType, sim.ActionTypePaid)
	}
	if e.Text != "ale" {
		t.Errorf("Text = %q, want %q", e.Text, "ale")
	}
	if e.HuddleID != "h1" {
		t.Errorf("HuddleID = %q, want h1 (from the event)", e.HuddleID)
	}
	if e.CounterpartyName != "Bob" {
		t.Errorf("CounterpartyName = %q, want Bob (seller)", e.CounterpartyName)
	}
	if e.Amount != 4 {
		t.Errorf("Amount = %d, want 4", e.Amount)
	}
}

// The two live write seams classify from the settlement path they are, and nothing
// else (LLM-612). This is the half the pg integration test cannot reach: the seed
// proves the markers come back OUT of the durable payload, and this proves the live
// tally agrees with what that payload will say — the co-location guarantee the whole
// mechanism rests on.
//
// A bare pay that settled no rate is Unstated, NOT a purchase. The village settles
// wages, gifts, tips and hand-to-hand debts through it, and the only thing telling
// them apart is the payer's own `for` text — the untrusted half. Calling them all
// purchases to tidy up the render would be the same mistake this ticket fixed,
// pointed the other way.
func TestActionLogSeamsClassifyThePaymentKind(t *testing.T) {
	cases := []struct {
		name string
		emit func(*sim.World, time.Time)
		want sim.CoinPaymentKind
	}{
		{
			name: "a ledger settlement bought goods",
			emit: func(world *sim.World, at time.Time) {
				handlePayResolvedActionLog(world, &sim.PayWithItemResolved{
					LedgerID: 77, BuyerID: "hannah", SellerID: "bob",
					ItemKind: "ale", QtyPerConsumer: 1, Amount: 4, Charged: 4,
					TerminalState: sim.PayTerminalStateAccepted, HuddleID: "h1", At: at,
				})
			},
			want: sim.CoinPaymentForGoods,
		},
		{
			name: "a bare pay stays unstated",
			emit: func(world *sim.World, at time.Time) {
				handlePaidActionLog(world, &sim.Paid{
					BuyerID: "hannah", SellerID: "bob", Amount: 4,
					// A wage, by the payer's account — which is exactly the account
					// this record does not read.
					ForText: "wages for splitting wood", At: at,
				})
			},
			want: sim.CoinPaymentUnstated,
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			w, stop := buildActionLogCascadeWorld(t)
			defer stop()

			at := time.Now().UTC()
			invokeOnWorld(t, w, func(world *sim.World) { tc.emit(world, at) })
			invokeOnWorld(t, w, func(world *sim.World) {
				paid := world.CoinRecord["hannah"]["bob"].Paid
				if len(paid) != 1 {
					t.Fatalf("Paid = %+v, want the one payment", paid)
				}
				if paid[0].Kind != tc.want {
					t.Errorf("Kind = %v, want %v", paid[0].Kind, tc.want)
				}
				// Both sides carry the same classification — a peer consulting his
				// own record must not read the payment differently from the payer.
				received := world.CoinRecord["bob"]["hannah"].Received
				if len(received) != 1 || received[0].Kind != tc.want {
					t.Errorf("payee Received = %+v, want the same kind %v", received, tc.want)
				}
			})
		})
	}
}

func TestHandlePayResolvedActionLog_GroupOrderTotalsQty(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	invokeOnWorld(t, w, func(world *sim.World) {
		handlePayResolvedActionLog(world, &sim.PayWithItemResolved{
			BuyerID:        "hannah",
			SellerID:       "bob",
			ItemKind:       "stew",
			QtyPerConsumer: 2,
			ConsumerIDs:    []sim.ActorID{"hannah", "bob", "cara"},
			Amount:         12,
			Charged:        12,
			TerminalState:  sim.PayTerminalStateAccepted,
			At:             time.Now().UTC(),
		})
	})

	got := ringEntriesOfType(readActionLog(t, w), sim.ActionTypePaid) // LLM-1019: the seller's settled entry rides beside it
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].Text != "6x stew" {
		t.Errorf("Text = %q, want %q (qty-per-consumer × consumers)", got[0].Text, "6x stew")
	}
}

func TestHandlePayResolvedActionLog_NonAcceptedAppendsNothing(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	for _, terminal := range []sim.PayTerminalState{
		sim.PayTerminalStateDeclined,
		sim.PayTerminalStateWithdrawnByBuyer,
		sim.PayTerminalStateExpired,
	} {
		invokeOnWorld(t, w, func(world *sim.World) {
			handlePayResolvedActionLog(world, &sim.PayWithItemResolved{
				BuyerID:        "hannah",
				SellerID:       "bob",
				ItemKind:       "ale",
				QtyPerConsumer: 1,
				Amount:         4,
				TerminalState:  terminal,
				At:             time.Now().UTC(),
			})
		})
	}

	if got := readActionLog(t, w); len(got) != 0 {
		t.Errorf("len(ActionLog) = %d, want 0 (no money moved on non-accepted terminals)", len(got))
	}
}

// --- TestHandleLaborResolvedActionLog -------------------------------
// LLM-162: a COMPLETED labor contract appends a worker-side `labored` row —
// the audit fix for coins moving (employer→worker) with no durable trace.
// Non-completed terminals move no coins and append nothing, mirroring
// handlePayResolvedActionLog's accepted-only rule.
func TestHandleLaborResolvedActionLog_CompletedAppendsLaboredRow(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleLaborResolvedActionLog(world, &sim.LaborResolved{
			LaborID:       9,
			WorkerID:      "hannah",
			EmployerID:    "bob",
			Reward:        5,
			DurationMin:   30,
			TerminalState: sim.LaborTerminalStateCompleted,
			HuddleID:      "h1",
			At:            at,
		})
	})

	got := ringEntriesOfType(readActionLog(t, w), sim.ActionTypeLabored)
	if len(got) != 1 {
		t.Fatalf("labored ring entries = %d, want 1", len(got))
	}
	e := got[0]
	if e.ActorID != "hannah" {
		t.Errorf("ActorID = %q, want hannah (worker)", e.ActorID)
	}
	if e.ActionType != sim.ActionTypeLabored {
		t.Errorf("ActionType = %q, want %q", e.ActionType, sim.ActionTypeLabored)
	}
	if e.CounterpartyName != "Bob" {
		t.Errorf("CounterpartyName = %q, want Bob (employer)", e.CounterpartyName)
	}
	if e.Amount != 5 {
		t.Errorf("Amount = %d, want 5 (reward)", e.Amount)
	}
	if e.HuddleID != "h1" {
		t.Errorf("HuddleID = %q, want h1 (from the event)", e.HuddleID)
	}
}

func TestHandleLaborResolvedActionLog_NonCompletedAppendsNothing(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	for _, terminal := range []sim.LaborTerminalState{
		sim.LaborTerminalStateDeclined,
		sim.LaborTerminalStateExpired,
		sim.LaborTerminalStateFailedUnavailable,
	} {
		invokeOnWorld(t, w, func(world *sim.World) {
			handleLaborResolvedActionLog(world, &sim.LaborResolved{
				WorkerID:      "hannah",
				EmployerID:    "bob",
				Reward:        5,
				DurationMin:   30,
				TerminalState: terminal,
				At:            time.Now().UTC(),
			})
		})
	}

	if got := readActionLog(t, w); len(got) != 0 {
		t.Errorf("len(ActionLog) = %d, want 0 (no coins move on non-completed terminals)", len(got))
	}
}

// LLM-613: a completed wage credits the coin record, stamps the employer's id, and
// classifies as work.
//
// Before this the handler wrote its `labored` row and returned. The row is the ONLY
// durable trace of the coin, and the seed read `paid` rows exclusively, so the live
// tally and the boot seed agreed on a number that was wrong on both sides — which is
// why nothing had gone red. In the live village that was 94 coin-carrying rows a
// week, every one employer-to-worker.
func TestHandleLaborResolvedActionLog_CompletedCreditsTheCoinRecord(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleLaborResolvedActionLog(world, &sim.LaborResolved{
			LaborID: 9, WorkerID: "hannah", EmployerID: "bob", Reward: 4,
			DurationMin: 30, TerminalState: sim.LaborTerminalStateCompleted, At: at,
		})
	})

	rows := durableRowsOfType(rec.snapshot(), sim.ActionTypeLabored)
	if len(rows) != 1 {
		t.Fatalf("recorded %d durable labored rows, want 1: %+v", len(rows), rows)
	}
	// The seed keys the pair off this id. Without it a historical row falls back to
	// the employer's display name, which the uniqueness rule can refuse.
	if rows[0].Payload["employer_actor_id"] != "bob" {
		t.Errorf("durable payload = %+v, want employer_actor_id bob", rows[0].Payload)
	}

	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		// The EMPLOYER paid, though the durable row is written from the worker's side.
		d := snap.CoinDealingsFor("bob", "hannah", at.Add(time.Minute))
		if d.PaidCount != 1 || d.PaidTotal != 4 {
			t.Fatalf("employer paid = %d / %d, want 1 / 4", d.PaidCount, d.PaidTotal)
		}
		if d.PaidWorkCount != 1 || d.PaidWorkTotal != 4 {
			t.Errorf("work = %d / %d, want 1 / 4 — a completed contract is the engine's own evidence",
				d.PaidWorkCount, d.PaidWorkTotal)
		}
		if d.PaidGoodsCount != 0 || d.PaidDueCount != 0 {
			t.Errorf("a wage was classified as goods or a due: %+v", d)
		}
		// And the worker's own record shows it coming in, not going out.
		worker := snap.CoinDealingsFor("hannah", "bob", at.Add(time.Minute))
		if worker.ReceivedCount != 1 || worker.ReceivedWorkTotal != 4 || worker.PaidCount != 0 {
			t.Errorf("worker's side = %+v, want 4 coins received for work and nothing paid", worker)
		}
	})
}

// A reward that settled entirely in goods moves no coin, so it must not reach a
// record of coin (LLM-613).
//
// RecordCoinPaid already drops a non-positive amount, so this is not a new guard —
// it pins that the wage path relies on that rule rather than on a check of its own,
// and that an in-kind contract still writes its durable row for the dream distiller.
func TestHandleLaborResolvedActionLog_InKindRewardIsNotCoin(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleLaborResolvedActionLog(world, &sim.LaborResolved{
			LaborID: 11, WorkerID: "hannah", EmployerID: "bob", Reward: 0,
			RewardItems:   []sim.ItemKindQty{{Kind: "porridge", Qty: 2}},
			DurationMin:   30,
			TerminalState: sim.LaborTerminalStateCompleted,
			At:            at,
		})
	})

	if got := ringEntriesOfType(readActionLog(t, w), sim.ActionTypeLabored); len(got) != 1 {
		t.Fatalf("labored ring entries = %d, want 1 — an in-kind wage is still a durable beat", len(got))
	}
	// LLM-1018: the employer's own line names the goods and carries no coin.
	settled := ringEntriesOfType(readActionLog(t, w), sim.ActionTypeSettled)
	if len(settled) != 1 || settled[0].ActorID != "bob" || settled[0].Amount != 0 ||
		settled[0].Text != "You paid Hannah 2 porridge for the work done for you, as agreed." {
		t.Errorf("employer settled entries = %+v, want one with amount 0 naming 2 porridge", settled)
	}
	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		if d := snap.CoinDealingsFor("bob", "hannah", at.Add(time.Minute)); d.Any() {
			t.Errorf("porridge for labor reached the coin record: %+v", d)
		}
	})
}

// A rejected durable append loses the wage, not its meaning (LLM-613) — the labor
// twin of TestHandlePaidActionLog_RejectedAppendLosesThePaymentNotItsMeaning.
//
// RecordCoinPaid credits the live tally BEFORE the row is enqueued, and does not roll
// back if the enqueue is refused. That is deliberate and is the mechanism's stated
// exposure: rolling back would require the enqueue to be synchronous, i.e. the world
// goroutine blocking on Postgres for a soft recollection cue. The coin itself moved
// in settleCompletedLabor and is checkpointed, so persistent state stays consistent;
// what degrades is a memory, which is the restart-lossy class the GUIDELINES permit.
//
// The property worth pinning is the DIRECTION of the divergence. A wage's
// classification is derived from the row type rather than from a payload marker, so a
// lost row takes the payment and its meaning together — the pair understates by one
// wage rather than holding a wage the seed will read as something else. code_review
// raised the reverse (a wage surviving as an unclassified payment) as the risk; it
// cannot arise, because there is no partial state between the two.
func TestHandleLaborResolvedActionLog_RejectedAppendLosesTheWageNotItsMeaning(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	sink := &rejectingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(sink)
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleLaborResolvedActionLog(world, &sim.LaborResolved{
			LaborID: 9, WorkerID: "hannah", EmployerID: "bob", Reward: 4,
			DurationMin: 30, TerminalState: sim.LaborTerminalStateCompleted, At: at,
		})
	})

	// Two offers: the worker's `labored` row and the employer's `settled` row
	// (LLM-1018), which carries no coin.
	if sink.callCount() != 2 {
		t.Fatalf("durable append called %d times, want 2 — the row must still be offered", sink.callCount())
	}

	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		d := snap.CoinDealingsFor("bob", "hannah", at.Add(time.Minute))
		if d.PaidCount != 1 || d.PaidWorkCount != 1 {
			t.Errorf("in-memory tally = %+v, want the wage kept and still marked as work", d)
		}
	})

	// What a restart would rebuild. The rejected row never reached the durable log, so
	// a seed replaying what IS durable reads nothing for it — no half-wage, and no
	// wage demoted to an unclassified payment.
	seeded := &sim.World{}
	seeded.RecordCoinPaid("bob", "hannah", 2, at, sim.CoinPaymentForGoods) // an unrelated purchase
	replayed := &sim.Snapshot{
		CoinRecord:       sim.CloneCoinRecord(seeded.CoinRecord),
		CoinRecordWindow: sim.DefaultCoinRecordWindow,
	}
	d := replayed.CoinDealingsFor("bob", "hannah", at.Add(time.Minute))
	if d.PaidCount != 1 || d.PaidTotal != 2 {
		t.Fatalf("replay = %+v, want only the durable purchase", d)
	}
	if d.PaidWorkCount != 0 {
		t.Errorf("a replay without the rejected row still shows work = %+v — the loss must take the whole wage", d)
	}
}

// A non-completed terminal pays nothing, so it must credit nothing (LLM-613).
//
// The pairing matters more than either half: settleCompletedLabor is all-or-nothing,
// so FailedUnavailable is the case where the worker DID the job and was not paid —
// the aggrieved beat. Crediting it would put coin on the record that never moved,
// which is the opposite failure to this ticket's and the worse one, since the record
// is what refutes an invented payment.
func TestHandleLaborResolvedActionLog_UnpaidTerminalCreditsNothing(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	for _, terminal := range []sim.LaborTerminalState{
		sim.LaborTerminalStateDeclined,
		sim.LaborTerminalStateExpired,
		sim.LaborTerminalStateFailedUnavailable,
	} {
		invokeOnWorld(t, w, func(world *sim.World) {
			handleLaborResolvedActionLog(world, &sim.LaborResolved{
				WorkerID: "hannah", EmployerID: "bob", Reward: 5, DurationMin: 30,
				TerminalState: terminal, WorkPerformed: true, At: at,
			})
		})
	}

	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		if d := snap.CoinDealingsFor("bob", "hannah", at.Add(time.Minute)); d.Any() {
			t.Errorf("an unpaid contract put coin on the record: %+v", d)
		}
	})
}

// --- TestHandleConsumedActionLog_FormatsText -----------------------
// Qty 1 → bare kind; Qty > 1 → "Nx kind".
func TestHandleConsumedActionLog_FormatsText(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	cases := []struct {
		qty  int
		want string
	}{
		{1, "ale"},
		{2, "2x ale"},
		{7, "7x ale"},
	}
	for _, c := range cases {
		invokeOnWorld(t, w, func(world *sim.World) {
			handleConsumedActionLog(world, &sim.ItemConsumed{
				ActorID: "hannah",
				Kind:    "ale",
				Qty:     c.qty,
				At:      time.Now().UTC(),
			})
		})
	}
	got := readActionLog(t, w)
	if len(got) != len(cases) {
		t.Fatalf("len(ActionLog) = %d, want %d", len(got), len(cases))
	}
	for i, c := range cases {
		if got[i].Text != c.want {
			t.Errorf("case %d: Text = %q, want %q", i, got[i].Text, c.want)
		}
		if got[i].ActionType != sim.ActionTypeConsumed {
			t.Errorf("case %d: ActionType = %q, want %q", i, got[i].ActionType, sim.ActionTypeConsumed)
		}
		if got[i].HuddleID != "h1" {
			t.Errorf("case %d: HuddleID = %q, want h1", i, got[i].HuddleID)
		}
	}
}

// --- TestHandleGatheredActionLog_FormatsTextAndNamesSource ---------
// Text follows the consumed formatItemQty shape (bare kind at qty 1,
// "Nx kind" above); the source object's display name rides in
// CounterpartyName, and drops to "" when the source object is gone.
func TestHandleGatheredActionLog_FormatsTextAndNamesSource(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	cases := []struct {
		name       string
		objID      sim.VillageObjectID
		qty        int
		wantText   string
		wantSource string
	}{
		{"multi-qty names the well", "well", 20, "20x water", "the well"},
		{"qty 1 bare kind", "well", 1, "water", "the well"},
		{"vanished source drops name", "ghost", 5, "5x water", ""},
	}
	for _, c := range cases {
		invokeOnWorld(t, w, func(world *sim.World) {
			handleGatheredActionLog(world, &sim.ItemGathered{
				ActorID:  "hannah",
				ObjectID: c.objID,
				Item:     "water",
				Qty:      c.qty,
				At:       time.Now().UTC(),
			})
		})
	}
	got := readActionLog(t, w)
	if len(got) != len(cases) {
		t.Fatalf("len(ActionLog) = %d, want %d", len(got), len(cases))
	}
	for i, c := range cases {
		if got[i].ActionType != sim.ActionTypeGathered {
			t.Errorf("%s: ActionType = %q, want %q", c.name, got[i].ActionType, sim.ActionTypeGathered)
		}
		if got[i].Text != c.wantText {
			t.Errorf("%s: Text = %q, want %q", c.name, got[i].Text, c.wantText)
		}
		if got[i].CounterpartyName != c.wantSource {
			t.Errorf("%s: CounterpartyName = %q, want %q", c.name, got[i].CounterpartyName, c.wantSource)
		}
		if got[i].HuddleID != "h1" {
			t.Errorf("%s: HuddleID = %q, want h1", c.name, got[i].HuddleID)
		}
	}
}

// --- TestHandleGatheredActionLog_EmitsDurableRow -------------------
// The durable mirror carries item + qty + the resolved source name;
// source derivation follows the actor kind (agent for this NPC).
func TestHandleGatheredActionLog_EmitsDurableRow(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
	})
	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleGatheredActionLog(world, &sim.ItemGathered{
			ActorID: "hannah", ObjectID: "well", Item: "water", Qty: 20, At: at,
		})
	})

	rows := rec.snapshot()
	if len(rows) != 1 {
		t.Fatalf("recorded %d durable rows, want 1", len(rows))
	}
	r := rows[0]
	if r.ActorID != "hannah" || r.ActionType != sim.ActionTypeGathered ||
		r.Source != "agent" || r.SpeakerName != "Hannah" || r.HuddleID != "h1" {
		t.Errorf("durable gathered header = %+v", r)
	}
	if got, _ := r.Payload["item"].(string); got != "water" {
		t.Errorf("payload[item] = %q, want water", got)
	}
	if got, _ := r.Payload["qty"].(int); got != 20 {
		t.Errorf("payload[qty] = %v, want 20", r.Payload["qty"])
	}
	if got, _ := r.Payload["source"].(string); got != "the well" {
		t.Errorf("payload[source] = %q, want %q", got, "the well")
	}
}

// --- TestHandleOrderDeliveredActionLog_AppendsSellerSide -----------
func TestHandleOrderDeliveredActionLog_AppendsSellerSide(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleOrderDeliveredActionLog(world, &sim.OrderDelivered{
			OrderID:  1,
			BuyerID:  "hannah",
			SellerID: "bob",
			Item:     "bread",
			Qty:      3,
			At:       at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].ActorID != "bob" {
		t.Errorf("ActorID = %q, want bob (seller)", got[0].ActorID)
	}
	if got[0].ActionType != sim.ActionTypeDelivered {
		t.Errorf("ActionType = %q, want %q", got[0].ActionType, sim.ActionTypeDelivered)
	}
	if got[0].Text != "3x bread" {
		t.Errorf("Text = %q, want %q", got[0].Text, "3x bread")
	}
	if got[0].HuddleID != "h1" {
		t.Errorf("HuddleID = %q, want h1 (derived from seller's huddle)", got[0].HuddleID)
	}
	// ZBBS-WORK-377: recipient (buyer display name) on the lean ring; no amount.
	if got[0].CounterpartyName != "Hannah" {
		t.Errorf("CounterpartyName = %q, want Hannah (buyer)", got[0].CounterpartyName)
	}
	if got[0].Amount != 0 {
		t.Errorf("Amount = %d, want 0 (delivered carries no amount)", got[0].Amount)
	}
}

// --- TestHandleActorArrivedActionLog_StructureLabelAsText ----------
// Arrival inside a known structure: Text = structure DisplayName,
// HuddleID empty (arrival precedes huddle join).
func TestHandleActorArrivedActionLog_StructureLabelAsText(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleActorArrivedActionLog(world, &sim.ActorArrived{
			ActorID:          "hannah",
			FinalStructureID: "tavern",
			At:               at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].ActionType != sim.ActionTypeWalked {
		t.Errorf("ActionType = %q, want %q", got[0].ActionType, sim.ActionTypeWalked)
	}
	if got[0].Text != "the tavern" {
		t.Errorf("Text = %q, want %q (structure DisplayName)", got[0].Text, "the tavern")
	}
	if got[0].HuddleID != "" {
		t.Errorf("HuddleID = %q, want empty (arrival precedes huddle join)", got[0].HuddleID)
	}
}

// --- TestHandleActorLeftStructureActionLog_StructureLabelAsText ----------
// Departure out of a known structure: ActionType = departed, Text = the LEFT
// structure's DisplayName, HuddleID empty (a departure leaves any huddle behind).
//
// The core invariant this PR depends on: the seam emits ActorLeftStructure BEFORE
// the inside-flip, so when AppendActionLogEntry stamps the row's central scope the
// actor is still attributed to the structure being left — and a co-present PC's
// structure-scoped backload sees the exit. Reproduce that pre-flip state (hannah
// still inside "tavern") and assert the stamp landed on "tavern".
func TestHandleActorLeftStructureActionLog_StructureLabelAsText(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		world.Actors["hannah"].InsideStructureID = "tavern" // pre-flip: still in the left structure
		handleActorLeftStructureActionLog(world, &sim.ActorLeftStructure{
			ActorID:     "hannah",
			StructureID: "tavern",
			At:          at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].ActionType != sim.ActionTypeDeparted {
		t.Errorf("ActionType = %q, want %q", got[0].ActionType, sim.ActionTypeDeparted)
	}
	if got[0].Text != "the tavern" {
		t.Errorf("Text = %q, want %q (left structure DisplayName)", got[0].Text, "the tavern")
	}
	if got[0].StructureID != "tavern" {
		t.Errorf("StructureID = %q, want %q (row scoped to the left structure for the co-present backload)", got[0].StructureID, "tavern")
	}
	if got[0].HuddleID != "" {
		t.Errorf("HuddleID = %q, want empty (departure leaves any huddle behind)", got[0].HuddleID)
	}
}

// --- TestHandleActorArrivedActionLog_OutdoorEmptyText --------------
// Outdoor arrival (FinalStructureID empty) → Text empty.
func TestHandleActorArrivedActionLog_OutdoorEmptyText(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	invokeOnWorld(t, w, func(world *sim.World) {
		handleActorArrivedActionLog(world, &sim.ActorArrived{
			ActorID: "hannah",
			At:      time.Now().UTC(),
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].Text != "" {
		t.Errorf("Text = %q, want empty for outdoor arrival", got[0].Text)
	}
}

// --- TestHandleActorArrivedActionLog_UnknownStructureEmptyText -----
// FinalStructureID set but the structure isn't in World — defensive
// path: Text empty rather than a stale label.
func TestHandleActorArrivedActionLog_UnknownStructureEmptyText(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	invokeOnWorld(t, w, func(world *sim.World) {
		handleActorArrivedActionLog(world, &sim.ActorArrived{
			ActorID:          "hannah",
			FinalStructureID: "ghost-structure",
			At:               time.Now().UTC(),
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].Text != "" {
		t.Errorf("Text = %q, want empty for unknown structure", got[0].Text)
	}
}

// --- TestHandleActorArrivedActionLog_VisitNamesShop ---------------
// StructureVisit/knock arrival: the actor stops at a loiter slot OUTSIDE the
// shop (FinalStructureID empty) but DestStructureID names the shop. Text must
// name the destination, not go blank — this is the core ZBBS-WORK-359 fix.
func TestHandleActorArrivedActionLog_VisitNamesShop(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	invokeOnWorld(t, w, func(world *sim.World) {
		handleActorArrivedActionLog(world, &sim.ActorArrived{
			ActorID:         "hannah",
			DestStructureID: "tavern",
			At:              time.Now().UTC(),
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].Text != "the tavern" {
		t.Errorf("Text = %q, want %q (destination shop, FinalStructureID empty)", got[0].Text, "the tavern")
	}
}

// --- TestHandleActorArrivedActionLog_ObjectVisitNamesObject -------
// ObjectVisit arrival (well/tree/pile): DestObjectID names a village object,
// not a structure. Text resolves the object's DisplayName.
func TestHandleActorArrivedActionLog_ObjectVisitNamesObject(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	invokeOnWorld(t, w, func(world *sim.World) {
		handleActorArrivedActionLog(world, &sim.ActorArrived{
			ActorID:      "hannah",
			DestObjectID: "well",
			At:           time.Now().UTC(),
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].Text != "the well" {
		t.Errorf("Text = %q, want %q (destination object)", got[0].Text, "the well")
	}
}

// --- TestHandlers_IgnoreUnrelatedEvents -----------------------------
// Each handler should no-op on events of the wrong type — the
// subscriber gets fanned out to every event, the type assertion is
// the filter.
func TestHandlers_IgnoreUnrelatedEvents(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	// ActorMoved is not one of the 5 watched events.
	invokeOnWorld(t, w, func(world *sim.World) {
		evt := &sim.ActorMoved{ActorID: "hannah", At: time.Now().UTC()}
		handleSpokeActionLog(world, evt)
		handlePaidActionLog(world, evt)
		handleConsumedActionLog(world, evt)
		handleGatheredActionLog(world, evt)
		handleOrderDeliveredActionLog(world, evt)
		handleActorArrivedActionLog(world, evt)
	})

	if got := readActionLog(t, w); len(got) != 0 {
		t.Errorf("len(ActionLog) = %d, want 0 (no handler should fire on unrelated events)", len(got))
	}
}

// --- TestRunOneActionLogSweep_DropsStaleEntries ---------------------
// Seed entries past + within retention, run the sweep, verify the
// stale ones are dropped.
func TestRunOneActionLogSweep_DropsStaleEntries(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	now := time.Now().UTC()
	retention := 1 * time.Hour
	// Two stale entries (older than retention from now), two fresh.
	seed := []sim.ActionLogEntry{
		{ActorID: "a", OccurredAt: now.Add(-3 * time.Hour), ActionType: sim.ActionTypeSpoke, Text: "stale1"},
		{ActorID: "b", OccurredAt: now.Add(-2 * time.Hour), ActionType: sim.ActionTypeSpoke, Text: "stale2"},
		{ActorID: "c", OccurredAt: now.Add(-30 * time.Minute), ActionType: sim.ActionTypeSpoke, Text: "fresh1"},
		{ActorID: "d", OccurredAt: now.Add(-5 * time.Minute), ActionType: sim.ActionTypeSpoke, Text: "fresh2"},
	}
	for _, e := range seed {
		if _, err := w.Send(sim.AppendActionLogEntry(e)); err != nil {
			t.Fatalf("Append %s: %v", e.ActorID, err)
		}
	}

	runOneActionLogSweep(context.Background(), w, retention)

	got := readActionLog(t, w)
	if len(got) != 2 {
		t.Fatalf("len(ActionLog) = %d, want 2 (only fresh entries kept)", len(got))
	}
	if got[0].Text != "fresh1" || got[1].Text != "fresh2" {
		t.Errorf("texts = [%q, %q], want [fresh1, fresh2]", got[0].Text, got[1].Text)
	}
}

// --- TestRunOneActionLogSweep_ContextCancelledNoOp ------------------
// Cancelled context before the SendContext call: the sweep returns
// without touching the log.
func TestRunOneActionLogSweep_ContextCancelledNoOp(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	now := time.Now().UTC()
	if _, err := w.Send(sim.AppendActionLogEntry(sim.ActionLogEntry{
		ActorID:    "a",
		OccurredAt: now.Add(-3 * time.Hour),
		ActionType: sim.ActionTypeSpoke,
	})); err != nil {
		t.Fatalf("Append: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runOneActionLogSweep(ctx, w, 1*time.Hour)

	if got := readActionLog(t, w); len(got) != 1 {
		t.Errorf("len(ActionLog) = %d, want 1 (cancelled sweep should be a no-op)", len(got))
	}
}

// --- TestRegisterActionLog_WiresSubscribers -------------------------
// End-to-end: register the cascade slice, drive a real sim.Speak
// command through the world, verify ActionLog has the speak row. This
// is the wiring test that proves the subscribers are actually
// subscribed to the bus.
func TestRegisterActionLog_WiresSubscribers(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	// Put hannah and bob in the same huddle so Speak finds a recipient.
	invokeOnWorld(t, w, func(world *sim.World) {
		for _, id := range []sim.ActorID{"hannah", "bob"} {
			if a, ok := world.Actors[id]; ok {
				a.CurrentHuddleID = "h1"
			}
		}
	})

	// Register against a long-lived ctx — the sweep goroutine runs
	// until cleanup; we don't drive ticker-cadence here.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	RegisterActionLog(ctx, w)

	at := time.Now().UTC()
	if _, err := w.Send(sim.Speak("hannah", "Good morrow.", at)); err != nil {
		t.Fatalf("Speak: %v", err)
	}

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1 (Speak should land an entry via the wired subscriber)", len(got))
	}
	e := got[0]
	if e.ActorID != "hannah" || e.ActionType != sim.ActionTypeSpoke || e.Text != "Good morrow." {
		t.Errorf("entry = %+v, want speak from hannah", e)
	}
}

// --- TestRegisterActionLog_PanicsOnNilWorld -------------------------
func TestRegisterActionLog_PanicsOnNilWorld(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("RegisterActionLog(nil) did not panic")
		}
	}()
	RegisterActionLog(context.Background(), nil)
}

// --- TestFormatItemQty -----------------------------------------------
func TestFormatItemQty(t *testing.T) {
	cases := []struct {
		kind sim.ItemKind
		qty  int
		want string
	}{
		{"ale", 1, "ale"},
		{"bread", 2, "2x bread"},
		{"ale", 7, "7x ale"},
		{"ale", 0, "ale"},  // defensive: 0 / negative qty renders as bare kind
		{"ale", -1, "ale"}, // ditto
	}
	for _, c := range cases {
		if got := formatItemQty(c.kind, c.qty); got != c.want {
			t.Errorf("formatItemQty(%q, %d) = %q, want %q", c.kind, c.qty, got, c.want)
		}
	}
}

// recordingActionLogSink captures DurableActionLogRows for assertion in
// the subscriber-emission test. Append fires on the world goroutine, so
// the mutex guards the cross-goroutine read from the test.
type recordingActionLogSink struct {
	mu   sync.Mutex
	rows []sim.DurableActionLogRow
}

func (r *recordingActionLogSink) Append(_ context.Context, row sim.DurableActionLogRow) error {
	r.mu.Lock()
	r.rows = append(r.rows, row)
	r.mu.Unlock()
	return nil
}

func (r *recordingActionLogSink) snapshot() []sim.DurableActionLogRow {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]sim.DurableActionLogRow, len(r.rows))
	copy(out, r.rows)
	return out
}

// rejectingActionLogSink refuses every row, standing in for a durable append that
// is rejected, fails to enqueue, or errors on the writer goroutine. The production
// sink is an async enqueue whose error surfaces on its own goroutine and never
// reaches the caller, so an error return here is the closest a test can drive that
// failure from the subscriber's side.
type rejectingActionLogSink struct {
	mu     sync.Mutex
	calls  int
	lastID sim.ActorID
}

func (r *rejectingActionLogSink) Append(_ context.Context, row sim.DurableActionLogRow) error {
	r.mu.Lock()
	r.calls++
	r.lastID = row.ActorID
	r.mu.Unlock()
	return errors.New("durable sink rejected the row")
}

func (r *rejectingActionLogSink) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

// The failure semantics of the non-atomic pair, stated as a test (code_review,
// LLM-607).
//
// handlePaidActionLog credits the in-memory tally BEFORE it enqueues the durable
// row, and the enqueue can fail. So the two can diverge, and this pins the DIRECTION
// of that divergence: the live process keeps the payment and its due classification,
// the durable log has neither, and a restart therefore UNDERSTATES the pair by one
// payment. It never reconstructs the payment while losing what the payment was.
//
// That distinction is the whole reason the marker rides the same payload as the
// amount rather than a table of its own. An understated pair renders a smaller true
// history; a misclassified one would render a levy as a purchase, which is the
// reading that had a constable refund eight coins of collected rate.
//
// Accepting the loss rather than blocking on it is the LLM-572 posture, restated
// here because a reader arriving at the due marker will ask the question again: the
// coin itself moved in the Pay command and is checkpointed, so no persistent state
// is inconsistent. What is lost is a recollection, which the GUIDELINES permit to be
// restart-lossy.
func TestHandlePaidActionLog_RejectedAppendLosesThePaymentNotItsMeaning(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	sink := &rejectingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(sink)
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handlePaidActionLog(world, &sim.Paid{
			BuyerID: "hannah", SellerID: "bob", Amount: 1,
			ForText: "a coin for your trouble", At: at,
		})
	})

	// Two rows offered: the buyer's `paid` row and the seller's `settled` row
	// (LLM-1019). Only the `paid` row carries the coin.
	if sink.callCount() != 2 {
		t.Fatalf("durable append called %d times, want 2 — the rows must still be offered", sink.callCount())
	}

	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		d := snap.CoinDealingsFor("hannah", "bob", at.Add(time.Minute))
		// The live tally keeps it. A rejected append does not roll the memory back,
		// and deliberately so — rolling back would need the enqueue to be
		// synchronous, i.e. the world goroutine blocking on Postgres.
		if d.PaidCount != 1 || d.PaidDueCount != 0 || d.PaidGoodsCount != 0 {
			t.Errorf("in-memory tally = %+v, want the payment kept, unstated", d)
		}
	})

	// What a restart would rebuild. The rejected row never reached the durable log,
	// so a seed replaying what IS durable reads nothing at all for this pair — one
	// payment short, with no half-payment and no unclassified payment in between.
	seeded := &sim.World{}
	seeded.RecordCoinPaid("hannah", "bob", 1, at, sim.CoinPaymentForGoods) // an unrelated earlier purchase
	replayed := &sim.Snapshot{
		CoinRecord:       sim.CloneCoinRecord(seeded.CoinRecord),
		CoinRecordWindow: sim.DefaultCoinRecordWindow,
	}
	d := replayed.CoinDealingsFor("hannah", "bob", at.Add(time.Minute))
	if d.PaidCount != 1 {
		t.Fatalf("replay = %+v, want only the durable purchase", d)
	}
	if d.PaidGoodsCount != 1 {
		t.Errorf("a replay without the rejected row = %+v — the loss must take the whole payment and leave the durable purchase", d)
	}
}

// --- TestSubscribers_EmitDurableRows -------------------------------
// ZBBS-WORK-376: each subscriber, after the lean in-memory append,
// mirrors a structured DurableActionLogRow to the installed sink. This
// asserts the per-kind payload shape, the speaker-name denormalization,
// and the PC-vs-NPC source derivation. (The existing handler tests run
// with no sink installed, so the durable mirror is a no-op there.)
func TestSubscribers_EmitDurableRows(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		// A PC (LoginUsername set) to exercise source="player". The source
		// derivation keys on LoginUsername, not Kind.
		world.Actors["jeff"] = &sim.Actor{
			ID:              "jeff",
			DisplayName:     "Jefferey",
			LoginUsername:   "jeff",
			Kind:            sim.KindNPCShared,
			State:           sim.StateIdle,
			CurrentHuddleID: "h1",
			RecentActions:   sim.NewRingBuffer[sim.Action](4),
		}
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleSpokeActionLog(world, &sim.Spoke{SpeakerID: "hannah", HuddleID: "h1", Text: "Good morrow, Bob.", At: at})
		handlePaidActionLog(world, &sim.Paid{BuyerID: "hannah", SellerID: "bob", Amount: 5, ForText: "the ale", At: at})
		handleConsumedActionLog(world, &sim.ItemConsumed{ActorID: "hannah", Kind: "ale", Qty: 2, At: at})
		handleOrderDeliveredActionLog(world, &sim.OrderDelivered{BuyerID: "hannah", SellerID: "bob", Item: "bread", Qty: 3, Amount: 9, At: at})
		handleActorArrivedActionLog(world, &sim.ActorArrived{ActorID: "hannah", FinalStructureID: "tavern", At: at})
		handleTookBreakActionLog(world, &sim.TookBreak{ActorID: "hannah", Reason: "weary", At: at})
		handleSpokeActionLog(world, &sim.Spoke{SpeakerID: "jeff", HuddleID: "h1", Text: "Aye.", At: at})
	})

	rows := durableRowsExceptType(rec.snapshot(), sim.ActionTypeSettled) // LLM-1019: the seller's settled rows are pinned in action_log_settled_test.go
	if len(rows) != 7 {
		t.Fatalf("recorded %d durable rows, want 7", len(rows))
	}

	wantStr := func(i int, p map[string]any, key, want string) {
		t.Helper()
		got, _ := p[key].(string)
		if got != want {
			t.Errorf("row %d payload[%q] = %q, want %q", i, key, got, want)
		}
	}
	wantInt := func(i int, p map[string]any, key string, want int) {
		t.Helper()
		got, _ := p[key].(int)
		if got != want {
			t.Errorf("row %d payload[%q] = %v, want %d", i, key, p[key], want)
		}
	}

	// 0: spoke (NPC) — text payload, agent source, denormalized speaker.
	if rows[0].ActorID != "hannah" || rows[0].ActionType != sim.ActionTypeSpoke ||
		rows[0].Source != "agent" || rows[0].SpeakerName != "Hannah" || rows[0].HuddleID != "h1" {
		t.Errorf("row 0 spoke header = %+v", rows[0])
	}
	wantStr(0, rows[0].Payload, "text", "Good morrow, Bob.")

	// 1: paid — recipient is the seller's display name; amount + for.
	if rows[1].ActorID != "hannah" || rows[1].ActionType != sim.ActionTypePaid ||
		rows[1].SpeakerName != "Hannah" || rows[1].HuddleID != "h1" {
		t.Errorf("row 1 paid header = %+v", rows[1])
	}
	wantStr(1, rows[1].Payload, "recipient", "Bob")
	wantStr(1, rows[1].Payload, "for", "the ale")
	wantInt(1, rows[1].Payload, "amount", 5)

	// 2: consumed — item + qty.
	if rows[2].ActorID != "hannah" || rows[2].ActionType != sim.ActionTypeConsumed {
		t.Errorf("row 2 consumed header = %+v", rows[2])
	}
	wantStr(2, rows[2].Payload, "item", "ale")
	wantInt(2, rows[2].Payload, "qty", 2)

	// 3: delivered — seller acts; recipient is the buyer.
	if rows[3].ActorID != "bob" || rows[3].ActionType != sim.ActionTypeDelivered || rows[3].SpeakerName != "Bob" {
		t.Errorf("row 3 delivered header = %+v", rows[3])
	}
	wantStr(3, rows[3].Payload, "recipient", "Hannah")
	wantStr(3, rows[3].Payload, "recipient_actor_id", "hannah") // LLM-1102: the paired court read keys on it
	wantStr(3, rows[3].Payload, "item", "bread")
	wantInt(3, rows[3].Payload, "qty", 3)
	wantInt(3, rows[3].Payload, "amount", 9)

	// 4: walked — destination name; huddle empty (arrival precedes join).
	if rows[4].ActorID != "hannah" || rows[4].ActionType != sim.ActionTypeWalked || rows[4].HuddleID != "" {
		t.Errorf("row 4 walked header = %+v", rows[4])
	}
	wantStr(4, rows[4].Payload, "destination", "the tavern")

	// 5: took_break — reason.
	if rows[5].ActorID != "hannah" || rows[5].ActionType != sim.ActionTypeTookBreak {
		t.Errorf("row 5 took_break header = %+v", rows[5])
	}
	wantStr(5, rows[5].Payload, "reason", "weary")

	// 6: spoke by a PC → source="player".
	if rows[6].Source != "player" || rows[6].SpeakerName != "Jefferey" {
		t.Errorf("row 6 PC spoke source/speaker = %q/%q, want player/Jefferey", rows[6].Source, rows[6].SpeakerName)
	}
}

// --- TestSubscribers_PersistTransientVisitorsWithNullActor ---------
// LLM-382 then LLM-573. A visitor's actor id is a "vstr-" string, but the audit
// table's actor_id is a uuid with a FK to actor(id) — every visitor row errored
// on the sink's writer goroutine with "invalid input syntax for type uuid"
// (SQLSTATE 22P02), a per-minute flood of `walked` rows as travelers made their
// rounds. LLM-382 stopped it by dropping the rows at the single chokepoint the
// ~17 emit sites funnel through.
//
// LLM-573 keeps them instead, with the id blanked — the sink writes "" as SQL
// NULL, so there is no FK to violate and speaker_name still says who acted.
// Dropping had cost the visitor's entire side of every scene out of the
// co-present NPC's durable day note, which is the sole input to his nightly
// dream. The in-memory ring was never gated and still isn't.
func TestSubscribers_PersistTransientVisitorsWithNullActor(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	const visitorID sim.ActorID = "vstr-0000abcd"
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		// A transient visitor the way spawn / rehydrate mints one: a shared-VA
		// actor carrying VisitorState. The "vstr-" id is what the uuid column rejects.
		world.Actors[visitorID] = &sim.Actor{
			ID:              visitorID,
			DisplayName:     "Elias Drum the peddler",
			Kind:            sim.KindNPCShared,
			State:           sim.StateIdle,
			CurrentHuddleID: "h1",
			RecentActions:   sim.NewRingBuffer[sim.Action](4),
			VisitorState:    &sim.VisitorState{Archetype: "peddler", Phase: sim.VisitorPhaseMakingRounds},
		}
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		// The row shape that used to error: a visitor arrival → durable `walked`.
		handleActorArrivedActionLog(world, &sim.ActorArrived{ActorID: visitorID, FinalStructureID: "tavern", At: at})
		// Speech is the row the day note actually needs — it reaches a co-present
		// NPC through the huddle leg of loadDayEventsSQL, which never looks at
		// actor_id. A second action type also pins the blanking as actor-based
		// rather than walked-specific.
		handleSpokeActionLog(world, &sim.Spoke{SpeakerID: visitorID, HuddleID: "h1", Text: "Wares from Boston!", At: at})
		// The money leg, the one the trigger scene lost outright.
		handlePaidActionLog(world, &sim.Paid{BuyerID: visitorID, SellerID: "hannah", Amount: 27, ForText: "9x nail", At: at})
		// Positive control: a persistent NPC's row keeps its real actor id.
		handleActorArrivedActionLog(world, &sim.ActorArrived{ActorID: "hannah", FinalStructureID: "tavern", At: at})
	})

	rows := durableRowsExceptType(rec.snapshot(), sim.ActionTypeSettled) // LLM-1019: the seller's settled rows are pinned in action_log_settled_test.go
	if len(rows) != 4 {
		t.Fatalf("recorded %d durable rows, want 4 (three visitor rows + the NPC control): %+v", len(rows), rows)
	}

	// The three visitor rows persist, each with a blanked actor id and the
	// visitor's display name intact — the only identity a NULL-actor row carries.
	for i, want := range []sim.ActionType{sim.ActionTypeWalked, sim.ActionTypeSpoke, sim.ActionTypePaid} {
		if rows[i].ActionType != want {
			t.Errorf("row %d action_type = %q, want %q", i, rows[i].ActionType, want)
		}
		if rows[i].ActorID != "" {
			t.Errorf("row %d actor_id = %q, want \"\" (blanked so the sink writes SQL NULL)", i, rows[i].ActorID)
		}
		if rows[i].SpeakerName != "Elias Drum the peddler" {
			t.Errorf("row %d speaker_name = %q, want the visitor's display name", i, rows[i].SpeakerName)
		}
	}
	// The spoke row keeps its huddle: that is what carries it into the co-present
	// NPC's day note, and a blanked actor id must not disturb it.
	if rows[1].HuddleID != "h1" {
		t.Errorf("visitor spoke row huddle = %q, want h1", rows[1].HuddleID)
	}

	// Positive control: a resident's row is untouched.
	if rows[3].ActorID != "hannah" || rows[3].ActionType != sim.ActionTypeWalked {
		t.Errorf("durable row 3 = %+v; want hannah's walked row with her real actor id", rows[3])
	}

	// In-memory ring: unchanged by any of this — the visitor's own id is still
	// what the ring (rumors / atmosphere / talk-panel backload, and the umbilical
	// /actions?actor= filter) keys on.
	var visitorRing int
	for _, e := range readActionLog(t, w) {
		if e.ActorID == visitorID {
			visitorRing++
		}
	}
	if visitorRing != 3 {
		t.Errorf("in-memory ring holds %d visitor rows, want 3 (walked + spoke + paid); blanking is durable-only", visitorRing)
	}
}

// --- TestOrderDeliveredActionLog_VisitorBuyerKeepsItsIDUnderAResidentsName ---
// LLM-1102. A resident hands goods to a traveler who shares another resident's
// display name. The seller's durable `delivered` row must carry the traveler's
// own "vstr-" id beside the shared name: the magistrates' paired read lets that
// id decide over the name, so the row is not read as a delivery to the resident.
func TestOrderDeliveredActionLog_VisitorBuyerKeepsItsIDUnderAResidentsName(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	const visitorID sim.ActorID = "vstr-0000feed"
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		// The traveler takes the resident Hannah's display name.
		world.Actors[visitorID] = &sim.Actor{
			ID:            visitorID,
			DisplayName:   world.Actors["hannah"].DisplayName,
			Kind:          sim.KindNPCShared,
			State:         sim.StateIdle,
			RecentActions: sim.NewRingBuffer[sim.Action](4),
			VisitorState:  &sim.VisitorState{Archetype: "peddler", Phase: sim.VisitorPhaseMakingRounds},
		}
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleOrderDeliveredActionLog(world, &sim.OrderDelivered{BuyerID: visitorID, SellerID: "bob", Item: "bread", Qty: 1, Amount: 3, At: at})
	})

	rows := durableRowsExceptType(rec.snapshot(), sim.ActionTypeSettled)
	if len(rows) != 1 || rows[0].ActionType != sim.ActionTypeDelivered || rows[0].ActorID != "bob" {
		t.Fatalf("durable rows = %+v, want one delivered row from bob", rows)
	}
	if got, _ := rows[0].Payload["recipient"].(string); got != "Hannah" {
		t.Errorf("recipient = %q, want the shared name Hannah", got)
	}
	if got, _ := rows[0].Payload["recipient_actor_id"].(string); got != string(visitorID) {
		t.Errorf("recipient_actor_id = %q, want the traveler's id %q", got, visitorID)
	}
}

// --- TestSubscribers_BlankVisitorActorAfterCleanupRemovedHim ------
// The blanking cannot rest on the w.Actors lookup alone. An emit site that
// appends a durable row AFTER visitor cleanup deleted the actor gets nil back
// and would hand the raw "vstr-" id to a uuid column — resuming the LLM-379
// error flood, and now losing the row, which is the defect LLM-573 exists to
// fix. sim.IsVisitorActorID is the id-shape fallback for exactly the "in-memory
// actor is gone, the id is the only signal" case.
func TestSubscribers_BlankVisitorActorAfterCleanupRemovedHim(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	const visitorID sim.ActorID = "vstr-0000abcd"
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		// No w.Actors entry at all — the state cleanup leaves behind.
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		world.AppendActionLogDurable(sim.DurableActionLogRow{
			ActorID:     visitorID,
			OccurredAt:  at,
			ActionType:  sim.ActionTypeSpoke,
			Payload:     map[string]any{"text": "Fare you well."},
			SpeakerName: string(visitorID), // actorDisplayAndSource's unknown-actor fallback
			HuddleID:    "h1",
			Source:      "agent",
		})
		// An unknown id that is NOT a well-formed visitor id must stay loud: it
		// is a caller bug, and swallowing it as a NULL-author row would hide it.
		world.AppendActionLogDurable(sim.DurableActionLogRow{
			ActorID:     "vstr-not-a-visitor",
			OccurredAt:  at,
			ActionType:  sim.ActionTypeSpoke,
			Payload:     map[string]any{"text": "?"},
			SpeakerName: "vstr-not-a-visitor",
			Source:      "agent",
		})
	})

	rows := rec.snapshot()
	if len(rows) != 2 {
		t.Fatalf("recorded %d durable rows, want 2", len(rows))
	}
	if rows[0].ActorID != "" {
		t.Errorf("departed visitor's actor_id = %q, want \"\" — the id shape must blank it once w.Actors no longer has him", rows[0].ActorID)
	}
	if rows[1].ActorID != "vstr-not-a-visitor" {
		t.Errorf("malformed id = %q, want it passed through unblanked so the insert fails loudly", rows[1].ActorID)
	}
}

// --- TestHandleRepairingActionLog_NamesBusinessAndIgnoresOtherKinds ---
// LLM-354: a repair start appends a row naming the business being mended, and
// the harvest/refresh starts that share SourceActivityStarted append nothing —
// only the repair kind has an observer-facing beat.
func TestHandleRepairingActionLog_NamesBusinessAndIgnoresOtherKinds(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	cases := []struct {
		name     string
		kind     sim.SourceActivityKind
		objID    sim.VillageObjectID
		wantRow  bool
		wantText string
	}{
		{"repair names the business", sim.SourceActivityRepair, "well", true, "the well"},
		{"vanished business drops the name", sim.SourceActivityRepair, "ghost", true, ""},
		{"harvest start logs nothing", sim.SourceActivityHarvest, "well", false, ""},
		{"refresh start logs nothing", sim.SourceActivityRefresh, "well", false, ""},
	}
	var want []string
	for _, c := range cases {
		if c.wantRow {
			want = append(want, c.wantText)
		}
		invokeOnWorld(t, w, func(world *sim.World) {
			handleRepairingActionLog(world, &sim.SourceActivityStarted{
				ActorID:  "hannah",
				ObjectID: c.objID,
				Kind:     c.kind,
				At:       time.Now().UTC(),
			})
		})
	}
	got := readActionLog(t, w)
	if len(got) != len(want) {
		t.Fatalf("len(ActionLog) = %d, want %d (only repair starts log)", len(got), len(want))
	}
	for i, wantText := range want {
		if got[i].ActionType != sim.ActionTypeRepairing {
			t.Errorf("row %d: ActionType = %q, want %q", i, got[i].ActionType, sim.ActionTypeRepairing)
		}
		if got[i].Text != wantText {
			t.Errorf("row %d: Text = %q, want %q", i, got[i].Text, wantText)
		}
		if got[i].HuddleID != "h1" {
			t.Errorf("row %d: HuddleID = %q, want h1", i, got[i].HuddleID)
		}
	}
}

// --- TestHandleRepairingActionLog_EmitsDurableRow ------------------
// The durable mirror carries the business name; an unresolvable object omits the
// key rather than writing a blank one.
func TestHandleRepairingActionLog_EmitsDurableRow(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
	})
	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleRepairingActionLog(world, &sim.SourceActivityStarted{
			ActorID: "hannah", ObjectID: "well", Kind: sim.SourceActivityRepair, At: at,
		})
	})
	invokeOnWorld(t, w, func(world *sim.World) {
		handleRepairingActionLog(world, &sim.SourceActivityStarted{
			ActorID: "hannah", ObjectID: "ghost", Kind: sim.SourceActivityRepair, At: at,
		})
	})

	rows := rec.snapshot()
	if len(rows) != 2 {
		t.Fatalf("recorded %d durable rows, want 2", len(rows))
	}
	r := rows[0]
	if r.ActorID != "hannah" || r.ActionType != sim.ActionTypeRepairing ||
		r.Source != "agent" || r.SpeakerName != "Hannah" || r.HuddleID != "h1" {
		t.Errorf("durable repairing header = %+v", r)
	}
	if got, _ := r.Payload["business"].(string); got != "the well" {
		t.Errorf("payload[business] = %q, want %q", got, "the well")
	}
	if _, present := rows[1].Payload["business"]; present {
		t.Errorf("vanished business should omit payload[business], got %v", rows[1].Payload)
	}
}

// --- TestHandlePaidActionLog_VisitorPaymentIsTalliedButNotAttributable ---
// LLM-572, reconciled with LLM-573. Pins the asymmetry the coin record's traveler
// gate depends on.
//
// A visitor's payment credits the IN-MEMORY tally (RecordCoinPaid covers every actor
// kind) and DOES reach the durable log — LLM-573 stopped discarding visitor-authored
// rows — but it arrives with a BLANKED actor_id, because the column FKs to actor(id)
// and a visitor lives in the separate visitor table. The row survives for the dream
// pipeline while carrying no id to key a pair on, and the coin record's boot seed
// filters on `actor_id IS NOT NULL`. So a traveler pair is complete within one boot
// and empty after the next restart — and Salem deploys several times a day.
//
// That is why perception excludes travelers from "## Coin between you and those
// here" on BOTH sides: a cue that says "no coin has passed between you" only until
// the next deploy is worse than one that stays quiet.
//
// The gate is coupled to the id-blanking, not to the row being absent. If visitor
// beats ever become attributable to a stable id, this test goes red and the render
// gate should be revisited rather than silently left hiding valid records. (Its
// earlier form asserted the row was DROPPED, which LLM-573 made false within the
// hour — the coupling is worth pinning precisely because it moves.)
func TestHandlePaidActionLog_VisitorPaymentIsTalliedButNotAttributable(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	const visitorID sim.ActorID = "vstr-0000abcd"
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		world.Actors[visitorID] = &sim.Actor{
			ID:              visitorID,
			DisplayName:     "Elias Drum the peddler",
			Kind:            sim.KindNPCShared,
			State:           sim.StateIdle,
			CurrentHuddleID: "h1",
			RecentActions:   sim.NewRingBuffer[sim.Action](4),
			VisitorState:    &sim.VisitorState{Archetype: "peddler", Phase: sim.VisitorPhaseMakingRounds},
		}
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handlePaidActionLog(world, &sim.Paid{BuyerID: visitorID, SellerID: "hannah", Amount: 3, ForText: "ale", At: at})
		// Positive control: a resident-to-resident payment persists AND tallies.
		handlePaidActionLog(world, &sim.Paid{BuyerID: "hannah", SellerID: "bob", Amount: 2, ForText: "firewood", At: at})
	})

	rows := durableRowsExceptType(rec.snapshot(), sim.ActionTypeSettled) // LLM-1019: the seller's settled rows are pinned in action_log_settled_test.go
	if len(rows) != 2 {
		t.Fatalf("recorded %d durable rows, want 2 — LLM-573 keeps the visitor's row: %+v", len(rows), rows)
	}
	// The visitor's row persists with NO payer id, which is what makes it invisible
	// to the coin-record seed: an unattributed payment cannot be keyed to a pair.
	if rows[0].ActorID != "" {
		t.Errorf("visitor row = %+v, want a blanked ActorID", rows[0])
	}
	if rows[0].SpeakerName != "Elias Drum the peddler" {
		t.Errorf("visitor row lost its author name: %+v", rows[0])
	}
	if rows[1].ActorID != "hannah" {
		t.Errorf("durable row = %+v, want the resident payment", rows[1])
	}
	// Every future seed keys on this, so the resident row must carry the recipient id.
	if rows[1].Payload["recipient_actor_id"] != "bob" {
		t.Errorf("durable payload = %+v, want recipient_actor_id \"bob\"", rows[1].Payload)
	}

	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		// The visitor's payment IS in memory — only the durable attribution is lost.
		if d := snap.CoinDealingsFor("hannah", visitorID, at); d.ReceivedCount != 1 || d.ReceivedTotal != 3 {
			t.Errorf("visitor payment not tallied in memory: %+v", d)
		}
		if d := snap.CoinDealingsFor("hannah", "bob", at); d.PaidCount != 1 || d.PaidTotal != 2 {
			t.Errorf("resident payment not tallied: %+v", d)
		}
	})
}

// The classification reaches BOTH the durable payload and the live tally from this
// one subscriber (LLM-607), which is what keeps them agreeing across a restart — the
// tally is seeded from the payload, so a marker written to one and not the other
// changes the record silently on the next deploy.
//
// Since LLM-655 a bare pay never carries a marker: the `rate_settled` key was written
// only when the payment discharged the retired LLM-557 town rate, and its PRESENCE
// was the classification. So both rows here must carry no key at all — not a zero —
// and the tally must hold both payments as Unstated, whatever the payer said they
// were for. A future path that stamps the key again, or classifies a bare pay from
// its `for` text, fails here.
func TestHandlePaidActionLog_BarePayCarriesNoDueMarker(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
	})

	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		// The payer's words call it a rate; the record does not read them.
		handlePaidActionLog(world, &sim.Paid{
			BuyerID: "hannah", SellerID: "bob", Amount: 1,
			ForText: "Day's rate on the James Farm", At: at,
		})
		handlePaidActionLog(world, &sim.Paid{
			BuyerID: "hannah", SellerID: "bob", Amount: 1,
			ForText: "milk", At: at.Add(time.Minute),
		})
	})

	rows := durableRowsExceptType(rec.snapshot(), sim.ActionTypeSettled) // LLM-1019: the seller's settled rows are pinned in action_log_settled_test.go
	if len(rows) != 2 {
		t.Fatalf("recorded %d durable rows, want 2: %+v", len(rows), rows)
	}
	for i, row := range rows {
		if _, ok := row.Payload["rate_settled"]; ok {
			t.Errorf("row %d carries rate_settled = %+v — no live path writes the due marker", i, row.Payload)
		}
	}

	invokeOnWorld(t, w, func(world *sim.World) {
		snap := &sim.Snapshot{
			CoinRecord:       sim.CloneCoinRecord(world.CoinRecord),
			CoinRecordWindow: world.CoinRecordWindow(),
		}
		d := snap.CoinDealingsFor("hannah", "bob", at.Add(2*time.Minute))
		if d.PaidCount != 2 {
			t.Fatalf("paid = %+v, want both payments tallied", d)
		}
		if d.PaidDueCount != 0 || d.PaidGoodsCount != 0 || d.PaidWorkCount != 0 {
			t.Errorf("tally = %+v, want both payments unstated — a bare pay is classified by no marker and never by its for-text", d)
		}
	})
}

// --- TestHandleOmenNoticedActionLog (LLM-843) ------------------------
// An omen lands one row on the WITNESS: what they found, plus whose omen it was
// when that is someone else (a hearth stoked by a hired hand). The durable mirror
// carries the kind, the text and the subject for the dream distiller.
func TestHandleOmenNoticedActionLog(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
	})
	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleOmenNoticedActionLog(world, &sim.OmenNoticed{
			Kind: sim.OmenColdHearth, WitnessID: "bob", SubjectID: "hannah", HuddleID: "h1", At: at,
		})
	})

	got := readActionLog(t, w)
	if len(got) != 1 {
		t.Fatalf("len(ActionLog) = %d, want 1", len(got))
	}
	if got[0].ActorID != "bob" || got[0].ActionType != sim.ActionTypeNoticedOmen ||
		got[0].Text != "found the hearth fire would not stay lit" || got[0].CounterpartyName != "Hannah" {
		t.Errorf("row = %+v", got[0])
	}
	rows := rec.snapshot()
	if len(rows) != 1 {
		t.Fatalf("recorded %d durable rows, want 1", len(rows))
	}
	r := rows[0]
	if r.ActionType != sim.ActionTypeNoticedOmen || r.Payload["kind"] != "cold_hearth" ||
		r.Payload["text"] != "found the hearth fire would not stay lit" || r.Payload["subject"] != "Hannah" {
		t.Errorf("durable row = %+v", r)
	}

	// A villager's own omen names no one else.
	invokeOnWorld(t, w, func(world *sim.World) {
		handleOmenNoticedActionLog(world, &sim.OmenNoticed{
			Kind: sim.OmenSourMilk, WitnessID: "hannah", SubjectID: "hannah", HuddleID: "h1", At: at,
		})
	})
	if rows := rec.snapshot(); len(rows) != 2 || rows[1].Payload["subject"] != nil {
		t.Errorf("own omen durable row = %+v, want no subject", rows)
	}
}

// TestHandleWardPlacedActionLog — LLM-897: a villager who puts a ward up at home
// gets a placed_ward row (in memory and durable); a player's ward writes none.
func TestHandleWardPlacedActionLog(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()

	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
	})
	at := time.Now().UTC()
	invokeOnWorld(t, w, func(world *sim.World) {
		handleWardPlacedActionLog(world, &sim.WardPlaced{ActorID: "bob", Item: sim.HorseshoeKind, ObjectID: "home", At: at})
	})
	got := readActionLog(t, w)
	if len(got) != 1 || got[0].ActorID != "bob" || got[0].ActionType != sim.ActionTypePlacedWard ||
		got[0].Text != "nailed a horseshoe over the door at home" {
		t.Fatalf("rows = %+v, want bob's placed_ward", got)
	}
	rows := rec.snapshot()
	if len(rows) != 1 || rows[0].ActionType != sim.ActionTypePlacedWard || rows[0].Payload["item"] != "horseshoe" ||
		rows[0].Payload["text"] != "nailed a horseshoe over the door at home" {
		t.Fatalf("durable rows = %+v", rows)
	}

	invokeOnWorld(t, w, func(world *sim.World) {
		world.Actors["hannah"].Kind = sim.KindPC
		handleWardPlacedActionLog(world, &sim.WardPlaced{ActorID: "hannah", Item: sim.HorseshoeKind, ObjectID: "tent", At: at})
	})
	if got := readActionLog(t, w); len(got) != 1 {
		t.Errorf("a player's ward wrote a row: %+v", got)
	}
	if rows := rec.snapshot(); len(rows) != 1 {
		t.Errorf("a player's ward wrote a durable row: %+v", rows)
	}
}
