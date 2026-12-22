package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// order_from_maker_test.go — LLM-1430: a villager who needs shovels for the farm, nails for
// a repair or working clothes reads who makes them to order, when nobody has one to sell her.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "farm_owner_smith_shelf_empty",
			summary: "LLM-1430, the 77 live prompts of 2026-12-17 to 22: Elizabeth is at Ellis Farm and needs 3 shovels for its " +
				"upkeep. The only maker is Ezekiel, and he holds none. She read 'Buy 3 fresh shovels from the blacksmith' with " +
				"no place to go. The golden pins that they have to be ordered, who makes them, and the destination of his " +
				"forge. It says nothing of what he owes others or has to work with.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, elizabeth := farmOwnerAwayFromSmith(0)
				return snap, elizabeth, nil
			},
		},
		perceptionScenario{
			name: "farm_owner_at_smith_shelf_empty",
			summary: "LLM-1430, live 2026-12-17 14:31: Elizabeth is with Ezekiel at the forge, still short of shovels, and he " +
				"holds none. The line did not say that she could order from him, and she walked home. The golden pins the " +
				"pay_with_item call for an order, in the words she reads when his last shovel is owed " +
				"(farm_owner_at_smith_only_shovel_is_owed).",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, elizabeth := farmOwnerAtSmith(0)
				return snap, elizabeth, nil
			},
		},
	)
}

// farmOwnerAwayFromSmith is farmOwnerAtSmith with Elizabeth at her own farm.
func farmOwnerAwayFromSmith(shovels int) (*sim.Snapshot, sim.ActorID) {
	snap, elizabeth := farmOwnerAtSmith(shovels)
	her := snap.Actors[elizabeth]
	her.CurrentHuddleID, her.InsideStructureID = "", ""
	her.Pos = sim.WorldPos{X: 100, Y: 100}.Tile()
	her.Acquaintances = map[string]sim.Acquaintance{"Ezekiel Crane": {}}
	snap.Actors["ezekiel"].CurrentHuddleID = ""
	snap.Actors["ezekiel"].InsideStructureID = "blacksmith"
	snap.Huddles = nil
	return snap, elizabeth
}

// stockGeneralStore adds the village distributor with qty of the good on his shelf. He
// makes nothing.
func stockGeneralStore(snap *sim.Snapshot, item sim.ItemKind, qty int) {
	snap.Structures["general_store"] = plainStructure("general_store", "General Store")
	snap.VillageObjects["general_store"] = &sim.VillageObject{ID: "general_store", DisplayName: "General Store",
		Pos: sim.WorldPos{X: 4000, Y: 4000}, OwnerActorID: "josiah", Tags: []string{sim.TagDistributor}}
	snap.Actors["josiah"] = &sim.ActorSnapshot{
		Kind: sim.KindNPCStateful, DisplayName: "Josiah Thorne", Role: "shopkeeper", State: sim.StateIdle,
		Pos: sim.WorldPos{X: 4000, Y: 4000}.Tile(), WorkStructureID: "general_store", InsideStructureID: "general_store",
		Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{item: qty},
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: item, Source: sim.RestockSourceBuy, Max: 5}}},
	}
}

const (
	orderAwayLine = "You need 3 fresh shovels to set the farm right for the season, and they have to be ordered. " +
		"Use move_to to reach the maker, then place your order with pay_with_item once you arrive:\n" +
		"  - Ezekiel Crane at the Blacksmith makes them to order (destination: blacksmith)\n"
	buyAtSmithLine = "Buy 3 fresh shovels to set the farm right for the season. Use move_to to reach a supplier, then pay_with_item once you arrive:\n" +
		"  - buy from Blacksmith (destination: blacksmith)\n"
	buyAtStoreLine = "Buy 3 fresh shovels to set the farm right for the season. Use move_to to reach a supplier, then pay_with_item once you arrive:\n" +
		"  - buy from General Store (destination: general_store)\n"
	noPlaceLine = "Buy 3 fresh shovels from the blacksmith to set the farm right for the season.\n"
	needLine    = "You need 3 fresh shovels to set the farm right for the season."
	restLine    = " Let it rest for now, and see to it later.\n"
)

