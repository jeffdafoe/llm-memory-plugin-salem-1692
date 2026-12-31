package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"
)

// storeVillage has John's tavern, which keeps a store, and a square far from it. He makes
// stew and ale and buys meat for the stew.
func storeVillage(coins int, pack map[ItemKind]int) (*World, *Actor, *VillageObject) {
	w := NewWorld(Repository{})
	zero := 0
	tavern := &VillageObject{ID: "tavern", AssetID: "tavern", DisplayName: "Tavern", OwnerActorID: "john", Tags: []string{TagStore, TagBusiness}, LoiterOffsetX: &zero, LoiterOffsetY: &zero}
	john := &Actor{ID: "john", Kind: KindNPCStateful, DisplayName: "John Ellis", WorkStructureID: "tavern", InsideStructureID: "tavern", Coins: coins, Goods: GoodsOf(maps.Clone(pack)),
		RestockPolicy: &RestockPolicy{Restock: []RestockEntry{{Item: "stew", Source: RestockSourceProduce, Max: 30}, {Item: "ale", Source: RestockSourceProduce, Max: 20}, {Item: "iron", Source: RestockSourceProduce, Max: 10}, {Item: "meat", Source: RestockSourceBuy, Max: 12}, {Item: "coat", Source: RestockSourceBuy, Max: 3}}}}
	w.Assets = map[AssetID]*Asset{"tavern": {ID: "tavern"}}
	w.VillageObjects = map[VillageObjectID]*VillageObject{"tavern": tavern}
	w.Actors = map[ActorID]*Actor{"john": john}
	w.ItemKinds = map[ItemKind]*ItemKindDef{"stew": {Name: "stew", Category: ItemCategoryFood}, "ale": {Name: "ale", Category: ItemCategoryDrink, Capabilities: []string{"portable"}},
		"iron": {Name: "iron", Capabilities: []string{"portable"}}, "meat": {Name: "meat", Capabilities: []string{"portable"}}, "coat": {Name: "coat", WearMinutes: 600, Capabilities: []string{"portable"}}, "charm": {Name: "charm", Capabilities: []string{"portable"}}}
	w.Recipes = map[ItemKind]*ItemRecipe{"iron": {OutputItem: "iron", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 5, RetailPrice: 5}, "ale": {OutputItem: "ale", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 2}}
	w.reconcileStores()
	return w, john, tavern
}

func out(w *World, a *Actor) {
	a.InsideStructureID, a.Pos = "", TilePos{X: 50, Y: 50}
	w.reconcileStores()
}
func back(w *World, a *Actor) { a.InsideStructureID = "tavern"; w.reconcileStores() }

// He goes out: the goods of his trade stay, his own things and one coat go with him. Back at
// his post he has all of it again.
func TestAKeepersGoodsStayInHisShop(t *testing.T) {
	pack := map[ItemKind]int{"stew": 27, "ale": 20, "meat": 4, "coat": 3, "charm": 1}
	w, john, tavern := storeVillage(100, pack)
	john.Goods = john.Goods.WithGarmentWear(map[ItemKind]int{"coat": 90})
	john.Goods = john.Goods.WithSpares(map[ItemKind][]int{"coat": {200}})
	john.Goods = john.Goods.WithBought(map[ItemKind]Purchase{"meat": {Seller: "Elizabeth Ellis", At: time.Unix(1000, 0)}})
	before, _ := json.Marshal(john.Goods.Rows())
	out(w, john)
	if want := (map[ItemKind]int{"coat": 1, "charm": 1}); !maps.Equal(john.Goods.Counts(), want) || john.Goods.Row("coat").GarmentLeft != 90 {
		t.Errorf("he carries %v (coat %d), want %v and the coat that he wears", john.Goods.Counts(), john.Goods.Row("coat").GarmentLeft, want)
	}
	if got, want := tavern.Store.Counts(), (map[ItemKind]int{"stew": 27, "ale": 20, "meat": 4, "coat": 2}); !maps.Equal(got, want) {
		t.Errorf("on the shelf %v, want %v", got, want)
	}
	if !maps.Equal(Owned(w, john).Counts(), pack) || OwnedQty(w, john, "stew") != 27 {
		t.Errorf("he owns %v, want %v", Owned(w, john).Counts(), pack)
	}
	back(w, john)
	if after, _ := json.Marshal(john.Goods.Rows()); string(after) != string(before) || tavern.Store != nil {
		t.Errorf("back again he has\n%s\nwant\n%s", after, before)
	}
}

