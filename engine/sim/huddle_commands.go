package sim

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"time"
)

// Huddle / Scene lifecycle commands. In-memory port of the legacy
// engine/scene_huddles.go + engine/scenes.go primitives, redesigned per
// the Phase 2 plan to:
//
//  1. Collapse the legacy NPC/PC join split into one path (ActorID is
//     unified across populations in the in-memory model).
//  2. Eliminate parallel-huddle consolidation logic — single-goroutine
//     ownership means at most one active huddle per structure by
//     construction.
//  3. Move acquaintance recording, audit emission, greet/farewell, and
//     loiter-slot adoption out of the lifecycle primitive — those are
//     event subscribers (see events.go), not bolt-ons inside join.
//  4. Make peer-change actionable for tick gating: every join/leave
//     stamps WarrantedSince on every affected actor so the reactor
//     scheduler (Phase 2 PR 2) can fire ticks state-first instead of
//     timer-first.
//  5. Capture per-actor snapshots at scene mint so perception build
//     (Phase 2 PR 3) can diff "what changed since this scene started"
//     — the seam that fixes the "Prudence thinks she has bread" /
//     Moses-James circles bug class without bolting on more defensive
//     scaffolding (legacy speech_state_claim_gate.go).

// JoinHuddleResult is the payload returned by the JoinHuddle command.
// HuddleNew is true when the join created a fresh huddle; OtherMembers
// lists the actors who were already in the huddle at the moment of join
// (not including the joining actor).
type JoinHuddleResult struct {
	HuddleID     HuddleID
	HuddleNew    bool
	OtherMembers []ActorID
}

// LeaveHuddleResult is the payload returned by LeaveHuddle. Concluded is
// true when the departure left the huddle empty and triggered conclusion.
// RemainingMembers lists the actors still in the huddle after the leave
// (empty when Concluded=true).
type LeaveHuddleResult struct {
	HuddleID         HuddleID
	Concluded        bool
	RemainingMembers []ActorID
}

// CreateScene returns a Command that mints a fresh Scene at cascade
// origin. The Bound carries the scene's spatial scope:
//
//   - SceneBoundStructure: indoor scene tied to a specific building.
//     Captures the snapshot of every actor currently inside that
//     structure (plus members of the structure's active huddle) into
//     ParticipantStateAtOrigin; associates the structure's currently
//     active huddle (if any) with the new scene.
//   - SceneBoundArea: outdoor scene anchored on a position with a
//     conversational radius. Captures the snapshot of every outdoor
//     actor within the bound. No origin huddle is auto-associated —
//     outdoor scenes are minted alongside a paired StartOutdoorHuddle
//     command (PR 4) when an encounter fires.
//   - SceneBoundUnbounded: chronicler atmosphere refresh, admin-
//     triggered fires, village-scope scenes. ParticipantStateAtOrigin
//     is empty and no origin huddle is associated; subscribers consume
//     the scene without per-actor diff baselines.
//
// Validation rejects unknown structures (silent mint at a typo'd ID
// would produce a scene that fails downstream perception lookups in
// non-obvious ways).
//
// Returns the new SceneID through the command reply.
func CreateScene(originKind string, bound SceneBound, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			// Resolve OriginPosition and validate the bound's references.
			var originPos Position
			switch bound.Kind {
			case SceneBoundStructure:
				if bound.StructureID == nil {
					return SceneID(""), fmt.Errorf("structure bound missing StructureID")
				}
				if _, ok := w.Structures[*bound.StructureID]; !ok {
					return SceneID(""), fmt.Errorf("structure %q not found", *bound.StructureID)
				}
				// Live anchor via the Shared-Identity Bridge — vobj.Pos.Tile()
				// reflects editor structure-moves since load, where the
				// dropped Structure.Position field could not (ZBBS-WORK-342).
				// Use the vobj-only helper so an asset-catalog gap can't
				// masquerade as a missing VillageObject in the error.
				vobj, ok := villageObjectForStructureOnly(w, *bound.StructureID)
				if !ok {
					return SceneID(""), fmt.Errorf("structure %q has no backing village object (Shared-Identity Bridge violation)", *bound.StructureID)
				}
				originPos = vobj.Pos.Tile()
			case SceneBoundArea:
				if bound.Anchor == nil || bound.Radius == nil {
					return SceneID(""), fmt.Errorf("area bound missing Anchor or Radius")
				}
				originPos = *bound.Anchor
			case SceneBoundUnbounded:
				// Zero position; no validation required.
			default:
				return SceneID(""), fmt.Errorf("unknown scene bound kind %q", bound.Kind)
			}

			id := SceneID(newSceneID())
			scene := &Scene{
				ID:                       id,
				OriginAt:                 now,
				OriginKind:               originKind,
				Bound:                    cloneSceneBound(bound),
				OriginPosition:           originPos,
				Huddles:                  make(map[HuddleID]struct{}),
				ParticipantStateAtOrigin: make(map[ActorID]*ActorSnapshot),
			}

			captured := map[ActorID]struct{}{}
			capture := func(actorID ActorID) {
				if _, seen := captured[actorID]; seen {
					return
				}
				a, ok := w.Actors[actorID]
				if !ok {
					return
				}
				scene.ParticipantStateAtOrigin[actorID] = snapshotActor(a, w.TickCounter, w.Settings.degeneracyEnabled())
				captured[actorID] = struct{}{}
			}

			switch bound.Kind {
			case SceneBoundStructure:
				structureID := *bound.StructureID
				// Capture snapshots of every actor observable in the
				// scene at mint: union of (a) actors physically present
				// inside the structure (actorsByStructure index), and
				// (b) members of the structure's active huddle (which
				// may not yet be in actorsByStructure until the
				// locomotion port lands InsideStructureID-setting
				// commands in a later phase). Long-term the two sets
				// are identical by invariant — joining a huddle
				// requires physical presence at the structure — but
				// the union keeps the diff baseline robust against the
				// not-yet-wired locomotion gap.
				if members, ok := w.actorsByStructure[structureID]; ok {
					for actorID := range members {
						capture(actorID)
					}
				}

				// Associate the structure's active huddle (if any) so
				// the scene observes the in-flight conversation from
				// mint, and capture its members' baselines too.
				if huddleID, ok := findActiveHuddleAt(w, structureID); ok {
					// SceneBoundStructure permits any number of
					// huddles, so attachHuddleToScene shouldn't reject
					// here; propagate any error anyway so a future
					// invariant change can't silently degrade the
					// single-mutation-point guarantee.
					if err := attachHuddleToScene(scene, huddleID); err != nil {
						return SceneID(""), err
					}
					if h := w.Huddles[huddleID]; h != nil {
						for actorID := range h.Members {
							capture(actorID)
						}
					}
				}
			case SceneBoundArea:
				// Outdoor scene — capture every actor satisfying the
				// area-bound's Contains rule (outdoor AND within
				// radius). No actorsByStructure lookup applies, and no
				// huddle is auto-associated; the encounter command that
				// minted this scene is responsible for creating the
				// paired huddle.
				for actorID, a := range w.Actors {
					if scene.Bound.Contains(w, a) {
						capture(actorID)
					}
				}
			case SceneBoundUnbounded:
				// No spatial scope; no participant capture at mint.
				// Subscribers consume the scene without per-actor diff
				// baselines.
			}

			w.Scenes[id] = scene
			w.emit(&SceneMinted{
				SceneID:        id,
				OriginKind:     originKind,
				Bound:          cloneSceneBound(scene.Bound),
				OriginPosition: scene.OriginPosition,
				At:             now,
			})
			return id, nil
		},
	}
}