func remember(a *sim.ActorSnapshot, key sim.ObservedStateKey) {
	a.Observed.Observe(key, spareStockNow.Add(-time.Hour))
}

// lastPaidSmith records what Elizabeth last gave Ezekiel for one shovel.
func lastPaidSmith(snap *sim.Snapshot, coins int) {
	buf := sim.NewRingBuffer[sim.PriceObservation](4)
	buf.Push(sim.PriceObservation{BuyerID: "elizabeth", Amount: coins, Qty: 1, Consumers: 1, At: spareStockNow.Add(-24 * time.Hour)})
	snap.PriceBook = map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{{SellerID: "ezekiel", Item: "shovel"}: buf}
}

// TestFarmUpkeep_AwayFromSmith walks what the farm owner reads at her farm, by what the
// smith has, who else sells shovels, and what she remembers of him.
func TestFarmUpkeep_AwayFromSmith(t *testing.T) {
	for _, tc := range []struct {
		name       string
		held, owed int
		set        func(snap *sim.Snapshot, her *sim.ActorSnapshot)
		want       string
		errand     bool // the cue sends her out, so the steer to her post holds off
	}{
		{"he has none", 0, 0, nil, orderAwayLine, true},
		{"his only one is owed", 1, 1, nil, orderAwayLine, true},
		{"he has one to spare", 1, 0, nil, buyAtSmithLine, true},
		{"he does not make them", 0, 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { snap.Actors["ezekiel"].RestockPolicy = nil }, noPlaceLine, false},
		{"no smith in the village", 0, 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { delete(snap.Actors, "ezekiel") }, noPlaceLine, false},
		{"the store has one", 0, 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { stockGeneralStore(snap, "shovel", 1) }, buyAtStoreLine, true},
		{"the store has one, and his only one is owed", 1, 1, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { stockGeneralStore(snap, "shovel", 1) }, buyAtStoreLine, true},
		{"the store has none", 0, 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { stockGeneralStore(snap, "shovel", 0) }, orderAwayLine, true},
		{"the store has one, but she found it shut", 0, 0, func(snap *sim.Snapshot, her *sim.ActorSnapshot) {
			stockGeneralStore(snap, "shovel", 1)
			remember(her, sim.ObservedStateKey{StructureID: "general_store", Condition: sim.ObservedClosed})
		}, orderAwayLine, true},
		// What ends the errand when he is out, or will not take the order.
		{"she found the smithy shut", 0, 0, func(_ *sim.Snapshot, her *sim.ActorSnapshot) {
			remember(her, sim.ObservedStateKey{StructureID: "blacksmith", Condition: sim.ObservedClosed})
		}, needLine + " You called at the Blacksmith not long ago and found it shut." + restLine, false},
		{"she found the smithy shut, and he has some", 9, 0, func(_ *sim.Snapshot, her *sim.ActorSnapshot) {
			remember(her, sim.ObservedStateKey{StructureID: "blacksmith", Condition: sim.ObservedClosed})
		}, needLine + " You called at the Blacksmith not long ago and found it shut." + restLine, false},
		{"she found the smithy and the store shut", 0, 0, func(snap *sim.Snapshot, her *sim.ActorSnapshot) {
			stockGeneralStore(snap, "shovel", 1)
			remember(her, sim.ObservedStateKey{StructureID: "blacksmith", Condition: sim.ObservedClosed})
			remember(her, sim.ObservedStateKey{StructureID: "general_store", Condition: sim.ObservedClosed})
		}, needLine + " You called at the General Store not long ago and found it shut. You called at the Blacksmith not long ago and found it shut." + restLine, false},
		{"he refused her twice", 0, 0, func(_ *sim.Snapshot, her *sim.ActorSnapshot) {
			remember(her, sim.ObservedStateKey{StructureID: "blacksmith", ItemKind: "shovel", Condition: sim.ObservedSaleStandoff})
		}, needLine + " You pressed for them at the Blacksmith not long ago and could not come to terms." + restLine, false},
		{"she knows a price she can pay", 0, 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { lastPaidSmith(snap, 10) },
			strings.TrimSuffix(orderAwayLine, "\n") + ", ~10 coins\n", true},
		// An order takes coin alone, so goods in her pack do not help.
		{"she knows a price she cannot pay", 0, 0, func(snap *sim.Snapshot, her *sim.ActorSnapshot) {
			lastPaidSmith(snap, 96)
			her.Inventory["milk"] = 20
		}, needLine + " You have not the means to pay for them at the Blacksmith." + restLine, false},
		{"she does not know him", 0, 0, func(_ *sim.Snapshot, her *sim.ActorSnapshot) { her.Acquaintances = nil },
			strings.Replace(orderAwayLine, "Ezekiel Crane at the Blacksmith makes", "The Blacksmith makes", 1), true},
		{"she needs only one", 0, 0, func(_ *sim.Snapshot, her *sim.ActorSnapshot) { her.Coins = 55 },
			strings.Replace(orderAwayLine, "3 fresh shovels to set the farm right for the season, and they have", "a fresh shovel to set the farm right for the season, and it has", 1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, elizabeth := farmOwnerAwayFromSmith(tc.held)
			oweShovels(snap, "moses", tc.owed)
			her := snap.Actors[elizabeth]
			if tc.set != nil {
				tc.set(snap, her)
			}
			p := Build(snap, elizabeth, nil)
			got := promptSection(combinedPrompt(Render(p, DefaultRenderConfig())), "## Farm upkeep")
			if !strings.Contains(got, tc.want) || strings.Count(got, "(destination: ") != strings.Count(tc.want, "(destination: ") {
				t.Errorf("got:\n%s\nwant this and no other place:\n%s", got, tc.want)
			}
			if p.FarmUpkeep.HasWalkToSupplier() != tc.errand || p.FarmUpkeep.Errand() != tc.errand {
				t.Errorf("HasWalkToSupplier = %v, Errand = %v, want both %v", p.FarmUpkeep.HasWalkToSupplier(), p.FarmUpkeep.Errand(), tc.errand)
			}
			// She may learn that he makes them, and nothing else about him.
			for _, told := range []string{"owed", "order for", "Moses", "iron", "holds"} {
				if strings.Contains(got, told) {
					t.Errorf("the line tells her more than she knows (%q):\n%s", told, got)
				}
			}
		})
	}
}

