package sim_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// court_dealings_test.go — LLM-1331. The rows are those of the walk table on the ticket,
// with payloads as the action log holds them.

var courtDealingGoods = map[sim.ItemKind]*sim.ItemKindDef{
	"flour":           {DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"},
	"meat":            {DisplayLabelSingular: "cut of meat", DisplayLabelPlural: "cuts of meat"},
	"iron":            {DisplayLabelSingular: "ingot of iron", DisplayLabelPlural: "ingots of iron"},
	"shovel":          {DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels"},
	"nights_stay":     {DisplayLabelSingular: "night's stay", DisplayLabelPlural: "nights' stay"},
	"business_repair": {DisplayLabelSingular: "building repair", DisplayLabelPlural: "building repairs"},
}

// dealingsTest is a case that the constable brought about Josiah and Hannah, on Tuesday
// December 15, 12:30 in the village.
type dealingsTest struct {
	t     *testing.T
	c     *sim.CourtCase
	names map[sim.ActorID]string
	rows  []sim.CourtRecordRow
}

func newDealingsTest(t *testing.T) *dealingsTest {
	return &dealingsTest{t: t,
		c: &sim.CourtCase{FiledByID: "gideon", FiledByName: "Constable Gideon Marsh",
			Parties: []sim.CourtParty{{ActorID: "hannah", Name: "Hannah Boggs"}, {ActorID: "josiah", Name: "Josiah Thorne"}}},
		names: map[sim.ActorID]string{"gideon": "Constable Gideon Marsh", "hannah": "Hannah Boggs", "josiah": "Josiah Thorne", "anne": "Anne Walker", "lewis": "Lewis Walker"},
	}
}

func (d *dealingsTest) at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, eastern)
}

// The village is not at UTC: a day begins at its own midnight.
var eastern = time.FixedZone("EST", -5*3600)

func (d *dealingsTest) row(at time.Time, who sim.ActorID, kind sim.ActionType, payload string) {
	d.t.Helper()
	r := sim.CourtRecordRow{At: at.UTC(), ActorID: who, Kind: kind}
	if err := json.Unmarshal([]byte(payload), &r.Payload); err != nil {
		d.t.Fatal(err)
	}
	d.rows = append(d.rows, r)
}

// sale is an ordinary sale: the payment, and the handover at the same moment.
func (d *dealingsTest) sale(at time.Time, buyer, seller sim.ActorID, amount int, item string, qty int) {
	d.t.Helper()
	lot := item
	if qty > 1 {
		lot = fmt.Sprintf("%dx %s", qty, item)
	}
	d.row(at, seller, "delivered", fmt.Sprintf(`{"recipient_actor_id":%q,"item":%q,"qty":%d}`, buyer, item, qty))
	d.row(at, buyer, "paid", fmt.Sprintf(`{"recipient_actor_id":%q,"amount":%d,"for":%q,"ledger_id":1,"consume_now":false}`, seller, amount, lot))
}

func (d *dealingsTest) all() map[sim.ActorID][]sim.CourtDealings {
	return sim.CourtDealingsFrom(d.c, d.rows, d.names, courtDealingGoods, eastern, d.at(15, 12, 30))
}

func (d *dealingsTest) of(who sim.ActorID) string {
	var out []string
	for _, with := range d.all()[who] {
		if with.More {
			out = append(out, "(more with "+with.Name+")")
		}
		out = append(out, with.Lines...)
	}
	return strings.Join(out, "\n")
}

func (d *dealingsTest) want(who sim.ActorID, lines ...string) {
	d.t.Helper()
	if got := d.of(who); got != strings.Join(lines, "\n") {
		d.t.Errorf("%s reads:\n%s\nwant:\n%s", who, got, strings.Join(lines, "\n"))
	}
}

