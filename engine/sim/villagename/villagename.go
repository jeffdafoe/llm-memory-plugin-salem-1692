// Package villagename has the rules for the name and the id of a village (LLM-1541).
//
// It is a package of its own, without package sim, because the coordinator between the
// villages needs the rules too (LLM-1543). A program that contains package sim changes
// with every change of the game, and a deploy restarts the coordinator when its program
// changed.
package villagename

import (
	"fmt"
	"regexp"
	"strings"
)

// MaxLen is the most characters a village name may have.
const MaxLen = 40

// Other places in the villagers' world, whose names no village can have: the factors and
// the news come from Boston, and the magistrates sit in Salem Town.
const (
	Boston    = "Boston"
	SalemTown = "Salem Town"
)

// shape: words of plain Latin letters, the first with a capital, with one space, hyphen
// or apostrophe between two of them. infrastructure/tasks/load-secrets.yml has the same
// rules, because it asks for the name before Go is installed.
var shape = regexp.MustCompile(`^[A-Z][A-Za-z]*(?:[ '-][A-Za-z]+)*$`)

// wordOf finds the word "of". A guest from another village will be called "John Ellis of
// Beverly" (LLM-1544), so in a village name it would say where the name of the person
// ends.
var wordOf = regexp.MustCompile(`(?i)\bof\b`)

// Parse returns the name without spaces round it, or an error that says what is wrong
// with it. The error goes into logs, and has only the beginning of a long text.
func Parse(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	switch {
	case !shape.MatchString(name):
		return "", fmt.Errorf("a village name has only Latin letters (one space, hyphen or apostrophe between words) and starts with a capital, got %.60q", raw)
	case len(name) > MaxLen: // the shape allows only one-byte characters
		return "", fmt.Errorf("a village name has at most %d characters, got %.60q", MaxLen, raw)
	case wordOf.MatchString(name):
		return "", fmt.Errorf(`a village name cannot have the word "of" in it, got %.60q`, raw)
	case strings.EqualFold(name, Boston), strings.EqualFold(name, SalemTown):
		return "", fmt.Errorf("%s is another place in the villagers' world, so the village cannot have its name", name)
	}
	return name, nil
}

// Key is the letters of a name, all small. Two villages may not have the same one: people
// would take "St Johns" for "St-Johns", and the notes about a visit are kept in a folder
// that is named after the village without its case and apostrophes (LLM-1548).
func Key(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r
		}
		return -1
	}, strings.ToLower(name))
}

var idShape = regexp.MustCompile(`^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$`)

// ParseID returns the id in its usual spelling, or an error when it is not a UUID.
func ParseID(raw string) (string, error) {
	id := strings.ToLower(strings.TrimSpace(raw))
	if !idShape.MatchString(id) {
		return "", fmt.Errorf("a village id must be a UUID, got %.60q", raw)
	}
	return id, nil
}

// Slug is the name of the village in a path: "Martha's Vineyard" is "marthas-vineyard". In a
// villager's notes villages/<slug>/ is all that he has from there (LLM-1548). It must be the
// name that llm-memory-api gives to that folder (VillageSlug in its package sim), or a search
// in the notes of that village does not find it. name must be one that Parse returned.
func Slug(name string) string {
	return strings.NewReplacer("'", "", " ", "-").Replace(strings.ToLower(name))
}
