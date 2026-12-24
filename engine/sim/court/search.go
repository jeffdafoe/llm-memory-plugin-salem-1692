package court

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// search.go — LLM-1562: how the Magistrate gets the lines that he needs out of a long
// record. To find where two sacks of salt came from he read one person's record after
// another, day by day, 1.5 million characters in one sitting. 62 lines of that week named
// salt and were not talk.
//
// Every line has a kind. An answer leaves the talk out unless he asks for it, says how much
// it left out, and with `about` has only the lines that name a word. The word is looked for
// in the line as he reads it, not in the stored row, so he finds a good by the name that the
// record gives it ("sacks of salt"), whatever its key is.

// The kinds of a line, in the order in which an answer counts them.
const (
	kindDeals = "deals"
	kindMade  = "made"
	kindGoods = "goods"
	kindWork  = "work"
	kindMoves = "moves"
	kindCourt = "court"
	kindOther = "other"
	kindTalk  = "talk"
)

var lineKinds = []string{kindDeals, kindMade, kindGoods, kindWork, kindMoves, kindCourt, kindOther, kindTalk}

const (
	// maxSearchDays caps one search_record window. A search answers with few lines, so it
	// may look further than one read.
	maxSearchDays = 14
	// defaultSearchDays is the window of a search without dates, today the last of them.
	defaultSearchDays = 7
	// maxVillageRows caps the rows that a search goes through. A week of the village is
	// about 11,500 (2026-12-24).
	maxVillageRows = 60000
)

// kindOfLine is the kind of a row's line. A type without a place here is "other", which an
// answer shows, so that a new type is never left out unseen.
func kindOfLine(t sim.ActionType) string {
	switch t {
	case sim.ActionTypeSpoke, sim.ActionTypeLeftNote, sim.ActionTypeReadNote:
		return kindTalk
	case sim.ActionTypePaid, sim.ActionTypeDelivered, sim.ActionTypeSettled, sim.ActionTypeRefunded,
		sim.ActionTypeOffered, sim.ActionTypeDeclined, sim.ActionTypeCountered, sim.ActionTypeCollected,
		sim.ActionTypeOrderLapsed, sim.ActionTypeBookingLapsed:
		return kindDeals
	case sim.ActionTypeProduced:
		return kindMade
	case sim.ActionTypeGathered, sim.ActionTypeConsumed, sim.ActionTypeFarmToolsWorn, sim.ActionTypePlacedWard:
		return kindGoods
	case sim.ActionTypeHired, sim.ActionTypeLabored, sim.ActionTypeSolicitedWork, sim.ActionTypeOfferedWork,
		sim.ActionTypeRepairing, sim.ActionTypeLaborUnpaid, sim.ActionTypeLaborLapsed:
		return kindWork
	case sim.ActionTypeWalked, sim.ActionTypeDeparted, sim.ActionTypeSummoned, sim.ActionTypeTookBreak,
		sim.ActionTypeStayedOpen, sim.ActionTypeClosedEarly, sim.ActionTypePCSlept, sim.ActionTypePCWoke,
		sim.ActionTypePCRoomChanged:
		return kindMoves
	case sim.ActionTypeBroughtCase, sim.ActionTypeRuled:
		return kindCourt
	}
	return kindOther
}

// recordLine is one line of a record: its kind, when it was, and what was.
type recordLine struct {
	kind, when, what string
	// ruling is the case of a court's ruling. Each person whom it concerns has a row with
	// all of its words; the record of the whole village shows the first that he looks for.
	ruling string
}

func (l recordLine) text() string { return l.when + " — " + l.what }

// recordFilter is what he asked to see of a record.
type recordFilter struct {
	about string   // as he wrote it; "" for every line
	words []string // the words of about that a line must have, each in its root form
	kinds []string // the kinds shown
}

// newRecordFilter reads the two arguments. The error is the answer to him.
func newRecordFilter(about string, kinds []string, goods map[sim.ItemKind]*sim.ItemKindDef) (recordFilter, error) {
	f := recordFilter{about: strings.TrimSpace(about)}
	f.words = searchWords(f.about)
	f.words = goodWords(f.words, goods)
	if f.about != "" && len(f.words) == 0 {
		return f, fmt.Errorf("[refused] %q names nothing to look for. Give a good, a name or another word", f.about)
	}
	for _, k := range kinds {
		k = strings.ToLower(strings.TrimSpace(k))
		if !slices.Contains(lineKinds, k) {
			return f, fmt.Errorf("[refused] There is no kind %q. The kinds are %s", k, strings.Join(lineKinds, ", "))
		}
		f.kinds = append(f.kinds, k)
	}
	if len(f.kinds) == 0 {
		for _, k := range lineKinds {
			if k != kindTalk {
				f.kinds = append(f.kinds, k)
			}
		}
	}
	return f, nil
}