// JoinHuddle returns a Command that places actorID in the active huddle
// at structureID, creating one if none exists. Atomic: any prior huddle
// the actor was in is left first (concluding it if empty), then the
// target huddle is joined; back-references and indices flip together;
// tick warrants stamp on every affected actor; events emit.
//
// sceneID may be empty. When non-empty, the joined huddle is added to
// the scene's Huddles set so subsequent perception builds for the scene
// observe this huddle. A non-empty sceneID that does not match a known
// scene is rejected with an error — silently dropping the association
// would produce subscriber/perception state that contradicts the
// emitted HuddleJoined event's SceneID field.
//
// Same-huddle idempotency: when the actor is already in the active
// huddle at structureID (typically because a redundant join command
// arrived, or because two arrival paths both fired), no leave/rejoin
// churn happens. The current huddle is returned with HuddleNew=false
// and the current other-members list; no events fire and no warrants
// are stamped. The only mutation in the idempotent path is the optional
// scene association — repeated joins under different sceneIDs progress
// the scene's observation set without recycling the huddle.
//
// One join path replaces the legacy NPC/PC split — actorID is unified
// across populations in the in-memory model. Single-goroutine ownership
// of huddle state eliminates the parallel-huddle race that motivated
// legacy consolidateHuddlesAtStructure; no consolidation logic exists
// here.
//
// Returns JoinHuddleResult through the command reply.
func JoinHuddle(actorID ActorID, structureID StructureID, sceneID SceneID, now time.Time) Command {
	return joinHuddleIn(actorID, structureID, 0, sceneID, now)
}

