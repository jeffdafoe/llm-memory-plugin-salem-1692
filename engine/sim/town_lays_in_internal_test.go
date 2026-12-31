package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

// town_lays_in_internal_test.go — LLM-1581, step 3. A load to a house, what the town buys for
// others, and a whole year of laying in.

// houseStreet is woodVillage with Elizabeth's house and the Colbys' on the street where the ox
// cart goes, and the town's fire provided for.
func houseStreet(t *testing.T) *World {
	t.Helper()
	w := woodVillage(t)
	dx, dy := 1, 1
	for id, x := range map[VillageObjectID]int{"ellis": 16, "colby": 32} {
		o := w.VillageObjects[id]
		o.Pos, o.LoiterOffsetX, o.LoiterOffsetY, o.DisplayName = cartTile(x, 2).Center(), &dx, &dy, string(id)
		w.Structures[StructureID(id)] = &Structure{ID: StructureID(id), DisplayName: string(id)}
	}
	w.ItemKinds["firewood"].CarryMax = 5
	w.Environment.TownWood = 15
	for _, home := range []VillageObjectID{"ellis", "scott", "colby"} {
		putWood(w, home, 121*aDay)
	}
	return w
}

// allWood is every bundle there is, wherever it lies.
func allWood(w *World) int {
	n, _ := woodAndCoins(w)
	n += w.Environment.TownShare.SetAside
	for _, c := range w.Environment.Carts {
		n += c.TownsWood() - c.TownWood
	}
	for _, o := range w.VillageObjects {
		if o.HomeWood != nil {
			n += *o.HomeWood / aBundle
		}
	}
	return n
}

