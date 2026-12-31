package sim

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// checkpoint.go — full-fidelity checkpoint snapshot + the periodic
// checkpoint driver.
//
// The durable checkpoint writer (pg.SaveWorld) runs a multi-second
// Postgres transaction. Running that on the world goroutine (the only
// goroutine allowed to touch live world state) would stall all command
// processing for the duration of the write. Instead the world goroutine
// does a fast in-memory deep-clone of the eight checkpoint aggregates into
// an immutable CheckpointSnapshot, and the slow Tx runs OFF the world
// goroutine against that frozen copy. The deep-clone is the quiescence
// point, not the Tx.
//
// Why not the slim Snapshot (snapshot.go): Snapshot.Actors holds
// *ActorSnapshot, the perception/admin view, which deliberately drops
// fields a durable checkpoint needs (Inventory — only an InventoryHash —
// RoomAccess, Attributes, ProduceState/RestockPolicy, Home/WorkStructureID,
// Schedule*, InsideRoomID, warrants). Checkpointing from it would silently
// lose persisted actor state on restart. CheckpointSnapshot carries full
// *Actor (and full clones of the other aggregates) so the write is lossless.

// CheckpointSnapshot is a full-fidelity, immutable deep-clone of exactly the
// aggregates pg.SaveWorld persists. Every field is a complete deep copy, so
// the durable write can run off the world goroutine without racing world
// mutations. Built by World.BuildCheckpointSnapshot on the world goroutine.
type CheckpointSnapshot struct {
	Actors map[ActorID]*Actor
	// AwayActors are the people who are not in the village now (LLM-1542). Everybody
	// joins the two for the write.
	AwayActors     map[ActorID]*Actor
	Structures     map[StructureID]*Structure
	Huddles        map[HuddleID]*Huddle
	Scenes         map[SceneID]*Scene
	Orders         map[OrderID]*Order
	VillageObjects map[VillageObjectID]*VillageObject
	// LaborContracts is the accepted-but-unsettled subset of World.LaborLedger
	// — en_route + working offers only (LLM-259). Filtered at build time (below):
	// pending and terminal offers are never checkpointed. SaveWorld mirrors this
	// exact set into labor_contract, so a restart resumes the arrangement.
	LaborContracts map[LaborID]*LaborOffer
	// WageDebts: the wages still owed for finished jobs (LLM-1536), in the same Tx as the
	// purses they are paid from.
	WageDebts map[LaborID]*WageDebt
	// Attention: the letters of each player and what he has seen (LLM-1642), in the same Tx
	// as the events that wrote them. The world's own records: they are never changed in place.
	Attention map[ActorID]*PlayerAttention
	// KnownVillages: the other villages, by id (LLM-1545). Shared, because the world never
	// changes that map in place.
	KnownVillages   map[string]KnownVillage
	Environment     WorldEnvironment
	Phase           Phase
	MutableSettings MutableWorldSettings
	// RecurringVisitors — the durable returner set (LLM-372). Cloned whole and
	// upserted (NO sweep) by SaveWorld so a memorable traveler's identity + per-PC
	// familiarity + next_return_at survive restart and fire a return days out.
	RecurringVisitors map[RecurringVisitorID]*RecurringVisitor
	// CourtCases — the magistrates' docket and rulings (LLM-695). Cloned whole
	// and upserted (NO sweep) by SaveWorld, in the same Tx as the actors, so a
	// pay order's coin and the case's ruled status persist together.
	CourtCases map[CourtCaseID]*CourtCase
	// DoorNotes — every door note (LLM-19), read or not, cloned and upserted (NO
	// sweep) by SaveWorld.
	DoorNotes map[DoorNoteID]*DoorNote
	// StoryProgress — each player's story beats (LLM-892), deep-cloned and
	// written with the generation-marker sweep by SaveWorld.
	StoryProgress map[ActorID]map[StoryMissionID]*StoryProgress
	// ContactPairs — the per-pair conversational recency trail (LLM-547),
	// flattened to ordered-pair rows and upserted into actor_contact by
	// SaveWorld. Like RecurringVisitors this is a plain upsert with NO
	// generation-marker sweep: a pair that stops being written simply ages past
	// the recall horizon and is dropped at the next load, so there is nothing
	// for a sweep to reclaim. Flattened at build time so the durable write
	// walks a stable, deterministic slice.
	ContactPairs []ContactPair
	// ContactRecallHorizon is the world's configured horizon, carried so the
	// reclamation window can be derived without reaching back into live Settings.
	ContactRecallHorizon time.Duration
	// ContactStaleBefore / ContactValidUntil bound the window a timestamp must
	// fall inside to keep its row alive. SaveSnapshot deletes any actor_contact
	// row with NO timestamp in [ContactStaleBefore, ContactValidUntil].
	//
	// This is the table's ONLY deletion path, and it is not optional
	// bookkeeping. A visitor whose name is outside the persona table gets a
	// FRESH ActorID every visit (vstr-<8hex>; a persona keeps one fixed id,
	// LLM-1114), and this ledger covers visitors deliberately, so without a
	// delete the pair count grows for the life of the world — the live actor
	// count bounds how many pairs are ACTIVE, not how many have ever existed.
	//
	// The UPPER bound exists because the lower one alone is not enough. A row
	// holding a future timestamp — an out-of-band edit, a clock correction —
	// has its maximum in the future forever, so a "max < cutoff" predicate can
	// never reach it, while the loader drops that value on the way in. The row
	// would then be invisible to the engine and immortal in Postgres,
	// re-creating the unbounded growth this delete exists to prevent. Bounding
	// both ends makes the sweep agree with RehydrateContactLedger about what
	// counts as a real contact, which is the property that actually matters.
	//
	// Both zero means no window is established (a caller that built a snapshot
	// without going through CheckpointNow), and the writer skips the delete
	// rather than guessing.
	ContactStaleBefore time.Time
	ContactValidUntil  time.Time

	// SightingPairs — the per-pair last-sighting record (LLM-1110), flattened
	// for actor_sighting. Upserted by SaveWorld, then rows outside
	// [SightingStaleBefore, SightingValidUntil] are deleted — the table's only
	// reclamation path, needed for the same reason as actor_contact's (a visitor
	// gets a fresh id every visit). The window is stamped by StampSightingWindow
	// off the world goroutine; both zero skips the delete.
	SightingPairs       []SightingPair
	SightingStaleBefore time.Time
	SightingValidUntil  time.Time
}

