package sim

import (
	"context"
	"log"
	"sort"
	"time"
)

// sighting_ledger.go — whom each villager last saw, where, and when (LLM-1110).
//
// Villagers kept no record of having seen one another. When the Constable asked
// Moses James "when last did you see Elizabeth Ellis", Moses's prompt held
// nothing true about her, and the model invented a day, a shut house and a cold
// chimney, and framed them as what his own eyes took. The court caught it, but
// the tale had already spread.
//
// The ledger answers one small question for every NPC: "when and where did I
// last see this person". One record per ORDERED pair (viewer, seen): the last
// sighting only, not a trail — the question is never "how often". Perception
// reads it when an absent person is named in the viewer's current conversation
// (perception/sighting.go) and renders a fact line: "You last saw Elizabeth
// Ellis at the Inn yesterday evening", or "You have not seen her this past week".
//
// WHAT COUNTS AS SEEING (Jeff, 2026-12-02). Checked by a once-a-minute sweep
// over the live actors (RunSightingTicker):
//
//   - the same building and the same room scope (RoomScopeIn: a bedroom does not
//     see the common room, but two in one bedroom see each other);
//   - both outdoors within SightingOutdoorRadius tiles — the outdoor scene
//     radius, the engine's own stop-and-chat distance;
//   - the same conversation (huddle), which also covers a customer at an open
//     shop's threshold talking with the keeper inside.
//
// The viewer must be an awake NPC (stateful or shared, visitors included). A
// player reads no prompt, so it keeps no record of its own. The seen actor may be
// any NPC, asleep or not, or a player whose presence stamp is fresh. A minute is
// fine-grained enough: a sighting is phrased by part of the day.
//
// DURABILITY (Jeff, 2026-12-02). Checkpointed like the contact ledger, and for
// the same reason (LLM-546): the engine restarts several times a day, so an
// in-memory record would be empty most of the time — and an empty record does
// not render silence, it renders a FALSE "you have not seen her this past week".
// The checkpoint writes the table actor_sighting; FinalizeLoad rehydrates it.
//
// COVERAGE. WorldEnvironment.SightingsSince is when the record began (the first
// sweep ever), persisted in world_state. The "have not seen" line claims only
// the span since then, so the week right after the first deploy reads "since
// this morning", not "this past week". Gaps inside the span are by design:
// while the engine is down the village does not run, so nobody saw anybody; a
// crash loses at most the minute since the last checkpoint; a meeting shorter
// than the one-minute sweep may go unrecorded. None of those makes "you have not
// seen her" false in the village's own terms.
//
// COPY-ON-WRITE. World.SightingLedger is never changed in place. Each sweep
// builds a new outer map, copies the viewer maps it changes and shares the rest,
// then swaps it in. That lets republish (after EVERY command) hand the same map
// to the snapshot without a deep clone; readers off the world goroutine hold the
// map they were handed, never the World field. Any new writer must follow the
// same rule.

// SightingPlaceKind says what kind of place a sighting names.
type SightingPlaceKind string

const (
	// SightingPlaceUnknown — no usable place: a rehydrated row with a kind this
	// build does not know. The sighting's time still renders; the place is left
	// out rather than guessed.
	SightingPlaceUnknown SightingPlaceKind = ""

	// SightingPlaceInside — inside a building. PlaceID is the StructureID.
	SightingPlaceInside SightingPlaceKind = "inside"

	// SightingPlaceNear — outdoors near a named village object (a well, a
	// building's door). PlaceID is the VillageObjectID.
	SightingPlaceNear SightingPlaceKind = "near"

	// SightingPlaceRoad — outdoors with no named place near. PlaceID is "".
	SightingPlaceRoad SightingPlaceKind = "road"
)

// knownSightingPlaceKind reports whether k is one this build renders.
func knownSightingPlaceKind(k SightingPlaceKind) bool {
	switch k {
	case SightingPlaceInside, SightingPlaceNear, SightingPlaceRoad:
		return true
	default:
		return false
	}
}

// SightingRecord is one viewer's last sighting of one other actor. A plain
// value (no pointers or slices), so copying a map of them copies the records.
type SightingRecord struct {
	At        time.Time
	PlaceKind SightingPlaceKind
	PlaceID   string
}

