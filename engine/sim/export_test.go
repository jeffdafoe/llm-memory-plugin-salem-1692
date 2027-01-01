package sim

import (
	"fmt"
	"time"
)

// export_test.go re-exports unexported, command-only world helpers under
// their pre-cleanup names so the external `sim_test` package can keep
// calling them. These aliases live in a _test.go file and therefore exist
// only in the test binary — production callers outside the sim package
// have no path to reach them, which is the property the unexport sweep
// is buying.
//
// If you find yourself wanting one of these in a non-test production
// caller, that's a signal you should be issuing a Command instead.
// PlaceActorRaw sets an actor's tile with nothing else: no walkability
// check, no attribution, no event. For a test that needs a state the engine's
// own paths do not make (LLM-1244: someone inside off the door tile after
// boot).
func PlaceActorRaw(id ActorID, pos Position) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, ok := w.Actors[id]
		if !ok {
			return nil, ErrActorNotFound
		}
		a.Pos = pos
		return nil, nil
	}}
}

var (
	SettleUnfinishedCampsOnLoad = settleUnfinishedCampsOnLoad
	PCRestFloor                 = pcRestFloor
	BuildWalkGrid               = buildWalkGrid
	BuildWaterfowlWalkGrid      = buildWaterfowlWalkGrid
	BuildGrazerWalkGrid         = buildGrazerWalkGrid
	ActorIsGrazer               = actorIsGrazer
	GrazerRegion                = grazerRegion
	BuildVillageContextRoster   = buildVillageContextRoster
	ActorIsWaterfowl            = actorIsWaterfowl
	WaterfowlRegion             = waterfowlRegion
	WaterfowlShore              = waterfowlShore
	PickWaterfowlTarget         = pickWaterfowlTarget
	PickFamiliarSpot            = pickFamiliarSpot
	PickPotterSpot              = pickPotterSpot
	EvaluateWaterfowl           = evaluateWaterfowl
	MaxDwellMinutes             = maxDwellMinutes
	FinishOuthouseStay          = finishOuthouseStay
	FallOutOfWatchHut           = fallOutOfWatchHut
	CommonRoomForStructure      = commonRoomForStructure
	CanEnterRoom                = canEnterRoom
	DetermineTransitionFlips    = determineTransitionFlips
	ScheduleFlips               = scheduleFlips
	RegenObjectRefresh          = regenObjectRefresh
	DrawDownStock               = drawDownStock
	CompleteDueSourceActivities = completeDueSourceActivities
	LivestockHeld               = livestockHeld
	HandleHerdTargetOnArrival   = handleHerdTargetOnArrival
	RegenLivestockYield         = regenLivestockYield
	ExecutePCSleep              = executePCSleep
	EmitDamagedObjectNarration  = emitDamagedObjectNarration

	// FireScheduledFlip exposes the post-AfterFunc callback body so the
	// shutdown test can run it synchronously after cancelling the world.
	FireScheduledFlip = fireScheduledFlip

	// Reactor-evaluator helpers — exposed for tests so the unit tests can
	// exercise eligibility and rate-gate primitives without going through
	// a full Command round trip.
	TryStampWarrant         = tryStampWarrant
	ActorReactorDue         = actorReactorDue
	ClearWarrant            = clearWarrant
	NewTickAttemptID        = newTickAttemptID
	ResetReactorStateOnLoad = resetReactorStateOnLoad
	FireScheduledEvaluation = fireScheduledEvaluation
	ArmNextEvaluation       = armNextEvaluation

	// PR 3a reactor helpers — source-aware stamping dedup, the in-flight /
	// recently-consumed source-key bookkeeping, the admission backoff
	// floor, and the terminal-status warrant policy.
	SourceKeySet               = sourceKeySet
	RememberConsumedSourceKey  = rememberConsumedSourceKey
	LastReactorTickAt          = lastReactorTickAt
	ReopenWarrants             = reopenWarrants
	ApplyTerminalWarrantPolicy = applyTerminalWarrantPolicy
	TerminalStatusAddresses    = terminalStatusAddresses
	TerminalStatusAnswered     = terminalStatusAnswered

	// NewRootedCommand exposes the internal cross-boundary root hook so
	// tests can exercise its validation (rejects root == 0 / root >
	// eventSeq) without waiting for PR 3's worker to provide a callsite.
	NewRootedCommand = newRootedCommand

	// CheckHuddleDriftAfterPositionMutation exposes the drift-detection
	// helper so PR 4a tests can exercise it directly inside a Command,
	// without needing the locomotion port (PR 4) to provide a callsite.
	CheckHuddleDriftAfterPositionMutation = checkHuddleDriftAfterPositionMutation

	// AttachHuddleToScene exposes the single-mutation-point huddle/scene
	// attach helper so PR 4a tests can exercise the area-scene 1:1
	// invariant directly, without waiting for PR 4's StartOutdoorHuddle
	// to provide a callsite.
	AttachHuddleToScene = attachHuddleToScene

	// NormalizeOutdoorSceneRadius exposes the LoadWorld settings
	// normalizer so PR 4a can table-test default + clamp behavior.
	NormalizeOutdoorSceneRadius = normalizeOutdoorSceneRadius

	// PR 4 structure-anchor layer — the door / loiter pin / visitor slot
	// helpers. All command-only (read w.VillageObjects / w.Assets /
	// w.Actors) except ComputeLoiterTile, which is a pure function exposed
	// so tests can table-drive the resolution order without a World.
	VillageObjectForStructure = villageObjectForStructure
	ComputeLoiterTile         = computeLoiterTile
	EffectiveLoiterTile       = effectiveLoiterTile
	PickVisitorSlot           = pickVisitorSlot
	PickObjectVisitorSlot     = pickObjectVisitorSlot
	TileOccupiedByOtherActor  = tileOccupiedByOtherActor

	// ExportedNpcMayTurnIn is the LLM-447 voluntary bed-down gate — the predicate
	// sim.TurnIn enforces. Exposed so turn_in_parity_test.go can hold it against
	// perception's snapshot-side mirror of the same rule (buildTurnInChoice); that
	// cross-package seam is the one place the two gates can still drift, since the
	// npcSleepArmFor refactor only unified the two WORLD-side gates.
	ExportedNpcMayTurnIn = npcMayTurnIn

	// ExportedShiftDutyTarget is the engine's side of the go-home and to-work duty, for
	// the parity table against perception's duty steer (go_home_parity_test.go, LLM-1415).
	ExportedShiftDutyTarget = shiftDutyTarget
)

