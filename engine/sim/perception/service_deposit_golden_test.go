package perception

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// service_deposit_golden_test.go — LLM-1428. The live 2026-12-18 offer: Hannah Boggs
// asks Lewis Walker to service the Inn's equipment for 16 coins, 8 of them now. His
// line said "offers 16 coins" and he took it for the whole price.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "wright_offered_deposit_for_equipment_service",
			summary: "LLM-1428: Lewis with Hannah in the Inn, her offer of 16 coins for equipment service waiting, 8 down. The " +
				"offer line says 8 come now and up to 8 more when the work is done, not 'when they collect'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := wrightWithInnkeeper()
				snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
					18770: {
						ID: 18770, BuyerID: "hannah", SellerID: "lewis",
						ItemKind: "equipment_service", Qty: 1, Amount: 16, Deposit: 8,
						ConsumerIDs: []sim.ActorID{"hannah"},
						State:       sim.PayLedgerStatePending,
						CreatedAt:   snap.PublishedAt.Add(-time.Minute),
						ExpiresAt:   snap.PublishedAt.Add(2 * time.Minute),
					},
				}
				return snap, "lewis", nil
			},
		},
		perceptionScenario{
			name: "wright_quote_taken_with_deposit",
			summary: "LLM-1428: Lewis's turn just after Hannah took his posted price with 8 of the 16 coins down. The handover " +
				"line says when the other 8 come, in the terms his rounds use for the same order.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := wrightPaidDeposit()
				return snap, "lewis", []sim.WarrantMeta{{
					TriggerActorID: "hannah",
					Reason: sim.ServeHandoverWarrantReason{
						LedgerID: 18770, Buyer: "hannah", ItemKind: "equipment_service", Qty: 1,
						Amount: 16, Deposit: 8, Service: sim.ServiceWrightWork, PaidAhead: true, ResolvedEventID: 9,
					},
					SourceEventID: 9,
				}}
			},
		},
		perceptionScenario{
			name: "innkeeper_paid_wright_deposit",
			summary: "LLM-1428: Hannah's side of the same deal. The settled-offers line says the work is still to be done, not that " +
				"Lewis will hand it over for her pack, which agrees with her orders and with '## Your equipment'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return wrightPaidDeposit(), "hannah", nil
			},
		},
		perceptionScenario{
			name: "wright_job_finished",
			summary: "LLM-1440: Lewis just after the job, with the other 8 coins taken. His trail says that he serviced the equipment " +
				"at Hannah's business, not that he delivered an equipment service, and the coin record says the 16 coins were for " +
				"work on a business, not for goods.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return wrightJobFinished(), "lewis", nil },
		},
		perceptionScenario{
			name:    "innkeeper_after_wrights_job",
			summary: "LLM-1440: Hannah's side of the finished job. Her 16 coins were for work on a business.",
			build:   func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return wrightJobFinished(), "hannah", nil },
		},
	)
}

// wrightPaidDeposit is wrightWithInnkeeper a minute after Lewis took the job with 8 of
// its 16 coins down: the settled ledger entry and the order the sale leaves open.
func wrightPaidDeposit() *sim.Snapshot {
	snap := wrightWithInnkeeper()
	snap.Actors["hannah"].Coins -= 8
	snap.Actors["lewis"].Coins += 8
	created := snap.PublishedAt.Add(-time.Minute)
	deposit := []sim.CoinPayment{{At: created, Amount: 8, Kind: sim.CoinPaymentForService, Service: sim.ServiceWrightWork}}
	snap.CoinRecord = map[sim.ActorID]map[sim.ActorID]*sim.CoinPairRecord{
		"hannah": {"lewis": {Paid: deposit}},
		"lewis":  {"hannah": {Received: deposit}},
	}
	snap.CoinRecordWindow = sim.DefaultCoinRecordWindow
	snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{
		18770: {
			ID: 18770, BuyerID: "hannah", SellerID: "lewis",
			ItemKind: "equipment_service", Qty: 1, Amount: 16, Deposit: 8,
			ConsumerIDs: []sim.ActorID{"hannah"},
			State:       sim.PayLedgerStateAccepted,
			CreatedAt:   created,
			ResolvedAt:  created,
		},
	}
	snap.Orders = map[sim.OrderID]*sim.Order{
		18770: {
			ID: 18770, LedgerID: 18770, State: sim.OrderStateReady, BuyerID: "hannah", SellerID: "lewis",
			Item: "equipment_service", Qty: 1, Amount: 16, Deposit: 8, ConsumerIDs: []sim.ActorID{"hannah"},
			CreatedAt: created, ExpiresAt: created.Add(24 * time.Hour),
		},
	}
	return snap
}

// wrightJobFinished is wrightPaidDeposit just after the job: the stone is used, the rest of
// the price is paid, and the order is closed.
func wrightJobFinished() *sim.Snapshot {
	snap := wrightPaidDeposit()
	done := snap.PublishedAt.Add(-10 * time.Second)
	snap.Actors["hannah"].Coins -= 8
	snap.Actors["lewis"].Coins += 8
	delete(snap.Actors["lewis"].Inventory, sim.WhetstoneKind)
	snap.VillageObjects["inn"].EquipmentUse = 0
	rest := sim.CoinPayment{At: done, Amount: 8, Kind: sim.CoinPaymentForService, Service: sim.ServiceWrightWork}
	hers, his := snap.CoinRecord["hannah"]["lewis"], snap.CoinRecord["lewis"]["hannah"]
	hers.Paid, his.Received = append(hers.Paid, rest), append(his.Received, rest)
	snap.Orders[18770].State, snap.Orders[18770].DeliveredAt = sim.OrderStateDelivered, &done
	snap.ActionLog = saleLog(done, "hannah", "Hannah Boggs", "lewis", "Lewis Walker", "equipment_service", true)
	snap.ActionLog[0].Amount = 8
	return snap
}

// wrightWithInnkeeper is the wright's village with Hannah's Inn, its equipment due for
// service, and Lewis standing in it with her. They know each other.
func wrightWithInnkeeper() *sim.Snapshot {
	snap := wrightVillageBase(0, 0)
	zero := 0
	snap.Actors["hannah"] = &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		Pos:               sim.TilePos{X: -80, Y: -126},
		WorkStructureID:   "inn",
		InsideStructureID: "inn",
		CurrentHuddleID:   "h1",
		Coins:             40,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{},
		Acquaintances:     map[string]sim.Acquaintance{"Lewis Walker": {}},
	}
	lewis := snap.Actors["lewis"]
	lewis.Pos = sim.TilePos{X: -80, Y: -125}
	lewis.InsideStructureID = "inn"
	lewis.CurrentHuddleID = "h1"
	lewis.Inventory[sim.WhetstoneKind] = 1
	lewis.Acquaintances = map[string]sim.Acquaintance{"Hannah Boggs": {}}
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{
		"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{"lewis": {}, "hannah": {}}},
	}
	snap.Structures["inn"] = plainStructure("inn", "Inn")
	snap.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", DisplayName: "Inn", Pos: sim.WorldPos{X: 640, Y: 320},
		OwnerActorID: "hannah", Tags: []string{sim.TagBusiness, "lodging"}, EquipmentUse: 150,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero}
	return snap
}
