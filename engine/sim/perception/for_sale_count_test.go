package perception

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// for_sale_count_test.go — LLM-1421: "Your goods to sell" names what the sell tool
// accepts. A unit a buyer has already paid for, or one the keeper keeps for his own
// use, is not in the count.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "keeper_asked_for_more_bread_than_is_free",
			summary: "LLM-1421: John Ellis carries 5 loaves of bread and owes 2 of them on Hannah's paid order. Jefferey " +
				"asks for 4, which is more than he can spare and no more than he carries. The golden pins '3 to spare' in " +
				"both the carry line and 'Your goods to sell', and Hannah's order in '## Orders to deliver'.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return keeperWithBread(5, 2)
			},
		},
		perceptionScenario{
			name: "smith_with_every_shovel_owed",
			summary: "LLM-1421, live 2026-12-20: the smith has made 1 of the 2 shovels a buyer has paid for, and Elizabeth " +
				"is in the forge. The shovel in his pack is not his to sell, but the next one is his to make: the golden " +
				"pins 'none to spare — yours to make to order'. A shovel missing from the list is the LLM-619 defect.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, smith := readySmith()
				smith.BusinessownerState = &sim.BusinessownerState{}
				smith.Goods.Set("shovel", 1)
				readyOrder(snap, 11, "shovel", 2)
				return snap, "ezekiel", nil
			},
		},
	)
}

// keeperWithBread is the Tavern of keeperWithPotOn with no pot on: John holds loaves he
// bought in and does not make, owes some of them to Hannah, and Jefferey asks for 4.
func keeperWithBread(held, owed int) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, john, warrants := keeperWithPotOn(0)
	snap.Actors[john].ProductionItem = ""
	snap.Actors[john].Goods.Set("bread", held)
	snap.ItemKinds["bread"] = &sim.ItemKindDef{
		Name: "bread", DisplayLabel: "Bread", DisplayLabelSingular: "loaf of bread", DisplayLabelPlural: "loaves of bread",
		Category: sim.ItemCategoryFood, Capabilities: []string{"portable"},
		Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 8}},
	}
	oweHannah(snap, "bread", owed)
	warrants[0].Reason = sim.PCSpeechWarrantReason{SpeechID: 1, Speaker: "jefferey", Excerpt: "Four loaves of bread for the road, John"}
	return snap, john, warrants
}

// oweHannah opens a paid order at John's for Hannah, who is not there. 0 opens none.
func oweHannah(snap *sim.Snapshot, item sim.ItemKind, qty int) {
	if qty <= 0 {
		return
	}
	snap.Actors["hannah"] = &sim.ActorSnapshot{Kind: sim.KindNPCStateful, DisplayName: "Hannah Boggs", Role: "innkeeper", Needs: map[sim.NeedKey]int{}}
	snap.Orders = map[sim.OrderID]*sim.Order{7: {
		ID: 7, State: sim.OrderStateReady, SellerID: "john", BuyerID: "hannah", Item: item, Qty: qty, Amount: 2 * qty,
		ConsumerIDs: []sim.ActorID{"hannah"},
		CreatedAt:   snap.PublishedAt.Add(-time.Hour), ExpiresAt: snap.PublishedAt.Add(24 * time.Hour),
	}}
}

var forSaleLine = regexp.MustCompile(`(?m)^Your goods to sell: (.*)\.$`)

