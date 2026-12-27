package sim

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// village_name.go — LLM-1541. A village has a name and an id.
//
// The NAME is the setting village_name. The installer asks for it, and every prompt
// that says where its reader is uses it. "Salem Town", where the magistrates sit, is
// another place and stays in the texts whatever the village is called.
//
// The ID is the setting village_id: a random UUID that the migration LLM-1541 gives
// each village once. It says which village this is, also after a new name. The engine
// only reads it: no route sets it and the checkpoint does not write it (Persist is
// false), so it stays what the database has. A village without one runs as always.

const (
	VillageNameSettingKey = "village_name"
	VillageIDSettingKey   = "village_id"

	// DefaultVillageName is the name of a village that never got one, which is ours.
	DefaultVillageName = "Salem"

	// MaxVillageNameLen is the most characters a village name may have.
	MaxVillageNameLen = 40
)

// villageNameShape: words of plain Latin letters, the first with a capital, with one
// space, hyphen or apostrophe between two of them. infrastructure/tasks/load-secrets.yml
// has the same rules, because it asks for the name before Go is installed.
var villageNameShape = regexp.MustCompile(`^[A-Z][A-Za-z]*(?:[ '-][A-Za-z]+)*$`)

// villageNameOf finds the word "of". A guest from another village will be called "John
// Ellis of Beverly" (LLM-1544), so in a village name it would say where the name of the
// person ends.
var villageNameOf = regexp.MustCompile(`(?i)\bof\b`)

// ParseVillageName returns the name without spaces round it, or an error that says what
// is wrong with it.
func ParseVillageName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	switch {
	case !villageNameShape.MatchString(name):
		return "", fmt.Errorf("a village name has only Latin letters (one space, hyphen or apostrophe between words) and starts with a capital, got %q", raw)
	case len(name) > MaxVillageNameLen: // the shape allows only one-byte characters
		return "", fmt.Errorf("a village name has at most %d characters, got %q", MaxVillageNameLen, raw)
	case villageNameOf.MatchString(name):
		return "", fmt.Errorf(`a village name cannot have the word "of" in it, got %q`, raw)
	case strings.EqualFold(name, FactorOrigin), strings.EqualFold(name, "Salem Town"):
		// The factors and the news come from the one, and the magistrates sit in the other.
		return "", fmt.Errorf("%s is another place in the villagers' world, so the village cannot have its name", name)
	}
	return name, nil
}

// VillageNameOr is name, or the default for "": the settings of a test world and a
// hand-built snapshot have none.
func VillageNameOr(name string) string {
	if name == "" {
		return DefaultVillageName
	}
	return name
}

// VillageName is the village's name as of the last published snapshot, so any goroutine
// may ask, also one that writes a prompt outside the world's own.
func (w *World) VillageName() string {
	if s := w.Published(); s != nil {
		return VillageNameOr(s.VillageName)
	}
	return DefaultVillageName
}

// salemInText is the name of our village in a text, with the word after it, if any.
var salemInText = regexp.MustCompile(`\bSalem\b( Town\b)?`)

// NameVillageIn puts the village's name into a text that was written for ours: the
// agents' instructions, which stay readable and correct in the repository that way.
// "Salem Town" stays. With our own name the text does not change.
func NameVillageIn(text, village string) string {
	return salemInText.ReplaceAllStringFunc(text, func(found string) string {
		if found != DefaultVillageName {
			return found // "Salem Town"
		}
		return village
	})
}

// villagePlaceholder stands for the village's name in the texts of the story, which are
// rows of the database (story_mission).
const villagePlaceholder = "{village}"

func villageNameSetting() SettingSpec {
	return SettingSpec{
		Key: VillageNameSettingKey, Kind: SettingKindString, Effect: SettingEffectImmediate, Persist: true,
		get: func(ws *WorldSettings) string { return VillageNameOr(ws.VillageName) },
		set: func(ws *WorldSettings, raw string) error {
			name, err := ParseVillageName(raw)
			if err != nil {
				return fmt.Errorf("%s: %w", VillageNameSettingKey, err)
			}
			ws.VillageName = name
			return nil
		},
	}
}

func villageIDSetting() SettingSpec {
	return SettingSpec{
		Key: VillageIDSettingKey, Kind: SettingKindString, Effect: SettingEffectNever, Persist: false,
		get: func(ws *WorldSettings) string { return ws.VillageID },
		set: func(*WorldSettings, string) error {
			return errors.New(VillageIDSettingKey + " says which village this is. It is made once and never changed")
		},
	}
}

var villageIDShape = regexp.MustCompile(`^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$`)

// ParseVillageID returns the id in its usual spelling, or an error when it is not one.
func ParseVillageID(raw string) (string, error) {
	id := strings.ToLower(strings.TrimSpace(raw))
	if !villageIDShape.MatchString(id) {
		return "", fmt.Errorf("%s must be a UUID, got %q", VillageIDSettingKey, raw)
	}
	return id, nil
}
