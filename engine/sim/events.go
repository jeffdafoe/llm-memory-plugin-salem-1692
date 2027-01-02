package sim

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// Event is the marker interface for in-world events emitted from command
// handlers as state mutations land. Subscribers (registered via
// World.Subscribe) receive every event in emission order, synchronously
// inside the world goroutine.
//
// Concrete event types in this package describe what changed; subscribers
// type-switch on the concrete type to react. The marker method
// (isSimEvent) is unexported so external packages cannot accidentally
// satisfy the interface — events are a closed set defined here.
//
// Why event-driven side effects instead of inline calls in the command
// handler: the v1 huddle code mixed lifecycle (join/leave/conclude),
// acquaintance recording, audit emission, greet/farewell narration, and
// loiter-slot adoption into one 621-LOC file with five overlapping
// concerns. Each concern was hard-wired into joinOrCreateHuddle. Adding
// a new side effect (e.g. "warn the LLM about loop patterns") would have
// meant touching the lifecycle primitive. Here, lifecycle commands emit
// typed events; concerns subscribe independently.
//
// Every Event also carries causal identity (EventID + RootEventID) stamped
// by World.emit — see EventBase. The setEventBase mutation path is
// unexported (pointer receiver), which both keeps the Event set closed at
// the sim boundary AND makes every concrete event pointer-only: only
// *ConcreteEvent satisfies Event, never the value.
type Event interface {
	isSimEvent()

	// EventID is the event's unique per-run identifier.
	EventID() EventID
	// RootEventID is the EventID of the cascade's causal root.
	RootEventID() EventID
	// setEventBase stamps identity at emit time. Unexported — only
	// World.emit assigns IDs, and the pointer receiver keeps the Event
	// set closed (external packages can neither emit nor forge identity).
	setEventBase(id, root EventID)
}

// EventID uniquely identifies an emitted event within a single world run.
// Assigned by World.emit from a plain monotonic counter — the world
// goroutine is the only emitter, so no atomic is needed. EventID(0) is the
// reserved invalid/unset sentinel: the counter starts at 1, so a real
// emitted event never has ID 0. The monotonic order is also a free total
// emission order PR 3's prompt builder relies on.
//
// EventID is per-run only — it is NOT persisted across the checkpoint
// boundary (warrants and event identity stay ephemeral).
type EventID uint64

// EventBase carries the causal identity every Event is stamped with at
// emit time. It is embedded BY VALUE (not *EventBase) in every concrete
// event type. A pointer embed would create a nil-base hazard — a
// zero-value event pointer would satisfy Event with a nil base, and
// setEventBase would panic. Value embedding has no nil risk and still
// yields pointer-only events: setEventBase has a pointer receiver, so
// only *ConcreteEvent satisfies Event, never the bare value.
type EventBase struct {
	id     EventID
	rootID EventID
}

// EventID returns the event's unique per-run identifier, or 0 if the event
// has not been emitted yet.
func (b *EventBase) EventID() EventID { return b.id }

// RootEventID returns the EventID of the causal root of the cascade this
// event belongs to. A fresh-origin event is its own root; a consequent
// event (emitted by a subscriber, or by a worker tool-call command
// continuing the tick) inherits the triggering event's root.
func (b *EventBase) RootEventID() EventID { return b.rootID }

// setEventBase stamps identity onto the event. Unexported with a pointer
// receiver: it is the mutation path World.emit uses to assign IDs, and the
// pointer receiver is what keeps the Event set closed at the sim package
// boundary.
func (b *EventBase) setEventBase(id, root EventID) { b.id, b.rootID = id, root }

// EventSubscriber consumes Events emitted by command handlers. Handle
// runs inline in the world goroutine after the command's mutation lands,
// so subscribers may mutate world state freely (atomically with the
// emitting command). They MUST NOT block on I/O — any DB write-through
// goes via a buffered channel feeding a dedicated background goroutine.
//
// Subscribers must not call World.Send / SendContext (would deadlock the
// single world goroutine). To trigger a follow-up command, mutate state
// directly here, or schedule the follow-up via the reactor when that
// lands in a later phase.
type EventSubscriber interface {
	Handle(w *World, evt Event)
}

// SubscriberFunc adapts a plain function to the EventSubscriber interface
// for tests and small subscribers that don't need their own struct.
type SubscriberFunc func(w *World, evt Event)

// Handle satisfies EventSubscriber by invoking the underlying function.
func (f SubscriberFunc) Handle(w *World, evt Event) { f(w, evt) }

