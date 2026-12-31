package sim

import (
	"fmt"
	"maps"
	"math"
	"testing"
	"time"
)

// speed_input_workload_internal_test.go — LLM-1673: when a maker spends a speed input.

var smithNow = time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)

// smithWorkloadFixture is Ezekiel Crane as he is live: five goods, bar
// iron a speed input for shovels and a required one for whetstones and horseshoes. sold
// is what he sold this past week.
func smithWorkloadFixture(inv, sold map[ItemKind]int) SpeedInputWorkload {
	water := []RecipeInput{{Item: "water", Qty: 1}}
	v := SpeedInputWorkload{
		ByWorkload: true,
		SellerID:   "ezekiel",
		Policy: &RestockPolicy{Restock: []RestockEntry{
			{Item: "skillet", Source: RestockSourceProduce, Max: 5},
			{Item: "nail", Source: RestockSourceProduce, Max: 20},
			{Item: "shovel", Source: RestockSourceProduce, Max: 3},
			{Item: "iron", Source: RestockSourceBuy, Max: 6},
			{Item: "whetstone", Source: RestockSourceProduce, Max: 4},
			{Item: "horseshoe", Source: RestockSourceProduce, Max: 2},
		}},
		Inventory: inv,
		Recipes: map[ItemKind]*ItemRecipe{
			"skillet":   {OutputItem: "skillet", OutputQty: 1, RateQty: 1, RatePerHours: 3, Inputs: water},
			"nail":      {OutputItem: "nail", OutputQty: 1, RateQty: 4, RatePerHours: 1, Inputs: water},
			"shovel":    {OutputItem: "shovel", OutputQty: 1, RateQty: 1, RatePerHours: 4, Inputs: water, SpeedInputs: []SpeedInput{shovelIron}},
			"whetstone": {OutputItem: "whetstone", OutputQty: 1, RateQty: 1, RatePerHours: 1, Inputs: []RecipeInput{{Item: "iron", Qty: 1}}},
			"horseshoe": {OutputItem: "horseshoe", OutputQty: 2, RateQty: 2, RatePerHours: 1, Inputs: []RecipeInput{{Item: "iron", Qty: 1}, {Item: "water", Qty: 1}}},
		},
		Orders:    map[OrderID]*Order{},
		PriceBook: map[PriceBookKey]*RingBuffer[PriceObservation]{},
		Now:       smithNow,
	}
	for item, units := range sold {
		sales := NewRingBuffer[PriceObservation](4)
		sales.Push(PriceObservation{BuyerID: "moses", Amount: units, Qty: units, Consumers: 1, At: smithNow.Add(-48 * time.Hour)})
		v.PriceBook[PriceBookKey{SellerID: "ezekiel", Item: item}] = sales
	}
	return v
}

var shovelIron = SpeedInput{Item: "iron", Qty: 1, RatePct: 200}

// owe adds a paid order still to be handed over.
func (v SpeedInputWorkload) owe(item ItemKind, qty int) SpeedInputWorkload {
	id := OrderID(len(v.Orders) + 1)
	v.Orders[id] = &Order{ID: id, SellerID: v.SellerID, BuyerID: "moses", Item: item, Qty: qty, ConsumerIDs: []ActorID{"moses"}, State: OrderStateReady}
	return v
}