// StampSightingWindow sets the sighting reclamation window from a wall-clock
// reading: SightingWindow back, ContactFutureSkewTolerance ahead — the same
// bounds RehydrateSightingLedger applies, so the delete removes exactly what
// the loader would refuse. Called by CheckpointNow next to StampContactWindow.
func (cp *CheckpointSnapshot) StampSightingWindow(now time.Time) {
	if cp == nil || now.IsZero() {
		return
	}
	cp.SightingStaleBefore = now.Add(-SightingWindow)
	cp.SightingValidUntil = now.Add(ContactFutureSkewTolerance)
}

// StampContactWindow sets the contact-trail reclamation window from a wall-clock
// reading. Called by CheckpointNow off the world goroutine — the snapshot build
// itself must not read the clock.
//
// A zero horizon (a snapshot built before the field existed, or a hand-built
// one) leaves the window unset rather than defaulting, so the delete is skipped
// instead of running against a horizon nobody chose.
func (cp *CheckpointSnapshot) StampContactWindow(now time.Time) {
	if cp == nil || cp.ContactRecallHorizon <= 0 || now.IsZero() {
		return
	}
	cp.ContactStaleBefore = now.Add(-cp.ContactRecallHorizon)
	cp.ContactValidUntil = now.Add(ContactFutureSkewTolerance)
}

