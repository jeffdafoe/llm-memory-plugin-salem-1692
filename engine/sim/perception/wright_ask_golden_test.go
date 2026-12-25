package perception

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// wright_ask_golden_test.go — LLM-1107: the wright's ask never goes silent
// while the catalog prices the work. A wright has no standing price: he names
// a fresh rate to each owner in speech, and the rounds cue's ask is the only
// figure the engine puts on his page. Live, with the ask silent, Lewis took
// "three coin" from an unrelated relationship memory and sold the service for
// less than the stone it used. Two arms used to silence it:
//
//   - his recent rate covered the ask (the reseller's "a winning line carries
//     no nudge" rule) — now the ask holds at that rate ("ask N coins again");
//   - no coin purchase of the material in the window (gift, barter, or an old
//     buy) — now the material is priced at its catalog retail, in words that
//     do not say he paid it.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "wright_ask_rate_covers",
			summary: "LLM-1107 (a): Lewis co-present with Joseph, mill due. His stone cost 5 (ask 5 + margin 6 = 11) and " +
				"the work has lately brought him 12 a call. The ask holds at the rate he gets: 'ask 12 coins again', " +
				"with no 'or more' — not the old silence that let a stale memory set the price.",
			build: wrightAskRateCoversScenario,
		},
		perceptionScenario{
			name: "wright_ask_gift_stone",
			summary: "LLM-1107 (b): Lewis holds a stone he was given; his only coin purchase of a stone is eight days old, " +
				"outside the window. The walk steer still carries an ask, priced from the catalog: the stone 'would cost " +
				"about 4 coins to buy' (never 'cost you'), ask 10 or more.",
			build: wrightAskGiftStoneScenario,
		},
	)
}

func wrightAskRateCoversScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _ := equipmentScenarioBase(150, 1, "h1")
	addStoneCostHistory(snap, []int{5}, []int{12, 12})
	return snap, "lewis", nil
}

func wrightAskGiftStoneScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(150, 1, "")
	actors["lewis"].Pos = sim.VillageTile{X: 30, Y: -22}.Grid()
	addStoneCostHistory(snap, nil, nil)
	old := sim.NewRingBuffer[sim.PriceObservation](8)
	old.Push(sim.PriceObservation{BuyerID: "lewis", Amount: 5, Qty: 1, Consumers: 1,
		At: snap.PublishedAt.Add(-8 * 24 * time.Hour)})
	snap.PriceBook[sim.PriceBookKey{SellerID: "ezekiel", Item: sim.WhetstoneKind}] = old
	return snap, "lewis", nil
}

// obsRow is one price-book observation in the ask table: coins for qty units,
// age before the render clock, and the buyer when not the table's default.
type obsRow struct {
	amount, qty int
	age         time.Duration
	buyer       sim.ActorID
}

