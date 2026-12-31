package sim

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// guest_names.go — LLM-1544: the names as a guest from another village reads and says them.
//
// In the world each person has one name: our tavernkeeper is "John Ellis", and a guest is
// "Josiah Thorne of Salem". For the people who live here that is also what they read. For
// Josiah it is wrong twice. His own friend at home is "John Ellis", so the one here must be
// "John Ellis of Beverly" to him, and he himself is "Josiah Thorne".
//
// So everything a guest reads is translated when it is finished, and the names he says are
// translated back before the engine looks at them:
//
//	                                in the world              to Josiah of Salem
//	somebody who lives here         John Ellis                John Ellis of Beverly
//	somebody of his own village     John Ellis of Salem       John Ellis
//	a guest of a third village      John Ellis of Ipswich     the same
//	an invented traveler, an        Daniel Holcomb the        the same
//	animal, the Magistrate          carter
//
// It is the finished text and not the snapshot, because names stand in many places as
// plain strings: in the lines of a talk, in trades, in notices, in the engine's own prose.
// To rename each of them would go wrong without a sound at the first one that is forgotten.
//
// What people SAY stays as they said it. In a prompt their words are between quote marks,
// and the translation leaves those alone, unless there is exactly one name between them:
// that is the engine's hint for a tool (seller "John Ellis"). Words that stand without
// quote marks are protected with Keep.
//
// Accepted: a player can be called "Will" or "Grace". A guest then reads "Will of Beverly"
// also where the engine's own sentence has that word.
//
// Everything here is only for a guest. For all others NamesSeenBy returns nil, and the
// methods of a nil *ReaderNames return their text unchanged.

// ReaderNames translates between the names in the world and the names of one guest.
type ReaderNames struct {
	home string            // the guest's village
	here string            // this one
	seen map[string]string // by name in the world: what he reads
	said map[string]string // by the small letters of a name that he uses: the name in the world
	// Each finds any key of its map, the longest first. nil when the map is empty.
	seenRE, saidRE *regexp.Regexp
}

// keepMark is put into a name that must stay as it is, and taken out at the end. It is a
// character of the private use area of Unicode, which means nothing and which nobody types.
const keepMark = "\uE000"

// NamesSeenBy returns the names of a reader who is a guest from another village, and nil
// for everybody else.
func NamesSeenBy(snap *Snapshot, reader ActorID) *ReaderNames {
	if snap == nil {
		return nil
	}
	from := guestIn(snap, reader)
	if from == nil {
		return nil
	}
	r := &ReaderNames{
		home: from.VillageName, here: VillageNameOr(snap.VillageName),
		seen: map[string]string{}, said: map[string]string{},
	}
	add := func(id ActorID, name string, guest *GuestMark, lives bool) {
		if name == "" {
			return
		}
		switch {
		case guest != nil && guest.VillageID == from.VillageID:
			r.seen[name] = guest.bareName(name)
			r.said[strings.ToLower(guest.bareName(name))] = name
		case lives:
			r.seen[name] = guestName(name, r.here)
			r.said[strings.ToLower(guestName(name, r.here))] = name
			// His neighbor at home, whether we know of one or not.
			if bare := strings.ToLower(name); r.said[bare] == "" {
				r.said[bare] = guestName(name, r.home)
			}
		default:
			// Two may have one name when nothing drives one of them, a duck and a player.
			// The person decides, whatever the order of the map.
			if _, person := r.seen[name]; !person {
				r.seen[name] = name
			}
		}
	}
	for id, a := range snap.Actors {
		if a != nil {
			add(id, a.DisplayName, a.Guest, livesHere(snap, id, a))
		}
	}
	for _, p := range snap.Away {
		add(p.ID, p.DisplayName, p.Guest, p.Guest == nil)
	}
	// A place that is named after somebody ("John Ellis House") keeps its name: he must be
	// able to say it to move_to.
	place := func(name string) {
		if _, taken := r.seen[name]; taken || !strings.Contains(name, " ") {
			return
		}
		for person := range r.seen {
			if strings.Contains(name, person) {
				r.seen[name] = name
				return
			}
		}
	}
	for _, st := range snap.Structures {
		if st != nil {
			place(st.DisplayName)
		}
	}
	for _, o := range snap.VillageObjects {
		if o != nil {
			place(o.DisplayName)
		}
	}
	// "Map of Salem" is no man of Salem with the name Map (LLM-1646).
	for _, def := range snap.ItemKinds {
		if def.villageInNames() == "" {
			continue
		}
		if _, taken := r.seen[def.DisplayLabel]; !taken {
			r.seen[def.DisplayLabel] = def.DisplayLabel
		}
	}
	r.seenRE = anyOf(r.seen, "")
	r.saidRE = anyOf(r.said, "(?i)")
	return r
}

