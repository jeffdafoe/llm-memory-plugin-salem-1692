package court

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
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
			got := renderEvent(sim.SimDayEvent{Kind: sim.ActionTypeRefunded, Speaker: "Ezekiel Crane", Payload: tc.payload})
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
		{At: at, Kind: sim.ActionTypeOrderLapsed, Speaker: "Ezekiel Crane", Payload: map[string]any{"counterparty": "Mary Ellis", "text": text}},
		{At: at, Kind: sim.ActionTypeRefunded, Speaker: "Ezekiel Crane", Payload: map[string]any{"recipient": "Mary Ellis", "amount": float64(6), "item": "shovel"}},
	}, time.UTC)
	want := []string{
		"Nov 30, 3:04 PM — Ezekiel Crane: " + text,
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
