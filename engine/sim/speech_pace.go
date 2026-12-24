package sim

import (
	"time"
	"unicode/utf8"
)

// speech_pace.go — LLM-1533. A villager answers another villager when the line they
// answer has been said. A long line is shown in several bubbles, one after the other
// (speech_bubble.gd), and a listener used to be woken a few seconds after it, whatever its
// length, so the answer came over the first bubble.
//
// The wait belongs to the listener and not to the room. In a full Tavern several
// conversations go on at once, and if everybody waited for every line, an evening of ten
// minutes would take half an hour.
//
// It is only for the eye of a player: with nobody watching there is no wait.

const (
	// speechBubbleRunes is how much text fits in one bubble on a desktop screen, and
	// speechBubbleTouchRunes on a tablet or phone, where the text is larger.
	speechBubbleRunes      = 180
	speechBubbleTouchRunes = 150
	// speechBubblePage is how long a full bubble stays before the next one
	// (MAX_LIFETIME in speech_bubble.gd).
	speechBubblePage = 10 * time.Second
	// maxSpeechWait is the longest that a turn waits for lines, counted from the wake. It
	// covers the longest line there can be (1000 characters), and it is well below the 90
	// seconds after which a wake is dropped as stale.
	maxSpeechWait = time.Minute
)

// speechLastBubbleAfter is how long after a line begins its last bubble comes up: zero for
// a line that fits in one. The engine does not know the reader's screen. So a line of
// several bubbles is counted with the smaller ones of a tablet, but never for longer than
// it takes to read.
func speechLastBubbleAfter(line string) time.Duration {
	n := utf8.RuneCountInString(line)
	if n <= speechBubbleRunes {
		return 0
	}
	full := (n - 1) / speechBubbleTouchRunes // the bubbles before the last one
	return min(time.Duration(full)*speechBubblePage, CourtReadingTime(line))
}

// speechAnswerableAt returns the moment at which an actor with these warrants can answer
// what they heard from other villagers, and false when there is nothing to wait for.
//
// They wait for the line they are going to answer: one that was said to them, or, when
// there is none, the line that woke them. If its speaker goes on, they wait for that too.
// What anybody else in the room says makes them wait no longer.
//
// With a reason to act that cannot wait (a player's words, an offer, a need) the whole
// turn goes ahead, as it does in eco mode.
func speechAnswerableAt(warrants []WarrantMeta) (time.Time, bool) {
	type heard struct {
		NPCSpeechWarrantReason
		at time.Time
	}
	var lines []heard
	answering := map[ActorID]bool{}
	for _, m := range warrants {
		if m.Force || !isUnhurriedWarrantKind(m.Kind()) {
			return time.Time{}, false
		}
		if r, ok := m.Reason.(NPCSpeechWarrantReason); ok {
			lines = append(lines, heard{r, m.OccurredAt})
			if r.Addressed {
				answering[r.Speaker] = true
			}
		}
	}
	if len(lines) == 0 {
		return time.Time{}, false
	}
	if len(answering) == 0 {
		answering[lines[0].Speaker] = true
	}
	var at time.Time
	read := map[ActorID]time.Time{} // when each speaker's bubble is free for their next line
	for _, l := range lines {
		if !answering[l.Speaker] {
			continue
		}
		begins := l.at
		if read[l.Speaker].After(begins) {
			begins = read[l.Speaker] // the bubble holds it until the line before is read
		}
		read[l.Speaker] = begins.Add(CourtReadingTime(l.Excerpt))
		if last := begins.Add(speechLastBubbleAfter(l.Excerpt)); last.After(at) {
			at = last
		}
	}
	return at, true
}

// speechWaitUntil returns when a's turn can start, if it has to wait for a line that is
// still being said, bounded by maxSpeechWait. The caller has checked that somebody watches.
func speechWaitUntil(a *Actor, now time.Time, s WorldSettings) (time.Time, bool) {
	if a.WarrantedSince == nil {
		return time.Time{}, false
	}
	at, ok := speechAnswerableAt(a.Warrants)
	if !ok {
		return time.Time{}, false
	}
	// maxEcoGap is the longest that a wake can be put off before it counts as stale.
	if latest := a.WarrantedSince.Add(min(maxSpeechWait, maxEcoGap(s))); at.After(latest) {
		at = latest
	}
	return at, at.After(now)
}
