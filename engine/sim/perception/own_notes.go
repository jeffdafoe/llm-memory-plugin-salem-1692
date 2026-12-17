package perception

import (
	"fmt"
	"strings"
	"time"
)

// own_notes.go — "## What you made a point of remembering" (LLM-1374).
//
// A villager saves notes with memorize and almost never asks for them again with
// recall. The tick harness looks them up for him when he comes somewhere or meets
// somebody (handlers/own_notes.go) and gives the best of them to Build
// (WithOwnNotes). This file only words them.

// maxOwnNoteBytes caps one note's text. memorize already caps a note at 1,000
// characters; this holds for a note written some other way.
const maxOwnNoteBytes = 2000

// OwnNoteView is one of the subject's own notes.
type OwnNoteView struct {
	Topic string
	Text  string
	// SavedAt is when he saved it. Zero when unknown.
	SavedAt time.Time
}

// renderOwnNotes writes the section. A note is what he believed when he saved it,
// and it can be wrong: a villager has memorized a sale that was never made
// (LLM-986). So the section says how old each note is and that the counted record
// wins, and it stands right before that record.
func renderOwnNotes(b *strings.Builder, notes []OwnNoteView, renderedAt time.Time) {
	wrote := false
	for _, n := range notes {
		text, _ := capBytes(sanitizeInline(n.Text), maxOwnNoteBytes)
		if text == "" {
			continue
		}
		if !wrote {
			b.WriteString("## What you made a point of remembering\n")
			b.WriteString("This place and this company bring back something you once fixed in your memory. It is how you saw things then, and they may have changed since. Where it disagrees with the coins and goods counted here, the count is right.\n")
			wrote = true
		}
		// A time after now is bad data, and AgoPhrase would call it "just now".
		ago := ""
		if !n.SavedAt.After(renderedAt) {
			ago = AgoPhrase(n.SavedAt, renderedAt)
		}
		b.WriteString("- ")
		if ago != "" {
			fmt.Fprintf(b, "From %s", ago)
		}
		topic := sanitizeInline(n.Topic)
		if topic != "" {
			if ago != "" {
				b.WriteString(" — ")
			}
			b.WriteString(topic)
		}
		if ago != "" || topic != "" {
			b.WriteString(": ")
		}
		b.WriteString(text + "\n")
	}
	if wrote {
		b.WriteString("\n")
	}
}