// ActorCanReactNow / ActorCanReactNowAt expose the eligibility gate for
// sim_test. The bare form uses wall-clock now (back-compat with existing call
// sites); the -At form injects a fixed now so timestamp-driven sleep/break
// cases can be pinned deterministically (ZBBS-HOME-329 threaded now through
// actorCanReactNow).
func ActorCanReactNow(w *World, a *Actor) (bool, bool) {
	return actorCanReactNow(w, a, time.Now().UTC())
}

func ActorCanReactNowAt(w *World, a *Actor, now time.Time) (bool, bool) {
	return actorCanReactNow(w, a, now)
}

// VisitorSlotOffsets exposes a copy of the visitor-slot ring so tests can
// assert pickVisitorSlot's scan order without re-declaring the offsets.
var VisitorSlotOffsets = visitorSlotOffsets

// PR 4 locomotion type helpers — pure deep-copy helpers for the
// MoveDestination / MoveIntent types. Exposed so the locomotion-type
// tests can lock the pointer-identity-break contract directly, before
// step 8 wires cloneMoveIntent into CloneActor.
var (
	CloneMoveDestination = cloneMoveDestination
	CloneMoveIntent      = cloneMoveIntent
)

// PR 4 locomotion command-only helpers — read world maps, so they carry
// the "must be inside a Command.Fn" discipline and stay unexported in
// production.
var (
	StructureEntryTile        = structureEntryTile
	ResolvePathTarget         = resolvePathTarget
	StructureMembershipAllows = structureMembershipAllows
	StructureContainingTile   = structureContainingTile
)

// LLM-129 establishment close-up — exposed so the external sim_test integration
// suite can drive the eviction Command against the walkable buildMoveTestWorld
// (the in-package unit tests cover the selection/announce/gate logic directly).
var EvictNonTenantsAtClose = evictNonTenantsAtClose

// PR 4 locomotion ticker — the per-tick scan helpers. EvaluateLocomotion
// is the public Command (tests drive ticks through it directly); the
// rest are command-only internals exposed for focused unit tests.
var (
	ArrivedAtDestination   = arrivedAtDestination
	ClassifyTileBlocker    = classifyTileBlocker
	AdvanceActorLocomotion = advanceActorLocomotion
	// ActorInActiveHuddle is now a real exported func (locomotion_ticker.go, LLM-514
	// needs it in production for the constable dwell), so it is no longer aliased
	// here — tests call the exported func directly.
	UpdateInsideStructureIDFromTileOwnership = updateInsideStructureIDFromTileOwnership
	SetActorInsideStructure                  = setActorInsideStructure
	ArmNextLocomotionTick                    = armNextLocomotionTick
	FireScheduledLocomotionTick              = fireScheduledLocomotionTick
)

// World-rotation substrate primitives — exposed so sim_test can drive
// the determineRotationFlips helper + ticker check primitives without
// those internals being part of the public sim package surface.
var (
	DetermineRotationFlipsForTest = determineRotationFlips
	PickRandomExcluding           = pickRandomExcluding
	PickDeterministicNext         = pickDeterministicNext
	ExcludedByScope               = excludedByScope
	CheckAndRotateForTest         = checkAndRotate
)

// NPC-route substrate primitives — exposed for the npc_route_test
// suite. BuildWalkGridForTest lets tests run pathfinding against the
// real walk grid (the unexported buildWalkGrid is the production
// builder; making it exported would leak walk-grid construction into
// the public surface).
var (
	BuildWalkGridForTest = buildWalkGrid
)

