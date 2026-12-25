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
		if got := stockState(heapAsset(), map[ItemKind]int{"apples": held, "cider": 99}); got != want {
			t.Errorf("%d apples: %q, want %q", held, got, want)
		}
	}
	if got := stockState(&Asset{States: []AssetState{{State: "a", Tags: []string{"stock-", "stock-3", "stock-apples-x", "stock-apples--2", "berries"}}}}, map[ItemKind]int{"apples": 5}); got != "" {
		t.Errorf("malformed tags gave the state %q", got)
	}
}

func TestStockTagOfAGoodWithAHyphen(t *testing.T) {
	got, ok := parseStockTag("stock-red-apples-4", "s")
	if !ok || got.item != "red-apples" || got.least != 4 {
		t.Errorf("got %+v %v", got, ok)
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
	w.Actors = map[ActorID]*Actor{"reuben": {ID: "reuben", Inventory: map[ItemKind]int{"apples": 16}}}
	for _, obj := range w.VillageObjects {
		refreshObjectStockState(w, obj)
	}
	if heap.CurrentState != "half" || orphan.CurrentState != "empty" || plain.CurrentState != "default" {
		t.Errorf("heap %q, without an owner %q, plain %q", heap.CurrentState, orphan.CurrentState, plain.CurrentState)
	}
}

func TestKegsKeptCountsThoseWhoWorkThere(t *testing.T) {
	keg := func(kind ActorKind, work StructureID, n int) *ActorSnapshot {
		return &ActorSnapshot{Kind: kind, WorkStructureID: work, Inventory: map[ItemKind]int{CiderKeg: n}}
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