// guestIn is the mark of a guest who is here or has gone home, or nil.
func guestIn(snap *Snapshot, id ActorID) *GuestMark {
	if a := snap.Actors[id]; a != nil {
		return a.Guest
	}
	for _, p := range snap.Away {
		if p.ID == id {
			return p.Guest
		}
	}
	return nil
}

// livesHere reports whether this is a person of the village, whose name gets "of Beverly"
// for a guest. Not a traveler, not the Magistrate, who has only his office, and no animal.
// Scenery with one word for a name ("Lamplighter") is no name of a person.
func livesHere(snap *Snapshot, id ActorID, a *ActorSnapshot) bool {
	if a.FromElsewhere() || IsMagistrateActorID(id) || snap.Sprites[a.SpriteID].IsAnimal() {
		return false
	}
	return a.Kind != KindDecorative || strings.Contains(a.DisplayName, " ")
}

// anyOf is a pattern that finds each key of names. Go tries the alternatives of a pattern
// in their order, so the longest comes first: "John Ellis of Salem" before "John Ellis".
func anyOf(names map[string]string, flags string) *regexp.Regexp {
	if len(names) == 0 {
		return nil
	}
	keys := make([]string, 0, len(names))
	for name := range names {
		keys = append(keys, name)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b))
	})
	for i, k := range keys {
		keys[i] = regexp.QuoteMeta(k)
	}
	return regexp.MustCompile(flags + "(?:" + strings.Join(keys, "|") + ")")
}

// Seen is one name of the world as this guest knows it.
func (r *ReaderNames) Seen(name string) string {
	if r == nil {
		return name
	}
	if as, ok := r.seen[name]; ok {
		return as
	}
	// Somebody of his village whom this one has never seen. The engine has the name from
	// himself, when it says that nobody of that name is here.
	if bare, his := strings.CutSuffix(name, ofVillage+r.home); his && likeAName.MatchString(bare) {
		return bare
	}
	return name
}

// likeAName tells "John Ellis" from words that somebody said.
var likeAName = regexp.MustCompile(`^\p{Lu}[\p{L}'’.-]*(?: \p{Lu}[\p{L}'’.-]*)*$`)

// SeenText translates a finished text of the engine. See the top of this file for what
// stays as it is.
func (r *ReaderNames) SeenText(text string) string {
	if r == nil {
		return text
	}
	var out strings.Builder
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		r.seenLine(&out, line)
	}
	return strings.ReplaceAll(out.String(), keepMark, "")
}

// seenLine translates one line. What people said never has a line break in it
// (SanitizeText), so quote marks belong together only within a line.
func (r *ReaderNames) seenLine(out *strings.Builder, line string) {
	for {
		open := strings.IndexByte(line, '"')
		if open < 0 {
			break
		}
		end := closingQuote(line[open+1:])
		if end < 0 {
			break // a mark on its own opens nothing
		}
		end += open + 1
		out.WriteString(r.seenProse(line[:open]))
		quoted := line[open+1 : end]
		// said: "John Ellis" are words, seller "John Ellis" is a hint.
		if !strings.HasSuffix(line[:open], ": ") {
			quoted = r.Seen(quoted)
		}
		out.WriteString(`"` + quoted + `"`)
		line = line[end+1:]
	}
	out.WriteString(r.seenProse(line))
}

// closingQuote is the place of the next quote mark that is not written as \", or -1.
func closingQuote(s string) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

