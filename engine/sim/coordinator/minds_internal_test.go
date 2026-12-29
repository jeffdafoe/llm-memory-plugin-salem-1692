package coordinator

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// LLM-1549: the calls for the mind of a villager who is away, and how long his home takes.
func TestCountMind(t *testing.T) {
	h := newHub(defaultLimits)
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	h.diary.now = func() time.Time { return now }
	home, host := &village{VillageRow: VillageRow{Name: "Salem"}}, &village{VillageRow: VillageRow{Name: "Beverly"}}
	r := &road{a: home, b: host}
	says := func(from *village, kind, id string, after time.Duration) {
		now = now.Add(after)
		h.countMind(r, from, h.remember(r, from, wire.Send{Kind: kind, ID: id}, 1))
	}
	says(host, wire.MindCall, "1", 0)
	says(host, wire.MindCall, "2", time.Second)
	says(home, wire.MindAnswer, "2", 3*time.Second)
	says(home, wire.MindAnswer, "1", time.Second) // 5 s after its call
	says(home, wire.MindAnswer, "1", time.Second) // a second time
	says(home, wire.MindAnswer, "3", 0)           // to nothing
	says(host, wire.MindAnswer, "2", 0)           // from the village that asked
	says(host, wire.MindResults, "4", 0)
	says(home, wire.MindAnswer, "4", 0) // results have no answer
	says(host, wire.MindCall, "5", 0)
	says(home, wire.MindAnswer, "5", 2*time.Minute) // nobody waits so long

	n := h.diary.of(dayOf(now), "Salem", "")
	if n[numMindCalls] != 3 || n[numMindAnswers] != 2 || n[numMindMs] != 8000 || n[numMostMindMs] != 5000 {
		t.Errorf("Salem: %v", n)
	}
	if n := h.diary.of(dayOf(now), "Beverly", ""); len(n) != 0 {
		t.Errorf("Beverly: %v", n)
	}
}
