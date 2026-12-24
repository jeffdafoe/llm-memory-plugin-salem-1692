package court

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/cascade"
)

// render_test.go — LLM-1097. The rows a lapsed order leaves behind reach the
// magistrate as lines: the seller's `refunded` row (no text of its own, so it
// needs its own case) and each party's `order_lapsed` row (rendered from its
// text).

func TestRenderEvent_Refunded(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload map[string]any
		want    string
	}{
		{
			name: "with the item",
			// Decoded from jsonb, so numbers arrive as float64.
			payload: map[string]any{"recipient": "Mary Ellis", "recipient_actor_id": "mary", "amount": float64(6), "order_id": float64(12), "item": "shovel"},
			want:    "Ezekiel Crane gave back 6 coins to Mary Ellis for the lapsed order of shovel",
		},
		{
			name:    "one coin, no item",
			payload: map[string]any{"recipient": "Mary Ellis", "amount": float64(1)},
			want:    "Ezekiel Crane gave back 1 coin to Mary Ellis for a lapsed order",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeRefunded, Speaker: "Ezekiel Crane", Payload: tc.payload}, nil)
			if got != tc.want {
				t.Fatalf("renderEvent(refunded) = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRenderEvents_LapsedOrderLines(t *testing.T) {
	at := time.Date(2026, 11, 30, 15, 4, 0, 0, time.UTC)
	text := "Mary Ellis's order for 1 shovel ran out of time before you handed it over, so the 6 coins they paid went back to them out of your purse."
	lines := renderEvents([]sim.SimDayEvent{
		{At: at, Kind: sim.ActionTypeOrderLapsed, Speaker: "Ezekiel Crane", Source: "engine", Payload: map[string]any{"counterparty": "Mary Ellis", "text": text}},
		{At: at, Kind: sim.ActionTypeRefunded, Speaker: "Ezekiel Crane", Source: "engine", Payload: map[string]any{"recipient": "Mary Ellis", "amount": float64(6), "item": "shovel"}},
	}, time.UTC, nil)
	want := []string{
		// An older row without role: the engine-record fallback (LLM-1101).
		"Nov 30, 3:04 PM — From Ezekiel Crane's record: " + text,
		"Nov 30, 3:04 PM — Ezekiel Crane gave back 6 coins to Mary Ellis for the lapsed order of shovel",
	}
	if len(lines) != len(want) {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}
}

// LLM-1101. The engine writes order_lapsed, booking_lapsed and labor_unpaid rows
// with a second-person `text` for the villager's own memory. In the court record
// they render as third-person lines from the payload, so "you" never stands for
// someone the magistrate cannot see. The lines state what the record holds (how
// many coins went back), not why. The two parties' rows of one lapse or one
// unpaid job render to the same line and show once.

func TestRenderEvent_OrderLapsedThirdPerson(t *testing.T) {
	base := func(extra map[string]any) map[string]any {
		p := map[string]any{"order_id": float64(12), "item": "shovel", "qty": float64(1), "lot": "1 shovel",
			"amount": float64(6), "refunded": float64(6), "deposit": false, "forfeited": false,
			"text": "second-person text the court must not show"}
		for k, v := range extra {
			p[k] = v
		}
		return p
	}
	noLot := base(map[string]any{"role": "buyer", "counterparty": ""})
	delete(noLot, "lot")
	for _, tc := range []struct {
		name    string
		speaker string
		payload map[string]any
		want    string
	}{
		{
			name: "seller's row, full refund", speaker: "Ezekiel Crane",
			payload: base(map[string]any{"role": "seller", "counterparty": "Mary Ellis"}),
			want:    "Mary Ellis's order of 1 shovel from Ezekiel Crane ran out of time before it was handed over, and the 6 coins paid went back to Mary Ellis",
		},
		{
			name: "buyer's row, same lapse, same line", speaker: "Mary Ellis",
			payload: base(map[string]any{"role": "buyer", "counterparty": "Ezekiel Crane"}),
			want:    "Mary Ellis's order of 1 shovel from Ezekiel Crane ran out of time before it was handed over, and the 6 coins paid went back to Mary Ellis",
		},
		{
			name: "deposit, part refunded", speaker: "Ezekiel Crane",
			payload: base(map[string]any{"role": "seller", "counterparty": "Mary Ellis", "deposit": true, "amount": float64(5), "refunded": float64(2), "lot": "5 shovels"}),
			want:    "Mary Ellis's order of 5 shovels from Ezekiel Crane ran out of time before it was handed over. Only 2 coins of the 5-coin deposit went back to Mary Ellis",
		},
		{
			name: "nothing refunded", speaker: "Ezekiel Crane",
			payload: base(map[string]any{"role": "seller", "counterparty": "Mary Ellis", "amount": float64(3), "refunded": float64(0)}),
			want:    "Mary Ellis's order of 1 shovel from Ezekiel Crane ran out of time before it was handed over. None of the 3 coins paid went back to Mary Ellis",
		},
		{
			// A forfeit: the seller held the goods at expiry and the buyer had
			// not collected them (settleExpiredOrder). No more than that.
			name: "deposit forfeited", speaker: "Mary Ellis",
			payload: base(map[string]any{"role": "buyer", "counterparty": "Ezekiel Crane", "deposit": true, "forfeited": true, "amount": float64(3)}),
			want:    "The 1 shovel Mary Ellis ordered from Ezekiel Crane was not collected before the order expired, so Ezekiel Crane kept the 3-coin deposit",
		},
		{
			name: "the seller gone, no lot key", speaker: "Mary Ellis",
			payload: noLot,
			want:    "Mary Ellis's order of 1 shovel from the seller ran out of time before it was handed over, and the 6 coins paid went back to Mary Ellis",
		},
		{
			name: "an older row without role: the engine-record fallback", speaker: "Ezekiel Crane",
			payload: map[string]any{"counterparty": "Mary Ellis", "text": "Mary Ellis's order for 1 shovel ran out of time before you handed it over."},
			want:    "From Ezekiel Crane's record: Mary Ellis's order for 1 shovel ran out of time before you handed it over.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeOrderLapsed, Speaker: tc.speaker, Payload: tc.payload, Source: "engine"}, nil)
			if got != tc.want {
				t.Fatalf("renderEvent(order_lapsed) =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

// A wright's service order that closed undone (LLM-1092): the lot is the
// business the work was for, never forfeit, and the work either ran out of time
// or was no longer needed.
func TestRenderEvent_ServiceOrderLapsedThirdPerson(t *testing.T) {
	base := func(extra map[string]any) map[string]any {
		p := map[string]any{"order_id": float64(30), "item": "equipment_service", "qty": float64(1), "lot": "the Blacksmith",
			"amount": float64(4), "refunded": float64(4), "deposit": true, "forfeited": false, "service": true, "not_needed": false}
		for k, v := range extra {
			p[k] = v
		}
		return p
	}
	for _, tc := range []struct {
		name    string
		speaker string
		payload map[string]any
		want    string
	}{
		{
			name: "the wright's row, ran out of time", speaker: "Lewis Walker",
			payload: base(map[string]any{"role": "seller", "counterparty": "Ezekiel Crane"}),
			want:    "Lewis Walker did not do the work Ezekiel Crane paid for on the Blacksmith in time, and the 4-coin deposit went back to Ezekiel Crane",
		},
		{
			name: "the owner's row, same line", speaker: "Ezekiel Crane",
			payload: base(map[string]any{"role": "buyer", "counterparty": "Lewis Walker"}),
			want:    "Lewis Walker did not do the work Ezekiel Crane paid for on the Blacksmith in time, and the 4-coin deposit went back to Ezekiel Crane",
		},
		{
			name: "no longer needed, paid in full, part refunded", speaker: "Lewis Walker",
			payload: base(map[string]any{"role": "seller", "counterparty": "Ezekiel Crane", "not_needed": true, "deposit": false, "amount": float64(16), "refunded": float64(10)}),
			want:    "The work Ezekiel Crane paid Lewis Walker for on the Blacksmith was no longer needed. Only 10 coins of the 16 coins paid went back to Ezekiel Crane",
		},
		{
			name: "no business named, the wright gone", speaker: "Ezekiel Crane",
			payload: base(map[string]any{"role": "buyer", "counterparty": "", "lot": ""}),
			want:    "The wright did not do the work Ezekiel Crane paid for on the business in time, and the 4-coin deposit went back to Ezekiel Crane",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeOrderLapsed, Speaker: tc.speaker, Payload: tc.payload, Source: "engine"}, nil)
			if got != tc.want {
				t.Fatalf("renderEvent(service order_lapsed) =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

func TestRenderEvent_BookingLapsedThirdPerson(t *testing.T) {
	for _, tc := range []struct {
		name    string
		speaker string
		payload map[string]any
		want    string
	}{
		{
			name: "keeper's row, full refund, one night", speaker: "Hannah Brown",
			payload: map[string]any{"role": "keeper", "counterparty": "Elias Drum", "inn": "the Blue Anchor", "nights": float64(1),
				"amount": float64(4), "refunded": float64(4), "deposit": false, "forfeited": false},
			want: "The room Elias Drum booked with Hannah Brown at the Blue Anchor for 1 night was never taken up, and the 4 coins paid went back to Elias Drum",
		},
		{
			// A booking lapse is nobody's fault on the record (either side may be
			// why the room was not taken up), so the forfeit names no one at fault.
			name: "guest's row, deposit forfeited, several nights", speaker: "Elias Drum",
			payload: map[string]any{"role": "guest", "counterparty": "Hannah Brown", "inn": "the Blue Anchor", "nights": float64(3),
				"amount": float64(5), "refunded": float64(0), "deposit": true, "forfeited": true},
			want: "The room Elias Drum booked with Hannah Brown at the Blue Anchor for 3 nights was never taken up, so Hannah Brown kept the 5-coin deposit",
		},
		{
			name: "part refunded, no inn, nights unknown", speaker: "Hannah Brown",
			payload: map[string]any{"role": "keeper", "counterparty": "Elias Drum",
				"amount": float64(4), "refunded": float64(1), "deposit": false, "forfeited": false},
			want: "The room Elias Drum booked with Hannah Brown was never taken up. Only 1 coin of the 4 coins paid went back to Elias Drum",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeBookingLapsed, Speaker: tc.speaker, Payload: tc.payload, Source: "engine"}, nil)
			if got != tc.want {
				t.Fatalf("renderEvent(booking_lapsed) =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

func TestRenderEvent_LaborUnpaidThirdPerson(t *testing.T) {
	goods := []any{map[string]any{"item": "porridge", "qty": float64(2)}}
	for _, tc := range []struct {
		name    string
		speaker string
		payload map[string]any
		want    string
	}{
		{
			name: "worker's row, coins and goods", speaker: "Hannah Brown",
			payload: map[string]any{"labor_id": float64(7), "role": "worker", "counterparty": "Bob Hale", "amount": float64(4), "reward_items": goods},
			want:    "Hannah Brown finished the work for Bob Hale, but Bob Hale could not pay the agreed wage of 2 porridge and 4 coins",
		},
		{
			name: "employer's row, same job, same line", speaker: "Bob Hale",
			payload: map[string]any{"labor_id": float64(7), "role": "employer", "counterparty": "Hannah Brown", "amount": float64(4), "reward_items": goods},
			want:    "Hannah Brown finished the work for Bob Hale, but Bob Hale could not pay the agreed wage of 2 porridge and 4 coins",
		},
		{
			name: "goods only", speaker: "Hannah Brown",
			payload: map[string]any{"labor_id": float64(9), "role": "worker", "counterparty": "Bob Hale", "amount": float64(0), "reward_items": goods},
			want:    "Hannah Brown finished the work for Bob Hale, but Bob Hale could not pay the agreed wage of 2 porridge",
		},
		{
			name: "coins only, the employer gone", speaker: "Hannah Brown",
			payload: map[string]any{"labor_id": float64(8), "role": "worker", "counterparty": "", "amount": float64(1)},
			want:    "Hannah Brown finished the work, but the employer had left, and the agreed wage of 1 coin went unpaid",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeLaborUnpaid, Speaker: tc.speaker, Payload: tc.payload, Source: "engine"}, nil)
			if got != tc.want {
				t.Fatalf("renderEvent(labor_unpaid) =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

// Every other row that has only a `text`: an engine row reads as that villager's
// record, an agent or player row as before.
func TestRenderEvent_TextFallbackBySource(t *testing.T) {
	settled := "Mary Ellis paid you 4 coins."
	if got, want := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeSettled, Speaker: "Ezekiel Crane", Source: "engine", Payload: map[string]any{"text": settled}}, nil),
		"From Ezekiel Crane's record: "+settled; got != want {
		t.Fatalf("engine row = %q, want %q", got, want)
	}
	if got, want := renderEvent(sim.SimDayEvent{Kind: "some_agent_kind", Speaker: "Ezekiel Crane", Source: "agent", Payload: map[string]any{"text": "a line"}}, nil),
		"Ezekiel Crane: a line"; got != want {
		t.Fatalf("agent row = %q, want %q", got, want)
	}
}

// A note read at the door carries the note's words in `text`, written by
// someone else: it reads as a note, not as the reader speaking.
func TestRenderEvent_ReadNote(t *testing.T) {
	got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeReadNote, Speaker: "Hannah Brown", Source: "engine",
		Payload: map[string]any{"from": "Bob Hale", "text": "I owe you nothing"}}, nil)
	if want := `Hannah Brown read a note from Bob Hale: "I owe you nothing"`; got != want {
		t.Fatalf("renderEvent(read_note) = %q, want %q", got, want)
	}
}

// The two parties' rows of one lapse, or of one unpaid job, render to the same
// third-person line, and the record shows it once. The seller's `refunded` row
// for an order whose lapse line already says what went back is not shown again.
func TestRenderEvents_OneLineForBothPartiesRows(t *testing.T) {
	at := time.Date(2026, 11, 30, 15, 4, 0, 0, time.UTC)
	lapse := func(id int, role, cp string) map[string]any {
		return map[string]any{"order_id": float64(id), "role": role, "counterparty": cp, "lot": "1 shovel", "amount": float64(6), "refunded": float64(6)}
	}
	refund := func(id int) map[string]any {
		return map[string]any{"order_id": float64(id), "recipient": "Mary Ellis", "amount": float64(6), "item": "shovel"}
	}
	legacy := map[string]any{"order_id": float64(14), "counterparty": "Mary Ellis", "text": "an older line, before role"}
	room := func(role, cp string) map[string]any {
		return map[string]any{"order_id": float64(20), "role": role, "counterparty": cp, "nights": float64(1), "amount": float64(4), "refunded": float64(4)}
	}
	ev := func(kind sim.ActionType, speaker string, p map[string]any) sim.SimDayEvent {
		return sim.SimDayEvent{At: at, Kind: kind, Speaker: speaker, Source: "engine", Payload: p}
	}
	lines := renderEvents([]sim.SimDayEvent{
		// Order 12: the refund, then both parties' lapse rows.
		ev(sim.ActionTypeRefunded, "Ezekiel Crane", refund(12)),
		ev(sim.ActionTypeOrderLapsed, "Ezekiel Crane", lapse(12, "seller", "Mary Ellis")),
		ev(sim.ActionTypeOrderLapsed, "Mary Ellis", lapse(12, "buyer", "Ezekiel Crane")),
		// Order 13, the same words: its own line.
		ev(sim.ActionTypeOrderLapsed, "Ezekiel Crane", lapse(13, "seller", "Mary Ellis")),
		// Order 14: structured, an older row without role, structured again.
		ev(sim.ActionTypeOrderLapsed, "Ezekiel Crane", lapse(14, "seller", "Mary Ellis")),
		ev(sim.ActionTypeOrderLapsed, "Mary Ellis", legacy),
		ev(sim.ActionTypeOrderLapsed, "Mary Ellis", lapse(14, "buyer", "Ezekiel Crane")),
		// A refund with no lapse line in the read keeps its own line.
		ev(sim.ActionTypeRefunded, "Ezekiel Crane", refund(99)),
		// A booking: keeper and guest rows.
		ev(sim.ActionTypeBookingLapsed, "Hannah Brown", room("keeper", "Mary Ellis")),
		ev(sim.ActionTypeBookingLapsed, "Mary Ellis", room("guest", "Hannah Brown")),
		// An unpaid job: worker and employer rows.
		ev(sim.ActionTypeLaborUnpaid, "Mary Ellis", map[string]any{"labor_id": float64(7), "role": "worker", "counterparty": "Ezekiel Crane", "amount": float64(4)}),
		ev(sim.ActionTypeLaborUnpaid, "Ezekiel Crane", map[string]any{"labor_id": float64(7), "role": "employer", "counterparty": "Mary Ellis", "amount": float64(4)}),
	}, time.UTC, nil)
	stamp := "Nov 30, 3:04 PM — "
	shovel := stamp + "Mary Ellis's order of 1 shovel from Ezekiel Crane ran out of time before it was handed over, and the 6 coins paid went back to Mary Ellis"
	want := []string{
		shovel, // order 12
		shovel, // order 13
		shovel, // order 14
		stamp + "From Mary Ellis's record: an older line, before role",
		stamp + "Ezekiel Crane gave back 6 coins to Mary Ellis for the lapsed order of shovel", // order 99
		stamp + "The room Mary Ellis booked with Hannah Brown for 1 night was never taken up, and the 4 coins paid went back to Mary Ellis",
		stamp + "Mary Ellis finished the work for Ezekiel Crane, but Ezekiel Crane could not pay the agreed wage of 4 coins",
	}
	if len(lines) != len(want) {
		t.Fatalf("lines =\n%q\nwant\n%q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}
}

// TestRenderEvents_LapsedWorkIsOneLine — LLM-1352: a promised job that never began has a
// row for each of the two, and the Magistrate reads one line that says who did not come.
func TestRenderEvents_LapsedWorkIsOneLine(t *testing.T) {
	at := time.Date(2026, 12, 17, 14, 30, 0, 0, time.UTC)
	row := func(who, role, other string) sim.SimDayEvent {
		return sim.SimDayEvent{Kind: sim.ActionTypeLaborLapsed, Speaker: who, At: at, Source: "engine", Payload: map[string]any{
			"labor_id": float64(39), "role": role, "counterparty": other, "outcome": "owner_absent", "why": "asleep",
			"place": "the General Store", "text": "the line written to " + who,
		}}
	}
	got := renderEvents([]sim.SimDayEvent{row("Lewis Walker", "worker", "Josiah Thorne"), row("Josiah Thorne", "employer", "Lewis Walker")}, time.UTC, nil)
	const want = "Lewis Walker had promised to work for Josiah Thorne at the General Store, but Josiah Thorne was not there when it was to begin, being asleep"
	if len(got) != 1 || !strings.HasSuffix(got[0], want) {
		t.Errorf("lines = %q, want one ending in %q", got, want)
	}
}

// An accepted gift is a paid row on the ledger that names nothing bought (LLM-1412).
// A barter names it, so it still reads as a payment.
func TestRenderEvent_GiftIsNotAPayment(t *testing.T) {
	row := func(what string) sim.SimDayEvent {
		return sim.SimDayEvent{Kind: sim.ActionTypePaid, Speaker: "Joseph Scott", Payload: map[string]any{
			"recipient": "Lewis Walker", "amount": float64(0), "for": what, "ledger_id": float64(77),
			"pay_items": []any{map[string]any{"item": "flour", "qty": float64(1)}},
		}}
	}
	goods := goodsList(row("").Payload["pay_items"], nil)
	if got, want := renderEvent(row(""), nil), "Joseph Scott gave Lewis Walker a gift: "+goods; got != want {
		t.Errorf("gift = %q, want %q", got, want)
	}
	if got, want := renderEvent(row("stew"), nil), `Joseph Scott paid Lewis Walker in goods: `+goods+` for 1 stew`; got != want {
		t.Errorf("barter = %q, want %q", got, want)
	}
}

// LLM-1429: he reads the goods in the words of the village. The rows have the keys.
func TestRenderEvent_GoodsInWords(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{
		"flour": {DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"},
		"stew":  {DisplayLabelSingular: "bowl of stew", DisplayLabelPlural: "bowls of stew"},
	}
	good := func(item string, qty int) map[string]any { return map[string]any{"item": item, "qty": float64(qty)} }
	with := func(p map[string]any, more ...any) map[string]any {
		for i := 0; i < len(more); i += 2 {
			p[more[i].(string)] = more[i+1]
		}
		return p
	}
	for _, tc := range []struct {
		kind    sim.ActionType
		payload map[string]any
		want    string
	}{
		{sim.ActionTypeDelivered, with(good("flour", 5), "recipient", "Hannah"), "Josiah handed over 5 sacks of flour to Hannah"},
		{sim.ActionTypeDelivered, with(good("flour", 1), "recipient", "Hannah"), "Josiah handed over 1 sack of flour to Hannah"},
		{sim.ActionTypeConsumed, good("stew", 2), "Josiah ate or used 2 bowls of stew"},
		{sim.ActionTypeGathered, with(good("horn_comb", 3), "source", "the Well"), "Josiah gathered 3 horn comb from the Well"}, // not in the catalog
		{sim.ActionTypeOffered, with(good("flour", 5), "seller", "Hannah", "amount", float64(4)), "Josiah offered Hannah 4 coins for 5 sacks of flour"},
		{sim.ActionTypeOffered, map[string]any{"seller": "Hannah", "amount": float64(9), "item": "", "qty": float64(0), "lines": []any{good("flour", 5), good("stew", 1)}},
			"Josiah offered Hannah 9 coins for 5 sacks of flour, 1 bowl of stew"},
		{sim.ActionTypeDeclined, map[string]any{"buyer": "Hannah", "item": "", "qty": float64(0), "lines": []any{good("flour", 5), good("stew", 1)}},
			"Josiah turned down Hannah's offer for 5 sacks of flour, 1 bowl of stew"},
		// What a sale was for is the engine's own text, in three kinds of row.
		{sim.ActionTypePaid, map[string]any{"recipient": "Hannah", "amount": float64(9), "for": "5x flour, stew", "ledger_id": float64(7)}, "Josiah paid Hannah 9 coins for 5 sacks of flour and 1 bowl of stew"},
		{sim.ActionTypePaid, map[string]any{"recipient": "Hannah", "amount": float64(9), "for": "flour", "order_balance": float64(7)}, "Josiah paid Hannah 9 more coins for 1 sack of flour, and the order was filled"},
		{sim.ActionTypePaid, map[string]any{"recipient": "Hannah", "amount": float64(9), "for": "25x flour", "carter_leg": "flour"}, "Josiah paid Hannah 9 coins for 25 sacks of flour"},
		{sim.ActionTypePaid, map[string]any{"recipient": "Hannah", "amount": float64(0), "for": "stew", "ledger_id": float64(7), "pay_items": []any{good("flour", 2)}}, "Josiah paid Hannah in goods: 2 sacks of flour for 1 bowl of stew"},
		// The payer's own words stay as they were said.
		{sim.ActionTypePaid, map[string]any{"recipient": "Hannah", "amount": float64(9), "for": "5x flour, as I said"}, `Josiah paid Hannah 9 coins — "5x flour, as I said"`},
	} {
		if got := renderEvent(sim.SimDayEvent{Kind: tc.kind, Speaker: "Josiah", Payload: tc.payload}, kinds); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// dealKinds is each kind of row that says what was paid, promised or asked, with the key
// that its writer puts the goods under (cascade/action_log.go, labor_settle.go).
var dealKinds = []struct {
	kind     sim.ActionType
	goodsKey string
	rest     map[string]any
}{
	{sim.ActionTypePaid, "pay_items", map[string]any{"recipient": "Hannah", "for": "5x flour", "ledger_id": float64(7), "consume_now": false}},
	{sim.ActionTypeOffered, "pay_items", map[string]any{"seller": "Hannah", "item": "flour", "qty": float64(5), "ledger_id": float64(7)}},
	{sim.ActionTypeCountered, "pay_items", map[string]any{"buyer": "Hannah", "item": "flour", "qty": float64(5), "ledger_id": float64(7), "original_amount": float64(3)}},
	{sim.ActionTypeHired, "reward_items", map[string]any{"worker": "Hannah", "labor_id": float64(3), "duration_min": float64(240)}},
	{sim.ActionTypeLabored, "reward_items", map[string]any{"employer": "Hannah", "labor_id": float64(3), "duration_min": float64(240)}},
	{sim.ActionTypeSolicitedWork, "reward_items", map[string]any{"employer": "Hannah", "labor_id": float64(3), "duration_min": float64(240)}},
	{sim.ActionTypeOfferedWork, "reward_items", map[string]any{"worker": "Hannah", "labor_id": float64(3), "duration_min": float64(240)}},
	{sim.ActionTypeLaborUnpaid, "reward_items", map[string]any{"counterparty": "Hannah", "role": "worker", "labor_id": float64(3), "text": "the line written to Josiah"}},
}

// dealLine is the line for a row of dealKinds[i] with amount coins and goods. A row for
// coins alone has no key for goods, as its writer leaves it out.
func dealLine(i, amount int, goods ...any) string {
	k := dealKinds[i]
	p := map[string]any{"amount": float64(amount)}
	for key, v := range k.rest {
		p[key] = v
	}
	if len(goods) > 0 {
		p[k.goodsKey] = goods
	}
	return renderEvent(sim.SimDayEvent{Kind: k.kind, Speaker: "Josiah", Source: "agent", Payload: p}, map[sim.ItemKind]*sim.ItemKindDef{
		"flour": {DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"},
		"milk":  {DisplayLabelSingular: "jug of milk", DisplayLabelPlural: "jugs of milk"},
		"nail":  {DisplayLabelSingular: "nail", DisplayLabelPlural: "nails"},
	})
}

// LLM-1432: a job or a trade for goods read "for 0 coins", and with coins beside them the
// goods were left out.
func TestRenderEvent_ADealNamesItsGoods(t *testing.T) {
	milk := map[string]any{"item": "milk", "qty": float64(1)}
	nails := map[string]any{"item": "nail", "qty": float64(6)}
	want := map[sim.ActionType]struct{ goods, several, both, coins, neither string }{
		sim.ActionTypePaid: {
			"Josiah paid Hannah in goods: 1 jug of milk for 5 sacks of flour",
			"Josiah paid Hannah in goods: 1 jug of milk, 6 nails for 5 sacks of flour",
			"Josiah paid Hannah 12 coins and 1 jug of milk for 5 sacks of flour",
			"Josiah paid Hannah 12 coins for 5 sacks of flour",
			"Josiah paid Hannah nothing for 5 sacks of flour",
		},
		sim.ActionTypeOffered: {
			"Josiah offered Hannah 1 jug of milk for 5 sacks of flour",
			"Josiah offered Hannah 1 jug of milk, 6 nails for 5 sacks of flour",
			"Josiah offered Hannah 1 jug of milk and 12 coins for 5 sacks of flour",
			"Josiah offered Hannah 12 coins for 5 sacks of flour",
			"Josiah made Hannah an offer for 5 sacks of flour; the record does not name the price",
		},
		sim.ActionTypeCountered: {
			"Josiah asked Hannah for 1 jug of milk in exchange for 5 sacks of flour",
			"Josiah asked Hannah for 1 jug of milk, 6 nails in exchange for 5 sacks of flour",
			"Josiah asked Hannah for 1 jug of milk and 12 coins in exchange for 5 sacks of flour",
			"Josiah asked Hannah 12 coins for 5 sacks of flour",
			"Josiah made Hannah a counteroffer for 5 sacks of flour; the record does not name the price",
		},
		sim.ActionTypeHired: {
			"Josiah hired Hannah for 1 jug of milk",
			"Josiah hired Hannah for 1 jug of milk, 6 nails",
			"Josiah hired Hannah for 1 jug of milk and 12 coins",
			"Josiah hired Hannah for 12 coins",
			"Josiah hired Hannah; the record does not name the pay",
		},
		sim.ActionTypeLabored: {
			"Josiah finished work for Hannah and was paid 1 jug of milk",
			"Josiah finished work for Hannah and was paid 1 jug of milk, 6 nails",
			"Josiah finished work for Hannah and was paid 1 jug of milk and 12 coins",
			"Josiah finished work for Hannah and was paid 12 coins",
			"Josiah finished work for Hannah; the record does not name the pay",
		},
		sim.ActionTypeSolicitedWork: {
			"Josiah asked Hannah for work, to be paid 1 jug of milk",
			"Josiah asked Hannah for work, to be paid 1 jug of milk, 6 nails",
			"Josiah asked Hannah for work, to be paid 1 jug of milk and 12 coins",
			"Josiah asked Hannah for work at 12 coins",
			"Josiah asked Hannah for work; the record does not name the pay",
		},
		sim.ActionTypeOfferedWork: {
			"Josiah offered Hannah a job for 1 jug of milk",
			"Josiah offered Hannah a job for 1 jug of milk, 6 nails",
			"Josiah offered Hannah a job for 1 jug of milk and 12 coins",
			"Josiah offered Hannah a job for 12 coins",
			"Josiah offered Hannah a job; the record does not name the pay",
		},
		sim.ActionTypeLaborUnpaid: {
			"Josiah finished the work for Hannah, but Hannah could not pay the agreed wage of 1 jug of milk",
			"Josiah finished the work for Hannah, but Hannah could not pay the agreed wage of 1 jug of milk, 6 nails",
			"Josiah finished the work for Hannah, but Hannah could not pay the agreed wage of 1 jug of milk and 12 coins",
			"Josiah finished the work for Hannah, but Hannah could not pay the agreed wage of 12 coins",
			"Josiah finished the work for Hannah, but Hannah could not pay the agreed wage",
		},
	}
	for i, k := range dealKinds {
		w := want[k.kind]
		for _, tc := range []struct{ name, got, want string }{
			{"goods", dealLine(i, 0, milk), w.goods},
			{"several goods", dealLine(i, 0, milk, nails), w.several},
			{"goods and coins", dealLine(i, 12, milk), w.both},
			{"coins", dealLine(i, 12), w.coins},
			{"neither", dealLine(i, 0), w.neither},
		} {
			if tc.got != tc.want {
				t.Errorf("%s, %s:\n got %q\nwant %q", k.kind, tc.name, tc.got, tc.want)
			}
		}
	}
}

// LLM-1432: whatever a line says, it names goods that are in the row, and never 0 coins
// beside them or in place of a price that the record does not have.
func TestRenderEvent_NoDealReadsZeroCoins(t *testing.T) {
	for i, k := range dealKinds {
		for _, amount := range []int{0, 1, 12} {
			withGoods := dealLine(i, amount, map[string]any{"item": "milk", "qty": float64(2)})
			if !strings.Contains(withGoods, "2 jugs of milk") {
				t.Errorf("%s with %d coins leaves out the goods: %q", k.kind, amount, withGoods)
			}
			for _, line := range []string{withGoods, dealLine(i, amount)} {
				if strings.Contains(line, " 0 coins") {
					t.Errorf("%s with %d coins reads %q", k.kind, amount, line)
				}
			}
		}
	}
}

// LLM-1432: a seller's counter, from the command through the row that the log writer makes
// to the line. A key that is renamed on one side only fails here.
func TestRenderEvent_ACounterAsItIsWritten(t *testing.T) {
	at := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	got := lineAsWritten(t, sim.ActionTypeCountered, sim.CounterPay("josiah", 7, 4, []sim.PayItemInput{{Item: "milk", Qty: 2}}, "", at))
	const want = "Josiah Thorne asked Lewis Walker for 2 jugs of milk and 4 coins in exchange for 5 sacks of flour, 1 cut of meat"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// LLM-1439: the same for a refusal, which names what was offered.
func TestRenderEvent_ARefusalAsItIsWritten(t *testing.T) {
	at := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	got := lineAsWritten(t, sim.ActionTypeDeclined, sim.DeclinePay("josiah", 7, "", at))
	const want = "Josiah Thorne turned down Lewis Walker's offer of 1 jug of milk and 9 coins for 5 sacks of flour, 1 cut of meat"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// lineAsWritten runs answer, Josiah's answer to Lewis's offer 7 (9 coins and a jug of milk
// for flour and meat), and gives the Magistrate's line for the row of kind that it writes.
func lineAsWritten(t *testing.T, kind sim.ActionType, answer sim.Command) string {
	t.Helper()
	w, ctx, _ := courtTestWorld(t)
	sink := &recordingSink{}
	kinds := map[sim.ItemKind]*sim.ItemKindDef{
		"flour": {Name: "flour", DisplayLabel: "Flour", DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"},
		"meat":  {Name: "meat", DisplayLabel: "Meat", DisplayLabelSingular: "cut of meat", DisplayLabelPlural: "cuts of meat"},
		"milk":  {Name: "milk", DisplayLabel: "Milk", DisplayLabelSingular: "jug of milk", DisplayLabelPlural: "jugs of milk"},
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		cascade.RegisterActionLog(ctx, world)
		world.SetActionLogSink(sink)
		world.ItemKinds = kinds
		world.PayLedger[7] = &sim.PayLedgerEntry{ID: 7, BuyerID: "lewis", SellerID: "josiah", State: sim.PayLedgerStatePending, Amount: 9,
			PayItems: []sim.ItemKindQty{{Kind: "milk", Qty: 1}},
			Lines:    []sim.QuoteLine{{ItemKind: "flour", Qty: 5}, {ItemKind: "meat", Qty: 1}}}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Send(answer); err != nil {
		t.Fatal(err)
	}
	// The sink is written off the world goroutine, so the row can come a moment later.
	var row sim.DurableActionLogRow
	for deadline := time.Now().Add(5 * time.Second); row.ActionType == "" && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		sink.mu.Lock()
		for _, r := range sink.rows {
			if r.ActionType == kind {
				row = r
			}
		}
		sink.mu.Unlock()
	}
	if row.ActionType == "" {
		t.Fatalf("the answer wrote no %s row", kind)
	}
	raw, err := json.Marshal(row.Payload)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	return renderEvent(sim.SimDayEvent{Kind: row.ActionType, Speaker: row.SpeakerName, Payload: payload}, kinds)
}

// LLM-1439: the terms that a judge needs beside the pay. A row without the term reads as it
// always did.
func TestRenderEvent_TheTermsOfADeal(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{
		"shovel": {DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels"},
		"milk":   {DisplayLabelSingular: "jug of milk", DisplayLabelPlural: "jugs of milk"},
	}
	for _, tc := range []struct {
		name    string
		kind    sim.ActionType
		payload string
		want    string
	}{
		{"a deposit", sim.ActionTypePaid, `{"recipient":"Hannah","amount":5,"price":20,"for":"4x shovel","ledger_id":7,"consume_now":false}`,
			"Josiah paid Hannah 5 of the 20 coins agreed for 4 shovels"},
		{"the rest of the price", sim.ActionTypePaid, `{"recipient":"Hannah","amount":15,"for":"4x shovel","order_balance":7}`,
			"Josiah paid Hannah 15 more coins for 4 shovels, and the order was filled"},
		{"one coin left to pay", sim.ActionTypePaid, `{"recipient":"Hannah","amount":1,"for":"4x shovel","order_balance":7}`,
			"Josiah paid Hannah 1 more coin for 4 shovels, and the order was filled"},
		{"paid in full", sim.ActionTypePaid, `{"recipient":"Hannah","amount":20,"for":"4x shovel","ledger_id":7,"consume_now":false}`,
			"Josiah paid Hannah 20 coins for 4 shovels"},

		{"hired for the morning", sim.ActionTypeHired, `{"worker":"Hannah","amount":6,"labor_id":3,"starts":"tomorrow at 9 in the morning"}`,
			"Josiah hired Hannah for 6 coins, to begin the next day at 9 in the morning"},
		{"hired for later today", sim.ActionTypeHired, `{"worker":"Hannah","amount":6,"labor_id":3,"starts":"today at 5 in the afternoon"}`,
			"Josiah hired Hannah for 6 coins, to begin the same day at 5 in the afternoon"},
		{"hired for a day by name", sim.ActionTypeHired, `{"worker":"Hannah","amount":0,"reward_items":[{"item":"milk","qty":1}],"labor_id":3,"starts":"on Friday at 9 in the morning"}`,
			"Josiah hired Hannah for 1 jug of milk, to begin on Friday at 9 in the morning"},
		{"hired, no pay on the row", sim.ActionTypeHired, `{"worker":"Hannah","amount":0,"labor_id":3,"starts":"tomorrow at 9 in the morning"}`,
			"Josiah hired Hannah, to begin the next day at 9 in the morning; the record does not name the pay"},
		{"asked for work, coins", sim.ActionTypeSolicitedWork, `{"employer":"Hannah","amount":6,"labor_id":3,"starts":"tomorrow at 9 in the morning"}`,
			"Josiah asked Hannah for work at 6 coins, to begin the next day at 9 in the morning"},
		{"asked for work, goods", sim.ActionTypeSolicitedWork, `{"employer":"Hannah","amount":0,"reward_items":[{"item":"milk","qty":1}],"labor_id":3,"starts":"tomorrow at 9 in the morning"}`,
			"Josiah asked Hannah for work, to be paid 1 jug of milk, to begin the next day at 9 in the morning"},
		{"offered a job", sim.ActionTypeOfferedWork, `{"worker":"Hannah","amount":6,"labor_id":3,"starts":"tomorrow at 9 in the morning"}`,
			"Josiah offered Hannah a job for 6 coins, to begin the next day at 9 in the morning"},

		{"refused coins", sim.ActionTypeDeclined, `{"buyer":"Hannah","item":"shovel","qty":4,"amount":9,"ledger_id":7,"pay_items":[]}`,
			"Josiah turned down Hannah's offer of 9 coins for 4 shovels"},
		{"refused goods", sim.ActionTypeDeclined, `{"buyer":"Hannah","item":"shovel","qty":4,"amount":0,"ledger_id":7,"pay_items":[{"item":"milk","qty":2}]}`,
			"Josiah turned down Hannah's offer of 2 jugs of milk for 4 shovels"},
		{"refused, goods unreadable", sim.ActionTypeDeclined, `{"buyer":"Hannah","item":"shovel","qty":4,"amount":9,"ledger_id":7,"pay_items":null}`,
			"Josiah turned down Hannah's offer for 4 shovels"},
		{"refused, on a row that cannot show goods", sim.ActionTypeDeclined, `{"buyer":"Hannah","item":"shovel","qty":4,"amount":9,"ledger_id":7}`,
			"Josiah turned down Hannah's offer for 4 shovels"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var p map[string]any
			if err := json.Unmarshal([]byte(tc.payload), &p); err != nil {
				t.Fatal(err)
			}
			if got := renderEvent(sim.SimDayEvent{Kind: tc.kind, Speaker: "Josiah", Payload: p}, kinds); got != tc.want {
				t.Errorf(" got %q\nwant %q", got, tc.want)
			}
		})
	}
}

// LLM-1439: the Magistrate and the villager he questions read the same terms from one row.
func TestRenderEvent_TheVillagerReadsTheSameTerms(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{"shovel": {DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels"}}
	at := time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)
	matter := &sim.CourtCase{FiledByID: "josiah", FiledByName: "Josiah", Parties: []sim.CourtParty{{ActorID: "josiah", Name: "Josiah"}}}
	names := map[sim.ActorID]string{"hannah": "Hannah", "josiah": "Josiah"}
	for _, tc := range []struct {
		kind          sim.ActionType
		payload, term string
	}{
		{sim.ActionTypePaid, `{"recipient":"Josiah","recipient_actor_id":"josiah","amount":5,"price":20,"for":"4x shovel","ledger_id":7,"consume_now":false}`, "5 of the 20 coins agreed for 4 shovels"},
		{sim.ActionTypePaid, `{"recipient":"Josiah","recipient_actor_id":"josiah","amount":15,"for":"4x shovel","order_balance":7}`, "15 more coins for 4 shovels, and the order was filled"},
		{sim.ActionTypeHired, `{"worker":"Josiah","amount":6,"labor_id":3,"starts":"tomorrow at 9 in the morning"}`, "for 6 coins, to begin the next day at 9 in the morning"},
	} {
		var p map[string]any
		if err := json.Unmarshal([]byte(tc.payload), &p); err != nil {
			t.Fatal(err)
		}
		if line := renderEvent(sim.SimDayEvent{Kind: tc.kind, Speaker: "Hannah", Payload: p}, kinds); !strings.Contains(line, tc.term) {
			t.Errorf("the Magistrate reads %q, want %q in it", line, tc.term)
		}
		own := sim.CourtDealingsFrom(matter, []sim.CourtRecordRow{{At: at, ActorID: "hannah", Kind: tc.kind, Payload: p}}, names, kinds, time.UTC, at)["hannah"]
		if len(own) != 1 || len(own[0].Lines) != 1 || !strings.Contains(own[0].Lines[0], tc.term) {
			t.Errorf("Hannah reads %v, want one line with %q", own, tc.term)
		}
	}
}

// LLM-1538: what a keeper made, and where her goods went. The payloads are as the database
// gives them back.
func TestRenderEvents_ABatchAndItsMaterials(t *testing.T) {
	kinds := map[sim.ItemKind]*sim.ItemKindDef{
		"porridge": {DisplayLabelSingular: "bowl of porridge", DisplayLabelPlural: "bowls of porridge"},
		"flour":    {DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"},
		"water":    {DisplayLabelSingular: "pail of water", DisplayLabelPlural: "pails of water"},
		"salt":     {DisplayLabelSingular: "sack of salt", DisplayLabelPlural: "sacks of salt"},
	}
	at := time.Date(2026, 12, 23, 6, 40, 0, 0, time.UTC)
	for _, c := range []struct{ payload, want string }{
		{`{"item":"porridge","qty":9,"inputs":[{"item":"flour","qty":2},{"item":"water","qty":5}],"boosters":[{"item":"salt","qty":1}],"bonus":[{"cause":"salt","qty":3}]}`,
			"Hannah Boggs made 9 bowls of porridge, and used 2 sacks of flour, 5 pails of water, and 1 sack of salt"},
		{`{"item":"porridge","qty":6,"inputs":[{"item":"flour","qty":1}]}`, "Hannah Boggs made 6 bowls of porridge, and used 1 sack of flour"},
		{`{"item":"water","qty":1,"inputs":[]}`, "Hannah Boggs made 1 pail of water"},
		// Begun before the record had the materials: it must not read as "used nothing".
		{`{"item":"porridge","qty":6}`, "Hannah Boggs made 6 bowls of porridge; the record does not name the materials"},
		{`{"item":"porridge","qty":9,"boosters":[{"item":"salt","qty":1}]}`,
			"Hannah Boggs made 9 bowls of porridge, and used 1 sack of salt; the record does not name the other materials"},
	} {
		e := sim.SimDayEvent{At: at, Kind: sim.ActionTypeProduced, Speaker: "Hannah Boggs", Source: "engine"}
		if err := json.Unmarshal([]byte(c.payload), &e.Payload); err != nil {
			t.Fatal(err)
		}
		got := renderEvents([]sim.SimDayEvent{e}, time.UTC, kinds)
		if want := "Dec 23, 6:40 AM — " + c.want; len(got) != 1 || got[0] != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