// SightingWindow is how long a sighting is remembered (Jeff, 2026-12-02: seven
// days). The live questions ran "since Thursday" and "this fortnight"; two days
// would have left most of that span to invention. Past the window the pair
// reads as not seen.
const SightingWindow = 7 * 24 * time.Hour

// SightingOutdoorRadius is how near two outdoor actors must stand (Chebyshev
// tiles) to see each other: the outdoor scene radius, the same distance at which
// an outdoor conversation forms.
const SightingOutdoorRadius = DefaultOutdoorSceneRadiusValue

// SightingNearPlaceTiles is how far from a named object's loiter pin an outdoor
// sighting may be and still be placed "near" it. Past it the place is the road.
const SightingNearPlaceTiles = 6

// SightingTickInterval is the sweep cadence.
const SightingTickInterval = time.Minute

// sightingTickerState coalesces the sweep's AfterFunc chain (the familiar
// ticker's shape).
type sightingTickerState struct {
	scheduled bool
}

// sightingViewer reports whether a may record what it sees: an awake NPC.
func sightingViewer(a *Actor) bool {
	if a == nil || a.State == StateSleeping {
		return false
	}
	return a.Kind == KindNPCStateful || a.Kind == KindNPCShared
}

// sightingSeen reports whether a can be seen: any NPC, or a player whose
// presence stamp is fresh (a closed tab is not in the village).
func sightingSeen(a *Actor, now time.Time, staleAfter time.Duration) bool {
	if a == nil {
		return false
	}
	switch a.Kind {
	case KindNPCStateful, KindNPCShared:
		return true
	case KindPC:
		return !PCPresenceStale(a.LastPCSeenAt, now, staleAfter)
	default:
		return false
	}
}

// inSightOf decides whether viewer sees seen right now.
func inSightOf(w *World, viewer, seen *Actor) bool {
	sameConversation := viewer.CurrentHuddleID != "" && viewer.CurrentHuddleID == seen.CurrentHuddleID
	sameRoom := viewer.InsideStructureID != "" &&
		viewer.InsideStructureID == seen.InsideStructureID &&
		audienceRoomScope(w, viewer) == audienceRoomScope(w, seen)
	bothOutdoors := viewer.InsideStructureID == "" && seen.InsideStructureID == ""
	nearOutdoors := bothOutdoors && viewer.Pos.Chebyshev(seen.Pos) <= SightingOutdoorRadius
	return sameConversation || sameRoom || nearOutdoors
}

// sightingPlaceOf names where actor a is: the building it is inside, else the
// nearest named object within SightingNearPlaceTiles, else the road.
func sightingPlaceOf(w *World, a *Actor) (SightingPlaceKind, string) {
	if a.InsideStructureID != "" {
		return SightingPlaceInside, string(a.InsideStructureID)
	}
	if id, ok := resolveLoiteringObject(w, a.Pos, SightingNearPlaceTiles); ok {
		return SightingPlaceNear, string(id)
	}
	return SightingPlaceRoad, ""
}