// joinHuddleIn is JoinHuddle for the conversation of one room of the building (LLM-1702),
// or with roomID 0 for the building's own.
func joinHuddleIn(actorID ActorID, structureID StructureID, roomID RoomID, sceneID SceneID, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			actor, ok := w.Actors[actorID]
			if !ok {
				return JoinHuddleResult{}, fmt.Errorf("actor %q not found", actorID)
			}
			if structureID == "" {
				return JoinHuddleResult{}, fmt.Errorf("structureID required")
			}
			if _, ok := w.Structures[structureID]; !ok {
				return JoinHuddleResult{}, fmt.Errorf("structure %q not found", structureID)
			}
			var scene *Scene
			if sceneID != "" {
				s, ok := w.Scenes[sceneID]
				if !ok {
					return JoinHuddleResult{}, fmt.Errorf("scene %q not found", sceneID)
				}
				// JoinHuddle is the structure-huddle command path: it
				// creates or extends an active huddle at structureID,
				// which is by definition a structure huddle. The scene
				// the caller passes must therefore be SceneBoundStructure
				// and match structureID; SceneBoundArea has its own
				// command path (PR 4's StartOutdoorHuddle), and
				// SceneBoundUnbounded scenes don't accept JoinHuddle —
				// they observe huddles only via a future explicit
				// attach path if one is added.
				switch s.Bound.Kind {
				case SceneBoundStructure:
					if s.Bound.StructureID == nil || *s.Bound.StructureID != structureID {
						return JoinHuddleResult{}, fmt.Errorf(
							"scene %q is bound to structure %q, cannot join at %q",
							sceneID, s.OriginStructureID(), structureID,
						)
					}
				case SceneBoundArea:
					return JoinHuddleResult{}, fmt.Errorf(
						"scene %q is area-bound; use the outdoor-huddle command path (PR 4 StartOutdoorHuddle)", sceneID,
					)
				case SceneBoundUnbounded:
					return JoinHuddleResult{}, fmt.Errorf(
						"scene %q is unbounded; JoinHuddle does not associate huddles with unbounded scenes", sceneID,
					)
				default:
					return JoinHuddleResult{}, fmt.Errorf(
						"scene %q has unknown bound kind %q", sceneID, s.Bound.Kind,
					)
				}
				scene = s
			}

			// Same-huddle idempotency: actor already in the active huddle
			// at this structure. Skip the leave/rejoin churn (which would
			// emit a fake HuddleLeft, possibly conclude the huddle if
			// they're alone, mint a new HuddleID, and emit fake ActorMet
			// events for peers they already know). Optional scene
			// association still happens — that's the one bit of state
			// progress a repeated join can legitimately carry.
			if actor.CurrentHuddleID != "" {
				if current, ok := w.Huddles[actor.CurrentHuddleID]; ok &&
					current.ConcludedAt == nil &&
					current.StructureID == structureID && current.RoomID == roomID {
					if scene != nil {
						// Scene is SceneBoundStructure (validated above);
						// propagate any error so a future invariant
						// change can't silently degrade the
						// single-mutation-point guarantee.
						if err := attachHuddleToScene(scene, actor.CurrentHuddleID); err != nil {
							return JoinHuddleResult{}, err
						}
					}
					others := make([]ActorID, 0, len(current.Members))
					for id := range current.Members {
						if id != actorID {
							others = append(others, id)
						}
					}
					return JoinHuddleResult{
						HuddleID:     actor.CurrentHuddleID,
						HuddleNew:    false,
						OtherMembers: others,
					}, nil
				}
				// Different huddle (or stale back-ref): leave first.
				// Atomic with the join — no window where the actor is in
				// two huddles or zero huddles from an external observer's
				// perspective (snapshot publishes only after the entire
				// Fn returns).
				leaveCurrentHuddle(w, actor, now)
			}

			// Find or create the active huddle at this structure. By
			// invariant there is at most one active huddle per structure,
			// so the search returns the unique one or signals create.
			huddleID, exists := findActiveHuddleIn(w, structureID, roomID)
			var huddle *Huddle
			huddleNew := false
			if !exists {
				huddleID = HuddleID(newHuddleID())
				huddle = &Huddle{
					ID:          huddleID,
					Members:     make(map[ActorID]struct{}),
					StructureID: structureID,
					RoomID:      roomID,
					StartedAt:   now,
					// A brand-new conversation until seedHuddleFromContinuity says
					// otherwise — a same-clique re-formation overwrites this with the
					// carried clock so the lingering arm measures the talk, not the id.
					ConversationSince: now,
				}
				w.Huddles[huddleID] = huddle
				huddleNew = true
				// LLM-170: if this structure's conversation just concluded and the
				// speaker re-forming it was part of it (within the continuity
				// window), carry the ring + loop state forward so the reconvening
				// peers aren't re-greeted as strangers and a churned loop can't
				// evade the sweep. A genuinely new arrival starts a fresh huddle.
				if roomID == 0 {
					seedHuddleFromContinuity(w, huddle, structureID, actorID, now)
				}
			} else {
				huddle = w.Huddles[huddleID]
			}

			// Capture other members BEFORE adding the joiner — the
			// HuddleJoined / ActorMet payloads describe "who was here
			// when I arrived."
			otherMembers := make([]ActorID, 0, len(huddle.Members))
			for id := range huddle.Members {
				otherMembers = append(otherMembers, id)
			}

			admitHuddleParticipant(huddle, actorID, now)
			huddle.Members[actorID] = struct{}{}
			actor.CurrentHuddleID = huddleID
			// ZBBS-HOME-417: a join (new huddle or an arrival into an existing
			// one) is conversational activity — stamp it so the silence sweep
			// counts the dormancy window from the latest arrival, not a stale
			// StartedAt.
			huddle.LastActivityAt = now
			// LLM-159: a membership change is non-conversational progress — the
			// conversation's composition just shifted, so it is not a stuck loop.
			// LLM-170 refinement: a re-join that merely continues the same clique
			// (joiner + every current member were in the just-concluded conversation
			// here) is NOT a composition change, so it must NOT stamp progress —
			// otherwise rapid re-formation would reset the loop spell every cycle and
			// evade the sweep. Once a genuinely-new participant has joined, the huddle
			// has diverged and further joins ARE progress. Runs after the joiner is
			// added to Members (joinContinuesClique includes it in the check).
			if roomID != 0 || !w.joinContinuesClique(huddle, structureID, actorID, now) {
				huddle.LastProgressAt = now
				huddle.TurnsSinceProgress = 0
			}
			if w.actorsByHuddle[huddleID] == nil {
				w.actorsByHuddle[huddleID] = make(map[ActorID]struct{})
			}
			w.actorsByHuddle[huddleID][actorID] = struct{}{}

			if scene != nil {
				// Scene is SceneBoundStructure (validated above);
				// propagate any error so a future invariant change
				// can't silently degrade the single-mutation-point
				// guarantee.
				if err := attachHuddleToScene(scene, huddleID); err != nil {
					return JoinHuddleResult{}, err
				}
			}

			// HuddleJoined emitted FIRST so the joiner's + prior members'
			// warrants carry full PR 3a source lineage (SourceEventID /
			// RootEventID populated from this event). The funnel
			// preserves earliest WarrantedSince / WarrantDueAt on
			// already-warranted actors and appends the new meta to their
			// Warrants list (so PR 3's prompt builder sees what triggered
			// them). ActorMet emits follow — they are the pairwise
			// introductions; warrant sourcing for "peer joined" semantics
			// comes from HuddleJoined, not the per-pair events.
			joinedEvt := &HuddleJoined{
				ActorID:      actorID,
				HuddleID:     huddleID,
				SceneID:      sceneID,
				StructureID:  structureID,
				OtherMembers: otherMembers,
				HuddleNew:    huddleNew,
				At:           now,
			}
			w.emit(joinedEvt)

			// Coming into a court that sits gives nobody a turn (LLM-1323).
			if !courtQuiets(w, structureID) {
				tryStampWarrant(w, actor, WarrantMeta{
					TriggerActorID: actorID,
					SourceEventID:  joinedEvt.EventID(),
					RootEventID:    joinedEvt.RootEventID(),
					SourceActorID:  actorID,
					HuddleID:       huddleID,
					SceneID:        sceneID,
					OccurredAt:     now,
					Reason:         HuddlePartReason{K: WarrantKindHuddleJoined, PeerIDs: otherMembers},
				}, now)
				for _, id := range otherMembers {
					if other, ok := w.Actors[id]; ok {
						tryStampWarrant(w, other, WarrantMeta{
							TriggerActorID: actorID,
							SourceEventID:  joinedEvt.EventID(),
							RootEventID:    joinedEvt.RootEventID(),
							SourceActorID:  actorID,
							HuddleID:       huddleID,
							SceneID:        sceneID,
							OccurredAt:     now,
							Reason:         BasicWarrantReason{K: WarrantKindHuddlePeerJoined},
						}, now)
					}
				}
			}

			// One ActorMet per pair so subscribers receive the full set
			// of introductions without having to derive pairs from the
			// HuddleJoined event.
			for _, otherID := range otherMembers {
				w.emit(&ActorMet{
					A:        actorID,
					B:        otherID,
					HuddleID: huddleID,
					At:       now,
				})
			}

			return JoinHuddleResult{
				HuddleID:     huddleID,
				HuddleNew:    huddleNew,
				OtherMembers: otherMembers,
			}, nil
		},
	}
}