// BuildRouteStopsForTest wraps buildRouteStops with the pre-actor-threading
// (startX, startY) signature the existing route tests use (LLM-514 threaded an
// actor + now through for the enter-vs-loiter entry gate). It builds a throwaway
// actor at that start tile and passes a zero time — none of those tests' candidates
// opt into entering, so the entry gate is never consulted. New enter-aware tests
// drive the real StartNPCRoute path instead.
func BuildRouteStopsForTest(w *World, grid *WalkGrid, startX, startY int, cands []RouteCandidate) []RouteStop {
	return buildRouteStops(w, grid, &Actor{Pos: TilePos{X: startX, Y: startY}}, cands, time.Time{})
}

// The farm-upkeep and repair wakes (LLM-1430), for order_from_maker_wake_test.go, which
// reads the cue beside each. AccrueSaleWear is the wear of a sale at coins, all margin.
var AssessFarmUpkeep = assessFarmUpkeep

// HandleClosedBusinessOnArrival is what writes "found it shut" when a villager arrives.
var HandleClosedBusinessOnArrival = handleClosedBusinessOnArrival

func AccrueSaleWear(w *World, seller ActorID, coins int, at time.Time) {
	accrueStallWear(w, w.Actors[seller], saleWear{Consumers: 1, Amount: coins, Charge: coins}, at)
}

// Phase 3 Group A visitor cascade primitives — exposed so sim_test can
// drive the substrate-side helpers (extractSurname, pickVisitorDestination
// behind a Command, seed-need-map constructor, archetype-pool iteration)
// without those internals being part of the public sim package surface.
var (
	ExtractSurname          = extractSurname
	SeedVisitorNeedsForTest = seedVisitorNeeds
)

// VisitorArchetypePoolForTest returns a copy of the passer-through archetype pool (LLM-455).
// Used by the init-exhaustiveness regression test to assert every passer-through archetype has
// a sprite mapping. Merchant labels are derived, not pooled, so they aren't covered here.
func VisitorArchetypePoolForTest() []string {
	out := make([]string, len(passerThroughArchetypePool))
	copy(out, passerThroughArchetypePool)
	return out
}

// PickVisitorDestinationResult bundles pickVisitorDestination's
// (StructureID, GridPoint, bool) return tuple so the helper can be
// invoked through a Command.
type PickVisitorDestinationResult struct {
	StructureID StructureID
	Anchor      GridPoint
	Ok          bool
}

// PickVisitorDestinationForTest returns a Command that drives the
// unexported pickVisitorDestination helper and packages its three-tuple
// result. Lets sim_test exercise destination preference rules without
// reaching into the cascade tick.
func PickVisitorDestinationForTest() Command {
	return Command{Fn: func(w *World) (any, error) {
		sid, anchor, ok := pickVisitorDestination(w)
		return PickVisitorDestinationResult{StructureID: sid, Anchor: anchor, Ok: ok}, nil
	}}
}

// PR S2 inventory primitives — unexported helpers exposed for direct unit
// tests. TransferItem is called from inside larger transactions (the future
// S4 accept_pay commit path will be its first production caller);
// ResolveItemKind is a command-only internal to Consume but worth direct
// tests so failure modes (ambiguity, case, trim, empty needle) can be
// exercised without driving a full Consume round trip. The dwell-pin
// lookup it used to expose (findNearestVillageObject) was replaced by
// resolveLoiteringObject, covered by loiter_resolve_test.go.
var (
	TransferItem    = transferItem
	ResolveItemKind = resolveItemKind

	// CropStageStateAtPct is the LLM-576 growth-stage selection. Exposed because its
	// edge branches (an overdue plant clamping to the last immature stage, a row
	// with no regrow clock) are unreachable through the world: the regen sweep
	// that would drive the clock also restocks the plant, which flips it ripe
	// before the clamp can be observed.
	CropStageStateAtPct = func(asset *Asset, row *ObjectRefresh, hasStock bool, now time.Time, pct int) string {
		return cropStageState(asset, row, hasStock, now, pct, seasonLookChain(time.June, SnowTierNone))
	}
	ScaledRegrowPeriod = scaledRegrowPeriod

	// The LLM-849 season art pick, for the month × tier × asset table.
	SeasonLookChain = seasonLookChain
	SeasonState     = seasonState

	// CropStageState is CropStageStateAtPct with no regrow scaling, the shape
	// the LLM-576 tests were written against.
	CropStageState = func(asset *Asset, row *ObjectRefresh, hasStock bool, now time.Time) string {
		return cropStageState(asset, row, hasStock, now, 100, seasonLookChain(time.June, SnowTierNone))
	}
)

// ActorsInStructure returns the actor IDs the actorsByStructure secondary
// index attributes to sid — lets PR 4 ticker tests assert the index moves
// in lockstep with InsideStructureID.
func ActorsInStructure(w *World, sid StructureID) []ActorID {
	out := make([]ActorID, 0, len(w.actorsByStructure[sid]))
	for id := range w.actorsByStructure[sid] {
		out = append(out, id)
	}
	return out
}

// OutdoorActorIDs returns the actor IDs the outdoorActors secondary index
// currently holds — lets tests assert lockstep maintenance against
// InsideStructureID across setActorInsideStructure transitions and
// rebuildIndices. Order is undefined; sort if asserting against a fixed
// expected list.
func OutdoorActorIDs(w *World) []ActorID {
	out := make([]ActorID, 0, len(w.outdoorActors))
	for id := range w.outdoorActors {
		out = append(out, id)
	}
	return out
}

