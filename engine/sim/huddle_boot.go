package sim

import (
	"log"
	"sort"
	"time"
)

// huddle_boot.go — LLM-1200. What happens to the checkpointed conversations
// when the engine starts.
//
// ClearConversationalHuddlesOnBoot drops them all, so nothing said before a
// restart carries over and no huddle lives for days. On its own that left the
// people in a room standing apart: after a deploy, a player who walked into a
// full Tavern was joined by the keeper and his hand alone
// (EnsureArrivalBusinessHuddle), and everyone else stayed out of the
// conversation until they next spoke or bought something.

// ReformHuddlesOnBoot clears the checkpointed huddles, then puts the people of
// each indoor one who are still there into a new, empty huddle.
//
// It is silent: no events and no warrants, so a restart costs no LLM turns. The
// next thing that happens in the room (someone walks in, someone speaks) wakes
// them as it would have before. The new huddle starts its silence clock now, so
// the silence sweep still ends it.
//
// Left out: outdoor huddles, anyone asleep, and anyone with a walk to resume
// (ResumeCheckpointedWalks refuses to move an actor in an active huddle). A
// player is kept even though no client has connected yet: an absent player
// reads as stepped away (SweepStalePCPresence) and picks up where they were.
//
// MUST be called in the single-threaded boot window, like the clear.
func ReformHuddlesOnBoot(w *World, now time.Time) {
	if w == nil {
		return
	}
	together := make(map[StructureID][]ActorID)
	for _, h := range w.Huddles {
		if h == nil || h.ConcludedAt != nil || h.StructureID == "" {
			continue
		}
		for id := range h.Members {
			together[h.StructureID] = append(together[h.StructureID], id)
		}
	}
	ClearConversationalHuddlesOnBoot(w)

	structures := make([]StructureID, 0, len(together))
	for sid := range together {
		structures = append(structures, sid)
	}
	sort.Slice(structures, func(i, j int) bool { return structures[i] < structures[j] })
	for _, sid := range structures {
		var members []ActorID
		for _, id := range together[sid] {
			a := w.Actors[id]
			if a == nil || a.State == StateSleeping || a.ResumeDestination != nil ||
				conversationalScopeStructure(w, a) != sid || audienceRoomScope(w, a) != 0 {
				continue
			}
			members = append(members, id)
		}
		if len(members) < 2 {
			continue
		}
		if err := formQuietHuddle(w, sid, members, now); err != nil {
			log.Printf("sim/huddle_boot: conversation at %q not re-formed: %v", sid, err)
			continue
		}
		log.Printf("sim/huddle_boot: re-formed the conversation at %q (%d people)", sid, len(members))
	}
}

// formQuietHuddle puts members into a new huddle at structureID without the
// events and warrants JoinHuddle sends. The structure must have no active huddle.
func formQuietHuddle(w *World, structureID StructureID, members []ActorID, now time.Time) error {
	// The transaction tools need the huddle on the structure's scene
	// (ZBBS-HOME-375).
	sceneID, err := findOrCreateStructureScene(w, structureID, now)
	if err != nil {
		return err
	}
	h := &Huddle{
		ID:             HuddleID(newHuddleID()),
		Members:        make(map[ActorID]struct{}, len(members)),
		StructureID:    structureID,
		StartedAt:      now,
		LastActivityAt: now,
		LastProgressAt: now,
	}
	if err := attachHuddleToScene(w.Scenes[sceneID], h.ID); err != nil {
		return err
	}
	w.Huddles[h.ID] = h
	w.actorsByHuddle[h.ID] = make(map[ActorID]struct{}, len(members))
	for _, id := range members {
		admitHuddleParticipant(h, id, now)
		h.Members[id] = struct{}{}
		w.actorsByHuddle[h.ID][id] = struct{}{}
		w.Actors[id].CurrentHuddleID = h.ID
	}
	return nil
}
