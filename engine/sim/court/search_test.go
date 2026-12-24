package court

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// search_test.go — LLM-1562: a record leaves the talk out unless he asks, and he can look for
// a good or a word in one record or in the whole village.

// saltRows is the matter of Dec 22 (case-41f159e8), as the record has it: Hannah Boggs buys
// two sacks of salt from a peddler, talks about it, cooks with it and sells the meal.
func saltRows() []sim.SimDayEvent {
	at := func(hour, minute int) time.Time { return time.Date(2026, 12, 22, hour, minute, 0, 0, time.UTC) }
	const hannah, peddler = "Hannah Boggs", "Asa Larkin the salt-peddler"
	n := func(v int) float64 { return float64(v) } // numbers as they come out of JSON
	return []sim.SimDayEvent{
		{At: at(9, 0), Kind: sim.ActionTypeWalked, Speaker: hannah, Payload: map[string]any{"destination": "the General Store"}},
		{At: at(15, 0), Kind: sim.ActionTypeSpoke, Speaker: peddler, Payload: map[string]any{"text": "Two sacks of salt for ten coins, ma'am."}},
		{At: at(15, 1), Kind: sim.ActionTypePaid, Speaker: hannah, Payload: map[string]any{"recipient": peddler, "amount": n(10), "for": "2x salt", "ledger_id": n(7)}},
		{At: at(15, 1), Kind: sim.ActionTypeDelivered, Speaker: peddler, Payload: map[string]any{"recipient": hannah, "item": "salt", "qty": n(2)}},
		{At: at(15, 5), Kind: sim.ActionTypeSpoke, Speaker: hannah, Payload: map[string]any{"text": "A cold day, is it not?"}},
		{At: at(18, 0), Kind: sim.ActionTypeProduced, Speaker: hannah, Source: "engine", Payload: map[string]any{"item": "porridge", "qty": n(8),
			"inputs": []any{map[string]any{"item": "flour", "qty": n(2)}}, "boosters": []any{map[string]any{"item": "salt", "qty": n(1)}}}},
		{At: at(19, 0), Kind: sim.ActionTypePaid, Speaker: peddler, Payload: map[string]any{"recipient": hannah, "amount": n(2), "for": "1x porridge", "ledger_id": n(8)}},
	}
}

var saltKinds = map[sim.ItemKind]*sim.ItemKindDef{
	"salt":     {Name: "salt", DisplayLabel: "Salt", DisplayLabelSingular: "sack of salt", DisplayLabelPlural: "sacks of salt"},
	"flour":    {Name: "flour", DisplayLabel: "Flour", DisplayLabelSingular: "sack of flour", DisplayLabelPlural: "sacks of flour"},
	"porridge": {Name: "porridge", DisplayLabel: "Porridge", DisplayLabelSingular: "bowl of porridge", DisplayLabelPlural: "bowls of porridge"},
}

