package sim

import (
	"sort"
	"time"
)

// known_place.go — LLM-77 (epic LLM-76, World-memory Half A — foundation).
//
// Durable, per-actor memory of WHICH places/sources an actor knows and WHAT
// each is good for. Unlike the experiential Observed store (observed_state.go,
// captured in closed_business.go / out_of_stock.go) — in-memory, decaying
// NEGATIVE observations ("this was shut / dry just now") — a known place is
// PERMANENT POSITIVE knowledge: a location doesn't move and you don't un-know
// your own farm. It is checkpointed to actor_known_place at the same durability
// tier as actor_relationship.salient_facts.
//
// This file is the CAPTURE half plus the in-world recorder. It ships INERT: the
// snapshot carries the known-places set (actor.go), the repo persists it
// (repo/pg/actors.go), but NO renderer or move_to resolver reads it yet —
// navigation is LLM-78, perception cues are LLM-79. Rows accumulate; nothing
// consumes them.
//
// Capture is keyed on AFFORDANCE-BEARING EXPERIENCE, not bare arrival: a place
// becomes known when the actor exercises an affordance there (gathered from it,
// bought at it, ate/drank at it) or owns it (seeded at load). A bare arrival at
// an arbitrary tile carries no role to remember, so it is not recorded.

// PlaceRef is the move_to handle for a known place: a village_object id, or a
// structure id (structures share their id with their village_object placement —
// see closed_business.go). Stored as the uuid-as-text the rest of v2 uses.
type PlaceRef string

// PlaceKind discriminates what a known place physically is — a plain placed
// object (a bush, a well) or a structure (a shop, a home). Go owns this
// allowlist (the schema has no CHECK, per the v2 "schema is a dumb mirror"
// posture — a CHECK refusing engine output would wedge every checkpoint Tx);
// Load + Save validate it symmetrically in the repo.
type PlaceKind string

const (
	PlaceKindObject    PlaceKind = "object"
	PlaceKindStructure PlaceKind = "structure"
)

// Valid reports whether k is a recognized place kind.
func (k PlaceKind) Valid() bool {
	switch k {
	case PlaceKindObject, PlaceKindStructure:
		return true
	}
	return false
}

// KnownPlace is one durable entry in an actor's world-memory: a place the actor
// has experienced (or owns), and what it knows the place is good for. Permanent
// — no decay (decaying observed-state is Half B, LLM-80). Affordances are
// capability tokens of the form "<capability>:<detail>" — e.g.
// "gather:raspberries", "vendor:bread", "free_source:thirst", "own_anchor:home"
// — kept sorted + de-duplicated so a re-experience never grows the slice with a
// duplicate and the persisted JSON array round-trips stably.
type KnownPlace struct {
	Ref               PlaceRef
	Kind              PlaceKind
	Affordances       []string
	FirstLearnedAt    time.Time
	LastExperiencedAt time.Time
}

// addAffordance unions one capability token into the entry's affordance set,
// keeping it sorted + de-duplicated. No-op for the empty string or a token
// already present.
func (kp *KnownPlace) addAffordance(affordance string) {
	if affordance == "" {
		return
	}
	for _, a := range kp.Affordances {
		if a == affordance {
			return
		}
	}
	kp.Affordances = append(kp.Affordances, affordance)
	sort.Strings(kp.Affordances)
}

// HasAffordance reports whether the entry carries the exact capability token
// (e.g. "gather:raspberries", "free_source:thirst"). The read-side counterpart
// to addAffordance, used by the perception cues that re-source from earned
// memory (LLM-79: the forage cue's owned gather bushes, the satiation free-source
// cue's remembered wells/trees). nil-safe; the set is small, so a linear scan is
// fine. Tokens are sorted, but exact membership doesn't need that.
func (kp *KnownPlace) HasAffordance(affordance string) bool {
	if kp == nil {
		return false
	}
	for _, a := range kp.Affordances {
		if a == affordance {
			return true
		}
	}
	return false
}

// recordKnownPlace upserts the actor's memory that it EXPERIENCED the place at
// ref (of kind) with the given affordance, stamped at `at`. Idempotent:
// re-experiencing an already-known place refreshes LastExperiencedAt and unions
// the affordance into the set WITHOUT duplicating the entry. Lazily allocates
// the map (nil until the actor's first known place). MUST run on the world
// goroutine (it mutates the live Actor).
func recordKnownPlace(a *Actor, ref PlaceRef, kind PlaceKind, affordance string, at time.Time) {
	if a == nil || ref == "" {
		return
	}
	if a.KnownPlaces == nil {
		a.KnownPlaces = make(map[PlaceRef]*KnownPlace)
	}
	kp := a.KnownPlaces[ref]
	if kp == nil {
		kp = &KnownPlace{Ref: ref, Kind: kind, FirstLearnedAt: at}
		a.KnownPlaces[ref] = kp
	} else if kp.Kind != kind {
		// A place_ref is deterministically one kind at each capture site; a
		// mismatch on an existing row (a stale or out-of-band entry) reconciles
		// to the latest authoritative observation rather than leaving the first
		// kind stuck forever.
		kp.Kind = kind
	}
	// Capture runs on the world goroutine; `at` is the event/effect wall-clock,
	// delivered in order, so LastExperiencedAt advances monotonically in practice.
	kp.LastExperiencedAt = at
	kp.addAffordance(affordance)
}

