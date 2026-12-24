package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1536: the worker's news of a payment names goods too. Amount alone would say "0 coins".
func TestLateWageNews(t *testing.T) {
	snap := bookingScene(20*60 + 5)
	out := combinedPrompt(Render(Build(snap, leftShopLewis, []sim.WarrantMeta{{TriggerActorID: leftShopJosiah,
		Reason: sim.PaidWarrantReason{Buyer: leftShopJosiah, Payment: "2 jugs of milk", ForText: "wages owed for work, now paid in full"}}}), DefaultRenderConfig()))
	if want := "Josiah Thorne paid you 2 jugs of milk, for wages owed for work, now paid in full."; !strings.Contains(out, want) {
		t.Errorf("no %q in\n%s", want, out)
	}
}
