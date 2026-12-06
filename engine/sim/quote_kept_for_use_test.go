package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// quote_kept_for_use_test.go — LLM-1255. A seller cannot quote goods he keeps
// for his own use. Live 2026-12-06: Lewis Walker, the wright, sold Hannah Boggs
// the 10 nails he keeps for his mending jobs as "the mending of the Inn". His
// carry line called them "kept to work with — not for trade"; barter and labor
// pay already refused them, but sell did not.

// keptNailsWorld is a seller holding `held` nails with the given policy line
// for nails, and a buyer, in one conversation.
func keptNailsWorld(t *testing.T, held int, entry sim.RestockEntry) (*sim.World, func()) {
	t.Helper()
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "lewis", displayName: "Lewis", kind: sim.KindNPCShared, huddleID: "h1",
			inventory: map[sim.ItemKind]int{"nail": held}},
		{id: "hannah", displayName: "Hannah", kind: sim.KindNPCShared, huddleID: "h1", coins: 50},
	})
	mustSend(t, w, func(world *sim.World) {
		world.ItemKinds["nail"] = &sim.ItemKindDef{Name: "nail", DisplayLabel: "nail", Capabilities: []string{"portable"}}
		world.Actors["lewis"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{entry}}
	})
	return w, stop
}

func quoteNails(w *sim.World, qty int, at time.Time) error {
	_, err := w.Send(sim.SceneQuoteCreate("lewis", []sim.QuoteLineInput{{ItemName: "nail", Qty: qty}}, 16, false, "Hannah", nil, at))
	return err
}

// The wright's nails are a buy line with no recipe: the cap reserves every one
// held, so none is for sale.
func TestQuoteKeptForUse_MakingsRefused(t *testing.T) {
	at := time.Now().UTC()
	w, stop := keptNailsWorld(t, 10, sim.RestockEntry{Item: "nail", Source: sim.RestockSourceBuy, Max: 10})
	defer stop()

	err := quoteNails(w, 10, at)
	if err == nil || !strings.Contains(err.Error(), "kept to work with") {
		t.Fatalf("err = %v, want a refusal naming the nails kept to work with", err)
	}
	if n := len(readLiveQuotes(t, w).Quotes); n != 0 {
		t.Errorf("quotes = %d, want 0", n)
	}
}

// Units held above the reservation are spare and still sell; the refusal names
// how many.
func TestQuoteKeptForUse_SurplusSells(t *testing.T) {
	at := time.Now().UTC()
	w, stop := keptNailsWorld(t, 12, sim.RestockEntry{Item: "nail", Source: sim.RestockSourceBuy, Max: 10})
	defer stop()

	if err := quoteNails(w, 3, at); err == nil || !strings.Contains(err.Error(), "spare only 2") {
		t.Fatalf("err = %v, want a refusal that he can spare only 2", err)
	}
	if err := quoteNails(w, 2, at); err != nil {
		t.Fatalf("quote of the 2 spare nails: %v", err)
	}
}

// Goods a seller makes are his wares: a produce line claims nothing, so the
// smith still sells his own nails.
func TestQuoteKeptForUse_OwnProduceSells(t *testing.T) {
	at := time.Now().UTC()
	w, stop := keptNailsWorld(t, 10, sim.RestockEntry{Item: "nail", Source: sim.RestockSourceProduce, Max: 20})
	defer stop()

	if err := quoteNails(w, 10, at); err != nil {
		t.Fatalf("smith's own nails: %v", err)
	}
}