// LLM-1429: what the carter bought is goods, not something that he said.
func TestCourtDealings_CarterPurchase(t *testing.T) {
	d := newDealingsTest(t)
	d.row(d.at(15, 9, 2), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":25,"for":"5x flour","carter_leg":"flour"}`)
	d.want("hannah", "Today (Tuesday), 9:02 in the morning: You paid Josiah Thorne 25 coins for 5 sacks of flour.")
	d.want("josiah", "Today (Tuesday), 9:02 in the morning: Hannah Boggs paid you 25 coins for 5 sacks of flour.")
}

// The first live court: three payments, and not one word about what they mean.
func TestCourtDealingsOfTheFirstCourt(t *testing.T) {
	d := newDealingsTest(t)
	d.sale(d.at(15, 9, 2), "hannah", "josiah", 52, "flour", 5)
	d.sale(d.at(15, 9, 2).Add(9*time.Second), "hannah", "josiah", 12, "meat", 2)
	d.sale(d.at(15, 9, 3), "hannah", "josiah", 6, "meat", 1)
	d.want("hannah",
		"Today (Tuesday), 9:02 in the morning: You paid Josiah Thorne 52 coins for 5 sacks of flour.",
		"Today (Tuesday), 9:02 in the morning: You paid Josiah Thorne 12 coins for 2 cuts of meat.",
		"Today (Tuesday), 9:03 in the morning: You paid Josiah Thorne 6 coins for 1 cut of meat.")
	d.want("josiah",
		"Today (Tuesday), 9:02 in the morning: Hannah Boggs paid you 52 coins for 5 sacks of flour.",
		"Today (Tuesday), 9:02 in the morning: Hannah Boggs paid you 12 coins for 2 cuts of meat.",
		"Today (Tuesday), 9:03 in the morning: Hannah Boggs paid you 6 coins for 1 cut of meat.")
	if len(d.all()) != 2 {
		t.Errorf("somebody without a dealing has a list: %v", d.all())
	}
}

// Each kind of dealing, from both sides.
func TestCourtDealingKinds(t *testing.T) {
	type side struct{ hannah, josiah string }
	for _, tc := range []struct {
		name string
		rows func(d *dealingsTest)
		want []side
	}{
		{"a meal eaten there", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "josiah", "paid", `{"recipient_actor_id":"hannah","amount":4,"for":"porridge","ledger_id":7,"consume_now":true}`)
		}, []side{{"Josiah Thorne paid you 4 coins for 1 porridge.", "You paid Hannah Boggs 4 coins for 1 porridge."}}},
		{"barter", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":0,"for":"2x iron","ledger_id":7,"consume_now":false,"pay_items":[{"item":"horse_shoe","qty":1},{"item":"meat","qty":4}]}`)
			d.row(d.at(15, 8, 0), "josiah", "delivered", `{"recipient_actor_id":"hannah","item":"iron","qty":2}`)
		}, []side{{"You gave Josiah Thorne 1 horse shoe and 4 cuts of meat for 2 ingots of iron.", "Hannah Boggs gave you 1 horse shoe and 4 cuts of meat for 2 ingots of iron."}}},
		{"goods and coins for several things", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":1,"for":"2x iron, flour","ledger_id":7,"consume_now":false,"pay_items":[{"item":"meat","qty":1}]}`)
		}, []side{{"You gave Josiah Thorne 1 coin and 1 cut of meat for 2 ingots of iron and 1 sack of flour.", "Hannah Boggs gave you 1 coin and 1 cut of meat for 2 ingots of iron and 1 sack of flour."}}},
		{"an order paid in full, filled a day later", func(d *dealingsTest) {
			d.row(d.at(13, 8, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":20,"for":"4x shovel","ledger_id":7,"consume_now":false}`)
			d.row(d.at(14, 8, 0), "josiah", "delivered", `{"recipient_actor_id":"hannah","item":"shovel","qty":4}`)
		}, []side{
			{"You paid Josiah Thorne 20 coins for 4 shovels, ahead of time.", "Hannah Boggs paid you 20 coins for 4 shovels, ahead of time."},
			{"Josiah Thorne filled your order of 4 shovels.", "You filled Hannah Boggs's order of 4 shovels."}}},
		{"a deposit, and the rest when the order is filled", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":8,"price":16,"for":"business_repair","ledger_id":7,"consume_now":false}`)
			d.row(d.at(15, 9, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":8,"for":"business_repair","order_balance":7}`)
			d.row(d.at(15, 9, 0), "josiah", "delivered", `{"recipient_actor_id":"hannah","item":"business_repair","qty":1}`)
		}, []side{
			{"You paid Josiah Thorne 8 of the 16 coins agreed for 1 building repair, ahead of time.", "Hannah Boggs paid you 8 of the 16 coins agreed for 1 building repair, ahead of time."},
			{"You paid Josiah Thorne 8 more coins for 1 building repair, and the order was filled.", "Hannah Boggs paid you 8 more coins for 1 building repair, and the order was filled."}}},
		{"an order that ran out", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "josiah", "refunded", `{"recipient_actor_id":"hannah","amount":6,"order_id":9,"item":"shovel"}`)
			d.row(d.at(15, 8, 0), "josiah", "order_lapsed", `{"counterparty_actor_id":"hannah","order_id":9,"text":"The order lapsed, so the 6 coins they paid went back to them out of your purse."}`)
			d.row(d.at(15, 8, 0), "hannah", "order_lapsed", `{"counterparty_actor_id":"josiah","order_id":9,"text":"Your order lapsed, and your 6 coins came back to you."}`)
		}, []side{{"Your order lapsed, and your 6 coins came back to you.", "The order lapsed, so the 6 coins they paid went back to them out of your purse."}}},
		{"a refund with no word of the order", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "josiah", "refunded", `{"recipient_actor_id":"hannah","amount":6,"order_id":9,"item":"shovel"}`)
			d.row(d.at(15, 8, 0), "josiah", "order_lapsed", `{"counterparty_actor_id":"hannah","order_id":8,"text":"Another order lapsed."}`)
		}, []side{{"Josiah Thorne gave you back 6 coins for an order that was not filled.", "You gave Hannah Boggs back 6 coins for an order that was not filled."}, {"", "Another order lapsed."}}},
		{"a booked room nobody took", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "booking_lapsed", `{"counterparty":"Josiah Thorne","text":"The room Josiah Thorne booked with you was never taken up."}`)
		}, []side{{"The room Josiah Thorne booked with you was never taken up.", ""}}},
		{"work, paid when it was done", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "hired", `{"worker":"Josiah Thorne","amount":6,"labor_id":3}`)
			d.row(d.at(15, 12, 0), "josiah", "labored", `{"employer_actor_id":"hannah","amount":6,"labor_id":3,"reward_items":[{"item":"meat","qty":2}]}`)
		}, []side{{"Josiah Thorne finished the work for you, and you paid 6 coins and 2 cuts of meat.", "You finished your work for Hannah Boggs, and Hannah Boggs paid you 6 coins and 2 cuts of meat."}}},
		{"work promised for later", func(d *dealingsTest) {
			d.row(d.at(14, 15, 0), "hannah", "hired", `{"worker":"Josiah Thorne","amount":6,"labor_id":3,"starts":"tomorrow at 9 in the morning"}`)
		}, []side{{"You hired Josiah Thorne to work for you, for 6 coins, to begin the next day at 9 in the morning.", "Hannah Boggs hired you to work, for 6 coins, to begin the next day at 9 in the morning."}}},
		{"work not finished; after an engine start the next job has the same number", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "hired", `{"worker":"Josiah Thorne","amount":6,"labor_id":3}`)
			d.row(d.at(15, 10, 0), "hannah", "hired", `{"worker":"Josiah Thorne","amount":2,"labor_id":3}`)
			d.row(d.at(15, 12, 0), "josiah", "labored", `{"employer_actor_id":"hannah","amount":2,"labor_id":3}`)
		}, []side{
			{"You hired Josiah Thorne to work for you, for 6 coins.", "Hannah Boggs hired you to work, for 6 coins."},
			{"Josiah Thorne finished the work for you, and you paid 2 coins.", "You finished your work for Hannah Boggs, and Hannah Boggs paid you 2 coins."}}},
		{"the same number, and the other one did the work", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "hired", `{"worker":"Josiah Thorne","amount":6,"labor_id":3}`)
			d.row(d.at(15, 12, 0), "hannah", "labored", `{"employer_actor_id":"josiah","amount":2,"labor_id":3}`)
		}, []side{
			{"You hired Josiah Thorne to work for you, for 6 coins.", "Hannah Boggs hired you to work, for 6 coins."},
			{"You finished your work for Josiah Thorne, and Josiah Thorne paid you 2 coins.", "Hannah Boggs finished the work for you, and you paid 2 coins."}}},
		{"work nobody paid, and only one of them has a row of it", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "hired", `{"worker":"Josiah Thorne","amount":6,"labor_id":3}`)
			d.row(d.at(15, 12, 0), "josiah", "labor_unpaid", `{"counterparty_actor_id":"hannah","labor_id":3,"role":"worker","text":"Hannah Boggs could not pay."}`)
		}, []side{{"You hired Josiah Thorne to work for you, for 6 coins.", "Hannah Boggs could not pay."}}},
		{"work nobody paid", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "hired", `{"worker":"Josiah Thorne","amount":6,"labor_id":3}`)
			d.row(d.at(15, 12, 0), "hannah", "labor_unpaid", `{"counterparty_actor_id":"josiah","labor_id":3,"role":"employer","text":"Josiah Thorne finished the work for you, but you could not pay the 6 coins agreed for it."}`)
			d.row(d.at(15, 12, 0), "josiah", "labor_unpaid", `{"counterparty_actor_id":"hannah","labor_id":3,"role":"worker","text":"You finished the work for Hannah Boggs, but Hannah Boggs could not pay the 6 coins agreed for it."}`)
		}, []side{{"Josiah Thorne finished the work for you, but you could not pay the 6 coins agreed for it.", "You finished the work for Hannah Boggs, but Hannah Boggs could not pay the 6 coins agreed for it."}}},
		{"work promised for the morning, and the hand did not come", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "hired", `{"worker":"Josiah Thorne","amount":6,"labor_id":3}`)
			d.row(d.at(15, 12, 0), "hannah", "labor_lapsed", `{"counterparty_actor_id":"josiah","labor_id":3,"role":"employer","text":"Josiah Thorne had promised to work for you at the Inn, but Josiah Thorne did not come."}`)
			d.row(d.at(15, 12, 0), "josiah", "labor_lapsed", `{"counterparty_actor_id":"hannah","labor_id":3,"role":"worker","text":"You had promised to work for Hannah Boggs at the Inn, but you did not come."}`)
		}, []side{{"Josiah Thorne had promised to work for you at the Inn, but Josiah Thorne did not come.", "You had promised to work for Hannah Boggs at the Inn, but you did not come."}}},
		{"a gift", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":0,"for":"","ledger_id":7,"consume_now":false,"pay_items":[{"item":"meat","qty":1}]}`)
		}, []side{{"You gave Josiah Thorne 1 cut of meat as a gift.", "Hannah Boggs gave you 1 cut of meat as a gift."}}},
		{"goods for nothing", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":0,"for":"meat","ledger_id":7,"consume_now":true}`)
		}, []side{{"Josiah Thorne gave you 1 cut of meat for nothing.", "You gave Hannah Boggs 1 cut of meat for nothing."}}},
		{"an order at no charge, filled later", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":0,"for":"shovel","ledger_id":7,"consume_now":false}`)
			d.row(d.at(15, 9, 0), "josiah", "delivered", `{"recipient_actor_id":"hannah","item":"shovel","qty":1}`)
		}, []side{
			{"You ordered 1 shovel from Josiah Thorne, at no charge.", "Hannah Boggs ordered 1 shovel from you, at no charge."},
			{"Josiah Thorne filled your order of 1 shovel.", "You filled Hannah Boggs's order of 1 shovel."}}},
		{"an order filled in the same second as another payment for such goods", func(d *dealingsTest) {
			at := d.at(15, 9, 0)
			d.row(at.Add(-time.Hour), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":5,"for":"shovel","ledger_id":7,"consume_now":false}`)
			d.row(at, "josiah", "delivered", `{"recipient_actor_id":"hannah","item":"shovel","qty":1}`)
			d.row(at, "hannah", "paid", `{"recipient_actor_id":"josiah","amount":1,"for":"shovel"}`)
			d.row(at.Add(time.Millisecond), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":6,"for":"shovel","ledger_id":8,"consume_now":false}`)
		}, []side{
			{"You paid Josiah Thorne 5 coins for 1 shovel, ahead of time.", "Hannah Boggs paid you 5 coins for 1 shovel, ahead of time."},
			{"Josiah Thorne filled your order of 1 shovel.", "You filled Hannah Boggs's order of 1 shovel."},
			{`You paid Josiah Thorne 1 coin, and said it was for "shovel".`, "Hannah Boggs paid you 1 coin."},
			{"You paid Josiah Thorne 6 coins for 1 shovel, ahead of time.", "Hannah Boggs paid you 6 coins for 1 shovel, ahead of time."}}},
		{"coins by hand: what they were for is only the payer's word", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "hannah", "paid", `{"recipient_actor_id":"josiah","amount":5,"for":"the \"debt\"\nof last week"}`)
		}, []side{{`You paid Josiah Thorne 5 coins, and said it was for "the 'debt' of last week".`, "Hannah Boggs paid you 5 coins."}}},
		{"a night at the inn, charged by itself", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "josiah", "paid", `{"recipient_actor_id":"hannah","amount":4,"for":"a night's lodging","lodging_grant":"inn"}`)
		}, []side{{"Josiah Thorne paid you 4 coins for a night's lodging.", "You paid Hannah Boggs 4 coins for a night's lodging."}}},
		{"by order of the court", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "josiah", "paid", `{"recipient_actor_id":"hannah","amount":12,"for":"by order of the magistrates","court_case_id":"case-1"}`)
		}, []side{{"Josiah Thorne paid you 12 coins by order of the court.", "You paid Hannah Boggs 12 coins by order of the court."}}},
		{"a row that says nothing", func(d *dealingsTest) {
			d.row(d.at(15, 8, 0), "josiah", "paid", `{"recipient_actor_id":"hannah","amount":0}`)
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDealingsTest(t)
			tc.rows(d)
			bare := func(who sim.ActorID) []string {
				var out []string
				for _, with := range d.all()[who] {
					for _, l := range with.Lines {
						_, text, _ := strings.Cut(l, ": ")
						out = append(out, text)
					}
				}
				return out
			}
			var hannah, josiah []string
			for _, s := range tc.want {
				if s.hannah != "" {
					hannah = append(hannah, s.hannah)
				}
				if s.josiah != "" {
					josiah = append(josiah, s.josiah)
				}
			}
			if got := bare("hannah"); !slices.Equal(got, hannah) {
				t.Errorf("Hannah reads %q, want %q", got, hannah)
			}
			if got := bare("josiah"); !slices.Equal(got, josiah) {
				t.Errorf("Josiah reads %q, want %q", got, josiah)
			}
		})
	}
}

