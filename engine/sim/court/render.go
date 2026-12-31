package court

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// render.go — what the magistrate reads: the session opening and the record
// lines. Plain village prose with names and village times; no ids, no table or
// field names, so nothing of the machinery can find its way into his words.

// askText tells him that he may ask for more to read with (LLM-1319).
const askText = "The village is a simulation, and your tools were built by the people who maintain it. They can build more. If there is something in this matter that you would want to see and cannot, and it would help you in later matters too, ask for it: rule takes a visibility_request, with what you would like to see and why. Say what you want to see, and leave it to them how to build it. They read every request and answer it, and you find the answer here at a later sitting. It comes too late for this matter, so rule on what you have. Nobody in the village hears of a request; it is no part of the words you speak."

// renderOpening is the first message of a session: the matter, the village,
// his bench book, and that he may ask to see more in later cases, with what he asked
// before (asked, LLM-1319). day is the live court the session is for (LLM-1321); nil for a
// hearing without an audience.
func renderOpening(info sim.CourtSessionInfo, bench, asked string, now time.Time, day *sim.CourtDay) string {
	loc := info.Location
	if loc == nil {
		loc = time.Local
	}
	c := info.Case
	var b strings.Builder
	b.WriteString("# A matter before the court\n\n")
	fmt.Fprintf(&b, "Brought by %s on %s:\n", c.FiledByName, c.FiledAt.In(loc).Format("Monday, January 2 at 3:04 PM"))
	b.WriteString(sim.QuoteWords(c.Complaint) + "\n")
	names := make([]string, 0, len(c.Parties))
	for _, p := range c.Parties {
		names = append(names, p.Name)
	}
	b.WriteString("The villagers it concerns: " + strings.Join(names, ", ") + ".\n")
	if c.FromFloor {
		b.WriteString("You opened this matter yourself, on the open floor of your last court. The words are yours, as you understood " + c.FiledByName + " there.\n")
	}
	b.WriteString("\n")
	if day == nil {
		fmt.Fprintf(&b, "It is now %s in the village. The court sits each day at %s.\n\n", now.In(loc).Format("Monday, January 2, 3:04 PM"), info.Sitting)
	} else {
		fmt.Fprintf(&b, "It is now %s in the village.\n\n", now.In(loc).Format("Monday, January 2, 3:04 PM"))
		b.WriteString(renderCourtDay(day, loc))
	}

	b.WriteString("## The village\n")
	for _, e := range info.Roster {
		b.WriteString("- " + e.Name)
		var parts []string
		if e.Player {
			parts = append(parts, "a newcomer to the village")
		} else if e.Role != "" {
			parts = append(parts, e.Role)
		}
		if e.Work != "" {
			parts = append(parts, "works at "+e.Work)
		}
		if e.Home != "" && e.Home != e.Work {
			parts = append(parts, "lives at "+e.Home)
		}
		if len(parts) > 0 {
			b.WriteString(" — " + strings.Join(parts, "; "))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Your bench book\n")
	if strings.TrimSpace(bench) == "" {
		b.WriteString("(Empty — you have written nothing in it yet.)\n")
	} else {
		b.WriteString(strings.TrimSpace(bench) + "\n")
	}
	b.WriteString("\n## What you cannot see\n" + askText + "\n")
	if asked != "" {
		b.WriteString("\n" + asked)
	}
	if day == nil {
		b.WriteString("\nRead what you need, then give your ruling with the rule tool. It is final.\n")
	}
	return b.String()
}

// renderEvents writes record rows as dated lines.
//
// A lapsed order or booking and an unpaid finished job leave one row per party
// (LLM-1101), and both render to the same third-person line. A line already
// written for the same event is dropped: shown twice, it reads as two lapses.
// The event is the kind plus the order or job id, and the line must match too,
// so an older row that fell back to its own text, or a different order with
// the same words, keeps its line.
//
// A lapse line states what went back to the payer, so the seller's `refunded`
// row for the same order (matched by order id, never by names or amounts) is
// not shown as a second payment. A refund whose order has no lapse line in the
// read keeps its own line.
//
// kinds is the item catalog: the rows have each good by its key, and he reads the words
// of the village (LLM-1429).
func renderEvents(events []sim.SimDayEvent, loc *time.Location, kinds map[sim.ItemKind]*sim.ItemKindDef) []string {
	lines := renderRecord(events, loc, kinds)
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.text())
	}
	return out
}