// LeaveHuddle returns a Command that removes actorID from their current
// huddle. If the huddle becomes empty, it is concluded. Stamps tick
// warrants on remaining members. Emits HuddleLeft and (when applicable)
// HuddleConcluded.
//
// No-op when the actor is not currently in any huddle (returns a zero
// LeaveHuddleResult with no error).
func LeaveHuddle(actorID ActorID, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			actor, ok := w.Actors[actorID]
			if !ok {
				return LeaveHuddleResult{}, fmt.Errorf("actor %q not found", actorID)
			}
			if actor.CurrentHuddleID == "" {
				return LeaveHuddleResult{}, nil
			}
			return leaveCurrentHuddle(w, actor, now), nil
		},
	}
}

// ConcludeHuddle returns a Command that force-concludes a huddle,
// evicting all members. Used for admin operations and structured
// shutdown sweeps where individual leaves aren't appropriate.
//
// Idempotent: re-concluding an already-concluded huddle is a no-op.
// Emits HuddleConcluded; no per-member HuddleLeft events fire (this is
// a bulk operation, not a sequence of individual leaves).
//
// Lineage: HuddleConcluded is emitted FIRST so each member's warrant
// carries the event's EventID / RootEventID. This is a bulk eviction
// with no single trigger, so TriggerActorID and SourceActorID stay
// empty on the per-member warrants.
func ConcludeHuddle(huddleID HuddleID, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			// Preserve the public command's not-found error (code_review,
			// ZBBS-HOME-417): an explicit admin/shutdown conclude of a huddle
			// that doesn't exist is a caller bug worth surfacing, even though
			// concludeHuddleInner itself no-ops on missing for the sweep's
			// idempotent use.
			huddle, ok := w.Huddles[huddleID]
			if !ok {
				return nil, fmt.Errorf("huddle %q not found", huddleID)
			}
			if huddle.ConcludedAt != nil {
				return nil, nil
			}
			concludeHuddleInner(w, huddleID, now, true)
			return nil, nil
		},
	}
}

// concludeHuddleInner is the shared body of huddle conclusion. With
// stampWarrants=true it matches the legacy ConcludeHuddle behaviour — each
// evicted member gets a WarrantKindHuddleConcluded warrant ("Your conversation
// has broken up.") that wakes their reactor. With stampWarrants=false the
// conclusion is SILENT: members are evicted and scenes detached, but no
// warrant is stamped, so no member is woken and no perception line renders.
//
// The silent path is what the ZBBS-HOME-417 silence sweep uses: concluding a
// dormant huddle must not itself manufacture a round of LLM ticks (which would
// re-pitch / re-greet storm), and the HuddleConcluded EVENT is still emitted so
// scene detach, snapshots, and telemetry stay consistent — only the per-member
// warrant (the tick driver, render.go) is withheld. The action log has no
// HuddleConcluded subscriber, so a silent conclusion leaves no memory trace.
//
// Idempotent: re-concluding an already-concluded (or missing) huddle no-ops.
// MUST run on the world goroutine.
func concludeHuddleInner(w *World, huddleID HuddleID, now time.Time, stampWarrants bool) {
	huddle, ok := w.Huddles[huddleID]
	if !ok || huddle.ConcludedAt != nil {
		return
	}

	// LLM-170: snapshot this conversation into the per-structure carry-over before
	// the huddle is torn down, so a re-formation among the same speakers within the
	// continuity window inherits the recent-utterance ring and loop state. MUST run
	// before Members is cleared and the ring is dropped below.
	writeConversationCarryover(w, huddle, now)

	members := make([]ActorID, 0, len(huddle.Members))
	for id := range huddle.Members {
		members = append(members, id)
	}
	for _, actorID := range members {
		if actor, ok := w.Actors[actorID]; ok {
			actor.CurrentHuddleID = ""
			// ZBBS-WORK-370: dissolving the conversation makes every
			// member's pending turn edges moot.
			actor.dropAwaitingReplies()
		}
	}
	huddle.Members = make(map[ActorID]struct{})
	t := now
	huddle.ConcludedAt = &t
	delete(w.actorsByHuddle, huddleID)
	orphanedAreaScenes := detachHuddleFromAllScenes(w, huddleID)
	concludeOrphanedAreaScenes(w, orphanedAreaScenes)

	concludedEvt := &HuddleConcluded{
		HuddleID:    huddleID,
		StructureID: huddle.StructureID,
		At:          now,
	}
	w.emit(concludedEvt)

	if !stampWarrants {
		return
	}
	for _, actorID := range members {
		if actor, ok := w.Actors[actorID]; ok {
			tryStampWarrant(w, actor, WarrantMeta{
				SourceEventID: concludedEvt.EventID(),
				RootEventID:   concludedEvt.RootEventID(),
				HuddleID:      huddleID,
				OccurredAt:    now,
				Reason:        BasicWarrantReason{K: WarrantKindHuddleConcluded},
			}, now)
		}
	}
}

