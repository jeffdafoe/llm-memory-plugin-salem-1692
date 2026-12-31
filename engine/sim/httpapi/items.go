package httpapi

import (
	"net/http"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// items.go — ZBBS-HOME-423. GET /api/village/items serves the item-kind
// catalog so the play client can compose a pay offer for ANY good, not just
// ones a vendor has formally quoted. The Pay modal's item dropdown was
// mentions-only (scene-quote-derived broadcasts), which made a verbally
// offered good — "thou shalt have a room here for 4 coins" with no
// scene_quote behind it — impossible for a PC to buy: the server's slow path
// accepts any item offer, but the client had no way to express one.
//
// Reads the catalog off the published snapshot (s.world.Published().ItemKinds),
// never the live World field: the catalog can change at runtime (the operator's
// item/set edit), so a direct off-goroutine read of the live field could race
// a change on the world goroutine.

// itemKindDTO is one catalog row. Lean on purpose — the Pay modal needs the
// wire name, a human label, ordering hints, and the derived disposition
// class; raw admin-side fields (capabilities, hours_per_unit, dwell
// narration) stay engine-internal. Disposition ships DERIVED rather than
// exposing capabilities: the client needs "who picks eat-here vs
// take-home", not the capability vocabulary (ZBBS-WORK-402).
type itemKindDTO struct {
	Name         string `json:"name"`
	DisplayLabel string `json:"display_label"`
	Category     string `json:"category"`
	SortOrder    int    `json:"sort_order"`
	// Disposition: "choice" (buyer picks eat-here vs take-home), "eat_here"
	// (non-portable consumable — can't leave the premises), "take_home"
	// (eases no need — nothing to eat on the spot), or "tonight" (service
	// kinds — no physical good, the engine forces the service shape on
	// settle; nights_stay).
	Disposition string `json:"disposition"`
	// One and Many are the good's words after a count, "bag of flour" and "bags
	// of flour": the Pay box counts goods as the engine does (LLM-1499).
	One  string `json:"one"`
	Many string `json:"many"`
}

// itemDispositionClass derives the buyer-facing disposition class for an
// item kind: "tonight" for service kinds, "eat_here" for consumables
// without the portable capability, "take_home" for goods that ease no need,
// "choice" for portable consumables.
//
// The eat_here rule (ZBBS-WORK-403) leans on `portable` being genuinely
// seeded in the live item data — Jeff confirmed it was set early on
// precisely so stew can't be carried off (the WORK-402 deferral assumed
// it was unseeded because no migration populates it; the live DB was
// seeded by hand). Non-consumables (clothes, tools, raw ingredients — no
// Satisfies rows) are "take_home": eat-here is meaningless for them, and
// the engine clamps it off at pay intake (LLM-744), so the Pay modal shows
// no have-it-here choice for them.
func itemDispositionClass(def *sim.ItemKindDef) string {
	if def.HasCapability("service") {
		return "tonight"
	}
	if def.Consumable() && !def.HasCapability("portable") {
		return "eat_here"
	}
	if def.TakeHomeOnly() {
		return "take_home"
	}
	return "choice"
}

func (s *Server) handleItems(w http.ResponseWriter, _ *http.Request) {
	// Off the published snapshot, not s.world.ItemKinds directly — see the file
	// header: the catalog is runtime-mutable (item/set), so a live
	// off-goroutine field read could race a change on the world goroutine.
	snap := s.world.Published()
	if snap == nil {
		writeJSON(w, []itemKindDTO{})
		return
	}
	items := make([]itemKindDTO, 0, len(snap.ItemKinds))
	for _, def := range snap.ItemKinds {
		if def == nil {
			continue
		}
		// A good of another village is offered while somebody here has one (LLM-1683).
		if def.Learned() && !snap.SomebodyHas(def.Name) {
			continue
		}
		items = append(items, itemKindDTO{
			Name:         string(def.Name),
			DisplayLabel: def.DisplayLabel,
			Category:     string(def.Category),
			SortOrder:    def.SortOrder,
			Disposition:  itemDispositionClass(def),
			One:          strings.TrimPrefix(sim.CountGood(snap.ItemKinds, def.Name, 1), "1 "),
			Many:         strings.TrimPrefix(sim.CountGood(snap.ItemKinds, def.Name, 2), "2 "),
		})
	}
	// sort_order then name — deterministic wire order, ready for the
	// dropdown without client-side sorting.
	sort.Slice(items, func(i, j int) bool {
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		return items[i].Name < items[j].Name
	})
	writeJSON(w, items)
}
