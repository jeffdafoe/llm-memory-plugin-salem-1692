package court

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
)

// tools.go — the magistrate's tools. Every one reads, except `rule` (the
// closed set the engine validates and applies) and `amend_bench_book` (his own
// note). There is no tool that moves a coin, an item or a villager.

const (
	// maxSpanDays caps one read_record window.
	maxSpanDays = 7
	// defaultSpanDays is the window when he gives no dates: today and the two
	// days before.
	defaultSpanDays = 3
	// maxRecordLines caps one read_record answer, with maxPartUnits (size.go). The rest is
	// read with part.
	maxRecordLines = 250
	// maxDealingRows caps the rows read for a record between two villagers. It is far above
	// what a week holds; a record that reaches it says so.
	maxDealingRows = 20000
)

// kindsSchema is the argument `kinds` of read_record and search_record (search.go).
const kindsSchema = `{"type": "array", "items": {"type": "string", "enum": ["deals", "made", "goods", "work", "moves", "court", "other", "talk"]}, "description": "Optional. Only lines of these kinds: deals (paid, sold, handed over, offered, turned down, given back, orders that ran out), made (goods made at a trade or baked, and what that used up), goods (gathered, eaten, used), work (hires, jobs, wages), moves (where they went, and when they shut), court, other, talk (every word said, and notes left at a door). Without this, you get every kind except talk."}`

