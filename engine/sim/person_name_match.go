package sim

import "strings"

// matchPersonByName resolves a person name from a tool argument against a
// caller-supplied candidate set. It is the one name matcher behind every
// counterparty argument that answers "no one named X" on a miss: pay, give,
// pay_with_item (seller and consumers), solicit_work, offer_work, and sell
// (target_buyer and consumers). The caller owns the scope (the huddle, or
// every huddle a scene observes) and any self-exclusion; this function never
// looks outside candidates, so it cannot resolve anyone who is not there.
//
// Two passes, in order:
//
//  1. Exact DisplayName, case-insensitive. This is the only pass a resident
//     can match, because a resident's DisplayName is the bare name.
//  2. Only when pass 1 finds no one: a visitor's personal name. A visitor's
//     DisplayName carries the archetype ("Daniel Holcomb the carter", built
//     in dispatchVisitorSpawn), and a model that names him as a person
//     ("Daniel Holcomb") drops the trade word (LLM-1050). The personal name
//     comes from personaNameFromDisplayName, the same cut the returner
//     promotion uses.
//
// Pass 1 wins outright, so a resident whose name equals a visitor's personal
// name resolves to the resident and the visitor fallback never runs. Inside
// either pass, two or more matches are ambiguous: money and goods must not
// move to a person picked by map order.
//
// Returns (id, true, false) on a single match, ("", false, false) on no
// match, and ("", false, true) when a pass found two or more.
func matchPersonByName(w *World, candidates []ActorID, name string) (ActorID, bool, bool) {
	target := strings.TrimSpace(name)
	if target == "" {
		return "", false, false
	}

	id, ok, ambiguous := matchPersonPass(w, candidates, target, func(a *Actor) (string, bool) {
		return a.DisplayName, true
	})
	if ok || ambiguous {
		return id, ok, ambiguous
	}

	return matchPersonPass(w, candidates, target, func(a *Actor) (string, bool) {
		if a.VisitorState == nil {
			return "", false
		}
		return personaNameFromDisplayName(a.DisplayName), true
	})
}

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
