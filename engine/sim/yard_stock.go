package sim

import (
	"strconv"
	"strings"
)

// yard_stock.go — LLM-1561. A thing in a yard that shows how much of a good its owner
// has: the apple heap at the cider mill. Its asset has a state for each amount, and the
// state's tag says from how many on it is shown: 'stock-apples-15' is "fifteen apples or
// more". Looks only: nothing reads the state back, and the apples stay in the owner's
// pack.
//
// It is worked out again on the minute sweep of regenObjectRefresh, beside the trees and
// the bushes (berry_state.go).

// TagStockPrefix starts the tag; the good's name and the least amount follow.
const TagStockPrefix = "stock-"

// stockLevel is one state of such an asset.
type stockLevel struct {
	item  ItemKind
	least int
	state string
}

// parseStockTag splits 'stock-apples-15'. A malformed tag is no level.
func parseStockTag(tag, state string) (stockLevel, bool) {
	rest, isStock := strings.CutPrefix(tag, TagStockPrefix)
	cut := strings.LastIndexByte(rest, '-')
	if !isStock || cut <= 0 {
		return stockLevel{}, false
	}
	least, err := strconv.Atoi(rest[cut+1:])
	if err != nil || least < 0 {
		return stockLevel{}, false
	}
	return stockLevel{item: ItemKind(rest[:cut]), least: least, state: state}, true
}

// stockState is the state asset shows for what the owner holds, or "" when it is no
// such asset. An object without an owner shows what an owner with nothing would.
func stockState(asset *Asset, held map[ItemKind]int) string {
	best := stockLevel{least: -1}
	for i := range asset.States {
		for _, tag := range asset.States[i].Tags {
			if level, ok := parseStockTag(tag, asset.States[i].State); ok && held[level.item] >= level.least && level.least > best.least {
				best = level
			}
		}
	}
	return best.state
}

// refreshObjectStockState shows on obj what its owner holds now.
//
// MUST be called from inside a Command.Fn (reads world maps, emits).
func refreshObjectStockState(w *World, obj *VillageObject) {
	asset := w.Assets[obj.AssetID]
	if asset == nil {
		return
	}
	var held map[ItemKind]int
	if owner := w.Actors[obj.OwnerActorID]; owner != nil {
		held = Owned(w, owner)
	}
	if obj.HasTag(TagTownWood) {
		held = map[ItemKind]int{FirewoodItemKind: w.Environment.TownWood} // the town's own (LLM-1580)
	}
	if state := stockState(asset, held); state != "" && state != obj.CurrentState {
		setVillageObjectStateInline(w, obj, state)
	}
}

// CiderKeg is a full keg, as the cider mill makes and keeps them.
const CiderKeg ItemKind = "cider_keg"

// KegsKept is how many kegs of cider those who work at the structure hold: the rack in
// the mill's room shows them. All of them, also one that is kept for tapping or that a
// buyer has paid for, because they all stand there.
func KegsKept(snap *Snapshot, structureID StructureID) int {
	if snap == nil || structureID == "" {
		return 0
	}
	kegs := 0
	for _, a := range snap.Actors {
		if a != nil && a.Kind != KindPC && a.WorkStructureID == structureID {
			kegs += max(a.Owned()[CiderKeg], 0)
		}
	}
	return kegs
}
