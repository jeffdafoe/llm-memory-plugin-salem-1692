package sim

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// town_wood_internal_test.go — LLM-1580. The street of cart_round_internal_test.go with a
// Meeting House between the Inn and the Tavern, whose constable keeps the town's fire.

const hall = StructureID("hall")

func townVillage(t *testing.T) *World {
	t.Helper()
	w := roundVillage(t)
	start, end := 8*60, 18*60
	gideon := carter("gideon", 37, 2)
	gideon.Attributes = map[string][]byte{AttrConstable: nil}
	gideon.WorkStructureID, gideon.InsideStructureID = hall, hall
	gideon.ScheduleStartMin, gideon.ScheduleEndMin = &start, &end
	gideon.Inventory, gideon.RecentActions = map[ItemKind]int{}, NewRingBuffer[Action](4)
	w.Actors[gideon.ID] = gideon
	w.Structures[hall] = &Structure{ID: hall, DisplayName: "Meeting House"}
	dx, dy := 1, 1
	w.VillageObjects[VillageObjectID(hall)] = &VillageObject{ID: VillageObjectID(hall), AssetID: "door", DisplayName: "Meeting House",
		Pos: cartTile(36, 2).Center(), LoiterOffsetX: &dx, LoiterOffsetY: &dy, Tags: []string{TagMeetingHouse, TagHearth}}
	w.Assets["pile"] = &Asset{ID: "pile", Category: "prop", States: []AssetState{
		{State: "default", Tags: []string{"stock-firewood-3"}}, {State: "low", Tags: []string{"stock-firewood-1"}}, {State: "empty", Tags: []string{"stock-firewood-0"}}}}
	w.VillageObjects["pile"] = &VillageObject{ID: "pile", AssetID: "pile", CurrentState: "empty", Pos: cartTile(40, 1).Center(), Tags: []string{TagTownWood}}
	w.Environment.TownChest = 500
	w.Environment.MarketPrices = map[ItemKind]MarketPrice{FirewoodItemKind: {Price: 1.39}}
	w.Settings.TownWoodLow, w.Settings.TownWoodFull = DefaultTownWoodLow, DefaultTownWoodFull
	w.Settings.PublicWorksChestReserve = 50
	w.Settings.HearthBurnMinutesPerWood, w.Settings.HearthMaxBankMinutes, w.Settings.HearthLowMinutes = 180, 720, 60
	return w
}

// woodAndCoins counts everything there is of both, wherever it is.
func woodAndCoins(w *World) (wood, coins int) {
	wood, coins = w.Environment.TownWood+townWoodOnCarts(w), w.Environment.TownChest
	for _, a := range w.Actors {
		wood += OwnedQty(w, a, FirewoodItemKind)
		coins += a.Coins
	}
	for _, o := range w.Orders {
		if o.State == OrderStateReady && o.CartFee > 0 {
			coins += o.Amount
		}
	}
	return wood, coins
}

