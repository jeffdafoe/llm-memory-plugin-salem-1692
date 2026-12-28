package sim

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"time"
)

// Room commands — AssignBedroomForLodger, ExpireRoomAccess,
// EvictExpiredOccupants. In-memory port of the engine/room.go mutation
// helpers.

// ErrNoPrivateRooms is returned by AssignBedroomForLodger when the
// structure has zero private rooms declared (distinct from "all
// private rooms occupied"). Lets callers surface the operator-data
// case differently from the runtime-contention case (per legacy
// observation 2026-05-11: an Inn tagged for lodging with no bedrooms
// landed paid lodgers without rooms).
var ErrNoPrivateRooms = errors.New("structure has no private bedrooms")

// AssignBedroomResult is the command-reply payload — the assigned room
// (zero on contention), and the actor's pre-assignment room (for
// rollback by callers if the broader transaction fails).
type AssignBedroomResult struct {
	RoomID        RoomID
	PreviousRoom  RoomID
	WasReassigned bool // true if the buyer already had an active access in this structure
}

// AssignBedroomForLodger returns a Command that picks an available
// private bedroom in structureID and grants buyerID access:
//
//  1. If buyerID already has an active access on a private room in
//     this structure, extend that one (extension, not room-hop —
//     "ON CONFLICT extend" semantics from legacy).
//  2. Otherwise pick the first private room without an active access,
//     deterministically by Name ASC.
//
// Grants/extends the RoomAccess only — it does NOT stamp Actor.InsideRoomID.
// The lodger's InsideRoomID is set later, at the actual bed-down (executePCSleep
// / executeNPCSleep), not at check-in (LLM-14): an awake checked-in lodger
// standing at the bar must stay public-scoped, so InsideRoomID names a private
// room only while the actor is asleep in it.
//
// Returns (0, ErrNoPrivateRooms) when the structure has no private
// rooms at all. Returns (0, nil) — RoomID=0 — when all private rooms
// are occupied by OTHER actors (callers surface as "Try again
// shortly").
func AssignBedroomForLodger(structureID StructureID, buyerID ActorID, ledgerID int64, expiresAt time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			structure, ok := w.Structures[structureID]
			if !ok {
				return AssignBedroomResult{}, fmt.Errorf("structure %q not found", structureID)
			}
			actor, ok := w.Actors[buyerID]
			if !ok {
				return AssignBedroomResult{}, fmt.Errorf("actor %q not found", buyerID)
			}

			// Find private rooms in this structure, sorted by Name ASC.
			var privateRooms []*Room
			for _, r := range structure.Rooms {
				if r.Kind == RoomKindPrivate {
					privateRooms = append(privateRooms, r)
				}
			}
			if len(privateRooms) == 0 {
				return AssignBedroomResult{}, ErrNoPrivateRooms
			}
			sort.Slice(privateRooms, func(i, j int) bool {
				return privateRooms[i].Name < privateRooms[j].Name
			})

			previousRoom := actor.InsideRoomID
			if actor.RoomAccess == nil {
				actor.RoomAccess = make(map[RoomAccessKey]*RoomAccess)
			}

			// Branch 1: extend an existing active access (no room-hop).
			// Must be a private room in THIS structure, and no other
			// actor must have a conflicting active access on it.
			for _, r := range privateRooms {
				key := RoomAccessKey{RoomID: r.ID, Source: AccessSourceLedger}
				if existing, ok := actor.RoomAccess[key]; ok && existing.Active {
					if !roomOccupiedByOther(w, r.ID, buyerID) {
						existing.ExpiresAt = &expiresAt
						existing.LedgerID = ledgerID
						return AssignBedroomResult{
							RoomID:        r.ID,
							PreviousRoom:  previousRoom,
							WasReassigned: true,
						}, nil
					}
				}
			}

			// Branch 2: pick the first unoccupied private room.
			now := time.Now().UTC()
			for _, r := range privateRooms {
				if roomOccupiedByAny(w, r.ID) {
					continue
				}
				actor.RoomAccess[RoomAccessKey{RoomID: r.ID, Source: AccessSourceLedger}] = &RoomAccess{
					RoomID:    r.ID,
					Source:    AccessSourceLedger,
					LedgerID:  ledgerID,
					ExpiresAt: &expiresAt,
					Active:    true,
					CreatedAt: now,
				}
				return AssignBedroomResult{
					RoomID:       r.ID,
					PreviousRoom: previousRoom,
				}, nil
			}

			// All private rooms occupied by others.
			return AssignBedroomResult{PreviousRoom: previousRoom}, nil
		},
	}
}

