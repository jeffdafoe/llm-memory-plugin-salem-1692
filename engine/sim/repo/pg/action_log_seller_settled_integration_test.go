package pg

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log_seller_settled_integration_test.go — LLM-1019, real pg. The seller
// of an ordinary sale now gets a `settled` row beside the buyer's `paid` row. The
// rows that read coin back out of the log must not change: the coin-record boot
// seed, the /settlements audit read and the magistrates' dealings query return
// the same result with the seller's rows in the log as without them.

func TestSellerSettledRows_LeaveCoinSeedSettlementsAndDealingsUnchanged(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	const (
		buyer  = "11111111-1111-1111-1111-111111111111"
		seller = "22222222-2222-2222-2222-222222222222"
	)
	seedActorForLog(t, ctx, f.Pool, buyer, "Alice")
	seedActorForLog(t, ctx, f.Pool, seller, "Smith")

	r := NewActionLogRepo(f.Pool)
	coins := NewCoinRecordsRepo(f.Pool)
	base := time.Now().UTC().Truncate(time.Microsecond)

	// The buyer's rows, in the shape cascade/action_log.go writes them: an
	// accepted pay-with-item and a bare pay.
	r.writeOne(sim.DurableActionLogRow{
		ActorID: sim.ActorID(buyer), OccurredAt: base.Add(-50 * time.Minute), ActionType: sim.ActionTypePaid,
		Payload: map[string]any{
			"recipient": "Smith", "recipient_actor_id": seller, "amount": 6, "for": "3x nail",
			"ledger_id": sim.LedgerID(41), "consume_now": false,
		},
		SpeakerName: "Alice", HuddleID: "hud-1", Source: "agent",
	})
	r.writeOne(sim.DurableActionLogRow{
		ActorID: sim.ActorID(buyer), OccurredAt: base.Add(-40 * time.Minute), ActionType: sim.ActionTypePaid,
		Payload:     map[string]any{"recipient": "Smith", "recipient_actor_id": seller, "amount": 3, "for": "the gate"},
		SpeakerName: "Alice", HuddleID: "hud-1", Source: "player",
	})

	since := base.Add(-2 * time.Hour)
	readAll := func() ([]sim.CoinPaymentRow, []sim.SettlementRow, []sim.SimDayEvent) {
		t.Helper()
		seed, err := coins.LoadPaymentsSince(ctx, since)
		if err != nil {
			t.Fatalf("LoadPaymentsSince: %v", err)
		}
		settlements, err := r.LoadSettlements(ctx, sim.SettlementFilter{}, 100)
		if err != nil {
			t.Fatalf("LoadSettlements: %v", err)
		}
		dealings, err := r.LoadDealingsBetween(ctx, sim.ActorID(buyer), sim.ActorID(seller), "Alice", "Smith", since, base, 100)
		if err != nil {
			t.Fatalf("LoadDealingsBetween: %v", err)
		}
		return seed, settlements, dealings
	}
	seedBefore, settlementsBefore, dealingsBefore := readAll()
	if len(seedBefore) != 2 || len(settlementsBefore) != 2 || len(dealingsBefore) != 2 {
		t.Fatalf("baseline seed=%d settlements=%d dealings=%d, want 2 each", len(seedBefore), len(settlementsBefore), len(dealingsBefore))
	}

	// The seller's rows, in the shape sim.RecordPassiveSettlement writes them.
	r.writeOne(sim.DurableActionLogRow{
		ActorID: sim.ActorID(seller), OccurredAt: base.Add(-50 * time.Minute), ActionType: sim.ActionTypeSettled,
		Payload: map[string]any{
			"settlement": "sale", "counterparty": "Alice", "counterparty_actor_id": buyer, "amount": 6,
			"text":      "Alice bought 3 nails from you for 6 coins.",
			"ledger_id": sim.LedgerID(41), "took_quote": true,
			"goods": []map[string]any{{"item": "nail", "qty": 3}},
		},
		SpeakerName: "Smith", Source: "engine",
	})
	r.writeOne(sim.DurableActionLogRow{
		ActorID: sim.ActorID(seller), OccurredAt: base.Add(-40 * time.Minute), ActionType: sim.ActionTypeSettled,
		Payload: map[string]any{
			"settlement": "payment", "counterparty": "Alice", "counterparty_actor_id": buyer, "amount": 3,
			"text": "Alice paid you 3 coins.", "for": "the gate",
		},
		SpeakerName: "Smith", Source: "engine",
	})
	var n int
	if err := f.Pool.QueryRow(ctx,
		`SELECT count(*) FROM agent_action_log WHERE action_type = 'settled' AND actor_id = $1`, seller,
	).Scan(&n); err != nil || n != 2 {
		t.Fatalf("seller settled rows in the log = %d (err %v), want 2", n, err)
	}

	seedAfter, settlementsAfter, dealingsAfter := readAll()
	if !reflect.DeepEqual(seedAfter, seedBefore) {
		t.Errorf("coin-record seed changed:\nbefore %+v\nafter  %+v", seedBefore, seedAfter)
	}
	if !reflect.DeepEqual(settlementsAfter, settlementsBefore) {
		t.Errorf("settlements changed:\nbefore %+v\nafter  %+v", settlementsBefore, settlementsAfter)
	}
	if !reflect.DeepEqual(dealingsAfter, dealingsBefore) {
		t.Errorf("dealings changed:\nbefore %+v\nafter  %+v", dealingsBefore, dealingsAfter)
	}

	// The seller's own day still carries both rows: that is the point of them.
	day, err := r.LoadDayEvents(ctx, sim.ActorID(seller), since, base)
	if err != nil {
		t.Fatalf("LoadDayEvents: %v", err)
	}
	own := 0
	for _, e := range day {
		if e.Kind == sim.ActionTypeSettled && e.Speaker == "Smith" {
			own++
		}
	}
	if own != 2 {
		t.Errorf("seller's day carries %d settled rows, want 2: %+v", own, day)
	}

	// The buyer shared hud-1 with the sale, and its day must not pick up the
	// seller's rows: they carry no huddle, and the cross-actor leg reads `spoke`
	// only.
	buyerDay, err := r.LoadDayEvents(ctx, sim.ActorID(buyer), since, base)
	if err != nil {
		t.Fatalf("LoadDayEvents buyer: %v", err)
	}
	for _, e := range buyerDay {
		if e.Kind == sim.ActionTypeSettled {
			t.Errorf("buyer's day carries the seller's settled row: %+v", e)
		}
	}
	if len(buyerDay) != 2 {
		t.Errorf("buyer's day = %+v, want its own two paid rows", buyerDay)
	}
}