func TestLoads_AHouse(t *testing.T) {
	for _, tc := range []struct {
		name   string
		buyer  ActorID
		units  int
		change func(*World)
		want   LoadVerdict
	}{
		{"an armful", "elizabeth", 5, nil, LoadCarried},
		{"more", "elizabeth", 6, nil, LoadByCart},
		{"the rule is off", "elizabeth", 6, func(w *World) { w.Settings.HomeWoodEnabled = false }, LoadTooMuch},
		{"a house without wood of its own", "elizabeth", 6, func(w *World) { w.VillageObjects["ellis"].HomeWood = nil }, LoadTooMuch},
		{"he keeps firewood for a furnace", "joseph", 6, func(w *World) {
			w.Actors["joseph"].RestockPolicy = &RestockPolicy{Restock: []RestockEntry{{Item: "firewood", Source: RestockSourceBuy, Max: 12}}}
		}, LoadTooMuch},
		{"no ox cart", "elizabeth", 6, func(w *World) { w.Environment.Carts = nil }, LoadTooMuch},
		{"one is on its way", "elizabeth", 6, func(w *World) { orderLoad(w, 1, "elizabeth", "firewood", 10, fourOClock) }, LoadOnOrder},
		{"boards", "elizabeth", 3, func(w *World) { w.ItemKinds["board"].CarryMax = 2 }, LoadTooMuch},
		{"a player", "elizabeth", 6, func(w *World) { w.Actors["elizabeth"].Kind = KindPC }, LoadTooMuch},
	} {
		w := houseStreet(t)
		if tc.change != nil {
			tc.change(w)
		}
		kind := ItemKind("firewood")
		if tc.name == "boards" {
			kind = "board"
		}
		if got := loadsOfWorld(w).Judge(tc.buyer, "jotham", kind, tc.units, false); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// One round: a load that Elizabeth has paid for to her house, and what the town has bought for
// the Colbys to theirs. Nothing is lost, and nothing lands in a pack.
func TestCartRound_ToTheHouses(t *testing.T) {
	w := houseStreet(t)
	putWood(w, "ellis", 3*aBundle)
	putWood(w, "colby", 40*aBundle)
	o := orderLoad(w, 1, "elizabeth", "firewood", 10, fourOClock.Add(-time.Hour))
	all := allWood(w)
	liveOn(t, w, fourOClock, 14*time.Minute, func(time.Time) {
		if got := allWood(w); got != all {
			t.Fatalf("there were %d bundles, now %d", all, got)
		}
	})
	if o.State != OrderStateDelivered || woodOf(w, "ellis") != 13*aBundle || w.Actors["elizabeth"].Goods.Count("firewood") != 0 {
		t.Errorf("her load is %s; her house has %d bundles, her pack %d", o.State, woodOf(w, "ellis")/aBundle, w.Actors["elizabeth"].Goods.Count("firewood"))
	}
	if got := woodOf(w, "colby"); got != 50*aBundle {
		t.Errorf("the Colbys' house has %d bundles, want 50", got/aBundle)
	}
	if c := w.Environment.Carts[ox]; !c.atHome() || c.TownsWood() != 0 {
		t.Errorf("the cart is %+v", c)
	}
	var news []string
	for _, n := range w.Actors["elizabeth"].Notices {
		news = append(news, n.Data.Line())
	}
	if len(news) != 1 || news[0] != "enos brought 10 bundles of firewood to your house with the ox cart: the load you ordered from jotham. It lies on the woodpile there now, and you owe nothing more." {
		t.Errorf("she reads %q", news)
	}
}

// The engine stops at every tenth look of a round with all three on the cart: Elizabeth's load, the
// Colbys' from the town, and wood for the pile. The rest is brought each time, and every bundle
// and every coin is where it belongs.
func TestCartRound_HousesAfterARestart(t *testing.T) {
	build := func() *World {
		w := houseStreet(t)
		putWood(w, "ellis", 0)
		putWood(w, "colby", 0)
		orderLoad(w, 1, "elizabeth", "firewood", 10, fourOClock.Add(-time.Hour))
		c := *w.Environment.Carts[ox]
		c.ShareWood = 4 // left over from an earlier round
		w.Environment.Carts = map[CartID]*Cart{ox: &c}
		return w
	}
	for looks := 1; looks < 200; looks += 10 {
		w := build()
		all := allWood(w)
		_, coins := woodAndCoins(w)
		now := liveOn(t, w, fourOClock, time.Duration(looks)*CartRoundTickInterval, nil)
		stopAndStart(t, w, now)
		if got := allWood(w); got != all {
			t.Fatalf("stopped after %d looks: %d bundles, there were %d", looks, got, all)
		}
		liveOn(t, w, now, 14*time.Minute, nil)
		if _, got := woodAndCoins(w); allWood(w) != all || got != coins {
			t.Errorf("stopped after %d looks: %d bundles and %d coins, there were %d and %d", looks, allWood(w), got, all, coins)
		}
		// 8 coins for her load, 2 of them the driver's; 2 for each of the Colbys' ten and the fee.
		if woodOf(w, "ellis") != 10*aBundle || woodOf(w, "colby") != 10*aBundle || w.Environment.TownShare.SetAside != 4 || w.Environment.TownWood != 15 ||
			w.Actors["jotham"].Coins != 5+6+20 || w.Actors["enos"].Coins != 1+2+2 || w.Environment.TownChest != 500-22 {
			t.Errorf("stopped after %d looks: Elizabeth %d, the Colbys %d, the pile %d and %d; coins: Jotham %d, Enos %d, the chest %d", looks, woodOf(w, "ellis")/aBundle, woodOf(w, "colby")/aBundle,
				w.Environment.TownShare.SetAside, w.Environment.TownWood, w.Actors["jotham"].Coins, w.Actors["enos"].Coins, w.Environment.TownChest)
		}
	}
}

// What the town bought for a house that takes it no more goes on the town's pile.
func TestCartRound_TheTownsWoodForAHouseNoMore(t *testing.T) {
	for name, change := range map[string]func(*World){
		"the house is gone":          func(w *World) { delete(w.VillageObjects, "colby") },
		"it has no wood of its own":  func(w *World) { w.VillageObjects["colby"].HomeWood = nil },
		"the rule is switched off":   func(w *World) { w.Settings.HomeWoodEnabled = false },
		"off, and the house is gone": func(w *World) { w.Settings.HomeWoodEnabled = false; delete(w.VillageObjects, "colby") },
	} {
		w := houseStreet(t)
		c := *w.Environment.Carts[ox]
		c.HouseWood = map[StructureID]int{"colby": 10}
		w.Environment.Carts = map[CartID]*Cart{ox: &c}
		delete(w.Actors, "ruth")
		change(w)
		all := allWood(w)
		liveOn(t, w, fourOClock, 14*time.Minute, nil)
		if got := w.Environment.Carts[ox]; got.TownsWood() != 0 || !got.atHome() || allWood(w) != all || w.Environment.TownShare.SetAside != 10 {
			t.Errorf("%s: %d on the cart, %d set aside, %d bundles of %d", name, got.TownsWood(), w.Environment.TownShare.SetAside, allWood(w), all)
		}
		if o := w.VillageObjects["colby"]; o != nil && name == "it has no wood of its own" && o.HomeWood != nil {
			t.Errorf("%s: it was given some", name)
		}
	}
}

// A notice from before the town bought for others has no "use", and reads as it did.
func TestTownBoughtWoodChange_AnOldOne(t *testing.T) {
	var old TownBoughtWoodChange
	if err := json.Unmarshal([]byte(`{"goods":"20 bundles of firewood","place":"the Meeting House","coins":40}`), &old); err != nil {
		t.Fatal(err)
	}
	if got, want := old.Line(), "The town has bought 20 bundles of firewood from you for the fire in the Meeting House and paid you 40 coins out of the town chest. That sale is settled."; got != want {
		t.Errorf("reads %q, want %q", got, want)
	}
}

// Switched off while a load waits: the cart has no place to bring it to, and it lapses as any
// other, with the coins back.
func TestCartRound_AHouseNoMore(t *testing.T) {
	w := houseStreet(t)
	orderLoad(w, 1, "elizabeth", "firewood", 10, fourOClock.Add(-time.Hour))
	w.Settings.HomeWoodEnabled = false
	c := w.Environment.Carts[ox]
	if got := cartLoads(w, c, false); len(got) != 0 {
		t.Errorf("the cart would still take %d loads", len(got))
	}
}

func TestTownLaysIn(t *testing.T) {
	july := time.Date(2027, time.July, 15, 16, 0, 0, 0, time.UTC)
	half := homeWoodByNow(&WorldSettings{HomeFireWinterPercent: 100}, DefaultHomeFireHoursPerDay, time.July, 15) / 2 / aBundle
	for _, tc := range []struct {
		name         string
		at           time.Time
		change       func(*World)
		share, colby int
	}{
		{"July, nothing laid in: the most of a day", july, nil, 20, 0},
		{"July, all but five of it", july, func(w *World) { w.Environment.TownShare.SetAside = half - 5 }, 5, 0},
		{"July, all but four: no way for so few", july, func(w *World) { w.Environment.TownShare.SetAside = half - 4 }, 0, 0},
		{"July, the same, and a cart goes to the Colbys", july, func(w *World) {
			w.Environment.TownShare.SetAside = half - 4
			putWood(w, "colby", 0)
		}, 4, 10},
		{"July, all of it", july, func(w *World) { w.Environment.TownShare.SetAside = half }, 0, 0},
		{"July, five on the cart", july, func(w *World) { w.Environment.TownShare.SetAside, w.Environment.Carts[ox].ShareWood = half-5, 5 }, 0, 0},
		{"July, nobody is poor", july, func(w *World) { w.Actors["elizabeth"].Coins = 30 }, 0, 0},
		{"January: what was laid in is what there is", wolfMoon, nil, 0, 0},
		{"January, the Colbys nine behind", wolfMoon, func(w *World) { putWood(w, "colby", 78*aDay-9*aBundle) }, 0, 0},
		{"January, the Colbys ten behind", wolfMoon, func(w *World) { putWood(w, "colby", 78*aDay-10*aBundle) }, 0, 10},
		{"the Scotts are behind: they can buy", wolfMoon, func(w *World) { putWood(w, "scott", 0) }, 0, 0},
		{"July, the Colbys come first", july, func(w *World) { putWood(w, "colby", 0) }, 10, 10},
		{"the yard has little: the others need it", july, func(w *World) { w.Actors["jotham"].Goods.Set("firewood", 12) }, 0, 0},
		{"the yard has a little more", july, func(w *World) { w.Actors["jotham"].Goods.Set("firewood", 17) }, 5, 0},
		{"four to spare are not worth the way", july, func(w *World) { w.Actors["jotham"].Goods.Set("firewood", 16) }, 0, 0},
		{"the chest is low", july, func(w *World) { w.Environment.TownChest = 50 + 250 + 2 + 2*5 }, 5, 0},
		{"off", july, func(w *World) { w.Settings.HomeWoodEnabled = false }, 0, 0},
	} {
		w := houseStreet(t)
		if tc.change != nil {
			tc.change(w)
		}
		p := townWoodWanted(w, w.Environment.Carts[ox], tc.at)
		if p.share != tc.share || p.houses["colby"] != tc.colby || p.fire != 0 || p.qty != tc.share+tc.colby {
			t.Errorf("%s: %d for the pile and %v for houses, %d in all; want %d and %d", tc.name, p.share, p.houses, p.qty, tc.share, tc.colby)
		}
	}
}

// A cart that is taken out of the village leaves the town's wood to the town.
func TestRemoveCart_LeavesTheTownsWood(t *testing.T) {
	w := houseStreet(t)
	c := *w.Environment.Carts[ox]
	c.TownWood, c.ShareWood, c.HouseWood = 3, 4, map[StructureID]int{"colby": 5}
	w.Environment.Carts = map[CartID]*Cart{ox: &c}
	all := allWood(w)
	mustRun(t, w, RemoveCart(ox, fourOClock))
	if got := allWood(w); got != all || w.Environment.TownWood != 18 || w.Environment.TownShare.SetAside != 9 {
		t.Errorf("%d bundles of %d; the pile has %d and %d", got, all, w.Environment.TownWood, w.Environment.TownShare.SetAside)
	}
}

// A YEAR, from April 1, by the numbers of the design: 14 houses, 8 that buy, 4 poor ones that
// never do, 2 in which nobody can. Seven stand empty while they all work, 11 hours a day, and in
// the others the fire never goes out, as counted on 2026-12-31 (home_fire_meter.go). The yard makes at most 24 bundles a day, as it did in its first
// week, and stops at its limit of 42; the smith takes 8 a day and the keepers' fires 2. A house
// buys when it is told that it is behind. The chest takes in 120 coins a week.
func TestAYearOfLayingIn(t *testing.T) {
	w := houseStreet(t)
	delete(w.Actors, "joseph")
	delete(w.Actors, "constance")
	delete(w.VillageObjects, "scott")
	var buyers, poor []VillageObjectID
	var workers []*Actor
	for i := range 14 {
		id := VillageObjectID(fmt.Sprintf("house-%02d", i))
		a := carter(ActorID("of-"+id), 1, 1)
		a.Kind, a.Coins, a.HomeStructureID, a.InsideStructureID = KindNPCShared, 100, StructureID(id), StructureID(id)
		switch {
		case i < 8:
			buyers = append(buyers, id)
		case i < 12:
			a.Coins, poor = 10, append(poor, id)
		default:
			a.Kind = KindDecorative
		}
		if i < 4 || i >= 9 && i < 12 {
			a.WorkStructureID, workers = "inn", append(workers, a)
		}
		w.Actors[a.ID], w.VillageObjects[id] = a, &VillageObject{ID: id, AssetID: "door", Pos: cartTile(60, 20).Center()}
		putWood(w, id, 0)
	}
	for _, gone := range []string{"elizabeth", "ruth"} {
		delete(w.Actors, ActorID(gone))
	}
	w.Environment.TownChest, w.Environment.TownWood = 1000, 0
	jotham := w.Actors["jotham"]
	jotham.Goods.Set("firewood", 0)
	dark := map[VillageObjectID]int{}
	house := func(id VillageObjectID) House { return HouseOf(w.VillageObjects, StructureID(id), w.household()) }
	made, bought, lowest, turnedAway := 0, 0, w.Environment.TownChest, 0
	report := func(day time.Time) {
		var with []int
		for _, id := range slices.Sorted(maps.Keys(w.VillageObjects)) {
			if h := w.VillageObjects[id].HomeWood; h != nil && id != "ellis" && id != "colby" {
				with = append(with, *h/aBundle)
			}
		}
		t.Logf("%s: houses %v, the town's pile %d, the chest %d, the yard %d", day.Format("Jan 2"), with, w.Environment.TownShare.SetAside, w.Environment.TownChest, jotham.Goods.Count("firewood"))
	}
	for d := range 365 {
		at := time.Date(2027, time.April, 1, 16, 0, 0, 0, time.UTC).AddDate(0, 0, d)
		if at.Day() == 1 {
			report(at)
		}
		for range 4 { // batches of six
			if jotham.Goods.Count("firewood") <= 36 {
				jotham.Goods.Add("firewood", 6)
				made += 6
			}
		}
		jotham.Goods.Spend("firewood", min(jotham.Goods.Count("firewood"), 10)) // the smith and the keepers
		if at.Weekday() == time.Monday {
			w.Environment.TownChest += 120
		}
		rules := homeWoodRules(w, at)
		if at.Month() == time.December && at.Day() == 1 {
			// Nobody is told to buy for less than a load, so that much can lack, and the bundle
			// of the last evening.
			for _, id := range buyers {
				if lacks := rules.For(house(id)).Lacks(woodOf(w, id)); lacks > houseLoadLeast {
					t.Errorf("on December 1 %s lacks %d bundles of a whole winter", id, lacks)
				}
			}
		}
		for _, id := range buyers {
			if n := min(rules.For(house(id)).HouseBehind(woodOf(w, id)), houseLoadLeast); n > 0 {
				if jotham.Goods.Count("firewood") < n {
					turnedAway++
					continue
				}
				jotham.Goods.Spend("firewood", n)
				bought += n
				addHomeWood(w, id, n, at)
			}
		}
		laden := *w.Environment.Carts[ox]
		buyTownWood(w, &laden, w.Actors["enos"], at)
		for _, place := range townStops(w, &laden) {
			bringTownsWood(w, &laden, place, at)
		}
		if laden.TownsWood() != 0 {
			t.Fatalf("%s: %d bundles have no place to go", at.Format("Jan 2"), laden.TownsWood())
		}
		lowest = min(lowest, w.Environment.TownChest)
		for _, id := range poor { // each week the load that is theirs by right
			home := w.VillageObjects[id]
			if h := house(id); ShareOf(w.Environment.TownShare, rules, home, h, at) == ShareYes {
				n := min(rules.ShareLoad, w.Environment.TownShare.SetAside)
				w.Environment.TownShare.SetAside -= n
				if w.Environment.TownShare.Loads == nil {
					w.Environment.TownShare.Loads = map[StructureID]time.Time{}
				}
				w.Environment.TownShare.Loads[StructureID(id)] = at
				addHomeWood(w, id, n, at)
			}
		}
		tendHomeWood(w, 13*60, at)
		for _, a := range workers {
			a.InsideStructureID = ""
		}
		tendHomeWood(w, 11*60, at)
		for _, a := range workers {
			a.InsideStructureID = a.HomeStructureID
		}
		for id, o := range w.VillageObjects {
			if o.HomeWood != nil && *o.HomeWood == 0 && SeasonOf(at.Month()) == SeasonWinter {
				dark[id]++
			}
		}
		if at.Month() == time.November && at.Day() == 30 {
			// Two thirds of it: the yard is short of wood for all of them, the town buys last, and
			// the poor houses have had some of it for the autumn already.
			if want := 121 * (aDay + 3*anEmptyDay) / 2 / aBundle; w.Environment.TownShare.SetAside < want*2/3 {
				t.Errorf("at the end of November the town has %d bundles for the poor, of %d", w.Environment.TownShare.SetAside, want)
			}
		}
	}
	report(time.Date(2028, time.April, 1, 0, 0, 0, 0, time.UTC))
	t.Logf("the yard made %d bundles, the houses bought %d; turned away for want of wood %d times; the chest was never under %d; winter days without wood: %v", made, bought, turnedAway, lowest, dark)
	for id, days := range dark {
		if !slices.Contains(poor, id) {
			t.Errorf("%s had no wood on %d winter days", id, days)
		}
	}
	if lowest < 50+townKeepsCoins {
		t.Errorf("the chest went down to %d", lowest)
	}
}
