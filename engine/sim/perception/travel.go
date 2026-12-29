package perception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// travel.go — "## A journey to another village" (LLM-1551): what a villager reads on a day on
// which he could go to another village, and while he walks to the sign to do so.
//
// When that is, the world decides (sim/travel.go). The tool travel is offered exactly while
// Offers is not empty.

// TravelView is the section. nil on nearly all days, and always in a village without a road sign.
type TravelView struct {
	Offers []TravelChoice
	// Shop is his place, with its article, when nobody else keeps it while he is gone.
	Shop string
	// Plan is the journey for which he is on the way to the sign. Offers is empty then.
	Plan *sim.TravelPlan
	Road string // of Plan, "Beverly road"
}

// TravelChoice is one village to which he could go.
type TravelChoice struct {
	Village   string
	MaxNights int
	Road      RoadView // as he knows it, as in "## The roads to other villages"
	// Knows is up to travelNames people of that village whom he knows, by their full names, and
	// CameBack the neighbors who were there not long ago.
	Knows    []string
	CameBack []AwayNeighborView
}

const travelNames = 3

// Offered reports whether he can choose a journey on this turn.
func (v *TravelView) Offered() bool { return v != nil && len(v.Offers) > 0 }

// buildTravel reads who is with him and what waits for his answer, so Build must call it after
// those are set.
func buildTravel(snap *sim.Snapshot, a *sim.ActorSnapshot, p *Payload) *TravelView {
	if plan := a.TravelPlan; plan != nil {
		// Somebody calls him: then he reads of that alone. He can go there, and the plan is over,
		// or go on to the sign, where he is turned back.
		if p.CourtQuestion != nil || p.CourtCall.HoldsTurn() || p.SummonsForYou != nil {
			return nil
		}
		v := &TravelView{Plan: plan}
		if sign := snap.VillageObjects[plan.Sign]; sign != nil {
			v.Road = sign.DisplayName
		}
		return v
	}
	// Somebody waits for an answer, or he is sent for: that first. While the court calls him, the
	// world offers him nothing (keptFromLeaving).
	if len(a.Travel) == 0 || len(PendingPayOffers(*p)) > 0 || len(PendingLaborOffers(*p)) > 0 || len(PendingGiftsForMe(*p)) > 0 ||
		p.CourtQuestion != nil || p.AtCourt || p.SummonsForYou != nil || sim.DegeneracyThinned(a) {
		return nil
	}
	v := &TravelView{}
	if st := snap.Structures[a.WorkStructureID]; st != nil && a.WorkStructureID != a.HomeStructureID && keepsAlone(snap, a) {
		v.Shop = sim.WithDefiniteArticle(sanitizeInline(st.DisplayName))
	}
	namesake := map[string]bool{} // of whoever is with him: see homecoming.go
	for _, m := range withHim(p.Surroundings) {
		if other := snap.Actors[m.ID]; other != nil {
			namesake[other.DisplayName] = true
		}
	}
	for _, o := range a.Travel {
		c := TravelChoice{Village: o.Village, MaxNights: o.MaxNights, Road: RoadView{Road: o.Village + " road"}}
		for _, sign := range sim.RoadSigns(snap.VillageObjects) {
			for _, id := range sign.LeadsTo {
				if id == o.VillageID {
					c.Road.Side = sim.RoadDirection(snap.Terrain, sign)
				}
			}
		}
		if news, heard := a.RoadNews[o.VillageID]; heard {
			c.Road.Heard, c.Road.Told, c.Road.When = true, news.Told, sightingWhen(snap, news.AsOf)
		}
		for _, other := range snap.Away {
			if g := other.Guest; g != nil && g.VillageID == o.VillageID && a.Relationships[other.ID] != nil &&
				!namesake[other.BareName()] && len(c.Knows) < travelNames {
				c.Knows = append(c.Knows, sanitizeInline(other.DisplayName))
			}
		}
		for _, id := range slices.Sorted(maps.Keys(snap.Actors)) {
			other := snap.Actors[id]
			visit := other.LastVisit()
			if _, known := a.Acquaintances[other.DisplayName]; other == a || !known || visit == nil || visit.VillageID != o.VillageID || len(c.CameBack) >= travelNames {
				continue
			}
			c.CameBack = append(c.CameBack, AwayNeighborView{Name: sanitizeInline(other.DisplayName), When: calendarWhen(snap, visit.Ended)})
		}
		v.Offers = append(v.Offers, c)
	}
	return v
}