// MutableWorldSettings is the settings payload the checkpoint persists back to
// the setting kv table.
//
// It used to be a hand-listed struct of ~28 named fields, mirrored by hand in
// three more places (the pg writer's row literal, the mem repo's field-by-field
// apply, and the umbilical read DTO). Those lists drifted — the mem mirror was
// missing the eco and merchant knobs outright — and a newly-tunable setting
// only became durable if someone remembered to widen all of them. LLM-577
// replaces the list with Rows, projected from the sim settings registry, so a
// registered setting is persisted by construction.
//
// Rows is key -> stored-string in exactly the encoding the loader parses:
// scalar ints for duration keys (unit from the key suffix), "true"/"false" for
// bools, minimal round-trippable floats.
//
// NOTE Rows carries RAW field values. The old builder persisted
// eco_audience_idle_seconds as the RESOLVED value (PCAudienceIdleAfter turns a
// stored 0 into the default); it now round-trips the 0 unchanged. Harmless —
// the loader seeds the default and PCAudienceIdleAfter still resolves 0 at read
// time, so the effective horizon is the same either way — but the stored row
// now reflects what is actually in memory rather than a derived figure.
//
// Value type: the map is freshly built per snapshot and never mutated after,
// so the plain copy into CheckpointSnapshot needs no clone.
type MutableWorldSettings struct {
	Rows map[string]string
}

// BuildCheckpointSnapshot deep-clones the eight checkpoint aggregates into an
// immutable CheckpointSnapshot.
//
// MUST run on the world goroutine — it reads the live maps directly. Off-
// goroutine callers (the checkpointer) reach it via CheckpointSnapshotCommand
// / CheckpointNow, never by calling this method against a running world from
// another goroutine. (Tests that build a world without starting Run may call
// it directly, since nothing else is mutating the maps.)
//
// WorldEnvironment and Phase are value types — a plain assignment copies them.
func (w *World) BuildCheckpointSnapshot() *CheckpointSnapshot {
	w.Environment.SaveNumber++ // also for a save that fails: a number is never used twice
	w.numberThings()
	cp := &CheckpointSnapshot{
		Actors:          make(map[ActorID]*Actor, len(w.Actors)),
		AwayActors:      make(map[ActorID]*Actor, len(w.AwayActors)),
		Structures:      make(map[StructureID]*Structure, len(w.Structures)),
		Huddles:         make(map[HuddleID]*Huddle, len(w.Huddles)),
		Scenes:          make(map[SceneID]*Scene, len(w.Scenes)),
		Orders:          make(map[OrderID]*Order, len(w.Orders)),
		VillageObjects:  make(map[VillageObjectID]*VillageObject, len(w.VillageObjects)),
		LaborContracts:  make(map[LaborID]*LaborOffer),
		Environment:     w.Environment,
		Phase:           w.Phase,
		MutableSettings: MutableWorldSettings{Rows: PersistableSettingRows(&w.Settings)},
	}
	// LLM-843: the omen record holds a map and a slice the world goroutine edits
	// (takeArmedOmen), and SaveWorld encodes it off that goroutine — copy it.
	cp.Environment.Omens = w.Environment.Omens.Clone()
	cp.Environment.TownShare = w.Environment.TownShare.Clone()
	// LLM-877: the shortage record is edited in place the same way (the
	// LastPeddlerAt stamps, pruneResolvedShortages compacting it) — copy it.
	cp.Environment.InputShortages = slices.Clone(w.Environment.InputShortages)
	// LLM-372: clone the durable returner set. Upserted (not swept) by SaveWorld —
	// these rows outlive the visit, unlike the in-flight visitor mirror.
	if len(w.RecurringVisitors) > 0 {
		cp.RecurringVisitors = make(map[RecurringVisitorID]*RecurringVisitor, len(w.RecurringVisitors))
		for id, rv := range w.RecurringVisitors {
			cp.RecurringVisitors[id] = cloneRecurringVisitor(rv)
		}
	}
	if len(w.CourtCases) > 0 {
		cp.CourtCases = make(map[CourtCaseID]*CourtCase, len(w.CourtCases))
		for id, c := range w.CourtCases {
			cp.CourtCases[id] = c.Clone()
		}
	}
	if len(w.DoorNotes) > 0 {
		cp.DoorNotes = make(map[DoorNoteID]*DoorNote, len(w.DoorNotes))
		for id, n := range w.DoorNotes {
			cp.DoorNotes[id] = n.Clone()
		}
	}
	cp.StoryProgress = CloneStoryProgress(w.StoryProgress)
	// LLM-547: flatten the per-pair contact ledger. FlattenContactLedger copies
	// every trail slice, so the durable write off the world goroutine can never
	// walk a slice a later Speak is appending to.
	cp.ContactPairs = FlattenContactLedger(w.ContactLedger)
	// The horizon only — the window itself is stamped by CheckpointNow, which is
	// off the world goroutine and may read the clock.
	cp.ContactRecallHorizon = w.ContactRecallHorizon()
	// LLM-1110: flatten the last-sighting record. Records are plain values, so
	// the slice holds its own copies.
	cp.SightingPairs = FlattenSightingLedger(w.SightingLedger)
	for id, a := range w.Actors {
		cp.Actors[id] = CloneActor(a)
	}
	for id, a := range w.AwayActors {
		cp.AwayActors[id] = CloneActor(a)
	}
	for id, s := range w.Structures {
		cp.Structures[id] = CloneStructure(s)
	}
	for id, h := range w.Huddles {
		cp.Huddles[id] = CloneHuddle(h)
	}
	for id, s := range w.Scenes {
		cp.Scenes[id] = CloneScene(s)
	}
	for id, o := range w.Orders {
		cp.Orders[id] = CloneOrder(o)
	}
	for id, v := range w.VillageObjects {
		cp.VillageObjects[id] = CloneVillageObject(v)
	}
	// LLM-259: carry only the ACCEPTED, non-terminal labor contracts (booked, en_route,
	// working). pending (unaccepted market chatter) and terminal (settled/failed)
	// offers stay transient — the whole point is to resume an accepted arrangement
	// across restart, not to persist the ephemeral solicitation churn. This filter
	// is the single authoritative gate; the trailing delete-stale in SaveSnapshot
	// then sweeps a contract that left the accepted set between checkpoints.
	for id, o := range w.LaborLedger {
		if o == nil || (o.State != LaborStateBooked && o.State != LaborStateEnRoute && o.State != LaborStateWorking) {
			continue
		}
		cp.LaborContracts[id] = CloneLaborOffer(o)
	}
	cp.WageDebts = cloneWageDebts(w.WageDebts)
	if w.attention != nil {
		cp.Attention = w.attention.Players
	}
	cp.KnownVillages = w.KnownVillages
	return cp
}

