package perception

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// ready_time_test.go — LLM-688: when made-to-order goods would be ready. The goldens pin
// the prompts; the tables walk the sum along each thing it counts.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "smith_offered_to_make_four_shovels_nails_in_the_works",
			summary: "LLM-688, the live 2026-12-15 case. 9:35 in the morning, a batch of nails 12 minutes from done, " +
				"and the smith's own offer to make Elizabeth Ellis 4 shovels standing; she asks him to name the day. " +
				"'## Your trade' is gone while a batch is in the works, so nothing said how long a shovel takes, and he " +
				"promised 'the fourth morning' on a guess. The offer line must say when the lot would be ready by his " +
				"posted hours (7 to 4) without bar iron and with it, and the closing hint must leave the day to him.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, smith := readySmith()
				smith.ProductionItem, smith.ProductionBatchQty, smith.ProductionRemainingSeconds = "nail", 1, 12*60
				snap.Quotes[7] = &sim.SceneQuote{
					ID: 7, SellerID: "ezekiel", TargetBuyer: "elizabeth", State: sim.SceneQuoteStateActive,
					Lines: []sim.QuoteLine{{ItemKind: "shovel", Qty: 4}}, Amount: 36, MakeToOrder: true,
					CreatedAt: snap.PublishedAt.Add(-time.Minute), ExpiresAt: snap.PublishedAt.Add(10 * time.Minute),
				}
				return snap, "ezekiel", nil
			},
		},
		perceptionScenario{
			name: "smith_two_orders_open_offered_more",
			summary: "LLM-688: the smith owes 1 shovel and 2 shovels on two orders, holds 2 bars of iron, and Elizabeth " +
				"Ellis offers coin for 2 more. Each order's line gives its own ready time, the second after the first; " +
				"the offer comes after both, with the iron spent by then, so it gives the time with bar iron too.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, smith := readySmith()
				smith.Goods.Set("iron", 2)
				smith.Goods.Set("water", 6)
				readyOrder(snap, 11, "shovel", 1)
				readyOrder(snap, 12, "shovel", 2)
				snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
					21: {
						ID: 21, BuyerID: "elizabeth", SellerID: "ezekiel", ItemKind: "shovel", Qty: 2, Amount: 18,
						ConsumerIDs: []sim.ActorID{"elizabeth"}, State: sim.PayLedgerStatePending,
						CreatedAt: snap.PublishedAt.Add(-20 * time.Second), ExpiresAt: snap.PublishedAt.Add(3 * time.Minute),
					},
				}
				return snap, "ezekiel", nil
			},
		},
		perceptionScenario{
			name: "smith_asked_when_before_any_offer",
			summary: "LLM-688: Elizabeth Ellis is in the forge and no offer stands, with nails in the works and 1 shovel " +
				"owed. '## Custom at hand' says how long a shovel takes and what work comes first, so that he has the " +
				"figures for a buyer who asks when.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, smith := readySmith()
				smith.ProductionItem, smith.ProductionBatchQty, smith.ProductionRemainingSeconds = "nail", 1, 12*60
				readyOrder(snap, 11, "shovel", 1)
				smith.BusinessownerState = &sim.BusinessownerState{}
				return snap, "ezekiel", nil
			},
		},
	)
}

// readySmith is the forge at 9:35 on Tuesday 15 December with Ezekiel at his post, open 7
// to 4, 4 flasks of water and no iron, and Elizabeth Ellis in his conversation.
func readySmith() (*sim.Snapshot, *sim.ActorSnapshot) {
	snap, id, _ := smithAndElizabethShovels(false, false)
	smith := snap.Actors[id]
	now, start, end := 575, 420, 960
	snap.LocalMinuteOfDay = &now
	snap.PublishedAt = time.Date(2026, 12, 15, 14, 35, 0, 0, time.UTC)
	snap.LocalDateUTC = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	smith.ScheduleStartMin, smith.ScheduleEndMin = &start, &end
	smith.Goods.Set("water", 4)
	smith.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "shovel", Source: sim.RestockSourceProduce, Max: 3},
		{Item: "nail", Source: sim.RestockSourceProduce, Max: 20},
		{Item: "iron", Source: sim.RestockSourceBuy, Max: 6},
	}}
	smith.Goods.Set("nail", 16)
	snap.ItemKinds["nail"] = &sim.ItemKindDef{Name: "nail", DisplayLabel: "Nail", DisplayLabelSingular: "nail", DisplayLabelPlural: "nails", Category: sim.ItemCategory("tool")}
	snap.Recipes["nail"] = &sim.ItemRecipe{
		OutputItem: "nail", OutputQty: 1, RateQty: 4, RatePerHours: 1,
		Inputs: []sim.RecipeInput{{Item: "water", Qty: 1}}, WholesalePrice: 1, RetailPrice: 2,
	}
	return snap, smith
}

