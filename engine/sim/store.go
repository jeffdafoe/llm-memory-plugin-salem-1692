package sim

import (
	"cmp"
	"log"
	"maps"
	"slices"
)

// store.go — LLM-1656. A shop's goods stay in the shop when its keeper leaves.
//
//	at his post   all that he has is in his pack (Actor.Inventory), and everything that asks
//	              what he has at hand reads it there
//	he leaves     the goods of his trade go on the shelf (VillageObject.Store)
//	he is back    all of it goes into his pack again
//
// So a shelf holds goods only while its keeper is out. What asks for all that he owns, such
// as the restock limits and the village price, reads Owned.
//
// The moves are made by reconcileStores, after each command and before the snapshot is
// published. It looks at where people are, and not at walks, so it does not matter how he
// came or went: on foot, with a cart, or by an operator's hand. No model decides anything.

// TagStore marks a business whose goods stay there when its owner leaves. Taking the tag
// off gives them back to him.
const TagStore = "store"

// storePurseWorth is what somebody who leaves his shop should have on him to pay with, in
// coins. With fewer coins he takes whole wares along until he has that much or a little more: in the village many deals are
// paid in goods, and the ironmaster has no coin at all.
const storePurseWorth = 15

// ObjectStore is what lies on the shelf of a business. Owner is whose goods they are: it is
// kept here so that they find their way back when the business gets another owner.
type ObjectStore struct {
	Owner ActorID                 `json:"owner"`
	Goods map[ItemKind]StoredGood `json:"goods"`
}

// StoredGood is one good on a shelf, with all that a pack knows of it.
type StoredGood struct {
	Qty         int      `json:"qty"`
	ToolLeft    int      `json:"tool_left,omitempty"`    // Actor.ToolWear of the unit in use
	GarmentLeft int      `json:"garment_left,omitempty"` // Actor.GarmentWear of the unit in use
	Spares      []int    `json:"spares,omitempty"`       // Actor.WornSpares
	Bought      Purchase `json:"bought,omitzero"`        // Actor.BoughtFrom
}

func (s *ObjectStore) clone() *ObjectStore {
	if s == nil {
		return nil
	}
	out := &ObjectStore{Owner: s.Owner, Goods: maps.Clone(s.Goods)}
	for kind, g := range out.Goods {
		g.Spares = slices.Clone(g.Spares)
		out.Goods[kind] = g
	}
	return out
}

// storeOf is the business where a's goods stay when he leaves, nil when he has none.
func storeOf(w *World, a *Actor) *VillageObject {
	if obj := ownShop(w, a); obj != nil && obj.HasTag(TagStore) {
		return obj
	}
	return nil
}

// ownShop is the business that a keeps and that is his, a store or not; nil without one.
func ownShop(w *World, a *Actor) *VillageObject {
	if a == nil || a.Kind == KindPC || a.WorkStructureID == "" {
		return nil
	}
	if obj := w.VillageObjects[VillageObjectID(a.WorkStructureID)]; obj != nil && obj.OwnerActorID == a.ID {
		return obj
	}
	return nil
}

// atOwnShop reports whether a is at the business that is his.
func atOwnShop(w *World, a *Actor) bool {
	obj := ownShop(w, a)
	if obj == nil {
		return false
	}
	pin, ok := effectiveObjectLoiterTile(w, obj.ID)
	return AtBusiness(a.Pos, a.InsideStructureID, obj.ID, pin, ok)
}

// HasStore is storeOf for a snapshot.
func HasStore(snap *Snapshot, id ActorID) bool {
	a := snap.Actors[id]
	if a == nil || a.Kind == KindPC || a.WorkStructureID == "" {
		return false
	}
	obj := snap.VillageObjects[VillageObjectID(a.WorkStructureID)]
	return obj != nil && obj.OwnerActorID == id && obj.HasTag(TagStore)
}

