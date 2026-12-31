package sim

import (
	"context"
	"time"
)

// Repository is the persistence facade for the world. Per-aggregate split:
// each sub-repo owns one entity and all its child tables. Cross-aggregate
// logic (e.g. pay between actors) lives as in-memory mutations in command
// handlers; persistence happens at checkpoint time via SaveSnapshot calls.
type Repository struct {
	Actors               ActorsRepo
	Structures           StructuresRepo
	Huddles              HuddlesRepo
	Scenes               ScenesRepo
	Orders               OrdersRepo
	Environment          EnvironmentRepo
	Assets               AssetsRepo
	Sprites              SpritesRepo
	AttributeDefinitions AttributeDefinitionsRepo
	Recipes              RecipesRepo
	ItemKinds            ItemKindsRepo
	Terrain              TerrainRepo
	VillageObjects       VillageObjectsRepo
	LaborContracts       LaborContractsRepo
	Visitors             VisitorsRepo
	RecurringVisitors    RecurringVisitorsRepo
	CourtCases           CourtCasesRepo
	DoorNotes            DoorNotesRepo
	ChangeNotices        ChangeNoticesRepo
	WageDebts            WageDebtsRepo
	Things               ThingsRepo
	Attention            AttentionRepo
	KnownVillages        KnownVillagesRepo
	Story                StoryRepo
	Contacts             ContactsRepo
	Sightings            SightingsRepo
	CoinRecords          CoinRecordsRepo
	UndoneActions        UndoneActionsRepo
	Looks                LooksRepo

	// Event sinks — write-through per-event, NOT part of the checkpoint tx.
	// agent-action-log is an audit trail appended outside the checkpoint.
	// (Pay-ledger was originally framed as an event log here too; the
	// PR S4 ledger-substrate redesign moved it onto World state. Pending
	// entries are now intentionally restart-lossy with no durable backing
	// at all — see engine/sim/pay_ledger.go and
	// work/tasks/payledger-restart-lossy/decision.)
	//
	// pg.LoadWorld installs ActionLog as the World's durable action-log sink
	// (World.SetActionLogSink) before it loads anything, unless it is the pg
	// notImpl stub, so the rows written during load reach it (LLM-994).
	ActionLog ActionLogSink

	// TickTelemetry receives per-tick lifecycle records (Phase 2 PR 3a). The
	// reactor evaluator writes "deferred" records when admission control
	// turns an actor away; PR 3's worker pool adds started/completed/failed/
	// stale. Diagnostic only — never part of the checkpoint, never on the
	// hot path of a tick's correctness.
	TickTelemetry TickTelemetrySink

	// Begin opens a transaction used by the checkpoint flow. All aggregate
	// snapshots are written inside one Tx so the checkpoint is atomic; a
	// crash mid-write rolls back and leaves the previous checkpoint intact.
	Begin func(ctx context.Context) (Tx, error)
}

// ActorsRepo loads + checkpoints actors and all their child tables (needs,
// inventory, acquaintances, relationships, narrative, dwell credits,
// attributes). The repo handles join+insert internally; callers deal only
// in whole entities.
type ActorsRepo interface {
	LoadAll(ctx context.Context) (map[ActorID]*Actor, error)
	SaveSnapshot(ctx context.Context, tx Tx, actors map[ActorID]*Actor) error
}

// StructuresRepo loads + checkpoints structures (and child tables for
// loiter slots / rooms / asset placements when those are added).
type StructuresRepo interface {
	LoadAll(ctx context.Context) (map[StructureID]*Structure, error)
	SaveSnapshot(ctx context.Context, tx Tx, structures map[StructureID]*Structure) error
}

// HuddlesRepo loads + checkpoints huddle + scene_huddle child rows.
type HuddlesRepo interface {
	LoadAll(ctx context.Context) (map[HuddleID]*Huddle, error)
	SaveSnapshot(ctx context.Context, tx Tx, huddles map[HuddleID]*Huddle) error
}

// ScenesRepo loads + checkpoints scenes.
type ScenesRepo interface {
	LoadAll(ctx context.Context) (map[SceneID]*Scene, error)
	SaveSnapshot(ctx context.Context, tx Tx, scenes map[SceneID]*Scene) error
}

