package sim

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"unicode/utf8"
)

// look.go — things a player can look at closely (LLM-1563). An ObjectLook ties a
// placed object to a large picture, which the client has, and to a text. Texts are
// kept by group, index and language, apart from the object, so that anything else
// can show one too.
//
// Both are reference data: read at boot, never checkpointed. An operator's write
// goes to the database first (the repo's Save methods) and then into the running
// village (SetText, SetObjectLook). World.Looks and World.Texts are never written
// in place: a change puts a new map there, because the published Snapshot aliases
// both and is read without a lock.
//
// A look whose text is not there is nothing to look at: the object is an ordinary
// one until somebody writes the words. So a village without texts of its own has
// gravestones that simply do not open.
//
// Villagers know nothing of either: no perception reads them, but for the group StoreGuestTexts,
// which is the character of a guest (store_guest.go).

// DefaultLanguage is the language a text is shown in, and the one that stands in
// for a language it does not have.
const DefaultLanguage = "en"

// MaxTextChars bounds one text. It has to fit on a picture.
const MaxTextChars = 1000

// lookReach is how near an object's own tile the player reads it, in king's moves;
// lookPinReach how near the place where its visitors stand, which for a wide thing
// is further out. The client opens at exactly these (look_panel.gd). LookAt allows
// one tile more, since the client's walk can end a moment before the engine's.
const (
	lookReach    = 2
	lookPinReach = 1
	lookSlack    = 1
)

// TextKey names one text.
type TextKey struct {
	Group    string
	Index    int
	Language string
}

// ObjectLook is what a player sees who looks closely at a placed object.
type ObjectLook struct {
	Picture   string // client/assets/looks/<Picture>.webp
	TextGroup string
	TextIndex int
}

// LooksRepo loads both tables. Nothing here is checkpointed; the operator's writes
// are pg.LooksRepo's, behind httpapi.LookWriter.
type LooksRepo interface {
	LoadTexts(ctx context.Context) (map[TextKey]string, error)
	LoadLooks(ctx context.Context) (map[VillageObjectID]ObjectLook, error)
}

var (
	ErrLookNothing = errors.New("there is nothing to look at closely")
	ErrLookTooFar  = errors.New("you are too far away to read it")
	ErrTextInvalid = errors.New("invalid text")
)

var (
	lookSlugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	languagePattern = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)
)

// Validate checks a text's name.
func (k TextKey) Validate() error {
	if !lookSlugPattern.MatchString(k.Group) {
		return fmt.Errorf("%w: group must be lower-case words with dashes", ErrTextInvalid)
	}
	if k.Index < 0 {
		return fmt.Errorf("%w: index must not be negative", ErrTextInvalid)
	}
	if !languagePattern.MatchString(k.Language) {
		return fmt.Errorf(`%w: language must be like "en" or "en-GB"`, ErrTextInvalid)
	}
	return nil
}

// ValidateTextBody checks the words themselves.
func ValidateTextBody(body string) error {
	if utf8.RuneCountInString(body) > MaxTextChars {
		return fmt.Errorf("%w: at most %d characters", ErrTextInvalid, MaxTextChars)
	}
	return nil
}

// Validate checks a look. The picture's name becomes part of a path in the client.
func (l ObjectLook) Validate() error {
	if !lookSlugPattern.MatchString(l.Picture) {
		return fmt.Errorf("%w: picture must be lower-case words with dashes", ErrTextInvalid)
	}
	return TextKey{Group: l.TextGroup, Index: l.TextIndex, Language: DefaultLanguage}.Validate()
}

// loadLooks reads both tables at boot. A repository without them (a test's) has
// nothing to look at.
func (w *World) loadLooks(ctx context.Context) error {
	if w.repo.Looks == nil {
		return nil
	}
	texts, err := w.repo.Looks.LoadTexts(ctx)
	if err != nil {
		return err
	}
	looks, err := w.repo.Looks.LoadLooks(ctx)
	if err != nil {
		return err
	}
	w.Texts, w.Looks = texts, looks
	return nil
}

// textIn is a text in language, or in DefaultLanguage when it has none, or "".
func textIn(texts map[TextKey]string, group string, index int, language string) string {
	if body, ok := texts[TextKey{group, index, language}]; ok {
		return body
	}
	return texts[TextKey{group, index, DefaultLanguage}]
}

// CanLook reports whether a player can look at an object closely: it has a look,
// and the look has its words.
func (s *Snapshot) CanLook(id VillageObjectID) bool {
	look, ok := s.Looks[id]
	return ok && textIn(s.Texts, look.TextGroup, look.TextIndex, DefaultLanguage) != ""
}

// SetText puts a text into the running village; an empty body takes it out. The
// caller has saved it.
func SetText(key TextKey, body string) Command {
	return Command{Fn: func(w *World) (any, error) {
		next := maps.Clone(w.Texts)
		if next == nil {
			next = make(map[TextKey]string)
		}
		if strings.TrimSpace(body) == "" {
			delete(next, key)
		} else {
			next[key] = body
		}
		w.Texts = next
		return nil, nil
	}}
}

// SetObjectLook makes a placed object one that can be looked at; nil makes it one
// that cannot. The caller has saved it.
func SetObjectLook(id VillageObjectID, look *ObjectLook) Command {
	return Command{Fn: func(w *World) (any, error) {
		if w.VillageObjects[id] == nil {
			return nil, ErrVillageObjectNotFound
		}
		if err := w.notByHand(id); err != nil {
			return nil, err
		}
		next := maps.Clone(w.Looks)
		if next == nil {
			next = make(map[VillageObjectID]ObjectLook)
		}
		if look == nil {
			delete(next, id)
		} else {
			next[id] = *look
		}
		w.Looks = next
		return nil, nil
	}}
}

// LookResult is what the player sees.
type LookResult struct {
	ObjectID VillageObjectID
	Picture  string
	Text     string
}

// LookAt reads a thing for a player who is beside it. The words leave the engine
// only here, so that they are found by going there. A player walking past may read
// too: the client asks only once its character has stopped, which can be a moment
// before the engine's has.
func LookAt(actorID ActorID, id VillageObjectID) Command {
	return Command{Fn: func(w *World) (any, error) {
		actor := w.Actors[actorID]
		if actor == nil {
			return nil, fmt.Errorf("LookAt: actor %q not in world", actorID)
		}
		obj := w.VillageObjects[id]
		look, ok := w.Looks[id]
		if obj == nil || !ok {
			return nil, ErrLookNothing
		}
		text := textIn(w.Texts, look.TextGroup, look.TextIndex, DefaultLanguage)
		if text == "" {
			return nil, ErrLookNothing
		}
		if actor.InsideStructureID != "" || !lookNear(actor.Pos, obj, w.Assets[obj.AssetID]) {
			return nil, ErrLookTooFar
		}
		return LookResult{ObjectID: id, Picture: look.Picture, Text: text}, nil
	}}
}

// lookNear is the engine's half of the reach rule at lookReach.
func lookNear(at Position, obj *VillageObject, asset *Asset) bool {
	tile := obj.Pos.Tile()
	dx, dy := EffectiveLoiterOffset(obj, asset)
	pin := Position{X: tile.X + dx, Y: tile.Y + dy}
	return at.Chebyshev(tile) <= lookReach+lookSlack || at.Chebyshev(pin) <= lookPinReach+lookSlack
}