// shelfOf is the shelf with a's goods on it, nil when nothing of his is on one. It is nil
// too for a view of a person (withShelf), whose pack has those goods in it already.
func shelfOf(w *World, a *Actor) *ObjectStore {
	if a == nil || w.Actors[a.ID] != a {
		return nil
	}
	if obj := storeOf(w, a); obj != nil && obj.Store != nil && obj.Store.Owner == a.ID {
		return obj.Store
	}
	return nil
}

// shelved is the counts of what lies on a's shelf, nil when nothing does.
func shelved(w *World, a *Actor) map[ItemKind]int { return shelfOf(w, a).Counts() }

// Counts is how many of each good is in the store, nil when nothing is.
func (s *ObjectStore) Counts() map[ItemKind]int {
	if s == nil || len(s.Goods) == 0 {
		return nil
	}
	out := make(map[ItemKind]int, len(s.Goods))
	for kind, g := range s.Goods {
		out[kind] = g.Qty
	}
	return out
}

// Stored is how many of kind lie on a's shelf.
func Stored(w *World, a *Actor, kind ItemKind) int {
	if s := shelfOf(w, a); s != nil {
		return s.Goods[kind].Qty
	}
	return 0
}

// OwnedQty is how many of kind a has in all, in his pack and on his shelf.
func OwnedQty(w *World, a *Actor, kind ItemKind) int {
	return a.Inventory[kind] + Stored(w, a, kind)
}

// Owned is all the goods that a has. It is his pack itself when nothing is on a shelf, so
// the caller must not write into it.
func Owned(w *World, a *Actor) map[ItemKind]int {
	stored := shelved(w, a)
	if stored == nil {
		return a.Inventory
	}
	return addGoods(a.Inventory, stored)
}

// Owned is all the goods that he has, in his pack and on his shelf. The caller must not
// write into it.
func (s *ActorSnapshot) Owned() map[ItemKind]int {
	if len(s.Shelved) == 0 {
		return s.Inventory
	}
	return addGoods(s.Inventory, s.Shelved)
}

// withShelf is a as if all his goods were in his pack: for a question about his whole stock
// that is asked by handing over the person. It is a itself when nothing is on a shelf. To be
// read, never changed.
func withShelf(w *World, a *Actor) *Actor {
	if shelfOf(w, a) == nil {
		return a
	}
	whole := *a
	whole.Inventory = Owned(w, a)
	return &whole
}

// WithShelf is withShelf for a snapshot.
func (s *ActorSnapshot) WithShelf() *ActorSnapshot {
	if s == nil || len(s.Shelved) == 0 {
		return s
	}
	whole := *s
	whole.Inventory, whole.Shelved = s.Owned(), nil
	return &whole
}

func addGoods(a, b map[ItemKind]int) map[ItemKind]int {
	out := make(map[ItemKind]int, len(a)+len(b))
	maps.Copy(out, a)
	for kind, n := range b {
		out[kind] += n
	}
	return out
}

// reconcileStores puts away the goods of whoever has left his post since the last command,
// and gives them back to whoever has come to it. MUST run on the world goroutine.
func (w *World) reconcileStores() {
	for id, obj := range w.VillageObjects {
		if obj == nil || obj.Store == nil {
			continue
		}
		owner := w.Actors[obj.Store.Owner]
		switch {
		case owner == nil && w.AwayActors[obj.Store.Owner] != nil:
			// In another village: the shop waits for him.
		case owner == nil:
			log.Printf("sim/store: the owner %s of the goods at %s is gone, and %d kinds of goods with him", obj.Store.Owner, id, len(obj.Store.Goods))
			obj.Store = nil
		case storeOf(w, owner) != obj:
			log.Printf("sim/store: %s is no store of %s any more, he gets his goods back", id, owner.DisplayName)
			takeBack(owner, obj)
		}
	}
	for id, a := range w.Actors {
		obj := storeOf(w, a)
		if obj == nil || obj.Store != nil && obj.Store.Owner != id {
			// No store, or one with the goods of its last owner, who is on a journey. Until he is
			// back and has them, the new one carries his own.
			delete(w.atStore, id)
			continue
		}
		pin, ok := effectiveObjectLoiterTile(w, obj.ID)
		switch here := AtBusiness(a.Pos, a.InsideStructureID, obj.ID, pin, ok); {
		case here:
			takeBack(a, obj)
			if w.atStore == nil {
				w.atStore = map[ActorID]VillageObjectID{}
			}
			w.atStore[id] = obj.ID
		case w.atStore[id] == obj.ID:
			delete(w.atStore, id)
			putAway(w, a, obj)
		default:
			delete(w.atStore, id) // he was at the shop that he had before
		}
	}
}