// Who sees which dealings.
func TestCourtDealingsWhoSeesThem(t *testing.T) {
	const day = "Today (Tuesday), 9 in the morning: "
	at := func(d *dealingsTest) time.Time { return d.at(15, 9, 0) }
	t.Run("a witness sees their own with each of them, the parties first", func(t *testing.T) {
		d := newDealingsTest(t)
		d.sale(at(d), "gideon", "anne", 1, "meat", 1)
		d.sale(at(d), "anne", "josiah", 2, "meat", 1)
		d.sale(at(d), "hannah", "josiah", 3, "meat", 1)
		d.sale(at(d), "anne", "lewis", 4, "meat", 1)
		d.want("anne", day+"You paid Josiah Thorne 2 coins for 1 cut of meat.", day+"Constable Gideon Marsh paid you 1 coin for 1 cut of meat.")
		d.want("gideon", "") // Anne is no concern of the court, and he did not deal with the others
		d.want("lewis", "")
		if _, has := d.all()["lewis"]; has {
			t.Error("an empty list for somebody with no dealings")
		}
	})
	t.Run("the one who brought it is a party too", func(t *testing.T) {
		d := newDealingsTest(t)
		d.c.Parties[1] = sim.CourtParty{ActorID: "gideon", Name: "Constable Gideon Marsh"}
		d.sale(at(d), "hannah", "gideon", 2, "meat", 1)
		d.want("hannah", day+"You paid Constable Gideon Marsh 2 coins for 1 cut of meat.")
	})
	t.Run("an old row with only a name", func(t *testing.T) {
		d := newDealingsTest(t)
		d.row(at(d), "hannah", "paid", `{"recipient":"Josiah Thorne","amount":2,"ledger_id":7,"consume_now":true,"for":"meat"}`)
		d.want("hannah", day+"You paid Josiah Thorne 2 coins for 1 cut of meat.")
		d.names["other"] = "Josiah Thorne"
		d.want("hannah", "")
	})
	t.Run("the id counts, and they are called as they are now", func(t *testing.T) {
		d := newDealingsTest(t)
		d.row(at(d), "hannah", "paid", `{"recipient":"Josiah Thorne","recipient_actor_id":"lewis","amount":2}`)
		d.row(at(d), "hannah", "paid", `{"recipient":"Jos Thorne","recipient_actor_id":"josiah","amount":3}`)
		d.want("hannah", day+"You paid Josiah Thorne 3 coins.")
	})
	t.Run("a traveler", func(t *testing.T) {
		d := newDealingsTest(t)
		d.names["vstr-0000beef"] = "Daniel Holcomb"
		d.row(at(d), "josiah", "paid", `{"recipient_actor_id":"vstr-0000beef","amount":2}`)
		d.row(at(d), "hannah", "order_lapsed", `{"counterparty":"Josiah Thorne","counterparty_visitor":true,"text":"A traveler of that name."}`)
		if got := d.all(); len(got) != 0 {
			t.Errorf("%v", got)
		}
	})
	t.Run("the town's rate", func(t *testing.T) {
		d := newDealingsTest(t)
		d.row(at(d), "gideon", "collected", `{"payer_actor_id":"hannah","amount":3,"estate_rate":true}`)
		d.want("hannah", "")
		d.want("gideon", "")
		d.c.Parties[1] = sim.CourtParty{ActorID: "gideon", Name: "Constable Gideon Marsh"}
		d.want("hannah", day+"You paid Constable Gideon Marsh 3 coins for the town, the rate on your estate.")
		d.want("gideon", day+"You collected 3 coins from Hannah Boggs for the town, the rate on the estate.")
	})
}