// seedKnownPlace adds an a-priori (ownership-derived) known place. Like
// recordKnownPlace, but it does NOT bump LastExperiencedAt for an already-known
// place — ownership at load is not a fresh "experience," and a row loaded from
// pg already carries the LastExperiencedAt of the last real visit. A brand-new
// entry is stamped at `at` (load time) for both timestamps.
func seedKnownPlace(a *Actor, ref PlaceRef, kind PlaceKind, affordance string, at time.Time) {
	if a == nil || ref == "" {
		return
	}
	if a.KnownPlaces == nil {
		a.KnownPlaces = make(map[PlaceRef]*KnownPlace)
	}
	kp := a.KnownPlaces[ref]
	if kp == nil {
		kp = &KnownPlace{Ref: ref, Kind: kind, FirstLearnedAt: at, LastExperiencedAt: at}
		a.KnownPlaces[ref] = kp
	} else if kp.Kind != kind {
		// Reconcile a stale kind on an already-loaded row (see recordKnownPlace).
		kp.Kind = kind
	}
	kp.addAffordance(affordance)
}

// handleKnownPlaceOnGather is the ItemGathered subscriber: harvesting from a
// source teaches the NPC that the source (a placed object) is a gatherable
// place for that item. No-op for non-agent gatherers (a PC gathering builds no
// experiential memory).
func handleKnownPlaceOnGather(w *World, evt Event) {
	g, ok := evt.(*ItemGathered)
	if !ok {
		return
	}
	a := w.Actors[g.ActorID]
	if a == nil || !isAgentNPC(a) || g.ObjectID == "" {
		return // a milked animal (LLM-797) is not a place
	}
	recordKnownPlace(a, PlaceRef(g.ObjectID), PlaceKindObject, "gather:"+string(g.Item), g.At)
}

// handleKnownPlaceOnPurchase is the PayWithItemResolved subscriber: a completed
// purchase teaches the buyer that the seller's workplace vends that item. Keyed
// by the seller's WORKPLACE structure (what the buy cue names and move_to walks
// to — matching the out-of-stock memory). No-op for a non-agent buyer, a non-
// accepted terminal, or a co-present peer seller with no workplace (no place to
// remember-and-return-to).
func handleKnownPlaceOnPurchase(w *World, evt Event) {
	res, ok := evt.(*PayWithItemResolved)
	if !ok || res.TerminalState != PayTerminalStateAccepted {
		return
	}
	buyer := w.Actors[res.BuyerID]
	if buyer == nil || !isAgentNPC(buyer) {
		return
	}
	seller := w.Actors[res.SellerID]
	if seller == nil || seller.WorkStructureID == "" {
		return
	}
	for _, kind := range soldItemKinds(res) {
		recordKnownPlace(buyer, PlaceRef(seller.WorkStructureID), PlaceKindStructure, "vendor:"+string(kind), res.At)
	}
}

// recordFreeSourceExperience is the consume-at-source capture: an NPC that ate
// or drank in place at a (free or its own) source learns it as a free_source
// for each need it satisfied. Called inline from applyObjectRefreshEffect —
// that path emits no event — for the hits it just applied. No-op for a non-
// agent actor or empty hits (a yield-only farm bush produces no hits, so it is
// never recorded as a free source here). MUST run on the world goroutine.
//
// NOTE: the "free_source:<need>" affordance is currently WRITTEN but no longer
// READ. Its only reader was perception's free-source satiation arm, which became
// omniscient (free public sources are common knowledge, 2026-06-24), so it no
// longer consults memory. Retained as durable substrate (the row also records
// experience/recency, useful to a future memory-aware reader); not dead by
// accident. Drop this capture if no such reader materializes.
func recordFreeSourceExperience(a *Actor, objID VillageObjectID, hits []RefreshHit, at time.Time) {
	if a == nil || !isAgentNPC(a) || len(hits) == 0 {
		return
	}
	for _, h := range hits {
		recordKnownPlace(a, PlaceRef(objID), PlaceKindObject, "free_source:"+string(h.Attribute), at)
	}
}