// The town's wood goes with the Inn's load on one round, and each gets their own.
func TestTownWood_ComesWithTheCart(t *testing.T) {
	w := townVillage(t)
	inn := orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
	wood, coins := woodAndCoins(w)
	mostOnCart := 0
	liveOn(t, w, fourOClock, 10*time.Minute, func(time.Time) {
		mostOnCart = max(mostOnCart, w.Environment.Carts[ox].TownWood)
		if a, b := woodAndCoins(w); a != wood || b != coins {
			t.Fatalf("there were %d bundles and %d coins, now %d and %d", wood, coins, a, b)
		}
	})
	c, jotham, enos := w.Environment.Carts[ox], w.Actors["jotham"], w.Actors["enos"]
	if mostOnCart != 20 || w.Environment.TownWood != 20 || c.TownWood != 0 || !c.atHome() || len(c.Load) != 0 {
		t.Errorf("%d lay on the cart, %d are on the pile, the cart is %+v", mostOnCart, w.Environment.TownWood, c)
	}
	if inn.State != OrderStateDelivered || w.Actors["hannah"].Inventory["firewood"] != 10 || jotham.Inventory["firewood"] != 10 {
		t.Errorf("the Inn's load is %s; the Inn has %d, the yard %d", inn.State, w.Actors["hannah"].Inventory["firewood"], jotham.Inventory["firewood"])
	}
	// 1.39 is 2 whole coins: 40 for the wood. The load of the Inn: 6 and the fee.
	if jotham.Coins != 5+40+6 || enos.Coins != 1+2+2 || w.Environment.TownChest != 500-42 {
		t.Errorf("Jotham has %d coins, Enos %d, the chest %d", jotham.Coins, enos.Coins, w.Environment.TownChest)
	}
	if w.Actors["gideon"].Inventory["firewood"] != 0 {
		t.Error("the constable has the town's wood in his pack")
	}
	if got := w.VillageObjects["pile"].CurrentState; got != "default" {
		t.Errorf("the pile looks %q", got)
	}
	var news []string
	for _, n := range jotham.Notices {
		if n.Data.Kind() == NoticeKindTownBoughtWood {
			news = append(news, n.Data.Line())
		}
	}
	if want := "The town has bought 20 bundles of firewood from you for the fire in the Meeting House and paid you 40 coins out of the town chest. enos took it with the ox cart. That sale is settled."; len(news) != 1 || news[0] != want {
		t.Errorf("he hears %q", news)
	}
	// Twenty are enough: the next day the cart stays at home.
	liveOn(t, w, fourOClock.AddDate(0, 0, 1), time.Minute, nil)
	if c := w.Environment.Carts[ox]; c.Out || w.Environment.TownChest != 500-42 {
		t.Errorf("it bought again: %+v", c)
	}
}

// What the town buys in each state it can be in.
func TestTownWoodWanted(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*World)
		want   int
	}{
		{"an empty pile", func(*World) {}, 20},
		{"eight left", func(w *World) { w.Environment.TownWood = 8 }, 12},
		{"nine left", func(w *World) { w.Environment.TownWood = 9 }, 0},
		{"some still on the cart", func(w *World) { w.Environment.Carts[ox].TownWood = 6 }, 14},
		{"plenty on the cart", func(w *World) { w.Environment.Carts[ox].TownWood = 12 }, 0},
		{"switched off", func(w *World) { w.Settings.TownWoodFull = 0 }, 0},
		{"the last day of March", func(w *World) { w.Settings.VillageMonthOverride = 3 }, 20},
		{"April", func(w *World) { w.Settings.VillageMonthOverride = 4 }, 0},
		{"November", func(w *World) { w.Settings.VillageMonthOverride = 11 }, 0},
		{"no fireplace", func(w *World) { w.VillageObjects["hall"].Tags = []string{TagMeetingHouse} }, 0},
		{"somebody's own house", func(w *World) { w.VillageObjects["hall"].OwnerActorID = "john" }, 0},
		{"the yard has little", func(w *World) { w.Actors["jotham"].Inventory["firewood"] = 7 }, 7},
		{"the yard has little enough", func(w *World) { w.Actors["jotham"].Inventory["firewood"] = 3 }, 3},
		{"the yard has none", func(w *World) { w.Actors["jotham"].Inventory["firewood"] = 0 }, 0},
		{"most is owed to somebody", func(w *World) { orderLoad(w, 1, "john", "firewood", 34, fourOClock) }, 6},
		{"the sawyer is in another village", func(w *World) { delete(w.Actors, "jotham") }, 0},
		{"a poor chest: the fee and the reserve count", func(w *World) { w.Environment.TownChest = 50 + 2 + 2*5 + 1 }, 5},
		{"one coin short of one", func(w *World) { w.Environment.TownChest = 50 + 2 + 2 - 1 }, 0},
		{"a chest under the reserve", func(w *World) { w.Environment.TownChest = 10 }, 0},
		{"no price at all", func(w *World) { w.Environment.MarketPrices = nil }, 0},
		{"no price but the retail price", func(w *World) {
			w.Environment.MarketPrices = nil
			w.Recipes = map[ItemKind]*ItemRecipe{FirewoodItemKind: {OutputItem: FirewoodItemKind, RetailPrice: 2}}
		}, 20},
	} {
		w := townVillage(t)
		tc.change(w)
		if got := townWoodWanted(w, w.Environment.Carts[ox], fourOClock).qty; got != tc.want {
			t.Errorf("%s: it wants %d, want %d", tc.name, got, tc.want)
		}
		chest := w.Environment.TownChest
		if bought := buyTownWood(w, w.Environment.Carts[ox], w.Actors["enos"], fourOClock); bought != tc.want {
			t.Errorf("%s: it buys %d, want %d", tc.name, bought, tc.want)
		}
		if tc.want > 0 && (w.Environment.TownChest != chest-2*tc.want-2 || w.Environment.TownChest < 50) {
			t.Errorf("%s: the chest went from %d to %d", tc.name, chest, w.Environment.TownChest)
		}
	}
}