// SceneMinted fires when a fresh Scene is created at cascade origin.
// Bound carries the scene's spatial scope (structure / area / unbounded);
// OriginPosition is the scene's anchor tile. Subscribers can read Bound
// directly or use the helper OriginStructureID() for the legacy
// "structure-id-or-empty" pattern.
type SceneMinted struct {
	EventBase
	SceneID        SceneID
	OriginKind     string
	Bound          SceneBound
	OriginPosition Position
	At             time.Time
}

// OriginStructureID returns the structure ID this scene was minted at,
// or empty string for non-structure-bound scenes. Convenience accessor
// for subscribers that only care about the legacy structure-tied case.
func (e SceneMinted) OriginStructureID() StructureID {
	if e.Bound.Kind != SceneBoundStructure || e.Bound.StructureID == nil {
		return ""
	}
	return *e.Bound.StructureID
}

func (SceneMinted) isSimEvent() {}

// HuddleJoined fires when ActorID enters HuddleID. OtherMembers carries
// the IDs of actors who were already in the huddle at the moment of the
// join (does not include the joining actor). SceneID is non-empty when
// the join was associated with a specific scene's narrative beat.
//
// Subscribers see this once per join. Pairwise "introductions" are
// emitted separately as ActorMet events so subscribers (acquaintance
// reactor, future relationship reactor) don't have to derive pairs.
type HuddleJoined struct {
	EventBase
	ActorID      ActorID
	HuddleID     HuddleID
	SceneID      SceneID
	StructureID  StructureID
	OtherMembers []ActorID
	HuddleNew    bool // true if the huddle was created by this join
	At           time.Time
}

func (HuddleJoined) isSimEvent() {}

// HuddleLeft fires when ActorID is removed from HuddleID. RemainingMembers
// carries the IDs of actors still in the huddle after the departure. When
// the huddle becomes empty, a HuddleConcluded event is emitted in
// addition to (and after) HuddleLeft.
type HuddleLeft struct {
	EventBase
	ActorID          ActorID
	HuddleID         HuddleID
	StructureID      StructureID
	RemainingMembers []ActorID
	At               time.Time
}

func (HuddleLeft) isSimEvent() {}

// HuddleConcluded fires when a huddle reaches zero members (or is
// force-concluded by ConcludeHuddle). Always preceded by the HuddleLeft
// (or, for force-conclude, no HuddleLeft) for the last departing
// member.
type HuddleConcluded struct {
	EventBase
	HuddleID    HuddleID
	StructureID StructureID
	At          time.Time
}

func (HuddleConcluded) isSimEvent() {}

// ActorMet fires once per (joining, prior-member) pair when an actor
// joins a huddle — captures the pairwise introductions produced by
// huddle membership. The acquaintance reactor consumes these to update
// Actor.Acquaintances and to write through to npc_acquaintance.
//
// Symmetric: a join with two prior members produces two ActorMet events
// (one per pair). Subscribers handle both directions of the relationship
// inside their handler — the event itself is a single pair (A joined,
// B was already there).
type ActorMet struct {
	EventBase
	A, B     ActorID
	HuddleID HuddleID
	At       time.Time
}

func (ActorMet) isSimEvent() {}

// ReactorTickDue fires when the evaluator emits a warrant-driven tick
// opportunity for an actor. Phase 2 PR 2 lands the event; PR 3's tick
// handler subscribes — handler builds perception (off the world goroutine
// via Published snapshot), calls the LLM, then sends CompleteReactorTick
// back through the command channel.
//
// AttemptID is the generation that makes stale completions detectable —
// the handler echoes AttemptID in CompleteReactorTick; the completion
// command is a no-op when the actor's current AttemptID has moved on.
//
// Warrants is the snapshot of the actor's pending signals at emit time,
// in stamp order. The list is consumed (cleared on the actor) at emit
// time, so this is the only place the metadata travels — the consumer
// can't fetch it later from the actor.
//
// Subscribers MUST NOT call the LLM inline (would hold the world
// goroutine for seconds). Pattern: copy IDs + AttemptID + Warrants into a
// worker queue; the worker reads world.Published() for perception build.
type ReactorTickDue struct {
	EventBase
	ActorID        ActorID
	AttemptID      TickAttemptID
	Warrants       []WarrantMeta // snapshot at emit; consumed from actor
	WarrantedSince time.Time     // when the warrant cycle began
	DueAt          time.Time     // when the warrant became due (= WarrantedSince + jitter)
	EmittedAt      time.Time
	Lane           TickLane // the queue admission was checked against; the subscriber enqueues on it
}