// LLM-1419: the same for a gift. The receiver's `settled` row beside the giver's
// `paid` row changes nothing for the coin seed, /settlements and the court, and it is
// in the receiver's day.
func TestGiftSettledRow_LeavesCoinSeedSettlementsAndDealingsUnchanged(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	const (
		giver    = "11111111-1111-1111-1111-111111111111"
		receiver = "22222222-2222-2222-2222-222222222222"
	)
	seedActorForLog(t, ctx, f.Pool, giver, "Josiah Thorne")
	seedActorForLog(t, ctx, f.Pool, receiver, "Constance Scott")

	r := NewActionLogRepo(f.Pool)
	base := time.Now().UTC().Truncate(time.Microsecond)
	at, since := base.Add(-50*time.Minute), base.Add(-2*time.Hour)
	goods := []map[string]any{{"item": "cheese", "qty": 1}, {"item": "water", "qty": 1}}
	r.writeOne(sim.DurableActionLogRow{
		ActorID: giver, OccurredAt: at, ActionType: sim.ActionTypePaid,
		Payload: map[string]any{
			"recipient": "Constance Scott", "recipient_actor_id": receiver, "amount": 0, "for": "",
			"pay_items": goods, "ledger_id": sim.LedgerID(41), "consume_now": false,
		},
		SpeakerName: "Josiah Thorne", HuddleID: "hud-1", Source: "agent",
	})

	// What each reader of coin and trade gives. The court has two: what passed between
	// the two, and what each of them reads of their own dealings.
	readAll := func() []any {
		t.Helper()
		seed, err := NewCoinRecordsRepo(f.Pool).LoadPaymentsSince(ctx, since)
		if err != nil {
			t.Fatalf("LoadPaymentsSince: %v", err)
		}
		settlements, err := r.LoadSettlements(ctx, sim.SettlementFilter{}, 100)
		if err != nil {
			t.Fatalf("LoadSettlements: %v", err)
		}
		between, err := r.LoadDealingsBetween(ctx, giver, receiver, "Josiah Thorne", "Constance Scott", since, base, 100)
		if err != nil {
			t.Fatalf("LoadDealingsBetween: %v", err)
		}
		own, err := r.LoadDealings(ctx, []sim.ActorID{giver, receiver}, since, base)
		if err != nil {
			t.Fatalf("LoadDealings: %v", err)
		}
		if len(settlements) != 1 || len(between) != 1 || len(own) != 1 {
			t.Fatalf("settlements=%d between=%d own=%d, want the giver's row once in each", len(settlements), len(between), len(own))
		}
		return []any{seed, settlements, between, own}
	}
	before := readAll()

	const text = "Josiah Thorne gave you 1 wedge of cheese and 1 flask of water as a gift."
	r.writeOne(sim.DurableActionLogRow{
		ActorID: receiver, OccurredAt: at, ActionType: sim.ActionTypeSettled,
		Payload: map[string]any{
			"settlement": "gift", "counterparty": "Josiah Thorne", "counterparty_actor_id": giver, "amount": 0,
			"text": text, "ledger_id": sim.LedgerID(41), "goods": goods,
		},
		SpeakerName: "Constance Scott", Source: "engine",
	})
	if after := readAll(); !reflect.DeepEqual(after, before) {
		t.Errorf("a reader changed:\nbefore %+v\nafter  %+v", before, after)
	}

	// Each one's day has their own row of the gift and not the other's.
	for _, tc := range []struct {
		id   sim.ActorID
		kind sim.ActionType
	}{{giver, sim.ActionTypePaid}, {receiver, sim.ActionTypeSettled}} {
		day, err := r.LoadDayEvents(ctx, tc.id, since, base)
		if err != nil {
			t.Fatalf("LoadDayEvents: %v", err)
		}
		if len(day) != 1 || day[0].Kind != tc.kind {
			t.Errorf("day of %s = %+v, want one %s row", tc.id, day, tc.kind)
		}
	}
}