// touchHuddleActivity stamps a huddle's LastActivityAt to `now`, marking it as
// conversationally alive so the silence sweep (ZBBS-HOME-417) doesn't conclude
// it. Called from the activity sites: a spoken line landing in the huddle, a
// member joining, and a completed transaction. No-op on a missing or already-
// concluded huddle. MUST run on the world goroutine.
func touchHuddleActivity(w *World, huddleID HuddleID, now time.Time) {
	if huddleID == "" {
		return
	}
	if h, ok := w.Huddles[huddleID]; ok && h.ConcludedAt == nil {
		h.LastActivityAt = now
	}
}

// touchHuddleProgress stamps a huddle's LastProgressAt (and LastActivityAt) to
// `now`, recording NON-conversational progress — a completed transaction. The
// loop sweep (LLM-159) reads LastProgressAt to spare a huddle that is genuinely
// advancing from being concluded as a repetition livelock, and bumping
// LastActivityAt too keeps the transaction counting as activity for the silence
// sweep. Membership-change progress is stamped inline at the join/leave sites
// (the huddle pointer is already in hand there). No-op on a missing or already-
// concluded huddle. MUST run on the world goroutine.
func touchHuddleProgress(w *World, huddleID HuddleID, now time.Time) {
	if huddleID == "" {
		return
	}
	if h, ok := w.Huddles[huddleID]; ok && h.ConcludedAt == nil {
		h.LastActivityAt = now
		h.LastProgressAt = now
		h.TurnsSinceProgress = 0
	}
}

// ClearConversationalHuddlesOnBoot drops every huddle from the world and clears
// the conversational back-references that point at them (ZBBS-HOME-417). A
// huddle is transient conversational state; a conversation that "resumes" hours
// later across an engine restart is not meaningful, and a checkpoint-reloaded
// standing huddle is exactly what let a structure's huddle live for days. Boot,
// not shutdown: crash/OOM/kill paths never run a graceful shutdown sweep, so
// clearing at load is the only place that covers every way the prior process
// can have died — mirroring the WORK-379 "re-derive transient state at boot"
// posture. The durable structure scenes are intentionally LEFT intact (commerce
// context the pay ledger anchors to); only their observed-active-huddle refs are
// cleared. The next speak re-forms a fresh huddle on the same scene.
//
// Area-bound scenes are DELETED outright (ZBBS-WORK-393): an area scene is 1:1
// with its huddle (the PR 4a invariant), and every huddle dies here — so no
// area scene can legitimately survive a boot-clear. Wiping only its refs would
// mint exactly the immortal orphan concludeOrphanedAreaScenes exists to
// prevent (nothing ever revisits an already-orphaned area scene). Deleting
// here also reaps any orphan fossils accumulated in older checkpoints.
//
// MUST be called during the single-threaded boot window (after LoadWorld, before
// World.Run starts) — it mutates world maps directly without the command
// channel. No events are emitted (there is no audience pre-Run; the persisted
// huddles simply never come alive).
func ClearConversationalHuddlesOnBoot(w *World) {
	if w == nil {
		return
	}
	for _, a := range w.Actors {
		if a != nil {
			a.CurrentHuddleID = ""
			a.dropAwaitingReplies()
		}
	}
	for id, s := range w.Scenes {
		if s == nil {
			continue
		}
		if s.Bound.Kind == SceneBoundArea {
			delete(w.Scenes, id)
			continue
		}
		if len(s.Huddles) > 0 {
			s.Huddles = make(map[HuddleID]struct{})
		}
	}
	w.Huddles = make(map[HuddleID]*Huddle)
	w.actorsByHuddle = make(map[HuddleID]map[ActorID]struct{})
	// LLM-170: the conversation carry-over is transient — no conversation survives a
	// restart, so a re-form after boot must not inherit a pre-restart exchange.
	w.carryoverByStructure = make(map[StructureID]*conversationCarryover)
}

// leaveCurrentHuddle implements the leave half of join (atomic transition)
// and the body of LeaveHuddle. Mutates state, stamps warrants on every
// state-changed actor (the leaver, plus any remaining members observing
// the peer departure), emits events. Caller must verify
// actor.CurrentHuddleID is set.
//
// If the huddle's back-ref is stale (CurrentHuddleID points at a missing
// huddle), the back-ref is cleared and a zero result returned — the
// caller's intent (leave whatever huddle the actor thought they were in)
// is satisfied without panicking on the stale pointer.
//
// On the leaver-was-last-member path, the huddle is concluded: ConcludedAt
// stamped, the huddle is detached from every Scene.Huddles set that
// referenced it (Scene.Huddles is "currently observed active huddles" —
// readers don't need to filter ConcludedAt), and HuddleConcluded fires
// after HuddleLeft so subscribers can rely on the ordering.
//
// Unexported by design — see buildWalkGrid for the rationale; lifecycle
// helpers stay package-internal so external callers can only reach the
// transition through Commands.
func leaveCurrentHuddle(w *World, actor *Actor, now time.Time) LeaveHuddleResult {
	return leaveCurrentHuddleAs(w, actor, now, WarrantKindHuddlePeerLeft)
}

