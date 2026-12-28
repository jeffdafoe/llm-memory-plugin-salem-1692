package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// coin_due_history_golden_test.go — LLM-607, in its LLM-655 shape. The situation a
// keeper whose coin record holds a week of settled dues stands with the constable
// who collected them.
//
// The companion to peer_disputes_a_payment_never_made, from the OTHER side of the
// same pair. That scenario pins what the constable is told; this one pins what the
// keeper is told, and the keeper is the one who asks for the money back.
//
// The live shape, at the James Farm on 2026-08-06. Moses James had paid Constable
// Gideon Marsh a single coin of town rate on each of eight days. Marsh returned
// eight of the nine coins he had collected, across three refunds, the last of them
// "the final coin owing on the eight day's rates — we are square now". Nine days of
// levy netted the town one coin.
//
// Nothing in Moses's scene was wrong. His arithmetic was exact and the durable log
// agreed with it to the coin — LLM-572 had already stopped the money being invented.
// What his scene did not contain was any statement that a rate paid is a rate
// settled: the only thing about Marsh was a record of nine single coins going one
// way with nothing coming back, which is the shape of nine orders placed and never
// filled.
//
// The coin-a-day town rate is retired (LLM-655) — the estate rate that replaced it
// is engine-collected and never enters the coin record — but the dues already on
// record survive for as long as they sit inside the recall window, and the coin
// line has to keep reading them right. That is what this fixture pins now: the eight
// payments carry Due, and without it the line reads "you have paid Gideon Marsh a
// coin 8 times, and nothing has come back the other way", which is a true sentence
// that supports a false conclusion. The keeper-side rate cue that LLM-607 also added
// is gone with the levy; the keeper's scene carries no rate section at all.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "keeper_with_a_week_of_settled_dues_on_record",
			summary: "LLM-607 (LLM-655 shape): Moses James, whose coin record holds eight single coins of the retired " +
				"town rate paid to Constable Gideon Marsh over eight days, stands at his farm with him. The golden pins " +
				"the coin-dealings line naming the eight coins as the town's due — settled as handed over, nothing owed " +
				"back — rather than as money that never came back, and pins that the keeper's scene carries NO rate " +
				"section: the levy is engine-collected now and there is nothing to ask of him. Live shape, 2026-08-06 — " +
				"on the reading this fixture guards against, the constable refunded eight of the nine coins he had " +
				"collected.",
			build: keeperWithAWeekOfSettledDuesOnRecord,
		},
	)
}

func keeperWithAWeekOfSettledDuesOnRecord() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		marshID = sim.ActorID("gideon")
		mosesID = sim.ActorID("moses")
		farm    = sim.StructureID("james_farm")
	)
	start, end := 480, 1080
	now := 732 // 12:12 — the hour the live refund conversation ran
	published := time.Date(2026, 8, 6, 12, 12, 0, 0, time.UTC)

	moses := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Moses James",
		Role:              "farmer",
		State:             sim.StateIdle,
		Pos:               sim.TilePos{X: -90, Y: -126},
		WorkStructureID:   farm,
		InsideStructureID: farm,
		CurrentHuddleID:   "h1",
		Coins:             12,
		Needs:             map[sim.NeedKey]int{},
		Acquaintances:     map[string]sim.Acquaintance{"Constable Gideon Marsh": {}},
	}
	marsh := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Constable Gideon Marsh",
		Role:              "constable",
		State:             sim.StateIdle,
		Pos:               sim.TilePos{X: -90, Y: -126},
		InsideStructureID: farm,
		CurrentHuddleID:   "h1",
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		Coins:             9,
		Needs:             map[sim.NeedKey]int{},
		AttributeSlugs:    []string{sim.AttrConstable},
		Acquaintances:     map[string]sim.Acquaintance{"Moses James": {}},
	}

	// Eight single coins of rate, one a day, the last of them this morning. Spaced a
	// day apart so every one of them lands inside the one-week recall window and the
	// count the render states is the count the fixture describes.
	rates := make([]sim.CoinPayment, 0, 8)
	for i := 7; i >= 0; i-- {
		rates = append(rates, sim.CoinPayment{
			At:     published.Add(-time.Duration(i) * 24 * time.Hour),
			Amount: 1,
			Kind:   sim.CoinPaymentForDue,
		})
	}

	return &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		EstateRateFloor:  sim.DefaultEstateRateFloor,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			marshID: marsh, mosesID: moses,
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{marshID: {}, mosesID: {}}},
		},
		Structures: map[sim.StructureID]*sim.Structure{
			farm: plainStructure(farm, "James Farm"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(farm): {
				ID:           sim.VillageObjectID(farm),
				DisplayName:  "James Farm",
				OwnerActorID: mosesID,
				Tags:         []string{sim.TagBusiness},
			},
		},
		CoinRecord: map[sim.ActorID]map[sim.ActorID]*sim.CoinPairRecord{
			mosesID: {marshID: {Paid: rates}},
			marshID: {mosesID: {Received: rates}},
		},
		CoinRecordWindow: sim.DefaultCoinRecordWindow,
	}, mosesID, nil
}