// recordSightings runs one sweep at now: stamp every pair in sight of each other,
// drop records past the window, and swap the new ledger in (copy-on-write — see
// the file comment). MUST be called from inside a Command.Fn.
func recordSightings(w *World, now time.Time) {
	if w.Environment.SightingsSince.IsZero() {
		w.Environment.SightingsSince = now
	}
	staleAfter := PCPresenceStaleAfter(w)

	// Sorted ids keep the sweep deterministic; the resolved places do not depend
	// on order, but a stable walk keeps any future tie-break honest.
	ids := make([]ActorID, 0, len(w.Actors))
	for id := range w.Actors {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	// Shallow-copy the outer map: viewer maps are shared with the previous
	// ledger until this sweep writes to one, and then that one is copied first.
	next := make(map[ActorID]map[ActorID]SightingRecord, len(w.SightingLedger))
	for viewerID, bySeen := range w.SightingLedger {
		next[viewerID] = bySeen
	}
	copied := make(map[ActorID]bool)
	// Where each seen actor is, resolved once per sweep: the outdoor lookup walks
	// every village object, and one actor may be seen by many viewers.
	places := make(map[ActorID]SightingRecord)
	write := func(viewerID ActorID) map[ActorID]SightingRecord {
		if !copied[viewerID] {
			old := next[viewerID]
			fresh := make(map[ActorID]SightingRecord, len(old)+1)
			for k, v := range old {
				fresh[k] = v
			}
			next[viewerID] = fresh
			copied[viewerID] = true
		}
		return next[viewerID]
	}

	for _, viewerID := range ids {
		viewer := w.Actors[viewerID]
		if !sightingViewer(viewer) {
			continue
		}
		for _, seenID := range ids {
			if seenID == viewerID {
				continue
			}
			seen := w.Actors[seenID]
			if !sightingSeen(seen, now, staleAfter) {
				continue
			}
			if !inSightOf(w, viewer, seen) {
				continue
			}
			place, ok := places[seenID]
			if !ok {
				kind, placeID := sightingPlaceOf(w, seen)
				place = SightingRecord{PlaceKind: kind, PlaceID: placeID}
				places[seenID] = place
			}
			write(viewerID)[seenID] = SightingRecord{At: now, PlaceKind: place.PlaceKind, PlaceID: place.PlaceID}
		}
	}

	// Eviction past the window. A viewer map that would change is copied first,
	// like any other write; one left empty is dropped.
	cutoff := now.Add(-SightingWindow)
	for viewerID, bySeen := range next {
		stale := false
		for _, rec := range bySeen {
			if rec.At.Before(cutoff) {
				stale = true
				break
			}
		}
		if stale {
			m := write(viewerID)
			for seenID, rec := range m {
				if rec.At.Before(cutoff) {
					delete(m, seenID)
				}
			}
		}
		if len(next[viewerID]) == 0 {
			delete(next, viewerID)
		}
	}
	w.SightingLedger = next
}

// RunSightingTicker owns the sighting sweep's periodic schedule. Same skeleton
// as RunFamiliarTicker.
func RunSightingTicker(ctx context.Context, w *World) {
	_, err := w.SendContext(ctx, Command{
		Fn: func(w *World) (any, error) {
			armNextSightingTick(w)
			return nil, nil
		},
	})
	if err != nil && ctx.Err() == nil {
		log.Printf("sim/sighting: initial ticker arm failed: %v", err)
	}
	<-ctx.Done()
}

// armNextSightingTick schedules the next sweep. MUST be called from inside a
// Command.Fn. No-op when a sweep is already scheduled.
func armNextSightingTick(w *World) {
	if w.sightingTick.scheduled {
		return
	}
	w.sightingTick.scheduled = true
	time.AfterFunc(SightingTickInterval, func() { fireScheduledSightingTick(w) })
}

// fireScheduledSightingTick is the AfterFunc body. LifecycleContext makes a
// shutdown-while-armed return instead of blocking on a dead command channel.
func fireScheduledSightingTick(w *World) {
	ctx := w.LifecycleContext()
	if ctx.Err() != nil {
		return
	}
	w.beatTicker("sighting")
	_, err := w.SendContext(ctx, Command{
		Fn: func(w *World) (any, error) {
			w.sightingTick.scheduled = false
			recordSightings(w, time.Now())
			armNextSightingTick(w)
			return nil, nil
		},
	})
	if err != nil && ctx.Err() == nil {
		log.Printf("sim/sighting: scheduled tick failed: %v", err)
	}
}

// EvaluateSightingTick exposes one sweep as a Command for tests.
func EvaluateSightingTick(now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			recordSightings(w, now)
			return nil, nil
		},
	}
}

// LastSighting returns viewer's last sighting of seen as of the snapshot's
// publish time. ok=false when there is none inside SightingWindow — the read
// applies the window itself, so a record the next sweep will prune never reads.
func (s *Snapshot) LastSighting(viewer, seen ActorID) (SightingRecord, bool) {
	if s == nil || s.SightingLedger == nil {
		return SightingRecord{}, false
	}
	rec, ok := s.SightingLedger[viewer][seen]
	if !ok {
		return SightingRecord{}, false
	}
	if !s.PublishedAt.IsZero() && rec.At.Before(s.PublishedAt.Add(-SightingWindow)) {
		return SightingRecord{}, false
	}
	return rec, true
}

