package sim

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// LLM-1331, the rows that package sim writes itself: the rest of a price, an order that ran
// out with its refund, work that nobody paid, and a payment by order of the court. The other
// writers are in cascade/court_dealings_test.go.
func TestCourtDealingsReadWhatTheWorldWrites(t *testing.T) {
	w, sink := courtRoomWorld(t)
	hannah := addCourtActor(w, &Actor{ID: "hannah", DisplayName: "Hannah Boggs", Kind: KindNPCStateful, Coins: 50}, false)
	josiah := addCourtActor(w, &Actor{ID: "josiah", DisplayName: "Josiah Thorne", Kind: KindNPCStateful, Coins: 50}, false)
	start := len(sink.rows)
	at := courtNoon
	next := func() time.Time { at = at.Add(time.Minute); return at }

	filled := &Order{ID: 7, BuyerID: "hannah", SellerID: "josiah", Item: "shovel", Qty: 2, Amount: 16, Deposit: 8}
	recordOrderBalancePaid(w, filled, hannah, josiah, 8, next())
	lapsed := &Order{ID: 8, BuyerID: "hannah", SellerID: "josiah", Item: "axe", Qty: 1, Amount: 6}
	now := next()
	recordOrderRefund(w, lapsed, 6, now)
	narrateLapsedOrder(w, lapsed, expirySettlement{Refunded: 6}, now)
	RecordLaborUnpaid(w, &LaborResolved{LaborID: 3, WorkerID: "josiah", EmployerID: "hannah", InitiatedBy: "josiah", Reward: 400,
		TerminalState: LaborTerminalStateFailedUnavailable, WorkPerformed: true, At: next()})
	matter := &CourtCase{ID: "case-1", FiledByID: "gideon", FiledByName: "Gideon Marsh", AmountPaid: 12, PayerID: "josiah", PayeeID: "hannah",
		Parties: []CourtParty{{ActorID: "hannah", Name: "Hannah Boggs"}, {ActorID: "josiah", Name: "Josiah Thorne"}}}
	courtCarryOutPayOrder(w, matter, next(), true)

	var rows []CourtRecordRow
	written := map[ActionType]int{}
	for _, r := range sink.rows[start:] {
		raw, err := json.Marshal(r.Payload)
		if err != nil {
			t.Fatal(err)
		}
		row := CourtRecordRow{At: r.OccurredAt, ActorID: r.ActorID, Kind: r.ActionType}
		if err := json.Unmarshal(raw, &row.Payload); err != nil {
			t.Fatal(err)
		}
		written[r.ActionType]++
		rows = append(rows, row)
	}
	if written[ActionTypeRefunded] != 1 || written[ActionTypeOrderLapsed] != 2 || written[ActionTypeLaborUnpaid] != 2 || written[ActionTypePaid] != 2 {
		t.Fatalf("the world wrote %v", written)
	}
	got := CourtDealingsFrom(matter, rows, map[ActorID]string{"hannah": "Hannah Boggs", "josiah": "Josiah Thorne"}, w.ItemKinds, time.UTC, at)
	texts := func(who ActorID) []string {
		var out []string
		for _, d := range got[who] {
			out = append(out, d.Lines...)
		}
		return out
	}
	const day = "Today (Tuesday), "
	for who, want := range map[ActorID][]string{
		"hannah": {"You paid Josiah Thorne 8 more coins for 2 shovel, and the order was filled.", "", "Josiah Thorne finished the work for you, but you could not pay the 400 coins agreed for it.",
			"Josiah Thorne paid you 12 coins by order of the court."},
		"josiah": {"Hannah Boggs paid you 8 more coins for 2 shovel, and the order was filled.", "", "You finished the work for Hannah Boggs, but Hannah Boggs could not pay the 400 coins agreed for it.",
			"You paid Hannah Boggs 12 coins by order of the court."},
	} {
		lines := texts(who)
		if len(lines) != len(want) {
			t.Fatalf("%s reads %q", who, lines)
		}
		for i, text := range want {
			if text == "" { // the line they remember, whatever it says
				i := slices.IndexFunc(rows, func(r CourtRecordRow) bool { return r.Kind == ActionTypeOrderLapsed && r.ActorID == who })
				text = rowText(rows[i], "text")
			}
			if l := lines[i]; len(l) < len(text) || l[len(l)-len(text):] != text || l[:len(day)] != day {
				t.Errorf("%s reads %q, want %q", who, l, text)
			}
		}
	}
}