// readyOrder opens an order at the smith's for a buyer who is not there.
func readyOrder(snap *sim.Snapshot, id sim.OrderID, item sim.ItemKind, qty int) *sim.Order {
	if snap.Orders == nil {
		snap.Orders = map[sim.OrderID]*sim.Order{}
	}
	snap.Actors["silence"] = &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: "Silence Walker", Role: "farmer", Needs: map[sim.NeedKey]int{}}
	o := &sim.Order{
		ID: id, State: sim.OrderStateReady, SellerID: "ezekiel", BuyerID: "silence", Item: item, Qty: qty,
		Amount: 9 * qty, ConsumerIDs: []sim.ActorID{"silence"},
		CreatedAt: snap.PublishedAt.Add(-time.Hour), ExpiresAt: snap.PublishedAt.Add(48 * time.Hour),
	}
	snap.Orders[id] = o
	return o
}

const (
	tomorrow      = " tomorrow"
	afterTomorrow = " the day after tomorrow"
)

// TestReadyTime_WhatTheSumCounts walks the sum for an offer of shovels (4 hours each, 2
// with bar iron) at 9:35, open 7 to 4: 6 h 25 min left today, then 9 hours a day.
func TestReadyTime_WhatTheSumCounts(t *testing.T) {
	inWorks := func(a *sim.ActorSnapshot, item sim.ItemKind, qty int, left time.Duration) {
		a.ProductionItem, a.ProductionBatchQty, a.ProductionRemainingSeconds = item, qty, int64(left.Seconds())
	}
	cases := []struct {
		name  string
		units int
		setup func(*sim.Snapshot, *sim.ActorSnapshot)
		want  ReadyTime
	}{
		{"one, nothing ahead: 13:35", 1, nil,
			ReadyTime{When: "by about 1:45 in the afternoon today", SpeedWhen: "by about 11:45 in the morning today"}},
		{"four, nothing ahead: 16 h = 6:25 + 9:00 + 0:35", 4, nil,
			ReadyTime{When: "by about 8 in the morning" + afterTomorrow, SpeedWhen: "by about 9 in the morning" + tomorrow}},
		{"the batch in the works comes first: 13:47", 1, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { inWorks(a, "nail", 1, 12*time.Minute) },
			ReadyTime{When: "by about 2 in the afternoon today", SpeedWhen: "by about noon today"}},
		{"the batch in the works is the lot: no batch of its own, no iron to spend on it", 1,
			func(_ *sim.Snapshot, a *sim.ActorSnapshot) { inWorks(a, "shovel", 1, time.Hour) },
			ReadyTime{When: "by about 10:45 in the morning today"}},
		{"a batch with its work done lands at once", 1,
			func(_ *sim.Snapshot, a *sim.ActorSnapshot) { inWorks(a, "shovel", 1, 0) },
			ReadyTime{When: "by about 9:45 in the morning today"}},
		{"two, one in the works: 10:35 + 4 h", 2,
			func(_ *sim.Snapshot, a *sim.ActorSnapshot) { inWorks(a, "shovel", 1, time.Hour) },
			ReadyTime{When: "by about 2:45 in the afternoon today", SpeedWhen: "by about 12:45 in the afternoon today"}},
		{"open orders come first: 3 + 1 shovels", 1, func(s *sim.Snapshot, a *sim.ActorSnapshot) { readyOrder(s, 1, "shovel", 3) },
			ReadyTime{When: "by about 8 in the morning" + afterTomorrow, SpeedWhen: "by about 3 in the afternoon" + tomorrow}},
		{"an order for another good comes first too: 13:50", 1, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("nail", 0)
			readyOrder(s, 1, "nail", 1)
		}, ReadyTime{When: "by about 2 in the afternoon today", SpeedWhen: "by about noon today"}},
		{"an order his shelf covers takes the stock, not the time", 1, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("shovel", 1)
			readyOrder(s, 1, "shovel", 1)
		}, ReadyTime{When: "by about 1:45 in the afternoon today", SpeedWhen: "by about 11:45 in the morning today"}},
		{"a finished order keeps its goods, though it was taken later", 1, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("shovel", 1)
			readyOrder(s, 1, "shovel", 1)
			at := s.PublishedAt
			readyOrder(s, 2, "shovel", 1).GoodsReadyAt = &at
		}, ReadyTime{When: "by about 9 in the morning" + tomorrow, SpeedWhen: "by about 3:45 in the afternoon today"}},
		{"closed orders and another maker's count for nothing", 1, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			readyOrder(s, 1, "shovel", 3).State = sim.OrderStateDelivered
			readyOrder(s, 2, "shovel", 3).SellerID = "elizabeth"
		}, ReadyTime{When: "by about 1:45 in the afternoon today", SpeedWhen: "by about 11:45 in the morning today"}},
		{"some on the shelf: one of two", 2, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Goods.Set("shovel", 1) },
			ReadyTime{When: "by about 1:45 in the afternoon today", SpeedWhen: "by about 11:45 in the morning today"}},
		{"iron for all: one time", 1, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Goods.Set("iron", 1) },
			ReadyTime{When: "by about 11:45 in the morning today"}},
		{"iron for one of two: 2 h + 4 h", 2, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Goods.Set("iron", 1) },
			ReadyTime{When: "by about 3:45 in the afternoon today", SpeedWhen: "by about 1:45 in the afternoon today"}},
		{"water for one of two", 2, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Goods.Set("water", 1) },
			ReadyTime{When: "by about 9 in the morning" + tomorrow, SpeedWhen: "by about 1:45 in the afternoon today", Short: []string{"water"}}},
		{"water for none: no time", 2, func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Goods.Set("water", 0) },
			ReadyTime{Lacks: []string{"water"}}},
		{"a hand at work until noon: 2 h 25 at one and a half, then 22.5 min", 1, func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.LaborProduceBoostPct = 50
			until := s.PublishedAt.Add(145 * time.Minute)
			s.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: {EmployerID: "ezekiel", State: sim.LaborStateWorking, WorkingUntil: &until}}
		}, ReadyTime{When: "by about 12:30 in the afternoon today", SpeedWhen: "by about 11 in the morning today"}},
		{"a hand who has not begun, and another's hand, speed nothing", 1, func(s *sim.Snapshot, _ *sim.ActorSnapshot) {
			s.LaborProduceBoostPct = 50
			until := s.PublishedAt.Add(145 * time.Minute)
			s.LaborLedger = map[sim.LaborID]*sim.LaborOffer{
				1: {EmployerID: "ezekiel", State: sim.LaborStateEnRoute, WorkingUntil: &until},
				2: {EmployerID: "elizabeth", State: sim.LaborStateWorking, WorkingUntil: &until},
			}
		}, ReadyTime{When: "by about 1:45 in the afternoon today", SpeedWhen: "by about 11:45 in the morning today"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, smith := readySmith()
			if tc.setup != nil {
				tc.setup(snap, smith)
			}
			got := newReckoner(snap, "ezekiel").forOffer([]lotGood{{"shovel", tc.units}})
			if got == nil {
				t.Fatal("no ready time")
			}
			if got.When != tc.want.When || got.SpeedWhen != tc.want.SpeedWhen ||
				!reflect.DeepEqual(got.Short, tc.want.Short) || !reflect.DeepEqual(got.Lacks, tc.want.Lacks) {
				t.Errorf("got %+v\nwant %+v", *got, tc.want)
			}
		})
	}
}