// TestSettledRateReadsAsSettled pins the assertion behind the golden. A golden diff
// alone would let a wrong wording through as "intended", and the wording is the whole
// mechanism here — there is no tool call and no state change to check.
func TestSettledRateReadsAsSettled(t *testing.T) {
	got := renderScenario(perceptionScenario{
		name:  "keeper_with_a_week_of_settled_dues_on_record",
		build: keeperWithAWeekOfSettledDuesOnRecord,
	})
	// The coin record, saying what eight single coins one way actually were.
	const want = "You have paid Constable Gideon Marsh a coin 8 times, all of it the town's due — settled as it was handed over, and no goods owed back."
	if !strings.Contains(got, want) {
		t.Errorf("keeper's prompt is missing the settled reading.\nwant line: %s\n--- got ---\n%s", want, got)
	}
	// The keeper's side of the levy is the engine debit and his own ring, never a
	// section (LLM-655) — the constable's line rendered here would tell a farmer the
	// town pays HIS wage.
	if strings.Contains(got, "## Town rate") {
		t.Errorf("keeper's prompt carries a rate section:\n%s", got)
	}
	// The clause the due replaces. On a pure-due record it is a true sentence that
	// invites the false conclusion, so its ABSENCE is part of the fix rather than
	// incidental to it.
	if strings.Contains(got, "nothing has come back the other way") {
		t.Errorf("settled levies must not be described as money that never came back:\n%s", got)
	}
}

// The mixed case: one direction carrying dues AND ordinary purchases, the other
// carrying a plain purchase (code_review). This is the shape most likely to lose
// information, because the presence of a single due switches the WHOLE pair to the
// two-sentence form and suppresses the "nothing came back" tail for both
// directions.
//
// What the render must keep separable: the total flow, the due portion of it, and
// the fact that the peer paid in the other direction too. What it deliberately does
// not say is that nothing came back for the non-due remainder — the section is a
// record of coin, not a statement of what is owed, and the grievance channel is the
// relationship file. Naming a portion as a due while leaving the reader to infer a
// debt from the rest would recreate the defect at a smaller scale.
func TestMixedDueAndPurchaseRendersBothDirections(t *testing.T) {
	d := sim.CoinDealings{
		// Four payments out, five coins: three single coins of rate, one 2-coin buy.
		PaidCount: 4, PaidTotal: 5, PaidDueCount: 3, PaidDueTotal: 3,
		PaidGoodsCount: 1, PaidGoodsTotal: 2,
		// One purchase in, no due — the constable buying wheat off the farm.
		ReceivedCount: 1, ReceivedTotal: 4,
		ReceivedGoodsCount: 1, ReceivedGoodsTotal: 4,
	}
	got := coinDealingsSentence("Constable Gideon Marsh", d)
	for _, want := range []string{
		// The incoming direction carries no due, so it voices its own register
		// rather than inheriting the outgoing one's silence (LLM-612).
		"Constable Gideon Marsh has paid you 4 coins for goods.",
		// The outgoing direction is mixed and names BOTH portions. Reporting only
		// the due would leave the trade unaccounted for in the section built to
		// account for it.
		"You have paid Constable Gideon Marsh 5 coins across 4 payments, 2 coins of it for goods and 3 coins of it the town's due — settled as it was handed over, and no goods owed back.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("mixed sentence is missing a half.\nwant: %s\n got: %s", want, got)
		}
	}
	// "paid back" would cast the levies as repayment of a debt to the collector.
	if strings.Contains(got, "paid back") {
		t.Errorf("a direction carrying a due is described as repayment: %s", got)
	}
}

