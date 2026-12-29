package perception

import (
	"fmt"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// away.go — "## Away from the village" (LLM-1542).
//
// A neighbor on a journey is in none of the lists that a prompt is made of: not at his
// work, not among the sellers, not on the road. So nothing sends anybody to him, but
// nothing explains it either: the one who wants flour stands before a shut store. The
// line says who is gone, since when, and which place has no keeper for it.
//
// It is for a resident who knows him by name. In a village of this size everybody hears
// of it. A traveler has nobody to miss.

// AwayNeighborView is one neighbor on a journey.
type AwayNeighborView struct {
	Name string
	When SightingWhen
	// Place is the workplace that nobody keeps while he is gone, with its article; ""
	// when he has none or somebody else works there.
	Place string
	// Village and Nights are where the journey goes and for how long, and Back when that is
	// over (LLM-1551). "" without another village.
	Village, Back string
	Nights        int
}

func buildAwayNeighbors(snap *sim.Snapshot, subject *sim.ActorSnapshot) []AwayNeighborView {
	if subject == nil || subject.VisitorState != nil || (subject.Kind != sim.KindNPCStateful && subject.Kind != sim.KindNPCShared) {
		return nil
	}
	var out []AwayNeighborView
	for _, gone := range snap.Away {
		if _, known := subject.Acquaintances[gone.DisplayName]; !known || gone.Status != sim.AwayTraveling {
			continue
		}
		v := AwayNeighborView{Name: sanitizeInline(gone.DisplayName), When: sightingWhen(snap, gone.Since)}
		if t := gone.Trip; t != nil && t.VillageName != "" {
			v.Village, v.Nights, v.Back = sanitizeInline(t.VillageName), t.Nights, backWhen(snap, gone.Since, t.Nights)
		}
		if st := snap.Structures[gone.WorkStructureID]; st != nil && !hasWorker(snap, st.ID) {
			if name := sanitizeInline(st.DisplayName); name != "" {
				v.Place = sim.WithDefiniteArticle(name)
			}
		}
		out = append(out, v)
	}
	return out
}

func hasWorker(snap *sim.Snapshot, at sim.StructureID) bool {
	for _, a := range snap.Actors {
		if a != nil && a.WorkStructureID == at {
			return true
		}
	}
	return false
}

func renderAwayNeighbors(b *strings.Builder, away []AwayNeighborView) {
	if len(away) == 0 {
		return
	}
	b.WriteString("## Away from the village\n")
	for _, v := range away {
		switch {
		case v.Village == "":
			fmt.Fprintf(b, "- %s left the village %s and is not back yet.", v.Name, sightingWhenPhrase(v.When))
		case v.Back == "":
			fmt.Fprintf(b, "- %s left for %s %s and is not back yet.", v.Name, v.Village, sightingWhenPhrase(v.When))
		default:
			fmt.Fprintf(b, "- %s left for %s %s, to stay there for %s, and is expected back %s.", v.Name, v.Village, sightingWhenPhrase(v.When), nightsInWords(v.Nights), v.Back)
		}
		if v.Place != "" {
			fmt.Fprintf(b, " Until then nobody keeps %s.", v.Place)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}