// PR 3a reactor tuning constants — exposed so tests can assert TTL / cap /
// backoff behavior against the real values rather than re-declaring them.
const (
	RecentlyConsumedTTL      = recentlyConsumedTTL
	RecentlyConsumedCap      = recentlyConsumedCap
	DefaultMinReactorTickGap = defaultMinReactorTickGap
	DefaultAdmissionBackoff  = defaultAdmissionBackoff
)

// ActorInFlightSourceKeys / ActorRecentlyConsumedSourceKeys expose the
// unexported PR 3a dedup-bookkeeping maps on Actor so sim_test can assert
// the in-flight key set and recently-consumed set without those fields
// being part of the public Actor contract.
func ActorInFlightSourceKeys(a *Actor) map[WarrantSourceKey]struct{} {
	return a.inFlightSourceKeys
}

func ActorRecentlyConsumedSourceKeys(a *Actor) map[WarrantSourceKey]time.Time {
	return a.recentlyConsumedSourceKeys
}

// SetActorInFlightSourceKeys / SetActorRecentlyConsumedSourceKeys let
// sim_test seed the dedup-bookkeeping maps directly when arranging a test
// without driving a full evaluator + completion round trip.
func SetActorInFlightSourceKeys(a *Actor, m map[WarrantSourceKey]struct{}) {
	a.inFlightSourceKeys = m
}

func SetActorRecentlyConsumedSourceKeys(a *Actor, m map[WarrantSourceKey]time.Time) {
	a.recentlyConsumedSourceKeys = m
}

// ActorAwaitingReplyFrom exposes the unexported ZBBS-WORK-370 turn-state map on
// Actor so sim_test can assert which directed awaiting-reply edges an actor
// holds (addressee -> when last addressed) without that field being part of the
// public Actor contract.
func ActorAwaitingReplyFrom(a *Actor) map[ActorID]time.Time {
	return a.awaitingReplyFrom
}

// WorldEventSeq exposes the per-run event counter so sim_test can assert
// EventID monotonicity / "counter starts at 1" without an exported field.
func WorldEventSeq(w *World) uint64 { return w.eventSeq }

// QuoteSeqForTest exposes the per-run QuoteID counter so PR S3 sim_test
// can assert "counter starts at 1" and restart safety-floor behavior.
func QuoteSeqForTest(w *World) uint64 { return w.quoteSeq }

// RebuildIndicesForTest exposes World.rebuildIndices so sim_test can
// repopulate the actorsByStructure / actorsByHuddle / outdoorActors
// secondary indices after a direct map mutation (used when a test
// seeds a huddle via raw map write rather than through JoinHuddle).
func RebuildIndicesForTest(w *World) { w.rebuildIndices() }

// TransferItemForTest exposes the goods-transfer primitive as a Command so sim_test can move
// stock between two actors through the REAL path rather than writing their inventory maps.
// Added for LLM-553, whose sell-errand accounting is credited inside transferItem — a test that
// seeded the counter directly would assert nothing about the mechanism it is guarding.
func TransferItemForTest(from, to ActorID, kind ItemKind, qty int) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			src, dst := w.Actors[from], w.Actors[to]
			if src == nil {
				return nil, fmt.Errorf("TransferItemForTest: actor %q not found", from)
			}
			if dst == nil {
				return nil, fmt.Errorf("TransferItemForTest: actor %q not found", to)
			}
			return nil, transferItem(w, src, dst, kind, qty)
		},
	}
}

// RestartExpireScannedQuotesForTest exposes the LoadWorld-time
// expired-scan helper. PR S3 substrate test only.
func RestartExpireScannedQuotesForTest(w *World, now time.Time) {
	restartExpireScannedQuotes(w, now)
}

// RebuildSceneQuoteIndexForTest exposes the LoadWorld-time Scene.QuoteIDs
// reverse-index rebuild helper. PR S3 substrate test only.
func RebuildSceneQuoteIndexForTest(w *World) { rebuildSceneQuoteIndex(w) }

// PR S4 pay-ledger substrate helpers — exposed so sim_test can exercise
// the substrate primitives without needing the (later-shipping) Command
// Fns to drive them.
//
// NextLedgerSeq is the world-goroutine-only LedgerID minter (callers
// MUST be inside a Command.Fn). EffectivePayLedgerTTL /
// EffectivePayLedgerSweepCadence wrap the WorldSettings → default
// fallbacks for direct table tests. RestartExpirePendingEntries is the
// LoadWorld-time pending-entry expiry pass. ApplyPayLedgerCounterSafetyFloor
// re-runs LoadWorld's counter-safety loop against the current
// World.PayLedger so tests can simulate "loaded from a future
// PayLedgerRepo with high-water IDs but a stale counter."
func NextLedgerSeq(w *World) LedgerID { return w.nextLedgerSeq() }

// RestartReStampPayOfferWarrants exposes the LoadWorld pay-offer
// warrant re-stamp pass for direct unit tests. PR S4 step 7.
func RestartReStampPayOfferWarrants(w *World, now time.Time) {
	restartReStampPayOfferWarrants(w, now)
}
func EffectivePayLedgerTTL(s WorldSettings) time.Duration { return effectivePayLedgerTTL(s) }
func EffectivePayLedgerSweepCadence(s WorldSettings) time.Duration {
	return effectivePayLedgerSweepCadence(s)
}