// TestForSaleCount_Rows walks what the list and the carry line say of one good, by how
// many John holds and how many of them he owes.
func TestForSaleCount_Rows(t *testing.T) {
	const orderLine = "- #7: "
	for _, tc := range []struct {
		name       string
		item       sim.ItemKind
		held, owed int
		listed     string // "" is not in the list
		carried    string
	}{
		{"owes none", "bread", 5, 0, "Bread (5 on hand)", "loaves of bread (x5)"},
		{"owes some", "bread", 5, 2, "Bread (3 to spare)", "loaves of bread (x5, 3 to spare)"},
		{"owes all but one", "bread", 5, 4, "Bread (1 to spare)", "loaves of bread (x5, 1 to spare)"},
		{"owes all", "bread", 2, 2, "", "loaves of bread (x2, held for a buyer's order — not for trade)"},
		{"owes more than he holds", "bread", 2, 6, "", "loaves of bread (x2, held for a buyer's order — not for trade)"},
		{"eat-here, owes none", "stew", 5, 0, "Stew (5 on hand)", "bowls of stew (x5, to eat here — not for trade)"},
		{"eat-here, owes some", "stew", 5, 2, "Stew (3 to spare)", "bowls of stew (x5, 2 held for buyers' orders, the rest to eat here — not for trade)"},
		{"eat-here, owes all", "stew", 2, 2, "", "bowls of stew (x2, held for a buyer's order — not for trade)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, john, warrants := keeperWithBread(0, 0)
			snap.Actors[john].Goods.Set(tc.item, tc.held)
			oweHannah(snap, tc.item, tc.owed)
			out := combinedPrompt(Render(Build(snap, john, warrants), DefaultRenderConfig()))
			want := "Ale (19 on hand)" // always there, so the list always renders
			if tc.listed != "" {
				want += ", " + tc.listed
			}
			m := forSaleLine.FindStringSubmatch(out)
			if m == nil || m[1] != want {
				t.Errorf("list %q, want %q", m, want)
			}
			if !strings.Contains(out, ", "+tc.carried) {
				t.Errorf("carry line does not say %q:\n%s", tc.carried, out)
			}
			// The owed goods still have to reach their buyer.
			if got := strings.Contains(out, orderLine); got != (tc.owed > 0) {
				t.Errorf("order line present = %v with %d owed", got, tc.owed)
			}
		})
	}
}

// TestForSaleCount_KeptForOwnUse: the garment on his back is not for sale either, and one
// prompt calls a good "not for trade" and lists it for sale no longer.
func TestForSaleCount_KeptForOwnUse(t *testing.T) {
	for held, want := range map[int]string{1: "", 2: "Bread (1 to spare)"} {
		snap, john, warrants := keeperWithBread(held, 0)
		snap.ItemKinds["bread"].WearMinutes = 600 // makes the good a garment
		m := forSaleLine.FindStringSubmatch(combinedPrompt(Render(Build(snap, john, warrants), DefaultRenderConfig())))
		if m == nil || strings.Contains(m[1], "Bread") != (want != "") || !strings.Contains(m[1], want) {
			t.Errorf("%d held: list %q, want %q in it", held, m, want)
		}
	}
}

// TestForSaleCount_MadeToOrder: a good he makes stays on the list with every unit owed,
// because the sell tool takes an order for the next one. Without the makings it goes, as
// it does with an empty shelf (LLM-619).
func TestForSaleCount_MadeToOrder(t *testing.T) {
	const (
		spareLine = "A good you have none to spare of but can make is still yours to sell — call sell for it"
		bareLine  = "A good you have none of but can make is still yours to sell — call sell for it"
	)
	for _, tc := range []struct {
		name              string
		held, owed, water int
		listed, steer     string
	}{
		{"none held", 0, 0, 4, "Shovel (none on hand — yours to make to order, ", bareLine},
		{"some free", 3, 2, 4, "Shovel (1 to spare)", ""},
		{"every one owed", 2, 2, 4, "Shovel (none to spare — yours to make to order, ", spareLine},
		{"owes more than he holds", 1, 3, 4, "Shovel (none to spare — yours to make to order, ", spareLine},
		{"every one owed, no makings", 2, 2, 0, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, smith := readySmith()
			smith.BusinessownerState = &sim.BusinessownerState{}
			smith.Goods.Set("shovel", tc.held)
			smith.Goods.Set("water", tc.water)
			if tc.owed > 0 {
				readyOrder(snap, 11, "shovel", tc.owed)
			}
			out := combinedPrompt(Render(Build(snap, "ezekiel", nil), DefaultRenderConfig()))
			m := forSaleLine.FindStringSubmatch(out)
			if m == nil || strings.Contains(m[1], "Shovel") != (tc.listed != "") || !strings.Contains(m[1], tc.listed) {
				t.Errorf("list %q, want %q in it", m, tc.listed)
			}
			for _, line := range []string{spareLine, bareLine} {
				if got := strings.Contains(out, line); got != (line == tc.steer) {
					t.Errorf("%q present = %v", line, got)
				}
			}
		})
	}
}