func (ReactorTickDue) isSimEvent() {}

// ActorDeparted fires when an actor is removed from World.Actors: by the
// visitor cleanup path (engine/sim/visitor.go CleanupExpiredVisitor) past
// the visitor's ExpiresAt + grace window, when an NPC is deleted, and when a
// villager goes on a journey (SendAway). He is then in World.AwayActors, and
// NPCCreated fires when he is back.
// Subscribers handle "left the village" semantics: action-log entry,
// analytics, downstream cache invalidation. Distinct from ActorMoveStopped
// (which is a movement-state transition for a still-present actor) and
// HuddleLeft (which only fires while the actor is alive).
//
// LastInsideStructureID and LastPosition capture the actor's last known
// location BEFORE removal so subscribers needn't read a freshly-deleted
// row off the world. Both are snapshots, not pointers into world state.
//
// VisitorContext is non-nil when the departing actor was a visitor;
// carries Archetype/Origin/Disposition so action-log / analytics can
// surface "Elias the peddler left the village" prose without joining
// back to a world record that no longer exists. Nil for non-visitor
// departures.
type ActorDeparted struct {
	EventBase
	ActorID               ActorID
	DisplayName           string
	LastInsideStructureID StructureID
	LastPosition          Position
	VisitorContext        *VisitorState
	At                    time.Time
}

func (ActorDeparted) isSimEvent() {}

// RotationApplied fires when the daily rotation cascade completes a
// rotation pass. ObjectsAffected is the count of village_object flips
// scheduled this pass (after scope filtering); Gen is the RotationFlipGen
// stamped on each flip (generation-checked at flip-fire time so
// rotations that complete during a subsequent rotation pass don't
// overwrite fresh state).
//
// ExcludedTags carries the scope.ExcludeTags from the calling
// ApplyDailyRotation. The emitter defensively copies the caller's slice
// before emit (so a caller mutating after the call doesn't leak through),
// but the resulting slice is then SHARED across all subscribers — they
// all receive the same backing array. Subscribers MUST treat it as
// read-only; mutating would affect later subscribers in the dispatch
// order. True per-subscriber isolation would require clone-on-dispatch
// in World.emit, which is out of scope for this slice.
//
// Subscribers in this slice: none. The npc_behaviors cascade (Slice 2)
// will subscribe here to start washerwoman / town_crier routes — when
// the pass carved out their domain tag, the handler walks the NPC
// through each carved-out object to flip on arrival.
type RotationApplied struct {
	EventBase
	At              time.Time
	Gen             uint64
	ObjectsAffected int
	ExcludedTags    []string
}

func (RotationApplied) isSimEvent() {}

// PhaseApplied is emitted by ApplyPhaseTransition immediately after the
// per-object flips have been scheduled. Mirrors RotationApplied's shape
// for the day/night boundary side of the engine: subscribers (notably the
// lamplighter cascade slice) react by starting an NPC route over the
// objects the bulk pass carved out (via excludeTag=TagLamplighterTarget).
//
// At is the wall-clock instant the transition command landed (matches
// World.Environment.LastTransitionAt). From / To bracket the phase change;
// idempotent re-applies (admin force-phase to the current phase) still
// emit with From == To.
//
// Gen is the PhaseFlipGen value after the bump — subscribers stamping
// their own follow-up flips can carry it into an ApplyScheduledFlip
// (Domain=FlipDomainPhase) so a rapid re-transition supersedes their
// work cleanly (same pattern as the bulk pass's PendingFlip.Gen).
//
// ObjectsAffected counts the bulk-pass flips scheduled; objects carved
// out for an NPC route are NOT counted here (the route's own per-stop
// flips are out-of-band from the bulk path).
//
// Subscribers in this slice (engine/sim/cascade/npc_route.go): the
// lamplighter cascade reads (At, To, Gen) to decide which target tag to
// walk to (day-active when To==PhaseDay, night-active when To==PhaseNight).
type PhaseApplied struct {
	EventBase
	At              time.Time
	From            Phase
	To              Phase
	Gen             uint64
	ObjectsAffected int
	// Forced marks an operator-initiated transition (admin force-phase /
	// umbilical) as opposed to the scheduled dawn/dusk ticker. The client
	// renders forced transitions with a short tween so the buttons of the
	// settings window visibly respond, while scheduled ones keep the slow
	// sunset/sunrise pace (LLM-578).
	Forced bool
}

func (PhaseApplied) isSimEvent() {}

