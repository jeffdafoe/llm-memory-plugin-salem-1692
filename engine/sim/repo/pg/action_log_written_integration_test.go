package pg

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// Whoever reads the table after Written finds every row that was appended before (LLM-1697),
// also behind a row that the database refuses.
func TestActionLogRepo_Integration_Written(t *testing.T) {
	f := newFixture(t)
	r := NewActionLogRepo(f.Pool)
	const rows = 200
	add := func(id sim.ActorID) {
		_ = r.Append(t.Context(), sim.DurableActionLogRow{ActorID: id, OccurredAt: time.Now().UTC(), ActionType: sim.ActionTypeSpoke, SpeakerName: "Tobias Hewes", Source: "agent"})
	}
	add("44444444-4444-4444-8444-444444444444") // nobody
	for range rows {
		add("")
	}
	short, end := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer end()
	if err := r.Written(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("without a writer: %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); r.Run(ctx) }()
	if err := r.Written(t.Context()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.Pool.QueryRow(t.Context(), `SELECT count(*) FROM agent_action_log`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != rows {
		t.Errorf("the table has %d rows, want %d", n, rows)
	}
	stop()
	<-done
}
