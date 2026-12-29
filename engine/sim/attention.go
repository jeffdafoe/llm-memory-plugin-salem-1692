package sim

import (
	"log"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// attention.go — LLM-1642. "For your attention": the list of what needs a player, one line
// for each thing, like the notifications of a phone.
//
// The code of a thing puts its line there (SetAttention) and takes it away
// (ClearAttention). Nothing here, and nothing at a login, looks round the village for what
// might need a line. A line is not saved: the thing is, or somebody tells us of it again,
// and then puts its line back.
//
// A line has the ids of the things in it. It is new for a player while it has an id that he
// has not seen; what he has seen is saved. The letters (letters.go) are one more line, made
// of the ids of the unread ones.
//
// To add a kind: a constant here, SetAttention and ClearAttention in the code of the thing,
// and a picture in the client.

// AttentionKind names what a line is about. The client has a picture for each.
type AttentionKind string

const (
	// AttentionJoinRequests: villages ask to join the coordinator beside this village (LLM-1638).
	AttentionJoinRequests AttentionKind = "join_requests"
	// AttentionLetters is made here, from the player's unread letters. Nobody sets it.
	AttentionLetters AttentionKind = "letters"
)

const (
	maxAttentionTitle = 80
	maxAttentionText  = 160
	// maxAttentionItems bounds the ids of one line, and maxAttentionItemLen each of them.
	maxAttentionItems   = 500
	maxAttentionItemLen = 80
	// maxSeenOffLine is how many ids of things that are on no line now are remembered for a
	// player, in case they come back.
	maxSeenOffLine = 500
)

// AttentionFor says who gets a line: one player, or every admin who lives here.
type AttentionFor struct {
	Admins bool
	Player ActorID
}

// ToAdmins is for every admin of this village, also one who becomes it later. Never for a
// guest from another village.
var ToAdmins = AttentionFor{Admins: true}

// ToPlayer is for one player's character.
func ToPlayer(id ActorID) AttentionFor { return AttentionFor{Player: id} }

func (f AttentionFor) is(id ActorID, admin bool) bool {
	return (f.Admins && admin) || (f.Player != "" && f.Player == id)
}

// AttentionTarget is what the client opens when the line is pressed. X and Y are a tile,
// for What "place".
type AttentionTarget struct {
	What string
	X, Y int
}

// AttentionLine is one line. There is one for each pair of Kind and For.
type AttentionLine struct {
	Kind  AttentionKind
	For   AttentionFor
	Title string
	Text  string
	// Items are the ids of the things in the line. A thing that happens again needs a new
	// id, or it counts as seen.
	Items []string
	// At is the time of the newest of them.
	At    time.Time
	Opens AttentionTarget
}

func (l AttentionLine) equal(o AttentionLine) bool {
	return l.Kind == o.Kind && l.For == o.For && l.Title == o.Title && l.Text == o.Text &&
		l.At.Equal(o.At) && l.Opens == o.Opens && slices.Equal(l.Items, o.Items)
}

// SeenItem is a thing that a player has seen on a line. At is when he saw it, or later when
// it left its line: the ones that left the longest time ago are forgotten first.
type SeenItem struct {
	Kind AttentionKind
	Item string
	At   time.Time
}

type seenKey struct {
	kind AttentionKind
	item string
}

func (s SeenItem) key() seenKey { return seenKey{s.Kind, s.Item} }

// PlayerAttention is what is saved for one player. It is never changed in place: a change
// makes a new one with new slices.
type PlayerAttention struct {
	Letters []PlayerLetter // the oldest first
	Seen    []SeenItem
}

// AttentionState is everything for the list. Like PlayerAttention it is never changed in
// place, so the published snapshot and the checkpoint hold it without a copy.
type AttentionState struct {
	// Run is another one after each start, and Rev grows with each change in a run. A
	// client that gets two answers out of order keeps the one with the higher Rev.
	Run     string
	Rev     uint64
	Lines   []AttentionLine
	Players map[ActorID]*PlayerAttention
}

// AttentionLineView is a line as one player gets it.
type AttentionLineView struct {
	Kind  AttentionKind
	Title string
	Text  string
	At    time.Time
	// Waits: the line needs something from him. False only for letters that are all read.
	Waits bool
	// New are the ids that he has not seen. The client sends them back when it has shown them.
	New   []string
	Opens AttentionTarget
}

// AttentionView is one player's list.
type AttentionView struct {
	Run   string
	Rev   uint64
	Lines []AttentionLineView
}

// AttentionChanged carries a player's whole list after a change. Login is stamped at the
// emit, as in StoryChanged.
type AttentionChanged struct {
	EventBase
	ActorID ActorID
	Login   string
	View    AttentionView
}

func (AttentionChanged) isSimEvent() {}

// linesOf lists the lines of one player: the newest first, the letters last.
func (s *AttentionState) linesOf(id ActorID, admin bool) []AttentionLine {
	if s == nil {
		return nil
	}
	var out []AttentionLine
	for _, l := range s.Lines {
		if l.For.is(id, admin) {
			out = append(out, l)
		}
	}
	slices.SortStableFunc(out, func(a, b AttentionLine) int { return b.At.Compare(a.At) })
	if l, ok := lettersLine(id, s.Players[id]); ok {
		out = append(out, l)
	}
	return out
}

// View is the list of one player. admin: he lives here and is an admin.
func (s *AttentionState) View(id ActorID, admin bool) AttentionView {
	if s == nil {
		return AttentionView{}
	}
	v := AttentionView{Run: s.Run, Rev: s.Rev}
	seen := s.seenBy(id)
	for _, l := range s.linesOf(id, admin) {
		line := AttentionLineView{Kind: l.Kind, Title: l.Title, Text: l.Text, At: l.At, Opens: l.Opens,
			Waits: l.Kind != AttentionLetters || len(l.Items) > 0}
		for _, item := range l.Items {
			if !seen[seenKey{l.Kind, item}] {
				line.New = append(line.New, item)
			}
		}
		v.Lines = append(v.Lines, line)
	}
	return v
}

func (s *AttentionState) seenBy(id ActorID) map[seenKey]bool {
	p := s.Players[id]
	if p == nil {
		return map[seenKey]bool{}
	}
	out := make(map[seenKey]bool, len(p.Seen))
	for _, i := range p.Seen {
		out[i.key()] = true
	}
	return out
}

// attendedPlayer reports whether a is somebody who can have lines and letters: a player's
// character. A guest from another village can have letters here.
func attendedPlayer(a *Actor) bool {
	return a != nil && a.Kind == KindPC && a.LoginUsername != ""
}

func adminHere(a *Actor) bool { return a.IsAdmin && a.Guest == nil }

// SetAttention puts a line on the list, or changes it. A line that is there already as it
// is does nothing. World goroutine only.
func (w *World) SetAttention(l AttentionLine, now time.Time) {
	l.Title = cleanLine(l.Title, maxAttentionTitle)
	l.Text = cleanLine(l.Text, maxAttentionText)
	l.Items = without(l.Items, nil)
	if len(l.Items) > maxAttentionItems {
		log.Printf("sim/attention: %q has %d things, only the first %d count", l.Kind, len(l.Items), maxAttentionItems)
		l.Items = l.Items[:maxAttentionItems]
	}
	if !attentionIDOK(string(l.Kind)) || l.Kind == AttentionLetters || l.For == (AttentionFor{}) || l.Title == "" ||
		slices.ContainsFunc(l.Items, func(i string) bool { return !attentionIDOK(i) }) {
		log.Printf("sim/attention: a line of kind %q cannot be used, left out", l.Kind)
		return
	}
	lines := slices.Clone(w.attentionNow().Lines)
	at := slices.IndexFunc(lines, func(o AttentionLine) bool { return o.Kind == l.Kind && o.For == l.For })
	var gone []string
	if at < 0 {
		lines = append(lines, l)
	} else {
		if lines[at].equal(l) {
			return
		}
		gone = without(lines[at].Items, l.Items)
		lines[at] = l
	}
	w.changeLines(lines, l.Kind, l.For, gone, now)
}

// ClearAttention takes a line off the list, for everybody who had it. World goroutine only.
func (w *World) ClearAttention(kind AttentionKind, to AttentionFor, now time.Time) {
	lines := slices.Clone(w.attentionNow().Lines)
	at := slices.IndexFunc(lines, func(o AttentionLine) bool { return o.Kind == kind && o.For == to })
	if at < 0 {
		return
	}
	gone := lines[at].Items
	w.changeLines(slices.Delete(lines, at, at+1), kind, to, gone, now)
}

// attentionIDOK keeps out the id of a thing, or the name of a kind, that the database could
// refuse, which would stop the checkpoint of the whole village.
func attentionIDOK(id string) bool {
	return id != "" && len(id) <= maxAttentionItemLen && utf8.ValidString(id) && !strings.ContainsFunc(id, unicode.IsControl)
}

// without is a new list of the ids that are not among these, each once.
func without(all, these []string) []string {
	var out []string
	for _, i := range all {
		if !slices.Contains(these, i) && !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	return out
}

// changeLines takes the new lines. gone are the ids that left the line of kind and to: who
// had seen them has seen them until now.
func (w *World) changeLines(lines []AttentionLine, kind AttentionKind, to AttentionFor, gone []string, now time.Time) {
	next := w.nextAttention()
	next.Lines = lines
	if len(gone) > 0 {
		players := maps.Clone(next.Players)
		for id, p := range next.Players {
			if a := w.anyActor(id); a == nil || !to.is(id, adminHere(a)) {
				continue
			}
			seen := slices.Clone(p.Seen)
			for i := range seen {
				if seen[i].Kind == kind && slices.Contains(gone, seen[i].Item) {
					seen[i].At = now
				}
			}
			onLine := map[seenKey]bool{}
			for _, l := range next.linesOf(id, adminHere(w.anyActor(id))) {
				for _, item := range l.Items {
					onLine[seenKey{l.Kind, item}] = true
				}
			}
			players[id] = &PlayerAttention{Letters: p.Letters, Seen: pruneSeen(seen, onLine)}
		}
		next.Players = players
	}
	w.attention = next
	for id, a := range w.Actors {
		if attendedPlayer(a) && to.is(id, adminHere(a)) {
			w.emitAttention(id)
		}
	}
}

// attentionNow is the state as it is, never nil.
func (w *World) attentionNow() *AttentionState {
	if w.attention == nil {
		w.attention = &AttentionState{Run: randomHex(4)}
	}
	return w.attention
}

// nextAttention is a copy of the state with the next Rev, to be changed and then stored in
// w.attention. The slices and the map in it are still those of the old one.
func (w *World) nextAttention() *AttentionState {
	next := *w.attentionNow()
	next.Rev++
	return &next
}

// changePlayer stores a new record for one player, and tells his clients.
func (w *World) changePlayer(id ActorID, p *PlayerAttention) {
	next := w.nextAttention()
	next.Players = maps.Clone(next.Players)
	if next.Players == nil {
		next.Players = make(map[ActorID]*PlayerAttention)
	}
	next.Players[id] = p
	w.attention = next
	w.emitAttention(id)
}

// playerAttention is a copy of a player's record that may be changed and stored.
func (w *World) playerAttention(id ActorID) *PlayerAttention {
	p := w.attentionNow().Players[id]
	if p == nil {
		return &PlayerAttention{}
	}
	return &PlayerAttention{Letters: slices.Clone(p.Letters), Seen: slices.Clone(p.Seen)}
}

// emitAttention sends a player his list. Not one who is away: his page is the page of
// another village, and pc/me has the list when he is back.
func (w *World) emitAttention(id ActorID) {
	a := w.Actors[id]
	if !attendedPlayer(a) {
		return
	}
	w.emit(&AttentionChanged{ActorID: id, Login: a.LoginUsername, View: w.attention.View(id, adminHere(a))})
}

// MarkAttentionSeen records what the client has shown the player. An id that is not on a
// line of his now is ignored. The reply is his list as an AttentionView.
func MarkAttentionSeen(id ActorID, shown map[AttentionKind][]string, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.Actors[id]
		if !attendedPlayer(a) {
			return nil, ErrPCNotFound
		}
		state := w.attentionNow()
		seen, onLine := state.seenBy(id), map[seenKey]bool{}
		p := w.playerAttention(id)
		changed := false
		for _, l := range state.linesOf(id, adminHere(a)) {
			told := map[string]bool{}
			for _, item := range shown[l.Kind] {
				told[item] = true
			}
			for _, item := range l.Items {
				key := seenKey{l.Kind, item}
				onLine[key] = true
				if told[item] && !seen[key] {
					p.Seen = append(p.Seen, SeenItem{Kind: l.Kind, Item: item, At: now})
					seen[key] = true // it can be on another line of his too
					changed = true
				}
			}
		}
		if changed {
			p.Seen = pruneSeen(p.Seen, onLine)
			w.changePlayer(id, p)
		}
		return w.attention.View(id, adminHere(a)), nil
	}}
}

// pruneSeen forgets the ids that left their line the longest time ago, when there are more
// of them than maxSeenOffLine. One that is on a line stays, or it would be new again.
func pruneSeen(seen []SeenItem, onLine map[seenKey]bool) []SeenItem {
	var off []SeenItem
	for _, i := range seen {
		if !onLine[i.key()] {
			off = append(off, i)
		}
	}
	if len(off) <= maxSeenOffLine {
		return seen
	}
	slices.SortStableFunc(off, func(a, b SeenItem) int { return a.At.Compare(b.At) })
	drop := map[seenKey]bool{}
	for _, i := range off[:len(off)-maxSeenOffLine] {
		drop[i.key()] = true
	}
	return slices.DeleteFunc(seen, func(i SeenItem) bool { return drop[i.key()] })
}

// cleanLine makes one line of plain text that is safe to store and to show: no control
// characters, and none that are not to be seen (they can turn the direction of a text).
func cleanLine(s string, maxRunes int) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s, _ = SanitizeText(s, 0)
	return capRunesMarked(s, maxRunes)
}
