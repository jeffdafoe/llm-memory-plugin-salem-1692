package sim

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// matchPersonByName resolves a person name from a tool argument against a
// caller-supplied candidate set. It is the one name matcher behind every
// counterparty argument that answers "no one named X" on a miss: pay, give,
// pay_with_item (seller and consumers), solicit_work, offer_work, and sell
// (target_buyer and consumers). The caller owns the scope (the huddle, or
// every huddle a scene observes) and any self-exclusion; this function never
// looks outside candidates, so it cannot resolve anyone who is not there.
//
// reader is who names the person, nil for an operator. A guest from another village
// names people by other names than those who live here (nameSaidBy, guest_names.go).
//
// Three passes, in order:
//
//  1. Exact DisplayName, case-insensitive. This is the only pass a resident
//     can match, because a resident's DisplayName is the bare name.
//  2. Only when pass 1 finds no one: a visitor's personal name. A visitor's
//     DisplayName carries the archetype ("Daniel Holcomb the carter", built
//     in dispatchVisitorSpawn), and a model that names him as a person
//     ("Daniel Holcomb") drops the trade word (LLM-1050). The personal name
//     comes from personaNameFromDisplayName, the same cut the returner
//     promotion uses.
//  3. Only when both find no one: a guest from another village, by his name
//     without the village ("Josiah Cane" for "Josiah Cane of Salem", LLM-1544).
//     Only for somebody who lives here, and only when nobody who lives here has
//     that name, here or on a journey. Otherwise a short name would slip to a
//     namesake, and the caller says so with namesakeHere (guestByShortName).
//
// Pass 1 wins outright, so a resident whose name equals a visitor's personal
// name resolves to the resident and the visitor fallback never runs. Inside
// either pass, two or more matches are ambiguous: money and goods must not
// move to a person picked by map order.
//
// Returns (id, true, false) on a single match, ("", false, false) on no
// match, and ("", false, true) when a pass found two or more.
func matchPersonByName(w *World, reader *Actor, candidates []ActorID, name string) (ActorID, bool, bool) {
	target := strings.TrimSpace(nameSaidBy(w, reader, name))
	if target == "" {
		return "", false, false
	}

	id, ok, ambiguous := matchPersonPass(w, candidates, target, func(a *Actor) (string, bool) {
		return a.DisplayName, true
	})
	if ok || ambiguous {
		return id, ok, ambiguous
	}

	id, ok, ambiguous = matchPersonPass(w, candidates, target, func(a *Actor) (string, bool) {
		if a.VisitorState == nil {
			return "", false
		}
		return personaNameFromDisplayName(a.DisplayName), true
	})
	if ok || ambiguous {
		return id, ok, ambiguous
	}
	id, ok = guestByShortName(w, reader, candidates, name)
	return id, ok, false
}

// guestByShortName is the third pass of matchPersonByName: the one guest among candidates
// whose name without his village is said. Of two with the same name it finds neither, and
// namesakeHere then gives the full names of both.
func guestByShortName(w *World, reader *Actor, candidates []ActorID, said string) (ActorID, bool) {
	said = strings.TrimSpace(said)
	// With a village behind it, also with that of this one, it is no short name: "Josiah
	// Cane of Beverly" is not Josiah Cane of Salem.
	if bare, _ := splitVillage(said); bare != said {
		return "", false
	}
	if (reader != nil && reader.Guest != nil) || !knowsGuests(w) || livesHereByName(w, said) {
		return "", false
	}
	id, ok, _ := matchPersonPass(w, candidates, said, func(a *Actor) (string, bool) {
		return a.BareName(), a.Guest != nil
	})
	return id, ok
}

// livesHereByName reports whether somebody who lives here has this name, with or without
// his title, in the village or on a journey.
func livesHereByName(w *World, name string) bool {
	for _, a := range w.everybody() {
		if a != nil && !a.FromElsewhere() && ActorIsDriven(a) &&
			(strings.EqualFold(a.DisplayName, name) || strings.EqualFold(withoutTitle(a), name)) {
			return true
		}
	}
	return false
}

