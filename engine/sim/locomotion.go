package sim

// locomotion.go — PR 4 locomotion types.
//
// MoveDestination is the tagged union describing where a MoveActor
// command sends an actor; MoveIntent is the in-flight movement state the
// locomotion ticker re-plans against each tick; MovementAttemptID
// disambiguates superseded attempts for async subscribers.
//
// The locomotion *machinery* — the MoveActor command, the ticker, the
// movement events — lands in commands_move.go, locomotion_ticker.go and
// events_move.go. This file carries only the shared types.

// MoveDestinationKind enumerates the four arrival cases, derived from
// v1's EnterOnArrival semantics. See
// shared/notes/codebase/salem/structure-lookups for the v1 model.
type MoveDestinationKind string

const (
	// MoveDestinationStructureEnter — walk into the structure interior.
	// Arrival fires when Actor.InsideStructureID equals the destination
	// structure. v1's EnterOnArrival = true: home / work / social-enter.
	// Rejected at command validation for structures whose entry policy
	// forbids entry — wells, fountains and decoratives have no interior.
	MoveDestinationStructureEnter MoveDestinationKind = "structure_enter"

	// MoveDestinationStructureVisit — walk to one of the structure's
	// eight visitor slots and stop outside. Arrival fires when the actor
	// stands on the chosen slot. v1's EnterOnArrival = false: the default
	// "go to X" for chore destinations, agent move_to, loiter relocates.
	// Entry policy is NOT checked — an actor can always stand near a well.
	MoveDestinationStructureVisit MoveDestinationKind = "structure_visit"

	// MoveDestinationObjectVisit — walk to one of the village object's
	// eight visitor slots and stop next to it (ZBBS-WORK-351). Arrival
	// fires when the actor stands on the chosen slot. The object-keyed
	// sibling of StructureVisit: targets a bare placement (well, lamp,
	// gather pile, future props) that has no Structure shell. Resolves via
	// pickObjectVisitorSlot — same king's-move ring scan as the structure
	// path, sharing pickVisitorSlotAtPin. Used by the client click path
	// for any ObjectDTO with has_interior=false.
	MoveDestinationObjectVisit MoveDestinationKind = "object_visit"

	// MoveDestinationPosition — walk to an exact tile. Arrival fires when
	// the actor's position equals the destination tile. Patrol
	// coordinates, custom anchors, outdoor loiter points not tied to a
	// structure.
	MoveDestinationPosition MoveDestinationKind = "position"
)

// MoveDestination is a closed tagged union over the four arrival cases.
// Exactly one payload field is set, selected by Kind:
//
//   - StructureEnter / StructureVisit → StructureID set, others nil
//   - ObjectVisit                     → ObjectID set, others nil
//   - Position                        → Position set, others nil
//
// It is a tagged struct rather than a Go interface for the same reason as
// SceneBound: MoveIntent rides on Actor, which is published in Snapshot,
// cloned at the mem-repo boundary, and will eventually be checkpointed.
// Interfaces don't serialize cleanly across those boundaries; closed
// tagged unions do.
type MoveDestination struct {
	Kind        MoveDestinationKind
	StructureID *StructureID     // set iff Kind is StructureEnter or StructureVisit
	ObjectID    *VillageObjectID // set iff Kind is ObjectVisit, or Cart to a hitching post
	Position    *Position        // set iff Kind is Position or Cart
	CartID      CartID           // set iff Kind is Cart

	// Knock marks a StructureVisit as a deliberate knock (ZBBS-HOME-445):
	// EnterOrKnock routed an owner-only non-member to the loiter slot. The
	// flag rides the MoveIntent so the ARRIVAL can form the knock service
	// huddle. The join deliberately does not happen at click time: a
	// mid-walk huddle membership is destroyed by the locomotion ticker's
	// mover-leave rule (ZBBS-HOME-340) within a tick, and that eviction
	// read as a customer departure to the businessowner farewell cascade —
	// a keeper said "Until next time" to a customer still walking IN. A
	// superseding MoveActor replaces the whole intent, so an abandoned
	// knock dies with its walk.
	Knock bool
}

// NewStructureEnterDestination returns a MoveDestination that walks the
// actor into the interior of structureID.
func NewStructureEnterDestination(structureID StructureID) MoveDestination {
	id := structureID
	return MoveDestination{Kind: MoveDestinationStructureEnter, StructureID: &id}
}

// NewStructureVisitDestination returns a MoveDestination that walks the
// actor to a visitor slot outside structureID.
func NewStructureVisitDestination(structureID StructureID) MoveDestination {
	id := structureID
	return MoveDestination{Kind: MoveDestinationStructureVisit, StructureID: &id}
}

