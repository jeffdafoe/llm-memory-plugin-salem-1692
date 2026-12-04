package sim

import (
	"math"
	"testing"
	"time"
)

// TestCommitPayTransfer_UndeliverableBundleMovesNoCoins: LLM-1126 — the coins
// move before a bundle is delivered, so every way the delivery can fail must be
// refused first.
func TestCommitPayTransfer_UndeliverableBundleMovesNoCoins(t *testing.T) {
	cases := []struct {
		name      string
		consumers []ActorID
		setUp     func(buyer, seller *Actor)
	}{
		{"a named person is not in the world", []ActorID{"bea", "gone"}, func(buyer, seller *Actor) {}},
		{"the seller is short of one good", nil, func(buyer, seller *Actor) { delete(seller.Inventory, "bread") }},
		{"the buyer's pack cannot hold the rest", nil, func(buyer, seller *Actor) { buyer.Inventory["bread"] = math.MaxInt }},
	}
	for _, tc := range cases {
		for _, consumeNow := range []bool{false, true} {
			name := tc.name + ", take home"
			if consumeNow {
				name = tc.name + ", eat here"
			}
			t.Run(name, func(t *testing.T) {
				buyer := &Actor{ID: "bea", DisplayName: "Bea", Coins: 20, Inventory: map[ItemKind]int{}}
				seller := &Actor{ID: "pru", DisplayName: "Prudence", Inventory: map[ItemKind]int{"cheese": 5, "bread": 5}}
				tc.setUp(buyer, seller)
				w := &World{
					Actors: map[ActorID]*Actor{"bea": buyer, "pru": seller},
					ItemKinds: map[ItemKind]*ItemKindDef{
						"cheese": {Name: "cheese"}, "bread": {Name: "bread"},
					},
				}
				entry := &PayLedgerEntry{
					ID: 1, BuyerID: "bea", SellerID: "pru", Amount: 8, ConsumeNow: consumeNow,
					ConsumerIDs: tc.consumers,
					Lines:       []QuoteLine{{ItemKind: "cheese", Qty: 1}, {ItemKind: "bread", Qty: 1}},
				}
				if _, err := commitPayTransfer(w, buyer, seller, entry, time.Now().UTC(), ""); err == nil {
					t.Fatal("the transfer succeeded, want a refusal")
				}
				if buyer.Coins != 20 || seller.Coins != 0 || seller.Inventory["cheese"] != 5 {
					t.Errorf("buyer coins %d, seller coins %d, seller cheese %d; want 20, 0, 5",
						buyer.Coins, seller.Coins, seller.Inventory["cheese"])
				}
			})
		}
	}
}