// With few coins he takes wares to pay with, up to storePurseWorth with his coins.
func TestHeTakesWaresToPayWith(t *testing.T) {
	for _, c := range []struct {
		coins int
		pack  map[ItemKind]int
		want  map[ItemKind]int
	}{
		{0, map[ItemKind]int{"iron": 10, "ale": 9}, map[ItemKind]int{"iron": 3}},          // 3 x 5
		{4, map[ItemKind]int{"iron": 10, "ale": 9}, map[ItemKind]int{"iron": 3}},          // 11 short: a part of a bar is a bar
		{0, map[ItemKind]int{"iron": 2, "ale": 9}, map[ItemKind]int{"iron": 2, "ale": 3}}, // the dearest first
		{0, map[ItemKind]int{"meat": 9, "stew": 9}, map[ItemKind]int{}},                   // makings, and a good without a price
		{15, map[ItemKind]int{"iron": 10}, map[ItemKind]int{}},
	} {
		w, john, _ := storeVillage(c.coins, c.pack)
		out(w, john)
		if !maps.Equal(john.Goods.Counts(), c.want) {
			t.Errorf("with %d coins and %v he takes %v, want %v", c.coins, c.pack, john.Goods.Counts(), c.want)
		}
	}
}

// What a buyer is owed on a finished order goes with him.
func TestOwedGoodsGoWithHim(t *testing.T) {
	w, john, _ := storeVillage(100, map[ItemKind]int{"ale": 20})
	w.Orders = map[OrderID]*Order{1: {ID: 1, State: OrderStateReady, SellerID: "john", BuyerID: "ezekiel", ConsumerIDs: []ActorID{"ezekiel"}, Item: "ale", Qty: 4}}
	out(w, john)
	if john.Goods.Count("ale") != 4 || Stored(w, john, "ale") != 16 {
		t.Errorf("he carries %d ale and %d are on the shelf, want 4 and 16", john.Goods.Count("ale"), Stored(w, john, "ale"))
	}
}

// The goods always find their way back to their owner.
func TestTheShelfGivesTheGoodsBack(t *testing.T) {
	pack := map[ItemKind]int{"ale": 20}
	for name, change := range map[string]func(w *World, john *Actor, tavern *VillageObject){
		"the tag is taken off":      func(w *World, john *Actor, tavern *VillageObject) { tavern.Tags = []string{TagBusiness} },
		"the shop has a new owner":  func(w *World, john *Actor, tavern *VillageObject) { tavern.OwnerActorID = "hannah" },
		"he works at another place": func(w *World, john *Actor, tavern *VillageObject) { john.WorkStructureID = "inn" },
	} {
		w, john, tavern := storeVillage(100, pack)
		w.Actors["hannah"] = &Actor{ID: "hannah", Kind: KindNPCStateful, WorkStructureID: "tavern"}
		out(w, john)
		change(w, john, tavern)
		w.reconcileStores()
		if !maps.Equal(john.Goods.Counts(), pack) || tavern.Store != nil || w.Actors["hannah"].Goods.Len() > 0 {
			t.Errorf("%s: he has %v, the shelf %v", name, john.Goods.Counts(), tavern.Store)
		}
	}
	// In another village: the shop waits.
	w, john, tavern := storeVillage(100, pack)
	out(w, john)
	delete(w.Actors, "john")
	w.AwayActors = map[ActorID]*Actor{"john": john}
	w.reconcileStores()
	if tavern.Store == nil {
		t.Fatal("the goods of a man on a journey are gone")
	}
	w.AwayActors, w.Actors["john"] = nil, john
	back(w, john)
	if !maps.Equal(john.Goods.Counts(), pack) {
		t.Errorf("home again he has %v", john.Goods.Counts())
	}
}

// Somebody else's shop, a player's, or one without the tag keeps nothing.
func TestWhoHasNoStore(t *testing.T) {
	for name, change := range map[string]func(john *Actor, tavern *VillageObject){
		"no tag":   func(john *Actor, tavern *VillageObject) { tavern.Tags = nil },
		"a hand":   func(john *Actor, tavern *VillageObject) { tavern.OwnerActorID = "hannah" },
		"a player": func(john *Actor, tavern *VillageObject) { john.Kind = KindPC },
		"no shop":  func(john *Actor, tavern *VillageObject) { john.WorkStructureID = "" },
	} {
		w, john, tavern := storeVillage(100, map[ItemKind]int{"ale": 20})
		change(john, tavern)
		out(w, john)
		if john.Goods.Count("ale") != 20 || tavern.Store != nil {
			t.Errorf("%s: he carries %v, the shelf %v", name, john.Goods.Counts(), tavern.Store)
		}
	}
}