// VillageObjectStateChanged is emitted by SetVillageObjectState
// whenever an object's CurrentState actually changes (Applied=true
// path). Subscribers wanting to react to state transitions — the
// noticeboard authoring cascade reads this, schedules an LLM call
// to author content for the new state — register against this
// event.
//
// FromState / ToState carry the pre-mutation + post-mutation state
// names. At is the wall-clock instant the command landed. The
// post-mutation flip generations are NOT included here — subscribers
// that need to gate against generation drift consult
// World.PhaseFlipGen / World.RotationFlipGen themselves.
//
// Every change of state emits one, also when hundreds of objects change in one
// step. Grouped then says that a VillageObjectsChanged tells the pages of it,
// and this event makes no frame of its own (object_news.go).
type VillageObjectStateChanged struct {
	EventBase
	ObjectID  VillageObjectID
	FromState string
	ToState   string
	Grouped   bool
	At        time.Time
}

func (VillageObjectStateChanged) isSimEvent() {}

// NoticeboardContentChanged is emitted by SaveNoticeboardContent on the
// Applied=true path — a noticeboard's authored prose was (re)written for its
// current state. Text is the trimmed/capped content just stored; PostedAt is
// the instant it landed (== the content's persisted PostedAt, also surfaced on
// ObjectDTO.content_posted_at). At is the same command time (== PostedAt) —
// one mutation, one clock, so replay/tests/causal ordering can't diverge
// (the EventBase At convention; code_review #2). The skip paths
// (empty_after_trim / not_found / stale_state) emit nothing.
//
// Translates to the additive noticeboard_content_changed WS frame so an open
// content modal live-updates; until this, the client only saw new prose on the
// next full objects fetch (ZBBS-HOME-291 left this as a deferred fast-follow).
type NoticeboardContentChanged struct {
	EventBase
	ObjectID VillageObjectID
	Text     string
	// Pinned is NoticeboardContent.Pinned: how many leading lines are the town's.
	Pinned   int
	PostedAt time.Time
	At       time.Time
}

func (NoticeboardContentChanged) isSimEvent() {}

// VillageObjectMoved is emitted by MoveVillageObject when an admin repositions
// a placed object. X / Y are the new absolute world-pixel anchor coordinates
// (the same space ObjectDTO emits). The client moves the rendered object on
// receipt (object_moved). Distinct from VillageObjectStateChanged, which is a
// sprite/state flip rather than a position change.
type VillageObjectMoved struct {
	EventBase
	ObjectID VillageObjectID
	X        float64
	Y        float64
	At       time.Time
}

func (VillageObjectMoved) isSimEvent() {}

// VillageObjectDeleted is emitted by DeleteVillageObject — once for the target
// object and once for each overlay object cascade-removed with it (attached_to
// chain). The client removes the rendered object on receipt (object_deleted).
// Children are emitted before the parent they were attached to.
type VillageObjectDeleted struct {
	EventBase
	ObjectID VillageObjectID
	At       time.Time
}

func (VillageObjectDeleted) isSimEvent() {}

// VillageObjectCreated is emitted by CreateVillageObject when an admin places a
// new object via the editor. It carries the placement fields the client needs
// to render the new object (the same shape the v1 object_created broadcast
// carried). The client adds the rendered object on receipt (object_created);
// the placing client deduplicates against its own optimistic node via the id.
type VillageObjectCreated struct {
	EventBase
	ObjectID     VillageObjectID
	AssetID      AssetID
	CurrentState string
	X            float64
	Y            float64
	PlacedBy     string
	EntryPolicy  EntryPolicy
	AttachedTo   VillageObjectID
	At           time.Time
}

func (VillageObjectCreated) isSimEvent() {}

// VillageObjectsLaid tells of many new objects at once, up to objectsPerEvent: the parts of a
// field (field.go), the pieces of a fence (fence.go). The objects are copies and carry their
// name and tags already, so no further event follows for those (objects_created).
type VillageObjectsLaid struct {
	EventBase
	Objects []*VillageObject
	At      time.Time
}

func (VillageObjectsLaid) isSimEvent() {}

// ChangedObject is the state and all the tags of an object that stands already. Place is nil when
// that is as it was.
type ChangedObject struct {
	ID    VillageObjectID
	State string
	Tags  []string
	Place *ChangedPlace
}

// ChangedPlace is where an object stands, where people stand at it (EffectiveLoiterOffset), and
// whose it is.
type ChangedPlace struct {
	Owner                        ActorID
	Pos                          WorldPos
	LoiterOffsetX, LoiterOffsetY *int // its own, nil for the default
	EffectiveX, EffectiveY       int
}

