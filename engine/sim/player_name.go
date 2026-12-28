package sim

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// player_name.go — which names a player may take (LLM-1150).
//
// Villagers pick the person they pay, or speak to, by name. A player whose name
// reads like a villager's takes that villager's place in the conversation, or
// makes the name match two people so that neither can be dealt with. So a new
// player name is compared by how it LOOKS, not letter for letter.
//
// This rule is for players only. Villagers are named by the village's admins,
// and a traveler's name comes from the fixed persona table, which no player may
// use — so a traveler never has to give way to a player, and still arrives.

// lookAlike maps a character to the one it is easily read as. Letters that only
// add an accent need no entry: plainLetters takes the accent off first. The
// values are lower case, and letters that look alike in either case share one
// ("I", "l" and "1").
var lookAlike = map[rune]string{
	'i': "l", 'ı': "l", 'ł': "l", '1': "l",
	'0': "o", 'ø': "o",
	'3': "e", '4': "a", '5': "s", '8': "b",
	'ß': "b", 'þ': "p", 'đ': "d", 'ð': "d",
	'æ': "ae", 'œ': "oe",
}

// lookAlikePairs are two letters that read as one.
var lookAlikePairs = strings.NewReplacer("rn", "m", "vv", "w")

// nameLook reduces a name to how it looks: no letter case, accents, spaces or
// punctuation, and one letter for each group that is easily confused. Two names
// with the same look can be taken for each other. A leading "the" is dropped,
// so "The Inn" is "Inn".
func nameLook(name string) string {
	words := nameLookWords(name)
	if len(words) > 1 && words[0] == "the" {
		words = words[1:]
	}
	return lookAlikePairs.Replace(strings.Join(words, ""))
}

// nameLookWords is the look of each word of a name.
func nameLookWords(name string) []string {
	words := strings.FieldsFunc(plainLetters(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for i, word := range words {
		var b strings.Builder
		for _, r := range word {
			if like, ok := lookAlike[r]; ok {
				b.WriteString(like)
			} else {
				b.WriteRune(r)
			}
		}
		words[i] = b.String()
	}
	return words
}

// looksLike reports whether a name with this look can be taken for other.
// "TheInn", in one word, is still "Inn".
func looksLike(look, other string) bool {
	o := nameLook(other)
	return o != "" && (look == o || look == "the"+o || "the"+look == o)
}

// looksLikeTraveler is looksLike for a traveler's own name, with or without a
// trade: his trade can be another one on his next visit ("the cheese-buyer").
func looksLikeTraveler(look, own string) bool {
	trade := nameLook(own) + "the"
	return looksLike(look, own) || strings.HasPrefix(look, trade) || strings.HasPrefix(look, "the"+trade)
}

// plainLetters lower-cases s and takes the accents off. NFD is the Unicode form
// that splits "é" into "e" and a separate accent character (category Mn).
func plainLetters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(s))
}

// playerNameSpelled reports whether a player name uses only characters the look
// comparison knows: Latin letters, with or without an accent, digits, spaces and
// the punctuation of names. Other alphabets have letters drawn exactly like the
// Latin ones, so a name in them could copy any villager's. At least one letter
// is required.
func playerNameSpelled(name string) bool {
	letters := 0
	// NFC is the opposite of NFD: "e" and a separate accent become one "é". An
	// accent that is still on its own after that belongs to no real letter.
	for _, r := range norm.NFC.String(name) {
		plain := []rune(plainLetters(string(r)))
		switch {
		case strings.ContainsRune(" '’-.", r), r >= '0' && r <= '9':
		case len(plain) == 1 && isPlayerLetter(plain[0]):
			letters++
		default:
			return false
		}
	}
	return letters > 0
}

func isPlayerLetter(r rune) bool {
	if r >= 'a' && r <= 'z' {
		return true
	}
	_, known := lookAlike[r]
	return known && unicode.IsLetter(r)
}

// checkNewPlayerName applies the rules for a name a player is about to take:
// ErrInvalidDisplayName for its spelling, ErrDisplayNameTaken for its look. self
// is the player being renamed, or "" for a new one.
//
// The word "of" is for guests from another village ("John Ellis of Beverly", LLM-1544).
func checkNewPlayerName(w *World, self ActorID, name string) error {
	if !playerNameSpelled(name) || hasWordOf(name) {
		return ErrInvalidDisplayName
	}
	if playerNameTaken(w, self, name) {
		return ErrDisplayNameTaken
	}
	return nil
}

// playerNameTaken reports whether a player may not be called name, because it
// looks like the name of someone or something else in the village: a villager,
// a traveler (in the village or not), another player, or a building. Animals do not count; nobody deals
// with a duck by name.
func playerNameTaken(w *World, self ActorID, name string) bool {
	look := nameLook(name)
	for id, a := range w.everybody() { // also of somebody who is away
		if a == nil || id == self {
			continue
		}
		if a.Kind != KindPC && w.Sprites[a.SpriteID].IsAnimal() {
			continue
		}
		if a.VisitorState != nil && looksLikeTraveler(look, personaNameFromDisplayName(a.DisplayName)) {
			return true
		}
		if looksLike(look, a.DisplayName) || looksLike(look, withoutTitle(a)) {
			return true
		}
	}
	for _, p := range visitorPersonas {
		if looksLikeTraveler(look, p.Name) {
			return true
		}
	}
	for _, rv := range w.RecurringVisitors {
		if rv != nil && rv.Name != "" && looksLikeTraveler(look, rv.Name) {
			return true
		}
	}
	for _, st := range w.Structures {
		if st != nil && looksLike(look, st.DisplayName) {
			return true
		}
	}
	// The database refuses two driven actors with one name, animal or not, and
	// that breaks the whole checkpoint. See displayNameInUse.
	return displayNameInUse(w, name)
}

// withoutTitle is a villager's name without its first word when it has three or
// more: "Gideon Marsh" for "Constable Gideon Marsh". For a villager with a middle
// name it only keeps one more name from players. A player has no title, and neither has
// somebody from elsewhere: the last words of "Josiah Thorne of Salem" are not a name.
func withoutTitle(a *Actor) string {
	words := strings.Fields(a.DisplayName)
	if a.Kind == KindPC || a.FromElsewhere() || len(words) < 3 {
		return a.DisplayName
	}
	return strings.Join(words[1:], " ")
}

// playerMayWear reports whether a player may take this catalog sprite. Players
// dress through pc/outfit, so the catalog holds little for them: not an animal,
// not a composed outfit (each belongs to one person; a player's own is fine),
// and not the look of someone who lives here.
func playerMayWear(w *World, self ActorID, sprite *Sprite) bool {
	if self != "" && sprite.ID == OutfitSpriteID(self) {
		return true
	}
	if sprite.IsAnimal() || sprite.Rig != "" {
		return false
	}
	for _, a := range w.Actors {
		if a != nil && a.Kind != KindPC && a.SpriteID == sprite.ID {
			return false
		}
	}
	return true
}
