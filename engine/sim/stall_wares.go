package sim

import (
	"sort"
	"time"
)

// stall_wares.go — LLM-753. What a business's shelf holds: the goods its keepers
// SELL, and how much of each is spare to sell. Read by the player's stall window
// (httpapi pc/stall) so the goods drawn behind the counter are exactly the goods
// the keeper deals in — the same supplier rule the buy directory routes buyers
// by, and the same reservation the trade gate holds back.

// FirstHandSupplier reports whether a seller stationed at workStructureID, with
// restock policy p, supplies kind at first hand: it makes or gathers it (a
// produce or forage line), or it is the village distributor, whose every held
// good is sale stock. A reseller's buy lines and a maker's bought-in makings do
// not qualify (LLM-252). The buy directory (perception findItemVendors) and the
// stall shelf (StallWares) share this one definition.
func FirstHandSupplier(objects map[VillageObjectID]*VillageObject, workStructureID StructureID, p *RestockPolicy, kind ItemKind) bool {
	return p.ProducesOrForages(kind) || ActorIsDistributor(objects, workStructureID)
}

// StallWare is one good on a business's shelf: Spare is how many units its
// keepers would sell, summed over everyone who works there.
type StallWare struct {
	Kind  ItemKind
	Spare int
}

// StallWares lists the goods on structureID's shelf, sorted by kind. A good is
// on the shelf when someone who works there (a non-PC actor whose
// WorkStructureID is the structure) holds it, supplies it at first hand
// (FirstHandSupplier), and it is a good that can change hands at all
// (KindBarterable — not a service, not eaten where it is served). Spare is the
// held units less the ones a buyer is owed on a Ready order (LLM-1125) and less
// what the keeper keeps to work with: the larger of the spoken-for claim
// (SpokenFor — bought-in makings, the worn garment) and the recipe-input floor
// (ReorderFloors — the LLM-609 floor the wares cue and the restock warrant read),
// so a smith's water above his forge's floor is a ware and the floor itself is
// not. A good with nothing spare is left off.
func StallWares(snap *Snapshot, structureID StructureID) []StallWare {
	if snap == nil || structureID == "" {
		return nil
	}
	spare := map[ItemKind]int{}
	for id, a := range snap.Actors {
		if a == nil || a.Kind == KindPC || a.WorkStructureID != structureID {
			continue
		}
		a = a.WithShelf()
		spokenFor := SpokenFor(snap.ItemKinds, snap.Recipes, SnapshotBarterHolder(snap, id, a))
		floors := ReorderFloors(snap.Recipes, a.RestockPolicy)
		for kind, held := range a.Goods.Kinds() {
			if held <= 0 || !FirstHandSupplier(snap.VillageObjects, a.WorkStructureID, a.RestockPolicy, kind) {
				continue
			}
			if !KindBarterable(snap.ItemKinds[kind]) {
				continue
			}
			claim := spokenFor[kind]
			free := held - claim.Owed
			keep := max(claim.Qty-claim.Owed, floors[kind])
			if free > keep {
				spare[kind] += free - keep
			}
		}
	}
	out := make([]StallWare, 0, len(spare))
	for kind, n := range spare {
		out = append(out, StallWare{Kind: kind, Spare: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// StallMaking lists the goods structureID's keepers have a batch of in the
// works (an open ProductionActivity, LLM-319), sorted, each once. The smithy
// window plays its forge work only while this is non-empty, and shapes the
// piece on the smith's tongs into the first of them (LLM-1248).
func StallMaking(snap *Snapshot, structureID StructureID) []ItemKind {
	if snap == nil || structureID == "" {
		return nil
	}
	seen := map[ItemKind]bool{}
	out := []ItemKind{}
	for _, a := range snap.Actors {
		if a == nil || a.Kind == KindPC || a.WorkStructureID != structureID {
			continue
		}
		// ProductionItem mirrors ProductionActivity.Item; "" = no batch.
		if kind := a.ProductionItem; kind != "" && !seen[kind] {
			seen[kind] = true
			out = append(out, kind)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// StallMakingProgress gives, for each good in StallMaking, how far along its
// batch is (BatchProgress, 0..1); with two keepers making the same good, the
// one further along. The smithy window shapes its one piece by it over the
// whole batch (LLM-1256).
func StallMakingProgress(snap *Snapshot, structureID StructureID) map[ItemKind]float64 {
	out := map[ItemKind]float64{}
	if snap == nil || structureID == "" {
		return out
	}
	for _, a := range snap.Actors {
		if a == nil || a.Kind == KindPC || a.WorkStructureID != structureID || a.ProductionItem == "" {
			continue
		}
		p := BatchProgress(a.ProductionRemainingSeconds, a.ProductionTotalSeconds)
		if was, ok := out[a.ProductionItem]; !ok || p > was {
			out[a.ProductionItem] = p
		}
	}
	return out
}

// StallLastMade gives, for each good structureID's keepers have landed a batch
// of, when the latest landed (from each keeper's RecentProduce ring, which is
// in memory only). The smithy window finishes its piece when this moves past
// the time it saw as the piece was begun: a landing it can see even when
// another batch of the same good keeps the good in StallMaking (LLM-1256).
func StallLastMade(snap *Snapshot, structureID StructureID) map[ItemKind]time.Time {
	out := map[ItemKind]time.Time{}
	if snap == nil || structureID == "" {
		return out
	}
	for _, a := range snap.Actors {
		if a == nil || a.Kind == KindPC || a.WorkStructureID != structureID {
			continue
		}
		for _, ev := range a.RecentProduce {
			if ev.At.After(out[ev.Item]) {
				out[ev.Item] = ev.At
			}
		}
	}
	return out
}