func mustFilter(t *testing.T, about string, kinds ...string) recordFilter {
	t.Helper()
	f, err := newRecordFilter(about, kinds, saltKinds)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRecordFilter(t *testing.T) {
	lines := renderRecord(saltRows(), time.UTC, saltKinds)
	for _, c := range []struct {
		name, about string
		kinds       []string
		hours       []string // of the lines shown
		note        string
	}{
		{"nothing asked: all but the talk", "", nil, []string{"9:00 AM", "3:01 PM", "3:01 PM", "6:00 PM", "7:00 PM"},
			"(Lines, by kind, in all parts: deals 3, made 1, moves 1. Left out: talk 2. Ask for them with `kinds`, and with `about` for only the lines that name a word.)\n"},
		{"a good", "salt", nil, []string{"3:01 PM", "3:01 PM", "6:00 PM"},
			"(Lines that name \"salt\", by kind, in all parts: deals 2, made 1. Left out that name \"salt\": talk 1. Ask for them with `kinds`.)\n"},
		{"a good as the record calls it", "Sacks of Salt", []string{"deals"}, []string{"3:01 PM", "3:01 PM"},
			"(Lines that name \"Sacks of Salt\", by kind, in all parts: deals 2. Left out that name \"Sacks of Salt\": made 1, talk 1. Ask for them with `kinds`.)\n"},
		{"the talk of it", "salt", []string{"Talk"}, []string{"3:00 PM"},
			"(Lines that name \"salt\", by kind, in all parts: talk 1. Left out that name \"salt\": deals 2, made 1. Ask for them with `kinds`.)\n"},
		{"what was made", "", []string{"made"}, []string{"6:00 PM"},
			"(Lines, by kind, in all parts: made 1. Left out: deals 3, moves 1, talk 2. Ask for them with `kinds`, and with `about` for only the lines that name a word.)\n"},
		{"only in the talk", "cold day", nil, nil,
			"(No line of the kinds you asked for names \"cold day\". Left out that name \"cold day\": talk 1. Ask for them with `kinds`.)\n"},
		{"nowhere", "ledger", lineKinds, nil, "(No line of the kinds you asked for names \"ledger\".)\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			shown, note := mustFilter(t, c.about, c.kinds...).apply(lines)
			var hours []string
			for _, l := range shown {
				hour, _, _ := strings.Cut(strings.TrimPrefix(l, "Dec 22, "), " — ")
				hours = append(hours, hour)
			}
			if !slices.Equal(hours, c.hours) || note != c.note {
				t.Errorf("shown at %q\nwant     %q\nnote %q\nwant %q", hours, c.hours, note, c.note)
			}
		})
	}
	for _, bad := range []struct {
		about string
		kinds []string
	}{{"the of", nil}, {"", []string{"gossip"}}, {"?!", nil}} {
		if _, err := newRecordFilter(bad.about, bad.kinds, saltKinds); err == nil || !strings.HasPrefix(err.Error(), "[refused]") {
			t.Errorf("%+v: %v, want a refusal", bad, err)
		}
	}
}

func TestRootWords(t *testing.T) {
	for _, c := range []struct {
		about, line string
		want        bool
	}{
		{"berries", "gathered 1 berry", true},
		{"berry", "gathered 3 berries", true},
		{"loaf", "2 loaves of bread", true},
		{"ale", "a long tale of the whale", false},
		{"ale", `said: "Ale, then."`, true},
		{"salt", "Asa Larkin the salt-peddler", false},
		{"salt", "the salt-peddler's salt", true},
		{"salt", "the salt-peddler's supper", false},
		{"peddler", "Asa Larkin the salt-peddler", true},
		{"salt-peddler", "Asa Larkin the salt-peddler", true},
		{"salt-peddler", "a peddler with salt", false},
		{"iron", "Ned Pike the bar iron-peddler", false},
		{"grey-brown coat", "a man in a grey-brown coat", true},
		{"grey coat", "a man in a grey-brown coat", true},
		{"grey coat", "a grey horse", false},
		{"hannah", "Hannah’s purse", true},
		{"glass", "3 glasses", true},
		{"glasses", "a glass", true},
		{"knife", "2 knives", true},
		{"knives", "a knife", true},
		{"glove", "a pair of gloves", true},
		{"witch bottle", "2 witch bottles", true},
		{"horseshoes", "1 horseshoe", true},
		{"pie", "2 pies", true},
		{"cheeses", "a cheese", true},
		{"axe", "2 axes", true},
		{"iron", "Malcolm Reid, ironmaster", false},
	} {
		if got := mustFilter(t, c.about).names(c.line); got != c.want {
			t.Errorf("%q in %q = %v, want %v", c.about, c.line, got, c.want)
		}
	}
}