// namesakeHere is the refusal when the person that reader named is not among candidates
// and a namesake from another village is, or nil when there is none. Call it when
// matchPersonByName found nobody.
//
// It is nil in a village that never had a guest: nobody there has a namesake.
func namesakeHere(w *World, reader *Actor, candidates []ActorID, name string) error {
	if !knowsGuests(w) {
		return nil
	}
	target := strings.TrimSpace(nameSaidBy(w, reader, name))
	bare, _ := splitVillage(target)
	var here []string
	for _, id := range candidates {
		a := w.Actors[id]
		if a == nil || a.VisitorState != nil || !strings.EqualFold(a.BareName(), bare) || slices.Contains(here, a.DisplayName) {
			continue
		}
		// Two names that differ only in the village: one of the two has one.
		if !strings.EqualFold(a.DisplayName, target) && (a.Guest != nil || bare != target) {
			here = append(here, a.DisplayName)
		}
	}
	if len(here) == 0 {
		return nil
	}
	slices.Sort(here) // the order of a Go map is random
	present, verb, other := strings.Join(here, " and "), "is", "somebody else"
	if len(here) > 1 {
		verb, other = "are", "other people"
	}
	if reader != nil && strings.EqualFold(target, reader.DisplayName) {
		return fmt.Errorf("that is your own name. %s %s here: if you mean them, say the full name", present, verb)
	}
	return fmt.Errorf("%s is not here. %s %s here, and that is %s: if you mean them, say the full name", target, present, verb, other)
}

// splitVillage takes a name apart into the person and the village, in any letter case. The
// village is "" when none is said. "John Ellis of the Inn" has none.
func splitVillage(name string) (person, village string) {
	// Looked for in the name itself: a letter can have another length in small letters.
	all := ofInAName.FindAllStringIndex(name, -1)
	if len(all) == 0 {
		return name, ""
	}
	at := all[len(all)-1]
	village = name[at[1]:]
	if village == "" || strings.HasPrefix(strings.ToLower(village), "the ") {
		return name, ""
	}
	if _, err := ParseVillageName(strings.ToUpper(village[:1]) + village[1:]); err != nil {
		return name, ""
	}
	return name[:at[0]], village
}

var ofInAName = regexp.MustCompile(`(?i) of `)

// matchPersonPass runs one pass of matchPersonByName. nameOf returns the name
// a candidate answers to in this pass, and false when the candidate takes no
// part in it (a resident in the visitor pass).
func matchPersonPass(w *World, candidates []ActorID, target string, nameOf func(*Actor) (string, bool)) (ActorID, bool, bool) {
	var found ActorID
	for _, id := range candidates {
		a, ok := w.Actors[id]
		if !ok {
			continue
		}
		n, takesPart := nameOf(a)
		if !takesPart || !strings.EqualFold(n, target) {
			continue
		}
		// found != id: the same actor listed twice (the scene caller joins
		// several huddles' members) is one person, not an ambiguity.
		if found != "" && found != id {
			return "", false, true
		}
		found = id
	}
	if found == "" {
		return "", false, false
	}
	return found, true, false
}

// huddleMemberIDs returns the members of one huddle as a slice for
// matchPersonByName, leaving out exclude (the caller, for the tools that
// cannot target yourself). Pass "" to keep everyone. Nil when the huddle has
// no member index. The Magistrate is never among them: these are the people a
// trade, a gift or a hire can name, and he does none of it (LLM-1323).
func huddleMemberIDs(w *World, huddleID HuddleID, exclude ActorID) []ActorID {
	members, ok := w.actorsByHuddle[huddleID]
	if !ok {
		return nil
	}
	out := make([]ActorID, 0, len(members))
	for id := range members {
		if id == exclude || IsMagistrateActorID(id) {
			continue
		}
		out = append(out, id)
	}
	return out
}