// For three bundles alone the cart stays at home; on a round that it makes anyway it
// brings them.
func TestTownWood_ALittle(t *testing.T) {
	for _, load := range []bool{false, true} {
		w := townVillage(t)
		w.Actors["jotham"].Inventory["firewood"] = 13
		if load {
			orderLoad(w, 1, "hannah", "firewood", 10, fourOClock.Add(-time.Hour))
		} else {
			w.Actors["jotham"].Inventory["firewood"] = 3
		}
		liveOn(t, w, fourOClock, 10*time.Minute, nil)
		if want := map[bool]int{false: 0, true: 3}[load]; w.Environment.TownWood != want {
			t.Errorf("with a load for the Inn %v: %d bundles on the pile, want %d", load, w.Environment.TownWood, want)
		}
	}
}

// Wood on the sawyer's shelf is his too: he is out, and the town buys it all the same.
func TestTownWood_OffTheShelf(t *testing.T) {
	w := townVillage(t)
	jotham, mill := w.Actors["jotham"], w.VillageObjects["mill"]
	mill.OwnerActorID, mill.Tags = "jotham", []string{TagStore, TagBusiness}
	shelve(jotham, mill, FirewoodItemKind, 40)
	if got := buyTownWood(w, w.Environment.Carts[ox], w.Actors["enos"], fourOClock); got != 20 || OwnedQty(w, jotham, FirewoodItemKind) != 20 || jotham.Inventory[FirewoodItemKind] != 0 {
		t.Errorf("it bought %d; he owns %d, %d of them in his pack", got, OwnedQty(w, jotham, FirewoodItemKind), jotham.Inventory[FirewoodItemKind])
	}
}

// The way is shut: the wood stays on the cart over the night, nothing more is bought, and
// the next round brings it.
func TestTownWood_ADoorOutOfReach(t *testing.T) {
	w := townVillage(t)
	var fence []VillageObjectID
	for y := 0; y < 10; y++ {
		fence = append(fence, putCartObject(w, "tree", cartTile(30, y)))
	}
	wood, coins := woodAndCoins(w)
	liveOn(t, w, fourOClock, 10*time.Minute, nil)
	c := w.Environment.Carts[ox]
	if c.TownWood != 20 || w.Environment.TownWood != 0 || !c.atHome() || c.Out || c.Load["wood"] != 3 || w.cartRounds[ox] != nil {
		t.Fatalf("after the round it is %+v with %d on the pile", c, w.Environment.TownWood)
	}
	for _, id := range fence {
		delete(w.VillageObjects, id)
	}
	liveOn(t, w, fourOClock.AddDate(0, 0, 1), 10*time.Minute, nil)
	if c := w.Environment.Carts[ox]; c.TownWood != 0 || w.Environment.TownWood != 20 || len(c.Load) != 0 {
		t.Errorf("the next day it is %+v with %d on the pile", c, w.Environment.TownWood)
	}
	if a, b := woodAndCoins(w); a != wood || b != coins {
		t.Errorf("there were %d bundles and %d coins, now %d and %d", wood, coins, a, b)
	}
}

