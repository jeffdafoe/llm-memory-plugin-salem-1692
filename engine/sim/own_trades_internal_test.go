package sim

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// own_trades_internal_test.go — LLM-1601: which of a villager's own rows are a trade with
// somebody, and how each one reads.

var ownTradeKinds = map[ItemKind]*ItemKindDef{
	"firewood": {Name: "firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "bundles of firewood"},
	"shovel":   {Name: "shovel", DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels"},
	"iron":     {Name: "iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron"},
}

// ownTradesNow is Sunday, 27 December 2026, 9:40 in the morning in the village.
var ownTradesNow = time.Date(2026, 12, 27, 14, 40, 0, 0, time.UTC)

const ownTradesCarter = "Master Whitcombe the carter"

func ownTradesLoc(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// ownRow is a row of the villager's own, at the given time before ownTradesNow.
func ownRow(ago time.Duration, kind ActionType, payload map[string]any) CourtRecordRow {
	return CourtRecordRow{At: ownTradesNow.Add(-ago), ActorID: "josiah", Kind: kind, Payload: payload}
}

// Every kind of row, as the row of one trade with one person.
func TestOwnTradesFrom_EachRow(t *testing.T) {
	whitcombe := TradePartner{ID: "vstr-90d2918d", Name: "Master Whitcombe", Traveler: true}
	ezekiel := TradePartner{ID: "ezekiel", Name: "Ezekiel Crane"}
	n := func(v int) float64 { return float64(v) } // numbers as they come out of JSON
	goods := func(item string, qty int) []any { return []any{map[string]any{"item": item, "qty": n(qty)}} }
	bought := func(extra map[string]any) map[string]any {
		p := map[string]any{"recipient": "Ezekiel Crane", "recipient_actor_id": "ezekiel", "amount": n(10), "for": "5x firewood", "ledger_id": n(1)}
		for k, v := range extra {
			if v == nil {
				delete(p, k)
				continue
			}
			p[k] = v
		}
		return p
	}
	settled := func(kind SettlementKind, name, id, text string) map[string]any {
		p := map[string]any{"settlement": string(kind), "counterparty": name, "text": text, "amount": n(11)}
		if id != "" {
			p["counterparty_actor_id"] = id
		}
		return p
	}
	for _, c := range []struct {
		name string
		with TradePartner
		kind ActionType
		row  map[string]any
		want string // "" = no trade
	}{
		{"bought for coins", ezekiel, ActionTypePaid, bought(nil), "You paid Ezekiel Crane 10 coins for 5 bundles of firewood."},
		{"bought of a traveler", whitcombe, ActionTypePaid, bought(map[string]any{"recipient": ownTradesCarter, "recipient_actor_id": "vstr-90d2918d"}),
			"You paid Master Whitcombe the carter 10 coins for 5 bundles of firewood."},
		{"bought for goods", ezekiel, ActionTypePaid, bought(map[string]any{"amount": n(0), "pay_items": goods("iron", 2)}), "You gave Ezekiel Crane 2 bars of iron for 5 bundles of firewood."},
		{"bought for coins and goods", ezekiel, ActionTypePaid, bought(map[string]any{"amount": n(3), "pay_items": goods("iron", 1)}), "You gave Ezekiel Crane 3 coins and 1 bar of iron for 5 bundles of firewood."},
		{"a deposit", ezekiel, ActionTypePaid, bought(map[string]any{"amount": n(5), "price": n(20), "for": "2x shovel"}), "You paid Ezekiel Crane 5 of the 20 coins agreed for 2 shovels."},
		{"the rest of the price", ezekiel, ActionTypePaid, bought(map[string]any{"amount": n(15), "for": "2x shovel", "ledger_id": nil, "order_balance": n(4)}), "You paid Ezekiel Crane the last 15 coins for 2 shovels."},
		{"at no charge", ezekiel, ActionTypePaid, bought(map[string]any{"amount": n(0)}), "Ezekiel Crane gave you 5 bundles of firewood for nothing."},
		{"a gift given", ezekiel, ActionTypePaid, bought(map[string]any{"amount": n(0), "for": "", "pay_items": goods("iron", 1)}), "You gave Ezekiel Crane 1 bar of iron as a gift."},
		{"coins by hand", ezekiel, ActionTypePaid, bought(map[string]any{"ledger_id": nil, "for": "the salt you never brought"}), ""},
		{"an unpaid wage", ezekiel, ActionTypePaid, bought(map[string]any{"ledger_id": nil, "wage_labor_id": n(3)}), ""},
		{"by order of the court", ezekiel, ActionTypePaid, bought(map[string]any{"ledger_id": nil, "court_case_id": "case-1"}), ""},
		{"somebody else", ezekiel, ActionTypePaid, bought(map[string]any{"recipient_actor_id": "malcolm"}), ""},

		{"sold", ezekiel, ActionTypeSettled, settled(SettlementSale, "Ezekiel Crane", "ezekiel", "Ezekiel Crane bought 1 shovel from you for 11 coins."), "Ezekiel Crane bought 1 shovel from you for 11 coins."},
		{"ordered of him", ezekiel, ActionTypeSettled, settled(SettlementCommission, "Ezekiel Crane", "ezekiel", "ordered"), "ordered"},
		{"a gift taken", ezekiel, ActionTypeSettled, settled(SettlementGift, "Ezekiel Crane", "ezekiel", "gave"), "gave"},
		{"the carter's buying", whitcombe, ActionTypeSettled, settled(SettlementCarterBuy, ownTradesCarter, "", "bought 11"), "bought 11"},
		{"a wage paid", ezekiel, ActionTypeSettled, settled(SettlementWage, "Ezekiel Crane", "ezekiel", "wage"), ""},
		{"a night's rent", ezekiel, ActionTypeSettled, settled(SettlementRent, "Ezekiel Crane", "ezekiel", "rent"), ""},
		{"coins given to him", ezekiel, ActionTypeSettled, settled(SettlementPayment, "Ezekiel Crane", "ezekiel", "paid you"), ""},
		// A traveler's row has a name only. It must not become a resident's trade, or
		// another traveler's.
		{"a traveler with a resident's name", ezekiel, ActionTypeSettled, settled(SettlementSale, "Ezekiel Crane the factor", "", "x"), ""},
		{"a row without an id is no resident's", ezekiel, ActionTypeSettled, settled(SettlementSale, "Ezekiel Crane", "", "x"), ""},
		{"a longer name", whitcombe, ActionTypeSettled, settled(SettlementSale, "Master Whitcomber the carter", "", "x"), ""},
		{"the same man under another calling", whitcombe, ActionTypeSettled, settled(SettlementSale, "Master Whitcombe the nail-buyer", "", "nails"), "nails"},
		{"a traveler's `paid` row without an id", whitcombe, ActionTypePaid, bought(map[string]any{"recipient": ownTradesCarter, "recipient_actor_id": nil}), ""},
		{"another kind of row", ezekiel, ActionTypeHired, bought(nil), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := OwnTradesFrom([]CourtRecordRow{ownRow(18*time.Hour, c.kind, c.row)}, []TradePartner{c.with}, ownTradeKinds, ownTradesLoc(t), ownTradesNow)
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("got %+v, want no trade", got)
				}
				return
			}
			want := "Yesterday (Saturday), 3:40 in the afternoon: " + c.want
			if len(got) != 1 || got[0].With != c.with.ID || got[0].More || !slices.Equal(got[0].Lines, []string{want}) {
				t.Fatalf("got  %+v\nwant %q", got, want)
			}
		})
	}
}

