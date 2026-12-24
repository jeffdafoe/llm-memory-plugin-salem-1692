package sim

import "testing"

// LLM-1536: the boot seed reads a payment on an unpaid wage as a wage, as the live tally does.
func TestCoinPaymentKindFromRow_LateWage(t *testing.T) {
	if k := coinPaymentKindFromRow(CoinPaymentRow{WageLaborID: "145"}); k != CoinPaymentForWork {
		t.Errorf("a paid row with wage_labor_id is kind %v, want %v", k, CoinPaymentForWork)
	}
}
