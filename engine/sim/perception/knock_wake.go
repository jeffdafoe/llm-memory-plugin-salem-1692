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
	// AtDoor are the labels of those who stand outside at the door without a room and talk
	// with the keeper: a name only for somebody the keeper knows.
	AtDoor []string
	// Lodged are the guests who hold a room here now, at the door still or already inside.
	Lodged []string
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
		outside := other.InsideStructureID == ""
		members[i].AtYourDoor = outside
		switch {
		case other.Kind == sim.KindPC && lodgesAt(snap, other, sid):
			v.Lodged = append(v.Lodged, label)
		case outside:
			v.AtDoor = append(v.AtDoor, label)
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
	if len(v.Lodged) > 0 {
		has := "has"
		if len(v.Lodged) > 1 {
			has = "have"
		}
		fmt.Fprintf(b, " %s %s a room here now and may go up to it at any time.", capitalizeFirst(joinNames(v.Lodged)), has)
	}
	if len(v.AtDoor) > 0 {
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
	}
	if len(v.Lodged) == 0 && len(v.AtDoor) == 0 {
		b.WriteString(" Nobody is at the door any more.")
	}
	b.WriteString("\n\n")
}