// OrdersRepo loads + checkpoints in-flight order state, and loads
// historical accepted-price observations for the price book seed
// at LoadWorld time.
type OrdersRepo interface {
	LoadAll(ctx context.Context) (map[OrderID]*Order, error)
	SaveSnapshot(ctx context.Context, tx Tx, orders map[OrderID]*Order) error

	// MaxLedgerID returns the largest id present in pay_ledger (0 when the
	// table is empty). FinalizeLoad seeds the LedgerID allocator
	// (World.payLedgerSeq) from this so a mint after restart never reuses an
	// id that already exists durably — the in-memory PayLedger map holds only
	// restart-lossy pending entries and World.Orders only the in-flight subset,
	// so neither sees terminal-row ids. Without this floor a reused id would
	// make the checkpoint upsert clobber an unrelated historical row.
	// ZBBS-HOME-394.
	MaxLedgerID(ctx context.Context) (int64, error)

	// MaxPaidActionLogLedgerID returns the largest ledger_id stamped on any
	// `paid` agent_action_log row (0 when none). v2 consume_now settlements
	// before LLM-246 minted a LedgerID and wrote NO pay_ledger row — their
	// only durable record is the paid action-log row whose payload carries
	// ledger_id (LLM-105) — so those ids are invisible to MaxLedgerID and the
	// DB max(id) runs BELOW the true high-water mark. FinalizeLoad floors
	// payLedgerSeq from GREATEST(MaxLedgerID, this) so a post-restart mint
	// can't reuse a consume_now id and corrupt the audit join / clobber a
	// later checkpoint's row. LLM-245. (Since LLM-246 new consume_now ids
	// also land in pay_ledger via WriteOrderlessSettlement, so this floor is
	// belt-and-braces for the pre-246 historical rows.)
	MaxPaidActionLogLedgerID(ctx context.Context) (int64, error)

	// WriteOrderlessSettlement durably persists an accepted settlement that
	// minted no Order — a consume_now eat-here single or a bundle quote-take
	// (LLM-246). It is the OrdersRepo method that also satisfies the narrow
	// OrderlessSettlementSink interface, so production wires `repo.Orders`
	// directly as the World's sink (World depends only on the narrow
	// interface, not on this repo). at is the accept time — the slow accept path stamps
	// entry.ResolvedAt only after commitPayTransfer returns, so the entry's
	// own timestamp can't be read at write time.
	WriteOrderlessSettlement(ctx context.Context, e *PayLedgerEntry, at time.Time) error

	// LoadRecentPrices returns up to perKeyCap most-recent accepted
	// PayLedger rows per (seller, item) tuple within the time window
	// (created_at >= since), packaged as PriceBookSeedRecord values for
	// World.SeedPriceBook. Returned in chronological order per key
	// (oldest first) so the ring-buffer push contract is satisfied
	// directly without re-sorting.
	//
	// Source table is pay_ledger — the source of truth for accepted
	// transactions across both ConsumeNow and take-home flows.
	// Implementations filter state='accepted' and bound by `since`.
	LoadRecentPrices(ctx context.Context, since time.Time, perKeyCap int) ([]PriceBookSeedRecord, error)

	// LoadMarketHistory returns every accepted one-good sale since `since`,
	// oldest first, for World.SeedMarketLog (LLM-1379). Not capped per key: the
	// price engine counts demand over the whole window. A row whose order
	// expired comes back as unmet demand (MarketEvent.Unmet).
	LoadMarketHistory(ctx context.Context, since time.Time) ([]MarketEvent, error)
}

// AssetsRepo loads the asset catalog (assets + states + slots + lights +
// packs). Reference state — loaded at startup, hot-reloaded on SIGHUP.
// NOT part of the checkpoint cycle (admin edits write directly to the
// asset / asset_state tables through the editor port).
type AssetsRepo interface {
	LoadAll(ctx context.Context) (map[AssetID]*Asset, error)
}

// SpritesRepo loads the character-sprite catalog (npc_sprite + animation
// rows + packs) flattened into sim.Sprite aggregates keyed by sprite UUID.
// Reference state — loaded at startup, hot-reloaded on SIGHUP. Same
// lifecycle as AssetsRepo; NOT part of the checkpoint cycle (admin edits
// write directly to the npc_sprite tables through the editor port).
type SpritesRepo interface {
	LoadAll(ctx context.Context) (map[SpriteID]*Sprite, error)
}