// Huddle silence sweep (ZBBS-HOME-417) — wrap the WorldSettings → default
// fallbacks for direct table tests, mirroring the pay-ledger wrappers.
func EffectiveHuddleSilenceTimeout(s WorldSettings) time.Duration {
	return effectiveHuddleSilenceTimeout(s)
}
func EffectiveHuddleSilenceSweepCadence(s WorldSettings) time.Duration {
	return effectiveHuddleSilenceSweepCadence(s)
}

// TouchHuddleActivity exposes the activity stamp for direct tests (the same
// helper the speak / pay-accept sites call). MUST run inside a Command.Fn.
func TouchHuddleActivity(w *World, id HuddleID, now time.Time) {
	touchHuddleActivity(w, id, now)
}

// Huddle loop sweep (LLM-159) — wrappers for direct table tests, mirroring the
// silence-sweep wrappers.
func HuddleLoopEnabled(s WorldSettings) bool { return huddleLoopEnabled(s) }
func EffectiveHuddleLoopSweepCadence(s WorldSettings) time.Duration {
	return effectiveHuddleLoopSweepCadence(s)
}
func EffectiveHuddleLoopRepeatFraction(s WorldSettings) float64 {
	return effectiveHuddleLoopRepeatFraction(s)
}
func HuddleUtteranceRepetition(ring []Utterance) float64 { return huddleUtteranceRepetition(ring) }
func HuddleConversationLooping(s WorldSettings, h *Huddle, now time.Time) bool {
	return huddleConversationLooping(s, h, now)
}

// HuddlePCAttended exposes the LLM-185 player-attendance predicate (a PC spoke
// within huddlePCAttentionWindow) for direct predicate tests.
func HuddlePCAttended(h *Huddle, now time.Time) bool { return huddlePCAttended(h, now) }

// HuddleLoopContentPresent exposes the DURABLE loop condition (LLM-170) — repetitive
// + progress-free, NOT recency-gated — for direct predicate tests.
func HuddleLoopContentPresent(s WorldSettings, h *Huddle) bool {
	return huddleLoopContentPresent(s, h)
}

// Endurance arm (LLM-333) — wrappers for direct predicate tests.
func HuddleEndurancePresent(s WorldSettings, h *Huddle) bool {
	return huddleEndurancePresent(s, h)
}
func HuddleEnduranceArmed(s WorldSettings, h *Huddle, now time.Time) bool {
	return huddleEnduranceArmed(s, h, now)
}
func EffectiveHuddleLoopMaxTurns(s WorldSettings) int { return effectiveHuddleLoopMaxTurns(s) }

// HuddleLoopRepetitive exposes the lexical arm's content-shape predicate so the
// LLM-333 regression can pin that the live paraphrase loops do NOT trip it (the
// gap the endurance arm covers). If a future similarity upgrade makes these
// transcripts trip lexically, the pin fails and should be revisited — that's a
// signal of redundancy, not a bug.
func HuddleLoopRepetitive(s WorldSettings, h *Huddle) bool { return huddleLoopRepetitive(s, h) }

// TouchHuddleProgress exposes the transaction-progress stamp (the same helper the
// pay/labor accept sites call). MUST run inside a Command.Fn.
func TouchHuddleProgress(w *World, id HuddleID, now time.Time) {
	touchHuddleProgress(w, id, now)
}

// CarryoverTurnsSinceProgress returns the carry-over's endurance counter for
// structureID, (0, false) when none exists. MUST run inside a Command.Fn.
func CarryoverTurnsSinceProgress(w *World, structureID StructureID) (int, bool) {
	cb := w.carryoverByStructure[structureID]
	if cb == nil {
		return 0, false
	}
	return cb.turnsSinceProgress, true
}

// Transactional-futility arm (LLM-309) — wrappers for direct tests.
//
// HuddleLoopLedgerMinTerminals is the standoff threshold so tests don't hardcode it.
const HuddleLoopLedgerMinTerminals = huddleLoopLedgerMinTerminals

// HuddleLoopLedgerFutileState exposes the non-completed-terminal classifier.
func HuddleLoopLedgerFutileState(st PayLedgerState) bool { return huddleLoopLedgerFutileState(st) }

// LedgerStandoffHuddles exposes the one-pass ledger-standoff scan (present = durable
// onset set, armed = live conclude/steer set). MUST run inside a Command.Fn (reads
// w.PayLedger + w.Huddles on the world goroutine).
func LedgerStandoffHuddles(w *World, now time.Time) (present, armed map[HuddleID]struct{}) {
	return ledgerStandoffHuddles(w, now)
}

// CarryoverLoopingSince returns the per-structure conversation carry-over's loop
// clock (LLM-170): (ls, true) when a carry-over exists for structureID, (nil, false)
// when none does. MUST run inside a Command.Fn (touches world-goroutine state).
func CarryoverLoopingSince(w *World, structureID StructureID) (*time.Time, bool) {
	cb := w.carryoverByStructure[structureID]
	if cb == nil {
		return nil, false
	}
	return cb.loopingSince, true
}