// NewObjectVisitDestination returns a MoveDestination that walks the
// actor to a visitor slot beside the village object's loiter pin
// (ZBBS-WORK-351). Used for bare placements with no Structure shell —
// wells, lamps, gather piles. For buildings (placements that DO back a
// Structure), the client uses NewStructureEnterDestination instead.
func NewObjectVisitDestination(objectID VillageObjectID) MoveDestination {
	id := objectID
	return MoveDestination{Kind: MoveDestinationObjectVisit, ObjectID: &id}
}

// NewPositionDestination returns a MoveDestination that walks the actor
// to an exact tile.
func NewPositionDestination(pos Position) MoveDestination {
	p := pos
	return MoveDestination{Kind: MoveDestinationPosition, Position: &p}
}

// cloneMoveDestination deep-copies a MoveDestination. Its StructureID,
// ObjectID and Position pointer fields would otherwise alias across the
// published-Snapshot and mem-repo boundary once MoveIntent rides on
// Actor. Mirrors cloneSceneBound.
func cloneMoveDestination(d MoveDestination) MoveDestination {
	cp := MoveDestination{Kind: d.Kind, Knock: d.Knock, CartID: d.CartID}
	if d.StructureID != nil {
		id := *d.StructureID
		cp.StructureID = &id
	}
	if d.ObjectID != nil {
		id := *d.ObjectID
		cp.ObjectID = &id
	}
	if d.Position != nil {
		p := *d.Position
		cp.Position = &p
	}
	return cp
}

// MovementAttemptID is a per-actor monotonically increasing generation
// stamped on every accepted MoveActor command. It parallels PR 2's
// TickAttemptID: async subscribers compare the attempt ID carried on a
// movement event against the actor's current MoveIntent.AttemptID and
// ignore work derived from a superseded or cancelled attempt.
type MovementAttemptID uint64

// MoveIntent is an actor's in-flight movement state — carried on
// Actor.MoveIntent, nil when the actor is not moving.
//
// The locomotion ticker re-plans from the actor's CURRENT position to the
// destination every tick, so resume-after-huddle, dynamic blockers, and
// displacement are all handled by the next tick's replan. The told way (Path)
// is only a preference: chooseWay keeps to it while it still leads there and
// is not much longer than the fresh plan.
type MoveIntent struct {
	Destination MoveDestination
	AttemptID   MovementAttemptID

	// Path is the tile path the clients were last told (ActorMoveStarted, then
	// ActorWayChanged), kept for a client that loads partway through it
	// (LLM-1201), and for the walker and others who meet them (chooseWay). A new way is a
	// new slice, never a change to this one: clones and snapshots share it.
	Path []GridPoint

	// StuckTicks counts consecutive locomotion ticks during which the mover
	// soft-blocked AND the re-plan with the occupant tile masked off found
	// no advanceable next tile. Reset to 0 on any successful one-tile step.
	// When it reaches DeadlockStuckThreshold, advanceActorLocomotion records a
	// DeadlockEntry for the umbilical /deadlocks view and then walks the mover
	// THROUGH the blocking actor (ZBBS-HOME-327) — keeping the MoveIntent —
	// rather than hard-stopping it. See locomotion_ticker.go, ZBBS-WORK-340,
	// and ZBBS-HOME-327 for the design.
	StuckTicks int

	// BestRemaining / NoProgressTicks drive the net-progress watchdog
	// (ZBBS-HOME-458) — the livelock sibling of StuckTicks. BestRemaining is
	// the smallest shortest-path tile-distance to the goal seen this intent
	// (-1 = unset, stamped at construction). NoProgressTicks counts
	// consecutive ticks the distance failed to beat that minimum. Where
	// StuckTicks catches a mover that can't step at all, this catches a mover
	// that steps every tick yet never gets closer — oscillating around a
	// blocker the reroute keeps detouring past. See advanceActorLocomotion.
	BestRemaining   int
	NoProgressTicks int

	// PushingThrough is set when the mover steps onto a tile another actor is
	// standing on, and cleared by its next step onto a free tile. While set, a
	// further actor in the way is pushed through as well. Detouring from there
	// would lead back to the tile the mover came from, and the block would start
	// over: two people standing one behind the other held a walker for good.
	PushingThrough bool
}

// cloneMoveIntent deep-copies a MoveIntent (nil-safe). Wired into
// CloneActor once Actor.MoveIntent lands, so an actor's in-flight
// movement state doesn't alias across the snapshot / mem-repo boundary.
func cloneMoveIntent(mi *MoveIntent) *MoveIntent {
	if mi == nil {
		return nil
	}
	cp := *mi
	cp.Destination = cloneMoveDestination(mi.Destination)
	return &cp
}