// renderRecord is renderEvents with the kind of each line (LLM-1562).
func renderRecord(events []sim.SimDayEvent, loc *time.Location, kinds map[sim.ItemKind]*sim.ItemKindDef) []recordLine {
	// First pass: the orders whose lapse renders as a full third-person line.
	stated := map[int]bool{}
	for _, e := range events {
		if lapseStatesRefund(e) {
			stated[num(e.Payload, "order_id")] = true
		}
	}
	out := make([]recordLine, 0, len(events))
	// struct{} values: the map is a set. The key pairs the event with its
	// line, so each distinct line shows once per event.
	shown := map[[2]string]struct{}{}
	for _, e := range events {
		if e.Kind == sim.ActionTypeRefunded {
			if id := num(e.Payload, "order_id"); id > 0 && stated[id] {
				continue
			}
		}
		line := renderEvent(e, kinds)
		if line == "" {
			continue
		}
		if key := pairKey(e); key != "" {
			k := [2]string{key, line}
			if _, dup := shown[k]; dup {
				continue
			}
			shown[k] = struct{}{}
		}
		l := recordLine{kind: kindOfLine(e.Kind), when: e.At.In(loc).Format("Jan 2, 3:04 PM"), what: line}
		if e.Kind == sim.ActionTypeRuled {
			l.ruling = str(e.Payload, "case_id")
		}
		out = append(out, l)
	}
	return out
}

// lapseStatesRefund reports whether e is a lapse row with an order id whose
// line is built from the payload (it has a role), and so says what went back.
func lapseStatesRefund(e sim.SimDayEvent) bool {
	if num(e.Payload, "order_id") <= 0 {
		return false
	}
	switch e.Kind {
	case sim.ActionTypeOrderLapsed:
		return orderLapsedLine(e.Speaker, e.Payload, nil) != ""
	case sim.ActionTypeBookingLapsed:
		return bookingLapsedLine(e.Speaker, e.Payload) != ""
	}
	return false
}

// pairKey names the event both parties' rows share: the kind and the order id
// (a lapse) or the job id (an unpaid finish). "" for every other kind.
func pairKey(e sim.SimDayEvent) string {
	switch e.Kind {
	case sim.ActionTypeOrderLapsed, sim.ActionTypeBookingLapsed:
		if id := num(e.Payload, "order_id"); id > 0 {
			return string(e.Kind) + ":" + strconv.Itoa(id)
		}
	case sim.ActionTypeLaborUnpaid, sim.ActionTypeLaborLapsed:
		if id := num(e.Payload, "labor_id"); id > 0 {
			return string(e.Kind) + ":" + strconv.Itoa(id)
		}
	}
	return ""
}