// The wage of a hand whose work ends while the keeper is out is drawn from the shelf.
func TestDrawStored(t *testing.T) {
	w, john, tavern := storeVillage(100, map[ItemKind]int{"ale": 20})
	out(w, john)
	if n := drawStored(w, john, "ale", 5); n != 5 {
		t.Errorf("it brought %d, want 5", n)
	}
	shelve(john, tavern, "ale", 5) // and back, as when a journey is refused
	if john.Goods.Len() != 0 || Stored(w, john, "ale") != 20 {
		t.Errorf("put back he carries %v, the shelf has %d", john.Goods.Counts(), Stored(w, john, "ale"))
	}
	drawStored(w, john, "ale", 5)
	if n := drawStored(w, john, "ale", 5); n != 0 { // he has them
		t.Errorf("a second time it brought %d", n)
	}
	if john.Goods.Count("ale") != 5 || Stored(w, john, "ale") != 15 {
		t.Errorf("%d and %d, want 5 and 15", john.Goods.Count("ale"), Stored(w, john, "ale"))
	}
	w.reconcileStores()
	if john.Goods.Count("ale") != 5 {
		t.Error("what he draws is put away again while he is out")
	}
	drawStored(w, john, "ale", 99)
	if john.Goods.Count("ale") != 20 || tavern.Store.Goods.Len() != 0 {
		t.Errorf("%v, shelf %v", john.Goods.Counts(), tavern.Store)
	}
}

// He hires while he is out, for goods that are at his shop, and the hand gets them when the
// work is done.
func TestAWageFromTheShelf(t *testing.T) {
	w, john, _ := storeVillage(100, map[ItemKind]int{"ale": 20})
	anne := &Actor{ID: "anne", Kind: KindNPCShared, DisplayName: "Anne Walker"}
	w.Actors["anne"] = anne
	out(w, john)
	offer := &LaborOffer{ID: 1, WorkerID: "anne", EmployerID: "john", Reward: 2, RewardItems: []ItemKindQty{{Kind: "ale", Qty: 3}}, State: LaborStateWorking}
	w.LaborLedger = map[LaborID]*LaborOffer{1: offer}
	if !employerCanCoverLaborReward(w, john, offer) {
		t.Fatal("he cannot hire for the ale on his shelf")
	}
	settleCompletedLabor(w, offer, time.Unix(5000, 0))
	if anne.Goods.Count("ale") != 3 || anne.Coins != 2 || OwnedQty(w, john, "ale") != 17 || john.Coins != 98 {
		t.Errorf("she has %v and %d coins, he owns %d ale and %d coins", anne.Goods.Counts(), anne.Coins, OwnedQty(w, john, "ale"), john.Coins)
	}
}

// A wage that he cannot pay in full moves nothing.
func TestAnUnpaidWageMovesNothing(t *testing.T) {
	w, john, tavern := storeVillage(1, map[ItemKind]int{"ale": 20, "stew": 5})
	w.Actors["anne"] = &Actor{ID: "anne", Kind: KindNPCShared}
	out(w, john)
	pack, shelf := maps.Clone(john.Goods.Counts()), tavern.Store.Counts()
	settleCompletedLabor(w, &LaborOffer{ID: 1, WorkerID: "anne", EmployerID: "john", Reward: 5, RewardItems: []ItemKindQty{{Kind: "ale", Qty: 15}}, State: LaborStateWorking}, time.Unix(5000, 0))
	if !maps.Equal(john.Goods.Counts(), pack) || !maps.Equal(tavern.Store.Counts(), shelf) || john.Coins != 1 || w.Actors["anne"].Goods.Len() > 0 {
		t.Errorf("he carries %v (before %v), the shelf has %v (before %v)", john.Goods.Counts(), pack, tavern.Store.Counts(), shelf)
	}
}

// The shop gets a new keeper while the old one is in another village. Neither gets the goods
// of the other, and both have their own when he is back.
func TestANewKeeperAndTheGoodsOfTheOldOne(t *testing.T) {
	w, john, tavern := storeVillage(100, map[ItemKind]int{"ale": 20})
	hannah := &Actor{ID: "hannah", Kind: KindNPCStateful, Coins: 100, WorkStructureID: "tavern", RestockPolicy: john.RestockPolicy, Goods: GoodsOf(map[ItemKind]int{"ale": 3})}
	out(w, john)
	delete(w.Actors, "john")
	w.AwayActors = map[ActorID]*Actor{"john": john}
	w.Actors["hannah"], tavern.OwnerActorID = hannah, "hannah"
	back(w, hannah)
	out(w, hannah)
	if hannah.Goods.Count("ale") != 3 || tavern.Store == nil || tavern.Store.Owner != "john" || tavern.Store.Goods.Count("ale") != 20 {
		t.Fatalf("she carries %v, the shelf is %+v", hannah.Goods.Counts(), tavern.Store)
	}
	w.AwayActors, w.Actors["john"] = nil, john
	w.reconcileStores()
	if john.Goods.Count("ale") != 20 || hannah.Goods.Count("ale") != 3 {
		t.Errorf("he has %v and she %v, want 20 and 3", john.Goods.Counts(), hannah.Goods.Counts())
	}
	back(w, hannah)
	out(w, hannah)
	if Stored(w, hannah, "ale") != 3 {
		t.Errorf("her ale is not on the shelf: %v", hannah.Goods.Counts())
	}
}