// goodWords is the words to look for when words are one of the names of a good. The record
// has more than one for it: "2 sacks of salt", and in the engine's own words "1 salt". So
// under any of them, in any order, he gets the lines with the one that is in all: the bare
// good. Anything else comes back as it is.
func goodWords(words []string, goods map[sim.ItemKind]*sim.ItemKindDef) []string {
	sorted := func(w []string) []string { return slices.Sorted(slices.Values(w)) }
	asked, best := sorted(words), words
	for _, def := range goods {
		if def == nil {
			continue
		}
		bare := searchWords(def.DisplayLabel)
		for _, label := range []string{def.DisplayLabelSingular, def.DisplayLabelPlural} {
			// Fewer words, and all of them his: a map has no fixed order, so of two goods
			// with one name the same one must win every time.
			if len(bare) > 0 && len(bare) < len(best) && slices.Equal(asked, sorted(searchWords(label))) &&
				!slices.ContainsFunc(bare, func(w string) bool { return !slices.Contains(words, w) }) {
				best = bare
			}
		}
	}
	return best
}

// searchWords is the words of a text without the small ones.
func searchWords(text string) []string {
	return slices.DeleteFunc(rootWords(text), func(w string) bool { return w == "" || slices.Contains(smallWords, w) })
}

// smallWords do not tell one line from another ("a sack of salt").
var smallWords = []string{"a", "an", "the", "of", "and", "or", "some", "any", "in", "for", "to"}

// rootWords is the words of a text, small and in the singular, so that "berries" finds
// "1 berry". Whole words only: "ale" must not find "tale". A word with a hyphen is there
// whole and in its parts, so "grey coat" finds a grey-brown coat.
//
// Not so the trade of a traveler, which is named after his good ("the salt-peddler",
// visitorMerchantLabel): there the good is left out, or a search for salt would find every
// meal that he bought. "peddler" and "salt-peddler" find him.
func rootWords(text string) []string {
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’' && r != '-'
	}) {
		w = strings.Trim(w, "-")
		parts := strings.Split(w, "-")
		if len(parts) == 1 {
			words = append(words, w)
			continue
		}
		if last := strings.TrimRight(parts[len(parts)-1], "'’s"); last == "peddler" || last == "buyer" {
			parts = parts[len(parts)-1:]
		}
		words = append(append(words, w), parts...)
	}
	for i, w := range words {
		w = strings.ReplaceAll(w, "’", "'")
		words[i] = singular(strings.Trim(strings.TrimSuffix(w, "'s"), "'"))
	}
	return words
}

// singular brings the singular and the plural of a word to one form. The form need not be a
// word ("knives" and "knife" are both "knif"): it is only ever compared with another one.
func singular(w string) string {
	if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
		w = w[:len(w)-1]
	}
	if len(w) < 3 {
		return w
	}
	stem := w[:len(w)-2]
	switch w[len(w)-2:] {
	case "ie": // berries, berry
		return stem + "y"
	case "ve", "fe": // loaves, loaf; knives, knife
		return stem + "f"
	case "oe": // potatoes, potato
		return stem + "o"
	case "xe": // axes, axe
		return stem + "x"
	}
	for _, end := range []string{"sse", "che", "she"} { // glasses, glass; witches, witch
		if strings.HasSuffix(w, end) {
			return w[:len(w)-1]
		}
	}
	return w
}

// names reports whether the text has every word that he looks for.
func (f recordFilter) names(text string) bool {
	if len(f.words) == 0 {
		return true
	}
	has := rootWords(text)
	for _, w := range f.words {
		if !slices.Contains(has, w) {
			return false
		}
	}
	return true
}

