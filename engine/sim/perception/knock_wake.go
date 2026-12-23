package perception

import (
	"fmt"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// knock_wake.go — LLM-18. The page of a keeper whom a knock got out of bed: what woke
// them, the hour, and who stands at the door. It says what may be done about it and
// leaves the choice open. The rooms and the price are in "## Your inn", and the way back
// to bed is in the turn_in cue.

// KnockWakeView is "## A knock at the door". nil for everybody who is not up for a knock.
type KnockWakeView struct {
	// HouseName is the house the keeper was asleep in.
	HouseName string
	// Hour is the village clock in words, "" when the snapshot has none.
	Hour string
	// AtDoor are the labels of those who stand outside at the door and talk with the
	// keeper: a name only for somebody the keeper knows.
	AtDoor []string
	// Inside are the guests who have come in and hold a room here now.
	Inside []string
	// Full is true when the house has no room left to let.
	Full bool
}

// buildKnockWake returns the view, or nil. Pure over the snapshot. members is the
// keeper's conversation; the ones who stand at the door are marked, so that the company
// line does not read as if they were in the room. inn is the keeper's own vacancy view,
// nil when nobody is there to hear of it.
func buildKnockWake(snap *sim.Snapshot, a *sim.ActorSnapshot, members []HuddleMember, inn *KeeperLodgingView) *KnockWakeView {
	if snap == nil || a == nil || a.UpForKnock == nil || a.InsideStructureID != a.UpForKnock.Structure {
		return nil
	}
	sid := a.UpForKnock.Structure
	v := &KnockWakeView{HouseName: "the house"}
	if label, ok := sim.ResolveStructureLabel(snap, sid); ok {
		v.HouseName = sim.WithDefiniteArticle(label)
	}
	if snap.LocalMinuteOfDay != nil {
		v.Hour = sim.ClockHourProse(*snap.LocalMinuteOfDay)
	}
	for i := range members {
		other := snap.Actors[members[i].ID]
		if other == nil {
			continue
		}
		label := descriptorLabel(members[i].DisplayName, members[i].Role, members[i].Acquainted)
		switch {
		case other.InsideStructureID == "":
			members[i].AtYourDoor = true
			v.AtDoor = append(v.AtDoor, label)
		case other.Kind == sim.KindPC && lodgesAt(snap, other, sid):
			v.Inside = append(v.Inside, label)
		}
	}
	v.Full = inn != nil && inn.RoomsAvailable == 0
	return v
}

// lodgesAt reports whether a holds a paid room in the structure now.
func lodgesAt(snap *sim.Snapshot, a *sim.ActorSnapshot, sid sim.StructureID) bool {
	for _, ra := range a.RoomAccess {
		if !sim.IsActiveLedgerGrant(ra, snap.PublishedAt) {
			continue
		}
		if s := sim.StructureForRoom(snap, ra.RoomID); s != nil && s.ID == sid {
			return true
		}
	}
	return false
}

// renderKnockWake writes the scene.
func renderKnockWake(b *strings.Builder, v *KnockWakeView) {
	if v == nil {
		return
	}
	b.WriteString("## A knock at the door\n")
	fmt.Fprintf(b, "You were asleep at %s, and a knock at the door woke you.", sanitizeInline(v.HouseName))
	if v.Hour != "" {
		fmt.Fprintf(b, " It is %s.", v.Hour)
	}
	b.WriteString(" The house is shut, and you are up only to see who is there.")
	switch {
	case len(v.AtDoor) > 0:
		stands := "stands"
		if len(v.AtDoor) > 1 {
			stands = "stand"
		}
		fmt.Fprintf(b, " %s %s outside.", capitalizeFirst(joinNames(v.AtDoor)), stands)
		if v.Full {
			b.WriteString(" Every room you let is taken, so there is no bed to offer. You may hear them out and send them on their way.")
		} else {
			b.WriteString(" You may hear them out, and let them a room or send them away, as you see fit.")
		}
	case len(v.Inside) > 0:
		has := "has"
		if len(v.Inside) > 1 {
			has = "have"
		}
		fmt.Fprintf(b, " %s %s a room here now and can find the way up alone.", capitalizeFirst(joinNames(v.Inside)), has)
	default:
		b.WriteString(" Nobody is at the door any more.")
	}
	b.WriteString("\n\n")
}