// AttributeDefinitionsRepo loads the actor-assignable attribute-definition
// catalog (attribute_definition rows with scope IN ('actor','both')) into
// AttributeDefinition aggregates keyed by slug. Reference state — same
// lifecycle as AssetsRepo / SpritesRepo (load at startup, hot-reload on
// SIGHUP). NOT part of the checkpoint cycle: admin edits write directly to
// the attribute_definition table and the world rebuilds the map wholesale via
// this LoadAll.
type AttributeDefinitionsRepo interface {
	LoadAll(ctx context.Context) (map[string]*AttributeDefinition, error)
}

// RecipesRepo loads the item_recipe catalog. Reference state — same
// lifecycle as AssetsRepo (load at startup, hot-reload on SIGHUP).
type RecipesRepo interface {
	LoadAll(ctx context.Context) (map[ItemKind]*ItemRecipe, error)
}

// ItemKindsRepo loads the item_kind + item_satisfies catalog flattened into
// ItemKindDef aggregates. Reference state — same lifecycle as AssetsRepo /
// RecipesRepo (load at startup, hot-reload on SIGHUP). No checkpoint path:
// admin edits write directly to the underlying tables and the world
// rebuilds the map wholesale via this LoadAll.
type ItemKindsRepo interface {
	LoadAll(ctx context.Context) (map[ItemKind]*ItemKindDef, error)
}

// TerrainRepo loads the village_terrain blob. Reference state — one
// row in the table, written only by a save in the editor (httpapi
// TerrainWriter), never by the checkpoint.
type TerrainRepo interface {
	Load(ctx context.Context) (*Terrain, error)
}

// VillageObjectsRepo loads + checkpoints village_object + village_object_tag.
// Hot state: current_state mutates at phase transitions, occupancy refresh,
// admin set-state, etc. Tags can be added/removed at runtime.
type VillageObjectsRepo interface {
	LoadAll(ctx context.Context) (map[VillageObjectID]*VillageObject, error)
	SaveSnapshot(ctx context.Context, tx Tx, objects map[VillageObjectID]*VillageObject) error
}

// LaborContractsRepo loads + checkpoints the accepted-but-unsettled subset of
// World.LaborLedger — the en_route + working LaborOffers (LLM-259). pending
// (unaccepted) and terminal offers are never persisted; the checkpoint filters
// to the accepted subset at build time and SaveSnapshot mirrors exactly that set
// (per-row UPSERT + delete-stale gen-marker pattern), so a settled/expired
// contract's row is swept on the next checkpoint. Rehydrated into the ledger at
// LoadWorld (World.FinalizeLoad) so a restart resumes the arrangement instead of
// voiding it and re-soliciting.
type LaborContractsRepo interface {
	LoadAll(ctx context.Context) (map[LaborID]*LaborOffer, error)
	SaveSnapshot(ctx context.Context, tx Tx, contracts map[LaborID]*LaborOffer) error
}

// VisitorsRepo loads + checkpoints in-flight transient visitors (LLM-369) — the
// durable mirror that lets a traveler survive an engine restart instead of
// vanishing mid-scene. Visitors are firewalled from the 11-tier actor aggregate
// (ActorsRepo.SaveSnapshot skips VisitorState != nil), so this lean tier carries
// them separately: written inside the SaveWorld Tx from the visitor subset of
// cp.Actors (per-row UPSERT + delete-stale gen-marker), and rehydrated into
// World.Actors at FinalizeLoad so a restart resumes the traveler.
type VisitorsRepo interface {
	LoadAll(ctx context.Context) (map[ActorID]*LoadedVisitor, error)
	SaveSnapshot(ctx context.Context, tx Tx, actors map[ActorID]*Actor) error
}

// RecurringVisitorsRepo loads + checkpoints the durable returner set (LLM-372) —
// memorable travelers who dealt with a player and come back across the seasons.
// UNLIKE VisitorsRepo (a live mirror swept by a generation marker), these rows
// OUTLIVE the visit: SaveSnapshot is a plain upsert of the in-memory set with NO
// delete-stale sweep. Written inside the SaveWorld
// Tx from cp.RecurringVisitors, and loaded into World.RecurringVisitors at
// FinalizeLoad so a restart resumes every returner's identity + schedule.
type RecurringVisitorsRepo interface {
	LoadAll(ctx context.Context) (map[RecurringVisitorID]*RecurringVisitor, error)
	SaveSnapshot(ctx context.Context, tx Tx, recurring map[RecurringVisitorID]*RecurringVisitor) error
}