// SeedOwnedKnownPlaces seeds the a-priori known places every NPC owner knows
// without having to walk to them first: their owned gatherable objects (their
// farm bushes) and their home/work structure anchors. Run at LoadWorld AFTER
// the persisted known-places set is loaded, so it MERGES onto (never clobbers)
// loaded rows. Ownership is re-derived from live world state each load, so an
// owner always "knows" their currently-owned sources — including on a fresh DB
// with no persisted rows yet (the specific thing that lets Prudence's farm be
// remembered rather than god-cued). NPC-only; PCs navigate via the client. MUST
// run on the world goroutine / before snapshot publish.
func SeedOwnedKnownPlaces(actors map[ActorID]*Actor, objects map[VillageObjectID]*VillageObject, at time.Time) {
	for id, obj := range objects {
		if obj != nil {
			seedOwnedSource(actors[obj.OwnerActorID], id, obj, at)
		}
	}
	for _, a := range actors {
		if a == nil || !isAgentNPC(a) {
			continue
		}
		if a.HomeStructureID != "" {
			seedKnownPlace(a, PlaceRef(a.HomeStructureID), PlaceKindStructure, "own_anchor:home", at)
		}
		if a.WorkStructureID != "" {
			seedKnownPlace(a, PlaceRef(a.WorkStructureID), PlaceKindStructure, "own_anchor:work", at)
		}
	}
}

// seedOwnedSource lets the owner of obj know what he can gather from it. SeedOwnedKnownPlaces
// does it for every object at load. While the village runs, whoever gives an object an owner
// does it (SetVillageObjectOwner, LayField), or the owner would not see his new plant before
// the next restart (LLM-1635). owner may be nil: nobody then learns anything.
func seedOwnedSource(owner *Actor, id VillageObjectID, obj *VillageObject, at time.Time) {
	if owner == nil || !isAgentNPC(owner) || !obj.Attributable() {
		return
	}
	for _, r := range obj.Refreshes {
		if r.IsGatherable() {
			seedKnownPlace(owner, PlaceRef(id), PlaceKindObject, "gather:"+string(r.GatherItem), at)
		}
	}
}

// forgetPlaces takes removed objects out of what everybody knows, also those who are away. A
// place that is gone is skipped wherever known places are read, but its row would be saved
// with the villager for good, and a field is a hundred of them.
func forgetPlaces(w *World, removed []VillageObjectID) {
	for _, people := range []map[ActorID]*Actor{w.Actors, w.AwayActors} {
		for _, a := range people {
			if a == nil {
				continue
			}
			for _, id := range removed {
				delete(a.KnownPlaces, PlaceRef(id)) // on a nil map this does nothing
			}
		}
	}
}

// RegisterKnownPlaceSubscriber wires the known-place capture subscribers (gather
// + purchase). The consume-at-source capture is an inline call in
// object_refresh.go (that path emits no event). Call before World.Run or from
// inside a Command (world-goroutine-safe). Mirrors RegisterClosedBusinessSubscriber.
func RegisterKnownPlaceSubscriber(w *World) {
	if w == nil {
		panic("sim: RegisterKnownPlaceSubscriber requires a non-nil world")
	}
	w.Subscribe(SubscriberFunc(handleKnownPlaceOnGather))
	w.Subscribe(SubscriberFunc(handleKnownPlaceOnPurchase))
}

// RememberedPlaces is an actor's durable known OBJECT places — the bare sources
// (gather patches, wells) it has personally experienced — that the move_to
// name-resolver falls back on (LLM-78). It is the memory-backed counterpart to
// perception.PerceivedPlaces: PerceivedPlaces is what a tick SHOWED the actor;
// RememberedPlaces is what it has experienced across its life (LLM-77). Both feed
// the move_to OBJECT resolver off the world goroutine — live (shown) sources win
// a shared name, memory is the fallback. Structures are NOT carried: village
// geography is common knowledge (LLM-142), so a building resolves directly by
// name. Deterministically ordered so resolution is stable.
type RememberedPlaces struct {
	ObjectIDs []VillageObjectID
}

// CollectRememberedPlaces pulls an actor's known OBJECT places into the sorted,
// de-duplicated object-id slice the move_to name-resolver consults as its
// memory-backed FALLBACK for a bare source (LLM-78). Pure over the map; the
// harness calls it once per tick (off the world goroutine, from the published
// ActorSnapshot) and threads the result to the move_to handler. nil when the
// actor knows no object places. Structure known-places are skipped — they resolve
// by village geography directly (LLM-142). The map key already de-dups by ref, so
// no id repeats; an empty ref is dropped (defense-in-depth — the repo validates
// on load, LLM-77).
func CollectRememberedPlaces(known map[PlaceRef]*KnownPlace) RememberedPlaces {
	if len(known) == 0 {
		return RememberedPlaces{}
	}
	objects := make([]VillageObjectID, 0, len(known))
	for ref, kp := range known {
		if kp == nil || ref == "" {
			continue
		}
		if kp.Kind == PlaceKindObject {
			objects = append(objects, VillageObjectID(ref))
		}
	}
	sort.Slice(objects, func(i, j int) bool { return objects[i] < objects[j] })
	if len(objects) == 0 {
		objects = nil
	}
	return RememberedPlaces{ObjectIDs: objects}
}