// CheckpointSnapshotCommand returns a Command whose Fn builds a
// CheckpointSnapshot on the world goroutine. The checkpointer SendContexts
// this, then runs the durable write off-goroutine against the result.
func CheckpointSnapshotCommand() Command {
	return Command{
		Fn: func(w *World) (any, error) {
			return w.BuildCheckpointSnapshot(), nil
		},
	}
}

// CheckpointFunc persists a CheckpointSnapshot durably. The production impl
// adapts pg.SaveWorld (the entrypoint wraps it: func(ctx, cp) error {
// return pg.SaveWorld(ctx, repo, cp) }); tests pass a fake. It is a func
// rather than an interface so the durable-write package (pg) stays out of
// sim's import graph — sim owns the cadence + clone, pg owns the SQL, the
// entrypoint composes them.
type CheckpointFunc func(ctx context.Context, cp *CheckpointSnapshot) error

// defaultCheckpointInterval is the fallback cadence when
// WorldSettings.CheckpointInterval is unset (<= 0). Matches the locked-plan
// default; environment config tunes it via the checkpoint_interval_seconds
// setting that EnvironmentRepo loads.
const defaultCheckpointInterval = 60 * time.Second

// CheckpointHealth is the operator-visible health of the durable checkpoint
// loop. The checkpointer records every periodic attempt's outcome here; the
// umbilical reads a Snapshot. In-memory and lossy-on-restart — transient
// diagnostics, no durability need (see shared GUIDELINES) — and safe for
// concurrent use: the checkpointer writes, umbilical request goroutines read.
//
// Why this exists (ZBBS-HOME-334): a failed checkpoint was previously
// log-and-continue with NO operator-visible signal. A duplicate-key abort
// (ZBBS-HOME-333) wedged every world checkpoint for ~an hour, observable only
// by SSHing in and grepping the journal — the umbilical's /errors ring is
// HTTP-response-only and the checkpointer isn't a tracked /ticker-health
// driver, so nothing surfaced it. A non-zero ConsecutiveFailures or a stale
// LastSuccessAt is the at-a-glance "durability is broken" signal that was
// missing. A nil *CheckpointHealth is a no-op on every method, so callers
// (and tests) that don't care can pass nil.
type CheckpointHealth struct {
	mu                  sync.Mutex
	lastAttemptAt       time.Time
	lastSuccessAt       time.Time
	lastFailureAt       time.Time
	consecutiveFailures int
	totalSuccesses      uint64
	totalFailures       uint64
	lastError           string
	lastClamps          []Clamp
	lastClampCount      int
	totalClamps         uint64
}