// CourtCasesRepo loads + checkpoints the magistrates' docket and rulings
// (LLM-695). Same posture as RecurringVisitorsRepo: a plain per-row upsert with
// NO delete-stale sweep — a ruled case is the court's record for good, and the
// in-memory set only grows. Written inside the SaveWorld Tx from cp.CourtCases,
// so a pay order's coin and the case's ruled status can never split across a
// crash; loaded into World.CourtCases at FinalizeLoad.
type CourtCasesRepo interface {
	LoadAll(ctx context.Context) (map[CourtCaseID]*CourtCase, error)
	SaveSnapshot(ctx context.Context, tx Tx, cases map[CourtCaseID]*CourtCase) error
}

// DoorNotesRepo loads and checkpoints the notes players left at doors (LLM-19).
// Same posture as CourtCasesRepo: a per-row upsert with NO sweep — a read note
// keeps its row, read_at set. LoadUnread returns only the notes still waiting
// on a door; it runs at FinalizeLoad.
type DoorNotesRepo interface {
	LoadUnread(ctx context.Context) (map[DoorNoteID]*DoorNote, error)
	SaveSnapshot(ctx context.Context, tx Tx, notes map[DoorNoteID]*DoorNote) error
}

// ChangeNoticesRepo loads and checkpoints the notices that nobody has read yet
// (LLM-1373). SaveSnapshot replaces the whole set, in the SaveWorld Tx, so a notice and
// the change it tells of are saved together. StoreNotices makes the rows. LoadAll runs
// at FinalizeLoad.
type ChangeNoticesRepo interface {
	LoadAll(ctx context.Context) ([]StoredNotice, error)
	SaveSnapshot(ctx context.Context, tx Tx, notices []StoredNotice) error
}

// KnownVillagesRepo loads and checkpoints the other villages (LLM-1545). SaveSnapshot
// replaces the whole set, in the SaveWorld Tx, so a sign and its name are saved together.
// LoadAll runs at FinalizeLoad.
type KnownVillagesRepo interface {
	LoadAll(ctx context.Context) (map[string]KnownVillage, error)
	SaveSnapshot(ctx context.Context, tx Tx, villages map[string]KnownVillage) error
}

// WageDebtsRepo loads and checkpoints the wages still owed for finished jobs (LLM-1536).
// SaveSnapshot replaces the whole set, in the SaveWorld Tx, so a debt and the purses it is
// paid from are saved together. LoadAll runs at FinalizeLoad.
type WageDebtsRepo interface {
	LoadAll(ctx context.Context) ([]*WageDebt, error)
	SaveSnapshot(ctx context.Context, tx Tx, debts map[LaborID]*WageDebt) error
}

// ThingsRepo loads and checkpoints the goods of everybody, in packs, on shelves and on journeys
// (LLM-1682, things.go). SaveSnapshot makes the table equal to things, in the SaveWorld Tx, so
// goods and the coins paid for them are saved together. LoadAll gives them ordered by number.
// The mem repo has none: its actors and objects keep their goods.
type ThingsRepo interface {
	LoadAll(ctx context.Context) ([]PlacedThing, error)
	SaveSnapshot(ctx context.Context, tx Tx, things []PlacedThing) error
}

// AttentionRepo loads and checkpoints the letters of each player and what he has seen on
// the list "For your attention" (LLM-1642). SaveSnapshot makes the tables equal to the
// records, in the SaveWorld Tx, so a letter and the event that wrote it are saved together.
// LoadAll runs at FinalizeLoad, and gives the letters of a player the oldest first.
type AttentionRepo interface {
	LoadAll(ctx context.Context) (map[ActorID]*PlayerAttention, error)
	SaveSnapshot(ctx context.Context, tx Tx, players map[ActorID]*PlayerAttention) error
}

// StoryRepo loads the story catalog and loads + checkpoints each player's
// story progress (LLM-892). LoadMissions reads story_mission, reference data
// the engine never writes. SaveSnapshot writes pc_story_mission with the
// generation-marker sweep, so a player's rows dropped by a reset are deleted.
// Both loads run at FinalizeLoad. LoadRanks reads the Standing ladder
// (standing_rank, LLM-895), in any order; the world normalizes it.
type StoryRepo interface {
	LoadRanks(ctx context.Context) ([]StandingRank, error)
	LoadMissions(ctx context.Context) (map[StoryMissionID]*StoryMission, error)
	LoadProgress(ctx context.Context) (map[ActorID]map[StoryMissionID]*StoryProgress, error)
	SaveSnapshot(ctx context.Context, tx Tx, progress map[ActorID]map[StoryMissionID]*StoryProgress) error
}

