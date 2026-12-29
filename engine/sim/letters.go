package sim

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

// letters.go — LLM-1642. A player's letters: finished texts that wait until he has read
// them, over a restart too. Only the engine writes them, at events that Jeff has chosen. A
// villager has the inbox of change_notice.go instead.
//
// The code of an event calls SendLetter in the same command that settles it. The checkpoint
// saves both in one transaction.

// LetterKind names the event that wrote a letter.
type LetterKind string

const (
	LetterRuling        LetterKind = "ruling"
	LetterOrderLapsed   LetterKind = "order_lapsed"
	LetterBookingLapsed LetterKind = "booking_lapsed"
)

const (
	// MaxLetters is how many letters a player can have.
	MaxLetters = 100
	// MaxKeptLetters is how many of them he can keep, so that new ones always have room.
	MaxKeptLetters = 50

	maxLetterTitle = 80
	// maxLetterBody has room for the words of a ruling (MaxCourtWordsRunes) and what is
	// said around them.
	maxLetterBody = 2500
)

var (
	// ErrLetterGone: he has no such letter (any more).
	ErrLetterGone = errors.New("that letter is no longer there")
	// ErrTooManyKept: he keeps MaxKeptLetters already.
	ErrTooManyKept = fmt.Errorf("you can keep %d letters; let another one go first", MaxKeptLetters)
)

// Letter is what an event writes.
type Letter struct {
	Kind        LetterKind
	Title, Body string
}

// PlayerLetter is a letter that a player has.
type PlayerLetter struct {
	ID          string
	Kind        LetterKind
	Title, Body string
	SentAt      time.Time
	ReadAt      time.Time // zero: not read
	Kept        bool
}

// SendLetter gives a letter to a player's character, in the village or away. For anybody
// else it does nothing and returns false. World goroutine only.
func (w *World) SendLetter(to ActorID, l Letter, now time.Time) bool {
	if !attendedPlayer(w.anyActor(to)) {
		return false
	}
	l.Title, l.Body = cleanLine(l.Title, maxLetterTitle), cleanLetterBody(l.Body)
	if !attentionIDOK(string(l.Kind)) || l.Title == "" || l.Body == "" {
		log.Printf("sim/letters: a letter of kind %q to %s says nothing, not sent", l.Kind, to)
		return false
	}
	p := w.playerAttention(to)
	// Before one is dropped: its row must not be taken for the row of the new letter.
	id := ""
	for id == "" || slices.ContainsFunc(p.Letters, func(o PlayerLetter) bool { return o.ID == id }) {
		id = "letter-" + randomHex(8)
	}
	for len(p.Letters) >= MaxLetters {
		p.dropLetter(letterToDrop(p.Letters))
	}
	p.Letters = append(p.Letters, PlayerLetter{ID: id, Kind: l.Kind, Title: l.Title, Body: l.Body, SentAt: now})
	w.changePlayer(to, p)
	return true
}

// letterToDrop picks the letter that makes room, by its place in the list: the oldest read
// one that is not kept. If there is none, the oldest of the kind that has the most, so that
// many letters of one kind cannot push out the only one of another. With a tie it is the
// kind with the oldest letter.
func letterToDrop(letters []PlayerLetter) int {
	first, count := map[LetterKind]int{}, map[LetterKind]int{}
	for i, l := range letters {
		if l.Kept {
			continue
		}
		if !l.ReadAt.IsZero() {
			return i
		}
		if count[l.Kind] == 0 {
			first[l.Kind] = i
		}
		count[l.Kind]++
	}
	best := 0
	var most LetterKind
	for kind, n := range count {
		if n > count[most] || (n == count[most] && first[kind] < best) {
			most, best = kind, first[kind]
		}
	}
	return best
}

// dropLetter takes a letter out, and what is remembered of its having been seen.
func (p *PlayerAttention) dropLetter(i int) {
	p.forgetLetters([]string{p.Letters[i].ID})
	p.Letters = slices.Delete(p.Letters, i, i+1)
}