func renderEvent(e sim.SimDayEvent, kinds map[sim.ItemKind]*sim.ItemKindDef) string {
	p := e.Payload
	who := e.Speaker
	if who == "" {
		who = "Someone"
	}
	switch e.Kind {
	case sim.ActionTypeSpoke:
		return fmt.Sprintf("%s said: %q", who, str(p, "text"))
	case sim.ActionTypePaid:
		line := who + " paid " + orSomeone(str(p, "recipient"))
		money, goods := payParts(p, "pay_items", kinds)
		// An order on a deposit has two payments, and each says which one it is: read as
		// two full prices, they look like a good that was paid for twice (LLM-1439).
		_, balance := p["order_balance"]
		if price := num(p, "price"); money != "" && price > num(p, "amount") {
			money = fmt.Sprintf("%d of the %s agreed", num(p, "amount"), coins(price))
		} else if balance {
			money = strings.Replace(money, " ", " more ", 1) // "15 more coins"
		}
		// A sale on the ledger always names what was bought, so a ledger row that
		// names nothing is a gift: the test courtPaidText makes (LLM-1412).
		if _, ledger := p["ledger_id"]; ledger && goods != "" && str(p, "for") == "" {
			return who + " gave " + orSomeone(str(p, "recipient")) + " a gift: " + goods
		}
		switch {
		case money != "" && goods != "":
			line += " " + money + " and " + goods
		case money != "":
			line += " " + money
		case goods != "":
			line += " in goods: " + goods
		default:
			line += " nothing"
		}
		f := str(p, "for")
		_, sale := p["ledger_id"]
		_, carter := p["carter_leg"]
		_, wage := p["wage_labor_id"]
		switch {
		case f == "":
		case wage: // the engine's words, on a wage that went unpaid when the job ended (LLM-1536)
			line += " for " + f
		case sale || balance || carter: // goods, as the engine stores them: "5x flour, 2x meat"
			line += " for " + sim.BoughtInWords(kinds, f)
		default: // the payer's own words
			line += fmt.Sprintf(" — %q", f)
		}
		if balance { // the engine writes this row as the goods are handed over
			line += ", and the order was filled"
		}
		return line
	case sim.ActionTypeDelivered:
		if service := sim.ServiceKind(str(p, "service")); service != sim.NotAService {
			return serviceDoneLine(who, service, p, kinds)
		}
		return fmt.Sprintf("%s handed over %s to %s", who, qtyItem(p, kinds), orSomeone(str(p, "recipient")))
	case sim.ActionTypeRefunded:
		// The seller's side of a lapsed order's refund (LLM-1015). The row
		// carries no text of its own, so without this case it rendered as
		// nothing (LLM-1097).
		line := fmt.Sprintf("%s gave back %s to %s", who, coins(num(p, "amount")), orSomeone(str(p, "recipient")))
		if item := str(p, "item"); item != "" {
			return line + " for the lapsed order of " + item
		}
		return line + " for a lapsed order"
	case sim.ActionTypeConsumed:
		return fmt.Sprintf("%s ate or used %s", who, qtyItem(p, kinds))
	case sim.ActionTypeGathered:
		line := fmt.Sprintf("%s gathered %s", who, qtyItem(p, kinds))
		if s := str(p, "source"); s != "" {
			line += " from " + s
		}
		if beyond, _ := p["beyond_share"].(bool); beyond { // sim/town_share.go
			line += ", beyond the share that a house in want may have"
		}
		return line
	case sim.ActionTypeProduced:
		return producedLine(who, p, kinds)
	case sim.ActionTypeWalked:
		if d := str(p, "destination"); d != "" {
			return who + " went to " + d
		}
		return who + " walked somewhere"
	case sim.ActionTypeHired:
		line := fmt.Sprintf("%s hired %s", who, orSomeone(str(p, "worker")))
		if pay := payText(p, "reward_items", kinds); pay != "" {
			return line + " for " + pay + laterStart(p)
		}
		return line + laterStart(p) + noPayNamed
	case sim.ActionTypeLabored:
		line := fmt.Sprintf("%s finished work for %s", who, orSomeone(str(p, "employer")))
		if pay := payText(p, "reward_items", kinds); pay != "" {
			return line + " and was paid " + pay
		}
		return line + noPayNamed
	case sim.ActionTypeSolicitedWork:
		line := fmt.Sprintf("%s asked %s for work", who, orSomeone(str(p, "employer")))
		money, goods := payParts(p, "reward_items", kinds)
		switch {
		case goods != "":
			return line + ", to be paid " + inOnePhrase(money, goods) + laterStart(p)
		case money != "":
			return line + " at " + money + laterStart(p)
		}
		return line + laterStart(p) + noPayNamed
	case sim.ActionTypeOfferedWork:
		// The employer's side of the same offer.
		line := fmt.Sprintf("%s offered %s a job", who, orSomeone(str(p, "worker")))
		if pay := payText(p, "reward_items", kinds); pay != "" {
			return line + " for " + pay + laterStart(p)
		}
		return line + laterStart(p) + noPayNamed
	case sim.ActionTypeTookBreak:
		return withReason(who+" took a break", str(p, "reason"))
	case sim.ActionTypeStayedOpen:
		return withReason(who+" kept the shop open late", str(p, "reason"))
	case sim.ActionTypeClosedEarly:
		place := "the shop"
		if s := str(p, "structure"); s != "" {
			place = sim.WithDefiniteArticle(s)
		}
		return who + " closed " + place + " early for the day"
	case sim.ActionTypeRepairing:
		return who + " began mending " + orSomething(str(p, "business"))
	case sim.ActionTypeCollected:
		if f := str(p, "for"); f != "" {
			return fmt.Sprintf("%s collected %s — %s", who, coins(num(p, "amount")), f)
		}
		return fmt.Sprintf("%s collected %s", who, coins(num(p, "amount")))
	case sim.ActionTypeOffered:
		seller := orSomeone(str(p, "seller"))
		if pay := payText(p, "pay_items", kinds); pay != "" {
			return fmt.Sprintf("%s offered %s %s for %s", who, seller, pay, qtyItem(p, kinds))
		}
		return fmt.Sprintf("%s made %s an offer for %s", who, seller, qtyItem(p, kinds)) + noPriceNamed
	case sim.ActionTypeDeclined:
		line := fmt.Sprintf("%s turned down %s's offer", who, orSomeone(str(p, "buyer")))
		// A row from before LLM-1439 has no pay_items, also when goods were offered, so
		// its coins may not be the whole offer, and the line does not name them.
		if _, whole := p["pay_items"].([]any); whole {
			if pay := payText(p, "pay_items", kinds); pay != "" {
				line += " of " + pay
			}
		}
		return line + " for " + qtyItem(p, kinds)
	case sim.ActionTypeCountered:
		// What the seller wants instead of the buyer's offer.
		buyer := orSomeone(str(p, "buyer"))
		money, goods := payParts(p, "pay_items", kinds)
		switch {
		case goods != "":
			return fmt.Sprintf("%s asked %s for %s in exchange for %s", who, buyer, inOnePhrase(money, goods), qtyItem(p, kinds))
		case money != "":
			return fmt.Sprintf("%s asked %s %s for %s", who, buyer, money, qtyItem(p, kinds))
		}
		return fmt.Sprintf("%s made %s a counteroffer for %s", who, buyer, qtyItem(p, kinds)) + noPriceNamed
	case sim.ActionTypeBroughtCase:
		return fmt.Sprintf("%s brought a matter before the magistrates: %q", who, str(p, "complaint"))
	case sim.ActionTypeRuled:
		return fmt.Sprintf("%s heard the magistrates' ruling: %q", who, str(p, "words"))
	case sim.ActionTypeReadNote:
		// The text is the note's words, written by someone else (LLM-1101).
		return fmt.Sprintf("%s read a note from %s: %q", who, orSomeone(str(p, "from")), str(p, "text"))
	// The engine rows below carry a second-person `text` for the villager's own
	// memory. The court reads a third-person line built from the payload instead
	// (LLM-1101). A row too old to carry `role` returns "" here and falls
	// through to the record fallback below.
	case sim.ActionTypeOrderLapsed:
		if line := orderLapsedLine(who, p, kinds); line != "" {
			return line
		}
	case sim.ActionTypeBookingLapsed:
		if line := bookingLapsedLine(who, p); line != "" {
			return line
		}
	case sim.ActionTypeLaborUnpaid:
		if line := laborUnpaidLine(who, p, kinds); line != "" {
			return line
		}
	case sim.ActionTypeLaborLapsed:
		if line := laborLapsedLine(who, p); line != "" {
			return line
		}
	}
	if t := str(p, "text"); t != "" {
		// An engine row's text is written to the villager ("you"), so it is
		// framed as that villager's record, not as the villager speaking.
		if e.Source == "engine" {
			return "From " + who + "'s record: " + t
		}
		return who + ": " + t
	}
	return ""
}