// Wood that has nowhere to go starts no round, and an operator who takes the cart away
// gives it to the pile. One who only moves the cart leaves it on.
func TestTownWood_OnACartWithNowhereToGo(t *testing.T) {
	w := townVillage(t)
	w.Environment.Carts[ox].TownWood = 5
	w.VillageObjects["hall"].Tags = []string{TagMeetingHouse}
	liveOn(t, w, fourOClock, time.Minute, nil)
	if c := w.Environment.Carts[ox]; c.Out || w.cartRounds[ox] != nil {
		t.Errorf("it set out: %+v", c)
	}
	mustRun(t, w, PlaceCart(Cart{ID: ox, At: cartTile(12, 5), Facing: "east"}, fourOClock))
	if got := w.Environment.Carts[ox].TownWood; got != 5 {
		t.Errorf("moved, %d bundles lie on it", got)
	}
	mustRun(t, w, RemoveCart(ox, fourOClock))
	if w.Environment.TownWood != 5 {
		t.Errorf("the cart is gone, and %d bundles are on the pile", w.Environment.TownWood)
	}
}

// The engine stops and starts at random moments of rounds with and without other loads. No
// bundle and no coin is lost or made, and all of it arrives.
func TestTownWood_RestartsLoseNothing(t *testing.T) {
	for seed := int64(0); seed < 25; seed++ {
		rng := rand.New(rand.NewSource(seed))
		w := townVillage(t)
		w.Environment.TownWood = rng.Intn(9)
		if rng.Intn(2) == 0 {
			orderLoad(w, 1, []ActorID{"hannah", "john"}[rng.Intn(2)], "firewood", 6+rng.Intn(8), fourOClock.Add(-time.Hour))
		}
		wood, coins := woodAndCoins(w)
		now := fourOClock
		for range 3 {
			now = liveOn(t, w, now, time.Duration(10+rng.Intn(150))*time.Second, nil)
			stopAndStart(t, w, now)
		}
		liveOn(t, w, now, 14*time.Minute, nil)
		c := w.Environment.Carts[ox]
		if a, b := woodAndCoins(w); a != wood || b != coins {
			t.Errorf("seed %d: there were %d bundles and %d coins, now %d and %d", seed, wood, coins, a, b)
		}
		if w.Environment.TownWood != 20 || c.TownWood != 0 || !c.atHome() || c.Out {
			t.Errorf("seed %d: %d on the pile, the cart is %+v", seed, w.Environment.TownWood, c)
		}
	}
}

func TestTownFireBundles(t *testing.T) {
	h := time.Hour
	for _, tc := range []struct {
		name        string
		left, toEnd time.Duration
		pile, want  int
	}{
		{"a cold hearth in the morning", 0, 10 * h, 20, 4},
		{"embers in the morning: no more than twelve hours in all", 50 * time.Minute, 10 * h, 20, 3},
		{"at noon", 0, 6 * h, 20, 2},
		{"an hour before he goes", 0, h, 20, 1},
		{"in the night, a storm", 0, 0, 20, 1},
		{"two left on the pile", 0, 10 * h, 2, 2},
		{"a bare pile", 0, 10 * h, 0, 0},
	} {
		if got := townFireBundles(tc.left, tc.toEnd, 3*h, 12*h, tc.pile); got != tc.want {
			t.Errorf("%s: %d bundles, want %d", tc.name, got, tc.want)
		}
	}
}

// feed runs the constable's stoke to its end, or gives its error.
func feed(t *testing.T, w *World) error {
	t.Helper()
	if _, err := StartStoke("gideon").Fn(w); err != nil {
		return err
	}
	a := w.Actors["gideon"]
	a.SourceActivity.Until = time.Now().UTC().Add(-time.Second)
	completeIfDue(w, a.ID, a, time.Now().UTC())
	return nil
}

