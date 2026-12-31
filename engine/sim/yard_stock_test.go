package sim

import "testing"

func heapAsset() *Asset {
	return &Asset{ID: "heap", States: []AssetState{
		{State: "full", Tags: []string{"stock-apples-30"}},
		{State: "empty", Tags: []string{"stock-apples-0"}},
		{State: "low", Tags: []string{"day-active", "stock-apples-1"}},
		{State: "half", Tags: []string{"stock-apples-15"}},
	}}
}

// The heap shows the highest state its owner's apples reach, in whatever order the
// states come.
func TestStockStateFollowsWhatTheOwnerHolds(t *testing.T) {
	for held, want := range map[int]string{0: "empty", 1: "low", 14: "low", 15: "half", 29: "half", 30: "full", 400: "full"} {
		if got := stockState(heapAsset(), GoodsOf(map[ItemKind]int{"apples": held, "cider": 99}), nil); got != want {
			t.Errorf("%d apples: %q, want %q", held, got, want)
		}
	}
	if got := stockState(&Asset{States: []AssetState{{State: "a", Tags: []string{"stock-", "stock-3", "stock-apples-x", "stock-apples--2", "berries"}}}}, GoodsOf(map[ItemKind]int{"apples": 5}), nil); got != "" {
		t.Errorf("malformed tags gave the state %q", got)
	}
}

func TestStockTagOfAGoodWithAHyphen(t *testing.T) {
	got, ok := parseStockTag("stock-red-apples-4", "s")
	if !ok || got.item != "red-apples" || got.least != 4 {
		t.Errorf("got %+v %v", got, ok)
	}
}

// A stack at the sawmill shows how its owner stands by his own limit: full when no batch
// fits any more, and for what he buys from two thirds on.
func TestAStackShowsItsOwnersOwnTier(t *testing.T) {
	w := NewWorld(Repository{})
	w.Recipes = map[ItemKind]*ItemRecipe{"board": {OutputQty: 4}, "log": {OutputQty: 1}}
	w.Assets = map[AssetID]*Asset{}
	for _, good := range []string{"board", "log"} {
		w.Assets[AssetID(good)] = &Asset{ID: AssetID(good), States: []AssetState{
			{State: "default", Tags: []string{"stock-" + good + "-full"}}, {State: "low", Tags: []string{"stock-" + good + "-low"}},
			{State: "empty", Tags: []string{"stock-" + good + "-empty"}}, {State: "half", Tags: []string{"stock-" + good + "-half"}}}}
	}
	sawyer := &Actor{ID: "jotham"}
	w.Actors = map[ActorID]*Actor{"jotham": sawyer}
	entry := func(item ItemKind, from RestockSource, most int) RestockEntry {
		return RestockEntry{Item: item, Source: from, Max: most}
	}
	for _, c := range []struct {
		name  string
		entry RestockEntry
		want  map[int]string
	}{
		{"made", entry("board", RestockSourceProduce, 20), map[int]string{0: "empty", 1: "low", 6: "low", 7: "half", 16: "half", 17: "default", 30: "default"}},
		{"a smaller limit", entry("board", RestockSourceProduce, 12), map[int]string{4: "low", 5: "half", 8: "half", 9: "default"}},
		{"bought", entry("log", RestockSourceBuy, 24), map[int]string{0: "empty", 1: "low", 8: "low", 9: "half", 15: "half", 16: "default", 28: "default"}},
		{"no limit", entry("log", RestockSourceBuy, 0), map[int]string{0: "empty", 1: "half", 500: "half"}},
	} {
		sawyer.RestockPolicy = &RestockPolicy{Restock: []RestockEntry{c.entry}}
		for held, want := range c.want {
			sawyer.Goods = GoodsOf(map[ItemKind]int{c.entry.Item: held})
			stack := &VillageObject{ID: "s", AssetID: AssetID(c.entry.Item), CurrentState: "none", OwnerActorID: "jotham"}
			if refreshObjectStockState(w, stack); stack.CurrentState != want {
				t.Errorf("%s, %d held: %q, want %q", c.name, held, stack.CurrentState, want)
			}
		}
	}
	// A board that is sold and waits to be fetched still lies in the yard.
	sawyer.RestockPolicy = &RestockPolicy{Restock: []RestockEntry{entry("board", RestockSourceProduce, 20)}}
	sawyer.Goods = GoodsOf(map[ItemKind]int{"board": 17})
	w.Orders = map[OrderID]*Order{1: {ID: 1, State: OrderStateReady, SellerID: "jotham", Item: "board", Qty: 1, ConsumerIDs: []ActorID{"lewis"}}}
	sold := &VillageObject{ID: "b", AssetID: "board", CurrentState: "none", OwnerActorID: "jotham"}
	refreshObjectStockState(w, sold)
	if free := productionCapStock(w, sawyer, "board"); free != 16 || sold.CurrentState != "default" {
		t.Errorf("17 boards, one of them sold: %d free and the stack %q, want 16 and full", free, sold.CurrentState)
	}
	// Somebody without a trade in it, and nobody at all.
	sawyer.RestockPolicy = nil
	sawyer.Goods = GoodsOf(map[ItemKind]int{"log": 3})
	kept := &VillageObject{ID: "k", AssetID: "log", CurrentState: "none", OwnerActorID: "jotham"}
	orphan := &VillageObject{ID: "o", AssetID: "log", CurrentState: "default"}
	refreshObjectStockState(w, kept)
	refreshObjectStockState(w, orphan)
	if kept.CurrentState != "half" || orphan.CurrentState != "empty" {
		t.Errorf("without a trade %q, without an owner %q", kept.CurrentState, orphan.CurrentState)
	}
}