// TestReadyTime_Hours walks the clock: when the work is done, by the hours he keeps.
func TestReadyTime_Hours(t *testing.T) {
	set := func(now, start, end int) func(*sim.Snapshot, *sim.ActorSnapshot) {
		return func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.LocalMinuteOfDay, a.ScheduleStartMin, a.ScheduleEndMin = &now, &start, &end
		}
	}
	cases := []struct {
		name  string
		units int
		setup func(*sim.Snapshot, *sim.ActorSnapshot)
		want  string
	}{
		{"before opening, the work starts at opening", 1, set(300, 420, 960), "by about 11 in the morning today"},
		{"at opening", 1, set(420, 420, 960), "by about 11 in the morning today"},
		{"done just at closing is done today", 1, set(720, 420, 960), "by about 4 in the afternoon today"},
		{"a minute short of it runs into tomorrow", 1, set(721, 420, 960), "by about 7:30 in the morning tomorrow"},
		{"at closing, the work starts tomorrow", 1, set(960, 420, 960), "by about 11 in the morning tomorrow"},
		{"a night shift, before midnight", 1, set(1320, 1200, 240), "by about 2 in the morning tomorrow"},
		{"a night shift, after midnight", 1, set(60, 1200, 240), "by about 9 in the evening today"},
		{"a night shift that ends the work at midnight", 1, set(1200, 1200, 240), "by about midnight today"},
		{"he stays open late", 2, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			open := s.PublishedAt.Add(9 * time.Hour)
			a.OpenUntil = &open
		}, "by about 5:45 in the evening today"},
		{"a stay-open that is over counts for nothing", 2, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			open := s.PublishedAt.Add(-time.Hour)
			a.OpenUntil = &open
		}, "by about 9 in the morning tomorrow"},
		{"he closed early: nothing more today", 1, func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			shut := s.PublishedAt.Add(385 * time.Minute) // 4 in the afternoon, his closing time
			a.ClosedUntil = &shut
		}, "by about 11 in the morning tomorrow"},
		{"three days out names the weekday", 8, nil, "by about 3 in the afternoon on Friday, 3 days from now"},
		{"a week out counts the days", 20, nil, "in about 9 days"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, smith := readySmith()
			if tc.setup != nil {
				tc.setup(snap, smith)
			}
			got := newReckoner(snap, "ezekiel").forOffer([]lotGood{{"shovel", tc.units}})
			if got == nil || got.When != tc.want {
				t.Errorf("got %+v, want %q", got, tc.want)
			}
		})
	}
}

