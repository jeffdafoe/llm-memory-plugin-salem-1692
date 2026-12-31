package sim

import (
	"log"
	"regexp"
	"strings"
)

// item_name_resolve.go — resolving the item name an NPC types into a tool
// argument (LLM-1043).
//
// The catalog is fixed reference data: a name that does not resolve is an
// error the tool returns to the model, and the engine never adds a kind for it.
// (Before LLM-1043 the consume / scene_quote / pay_items sites minted an inert
// "unknown"-category kind instead. A minted row made the name valid everywhere
// resolveItemKind runs, so the pay_with_item buy path then accepted offers for
// goods no seller could fill — the live `room` loop.)
//
// What remains of that design is a trace: each unknown name writes one log line
// (actor, tool, name), so the names NPCs reach for stay visible without
// touching the catalog.

var (
	// itemNameLeadingFillerRe strips a leading article or vague-quantity phrase
	// the model tends to put in front of a good's name, so "a pinch of salt"
	// and "salt" give the same key. The longer "<x> of" phrases come before the
	// bare articles in the alternation, so the regex cannot strip just "a " and
	// leave "pinch of ...". The trailing + applies it repeatedly.
	itemNameLeadingFillerRe = regexp.MustCompile(
		`^(?:(?:a pinch of|a bit of|a piece of|a slice of|a handful of|a sprig of|a bunch of|a cup of|a glass of|a bowl of|a jar of|a pot of|a loaf of|a few|some|a|an|the)\s+)+`)

	// itemNameNonAlnumRe collapses each run of non-alphanumeric characters
	// into one underscore, which gives the snake_case shape of the catalog
	// keys (for example "dried chamomile" -> "dried_chamomile").
	itemNameNonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)
)

// normalizeItemNameKey turns free-text item naming into the shape of a catalog
// key: lowercased, leading filler stripped, non-alphanumeric runs collapsed to
// underscores, surrounding underscores trimmed.
//
//	"a pinch of Dried Chamomile" -> "dried_chamomile"
//	"a bowl of stew"             -> "stew"
//	"!?!"                        -> ""
func normalizeItemNameKey(freeText string) string {
	s := strings.ToLower(strings.TrimSpace(freeText))
	s = itemNameLeadingFillerRe.ReplaceAllString(s, "")
	s = itemNameNonAlnumRe.ReplaceAllString(s, "_")
	return strings.Trim(s, "_")
}

// resolveToolItemKind resolves an item name an actor typed into a tool
// argument. It tries resolveItemKind (key, label and counting phrases) first,
// then the normalized key, which catches what the label passes miss: a quantity
// phrase in front ("a pinch of salt") or a multi-word key written with spaces
// ("dried chamomile" for dried_chamomile). The second pass is a LOOKUP only.
// On a miss it logs the name (logUnknownItemName) and returns ("", false); the
// caller returns its own unknown-item error to the model.
//
// Used at the goods-naming tool sites that used to mint: consume, the
// scene_quote lines, and the pay_items goods (pay_with_item, counter_pay, give,
// solicit_work, offer_work). The pay_with_item buy path keeps the plain
// resolveItemKind it always used, plus its own log line.
func resolveToolItemKind(w *World, actorID ActorID, tool, name string) (ItemKind, bool) {
	if kind, ok := resolveItemKind(w, name); ok {
		return kind, true
	}
	if key := normalizeItemNameKey(name); key != "" {
		if _, ok := w.ItemKinds[ItemKind(key)]; ok {
			return ItemKind(key), true
		}
	}
	// The key of a learned good is never typed, so its names are compared once more without what
	// stands before them: "a slice of eel pie of Beverly".
	bare := strings.TrimSpace(itemNameLeadingFillerRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), ""))
	same := func(form string) bool { return bare != "" && strings.EqualFold(form, bare) }
	if kind, ok := resolveLearnedGood(w, same, w.mayBeNamed); ok {
		return kind, true
	}
	logUnknownItemName(actorID, tool, name)
	return "", false
}

// logUnknownItemNames logs every name in names that matches nothing, for a
// list the caller is about to reject on an earlier miss: the reject returns at
// the first unknown name, but each unknown name still gets its trace line.
// Coin and labor tokens are skipped — the list sites steer those before any
// lookup, so they are not names an NPC reached for as goods.
func logUnknownItemNames(w *World, actorID ActorID, tool string, names []string) {
	for _, name := range names {
		if IsCoinToken(name) || isLaborToken(name) {
			continue
		}
		resolveToolItemKind(w, actorID, tool, name)
	}
}

// logUnknownPayItemNames is logUnknownItemNames over a goods list.
func logUnknownPayItemNames(w *World, actorID ActorID, tool string, items []PayItemInput) {
	names := make([]string, 0, len(items))
	for _, pi := range items {
		names = append(names, pi.Item)
	}
	logUnknownItemNames(w, actorID, tool, names)
}

// logUnknownItemName writes the one trace line for an item name that matched
// nothing in the catalog. It is the only record of the names NPCs reach for:
// no table, no counter (LLM-1043). %q keeps a name with odd characters on one
// readable line.
func logUnknownItemName(actorID ActorID, tool, name string) {
	log.Printf("sim/items: unknown item name actor=%s tool=%s name=%q", actorID, tool, name)
}