// roomOccupiedByAny returns true if any actor in the world holds an
// active access on roomID. Somebody who is away keeps the room he has paid for
// (LLM-1542), and the database allows one holder of a room, wherever he is.
func roomOccupiedByAny(w *World, roomID RoomID) bool {
	for _, a := range w.everybody() {
		if ra, ok := a.RoomAccess[RoomAccessKey{RoomID: roomID, Source: AccessSourceLedger}]; ok && ra.Active {
			return true
		}
	}
	return false
}

// roomOccupiedByOther returns true if any actor OTHER than exceptID
// holds an active access on roomID.
func roomOccupiedByOther(w *World, roomID RoomID, exceptID ActorID) bool {
	for id, a := range w.everybody() {
		if id == exceptID {
			continue
		}
		if ra, ok := a.RoomAccess[RoomAccessKey{RoomID: roomID, Source: AccessSourceLedger}]; ok && ra.Active {
			return true
		}
	}
	return false
}

// lodgingRoomGrantable reports whether AssignBedroomForLodger would succeed for
// buyerID at seller's work structure right now, WITHOUT mutating anything. It is
// the pre-commit availability gate for same-day walk-in lodging (LLM-84): the
// room is assigned at the pay accept, so an accept must not take payment for a
// room it can't grant. True when the buyer already holds an active grant on a
// private room here (a renewal — AssignBedroomForLodger branch 1) OR at least one
// private room is unoccupied (branch 2). False when the seller has no work
// structure, the structure is missing, it has no private rooms, or every private
// room is occupied by another actor. Read-only mirror of AssignBedroomForLodger's
// two branches — keep the two in step.
func lodgingRoomGrantable(w *World, seller *Actor, buyerID ActorID) bool {
	if seller == nil || seller.WorkStructureID == "" {
		return false
	}
	structure, ok := w.Structures[seller.WorkStructureID]
	if !ok {
		return false
	}
	buyer := w.Actors[buyerID]
	for _, r := range structure.Rooms {
		if r == nil || r.Kind != RoomKindPrivate {
			continue
		}
		// Branch 1: the buyer already holds this room (a renewal extends it in
		// place) and no other actor holds it.
		if buyer != nil {
			key := RoomAccessKey{RoomID: r.ID, Source: AccessSourceLedger}
			if existing, held := buyer.RoomAccess[key]; held && existing.Active && !roomOccupiedByOther(w, r.ID, buyerID) {
				return true
			}
		}
		// Branch 2: an unoccupied private room is assignable to a fresh lodger.
		if !roomOccupiedByAny(w, r.ID) {
			return true
		}
	}
	return false
}

// ExpireRoomAccessResult is the count of access rows flipped to
// inactive on this sweep.
type ExpireRoomAccessResult struct {
	Expired int
}

// lodgingEndedNoticeLateness bounds how late the sweep may find a lapsed grant
// and still tell the lodger as news (LLM-1012). The sweep runs every minute, so
// a grant found later than this lapsed while the engine was down: the notice's
// time and asleep flag would describe the restart, not the checkout. The
// "## Your lodging" stay-ended line, derived from the grant, still covers that
// day.
const lodgingEndedNoticeLateness = 5 * time.Minute