// TestFarmUpkeep_BesideSmith: the same, with the smith at her side.
func TestFarmUpkeep_BesideSmith(t *testing.T) {
	offer := func(state sim.PayLedgerState, ids ...sim.LedgerID) map[sim.LedgerID]*sim.PayLedgerEntry {
		out := map[sim.LedgerID]*sim.PayLedgerEntry{}
		for _, id := range ids {
			out[id] = &sim.PayLedgerEntry{ID: id, BuyerID: "elizabeth", SellerID: "ezekiel", ItemKind: "shovel", Qty: 3, Amount: 24,
				HuddleID: "smith_huddle", State: state, ExpiresAt: spareStockNow.Add(time.Hour)}
			if state != sim.PayLedgerStatePending {
				out[id].ResolvedAt = spareStockNow.Add(-time.Minute)
			}
		}
		return out
	}
	for _, tc := range []struct {
		name   string
		held   int
		set    func(snap *sim.Snapshot, her *sim.ActorSnapshot)
		want   string
		errand bool // she has a reason to be here, so the steer to her post holds off
	}{
		{"he has none", 0, nil, orderShovelsLine, true},
		{"he has one to spare", 1, nil, "Ezekiel Crane can spare only 1 just now, so buy what he has", true},
		// On the shelf comes first: she is sent there, not asked to order here.
		{"the store has one", 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { stockGeneralStore(snap, "shovel", 1) }, buyAtStoreLine, true},
		{"her offer is with him", 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
			snap.PayLedger = offer(sim.PayLedgerStatePending, 9)
		}, "Ezekiel Crane is here with you and your shovel offer is still with them", true},
		{"her offer is with him, and the store has one", 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
			stockGeneralStore(snap, "shovel", 1)
			snap.PayLedger = offer(sim.PayLedgerStatePending, 9)
		}, "Ezekiel Crane is here with you and your shovel offer is still with them", true},
		{"he refused her twice", 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
			snap.PayLedger = offer(sim.PayLedgerStateDeclined, 9, 10)
		}, "your offers for shovels aren't finding a deal right now", false},
		{"he refused her twice, and has some", 9, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
			snap.PayLedger = offer(sim.PayLedgerStateDeclined, 9, 10)
		}, "your offers for shovels aren't finding a deal right now", true},
		{"she has ordered", 0, func(snap *sim.Snapshot, _ *sim.ActorSnapshot) { oweShovels(snap, "elizabeth", 3) },
			"Upkeep calls for 3 shovels and you carry none, with 3 on order from the blacksmith.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, elizabeth := farmOwnerAtSmith(tc.held)
			if tc.set != nil {
				tc.set(snap, snap.Actors[elizabeth])
			}
			if got := upkeepSection(snap, elizabeth); !strings.Contains(got, strings.TrimSpace(tc.want)) {
				t.Errorf("want %q in:\n%s", tc.want, got)
			}
			if got := Build(snap, elizabeth, nil).FarmUpkeep.Errand(); got != tc.errand {
				t.Errorf("Errand = %v, want %v", got, tc.errand)
			}
		})
	}
}

