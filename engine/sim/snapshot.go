package sim

import "time"

// Snapshot is the immutable, slim view of the world that admin endpoints,
// perception build, and the checkpoint writer all consume. The world
// goroutine publishes a fresh Snapshot via World.published (atomic.Pointer)
// after every command, so readers atomic.Load and serialize without
// touching the world goroutine.
//
// The snapshot deliberately omits secondary indices, mutable handler state,
// and any field that consumers can recompute or don't need.
type Snapshot struct {
	AtTick      uint64
	PublishedAt time.Time

	Actors     map[ActorID]*ActorSnapshot
	Huddles    map[HuddleID]*Huddle
	Scenes     map[SceneID]*Scene
	Structures map[StructureID]*Structure
	Orders     map[OrderID]*Order
	// Away is everybody who is not in the village (LLM-1542), by id: they are not in
	// Actors. For the neighbors, who know of it, and for whoever counts let rooms.
	Away []AwayPerson
	// How many journeys of our people the other village refused, and how many ended without a
	// word from it, since the engine started (LLM-1546).
	JourneysRefused, JourneysOverdue int
	// JourneysEnded is the journeys of our own people that ended in the last minutes
	// (journey_ended.go). Shared: never changed in place.
	JourneysEnded []EndedTrip
	// GoodsKept: something is kept for somebody (KeptGood), so the journeys have work also in a
	// village without roads.
	GoodsKept bool
	// JourneyEnds is how the last journey of a player ended, for an hour. GuestSessions is the
	// sessions of the players from other villages, by hash (guest_door.go).
	JourneyEnds   map[ActorID]JourneyEnd
	GuestSessions map[string]GuestSession
	// PlayerSight is how far a player sees, in tiles (WorldSettings.PlayerSight, LLM-1693).
	PlayerSight int
	// GuestDoors is the door codes that are open, by hash: a wrong one needs no command.
	GuestDoors map[string]bool
	// GuestFogs is the guests who were called home and are still here, and GuestsGone the players
	// whose visit has ended in the last hour, by the hash of their session (guest_fog.go).
	GuestFogs  map[ActorID]GuestFog
	GuestsGone map[string]GuestGone
	// OrderMessenger is the display name of the messenger who could go to the buyer of a
	// finished order right now (LLM-1362), "" when he is out or there is none. The
	// maker's prompt offers send_messenger only while it is set.
	OrderMessenger string
	VillageObjects map[VillageObjectID]*VillageObject

	// NoticeboardContent is the published snapshot of World.NoticeboardContent —
	// per-board authored prose, keyed by the board's village_object id. Cascade-
	// authored (mutable on the world goroutine via SaveNoticeboardContent), so
	// unlike the immutable reference catalogs it MUST ride the snapshot to be
	// read lock-free; the client read surface (ObjectDTO content_text /
	// content_posted_at, ZBBS-HOME-291) reads it here. Value-copied per entry by
	// republish (the struct is flat). nil/absent for boards with no authored
	// content yet.
	NoticeboardContent map[VillageObjectID]*NoticeboardContent

	// DoorNotes holds the UNREAD door notes (LLM-19), cloned by republish —
	// perception shows a recipient theirs at the door, and the client reads the
	// per-door pinned-paper flag (StructureHasUnreadNote). Read notes are left
	// out.
	DoorNotes map[DoorNoteID]*DoorNote

	// StoryViews is each player's story view (LLM-892), built fresh by
	// republish with BuildStoryView, so /pc/me reads it as is. Only players
	// with a login and at least one story row appear.
	StoryViews map[ActorID]StoryView

	// Quotes is the published snapshot of World.Quotes — every scene
	// quote in the world (active and terminal), deep-cloned via
	// CloneSceneQuote so snapshot readers can't reach back into world
	// state. PC client perception build looks up
	// Snapshot.Scenes[sceneID].QuoteIDs and dereferences each ID
	// against this map; NPC perception build reads the same data on
	// the world goroutine via the live World.Quotes (no snapshot
	// trip needed). Phase 3 PR S3.
	Quotes map[QuoteID]*SceneQuote

	// PayLedger is the published snapshot of World.PayLedger — every
	// pay-offer entry in the world (pending and terminal), deep-cloned
	// via ClonePayLedgerEntry. Source of truth for admin reconciliation
	// against the projection store (the projection is best-effort;
	// authoritative state lives here). Phase 3 PR S4.
	PayLedger map[LedgerID]*PayLedgerEntry

	// ContactLedger is the published snapshot of World.ContactLedger — the
	// per-pair conversational recency trail (LLM-547), deep-cloned via
	// CloneContactLedger. Perception reads it to tell an actor who it has
	// already had its word with.
	//
	// The two windows ride alongside it because the tier derivation is a pure
	// function of the trail plus these, and perception must not reach back into
	// live World.Settings off the snapshot.
	ContactLedger        map[ActorID]map[ActorID]*ContactRecord
	ContactBrakeWindow   time.Duration
	ContactRecallHorizon time.Duration

	// SightingLedger is World.SightingLedger at publish (LLM-1110): whom each
	// actor last saw, where and when. SHARED with the world, not cloned — the
	// world never changes that map in place (each sweep swaps in a new one, see
	// sighting_ledger.go), so readers may hold it safely. Read it through
	// LastSighting, which applies the window.
	SightingLedger map[ActorID]map[ActorID]SightingRecord

	// SightingsSince is when the sighting record began (WorldEnvironment.
	// SightingsSince). A "have not seen" line claims only the span since then.
	// Zero before the first sweep, and on a hand-built snapshot.
	SightingsSince time.Time

	// VillageLocation is WorldSettings.Location at publish, so perception can
	// place a past instant on the village calendar ("yesterday evening") with
	// real calendar days across a DST change (LLM-1110). A *time.Location is
	// immutable, so sharing the pointer is safe. nil on a hand-built snapshot;
	// readers fall back to LocalDateStartsAt then.
	VillageLocation *time.Location

	// VillageName is WorldSettings.VillageName at publish (LLM-1541). "" on a
	// hand-built snapshot; read it through VillageNameOr.
	VillageName string
	// PrivacyPolicy is WorldSettings.PrivacyPolicy at publish.
	PrivacyPolicy string

	// CoinRecord is the published snapshot of World.CoinRecord — the per-pair
	// coin tally (LLM-572), deep-cloned via CloneCoinRecord. Perception reads it
	// so an actor answering a money claim can see what actually passed between
	// them. The window rides alongside for the reason the contact windows do:
	// CoinDealingsFor is a pure function of the record plus the window, and
	// perception must not reach back into live World.Settings.
	CoinRecord       map[ActorID]map[ActorID]*CoinPairRecord
	CoinRecordWindow time.Duration

	// LaborLedger is the published snapshot of World.LaborLedger — every
	// labor offer in the world (pending, working, and terminal), deep-cloned
	// via CloneLaborOffer so snapshot readers can't reach back into world
	// state. Source of truth for admin/umbilical inspection of the labor
	// machine; like PayLedger it has no durable projection. LLM-26.
	LaborLedger map[LaborID]*LaborOffer

	// WageDebts are the wages still owed for finished jobs (World.WageDebts, LLM-1536),
	// copied. nil when nobody owes one.
	WageDebts map[LaborID]*WageDebt

	// Attention is the list "For your attention" with the letters (LLM-1642), the world's
	// own: it is never changed in place. nil for a village without any.
	Attention *AttentionState

	// KnownVillages are the other villages by id, and what the signs say of the roads to
	// them (LLM-1545). Shared with the world, which never changes the map in place.
	KnownVillages map[string]KnownVillage
	// Coordinator is the address of the coordinator, or "". A known village with another one is
	// behind an old sign (KnownVillage.IsOld).
	Coordinator string

	// BlockedRoads is what lies on the road of a sign (LLM-1629), by the sign. Shared like
	// KnownVillages.
	BlockedRoads map[VillageObjectID]RoadBlockKind

	// ActionLog is the published snapshot of World.ActionLog — the
	// append-only audit trail of committed agent + engine-source
	// actions, shared via publishedActionLog. Consumed by the
	// atmosphere refresh cascade and per-actor narrative
	// consolidation. See engine/sim/action_log.go for the entry
	// shape. nil for an empty log.
	ActionLog []ActionLogEntry

	// PriceBook is the published snapshot of World.PriceBook — the
	// per-(seller, item) ring buffer of recent accepted-price
	// observations, deep-cloned via ClonePriceBook so snapshot
	// readers can't reach back into world state. Consumed by the
	// (not-yet-ported) buyer-side recovery-options / satiation
	// perception blocks and the future seller-side pricing
	// perception. See engine/sim/price_book.go for the substrate
	// contract. nil for an empty book.
	PriceBook map[PriceBookKey]*RingBuffer[PriceObservation]

	Environment WorldEnvironment
	Phase       Phase

	// LocalMinuteOfDay is the wall-clock minute-of-day (0–1439) in the village
	// timezone at publish time, or nil when the clock can't be established
	// (hand-built snapshots, or before settings load a Location). Computed once
	// at publish via localMinuteOfDay so consumers read the local clock without
	// the village *time.Location, which is not on the snapshot. Perception
	// renders it as time-of-day prose (ZBBS-HOME-351); schedule-aware steering
	// compares it to schedule_start/end_minute (ZBBS-HOME-352). Pointer so a
	// hand-built snapshot (nil) is distinguishable from real midnight (0).
	LocalMinuteOfDay *int

	// LocalDateUTC is midnight UTC of the village's current calendar DATE (the
	// date in WorldSettings.Location), computed once at publish via
	// orderDateUTC. It is the "today" the order-book perception split compares
	// ReadyBy against (ZBBS-HOME-403) — using the same world-TZ-date-as-midnight-
	// UTC convention ReadyBy itself is built with, so the ready/future/overdue
	// classification doesn't drift by the UTC offset near the day boundary.
	// Zero on a hand-built snapshot (no clock); perception falls back to the
	// host UTC day then.
	LocalDateUTC time.Time

	// VillageMonthOverride is WorldSettings.VillageMonthOverride at publish
	// (LLM-889), 0 when off. Read the village month through VillageMonthDay,
	// not LocalDateUTC.Month(), so the override reaches it.
	VillageMonthOverride int

	// LocalDateStartsAt is the instant the village's current calendar date began —
	// the last local midnight in WorldSettings.Location (LLM-1017), computed at
	// publish via VillageDateStartsAt so a DST day is right. Perception reads it
	// for "earlier today" tests. Zero on a hand-built snapshot.
	LocalDateStartsAt time.Time

	// NoticesDropped is World.NoticesDropped at publish: notices the per-actor
	// inbox bound dropped this run (LLM-1012), for /umbilical/state.
	NoticesDropped uint64

	// LocalDateEndsAt is the instant the village's current calendar date ends —
	// the next local midnight in WorldSettings.Location (LLM-840), computed at
	// publish so a DST night is the right length. The world read hands it to
	// the client, which re-reads the date then instead of polling. Zero on a
	// hand-built snapshot.
	LocalDateEndsAt time.Time

	// VillageUTCOffsetSeconds is WorldSettings.Location's offset from UTC at
	// publish (-14400 in EDT, -18000 in EST), so the client can show the
	// village's hour without knowing its zone rules (LLM-854). nil on a
	// hand-built snapshot with no Location.
	VillageUTCOffsetSeconds *int

	// VillageUTCOffsetUntil is when that offset next changes (a DST
	// transition) if it does by the time the village date ends; zero otherwise.
	VillageUTCOffsetUntil time.Time

	// DawnMinute / DuskMinute are the world's dawn/dusk boundary times as
	// minute-of-day (e.g. 420 = 07:00, 1140 = 19:00), parsed once at publish
	// from WorldSettings.DawnTime/DuskTime. They are the day-active window used
	// as the shift fallback for an NPC with no explicit schedule (mirrors
	// effectiveShiftWindow), so schedule-aware return-to-post steering
	// (ZBBS-HOME-352) can resolve the same window perception-side without
	// w.Settings. DawnDuskMinuteOK is true only when BOTH boundaries parsed —
	// perception uses the window only then, so a partial/failed parse can't
	// derive a bogus window from one good + one zero bound (code_review).
	DawnMinute       int
	DuskMinute       int
	DawnDuskMinuteOK bool

	// NeedThresholds is a cloned view of WorldSettings.NeedThresholds —
	// the per-need red-tier boundary. Consumers reading the snapshot
	// off-world (perception, noop-skip preflight) read thresholds here
	// rather than racing on w.Settings directly.
	NeedThresholds NeedThresholds

	// PCPresenceStaleAfter mirrors the effective PC-presence stale threshold
	// (PCPresenceStaleAfter(w), always > 0 on a published snapshot) so perception
	// can classify a co-present PC as present or stepped-away off the snapshot
	// rather than racing on w.Settings (LLM-342). Same mirror pattern as
	// NeedThresholds. A directly-constructed test snapshot that omits it reads 0,
	// which turns away-routing OFF (co-present PCs stay addressable — the legacy
	// behavior), matching the SeekWorkCoinCeiling test-snapshot convention.
	PCPresenceStaleAfter time.Duration

	// HuddleLiveWindow mirrors the EFFECTIVE WorldSettings.HuddleLiveWindow
	// (LLM-467), resolved at publish via EffectiveHuddleLiveWindow so it is never
	// 0 on a published snapshot. Perception — pure over the snapshot — reads it
	// here to classify the subject's huddle as a live conversation or a dormant
	// room. Same mirror pattern as PCPresenceStaleAfter above. A directly-
	// constructed test snapshot that omits it reads 0, which HuddleIsLive treats
	// as "always live" — the pre-LLM-467 behavior, matching the
	// SeekWorkCoinCeiling / PCPresenceStaleAfter test-snapshot convention.
	HuddleLiveWindow time.Duration

	// LaborBookingWakeLead mirrors the WorldSettings value (LLM-1414), so the
	// turn_in cue is withheld from the same moment as the tool.
	LaborBookingWakeLead time.Duration

	// SeekWorkCoinCeiling mirrors the EFFECTIVE WorldSettings.SeekWorkCoinCeiling
	// (LLM-194), copied at publish via effectiveSeekWorkCoinCeiling so it is the
	// resolved shelf value (never 0 on a published snapshot). The perception seek-work
	// gates read it off the snapshot rather than racing on w.Settings;
	// subjectIsComfortable compares the subject's Coins against it (treating a 0 on a
	// directly-constructed test snapshot as the default, so test snapshots that omit it
	// keep the pre-LLM-194 always-seek behavior below the default).
	SeekWorkCoinCeiling int

	// LodgingDefaultWeeklyRate mirrors WorldSettings.LodgingDefaultWeeklyRate
	// (the operator-set weekly rent) so perception — pure over the snapshot —
	// can surface the keeper/lodger nightly-rate hints and the affordability
	// cue without racing on w.Settings. Derive the per-night figure via
	// sim.LodgingNightlyRate. Plain int, copied at publish.
	LodgingDefaultWeeklyRate int

	// LodgingBedtimeMinute is the lodger bedtime as minute-of-day in the village
	// timezone (LodgingBedtimeHour*60, with the DefaultLodgingBedtimeHour fallback
	// already applied), computed once at publish via lodgerBedtimeMinute. It is
	// the OPEN of the lodger night window [LodgingBedtimeMinute, DawnMinute) — the
	// same window the sim bed/wake gates use — so the LLM-36 retire cue, pure over
	// the snapshot, fires exactly when the engine would bed the lodger. Plain int,
	// copied at publish.
	LodgingBedtimeMinute int

	// LodgingCheckOutMinute is the lodging check-out hour as minute-of-day in the
	// village timezone (LodgingCheckOutHour*60), copied at publish. With
	// LodgingBedtimeMinute it lets perception derive the renewal-due window — the
	// span from the lodger bedtime on the final night to check-out the next
	// morning — without the village *time.Location (not on the snapshot). See
	// perception.lodgingRenewalWindow (LLM-96).
	LodgingCheckOutMinute int

	// HomeBakesActive is the set of home structure ids with a shared evening bake in
	// progress (LLM-454), projected from World.HomeBakes at publish. Perception's
	// buildBakeChoice reads it so a co-resident at a home where the bread is already
	// going can JOIN the batch (no flour of its own) rather than start a second. nil
	// when no bake is running.
	HomeBakesActive map[StructureID]bool

	// HomeBakeInitiators names who STARTED each live home bake, keyed like
	// HomeBakesActive (LLM-983). Only the initiator carries the flour and the
	// yield: when she walks off the batch ends (concludeAbandonedBake), while a
	// joiner's departure costs it nothing. Perception reads this so the "stay
	// with the bread" scene tells each baker the truth about her own leaving.
	// nil when no bake is running.
	HomeBakeInitiators map[StructureID]ActorID

	// RestockReorderPct mirrors WorldSettings.RestockReorderPct — the reorder
	// threshold (whole percent of cap) for buy-side restock. Carried so the
	// "## Restocking" perception section can gate on the same boundary the
	// restock producer warrants on, pure over the snapshot rather than racing
	// on w.Settings. Plain int, copied at publish. 0 = restock disabled.
	RestockReorderPct int

	// PricingAssist mirrors pricing_engine_assist resolved (LLM-1379): only
	// "live" lets the market prices (Environment.MarketPrices) into a prompt.
	// With off or shadow — and on a hand-built test snapshot, where it is empty —
	// every prompt reads as it did before market prices existed.
	PricingAssist PricingAssist

	// Stall wear thresholds (LLM-118) mirror the WorldSettings knobs, carried so
	// perception can gate the owner repair cue, the co-present "battered stall"
	// line, and the degraded-sales steer on the SAME boundaries the engine
	// enforces — pure over the snapshot rather than racing on w.Settings. The
	// engine-only knob StallWearPerCoin is not carried; perception never reads
	// it. StallDegradedProducePct (LLM-446)
	// is carried so the degraded cues describe the state the engine actually
	// applies — slowed production at a positive pct, the legacy full block at 0.
	StallWearRepairThreshold  int
	StallWearDegradeThreshold int
	StallNailsPerRepair       int
	StallBoardsPerRepair      int
	// OmenWardWantDays mirrors the WorldSettings knob (LLM-897) so the ward
	// cue reads the same window the setting holds; perception resolves it
	// through OmenWardWantWindow (0 or less → the default).
	OmenWardWantDays int
	// EquipmentServiceDueThreshold is the LLM-648 due level for the wright's
	// equipment service; 0 = the mechanism is off (nothing is ever due).
	EquipmentServiceDueThreshold int
	// The lengths of the wright's two jobs (WrightJobDuration), so his rounds
	// can tell which would run past a job he has promised (LLM-1522).
	EquipmentServiceDurationSeconds int
	StallRepairDurationSeconds      int
	StallDegradedProducePct         int

	// Hearth knobs (LLM-412) mirror the WorldSettings values so the hearth
	// cue, the stoke-tool gate, and the cold relief steer classify a fire
	// ("low", "out", wood per stoke) on the SAME boundaries the engine
	// enforces — pure over the snapshot, using PublishedAt as the clock. A
	// directly-constructed test snapshot that omits HearthLowMinutes treats
	// only an OUT fire as needing stoking (HearthNeedsStoking's non-positive
	// lowMinutes rule).
	HearthLowMinutes  int
	StokeWoodPerStoke int

	// TownHearth is the hearth that the town keeps in and its constable feeds, "" for none
	// (town_wood.go, LLM-1580). What wood it has is Environment.TownWood.
	TownHearth VillageObjectID

	// HomeWood is what the wood of the homes goes by now (home_wood.go, LLM-1581). The zero
	// value, also on a hand-built snapshot, is "off": every home has its fire.
	HomeWood HomeWoodRules

	// GarmentThreadbareFractionX100 mirrors the WorldSettings knob (LLM-422) so the
	// cold self-line grades a warms garment's wear (ResolveWarmGarmentTier) on the
	// SAME threadbare boundary the cold sweep enforces, pure over the snapshot. A
	// directly-constructed test snapshot that omits it (0) treats no garment as
	// threadbare (garmentUnitThreadbare's non-positive fraction rule), so an unworn
	// world reads every warms garment as sound.
	GarmentThreadbareFractionX100 int

	// ColdFrostPerMinuteX100 mirrors the WorldSettings knob (LLM-1361) so
	// the cold self-line asks FrostAbroad and FrostBiteX100 with the same setting
	// the cold sweep does. 0 (also on a hand-built snapshot) is no frost.
	ColdFrostPerMinuteX100 int

	// ColdHomePerMinuteX100 is the same for a home whose fire is out (LLM-1581).
	ColdHomePerMinuteX100 int

	// ColdStormIndoorsPerMinuteX100 and ColdNightMultiplierX100 mirror the
	// WorldSettings knobs so the cold self-line asks StormRateX100 with the same
	// values the cold sweep does: it says the cold still creeps in under a roof with
	// no fire only while the sweep raises it there.
	ColdStormIndoorsPerMinuteX100 int
	ColdNightMultiplierX100       int

	// ColdProduceSapPct mirrors the WorldSettings knob so the cold self-line tells
	// a producer the work goes slower only while the produce tick slows it. 0 (also
	// on a hand-built snapshot) is no sap, as it is for the tick.
	ColdProduceSapPct int

	// Appearances is each actor's clothes as last announced to clients (LLM-1067,
	// AnnounceAppearances): what a client loading now is given, so the next change
	// announced finds every client with the same. Replaced whole, never written.
	Appearances map[ActorID]Appearance

	// FarmUpkeepFloor / FarmUpkeepCoinsPerShovel mirror the WorldSettings knobs
	// (LLM-215) so the owner upkeep cue derives the shovel obligation
	// (FarmUpkeepObligation) on the SAME values assessFarmUpkeep enforces, pure over
	// the snapshot rather than racing on w.Settings. A non-positive
	// FarmUpkeepCoinsPerShovel disables the feature (obligation 0), so a
	// directly-constructed test snapshot that omits these gets no farm-upkeep cue.
	FarmUpkeepFloor          int
	FarmUpkeepCoinsPerShovel int

	// EstateRateFloor mirrors WorldSettings.EstateRateFloor (LLM-665) so the
	// constable's rate line names the SAME floor collectEstateRateAtStop assesses
	// against — the figure under which a keeper owes nothing today — pure over the
	// snapshot rather than racing on w.Settings.
	EstateRateFloor int

	// LaborProduceBoostPct mirrors WorldSettings.LaborProduceBoostPct (LLM-224)
	// so the hire cues can say how much sooner a hand would finish the work in
	// hand (LLM-1099) with the SAME percentage produceRateScalePct applies. 0 is
	// the setting's own off-switch: a hand then speeds nothing.
	LaborProduceBoostPct int

	// SpeedInputsByWorkload mirrors the WorldSettings field (LLM-1673), so a prompt says
	// of a speed input what StartProductionCycle does with it.
	SpeedInputsByWorkload bool

	// The coin band's per-villager settings (LLM-1595), mirrored so the operator's
	// coin_supply can show the same limits the spawn valve uses, pure over the
	// snapshot.
	VisitorCoinBandLowPerVillager  int
	VisitorCoinBandHighPerVillager int

	// The magistrates (LLM-695). CourtDocket is every pending case with the
	// sitting it will be heard at; CourtFiledToday counts each filer's cases this
	// game-day; the limit and sitting time mirror WorldSettings — so the
	// constable's section and the tool gate read the same numbers FileCourtCase
	// enforces.
	CourtDocket []CourtDocketEntry
	// CourtRecentRulings are the rulings inside CourtRulingNoticeDays, for
	// the standing line each party and the filer see.
	CourtRecentRulings  []CourtRecentRuling
	CourtFiledToday     map[ActorID]int
	CourtDailyCaseLimit int
	CourtSittingTime    string
	// CourtLive: the Magistrate comes to the Meeting House (LLM-1321, courtLive).
	// CourtReadsMinute is then the minute of the village day at which the docket
	// closes: a matter brought later is for the next court.
	CourtLive        bool
	CourtReadsMinute int
	// CourtFloor: after his ruling he hears what anybody would bring him (LLM-1329).
	CourtFloor bool

	// OwnNotesEnabled / OwnNotesMinScorePct mirror the WorldSettings of the same
	// names (LLM-1374). The tick harness reads them off-world.
	OwnNotesEnabled     bool
	OwnNotesMinScorePct int

	// Public-works terms (LLM-654) mirrored from WorldSettings so the bounty cue
	// states the SAME bounty and reserve StartRepair's public-works branch gates
	// on. Zero on a directly-built test snapshot = no bounty on offer.
	PublicWorksBounty        int
	PublicWorksChestReserve  int
	PublicWorksRepairSeconds int
	// The business repair's terms (LLM-675); read through PublicWorksTerms.
	PublicWorksBusinessBounty        int
	PublicWorksBusinessRepairSeconds int
	// The road clearing's terms (LLM-677); read through PublicWorksTerms.
	PublicWorksRoadBounty        int
	PublicWorksRoadRepairSeconds int
	// The minor works' bounty (LLM-690), for the hover read (LLM-698).
	PublicWorksMinorBounty int

	// MerchantCoinFloor mirrors WorldSettings.MerchantCoinFloor RAW (LLM-294) — the
	// working-capital floor below which a stock-rich keeper is steered to conserve
	// coin. No effective-value fallback (unlike SeekWorkCoinCeiling): the perception
	// gate reads it as "MerchantCoinFloor > 0 && coins < MerchantCoinFloor", so a 0
	// here — including a directly-constructed test snapshot that omits it — means the
	// feature is off. Pure over the snapshot rather than racing on w.Settings.
	MerchantCoinFloor int

	// DefaultOutdoorSceneRadius mirrors WorldSettings.DefaultOutdoorSceneRadius —
	// the "what is around me" tile radius the move_to name-resolver and scene
	// bound use. Carried so perception can bound a proximity scan to the SAME
	// radius without racing on w.Settings (LLM-79: the satiation free-source cue
	// surfaces remembered sources at any distance UNION sources within this
	// radius). Plain int, copied at publish; <= 0 means use DefaultOutdoorSceneRadiusValue.
	DefaultOutdoorSceneRadius int

	// Assets aliases World.Assets (reference data, never changed in place) so the
	// perception gather cue can resolve a loiter pin via the SAME asset-aware
	// computeLoiterTile the gather command uses (ResolveGatherSource) — keeping cue
	// and command in exact lockstep on which bush is harvested (LLM-93). The map is
	// aliased, not deep-copied, like RestockPolicy: an admin's edit puts a new map with
	// a new asset into the world (editAsset), and this snapshot keeps the old ones.
	Assets map[AssetID]*Asset

	// ZoomMinAdmin / ZoomMinRegular mirror WorldSettings.ZoomMin* — the
	// client-side camera zoom floors (admin vs regular user). Carried on the
	// snapshot because the public GET /api/village/world read (handleWorld) is
	// lock-free off the snapshot and every client reads its zoom floor from
	// there; a settings write mutates w.Settings on the world
	// goroutine, so a republish surfaces a saved change. Floats, copied at
	// publish. (The rest of the admin-tunable config — timezone, rotation time,
	// agent-ticks — is NOT mirrored here: the admin-only settings
	// read (admin_settings.go) runs through the command channel and reads live w.Settings directly.)
	ZoomMinAdmin   float64
	ZoomMinRegular float64

	// NightColor mirrors WorldSettings.NightColor for the same reason: the
	// public /world read is lock-free off the snapshot (LLM-842).
	NightColor string

	// TestGames mirrors WorldSettings.TestGames for the lock-free pc/me read (LLM-1699).
	TestGames string

	// WatchHuts is who is up in each watch hut (LLM-1623), nil when nobody is in any.
	WatchHuts map[VillageObjectID]ActorID

	// SnowTier is the tier the snow cover shows at publish (snow.go, LLM-850),
	// resolved here because the thresholds are settings the lock-free /world
	// read cannot reach.
	SnowTier SnowTier

	// Music is who is playing the fiddle, and where (fiddle.go, LLM-1205).
	Music Music

	// PCAwaitReplyWindow / NPCAwaitReplyWindow are the resolved conversation
	// turn-state liveness windows (ZBBS-WORK-370), copied from WorldSettings at
	// publish with the Default*AwaitReplyWindow fallback already applied (via
	// World.awaitReplyWindow). Perception build uses them — with PublishedAt as
	// the clock — to decide whether an awaiting-reply edge is still live when
	// rendering the turn-line, so the perception nudge and the sim.Speak backstop
	// apply the same expiry. Keyed on the ADDRESSEE's kind: an edge addressed at a
	// PC uses PCAwaitReplyWindow, at an NPC uses NPCAwaitReplyWindow.
	PCAwaitReplyWindow  time.Duration
	NPCAwaitReplyWindow time.Duration

	// ItemKinds is an ALIASED reference to World.ItemKinds — the item→satisfies
	// reference catalog loaded once at startup (LoadWorld) and never mutated
	// afterward (ItemKindDef is documented read-only). Unlike the mutable
	// aggregates above it is NOT cloned at publish: the map and its *ItemKindDef
	// values are immutable, so sharing the reference is race-free and avoids
	// re-cloning the whole catalog on every command's republish. Perception —
	// pure over the snapshot — reads it to answer "what does this item ease, and
	// by how much?" for the recovery-options consumable arm and the seller-side
	// satiation cues. nil only before the first LoadWorld (hand-built test
	// snapshots that don't exercise item perception leave it nil).
	ItemKinds map[ItemKind]*ItemKindDef

	// Recipes is an ALIASED reference to World.Recipes — the item_recipe catalog
	// (how each item is produced, at what rate, with what inputs). Same posture as
	// ItemKinds: reference state loaded once at startup, hot-reload swaps the whole
	// map (never mutated in place), so sharing the reference is race-free and not
	// cloned at publish. Perception reads it to answer "what does making this good
	// consume, and how long will my inputs last?" for the producer-input runway cue
	// (perception/production_inputs.go). nil only before the first LoadWorld.
	Recipes map[ItemKind]*ItemRecipe

	// RecipeUses is an ALIASED reference to World.recipeUses — the reverse of
	// Recipes (input item -> the items it helps produce), memoized on the World
	// and refreshed whenever the catalog changes. Perception reads it to annotate
	// an inedible carried/for-sale ingredient with its purpose ("used to produce
	// stew") so a hungry model doesn't try to eat it (LLM-166). Same aliased,
	// not-cloned posture as Recipes.
	RecipeUses map[ItemKind][]ItemKind

	// Sprites is an ALIASED reference to World.Sprites — the character-sprite
	// catalog. HTTP readers (/agents, /sprites, pc/me) resolve sprites through
	// it rather than World.Sprites, because a live write (a player saving an
	// outfit, LLM-691) installs a sprite by swapping in a new map
	// (InstallSprite), never by writing the published one. nil only before the
	// first LoadWorld.
	Sprites map[SpriteID]*Sprite

	// Terrain is an ALIASED reference to World.Terrain, for GET /terrain. A save in
	// the editor puts new land in its place (SetTerrain) and never writes to this one.
	// nil when the village has no land.
	Terrain *Terrain

	// Looks and Texts are ALIASED references to World.Looks and World.Texts (LLM-1563):
	// CanLook asks them which objects a player can look at closely. A change swaps the
	// World's map and never writes to these. No read sends the words from here: they
	// go to a player only through LookAt.
	Looks map[VillageObjectID]ObjectLook
	Texts map[TextKey]string
}

