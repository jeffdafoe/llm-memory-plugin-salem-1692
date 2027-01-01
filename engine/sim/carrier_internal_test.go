package sim

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// carrier_internal_test.go — LLM-1713. The street of cart_round_internal_test.go with the
// cider mill where the sawmill is: Reuben keeps it, Jerusha lives in his house and works for
// nobody, and the Inn and the Tavern tap kegs.

const pack = CartID("packhorse")

var tenOClock = time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

func ciderStreet(t *testing.T) *World {
	t.Helper()
	w := roundVillage(t)
	w.Environment.Carts = nil
	for from, to := range map[ActorID]ActorID{"jotham": "reuben", "enos": "jerusha"} {
		a := w.Actors[from]
		delete(w.Actors, from)
		a.ID, a.DisplayName, a.HomeStructureID = to, string(to), "cottage"
		w.Actors[to] = a
	}
	reuben, jerusha := w.Actors["reuben"], w.Actors["jerusha"]
	jerusha.WorkStructureID = ""
	reuben.Goods = GoodsOf(map[ItemKind]int{CiderKeg: 10, CiderItemKind: 30})
	reuben.RestockPolicy = &RestockPolicy{Restock: []RestockEntry{{Item: CiderItemKind, Source: RestockSourceProduce, Max: 30}, {Item: CiderKeg, Source: RestockSourceProduce, Max: 45}}}
	w.Structures["mill"].DisplayName = "Cider Mill"
	w.ItemKinds[CiderKeg] = &ItemKindDef{Name: CiderKeg, DisplayLabelSingular: "keg of cider", DisplayLabelPlural: "kegs of cider", Capabilities: []string{"portable"}, CarryMax: 1}
	w.ItemKinds[CiderItemKind] = &ItemKindDef{Name: CiderItemKind, DisplayLabelSingular: "mug of cider", DisplayLabelPlural: "mugs of cider", Capabilities: []string{"portable"}, CarryMax: 12}
	w.Recipes = map[ItemKind]*ItemRecipe{CiderItemKind: {OutputItem: CiderItemKind, OutputQty: 20, RateQty: 40, RatePerHours: 1, Inputs: []RecipeInput{{Item: CiderKeg, Qty: 1}}}}
	for _, id := range []ActorID{"hannah", "john"} {
		w.Actors[id].RestockPolicy = tapsKegs()
	}
	mustRun(t, w, PlaceCart(Cart{ID: pack, Kind: CartKindPack, Owner: "reuben", At: cartTile(8, 5), Facing: "east",
		Home: &CartStand{At: cartTile(8, 5), Facing: "east"}}, tenOClock))
	return w
}

func tapsKegs() *RestockPolicy {
	return &RestockPolicy{Restock: []RestockEntry{{Item: CiderItemKind, Source: RestockSourceProduce, Max: 25}, {Item: CiderKeg, Source: RestockSourceBuy, Max: 1}}}
}

func orderKeg(w *World, id OrderID, buyer ActorID, at time.Time) *Order {
	o := orderLoad(w, id, buyer, CiderKeg, 1, at)
	o.SellerID, o.Amount = "reuben", 42
	markFinishedOrders(w, "", at)
	return o
}