// leaveCurrentHuddleAs is leaveCurrentHuddle with the REMAINING members' warrant
// kind chosen by the caller, so a departure can say why it happened (LLM-447).
// peerKind is WarrantKindHuddlePeerLeft for an ordinary exit and
// WarrantKindHuddlePeerRetired when the leaver has gone to bed — which renders as
// "Silence has turned in for the night" instead of "stepped away", the line that
// legitimizes the rest of the household turning in too rather than waiting for
// her to come back. The LEAVER's own warrant is unchanged (WarrantKindHuddleLeft
// with the LLM-438 peer names): it beds immediately and never reads it.
func leaveCurrentHuddleAs(w *World, actor *Actor, now time.Time, peerKind WarrantKind) LeaveHuddleResult {
	huddleID := actor.CurrentHuddleID
	huddle, ok := w.Huddles[huddleID]
	if !ok {
		actor.CurrentHuddleID = ""
		actor.dropAwaitingReplies()
		return LeaveHuddleResult{}
	}

	delete(huddle.Members, actor.ID)
	actor.CurrentHuddleID = ""
	// ZBBS-WORK-370: the leaver's pending turn edges are moot once it exits.
	actor.dropAwaitingReplies()
	// LLM-170: a departure is NOT progress. It was stamped as progress under LLM-159
	// (composition shifted ⇒ not a stuck loop), but that is exactly what let a clique
	// churn out of the loop sweep — and on the last-member-leave conclude path it
	// stamped LastProgressAt=now at conclude time, which would defeat the conversation
	// carry-over (the carried ring would read as older than the carried progress).
	// Progress is now only a transaction (touchHuddleProgress) or a genuinely-new
	// participant joining (JoinHuddle); the remaining members of a shrunk huddle can
	// still be looping, so a leave must not spare them. (LastActivityAt is unchanged —
	// it was deliberately NOT bumped on leave so a post-departure quiet huddle stays
	// concludable by the silence sweep.)
	if members, ok := w.actorsByHuddle[huddleID]; ok {
		delete(members, actor.ID)
		if len(members) == 0 {
			delete(w.actorsByHuddle, huddleID)
		}
	}
	// LLM-901: clear any member that no longer exists before the remaining set
	// is computed, so neither the leaver's HuddleLeft nor the peer warrants
	// name a ghost, and a huddle left holding only ghosts concludes below.
	pruneDepartedMembers(w, huddle, now)

	remaining := make([]ActorID, 0, len(huddle.Members))
	for id := range huddle.Members {
		remaining = append(remaining, id)
	}

	// HuddleLeft is emitted FIRST so the leaver's and the remaining
	// members' warrants carry full PR 3a source lineage (SourceEventID /
	// RootEventID populated from this event). The warrant funnel
	// preserves earliest WarrantedSince on already-warranted actors.
	leftEvt := &HuddleLeft{
		ActorID:          actor.ID,
		HuddleID:         huddleID,
		StructureID:      huddle.StructureID,
		RemainingMembers: remaining,
		At:               now,
	}
	w.emit(leftEvt)

	tryStampWarrant(w, actor, WarrantMeta{
		TriggerActorID: actor.ID,
		SourceEventID:  leftEvt.EventID(),
		RootEventID:    leftEvt.RootEventID(),
		SourceActorID:  actor.ID,
		HuddleID:       huddleID,
		OccurredAt:     now,
		Reason:         HuddlePartReason{K: WarrantKindHuddleLeft, PeerIDs: remaining},
	}, now)
	for _, id := range remaining {
		if other, ok := w.Actors[id]; ok {
			// Somebody leaving a court that sits gives the rest no turn (LLM-1323).
			if !courtQuiets(w, huddle.StructureID) {
				tryStampWarrant(w, other, WarrantMeta{
					TriggerActorID: actor.ID,
					SourceEventID:  leftEvt.EventID(),
					RootEventID:    leftEvt.RootEventID(),
					SourceActorID:  actor.ID,
					HuddleID:       huddleID,
					OccurredAt:     now,
					Reason:         BasicWarrantReason{K: peerKind},
				}, now)
			}
			// ZBBS-WORK-370: a member that was awaiting a reply from the
			// leaver is no longer owed one — the leaver is gone.
			other.satisfyAwaitedReplyFrom(actor.ID)
		}
	}

	// ZBBS-HOME-363: dissolve a degenerate huddle left with a single RESTING
	// member. A 1-member huddle is normally a fine transient state — the lone
	// member ticks (the HuddlePeerLeft warrant stamped above) and decides for
	// themselves whether to stay or go. But a lone member who is ASLEEP or
	// ON-BREAK won't tick to process that departure (the reactor rest gate
	// shelves the warrant until they wake), so the huddle lingers stale. The
	// live case was hud-ce173: the others left the on-break keeper John alone
	// in it for the rest of his ~4h break, which also hid him from the PC talk
	// roster. So we evict ONLY a resting lone member (actorIsResting) — an
	// active lone member keeps the transient huddle and handles it on their
	// next tick. No new warrant for the evicted member: they're resting and
	// the leaver already stamped them a (shelved) HuddlePeerLeft; a fresh
	// huddle forms when someone next speaks here (#2's bootstrap).
	if len(huddle.Members) == 1 {
		var loneID ActorID
		for id := range huddle.Members {
			loneID = id
		}
		lone, ok := w.Actors[loneID]
		// Evict a lone member that won't tick to leave on its own: a RESTING
		// one (asleep/on-break, warrant shelved), OR a stale/missing actor ref
		// (in Members but already deleted from w.Actors — it can never tick
		// either, the same stale-degenerate-huddle class; code_review). An
		// ACTIVE, present member keeps the transient huddle and handles it.
		if !ok || lone == nil || actorIsResting(lone, now) {
			delete(huddle.Members, loneID)
			if lone != nil {
				lone.CurrentHuddleID = ""
			}
			if members, ok := w.actorsByHuddle[huddleID]; ok {
				delete(members, loneID)
				if len(members) == 0 {
					delete(w.actorsByHuddle, huddleID)
				}
			}
			remaining = remaining[:0]
			// HuddleLeft keeps membership accounting consistent for subscribers
			// (the member count goes 1 → 0 via a Left, then Concluded), matching
			// the ordering the normal multi-member path emits.
			w.emit(&HuddleLeft{
				ActorID:          loneID,
				HuddleID:         huddleID,
				StructureID:      huddle.StructureID,
				RemainingMembers: nil,
				At:               now,
			})
		}
	}

	concluded := false
	if len(huddle.Members) == 0 {
		// LLM-170: snapshot the conversation before tear-down so a re-form among the
		// same speakers within the continuity window inherits the ring + loop state.
		// This is the PRIMARY churn-conclude path (last member leaves), separate from
		// concludeHuddleInner; the ring is still intact here (a leave never clears it).
		writeConversationCarryover(w, huddle, now)
		t := now
		huddle.ConcludedAt = &t
		concluded = true
		orphanedAreaScenes := detachHuddleFromAllScenes(w, huddleID)
		concludeOrphanedAreaScenes(w, orphanedAreaScenes)
		// No per-member stamp here: the huddle is empty, the leaver was
		// already stamped above, and the conclude is a downstream
		// consequence of the leave (root EventID inherited).
		w.emit(&HuddleConcluded{
			HuddleID:    huddleID,
			StructureID: huddle.StructureID,
			At:          now,
		})
	}

	return LeaveHuddleResult{
		HuddleID:         huddleID,
		Concluded:        concluded,
		RemainingMembers: remaining,
	}
}