// VillageMonthDay is the village's calendar month and day at publish, with the
// operator month override applied (LLM-889); the snapshot form of the World's
// VillageMonthDay. Zero month on a snapshot with no LocalDateUTC.
func (s *Snapshot) VillageMonthDay() (time.Month, int) {
	if s.LocalDateUTC.IsZero() {
		return 0, 0
	}
	return OverrideVillageMonth(s.LocalDateUTC.Month(), s.LocalDateUTC.Day(), s.VillageMonthOverride)
}

// WithActor returns a shallow copy of the snapshot with one actor's entry
// overridden. The Actors map is rebuilt (its values are pointers, so the copy
// is cheap) so the override never mutates the shared published snapshot —
// preserving the lock-free read contract. Every other field (other actors,
// ledger, objects, settings, catalogs) is shared by reference: it is immutable
// for the snapshot's lifetime.
//
// The tick harness uses this to re-perceive an actor's own-state sections
// mid-tick from a post-commit ActorSnapshot (LLM-88) without forcing a fresh
// world snapshot: only the subject's entry changes, so every perception section
// derived from other actors / world state re-renders byte-identical, and only
// the self-state (## You, eat/drink/buy affordances, since-you-got-here diff)
// moves.
func (s *Snapshot) WithActor(id ActorID, a *ActorSnapshot) *Snapshot {
	cp := *s
	cp.Actors = make(map[ActorID]*ActorSnapshot, len(s.Actors))
	for k, v := range s.Actors {
		cp.Actors[k] = v
	}
	cp.Actors[id] = a
	return &cp
}

// WithoutOrders returns a shallow copy of the snapshot with the given orders
// removed, leaving the shared published snapshot untouched (same contract as
// WithActor). The tick harness uses it beside WithActor when re-perceiving after
// a deliver_order (LLM-887): the order is Delivered in World.Orders by then, but
// the turn-start snapshot still holds it as Ready, so without this the seller's
// re-rendered order book shows the handed-over order as still owed — and, with
// the goods now out of the pack, as "you've yet to make it". An empty set
// returns s itself.
func (s *Snapshot) WithoutOrders(ids map[OrderID]struct{}) *Snapshot {
	if len(ids) == 0 {
		return s
	}
	cp := *s
	cp.Orders = make(map[OrderID]*Order, len(s.Orders))
	for k, v := range s.Orders {
		if _, gone := ids[k]; !gone {
			cp.Orders[k] = v
		}
	}
	return &cp
}
