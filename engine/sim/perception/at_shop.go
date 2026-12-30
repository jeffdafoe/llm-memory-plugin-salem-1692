package perception

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// buildAtShop is the line for the goods that a keeper left at his shop when he went out
// (sim/store.go, LLM-1656): "At the Tavern you have bowls of stew (x27), tankards of ale
// (x20)." Without it he would think that he has run out. "" when nothing is there.
func buildAtShop(snap *sim.Snapshot, a *sim.ActorSnapshot) string {
	if len(a.Shelved) == 0 {
		return ""
	}
	var goods []string
	for kind, n := range a.Shelved {
		goods = append(goods, fmt.Sprintf("%s (x%d)", sanitizeInline(orderCountNoun(snap, kind, n)), n))
	}
	sort.Strings(goods)
	shop := "your shop"
	if st := snap.Structures[a.WorkStructureID]; st != nil && st.DisplayName != "" {
		shop = sim.WithDefiniteArticle(sanitizeInline(st.DisplayName))
	}
	return "At " + shop + " you have " + strings.Join(goods, ", ") + ". It stays there while you are out: to sell it or use it, go back."
}