// apply picks the lines that he asked for. note says what is shown and what is left out, by
// kind. With about it counts only the lines that name it: how much talk there is about salt
// is what he needs to know, not how much talk there is.
func (f recordFilter) apply(lines []recordLine) (shown []string, note string) {
	count := map[string]int{}
	ruled := map[string]bool{}
	for _, l := range lines {
		// Not in l.when: "may" is not every line of May.
		if !f.names(l.what) || ruled[l.ruling] {
			continue
		}
		if l.ruling != "" {
			ruled[l.ruling] = true
		}
		count[l.kind]++
		if slices.Contains(f.kinds, l.kind) {
			shown = append(shown, l.text())
		}
	}
	var here, left []string
	for _, k := range lineKinds {
		switch {
		case count[k] == 0 && (k != kindTalk || slices.Contains(f.kinds, k)):
			// Talk that is left out is always named, also when there is none: he must know
			// that the answer is without it.
		case slices.Contains(f.kinds, k):
			here = append(here, fmt.Sprintf("%s %d", k, count[k]))
		default:
			left = append(left, fmt.Sprintf("%s %d", k, count[k]))
		}
	}
	naming, names := "", ""
	if f.about != "" {
		naming, names = fmt.Sprintf(" that name %q", f.about), fmt.Sprintf(" names %q", f.about)
	}
	if len(here) > 0 {
		note = fmt.Sprintf("Lines%s, by kind, in all parts: %s.", naming, strings.Join(here, ", "))
	} else {
		note = "There is no line of the kinds you asked for."
		if names != "" {
			note = fmt.Sprintf("No line of the kinds you asked for%s.", names)
		}
	}
	if len(left) > 0 {
		note += fmt.Sprintf(" Left out%s: %s. Ask for them with `kinds`", naming, strings.Join(left, ", "))
		if f.about == "" {
			note += ", and with `about` for only the lines that name a word"
		}
		note += "."
	}
	return shown, "(" + note + ")\n"
}

// searchRecord answers search_record: the lines of the whole village that name something.
func (s *session) searchRecord(ctx context.Context, about string, kinds []string, from, to string, part int) string {
	if strings.TrimSpace(about) == "" {
		return "[refused] Say with `about` what to look for: a good, a name or another word."
	}
	filter, err := newRecordFilter(about, kinds, s.info.ItemKinds)
	if err != nil {
		return err.Error() + "."
	}
	loc := s.location()
	start, end, err := recordWindow(from, to, s.r.time(), loc, defaultSearchDays, maxSearchDays)
	if err != nil {
		return "[refused] " + err.Error()
	}
	header := fmt.Sprintf("Every line in the village that names %q", filter.about)
	events, err := s.r.records.LoadVillageRecord(ctx, start, end, maxVillageRows+1)
	if err != nil {
		log.Printf("court: %s: search_record: %v", s.info.Case.ID, err)
		return recordUnreadable
	}
	events, notes := capped(events, maxVillageRows, loc)
	return recordAnswer(header, spanWords(start, end, loc), notes, renderRecord(events, loc, s.info.ItemKinds), filter, part, "")
}

// capped takes off the rows past limit. note, a line for the top of the answer, says where
// the reading stopped: nothing after it was looked at, so a line that is not there proves
// nothing.
func capped(events []sim.SimDayEvent, limit int, loc *time.Location) (_ []sim.SimDayEvent, note string) {
	if len(events) <= limit {
		return events, ""
	}
	events = events[:limit]
	return events, fmt.Sprintf("(These days hold too much for one answer. It goes no further than %s, and nothing after that was looked at. Ask again from that day on, or for fewer days.)\n",
		events[limit-1].At.In(loc).Format("Jan 2, 3:04 PM"))
}

// recordAnswer is the part of a record that he asked for, with what stands around it: the
// heading, notes (whole lines, or ""), the count by kind, and after at the end.
func recordAnswer(header, span, notes string, lines []recordLine, filter recordFilter, part int, after string) string {
	if len(lines) == 0 {
		return strings.TrimSuffix(fmt.Sprintf("%s, %s: nothing is recorded.\n%s", header, span, notes), "\n") + after
	}
	shown, count := filter.apply(lines)
	notes += count
	if len(shown) == 0 {
		return strings.TrimSuffix(fmt.Sprintf("%s, %s:\n%s", header, span, notes), "\n") + after
	}
	parts := recordParts(shown)
	part = max(part, 1)
	if part > len(parts) {
		return fmt.Sprintf("[refused] %s, %s, has %d part(s) with what you asked for; there is no part %d.\n%s", header, span, len(parts), part, strings.TrimSuffix(notes, "\n"))
	}
	more := ""
	if len(parts) > 1 {
		span += fmt.Sprintf(", part %d of %d", part, len(parts))
	}
	if part < len(parts) {
		more = fmt.Sprintf("\n(It goes on. `about`, `kinds` or fewer days give you only what the matter needs. Read on with part %d.)", part+1)
	}
	return fmt.Sprintf("%s, %s:\n%s%s%s%s", header, span, notes, strings.Join(parts[part-1], "\n"), more, after)
}

func spanWords(start, end time.Time, loc *time.Location) string {
	return fmt.Sprintf("%s to %s", start.In(loc).Format("Jan 2"), end.Add(-time.Nanosecond).In(loc).Format("Jan 2"))
}