// leaveHuddleBeforeRemoval takes an actor that is about to be deleted from
// w.Actors out of its huddle through the ordinary leave (LLM-901), so the
// remaining members get the HuddleLeft / peer-left warrant a real departure
// gives them and the huddle concludes if the actor was its last member. Every
// path that deletes an actor (visitor cleanup, familiar removal, the editor's
// DeleteActor) calls this BEFORE the delete, while the actor still resolves for
// the HuddleLeft subscribers.
//
// Without it the id stayed in Huddle.Members after the actor was gone: every
// co-present NPC was shown "a stranger" who never answered, and a non-visitor
// ghost would be checkpointed into huddle_member and fail the next boot's
// actor-huddle reconciliation.
//
// The index cleanup after the leave covers a stale back-ref (CurrentHuddleID
// naming a huddle that no longer exists), which leaveCurrentHuddle clears
// without touching actorsByHuddle. No-op for an actor in no huddle.
func leaveHuddleBeforeRemoval(w *World, actor *Actor, now time.Time) {
	huddleID := actor.CurrentHuddleID
	if huddleID == "" {
		return
	}
	leaveCurrentHuddle(w, actor, now)
	if members, ok := w.actorsByHuddle[huddleID]; ok {
		delete(members, actor.ID)
		if len(members) == 0 {
			delete(w.actorsByHuddle, huddleID)
		}
	}
}

// pruneDepartedMembers drops every member of huddle that no longer exists in
// w.Actors (LLM-901), emitting HuddleLeft for each so membership accounting
// stays consistent for subscribers. It is the backstop to
// leaveHuddleBeforeRemoval: should any future removal path skip the leave, the
// ghost is cleared at the next ordinary departure from the huddle rather than
// lingering until it is the last member. Ghosts are pruned in sorted id order
// so the event sequence is deterministic. MUST run on the world goroutine.
func pruneDepartedMembers(w *World, huddle *Huddle, now time.Time) {
	var ghosts []ActorID
	for id := range huddle.Members {
		if a, ok := w.Actors[id]; !ok || a == nil {
			ghosts = append(ghosts, id)
		}
	}
	if len(ghosts) == 0 {
		return
	}
	sort.Slice(ghosts, func(i, j int) bool { return ghosts[i] < ghosts[j] })
	// Remove every ghost before emitting, so no event names another ghost as a
	// remaining member (code_review).
	for _, id := range ghosts {
		delete(huddle.Members, id)
		if members, ok := w.actorsByHuddle[huddle.ID]; ok {
			delete(members, id)
			if len(members) == 0 {
				delete(w.actorsByHuddle, huddle.ID)
			}
		}
	}
	for _, id := range ghosts {
		remaining := make([]ActorID, 0, len(huddle.Members))
		for m := range huddle.Members {
			remaining = append(remaining, m)
		}
		w.emit(&HuddleLeft{
			ActorID:          id,
			HuddleID:         huddle.ID,
			StructureID:      huddle.StructureID,
			RemainingMembers: remaining,
			At:               now,
		})
	}
}