// producedLine is a finished batch, and what was used up for it: the materials taken when
// it was begun, and the boosters (salt) taken when it was finished (LLM-1538).
func producedLine(who string, p map[string]any, kinds map[sim.ItemKind]*sim.ItemKindDef) string {
	line := fmt.Sprintf("%s made %s", who, qtyItem(p, kinds))
	inputs, known := goodsOf(p["inputs"])
	boosters, _ := goodsOf(p["boosters"])
	used := append(inputs, boosters...)
	if len(used) > 0 {
		line += ", and used " + sim.FormatPayment(kinds, 0, used)
	}
	switch {
	case known:
	case len(used) > 0:
		line += "; the record does not name the other materials"
	default:
		line += "; the record does not name the materials"
	}
	return line
}

// goodsOf reads a list of goods from a payload. ok is false when the row has no list.
func goodsOf(v any) (goods []sim.ItemKindQty, ok bool) {
	list, ok := v.([]any)
	for _, el := range list {
		if m, isGood := el.(map[string]any); isGood {
			goods = append(goods, sim.ItemKindQty{Kind: sim.ItemKind(str(m, "item")), Qty: num(m, "qty")})
		}
	}
	return goods, ok
}

// serviceDoneLine is a `delivered` row of a service: nothing was handed over (LLM-1440).
// A row from before the `service` key does not come here and reads as goods.
func serviceDoneLine(who string, service sim.ServiceKind, p map[string]any, kinds map[sim.ItemKind]*sim.ItemKindDef) string {
	buyer := orSomeone(str(p, "recipient"))
	switch service {
	case sim.ServiceRoom:
		line := fmt.Sprintf("%s let a room to %s", who, buyer)
		switch n := num(p, "qty"); {
		case n == 1:
			line += " for 1 night"
		case n > 1:
			line += fmt.Sprintf(" for %d nights", n)
		}
		return line
	case sim.ServiceMending:
		return fmt.Sprintf("%s mended %s's clothes", who, buyer)
	case sim.ServiceWrightWork:
		did, _ := sim.WrightWorkWords(kinds, sim.ItemKind(str(p, "item")), buyer)
		return who + " " + did
	}
	return fmt.Sprintf("%s provided %s to %s", who, qtyItem(p, kinds), buyer)
}