// putAway puts the goods of a's trade on the shelf of obj, but for what he takes along.
func putAway(w *World, a *Actor, obj *VillageObject) {
	along := takenAlong(w, a)
	for kind := range shelfKinds(w, a) {
		if n := a.Inventory[kind] - along[kind]; n > 0 {
			shelve(a, obj, kind, n)
		}
	}
}

// shelfKinds are the goods of a's trade that he holds: what he makes, gathers or buys in for
// it. All of a distributor's goods are that. The rest is his own and stays with him.
func shelfKinds(w *World, a *Actor) map[ItemKind]bool {
	trade := map[ItemKind]bool{}
	for _, e := range a.RestockPolicy.ProduceEntries() {
		trade[e.Item] = true
	}
	for _, e := range a.RestockPolicy.ForageEntries() {
		trade[e.Item] = true
	}
	for _, e := range EffectiveBuyEntries(w.Recipes, a.RestockPolicy) {
		trade[e.Item] = true
	}
	all := ActorIsDistributor(w.VillageObjects, a.WorkStructureID)
	out := map[ItemKind]bool{}
	for kind, n := range a.Inventory {
		if n > 0 && (all || trade[kind]) && !(kind == TallowCandleKind && a.Inventory[HornLanternKind] > 0) {
			out[kind] = true
		}
	}
	return out
}

// takenAlong is how many of each good of his trade somebody takes when he leaves his shop:
//
//   - what a buyer is owed on a finished order, so that he can hand it over where they meet;
//   - the coat on his back, and whatever else he wears or carries lit;
//   - with fewer than storePurseWorth coins, wares to pay with for the rest: goods that he
//     makes or gathers, can spare, and that change hands. The dearest first, and at least
//     one, also when one is worth more than that.
func takenAlong(w *World, a *Actor) map[ItemKind]int {
	along := ReadyOrderQtyBySeller(w.Orders, a.ID)
	if along == nil {
		along = map[ItemKind]int{}
	}
	for kind := range a.Inventory {
		if def := w.ItemKinds[kind]; def != nil && def.WearMinutes > 0 && !ActorIsDistributor(w.VillageObjects, a.WorkStructureID) {
			along[kind]++
		}
	}
	for _, kind := range a.Wearing {
		along[kind] = max(along[kind], 1)
	}
	short := float64(storePurseWorth - a.Coins)
	if short <= 0 {
		return along
	}
	type ware struct {
		kind  ItemKind
		spare int
		price float64
	}
	var wares []ware
	spokenFor := SpokenFor(w.ItemKinds, w.Recipes, LiveBarterHolder(w, a))
	for kind := range a.Inventory {
		price := w.Environment.MarketPrices[kind].Price
		if r := w.Recipes[kind]; price <= 0 && r != nil {
			price = float64(r.WholesalePrice)
		}
		spare := SpareQty(a.Inventory, spokenFor, kind)
		if price > 0 && spare > 0 && KindBarterable(w.ItemKinds[kind]) && FirstHandSupplier(w.VillageObjects, a.WorkStructureID, a.RestockPolicy, kind) {
			wares = append(wares, ware{kind, spare, price})
		}
	}
	slices.SortFunc(wares, func(x, y ware) int {
		return cmp.Or(cmp.Compare(y.price, x.price), cmp.Compare(x.kind, y.kind))
	})
	for _, x := range wares {
		for ; x.spare > 0 && short > 0; x.spare-- {
			along[x.kind]++
			short -= x.price
		}
	}
	return along
}