// VillageObjectsChanged tells of new states and tags of many objects at once: the trees when
// the season or the snow changes, the pieces of a fence that a new one joins (objects_changed).
// It is for the pages. Code of the engine that waits for a state reads
// VillageObjectStateChanged, which comes for each of these objects too.
type VillageObjectsChanged struct {
	EventBase
	Objects []ChangedObject
	At      time.Time
}

func (VillageObjectsChanged) isSimEvent() {}

// VillageObjectsRemoved tells of many objects that are gone, children before the parent they
// were attached to (objects_deleted).
type VillageObjectsRemoved struct {
	EventBase
	ObjectIDs []VillageObjectID
	At        time.Time
}

func (VillageObjectsRemoved) isSimEvent() {}

// VillageObjectPromotedToStructure is emitted by PromoteObjectToStructure when a
// placed object becomes a first-class Structure sharing its id (the
// shared-identity bridge). has_interior IS in ObjectDTO and flips false → true on
// promotion, so the change is client-visible: the httpapi hub translates this to
// the object_promoted_to_structure frame and an already-open client re-marks the
// placement as a building with no reload (LLM-250). Without it such a client
// keeps routing clicks on the new building to object_visit (walk to its loiter
// slot) rather than structure_enter (walk inside) until it re-fetches the
// snapshot.
//
// DisplayName and Tags are the RESOLVED post-promotion values — the name may have
// defaulted from the object or the asset catalog — carried for subscribers. The
// wire frame ships only the id (see objectPromotedToStructureWireDTO).
type VillageObjectPromotedToStructure struct {
	EventBase
	ObjectID    VillageObjectID
	DisplayName string
	Tags        []string
	At          time.Time
}

func (VillageObjectPromotedToStructure) isSimEvent() {}

// ZoomSettingsChanged is emitted by SettingWritten when a camera zoom floor is
// written. The hub translates it to the
// zoom_settings_changed frame so connected clients reload their floor without a
// restart (client handler: event_client.gd). Only the fields that changed are
// meaningful, but both are always carried (the post-change values) — the client
// just re-reads whichever applies to its role.
type ZoomSettingsChanged struct {
	EventBase
	ZoomMinAdmin   float64
	ZoomMinRegular float64
	At             time.Time
}

func (ZoomSettingsChanged) isSimEvent() {}

// NightColorChanged is emitted by SettingWritten when world_night_color is
// written (LLM-842). The hub translates it to the night_color_changed frame so
// connected clients re-tint the night pole without a reload.
type NightColorChanged struct {
	EventBase
	NightColor string
}

func (NightColorChanged) isSimEvent() {}

// WeatherChanged is emitted by ApplyWeatherChange on every real weather
// transition (LLM-117 Half A). The httpapi hub translates it to the
// weather_changed client frame so connected clients raise / tween out the
// storm FX layer (rain + scene darkening + lightning). Weather is the
// post-transition value ("clear" | "storm"; a free string so later states
// drop in additively); At is the wall-clock instant the change landed
// (matches World.Environment.LastWeatherChangeAt). A no-op dedup'd apply
// (forcing the current weather) does NOT emit — only real transitions do.
//
// Pure cosmetic: no subscriber in Half A consumes this on the engine side
// (storm has no gameplay consequence — that's Half B). It exists for the
// transport translate case alone, mirroring the day/night PhaseApplied →
// world_phase_changed shape.
type WeatherChanged struct {
	EventBase
	Weather string
	At      time.Time
}

func (WeatherChanged) isSimEvent() {}

// SnowTierChanged is emitted when the snow cover's tier changes (snow.go,
// LLM-850). The hub translates it to the snow_tier_changed frame, and the
// client swaps the ground sheet and sets the snow shader from it.
type SnowTierChanged struct {
	EventBase
	Tier SnowTier
	At   time.Time
}

func (SnowTierChanged) isSimEvent() {}

// AgentTicksPausedChanged is emitted by SettingWritten when the global
// LLM-agent-activity pause is written. The hub translates it to the
// agent_ticks_paused_changed frame.
type AgentTicksPausedChanged struct {
	EventBase
	Paused bool
	At     time.Time
}

func (AgentTicksPausedChanged) isSimEvent() {}

