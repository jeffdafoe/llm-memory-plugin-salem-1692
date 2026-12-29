package perception

import (
	"fmt"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// homecoming.go — LLM-1550: what a villager reads at home in the days after a visit to another
// village.
//
// His dream and his notes know of the journey, but he does not look there when a neighbor asks
// him where he was. In the trials three villagers who share an agent made up a journey in 15 of
// 15 answers, and with the line that he came home alone the people in 15 of 15. With the line
// and what he thinks of the people whom he met, 15 of 15 were true.
//
// Only for some days: an old matter that stays in the prompt comes back in every talk
// (LLM-1403). After that he has it in his notes, and what he thinks of somebody when they meet
// again.

const (
	// homecomingDays is on how many dates he reads it, the one on which he came home included.
	homecomingDays = 3
	// homecomingPeople is the most people in it, those with whom he had most to do.
	homecomingPeople = 8
)

// HomecomingView is the section. nil for everybody who was not away in the last days.
type HomecomingView struct {
	Home    string // his own village
	Village string // where he was
	When    SightingWhen
	Dealt   []RelationshipPeerView // those of whom he has an impression
	Met     []string               // the others whom he met
}

// buildHomecoming is pure over the snapshot.
func buildHomecoming(snap *sim.Snapshot, a *sim.ActorSnapshot) *HomecomingView {
	v := a.LastVisit()
	if v == nil || snap == nil || snap.PublishedAt.Before(v.Ended.Add(-time.Minute)) {
		return nil
	}
	when := calendarWhen(snap, v.Ended)
	if when.DaysAgo >= homecomingDays {
		return nil
	}
	out := &HomecomingView{Home: sim.VillageNameOr(snap.VillageName), Village: v.VillageName, When: when}
	met := a.MetOn(v, snap)
	for _, p := range met[:min(len(met), homecomingPeople)] {
		if p.Impression != "" {
			out.Dealt = append(out.Dealt, RelationshipPeerView{PeerID: p.ID, PeerName: p.Name, SummaryText: p.Impression})
		} else {
			out.Met = append(out.Met, sanitizeInline(p.Name))
		}
	}
	return out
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
			fmt.Fprintf(b, "- %s: %s\n", sanitizeInline(p.PeerName), sanitizeInline(p.SummaryText))
		}
		if len(v.Met) > 0 {
			fmt.Fprintf(b, "You also met %s there.\n", joinAnd(v.Met))
		}
	}
	b.WriteString("\n")
}