func TestSpeedInputWorkload(t *testing.T) {
	// His week to 2026-12-30.
	week := map[ItemKind]int{"nail": 55, "shovel": 10, "whetstone": 8, "horseshoe": 2}
	// Three shovels a day.
	rush := map[ItemKind]int{"nail": 55, "shovel": 21, "whetstone": 8}
	// A day of everything that sold in his week.
	stocked := func(change map[ItemKind]int) map[ItemKind]int {
		inv := map[ItemKind]int{"iron": 5, "shovel": 2, "nail": 8, "whetstone": 2, "horseshoe": 1}
		maps.Copy(inv, change)
		return inv
	}
	set := func(v SpeedInputWorkload, change func(*SpeedInputWorkload)) SpeedInputWorkload {
		change(&v)
		return v
	}
	cases := []struct {
		name          string
		v             SpeedInputWorkload
		spends, wants bool
	}{
		{"a day of everything on the shelf", smithWorkloadFixture(stocked(nil), week), false, false},
		{"nothing sold at all", smithWorkloadFixture(map[ItemKind]int{"iron": 5}, nil), false, false},
		{"no nails, but none sold", smithWorkloadFixture(map[ItemKind]int{"iron": 5, "shovel": 1}, map[ItemKind]int{"shovel": 2}), false, false},
		{"the nails run low", smithWorkloadFixture(stocked(map[ItemKind]int{"nail": 7}), week), true, true},
		{"the last shovel is gone", smithWorkloadFixture(stocked(map[ItemKind]int{"shovel": 0}), week), true, true},
		{"no whetstones: the bars are for them", smithWorkloadFixture(stocked(map[ItemKind]int{"iron": 2, "whetstone": 0}), week), false, true},
		{"no whetstones: one bar over what they need", smithWorkloadFixture(stocked(map[ItemKind]int{"iron": 3, "whetstone": 0}), week), true, true},
		{"two shovels do not cover a rush", smithWorkloadFixture(stocked(nil), rush), true, true},
		{"three do", smithWorkloadFixture(stocked(map[ItemKind]int{"shovel": 3}), rush), false, false},
		{"a buyer waits, the rest on the shelf", smithWorkloadFixture(map[ItemKind]int{"iron": 1}, nil).owe("shovel", 1), true, true},
		{"a buyer waits: he does not keep the last bar for whetstones",
			smithWorkloadFixture(stocked(map[ItemKind]int{"iron": 1, "whetstone": 0, "shovel": 0}), week).owe("shovel", 1), true, true},
		{"the order is covered by the shelf", smithWorkloadFixture(map[ItemKind]int{"iron": 1, "shovel": 1}, nil).owe("shovel", 1), false, false},
		{"goods held for an order are not free stock", smithWorkloadFixture(stocked(nil), week).owe("shovel", 2), true, true},
		{"an order for another good is work too", smithWorkloadFixture(map[ItemKind]int{"iron": 1}, nil).owe("nail", 4), true, true},
		{"no bar in hand", smithWorkloadFixture(nil, nil).owe("shovel", 1), false, true},
		{"rule off", set(smithWorkloadFixture(stocked(nil), week), func(v *SpeedInputWorkload) { v.ByWorkload = false }), true, true},
		{"sold out for ten days: the custom is still there", set(smithWorkloadFixture(map[ItemKind]int{"iron": 5}, week),
			func(v *SpeedInputWorkload) { v.Now = v.Now.Add(10 * 24 * time.Hour) }), true, true},
		{"a rush of five weeks ago", set(smithWorkloadFixture(map[ItemKind]int{"iron": 5}, rush),
			func(v *SpeedInputWorkload) { v.Now = v.Now.Add(35 * 24 * time.Hour) }), false, false},
		{"corrupt order", smithWorkloadFixture(map[ItemKind]int{"iron": 1}, nil).owe("nail", math.MaxInt), true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.v.Spends("shovel", shovelIron); got != tc.spends {
				t.Errorf("Spends = %v, want %v", got, tc.spends)
			}
			if got := tc.v.Wants("shovel"); got != tc.wants {
				t.Errorf("Wants = %v, want %v", got, tc.wants)
			}
		})
	}
	if smithWorkloadFixture(map[ItemKind]int{"iron": 9}, nil).owe("shovel", 1).Spends("shovel", SpeedInput{Item: "iron", Qty: 1, RatePct: 100}) {
		t.Error("an input that saves no time was spent")
	}
}

// TestSpeedInputWorkload_SmithSeasonForward runs the smith's forge 60 days with the rule
// and without, at the 14 shovels a week of his busy weeks and at the 10 of his last one.
// The rule has to save bars in the second, and must not cost him sales. Two earlier readings of the
// workload failed here (speed_input_workload.go).
func TestSpeedInputWorkload_SmithSeasonForward(t *testing.T) {
	for _, shovelsAWeek := range []int{14, 10} {
		t.Run(fmt.Sprintf("%d shovels a week", shovelsAWeek), func(t *testing.T) {
			always, byWorkload := runSmith(false, shovelsAWeek), runSmith(true, shovelsAWeek)
			t.Logf("always:      %+v", always)
			t.Logf("by workload: %+v", byWorkload)
			// At 14 a week he has hardly a spare hour and goes on using the iron.
			if shovelsAWeek == 10 && byWorkload.bars*4 > always.bars*3 {
				t.Errorf("bars on shovels = %d by workload against %d always, want at least a quarter saved", byWorkload.bars, always.bars)
			}
			for _, item := range []ItemKind{"nail", "whetstone", "shovel"} {
				if byWorkload.sold[item]*100 < always.sold[item]*95 {
					t.Errorf("%s sold = %d by workload against %d always, want no loss of more than 5%%", item, byWorkload.sold[item], always.sold[item])
				}
			}
		})
	}
}

