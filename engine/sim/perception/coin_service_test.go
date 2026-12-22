package perception

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1440: a direction names each service it paid for, beside the other kinds. The tallies
// are in the order of sim.CoinServices: room, mending, wright's work, other.
func TestCoinDealingsSentence_Services(t *testing.T) {
	for _, tc := range []struct {
		name string
		d    sim.CoinDealings
		want string
	}{
		{"three nights", sim.CoinDealings{PaidCount: 3, PaidTotal: 12, PaidServices: sim.CoinServiceTallies{{Count: 3, Total: 12}}},
			"You have paid Hannah Boggs 12 coins across 3 payments for lodging."},
		{"one coin", sim.CoinDealings{ReceivedCount: 1, ReceivedTotal: 1, ReceivedAllSingle: true, ReceivedServices: sim.CoinServiceTallies{1: {Count: 1, Total: 1}}},
			"Hannah Boggs has paid you 1 coin for mending clothes."},
		{"goods and two services", sim.CoinDealings{PaidCount: 4, PaidTotal: 20, PaidGoodsCount: 2, PaidGoodsTotal: 8,
			PaidServices: sim.CoinServiceTallies{0: {Count: 1, Total: 4}, 2: {Count: 1, Total: 8}}},
			"You have paid Hannah Boggs 20 coins across 4 payments, 8 coins of it for goods, 4 coins of it for lodging and 8 coins of it for work on a business."},
		{"a service and a gift of coins", sim.CoinDealings{PaidCount: 2, PaidTotal: 6, PaidServices: sim.CoinServiceTallies{{Count: 1, Total: 4}}},
			"You have paid Hannah Boggs 6 coins across 2 payments, 4 coins of it for lodging."},
		{"a service no line knows", sim.CoinDealings{PaidCount: 1, PaidTotal: 5, PaidServices: sim.CoinServiceTallies{3: {Count: 1, Total: 5}}},
			"You have paid Hannah Boggs 5 coins for a service."},
	} {
		if got := coinDealingsSentence("Hannah Boggs", tc.d); got != tc.want {
			t.Errorf("%s: got  %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// A service that no line knows is not a delivery either.
func TestSelfActionLine_OtherService(t *testing.T) {
	view := SelfActionView{ActionType: sim.ActionTypeDelivered, Text: "1 haircut", CounterpartyName: "Hannah Boggs"}
	for service, want := range map[sim.ServiceKind]string{
		sim.ServiceOther: "You provided 1 haircut to Hannah Boggs",
		sim.NotAService:  "You delivered 1 haircut to Hannah Boggs",
	} {
		view.DeliveredService = service
		if got := selfActionLine(view, nil); got != want {
			t.Errorf("service %q: got %q, want %q", service, got, want)
		}
	}
}
