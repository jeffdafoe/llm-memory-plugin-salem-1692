package perception

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The tools withheld at court, as a prompt names them. "sell" is also an ordinary
// word, so only the ways a prompt tells somebody to call it count.
var courtOffToolNames = regexp.MustCompile(`\b(pay_with_item|offer_trade|accept_pay|decline_pay|counter_pay|withdraw_pay|` +
	`deliver_order|accept_gift|decline_gift|solicit_work|offer_work|accept_work|decline_work)\b|\bcall summon\b|\bwith summon\b|\bcall (sell|give)\b|\bwith (sell|give)\b`)

// TestNoTradeToolIsNamedAtCourt puts the subject of every scenario before the
// court, where the tools of trade, hiring and lodging are withheld
// (handlers.courtRoomOffTools), and reads the whole prompt: none may be named.
func TestNoTradeToolIsNamedAtCourt(t *testing.T) {
	named := 0
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		if snap.Actors[id] == nil {
			continue
		}
		if courtOffToolNames.MatchString(combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))) {
			named++
		}
		snap, id, warrants = sc.build()
		snap.Actors[id].AtCourt = true
		text := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		if strings.Count(text, courtSittingText) != 1 {
			t.Errorf("%s: at court, but the court's section does not render once", sc.name)
		}
		for _, line := range strings.Split(text, "\n") {
			// What to buy at another place, after walking there, is no trade here.
			elsewhere := strings.Contains(line, "once you arrive") || strings.Contains(line, "(destination: ")
			if courtOffToolNames.MatchString(line) && !elsewhere {
				t.Errorf("%s: at court, yet told of a withheld tool: %s", sc.name, line)
			}
		}
	}
	if named < 20 {
		t.Fatalf("only %d scenarios name such a tool away from court; the test proves little", named)
	}
}

// The goldens of the court pin what is absent, so here is the twin: the same room
// with no court in it, where those cues do render.
func TestCourtRoomSceneWithoutTheCourt(t *testing.T) {
	for subject, cue := range map[sim.ActorID]string{
		"elizabeth": "pay_with_item",
		"gideon":    "## Town rate",
	} {
		snap, id, warrants := courtRoomScene(subject)
		snap.Actors[id].AtCourt = false
		if text := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig())); !strings.Contains(text, cue) {
			t.Errorf("%s with no court: no %q in the prompt, so the golden proves nothing:\n%s", subject, cue, text)
		}
	}
}