// On the minute sweep the heap follows its owner, and one without an owner is bare.
func TestTheSweepShowsTheHeap(t *testing.T) {
	w := NewWorld(Repository{})
	w.Assets = map[AssetID]*Asset{"heap": heapAsset()}
	heap := &VillageObject{ID: "h", AssetID: "heap", CurrentState: "empty", OwnerActorID: "reuben"}
	orphan := &VillageObject{ID: "o", AssetID: "heap", CurrentState: "full"}
	plain := &VillageObject{ID: "p", AssetID: "none", CurrentState: "default"}
	w.VillageObjects = map[VillageObjectID]*VillageObject{"h": heap, "o": orphan, "p": plain}
	w.Actors = map[ActorID]*Actor{"reuben": {ID: "reuben", Goods: GoodsOf(map[ItemKind]int{"apples": 16})}}
	for _, obj := range w.VillageObjects {
		refreshObjectStockState(w, obj)
	}
	if heap.CurrentState != "half" || orphan.CurrentState != "empty" || plain.CurrentState != "default" {
		t.Errorf("heap %q, without an owner %q, plain %q", heap.CurrentState, orphan.CurrentState, plain.CurrentState)
	}
}

func TestKegsKeptCountsThoseWhoWorkThere(t *testing.T) {
	keg := func(kind ActorKind, work StructureID, n int) *ActorSnapshot {
		return &ActorSnapshot{Kind: kind, WorkStructureID: work, Goods: GoodsOf(map[ItemKind]int{CiderKeg: n})}
	}
	snap := &Snapshot{Actors: map[ActorID]*ActorSnapshot{
		"reuben": keg(KindNPCStateful, "mill", 7), "helper": keg(KindNPCShared, "mill", 2),
		"inn": keg(KindNPCShared, "inn", 4), "player": keg(KindPC, "mill", 9), "gone": nil,
	}}
	if got := KegsKept(snap, "mill"); got != 9 {
		t.Errorf("%d kegs, want 9", got)
	}
	if KegsKept(snap, "") != 0 || KegsKept(nil, "mill") != 0 {
		t.Error("no structure or no snapshot must count none")
	}
}
