package perception

import (
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// traveler.go — LLM-1549: what the home of a villager adds to his prompt while he is in
// another village. The rest is written there, from what that village sees (guest_scene.go).
// These two sections are the same as in his own village, in his own names, and the other
// village never gets them.

// TravelerSelf is "## Who you are", for a villager who shares his agent. For one with an
// agent of his own it is "": that agent knows who he is.
func TravelerSelf(a *sim.ActorSnapshot) string {
	var b strings.Builder
	renderNarrativeState(&b, buildNarrativeState(a))
	return strings.TrimRight(b.String(), "\n")
}

// TravelerRemembers is "## What you remember of those here", for a villager who shares his
// agent, or "". near are the names of the people near him as he knows them, which are the
// names of our own world: "John Ellis of Beverly" is a guest whom we had, and "John Ellis"
// is our own.
func TravelerRemembers(snap *sim.Snapshot, a *sim.ActorSnapshot, near []string) string {
	var here []HuddleMember
	add := func(id sim.ActorID, name string) {
		if name != "" && slices.Contains(near, name) && a.Relationships[id] != nil {
			here = append(here, HuddleMember{ID: id, DisplayName: name})
		}
	}
	for id, p := range snap.Actors {
		if p != nil {
			add(id, p.DisplayName)
		}
	}
	for _, p := range snap.Away {
		if snap.Actors[p.ID] == nil {
			add(p.ID, p.DisplayName)
		}
	}
	slices.SortFunc(here, func(x, y HuddleMember) int { return strings.Compare(string(x.ID), string(y.ID)) })
	var b strings.Builder
	renderRelationships(&b, buildRelationships(a, here, nil))
	return strings.TrimRight(b.String(), "\n")
}