// TestGoldensForSaleWithinWhatSellAccepts is the rule over every scenario: the counts in
// the rendered list against the two sums that `sell` checks, held less owed
// (sellerCoverableStock) and held less owed less kept for use (sellerSpareStock), and "to
// spare" wherever he holds more than that. handlers.TestSellAcceptsTheListedCount runs
// the tool itself.
func TestGoldensForSaleWithinWhatSellAccepts(t *testing.T) {
	counted := regexp.MustCompile(`^(\d+) (on hand|to spare)`)
	lists, heldBack := 0, 0
	for _, sc := range perceptionScenarios {
		t.Run(sc.name, func(t *testing.T) {
			snap, id, warrants := sc.build()
			p := Build(snap, id, warrants, sc.opts...)
			m := forSaleLine.FindStringSubmatch(combinedPrompt(Render(p, DefaultRenderConfig())))
			if m == nil {
				return
			}
			lists++
			a := snap.Actors[id]
			claims := sim.SpokenFor(snap.ItemKinds, snap.Recipes, sim.SnapshotBarterHolder(snap, id, a))
			for kind, held := range a.Goods.Kinds() {
				if held <= 0 {
					continue
				}
				label := itemDisplayLabel(snap, kind)
				_, after, listed := strings.Cut(", "+m[1], ", "+label+" (")
				spare := sim.SpareQty(a.Goods.Counts(), claims, kind)
				n := 0
				if c := counted.FindStringSubmatch(after); listed && c != nil {
					n, _ = strconv.Atoi(c[1])
					if (c[2] == "to spare") != (n < held) {
						t.Errorf("%s: %d held is listed as %q", kind, held, c[0])
					}
				}
				if n < held {
					heldBack++
				}
				if n != spare {
					t.Errorf("%s: %d listed for sale, but sell accepts %d of the %d held", kind, n, spare, held)
				}
				if free := held - sim.ReadyOrderQtyReserved(snap.Orders, id, kind); n > max(free, 0) {
					t.Errorf("%s: %d listed for sale, but only %d are not owed to a buyer", kind, n, free)
				}
			}
		})
	}
	if lists < 5 || heldBack < 3 {
		t.Errorf("%d lists with %d goods held back: too few to prove the rule", lists, heldBack)
	}
}

// TestStayOpenReason_CustomerWithNothingToSpare: after hours a guest is still a reason to
// stay open when the keeper has no good to spare for them.
func TestStayOpenReason_CustomerWithNothingToSpare(t *testing.T) {
	for name, bread := range map[string]int{"something to sell": 5, "only his own": 1} {
		snap, john, warrants := keeperWithBread(bread, 0)
		snap.LocalMinuteOfDay = intPtr(4 * 60) // he closed at 3
		snap.ItemKinds["bread"].WearMinutes = 600
		a := snap.Actors[john]
		a.Goods = sim.GoodsOf(map[sim.ItemKind]int{"bread": bread})
		a.RestockPolicy, a.HomeStructureID = nil, "home"
		p := Build(snap, john, warrants)
		if (p.OfferableCustomers == nil) != (bread == 1) {
			t.Fatalf("%s: for-sale list = %+v", name, p.OfferableCustomers)
		}
		if p.DutySteer == nil || !p.DutySteer.OfferStayOpen || p.DutySteer.StayOpenReason != "a customer is still here with you" {
			t.Errorf("%s: duty steer %+v, want stay_open offered with the customer as the reason", name, p.DutySteer)
		}
		// Nobody is custom at court, nor is a hand at work on a hired job.
		a.AtCourt = true
		atCourt := Build(snap, john, warrants)
		a.AtCourt = false
		snap.Actors["jefferey"].State = sim.StateLaboring
		until := snap.PublishedAt.Add(time.Hour)
		snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: {
			ID: 1, WorkerID: "jefferey", EmployerID: john, State: sim.LaborStateWorking, DurationMin: 60, WorkingUntil: &until,
		}}
		for with, p := range map[string]Payload{"at court": atCourt, "with a hired hand only": Build(snap, john, warrants)} {
			if p.DutySteer != nil && p.DutySteer.StayOpenReason != "" {
				t.Errorf("%s, %s: reason %q, want none", name, with, p.DutySteer.StayOpenReason)
			}
		}
	}
}
