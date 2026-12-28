package sim

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// court_dealings.go — LLM-1331. What a villager knows of their own trades when the
// Magistrate asks them. In the first live court Hannah had paid Josiah three times that
// morning, and both swore to one payment: their prompts held only a total for the week,
// and the small model filled the gap.
//
// The source is the durable action log, the record that the Magistrate reads too
// (court/tools.go read_record). The ledgers in memory do not do: they are empty after an
// engine restart, and the coin record (coin_record.go) knows neither goods nor barter.
//
// The court session reads the rows before each question (court/hearing.go), and
// CourtOwnDealings turns them into one list for each villager. The question carries the
// lists, and the prompt of the one who has the turn shows theirs.
//
// A line says what changed hands, and nothing about what it means: no sum, and no "twice".

const (
	// courtDealingDays is how many village days count, today included. With seven, the
	// name of a weekday means one day only.
	courtDealingDays = 7
	// maxCourtDealings is how many lines one villager reads. Several people share them,
	// but each keeps leastCourtDealings.
	maxCourtDealings   = 12
	leastCourtDealings = 4
	// maxCourtPurposeRunes bounds the payer's own words for what some coins were for.
	maxCourtPurposeRunes = 120
)

// CourtDealingKinds are the rows of the action log that CourtDealingsFrom reads. Offers
// and refusals are not among them, and neither is `settled`: it repeats, for the seller
// or the one who took a gift, what the other side's `paid` row says.
var CourtDealingKinds = []ActionType{
	ActionTypePaid, ActionTypeDelivered, ActionTypeRefunded, ActionTypeHired, ActionTypeLabored, ActionTypeCollected,
	ActionTypeOrderLapsed, ActionTypeBookingLapsed, ActionTypeLaborUnpaid, ActionTypeLaborLapsed,
}

// CourtRecordRow is one such row. ActorID is whose row it is: the payer of a `paid` row,
// but the worker of a `labored` one.
type CourtRecordRow struct {
	At      time.Time
	ActorID ActorID
	Kind    ActionType
	Payload map[string]any
}

// CourtDealings is what passed between a villager and one other person, oldest first, each
// line from the villager's own side. More: there were others before these in the same days.
type CourtDealings struct {
	With  ActorID
	Name  string
	Lines []string
	More  bool
}

// CourtDealingsSince is the moment from which dealings count, seen from now.
func CourtDealingsSince(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d-(courtDealingDays-1), 0, 0, 0, 0, loc)
}

// CourtOwnDealings replies with a map[ActorID][]CourtDealings: for each person in rows,
// what passed between them and those whom the case concerns (CourtDealingsFrom).
func CourtOwnDealings(caseID CourtCaseID, rows []CourtRecordRow, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		c := w.CourtCases[caseID]
		if c == nil {
			return nil, fmt.Errorf("court: unknown case %q", caseID)
		}
		names := make(map[ActorID]string, len(w.Actors))
		for id, a := range w.Actors {
			if a != nil && a.DisplayName != "" {
				names[id] = a.DisplayName
			}
		}
		return CourtDealingsFrom(c, rows, names, w.ItemKinds, worldLocation(w), now), nil
	}}
}