// ContactsRepo loads + checkpoints the per-pair conversational recency trail
// (LLM-547) — who each actor has already had its word with, and how lately.
//
// Same posture as RecurringVisitorsRepo and for the same reason: SaveSnapshot is
// a plain upsert with NO delete-stale sweep, because a pair that stops being
// written ages past the recall horizon and is dropped at the next LoadAll rather
// than needing to be reclaimed. Written inside the SaveWorld Tx from
// cp.ContactPairs; loaded into World.ContactLedger at FinalizeLoad so a restart
// resumes the trail (the LLM-546 requirement — Salem deploys several times a
// day, and a purely in-memory trail would leave the continuity tier empty).
type ContactsRepo interface {
	LoadAll(ctx context.Context) ([]ContactPair, error)
	// SaveSnapshot upserts `pairs` and deletes rows with no timestamp inside
	// [staleBefore, validUntil]. Either bound unset skips the delete.
	//
	// The delete is the table's only reclamation path and is NOT a generation
	// sweep: a visitor whose name is outside the persona table gets a new
	// ActorID every visit, so pairs accumulate for the life of the world unless dead ones are removed by the same horizon rule the loader
	// applies.
	SaveSnapshot(ctx context.Context, tx Tx, pairs []ContactPair, staleBefore, validUntil time.Time) error
}

// SightingsRepo loads + checkpoints the per-pair last-sighting record
// (LLM-1110, actor_sighting). Written inside the SaveWorld Tx from
// cp.SightingPairs; loaded into World.SightingLedger at FinalizeLoad.
type SightingsRepo interface {
	LoadAll(ctx context.Context) ([]SightingPair, error)
	// SaveSnapshot upserts `pairs` and deletes rows whose time is outside
	// [staleBefore, validUntil]. Either bound unset skips the delete.
	SaveSnapshot(ctx context.Context, tx Tx, pairs []SightingPair, staleBefore, validUntil time.Time) error
}

// CoinRecordsRepo seeds the per-pair coin tally (LLM-572) at boot.
//
// READ-ONLY, and the only repo here that is. There is no coin_record table and
// nothing to checkpoint: the tally is derived from the `paid` rows the engine
// already writes to agent_action_log, so the durable half of the mechanism is a
// table that exists for another purpose entirely. Precedent for reading the audit
// log back at load time is OrdersRepo.MaxPaidActionLogLedgerID, which floors the
// ledger-id allocator from the same table.
type CoinRecordsRepo interface {
	// LoadPaymentsSince returns every settled `paid` row at or after `since`,
	// oldest-first. The recipient is returned UNRESOLVED — its stamped actor id
	// when present and its display name otherwise — because resolving a name to
	// an actor is a predicate, and predicates belong in Go rather than in the
	// query (a name shared by two actors identifies neither, and the caller has
	// to be able to refuse rather than pick).
	LoadPaymentsSince(ctx context.Context, since time.Time) ([]CoinPaymentRow, error)
}

// EnvironmentRepo loads + checkpoints world-level state: environment
// (transient — atmosphere prose, last-transition timestamps), phase
// (day/night), and settings (admin-tunable dawn/dusk/zoom/etc.).
//
// Settings are loaded at startup and hot-reloaded via SIGHUP per the
// data-partition design — they're reference state, NOT part of the
// checkpoint write. SaveSnapshot only writes env + phase.
type EnvironmentRepo interface {
	Load(ctx context.Context) (WorldEnvironment, Phase, WorldSettings, error)
	SaveSnapshot(ctx context.Context, tx Tx, env WorldEnvironment, phase Phase) error
	// SaveMutableSettings upserts the runtime-tunable settings the admin config
	// write routes own (ZBBS-WORK-363) inside the checkpoint Tx. ONLY those keys
	// are written — the rest of the setting table is load-once / operator-tuned
	// out of band and must not be clobbered by the checkpoint.
	SaveMutableSettings(ctx context.Context, tx Tx, settings MutableWorldSettings) error
}

