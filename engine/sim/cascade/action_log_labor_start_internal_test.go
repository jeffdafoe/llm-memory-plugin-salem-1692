package cascade

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestAddLaborStart — LLM-1352: the row of a job agreed for the morning says so, and a job
// for now keeps the row it always had.
func TestAddLaborStart(t *testing.T) {
	w := &sim.World{}
	evening := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	later, now := map[string]any{}, map[string]any{}
	addLaborStart(w, later, evening.Add(13*time.Hour), evening)
	addLaborStart(w, now, time.Time{}, evening)
	if later["starts"] != "tomorrow at 9 in the morning" {
		t.Errorf("starts = %v, want tomorrow at 9 in the morning", later["starts"])
	}
	if len(now) != 0 {
		t.Errorf("a job for now adds %v", now)
	}
}