// VillageObjectLoiterOffsetChanged is emitted by SetVillageObjectLoiterOffset
// when an admin edits where visiting actors stand at a placed object (the
// editor's draggable loiter pin). LoiterOffsetX/Y are the raw per-instance
// override (nil when cleared back to the asset/footprint default);
// EffectiveLoiterOffsetX/Y are the resolved offset (tile units relative to the
// object anchor) the editor renders the pin at — both carried so a live editor
// updates the pin without recomputing the fallback. Unlike owner / entry-policy
// (admin-only labels the editor re-reads on save), the loiter pin is a visible
// position other editing admins care about, so it broadcasts (ZBBS-HOME-289;
// matches v1's object_loiter_offset_changed).
type VillageObjectLoiterOffsetChanged struct {
	EventBase
	ObjectID               VillageObjectID
	LoiterOffsetX          *int
	LoiterOffsetY          *int
	EffectiveLoiterOffsetX int
	EffectiveLoiterOffsetY int
	At                     time.Time
}

func (VillageObjectLoiterOffsetChanged) isSimEvent() {}

// VillageObjectDisplayNameChanged is emitted by SetVillageObjectDisplayName when
// an object's DisplayName actually changes (the no-op short-circuit suppresses a
// same-name emit, mirroring setVillageObjectStateInline). DisplayName is the new
// post-mutation name; "" means the override was cleared (the client falls back
// to the catalog name). display_name IS in ObjectDTO, so this change is
// client-visible — the httpapi hub translates it to the object_display_name_changed
// frame (ZBBS-HOME-283; WS seam settled with work, mail 6aad4f26).
type VillageObjectDisplayNameChanged struct {
	EventBase
	ObjectID    VillageObjectID
	DisplayName string
	At          time.Time
}

func (VillageObjectDisplayNameChanged) isSimEvent() {}

// VillageObjectOwnerChanged says whose an object is now: a house lot that the town gave to a
// player, or took back (LLM-1725). An empty OwnerActorID is nobody's. The editor's own change
// (SetVillageObjectOwner) does not send it.
type VillageObjectOwnerChanged struct {
	EventBase
	ObjectID     VillageObjectID
	OwnerActorID ActorID
	At           time.Time
}

func (VillageObjectOwnerChanged) isSimEvent() {}

// VillageObjectTagsUpdated is emitted by AddVillageObjectTag /
// RemoveVillageObjectTag when the tag set actually changes (an add of a tag
// already present, or a remove of an absent tag, is a no-op and emits nothing).
// Tags carries the AUTHORITATIVE full tag set AFTER the mutation — not a delta —
// so a subscriber and the client read surface converge on one source of truth
// regardless of which mutation produced it. tags IS in ObjectDTO; the httpapi
// hub translates this to the village_object_tags_updated frame, always as a JSON
// array (never null). (ZBBS-HOME-283; WS seam settled with work, mail 6aad4f26.)
type VillageObjectTagsUpdated struct {
	EventBase
	ObjectID VillageObjectID
	Tags     []string
	At       time.Time
}

func (VillageObjectTagsUpdated) isSimEvent() {}

// Asset-geometry editor write events (LLM-263). Each is emitted by the matching
// SetAsset* command (asset_admin.go) when an admin drags the editor's door /
// footprint / stand marker, and the httpapi hub translates it to the asset_*
// WS frame the Godot editor already consumes (event_client.gd
// _on_asset_door_updated / _on_asset_footprint_updated / _on_asset_stand_updated)
// so a second admin editing the same asset refreshes live. Keyed on the asset
// catalog id (the marker is a per-ASSET template offset, not a per-placement
// override), and all carry the full post-mutation value (not a delta).

// AssetDoorOffsetChanged — the per-asset door tile offset an NPC targets when
// going home. X/Y are the new offset in tiles from the placement anchor, or nil
// when the door was cleared back to unset (home-routing then falls back to
// findPathToAdjacent). Frame: asset_door_updated.
type AssetDoorOffsetChanged struct {
	EventBase
	AssetID AssetID
	X       *int
	Y       *int
	At      time.Time
}

func (AssetDoorOffsetChanged) isSimEvent() {}

// AssetFootprintChanged — the per-asset footprint tile counts (per side from the
// anchor, anchor tile always included). All four are non-negative (the asset
// table CHECKs footprint_* >= 0). Frame: asset_footprint_updated.
type AssetFootprintChanged struct {
	EventBase
	AssetID AssetID
	Left    int
	Right   int
	Top     int
	Bottom  int
	At      time.Time
}

func (AssetFootprintChanged) isSimEvent() {}

// TerrainChanged — an admin saved painted land in the editor (LLM-1489). Version is
// Terrain.Version of the new land. Frame: terrain_updated; the client loads the land
// again unless it has that version.
type TerrainChanged struct {
	EventBase
	Version string
	At      time.Time
}