// TestReadyTime_NoTime: the states in which there is nothing to say.
func TestReadyTime_NoTime(t *testing.T) {
	cases := map[string]func(*sim.Snapshot, *sim.ActorSnapshot){
		"his free stock covers it":  func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.Goods.Set("shovel", 2) },
		"he makes nothing":          func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.RestockPolicy = nil },
		"he does not make this":     func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.RestockPolicy.Restock = a.RestockPolicy.Restock[1:] },
		"no recipe":                 func(s *sim.Snapshot, _ *sim.ActorSnapshot) { delete(s.Recipes, "shovel") },
		"no clock":                  func(s *sim.Snapshot, _ *sim.ActorSnapshot) { s.LocalMinuteOfDay = nil },
		"no hours":                  func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.ScheduleStartMin = nil },
		"hours that open and close": func(_ *sim.Snapshot, a *sim.ActorSnapshot) { a.ScheduleEndMin = a.ScheduleStartMin },
		"a corrupt batch in the works": func(_ *sim.Snapshot, a *sim.ActorSnapshot) {
			a.ProductionItem, a.ProductionBatchQty, a.ProductionRemainingSeconds = "shovel", 2, math.MaxInt64
		},
		"a corrupt order ahead": func(s *sim.Snapshot, _ *sim.ActorSnapshot) { readyOrder(s, 1, "shovel", 1<<60) },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			snap, smith := readySmith()
			setup(snap, smith)
			if got := newReckoner(snap, "ezekiel").forOffer([]lotGood{{"shovel", 2}}); got != nil {
				t.Errorf("got %+v, want none", *got)
			}
		})
	}
	if got := (*reckoner)(nil).forOrder(nil); got != nil || (*ReadyTime)(nil).clause() != "" || (*reckoner)(nil).aheadPhrase() != "" {
		t.Error("the nil forms must say nothing")
	}
}

