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
	if a.Shelved.Len() == 0 {
		return ""
	}
	var goods []string
	for kind, n := range a.Shelved.Kinds() {
		goods = append(goods, fmt.Sprintf("%s (x%d)", sanitizeInline(orderCountNoun(snap, kind, n)), n))
	}
	sort.Strings(goods)
	return "At " + ownShop(snap, a) + " you have " + strings.Join(goods, ", ") + ". It stays there while you are out: to sell it or use it, go back."
}

// ownShop is what a keeper's shop is called in a sentence: "the Tavern".
func ownShop(snap *sim.Snapshot, a *sim.ActorSnapshot) string {
	if st := snap.Structures[a.WorkStructureID]; st != nil && st.DisplayName != "" {
		return sim.WithDefiniteArticle(sanitizeInline(st.DisplayName))
	}
	return "your shop"
}

// buildHandsFull is the line for a keeper who is out and carries all that he can of a good he
// buys in (LLM-1658). He is not sent to buy more of it, so this says what is next. "" else.
func buildHandsFull(snap *sim.Snapshot, id sim.ActorID, a *sim.ActorSnapshot) string {
	if a.RestockPolicy == nil || !sim.HasStore(snap, id) {
		return ""
	}
	loads, floors, owned := sim.LoadsOfSnapshot(snap), sim.ReorderFloors(snap.Recipes, a.RestockPolicy), a.Owned()
	var goods []string
	for _, e := range sim.EffectiveBuyEntries(snap.Recipes, a.RestockPolicy) {
		// Short of it, or he would not be sent for more anyway: the test of buildRestocking.
		short := sim.RestockDue(a.RestockPolicy, e, owned.Count, a.ProductionItem, loads.OnOrder(id, e.Item), snap.RestockReorderPct, floors[e.Item])
		if short && loads.HandsFull(id, e.Item) {
			goods = append(goods, sanitizeInline(orderCountNoun(snap, e.Item, 2)))
		}
	}
	if len(goods) == 0 {
		return ""
	}
	sort.Strings(goods)
	return "You carry all the " + joinPhrases(goods) + " that you can. Take them to " + ownShop(snap, a) + " before you get more."
}