// SetTickTelemetrySink wires a telemetry sink for tests (the sweeps' `stuck`
// records land here). Touches repo, so callers MUST run it inside a Command.Fn.
func SetTickTelemetrySink(w *World, sink TickTelemetrySink) { w.repo.TickTelemetry = sink }
func RestartExpirePendingEntries(w *World, now time.Time)   { restartExpirePendingEntries(w, now) }
func ReapTerminalPayLedgerEntries(w *World, now time.Time)  { reapTerminalPayLedgerEntries(w, now) }
func EffectivePayLedgerTerminalRetention(s WorldSettings) time.Duration {
	return effectivePayLedgerTerminalRetention(s)
}

// ApplyPayLedgerCounterSafetyFloor re-runs the floor loop LoadWorld
// performs after loading PayLedger entries from a repo. Used by the
// substrate test to simulate "loaded entries have higher IDs than the
// loaded counter" — the next mint must still avoid collisions.
func ApplyPayLedgerCounterSafetyFloor(w *World) {
	for id := range w.PayLedger {
		if uint64(id) > w.payLedgerSeq {
			w.payLedgerSeq = uint64(id)
		}
	}
}

// PayLedgerSeqForTest exposes the per-run LedgerID counter so PR S4
// sim_test can assert "counter starts at 0" and restart safety-floor
// behavior in isolation.
func PayLedgerSeqForTest(w *World) uint64 { return w.payLedgerSeq }

// LaborLedgerSeqForTest exposes the per-run LaborID counter so LLM-259
// sim_test can assert the restart safety-floor (rehydrateLaborContractsOnLoad
// floors it above the max loaded contract id).
func LaborLedgerSeqForTest(w *World) uint64 { return w.laborLedgerSeq }

// NextLaborSeq exposes the per-run LaborID allocator so a test can assert the
// next minted id after a restart floor.
func NextLaborSeq(w *World) LaborID { return w.nextLaborSeq() }

// AdvanceEnRouteOfferForTest drives the en_route→working arrival flip so LLM-259
// sim_test can prove a REHYDRATED en_route contract completes its resume (the
// arrival path reads only fields that survive the checkpoint, not the dropped
// huddle/scene/event ids or the transient LaborID).
func AdvanceEnRouteOfferForTest(w *World, offer *LaborOffer, at time.Time) {
	advanceEnRouteOffer(w, offer, at)
}

// EffectiveOrderTTL exposes the WorldSettings → default fallback for
// table tests. Phase 3 PR S6.
func EffectiveOrderTTL(s WorldSettings) time.Duration { return effectiveOrderTTL(s) }

// EffectiveOrderSweepCadence exposes the WorldSettings → default
// fallback for table tests. Phase 3 PR S6.
func EffectiveOrderSweepCadence(s WorldSettings) time.Duration { return effectiveOrderSweepCadence(s) }

// RestartExpirePendingOrders is the LoadWorld-time order expiry pass.
// Test hook for the PR S6 restart contract.
func RestartExpirePendingOrders(w *World, now time.Time) { restartExpirePendingOrders(w, now) }

// CreateOrderForPayWithItem exposes the internal helper that mints
// an Order from a PayLedgerEntry at AcceptPay time. Test hook so
// the order_commands_test.go suite can verify substrate behavior
// without driving a full pay-with-item flow.
func CreateOrderForPayWithItem(w *World, entry *PayLedgerEntry, at time.Time) OrderID {
	return createOrderForPayWithItem(w, entry, at)
}

// CommissionOrderExpiresAt exposes the commission Ready-window sizing (LLM-992)
// so the batch rounding and the cap can be tested without minting an order.
func CommissionOrderExpiresAt(w *World, item ItemKind, units int, at time.Time) time.Time {
	return commissionOrderExpiresAt(w, item, units, at)
}

// CommissionUnitsToForge exposes the units-still-to-forge count (LLM-992).
func CommissionUnitsToForge(w *World, seller *Actor, item ItemKind) int {
	return commissionUnitsToForge(w, seller, item)
}

// ResolveOrderReadyBy exposes the ready_in_days → ReadyBy resolver
// (advance booking: lodging-only, counter-carry, today default, cap) so
// order_readyby_test.go can exercise it without a full PayWithItem flow.
// ZBBS-HOME-403.
func ResolveOrderReadyBy(w *World, kind ItemKind, parentID LedgerID, days int, at time.Time) (time.Time, error) {
	return resolveOrderReadyBy(w, kind, parentID, days, at)
}

// FinalizeOrderTerminal exposes the helper used by both DeliverOrder
// and EvaluateOrderSweep so direct sweep-skip tests can pre-flip an
// Order's state without running the full sweep.
func FinalizeOrderTerminal(w *World, o *Order, terminal OrderState, at time.Time) {
	finalizeOrderTerminal(w, o, terminal, at)
}

// OutstandingReadyOrderQty exposes the order-reservation accounting
// helper (PR S6 R1 code_review fix) for direct tests of accept_pay's
// gate-9 / fast-path predicate-6 reservation math.
func OutstandingReadyOrderQty(w *World, sellerID ActorID, item ItemKind) int {
	return outstandingReadyOrderQty(w, sellerID, item)
}