// The clause boundaries, including the singular partial the review flagged. The
// difference between branches is one phrase in a line a weak model reads every
// tick, so each is pinned rather than left to the two golden fixtures.
//
// Driven through coinDirectionClause, the production entry point, rather than the
// portion helpers — the punctuation and the closing are assembled there, and a test
// that stopped short of it would leave the comma unpinned (code_review, LLM-612).
func TestCoinDirectionClauseBoundaries(t *testing.T) {
	const closing = " — settled as it was handed over, and no goods owed back"
	cases := []struct {
		name                                              string
		dueCount, dueTotal, goodsCount, goodsTotal, count int
		want                                              string
	}{
		{"nothing the engine can name", 0, 0, 0, 0, 5, ""},

		// Due only — the LLM-607 boundaries, unchanged.
		{"a single payment, and it was the due", 1, 1, 0, 0, 1, ", the town's due" + closing},
		{"every payment was a due", 8, 8, 0, 0, 8, ", all of it the town's due" + closing},
		{"one due coin among five payments", 1, 1, 0, 0, 5, ", 1 coin of it the town's due" + closing},
		{"two due coins among five payments", 1, 2, 0, 0, 5, ", 2 coins of it the town's due" + closing},
		// Defensive: a dueCount past count cannot arise from tallyCoinPayments (the
		// due subset is counted from the same loop), but the branch must not fall
		// through to a partial phrase naming more coin than the direction holds.
		{"more dues than payments", 6, 6, 0, 0, 5, ", all of it the town's due" + closing},

		// Goods only. The whole-direction case is compact — no apportioning comma,
		// because there is nothing to apportion against and it is most of the
		// village.
		{"a single payment, and it bought goods", 0, 0, 1, 3, 1, " for goods"},
		{"every payment bought goods", 0, 0, 24, 168, 24, " for goods"},
		{"one coin of five payments bought goods", 0, 0, 1, 1, 5, ", 1 coin of it for goods"},
		{"seven coins of five payments bought goods", 0, 0, 2, 7, 5, ", 7 coins of it for goods"},
		{"more goods than payments", 0, 0, 6, 9, 5, " for goods"},

		// BOTH — a keeper who pays the constable his rate and also buys off him.
		// Reachable: the constraint is that no PAYMENT carries two kinds, not that
		// no direction does. Goods first; the due closing is terminal.
		{"a rate and a week of buying", 1, 1, 4, 30, 5, ", 30 coins of it for goods and 1 coin of it the town's due" + closing},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := coinDirectionClause(coinDirection{
				count:      tc.count,
				dueCount:   tc.dueCount,
				dueTotal:   tc.dueTotal,
				goodsCount: tc.goodsCount,
				goodsTotal: tc.goodsTotal,
			})
			if got != tc.want {
				t.Errorf("coinDirectionClause(due %d/%d, goods %d/%d, count %d) = %q, want %q",
					tc.dueCount, tc.dueTotal, tc.goodsCount, tc.goodsTotal, tc.count, got, tc.want)
			}
		})
	}
}

// A direction holding both a levy and a week of trade must account for BOTH.
//
// Naming only the due leaves the bulk of an ordinary trading relationship
// unaccounted for in the one section built to account for it — this ticket's own
// defect at a smaller scale (code_review). Stated as its own test rather than left
// to the table above because the property is what matters, not the phrasing: both
// figures must survive whatever wording a later edit chooses.
func TestMixedDirectionAccountsForBothPortions(t *testing.T) {
	got := coinDealingsSentence("Constable Gideon Marsh", sim.CoinDealings{
		PaidCount: 5, PaidTotal: 31,
		PaidDueCount: 1, PaidDueTotal: 1,
		PaidGoodsCount: 4, PaidGoodsTotal: 30,
	})
	for _, want := range []string{"30 coins of it for goods", "1 coin of it the town's due"} {
		if !strings.Contains(got, want) {
			t.Errorf("mixed direction dropped %q:\n%s", want, got)
		}
	}
	// The tail is suppressed by the goods, as it already was by the due.
	if strings.Contains(got, "nothing has come back") {
		t.Errorf("a direction that bought goods must not also deny that anything came back:\n%s", got)
	}
}

// TestGoldensNeverTellAKeeperASettledRateIsOwedBack is the cross-scenario invariant.
//
// The property: in no situation may a scene describe coin that discharged a due as
// coin that went out and never returned. That pairing is what a reader turns into a
// debt, and a debt against a constable is a refund — real coin moving back out of
// the levy, which is how the town collected nine coins in nine days and kept one.
//
// Runs over the whole matrix rather than the one scenario above, because the failure
// is a rendering that can appear in any scene where a due sits on the record. Any
// future edit that reintroduces the "nothing came back" tail beside a due — or that
// drops the due clause and leaves the tail — trips this for every affected fixture.
func TestGoldensNeverTellAKeeperASettledRateIsOwedBack(t *testing.T) {
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			snap, actorID, warrants := sc.build()
			if !scenarioHoldsADue(snap, actorID) {
				return
			}
			out := combinedPrompt(Render(Build(snap, actorID, warrants), DefaultRenderConfig()))
			for _, banned := range []string{
				"nothing has come back the other way",
				"nothing has gone back the other way",
			} {
				if strings.Contains(out, banned) {
					t.Errorf("a due is on this pair's record, yet the scene says %q:\n%s", banned, out)
				}
			}
		})
	}
}

// scenarioHoldsADue reports whether the subject has a due on record with anyone —
// the condition under which the invariant above applies. Reads the fixture's own
// CoinRecord rather than the rendered text, so the check cannot be satisfied by the
// very wording it is policing.
func scenarioHoldsADue(snap *sim.Snapshot, actorID sim.ActorID) bool {
	return scenarioHoldsKind(snap, actorID, sim.CoinPaymentForDue)
}

// scenarioHoldsKind is the shared predicate behind both coin-record invariants.
func scenarioHoldsKind(snap *sim.Snapshot, actorID sim.ActorID, kind sim.CoinPaymentKind) bool {
	if snap == nil {
		return false
	}
	for _, rec := range snap.CoinRecord[actorID] {
		if rec == nil {
			continue
		}
		for _, trail := range [][]sim.CoinPayment{rec.Paid, rec.Received} {
			for _, p := range trail {
				if p.Kind == kind {
					return true
				}
			}
		}
	}
	return false
}
