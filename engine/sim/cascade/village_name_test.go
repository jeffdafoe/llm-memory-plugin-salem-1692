package cascade

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// The prompts that are written outside of a villager's turn have the village's name
// (LLM-1541), and say Salem in no other village but for Salem Town.
func TestCascadePromptsNameTheVillage(t *testing.T) {
	prompts := map[string]func(village string) string{
		"returner": func(v string) string {
			return buildReturnerFoldPrompt(sim.ConsolidationCandidate{ActorName: "Amos", PeerName: "Jeff"}, v)
		},
		"news": func(v string) string { return buildMessengerNewsPrompt(time.October, 3, v)[0].Content },
		"narration": func(v string) string {
			return buildNarrationExpansionPrompt(sim.NarrationExpansionContext{Phrases: []string{"Mind yourself."}, Wanted: 3}, v)
		},
		"one notice":  func(v string) string { return noticeboardSystemPrompt(1, v) },
		"two notices": func(v string) string { return noticeboardSystemPrompt(2, v) },
	}
	for name, prompt := range prompts {
		theirs := prompt("Beverly")
		if !strings.Contains(theirs, "Beverly") || strings.Contains(strings.ReplaceAll(theirs, "Salem Town", ""), "Salem") {
			t.Errorf("%s in Beverly:\n%s", name, theirs)
		}
		if strings.ReplaceAll(theirs, "Beverly", "Salem") != prompt("Salem") {
			t.Errorf("%s: more than the name changed", name)
		}
	}
}