// TestReadyTime_OrdersInTurn: each order waits for the ones taken before it, not for those
// after, and an order stalled on an input holds nothing else up.
func TestReadyTime_OrdersInTurn(t *testing.T) {
	snap, smith := readySmith()
	first, second := readyOrder(snap, 1, "shovel", 1), readyOrder(snap, 2, "shovel", 1)
	r := newReckoner(snap, "ezekiel")
	if got := r.forOrder(first).When; got != "by about 1:45 in the afternoon today" {
		t.Errorf("first: %q", got)
	}
	if got := r.forOrder(second).When; got != "by about 9 in the morning tomorrow" {
		t.Errorf("second: %q", got)
	}
	// The batch in the works makes the first one's shovel, and only that.
	smith.ProductionItem, smith.ProductionBatchQty, smith.ProductionRemainingSeconds = "shovel", 1, 3600
	if got := r.forOrder(first).When; got != "by about 10:45 in the morning today" {
		t.Errorf("first, in the works: %q", got)
	}
	if got := r.forOrder(second).When; got != "by about 2:45 in the afternoon today" {
		t.Errorf("second, first in the works: %q", got)
	}
	// A good he lacks the makings of waits, and the shovel does not wait with it.
	smith.ProductionItem = ""
	snap.Recipes["nail"].Inputs = []sim.RecipeInput{{Item: "iron", Qty: 1}}
	smith.Goods.Set("nail", 0)
	first.Item = "nail"
	if got := r.forOrder(second).When; got != "by about 1:45 in the afternoon today" {
		t.Errorf("second, first stalled: %q", got)
	}
}