// nailsForRepair is the worn Ellis Farm with its owner at pos, 1 nail of the 5 in hand, and
// a smith who holds held nails and can make more.
func nailsForRepair(pos sim.WorldPos, inside sim.StructureID, huddle sim.HuddleID, held int) (*sim.Snapshot, sim.ActorID) {
	snap, elizabeth, _ := ellisFarmWorn(pos, inside, huddle, 1)
	snap.PublishedAt = spareStockNow
	snap.Actors["ezekiel"].Inventory["nail"] = held
	snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{"nail": {Name: "nail", DisplayLabelSingular: "nail", DisplayLabelPlural: "nails"}}
	snap.Recipes = map[sim.ItemKind]*sim.ItemRecipe{"nail": {OutputItem: "nail", OutputQty: 5, RateQty: 5, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2}}
	return snap, elizabeth
}

// TestRepairNails_OrderFromSmith: the owner of a worn business reads who makes nails, at
// the business and away from it, and is not told to order nails that are on order.
func TestRepairNails_OrderFromSmith(t *testing.T) {
	const (
		atFarm  = "## Your business"
		offPost = "## Nails to mend your business"
		toOrder = "Ezekiel Crane is here with you and has no nails to spare just now, but makes more to order. You can place an order — call pay_with_item"
		walk    = walkToOrder + "  - Ezekiel Crane at the Blacksmith makes them to order (destination: blacksmith)"
	)
	farm, road, forge := sim.WorldPos{X: 100, Y: 100}, sim.WorldPos{X: 1000, Y: 1000}, sim.WorldPos{X: 2000, Y: 2000}
	// She needs 4 more nails. A full order covers them, a part order does not.
	order := func(snap *sim.Snapshot) {
		snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("ezekiel", "elizabeth", "nail", 4)}
	}
	partOrder := func(snap *sim.Snapshot) {
		snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("ezekiel", "elizabeth", "nail", 2)}
	}
	storeHasNails := func(snap *sim.Snapshot) { stockGeneralStore(snap, "nail", 5) }
	partAndStore := func(snap *sim.Snapshot) { partOrder(snap); storeHasNails(snap) }
	both := func(snap *sim.Snapshot) { order(snap); storeHasNails(snap) }
	for _, tc := range []struct {
		name    string
		pos     sim.WorldPos
		inside  sim.StructureID
		huddle  sim.HuddleID
		held    int
		set     func(*sim.Snapshot)
		section string
		want    string // "" = the section is not there
		errand  bool   // the return-to-post steer holds off
	}{
		{"at the farm", farm, "ellis_farm", "", 0, nil, atFarm,
			"Mending takes 5 nails and you have 1, and the rest have to be ordered. Once you have them, come back here and repair. " + walk, false},
		{"at the farm, he has nails", farm, "ellis_farm", "", 9, nil, atFarm, "buy them, then come back here and repair. Use move_to to reach a supplier, then pay_with_item once you arrive:\n  - buy from Blacksmith (destination: blacksmith)", false},
		{"at the farm, he is there", farm, "ellis_farm", "h", 0, nil, atFarm, "Mending takes 5 nails and you have 1. " + toOrder, false},
		{"at the farm, on order", farm, "ellis_farm", "", 0, order, atFarm, "Mending takes 5 nails and you have 1, with 4 on order. Mend it once you have them.", false},
		{"at the farm, on order, and the store has some", farm, "ellis_farm", "", 0, both, atFarm, "with 4 on order. Mend it once you have them.", false},
		{"at the farm, some on order", farm, "ellis_farm", "", 0, partOrder, atFarm, "Mending takes 5 nails and you have 1, with 2 on order — you'll need to buy more before you can mend it.", false},
		{"at the farm, some on order, and the store has some", farm, "ellis_farm", "", 0, partAndStore, atFarm,
			"Mending takes 5 nails and you have 1, with 2 on order — buy the other 2, then come back here and repair. Use move_to to reach a supplier, then pay_with_item once you arrive:\n  - buy from General Store (destination: general_store)", false},
		{"on the road", road, "", "", 0, nil, offPost, "you carry only 1 of the 5 nails a repair takes. The rest have to be ordered; once you have them, return to mend it. " + walk, true},
		{"on the road, he has nails", road, "", "", 9, nil, offPost, "Buy the rest, then return to mend it. Use move_to to reach a supplier", true},
		{"on the road, on order", road, "", "", 0, order, offPost, "", false},
		{"on the road, on order, and the store has some", road, "", "", 0, both, offPost, "", false},
		{"on the road, some on order", road, "", "", 0, partOrder, offPost, "", false},
		{"on the road, some on order, and the store has some", road, "", "", 0, partAndStore, offPost,
			"you carry only 1 of the 5 nails a repair takes, with 2 on order. Buy the other 2, then return to mend it. Use move_to to reach a supplier, then pay_with_item once you arrive:\n  - buy from General Store (destination: general_store)", true},
		{"at the forge, some on order, and he has more", forge, "blacksmith", "h", 9, partOrder, offPost,
			"with 2 on order. Buy the other 2, then return to mend it. Ezekiel Crane is here with you and sells nails. Buy it now — call pay_with_item with seller \"Ezekiel Crane\", item \"nail\", a qty up to 2,", true},
		{"at the forge", forge, "blacksmith", "h", 0, nil, offPost, toOrder, true},
		{"at the forge, on order", forge, "blacksmith", "h", 0, order, offPost, "", false},
		{"at the forge, some on order", forge, "blacksmith", "h", 0, partOrder, offPost, "has no nails to spare just now beyond what you have already ordered. Your order is still to be handed over — do not pay for it again.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, elizabeth := nailsForRepair(tc.pos, tc.inside, tc.huddle, tc.held)
			if tc.huddle != "" {
				snap.Huddles = map[sim.HuddleID]*sim.Huddle{tc.huddle: {ID: tc.huddle, Members: map[sim.ActorID]struct{}{elizabeth: {}, "ezekiel": {}}}}
			}
			if tc.set != nil {
				tc.set(snap)
			}
			p := Build(snap, elizabeth, nil)
			out := combinedPrompt(Render(p, DefaultRenderConfig()))
			got := promptSection(out, tc.section)
			if tc.want == "" && strings.Contains(out, tc.section) {
				t.Errorf("the section should not be there:\n%s", got)
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, got)
			}
			if away := tc.section == offPost; away && p.DutySteer.ToWork == tc.errand {
				t.Errorf("steered back to her post = %v, want %v", tc.errand, !tc.errand)
			}
			// The pay tool is offered on the same terms as the line that names it.
			if names := strings.Contains(got, "call pay_with_item"); names != NamesCoPresentSeller(p) {
				t.Errorf("NamesCoPresentSeller = %v, the line names the call = %v", !names, names)
			}
		})
	}
}