// Goods of the village whose plural is not the singular and an s, or whose record has two
// names for them. He can write either, and the line can have either.
func TestRecordFilter_AGoodByAnyOfItsNames(t *testing.T) {
	for _, g := range [][3]string{
		{"Salt", "sack of salt", "sacks of salt"}, {"Bog Ore", "lump of bog ore", "bog ore"}, {"Bread", "loaf of bread", "loaves of bread"},
		{"Wheat", "sheaf of wheat", "sheaves of wheat"}, {"Blueberries", "blueberry", "blueberries"}, {"Axe", "axe", "axes"},
		{"Frilly Dress", "frilly dress", "frilly dresses"}, {"Gloves", "pair of gloves", "pairs of gloves"}, {"Journeycake", "journeycake", "journeycakes"},
	} {
		goods := map[sim.ItemKind]*sim.ItemKindDef{"it": {Name: "it", DisplayLabel: g[0], DisplayLabelSingular: g[1], DisplayLabelPlural: g[2]}}
		words := strings.Fields(g[2])
		slices.Reverse(words)
		for _, about := range append(g[:], strings.Join(words, " ")) {
			f, err := newRecordFilter(about, nil, goods)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range []string{"bought 1 " + strings.ToLower(g[0]) + " from you", "paid 2 coins for 1 " + g[1], "paid 2 coins for 3 " + g[2]} {
				if !f.names(line) {
					t.Errorf("%q does not find %q", about, line)
				}
			}
		}
	}
}

// A type of row that the engine has and this file does not know must be seen, not lost.
func TestKindOfLine_AnUnknownTypeIsShown(t *testing.T) {
	if k := kindOfLine("something_new"); k != kindOther || !slices.Contains(mustFilter(t, "").kinds, k) {
		t.Errorf("a new type is %q, and shown = %v", k, slices.Contains(mustFilter(t, "").kinds, k))
	}
	for _, spec := range toolSpecs {
		if spec.Name != "read_record" && spec.Name != "search_record" {
			continue
		}
		for _, k := range lineKinds {
			if !strings.Contains(string(spec.Schema), `"`+k+`"`) {
				t.Errorf("%s does not offer the kind %q", spec.Name, k)
			}
		}
	}
}

func TestSearchRecord(t *testing.T) {
	w, ctx, caseID := courtTestWorld(t)
	records := &fakeRecords{village: saltRows()}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	s := &session{r: &Runner{ctx: ctx, w: w, records: records, now: func() time.Time { return now }},
		info: sim.CourtSessionInfo{Case: &sim.CourtCase{ID: caseID}, Location: time.UTC, ItemKinds: saltKinds}}

	got := s.searchRecord(ctx, "salt", nil, "", "", 0)
	want := "Every line in the village that names \"salt\", Dec 18 to Dec 24:\n" +
		"(Lines that name \"salt\", by kind, in all parts: deals 2, made 1. Left out that name \"salt\": talk 1. Ask for them with `kinds`.)\n" +
		"Dec 22, 3:01 PM — Hannah Boggs paid Asa Larkin the salt-peddler 10 coins for 2 sacks of salt\n" +
		"Dec 22, 3:01 PM — Asa Larkin the salt-peddler handed over 2 sacks of salt to Hannah Boggs\n" +
		"Dec 22, 6:00 PM — Hannah Boggs made 8 bowls of porridge, and used 2 sacks of flour and 1 sack of salt"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	if len(records.searched) != 1 || records.searched[0] != [2]time.Time{day(18), day(25)} {
		t.Errorf("searched %v, want the week up to today", records.searched)
	}

	if got := s.searchRecord(ctx, "salt", nil, "2026-12-11", "2026-12-24", 0); strings.HasPrefix(got, "[") {
		t.Errorf("14 days: %.120s", got)
	}
	for name, got := range map[string]string{
		"15 days":     s.searchRecord(ctx, "salt", nil, "2026-12-10", "2026-12-24", 0),
		"no word":     s.searchRecord(ctx, " ", nil, "", "", 0),
		"a bad kind":  s.searchRecord(ctx, "salt", []string{"sales"}, "", "", 0),
		"a bad part":  s.searchRecord(ctx, "salt", nil, "", "", 2),
		"a small one": s.searchRecord(ctx, "of the", nil, "", "", 0),
	} {
		if !strings.HasPrefix(got, "[refused]") {
			t.Errorf("%s: %.120s, want a refusal", name, got)
		}
	}
	records.noVillage = errors.New("the database is away")
	if got := s.searchRecord(ctx, "salt", nil, "", "", 0); got != recordUnreadable {
		t.Errorf("no database: %q", got)
	}
}