// TestReadyTime_InputsAlongTheWay: the inputs are counted as he would have them when each
// batch starts, not as he holds them now. A shovel takes water, 4 hours; a whetstone takes
// iron, 1 hour; a batch of iron, 1 hour. No iron speeds a shovel here.
func TestReadyTime_InputsAlongTheWay(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*sim.Snapshot, *sim.ActorSnapshot)
		lot   []lotGood
		want  ReadyTime
	}{
		{"an earlier order takes the last water: the lot's time hangs on more", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("water", 1)
			readyOrder(s, 1, "shovel", 1)
		}, []lotGood{{"shovel", 1}}, ReadyTime{When: "by about 9 in the morning tomorrow", Short: []string{"water"}}},
		{"water for one of an earlier two: with more water, both come first", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("water", 1)
			readyOrder(s, 1, "shovel", 2)
		}, []lotGood{{"shovel", 1}}, ReadyTime{When: "by about 1 in the afternoon tomorrow", Short: []string{"water"}}},
		{"iron for one of an earlier three: the other two hold up no shovel", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("iron", 1)
			readyOrder(s, 1, "whetstone", 3)
		}, []lotGood{{"shovel", 1}}, ReadyTime{When: "by about 2:45 in the afternoon today"}},
		{"an earlier order takes another's iron: the second does not count", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("iron", 1)
			readyOrder(s, 1, "whetstone", 1)
			readyOrder(s, 2, "whetstone", 1)
		}, []lotGood{{"shovel", 1}}, ReadyTime{When: "by about 2:45 in the afternoon today"}},
		{"nor do the goods it has not made: the lot is not covered by them", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.Recipes["whetstone"].OutputQty = 2 // 2 hours for 2
			a.Goods.Set("iron", 1)
			readyOrder(s, 1, "whetstone", 2)
			readyOrder(s, 2, "whetstone", 1)
		}, []lotGood{{"whetstone", 1}}, ReadyTime{When: "by about 3:45 in the afternoon today", Short: []string{"bar iron"}}},
		{"an earlier order blocked on iron too: more water does not bring it in front", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.Recipes["whetstone"].Inputs = []sim.RecipeInput{{Item: "iron", Qty: 1}, {Item: "water", Qty: 2}}
			a.Goods.Set("water", 1)
			readyOrder(s, 1, "whetstone", 3)
		}, []lotGood{{"shovel", 2}}, ReadyTime{When: "by about 9 in the morning tomorrow", Short: []string{"water"}}},
		{"an earlier order's spare nail is the lot's makings", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.Recipes["nail"].OutputQty = 2 // half an hour for 2
			s.Recipes["shovel"].Inputs = []sim.RecipeInput{{Item: "nail", Qty: 1}}
			a.Goods.Set("nail", 0)
			readyOrder(s, 1, "nail", 1)
		}, []lotGood{{"shovel", 1}}, ReadyTime{When: "by about 2:15 in the afternoon today"}},
		{"the spare nail makes one of two: he can begin", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.Recipes["nail"].OutputQty = 2
			s.Recipes["shovel"].Inputs = []sim.RecipeInput{{Item: "nail", Qty: 1}}
			a.Goods.Set("nail", 0)
			readyOrder(s, 1, "nail", 1)
		}, []lotGood{{"shovel", 2}}, ReadyTime{When: "by about 9:30 in the morning tomorrow", Short: []string{"Nail"}}},
		{"a new tool brings its uses to the worn one", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.ItemKinds["hammer"] = &sim.ItemKindDef{Name: "hammer", DisplayLabel: "hammer", DurabilityUses: 10}
			s.Recipes["hammer"] = &sim.ItemRecipe{OutputItem: "hammer", OutputQty: 2, RateQty: 2, RatePerHours: 1}
			s.Recipes["shovel"].Inputs = []sim.RecipeInput{{Item: "hammer", Qty: 1}}
			a.RestockPolicy.Restock = append(a.RestockPolicy.Restock, sim.RestockEntry{Item: "hammer", Source: sim.RestockSourceProduce, Max: 3})
			a.Goods.Set("hammer", 1)
			a.Goods = a.Goods.WithToolWear(map[sim.ItemKind]int{"hammer": 1})
			readyOrder(s, 1, "shovel", 1)
			readyOrder(s, 2, "hammer", 1)
		}, []lotGood{{"shovel", 2}}, ReadyTime{When: "by about 2 in the afternoon tomorrow"}},
		{"the shelf's part of the lot is set aside: the shovel does not eat the iron bar", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("iron", 1)
			s.Recipes["shovel"].SpeedInputs = []sim.SpeedInput{{Item: "iron", Qty: 1, RatePct: 200}}
		}, []lotGood{{"shovel", 1}, {"iron", 1}},
			ReadyTime{When: "by about 1:45 in the afternoon today", SpeedWhen: "by about 11:45 in the morning today"}},
		{"the batch in the works brings the iron", func(_ *sim.Snapshot, a *sim.ActorSnapshot) {
			a.ProductionItem, a.ProductionBatchQty, a.ProductionRemainingSeconds = "iron", 1, 3600
		}, []lotGood{{"whetstone", 1}}, ReadyTime{When: "by about 11:45 in the morning today"}},
		{"a tool with one use left makes one of two", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.ItemKinds["hammer"] = &sim.ItemKindDef{Name: "hammer", DisplayLabel: "hammer", DurabilityUses: 10}
			s.Recipes["shovel"].Inputs = []sim.RecipeInput{{Item: "hammer", Qty: 1}}
			a.Goods.Set("hammer", 1)
			a.Goods = a.Goods.WithToolWear(map[sim.ItemKind]int{"hammer": 1})
		}, []lotGood{{"shovel", 2}}, ReadyTime{When: "by about 9 in the morning tomorrow", Short: []string{"hammer"}}},
		{"a tool with two uses left makes both", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			s.ItemKinds["hammer"] = &sim.ItemKindDef{Name: "hammer", DisplayLabel: "hammer", DurabilityUses: 10}
			s.Recipes["shovel"].Inputs = []sim.RecipeInput{{Item: "hammer", Qty: 1}}
			a.Goods.Set("hammer", 1)
			a.Goods = a.Goods.WithToolWear(map[sim.ItemKind]int{"hammer": 2})
		}, []lotGood{{"shovel", 2}}, ReadyTime{When: "by about 9 in the morning tomorrow"}},
		{"one good's speed input is the next one's makings: the faster time takes none of it", func(s *sim.Snapshot, a *sim.ActorSnapshot) {
			a.Goods.Set("iron", 1)
			s.Recipes["shovel"].SpeedInputs = []sim.SpeedInput{{Item: "iron", Qty: 2, RatePct: 200}}
		}, []lotGood{{"shovel", 1}, {"whetstone", 1}},
			ReadyTime{When: "by about 2:45 in the afternoon today", SpeedWhen: "by about 12:45 in the afternoon today"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap, smith := readySmith()
			snap.Recipes["shovel"].SpeedInputs = nil
			snap.Recipes["iron"] = &sim.ItemRecipe{OutputItem: "iron", OutputQty: 1, RateQty: 1, RatePerHours: 1}
			snap.Recipes["whetstone"] = &sim.ItemRecipe{OutputItem: "whetstone", OutputQty: 1, RateQty: 1, RatePerHours: 1, Inputs: []sim.RecipeInput{{Item: "iron", Qty: 1}}}
			smith.RestockPolicy.Restock = append(smith.RestockPolicy.Restock, sim.RestockEntry{Item: "whetstone", Source: sim.RestockSourceProduce, Max: 3})
			tc.setup(snap, smith)
			got := newReckoner(snap, "ezekiel").forOffer(tc.lot)
			if got == nil {
				t.Fatal("no ready time")
			}
			if got.When != tc.want.When || got.SpeedWhen != tc.want.SpeedWhen || !reflect.DeepEqual(got.Short, tc.want.Short) || len(got.Lacks) > 0 {
				t.Errorf("got %+v\nwant %+v", *got, tc.want)
			}
		})
	}
}

