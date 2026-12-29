package handlers

import (
	"cmp"
	"context"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/llm"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

// own_notes.go — a villager's own notes, looked up for him (LLM-1374).
//
// Villagers save notes with memorize and almost never call recall, so the notes
// did nothing. On a turn where the villager is at a new place, or somebody he
// knows is newly there, the harness searches his memorize notes for those names
// and puts the best one or two in that turn's prompt.
//
// What "new" means is kept here, in memory: the place and the people of his last
// answered turn, and the notes shown to him today. A restart forgets it, so the
// first turn after one searches again and may show a note a second time that day.
// That is accepted: it costs one small search and one repeated note.

const (
	// ownNotesPerTurn is the most notes one turn shows.
	ownNotesPerTurn = 2
	// ownNotesSearchLimit is the most notes one search returns: all that a
	// villager can have. Notes already shown today are skipped after the search,
	// so a smaller limit could return only those and hide a good one under them.
	ownNotesSearchLimit = memoryNoteCap
	// ownNotesMaxPeople is the most names one search holds. In a crowd the rest
	// stay new and have their search on the next turns.
	ownNotesMaxPeople = 4
	// ownNotesTimeout bounds the search. The villager's turn, and the conversation
	// he holds for it, wait this long at most.
	ownNotesTimeout = 2 * time.Second
)

// ownNotesTracker holds what each villager has been looked up for and shown.
type ownNotesTracker struct {
	mu     sync.Mutex
	actors map[sim.ActorID]ownNotesSeen
}

// ownNotesSeen is one villager's record. The maps are never changed after they
// are stored; a commit stores new ones.
type ownNotesSeen struct {
	atTick uint64 // the snapshot of the turn that wrote it
	place  string
	people map[sim.ActorID]struct{}
	day    string
	shown  map[string]struct{} // note slugs shown on day
}

func newOwnNotesTracker() *ownNotesTracker {
	return &ownNotesTracker{actors: map[sim.ActorID]ownNotesSeen{}}
}

// ownNotesFor returns the notes to show the actor this turn, and a function that
// records the turn. The caller calls it once the model has answered: a turn whose
// call failed showed him nothing, so its retry must look the same up again.
// commit is nil when there is nothing to record.
//
// A question before the court has a time limit for the answer, so that turn makes
// no search and records nothing: what is new stays new.
func (h *Harness) ownNotesFor(ctx context.Context, snap *sim.Snapshot, actorID sim.ActorID, actor *sim.ActorSnapshot, payload perception.Payload) (notes []perception.OwnNoteView, commit func()) {
	if h.ownNotes == nil || !snap.OwnNotesEnabled || payload.CourtQuestion != nil {
		return nil, nil
	}
	namespace := strings.TrimSpace(actor.LLMAgent)
	prefix, hasMemory := actor.MemoryPartition()
	// Without a partition the search would cover the whole pooled namespace, other
	// villagers' notes included (see makeRecallHandler).
	if namespace == "" || !hasMemory {
		return nil, nil
	}

	place, company := ownNotesScene(payload.Surroundings)
	day := memoryDateStamp(snap.LocalDateUTC)

	h.ownNotesSeen.mu.Lock()
	seen := h.ownNotesSeen.actors[actorID]
	h.ownNotesSeen.mu.Unlock()
	if seen.day != day {
		seen.shown = nil
	}

	// People he was already looked up for, as long as they are still here.
	people := map[sim.ActorID]struct{}{}
	// By the folder of the notes: those about a guest from Beverly are in the folder of
	// Beverly, as recall has it (memoryFolder, LLM-1550).
	names, found := map[string][]string{}, 0
	for _, m := range company {
		if _, known := seen.people[m.ID]; known {
			people[m.ID] = struct{}{}
			continue
		}
		if found < ownNotesMaxPeople {
			people[m.ID] = struct{}{}
			folder := prefix
			if there := snap.Actors[m.ID]; there != nil && there.Guest != nil {
				folder = VisitFolder(prefix, there.Guest.VillageName)
			}
			names[folder] = append(names[folder], m.DisplayName)
			found++
		}
	}
	if place != "" && place != seen.place {
		names[prefix] = append(names[prefix], place)
	}

	shown := map[string]struct{}{}
	for slug := range seen.shown {
		shown[slug] = struct{}{}
	}
	if len(names) > 0 {
		searchCtx, cancel := context.WithTimeout(ctx, ownNotesTimeout)
		var hits []llm.MemoryHit
		for _, folder := range slices.Sorted(maps.Keys(names)) {
			more, err := h.ownNotes.SearchOwnNotes(searchCtx, namespace, strings.Join(names[folder], ", "), folder+memorySubfolder, ownNotesSearchLimit)
			if err != nil {
				// He goes without. The turn is recorded all the same, so an outage costs
				// one wait for each arrival and not one for each turn.
				log.Printf("handlers: own notes for actor %q (ns %q): search: %v", actorID, namespace, err)
				break
			}
			hits = append(hits, more...)
		}
		cancel()
		if len(names) > 1 {
			slices.SortStableFunc(hits, func(x, y llm.MemoryHit) int { return cmp.Compare(y.Similarity, x.Similarity) })
		}
		for _, hit := range hits {
			if len(notes) == ownNotesPerTurn {
				break
			}
			if hit.Similarity*100 < float64(snap.OwnNotesMinScorePct) {
				continue
			}
			if _, again := shown[hit.SourceFile]; again {
				continue
			}
			note := ownNoteView(hit)
			if note.Text == "" {
				continue
			}
			shown[hit.SourceFile] = struct{}{}
			notes = append(notes, note)
		}
	}

	return notes, func() {
		h.ownNotesSeen.mu.Lock()
		defer h.ownNotesSeen.mu.Unlock()
		// The world can give up on a turn that still runs and start another for the
		// same villager. Whatever was shown by either counts as shown, and the scene
		// is the one of the later turn. Both prompts may hold the same note: nothing
		// comes of the turn that was given up on, so he acts on it once.
		last := h.ownNotesSeen.actors[actorID]
		if day < last.day {
			return
		}
		if last.day == day {
			for slug := range last.shown {
				shown[slug] = struct{}{}
			}
		}
		record := ownNotesSeen{atTick: snap.AtTick, place: place, people: people, day: day, shown: shown}
		if last.atTick > snap.AtTick {
			record.atTick, record.place, record.people = last.atTick, last.place, last.people
		}
		h.ownNotesSeen.actors[actorID] = record
		// Travelers leave for good, each with an id of his own. The snapshot is as
		// old as this turn, so somebody with a record of today may have come since.
		for id, r := range h.ownNotesSeen.actors {
			if _, here := snap.Actors[id]; !here && r.day < day {
				delete(h.ownNotesSeen.actors, id)
			}
		}
	}
}

// ownNotesScene is where the subject is and who is there that he knows by name.
// place is "" between places. The people are those he could speak to: his
// conversation, or, outside one, the ones in earshot (Build fills one of the two).
func ownNotesScene(s perception.SurroundingsView) (place string, company []perception.HuddleMember) {
	place = strings.TrimSpace(s.StructureName)
	if place == "" {
		place = strings.TrimSpace(s.NearbyStructureName)
	}
	for _, members := range [][]perception.HuddleMember{s.HuddleMembers, s.CoPresent} {
		for _, m := range members {
			if m.Acquainted && strings.TrimSpace(m.DisplayName) != "" {
				company = append(company, m)
			}
		}
	}
	return place, company
}

// ownNoteView turns a search hit into the note the prompt shows: the topic from
// the note's heading, and the text without that heading line.
func ownNoteView(hit llm.MemoryHit) perception.OwnNoteView {
	return perception.OwnNoteView{
		Topic:   strings.TrimSpace(strings.TrimLeft(hit.Heading, "#")),
		Text:    strings.TrimSpace(dropLeadingHeadingLine(hit.ChunkText)),
		SavedAt: hit.CreatedAt,
	}
}
