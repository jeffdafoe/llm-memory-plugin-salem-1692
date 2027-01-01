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
// LLM-1669: a state can name a tier instead of a number: 'stock-board-half'. Then the thing
// shows how well stocked its owner is by his own limit for the good, the same judgment that
// he reads when he chooses what to make (stock_tier.go), and it follows when the limit
// changes. The stacks at the sawmill are such: a full one means that he has sawn enough.
//
// It is worked out again on the minute sweep of regenObjectRefresh, beside the trees and
// the bushes (berry_state.go).

// TagStockPrefix starts the tag; the good's name and the least amount follow.
const TagStockPrefix = "stock-"

// stockLevel is one state of such an asset.
type stockLevel struct {
	item  ItemKind
	least int // the least amount, or the least StockTier when byTier
	state string
	// byTier: measured against the owner's own limit, not counted.
	byTier bool
}

// stockTierNames are the tiers as a tag writes them.
var stockTierNames = map[string]StockTier{"empty": StockEmpty, "low": StockLow, "half": StockAmple, "full": StockFull}

// parseStockTag splits 'stock-apples-15' and 'stock-board-half'. A malformed tag is no level.
func parseStockTag(tag, state string) (stockLevel, bool) {
	rest, isStock := strings.CutPrefix(tag, TagStockPrefix)
	cut := strings.LastIndexByte(rest, '-')
	if !isStock || cut <= 0 {
		return stockLevel{}, false
	}
	if tier, isTier := stockTierNames[rest[cut+1:]]; isTier {
		return stockLevel{item: ItemKind(rest[:cut]), least: int(tier), state: state, byTier: true}, true
	}
	least, err := strconv.Atoi(rest[cut+1:])
	if err != nil || least < 0 {
		return stockLevel{}, false
	}
	return stockLevel{item: ItemKind(rest[:cut]), least: least, state: state}, true
}

// stockState is the state asset shows for what the owner holds, or "" when it is no
// such asset. An object without an owner shows what an owner with nothing would. An asset
// names either amounts or tiers, not both. tierOf judges an amount by the owner's limit.
func stockState(asset *Asset, held Goods, tierOf func(ItemKind, int) StockTier) string {
	best := stockLevel{least: -1}
	for i := range asset.States {
		for _, tag := range asset.States[i].Tags {
			level, ok := parseStockTag(tag, asset.States[i].State)
			if !ok {
				continue
			}
			reached := held.Count(level.item)
			if level.byTier {
				reached = int(tierOf(level.item, reached))
			}
			if reached >= level.least && level.least > best.least {
				best = level
			}
		}
	}
	return best.state
}

// ownStockTier judges held of a good by a's own limit for it. What he makes is full when
// another batch does not fit. What he buys or gathers comes in no fixed batch: it is full
// from two thirds of the limit. All that he holds counts, also what is sold and waits to be
// fetched, because it still lies there; his own choice of work leaves that out
// (productionCapStock). Without a limit it is never full or low, and without an owner a is nil.
func ownStockTier(w *World, a *Actor, item ItemKind, held int) StockTier {
	if a == nil || a.RestockPolicy == nil {
		return StockTierOf(held, 0, 0)
	}
	for _, e := range a.RestockPolicy.Restock {
		if e.Item != item {
			continue
		}
		if e.Source == RestockSourceProduce {
			return StockTierOf(held, e.Cap(), recipeBatchQty(w.Recipes[item]))
		}
		if e.Cap() > 0 && held*3 >= e.Cap()*2 {
			return StockFull
		}
		return StockTierOf(held, e.Cap(), 0)
	}
	return StockTierOf(held, 0, 0)
}

// refreshObjectStockState shows on obj what its owner holds now.
//
// MUST be called from inside a Command.Fn (reads world maps, emits).
func refreshObjectStockState(w *World, obj *VillageObject) {
	asset := w.Assets[obj.AssetID]
	if asset == nil {
		return
	}
	var held Goods
	owner := w.Actors[obj.OwnerActorID]
	if owner != nil {
		held = Owned(w, owner)
	}
	if obj.HasTag(TagTownWood) {
		n := w.Environment.TownWood // the town's own (LLM-1580)
		if w.Settings.HomeWoodEnabled {
			n += w.Environment.TownShare.SetAside // and what is there for the houses in want (LLM-1581)
		}
		held = GoodsOf(map[ItemKind]int{FirewoodItemKind: n})
	}
	if state := stockState(asset, held, func(item ItemKind, n int) StockTier { return ownStockTier(w, owner, item, n) }); state != "" && state != obj.CurrentState {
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
			kegs += max(a.Owned().Count(CiderKeg), 0)
		}
	}
	return kegs
}

// TappedKeg is the keg that those who work at the structure draw cider from (LLM-1713): "full"
// while they have any, "empty" when it has run out, and "" where nobody taps one.
func TappedKeg(snap *Snapshot, structureID StructureID) string {
	if snap == nil || structureID == "" {
		return ""
	}
	tapped := ""
	for _, a := range snap.Actors {
		if a == nil || a.Kind == KindPC || a.WorkStructureID != structureID || !a.RestockPolicy.Produces(CiderItemKind) {
			continue
		}
		if a.Owned().Count(CiderItemKind) > 0 {
			return "full"
		}
		tapped = "empty"
	}
	return tapped
}