// DurableActionLogRow is the structured audit row the production
// ActionLogSink persists to the agent_action_log pg table. Unlike the
// lean in-memory ActionLogEntry (action_log.go) — which flattens every
// action to a single Text field for the in-engine atmosphere / C2
// consumers — this carries the full column set the API-side dream
// distiller (sim-conversation-distiller.js narrateEvent) renders from:
// a structured Payload plus the denormalized speaker name and source.
//
// Built at the cascade action-log subscribers (cascade/action_log.go),
// where the originating event still carries the structured fields
// (Paid.SellerID/Amount, OrderDelivered.Item/Qty, ActorArrived.Dest…)
// that the lean ring drops. The ring is appended separately and stays
// lean. Result is implicitly "ok": v2 logs committed actions only.
type DurableActionLogRow struct {
	ActorID     ActorID
	OccurredAt  time.Time
	ActionType  ActionType
	Payload     map[string]any // structured: recipient/amount/for, destination, item/qty, text, reason
	SpeakerName string         // actor DisplayName, re-denormalized for the distiller
	HuddleID    HuddleID       // "" for outdoor / pre-huddle / non-huddle actions
	Source      string         // "agent" | "player" | "engine"
	// Seq is the row's number in the order of the village's deeds (LLM-1370), given out by
	// World.AppendActionLogDurable. The next start compares it with the number in the save.
	Seq int64
}

// SimDayEvent is one agent_action_log row pulled for the daily sim-conversation
// push (ZBBS-WORK-376). It is the engine-side shape of the {at, kind, payload,
// speaker} event the API's POST /v1/sim/conversation-day distiller
// (sim-conversation-distiller.js narrateEvent) renders into a per-day narrative
// note feeding the four stateful NPCs' dream memory.
//
// One actor's day is that actor's own committed action rows PLUS the speech it
// overheard from huddle-mates while co-present — see
// (*pg.ActionLogRepo).LoadDayEvents for the presence-interval scoping. The
// cross-actor speech is what makes a keeper's day read as a conversation rather
// than a monologue.
//
// Wire serialization (JSON field tags, the {agent, day, events} POST envelope)
// is the push ticker's concern, so this domain type carries none.
type SimDayEvent struct {
	At      time.Time
	Kind    ActionType     // persisted v2-native action_type: spoke / paid / walked / delivered / consumed / took_break
	Payload map[string]any // structured row payload as stored (text / recipient+amount / destination / item+qty / reason)
	Speaker string         // agent_action_log.speaker_name — acting actor's display name; labels the distilled line
	// Source is agent_action_log.source: "agent", "player" or "engine". The
	// court render (LLM-1101) reads it so an engine-written row, whose `text` is
	// the villager's own second-person line, does not read as the villager
	// speaking. The daily push (simpush) does not send it.
	Source string
}

// HuddleTranscriptRow is one agent_action_log row pulled for the umbilical's
// durable conversation transcript (LLM-35). Where SimDayEvent is the daily-push
// shape — scoped to one actor's day with cross-actor presence intervals — this is
// the COMPLETE committed-action trail of a single huddle: every participant's
// rows, oldest-first, the durable companion to the live, retention-bounded
// /huddle ring. Source distinguishes the actor's origin (agent NPC vs human
// player vs engine), which the lean in-memory action-log ring doesn't carry.
type HuddleTranscriptRow struct {
	OccurredAt  time.Time
	Source      string     // agent_action_log.source: "agent" | "player" | "engine"
	SpeakerName string     // acting actor's display name
	ActionType  ActionType // spoke / paid / delivered / consumed / …
	Text        string     // payload.text — the spoken/narrated line; "" for textless actions
	Undone      bool       // a crash undid it: the village has no memory of it (LLM-1370)
}

// SettlementRow is one accepted pay-with-item settlement read back from the durable
// agent_action_log `paid` audit beat (LLM-105) — the read model for the operator
// settlements lens. Buyer{ID,Name} is the actor who paid (pay is buyer-initiated,
// so actor_id is the buyer); SellerName the recipient; Amount the coins; Item the
// "1 stew" for-text; PayItems the barter goods the buyer paid WITH (nil for a
// pure-coin pay). LedgerID joins back to the pay-ledger entry and ConsumeNow marks
// an eat-here sale; both are zero/false on pre-LLM-105 rows that predate the payload
// enrichment (whose goods leg is unrecoverable). A give-away (free food) is
// Amount==0 AND no PayItems.
type SettlementRow struct {
	OccurredAt time.Time
	BuyerID    ActorID
	BuyerName  string
	SellerName string
	Amount     int
	Item       string
	PayItems   []ItemKindQty
	LedgerID   LedgerID
	ConsumeNow bool
	HuddleID   string
	// Price is the agreed price when the row's Amount is only part of it — a
	// commission deposit (LLM-1015); 0 otherwise. BalanceOfOrder names the order
	// whose commission balance the row paid at deliver_order; 0 otherwise.
	Price          int
	BalanceOfOrder uint64
}