// CourtDealingsFrom sorts rows, oldest first, into what each person had to do with those
// whom c concerns: the parties, and who brought it. Nobody has dealings with themself, and
// nobody sees what passed between two others. names are the people by id, as they are
// called now.
func CourtDealingsFrom(c *CourtCase, rows []CourtRecordRow, names map[ActorID]string, kinds map[ItemKind]*ItemKindDef, loc *time.Location, now time.Time) map[ActorID][]CourtDealings {
	concerned := courtRecipients(c)
	byName := map[string][]ActorID{}
	for id, name := range names {
		byName[name] = append(byName[name], id)
	}
	// What passed between two people, by the one who is asked and then by the other one.
	between := map[ActorID]map[ActorID][]CourtRecordRow{}
	add := func(me, other ActorID, r CourtRecordRow) {
		// The log keeps a traveler's own rows without an id, so a traveler would read only
		// the half of their trades that somebody else wrote.
		if !slices.Contains(concerned, other) || IsVisitorActorID(me) {
			return
		}
		if between[me] == nil {
			between[me] = map[ActorID][]CourtRecordRow{}
		}
		between[me][other] = append(between[me][other], r)
	}
	since := CourtDealingsSince(now, loc)
	for _, r := range rows {
		other, ok := courtRowOther(r, byName)
		if !ok || other == r.ActorID || r.At.Before(since) {
			continue
		}
		// The constable collects the town's rate, so its coins are no dealing of his. He
		// brings most cases, and his rounds would fill the list. In a case about him they
		// may be the matter itself.
		if r.Kind == ActionTypeCollected && c.PartyName(r.ActorID) == "" {
			continue
		}
		add(r.ActorID, other, r)
		add(other, r.ActorID, r)
	}

	out := map[ActorID][]CourtDealings{}
	for me, with := range between {
		var all []CourtDealings
		for _, other := range concerned {
			name := cmp.Or(names[other], c.PartyName(other), c.FiledByName)
			if lines := courtDealingLines(me, name, with[other], kinds, loc, now); len(lines) > 0 {
				all = append(all, CourtDealings{With: other, Name: name, Lines: lines})
			}
		}
		for i := range all {
			d := &all[i]
			if most := max(maxCourtDealings/len(all), leastCourtDealings); len(d.Lines) > most {
				d.Lines, d.More = d.Lines[len(d.Lines)-most:], true
			}
		}
		if len(all) > 0 {
			out[me] = all
		}
	}
	return out
}

// courtRowOther is the other person in a row: by id where the row has one, else by a name
// that one person has. The rows of a job that nobody paid, or that never began, name somebody by id or not at
// all (RecordLaborUnpaid), and a lapse row marks a traveler.
func courtRowOther(r CourtRecordRow, byName map[string][]ActorID) (ActorID, bool) {
	idKey, nameKey := "recipient_actor_id", "recipient"
	switch r.Kind {
	case ActionTypeHired:
		idKey, nameKey = "", "worker" // the row has no id
	case ActionTypeLabored:
		idKey, nameKey = "employer_actor_id", "employer"
	case ActionTypeCollected:
		idKey, nameKey = "payer_actor_id", "payer"
	case ActionTypeOrderLapsed, ActionTypeBookingLapsed:
		idKey, nameKey = "counterparty_actor_id", "counterparty"
	case ActionTypeLaborUnpaid, ActionTypeLaborLapsed:
		idKey, nameKey = "counterparty_actor_id", ""
	}
	if id := rowText(r, idKey); id != "" {
		return ActorID(id), true
	}
	if rowFlag(r, "counterparty_visitor") {
		return "", false
	}
	if ids := byName[rowText(r, nameKey)]; len(ids) == 1 {
		return ids[0], true
	}
	return "", false
}

// courtDealingLines writes the rows between me and one other person as lines, each with
// its day and hour.
func courtDealingLines(me ActorID, other string, rows []CourtRecordRow, kinds map[ItemKind]*ItemKindDef, loc *time.Location, now time.Time) []string {
	var lines []string
	for _, r := range rows {
		if text := courtDealingText(me, other, r, rows, kinds); text != "" {
			lines = append(lines, courtDealingWhen(r.At, loc, now)+": "+text)
		}
	}
	return lines
}

// courtDealingWhen is the moment as a villager would name it: "Today (Tuesday), 9:02 in
// the morning". at lies in the last courtDealingDays days.
func courtDealingWhen(at time.Time, loc *time.Location, now time.Time) string {
	at, now = at.In(loc), now.In(loc)
	day := at.Weekday().String()
	y, m, d := now.Date()
	switch midnight := time.Date(y, m, d, 0, 0, 0, 0, loc); {
	case !at.Before(midnight):
		day = "Today (" + day + ")"
	case !at.Before(midnight.AddDate(0, 0, -1)):
		day = "Yesterday (" + day + ")"
	}
	return day + ", " + ClockHourProse(at.Hour()*60+at.Minute())
}