// TestWorkClothes_OrderFromMaker: a tailor with an empty shelf. No villager makes a garment
// today; the cue is ready for one.
func TestWorkClothes_OrderFromMaker(t *testing.T) {
	const nothing = "You have nothing fit to work in — what you stand up in will not take another week of it. "
	tailor := func(snap *sim.Snapshot, goods ...sim.ItemKind) *sim.ActorSnapshot {
		josiah := snap.Actors["josiah"]
		josiah.Inventory = map[sim.ItemKind]int{}
		josiah.RestockPolicy = &sim.RestockPolicy{}
		for _, g := range goods {
			josiah.RestockPolicy.Restock = append(josiah.RestockPolicy.Restock, sim.RestockEntry{Item: g, Source: sim.RestockSourceProduce, Max: 5})
			snap.Recipes[g] = &sim.ItemRecipe{OutputItem: g, OutputQty: 1, RateQty: 1, RatePerHours: 8}
		}
		return josiah
	}
	beside := func(snap *sim.Snapshot) {
		snap.Actors["worker"].CurrentHuddleID, snap.Actors["josiah"].CurrentHuddleID = "h", "h"
		snap.Huddles = map[sim.HuddleID]*sim.Huddle{"h": {ID: "h", Members: map[sim.ActorID]struct{}{"worker": {}, "josiah": {}}}}
	}
	for _, tc := range []struct {
		name string
		set  func(snap *sim.Snapshot)
		want string // "" = no section
	}{
		{"he holds none", func(snap *sim.Snapshot) { tailor(snap, "woolens") }, nothing + "A fresh set of woolens would set you right, and it has to be ordered. " +
			walkToOrder + "  - The General Store makes them to order (destination: general_store)"},
		{"one on the shelf comes before one to order", func(snap *sim.Snapshot) { tailor(snap, "linens", "woolens").Inventory["woolens"] = 2 },
			"A fresh set of woolens would set you right. Use move_to to reach a seller, then pay_with_item once you arrive:\n  - buy from General Store"},
		{"he is here", func(snap *sim.Snapshot) { tailor(snap, "woolens"); beside(snap) },
			"Josiah Thorne is here with you and has no sets of woolens to spare just now, but makes more to order."},
		{"on order, he is away", func(snap *sim.Snapshot) {
			tailor(snap, "linens", "woolens")
			snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("josiah", "worker", "woolens", 1)}
		}, ""},
		{"on order, he is here", func(snap *sim.Snapshot) {
			tailor(snap, "linens", "woolens")
			beside(snap)
			snap.Orders = map[sim.OrderID]*sim.Order{7: paidOrder("josiah", "worker", "woolens", 1)}
		}, ""},
		{"her offer for woolens is with him, and he has linens", func(snap *sim.Snapshot) {
			tailor(snap, "linens", "woolens").Inventory["linens"] = 3
			beside(snap)
			snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{9: {ID: 9, BuyerID: "worker", SellerID: "josiah", ItemKind: "woolens", Qty: 1, Amount: 12,
				HuddleID: "h", State: sim.PayLedgerStatePending, ExpiresAt: spareStockNow.Add(time.Hour)}}
		}, "Josiah Thorne is here with you and your sets of woolens offer is still with them"},
		{"he is here with one, his shop was shut", func(snap *sim.Snapshot) {
			tailor(snap, "linens", "woolens").Inventory["woolens"] = 2 // he wears one of them
			beside(snap)
			remember(snap.Actors["worker"], sim.ObservedStateKey{StructureID: "general_store", Condition: sim.ObservedClosed})
		}, "Josiah Thorne is here with you and sells sets of woolens. Buy it now"},
		{"he is here, and the wearer has no coin", func(snap *sim.Snapshot) { tailor(snap, "woolens"); beside(snap); snap.Actors["worker"].Coins = 0 }, ""},
		{"nobody makes any", func(snap *sim.Snapshot) { tailor(snap) }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, worker := workClothesSnapshot(map[sim.ItemKind]int{}, nil, sim.StateIdle)
			snap.PublishedAt = spareStockNow
			tc.set(snap)
			out := combinedPrompt(Render(Build(snap, worker, nil), DefaultRenderConfig()))
			if tc.want == "" && strings.Contains(out, "## Your clothes") {
				t.Errorf("the section should not be there:\n%s", promptSection(out, "## Your clothes"))
			}
			if !strings.Contains(promptSection(out, "## Your clothes"), tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, promptSection(out, "## Your clothes"))
			}
		})
	}
}