// keepsAlone reports whether nobody else in the village works at his place.
func keepsAlone(snap *sim.Snapshot, a *sim.ActorSnapshot) bool {
	for _, other := range snap.Actors {
		if other != nil && other != a && other.WorkStructureID == a.WorkStructureID {
			return false
		}
	}
	return true
}

func renderTravel(b *strings.Builder, v *TravelView) {
	if v == nil {
		return
	}
	b.WriteString("## A journey to another village\n")
	if p := v.Plan; p != nil {
		if p.AtSign.IsZero() {
			fmt.Fprintf(b, "You have made up your mind to go to %s and stay there for %s. You are walking to the signpost of the %s, where the journey begins.\n\n",
				sanitizeInline(p.Village), nightsInWords(p.Nights), sanitizeInline(v.Road))
			return
		}
		fmt.Fprintf(b, "You stand at the signpost of the %s, about to set out for %s and to stay there for %s. There is nothing more to do here: call done() and wait a moment.\n\n",
			sanitizeInline(v.Road), sanitizeInline(p.Village), nightsInWords(p.Nights))
		return
	}
	villages := make([]string, len(v.Offers))
	for i, o := range v.Offers {
		villages[i] = sanitizeInline(o.Village)
	}
	fmt.Fprintf(b, "It has been on your mind today that you could go and see %s for once: how people live there, and what news they have.\n", strings.Join(villages, " or "))
	for _, o := range v.Offers {
		fmt.Fprintf(b, "- The %s leaves the village to the %s. ", sanitizeInline(o.Road.Road), o.Road.Side)
		switch {
		case !o.Road.Heard:
			b.WriteString("You have not heard that anything is wrong with it; one sees that at the signpost there.")
		case o.Road.Told:
			fmt.Fprintf(b, "You were told that it is open: somebody saw it at its signpost %s.", sightingWhenPhrase(o.Road.When))
		default:
			fmt.Fprintf(b, "You saw at its signpost %s that it is open.", sightingWhenPhrase(o.Road.When))
		}
		if len(o.Knows) > 0 {
			fmt.Fprintf(b, " You know %s.", joinAnd(o.Knows))
		}
		for _, n := range o.CameBack {
			fmt.Fprintf(b, " %s was there, and came home %s.", n.Name, sightingWhenPhrase(n.When))
		}
		fmt.Fprintf(b, " Your purse should be enough for a bed and meals in %s for %s.\n", sanitizeInline(o.Village), upToNights(o.MaxNights))
	}
	b.WriteString("No order and no promised work waits for you here today.")
	if v.Shop != "" {
		fmt.Fprintf(b, " While you are gone nobody keeps %s.", v.Shop)
	}
	b.WriteString(" You can go today or let it be; the road will be there another day too. " +
		"If you want to go, call travel with the village and the number of nights.\n\n")
}

func nightsInWords(n int) string {
	switch n {
	case 1:
		return "one night"
	case 2:
		return "two nights"
	case 3:
		return "three nights"
	}
	return fmt.Sprintf("%d nights", n)
}

func upToNights(n int) string {
	if n == 1 {
		return "one night"
	}
	return "up to " + nightsInWords(n)
}

// backWhen is when somebody on a journey means to be home, "tomorrow": the day after his last
// night. "" when it is not known.
func backWhen(snap *sim.Snapshot, since time.Time, nights int) string {
	loc := snap.VillageLocation
	if loc == nil || nights < 1 {
		return ""
	}
	// Both dates at midnight UTC, where each day has 24 hours.
	day := func(t time.Time) time.Time {
		y, m, d := t.In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	back := day(since).AddDate(0, 0, nights)
	switch days := int(back.Sub(day(snap.PublishedAt)) / (24 * time.Hour)); {
	case days < 0:
		return "before now"
	case days == 0:
		return "today"
	case days == 1:
		return "tomorrow"
	}
	return "on " + back.Weekday().String()
}