// Which days count, how many lines there are, and whose list comes first.
func TestOwnTradesFrom_Limits(t *testing.T) {
	loc := ownTradesLoc(t)
	row := func(ago time.Duration, who, text string) CourtRecordRow {
		return ownRow(ago, ActionTypeSettled, map[string]any{"settlement": "sale", "counterparty": who, "counterparty_actor_id": who, "text": text})
	}
	const day = 24 * time.Hour
	people := func(ids ...string) (out []TradePartner) {
		for _, id := range ids {
			out = append(out, TradePartner{ID: ActorID(id), Name: id})
		}
		return out
	}
	say := func(ds []CourtDealings) string {
		var parts []string
		for _, d := range ds {
			var words []string
			for _, l := range d.Lines {
				_, text, _ := strings.Cut(l, ": ")
				words = append(words, text)
			}
			more := ""
			if d.More {
				more = "+"
			}
			parts = append(parts, d.Name+more+" "+strings.Join(words, ","))
		}
		return strings.Join(parts, " | ")
	}
	rows := []CourtRecordRow{
		row(7*day, "ann", "old"), // the same weekday a week ago: its name would mean today
		row(6*day, "ann", "a1"), row(5*day, "bea", "b1"), row(4*day, "ann", "a2"), row(3*day, "cat", "c1"),
		row(2*day, "ann", "a3"), row(day, "ann", "a4"), row(time.Hour, "bea", "b2"),
	}
	for _, c := range []struct {
		name string
		rows []CourtRecordRow
		with []TradePartner
		want string
	}{
		{"nobody named", rows, nil, ""},
		{"no rows", nil, people("ann"), ""},
		{"four fit, and what is too old is not \"more\"", rows, people("ann"), "ann a1,a2,a3,a4"},
		{"five do not: the newest", append(slices.Clone(rows), row(time.Minute, "ann", "a5")), people("ann"), "ann+ a2,a3,a4,a5"},
		{"in the order they were named", rows, people("bea", "ann"), "bea b1,b2 | ann a1,a2,a3,a4"},
		{"two people at most", rows, people("cat", "bea", "ann"), "cat c1 | bea b1,b2"},
		{"no place is lost on one he never traded with", rows, people("dan", "cat", "eve", "bea"), "cat c1 | bea b1,b2"},
	} {
		if got := say(OwnTradesFrom(c.rows, c.with, ownTradeKinds, loc, ownTradesNow)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