// pairNames orders the row's owner and its counterparty as (first, second) by
// the owner's role: the owner is first when its role is firstRole, second when
// it is secondRole. ok is false for any other role (an older row without one).
// A counterparty who had left is written with an empty name; the fallback
// names that side by its part in the dealing ("the seller").
func pairNames(who string, p map[string]any, firstRole, secondRole, firstFallback, secondFallback string) (first, second string, ok bool) {
	other := str(p, "counterparty")
	switch str(p, "role") {
	case firstRole:
		first, second = who, other
	case secondRole:
		first, second = other, who
	default:
		return "", "", false
	}
	if first == "" {
		first = firstFallback
	}
	if second == "" {
		second = secondFallback
	}
	return first, second, true
}

// paidPhrase names what was paid up front: "the 6 coins paid" or, for a
// commission or booking taken on a deposit, "the 5-coin deposit".
func paidPhrase(p map[string]any) string {
	if flag(p, "deposit") {
		return fmt.Sprintf("the %d-coin deposit", num(p, "amount"))
	}
	return "the " + coins(num(p, "amount")) + " paid"
}

// refundClause ends a lapse line by what went back to the payer: all of it,
// part of it, or none. It states the amount on record and not why the rest
// stayed (the engine refunds what the payee's purse still holds).
func refundClause(lead, payer string, p map[string]any) string {
	paid := paidPhrase(p)
	amount, refunded := num(p, "amount"), num(p, "refunded")
	switch {
	case refunded >= amount:
		return fmt.Sprintf("%s, and %s went back to %s", lead, paid, payer)
	case refunded > 0:
		return fmt.Sprintf("%s. Only %s of %s went back to %s", lead, coins(refunded), paid, payer)
	default:
		return fmt.Sprintf("%s. None of %s went back to %s", lead, paid, payer)
	}
}

