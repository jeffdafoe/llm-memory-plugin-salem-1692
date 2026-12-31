package sim

import (
	"cmp"
	"slices"
	"strings"
)

// village_goods.go — LLM-1683: goods that belong to a village.
//
// Bread is bread in every village, because the game brings it: such a good is shared. Two sorts
// are not: a good that an owner has added to his own village, and one that each village has its
// own of, such as a map. ItemKindDef.OfVillage marks both in the village whose they are.
//
// In another village such a good has an entry of its own in the catalog, a learned one, with
// ItemKindDef.Origin. It is an ordinary kind, so buying, giving, eating and saving need no rule
// for it. It is nothing but a thing to carry, to eat, to give and to sell: the entry is made
// without wear, warmth, light or a recipe, whatever the other village says (journey_goods.go).

// GoodOrigin says which good of which village a learned entry is. It is never changed in place.
type GoodOrigin struct {
	Village string   // the id of the village whose good it is
	Key     ItemKind // what it is called in the catalog there
	// VillageName is the name of that village, as we know it.
	VillageName string
	// ToldBy is the village that has described it to us: that one itself, or a third one.
	ToldBy string
	// Label, One and Many are its names without the village.
	Label, One, Many string
}

// LearnedKeyMark is in the key of each learned entry and in no other. item/set refuses it.
const LearnedKeyMark = "~"

// NamedAfterVillage is the entry of a learned good with the names that people here use: "Eel pie
// of Beverly". Always with the village, and not only when we have an eel pie too: the owner can
// add one tomorrow. def's own names are not looked at.
func (def ItemKindDef) NamedAfterVillage() ItemKindDef {
	of := ofVillage + def.Origin.VillageName
	def.DisplayLabel = def.Origin.Label + of
	def.DisplayLabelSingular = cmp.Or(def.Origin.One, strings.ToLower(def.Origin.Label)) + of
	def.DisplayLabelPlural = cmp.Or(def.Origin.Many, def.Origin.One, strings.ToLower(def.Origin.Label)) + of
	return def
}

// InProse is one of the good's names in the middle of a sentence: small letters, but for the
// name of the village that a learned good is from.
func (def *ItemKindDef) InProse(name string) string {
	if def.Learned() {
		of := ofVillage + def.Origin.VillageName
		if bare, ok := strings.CutSuffix(name, of); ok {
			return strings.ToLower(bare) + of
		}
	}
	return strings.ToLower(name)
}

// endsWithVillage reports whether term, in the form of wordsOnly, ends with the name of the
// village that a learned good is from.
func (def *ItemKindDef) endsWithVillage(term string) bool {
	return def.Learned() && strings.HasSuffix(term, " "+wordsOnly(ofVillage+def.Origin.VillageName))
}

// Learned reports whether this is a good of another village.
func (def *ItemKindDef) Learned() bool { return def != nil && def.Origin != nil }

// somebodyHas reports whether anybody who is in the village has one, on him or in his shop.
func (w *World) somebodyHas(kind ItemKind) bool {
	for _, a := range w.Actors {
		if a != nil && a.Goods.Count(kind) > 0 {
			return true
		}
	}
	for _, o := range w.VillageObjects {
		if o != nil && o.Store != nil && o.Store.Goods.Count(kind) > 0 {
			return true
		}
	}
	return false
}

// SomebodyHas is World.somebodyHas on the snapshot.
func (s *Snapshot) SomebodyHas(kind ItemKind) bool {
	for _, a := range s.Actors {
		if a != nil && (a.Goods.Count(kind) > 0 || a.Shelved.Count(kind) > 0) {
			return true
		}
	}
	return false
}

// mayBeNamed reports whether a learned good can be named for something new. An entry stays when
// the last pie is eaten. Were its name good for ever, people would make offers for a thing that
// nobody has, again and again (LLM-1043). While one is on offer or owed, it is still a thing here.
func (w *World) mayBeNamed(kind ItemKind) bool {
	if w.somebodyHas(kind) {
		return true
	}
	for _, q := range w.Quotes {
		if q != nil && q.State == SceneQuoteStateActive && slices.ContainsFunc(q.Lines, func(l QuoteLine) bool { return l.ItemKind == kind }) {
			return true
		}
	}
	for _, o := range w.Orders {
		if o != nil && o.State == OrderStateReady && o.Item == kind {
			return true
		}
	}
	return false
}

// NamedLike finds a kind other than def that has one of def's names, so that nobody could say which
// of the two he means. "" if there is none. learnedOnly leaves our own goods out.
func NamedLike(kinds map[ItemKind]*ItemKindDef, def ItemKindDef, learnedOnly bool) ItemKind {
	names := func(d *ItemKindDef) []string {
		return []string{d.DisplayLabel, d.DisplayLabelSingular, d.DisplayLabelPlural}
	}
	for kind, other := range kinds {
		if kind == def.Name || other == nil || learnedOnly && !other.Learned() {
			continue
		}
		for _, name := range names(&def) {
			if name != "" && slices.ContainsFunc(names(other), func(n string) bool { return strings.EqualFold(n, name) }) {
				return kind
			}
		}
	}
	return ""
}

// resolveLearnedGood finds a good of another village by what somebody calls it. matches compares
// the words, and may says which entries count. A plain "eel pie" will do instead of "eel pie of
// Beverly" when it can mean one of them only.
func resolveLearnedGood(w *World, matches func(form string) bool, may func(ItemKind) bool) (ItemKind, bool) {
	var full, plain []ItemKind
	for kind, def := range w.ItemKinds {
		switch {
		case !def.Learned():
		case slices.ContainsFunc([]string{string(kind), def.DisplayLabel, def.DisplayLabelSingular, def.DisplayLabelPlural}, matches):
			if may(kind) {
				full = append(full, kind)
			}
		case slices.ContainsFunc([]string{def.Origin.Label, def.Origin.One, def.Origin.Many}, matches):
			if may(kind) {
				plain = append(plain, kind)
			}
		}
	}
	for _, found := range [][]ItemKind{full, plain} {
		if len(found) == 1 {
			return found[0], true
		}
		if len(found) > 1 {
			return "", false // it could be another one than he means
		}
	}
	return "", false
}
