package perception

import (
	"sort"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// maxNearbyPeople caps how many relationship files one turn carries. Each is
// up to 500 words and is re-sent on every call, so it keeps the same limit as
// the engine's own memory section (maxRenderedRelationshipPeers, LLM-322).
const maxNearbyPeople = maxRenderedRelationshipPeers

// buildNearbyPeople returns the names of the conversation members the subject
// knows, for the relationship files memory-api keeps in the subject's own
// namespace (context/people/<name>, written by the nightly dream). LLM-1324.
//
// Only a stateful NPC has such a namespace. A shared NPC has the engine's own
// "## What you remember of those here" instead.
//
// Someone the subject does not know by name is left out, as in "## Around
// you". Travelers are in: they get files like anyone else.
//
// In a crowd it keeps those the subject last spoke with, the talk going on now
// included. The result is in PeerID order, like SurroundingsView.HuddleMembers,
// so the same company always gives the same prompt.
func buildNearbyPeople(snap *sim.Snapshot, actorID sim.ActorID, a *sim.ActorSnapshot, members []HuddleMember) []string {
	if snap == nil || a == nil || a.Kind != sim.KindNPCStateful {
		return nil
	}
	known := make([]HuddleMember, 0, len(members))
	for _, m := range members {
		if m.Acquainted && m.DisplayName != "" {
			known = append(known, m)
		}
	}
	if len(known) > maxNearbyPeople {
		lastTalk := func(m HuddleMember) time.Time {
			rec := snap.ContactLedger[actorID][m.ID]
			if rec == nil || len(rec.At) == 0 {
				return time.Time{} // never spoke: sorts last
			}
			return rec.At[len(rec.At)-1]
		}
		sort.SliceStable(known, func(i, j int) bool {
			return lastTalk(known[i]).After(lastTalk(known[j]))
		})
		known = known[:maxNearbyPeople]
		sort.Slice(known, func(i, j int) bool { return known[i].ID < known[j].ID })
	}
	var names []string
	for _, m := range known {
		names = append(names, m.DisplayName)
	}
	return names
}