func (TerrainChanged) isSimEvent() {}

// AssetStandOffsetChanged — the per-asset render position for NPCs inside a
// visible_when_inside structure (the client repositions the sprite to
// anchor + stand_offset post-arrival). X/Y are the new offset in tiles from the
// anchor, or nil when cleared. Frame: asset_stand_updated.
type AssetStandOffsetChanged struct {
	EventBase
	AssetID AssetID
	X       *int
	Y       *int
	At      time.Time
}

func (AssetStandOffsetChanged) isSimEvent() {}

// AssetVisibleWhenInsideChanged — an admin toggled the per-asset "keep the villager
// sprite visible while inside" rendering flag in the editor (LLM-516). Carries the
// full post-mutation value. Frame: asset_visible_when_inside_updated; the client
// patches its catalog copy and flips any currently-inside NPC of this asset's
// structures on/off.
type AssetVisibleWhenInsideChanged struct {
	EventBase
	AssetID           AssetID
	VisibleWhenInside bool
	At                time.Time
}

func (AssetVisibleWhenInsideChanged) isSimEvent() {}

// AssetStateTagsChanged — an admin added or removed a tag on one of an asset's
// states in the editor (LLM-517). Tags is the full post-mutation set (sorted, never
// nil), not a delta. Frame: asset_state_tags_updated; the client replaces its
// catalog copy of that state's tags.
type AssetStateTagsChanged struct {
	EventBase
	AssetID AssetID
	State   string
	Tags    []string
	At      time.Time
}

func (AssetStateTagsChanged) isSimEvent() {}

// NPC editor write events (ZBBS-HOME-309). Each is emitted by the matching
// SetActor* / {Add,Remove}ActorAttribute command in actor_admin.go ONLY on an
// actual change, and the httpapi hub translates it to the npc_* WS frame the
// Godot editor already consumes (event_client.gd) so a second client editing the
// same NPC refreshes live. All carry the full post-mutation value (not a delta).

// NPCDisplayNameChanged — new DisplayName (always non-empty; an NPC has no
// catalog-name fallback). Frame: npc_display_name_changed.
type NPCDisplayNameChanged struct {
	EventBase
	ActorID     ActorID
	DisplayName string
	At          time.Time
}

func (NPCDisplayNameChanged) isSimEvent() {}

// NPCAgentChanged — the new llm_memory_agent link; "" means unlinked (the frame
// carries null). Frame: npc_agent_changed.
type NPCAgentChanged struct {
	EventBase
	ActorID  ActorID
	LLMAgent string
	At       time.Time
}

func (NPCAgentChanged) isSimEvent() {}

// NPCHomeStructureChanged / NPCWorkStructureChanged — the new anchor structure
// id; "" means cleared (the frame carries null). Frames:
// npc_home_structure_changed / npc_work_structure_changed.
type NPCHomeStructureChanged struct {
	EventBase
	ActorID     ActorID
	StructureID string
	At          time.Time
}

func (NPCHomeStructureChanged) isSimEvent() {}

type NPCWorkStructureChanged struct {
	EventBase
	ActorID     ActorID
	StructureID string
	At          time.Time
}

func (NPCWorkStructureChanged) isSimEvent() {}

// NPCScheduleChanged — the new shift window. Both pointers nil means "inherit
// dawn/dusk" (the frame carries null for each). Frame: npc_schedule_changed.
type NPCScheduleChanged struct {
	EventBase
	ActorID          ActorID
	ScheduleStartMin *int
	ScheduleEndMin   *int
	At               time.Time
}

func (NPCScheduleChanged) isSimEvent() {}

// NPCAttributesChanged — the AUTHORITATIVE full sorted slug set after an add or
// remove (never a delta), so the client converges on one source of truth
// regardless of which mutation produced it. Frame: npc_attributes_changed
// (Attributes always marshals as an array, never null).
type NPCAttributesChanged struct {
	EventBase
	ActorID    ActorID
	Attributes []string
	At         time.Time
}

func (NPCAttributesChanged) isSimEvent() {}

// NPCNeedsChanged — an actor's hunger/thirst/tiredness AFTER a change (the full
// post-change triple, never a delta, same authoritative-full-state posture as
// NPCAttributesChanged) so the client's editor needs readout converges on one
// source of truth regardless of which mutation produced it (hourly tick,
// consumption, movement fatigue, item consume, dwell recovery, the tiredness-
// recovery sweep). Emitted by World.emitNeedsDeltas at the command-loop publish
// boundary — a change-detection diff against the prior published snapshot — so
// every need-mutation path is covered without per-site emits. Frame:
// npc_needs_changed.
type NPCNeedsChanged struct {
	EventBase
	ActorID   ActorID
	Hunger    int
	Thirst    int
	Tiredness int
}

