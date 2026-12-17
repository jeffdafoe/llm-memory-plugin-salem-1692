package perception

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// order_ready_golden_test.go — LLM-1362. Order 18215, the shovel Elizabeth Ellis paid
// Ezekiel Crane 9 coins for on 2026-12-13. It was made by 10:51 that morning and
// lapsed on his shelf at 1:09 that night, because his line told him to wait for her
// and hers never said it was made.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "maker_finished_order_buyer_away",
			summary: "LLM-1362: Ezekiel has Elizabeth's prepaid shovel made and she is at her farm. The golden pins that the line " +
				"says it is set by and that she does not know, with the time it keeps, and that the messenger can take it to her. No line says where she is.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return finishedShovelSnap(nil), shovelMaker, nil
			},
		},
		perceptionScenario{
			name:    "maker_finished_order_balance_due",
			summary: "LLM-1362: as above, but Elizabeth still owes 5 coins on it. The messenger can only bring her word; she comes to pay.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return finishedShovelSnap(balanceDue), shovelMaker, nil
			},
		},
		perceptionScenario{
			name:    "maker_finished_order_word_given",
			summary: "LLM-1362: Elizabeth, who still owes 5 coins, has had word that her shovel is made. Ezekiel's line says so and offers nothing more to do.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return finishedShovelSnap(balanceDue, wordGiven), shovelMaker, nil
			},
		},
		perceptionScenario{
			name:    "maker_order_handed_over",
			summary: "LLM-1362: the messenger has handed Elizabeth her shovel. Ezekiel reads that the deal is settled, and the order is off his book.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := finishedShovelSnap(handedOver)
				snap.Actors[shovelMaker].Notices = broughtNotice(sim.OrderRoleSeller, snap.PublishedAt)
				return snap, shovelMaker, []sim.WarrantMeta{{TriggerActorID: shovelMaker, Reason: sim.ChangeNoticeWarrantReason{}}}
			},
		},
		perceptionScenario{
			name:    "buyer_order_handed_over",
			summary: "LLM-1362: the same moment for Elizabeth. She reads what she was brought and that she owes nothing, and carries the shovel.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := finishedShovelSnap(handedOver)
				snap.Actors[shovelBuyer].Notices = broughtNotice(sim.OrderRoleBuyer, snap.PublishedAt)
				return snap, shovelBuyer, []sim.WarrantMeta{{TriggerActorID: shovelBuyer, Reason: sim.ChangeNoticeWarrantReason{}}}
			},
		},
		perceptionScenario{
			name: "maker_finished_order_errand_refused",
			summary: "LLM-1362: the messenger is back ten minutes ago; he found Elizabeth asleep. Ezekiel reads the news, his line " +
				"says she still does not know, and no new errand is offered yet.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := finishedShovelSnap(func(snap *sim.Snapshot) {
					o := snap.Orders[shovelOrderID]
					o.ErrandFailed, o.ErrandFailedAt = sim.OrderErrandAsleep, snap.PublishedAt.Add(-10*time.Minute)
				})
				snap.Actors[shovelMaker].Notices = []sim.ChangeNotice{{
					ID: 1, OccurredAt: snap.PublishedAt.Add(-10 * time.Minute),
					Data: sim.OrderErrandFailedChange{MessengerName: "Zechariah Fox", BuyerName: "Elizabeth Ellis", Goods: "shovel", Why: sim.OrderErrandAsleep, GoodsThere: true},
				}}
				return snap, shovelMaker, []sim.WarrantMeta{{TriggerActorID: shovelMaker, Reason: sim.ChangeNoticeWarrantReason{}}}
			},
		},
		perceptionScenario{
			name: "buyer_finished_order_no_word",
			summary: "LLM-1362: Elizabeth's shovel is made, but nobody has told her. She reads what she read before it was made, and " +
				"has no reason to leave her farm.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return finishedShovelSnap(nil), shovelBuyer, nil
			},
		},
		perceptionScenario{
			name: "buyer_finished_order_word_given",
			summary: "LLM-1362: the messenger has just told Elizabeth. She reads the news, and her order line says the shovel is " +
				"made, where it is and until when, and to go and ask for it. She owes no shovels, so there is no farm upkeep section.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := finishedShovelSnap(wordGiven)
				snap.Actors[shovelBuyer].Notices = []sim.ChangeNotice{{
					ID: 1, OccurredAt: snap.PublishedAt,
					Data: sim.OrderReadyChange{MessengerName: "Zechariah Fox", SellerName: "Ezekiel Crane", Goods: "shovel", Place: "the Blacksmith"},
				}}
				return snap, shovelBuyer, []sim.WarrantMeta{{TriggerActorID: shovelBuyer, Reason: sim.ChangeNoticeWarrantReason{}}}
			},
		},
		perceptionScenario{
			name: "buyer_finished_order_balance_due_maker_here",
			summary: "LLM-1362: a shovel with 5 coins still due, and Elizabeth has come to the smithy and is talking with Ezekiel. " +
				"Her line tells her to ask for it, names the balance, and gives no place to walk to.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := finishedShovelSnap(balanceDue, wordGiven)
				snap.Huddles = map[sim.HuddleID]*sim.Huddle{"h": {ID: "h", Members: map[sim.ActorID]struct{}{shovelMaker: {}, shovelBuyer: {}}}}
				for _, id := range []sim.ActorID{shovelMaker, shovelBuyer} {
					snap.Actors[id].CurrentHuddleID, snap.Actors[id].InsideStructureID = "h", shovelSmithy
				}
				return snap, shovelBuyer, nil
			},
		},
		perceptionScenario{
			name: "farm_owner_shovels_ready_to_collect",
			summary: "LLM-1362: Elizabeth's farm needs 2 shovels and the one on order is made; she has had word and the smithy is open. " +
				"The farm upkeep line sends her for it, and nothing tells her to stay at or go back to her farm (the LLM-518 walk back and forth).",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return finishedShovelSnap(wordGiven, owesTwoShovels), shovelBuyer, nil
			},
		},
		perceptionScenario{
			name:    "farm_owner_shovels_ready_on_the_way",
			summary: "LLM-1362: as above, halfway to the smithy. The return-to-post line holds off.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return finishedShovelSnap(wordGiven, owesTwoShovels, func(snap *sim.Snapshot) {
					a := snap.Actors[shovelBuyer]
					a.InsideStructureID, a.Pos = "", sim.WorldPos{X: 1500, Y: 1500}.Tile()
				}), shovelBuyer, nil
			},
		},
		perceptionScenario{
			name:    "farm_owner_shovels_ready_smithy_shut",
			summary: "LLM-1362: as above at 5 in the afternoon, an hour after the smithy shut. She reads when it opens, and nothing sends her there now.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return finishedShovelSnap(wordGiven, owesTwoShovels, func(snap *sim.Snapshot) {
					*snap.LocalMinuteOfDay = 1020
					snap.PublishedAt = time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
				}), shovelBuyer, nil
			},
		},
	)
}