// RepublishForTest invokes World.republish so substrate tests can swap
// the published Snapshot without driving a full Command round trip
// (which would require starting Run). Production callers never need
// this — republish is invoked automatically after every command on the
// world goroutine.
func RepublishForTest(w *World) { w.republish() }

// WorldCurrentRootEventID exposes the ambient cascade root so sim_test can
// assert withRoot's defer-scoped restore (including the panic path).
func WorldCurrentRootEventID(w *World) EventID { return w.currentRootEventID }

// EmitForTest invokes the unexported World.emit so sim_test can drive
// event identity / nested-root behavior directly. MUST be called on the
// world goroutine (inside a Command.Fn) or against a non-Run world in a
// single-threaded test — same contract as a production subscriber's emit.
func EmitForTest(w *World, evt Event) { w.emit(evt) }

// PickDueReturnerForTest exposes World.pickDueReturner (LLM-372) so sim_test can
// assert the due / present / not-due selection without driving the full spawn
// path (which needs a walkable map). Same world-goroutine contract as emit.
func PickDueReturnerForTest(w *World, now time.Time) (*RecurringVisitor, bool) {
	return w.pickDueReturner(now)
}

// SourceKey / EventSourced expose the unexported WarrantMeta dedup-key
// helpers for sim_test.
func SourceKey(m WarrantMeta) WarrantSourceKey { return m.sourceKey() }
func EventSourced(m WarrantMeta) bool          { return m.eventSourced() }

// --- summon errand test accessors (ZBBS-HOME-311) -------------------------
// The errand map + struct are unexported; sim_test drives the machine
// through these read accessors and the chat-pause driver.

// SummonErrandCount returns the number of active errands in the world.
// Used by the bounded-membership assertions ("map empty after every
// terminal path").
func SummonErrandCount(w *World) int { return len(w.SummonErrands) }

// SummonErrandStateByID returns the string state of the errand with the
// given id and ok=false when no such errand exists. ErrandID is exported,
// so sim_test holds the id returned by DispatchSummon.
func SummonErrandStateByID(w *World, id ErrandID) (string, bool) {
	e, ok := w.SummonErrands[id]
	if !ok || e == nil {
		return "", false
	}
	return string(e.State), true
}

// SummonErrandMessengerByID returns the messenger actor selected for the
// errand (so a test can position it for the next leg's arrival).
func SummonErrandMessengerByID(w *World, id ErrandID) (ActorID, bool) {
	e, ok := w.SummonErrands[id]
	if !ok || e == nil {
		return "", false
	}
	return e.MessengerID, true
}

// ResolveSummonTargetForTest exposes resolveSummonTarget (LLM-323 gate 1) so
// sim_test can assert name→id resolution — exact-id fast path, case/punctuation
// tolerance, ambiguity — without driving a full dispatch. MUST be called on the
// world goroutine (it reads w.Actors), same as the accessors above.
func ResolveSummonTargetForTest(w *World, raw string) (ActorID, bool, bool) {
	return resolveSummonTarget(w, nil, raw)
}

// SummonPointDestinationForTest exposes summonPointDestination (LLM-323 gate 3)
// so sim_test can assert the point resolves to a structure-visit when it backs a
// structure and an object-visit when it is a bare placement.
func SummonPointDestinationForTest(w *World, pointID VillageObjectID) (MoveDestination, bool) {
	return summonPointDestination(w, pointID)
}

// SummonErrandLegAttemptByID returns the MovementAttemptID of the walk leg
// the errand is currently waiting on — the value a synthetic ActorArrived
// must carry to advance the machine.
func SummonErrandLegAttemptByID(w *World, id ErrandID) (MovementAttemptID, bool) {
	e, ok := w.SummonErrands[id]
	if !ok || e == nil {
		return 0, false
	}
	return e.LegAttemptID, true
}

// RunSummonCommissionForTest fires the commissioning chat-pause beat
// synchronously (the AfterFunc body) so tests drive the messenger-at-point
// → messenger-to-target/refusal transition without a real-time wait.
func RunSummonCommissionForTest(w *World, id ErrandID, now time.Time) {
	runSummonChatPause(id, summonCommission, now).Fn(w)
}

// RunSummonDeliverForTest fires the delivery chat-pause beat synchronously
// so tests drive the messenger-at-target → messenger-returning/refusal
// transition without a real-time wait.
func RunSummonDeliverForTest(w *World, id ErrandID, now time.Time) {
	runSummonChatPause(id, summonDeliver, now).Fn(w)
}

// ClearSummonCueForErrandForTest exposes the errand-scoped cue-clear helper
// (LLM-414 replaced the clear-both clearSummonCues: PendingSummon now clears
// only via its own errand / take_break / TTL).
func ClearSummonCueForErrandForTest(a *Actor, id ErrandID) { clearSummonCueForErrand(a, id) }

// RunSummonErrandTTLForTest fires the bounded-lifetime TTL body synchronously
// so a test can assert a stuck/superseded errand (one whose tracked leg never
// produced a matching ActorArrived) is swept from the map — the guarantee that
// a leaked errand can't suppress the summoner's arrival warrants forever.
func RunSummonErrandTTLForTest(w *World, id ErrandID) { expireSummonErrand(id).Fn(w) }