// ExpireRoomAccess returns a Command that flips Active=false on any
// RoomAccess row whose ExpiresAt has passed.
//
// An NPC lodger whose ledger grant it ends, and who holds no other active
// ledger grant, also gets a change notice (LLM-1012, LodgingEndedChange): the
// stay ended at checkout, usually while it slept, and a notice waits for its
// next answering turn. Only the latest such grant per actor is told, the one
// the stay-ended line names.
//
// Idempotent and cheap. Runs per server tick.
func ExpireRoomAccess(now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			count := 0
			for _, actor := range w.everybody() { // a room also ends for somebody who is away
				var ended *RoomAccess
				for _, ra := range actor.RoomAccess {
					if !ra.Active || ra.ExpiresAt == nil {
						continue
					}
					if !ra.ExpiresAt.After(now) {
						ra.Active = false
						count++
						if ra.Source == AccessSourceLedger && (ended == nil || ra.ExpiresAt.After(*ended.ExpiresAt) ||
							(ra.ExpiresAt.Equal(*ended.ExpiresAt) && ra.RoomID < ended.RoomID)) {
							ended = ra
						}
					}
				}
				noticeLodgingEnded(w, actor, ended, now)
			}
			return ExpireRoomAccessResult{Expired: count}, nil
		},
	}
}

// noticeLodgingEnded records the stay-ended notice for a ledger grant the
// sweep just ended, when the actor holds no other active ledger grant (a
// rebooking means the stay goes on) and the sweep found it on time.
// RecordChangeNotice skips anyone who never takes a turn.
func noticeLodgingEnded(w *World, actor *Actor, ended *RoomAccess, now time.Time) {
	if ended == nil || now.Sub(*ended.ExpiresAt) > lodgingEndedNoticeLateness {
		return
	}
	for _, ra := range actor.RoomAccess {
		if IsActiveLedgerGrant(ra, now) {
			return
		}
	}
	innName := ""
	for _, s := range w.Structures {
		if s == nil {
			continue
		}
		for _, r := range s.Rooms {
			if r != nil && r.ID == ended.RoomID {
				innName = s.DisplayName
			}
		}
	}
	RecordChangeNotice(w, actor, LodgingEndedChange{InnName: innName, RoomID: ended.RoomID, ExpiresAt: *ended.ExpiresAt}, now)
}

// EvictedOccupant is one evicted PC — surfaced for narration
// (Hub-layer port translates to a private room_event broadcast).
type EvictedOccupant struct {
	ActorID     ActorID
	ActorName   string
	StructureID StructureID
	FromRoomID  RoomID
	ToRoomID    RoomID // common room of the same structure (0 if missing)
	Text        string
}

// EvictExpiredOccupantsResult is the per-tick eviction outcome.
type EvictExpiredOccupantsResult struct {
	Evicted []EvictedOccupant
}