func (r *ReaderNames) seenProse(text string) string {
	return translate(r.seenRE, text, func(name, rest string) (string, int) {
		if r.seen[name] == name {
			return name, 0
		}
		if village, of := strings.CutPrefix(rest, ofVillage); of {
			// "John Ellis of Salem", when no such guest is known here: his neighbor.
			if after, his := strings.CutPrefix(village, r.home); his && !startsWithLetter(after) {
				return name, len(ofVillage + r.home)
			}
			// Any other village: the name is full already.
			if first, _ := utf8.DecodeRuneInString(village); unicode.IsUpper(first) {
				return name, 0
			}
		}
		return r.seen[name], 0
	})
}

// Keep protects the words of a person that will stand in a prompt without quote marks.
// SeenText then leaves the names in them alone.
func (r *ReaderNames) Keep(words string) string {
	if r == nil || r.seenRE == nil {
		return words
	}
	return r.seenRE.ReplaceAllStringFunc(words, func(name string) string {
		_, size := utf8.DecodeRuneInString(name)
		return name[:size] + keepMark + name[size:]
	})
}

// SaidText puts the names of the world into a text that the guest wrote, for a search in
// what the engine knows. "John Ellis" becomes "John Ellis of Salem", and "John Ellis of
// Beverly" becomes "John Ellis".
func (r *ReaderNames) SaidText(text string) string {
	if r == nil {
		return text
	}
	return translate(r.saidRE, text, func(name, rest string) (string, int) {
		// A name of one word can be an ordinary word ("will"), so its case must be right.
		if !strings.Contains(name, " ") && strings.ToLower(name) == name {
			return name, 0
		}
		if len(rest) > len(ofVillage) && strings.EqualFold(rest[:len(ofVillage)], ofVillage) &&
			!strings.HasPrefix(strings.ToLower(rest[len(ofVillage):]), "the ") {
			return name, 0 // "John Ellis of Ipswich"
		}
		if inTheWorld, ok := r.said[strings.ToLower(name)]; ok {
			return inTheWorld, 0
		}
		return name, 0 // a letter whose small form is another one than the pattern thinks
	})
}

// translate replaces each whole name that find finds. as gets the name and the text after
// it, and returns what to write and how many bytes of the text after it go with it.
func translate(find *regexp.Regexp, text string, as func(name, rest string) (string, int)) string {
	if find == nil {
		return text
	}
	var out strings.Builder
	done := 0
	for _, at := range find.FindAllStringIndex(text, -1) {
		if at[0] < done || endsWithLetter(text[:at[0]]) || startsWithLetter(text[at[1]:]) {
			continue // a part of another word: "John Ellison"
		}
		out.WriteString(text[done:at[0]])
		name, more := as(text[at[0]:at[1]], text[at[1]:])
		out.WriteString(name)
		done = at[1] + more
	}
	out.WriteString(text[done:])
	return out.String()
}

func startsWithLetter(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func endsWithLetter(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// nameSaidBy is the name in the world for the name that reader says, for the tools. For
// somebody who lives here that is what he said, and "John Ellis of Beverly" is our own
// John Ellis to him as well.
//
// A guest who says only "John Ellis" means his neighbor at home, also when that one is not
// here and ours is. We cannot know whether his village has a man of that name, so this
// holds for every name without a village.
//
// Use it once for a name: what it returns is not something that he said any more. In a
// village that never had a guest it returns said as it is.
func nameSaidBy(w *World, reader *Actor, said string) string {
	if reader == nil || (reader.Guest == nil && !knowsGuests(w)) {
		return said
	}
	if said = strings.TrimSpace(said); said == "" {
		return said
	}
	here := ofVillage + VillageNameOr(w.Settings.VillageName)
	if n := len(said) - len(here); n > 0 && strings.EqualFold(said[n:], here) {
		// Unless that is a whole name, from before players could not take one (LLM-1544).
		if reader.Guest == nil && livesHereByName(w, said) {
			return said
		}
		return said[:n]
	}
	if reader.Guest == nil || strings.Contains(strings.ToLower(said), ofVillage) {
		return said
	}
	for id, a := range w.Actors {
		if a == nil {
			continue
		}
		traveler := a.VisitorState != nil
		sameToAll := traveler || IsMagistrateActorID(id) || w.Sprites[a.SpriteID].IsAnimal()
		if sameToAll && (strings.EqualFold(a.DisplayName, said) ||
			traveler && strings.EqualFold(personaNameFromDisplayName(a.DisplayName), said)) {
			return said
		}
	}
	return guestName(said, reader.Guest.VillageName)
}