// shelve moves n of kind from a's pack to the shelf of obj. Fresh units go before worn ones,
// and the one in use goes only with the last.
func shelve(a *Actor, obj *VillageObject, kind ItemKind, n int) {
	n = min(n, a.Inventory[kind])
	if n <= 0 {
		return
	}
	if obj.Store == nil {
		obj.Store = &ObjectStore{Owner: a.ID, Goods: map[ItemKind]StoredGood{}}
	}
	g := obj.Store.Goods[kind]
	if g.Qty == 0 {
		g.Bought = a.BoughtFrom[kind]
	} else if g.Bought != a.BoughtFrom[kind] {
		g.Bought = Purchase{}
	}
	g.Qty += n
	if n == a.Inventory[kind] {
		g.Spares = append(g.Spares, a.WornSpares[kind]...)
		if g.ToolLeft+g.GarmentLeft == 0 {
			g.ToolLeft, g.GarmentLeft = a.ToolWear[kind], a.GarmentWear[kind]
		} else if left := a.ToolWear[kind] + a.GarmentWear[kind]; left > 0 {
			g.Spares = append(g.Spares, left)
		}
		a.removeStock(kind)
	} else {
		// Those that stay: the one in use, and as many worn ones as the rest needs.
		stay := a.Inventory[kind] - n
		if a.ToolWear[kind]+a.GarmentWear[kind] > 0 {
			stay--
		}
		if spares := a.WornSpares[kind]; len(spares) > stay {
			g.Spares = append(g.Spares, spares[stay:]...)
			a.WornSpares[kind] = slices.Clone(spares[:stay])
		}
		a.Inventory[kind] -= n
	}
	obj.Store.Goods[kind] = g
}

// takeBack puts everything on the shelf of obj into the pack of a.
func takeBack(a *Actor, obj *VillageObject) {
	if obj.Store == nil {
		return
	}
	for kind, g := range obj.Store.Goods {
		unshelve(a, g, kind, g.Qty)
	}
	obj.Store = nil
}

// drawStored brings goods from a's shelf into his pack until he has need of kind there, for
// what the engine settles while he is out, such as the wage of a hand whose work is done. It
// returns how many it brought.
func drawStored(w *World, a *Actor, kind ItemKind, need int) int {
	s := shelfOf(w, a)
	if s == nil {
		return 0
	}
	g := s.Goods[kind]
	n := min(need-a.Inventory[kind], g.Qty)
	if n <= 0 {
		return 0
	}
	if g = unshelve(a, g, kind, n); g.Qty > 0 {
		s.Goods[kind] = g
	} else {
		delete(s.Goods, kind)
	}
	return n
}

// unshelve moves n units of g into a's pack and returns what stays on the shelf. Fresh units
// go first here too.
func unshelve(a *Actor, g StoredGood, kind ItemKind, n int) StoredGood {
	if n <= 0 {
		return g
	}
	inUse := 0
	if g.ToolLeft+g.GarmentLeft > 0 {
		inUse = 1
	}
	var worn []int
	all := n >= g.Qty
	if stay := g.Qty - n - inUse; all {
		worn, g.Spares = g.Spares, nil
	} else if len(g.Spares) > stay {
		worn = slices.Clone(g.Spares[max(stay, 0):])
		g.Spares = slices.Clone(g.Spares[:max(stay, 0)])
	}
	free := a.ToolWear[kind]+a.GarmentWear[kind] == 0
	if all && inUse == 1 && !free {
		worn = append(worn, g.ToolLeft+g.GarmentLeft)
	}
	a.putBack(kind, n, worn, g.Bought)
	if all && inUse == 1 && free {
		if g.ToolLeft > 0 {
			if a.ToolWear == nil {
				a.ToolWear = map[ItemKind]int{}
			}
			a.ToolWear[kind] = g.ToolLeft
		} else {
			if a.GarmentWear == nil {
				a.GarmentWear = map[ItemKind]int{}
			}
			a.GarmentWear[kind] = g.GarmentLeft
		}
	}
	g.Qty -= n
	return g
}