// TestWrightServiceAskNeverSilentWithACatalog tables the two arms LLM-1107
// turned from silence into a figure, for both services, plus the catalog gaps
// that still leave no figure to give.
func TestWrightServiceAskNeverSilentWithACatalog(t *testing.T) {
	day := 24 * time.Hour
	type want struct {
		cost, rate, ask    int
		atCatalog, holding bool
	}
	cases := []struct {
		name       string
		capability string
		buys       []obsRow // Lewis's purchases of the material, from Ezekiel
		sales      []obsRow // Lewis's sales of the service, to Ezekiel
		mutate     func(*sim.Snapshot)
		want       want
	}{
		{name: "rate above the ask holds at the rate", capability: sim.CapabilityEquipmentService,
			buys:  []obsRow{{amount: 5, qty: 1}},
			sales: []obsRow{{amount: 12, qty: 1}, {amount: 12, qty: 1}},
			want:  want{cost: 5, rate: 12, ask: 12, holding: true}},
		// The live case. His 1 coin + 1 iron buy filed no observation (a mixed
		// payment is never recorded: cascade/price_book.go), so the window holds
		// only the 5-coin stone: ask 5 + 6 = 11; 24 coins over two calls = 12.
		{name: "Lewis on 12-01 holds at 12", capability: sim.CapabilityEquipmentService,
			buys:  []obsRow{{amount: 5, qty: 1}},
			sales: []obsRow{{amount: 12, qty: 1}, {amount: 12, qty: 1}},
			want:  want{cost: 5, rate: 12, ask: 12, holding: true}},
		// The rounding boundary: 129 over 10 = 12.9 does not cover 13 (the floor
		// test) though it shows as 13, so "or more"; 130 over 10 covers, so held.
		{name: "12.9 realized shows 13 but does not hold", capability: sim.CapabilityEquipmentService,
			buys:  []obsRow{{amount: 7, qty: 1}},
			sales: []obsRow{{amount: 129, qty: 10}},
			want:  want{cost: 7, rate: 13, ask: 13}},
		{name: "13.0 realized holds", capability: sim.CapabilityEquipmentService,
			buys:  []obsRow{{amount: 7, qty: 1}},
			sales: []obsRow{{amount: 130, qty: 10}},
			want:  want{cost: 7, rate: 13, ask: 13, holding: true}},
		// 27 over two = 13.5: covers the ask of 13 (the floor-divide test), shown
		// and held at the nearest coin, 14.
		{name: "a half-coin rate holds at the shown figure", capability: sim.CapabilityEquipmentService,
			buys:  []obsRow{{amount: 7, qty: 1}},
			sales: []obsRow{{amount: 13, qty: 1}, {amount: 14, qty: 1}},
			want:  want{cost: 7, rate: 14, ask: 14, holding: true}},
		{name: "rate exactly the ask holds", capability: sim.CapabilityEquipmentService,
			buys:  []obsRow{{amount: 7, qty: 1}},
			sales: []obsRow{{amount: 13, qty: 1}},
			want:  want{cost: 7, rate: 13, ask: 13, holding: true}},
		{name: "no stone bought for coin: catalog stone", capability: sim.CapabilityEquipmentService,
			want: want{cost: 4, ask: 10, atCatalog: true}},
		{name: "a stone bought outside the window: catalog stone", capability: sim.CapabilityEquipmentService,
			buys: []obsRow{{amount: 7, qty: 1, age: 8 * day}},
			want: want{cost: 4, ask: 10, atCatalog: true}},
		{name: "another buyer's stone is not his: catalog stone", capability: sim.CapabilityEquipmentService,
			buys: []obsRow{{amount: 7, qty: 1, buyer: "joseph"}},
			want: want{cost: 4, ask: 10, atCatalog: true}},
		{name: "catalog stone under his rate holds at the rate", capability: sim.CapabilityEquipmentService,
			sales: []obsRow{{amount: 12, qty: 1}},
			want:  want{cost: 4, rate: 12, ask: 12, atCatalog: true, holding: true}},
		{name: "catalog stone over his rate keeps or more", capability: sim.CapabilityEquipmentService,
			sales: []obsRow{{amount: 6, qty: 1}},
			want:  want{cost: 4, rate: 6, ask: 10, atCatalog: true}},
		// Repair: 5 nails a job at the catalog 2 = 10, ask max(10 + 6, 16) = 16.
		{name: "no nails bought for coin: catalog nails", capability: sim.CapabilityBusinessRepair,
			want: want{cost: 10, ask: 16, atCatalog: true}},
		{name: "repair rate above the ask holds", capability: sim.CapabilityBusinessRepair,
			sales: []obsRow{{amount: 20, qty: 1}},
			want:  want{cost: 10, rate: 20, ask: 20, atCatalog: true, holding: true}},
		{name: "catalog nails under his rate keeps or more", capability: sim.CapabilityBusinessRepair,
			sales: []obsRow{{amount: 12, qty: 1}},
			want:  want{cost: 10, rate: 12, ask: 16, atCatalog: true}},
		// Nails bought for coin, in bulk: 15 for 5 = 3 a nail, 5 a job = 15,
		// ask 15 + 6 = 21.
		{name: "nails bought for coin set the repair ask", capability: sim.CapabilityBusinessRepair,
			buys: []obsRow{{amount: 15, qty: 5}},
			want: want{cost: 15, ask: 21}},
		{name: "an unpriced material recipe is still silent", capability: sim.CapabilityEquipmentService,
			buys:   []obsRow{{amount: 7, qty: 1}},
			sales:  []obsRow{{amount: 12, qty: 1}},
			mutate: func(s *sim.Snapshot) { s.Recipes[sim.WhetstoneKind].RetailPrice = 0 }},
		{name: "no service retail is still silent", capability: sim.CapabilityEquipmentService,
			buys:   []obsRow{{amount: 7, qty: 1}},
			sales:  []obsRow{{amount: 12, qty: 1}},
			mutate: func(s *sim.Snapshot) { s.Recipes["equipment_service"].RetailPrice = 0 }},
		{name: "no material recipe is still silent", capability: sim.CapabilityEquipmentService,
			sales:  []obsRow{{amount: 12, qty: 1}},
			mutate: func(s *sim.Snapshot) { delete(s.Recipes, sim.WhetstoneKind) }},
		{name: "a repair with boards costs both, and leaves him the same", capability: sim.CapabilityBusinessRepair,
			mutate: withBoards, want: want{cost: 16, ask: 22, atCatalog: true}},
		{name: "his own nail price, the boards at the catalog", capability: sim.CapabilityBusinessRepair,
			buys: []obsRow{{amount: 15, qty: 5}}, mutate: withBoards, want: want{cost: 21, ask: 27, atCatalog: true}},
		{name: "no catalog margin is still silent", capability: sim.CapabilityEquipmentService,
			sales:  []obsRow{{amount: 12, qty: 1}},
			mutate: func(s *sim.Snapshot) { s.Recipes[sim.WhetstoneKind].RetailPrice = 10 }},
	}
	for _, c := range cases {
		snap := wrightVillageBase(200, 150)
		if snap.PriceBook == nil {
			snap.PriceBook = map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{}
		}
		svcKind, _ := serviceItemKind(snap, c.capability)
		svc, _ := sim.WrightServiceOf(snap.ItemKinds, svcKind)
		ring := func(rows []obsRow, buyer sim.ActorID) *sim.RingBuffer[sim.PriceObservation] {
			r := sim.NewRingBuffer[sim.PriceObservation](8)
			for i, row := range rows {
				b := buyer
				if row.buyer != "" {
					b = row.buyer
				}
				// A row with no age is a day older than the one before it.
				age := row.age
				if age == 0 {
					age = time.Duration(i+1) * day
				}
				r.Push(sim.PriceObservation{BuyerID: b, Amount: row.amount, Qty: row.qty, Consumers: 1,
					At: snap.PublishedAt.Add(-age)})
			}
			return r
		}
		snap.PriceBook[sim.PriceBookKey{SellerID: "ezekiel", Item: svc.Material}] = ring(c.buys, "lewis")
		snap.PriceBook[sim.PriceBookKey{SellerID: "lewis", Item: svcKind}] = ring(c.sales, "ezekiel")
		if c.mutate != nil {
			c.mutate(snap)
		}
		got := wrightServiceAsk(snap, "lewis", c.capability)
		g := want{cost: got.MaterialCost, rate: got.RecentRate, ask: got.Ask,
			atCatalog: got.MaterialAtCatalog, holding: got.HoldsRate}
		if g != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, g, c.want)
		}
	}
}