// courtDealingText is one row in words, from my side. rows is everything between the two:
// a row that another one says already is "".
func courtDealingText(me ActorID, other string, r CourtRecordRow, rows []CourtRecordRow, kinds map[ItemKind]*ItemKindDef) string {
	mine := r.ActorID == me
	// in picks the sentence for my side: mine when the row is mine, else theirs.
	in := func(mineText, theirs string) string {
		if mine {
			return mineText
		}
		return theirs
	}
	coins := coinCount(rowNumber(r.Payload, "amount"))
	switch r.Kind {
	case ActionTypePaid:
		return courtPaidText(in, other, r, rows, kinds)
	case ActionTypeDelivered:
		if slices.ContainsFunc(rows, func(p CourtRecordRow) bool { return sameSale(p, r) }) {
			return ""
		}
		goods := courtCount(kinds, rowText(r, "item"), rowNumber(r.Payload, "qty"))
		return in(fmt.Sprintf("You filled %s's order of %s.", other, goods), fmt.Sprintf("%s filled your order of %s.", other, goods))
	case ActionTypeRefunded:
		// My own row on the order that ran out says what came back.
		order := rowNumber(r.Payload, "order_id")
		if order > 0 && slices.ContainsFunc(rows, func(l CourtRecordRow) bool {
			return (l.Kind == ActionTypeOrderLapsed || l.Kind == ActionTypeBookingLapsed) && l.ActorID == me && rowText(l, "text") != "" &&
				rowNumber(l.Payload, "order_id") == order
		}) {
			return ""
		}
		return in(fmt.Sprintf("You gave %s back %s for an order that was not filled.", other, coins),
			fmt.Sprintf("%s gave you back %s for an order that was not filled.", other, coins))
	case ActionTypeHired:
		// The end of the job has a line of its own.
		if slices.ContainsFunc(rows, func(f CourtRecordRow) bool { return endsJob(me, r, f, rows) }) {
			return ""
		}
		wage := ""
		if pay := courtGiven(kinds, r, coins, "reward_items"); pay != "" {
			wage = ", for " + pay
		}
		wage += CourtJobStart(rowText(r, "starts"))
		return in(fmt.Sprintf("You hired %s to work for you%s.", other, wage), fmt.Sprintf("%s hired you to work%s.", other, wage))
	case ActionTypeLabored:
		pay := courtGiven(kinds, r, coins, "reward_items")
		if pay == "" {
			return in(fmt.Sprintf("You finished your work for %s.", other), fmt.Sprintf("%s finished the work for you.", other))
		}
		return in(fmt.Sprintf("You finished your work for %s, and %s paid you %s.", other, other, pay),
			fmt.Sprintf("%s finished the work for you, and you paid %s.", other, pay))
	case ActionTypeCollected:
		if !rowFlag(r, "estate_rate") {
			return ""
		}
		return in(fmt.Sprintf("You collected %s from %s for the town, the rate on the estate.", coins, other),
			fmt.Sprintf("You paid %s %s for the town, the rate on your estate.", other, coins))
	case ActionTypeOrderLapsed, ActionTypeBookingLapsed, ActionTypeLaborUnpaid, ActionTypeLaborLapsed:
		// Each of the two has a row, written to them as "you" (LLM-993, LLM-1014).
		if mine {
			return rowText(r, "text")
		}
	}
	return ""
}

// CourtJobStart says when a job of a row begins that was agreed for later: ", to begin the
// next day at 9 in the morning". starts is the `starts` of the row, as LaborStartProse put
// it on the day of the row, and "" for a job that begins at once. The row is read on another
// day, so its "today" and "tomorrow" become days counted from the row's own date.
func CourtJobStart(starts string) string {
	if starts == "" {
		return ""
	}
	if rest, ok := strings.CutPrefix(starts, "tomorrow "); ok {
		starts = "the next day " + rest
	} else if rest, ok := strings.CutPrefix(starts, "today "); ok {
		starts = "the same day " + rest
	}
	return ", to begin " + starts
}