const (
	shovelMaker   = sim.ActorID("ezekiel")
	shovelBuyer   = sim.ActorID("elizabeth")
	shovelSmithy  = sim.StructureID("blacksmith")
	shovelFarm    = sim.StructureID("ellis_farm")
	shovelOrderID = sim.OrderID(18215)
)

// wordGiven is the state after the messenger has told her.
func wordGiven(snap *sim.Snapshot) {
	at := snap.PublishedAt
	snap.Orders[shovelOrderID].WordGivenAt = &at
}

// balanceDue has 4 of the 9 coins paid, so the messenger can only bring word.
func balanceDue(snap *sim.Snapshot) { snap.Orders[shovelOrderID].Deposit = 4 }

// handedOver is the state after the messenger has put the shovel in her hands.
func handedOver(snap *sim.Snapshot) {
	snap.Orders[shovelOrderID].State = sim.OrderStateDelivered
	snap.Actors[shovelMaker].Inventory = map[sim.ItemKind]int{}
	snap.Actors[shovelBuyer].Inventory = map[sim.ItemKind]int{"shovel": 1}
}

func broughtNotice(role string, at time.Time) []sim.ChangeNotice {
	return []sim.ChangeNotice{{ID: 1, OccurredAt: at, Data: sim.OrderBroughtChange{
		Role: role, MessengerName: "Zechariah Fox", SellerName: "Ezekiel Crane", BuyerName: "Elizabeth Ellis", Goods: "shovel",
	}}}
}