// SettlementFilter narrows a LoadSettlements read. Every field is optional — a zero
// value means "no filter on this dimension". ActorID scopes to one buyer; Since and
// Until bound occurred_at to [Since, Until); LedgerID pins one settlement (matches
// only post-LLM-105 rows, which carry ledger_id in the payload).
type SettlementFilter struct {
	ActorID  ActorID
	Since    time.Time
	Until    time.Time
	LedgerID LedgerID
}

// AgentActor pairs an actor's id with the llm-memory agent slug backing it.
// The daily sim-conversation push (ZBBS-WORK-376) enumerates these to know
// which actors to build a day-note for and under which agent namespace to POST
// it. Only actors with a non-empty llm_memory_agent qualify.
type AgentActor struct {
	ID    ActorID
	Agent string

	// SlugPrefix is the actor's memory-partition prefix inside its llm-memory
	// namespace (see MemoryPartition): "" for a dedicated VA whose whole namespace
	// is its memory, "<slug>/" for a shared-VA villager sectioned inside a pooled
	// namespace. The daily push sends it so the API lands a shared villager's
	// conversation-day note under that villager's own subtree — the same prefix
	// recall searches — instead of collapsing the pool into one note (LLM-515).
	SlugPrefix string

	// DisplayName is the actor's display name, sent alongside SlugPrefix so the API
	// can label a shared villager's distilled note with the villager rather than the
	// pooled agent slug. Ignored by the API for a dedicated VA.
	DisplayName string
}

// UndoneActionsRepo marks what a crash undid in the durable action log (LLM-1370).
//
// pg.LoadWorld calls MarkUndone before it loads anything: the coin record is seeded from
// the log, so the marks must be there first. An error fails the start. A start that went
// on without the marks would save a higher number at its first checkpoint, and the undone
// rows would then count for good.
type UndoneActionsRepo interface {
	// MarkUndone marks every row that is newer than the save and returns how many.
	MarkUndone(ctx context.Context) (int, error)
}

// ActionLogSink durably persists committed action-log rows to the
// agent_action_log audit table — write-through per-event, OUTSIDE the
// checkpoint tx (see the Repository doc), so a row can outlive a crash that its
// deed does not (UndoneActionsRepo). The production impl (repo/pg)
// is ASYNC: Append enqueues on the world goroutine and a writer
// goroutine performs the INSERT off-goroutine, mirroring the checkpoint
// flow's "clone on-goroutine, write off-goroutine" posture
// (checkpoint.go) so the hot action-emit path never blocks on PG. The
// in-engine consumers (atmosphere digest, C2 consolidation) read
// World.ActionLog directly and do NOT depend on this sink. v2 MVP
// before this wiring used mem.noopActionLog. ZBBS-WORK-376.
type ActionLogSink interface {
	Append(ctx context.Context, row DurableActionLogRow) error
}

// NarrationExpansionSink durably persists LLM-generated narration pool
// phrases to the narration_pool_expansion table (ZBBS-WORK-399) —
// write-through at expansion time, OUTSIDE the checkpoint tx. Unlike
// ActionLogSink this is SYNCHRONOUS: Append is called from the expansion
// cascade goroutine (never the world goroutine), and the cascade must
// know the write landed before applying the phrases in memory
// (durable-first — a phrase the DB never saw would vanish on restart).
// Production impl: repo/pg NarrationExpansionRepo. Loading the persisted
// rows back happens at boot in main.go (LoadAll → MergeNarrationExpansions),
// not through this interface.
type NarrationExpansionSink interface {
	Append(ctx context.Context, poolKey string, phrases []string, generatedBy string) error
}