// Everybody whom a ruling concerns has a row with all of its words. A search shows it once,
// and finds it by the name of each of them.
func TestRecordFilter_ARulingOnce(t *testing.T) {
	ruled := func(who, caseID string) sim.SimDayEvent {
		return sim.SimDayEvent{At: time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC), Kind: sim.ActionTypeRuled, Speaker: who,
			Payload: map[string]any{"case_id": caseID, "words": "No salt was owed."}}
	}
	lines := renderRecord([]sim.SimDayEvent{ruled("Hannah Boggs", "1"), ruled("Gideon Marsh", "1"), ruled("Hannah Boggs", "2"),
		ruled("Hannah Boggs", ""), ruled("Joseph Scott", "")}, time.UTC, nil)
	for about, want := range map[string]int{"salt": 4, "Gideon": 1, "Boggs": 3} {
		shown, note := mustFilter(t, about).apply(lines)
		if len(shown) != want || !strings.Contains(note, fmt.Sprintf("court %d.", want)) {
			t.Errorf("%s: %d rulings, want %d\n%s%s", about, len(shown), want, note, strings.Join(shown, "\n"))
		}
	}
}

// The date of a line is not in it: whom he looks for can be called May.
func TestRecordFilter_NotTheDate(t *testing.T) {
	shown, note := mustFilter(t, "Dec").apply(renderRecord(saltRows(), time.UTC, saltKinds))
	if len(shown) != 0 || note != "(No line of the kinds you asked for names \"Dec\". Left out that name \"Dec\": talk 0. Ask for them with `kinds`.)\n" {
		t.Errorf("%q %s", shown, note)
	}
}

// The search ends early only when it says so.
func TestSearchRecord_TheRowCap(t *testing.T) {
	w, ctx, caseID := courtTestWorld(t)
	for rows, cut := range map[int]bool{maxVillageRows: false, maxVillageRows + 1: true} {
		village := make([]sim.SimDayEvent, rows)
		for i := range village {
			village[i] = saltRows()[0]
		}
		village[maxVillageRows-1] = saltRows()[3]
		if cut {
			village[maxVillageRows] = saltRows()[3] // the row past the cap, which nobody may see
		}
		s := &session{r: &Runner{ctx: ctx, w: w, records: &fakeRecords{village: village}},
			info: sim.CourtSessionInfo{Case: &sim.CourtCase{ID: caseID}, Location: time.UTC, ItemKinds: saltKinds}}
		if got := s.searchRecord(ctx, "salt", nil, "2026-12-22", "2026-12-22", 0); strings.Contains(got, "nothing after that was looked at") != cut ||
			strings.Count(got, "handed over") != 1 || !strings.Contains(got, "deals 1.") {
			t.Errorf("%d rows: cut = %v, and the answer is\n%s", rows, cut, got)
		}
		// A part that is not there: the answer still says what it is without.
		got := s.searchRecord(ctx, "salt", nil, "2026-12-22", "2026-12-22", 2)
		if !strings.HasPrefix(got, "[refused]") || strings.Contains(got, "nothing after that was looked at") != cut || !strings.Contains(got, "talk 0") {
			t.Errorf("%d rows, a part past the end: %s", rows, got)
		}
	}
}

// Between two people the talk is left out too, and the open orders are still there.
func TestReadRecord_BetweenTwoWithoutTheTalk(t *testing.T) {
	s, ctx := longSession(t, &longRecords{lines: 3, width: 10})
	got := s.readRecord(ctx, "Josiah Thorne", "Lewis Walker", "2026-12-22", "2026-12-22", mustFilter(t, ""), 0)
	if !strings.Contains(got, "Left out: talk 3.") || strings.Contains(got, "line-") || !strings.Contains(got, "No order is open between") {
		t.Errorf("without the talk:\n%s", got)
	}
	got = s.readRecord(ctx, "Josiah Thorne", "Lewis Walker", "2026-12-22", "2026-12-22", mustFilter(t, "", "talk"), 0)
	if strings.Count(got, "line-") != 3 || !strings.Contains(got, "No order is open between") {
		t.Errorf("the talk:\n%s", got)
	}
}
