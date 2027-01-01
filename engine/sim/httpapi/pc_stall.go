package httpapi

import (
	"net/http"
	"sort"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_stall.go — LLM-753. GET /api/village/pc/stall?structure_id=… lists the
// goods on a business's shelf for the player's stall window: what its keepers
// sell (sim.StallWares) and how full each shelf reads. Pure read over
// s.world.Published(), the same posture as pc/quotes.
//
// Stock goes out as a tier, never a count — the window draws one of a good, a
// few, or a pile, so the player reads the shelf the way a customer would.

// Stall stock tiers on the wire.
const (
	stallStockOne    = "one"
	stallStockFew    = "few"
	stallStockPlenty = "plenty"
)

// stallStockFewMax is the most units that still read as "a few".
const stallStockFewMax = 5

type pcStallWareDTO struct {
	Item         string `json:"item"`
	DisplayLabel string `json:"display_label"`
	Stock        string `json:"stock"`
	// Description is the good's catalog prose, shown on the card a tap opens
	// (LLM-894); omitted when the good has none.
	Description string `json:"description,omitempty"`
}

type pcStallResponse struct {
	StructureID string           `json:"structure_id"`
	Wares       []pcStallWareDTO `json:"wares"`
	// Making is the item kinds the keepers have a batch of in the works
	// (sim.StallMaking, LLM-1248): the smithy window works the forge only
	// while it is non-empty. Never null on the wire.
	Making []string `json:"making"`
	// MakingProgress is how far along each of Making's batches is, 0..1
	// (sim.StallMakingProgress, LLM-1256): the smithy window's piece takes
	// its shape by it. Never null on the wire.
	MakingProgress map[string]float64 `json:"making_progress"`
	// LastMade is when the latest batch of each good landed here, unix
	// milliseconds (sim.StallLastMade, LLM-1256): the smithy window quenches
	// its piece when this moves on. Never null on the wire.
	LastMade map[string]int64 `json:"last_made"`
	// Kegs is how many kegs of cider stand there (sim.KegsKept, LLM-1561): the rack in
	// the cider mill's room shows them.
	Kegs int `json:"kegs"`
	// Tapped is the keg that cider is drawn from there (sim.TappedKeg, LLM-1713): "full",
	// "empty", or "" where none is tapped.
	Tapped string `json:"tapped"`
}

// stallStockTier maps a spare count (>= 1) to its shelf tier.
func stallStockTier(spare int) string {
	switch {
	case spare <= 1:
		return stallStockOne
	case spare <= stallStockFewMax:
		return stallStockFew
	default:
		return stallStockPlenty
	}
}

func (s *Server) handlePCStall(w http.ResponseWriter, r *http.Request) {
	structureID := sim.StructureID(r.URL.Query().Get("structure_id"))
	if structureID == "" {
		writeError(w, http.StatusBadRequest, "structure_id is required")
		return
	}
	snap := s.world.Published()
	if snap.Structures[structureID] == nil {
		writeError(w, http.StatusNotFound, "structure not found")
		return
	}
	resp := pcStallResponse{StructureID: string(structureID), Wares: []pcStallWareDTO{}, Making: []string{},
		MakingProgress: map[string]float64{}, LastMade: map[string]int64{},
		Kegs: sim.KegsKept(snap, structureID), Tapped: sim.TappedKeg(snap, structureID)}
	for _, kind := range sim.StallMaking(snap, structureID) {
		resp.Making = append(resp.Making, string(kind))
	}
	for kind, progress := range sim.StallMakingProgress(snap, structureID) {
		resp.MakingProgress[string(kind)] = progress
	}
	for kind, at := range sim.StallLastMade(snap, structureID) {
		resp.LastMade[string(kind)] = at.UnixMilli()
	}
	for _, ware := range sim.StallWares(snap, structureID) {
		label := string(ware.Kind)
		description := ""
		if def := snap.ItemKinds[ware.Kind]; def != nil {
			if def.DisplayLabel != "" {
				label = def.DisplayLabel
			}
			description = def.Description
		}
		resp.Wares = append(resp.Wares, pcStallWareDTO{
			Item:         string(ware.Kind),
			DisplayLabel: label,
			Stock:        stallStockTier(ware.Spare),
			Description:  description,
		})
	}
	sort.SliceStable(resp.Wares, func(i, j int) bool {
		return resp.Wares[i].DisplayLabel < resp.Wares[j].DisplayLabel
	})
	writeJSON(w, resp)
}