// TestOrderLine_InputInTheWorks: an order that waits on iron gives its ready time when the
// batch in the works is that iron, and none when it is not.
func TestOrderLine_InputInTheWorks(t *testing.T) {
	snap, smith := readySmith()
	snap.Recipes["shovel"].Inputs = []sim.RecipeInput{{Item: "iron", Qty: 1}}
	snap.Recipes["shovel"].SpeedInputs = nil
	readyOrder(snap, 1, "shovel", 1)
	order := func() OrderView {
		fromMe, _ := buildPendingOrderViews(snap, "ezekiel")
		return fromMe[0]
	}
	if o := order(); o.Ready != nil || len(o.MissingInputs) != 1 {
		t.Errorf("no iron coming: ready %+v, missing %v", o.Ready, o.MissingInputs)
	}
	smith.ProductionItem, smith.ProductionBatchQty, smith.ProductionRemainingSeconds = "iron", 1, 3600
	if o := order(); o.Ready == nil || o.Ready.When != "by about 2:45 in the afternoon today" || len(o.MissingInputs) > 0 {
		t.Errorf("iron in the works: ready %+v, missing %v", o.Ready, o.MissingInputs)
	}
	out := combinedPrompt(Render(Build(snap, "ezekiel", nil), DefaultRenderConfig()))
	if want := "you've yet to make it; by your working hours it would be ready by about 2:45 in the afternoon today"; !strings.Contains(out, want) {
		t.Errorf("the prompt lacks %q:\n%s", want, promptSection(out, "## Orders to deliver"))
	}
}

// TestReadyTime_StockUsedUpByAnEarlierOrder: the bar of iron the lot counts on goes into an
// earlier order's shovel, and he buys his iron, so there is no telling when he has another.
func TestReadyTime_StockUsedUpByAnEarlierOrder(t *testing.T) {
	snap, smith := readySmith()
	smith.Goods.Set("iron", 1)
	readyOrder(snap, 1, "shovel", 1)
	if got := newReckoner(snap, "ezekiel").forOffer([]lotGood{{"shovel", 1}, {"iron", 1}}); got != nil {
		t.Errorf("got %+v, want none", *got)
	}
}

// TestReadyTime_BatchLeftovers: what a batch makes beyond one order goes to the next, at
// the time that batch is done.
func TestReadyTime_BatchLeftovers(t *testing.T) {
	snap, _ := readySmith()
	snap.Recipes["shovel"].OutputQty = 3 // 12 hours a batch, 3 at a time
	readyOrder(snap, 1, "shovel", 1)
	readyOrder(snap, 2, "nail", 20) // 4 nails short: an hour more
	third := readyOrder(snap, 3, "shovel", 2)
	r := newReckoner(snap, "ezekiel")
	if got := r.forOrder(third); got.When != "by about 1 in the afternoon tomorrow" || got.Batches != 0 {
		t.Errorf("got %+v, want the first order's batch", *got)
	}
}