// courtPaidText is a `paid` row in words: coins, goods or both that went from its owner to
// the other person, and what came back for them.
func courtPaidText(in func(mine, theirs string) string, other string, r CourtRecordRow, rows []CourtRecordRow, kinds map[ItemKind]*ItemKindDef) string {
	given := courtGiven(kinds, r, courtCoinsPaid(r), "pay_items")
	purpose := rowText(r, "for")
	_, sale := r.Payload["ledger_id"]
	_, balance := r.Payload["order_balance"]
	_, carter := r.Payload["carter_leg"] // the carter bought from the shelf: goods, not his words
	bought := ""
	if sale || balance || carter {
		bought = BoughtInWords(kinds, purpose)
	}
	if given == "" {
		if bought == "" {
			return ""
		}
		if courtPaidAhead(r, rows) {
			return in(fmt.Sprintf("You ordered %s from %s, at no charge.", bought, other), fmt.Sprintf("%s ordered %s from you, at no charge.", other, bought))
		}
		return in(fmt.Sprintf("%s gave you %s for nothing.", other, bought), fmt.Sprintf("You gave %s %s for nothing.", other, bought))
	}

	// What follows the coins or goods that were given.
	after := ""
	switch {
	case rowText(r, "court_case_id") != "":
		after = " by order of the court"
	case balance:
		given = strings.Replace(given, " ", " more ", 1) // "8 more coins": no other goods go with it
		after = " for " + bought + ", and the order was filled"
	case sale && bought == "":
		after = " as a gift"
	case sale:
		after = " for " + bought
		if courtPaidAhead(r, rows) {
			after += ", ahead of time"
		}
	case carter:
		after = " for " + bought
	case rowText(r, "lodging_grant") != "":
		after = " for " + purpose
	case rowNumber(r.Payload, "wage_labor_id") > 0: // the engine's words (LLM-1536)
		after = " for " + purpose
	case purpose != "":
		// Coins handed over with no sale. Only the payer reads their own words for it: to
		// the other one they are a claim, not something that happened (LLM-1019).
		said := strings.ReplaceAll(strings.Join(strings.Fields(purpose), " "), `"`, "'")
		after = in(fmt.Sprintf(`, and said it was for "%s"`, elideCourtText(said, maxCourtPurposeRunes)), "")
	}
	verb := "gave"
	if _, goods := r.Payload["pay_items"]; !goods {
		verb = "paid"
	}
	return in(fmt.Sprintf("You %s %s %s%s.", verb, other, given, after), fmt.Sprintf("%s %s you %s%s.", other, verb, given, after))
}

// courtCoinsPaid is the coins of a `paid` row: "10 coins", or for a deposit "5 of the 20
// coins agreed".
func courtCoinsPaid(r CourtRecordRow) string {
	amount, price := rowNumber(r.Payload, "amount"), rowNumber(r.Payload, "price")
	if price > amount {
		return fmt.Sprintf("%d of the %s agreed", amount, coinCount(price))
	}
	return coinCount(amount)
}

// courtPaidAhead: the goods of this sale were still to come. A meal that is eaten there and
// a bundle (several goods in one sale) are always handed over at once and have no row for
// it; any other sale has one at the same moment.
func courtPaidAhead(sale CourtRecordRow, rows []CourtRecordRow) bool {
	if rowFlag(sale, "consume_now") || strings.Contains(rowText(sale, "for"), ", ") {
		return false
	}
	return !slices.ContainsFunc(rows, func(d CourtRecordRow) bool { return sameSale(sale, d) })
}

