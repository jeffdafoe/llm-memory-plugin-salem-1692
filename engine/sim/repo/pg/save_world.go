package pg

import (
	"context"
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// SaveWorld orchestrates a full pg-backed checkpoint of a
// sim.CheckpointSnapshot — the write-side mirror of LoadWorld. It opens one
// transaction via repo.Begin,
// calls every checkpointed aggregate's SaveSnapshot inside that single Tx,
// plus SaveMutableSettings for the runtime-tunable settings subset
// (ZBBS-WORK-363 — zoom floors + agent-ticks pause, the only setting rows the
// checkpoint writes), and commits atomically. Any sub-repo error aborts the whole checkpoint:
// the deferred Rollback discards every write, so a crash or failure mid-
// checkpoint can never leave persistent state half-updated (the GUIDELINES
// consistency line — transient state may be lossy on crash, persistent
// state must stay consistent).
//
// # Aggregates checkpointed
//
// The eight aggregates that own mutable world state and expose SaveSnapshot:
// VillageObjects, Structures, Huddles, Scenes, Actors, LaborContracts, Orders,
// Environment (env + phase only). Each SaveSnapshot is a full-snapshot replace via the
// generation-marker pattern — bump a per-table gen sequence, UPSERT every
// live row at the new gen, then DELETE rows still bearing an older gen.
// Rows absent from the in-memory map (an actor who left, a closed scene)
// are swept by that delete-stale step, so the checkpoint is a true mirror
// of the World, not an append.
//
// Things (LLM-1682) are the goods of the people and the shelves in those aggregates, in one table
// of their own. Its rows are compared and not marked: things.go in this package.
//
// # Not checkpointed (deliberately)
//
//   - Assets / Recipes / Terrain — reference data, loaded at startup and
//     hot-reloaded on SIGHUP, never written by the engine loop. They have no
//     SaveSnapshot. A save of painted land writes village_terrain directly
//     (TerrainRepo.Save). ItemKinds is reference data too: the operator's item/set
//     edit writes item_kind directly (UpsertItemKind), never the checkpoint.
//   - ActionLog / TickTelemetry — append-only sinks, not snapshot state. The number
//     of the last action-log row is in the checkpoint (Environment.DurableLogSeq), so
//     the next start can tell which rows are newer than it (LLM-1370).
//   - Quotes / PayLedger — intentionally restart-lossy: no repo in the
//     sim.Repository facade and none planned. Pending entries lock no
//     coins/stock/presence and carry short TTLs, so losing them on restart
//     is materially harmless (decided 2026-05-20).
//
// # No notImpl tolerance (unlike LoadWorld)
//
// LoadWorld tolerates notImpl sub-repos during cutover-prep because a
// missing read just leaves an empty default. A missing WRITE is different:
// silently skipping an aggregate's checkpoint would drop live state on the
// next restart. So SaveWorld has no requireAllImpl flag — every SaveSnapshot
// error (including errNotImpl from a stub) is a hard failure that rolls the
// whole Tx back. All eight writers are real pg-impls today (pg.NewRepository
// wires only ActionLog + TickTelemetry as notImpl, and neither is a
// checkpoint writer), so this is the all-or-nothing contract, not a
// limitation.
//
// # Write order IS FK-load-bearing: Orders before Actors
//
// The v2 rewrite dropped nearly every cross-aggregate FK among these tables
// (Slices 11-13: actor->huddle, scene_huddle->village_object, actor->
// structure/room were all dropped, and the new scene table's structure /
// huddle refs were created as TEXT soft-refs with no FK), moving that
// consistency to Go-side validation at LoadWorld. ONE cross-aggregate FK
// survived the purge: room_access.granted_via_ledger_id -> pay_ledger(id)
// (subspace_access_granted_via_ledger_id_fkey, NOT deferred — checked at
// statement time). room_access is written by Actors.SaveSnapshot;
// pay_ledger by Orders.SaveSnapshot. So Orders MUST run before Actors:
// when an order is minted, accepted, and delivered with a room grant all
// inside one checkpoint window (instant-settle lodging does this in ~3s),
// both rows are new to the same SaveWorld, and saving the grant before its
// ledger row aborts the checkpoint — permanently, since the same snapshot
// state re-fails every cycle (ZBBS-HOME-451, live wedge 2026-06-12).
// pay_ledger's only outbound FKs are item_kind (startup reference data)
// and its parent_id self-ref, so running Orders early is safe. The
// remaining FKs on checkpoint tables are within-aggregate child->parent
// ON DELETE CASCADE (e.g. actor_need->actor, structure_room->structure,
// scene_huddle_ref->scene), which each SaveSnapshot already orders
// parent-before-children internally — those impose no cross-aggregate
// ordering.
//
// # Concurrency
//
// SaveWorld reads a sim.CheckpointSnapshot — a full-fidelity, immutable
// deep-clone of the eight aggregates built by World.BuildCheckpointSnapshot
// on the world goroutine. Because the snapshot is frozen and disconnected
// from live world state, the slow Tx here runs safely OFF the world
// goroutine while the world keeps processing commands. The quiescence point
// is the in-memory clone, not this multi-second write. sim.RunCheckpointer
// (the periodic driver) and the entrypoint's shutdown path compose the
// clone-then-write; see engine/sim/checkpoint.go.
func SaveWorld(ctx context.Context, repo sim.Repository, cp *sim.CheckpointSnapshot) error {
	if cp == nil {
		return fmt.Errorf("pg SaveWorld: nil checkpoint snapshot")
	}
	// LLM-1542: the people who are away are in the actor table too. Whoever is not written
	// here is deleted, with his memories.
	everybody, err := cp.Everybody()
	if err != nil {
		return fmt.Errorf("pg SaveWorld: %w", err)
	}

	tx, err := repo.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pg SaveWorld: begin tx: %w", err)
	}
	// Roll back unless we reach a clean Commit. After a successful Commit
	// the tx is already closed, so the deferred Rollback is a no-op and its
	// error is intentionally discarded; on any early return below it's what
	// actually unwinds the partial checkpoint.
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if err := repo.VillageObjects.SaveSnapshot(ctx, tx, cp.VillageObjects); err != nil {
		return fmt.Errorf("pg SaveWorld: VillageObjects.SaveSnapshot: %w", err)
	}
	if err := repo.Structures.SaveSnapshot(ctx, tx, cp.Structures); err != nil {
		return fmt.Errorf("pg SaveWorld: Structures.SaveSnapshot: %w", err)
	}
	if err := repo.Huddles.SaveSnapshot(ctx, tx, cp.Huddles); err != nil {
		return fmt.Errorf("pg SaveWorld: Huddles.SaveSnapshot: %w", err)
	}
	if err := repo.Scenes.SaveSnapshot(ctx, tx, cp.Scenes); err != nil {
		return fmt.Errorf("pg SaveWorld: Scenes.SaveSnapshot: %w", err)
	}
	// Orders before Actors — room_access (actors aggregate) carries a real,
	// non-deferred FK to pay_ledger (orders aggregate); see the write-order
	// section in the doc comment above (ZBBS-HOME-451).
	if err := repo.Orders.SaveSnapshot(ctx, tx, cp.Orders); err != nil {
		return fmt.Errorf("pg SaveWorld: Orders.SaveSnapshot: %w", err)
	}
	if err := repo.Actors.SaveSnapshot(ctx, tx, everybody); err != nil {
		return fmt.Errorf("pg SaveWorld: Actors.SaveSnapshot: %w", err)
	}
	// LLM-1682: the goods of everybody, after their owners and the shops that they lie in: each
	// row has foreign keys to them. A repo without this tier cannot save: the packs would be lost.
	things, err := cp.Things(everybody)
	if err != nil {
		return fmt.Errorf("pg SaveWorld: %w", err)
	}
	if err := repo.Things.SaveSnapshot(ctx, tx, things); err != nil {
		return fmt.Errorf("pg SaveWorld: Things.SaveSnapshot: %w", err)
	}
	// LLM-369: the in-flight visitor mirror — the COMPLEMENT of Actors.SaveSnapshot
	// (which skips VisitorState != nil). Handed the same cp.Actors map, it persists
	// exactly the visitor subset the actor aggregate drops. Same Tx, so a crash
	// can't split a visitor's persistence from the rest of the checkpoint.
	if err := repo.Visitors.SaveSnapshot(ctx, tx, cp.Actors); err != nil {
		return fmt.Errorf("pg SaveWorld: Visitors.SaveSnapshot: %w", err)
	}
	// LLM-372: the durable returner set (recurring_visitor + acquaintance children).
	// Same Tx as Visitors so a visitor's recurring_visitor_id link and the row it
	// points at can never split across a crash. Upsert-only (no sweep) — these rows
	// outlive the visit. No cross-aggregate FK (pc_actor_id is a soft ref), so order
	// relative to the other aggregates is free. Nil-guarded to match the load side
	// (rehydrateRecurringVisitorsOnLoad): a partially-wired repo treats the tier as
	// absent rather than panicking. Production (pg/mem NewRepository) always wires
	// it, and a repo that never wired it also never loaded returners, so cp is empty
	// — the guard can't drop real state.
	if repo.RecurringVisitors != nil {
		if err := repo.RecurringVisitors.SaveSnapshot(ctx, tx, cp.RecurringVisitors); err != nil {
			return fmt.Errorf("pg SaveWorld: RecurringVisitors.SaveSnapshot: %w", err)
		}
	}
	// LLM-695: the magistrates' docket and rulings. Upsert-only, like the
	// returners. In the same Tx as Actors, so a pay order's coin movement and the
	// case's ruled status can never split across a crash. No FK; order is free.
	if repo.CourtCases != nil {
		if err := repo.CourtCases.SaveSnapshot(ctx, tx, cp.CourtCases); err != nil {
			return fmt.Errorf("pg SaveWorld: CourtCases.SaveSnapshot: %w", err)
		}
	}
	// LLM-19: the door notes. Upsert-only; a read note keeps its row.
	if repo.DoorNotes != nil {
		if err := repo.DoorNotes.SaveSnapshot(ctx, tx, cp.DoorNotes); err != nil {
			return fmt.Errorf("pg SaveWorld: DoorNotes.SaveSnapshot: %w", err)
		}
	}
	// LLM-1373: the notices nobody has read yet, of residents and travelers. Same Tx as
	// purses, packs and orders: a crash undoes a change and the notice of it together.
	if repo.ChangeNotices != nil {
		if err := repo.ChangeNotices.SaveSnapshot(ctx, tx, sim.StoreNotices(everybody)); err != nil {
			return fmt.Errorf("pg SaveWorld: ChangeNotices.SaveSnapshot: %w", err)
		}
	}
	// LLM-892: each player's story progress, swept. Same Tx as the actors, so a
	// finished beat and its actor.standing persist together.
	if repo.Story != nil {
		if err := repo.Story.SaveSnapshot(ctx, tx, cp.StoryProgress); err != nil {
			return fmt.Errorf("pg SaveWorld: Story.SaveSnapshot: %w", err)
		}
	}
	// LLM-547: the per-pair conversational recency trail. Upsert plus a single
	// horizon-predicate DELETE — NOT a generation-marker sweep (nothing is
	// marked), but not upsert-only either: a visitor whose name is outside the
	// persona table gets a new ActorID every visit, so without the delete the pair count grows for the life of the world rather
	// than being bounded by the live actor count. No cross-aggregate FK (both ids
	// are soft refs, deliberately, so a departed
	// visitor's row can age out rather than block its actor delete), which makes
	// ordering relative to the other aggregates free. Nil-guarded to match the
	// load side: a partially-wired repo treats the tier as absent rather than
	// panicking, and a repo that never wired it also never loaded a trail, so cp
	// is empty and the guard cannot drop real state.
	if repo.Contacts != nil {
		if err := repo.Contacts.SaveSnapshot(ctx, tx, cp.ContactPairs, cp.ContactStaleBefore, cp.ContactValidUntil); err != nil {
			return fmt.Errorf("pg SaveWorld: Contacts.SaveSnapshot: %w", err)
		}
	}
	// LLM-1110: the last-sighting record. Same posture as actor_contact: soft refs
	// (no FK, so a departed visitor's rows age out instead of blocking its actor
	// delete), an upsert plus a window-predicate delete, order-free. The coverage
	// start rides world_state (Environment.SaveSnapshot above).
	if repo.Sightings != nil {
		if err := repo.Sightings.SaveSnapshot(ctx, tx, cp.SightingPairs, cp.SightingStaleBefore, cp.SightingValidUntil); err != nil {
			return fmt.Errorf("pg SaveWorld: Sightings.SaveSnapshot: %w", err)
		}
	}
	// LLM-259: the accepted-labor-contract mirror (en_route + working). No cross-
	// aggregate FK (worker_id/employer_id are soft TEXT refs to actor, Go-side
	// validated at LoadWorld), so order is free — placed after Actors for
	// readability. Same Tx as everything else, so the DURABLE snapshot is atomic:
	// Postgres never holds paid actor coins while retaining the active
	// labor_contract row, or vice versa. A crash before the next checkpoint rolls
	// both back to the previous checkpoint and the in-memory settlement replays on
	// reload — the standard checkpoint-replay property, so durable coins still
	// settle exactly once. The `labored` row of the settle that was rolled back is
	// marked undone at the reload (undone_actions.go, LLM-1370), so the replayed one
	// is the only one that counts.
	if err := repo.LaborContracts.SaveSnapshot(ctx, tx, cp.LaborContracts); err != nil {
		return fmt.Errorf("pg SaveWorld: LaborContracts.SaveSnapshot: %w", err)
	}
	// LLM-1536: the wages still owed for finished jobs. Same Tx as Actors: a payment on one
	// moves coins and lowers the debt, and a crash undoes both or neither.
	// LLM-1545: the other villages, with the signs that lead there (VillageObjects).
	if repo.KnownVillages != nil {
		if err := repo.KnownVillages.SaveSnapshot(ctx, tx, cp.KnownVillages); err != nil {
			return fmt.Errorf("pg SaveWorld: KnownVillages.SaveSnapshot: %w", err)
		}
	}
	if repo.WageDebts != nil {
		if err := repo.WageDebts.SaveSnapshot(ctx, tx, cp.WageDebts); err != nil {
			return fmt.Errorf("pg SaveWorld: WageDebts.SaveSnapshot: %w", err)
		}
	}
	// LLM-1642: the players' letters, in the same Tx as the coins and orders they tell of.
	if repo.Attention != nil {
		if err := repo.Attention.SaveSnapshot(ctx, tx, cp.Attention); err != nil {
			return fmt.Errorf("pg SaveWorld: Attention.SaveSnapshot: %w", err)
		}
	}
	if err := repo.Environment.SaveSnapshot(ctx, tx, cp.Environment, cp.Phase); err != nil {
		return fmt.Errorf("pg SaveWorld: Environment.SaveSnapshot: %w", err)
	}
	// Runtime-tunable settings (ZBBS-WORK-363) — the 3-key mutable subset, in the
	// same Tx so a crash can't split a config save from the rest of the checkpoint.
	if err := repo.Environment.SaveMutableSettings(ctx, tx, cp.MutableSettings); err != nil {
		return fmt.Errorf("pg SaveWorld: Environment.SaveMutableSettings: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("pg SaveWorld: commit: %w", err)
	}
	committed = true
	return nil
}