// EvictExpiredOccupants returns a Command that moves PCs whose private-
// room access has lapsed back to the common room of the same structure.
//
// Pairs with ExpireRoomAccess: expiring the access row revokes the
// future gate, but the PC remains physically in the private room until
// this sweep relocates them.
//
// Filters to PCs (LoginUsername set) in private rooms with no active
// access, or in an upstairs hall they may no longer be in (LLM-801). NPCs
// aren't affected — staff hold permanent access via WorkStructureID, owners
// via a different mechanism.
//
// Each evictee is surfaced to its client via a PCRelocatedToCommon event
// (translated to a private room_event narration frame), since v2 otherwise
// leaves the client's room scope stale until the next /pc/me poll. The
// narration line is drawn from the lodging-checkout phrase pool
// (pickLodgingNarration), not a single frozen string, and the same line rides
// the returned result so callers and tests see what the PC was shown. now
// stamps the emitted event.
func EvictExpiredOccupants(now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			var evicted []EvictedOccupant
			for actorID, actor := range w.Actors {
				if actor.LoginUsername == "" {
					continue // PCs only
				}
				if actor.InsideRoomID == 0 {
					continue
				}
				room := findRoom(w, actor.InsideRoomID)
				if room == nil {
					continue
				}
				switch room.Kind {
				case RoomKindPrivate:
					key := RoomAccessKey{RoomID: actor.InsideRoomID, Source: AccessSourceLedger}
					if ra, ok := actor.RoomAccess[key]; ok && ra.Active {
						continue // still has access
					}
				case RoomKindHall:
					// LLM-801: upstairs on a stay that has run out.
					if canEnterRoom(w, actor, room.ID, now) {
						continue
					}
				default:
					continue
				}
				common := commonRoomForStructure(w, room.StructureID)
				fromRoom := actor.InsideRoomID
				setActorRoom(w, actor, common)
				tracePCRoomChange(w, actor, fromRoom, pcRoomCheckout, now)
				text := w.pickLodgingNarration(LodgingReasonCheckout)
				evicted = append(evicted, EvictedOccupant{
					ActorID:     actorID,
					ActorName:   actor.DisplayName,
					StructureID: room.StructureID,
					FromRoomID:  fromRoom,
					ToRoomID:    common,
					Text:        text,
				})
				if text != "" {
					w.emit(&PCRelocatedToCommon{
						ActorID:     actorID,
						StructureID: room.StructureID,
						Reason:      LodgingReasonCheckout,
						Text:        text,
						At:          now,
					})
				}
			}
			return EvictExpiredOccupantsResult{Evicted: evicted}, nil
		},
	}
}

// RoomSweepInterval is how often RunRoomSweep wakes. Matches legacy
// cadence (server-tick interval, ~1 minute).
const RoomSweepInterval = time.Minute

// RunRoomSweep owns the room-access sweep goroutine. Wakes every
// RoomSweepInterval and submits, in order: RebookLodgersDue (renew grants in
// their 6h-pre-expiry window — must run before they're expired), then
// ContinuePaidStays (give a lodger the next night they have paid for), then
// ExpireRoomAccess (flag truly-lapsed grants), then EvictExpiredOccupants
// (teleport PCs out of lapsed private rooms).
//
// Uses SendContext so shutdown unblocks the commands cleanly even if the
// world goroutine has already exited.
func RunRoomSweep(ctx context.Context, w *World) {
	t := time.NewTicker(RoomSweepInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.beatTicker("room_sweep")
			// One instant for the whole sweep: renew grants in their pre-
			// expiry window, then expire against the SAME now, so a grant
			// can't slip from "not yet due for rebook" to "expired" between
			// two separate clock reads (code_review).
			now := time.Now().UTC()
			if _, err := w.SendContext(ctx, RebookLodgersDue(now)); err != nil && ctx.Err() == nil {
				log.Printf("sim/room_sweep: rebook failed: %v", err)
				// Non-fatal — fall through to expire/evict so a rebook
				// hiccup doesn't strand lapsed grants un-swept.
			}
			if _, err := w.SendContext(ctx, ContinuePaidStays(now)); err != nil && ctx.Err() == nil {
				log.Printf("sim/room_sweep: continue paid stays failed: %v", err)
			}
			if _, err := w.SendContext(ctx, ExpireRoomAccess(now)); err != nil && ctx.Err() == nil {
				log.Printf("sim/room_sweep: expire failed: %v", err)
				continue
			}
			if _, err := w.SendContext(ctx, EvictExpiredOccupants(now)); err != nil && ctx.Err() == nil {
				log.Printf("sim/room_sweep: evict failed: %v", err)
			}
			// LLM-798: camp fires burn down by the clock — turn their sprites.
			if _, err := w.SendContext(ctx, UpdateCampFires(now)); err != nil && ctx.Err() == nil {
				log.Printf("sim/room_sweep: camp fires failed: %v", err)
			}
		}
	}
}
