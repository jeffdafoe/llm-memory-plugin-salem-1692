package perception

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// service_sale_golden_test.go — LLM-1431: a whole prompt just before and just after a
// mend or a room is sold.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "smith_clothes_just_mended",
			summary: "LLM-1431: Ezekiel a minute after Hannah mended his clothes for 4 coins. The settled-offers line says the " +
				"clothes are mended, not that the mending is in his pack, and nothing in the prompt sends him to buy it again.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, smith := smithAfterMending()
				return snap, smith, nil
			},
		},
		perceptionScenario{
			name: "mender_posted_price_taken",
			summary: "LLM-1431: Hannah's side of the same sale, when Ezekiel took her posted price. The line that wakes her and " +
				"her own trail both say that his clothes are mended, so she neither starts the work nor hands anything over.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, smith := smithAfterMending()
				return snap, "hannah", []sim.WarrantMeta{{TriggerActorID: smith, SourceEventID: 9, Reason: sim.ServeHandoverWarrantReason{
					LedgerID: 77, Buyer: smith, ItemKind: "mending", Qty: 1, Amount: 4, Service: sim.ServiceMending, ResolvedEventID: 9,
				}}}
			},
		},
		perceptionScenario{
			name: "guest_room_just_taken",
			summary: "LLM-1431: Ezekiel a minute after he paid John Ellis for a room tonight. The settled-offers line says the room " +
				"is his now.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return guestAfterRoomSale(0) },
		},
		perceptionScenario{
			name: "guest_room_booked_ahead",
			summary: "LLM-1431: the same guest after he paid for a room three nights from now. The line names the night and says " +
				"that John will check him in then, not that he will hand it over when it is ready.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return guestAfterRoomSale(3) },
		},
		perceptionScenario{
			name:    "keeper_offered_coins_for_a_room",
			summary: "LLM-1431: John's side before the sale. Ezekiel offers 4 coins for a night's stay, with no 'to keep' after it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap := tavernWithPayingGuest()
				snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{77: roomSale(snap, sim.PayLedgerStatePending)}
				return snap, "john", nil
			},
		},
	)
}

// smithAfterMending is the threadbare smith at the mender's a minute after the sale: the
// wear and one spool of thread are gone, and the order is closed.
func smithAfterMending() (*sim.Snapshot, sim.ActorID) {
	snap, smith, _ := smithWornClothesMenderPresent()
	snap.PublishedAt = time.Date(2026, 6, 25, 10, 0, 0, 0, time.UTC) // the trail and the settled line need a clock
	snap.Actors["hannah"].Goods.Set("linens", 1)                     // dressed, so her prompt is about the sale
	snap.Actors[smith].Goods = sim.GoodsOf(snap.Actors[smith].Goods.Counts())
	snap.Actors[smith].Coins -= 4
	snap.Actors["hannah"].Coins += 4
	snap.Actors["hannah"].Goods.Spend(sim.MendThreadKind, 1)
	sold := snap.PublishedAt.Add(-time.Minute)
	snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{77: {
		ID: 77, BuyerID: smith, SellerID: "hannah", ItemKind: "mending", Qty: 1, Amount: 4,
		ConsumerIDs: []sim.ActorID{smith}, State: sim.PayLedgerStateAccepted, CreatedAt: sold, ResolvedAt: sold,
	}}
	snap.Orders = map[sim.OrderID]*sim.Order{77: {
		ID: 77, LedgerID: 77, State: sim.OrderStateDelivered, BuyerID: smith, SellerID: "hannah", Item: "mending", Qty: 1, Amount: 4,
		ConsumerIDs: []sim.ActorID{smith}, CreatedAt: sold, DeliveredAt: &sold,
	}}
	snap.ActionLog = saleLog(sold, smith, "Ezekiel Crane", "hannah", "Hannah Boggs", "mending", true)
	recordFourCoins(snap, sold, smith, "hannah", sim.ServiceMending)
	return snap, smith
}