// CheckpointHealthSnapshot is an immutable point-in-time copy of a
// CheckpointHealth, suitable for serialization to the umbilical.
type CheckpointHealthSnapshot struct {
	LastAttemptAt       time.Time `json:"last_attempt_at"`
	LastSuccessAt       time.Time `json:"last_success_at"`
	LastFailureAt       time.Time `json:"last_failure_at"`
	ConsecutiveFailures int       `json:"consecutive_failures"`
	TotalSuccesses      uint64    `json:"total_successes"`
	TotalFailures       uint64    `json:"total_failures"`
	LastError           string    `json:"last_error"`

	// LastClampCount is how many out-of-range values the MOST RECENT successful
	// checkpoint had to correct to be persistable (LLM-392) — zero on a clean
	// one, which is the normal state. It is deliberately last-checkpoint rather
	// than cumulative so the derived alarm self-clears the moment the world stops
	// producing impossible values; TotalClamps keeps the running tally.
	LastClampCount int     `json:"last_clamp_count"`
	LastClamps     []Clamp `json:"last_clamps,omitempty"`
	TotalClamps    uint64  `json:"total_clamps"`
}

// RecordSuccess marks a successful checkpoint at now: clears the consecutive-
// failure streak and the last-error string, and replaces the clamp detail with
// whatever THIS checkpoint had to correct (clamps may be nil / empty, which is
// the healthy case and clears any previous report). Nil-safe.
//
// Clamps are recorded on success only. A checkpoint that clamped and then failed
// anyway persisted nothing, so its corrections never happened as far as the
// durable state is concerned — and the failure raises the louder alarm regardless.
func (h *CheckpointHealth) RecordSuccess(now time.Time, clamps *ClampReport) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastAttemptAt = now
	h.lastSuccessAt = now
	h.consecutiveFailures = 0
	h.totalSuccesses++
	h.lastError = ""
	// Total() and Clamps() are nil-safe, so a caller with nothing to report may
	// pass nil (tests do) and simply clears the previous checkpoint's detail.
	total := clamps.Total()
	h.lastClampCount = total
	h.lastClamps = clamps.Clamps()
	h.totalClamps += uint64(total)
}

// RecordFailure marks a failed checkpoint at now, advancing the consecutive-
// failure streak and stashing the error string for the operator. Nil-safe.
func (h *CheckpointHealth) RecordFailure(now time.Time, err error) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastAttemptAt = now
	h.lastFailureAt = now
	h.consecutiveFailures++
	h.totalFailures++
	if err != nil {
		h.lastError = err.Error()
	}
}