// forgetLetters drops the seen marks of letters that cannot be new again.
func (p *PlayerAttention) forgetLetters(ids []string) {
	p.Seen = slices.DeleteFunc(p.Seen, func(s SeenItem) bool {
		return s.Kind == AttentionLetters && slices.Contains(ids, s.Item)
	})
}

// lettersLine is the line of a player's letters. None when he has no letter.
func lettersLine(id ActorID, p *PlayerAttention) (AttentionLine, bool) {
	if p == nil || len(p.Letters) == 0 {
		return AttentionLine{}, false
	}
	line := AttentionLine{Kind: AttentionLetters, For: ToPlayer(id), Opens: AttentionTarget{What: "letters"}}
	newest := ""
	for _, l := range slices.Backward(p.Letters) {
		if !l.ReadAt.IsZero() {
			continue
		}
		if newest == "" {
			newest, line.At = l.Title, l.SentAt
		}
		line.Items = append(line.Items, l.ID)
	}
	switch len(line.Items) {
	case 0:
		line.Title, line.Text, line.At = "Your letters", "None is new.", p.Letters[len(p.Letters)-1].SentAt
	case 1:
		line.Title, line.Text = "You have a new letter", newest
	default:
		line.Title, line.Text = fmt.Sprintf("You have %d new letters", len(line.Items)), "The newest: "+newest
	}
	return line, true
}

// ReadLetters marks letters as read: the client has shown them opened. An id that he does
// not have is ignored, and one that is read stays as it is. The reply is an AttentionView.
func ReadLetters(id ActorID, ids []string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.Actors[id]
		if !attendedPlayer(a) {
			return nil, ErrPCNotFound
		}
		p := w.playerAttention(id)
		var read []string
		for i := range p.Letters {
			if l := &p.Letters[i]; l.ReadAt.IsZero() && slices.Contains(ids, l.ID) {
				l.ReadAt = now
				read = append(read, l.ID)
			}
		}
		if len(read) > 0 {
			p.forgetLetters(read)
			w.changePlayer(id, p)
		}
		return w.attentionNow().View(id, adminHere(a)), nil
	}}
}

// KeepLetter keeps a letter, so that it never goes by itself, or lets it go again. The
// reply is an AttentionView.
func KeepLetter(id ActorID, letter string, keep bool) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.Actors[id]
		if !attendedPlayer(a) {
			return nil, ErrPCNotFound
		}
		p := w.playerAttention(id)
		at := slices.IndexFunc(p.Letters, func(l PlayerLetter) bool { return l.ID == letter })
		if at < 0 {
			return nil, ErrLetterGone
		}
		if p.Letters[at].Kept != keep {
			if keep && keptLetters(p.Letters) >= MaxKeptLetters {
				return nil, ErrTooManyKept
			}
			p.Letters[at].Kept = keep
			w.changePlayer(id, p)
		}
		return w.attentionNow().View(id, adminHere(a)), nil
	}}
}

func keptLetters(letters []PlayerLetter) int {
	n := 0
	for _, l := range letters {
		if l.Kept {
			n++
		}
	}
	return n
}

// cleanLetterBody cleans each line of a text as cleanLine does, and keeps its line breaks.
func cleanLetterBody(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = cleanLine(lines[i], maxLetterBody)
	}
	return capRunesMarked(strings.TrimSpace(strings.Join(lines, "\n")), maxLetterBody)
}

// rehydrateAttentionOnLoad loads the letters and what each player has seen. After the people
// who are away are known. A record of nobody who is a player here is dropped with a log
// line, and the next checkpoint clears it away. The lines come back from their own code.
func (w *World) rehydrateAttentionOnLoad(ctx context.Context) error {
	w.attention = nil
	if w.repo.Attention == nil {
		return nil
	}
	saved, err := w.repo.Attention.LoadAll(ctx)
	if err != nil {
		return err
	}
	state := w.attentionNow() // new, and nobody else has it yet
	state.Players = make(map[ActorID]*PlayerAttention, len(saved))
	for id, p := range saved {
		if !attendedPlayer(w.anyActor(id)) {
			log.Printf("sim/letters: dropping %d saved letters of %s: no player here", len(p.Letters), id)
			continue
		}
		state.Players[id] = p
	}
	return nil
}
