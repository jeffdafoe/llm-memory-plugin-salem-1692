package perception

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// homecoming.go — LLM-1550: what a villager reads at home in the days after a visit to another
// village.
//
// His dream and his notes know of the journey, but he does not look there when a neighbor asks
// him where he was: in 90 trials he called recall not once. Without this text he made up a
// journey (15 of 15). With the line that he came home he made up the people, and with their
// names alone what they had dealt. So he reads what he thinks of each of them, or, where he has
// no impression, the deals themselves.
//
// The people there have the names of his neighbors. When Hannah Boggs of Salem asked, 8 of 45
// answers thanked HER for the porridge of Hannah Boggs of Beverly. With the words that this is
// another woman, and her full name in the impression too, it was 0 of 60.
//
// Only for some days: an old matter that stays in the prompt comes back in every talk
// (LLM-1403). After that he has it in his notes, and what he thinks of somebody when they meet
// again.

const (
	// homecomingDays is on how many dates he reads it, the one on which he came home included.
	homecomingDays = 3
	// homecomingPeople is the most people in it, those with whom he had most to do.
	homecomingPeople = 8
	// homecomingDeals is the most deals with one of them, the last ones.
	homecomingDeals = 3
)

// HomecomingView is the section. nil for everybody who was not away in the last days.
type HomecomingView struct {
	Home    string // his own village
	Village string // where he was
	When    SightingWhen
	Dealt   []HomecomingPeer
	Met     []string // the others whom he met
	// Here are those who have the name of somebody who is with him now.
	Here []HomecomingNamesake
}

// HomecomingPeer is somebody with whom he had to do there.
type HomecomingPeer struct {
	Name string // with the village
	// Namesake is the neighbor at home who has the same name, or "" when nobody has it. Own:
	// it is his own name.
	Namesake string
	Own      bool
	Says     string // his impression, or what they dealt
}

// HomecomingNamesake is somebody there whose name a neighbor has who is with him now. What they
// dealt is not in the text.
type HomecomingNamesake struct {
	Name, Neighbor string
	Dealt          bool // false: he only met him
}

// buildHomecoming is pure over the snapshot. present is who is with him.
func buildHomecoming(snap *sim.Snapshot, a *sim.ActorSnapshot, present []HuddleMember) *HomecomingView {
	v := a.LastVisit()
	if v == nil || snap == nil || snap.PublishedAt.Before(v.Ended.Add(-time.Minute)) {
		return nil
	}
	when := calendarWhen(snap, v.Ended)
	if when.DaysAgo >= homecomingDays {
		return nil
	}
	neighbors := map[string]bool{}
	for _, p := range snap.Actors {
		if p != nil && p.Guest == nil {
			neighbors[p.DisplayName] = true
		}
	}
	for _, p := range snap.Away {
		if p.Guest == nil {
			neighbors[p.DisplayName] = true
		}
	}
	here := map[string]bool{}
	for _, m := range present {
		if p := snap.Actors[m.ID]; p != nil && p.Guest == nil {
			here[p.DisplayName] = true
		}
	}
	out := &HomecomingView{Home: sim.VillageNameOr(snap.VillageName), Village: v.VillageName, When: when}
	met := a.MetOn(v, snap)
	for _, p := range met[:min(len(met), homecomingPeople)] {
		if here[p.Bare] {
			out.Here = append(out.Here, HomecomingNamesake{sanitizeInline(p.Name), sanitizeInline(p.Bare), p.Impression != "" || len(p.Deals) > 0})
			continue
		}
		peer := HomecomingPeer{Name: sanitizeInline(p.Name), Says: fullNameIn(sanitizeInline(p.Impression), p.Bare, p.Name)}
		if p.Impression == "" {
			peer.Says = sanitizeInline(strings.Join(p.Deals[max(0, len(p.Deals)-homecomingDeals):], " "))
		}
		if peer.Says == "" {
			out.Met = append(out.Met, peer.Name)
			continue
		}
		if peer.Own = p.Bare == a.DisplayName; !peer.Own && neighbors[p.Bare] {
			peer.Namesake = sanitizeInline(p.Bare)
		}
		out.Dealt = append(out.Dealt, peer)
	}
	return out
}

// fullNameIn puts the village behind the name in an impression, which often leaves it out.
func fullNameIn(text, bare, full string) string {
	if text == "" || bare == "" || bare == full {
		return text
	}
	name := regexp.MustCompile(`\b` + regexp.QuoteMeta(bare) + `\b( of \p{Lu})?`)
	return name.ReplaceAllStringFunc(text, func(found string) string {
		if found != bare {
			return found // it has a village
		}
		return full
	})
}

func renderHomecoming(b *strings.Builder, v *HomecomingView) {
	if v == nil {
		return
	}
	fmt.Fprintf(b, "You came home to %s %s, from your visit to %s.", v.Home, sightingWhenPhrase(v.When), v.Village)
	if len(v.Dealt) == 0 && len(v.Met) > 0 {
		fmt.Fprintf(b, " There you met %s.", joinAnd(v.Met))
	}
	b.WriteString("\n")
	if len(v.Dealt) > 0 {
		b.WriteString("The people you dealt with there:\n")
		for _, p := range v.Dealt {
			who := p.Name
			switch {
			case p.Own:
				who += ", who only has your name"
			case p.Namesake != "":
				who += ", who is not your neighbor " + p.Namesake
			}
			fmt.Fprintf(b, "- %s: %s\n", who, p.Says)
		}
		if len(v.Met) > 0 {
			fmt.Fprintf(b, "You also met %s there.\n", joinAnd(v.Met))
		}
	}
	for i, p := range v.Here {
		you := "You also"
		if i == 0 && len(v.Dealt) == 0 && len(v.Met) == 0 {
			you = "You"
		}
		did := "met"
		if p.Dealt {
			did = "dealt with"
		}
		fmt.Fprintf(b, "%s %s %s there, who only has the name of the %s who is with you now.\n", you, did, p.Name, p.Neighbor)
	}
	b.WriteString("\n")
}
