package coordinator

import (
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// minds.go — LLM-1549: how often the villagers who are away think, and how long their homes
// take for it. Both are numbers of the home village.

// mindCallLasts is how long after a call an answer is still counted. The host does not wait
// longer (handlers.mindWait).
const mindCallLasts = 90 * time.Second

// countMind looks at a message that was taken. An answer has the id of its call, which is in
// the list of the road. A call that fell out of that list, or that was answered already, does
// not count.
func (h *hub) countMind(r *road, from *village, m *messageRecord) {
	switch m.Kind {
	case wire.MindCall:
		h.diary.count(r.other(from), numMindCalls, 1)
	case wire.MindAnswer:
		for _, call := range slices.Backward(r.last) {
			if call.Kind != wire.MindCall || call.ID != m.ID || call.From != r.other(from).Name {
				continue
			}
			took := m.At.Sub(call.At)
			if call.answered || took < 0 || took > mindCallLasts {
				return
			}
			call.answered = true
			h.diary.of(dayOf(h.diary.now()), from.Name, "").add(numbers{
				numMindAnswers: 1,
				numMindMs:      float64(took.Milliseconds()),
				numMostMindMs:  float64(took.Milliseconds()),
			})
			return
		}
	}
}
