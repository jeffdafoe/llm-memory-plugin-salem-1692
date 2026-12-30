package perception

import (
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// own_corn.go — LLM-1623. What a farmer reads about his corn, at his post: how the field
// stands at this time of the year, and how full the crib is. Corn is sown once and cut once,
// so he must know that what he sells in March has to last until the autumn. It asks for
// nothing and names no tool: taking corn from the crib is the forage cue's (forage.go).

// OwnCornView is that knowledge.
type OwnCornView struct {
	Month time.Month // the village's
	// Full is how full the crib is, in quarters, by the same edges as its pictures: 0 is
	// empty, 1 holds anything at all, 4 is more than three quarters.
	Full int
	// Standing is how many of all his Shocks still wait to be husked (sim.Shocks).
	Standing, Shocks int
}

// buildOwnCorn is nil without both a field of the farmer's own that follows the year and a
// store of corn of his own that shows how full it is.
func buildOwnCorn(snap *sim.Snapshot, actorID sim.ActorID) *OwnCornView {
	month, _ := snap.VillageMonthDay()
	if month == 0 || actorID == "" {
		return nil
	}
	field, have, room := false, 0, 0
	for _, obj := range snap.VillageObjects {
		if obj == nil || obj.OwnerActorID != actorID {
			continue
		}
		asset := snap.Assets[obj.AssetID]
		switch {
		case asset == nil:
		case sim.FollowsTheYear(asset):
			field = true
		case sim.ShowsItsStore(asset):
			for _, r := range obj.Refreshes {
				if r != nil && r.IsFinite() && r.GatherItem == sim.CornItem && r.MaxQuantity != nil {
					have += max(0, *r.AvailableQuantity)
					room += *r.MaxQuantity
				}
			}
		}
	}
	if !field || room <= 0 {
		return nil
	}
	v := &OwnCornView{Month: month, Full: (min(have, room)*4 + room - 1) / room}
	v.Standing, v.Shocks = sim.Shocks(snap.VillageObjects, snap.Assets, actorID)
	return v
}

func renderOwnCorn(b *strings.Builder, v *OwnCornView) {
	if v == nil {
		return
	}
	harvest := false
	b.WriteString("## Your corn\n")
	switch v.Month {
	case time.April, time.May:
		b.WriteString("The corn is sown, and the first shoots stand in their rows.")
	case time.June:
		b.WriteString("The corn stands knee-high.")
	case time.July, time.August:
		b.WriteString("The corn stands taller than a man, and the ears are filling.")
	case time.September, time.October, time.November:
		harvest = true
		switch {
		case v.Shocks > 0 && v.Standing == 0:
			b.WriteString("No shocks stand in the field any more, only stubble.")
		case v.Standing*2 < v.Shocks:
			b.WriteString("Most of the shocks are husked, and only a few still stand in the field.")
		case v.Standing < v.Shocks:
			b.WriteString("You have begun to husk the shocks, and many of them still stand in the field.")
		default:
			b.WriteString("The corn is cut and stands in the field in shocks, drying.")
		}
	default:
		b.WriteString("The cornfield lies bare, nothing on it but stubble.")
	}
	b.WriteString([]string{
		" Your crib is empty",
		" Your crib is close to empty",
		" Your crib is less than half full",
		" Your crib is a little over half full",
		" Your crib is full of corn",
	}[v.Full])
	if harvest {
		b.WriteString(".\n\n")
		return
	}
	if v.Full == 0 {
		b.WriteString(", and there is no more until the autumn harvest.\n\n")
		return
	}
	b.WriteString(", and it has to last until the autumn harvest.\n\n")
}