// sameSale: handed is the handover of the goods that paid pays for, in the same step of the
// world. Both rows then have one timestamp, to the microsecond, and two steps never do: a
// sale, or the rest of a price when an order is filled.
func sameSale(paid, handed CourtRecordRow) bool {
	if paid.Kind != ActionTypePaid || handed.Kind != ActionTypeDelivered || paid.ActorID == handed.ActorID || !paid.At.Equal(handed.At) {
		return false
	}
	_, sale := paid.Payload["ledger_id"]
	_, balance := paid.Payload["order_balance"]
	item, _ := courtLot(rowText(paid, "for"))
	return (sale || balance) && item == rowText(handed, "item")
}

// endsJob: f is the end of the job that hired began, in a row that I have a line for: the
// paid work, or my own row on work that nobody paid or that never began. Job numbers start again with each
// engine start, so an end belongs to the last hiring before it that has its number.
func endsJob(me ActorID, hired, f CourtRecordRow, rows []CourtRecordRow) bool {
	employer, job := hired.ActorID, rowNumber(hired.Payload, "labor_id")
	if job == 0 || rowNumber(f.Payload, "labor_id") != job || f.At.Before(hired.At) {
		return false
	}
	switch f.Kind {
	case ActionTypeLabored:
		if f.ActorID == employer {
			return false // the other way round: here the employer did the work
		}
	case ActionTypeLaborUnpaid, ActionTypeLaborLapsed:
		if f.ActorID != me || rowText(f, "text") == "" || (rowText(f, "role") == "employer") != (me == employer) {
			return false
		}
	default:
		return false
	}
	return !slices.ContainsFunc(rows, func(h CourtRecordRow) bool {
		return h.Kind == ActionTypeHired && h.ActorID == employer && rowNumber(h.Payload, "labor_id") == job && h.At.After(hired.At) && !h.At.After(f.At)
	})
}

// courtGiven is the coins, in the words given for them, and the goods that a row moved:
// "6 coins and 1 sheaf of wheat".
func courtGiven(kinds map[ItemKind]*ItemKindDef, r CourtRecordRow, coins, goodsKey string) string {
	var parts []string
	if rowNumber(r.Payload, "amount") > 0 {
		parts = append(parts, coins)
	}
	goods, _ := r.Payload[goodsKey].([]any)
	for _, g := range goods {
		if one, ok := g.(map[string]any); ok {
			item, _ := one["item"].(string)
			parts = append(parts, courtCount(kinds, item, rowNumber(one, "qty")))
		}
	}
	return joinWithAnd(parts)
}

// BoughtInWords is the goods of a sale in the words of the village. The row has them as the
// engine wrote them: "5x flour", "meat", "water, 2x bread".
func BoughtInWords(kinds map[ItemKind]*ItemKindDef, text string) string {
	if text == "" {
		return ""
	}
	var parts []string
	for _, lot := range strings.Split(text, ", ") {
		item, qty := courtLot(lot)
		parts = append(parts, courtCount(kinds, item, qty))
	}
	return joinWithAnd(parts)
}

var courtLotPattern = regexp.MustCompile(`^(\d{1,6})x (.+)$`)

func courtLot(text string) (item string, qty int) {
	if m := courtLotPattern.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		return m[2], n
	}
	return text, 1
}

// courtCount is inputCountPhrase without a world: "5 sacks of flour".
func courtCount(kinds map[ItemKind]*ItemKindDef, item string, qty int) string {
	noun := kinds[ItemKind(item)].CountNoun(max(qty, 1))
	return fmt.Sprintf("%d %s", max(qty, 1), cmp.Or(noun, strings.ReplaceAll(item, "_", " "), "goods"))
}

func rowText(r CourtRecordRow, key string) string {
	s, _ := r.Payload[key].(string)
	return strings.TrimSpace(s)
}

func rowFlag(r CourtRecordRow, key string) bool {
	v, _ := r.Payload[key].(bool)
	return v
}

// rowNumber reads a whole number out of a payload. JSON numbers arrive as float64.
func rowNumber(p map[string]any, key string) int {
	switch v := p[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}