// TestWrightAskClauseWording pins the two new sentence forms: a held rate ends
// "again" with no "or more" (an "or more" over a realized average lifts the
// price every sale), and a catalog-priced material never says he paid for it.
func TestWrightAskClauseWording(t *testing.T) {
	cases := []struct {
		name string
		s    *WrightCallService
		work string
		want string
	}{
		{name: "held rate", s: &WrightCallService{MaterialWord: "stone",
			WrightAsk: WrightAsk{MaterialCost: 5, RecentRate: 12, Ask: 12, HoldsRate: true}},
			want: "The stone for the work cost you about 5 coins, and of late the work has brought you about 12 coins — ask 12 coins again."},
		{name: "catalog stone", s: &WrightCallService{MaterialWord: "stone",
			WrightAsk: WrightAsk{MaterialCost: 4, Ask: 10, MaterialAtCatalog: true}},
			want: "The stone for the work would cost about 4 coins to buy — ask 10 coins or more."},
		{name: "catalog nails, held, two services", s: &WrightCallService{MaterialWord: "nails",
			WrightAsk: WrightAsk{MaterialCost: 10, RecentRate: 20, Ask: 20, MaterialAtCatalog: true, HoldsRate: true}},
			work: "for the mending",
			want: "The nails for the work would cost about 10 coins to buy, and of late the work has brought you about 20 coins — ask 20 coins again for the mending."},
		{name: "bought stone, under the ask (unchanged)", s: &WrightCallService{MaterialWord: "stone",
			WrightAsk: WrightAsk{MaterialCost: 7, RecentRate: 8, Ask: 13}},
			want: "The stone for the work cost you about 7 coins, and of late the work has brought you about 8 coins — ask 13 coins or more."},
	}
	for _, c := range cases {
		if got := wrightAskClause(c.s, c.work); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// askFigure matches the directive half of the ask with its coin figure.
var askFigure = regexp.MustCompile(`ask \d+ coins? (or more|again)`)

// TestGoldensWrightCallCarriesACoinFigure — LLM-1107 cross-scenario invariant:
// whenever the rounds cue renders a call (a due owner in the rounds, here or
// across the village), the call carries one coin ask per service it names.
// Every fixture prices its materials the way the live catalog does, so the
// only silent arm left — no catalog figure at all — never applies. Vacuity-
// guarded: the matrix must exercise both arms and both services.
func TestGoldensWrightCallCarriesACoinFigure(t *testing.T) {
	var calls, coPresent, walk, repairs int
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		p := Build(snap, actorID, warrants)
		if p.WrightRounds == nil || p.WrightRounds.Call == nil {
			continue
		}
		c := p.WrightRounds.Call
		calls++
		if c.CoPresent {
			coPresent++
		} else {
			walk++
		}
		services := 0
		// LLM-1255: each other owner here is a call of its own, with its own asks.
		for _, call := range append([]*WrightCallView{c}, p.WrightRounds.AlsoHere...) {
			if call.Equipment != nil {
				services++
			}
			if call.Repair != nil {
				services++
				repairs++
			}
		}
		out := renderScenario(sc)
		i := strings.Index(out, "## The wright's rounds")
		if i < 0 {
			t.Errorf("scenario %q: a call was built but the rounds cue did not render", sc.name)
			continue
		}
		section := out[i:]
		if j := strings.Index(section[1:], "\n## "); j >= 0 {
			section = section[:j+1]
		}
		if n := len(askFigure.FindAllString(section, -1)); n != services {
			t.Errorf("scenario %q: the call names %d service(s) but carries %d coin ask(s):\n%s",
				sc.name, services, n, section)
		}
	}
	if coPresent == 0 || walk == 0 || repairs == 0 {
		t.Fatalf("vacuous: calls=%d co-present=%d walk=%d with repair=%d — the matrix must exercise both arms and both services",
			calls, coPresent, walk, repairs)
	}
}
