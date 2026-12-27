package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestGoldensNameTheVillage renders every scenario as in a village called Beverley
// (LLM-1541). No prompt may name Salem but as Salem Town, and nothing but the name may
// be different. The goldens themselves are the prompts of our own village.
func TestGoldensNameTheVillage(t *testing.T) {
	named := 0
	for _, sc := range perceptionScenarios {
		render := func(village string) string {
			snap, actorID, warrants := sc.build()
			snap.VillageName = village
			return combinedPrompt(Render(Build(snap, actorID, warrants), DefaultRenderConfig()))
		}
		ours, theirs := render(sim.DefaultVillageName), render("Beverley")
		if left := strings.ReplaceAll(theirs, "Salem Town", ""); strings.Contains(left, "Salem") {
			_, after, _ := strings.Cut(left, "Salem")
			t.Errorf("%s names Salem: Salem%.80s", sc.name, after)
		}
		// "Beverley", because a traveler can come from the Beverly of the persona table.
		if strings.ReplaceAll(theirs, "Beverley", "Salem") != ours {
			t.Errorf("%s: more than the name changed", sc.name)
		}
		if strings.Contains(theirs, "Beverley") {
			named++
		}
	}
	if named == 0 {
		t.Error("no scenario names the village, so this test shows nothing")
	}
}