// orderLapsedLine is the court's line for an order that ran out of time
// undelivered, from either party's row (the two render the same).
func orderLapsedLine(who string, p map[string]any, kinds map[sim.ItemKind]*sim.ItemKindDef) string {
	if flag(p, "service") {
		return serviceLapsedLine(who, p)
	}
	buyer, seller, ok := pairNames(who, p, sim.OrderRoleBuyer, sim.OrderRoleSeller, "the buyer", "the seller")
	if !ok {
		return ""
	}
	lot := str(p, "lot")
	if lot == "" {
		lot = qtyItem(p, kinds)
	}
	// The engine forfeits a deposit when the seller holds the goods at expiry and
	// the buyer had not collected them (settleExpiredOrder). The line says that
	// much and no more: the record does not show whether the buyer ever came.
	if flag(p, "forfeited") {
		return fmt.Sprintf("The %s %s ordered from %s was not collected before the order expired, so %s kept the %d-coin deposit", lot, buyer, seller, seller, num(p, "amount"))
	}
	lead := fmt.Sprintf("%s's order of %s from %s ran out of time before it was handed over", buyer, lot, seller)
	return refundClause(lead, buyer, p)
}

// serviceLapsedLine is the court's line for a wright's service order that
// closed undone (LLM-1092): the owner paid the wright for work on a business
// (`lot`), and the order ran out of time or the work was no longer needed. A
// service order is never forfeit, so it ends with the refund.
func serviceLapsedLine(who string, p map[string]any) string {
	owner, wright, ok := pairNames(who, p, sim.OrderRoleBuyer, sim.OrderRoleSeller, "the owner", "")
	if !ok {
		return ""
	}
	place := str(p, "lot")
	if place == "" {
		place = "the business"
	}
	if flag(p, "not_needed") {
		paidTo := "the wright"
		if wright != "" {
			paidTo = wright
		}
		lead := fmt.Sprintf("The work %s paid %s for on %s was no longer needed", owner, paidTo, place)
		return refundClause(lead, owner, p)
	}
	if wright == "" {
		wright = "The wright"
	}
	lead := fmt.Sprintf("%s did not do the work %s paid for on %s in time", wright, owner, place)
	return refundClause(lead, owner, p)
}

// bookingLapsedLine is the court's line for a room booked and never taken up.
func bookingLapsedLine(who string, p map[string]any) string {
	guest, keeper, ok := pairNames(who, p, sim.BookingRoleGuest, sim.BookingRoleKeeper, "a guest", "the keeper")
	if !ok {
		return ""
	}
	where := ""
	if inn := str(p, "inn"); inn != "" {
		where = " at " + inn
	}
	switch n := num(p, "nights"); {
	case n == 1:
		where += " for 1 night"
	case n > 1:
		where += fmt.Sprintf(" for %d nights", n)
	}
	lead := fmt.Sprintf("The room %s booked with %s%s was never taken up", guest, keeper, where)
	// A booking lapse blames no one: the keeper checks the guest in with both
	// present, so either side may be why the room stood empty.
	if flag(p, "forfeited") {
		return fmt.Sprintf("%s, so %s kept the %d-coin deposit", lead, keeper, num(p, "amount"))
	}
	return refundClause(lead, guest, p)
}

// laborUnpaidLine is the court's line for a finished job the employer could
// not pay at the completion sweep.
func laborUnpaidLine(who string, p map[string]any, kinds map[sim.ItemKind]*sim.ItemKindDef) string {
	worker, employer, ok := pairNames(who, p, "worker", "employer", "a worker", "")
	if !ok {
		return ""
	}
	wage := "the agreed wage"
	if pay := payText(p, "reward_items", kinds); pay != "" {
		wage += " of " + pay
	}
	if employer == "" {
		// The employer had left before the sweep (only the worker's row exists).
		return fmt.Sprintf("%s finished the work, but the employer had left, and %s went unpaid", worker, wage)
	}
	return fmt.Sprintf("%s finished the work for %s, but %s could not pay %s", worker, employer, employer, wage)
}