// Snapshot returns an immutable copy of the current health. Nil-safe (returns
// the zero value), so the umbilical handler works even before any wiring.
func (h *CheckpointHealth) Snapshot() CheckpointHealthSnapshot {
	if h == nil {
		return CheckpointHealthSnapshot{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return CheckpointHealthSnapshot{
		LastAttemptAt:       h.lastAttemptAt,
		LastSuccessAt:       h.lastSuccessAt,
		LastFailureAt:       h.lastFailureAt,
		ConsecutiveFailures: h.consecutiveFailures,
		TotalSuccesses:      h.totalSuccesses,
		TotalFailures:       h.totalFailures,
		LastError:           h.lastError,
		LastClampCount:      h.lastClampCount,
		// Copied, not aliased: the snapshot is handed to umbilical request
		// goroutines that outlive this lock.
		LastClamps:  append([]Clamp(nil), h.lastClamps...),
		TotalClamps: h.totalClamps,
	}
}

// RunCheckpointer drives periodic durable checkpoints. The caller starts it
// in a goroutine alongside World.Run; it returns when ctx is cancelled.
//
// Each tick performs one CheckpointNow: a deep-clone on the world goroutine
// (fast) followed by the durable write off the world goroutine (slow). The
// loop is sequential — at most one checkpoint write is in flight at a time.
// Each completed attempt's outcome is recorded on health (nil-safe) so the
// umbilical can surface checkpoint health remotely (ZBBS-HOME-334).
//
// There is NO immediate first checkpoint: a freshly-loaded world is identical
// to what is already on disk, so the first write waits a full interval. The
// final, authoritative checkpoint at shutdown is the caller's responsibility
// (cancel ctx, wait for this to return, then call CheckpointNow with a fresh
// context while the world goroutine is still alive).
func RunCheckpointer(ctx context.Context, w *World, save CheckpointFunc, health *CheckpointHealth) {
	interval := readCheckpointInterval(ctx, w)
	if ctx.Err() != nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	log.Printf("sim/checkpoint: periodic checkpointer started (interval %s)", interval)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			start := time.Now()
			clamps, err := CheckpointNow(ctx, w, save)
			// A shutdown racing this tick cancels the in-flight write; that's
			// not a real failure, so don't record or log it — the <-ctx.Done()
			// case returns on the next loop iteration.
			if ctx.Err() != nil {
				continue
			}
			if err != nil {
				health.RecordFailure(time.Now(), err)
				log.Printf("sim/checkpoint: %v", err)
			} else {
				finished := time.Now()
				health.RecordSuccess(finished, clamps)
				// ZBBS-HOME-399: log every successful periodic checkpoint so an
				// operator can confirm checkpointing is alive — and spot duration
				// creep — from journalctl alone, instead of polling the DB's
				// snapshot_gen. Each line IS one gen advance. One line per
				// interval (default 60s) is negligible under default journald
				// rotation. Failures already log above; shutdown's final
				// checkpoint logs separately (cmd/engine).
				log.Printf("sim/checkpoint: written ok (%s)", finished.Sub(start).Round(time.Millisecond))
				// LLM-392: a clamped checkpoint is a SUCCESSFUL one — durability is
				// intact, which is the entire point — but it means a live bug wrote a
				// value no valid world state can hold. Logged right after the success
				// line so journalctl carries the evidence next to the write it
				// describes; the alarm (checkpoint_clamped) does the shouting on the
				// umbilical.
				if !clamps.Clean() {
					log.Printf("sim/checkpoint: CLAMPED — %s", clamps.Summary())
				}
			}
		}
	}
}