// The wood leaves the pile when the feeding ends, and only then.
func TestTownFire_Feeding(t *testing.T) {
	w := townVillage(t)
	w.Environment.TownWood = 10
	gideon, hearth := w.Actors["gideon"], w.VillageObjects["hall"]
	gideon.Inventory[FirewoodItemKind] = 3 // his own, which stays his
	all := 0
	gideon.ScheduleStartMin, gideon.ScheduleEndMin = &all, &all // set below: the test runs at any hour
	minute := localMinuteOfDay(w, time.Now().UTC())
	start, end := minute, (minute+10*60)%(24*60)
	gideon.ScheduleStartMin, gideon.ScheduleEndMin = &start, &end

	if _, err := StartStoke("gideon").Fn(w); err != nil {
		t.Fatal(err)
	}
	if w.Environment.TownWood != 10 || gideon.SourceActivity.Qty != 4 {
		t.Errorf("begun: %d on the pile, he puts on %d", w.Environment.TownWood, gideon.SourceActivity.Qty)
	}
	mustRun(t, w, MoveActor("gideon", NewPositionDestination(cartTile(30, 6)), false, time.Now().UTC()))
	if gideon.SourceActivity != nil {
		t.Error("he walks off and feeds it all the same")
	}
	gideon.MoveIntent = nil
	if w.Environment.TownWood != 10 || HearthLit(hearth, time.Now().UTC()) {
		t.Error("a feeding that did not end changed something")
	}
	if err := feed(t, w); err != nil {
		t.Fatal(err)
	}
	left := HearthRemaining(hearth, time.Now().UTC())
	if w.Environment.TownWood != 6 || gideon.Inventory[FirewoodItemKind] != 3 || left < 11*time.Hour || left > 12*time.Hour {
		t.Errorf("fed: %d on the pile, %d his own, %v to burn", w.Environment.TownWood, gideon.Inventory[FirewoodItemKind], left)
	}
	if err := feed(t, w); err == nil || !strings.Contains(err.Error(), "burning well") {
		t.Errorf("fed again at once: %v", err)
	}
	hearth.HearthLitUntil, w.Environment.TownWood = time.Time{}, 0
	if err := feed(t, w); err == nil || !strings.Contains(err.Error(), "bare") {
		t.Errorf("with a bare pile: %v", err)
	}
	// The pile goes bare while he is at it: no fire of nothing.
	w.Environment.TownWood = 2
	if _, err := StartStoke("gideon").Fn(w); err != nil {
		t.Fatal(err)
	}
	w.Environment.TownWood = 0
	gideon.SourceActivity.Until = time.Now().UTC().Add(-time.Second)
	completeIfDue(w, gideon.ID, gideon, time.Now().UTC())
	if HearthLit(hearth, time.Now().UTC()) || w.Environment.TownWood != 0 {
		t.Error("a fire without wood")
	}
}

// Who may feed it.
func TestHearthToTend(t *testing.T) {
	w := townVillage(t)
	w.VillageObjects["inn"].Tags, w.VillageObjects["inn"].OwnerActorID = []string{TagHearth}, "hannah"
	hired := map[LaborID]*LaborOffer{1: {ID: 1, State: LaborStateWorking, WorkerID: "gideon", EmployerID: "hannah"}, 2: {ID: 2, State: LaborStateWorking, WorkerID: "john", EmployerID: "hannah"}}
	for _, tc := range []struct {
		who       ActorID
		works     StructureID
		constable bool
		want      VillageObjectID
		tie       HearthTie
	}{
		{"gideon", hall, true, "hall", HearthTown},
		{"gideon", "inn", true, "inn", HearthHired}, // a constable whose post is elsewhere
		{"gideon", hall, false, "inn", HearthHired}, // no constable
		{"hannah", "inn", false, "inn", HearthOwn},
		{"john", hall, false, "inn", HearthHired},
		{"enos", hall, false, "", HearthNone},
	} {
		hearth, tie := HearthToTend(w.VillageObjects, hired, townHearthID(w), tc.who, tc.works, tc.constable)
		got := VillageObjectID("")
		if hearth != nil {
			got = hearth.ID
		}
		if got != tc.want || tie != tc.tie {
			t.Errorf("%s of %s, constable %v: %q by %d, want %q by %d", tc.who, tc.works, tc.constable, got, tie, tc.want, tc.tie)
		}
	}
}

