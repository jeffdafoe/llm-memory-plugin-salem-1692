package sim

// text.go — the engine's one way to shorten model-facing free text (LLM-405).
//
// A bare prefix cut is a behavioral defect, not a cosmetic one: text that stops
// mid-clause reads as an UNFINISHED sentence, and a model handed an unfinished
// sentence does the socially obvious thing — it treats the dangling clause as
// something owed an answer. That is the LLM-396 Inn loop (a clipped utterance
// minted a fresh "you were about to say —?" every turn and the huddle could
// never terminate), and it is the same lie a clipped payment note or a clipped
// gift note tells more quietly.
//
// LLM-396 and LLM-400 removed the bare cuts on the two RENDER paths. The write
// paths kept theirs: NewSalientFact and what is now cleanPayMessage both rune-sliced and
// returned the prefix, so the text an NPC would later read back out of memory was
// cut with nothing to say so. These live here now so the package has exactly one
// truncation idiom — the marking one — and the bare-prefix class cannot be
// reintroduced by copying the helper next door.

import (
	"strings"
	"unicode/utf8"
)

// ElisionMarker terminates any free-text payload the engine had to shorten. It is
// the sole signal to a reading NPC that it is NOT seeing the whole line.
//
// Exported because the render path caps by BYTES (perception.capBytes, bounded by
// the prompt budget) while the write paths cap by RUNES (bounded by what a JSONB
// row should hold) — two different budgets that must nonetheless mark a cut the
// same way, or "is this text whole?" stops having one answer. perception aliases
// this rather than declaring its own.
const ElisionMarker = "…"

// capRunesMarked shortens s to at most maxRunes runes INCLUDING the marker, so a
// caller sizing a field to maxRunes still gets something that fits. It appends
// ElisionMarker whenever it cuts.
//
// The marker is inside the budget rather than added on top of it deliberately:
// every caller here is capping against a storage bound (a JSONB relationship row,
// a ledger column), and a helper that quietly returns maxRunes+1 runes would push
// the overflow onto whoever trusted the number.
func capRunesMarked(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	// Measured, not assumed. The marker is one rune today (U+2026), and the
	// whole marker-inside-the-budget contract quietly breaks if that changes
	// under a hardcoded 1 — the helper would start returning maxRunes+n.
	markerRunes := utf8.RuneCountInString(ElisionMarker)
	if maxRunes <= markerRunes {
		// No room for any of the text — say "there was more" and nothing else,
		// which is still truer than a one-rune prefix.
		return ElisionMarker
	}
	return string([]rune(s)[:maxRunes-markerRunes]) + ElisionMarker
}

// SanitizeText neutralizes untrusted free text for inclusion in a prompt and
// caps its length. Control characters — crucially newlines, Unicode's own line
// breaks too — are collapsed to spaces so the text cannot inject a fake prompt
// section or otherwise break the prompt's structure. This is structural
// escaping, not semantic injection defense: it cannot stop a payload that reads
// like an instruction, only one that forges prompt *layout*. The returned bool
// reports whether the text was truncated by maxBytes (CapBytes; maxBytes <= 0
// means no cap).
//
// It lives here and not in perception so a write path can store text already
// in the form the prompt shows (the operator's news, LLM-1398): one
// implementation, so the two can never clean or cut the same text differently.
// perception.sanitizeText calls it.
func SanitizeText(s string, maxBytes int) (string, bool) {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		// Replace C0 controls (incl. \n \r \t) and DEL with a space — those
		// are what could forge prompt layout. U+FFFD is left intact: ranging
		// over invalid UTF-8 already yields it (so the rebuilt string is
		// valid UTF-8 regardless), and a legitimate U+FFFD in trusted input
		// is indistinguishable from a decode-error one — stripping it would
		// be data loss with no structural benefit.
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		// The line breaks outside of ASCII: next line, line separator, paragraph
		// separator (LLM-1450).
		if r == 0x85 || r == 0x2028 || r == 0x2029 {
			r = ' '
		}
		if r == ' ' {
			if prevSpace {
				continue
			}
			prevSpace = true
		} else {
			prevSpace = false
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	return CapBytes(cleaned, maxBytes)
}

// QuoteWords puts what a person said or wrote between quote marks, on one line, so a
// prompt can hold it next to what the engine knows (LLM-1450). A double quote mark inside
// becomes a single one: the words cannot end the quote and go on in the engine's voice,
// and the reader does not get the backslashes of %q. "" when there are no words.
func QuoteWords(s string) string {
	words := plainWords(s)
	if words == "" {
		return ""
	}
	return `"` + words + `"`
}

// plainWords is s on one line and without double quote marks: the inside of a quote.
func plainWords(s string) string {
	clean, _ := SanitizeText(s, 0)
	return strings.NewReplacer(`"`, "'", "“", "'", "”", "'", "„", "'", "‟", "'", "＂", "'").Replace(clean)
}

// CapBytes truncates s to at most maxBytes bytes on a rune boundary,
// appending ElisionMarker when it truncates. maxBytes <= 0 means no
// cap. The returned bool reports whether truncation happened.
//
// The byte cap is hard: when maxBytes is smaller than the marker itself,
// CapBytes returns an empty string rather than emit a marker that would
// exceed the cap (and rather than a raw byte slice that could split a
// rune). Such a tiny cap is a misconfiguration — perception's RenderConfig
// defaults are far larger — but CapBytes still honors the contract.
func CapBytes(s string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s, false
	}
	const marker = ElisionMarker
	if maxBytes < len(marker) {
		return "", true
	}
	budget := maxBytes - len(marker)
	// Largest rune-start index <= budget; s[:n] is then whole runes only.
	n := 0
	for i := range s {
		if i > budget {
			break
		}
		n = i
	}
	return s[:n] + marker, true
}