func (NPCNeedsChanged) isSimEvent() {}

// NPCDormancyChanged — an agent NPC crossed the dormant boundary: it entered or
// left a sleep/rest macro-state, or switched between the two. State carries the
// dormant kind the client renders a sleep marker for ("sleeping" or "resting")
// or "" when the NPC is no longer dormant (awake). Emitted by
// World.emitDormancyDeltas at the command-loop publish boundary — a
// change-detection diff against the prior published snapshot, the same per-publish
// posture as NPCNeedsChanged — so every State-mutation path is covered without
// per-site emits. That matters here because sleep is centralized
// (executeNPCSleep/wakeNPC) but rest is set in scattered spots (take_break,
// RouteHomelessToRest, ExpireEndedBreaks, HealOrphanedRestStates, the umbilical
// rest control); diffing the published state covers all of them. The diff only
// fires on dormancy-boundary crossings, never on the frequent idle↔walking churn.
// Frame: npc_dormancy_changed.
type NPCDormancyChanged struct {
	EventBase
	ActorID ActorID
	State   string // "sleeping" | "resting" | "" (awake)
}

func (NPCDormancyChanged) isSimEvent() {}

// NPCCoinsChanged — an actor's purse balance AFTER a change (the full post-change
// value, never a delta, same authoritative-full-state posture as NPCNeedsChanged)
// so the client's editor villager-row coin readout converges on one source of
// truth regardless of which transaction produced it (pay, pay-with-item, order
// settlement, lodger rebook, the umbilical grant). Emitted by World.emitCoinsDeltas
// at the command-loop publish boundary — a change-detection diff against the prior
// published snapshot, the same per-publish posture as NPCNeedsChanged — so every
// coin-mutation path is covered without per-site emits. Frame: npc_coins_changed.
type NPCCoinsChanged struct {
	EventBase
	ActorID ActorID
	Coins   int
}

func (NPCCoinsChanged) isSimEvent() {}

// NPCSpriteChanged is emitted by SetActorSprite when an NPC's sprite actually
// changes. Carries the resolved *Sprite inline (same posture as NPCCreated) so
// the hub builds an npc_sprite_changed frame with the full render data the
// client's apply_npc_sprite_change rebuilds the AnimatedSprite2D from — no
// catalog round-trip. Frame: npc_sprite_changed.
type NPCSpriteChanged struct {
	EventBase
	ActorID ActorID
	Sprite  *Sprite
	At      time.Time
}

func (NPCSpriteChanged) isSimEvent() {}

// NPCCreated is emitted when a new actor is materialized into World.Actors —
// CreateNPC (admin) and dispatchVisitorSpawn (a traveler arriving off the road)
// — and when a PC is first dressed (SetPCOutfit): a PC with no sprite is drawn
// by no client, so its first outfit is its appearance.
// It carries the full render identity inline — including the resolved *Sprite (a
// pointer into the immutable, lock-free sprite catalog, safe to read after the
// world goroutine moves on) — so the httpapi hub can build a complete
// npc_created frame (an AgentDTO) without a sprite-catalog round-trip, matching
// the per-NPC shape the initial /api/village/agents load delivers. Editor
// metadata (schedule, social, anchors, attributes) is unset at creation, so the
// frame carries only the render fields plus the backing VA slug. Frame:
// npc_created.
//
// LLMAgent is the backing virtual-agent slug: "" for an admin-created NPC (the
// editor links one afterwards) and VisitorAgentName for a visitor, which the
// /api/village/agents load also reports — so a client that learns the actor from
// this frame holds the same metadata as one that page-loaded it.
type NPCCreated struct {
	EventBase
	ActorID     ActorID
	DisplayName string
	Kind        ActorKind
	LLMAgent    string
	X           int
	Y           int
	Facing      string
	Sprite      *Sprite
	// InsideStructureID is the structure the actor is inside when it appears
	// (a new PC is lodged at the inn); empty for one placed outdoors.
	InsideStructureID StructureID
	// RoomSquare is their place in that structure's room, when they have one (LLM-1323).
	RoomSquare *roomlayout.Square
	// FamiliarOf is the owner of a spawned familiar (LLM-800); empty otherwise.
	FamiliarOf ActorID
	At         time.Time
}

func (NPCCreated) isSimEvent() {}