// Somebody who gets another shop has not left that one: he was never in it.
func TestAnotherShopIsNotLeft(t *testing.T) {
	w, john, _ := storeVillage(100, map[ItemKind]int{"ale": 20})
	zero := 0
	inn := &VillageObject{ID: "inn", AssetID: "tavern", DisplayName: "Inn", OwnerActorID: "john", Tags: []string{TagStore}, LoiterOffsetX: &zero, LoiterOffsetY: &zero, Pos: TilePos{X: 200, Y: 200}.Center()}
	w.VillageObjects["inn"], john.WorkStructureID = inn, "inn"
	w.reconcileStores()
	if john.Goods.Count("ale") != 20 || inn.Store != nil {
		t.Errorf("he carries %v, the Inn has %v", john.Goods.Counts(), inn.Store)
	}
}

// Whatever he does, in whatever order, with a save and a load at any moment: no good is lost
// or doubled, and no worn unit either.
func TestNoGoodIsLostOrDoubled(t *testing.T) {
	kinds := []ItemKind{"stew", "ale", "iron", "meat", "coat", "charm"}
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 1))
		w, john, tavern := storeVillage(r.IntN(20), map[ItemKind]int{"stew": 9, "ale": 9, "iron": 9, "meat": 9, "coat": 3, "charm": 2})
		john.Goods = john.Goods.WithGarmentWear(map[ItemKind]int{"coat": 50})
		john.Goods = john.Goods.WithSpares(map[ItemKind][]int{"coat": {300, 200}})
		have := maps.Clone(john.Goods.Counts())
		worn := []int{50, 200, 300}
		var did []string
		for range 40 {
			kind := kinds[r.IntN(len(kinds))]
			switch act := r.IntN(6); act {
			case 0:
				out(w, john)
				did = append(did, "out")
			case 1:
				back(w, john)
				did = append(did, "back")
			case 2:
				n := 1 + r.IntN(3)
				john.Goods.Add(kind, n)
				have[kind] += n
				did = append(did, fmt.Sprint("gets ", n, kind))
			case 3:
				if n := john.Goods.Count(kind); n > 0 && kind != "coat" {
					n = 1 + r.IntN(n)
					john.Goods.Take(kind, n)
					have[kind] -= n
					did = append(did, fmt.Sprint("sells ", n, kind))
				}
			case 4:
				drawStored(w, john, kind, r.IntN(6))
				did = append(did, "draws "+string(kind))
			case 5: // a restart: who was at his post is forgotten, and the shelf goes through JSON
				w.atStore = nil // and Run fills it from where they are
				if tavern.Store != nil {
					b, err := json.Marshal(tavern.Store)
					if err != nil {
						t.Fatal(err)
					}
					tavern.Store = nil
					if err := json.Unmarshal(b, &tavern.Store); err != nil {
						t.Fatal(err)
					}
				}
				w.reconcileStores()
				did = append(did, "restart")
			}
			w.reconcileStores()
			left := append([]int{}, john.Goods.Row("coat").Spares...)
			if n := john.Goods.Row("coat").GarmentLeft; n > 0 {
				left = append(left, n)
			}
			if tavern.Store != nil {
				g := tavern.Store.Goods.Row("coat")
				left = append(left, g.Spares...)
				if g.GarmentLeft > 0 {
					left = append(left, g.GarmentLeft)
				}
			}
			slices.Sort(left)
			for _, k := range kinds {
				if OwnedQty(w, john, k) != have[k] || john.Goods.Count(k) < 0 {
					t.Fatalf("seed %d: %d %s, want %d, after %v", seed, OwnedQty(w, john, k), k, have[k], did)
				}
			}
			if !reflect.DeepEqual(left, worn) {
				t.Fatalf("seed %d: worn coats %v, want %v, after %v", seed, left, worn, did)
			}
		}
	}
}

func BenchmarkReconcileStores(b *testing.B) {
	w, john, tavern := storeVillage(100, map[ItemKind]int{"ale": 20})
	for i := range 700 {
		id := VillageObjectID(fmt.Sprint("o", i))
		w.VillageObjects[id] = &VillageObject{ID: id}
	}
	for i := range 50 {
		id := ActorID(fmt.Sprint("a", i))
		w.Actors[id] = &Actor{ID: id, Kind: KindNPCShared, WorkStructureID: "tavern"}
	}
	out(w, john)
	_ = tavern
	for b.Loop() {
		w.reconcileStores()
	}
}