// owesTwoShovels gives her the coins that make the farm need 2.
func owesTwoShovels(snap *sim.Snapshot) {
	snap.Actors[shovelBuyer].Coins = 115
	snap.FarmUpkeepFloor, snap.FarmUpkeepCoinsPerShovel = 30, 40
}

// finishedShovelSnap is the village at 10:51 on the morning of 2026-12-13: the shovel
// just made, Ezekiel at his forge, Elizabeth at her farm, the messenger free.
func finishedShovelSnap(changes ...func(*sim.Snapshot)) *sim.Snapshot {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	published := time.Date(2026, 12, 13, 15, 51, 0, 0, time.UTC)
	agreed := time.Date(2026, 12, 14, 6, 9, 0, 0, time.UTC)
	minute := 651
	smithOpens, smithShuts, farmOpens, farmShuts := 420, 960, 570, 1110
	smithyPos, farmPos := sim.WorldPos{X: 3200, Y: 3200}, sim.WorldPos{X: 1000, Y: 1000}
	snap := &sim.Snapshot{
		PublishedAt:      published,
		VillageLocation:  loc,
		LocalDateUTC:     time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC),
		LocalMinuteOfDay: &minute,
		DawnMinute:       420,
		DuskMinute:       1140,
		DawnDuskMinuteOK: true,
		OrderMessenger:   "Zechariah Fox",
		Structures: map[sim.StructureID]*sim.Structure{
			shovelSmithy: plainStructure(shovelSmithy, "Blacksmith"),
			shovelFarm:   plainStructure(shovelFarm, "Ellis Farm"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(shovelSmithy): {ID: sim.VillageObjectID(shovelSmithy), DisplayName: "Blacksmith", Pos: smithyPos},
			sim.VillageObjectID(shovelFarm): {
				ID: sim.VillageObjectID(shovelFarm), DisplayName: "Ellis Farm", Pos: farmPos,
				OwnerActorID: shovelBuyer, Tags: []string{sim.TagFarm},
			},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"shovel": {Name: "shovel", DisplayLabel: "Shovel", DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels", Category: sim.ItemCategoryMaterial},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"shovel": {OutputItem: "shovel", OutputQty: 1, RateQty: 1, RatePerHours: 4},
		},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			shovelMaker: {
				Kind: sim.KindNPCShared, DisplayName: "Ezekiel Crane", Role: "blacksmith", State: sim.StateIdle,
				Pos: smithyPos.Tile(), WorkStructureID: shovelSmithy, InsideStructureID: shovelSmithy,
				ScheduleStartMin: &smithOpens, ScheduleEndMin: &smithShuts,
				Coins: 9, Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{"shovel": 1},
				RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "shovel", Source: sim.RestockSourceProduce, Max: 3}}},
				Acquaintances: map[string]sim.Acquaintance{"Elizabeth Ellis": {}},
			},
			shovelBuyer: {
				Kind: sim.KindNPCShared, DisplayName: "Elizabeth Ellis", Role: "dairykeeper", State: sim.StateIdle,
				Pos: farmPos.Tile(), WorkStructureID: shovelFarm, InsideStructureID: shovelFarm,
				ScheduleStartMin: &farmOpens, ScheduleEndMin: &farmShuts,
				Coins: 20, Needs: map[sim.NeedKey]int{}, Inventory: map[sim.ItemKind]int{},
				Acquaintances: map[string]sim.Acquaintance{"Ezekiel Crane": {}},
			},
		},
		Orders: map[sim.OrderID]*sim.Order{
			shovelOrderID: {
				ID: shovelOrderID, State: sim.OrderStateReady, BuyerID: shovelBuyer, SellerID: shovelMaker,
				Item: "shovel", Qty: 1, Amount: 9, ConsumerIDs: []sim.ActorID{shovelBuyer},
				CreatedAt: time.Date(2026, 12, 13, 13, 9, 0, 0, time.UTC), ReadyBy: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC),
				GoodsReadyAt: &published, AgreedExpiresAt: &agreed, ExpiresAt: time.Date(2026, 12, 14, 21, 0, 0, 0, time.UTC),
			},
		},
	}
	for _, change := range changes {
		if change != nil {
			change(snap)
		}
	}
	return snap
}