// TestReadyTime_WornBusiness: a worn forge works at the sapped rate, and at pct 0 there is
// no time to give.
func TestReadyTime_WornBusiness(t *testing.T) {
	snap, _ := readySmith()
	stall := &sim.VillageObject{ID: "crane_forge", OwnerActorID: "ezekiel", Tags: []string{sim.TagBusiness}, Wear: 100}
	snap.VillageObjects["crane_forge"] = stall
	snap.StallWearRepairThreshold, snap.StallWearDegradeThreshold, snap.StallDegradedProducePct = 50, 80, 50
	if !ownerBusinessDegraded(snap, "ezekiel") {
		t.Fatal("the fixture's forge is not degraded")
	}
	got := newReckoner(snap, "ezekiel").forOffer([]lotGood{{"shovel", 1}})
	if got == nil || got.When != "by about 9 in the morning tomorrow" {
		t.Errorf("at half rate: %+v", got)
	}
	snap.StallDegradedProducePct = 0
	if got := newReckoner(snap, "ezekiel").forOffer([]lotGood{{"shovel", 1}}); got != nil {
		t.Errorf("stopped: %+v", *got)
	}
}

func TestReadyTimeClause(t *testing.T) {
	cases := []struct {
		r    ReadyTime
		want string
	}{
		{ReadyTime{When: "WHEN", Units: 1, Batches: 1}, "; by your working hours it would be ready WHEN"},
		{ReadyTime{When: "WHEN", Units: 3, Batches: 3}, "; by your working hours the last of them would be ready WHEN"},
		{ReadyTime{When: "WHEN", SpeedWhen: "SOONER", Speeds: []string{"bar iron"}, Units: 3, Batches: 3},
			"; by your working hours the last of them would be ready WHEN, or SOONER with bar iron for every one"},
		{ReadyTime{When: "WHEN", SpeedWhen: "SOONER", Speeds: []string{"bar iron"}, Units: 2, Batches: 1},
			"; by your working hours the last of them would be ready WHEN, or SOONER with bar iron"},
		{ReadyTime{When: "WHEN", Short: []string{"water"}, Units: 2, Batches: 2},
			"; by your working hours the last of them would be ready WHEN, once you have more water than you hold now"},
		{ReadyTime{Lacks: []string{"water"}, Units: 2, Batches: 2}, "; you've no water to make them with yet"},
	}
	for _, tc := range cases {
		if got := tc.r.clause(); got != tc.want {
			t.Errorf("got  %q\nwant %q", got, tc.want)
		}
	}
}

func TestMakingPhrase(t *testing.T) {
	snap, smith := readySmith()
	check := func(kind sim.ItemKind, want string) {
		t.Helper()
		if got := makingPhrase(snap, smith, kind); got != want {
			t.Errorf("%s: got %q, want %q", kind, got, want)
		}
	}
	check("shovel", "about 4 hours of work each, or about 2 hours with bar iron")
	check("nail", "about 15 minutes of work each")
	smith.Goods.Set("iron", 1)
	check("shovel", "about 2 hours of work each while your bar iron lasts, about 4 hours without")
	snap.Recipes["nail"].OutputQty = 8
	check("nail", "about 2 hours of work for 8")
	check("water", "")
}

// TestReadyTimeHintTracksTheTimes: over every scenario, the hint that leaves the day to
// the maker is in the prompt exactly when a ready time is.
func TestReadyTimeHintTracksTheTimes(t *testing.T) {
	seen := false
	for _, sc := range perceptionScenarios {
		snap, id, warrants := sc.build()
		out := combinedPrompt(Render(Build(snap, id, warrants), DefaultRenderConfig()))
		times, hint := strings.Contains(out, "; by your working hours "), strings.Contains(out, strings.TrimSpace(readyTimeHint))
		if times != hint {
			t.Errorf("scenario %q: ready time shown = %v, hint shown = %v", sc.name, times, hint)
		}
		seen = seen || times
	}
	if !seen {
		t.Fatal("no scenario shows a ready time")
	}
}