// TestOrderFromMaker_NotForStockOrFood: a shop that restocks and a hungry villager are not
// sent to a maker with an empty shelf (LLM-1430 left both as they were). The keeper could
// be sent to a maker who has nothing to work with, and an order feeds nobody tonight.
func TestOrderFromMaker_NotForStockOrFood(t *testing.T) {
	t.Run("restocking", func(t *testing.T) {
		for _, beside := range []bool{true, false} {
			snap, josiah, _ := shopkeeperAtIronmaster(0, 0)
			if !beside {
				snap.Actors[josiah].InsideStructureID, snap.Actors[josiah].CurrentHuddleID = "general_store", ""
				snap.Actors["malcolm"].CurrentHuddleID, snap.Huddles = "", nil
			}
			if out := combinedPrompt(Render(Build(snap, josiah, nil), DefaultRenderConfig())); strings.Contains(out, "## Restocking") || strings.Contains(out, "to order") {
				t.Errorf("beside him = %v: the ironmaster has no iron, and he is named:\n%s", beside, out)
			}
		}
	})
	t.Run("hunger", func(t *testing.T) {
		snap := &sim.Snapshot{
			PublishedAt: spareStockNow,
			Actors: map[sim.ActorID]*sim.ActorSnapshot{
				"john":  {Kind: sim.KindNPCStateful, DisplayName: "John Ellis", WorkStructureID: "tavern", Inventory: map[sim.ItemKind]int{}, RestockPolicy: producePolicy("stew", 10)},
				"lewis": {Kind: sim.KindNPCStateful, DisplayName: "Lewis Walker", Coins: 20, Inventory: map[sim.ItemKind]int{}},
			},
			Structures: map[sim.StructureID]*sim.Structure{"tavern": plainStructure("tavern", "Tavern")},
			ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
				"stew": {Name: "stew", DisplayLabel: "Stew", Category: sim.ItemCategoryFood, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 8}}},
			},
			Recipes: map[sim.ItemKind]*sim.ItemRecipe{"stew": {OutputItem: "stew", OutputQty: 1, RateQty: 1, RatePerHours: 1}},
		}
		if got := findVendorConsumables(snap, "lewis", "hunger", "ask the seller"); len(got) != 0 {
			t.Errorf("he is sent to an empty pot: %+v", got)
		}
	})
}
