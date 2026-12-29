package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// recall.go — production recall observation tool, ZBBS-WORK-321 (port of v1's
// recall verb, engine/agent_tick.go).
//
// recall is the memory-grounded "try to remember" verb: it semantic-searches
// the acting NPC's OWN llm-memory namespace (notes, dreams, impressions) and
// returns the top hits as a tool-result text block the model reads on its next
// harness iteration. It is an OBSERVATION (ClassObservation) — it never ends
// the tick and never mutates the world; the only side effect is a read against
// llm-memory-api.
//
// Namespace scoping: recall searches in.LLMMemoryAgent (the acting actor's own
// namespace, resolved by the harness from the tick snapshot), never "*". An
// NPC can only remember its own memory.
//
// Failure handling mirrors v1's resolveRecall: every failure mode (empty
// query, no namespace, search error, no hits) returns an in-character text
// string as the tool RESULT, not a handler error — so the model reads a
// graceful "the memory wouldn't come" rather than a "[error: handler_failed]"
// label. The only error return is an args-type mismatch, which is a
// registration bug, not a runtime condition.

const (
	// recallResultLimit caps how many note-grouped hits recall returns.
	// v1 parity (engine/agent_tick.go).
	recallResultLimit = 5
	// recallQueryMaxChars caps the query length before search. v1 parity.
	// Truncation is by rune (v1 byte-sliced, which could split a UTF-8
	// rune); the cap is a cost guard, so trimming a few extra runes is fine.
	recallQueryMaxChars = 500
)

// recall in-character result strings — ported from v1 resolveRecall /
// formatRecallHits so the model sees the same prose it learned around.
const (
	recallNoQueryText  = "You tried to remember something but couldn't form the question."
	recallFailedText   = "You tried to recall but the memory wouldn't come."
	recallNoMemoryText = "Nothing comes to mind."
)

// RecallArgs is the decoded shape of the recall tool's single argument.
type RecallArgs struct {
	Query string `json:"query"`
}