type smithRun struct {
	bars        int
	made, sold  map[ItemKind]int
	longestWait int
}

// runSmith steps open minutes. Buyers come at a steady pace; one who finds no shovel
// pays for one to be made, one who finds no nail or whetstone goes away. He works 50
// minutes of each hour, picks the good with the least cover, and always has 6 bars.
func runSmith(byWorkload bool, shovelsAWeek int) smithRun {
	const open = 9 * 60
	perDay := map[ItemKind]float64{"nail": 9, "shovel": float64(shovelsAWeek) / 7, "whetstone": 8.0 / 7}
	goods := []ItemKind{"shovel", "whetstone", "nail"}
	limit := map[ItemKind]int{"nail": 20, "shovel": 3, "whetstone": 4}
	inv := map[ItemKind]int{"iron": 6, "water": 1000}
	v := smithWorkloadFixture(inv, nil)
	v.ByWorkload = byWorkload
	for _, item := range goods {
		v.PriceBook[PriceBookKey{SellerID: "ezekiel", Item: item}] = NewRingBuffer[PriceObservation](PriceBookRingCapacity * 10)
	}
	run := smithRun{made: map[ItemKind]int{}, sold: map[ItemKind]int{}}
	var making ItemKind
	var left int64
	ordered := map[OrderID]int{}
	var nextOrder OrderID
	for minute := 0; minute < 60*open; minute++ {
		day, at := minute/open, minute%open
		v.Now = smithNow.Add(time.Duration(day)*24*time.Hour + time.Duration(at)*time.Minute)
		for _, item := range goods {
			if minute%int(open/perDay[item]) != 30 {
				continue
			}
			if UnreservedStock(v.Orders, "ezekiel", item, inv[item]) > 0 {
				inv[item]--
			} else if item == "shovel" {
				nextOrder++
				v.Orders[nextOrder] = &Order{ID: nextOrder, SellerID: "ezekiel", BuyerID: "moses", Item: item, Qty: 1, ConsumerIDs: []ActorID{"moses"}, State: OrderStateReady}
				ordered[nextOrder] = minute
			} else {
				continue
			}
			run.sold[item]++
			v.PriceBook[PriceBookKey{SellerID: "ezekiel", Item: item}].Push(PriceObservation{BuyerID: "moses", Amount: 1, Qty: 1, Consumers: 1, At: v.Now})
		}
		if minute%60 >= 50 {
			continue
		}
		if making == "" {
			best := math.MaxFloat64
			for _, item := range goods {
				free := UnreservedStock(v.Orders, "ezekiel", item, inv[item])
				cover := float64(free-ReadyOrderQtyReserved(v.Orders, "ezekiel", item)) / perDay[item]
				if free < limit[item] && cover < best {
					making, best = item, cover
				}
			}
			if making == "" {
				continue
			}
			left = CycleDurationSeconds(v.Recipes[making]) / 60
			if making == "shovel" && v.Spends("shovel", shovelIron) {
				left /= 2
				run.bars++
			}
		}
		if left--; left > 0 {
			continue
		}
		inv[making]++
		run.made[making]++
		making = ""
		for id := range v.Orders {
			if inv["shovel"] > 0 && id == oldestOrder(v.Orders) {
				inv["shovel"]--
				run.longestWait = max(run.longestWait, minute-ordered[id])
				delete(v.Orders, id)
			}
		}
	}
	return run
}

func oldestOrder(orders map[OrderID]*Order) OrderID {
	oldest := OrderID(0)
	for id := range orders {
		if oldest == 0 || id < oldest {
			oldest = id
		}
	}
	return oldest
}