// guestAfterRoomSale is Ezekiel in John's tavern a minute after he paid for a room, for
// the night daysAhead from today. A room for tonight is his at the sale.
func guestAfterRoomSale(daysAhead int) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := tavernWithPayingGuest()
	bookRoomForEzekiel(snap, daysAhead)
	snap.ItemKinds["nights_stay"] = roomKind()
	sale := roomSale(snap, sim.PayLedgerStateAccepted)
	snap.PayLedger = map[sim.LedgerID]*sim.PayLedgerEntry{77: sale}
	snap.Orders[77].CreatedAt = sale.ResolvedAt
	snap.Actors["ezekiel"].Coins -= 4
	snap.Actors["john"].Coins += 4
	if daysAhead == 0 {
		snap.Orders[77].State, snap.Orders[77].DeliveredAt = sim.OrderStateDelivered, &sale.ResolvedAt
		checkout := snap.LocalDateStartsAt.Add(35 * time.Hour) // 11:00 tomorrow
		snap.Actors["ezekiel"].RoomAccess = map[sim.RoomAccessKey]*sim.RoomAccess{
			{RoomID: 1, Source: sim.AccessSourceLedger}: {RoomID: 1, Source: sim.AccessSourceLedger, LedgerID: 77, ExpiresAt: &checkout, Active: true},
		}
	}
	recordFourCoins(snap, sale.ResolvedAt, "ezekiel", "john", sim.ServiceRoom)
	snap.ActionLog = saleLog(sale.ResolvedAt, "ezekiel", "Ezekiel Crane", "john", "John Ellis", "nights_stay", daysAhead == 0)
	return snap, "ezekiel", nil
}

// tavernWithPayingGuest is keeperOffersRoomToCoinlessGuest with coins in the guest's purse.
func tavernWithPayingGuest() *sim.Snapshot {
	snap, _, _ := keeperOffersRoomToCoinlessGuest()
	snap.Actors["ezekiel"].Coins = 20
	snap.Actors["ezekiel"].Acquaintances = map[string]sim.Acquaintance{"John Ellis": {}}
	snap.Actors["john"].Acquaintances = map[string]sim.Acquaintance{"Ezekiel Crane": {}}
	snap.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{"nights_stay": roomKind()}
	return snap
}

// roomKind is the live catalog's row for a night's stay.
func roomKind() *sim.ItemKindDef {
	return &sim.ItemKindDef{Name: "nights_stay", DisplayLabel: "Night's Stay", DisplayLabelSingular: "night's stay", DisplayLabelPlural: "nights' stay",
		Category: "service", Capabilities: []string{"service", "lodging"}}
}

func roomSale(snap *sim.Snapshot, state sim.PayLedgerState) *sim.PayLedgerEntry {
	at := snap.PublishedAt.Add(-time.Minute)
	e := &sim.PayLedgerEntry{ID: 77, BuyerID: "ezekiel", SellerID: "john", ItemKind: "nights_stay", Qty: 1, Amount: 4,
		ConsumerIDs: []sim.ActorID{"ezekiel"}, State: state, CreatedAt: at, ExpiresAt: at.Add(3 * time.Minute)}
	if state != sim.PayLedgerStatePending {
		e.ResolvedAt = at
	}
	return e
}

// recordFourCoins puts the payment on the pair's coin record, as the sale does.
func recordFourCoins(snap *sim.Snapshot, at time.Time, buyer, seller sim.ActorID, service sim.ServiceKind) {
	paid := []sim.CoinPayment{{At: at, Amount: 4, Kind: sim.CoinPaymentForService, Service: service}}
	snap.CoinRecord = map[sim.ActorID]map[sim.ActorID]*sim.CoinPairRecord{
		buyer: {seller: {Paid: paid}}, seller: {buyer: {Received: paid}},
	}
	snap.CoinRecordWindow = sim.DefaultCoinRecordWindow
}

// saleLog is what a sale leaves in the action log: the buyer's payment, and the seller's
// delivery when the order closed at the sale.
func saleLog(at time.Time, buyer sim.ActorID, buyerName string, seller sim.ActorID, sellerName string, item sim.ItemKind, closed bool) []sim.ActionLogEntry {
	goods := []sim.ItemKindQty{{Kind: item, Qty: 1}}
	log := []sim.ActionLogEntry{{ActorID: buyer, OccurredAt: at, ActionType: sim.ActionTypePaid, Text: string(item), Goods: goods, Amount: 4, CounterpartyName: sellerName}}
	if closed {
		log = append(log, sim.ActionLogEntry{ActorID: seller, OccurredAt: at, ActionType: sim.ActionTypeDelivered, Text: string(item), Goods: goods, CounterpartyName: buyerName})
	}
	return log
}
