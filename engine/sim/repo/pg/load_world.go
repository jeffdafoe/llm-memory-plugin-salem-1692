package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LoadWorld orchestrates the pg-backed cold-start of a sim.World. Calls
// each sub-repo's LoadAll in dependency order, validates cross-aggregate
// invariants against the loaded set, runs the actor carry-forwards, then
// finalizes via World.FinalizeLoad and returns a runnable World.
//
// Post-load housekeeping (index rebuild, restart expiry/re-stamp passes,
// sequence-counter floors, price-book seed, snapshot publish) is shared
// with sim.LoadWorld through World.FinalizeLoad, so both orchestrators
// finalize identically. What still stands between this and a running
// server is the engine entrypoint wiring (command channel, HTTP handlers,
// checkpoint writer) plus Quotes/PayLedger load — each its own slice.
//
// # notImpl tolerance
//
// Not every sub-repo has a pg implementation yet. pg.NewRepository
// wires Actors / Environment / Assets / Recipes / ItemKinds / Terrain /
// ActionLog as notImpl stubs that return errNotImpl from every method.
// LoadWorld tolerates that during the cutover-prep period:
//
//   - requireAllImpl=false (default for tests + interim wiring): each
//     notImpl LoadAll/Load returns errNotImpl, the loader logs a
//     warning naming the sub-repo, and the World's corresponding field
//     stays at its NewWorld-initialized empty default (empty map for
//     map-typed fields, zero-value for env/phase/settings, nil for
//     terrain).
//
//   - requireAllImpl=true (production cutover): a notImpl repo is a
//     hard error. main.go flips this at cutover time, the moment every
//     sub-repo is expected to have a real pg-impl.
//
// Non-notImpl errors (real SQL failures, schema drift, scan errors)
// always surface as hard errors regardless of the flag.
//
// # Dependency order
//
// Sub-repos load in an order that lets the cross-aggregate checks see
// the right peer state:
//
//  1. VillageObjects — needed by the bridge check (Slice 12).
//  2. Structures — needed by the structure-bound scene orphan check
//     and the bridge check.
//  3. Huddles — needed by the Scene.Huddles existence check.
//  4. Scenes — depends on Structures + Huddles.
//  5. Orders — independent; loaded last for symmetry with sim.LoadWorld.
//  6. notImpl-tolerant loaders (Actors / Environment / Assets /
//     Sprites / AttributeDefinitions / Recipes / ItemKinds / Terrain) —
//     order doesn't matter, they all either load, no-op-with-warning, or
//     hard-fail uniformly via handleNotImpl.
//
// # Cross-aggregate consistency checks
//
// Run after every sub-repo has loaded, in this order (most fundamental
// to most tolerant of out-of-band edits):
//
//  1. structure.id ↔ village_object.id::text bridge — HARD ERROR.
//     Slice 12 contract: every Structure shares its ID with a
//     VillageObject (single source of truth for door / loiter pin /
//     footprint anchors). Bridge violations are deploy-time migration
//     corruption.
//
//  2. Scene.Huddles → Huddle existence — HARD ERROR. Scene.Huddles is
//     canonical in v2 (Slice 13 R1: persisted exactly via
//     scene_huddle_ref). A reference to a missing huddle is substrate
//     corruption.
//
//  3. Structure-bound scene `bound_structure_id` → Structure existence
//     — WARN-AND-DROP. Admin / dev tooling may legitimately delete a
//     structure without cascading to scenes (structure deletion is
//     out-of-band by design; the scene→structure ref isn't an FK).
//     The orphan scene is dropped from w.Scenes with a warning;
//     cascade lifetime cleans up naturally on next checkpoint. A
//     structure-bound scene with nil StructureID is a separate
//     corruption case and is a HARD ERROR (not warn-and-drop).
//
// # Actor carry-forwards (Slice 1 / ZBBS-WORK-243)
//
// After cross-aggregate consistency runs (and only if Actors actually
// loaded — notImpl tolerance), two actor-side reconciliations enforce
// invariants that couldn't be checked at single-aggregate granularity:
//
//   - reconcileActorHuddleMembership rebuilds actor.CurrentHuddleID
//     from canonical Huddle.Members (Slice 11 carry-forward).
//   - validateActorStructureRefs enforces that actor.{Home,Work,Inside}
//     StructureID + actor.InsideRoomID resolve against loaded
//     Structures (Slice 12 carry-forward; FKs dropped, invariant
//     stays).
//   - rebuildActorAttributeProjections materializes Actor.Businessowner
//     State + RestockPolicy from the raw actor_attribute rows the
//     ActorsRepo loaded into Actor.Attributes (Slice 3 carry-forward;
//     the pg layer stays a dumb mirror, projection logic lives here).
//
// # Out of scope
//
//   - Engine entrypoint wiring (command channel, HTTP handlers,
//     checkpoint writer) — its own slice.
//
//   - Quotes / PayLedger load — no repo in the facade yet, so their
//     restart passes inside FinalizeLoad iterate empty maps until those
//     slices land.
//
//   - Snapshot-isolation Tx wrapping the multi-query load. Today's
//     single-pool READ COMMITTED is safe because LoadWorld runs
//     before the world goroutine starts and before any checkpoint
//     writer can mutate these tables. Multi-process scenarios are a
//     later concern.
func LoadWorld(ctx context.Context, repo sim.Repository, requireAllImpl bool) (*sim.World, error) {
	w := sim.NewWorld(repo)

	// Hand the durable action-log sink to the World before any load step runs
	// (LLM-994). FinalizeLoad's restart passes write durable rows — an order
	// that lapsed while the engine was down narrates an order_lapsed row for
	// each party — and AppendActionLogDurable drops a row when no sink is
	// installed. main.go sets repo.ActionLog to the pg sink before calling
	// LoadWorld; that sink only enqueues, so the rows wait in its buffered
	// channel until the writer goroutine starts. Like every durable row, they
	// are lost if the process dies before the writer INSERTs them — the
	// accepted audit-trail window ActionLogRepo documents — and a checkpoint
	// that lands first saves the order as Expired, so a later boot does not
	// write them again. The notImpl stub (tests that never wire a sink) is
	// left out: its Append only returns errNotImpl. The type assertion
	// `repo.ActionLog.(notImplActionLog)` reports whether the interface holds
	// that exact stub type.
	if _, stub := repo.ActionLog.(notImplActionLog); repo.ActionLog != nil && !stub {
		w.SetActionLogSink(repo.ActionLog)
	}

	// LLM-1370: mark what a crash undid, before anything reads the action log or writes to
	// it. After a stop that saved, nothing is newer than the save. Nil in a partly
	// wired repo (tests): the tier is then absent, as for CoinRecords.
	if repo.UndoneActions != nil {
		marked, err := repo.UndoneActions.MarkUndone(ctx)
		if err != nil {
			return nil, fmt.Errorf("pg LoadWorld: %w", err)
		}
		if marked > 0 {
			log.Printf("pg LoadWorld: marked %d action-log row(s) undone: they are newer than the last save", marked)
		}
	}

	// Step 1: VillageObjects (no peer deps; first because Structures
	// bridge check depends on the loaded set).
	villageObjects, err := repo.VillageObjects.LoadAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("pg LoadWorld: VillageObjects.LoadAll: %w", err)
	}
	w.VillageObjects = villageObjects

	// Step 2: Structures. Loaded through handleNotImpl so the carry-
	// forward gating below can tell "loaded successfully" from "notImpl
	// tolerated" — without this distinction, a notImpl Structures with
	// requireAllImpl=false would silently make validateActorStructureRefs
	// false-positive every actor with non-empty structure refs.
	structures, structuresErr := repo.Structures.LoadAll(ctx)
	structuresLoaded, err := handleNotImpl("Structures", structuresErr, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if structuresLoaded {
		w.Structures = structures
	}

	// Step 3: Huddles (no peer deps; loaded before Scenes for the
	// Scene.Huddles ref check). Same handleNotImpl posture as Structures
	// — gating the Slice 11 reconciliation below requires knowing
	// "really loaded" vs "tolerated empty."
	huddles, huddlesErr := repo.Huddles.LoadAll(ctx)
	huddlesLoaded, err := handleNotImpl("Huddles", huddlesErr, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if huddlesLoaded {
		w.Huddles = huddles
	}

	// Step 4: Scenes (depends on Structures + Huddles for the checks).
	scenes, err := repo.Scenes.LoadAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("pg LoadWorld: Scenes.LoadAll: %w", err)
	}
	w.Scenes = scenes

	// Step 5: Orders.
	orders, err := repo.Orders.LoadAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("pg LoadWorld: Orders.LoadAll: %w", err)
	}
	w.Orders = orders

	// Step 6: notImpl-tolerant loaders. Each call site uses the
	// (loaded bool, err error) shape from handleNotImpl: `loaded` is
	// true iff the sub-repo's load succeeded (err was nil before
	// notImpl detection); `err` carries any hard failure (real SQL
	// error, or notImpl-with-requireAllImpl=true). ActionLog has no
	// LoadAll (Append-only sink), so it's NOT part of this loop; it is
	// installed on the World at the top of LoadWorld instead.
	actors, actorsErr := repo.Actors.LoadAll(ctx)
	actorsLoaded, err := handleNotImpl("Actors", actorsErr, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if actorsLoaded {
		w.PlaceLoadedActors(actors)
	}

	env, phase, settings, envErr := repo.Environment.Load(ctx)
	loaded, err := handleNotImpl("Environment", envErr, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if loaded {
		w.Environment = env
		w.Phase = phase
		w.Settings = settings
	}

	// Reference catalogs go through loadOptionalCatalog, which nil-guards the
	// sub-repo before calling LoadAll (a nil field in a partial repo
	// construction is treated as notImpl rather than panicking — the failure
	// class behind ZBBS-HOME-294; code_review #1). The gated core aggregates
	// above (Actors/Structures/Huddles) keep their inline form because their
	// `loaded` bool drives the carry-forward reconciliations.
	assets, loaded, err := loadOptionalCatalog[sim.AssetID, sim.Asset](ctx, "Assets", repo.Assets, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if loaded {
		w.Assets = assets
	}

	sprites, loaded, err := loadOptionalCatalog[sim.SpriteID, sim.Sprite](ctx, "Sprites", repo.Sprites, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if loaded {
		w.Sprites = sprites
	}

	attributeDefinitions, loaded, err := loadOptionalCatalog[string, sim.AttributeDefinition](ctx, "AttributeDefinitions", repo.AttributeDefinitions, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if loaded {
		w.AttributeDefinitions = attributeDefinitions
	}

	recipes, loaded, err := loadOptionalCatalog[sim.ItemKind, sim.ItemRecipe](ctx, "Recipes", repo.Recipes, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if loaded {
		w.Recipes = recipes
	}

	itemKinds, loaded, err := loadOptionalCatalog[sim.ItemKind, sim.ItemKindDef](ctx, "ItemKinds", repo.ItemKinds, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if loaded {
		w.ItemKinds = itemKinds
	}

	// Terrain is a reference loader too but uses Load (single row), not the
	// map-returning LoadAll, so it gets the same nil-guard inline.
	var terrain *sim.Terrain
	var terrainErr error
	if repo.Terrain == nil {
		terrainErr = errNotImpl
	} else {
		terrain, terrainErr = repo.Terrain.Load(ctx)
	}
	loaded, err = handleNotImpl("Terrain", terrainErr, requireAllImpl)
	if err != nil {
		return nil, err
	}
	if loaded {
		w.Terrain = terrain
	}

	// Cross-aggregate consistency checks. Order: bridge first (most
	// fundamental — corrupt deploy state), then huddle refs (substrate
	// invariant), then structure-bound orphan scenes (legitimate drift,
	// warn-and-drop). The orphan-scene pass also hard-errors on
	// internally-malformed scenes (Bound.Kind=structure with nil
	// StructureID) — that's corruption, not a legitimate orphan.
	if err := checkBridgeInvariant(w.Structures, w.VillageObjects); err != nil {
		return nil, err
	}
	if err := checkSceneHuddleRefs(w.Scenes, w.Huddles); err != nil {
		return nil, err
	}
	if err := dropStructureBoundOrphanScenes(w.Scenes, w.Structures); err != nil {
		return nil, err
	}

	// Slice 1 / ZBBS-WORK-243 — actor carry-forwards. Each reconciliation
	// is gated on BOTH actors and its peer aggregate loading successfully:
	//
	//   - reconcileActorHuddleMembership requires Huddles.Members as the
	//     canonical source. If Huddles is notImpl-tolerated (w.Huddles
	//     empty), this would otherwise clear every actor's
	//     CurrentHuddleID — silently corrupting the cache.
	//   - validateActorStructureRefs would otherwise hard-error any
	//     actor with structure refs the moment Structures is tolerated
	//     empty.
	if actorsLoaded && huddlesLoaded {
		dropAwayHuddleMembers(w.Huddles, w.AwayActors)
		// Slice 11 carry-forward: rebuild actor.CurrentHuddleID from
		// canonical Huddle.Members.
		if err := reconcileActorHuddleMembership(w.Actors, w.Huddles); err != nil {
			return nil, err
		}
	}
	if actorsLoaded && structuresLoaded {
		// Slice 12 carry-forward: validate actor.{Home,Work,Inside}
		// StructureID and actor.InsideRoomID against loaded Structures.
		// Slice 12 dropped the FKs (CASCADE pathology) but left the
		// columns; substrate consistency is enforced here.
		if err := validateActorStructureRefs(w.Actors, w.Structures); err != nil {
			return nil, err
		}
	}
	if actorsLoaded {
		// Slice 3 / ZBBS-WORK-245 carry-forward: rebuild the businessowner
		// + restock projections from each actor's raw actor_attribute rows.
		// No peer aggregate needed (works from each actor's own Attributes);
		// best-effort by design — never fails the load.
		rebuildActorAttributeProjections(w.Actors)
		// The trade of somebody who is away too (LLM-1542): he may come home before the
		// next start, and then he is a keeper with a shop and stock to order.
		rebuildActorAttributeProjections(w.AwayActors)

		// LLM-77 carry-forward: seed each NPC owner's a-priori known places
		// (owned gatherable sources + home/work anchors) into the durable
		// world-memory loaded by Actors.LoadAll above. Merges onto loaded rows
		// (never clobbers); ownership is re-derived from live state each load,
		// so an owner knows its sources even on a fresh DB with no rows yet.
		sim.SeedOwnedKnownPlaces(w.Actors, w.VillageObjects, time.Now().UTC())
		sim.SeedOwnedKnownPlaces(w.AwayActors, w.VillageObjects, time.Now().UTC())
	}

	// Post-load housekeeping shared with sim.LoadWorld (index rebuild,
	// restart expiry/re-stamp passes, sequence-counter floors, price-book
	// seed, snapshot publish). Runs last on purpose: rebuildIndices inside
	// FinalizeLoad reads actor.CurrentHuddleID, which the carry-forwards
	// above have just reconciled from canonical Huddle.Members.
	if err := w.FinalizeLoad(ctx); err != nil {
		return nil, fmt.Errorf("pg LoadWorld: %w", err)
	}

	return w, nil
}

// handleNotImpl translates a sub-repo LoadAll/Load error into the
// notImpl tolerance contract. Returns (loaded, error):
//
//   - (true, nil): the call succeeded — caller MUST write the loaded
//     value into the World.
//   - (false, nil): the call returned errNotImpl with
//     requireAllImpl=false. Logs a warning and lets the caller skip
//     the World field write so the NewWorld empty default is preserved.
//   - (false, wrapped): real SQL failure, or errNotImpl with
//     requireAllImpl=true. Caller propagates the error.
//
// Returning a bool (rather than relying on the caller to re-check err
// at the outer scope) removes the shadowed-err / outer-err pattern that
// would otherwise repeat at every call site.
func handleNotImpl(repoName string, err error, requireAllImpl bool) (bool, error) {
	if err == nil {
		return true, nil
	}
	if errors.Is(err, errNotImpl) {
		if requireAllImpl {
			return false, fmt.Errorf("pg LoadWorld: %s sub-repo is notImpl and requireAllImpl=true: %w", repoName, err)
		}
		log.Printf("pg LoadWorld: %s sub-repo is notImpl — skipping (set requireAllImpl=true at cutover)", repoName)
		return false, nil
	}
	return false, fmt.Errorf("pg LoadWorld: %s sub-repo load: %w", repoName, err)
}

// loadOptionalCatalog loads a map-returning reference catalog through the
// notImpl-tolerance contract, nil-guarding the sub-repo first. A nil repo —
// an unset field in a partial sim.Repository construction, e.g. a test that
// doesn't wire every catalog — is treated as notImpl rather than panicking on
// the LoadAll call before handleNotImpl can tolerate it. That raw nil panic is
// the failure class that orphaned an embedded-postgres cluster behind
// ZBBS-HOME-294 (a test repo missing the then-new AttributeDefinitions field);
// code_review #1 flagged the call site as adding another instance of it. The
// nil interface check suffices here: every constructor leaves an unwired
// sub-repo as a nil interface (no constructor stores a typed-nil concrete).
//
// Returns the loaded map (nil when not loaded) plus the handleNotImpl
// (loaded, err) pair, so the caller keeps the existing `if loaded { w.X = ... }`
// shape. Used for the ungated reference catalogs (Assets / Sprites /
// AttributeDefinitions / Recipes / ItemKinds); the gated core aggregates keep
// their inline form because their loaded bool drives carry-forwards.
func loadOptionalCatalog[K comparable, V any](
	ctx context.Context,
	name string,
	repo interface {
		LoadAll(context.Context) (map[K]*V, error)
	},
	requireAllImpl bool,
) (map[K]*V, bool, error) {
	if repo == nil {
		loaded, err := handleNotImpl(name, errNotImpl, requireAllImpl)
		return nil, loaded, err
	}
	out, loadErr := repo.LoadAll(ctx)
	loaded, err := handleNotImpl(name, loadErr, requireAllImpl)
	return out, loaded, err
}

// checkBridgeInvariant verifies Slice 12's shared-identity bridge: every
// Structure.ID must equal some VillageObject.ID. Violations indicate
// migration corruption — the migration's backfill step is the one and
// only authorized writer of new structure rows pre-cutover. Hard error.
//
// The map key is the authoritative loaded identity (it's what every
// other check + every consumer of w.Structures looks up by). The
// function also rejects map-key / s.ID disagreement as an internal-
// consistency failure — pg.LoadAll keys by the row's id column, so a
// mismatch indicates the loader returned an inconsistent map.
//
// Empty Structures map: trivially passes (no entries to validate).
func checkBridgeInvariant(structures map[sim.StructureID]*sim.Structure, villageObjects map[sim.VillageObjectID]*sim.VillageObject) error {
	for sid, s := range structures {
		if s == nil {
			return fmt.Errorf("pg LoadWorld: bridge check: nil Structure at map key=%s", sid)
		}
		if s.ID != sid {
			return fmt.Errorf("pg LoadWorld: bridge check: Structure at map key=%s has mismatched s.ID=%s (loader returned inconsistent map)", sid, s.ID)
		}
		if _, ok := villageObjects[sim.VillageObjectID(sid)]; !ok {
			return fmt.Errorf("pg LoadWorld: bridge check: structure.id=%s has no matching village_object row (shared-identity bridge violation — migration corruption or out-of-band write)", sid)
		}
	}
	return nil
}

// checkSceneHuddleRefs verifies that every HuddleID referenced by a
// Scene.Huddles set exists in the loaded Huddles map. Scene.Huddles is
// canonical (Slice 13 R1 — persisted exactly via scene_huddle_ref);
// a reference to a missing huddle is substrate corruption.
// Hard error.
//
// Same map-key authoritative posture as checkBridgeInvariant: the
// function uses the map key for identity and rejects map-key / s.ID
// disagreement defensively (loader returned inconsistent map).
//
// Empty Scenes map: trivially passes.
func checkSceneHuddleRefs(scenes map[sim.SceneID]*sim.Scene, huddles map[sim.HuddleID]*sim.Huddle) error {
	for sid, s := range scenes {
		if s == nil {
			return fmt.Errorf("pg LoadWorld: scene huddle ref check: nil Scene at map key=%s", sid)
		}
		if s.ID != sid {
			return fmt.Errorf("pg LoadWorld: scene huddle ref check: Scene at map key=%s has mismatched s.ID=%s (loader returned inconsistent map)", sid, s.ID)
		}
		for hid := range s.Huddles {
			if _, ok := huddles[hid]; !ok {
				return fmt.Errorf("pg LoadWorld: scene huddle ref check: scene id=%s references missing huddle id=%s (Scene.Huddles is canonical — substrate corruption)", sid, hid)
			}
		}
	}
	return nil
}

// dropAwayHuddleMembers takes the people who are away out of the saved conversations
// (LLM-1542). This engine never saves one there. An engine from before actor.presence
// does, when it was started again after a rollback and let him walk about; and the check
// below stops the start at a member who is not in the village.
func dropAwayHuddleMembers(huddles map[sim.HuddleID]*sim.Huddle, away map[sim.ActorID]*sim.Actor) {
	for hid, h := range huddles {
		if h == nil {
			continue
		}
		for id := range away {
			if _, in := h.Members[id]; in {
				log.Printf("pg LoadWorld: %s is away, taking him out of the saved huddle %s", id, hid)
				delete(h.Members, id)
			}
		}
	}
}

// reconcileActorHuddleMembership rebuilds actor.CurrentHuddleID from
// the canonical Huddle.Members set. v1 stored membership both on the
// actor row and in huddle_member; v2 elects Huddle.Members as the
// canonical direction (Slice 11) — actor.CurrentHuddleID is a
// denormalized cache. At LoadWorld time we OVERWRITE the cache with
// whatever Members says, discarding any drift the actor row had.
//
// Substrate violations:
//
//   - Member references a missing actor — hard error. FK CASCADE
//     should make this unreachable from valid writes.
//   - An actor appears in two huddles' Members sets — hard error.
//     The single-active-huddle-per-actor invariant is enforced by a
//     UNIQUE(actor_id) on huddle_member; a duplicate here means
//     schema drift or out-of-band INSERT.
//
// Empty Actors map: no-op. Empty Huddles map: clears every actor's
// CurrentHuddleID (correct — no huddles, no memberships).
func reconcileActorHuddleMembership(actors map[sim.ActorID]*sim.Actor, huddles map[sim.HuddleID]*sim.Huddle) error {
	// Clear every actor's cached huddle first; we'll re-stamp from
	// Members. This makes the canonical direction explicit and avoids
	// preserving stale values for actors no huddle claims.
	for _, a := range actors {
		if a == nil {
			continue
		}
		a.CurrentHuddleID = ""
	}
	// Re-stamp from canonical Members. Track per-actor sightings so we
	// can hard-error on duplicate memberships.
	claimed := make(map[sim.ActorID]sim.HuddleID)
	for hid, h := range huddles {
		if h == nil {
			continue
		}
		for actorID := range h.Members {
			a, ok := actors[actorID]
			if !ok {
				// LLM-452: a dangling VISITOR membership is expected and
				// benign — visitors aren't persisted to the `actor` table,
				// so if one was mid-huddle at checkpoint its member row
				// reloads with no actor behind it. Prune it from the live
				// Members set and warn loudly rather than bricking the whole
				// village; the next checkpoint's stale-gen sweep clears the
				// orphaned row from the DB. IsVisitorActorID matches the
				// full ^vstr-[0-9a-f]{8}$ mint shape, so a merely vstr-
				// prefixed but MALFORMED id is not swallowed here — it falls
				// through to the fatal path below alongside a dangling
				// PERSISTENT (uuid) actor, both of which are real corruption.
				if sim.IsVisitorActorID(actorID) {
					log.Printf("pg LoadWorld: actor-huddle reconciliation: pruning dangling visitor member id=%s from huddle id=%s (visitors aren't persisted — expected, self-healing)",
						actorID, hid)
					delete(h.Members, actorID)
					continue
				}
				return fmt.Errorf("pg LoadWorld: actor-huddle reconciliation: huddle id=%s lists missing actor id=%s (FK CASCADE should make this unreachable — schema drift or out-of-band write)",
					hid, actorID)
			}
			if prior, dup := claimed[actorID]; dup {
				return fmt.Errorf("pg LoadWorld: actor-huddle reconciliation: actor id=%s appears in two huddles' Members (%s and %s) — single-active-huddle invariant violated",
					actorID, prior, hid)
			}
			claimed[actorID] = hid
			a.CurrentHuddleID = hid
		}
	}
	return nil
}

// validateActorStructureRefs enforces the substrate invariant that
// every non-empty actor.{Home,Work,Inside}StructureID resolves against
// the loaded Structures map and every non-zero actor.InsideRoomID
// resolves against some loaded Structure's Rooms. Slice 12 dropped the
// FKs from these columns (the CASCADE pathology bit the load path),
// but the consistency contract still holds — v2 owns the integrity
// check here at LoadWorld.
//
// Hard error on any unresolved ref. Out-of-band structure deletion is
// NOT a legitimate cause for drift on actor refs (unlike the Scene
// orphan-drop case, where admin tools may legitimately remove a
// structure mid-edit); actor refs are engine-authored exclusively.
//
// Empty Actors map: no-op. Empty Structures map with actors that have
// non-empty refs: hard error (every ref unresolved).
func validateActorStructureRefs(actors map[sim.ActorID]*sim.Actor, structures map[sim.StructureID]*sim.Structure) error {
	// Build a one-shot RoomID → Structure index. Each Structure carries
	// a Rooms slice; a flat map lets InsideRoomID resolve in one lookup.
	// Index-build also validates two invariants that a malformed loaded
	// set could otherwise smuggle through:
	//   - Nested room's StructureID must match its parent (otherwise
	//     the room belongs to one structure in the slice but reports
	//     membership in another — substrate corruption).
	//   - RoomID uniqueness across all structures (last-writer-wins
	//     would silently let an actor's ref resolve against the wrong
	//     structure).
	roomIndex := make(map[sim.RoomID]sim.StructureID)
	for sid, s := range structures {
		if s == nil {
			continue
		}
		for _, r := range s.Rooms {
			if r == nil {
				continue
			}
			if r.StructureID != "" && r.StructureID != sid {
				return fmt.Errorf("pg LoadWorld: actor structure ref check: room id=%d is nested under structure %s but has StructureID=%s (substrate corruption)",
					r.ID, sid, r.StructureID)
			}
			if prior, dup := roomIndex[r.ID]; dup {
				return fmt.Errorf("pg LoadWorld: actor structure ref check: duplicate RoomID=%d (appears under structures %s and %s)",
					r.ID, prior, sid)
			}
			roomIndex[r.ID] = sid
		}
	}
	for aid, a := range actors {
		if a == nil {
			continue
		}
		if a.HomeStructureID != "" {
			if _, ok := structures[a.HomeStructureID]; !ok {
				return fmt.Errorf("pg LoadWorld: actor structure ref check: actor id=%s HomeStructureID=%s missing from loaded Structures",
					aid, a.HomeStructureID)
			}
		}
		if a.WorkStructureID != "" {
			if _, ok := structures[a.WorkStructureID]; !ok {
				return fmt.Errorf("pg LoadWorld: actor structure ref check: actor id=%s WorkStructureID=%s missing from loaded Structures",
					aid, a.WorkStructureID)
			}
		}
		if a.InsideStructureID != "" {
			if _, ok := structures[a.InsideStructureID]; !ok {
				return fmt.Errorf("pg LoadWorld: actor structure ref check: actor id=%s InsideStructureID=%s missing from loaded Structures",
					aid, a.InsideStructureID)
			}
		}
		if a.InsideRoomID != 0 {
			owner, ok := roomIndex[a.InsideRoomID]
			if !ok {
				return fmt.Errorf("pg LoadWorld: actor structure ref check: actor id=%s InsideRoomID=%d missing from any loaded Structure's Rooms",
					aid, a.InsideRoomID)
			}
			// Room exists. If the actor also claims InsideStructureID,
			// the room must belong to that structure — otherwise
			// the locomotion / room-access invariants are broken.
			if a.InsideStructureID != "" && owner != a.InsideStructureID {
				return fmt.Errorf("pg LoadWorld: actor structure ref check: actor id=%s InsideRoomID=%d belongs to structure %s but InsideStructureID=%s",
					aid, a.InsideRoomID, owner, a.InsideStructureID)
			}
		}
	}
	return nil
}

// dropStructureBoundOrphanScenes removes from the scenes map any
// structure-bound scene whose bound_structure_id is absent from the
// loaded Structures map. Warn-and-drop (NOT hard error): structure
// deletion is out-of-band by design — admin/dev tools may delete a
// structure without cascading to scenes, and the scene→structure ref
// isn't an FK. Slice 13 design_review #7 settled this posture.
//
// A structure-bound scene with nil StructureID is NOT a legitimate
// orphan — it's internal corruption (validateBoundShape rejects this
// at SaveSnapshot and scanBound rejects it at LoadAll). This function
// hard-errors on it rather than silently dropping it.
//
// Mutates scenes in place; caller's w.Scenes is the same map. Logs an
// aggregate "N dropped" line if any were dropped, in addition to the
// per-scene warning.
//
// Empty scenes map: no-op.
func dropStructureBoundOrphanScenes(scenes map[sim.SceneID]*sim.Scene, structures map[sim.StructureID]*sim.Structure) error {
	var dropped int
	for sid, s := range scenes {
		if s == nil {
			continue
		}
		if s.Bound.Kind != sim.SceneBoundStructure {
			continue
		}
		if s.Bound.StructureID == nil {
			return fmt.Errorf("pg LoadWorld: structure-bound scene id=%s has nil StructureID (corrupt Bound — should have been rejected at LoadAll)", sid)
		}
		if _, ok := structures[*s.Bound.StructureID]; !ok {
			log.Printf("pg LoadWorld: dropping structure-bound scene id=%s — referenced structure id=%s missing (admin out-of-band delete; cascade lifetime will clean on next checkpoint)", sid, *s.Bound.StructureID)
			delete(scenes, sid)
			dropped++
		}
	}
	if dropped > 0 {
		log.Printf("pg LoadWorld: dropped %d structure-bound orphan scene(s)", dropped)
	}
	return nil
}

// businessownerSlug is the actor_attribute slug that marks a hospitality
// keeper. Mirrors engine/businessowner.go's businessownerSlug constant.
const businessownerSlug = "businessowner"

// businessownerParamsRow is the JSONB shape read for the keeper flavor.
// Repo-local DTO — persistence detail kept out of the sim domain types.
type businessownerParamsRow struct {
	Flavor string `json:"flavor"`
}

// rebuildActorAttributeProjections reconstructs the two derived views that
// Slice 3 deliberately keeps OUT of the pg layer: Actor.BusinessownerState
// (from the `businessowner` attribute's params.flavor) and
// Actor.RestockPolicy (unioned from every attribute's params.restock). The
// ActorsRepo loads actor_attribute rows as raw params bytes into
// Actor.Attributes; this pass walks those raw rows and materializes the
// projections, mirroring v1's loadBusinessownerFlavor +
// loadActorRestockPolicy exactly:
//
//   - Keeper iff the businessowner attribute is present AND its
//     params.flavor is non-empty (v1 skips a missing/empty flavor).
//   - Restock entries union across ALL attributes in slug order;
//     first-listed wins on item ties; unparseable params and
//     unknown-source entries are skipped.
//
// Best-effort by design — it never fails the load. A malformed params blob
// is logged (businessowner) or silently skipped (restock), exactly as v1
// did: operator config is best-effort and other roles on the same actor
// may still be valid. Gated by the caller on actorsLoaded.
//
// nil RestockPolicy / nil BusinessownerState (rather than empty structs)
// marks "not a restocker / not a keeper", matching the sim field
// semantics (RestockPolicy.ProduceEntries and the businessowner triggers
// both treat nil as "skip").
func rebuildActorAttributeProjections(actors map[sim.ActorID]*sim.Actor) {
	for aid, a := range actors {
		if a == nil {
			continue
		}
		// Idempotent: clear any prior projection before rebuilding so a
		// re-run on an actor whose attributes no longer yield a keeper /
		// restocker doesn't leave stale derived state behind.
		a.BusinessownerState = nil
		a.RestockPolicy = nil
		// BusinessownerState — from the businessowner attribute's flavor.
		if raw, ok := a.Attributes[businessownerSlug]; ok && len(raw) > 0 {
			var bo businessownerParamsRow
			if err := json.Unmarshal(raw, &bo); err != nil {
				log.Printf("pg LoadWorld: actor id=%s businessowner params unparseable — skipping keeper projection: %v", aid, err)
			} else if bo.Flavor != "" {
				a.BusinessownerState = &sim.BusinessownerState{Flavor: bo.Flavor}
			}
		}
		// RestockPolicy — union across every attribute's params.restock.
		// Lifted into sim (LLM-95) so this load-side projection and the live
		// umbilical restock-edit command share one implementation.
		sim.RebuildRestockPolicy(a)
	}
}