// SuppressArrivalWarrantForTest invokes the world's installed
// suppressArrivalWarrant hook for actorID (the work-domain seam consulted by
// finishArrival). Returns false when no hook is installed (the default) or
// the actor is unknown — matching finishArrival's "stamp unless suppressed"
// gate.
func SuppressArrivalWarrantForTest(w *World, actorID ActorID) bool {
	if w.suppressArrivalWarrant == nil {
		return false
	}
	a, ok := w.Actors[actorID]
	if !ok {
		return false
	}
	return w.suppressArrivalWarrant(a)
}

// SetActorLastStrandedWarrantAt seeds the ZBBS-HOME-450 anomalous-position
// cooldown stamp so sim_test can arrange cooldown scenarios without waiting
// out the real strandedWarrantCooldown.
func SetActorLastStrandedWarrantAt(a *Actor, at time.Time) { a.lastStrandedWarrantAt = at }

// CaptureOuthouseTimersForTest replaces the outhouse stay timer with one that
// records each delay and runs nothing, until the test ends.
func CaptureOuthouseTimersForTest(t interface{ Cleanup(func()) }) *[]time.Duration {
	var delays []time.Duration
	prev := outhouseAfterFunc
	outhouseAfterFunc = func(d time.Duration, _ func()) { delays = append(delays, d) }
	t.Cleanup(func() { outhouseAfterFunc = prev })
	return &delays
}

// ArrivalStallForTest exposes arrivalStall for an arrival that carries no
// destination object (a walk into a building). Call inside a Command.Fn.
func ArrivalStallForTest(w *World, id ActorID) *VillageObject {
	return arrivalStall(w, w.Actors[id], &ActorArrived{})
}

// StructureMembershipAllowsForTest exposes structureMembershipAllows so the
// LLM-1092 tests can pin the wright's entry rule (an open equipment-service
// order makes him a member of that business).
func StructureMembershipAllowsForTest(w *World, a *Actor, structureID StructureID, now time.Time) bool {
	return structureMembershipAllows(w, a, structureID, now)
}

// CloseDepartedVisitorOrdersOnLoad is the boot pass that closes the orders of a
// traveler dropped at rehydrate (LLM-1114).
func CloseDepartedVisitorOrdersOnLoad(w *World, now time.Time) {
	closeDepartedVisitorOrdersOnLoad(w, now)
}

// MarkFinishedOrders and FinishedOrderDeadline expose the LLM-1362 finished mark.
func MarkFinishedOrders(w *World, sellerID ActorID, now time.Time) {
	markFinishedOrders(w, sellerID, now)
}

func FinishedOrderDeadline(w *World, seller *Actor, now time.Time) time.Time {
	return finishedOrderDeadline(w, seller, now)
}

// ExpireErrandForTest fires an errand's time limit.
func ExpireErrandForTest(w *World, id ErrandID) { _, _ = expireSummonErrand(id).Fn(w) }

// ErrandStates returns the state of every errand in flight, by id.
func ErrandStates(w *World) map[ErrandID]string {
	out := map[ErrandID]string{}
	for id, e := range w.SummonErrands {
		out[id] = string(e.State)
	}
	return out
}

// OpenCourtAtForTest has the court sitting in a structure.
func OpenCourtAtForTest(w *World, at StructureID) { w.courtRoom = &courtRoom{At: at} }

// FinalizeOrderTerminalForTest closes an order as the sweep, a delivery or a court does.
func FinalizeOrderTerminalForTest(w *World, o *Order, terminal OrderState, at time.Time) {
	finalizeOrderTerminal(w, o, terminal, at)
}

// PlanFieldAt is PlanField at a time of the test's own.
func PlanFieldAt(spec FieldSpec, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) { return planField(w, spec, "tester", now) }}
}

// LayFieldAt is LayField at a time of the test's own.
func LayFieldAt(spec FieldSpec, now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		p, err := planField(w, spec, "tester", now)
		if err != nil {
			return nil, err
		}
		return lay(w, p, now)
	}}
}

// ErrandFollowUps is how many times the messenger of an errand went after a buyer who had
// moved on.
func ErrandFollowUps(w *World, id ErrandID) int { return w.SummonErrands[id].FollowUps }

// ReadNoticeForTest reads the saved form of a notice.
func ReadNoticeForTest(kind NoticeKind, data string) (NoticeData, error) {
	return readNotice(kind, data)
}

// SetActorInsideForTest puts an actor into a building without a walk.
func (w *World) SetActorInsideForTest(a *Actor, structureID StructureID) {
	setActorInsideStructure(w, a, structureID)
}

// CaptureWatchHutTimersForTest does the same for the fall out of a watch hut.
func CaptureWatchHutTimersForTest(t interface{ Cleanup(func()) }) *[]time.Duration {
	var delays []time.Duration
	prev := watchHutAfterFunc
	watchHutAfterFunc = func(d time.Duration, _ func()) { delays = append(delays, d) }
	t.Cleanup(func() { watchHutAfterFunc = prev })
	return &delays
}