var toolSpecs = []llm.ToolSpec{
	{
		Name:        "read_record",
		Description: "Read the village's record for one person, a villager or a traveler, over a span of days: everything they did (what they paid, sold, handed over, gathered, made at their trade and what it used up, ate, where they went), and what others handed over, gave, paid or paid back to them. The words said in the conversations they were part of, by them and by others, are left out unless you ask for them with `kinds`, because they are most of a record; the answer says how many there are. Ask for them when the matter turns on what somebody said, promised or threatened; then read the talk of those two without `about` as well, because a promise need not name the thing. With `about`, only the lines that name a word. To follow a thing through the village, use search_record and not one person after another. Each line begins with the one who did it, so a sale can have two lines: one says that the buyer paid, the other that the seller handed over the goods. A meal eaten on the spot, and several goods bought together, are handed over as they are paid and have no line for it, so there a payment alone does not show that nothing came. A line for something made has the time when it was finished. At a trade, the materials left the maker's goods when the work was begun, and salt or sage added to better it at the end; the flour for bread baked at home went at the end. With `with`, only what passed between the two of them: each one's dealings naming the other, and with the kind talk the conversations both were in — and after it, the orders still open between them now, whatever the dates, each with its number: what was paid, what is not yet handed over, and when each order runs out and gives its coin back on its own. The record does not say which order a handover was for; the open orders do. A traveler who came through the village can be read too, also after he has left, by his name with or without his trade: the answer says that he is a traveler, and has what he did, what was said where he was, and what others did with him. Dates are village dates, YYYY-MM-DD, both days included; at most 7 days at a time. With no dates, today and the two days before. A long record comes in parts: the answer says how many there are, and you read the others with `part`.",
		Schema: json.RawMessage(`{
            "type": "object",
            "properties": {
                "person": {"type": "string", "description": "The villager or traveler whose record to read."},
                "with":   {"type": "string", "description": "Optional. Another villager, or a traveler: read only what passed between the two. One of the two must be a villager."},
                "from":   {"type": "string", "description": "Optional. First day, YYYY-MM-DD."},
                "to":     {"type": "string", "description": "Optional. Last day, YYYY-MM-DD."},
                "about":  {"type": "string", "description": "Optional. A good, a name or another word: only the lines that name it, such as salt, or grey coat. A line must have all the words that you give, in any order."},
                "kinds":  ` + kindsSchema + `,
                "part":   {"type": "integer", "minimum": 1, "description": "Optional. Which part of a long record to read; the first when left out. Give the same person, with, dates, about and kinds as before."}
            },
            "required": ["person"],
            "additionalProperties": false
        }`),
	},
	{
		Name:        "search_record",
		Description: "Search the record of the whole village, villagers and travelers, for a good, a name or another word, and read only the lines that name it, from everybody, in the order of time. This is the way to follow a thing: who had it, who sold it, what it was used for. Talk that names it is left out unless you ask for it with `kinds`; the answer says how many such lines there are. A deal can have a line from each side, and an order one when it is paid and one when it is handed over, so two lines are not always two deals. A line names a good as the village calls it: if nothing is found, ask_about_goods has the name. Dates are village dates, YYYY-MM-DD, both days included; at most 14 days at a time. With no dates, today and the six days before.",
		Schema: json.RawMessage(`{
            "type": "object",
            "properties": {
                "about": {"type": "string", "description": "What to look for: a good, a name or another word, such as salt, or grey coat. A line must have all the words that you give, in any order, so give few."},
                "kinds": ` + kindsSchema + `,
                "from":  {"type": "string", "description": "Optional. First day, YYYY-MM-DD."},
                "to":    {"type": "string", "description": "Optional. Last day, YYYY-MM-DD."},
                "part":  {"type": "integer", "minimum": 1, "description": "Optional. Which part of a long answer to read; the first when left out. Give the rest as before."}
            },
            "required": ["about"],
            "additionalProperties": false
        }`),
	},
	{
		Name:        "look_in_purse",
		Description: "See what a villager holds right now: their coin and their goods. It says nothing of what they held before.",
		Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"person": {"type": "string"}},
            "required": ["person"],
            "additionalProperties": false
        }`),
	},
	{
		Name:        "ask_about_goods",
		Description: "Ask whether a thing exists among the village's goods at all, and who holds any of it now. The village's goods are a fixed list: a thing that is not on it has never been made, bought, sold, held, carried or taken by anyone here.",
		Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"name": {"type": "string", "description": "The thing, as it was named (e.g. \"ledger\", \"whetstone\")."}},
            "required": ["name"],
            "additionalProperties": false
        }`),
	},
	{
		Name:        "earlier_rulings",
		Description: "Read the court's earlier rulings on matters a villager was party to or brought.",
		Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"person": {"type": "string"}},
            "required": ["person"],
            "additionalProperties": false
        }`),
	},
	{
		Name:        "amend_bench_book",
		Description: "Rewrite your bench book — the one note you keep from sitting to sitting. Give the WHOLE new text; it replaces what was there. Keep what will help you judge later matters: how the village's records answer questions, what you have learned about its people and its disputes. At most 4000 characters.",
		Schema: json.RawMessage(`{
            "type": "object",
            "properties": {"text": {"type": "string"}},
            "required": ["text"],
            "additionalProperties": false
        }`),
	},
	{
		Name:        "rule",
		Description: "Give the court's ruling. It is final and ends the hearing. `result` is one of: no_case (no case for want of proof — also the answer to a matter brought again after the court has ruled on it); found_for (the court finds for one party; name them in found_for); pay (one party is to hand another a sum of coin; give payer, payee and amount — order within what the payer holds. When the sum settles orders the payer still owes the payee, name them in ends_orders: they end, and nothing more is owed or given back on them, so the sum must cover the coins paid on them and the payer must hold it. An order you leave out stays open, and if it runs out it still gives its coin back on its own, so do not count it in the sum as well. A room booking is never ended. When the sum is for a wage that read_record lists as still unpaid from the payer to the payee, name its number in settles_wages: the sum then stands in the place of that wage, and what the payer cannot hand over of it now stays owed); no_such_charge (a charge of witchcraft, which this court does not hear). `words` is the ruling as everyone the matter concerns will hear it, in the court's own voice.",
		Schema: json.RawMessage(`{
            "type": "object",
            "properties": {
                "result":    {"type": "string", "enum": ["no_case", "found_for", "pay", "no_such_charge"]},
                "found_for": {"type": "string"},
                "payer":     {"type": "string"},
                "payee":     {"type": "string"},
                "amount":    {"type": "integer", "minimum": 1},
                "ends_orders": {"type": "array", "items": {"type": "integer"}, "description": "Only with pay: the numbers of the open orders this payment settles, as read_record lists them for the two."},
                "settles_wages": {"type": "array", "items": {"type": "integer"}, "description": "Only with pay: the numbers of the unpaid wages this payment is for, as read_record lists them for the two. An empty list says that it is for none of them."},
                "words":     {"type": "string", "maxLength": 1500},
                "visibility_request": {
                    "type": "object",
                    "description": "Optional, and no part of the ruling: something you could not see and would like to be able to see in later cases. It goes to the people who maintain the village, and nobody in the village hears of it.",
                    "properties": {
                        "want": {"type": "string", "maxLength": 600, "description": "What you would like to see."},
                        "why":  {"type": "string", "maxLength": 600, "description": "What it would have told you, here or in matters like this one."}
                    },
                    "required": ["want", "why"],
                    "additionalProperties": false
                }
            },
            "required": ["result", "words"],
            "additionalProperties": false
        }`),
	},
}

// run executes one tool call and returns its result text.
func (s *session) run(ctx context.Context, call llm.RawToolCall) string {
	if !slices.ContainsFunc(s.tools, func(t llm.ToolSpec) bool { return t.Name == call.Name }) {
		return fmt.Sprintf("[error] There is no tool named %q.", call.Name)
	}
	if no := s.notNow(call.Name); no != "" {
		return no
	}
	switch call.Name {
	case "read_record":
		var a struct {
			Person, With, From, To, About string
			Kinds                         []string
			Part                          int
		}
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		filter, err := newRecordFilter(a.About, a.Kinds, s.info.ItemKinds)
		if err != nil {
			return err.Error() + "."
		}
		return s.readRecord(ctx, a.Person, a.With, a.From, a.To, filter, a.Part)
	case "search_record":
		var a struct {
			About, From, To string
			Kinds           []string
			Part            int
		}
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.searchRecord(ctx, a.About, a.Kinds, a.From, a.To, a.Part)
	case "look_in_purse":
		var a struct{ Person string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.worldText(ctx, sim.CourtPurse(a.Person))
	case "ask_about_goods":
		var a struct{ Name string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.worldText(ctx, sim.CourtGoodsLookup(a.Name))
	case "earlier_rulings":
		var a struct{ Person string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.earlierRulings(ctx, a.Person)
	case "amend_bench_book":
		var a struct{ Text string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.amendBenchBook(ctx, a.Text)
	case "say":
		var a struct{ Words, To string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.say(ctx, a.Words, a.To)
	case "call_on":
		var a struct{ Name, Words string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		if strings.TrimSpace(a.Name) == "" {
			return "[refused] Name the person you call on, or ask everybody with ask_room."
		}
		return s.ask(ctx, a.Words, a.Name)
	case "ask_room":
		var a struct{ Words string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.ask(ctx, a.Words, "")
	case "hear_floor":
		var a struct{ Words string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.hearFloor(ctx, a.Words)
	case "open_case":
		var a struct {
			BroughtBy string   `json:"brought_by"`
			Parties   []string `json:"parties"`
			Complaint string   `json:"complaint"`
			When      string   `json:"when"`
		}
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.openCase(ctx, sim.CourtFloorCase{BroughtBy: a.BroughtBy, Parties: a.Parties, Complaint: a.Complaint}, a.When)
	case "wait":
		var a struct{ Seconds int }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.wait(ctx, a.Seconds)
	case "close_court":
		var a struct{ Words string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.closeCourt(ctx, a.Words)
	case "summon":
		var a struct{ Names []string }
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.summon(ctx, a.Names)
	case "rule":
		var a struct {
			Result     string   `json:"result"`
			FoundFor   string   `json:"found_for"`
			Payer      string   `json:"payer"`
			Payee      string   `json:"payee"`
			Amount     int      `json:"amount"`
			Words      string   `json:"words"`
			EndsOrders []uint64 `json:"ends_orders"`
			// nil when he leaves it out, which is not the same as an empty list.
			SettlesWages []sim.LaborID `json:"settles_wages"`
			// Left unread here: a request in a wrong shape must not cost him the ruling.
			Request json.RawMessage `json:"visibility_request"`
			// Not in the schema: the why of the request, when he puts it beside it (LLM-1511).
			Why json.RawMessage `json:"why"`
		}
		if err := decodeArgs(call.Arguments, &a); err != nil {
			return err.Error()
		}
		return s.rule(ctx, sim.CourtRuling{
			Result:   sim.CourtResult(strings.TrimSpace(a.Result)),
			FoundFor: a.FoundFor,
			Payer:    a.Payer,
			Payee:    a.Payee,
			Amount:   a.Amount,
			Words:    a.Words,
			EndsOrders: func() []sim.OrderID {
				out := make([]sim.OrderID, 0, len(a.EndsOrders))
				for _, id := range a.EndsOrders {
					out = append(out, sim.OrderID(id))
				}
				return out
			}(),
			SettlesWages: a.SettlesWages,
		}, a.Request, a.Why)
	}
	return fmt.Sprintf("[error] There is no tool named %q.", call.Name)
}

func decodeArgs(raw json.RawMessage, into any) error {
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("[error] The arguments could not be read: %v", err)
	}
	return nil
}

// worldText runs a read command that answers with text; a model-facing refusal
// comes back as its message.
func (s *session) worldText(ctx context.Context, cmd sim.Command) string {
	res, err := s.r.w.SendContext(ctx, cmd)
	if err != nil {
		return refusal(err)
	}
	text, _ := res.(string)
	return text
}

func refusal(err error) string {
	var mfe sim.ModelFacingError
	if errors.As(err, &mfe) {
		return "[refused] " + capitalize(mfe.Msg)
	}
	return "[error] " + err.Error()
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

const recordUnreadable = "[error] The record could not be read just now."

// recordParty is a person whose record he reads: a villager, or a traveler.
type recordParty struct {
	id   sim.ActorID // a villager's; empty for a traveler
	name string
	// traveler is the names that the record has the traveler under. nil for a villager.
	traveler []string
	// note goes under the heading of the record; "" or whole lines.
	note string
}

// travelerNote stands under the heading of every traveler's record.
const travelerNote = "(The record knows a traveler only by his name. It cannot tell apart two travelers who had the same one, and it does not say when he left a conversation: what was said there afterwards can be here too.)\n"

// recordParty finds the person he names, a villager before a traveler (LLM-1505). The
// second result is the answer to him when there is nobody to read.
func (s *session) recordParty(ctx context.Context, name string, start, end time.Time, span string) (recordParty, string) {
	res, err := s.r.w.SendContext(ctx, sim.CourtFindVillager(name))
	if err != nil {
		return recordParty{}, refusal(err)
	}
	v, _ := res.(sim.CourtVillager)
	travelers, err := s.r.records.LoadTravelerNames(ctx, start, end)
	if err != nil {
		log.Printf("court: %s: read_record: %v", s.info.Case.ID, err)
		if v.ID == "" {
			return recordParty{}, recordUnreadable
		}
	}
	found, men := sim.CourtTravelersNamed(travelers, name)
	name = strings.TrimSpace(name)
	if v.ID != "" {
		p := recordParty{id: v.ID, name: v.Name}
		if len(found) > 0 {
			p.note = fmt.Sprintf("(%s is a villager. The record of these days also has a traveler whom the name %q fits: %s. To read about the traveler, give that whole name.)\n", v.Name, name, strings.Join(found, ", "))
		}
		return p, ""
	}
	switch men {
	case 0:
		return recordParty{}, fmt.Sprintf("[refused] No villager is named %q, and no traveler of that name is in the record for %s. Other days can have one.", name, span)
	case 1:
		return recordParty{name: strings.Join(found, ", also "), traveler: found, note: travelerNote}, ""
	}
	return recordParty{}, fmt.Sprintf("[refused] No villager is named %q, and more than one traveler answers to it: %s. Give the whole name.", name, strings.Join(found, ", "))
}

// readRecord answers read_record from the durable record. part counts from 1; 0 is the
// first part too (left out).
func (s *session) readRecord(ctx context.Context, person, with, from, to string, filter recordFilter, part int) string {
	loc := s.location()
	start, end, err := recordWindow(from, to, s.r.time(), loc, defaultSpanDays, maxSpanDays)
	if err != nil {
		return "[refused] " + err.Error()
	}
	span := spanWords(start, end, loc)
	who, msg := s.recordParty(ctx, person, start, end, span)
	if msg != "" {
		return msg
	}
	notes := who.note
	var events []sim.SimDayEvent
	header := ""
	openOrders := ""
	if strings.TrimSpace(with) != "" {
		other, msg := s.recordParty(ctx, with, start, end, span)
		if msg != "" {
			return msg
		}
		header = fmt.Sprintf("What passed between %s and %s", who.heading(), other.heading())
		notes += other.note
		switch {
		case who.traveler != nil && other.traveler != nil:
			return fmt.Sprintf("[refused] %s and %s are both travelers. Read the record of one of them, without `with`; it has what passed between them.", who.name, other.name)
		case who.traveler != nil || other.traveler != nil:
			traveler, villager := who, other
			if other.traveler != nil {
				traveler, villager = other, who
			}
			events, err = s.r.records.LoadTravelerDealings(ctx, traveler.traveler, villager.id, villager.name, start, end, maxDealingRows+1)
			openOrders = "\n\n(Orders still open are shown only between two villagers. A traveler's orders end when he leaves the village.)"
		default:
			events, err = s.r.records.LoadDealingsBetween(ctx, who.id, other.id, who.name, other.name, start, end, maxDealingRows+1)
			// LLM-1266: the open orders are live state, not the record, and do not
			// depend on the span read; they go after it whatever it holds.
			if err == nil {
				openOrders = "\n\n" + s.worldText(ctx, sim.CourtOpenOrdersBetween(who.id, other.id))
			}
		}
	} else {
		if who.traveler != nil {
			events, err = s.r.records.LoadTravelerEvents(ctx, who.traveler, start, end)
		} else {
			events, err = s.r.records.LoadPersonEvents(ctx, who.id, who.name, start, end)
		}
		header = "The record of " + who.heading()
	}
	if err != nil {
		log.Printf("court: %s: read_record: %v", s.info.Case.ID, err)
		return recordUnreadable
	}
	if openOrders != "" { // only the reads between two people have a cap
		var cut string
		events, cut = capped(events, maxDealingRows, loc)
		notes = cut + notes
	}
	return recordAnswer(header, span, notes, renderRecord(events, loc, s.info.ItemKinds), filter, part, openOrders)
}

// heading is the person as the heading of a record names them.
func (p recordParty) heading() string {
	if p.traveler != nil {
		return p.name + " (a traveler, not a villager)"
	}
	return p.name
}

// recordWindow turns village dates into [start, end) instants. The record
// reaches back to April 2026. days is the window without dates, maxDays the longest one.
func recordWindow(from, to string, now time.Time, loc *time.Location, days, maxDays int) (time.Time, time.Time, error) {
	day := func(t time.Time) time.Time {
		y, m, d := t.In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, loc)
	}
	parse := func(s string) (time.Time, error) {
		t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(s), loc)
		if err != nil {
			return time.Time{}, fmt.Errorf("%q is not a date — give it as YYYY-MM-DD", s)
		}
		// The village believes it is 1692, so a magistrate who stays in it writes
		// that year, while the record is kept in real dates (LLM-818). Read an
		// in-world year as the latest past occurrence of that month and day.
		if t.Year() < 2000 {
			today := day(now)
			mapped := time.Date(today.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
			if mapped.After(today) {
				mapped = time.Date(today.Year()-1, t.Month(), t.Day(), 0, 0, 0, 0, loc)
			}
			t = mapped
		}
		return t, nil
	}
	last := day(now)
	if strings.TrimSpace(to) != "" {
		t, err := parse(to)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		last = t
	}
	first := last.AddDate(0, 0, -(days - 1))
	if strings.TrimSpace(from) != "" {
		t, err := parse(from)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		first = t
		if strings.TrimSpace(to) == "" {
			last = first.AddDate(0, 0, days-1)
			if last.After(day(now)) {
				last = day(now)
			}
		}
	}
	if last.Before(first) {
		return time.Time{}, time.Time{}, errors.New("the last day is before the first")
	}
	// Calendar days, not elapsed hours: across a clock change a day is 23 or 25
	// hours long.
	if !last.Before(first.AddDate(0, 0, maxDays)) {
		return time.Time{}, time.Time{}, fmt.Errorf("read at most %d days at a time", maxDays)
	}
	return first, last.AddDate(0, 0, 1), nil
}

func (s *session) earlierRulings(ctx context.Context, person string) string {
	res, err := s.r.w.SendContext(ctx, sim.CourtEarlierRulings(person))
	if err != nil {
		return refusal(err)
	}
	cases, _ := res.([]*sim.CourtCase)
	if len(cases) == 0 {
		return "The court has never ruled on a matter concerning " + strings.TrimSpace(person) + "."
	}
	loc := s.info.Location
	if loc == nil {
		loc = time.Local
	}
	rulings := make([]string, 0, len(cases))
	for _, c := range cases {
		rulings = append(rulings, fmt.Sprintf("On %s the court ruled on the matter %s brought (%q), concerning %s: %s. The court said: %q",
			c.RuledAt.In(loc).Format("January 2"), c.FiledByName, c.Complaint, partyNames(c), resultPhrase(c), c.Words))
	}
	return latestThatFit(rulings)
}

func partyNames(c *sim.CourtCase) string {
	names := make([]string, 0, len(c.Parties))
	for _, p := range c.Parties {
		names = append(names, p.Name)
	}
	return strings.Join(names, ", ")
}

func resultPhrase(c *sim.CourtCase) string {
	switch c.Result {
	case sim.CourtResultNoCase:
		return "no case"
	case sim.CourtResultFoundFor:
		return "found for " + c.PartyName(c.FoundForID)
	case sim.CourtResultPay:
		return fmt.Sprintf("%s to hand %s %s (%s handed over)", c.PartyName(c.PayerID), c.PartyName(c.PayeeID), coins(c.AmountOrdered), coins(c.AmountPaid))
	case sim.CourtResultNoSuchCharge:
		return "the court hears no such charge"
	}
	return string(c.Result)
}

func (s *session) amendBenchBook(ctx context.Context, text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "[refused] The bench book cannot be emptied; give the whole text you want kept."
	}
	if n := utf8.RuneCountInString(text); n > MaxBenchBookRunes {
		return fmt.Sprintf("[refused] That is %d characters; the bench book holds at most %d. Shorten it and give the whole text again.", n, MaxBenchBookRunes)
	}
	if err := s.r.notes.SaveNote(ctx, Namespace, BenchBookSlug, "Bench book", text, ""); err != nil {
		log.Printf("court: %s: save bench book: %v", s.info.Case.ID, err)
		return "[error] The bench book could not be written just now."
	}
	return "[ok] Your bench book is rewritten."
}

// rule gives the ruling. request is what he would like to see in later cases, as he sent it,
// and why the reason that he put beside it.
func (s *session) rule(ctx context.Context, r sim.CourtRuling, request, why json.RawMessage) string {
	apply := sim.ApplyCourtRuling
	if s.h != nil {
		if s.ruled && s.h.floorOpen {
			return "[refused] No matter waits for a ruling. The last ruling is final, and a new matter needs open_case first."
		}
		if s.ruled {
			return "[refused] The ruling is given, and it is final. Hear those it concerns, or close the court."
		}
		// Nobody is ruled on before the people have heard the complaint, or while they
		// still read what was said last.
		if err := s.open(ctx, "", ""); err != nil && !errors.Is(err, sim.ErrCourtNotSitting) {
			log.Printf("court: %s: open: %v", s.info.Case.ID, err)
		}
		if s.h.brought && s.h.unsaved {
			s.saveCase(ctx, s.info.Case)
		}
		s.quiet(ctx)
		apply = func(id sim.CourtCaseID, r sim.CourtRuling, now time.Time) sim.Command {
			return sim.RuleInCourt(s.h.since, id, r, now)
		}
	}
	// The time ties his request to this ruling and to no other (requests.go), so a ruling
	// given again has a later one. Postgres keeps microseconds.
	r.DecidedAt = s.r.time().Truncate(time.Microsecond)
	if !r.DecidedAt.After(s.lastRuling) {
		r.DecidedAt = s.lastRuling.Add(time.Microsecond)
	}
	s.lastRuling = r.DecidedAt
	asked, aboutRequest := parseRequest(request, why)
	if asked != nil {
		asked.CaseID, asked.SceneID, asked.AskedAt = s.info.Case.ID, s.sceneID, r.DecidedAt
		// Before the ruling, so that a crash after it finds the request.
		s.r.asked.note(ctx, *asked)
	}
	res, err := s.r.w.SendContext(ctx, apply(s.info.Case.ID, r, r.DecidedAt))
	if err != nil {
		var mfe sim.ModelFacingError
		if errors.As(err, &mfe) {
			again := "[refused] " + capitalize(mfe.Msg) + " The ruling is not given; correct it and rule again."
			if asked != nil {
				again += " Your visibility request was not taken either: give it again with the ruling."
			}
			return again
		}
		log.Printf("court: %s: apply ruling: %v", s.info.Case.ID, err)
		s.aborted = true
		return "[error] The ruling could not be recorded."
	}
	s.ruled = true
	applied, _ := res.(sim.CourtRulingApplied)
	sent := "[ok] The ruling is given and sent to everyone the matter concerns."
	if applied.Aloud {
		sent = "[ok] The ruling is given. You say it aloud in the Meeting House, and word of it goes to anyone it concerns who is not there to hear all of it."
	}
	if s.h != nil {
		s.ruledInCourt(r.Words)
	}
	if applied.Case != nil && applied.Case.Result == sim.CourtResultPay && applied.Case.AmountPaid < applied.Case.AmountOrdered {
		sent = fmt.Sprintf("%s %s held only %s, which was handed over; the rest is forgiven.",
			sent, applied.Case.PartyName(applied.Case.PayerID), coins(applied.Case.AmountPaid))
	}
	if aboutRequest != "" {
		sent += " " + aboutRequest
	}
	return sent
}