// A business never carries a keg off, wherever its keeper stands; anybody else may.
func TestKegIsBroughtToABusiness(t *testing.T) {
	w := ciderStreet(t)
	w.Actors["wendy"] = &Actor{ID: "wendy", Kind: KindPC, Pos: cartTile(9, 2)}
	w.Actors["trader"] = &Actor{ID: "trader", Kind: KindNPCStateful, Pos: cartTile(9, 2)}
	w.Environment.Carts[visitorCartID("trader")] = &Cart{ID: visitorCartID("trader"), Kind: CartKindHorse, Owner: "trader", Facing: "east"}
	for _, tc := range []struct {
		name   string
		buyer  ActorID
		kegs   int
		change func()
		want   LoadVerdict
	}{
		{"the tavernkeeper in his tavern", "john", 1, nil, LoadByCart},
		{"and at the mill", "john", 1, func() { w.Actors["john"].InsideStructureID = "mill" }, LoadByCart},
		{"two", "john", 2, nil, LoadByCart},
		{"more than hang on the horse", "john", 3, nil, LoadTooMuch},
		{"a player takes one away", "wendy", 1, nil, LoadCarried},
		{"and no second", "wendy", 2, nil, LoadTooMuch},
		{"a trader with a cart of his own", "trader", 1, nil, LoadCarried},
		{"one is on order", "john", 1, func() { orderKeg(w, 9, "john", tenOClock) }, LoadOnOrder},
		{"no packhorse in the village", "hannah", 1, func() { delete(w.Environment.Carts, pack) }, LoadCarried},
	} {
		if tc.change != nil {
			tc.change()
		}
		if got := loadsOfWorld(w).Judge(tc.buyer, "reuben", CiderKeg, tc.kegs, false); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestKegIsDueWhenTheMugsRunLow(t *testing.T) {
	keg := RestockEntry{Item: CiderKeg, Source: RestockSourceBuy, Max: 1}
	for _, tc := range []struct {
		kegs, mugs, coming, pct int
		want                    bool
	}{{0, 0, 0, 25, true}, {0, KegsRunLow, 0, 25, true}, {0, KegsRunLow + 1, 0, 25, false}, {1, 0, 0, 25, false}, {0, 0, 1, 25, false}, {0, 0, 0, 0, false}} {
		have := GoodsOf(map[ItemKind]int{CiderKeg: tc.kegs, CiderItemKind: tc.mugs})
		if got := RestockDue(tapsKegs(), keg, have.Count, tc.coming, tc.pct, 2); got != tc.want {
			t.Errorf("%+v: due %v", tc, got)
		}
	}
	// Everything else goes by the two batches as before.
	have := GoodsOf(map[ItemKind]int{"flour": 3})
	if !RestockDue(tapsKegs(), RestockEntry{Item: "flour", Max: 12}, have.Count, 0, 25, 4) || RestockDue(tapsKegs(), RestockEntry{Item: "flour", Max: 12}, have.Count, 1, 25, 4) {
		t.Error("flour no longer goes by its floor")
	}
}

// Two kegs at a time, the oldest orders first; the third goes on the next round, the same day.
func TestPackhorseRound(t *testing.T) {
	w := ciderStreet(t)
	first, second := orderKeg(w, 1, "john", tenOClock.Add(-2*time.Hour)), orderKeg(w, 2, "hannah", tenOClock.Add(-time.Hour))
	w.Actors["josiah"] = carter("josiah", 30, 2)
	w.Actors["josiah"].RestockPolicy, w.Actors["josiah"].WorkStructureID = tapsKegs(), "inn"
	w.Actors["josiah"].RecentActions = NewRingBuffer[Action](4)
	third := orderKeg(w, 3, "josiah", tenOClock.Add(-time.Hour))
	var loads []int
	now := liveOn(t, w, tenOClock, 8*time.Minute, func(time.Time) {
		c := w.Environment.Carts[pack]
		if n := c.Load["keg"]; len(loads) == 0 || loads[len(loads)-1] != n {
			loads = append(loads, n)
		}
		if c.Driver != "" && c.Driver != "jerusha" {
			t.Fatalf("%s leads it", c.Driver)
		}
	})
	if fmt.Sprint(loads) != "[2 1 0]" {
		t.Errorf("the kegs on it went %v", loads)
	}
	if first.State != OrderStateDelivered || second.State != OrderStateDelivered || third.State != OrderStateReady {
		t.Errorf("orders %s, %s, %s: want the first two brought", first.State, second.State, third.State)
	}
	c := w.Environment.Carts[pack]
	if !c.atHome() || c.Out || c.Upto != 0 || w.cartRounds[pack] != nil {
		t.Errorf("after the round it is %+v", c)
	}
	if john, jerusha, reuben := w.Actors["john"], w.Actors["jerusha"], w.Actors["reuben"]; john.Goods.Count(CiderKeg) != 1 || jerusha.Coins != 1+2*CartLoadFee || reuben.Coins != 5+2*40 {
		t.Errorf("John has %d kegs, Jerusha %d coins, Reuben %d", john.Goods.Count(CiderKeg), jerusha.Coins, reuben.Coins)
	}
	liveOn(t, w, now.Add(packhorseRests), 8*time.Minute, nil)
	if third.State != OrderStateDelivered {
		t.Errorf("the third keg is %s after the second round", third.State)
	}
}

func TestPackhorse_WhenItGoesAndWhoLeads(t *testing.T) {
	setOut := func(at time.Time) func(*World) {
		return func(w *World) {
			c := *w.Environment.Carts[pack]
			c.SetOut = at
			w.Environment.Carts = map[CartID]*Cart{pack: &c}
		}
	}
	for _, tc := range []struct {
		name   string
		at     time.Time
		change func(*World)
		leads  ActorID // "" : it stays
	}{
		{"in the morning", tenOClock, nil, "jerusha"},
		{"too early", tenOClock.Add(-2*time.Hour - 5*time.Minute), nil, ""},
		{"an hour before dusk", tenOClock.Add(8 * time.Hour), nil, ""},
		{"in a storm", tenOClock, func(w *World) { w.Environment.Weather = WeatherStorm }, ""},
		{"no keg ordered", tenOClock, func(w *World) { delete(w.Orders, 1) }, ""},
		{"she is at a job", tenOClock, func(w *World) { w.Actors["jerusha"].State = StateLaboring }, "reuben"},
		{"both are busy", tenOClock, func(w *World) {
			w.Actors["jerusha"].State, w.Actors["reuben"].State = StateLaboring, StateSleeping
		}, ""},
		{"it was out an hour ago", tenOClock, setOut(tenOClock.Add(-time.Hour)), "jerusha"},
		{"it has just been out", tenOClock, setOut(tenOClock.Add(-10 * time.Minute)), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := ciderStreet(t)
			orderKeg(w, 1, "john", tenOClock.Add(-3*time.Hour))
			if tc.change != nil {
				tc.change(w)
			}
			leads := ActorID("")
			liveOn(t, w, tc.at, 30*time.Second, func(time.Time) {
				if c := w.Environment.Carts[pack]; c.Driver != "" {
					leads = c.Driver
				}
			})
			if leads != tc.leads {
				t.Errorf("%q leads it, want %q", leads, tc.leads)
			}
		})
	}
}

// The ox cart and the packhorse each bring only their own goods, also from one yard.
func TestCarriersKeepToTheirGoods(t *testing.T) {
	w := ciderStreet(t)
	mustRun(t, w, PlaceCart(Cart{ID: ox, Kind: CartKindOx, Owner: "reuben", At: cartTile(16, 5), Facing: "east", Home: &CartStand{At: cartTile(16, 5), Facing: "east"}}, tenOClock))
	w.Actors["reuben"].Goods.Set("firewood", 20)
	keg, wood := orderKeg(w, 1, "john", tenOClock), orderLoad(w, 2, "john", "firewood", 10, tenOClock)
	wood.SellerID = "reuben"
	markFinishedOrders(w, "", tenOClock)
	if n := len(yardCarts(w)); n != 2 {
		t.Fatalf("%d carts go on rounds, want both", n)
	}
	for id, want := range map[CartID]*Order{pack: keg, ox: wood} {
		if got := cartLoads(w, w.Environment.Carts[id], false); !slices.Equal(got, []*Order{want}) {
			t.Errorf("%s brings %+v", id, got)
		}
	}
}

// A carter from out of town is not asked for what the village's own mill brings.
func TestCarterBringsNoKegs(t *testing.T) {
	w := ciderStreet(t)
	w.Settings.RestockReorderPct = 25
	w.ItemKinds["flour"] = &ItemKindDef{Name: "flour", Capabilities: []string{"portable"}}
	john := w.Actors["john"]
	john.BusinessownerState = &BusinessownerState{}
	john.RestockPolicy.Restock = append(john.RestockPolicy.Restock, RestockEntry{Item: "flour", Source: RestockSourceBuy, Max: 12})
	w.VillageObjects["tavern"].OwnerActorID = "john"
	var wants []ItemKind
	for _, d := range carterDemands(w) {
		if d.buyer.ID == "john" {
			wants = append(wants, d.item)
		}
	}
	if !slices.Equal(wants, []ItemKind{"flour"}) {
		t.Errorf("John wants %v of a carter, want flour alone", wants)
	}
}