// SightingPair is one flattened ordered-pair row, for the durable write.
type SightingPair struct {
	ViewerID  ActorID
	SeenID    ActorID
	At        time.Time
	PlaceKind SightingPlaceKind
	PlaceID   string
}

// FlattenSightingLedger renders the ledger as a deterministic slice (viewer,
// then seen) for the checkpoint write.
func FlattenSightingLedger(src map[ActorID]map[ActorID]SightingRecord) []SightingPair {
	n := 0
	for _, bySeen := range src {
		n += len(bySeen)
	}
	out := make([]SightingPair, 0, n)
	for viewerID, bySeen := range src {
		for seenID, rec := range bySeen {
			out = append(out, SightingPair{
				ViewerID: viewerID, SeenID: seenID,
				At: rec.At, PlaceKind: rec.PlaceKind, PlaceID: rec.PlaceID,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ViewerID != out[j].ViewerID {
			return out[i].ViewerID < out[j].ViewerID
		}
		return out[i].SeenID < out[j].SeenID
	})
	return out
}

// RehydrateSightingLedger rebuilds the ledger from persisted rows as of now. It
// drops rows past the window, rows stamped beyond ContactFutureSkewTolerance in
// the future (a clock correction or an out-of-band edit — believed, they would
// tell a villager he saw someone he did not), self-pairs and empty ids. A row
// with a place kind this build does not know keeps its time and loses its place.
//
// Orphans are kept: a row naming an actor that no longer exists (a departed
// visitor) is harmless, because perception only looks a record up for a name it
// matched against the live actors, and it ages out with the window.
func RehydrateSightingLedger(pairs []SightingPair, now time.Time) map[ActorID]map[ActorID]SightingRecord {
	cutoff := now.Add(-SightingWindow)
	future := now.Add(ContactFutureSkewTolerance)
	out := make(map[ActorID]map[ActorID]SightingRecord)
	for _, p := range pairs {
		if p.ViewerID == "" || p.SeenID == "" || p.ViewerID == p.SeenID {
			continue
		}
		if p.At.Before(cutoff) || p.At.After(future) {
			continue
		}
		// UTC: the driver hands back the session's zone. The instant is the same,
		// but a record should compare equal across a restart.
		rec := SightingRecord{At: p.At.UTC(), PlaceKind: p.PlaceKind, PlaceID: p.PlaceID}
		if !knownSightingPlaceKind(rec.PlaceKind) {
			rec.PlaceKind, rec.PlaceID = SightingPlaceUnknown, ""
		}
		bySeen, ok := out[p.ViewerID]
		if !ok {
			bySeen = make(map[ActorID]SightingRecord)
			out[p.ViewerID] = bySeen
		}
		bySeen[p.SeenID] = rec
	}
	return out
}

// clampSightingsSince validates the persisted coverage start at load: zero stays
// zero (the first sweep sets it), and a value in the future is clamped to now —
// a coverage start that has not happened yet would make every "have not seen"
// line claim less than it could, and nothing else reads it.
func clampSightingsSince(since, now time.Time) time.Time {
	if since.After(now) {
		return now
	}
	return since
}

// rehydrateSightingLedgerOnLoad loads the persisted sightings at boot
// (FinalizeLoad) and validates the coverage start the environment loader read.
// A partially wired repo (Sightings nil) means no history, not a panic.
func (w *World) rehydrateSightingLedgerOnLoad(ctx context.Context) error {
	now := time.Now()
	w.Environment.SightingsSince = clampSightingsSince(w.Environment.SightingsSince, now)
	if w.repo.Sightings == nil {
		return nil
	}
	pairs, err := w.repo.Sightings.LoadAll(ctx)
	if err != nil {
		return err
	}
	w.SightingLedger = RehydrateSightingLedger(pairs, now)
	if kept := len(w.SightingLedger); kept > 0 {
		log.Printf("sim: rehydrated sightings for %d actor(s) (%d stored row(s))", kept, len(pairs))
	}
	return nil
}