func TestCourtDealingsHowFarBack(t *testing.T) {
	t.Run("seven days, from midnight in the village", func(t *testing.T) {
		d := newDealingsTest(t)
		d.sale(d.at(8, 23, 59), "hannah", "josiah", 1, "meat", 1)
		d.sale(d.at(9, 0, 0), "hannah", "josiah", 2, "meat", 1)
		d.sale(d.at(13, 23, 59), "hannah", "josiah", 3, "meat", 1)
		d.sale(d.at(14, 0, 0), "hannah", "josiah", 4, "meat", 1)
		d.sale(d.at(14, 23, 59), "hannah", "josiah", 5, "meat", 1)
		d.sale(d.at(15, 0, 0), "hannah", "josiah", 6, "meat", 1)
		d.want("hannah",
			"Wednesday, midnight: You paid Josiah Thorne 2 coins for 1 cut of meat.",
			"Sunday, 11:59 at night: You paid Josiah Thorne 3 coins for 1 cut of meat.",
			"Yesterday (Monday), midnight: You paid Josiah Thorne 4 coins for 1 cut of meat.",
			"Yesterday (Monday), 11:59 at night: You paid Josiah Thorne 5 coins for 1 cut of meat.",
			"Today (Tuesday), midnight: You paid Josiah Thorne 6 coins for 1 cut of meat.")
		if since := sim.CourtDealingsSince(d.at(15, 12, 30).UTC(), eastern); !since.Equal(d.at(9, 0, 0)) {
			t.Errorf("read from %v", since)
		}
	})
	counts := func(d *dealingsTest, who sim.ActorID) string {
		var out []string
		for _, with := range d.all()[who] {
			out = append(out, fmt.Sprintf("%s %d %v", with.With, len(with.Lines), with.More))
		}
		return strings.Join(out, ", ")
	}
	t.Run("the newest, and it says that there were more", func(t *testing.T) {
		d := newDealingsTest(t)
		for n := 1; n <= 12; n++ {
			d.sale(d.at(15, 8, n), "hannah", "josiah", n, "meat", 1)
		}
		if got := counts(d, "hannah"); got != "josiah 12 false" {
			t.Error(got)
		}
		d.sale(d.at(15, 9, 0), "hannah", "josiah", 13, "meat", 1)
		if got := counts(d, "hannah"); got != "josiah 12 true" {
			t.Error(got)
		}
		lines := d.all()["hannah"][0].Lines
		if !strings.Contains(lines[0], " 2 coins") || !strings.Contains(lines[11], " 13 coins") {
			t.Errorf("not the newest, oldest first: %q", lines)
		}
	})
	t.Run("several people share the lines", func(t *testing.T) {
		d := newDealingsTest(t)
		for n := 1; n <= 20; n++ {
			d.sale(d.at(15, 8, n), "anne", "josiah", n, "meat", 1)
			d.sale(d.at(15, 8, n), "anne", "gideon", n, "meat", 1)
		}
		if got := counts(d, "anne"); got != "josiah 6 true, gideon 6 true" {
			t.Error(got)
		}
		d.sale(d.at(15, 7, 0), "anne", "hannah", 1, "meat", 1)
		if got := counts(d, "anne"); got != "hannah 1 false, josiah 4 true, gideon 4 true" {
			t.Error(got)
		}
	})
}