// attachHuddleToScene adds a huddle to a scene's Huddles set, enforcing
// the kind-specific invariants:
//
//   - SceneBoundStructure: any number of huddles permitted (the tavern
//     with three parallel conversations case).
//   - SceneBoundArea: at most one huddle (outdoor scene is 1:1 with
//     its huddle). Re-attaching the same huddle is a no-op; attaching
//     a different huddle when one is already present is rejected.
//   - SceneBoundUnbounded: structure huddles cannot attach (PR 4a
//     command paths don't reach this; the helper rejects defensively).
//
// Single mutation point for "Scene.Huddles[id] = struct{}{}" — callers
// must not write to Scene.Huddles directly. Returns an error when the
// attach would violate an invariant; on success the huddle is in
// scene.Huddles when the function returns.
//
// Unexported by design — internal callers (JoinHuddle, future
// StartOutdoorHuddle) reach the attachment through this helper to keep
// invariants enforced at one place.
func attachHuddleToScene(scene *Scene, huddleID HuddleID) error {
	if scene == nil {
		return fmt.Errorf("scene is nil")
	}
	if _, already := scene.Huddles[huddleID]; already {
		return nil
	}
	switch scene.Bound.Kind {
	case SceneBoundStructure:
		// Multi-huddle scenes — no extra check.
	case SceneBoundArea:
		if len(scene.Huddles) > 0 {
			return fmt.Errorf(
				"area-bound scene %q already has a huddle; outdoor scenes are 1:1 with huddles", scene.ID,
			)
		}
	case SceneBoundUnbounded:
		return fmt.Errorf("cannot attach huddle to unbounded scene %q", scene.ID)
	default:
		return fmt.Errorf("scene %q has unknown bound kind %q", scene.ID, scene.Bound.Kind)
	}
	scene.Huddles[huddleID] = struct{}{}
	return nil
}

// detachHuddleFromAllScenes removes the huddle from every scene's
// observation set. Called when a huddle concludes (either through a
// last-member leave or an explicit ConcludeHuddle) so Scene.Huddles
// keeps its "currently active observed huddles" contract — readers do
// not need to filter ConcludedAt themselves.
//
// O(scenes); active scene count is bounded by the cascade-origin rate
// times scene lifetime, which is small (single-digit scenes typical).
// If profiling shows this is hot, a per-huddle reverse index can be
// added later without changing callers.
//
// Returns the IDs of any SceneBoundArea scenes that lost their last
// huddle as a result of this detach — those scenes are required to
// auto-conclude per the PR 4a invariant (outdoor scenes are 1:1 with
// huddles; an outdoor scene with no huddle is dead state). Callers
// invoke concludeAreaSceneIfOrphaned for each returned scene.
//
// Unexported by design.
func detachHuddleFromAllScenes(w *World, huddleID HuddleID) []SceneID {
	var orphanedAreaScenes []SceneID
	for sceneID, scene := range w.Scenes {
		if scene == nil {
			continue
		}
		if _, attached := scene.Huddles[huddleID]; !attached {
			continue
		}
		delete(scene.Huddles, huddleID)
		if scene.Bound.Kind == SceneBoundArea && len(scene.Huddles) == 0 {
			orphanedAreaScenes = append(orphanedAreaScenes, sceneID)
		}
	}
	return orphanedAreaScenes
}

// concludeOrphanedAreaScenes deletes any SceneBoundArea scenes that
// have been orphaned (lost their sole huddle). Outdoor scenes are 1:1
// with huddles by invariant; an outdoor scene with no huddle is dead
// state that should not accumulate. Indoor (SceneBoundStructure) and
// village-scope (SceneBoundUnbounded) scenes do not have a conclude
// lifecycle yet — those follow the PR 1 model where scenes accrue
// huddles and never officially end; the cascade controller in a later
// PR will land that semantics.
//
// Unexported by design — invoked from detachHuddleFromAllScenes
// callsites.
func concludeOrphanedAreaScenes(w *World, sceneIDs []SceneID) {
	for _, id := range sceneIDs {
		delete(w.Scenes, id)
	}
}

// findActiveHuddleAt returns the active huddle at structureID and true,
// or zero/false if none exists. By the single-active-huddle-per-structure
// invariant (single-goroutine ownership eliminates the parallel-huddle
// race), at most one match exists; the linear scan is over total Huddles
// because PR 1 doesn't index huddles by structure (a future PR can add
// the index when the scan becomes a profile hot spot).
//
// Unexported by design.
func findActiveHuddleAt(w *World, structureID StructureID) (HuddleID, bool) {
	return findActiveHuddleIn(w, structureID, 0)
}

// findActiveHuddleIn is findActiveHuddleAt for one room's own conversation (Huddle.RoomID);
// 0 is the building's.
func findActiveHuddleIn(w *World, structureID StructureID, roomID RoomID) (HuddleID, bool) {
	for id, h := range w.Huddles {
		if h.StructureID == structureID && h.RoomID == roomID && h.ConcludedAt == nil {
			return id, true
		}
	}
	return "", false
}

// newHuddleID mints a random HuddleID. v1 uses 16 random bytes hex-
// encoded; the pg impl at cutover will likely use UUIDv7 so chronological
// ordering falls out of the ID. Bytes-then-hex is sufficient for the
// in-memory test path and any v1 SaveSnapshot writer that needs a
// deterministic-shape string.
func newHuddleID() string {
	return "hud-" + randomHex(16)
}

// newSceneID mints a random SceneID. Same rationale as newHuddleID.
func newSceneID() string {
	return "sc-" + randomHex(16)
}

// randomHex returns hex-encoded random bytes of the requested length.
// Panics on read failure — crypto/rand is documented to never return an
// error on platforms we run on, and we'd rather discover any future
// degradation immediately than silently mint colliding IDs.
func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic("sim: rand.Read failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}
