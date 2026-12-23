package court

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

// size.go — LLM-1502, how much text one message of a session may hold. memory-api refuses
// a message or a tool answer over 65,536 UTF-16 units (chat.MaxMessageChars there), and a
// refused call ends the session: the court did not sit on 2026-12-23, because one day of
// the constable's record was longer than that.

const (
	// maxMessageUnits bounds every message he is sent, a little under memory-api's limit.
	maxMessageUnits = 65000
	// maxPartUnits bounds the record lines of one read_record answer, and the rulings of one
	// earlier_rulings answer. The rest of maxMessageUnits is room for what goes with them:
	// the heading, the open orders, and what the clerk adds (session.tell).
	maxPartUnits = 48000
	// cutNote ends a text that clip has shortened.
	cutNote = "\n[The rest is cut off here: the text is too long.]"
)

// units is the length of s as memory-api counts it, in UTF-16 units: 1 for most
// characters, 2 for an emoji. len(s) would count bytes, and a dash is 3 of those.
func units(s string) int {
	n := 0
	for _, r := range s {
		n += runeUnits(r)
	}
	return n
}

func runeUnits(r rune) int {
	if n := utf16.RuneLen(r); n > 0 {
		return n
	}
	return 1 // not a valid character; it is sent as U+FFFD, which is one unit
}

// clip shortens s to at most limit units, cutNote included.
func clip(s string, limit int) string {
	if units(s) <= limit {
		return s
	}
	room := limit - units(cutNote)
	if room <= 0 {
		return ""
	}
	for i, r := range s {
		room -= runeUnits(r)
		if room < 0 {
			return s[:i] + cutNote
		}
	}
	return s
}

// addText puts the clerk's text after content, within maxMessageUnits. When both do not
// fit, content is shortened, because the clerk's text says what he has to do next.
func addText(content, text string) string {
	const gap = "\n\n"
	text = clip(text, maxMessageUnits-len(gap))
	return clip(content, maxMessageUnits-len(gap)-units(text)) + gap + text
}

// recordParts splits the lines of a record into the parts he reads one at a time: at most
// maxRecordLines lines and maxPartUnits units each, cut only between lines. The parts of
// the same record are the same on every read, and lines that are written in the meantime
// come after the ones he has read. A line too long for a part is shortened, so that what
// follows the lines (how to read on, the open orders) is never cut off.
func recordParts(lines []string) [][]string {
	var parts [][]string
	start, size := 0, 0
	for i := range lines {
		lines[i] = clip(lines[i], maxPartUnits-1)
		n := units(lines[i]) + 1 // its line break
		if i > start && (i-start == maxRecordLines || size+n > maxPartUnits) {
			parts = append(parts, lines[start:i])
			start, size = i, 0
		}
		size += n
	}
	if start < len(lines) {
		parts = append(parts, lines[start:])
	}
	return parts
}

// latestThatFit joins the last of these texts, oldest first, that fit in maxPartUnits, and
// says how many are left out. The latest one is always there.
func latestThatFit(texts []string) string {
	first, size := len(texts), 0
	for first > 0 {
		n := units(texts[first-1]) + 1
		if first < len(texts) && size+n > maxPartUnits {
			break
		}
		size += n
		first--
	}
	kept := strings.Join(texts[first:], "\n")
	if first == 0 {
		return kept
	}
	return fmt.Sprintf("(These are the latest %d. %d from before them are left out.)\n%s", len(texts)-first, first, kept)
}