// CheckpointNow performs one checkpoint: build the clone on the world goroutine
// (via SendContext), project its out-of-range scalars back onto their legal
// ranges, then run the durable write off the world goroutine against that clone.
// Exposed so the shutdown path can force a final checkpoint synchronously after
// stopping the periodic loop — call it with a FRESH context (not the cancelled
// run/checkpointer context) so the build send and the durable write both complete.
//
// Returns the clamp report alongside the error: a non-empty report means the
// world produced values no valid world state can hold and the checkpoint had to
// correct them to persist at all (LLM-392 — see checkpoint_clamp.go). It is
// returned even when the write then fails, so a caller can log both; the report
// is never nil.
//
// The clamp deliberately sits HERE rather than in the writer, so the periodic
// loop and the shutdown checkpoint cannot diverge: there is exactly one path from
// a live world to a durable one, and it runs through this function.
//
// One at a time, from the snapshot to the end of the write. So a checkpoint never writes an
// older village over a newer one, and whoever ran one himself knows that the database has
// at least that (LLM-1611, a growth of the land that is taken back).
func CheckpointNow(ctx context.Context, w *World, save CheckpointFunc) (*ClampReport, error) {
	empty := &ClampReport{}
	// The wait for the one before it ends with ctx, which a mutex could not do: a channel
	// with room for one value is a lock that select can wait for.
	select {
	case w.checkpointing <- struct{}{}:
		defer func() { <-w.checkpointing }()
	case <-ctx.Done():
		return empty, fmt.Errorf("wait for another checkpoint: %w", ctx.Err())
	}
	res, err := w.SendContext(ctx, CheckpointSnapshotCommand())
	if err != nil {
		return empty, fmt.Errorf("build checkpoint snapshot: %w", err)
	}
	cp, ok := res.(*CheckpointSnapshot)
	if !ok {
		return empty, fmt.Errorf("checkpoint snapshot command returned %T, want *CheckpointSnapshot", res)
	}
	// LLM-547: stamp the contact-trail reclamation window. Done HERE, off the
	// world goroutine, for the same reason the clamp is: this is the one path
	// from a live world to a durable one, so the periodic loop and the shutdown
	// checkpoint cannot diverge.
	//
	// It reads the wall clock, which is why it is not in BuildCheckpointSnapshot
	// — that runs on the world goroutine, where the engine takes its time as a
	// parameter rather than reading it. There is no world-side clock to use
	// instead: Environment.Now is documented restart-lossy and is in fact never
	// advanced by anything, so a cutoff derived from it would be the zero time
	// and the reclamation would silently never run.
	//
	// A caller invoking SaveWorld directly (integration tests) stamps these
	// itself; both zero means "no window established", and the writer skips the
	// delete rather than guessing.
	cp.StampContactWindow(time.Now().UTC())
	cp.StampSightingWindow(time.Now().UTC())
	clamps := cp.ClampToPersistable()
	if err := save(ctx, cp); err != nil {
		return clamps, err
	}
	w.saveNumbers.saved.Store(cp.Environment.SaveNumber)
	return clamps, nil
}

// saveNumbers is what the village says of its saves to the coordinator, which finds out
// from it that a village was restored from a backup (coordinator/sanity.go, LLM-1546).
// Atomics, because the link asks also when the world stands still.
type saveNumbers struct {
	loaded atomic.Int64 // of the save that this process began with
	saved  atomic.Int64 // of the last one that succeeded
}

// SaveNumbers returns the number of the save that this process began with, and of the last
// save that is in the database. Any goroutine may ask.
func (w *World) SaveNumbers() (loaded, saved int64) {
	loaded = w.saveNumbers.loaded.Load()
	return loaded, max(loaded, w.saveNumbers.saved.Load())
}

// readCheckpointInterval reads WorldSettings.CheckpointInterval via a
// context-aware Command (settings live on world-goroutine-owned state), with
// a non-zero fallback. Read once at checkpointer startup; a Settings change
// mid-run takes effect on the next process start (production tuning is
// config + restart, not hot-reload).
//
// SendContext (not Send) so a shutdown racing startup unblocks instead of
// deadlocking on a send to a not-yet-running or already-dead cmds channel; the
// caller checks ctx.Err() after this returns and bails before installing the
// ticker. The non-zero fallback also keeps time.NewTicker from panicking on a
// zero interval. Mirrors cascade/idle_backstop.go readSweepInterval.
func readCheckpointInterval(ctx context.Context, w *World) time.Duration {
	res, err := w.SendContext(ctx, Command{Fn: func(world *World) (any, error) {
		interval := world.Settings.CheckpointInterval
		if interval <= 0 {
			interval = defaultCheckpointInterval
		}
		return interval, nil
	}})
	if err != nil {
		return defaultCheckpointInterval
	}
	interval, ok := res.(time.Duration)
	if !ok || interval <= 0 {
		return defaultCheckpointInterval
	}
	return interval
}