// laborLapsedLine is the court's line for a promised job that never began (LLM-1352).
func laborLapsedLine(who string, p map[string]any) string {
	worker, employer, ok := pairNames(who, p, sim.LaborRoleWorker, sim.LaborRoleEmployer, "", "")
	if !ok || str(p, "outcome") == "" {
		return ""
	}
	return sim.BookingLapseFromPayload(func(key string) string { return str(p, key) }).ThirdPersonLine(worker, employer)
}

func withReason(line, reason string) string {
	if reason == "" {
		return line
	}
	return fmt.Sprintf("%s — %q", line, reason)
}

func str(p map[string]any, key string) string {
	if v, ok := p[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// flag reads a JSON boolean; anything else is false.
func flag(p map[string]any, key string) bool {
	v, _ := p[key].(bool)
	return v
}

// num reads a JSON number (float64 after decode) or a numeric string.
func num(p map[string]any, key string) int {
	switch v := p[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

// What a line says of a deal whose row has neither coins nor goods. The tools refuse a deal
// for nothing, so in such a row the goods were asked or given and not written down: a
// seller's counter had none until LLM-1432. He must not read "0 coins" there, because the
// record does not know that nothing was given.
const (
	noPayNamed   = "; the record does not name the pay"
	noPriceNamed = "; the record does not name the price"
)

// payParts is the two halves of what a row says was paid, promised or asked: the coins, and
// the goods under goodsKey ("pay_items" in a trade, "reward_items" for work). A half that
// is not there is "", so no line can name 0 coins beside goods (LLM-1432).
func payParts(p map[string]any, goodsKey string, kinds map[sim.ItemKind]*sim.ItemKindDef) (money, goods string) {
	if n := num(p, "amount"); n > 0 {
		money = coins(n)
	}
	return money, goodsList(p[goodsKey], kinds)
}

// laterStart says when a job begins that was agreed for later: ", to begin the next day at
// 9 in the morning". "" for a job that begins at once.
func laterStart(p map[string]any) string {
	return sim.CourtJobStart(str(p, "starts"))
}

// payText is payParts in one phrase, or "" when the row has neither.
func payText(p map[string]any, goodsKey string, kinds map[sim.ItemKind]*sim.ItemKindDef) string {
	return inOnePhrase(payParts(p, goodsKey, kinds))
}

// inOnePhrase puts the two halves of payParts together: "1 jug of milk and 12 coins".
func inOnePhrase(money, goods string) string {
	if money != "" && goods != "" {
		return goods + " and " + money
	}
	return goods + money // one of the two is empty
}

func coins(n int) string {
	if n == 1 {
		return "1 coin"
	}
	return fmt.Sprintf("%d coins", n)
}

func qtyItem(p map[string]any, kinds map[sim.ItemKind]*sim.ItemKindDef) string {
	// An offer for several goods, and the answer to it, has them in a list.
	if lot := goodsList(p["lines"], kinds); lot != "" {
		return lot
	}
	item := str(p, "item")
	if item == "" {
		item = "goods"
	}
	if q := num(p, "qty"); q > 0 {
		return sim.CountGood(kinds, sim.ItemKind(item), q)
	}
	return item
}

func goodsList(v any, kinds map[sim.ItemKind]*sim.ItemKindDef) string {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return ""
	}
	parts := make([]string, 0, len(list))
	for _, el := range list {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		parts = append(parts, qtyItem(m, kinds))
	}
	return strings.Join(parts, ", ")
}

func orSomeone(s string) string {
	if s == "" {
		return "someone"
	}
	return s
}

func orSomething(s string) string {
	if s == "" {
		return "something"
	}
	return s
}
