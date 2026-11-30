package sim

import "testing"

// coin_token_test.go — LLM-290. The coin-token predicate behind the
// pay_with_item coin-payment translation and the pay_items / scene_quote /
// offer_trade steers.

func TestIsCoinToken(t *testing.T) {
	yes := []string{"coin", "coins", "Coin", "COINS", " coins ", "a coin", "the coins", "The Coin"}
	for _, s := range yes {
		if !IsCoinToken(s) {
			t.Errorf("IsCoinToken(%q) = false, want true", s)
		}
	}
	// Closed list: anything beyond the bare currency tokens is NOT matched —
	// a compound ("coin purse") or lookalike could be a real authored good.
	no := []string{"", "coinage", "coin purse", "gold", "bread", "coins of the realm"}
	for _, s := range no {
		if IsCoinToken(s) {
			t.Errorf("IsCoinToken(%q) = true, want false", s)
		}
	}
}