// recallSchema is the JSON Schema bytes shipped to the LLM provider. Single
// required string `query`. Description ported verbatim from v1.
var recallSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "query": {
            "type": "string",
            "minLength": 1,
            "description": "What you're trying to remember."
        }
    },
    "required": ["query"],
    "additionalProperties": false
}`)

// recallDescription is the tool description advertised to the model. Framed as
// the counterpart to memorize (memapi read side of memorize's write) and told it
// won't invent unstored details, to curb models firing recall speculatively when
// they've stored nothing relevant. Since LLM-1409 it also names what the engine
// answers from first: his own dealings and the people and places he knows.
const recallDescription = "Try to remember something — the counterpart to memorize. It brings up what you know of your own dealings and the people and places you know, plus what you've stored, your dreams and impressions, for anything relevant; it won't invent what you've never learned."

// recallKnownHeader opens the block of engine facts (LLM-1409), set before the
// "You remember:" notes.
const recallKnownHeader = "You know:\n"

// recallJobWords are the words that call up the actor's own dealings (LLM-1409):
// job, work, hire, promise, owe, wage, pay, and their forms. Whole words only, so
// "workshop" or "a promising remedy" call up nothing. The struct{} values are Go's
// idiom for a set: the map is used only for its keys.
var recallJobWords = map[string]struct{}{
	"job": {}, "jobs": {},
	"work": {}, "works": {}, "worked": {}, "working": {}, "worker": {}, "workers": {}, "workplace": {},
	"hire": {}, "hires": {}, "hired": {}, "hiring": {},
	"promise": {}, "promises": {}, "promised": {},
	"owe": {}, "owes": {}, "owed": {}, "owing": {},
	"wage": {}, "wages": {},
	"pay": {}, "pays": {}, "paid": {}, "paying": {}, "payment": {},
	"employ": {}, "employed": {}, "employer": {},
}

// normalizeRecallText folds a query or a name to the form the matcher compares:
// lower case, possessive "'s" dropped ("Hannah's Inn" -> "hannah inn"), every
// other non-letter, non-digit run collapsed to one space, and padded with a space
// at each end so a name can be found as whole words with strings.Contains.
func normalizeRecallText(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "’", "'"))
	var b strings.Builder
	b.WriteByte(' ')
	lastSpace := true
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '\'' {
			// "'s" at the end of a word is a possessive: drop both runes. Any
			// other apostrophe ("Travelers' Rest", "don't") is dropped alone.
			if i+1 < len(runes) && runes[i+1] == 's' && (i+2 == len(runes) || !isRecallWordRune(runes[i+2])) {
				i++
			}
			continue
		}
		if isRecallWordRune(r) {
			b.WriteRune(r)
			lastSpace = false
			continue
		}
		// Collapse a run of separators into one space.
		if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	if !lastSpace {
		b.WriteByte(' ')
	}
	return b.String()
}

func isRecallWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// normalizeRecallName is normalizeRecallText for a name, with a leading article
// dropped so "the Apothecary" matches a query that says only "apothecary".
// Returns " name " padded, or "" for a name with no words.
func normalizeRecallName(name string) string {
	n := normalizeRecallText(name)
	for _, art := range []string{" the ", " a ", " an "} {
		if strings.HasPrefix(n, art) && len(n) > len(art) {
			n = " " + strings.TrimPrefix(n, art)
			break
		}
	}
	if strings.TrimSpace(n) == "" {
		return ""
	}
	return n
}

// recallHasJobWord reports whether any word of the normalized query is a job word.
func recallHasJobWord(q string) bool {
	for _, tok := range strings.Fields(q) {
		if _, ok := recallJobWords[tok]; ok {
			return true
		}
	}
	return false
}

// matchRecallFacts picks the facts the query calls up, in a fixed order: his own
// dealings, then people, places and the goods he bought. Each fact is one line, so two places with
// the same label and the same text still read as two lines. Matching is
// deterministic (LLM-1409, no semantic search over facts):
//   - a person or place matches when its whole name appears in the query as whole
//     words (case- and article-insensitive);
//   - an acquaintance also matches by first name alone, when no other
//     acquaintance shares that first name, and only on a word that is not part of
//     a full name or a village place name in the query (the "Hannah" in "Hannah
//     Boggs" or "Hannah's Inn" is not another Hannah);
//   - a good he bought matches by any of its names ("salt", "sack of salt"), on
//     words that are not part of a person's or a place's name;
//   - a dealing matches on a job word, when the other party is matched (full or
//     first name), or when the query names the workplace in full. A place never
//     matches through a person's first name.
//
// A query that names nothing he knows returns nil, and recall answers as before.
func matchRecallFacts(f perception.RecallFacts, query string) []string {
	q := normalizeRecallText(query)
	words := strings.Fields(q)
	// covered marks the query words that are part of a full name or a place name;
	// the first-name pass looks only at the rest.
	covered := make([]bool, len(words))
	// fullNamed reports whether name occurs in the query as whole words, and marks
	// every occurrence covered.
	fullNamed := func(name string) bool {
		nw := strings.Fields(normalizeRecallName(name))
		if len(nw) == 0 {
			return false
		}
		found := false
		for i := 0; i+len(nw) <= len(words); i++ {
			if recallWordsEqual(words[i:i+len(nw)], nw) {
				// "John Ellis of Salem" does not name John Ellis (LLM-1544). His words are
				// covered all the same, or "John" alone would then find him.
				if !f.Elsewhere(words, i+len(nw)) {
					found = true
				}
				for j := i; j < i+len(nw); j++ {
					covered[j] = true
				}
			}
		}
		return found
	}

	// Pass 1: full names of people, then every place name in the village (to mark
	// their words), then known people by a unique first name on the words left.
	matched := map[string]bool{}
	firstCount := map[string]int{}
	for _, p := range f.People {
		if fullNamed(p.Name) {
			matched[p.Name] = true
		}
		if p.Known {
			if toks := strings.Fields(normalizeRecallText(p.Name)); len(toks) > 1 {
				firstCount[toks[0]]++
			}
		}
	}
	for _, n := range f.PlaceNames {
		fullNamed(n)
	}
	free := map[string]bool{}
	for i, w := range words {
		if !covered[i] {
			free[w] = true
		}
	}
	for _, p := range f.People {
		if !p.Known || matched[p.Name] {
			continue
		}
		toks := strings.Fields(normalizeRecallText(p.Name))
		if len(toks) > 1 && firstCount[toks[0]] == 1 && free[toks[0]] {
			matched[p.Name] = true
		}
	}
	placeNamed := func(names []string) bool {
		for _, n := range names {
			if fullNamed(n) {
				return true
			}
		}
		return false
	}

	var out []string
	jobWord := recallHasJobWord(q)
	for _, d := range f.Dealings {
		if jobWord || matched[d.Person] || fullNamed(d.Person) || placeNamed(d.Places) {
			out = append(out, d.Text)
		}
	}
	for _, p := range f.People {
		if matched[p.Name] && p.Text != "" {
			out = append(out, p.Text)
		}
	}
	for _, pl := range f.Places {
		if placeNamed(pl.Places) {
			out = append(out, pl.Text)
		}
	}
	for _, p := range matchPurchases(f, query) {
		out = append(out, fmt.Sprintf("%s: you bought %s %s.", upperFirstRune(p.Good), p.Pronoun, p.Of))
	}
	return out
}

// purchaseNamed reports whether one of the good's names occurs in words as whole
// words, none of them covered (part of a person's or a place's name).
func purchaseNamed(p perception.RecallPurchase, words []string, covered []bool) bool {
	for _, name := range p.Names {
		nw := strings.Fields(normalizeRecallName(name))
		if len(nw) == 0 {
			continue
		}
		for i := 0; i+len(nw) <= len(words); i++ {
			if recallWordsEqual(words[i:i+len(nw)], nw) && !slices.Contains(covered[i:i+len(nw)], true) {
				return true
			}
		}
	}
	return false
}

// matchPurchases picks the bought goods that text names, for a recall query and for a
// note saved with memorize (LLM-1462). The words of a person's or a place's name are
// set aside first, so "Salt Road" calls up no salt.
func matchPurchases(f perception.RecallFacts, text string) []perception.RecallPurchase {
	if len(f.Purchases) == 0 {
		return nil
	}
	words := strings.Fields(normalizeRecallText(text))
	covered := make([]bool, len(words))
	cover := func(name string) {
		nw := strings.Fields(normalizeRecallName(name))
		if len(nw) == 0 {
			return
		}
		for i := 0; i+len(nw) <= len(words); i++ {
			if recallWordsEqual(words[i:i+len(nw)], nw) {
				for j := i; j < i+len(nw); j++ {
					covered[j] = true
				}
			}
		}
	}
	for _, p := range f.People {
		cover(p.Name)
	}
	for _, n := range f.PlaceNames {
		cover(n)
	}
	var out []perception.RecallPurchase
	for _, p := range f.Purchases {
		if purchaseNamed(p, words, covered) {
			out = append(out, p)
		}
	}
	return out
}

// upperFirstRune capitalizes a sentence-initial phrase.
func upperFirstRune(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// recallWordsEqual reports whether two word slices are the same, word for word.
func recallWordsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// formatRecallKnown renders the matched facts as the "You know:" block, one fact
// per line. "" when nothing matched.
func formatRecallKnown(known []string) string {
	if len(known) == 0 {
		return ""
	}
	return recallKnownHeader + strings.Join(known, "\n")
}

// formatRecallResult puts the "You know:" block before the notes. With no fact
// matched it is exactly formatRecallHits, so a query that names nothing he knows
// reads as it did before LLM-1409. With facts and no note hits, the facts stand
// alone rather than closing on "Nothing comes to mind."
func formatRecallResult(known []string, notes []villageHits, now time.Time) string {
	var blocks []string
	if block := formatRecallKnown(known); block != "" {
		blocks = append(blocks, block)
	}
	for _, n := range notes {
		blocks = append(blocks, formatRecallHits(n.village, n.hits, now))
		for _, name := range n.others {
			// Behind the notes: it is the last that he reads before he speaks.
			blocks = append(blocks, fmt.Sprintf("That was %s of %s. The %s who is with you now is your neighbor, and had no part in it.", name, n.village, name))
		}
	}
	if len(blocks) == 0 {
		return recallNoMemoryText
	}
	return strings.Join(blocks, "\n\n")
}

// DecodeRecallArgs parses the raw tool-call arguments into a RecallArgs.
// Rejects non-object payloads, unknown fields, and trailing data — same
// pattern as DecodeTakeBreakArgs. An empty/whitespace query is NOT rejected
// here: the handler turns it into the in-character recallNoQueryText result,
// matching v1 (resolveRecall returns prose, not an error, for an empty query).
func DecodeRecallArgs(raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, modelSafef("recall: arguments must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var args RecallArgs
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("recall: malformed arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, modelSafef("recall: trailing data after JSON object")
		}
		return nil, fmt.Errorf("recall: malformed trailing data: %w", err)
	}
	return args, nil
}

// formatRecallHits renders the search hits as the tool-result text block.
// v2-simplified vs v1: recall searches a SINGLE namespace (the actor's own),
// so v1's per-hit "[namespace display name]" label (which required a
// slug→name cache refreshed every tick) is dropped — every hit is from the
// actor's own memory. Empty hits → recallNoMemoryText.
//
// The per-hit label is the note's Heading, not its SourceFile (LLM-356): a
// memorize slug is a path like "anne-walker/memory/2026-07-10-blacksmiths-name"
// — a raw identifier dropped into a scene — whereas the heading is the
// human-phrased topic ("## The blacksmith's name"). Fall back to SourceFile
// only when a hit carries no heading (raw ingest / pre-memorize note).
//
// A hit with a known CreatedAt is framed with its age (LLM-390): "From two
// days ago — <heading>:". Without it, a two-day-old "Day's end reflections"
// reads as if it happened tonight, so stale intentions ("offered to help
// Josiah tomorrow") pass for current ones. The age wraps the hit rather than
// being spliced into the heading — the heading is the NPC's own authored
// topic name, not a generic label. Zero CreatedAt or zero now (older API,
// raw ingest, hand-built test input) keeps the bare "— <heading> —" form.
//
// village is the other village that they are from, or "". The text of a note often does not
// say it (LLM-1548), so the line above them does.
func formatRecallHits(village string, hits []llm.MemoryHit, now time.Time) string {
	if len(hits) == 0 {
		return recallNoMemoryText
	}
	var b strings.Builder
	if village == "" {
		b.WriteString("You remember:\n\n")
	} else {
		fmt.Fprintf(&b, "You remember of %s:\n\n", village)
	}
	for _, h := range hits {
		label := strings.TrimSpace(strings.TrimLeft(h.Heading, "#"))
		text := h.ChunkText
		if label != "" {
			// The heading is the label; drop it from the body so it isn't shown
			// twice (a memorize chunk_text leads with its own "## topic" line).
			text = dropLeadingHeadingLine(text)
		} else {
			label = h.SourceFile
		}
		// A CreatedAt after now (API/clock skew, bad data) would render as
		// AgoPhrase's "just now" — the negative-delta clamp is right for the
		// conversation stamps it was built for, but a memory framed "From
		// just now" makes bad data look current. Unknown-age (bare form) is
		// the honest render for a future timestamp (code_review, LLM-390).
		if h.CreatedAt.After(now) {
			fmt.Fprintf(&b, "— %s —\n%s\n\n", label, strings.TrimSpace(text))
			continue
		}
		if ago := perception.AgoPhrase(h.CreatedAt, now); ago != "" {
			fmt.Fprintf(&b, "From %s — %s:\n%s\n\n", ago, label, strings.TrimSpace(text))
		} else {
			fmt.Fprintf(&b, "— %s —\n%s\n\n", label, strings.TrimSpace(text))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// dropLeadingHeadingLine removes a leading markdown heading line (## …) and any
// blank line right after it, so recall doesn't print the topic both as the hit
// label and again atop the body.
func dropLeadingHeadingLine(text string) string {
	trimmed := strings.TrimLeft(text, " \t\n")
	if !strings.HasPrefix(trimmed, "#") {
		return text
	}
	nl := strings.IndexByte(trimmed, '\n')
	if nl < 0 {
		return ""
	}
	return strings.TrimLeft(trimmed[nl+1:], "\n")
}

// makeRecallHandler builds the recall ObservationFn closed over searcher. It
// runs OFF the world goroutine (worker pool); searcher.SearchMemory honors
// ctx. See the file-level doc for the in-character failure-handling contract.
func makeRecallHandler(searcher llm.MemorySearcher) ObservationFn {
	return func(ctx context.Context, in HandlerInput) (string, error) {
		args, ok := in.Args.(RecallArgs)
		if !ok {
			// Registration bug (decode produced the wrong type) — surface
			// as a handler error, not in-character prose.
			return "", fmt.Errorf("recall: handler received unexpected args type %T", in.Args)
		}
		query := strings.TrimSpace(args.Query)
		if query == "" {
			return recallNoQueryText, nil
		}
		if utf8.RuneCountInString(query) > recallQueryMaxChars {
			query = string([]rune(query)[:recallQueryMaxChars])
		}
		// What he has learned answers first (LLM-1409). Pure matching over facts the
		// harness built from this tick's snapshot; no I/O. These are the actor's own
		// engine facts, not notes, so they answer even with no memory partition.
		known := append(matchVisitFacts(in, query), matchRecallFacts(in.RecallFacts, in.RecallFacts.Names.SaidText(query))...)
		namespace := strings.TrimSpace(in.LLMMemoryAgent)
		if namespace == "" || !in.MemoryHasPartition {
			// No memory partition (decorative / PC, or a shared-VA actor whose
			// name won't slugify). Guarding on MemoryHasPartition — not just a
			// non-empty namespace — is a PRIVACY control: a partition-less shared-VA
			// actor has an empty MemorySlugPrefix, so an unguarded search of its
			// pooled namespace (salem-vendor) would leak the OTHER NPCs' private
			// memories into this actor's transcript. The tool gate offers recall to a
			// partition-less NPC (LLM-1409) and never to a PC or decorative, but gates
			// are advertising-only, so this guard is the real control on the notes
			// search (matches memorize).
			//
			// LLM-1409: the facts still answer (they are his own, from the engine);
			// only the notes search is refused. Nothing matched -> the failure line.
			log.Printf("handlers: recall for actor %q: no memory partition (ns %q, hasPartition %v)", in.ActorID, namespace, in.MemoryHasPartition)
			if block := formatRecallKnown(known); block != "" {
				return block, nil
			}
			return recallFailedText, nil
		}
		notes, err := recallNotes(ctx, searcher, in, namespace, query)
		if err != nil {
			// Detailed error to the log; in-character string to the model
			// (don't leak API/transport detail into the LLM transcript). The facts
			// came from the engine, not the search, so they still stand.
			log.Printf("handlers: recall for actor %q (ns %q): search: %v", in.ActorID, namespace, err)
			if block := formatRecallKnown(known); block != "" {
				return block + "\n\n" + recallFailedText, nil
			}
			return recallFailedText, nil
		}
		// time.Now() rather than a snapshot clock: recall runs live during the
		// tick, and a memory's age against the actual present is exactly the
		// point. formatRecallHits stays pure for tests.
		return formatRecallResult(known, notes, time.Now()), nil
	}
}
