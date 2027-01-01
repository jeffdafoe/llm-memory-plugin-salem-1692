package perception

import (
	"fmt"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// store_guest.go — LLM-1702. What the guest of the store room reads (sim/store_guest.go). He has no
// trade, no needs and no errand, so his prompt has none of the sections of a villager or a
// traveler: who he is, where he sits and with whom, what was said, and that he may answer.
//
// TOOL-CUE LOCKSTEP: handlers.gateTools offers him speak and done alone, on this view.

// StoreGuestView is his scene.
type StoreGuestView struct {
	Place    string   // the building's name
	InStore  bool     // at his table; else still on his way to it, or on his way out
	Company  []string // who sits or stands in there with him
	Reminder string   // sim.StoreGuestReminder
}

func buildStoreGuest(snap *sim.Snapshot, actorID sim.ActorID, a *sim.ActorSnapshot, s SurroundingsView) *StoreGuestView {
	if snap == nil || a == nil || !sim.IsStoreGuest(actorID) {
		return nil
	}
	v := &StoreGuestView{Place: s.StructureName, Reminder: sim.StoreGuestReminder(snap.Texts), InStore: sim.RoomScopeIn(snap.Structures, a.InsideStructureID, a.InsideRoomID) != 0}
	for _, group := range [][]HuddleMember{s.HuddleMembers, s.CoPresent} {
		for _, m := range group {
			v.Company = append(v.Company, descriptorLabel(m.DisplayName, m.Role, m.Acquainted))
		}
	}
	return v
}

func renderStoreGuest(b *strings.Builder, p Payload) {
	v := p.StoreGuest
	b.WriteString("## Around you\n")
	if v.InStore {
		fmt.Fprintf(b, "You sit at the table in the store room of the %s, behind an old blanket, by the light of one candle. Your tray of tiles lies on the table.", sanitizeInline(v.Place))
	} else {
		b.WriteString("You are on the road, and do not stop for long.")
	}
	if len(v.Company) > 0 {
		verb := "is"
		if len(v.Company) > 1 {
			verb = "are"
		}
		fmt.Fprintf(b, " With you %s %s.", verb, joinNames(v.Company))
		if v.InStore {
			b.WriteString(" Nobody else can hear you.")
		}
	}
	b.WriteString("\n\n")
	renderRecentConversation(b, p.RecentConversation, p.RenderedAt)
	renderTurnState(b, p.TurnState, false, false)
	if v.Reminder != "" {
		fmt.Fprintf(b, "\n%s\n", v.Reminder)
	}
	b.WriteString("\nIf you have something to say, say it with speak, in one to three short sentences. Else call done.\n")
}