// TickTelemetryRecord is one entry in the per-tick lifecycle telemetry
// stream. PR 3a owns the minimal contract because the reactor evaluator is
// the first writer (the "deferred" record, written when admission control
// turns an actor away). PR 3 adds the worker-side Kinds (started /
// completed / failed / stale) and their Detail conventions.
//
// Kind is an OPEN string set — consumers must tolerate unknown values.
// Detail is structured and REDACTED: no raw prompts, raw LLM responses,
// tool arguments carrying private text, or memory payloads ever go here.
type TickTelemetryRecord struct {
	At        time.Time
	ActorID   ActorID
	AttemptID TickAttemptID
	Kind      string            // open set; PR 3a writes "deferred"
	Detail    map[string]string // structured + redacted
}

// TickTelemetrySink receives TickTelemetryRecords. Implementations MUST be
// non-blocking — WriteTickTelemetry runs on the world goroutine (for the
// evaluator's "deferred" records) and must never block it; on a full
// buffer the impl drops and counts rather than waiting. No context, no
// error return: telemetry is fire-and-forget and best-effort by contract.
type TickTelemetrySink interface {
	WriteTickTelemetry(TickTelemetryRecord)
}

// PromptRecord is one actor tick's RENDERED DELIBERATION PROMPT — the full
// user-message text the harness built from perception and sent to the model.
// ZBBS-HOME-360.
//
// This is the deliberate counterpart to TickTelemetryRecord and breaks the
// SAME redaction rule on purpose: unlike telemetry (structured + redacted, "no
// raw prompts ever"), a PromptRecord carries the raw prompt text so an operator
// can see exactly what an NPC perceived when it made a decision. It is a
// debug-only surface and MUST reach ONLY the operator-gated umbilical — never
// telemetry, the action log, a player-facing path, or durable storage. It is
// in-memory and lost on restart by design.
type PromptRecord struct {
	At        time.Time
	ActorID   ActorID
	AttemptID TickAttemptID
	Prompt    string // the full rendered deliberation prompt (user message)
}

// PromptSink receives PromptRecords. Like TickTelemetrySink, implementations
// MUST be non-blocking — WritePrompt runs on the tick-worker goroutines and
// must never stall a worker; on overflow the impl drops the oldest rather than
// waiting. Fire-and-forget: no context, no error. A nil sink means "don't
// capture" (the umbilical-disabled default), so callers null-check before use.
type PromptSink interface {
	WritePrompt(PromptRecord)
}

// ChatRecord is one entry in the engine<->model chat exchange for a scene:
// either the rendered perception the engine SENT (Direction "perception", tx) or
// a model RESPONSE it got back (Direction "response", rx — carrying Content plus
// a compact ToolCalls summary). Keyed by SceneID (llm.NewSceneID — the same id
// stamped on chat_message_texts.scene_id in llm-memory), so the umbilical can
// return one scene's full conversation. ZBBS-HOME-382.
//
// SAME redaction rule as PromptRecord: it carries raw prompt/response text and
// MUST reach ONLY the operator-gated umbilical — never telemetry, the action
// log, a player-facing path, or durable storage. In-memory, lost on restart.
type ChatRecord struct {
	At        time.Time
	SceneID   string
	ActorID   ActorID
	AttemptID TickAttemptID
	Model     string
	Direction string // "perception" (engine->model, tx) or "response" (model->engine, rx)
	Content   string // rendered perception (tx) or model response content (rx)
	ToolCalls string // compact summary of the response's tool calls (rx only; empty for tx)
}

// ChatSink receives ChatRecords. Like PromptSink, implementations MUST be
// non-blocking — WriteChat runs on the tick-worker goroutines and must never
// stall a worker; on overflow the impl drops the oldest rather than waiting.
// Fire-and-forget: no context, no error. A nil sink means "don't capture" (the
// umbilical-disabled default), so callers null-check before use.
type ChatSink interface {
	WriteChat(ChatRecord)
}

// Tx is a transaction handle exposing the pgx-style query surface our
// repos need. Production wires a real *pgx.Tx; mem fakes wire a no-op.
// Same repo code runs in both.
type Tx interface {
	Exec(ctx context.Context, sql string, args ...any) (CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// CommandTag describes the result of an Exec — typically rows affected.
// Mirrors pgconn.CommandTag minimally.
type CommandTag interface {
	RowsAffected() int64
}

// Rows is an iterator over query results. Mirrors pgx.Rows minimally.
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

// Row is a single-row query result. Mirrors pgx.Row.
type Row interface {
	Scan(dest ...any) error
}