// He is woken for a low fire in his hours on a winter day, and in a storm, and then not
// again for half an hour.
func TestWakeForTownFire(t *testing.T) {
	noon := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		storm  bool
		at     time.Time
		change func(*World, *Actor)
		want   bool
	}{
		{"a cold hearth at noon", false, noon, func(*World, *Actor) {}, true},
		{"before his hours", false, noon.Add(-5 * time.Hour), func(*World, *Actor) {}, false},
		{"after his hours", false, noon.Add(6 * time.Hour), func(*World, *Actor) {}, false},
		{"after his hours, in a storm", true, noon.Add(6 * time.Hour), func(*World, *Actor) {}, true},
		{"in April", false, time.Date(2027, 4, 1, 12, 0, 0, 0, time.UTC), func(*World, *Actor) {}, false},
		{"in April, in a storm", true, time.Date(2027, 4, 1, 12, 0, 0, 0, time.UTC), func(*World, *Actor) {}, true},
		{"on the last day of March", false, time.Date(2027, 3, 31, 12, 0, 0, 0, time.UTC), func(*World, *Actor) {}, true},
		{"it burns well", false, noon, func(w *World, _ *Actor) { w.VillageObjects["hall"].HearthLitUntil = noon.Add(2 * time.Hour) }, false},
		{"it burns low", false, noon, func(w *World, _ *Actor) { w.VillageObjects["hall"].HearthLitUntil = noon.Add(50 * time.Minute) }, true},
		{"embers that last till he goes", false, noon.Add(5*time.Hour + 10*time.Minute), func(w *World, _ *Actor) {
			w.VillageObjects["hall"].HearthLitUntil = noon.Add(6*time.Hour + 5*time.Minute)
		}, false},
		{"embers that last till he goes, to the second", false, noon.Add(5*time.Hour + 10*time.Minute + 40*time.Second), func(w *World, _ *Actor) {
			w.VillageObjects["hall"].HearthLitUntil = noon.Add(6*time.Hour + 10*time.Second)
		}, false},
		{"the same in a storm", true, noon.Add(5*time.Hour + 10*time.Minute), func(w *World, _ *Actor) {
			w.VillageObjects["hall"].HearthLitUntil = noon.Add(6*time.Hour + 5*time.Minute)
		}, true},
		{"he has a hearth of his own", false, noon, func(w *World, _ *Actor) {
			w.VillageObjects["inn"].Tags, w.VillageObjects["inn"].OwnerActorID = []string{TagHearth}, "gideon"
		}, false},
		{"a bare pile", false, noon, func(w *World, _ *Actor) { w.Environment.TownWood = 0 }, false},
		{"he is out", false, noon, func(_ *World, a *Actor) { a.InsideStructureID = "" }, false},
		{"he is feeding it", false, noon, func(_ *World, a *Actor) { a.SourceActivity = &SourceActivity{Kind: SourceActivityStoke} }, false},
		{"he sleeps", false, noon, func(_ *World, a *Actor) { a.State = StateSleeping }, false},
		{"he was woken for it just now", false, noon, func(w *World, _ *Actor) { w.townHearthWokeAt = noon.Add(-29 * time.Minute) }, false},
		{"he was woken for it half an hour ago", false, noon, func(w *World, _ *Actor) { w.townHearthWokeAt = noon.Add(-30 * time.Minute) }, true},
		{"he is no constable", false, noon, func(_ *World, a *Actor) { a.Attributes = nil }, false},
	} {
		w := townVillage(t)
		w.Environment.TownWood = 10
		a := w.Actors["gideon"]
		tc.change(w, a)
		wakeForTownFire(w, a, tc.storm, tc.at)
		if got := a.WarrantedSince != nil; got != tc.want {
			t.Errorf("%s: woken %v, want %v", tc.name, got, tc.want)
		}
		if tc.want {
			if got := fmt.Sprintf("%+v", a.Warrants[0].Reason); !strings.Contains(got, "Town:true") || w.townHearthWokeAt != tc.at {
				t.Errorf("%s: woken with %s, stamped %v", tc.name, got, w.townHearthWokeAt)
			}
		}
	}
}
