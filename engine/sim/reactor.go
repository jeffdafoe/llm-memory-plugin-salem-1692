package sim

import (
	mathrand "math/rand/v2"
	"sort"
	"time"
)

// Reactor primitive — warrant-driven evaluator (Phase 2 PR 2).
//
// Replaces v1's heap-based reactor_scheduler.go (269 LOC) with a state-as-
// queue design: Actor.WarrantedSince is the source of truth, the evaluator
// scans warranted actors on a coalesced cadence and emits ReactorTickDue
// events for those whose jitter window has elapsed.
//
// Why warrant-driven over heap-driven: v1's heap is a parallel queue that
// can desync from the actor's actual state — every pop must re-check the
// warrant, at which point the heap is just an optimization over scanning.
// At village scale (50-100 actors) the scan is microseconds inside the
// world goroutine. No merge logic, no index map, no heap.Fix; the warrant
// IS the queue.
//
// Critical invariants:
//
//   - Warrants are consumed at EMIT time, NOT at LLM completion. The LLM
//     call takes seconds; events arriving during that window stamp fresh
//     warrants that fire after the current tick completes. Clearing on
//     completion would lose any signal that arrived mid-call (stampWarrant
//     no-ops on already-warranted actors). See WarrantMeta.
//
//   - TickAttemptID is a generation, not just a bool. A timed-out attempt
//     completing late must not clear a newer attempt's in-flight flag.
//
//   - Warrants are ephemeral. LoadWorld wipes Warrants / WarrantedSince /
//     WarrantDueAt / TickInFlight / TickAttemptID. Cascade origins re-
//     engage actors via fresh events post-restart. No interface-typed
//     fields cross the checkpoint serialization boundary.

// WarrantKind discriminates the reason an actor's tick was warranted.
// Typed string so log output and tests stay readable. Open set — adding a
// new kind is a one-line append; consumers SHOULD include a default branch
// so unknown kinds don't break them.
type WarrantKind string

const (
	WarrantKindUnknown          WarrantKind = ""
	WarrantKindPCSpoke          WarrantKind = "pc_spoke"
	WarrantKindNPCSpoke         WarrantKind = "npc_spoke"
	WarrantKindHuddleJoined     WarrantKind = "huddle_joined"      // the joiner
	WarrantKindHuddlePeerJoined WarrantKind = "huddle_peer_joined" // prior members
	WarrantKindHuddleLeft       WarrantKind = "huddle_left"        // the leaver
	WarrantKindHuddlePeerLeft   WarrantKind = "huddle_peer_left"   // remaining members
	// WarrantKindHuddlePeerRetired is the sleep-classified variant of
	// HuddlePeerLeft: the peer didn't just step away, it went to bed (LLM-447).
	// The distinction is load-bearing, not cosmetic — "Silence has turned in for
	// the night" is what legitimizes the rest of the household following her,
	// where a generic "stepped away" invites waiting for her to come back.
	WarrantKindHuddlePeerRetired  WarrantKind = "huddle_peer_retired"
	WarrantKindHuddleConcluded    WarrantKind = "huddle_concluded" // evicted members
	WarrantKindArrived            WarrantKind = "arrived"
	WarrantKindNeedThreshold      WarrantKind = "need_threshold"
	WarrantKindShiftDuty          WarrantKind = "shift_duty"
	WarrantKindRestock            WarrantKind = "restock"
	WarrantKindIdleBackstop       WarrantKind = "idle_backstop"
	WarrantKindPaid               WarrantKind = "paid"
	WarrantKindSceneQuoteTargeted WarrantKind = "scene_quote_targeted"
	WarrantKindPayOffer           WarrantKind = "pay_offer"
	WarrantKindPayResolved        WarrantKind = "pay_resolved"
	WarrantKindDwellTickApplied   WarrantKind = "dwell_tick_applied"
	WarrantKindDwellEnded         WarrantKind = "dwell_ended"
	WarrantKindSourceActivityDone WarrantKind = "source_activity_done" // a timed eat/drink/harvest finished — completion beat (LLM-69)
	WarrantKindAdmin              WarrantKind = "admin"                // operator forced a bare tick
	WarrantKindImpulse            WarrantKind = "impulse"              // operator-injected in-world felt impulse (umbilical directive nudge)
	WarrantKindSeekWork           WarrantKind = "seek_work"            // engine-authored felt impulse: a broke worker should go earn (LLM-141)
	WarrantKindStranded           WarrantKind = "stranded"             // anomalous-position backstop: standing in the open at no anchor (ZBBS-HOME-450)
	WarrantKindConstableRounds    WarrantKind = "constable_rounds"     // a beat carrier is standing still with a round still owed — wake him to get on with it (LLM-549)
	WarrantKindServeHandover      WarrantKind = "serve_handover"       // a buyer instantly took the seller's posted quote — wake the seller to hand over with a word (ZBBS-WORK-423)
	WarrantKindProductionChoice   WarrantKind = "production_choice"    // producer idle at its post with nothing in the works — wake it to decide whether to make more (LLM-116, all producers since LLM-319)
	WarrantKindProductionDone     WarrantKind = "production_done"      // a production cycle landed its batch — completion beat + the wake to decide about the next one (LLM-319)
	WarrantKindStallRepair        WarrantKind = "stall_repair"         // an owned business crossed the wear repair threshold — wake the owner to mend it (LLM-118, LLM-247)
	WarrantKindStallRepairHired   WarrantKind = "stall_repair_hired"   // a hired worker just started on-post at their employer's already-worn business — wake them to mend it, piercing the laboring shelve-gate (LLM-271)
	WarrantKindLaborOffer         WarrantKind = "labor_offer"          // a worker solicited the employer for service-for-pay — wake the employer to accept_work / decline_work (LLM-187)
	WarrantKindFarmUpkeep         WarrantKind = "farm_upkeep"          // a farm owner owes upkeep shovels (coins above the floor) — wake them to buy from the smith (LLM-215)
	WarrantKindReturnToPost       WarrantKind = "return_to_post"       // engine-authored felt impulse: a laboring worker has wandered off the post — wake them to head back (LLM-268)
	WarrantKindTendNeed           WarrantKind = "tend_need"            // engine-authored felt impulse: a workless idle worker has grown hungry/thirsty and can resolve it now — go eat/drink instead of hunting odd jobs (LLM-276)
	WarrantKindAtEase             WarrantKind = "at_ease"              // engine-authored felt impulse: a comfortable (coin-rich) workless idle worker has nothing pressing — take its ease, a plain idle villager (LLM-352, the LLM-194 "later lever")
	WarrantKindEnRouteCheck       WarrantKind = "enroute_check"        // a workless worker with a job not yet begun stands still away from the workplace — a routine check-in; the en-route self-state line carries the content (LLM-1407)
	WarrantKindVisitorRounds      WarrantKind = "visitor_rounds"       // engine-paced beat for a stationary traveler on his rounds — wake him to choose his next stop (move_to) off the rendered situation; the engine no longer picks his destination (LLM-379)
	WarrantKindGuestPace          WarrantKind = "guest_pace"           // the same beat for a guest from another village (guest_visit.go)
	WarrantKindTravelThought      WarrantKind = "travel_thought"       // once on a day on which he could go to another village (travel.go)
	WarrantKindHearthLow          WarrantKind = "hearth_low"           // a storm is running and the owner's hearth fire is out/low — wake them to stoke it (LLM-412)
	WarrantKindHearthStokeHired   WarrantKind = "hearth_stoke_hired"   // a hired worker started on-post during a storm at an employer whose hearth wants stoking — wake them, piercing the laboring shelve-gate (LLM-412)
	WarrantKindUnfinishedIntent   WarrantKind = "unfinished_intent"    // the actor's own batch queued a commit call AFTER a terminal one — the harness dropped it, so re-tick promptly to let the actor finish what it meant to do (LLM-414)
	WarrantKindLaborSettled       WarrantKind = "labor_settled"        // a finished job's wage transferred at the completion sweep — both parties perceive the payment as squared (LLM-498)
	WarrantKindCarterBought       WarrantKind = "carter_bought"        // a carter's mechanical buy leg took goods off the holder's shelf for coin — the holder perceives the sale as done (LLM-681)
	WarrantKindCourtRuled         WarrantKind = "court_ruled"          // the magistrates ruled on a matter the recipient is party to or brought — the matter reads as closed (LLM-695)
	WarrantKindCourtCall          WarrantKind = "court_call"           // the village is called to court: a summons, an invitation, or word that it is over (LLM-1322)
	WarrantKindCourtQuestion      WarrantKind = "court_question"       // the Magistrate calls on the villager, or asks the room and it is their turn (LLM-1328)
	WarrantKindChangeNotice       WarrantKind = "change_notice"        // the actor's notice inbox holds a change made outside its turn — asks for a turn; the content renders from the inbox, not the warrant (LLM-1012)
)

// WarrantReason is the marker interface for kind-specific warrant payloads.
// Each concrete reason carries its own data and reports its Kind so the
// kind discriminator and payload can't drift apart (no separate Kind field
// on WarrantMeta — single source of truth).
//
// The marker is unexported on purpose — external packages cannot satisfy
// it, so the set of warrant reasons is closed at the sim package boundary.
//
// PR 2 ships two concrete reasons:
//   - BasicWarrantReason for kinds without extra payload (most current callers).
//   - PCSpeechWarrantReason / NPCSpeechWarrantReason for speech-triggered
//     warrants — the speak handler subsystem (Phase 3 PR A) emits the Spoke
//     event whose subscriber mints these.
//
// Future reasons (ArrivalWarrantReason, ProductionWarrantReason, etc.) land
// in the PRs that introduce their producer subsystems.
//
// DedupDiscriminator returns the uint64 used alongside Kind in
// WarrantSourceKey for tryStampWarrant's three dedup paths. Each Reason
// returns its inherent identity field (SpeechID / PaidID / AttemptID /
// QuoteID / LedgerID — all uint64-typed engine mints). Reasons without
// an inherent identity (BasicWarrantReason for lifecycle stamps) return
// 0 — the "not event-sourced" sentinel that bypasses dedup, since
// (Kind, 0) would collapse unrelated warrants. The per-Reason
// discriminator scheme (vs the original meta.SourceEventID scheme)
// supports restart-stable dedup for aggregate-keyed reasons like
// PayOfferWarrantReason (PR S4), where the source event is gone after
// LoadWorld but the aggregate ID survives in world state.
type WarrantReason interface {
	isWarrantReason()
	Kind() WarrantKind
	DedupDiscriminator() uint64
}

// BasicWarrantReason is the catch-all reason for warrant kinds that don't
// carry kind-specific data beyond what WarrantMeta already has
// (TriggerActorID, Force). Most current huddle-event warrants use this.
type BasicWarrantReason struct {
	K WarrantKind
}

func (BasicWarrantReason) isWarrantReason()           {}
func (r BasicWarrantReason) Kind() WarrantKind        { return r.K }
func (BasicWarrantReason) DedupDiscriminator() uint64 { return 0 }

// HuddlePartReason carries the actor's OWN huddle lifecycle stamps that name
// the other participants (LLM-438): the join (WarrantKindHuddleJoined,
// PeerIDs = the members already there when the actor arrived) and the
// departure (WarrantKindHuddleLeft, PeerIDs = the members left behind). A bare
// "You left the conversation." is noise; with the peers named it becomes
// episodic continuity ("I just walked away from those two") — the scene detail
// that argues against an instant re-greet (cf. LLM-176, LLM-196). The IDs
// resolve through the acquaintance-gated warrant actor-name map at render
// time, so a peer's real name only shows to an actor that has actually
// interacted with them. Discriminator 0 — lifecycle stamp, not event-sourced,
// same dedup-bypass posture as BasicWarrantReason.
type HuddlePartReason struct {
	K       WarrantKind
	PeerIDs []ActorID
}

func (HuddlePartReason) isWarrantReason()           {}
func (r HuddlePartReason) Kind() WarrantKind        { return r.K }
func (HuddlePartReason) DedupDiscriminator() uint64 { return 0 }

// PCSpeechWarrantReason captures speech by a PC (player character) that
// warranted the listening NPC's tick. NPC-spoken warrants use the parallel
// NPCSpeechWarrantReason. The two are split rather than unified-with-a-
// kind-field for the same reason events.go has separate ActorMoved /
// ActorArrived / ActorMet types instead of one generic Event{Kind}: it
// matches the type-per-kind discriminated-union pattern used elsewhere,
// makes the kind a compile-time guarantee rather than a runtime check, and
// lets PC- vs NPC-specific fields diverge cleanly if future PRs need them.
//
// SpeechID aliases the source event's EventID — the speak handler emits a
// Spoke event whose EventID is the canonical identifier; the speech
// reactor subscriber copies that EventID into both SpeechID (on the
// warrant payload) and SourceEventID (on the warrant meta). One number
// flows through event, payload, and dedup key, so logs and replay tooling
// trace a single cascade by one ID.
//
// Excerpt is the FULL speech text (1000-char-capped, control-char-rejected
// upstream by the speak tool) — LLM-396. It was previously truncated to
// MaxSalientFactTextLen runes to bound per-tick prompt cost, but the cut was
// unmarked and landed mid-word, so listeners perceived a dangling sentence and
// kept asking the speaker to finish it — an endless huddle. Prompt cost is now
// bounded in the renderer instead (RenderConfig.MaxBytesPerWarrant), which marks
// what it elides.
type PCSpeechWarrantReason struct {
	SpeechID SpeechID
	Speaker  ActorID
	Excerpt  string
}

func (PCSpeechWarrantReason) isWarrantReason()             {}
func (PCSpeechWarrantReason) Kind() WarrantKind            { return WarrantKindPCSpoke }
func (r PCSpeechWarrantReason) DedupDiscriminator() uint64 { return uint64(r.SpeechID) }

// NPCSpeechWarrantReason captures speech by an NPC that warranted the
// listening peer NPC's tick. Parallel to PCSpeechWarrantReason; see that
// type's doc for the SpeechID / Excerpt invariants.
//
// Addressed: the line was said to this listener, and not to somebody else or to
// everybody (Spoke.AddressedID). It decides which line they wait for (speech_pace.go).
type NPCSpeechWarrantReason struct {
	SpeechID  SpeechID
	Speaker   ActorID
	Excerpt   string
	Addressed bool
}

func (NPCSpeechWarrantReason) isWarrantReason()             {}
func (NPCSpeechWarrantReason) Kind() WarrantKind            { return WarrantKindNPCSpoke }
func (r NPCSpeechWarrantReason) DedupDiscriminator() uint64 { return uint64(r.SpeechID) }

// SpeechID is a stable identifier for a single speech utterance. The
// speech reactor subscriber copies the source Spoke event's EventID into
// the SpeechID — same one-ID-flows-through-everything pattern as
// PaidID / QuoteID / LedgerID. v1 used a UUID-string shape; v2 normalizes
// to the engine's uint64 event sequence for LLM readback reliability.
type SpeechID uint64

// PaidWarrantReason captures a pay transaction that warranted the seller's
// tick. Phase 3 PR B — pure coin transfer slice. The pay handler emits a
// Paid event whose subscriber mints this reason on the seller; the seller's
// next reactor tick can then speak thanks, walk over, or otherwise respond.
//
// PaidID aliases the source Paid event's EventID — same one-ID-flows-
// through-everything pattern as SpeechID. The pay reactor subscriber copies
// EventID into both PaidID (on the warrant payload) and SourceEventID /
// RootEventID (on the warrant meta), giving free dedup via the (Kind,
// SourceEventID) source key.
//
// Buyer is the actor whose pay tool call triggered this warrant — surfaces
// to the seller's perception prompt as the source of the payment.
//
// Amount is the coin total transferred (always > 0 — the handler decode
// rejects zero/negative).
//
// ForText is the buyer's flavor text, carried WHOLE off the Paid event
// (LLM-400) — it is already bounded at 200 runes by every tool that can
// produce it, and the renderer marks any elision it has to make. It is never
// pre-truncated here: a bare mid-word prefix reads to the seller as a
// complete payment reason that happens to stop mid-clause.
//
// No PC/NPC split for now — pay warrants only fire on NPC sellers (PCs
// don't deliberate). When a PC-as-recipient flow lands, split type-per-kind
// the same way speech split into PCSpeechWarrantReason / NPCSpeechWarrantReason.
type PaidWarrantReason struct {
	PaidID  EventID
	Buyer   ActorID
	Amount  int
	ForText string
	// Payment is what was handed over, in words, for a payment on an unpaid wage
	// (LLM-1536), which can be in goods. "" for coins alone, which Amount gives.
	Payment string
}

func (PaidWarrantReason) isWarrantReason()             {}
func (PaidWarrantReason) Kind() WarrantKind            { return WarrantKindPaid }
func (r PaidWarrantReason) DedupDiscriminator() uint64 { return uint64(r.PaidID) }

// SceneQuoteTargetedWarrantReason captures a vendor-posted scene quote
// directly addressed to this actor. Phase 3 PR S3 — the quote handler
// emits a SceneQuoteCreated event whose subscriber mints this reason on
// the TargetBuyer when TargetBuyer is an NPC. PCs receive targeted
// quotes via Snapshot.Quotes + per-scene QuoteIDs index in the client's
// perception (PCs don't deliberate, so a warrant on a PC would be inert).
//
// Public quotes (no target buyer) do NOT stamp warrants on anyone —
// they're surfaced at perception build via the pull-based render path,
// not via reactor activation. The asymmetry is deliberate: a public
// quote is a passive ad and stamping warrants on every buyer in scene
// would flood the reactor with low-signal activations.
//
// QuoteID aliases the SceneQuote's ID — same one-ID-flows-through-
// everything pattern as PaidID/SpeechID. The subscriber copies the
// quote's ID into both this payload AND the WarrantMeta's
// SourceEventID (pre-§8 dedup scheme — uses the SceneQuoteCreated
// event's EventID, NOT the QuoteID, as SourceEventID; quote warrants
// are restart-noncritical so they ride the existing
// (Kind, SourceEventID) discriminator pattern rather than the
// restart-stable scheme ledger-substrate-design § 8 designs for
// pay-offer warrants).
//
// Amount/Lines/ConsumeNow/ExpiresAt all travel on the warrant
// payload so the buyer's tick prompt can render the offer terms
// directly off WarrantMeta without a separate World.Quotes lookup
// (the prompt builder runs off the published Snapshot off the world
// goroutine; pulling the live quote at prompt time would race).
type SceneQuoteTargetedWarrantReason struct {
	QuoteID  QuoteID
	SellerID ActorID
	// Lines carries the bundle's item kinds + per-consumer quantities so
	// the buyer's tick prompt renders the offer (single- or multi-line)
	// without a live World.Quotes lookup (LLM-101).
	Lines      []QuoteLine
	Amount     int
	ConsumeNow bool
	// MakeToOrder marks a lot the seller has yet to make (SceneQuote.MakeToOrder),
	// so the line offers to make the goods rather than hand them over.
	MakeToOrder bool
	// ConsumerIDs are the people the quote names (SceneQuote.ConsumerIDs).
	ConsumerIDs []ActorID
	ExpiresAt   time.Time
	// Overheard marks a PUBLIC quote that reached this actor via the
	// huddle fan-out (ZBBS-HOME-431) rather than a target_buyer stamp.
	// The warrant line renders "offers <item>" instead of "offers you
	// <item>" so an overheard ad isn't perceived as a direct address.
	Overheard bool
}

func (SceneQuoteTargetedWarrantReason) isWarrantReason()             {}
func (SceneQuoteTargetedWarrantReason) Kind() WarrantKind            { return WarrantKindSceneQuoteTargeted }
func (r SceneQuoteTargetedWarrantReason) DedupDiscriminator() uint64 { return uint64(r.QuoteID) }

// PayOfferWarrantReason captures a pending pay-with-item offer staked
// against this actor (the seller). Phase 3 PR S4 — the pay-with-item
// handler emits a PayOfferReceived event whose subscriber mints this
// reason on the seller so their next reactor tick perceives the
// offer terms and decides among accept_pay / decline_pay /
// counter_pay.
//
// Restart-stable dedup: DedupDiscriminator returns uint64(LedgerID),
// not the source event ID. LoadWorld walks World.PayLedger and
// re-stamps PayOfferWarrant on every still-pending entry's seller —
// the original PayOfferReceived event is gone post-restart, but the
// aggregate LedgerID survives, which is exactly what the PR S4
// WarrantReason interface migration exists to support. Normal-flow
// stamp also keys on LedgerID, so the two paths dedupe cleanly
// against each other (calling LoadWorld twice on the same checkpoint
// doesn't produce duplicate warrants).
//
// All offer terms travel on the warrant payload (LedgerID + Buyer +
// item terms + ExpiresAt) for dedup and trigger context. Since
// ZBBS-HOME-453 the warrant's job is to WAKE the seller's tick — the
// rendered "## Offers awaiting your decision" section and the
// accept/decline/counter tool gate read the standing
// Payload.PayOffersForMe view instead, scanned from the snapshot's
// PayLedger every tick, so a seller who speaks through the warranted
// tick still sees (and can settle) the offer on later ticks. The same
// struct doubles as that view's projection shape.
//
// Buyer is the actor whose pay_with_item tool call staked the offer.
// Surfaces in the seller's perception prompt as the offerer.
//
// ConsumerIDs is the group-order participant set (empty for a
// sole-buyer offer; buyer is the implicit single consumer in that
// case). Length-capped at handler intake (architecture § 9 caps at 8).
//
// No fast-path / quote_id field on this reason — the fast path skips
// the pending state entirely, so a quote-matched offer never
// produces a PayOfferReceived event or a PayOfferWarrant. Slow-path
// offers may reference a quote_id that failed fast-path gates, but
// at that point the buyer's tool call returns an error rather than
// falling through to pending (architecture § 4 "strict reject — no
// silent fall-through").
//
// No PC variant — PCs don't deliberate via the reactor loop, so a
// PC-as-seller flow uses a different (UI-driven) decision surface.
// PR S4 ships NPC-seller-only; PC-as-seller lands at the cutover-layer
// PC commit path.
type PayOfferWarrantReason struct {
	LedgerID LedgerID
	Buyer    ActorID
	Item     ItemKind
	Qty      int
	// Lines are the goods of an offer for several goods (LLM-1316). Item is then
	// empty. Empty for a one-good offer.
	Lines  []QuoteLine
	Amount int
	// Deposit is the coins the buyer puts down NOW on a partial-payment
	// commission (LLM-357); the balance (Amount - Deposit) settles at
	// deliver_order. Zero for a full-prepay offer. Carried on the warrant so the
	// seller's offer-decision section (renderPayOffers) can show the payment is a
	// deposit — not a full-price sale — without a live ledger lookup.
	Deposit int
	// CartFee is the ox cart's part of Amount when the load is more than the buyer can
	// carry (LLM-1578). Set, like Deposit, on the projection from the ledger that the
	// seller's prompt reads, not on the wake-up warrant.
	CartFee int
	// Service says which service the offer is for; NotAService for goods. A service is
	// not "to keep" (LLM-1431), and the rest of a deposit on the wright's work comes
	// when the work is done, as far as the buyer's purse goes, and not when goods are
	// collected (LLM-1428). Set, like Deposit, on the projection from the ledger that
	// the seller's prompt reads, not on the wake-up warrant.
	Service ServiceKind
	// BookedNight names the first night of a room offered for a later night ("tomorrow
	// night"), so the keeper does not take it for tonight (LLM-1431). "" otherwise. Set
	// where Service is.
	BookedNight string
	// PayItems are the goods the buyer offered to pay WITH (barter leg,
	// ZBBS-HOME-393). Empty for a pure-coin offer. Carried on the warrant
	// so the seller's offer-decision section (renderPayOffers) can show
	// the goods terms the seller is judging, without a live ledger lookup.
	PayItems    []ItemKindQty
	ConsumeNow  bool
	ConsumerIDs []ActorID
	ExpiresAt   time.Time
	// Depth is the offer's counter-chain depth (the source ledger entry's
	// Depth — 0 for a root offer, parent.Depth+1 for an in_response_to
	// response). Carried on the warrant so the seller-side tool gate can
	// drop counter_pay for an offer already at MaxPayCounterChainDepth (the
	// buyer can no longer answer a counter — validateInResponseTo rejects
	// parent.Depth >= cap), without a live ledger lookup at gate time.
	// ZBBS-WORK-320 (pc/pay scar #4 seller-side gating).
	Depth int
	// AlsoSpokenOf names goods the buyer's words spoke of that the offer does not
	// carry (PayLedgerEntry.AlsoSpokenOf, LLM-1371). Set only on the projection from
	// the ledger that the seller's prompt reads: the wake-up warrant is stamped
	// before the buyer speaks.
	AlsoSpokenOf []string
}

func (PayOfferWarrantReason) isWarrantReason()             {}
func (PayOfferWarrantReason) Kind() WarrantKind            { return WarrantKindPayOffer }
func (r PayOfferWarrantReason) DedupDiscriminator() uint64 { return uint64(r.LedgerID) }

// LaborOfferWarrantReason wakes the RESPONDER when a service-for-pay offer is
// minted against them (LLM-187): the employer when a worker solicits, the worker
// when an employer offers work (LLM-346). The labor analog of
// PayOfferWarrantReason — the LaborOfferReceived subscriber
// (handlers/labor_reactor.go) stamps this, and the responder's next reactor tick
// perceives the offer and decides accept_work / decline_work.
//
// Without this the responder is only woken by some OTHER reactor (e.g. the
// initiator speaking again), so an offer made into a lull expires unseen
// at the 3-minute LaborLedgerTTLDefault — the confabulated-hire bug this
// reason exists to close.
//
// The decision section + tool gate read the LIVE pending offer off the
// snapshot (perception.buildLaborOffersForMe over snap.LaborLedger), NOT this
// payload — so the fields here are not consumed by rendering. They snapshot
// the LaborOfferReceived terms for the telemetry/debug trail and parity with
// PayOfferWarrantReason. Both parties and the initiator are carried because the
// stamped actor may be either one. DedupDiscriminator returns uint64(LaborID),
// the stable per-offer key, so a double registration (or a future restart
// re-stamp) dedupes cleanly against the normal-flow stamp.
type LaborOfferWarrantReason struct {
	LaborID     LaborID
	Worker      ActorID
	Employer    ActorID
	InitiatedBy ActorID
	Reward      int
	RewardItems []ItemKindQty
	DurationMin int
	ExpiresAt   time.Time
	// TaskDone is set on the second wake for an offer: the event that ended the timed
	// task which had kept its work from beginning (LLM-1498).
	TaskDone EventID
}

func (LaborOfferWarrantReason) isWarrantReason()  {}
func (LaborOfferWarrantReason) Kind() WarrantKind { return WarrantKindLaborOffer }

// DedupDiscriminator is the offer's id for the first wake. The second one has a key of its
// own: the first was taken up by a turn that could not answer, and a key taken up within
// recentlyConsumedTTL is dropped. The high bit keeps the two number ranges apart.
func (r LaborOfferWarrantReason) DedupDiscriminator() uint64 {
	if r.TaskDone != 0 {
		return 1<<63 | uint64(r.TaskDone)
	}
	return uint64(r.LaborID)
}

// LaborSettledWarrantReason surfaces a PAID labor completion to each party's
// next perception (LLM-498). settleCompletedLabor transfers the reward at the
// completion sweep — mid-shift, with neither party's turn in flight — and the
// salient facts it writes feed the consolidation layer, not the next turn's
// perception, so before this warrant the settle was invisible to both sides:
// the worker would role-play still being owed ("shall I settle up with you?")
// and the employer, whose perception carried ONLY that line, would reasonably
// pay AGAIN (live 2026-07-19, Ellis Farm: a second pay-5 on top of a settled
// 12-coins-and-milk wage). The LaborResolved(Completed) subscriber
// (handlers/labor_settle_reactor.go) stamps this on BOTH parties with the
// narration pre-rendered per side — the ProductionDone posture — so each
// party's next tick reads the wage as already squared.
//
// Counterparty is the OTHER party (the employer on the worker's stamp and
// vice versa) — the render fallback name if the narration is somehow empty.
// DedupDiscriminator is uint64(LaborID): one settle beat per job per actor,
// restart-stable like the LaborOffer twin above.
type LaborSettledWarrantReason struct {
	LaborID       LaborID
	Counterparty  ActorID
	NarrationText string
}

func (LaborSettledWarrantReason) isWarrantReason()             {}
func (LaborSettledWarrantReason) Kind() WarrantKind            { return WarrantKindLaborSettled }
func (r LaborSettledWarrantReason) DedupDiscriminator() uint64 { return uint64(r.LaborID) }

// ChangeNoticeWarrantReason asks for a turn to deliver the actor's pending
// change notices (LLM-1012, change_notice.go). It carries nothing: perception
// renders the inbox on every turn, whatever woke the actor, so the warrant's
// only job is to make a turn happen soon. DedupDiscriminator is 0 (not event
// sourced); requestNoticeTurn keeps it to one per open cycle itself.
type ChangeNoticeWarrantReason struct{}

func (ChangeNoticeWarrantReason) isWarrantReason()           {}
func (ChangeNoticeWarrantReason) Kind() WarrantKind          { return WarrantKindChangeNotice }
func (ChangeNoticeWarrantReason) DedupDiscriminator() uint64 { return 0 }

// PayResolvedWarrantReason captures the buyer-side resolution of a
// pay-with-item offer. Phase 3 PR S4 step 7 — the pay-resolved
// subscriber emits this on the buyer when PayWithItemResolved or
// PayCountered fires, so the buyer's next reactor tick perceives the
// outcome (accept / decline / counter / expire / failed_*) and can
// follow up via speak, in_response_to chain, etc.
//
// Dedup key uses ResolvedEventID (the PayWithItemResolved /
// PayCountered event's ID — same one-ID-flows-through-everything
// pattern as Spoke/Paid/SceneQuoteCreated). Restart-noncritical:
// resolution warrants fire once per terminal transition, and LoadWorld
// wipes ephemeral warrant state. If a buyer was about to address a
// resolution and the world restarted, the resolution itself is
// preserved in PayLedger state — the buyer can re-discover via
// perception render off Snapshot.PayLedger on their next tick rather
// than via a fresh warrant (contrast PayOfferWarrantReason, which
// re-stamps at restart because a missed seller warrant would mean the
// offer sits forgotten).
//
// Seller is the actor who drove the resolution (accept_pay /
// decline_pay / counter_pay caller). Empty for terminal states the
// buyer themselves drove (withdraw_pay — the resolution subscriber
// skips those, see the buyer-driven-skip in
// handlePayResolvedWarrants). Also empty for expired / failed_*
// (aging sweep / AcceptPay revalidation drives those, not a specific
// actor).
//
// Message carries the seller's counter / decline note (already
// rune-truncated at PayLedgerEntry intake). CounterAmount is populated
// only when TerminalState == PayTerminalStateCountered.
//
// No PC variant — PCs don't deliberate via the reactor loop. PC-as-
// buyer resolution surfaces via the client's perception against
// Snapshot.PayLedger, not via warrant.
type PayResolvedWarrantReason struct {
	LedgerID      LedgerID
	Seller        ActorID
	ItemKind      ItemKind
	Qty           int
	Amount        int
	TerminalState PayTerminalState
	Message       string
	CounterAmount int
	// CounterPayItems are the goods the seller demands in a counter
	// (symmetric-barter counter, ZBBS-HOME-393). Populated only when
	// TerminalState == Countered and the seller countered with goods
	// terms. Lets the buyer's perception render the counter's goods
	// without a ledger lookup.
	CounterPayItems []ItemKindQty
	// Lines are the goods of a bundle quote-take (LLM-101) or of the buyer's own
	// offer for several goods (LLM-1316), copied from the event; ItemKind is
	// empty for both, so the line names these instead (LLM-867). Empty for every
	// single-item terminal.
	Lines []QuoteLine
	// IsGift and PayItems are copied from the event. A gift (LLM-138) rides the pay
	// ledger with the roles turned round: this warrant goes to the giver, Seller is
	// the person the gift was for, nothing was bought (ItemKind and Lines are empty,
	// Amount is 0) and the goods given are in PayItems. Without the two the giver
	// read "accepted your offer of 0 for ." (LLM-1412).
	IsGift          bool
	PayItems        []ItemKindQty
	ResolvedEventID EventID
}

func (PayResolvedWarrantReason) isWarrantReason()             {}
func (PayResolvedWarrantReason) Kind() WarrantKind            { return WarrantKindPayResolved }
func (r PayResolvedWarrantReason) DedupDiscriminator() uint64 { return uint64(r.ResolvedEventID) }

// ServeHandoverWarrantReason captures the SELLER side of an instant
// quote-take (ZBBS-WORK-423). When a buyer takes a keeper's posted scene
// quote, runPayWithItemFastPath mints the entry already-accepted and emits
// PayWithItemResolved{Accepted, BuyerTookQuote} — but it never ticks the
// seller (the offer never sat pending, so there's no PayOfferReceived → no
// seller warrant, and pay_with_item emits no Paid event either). The keeper
// therefore stays silent at the most player-facing serving moment, unlike the
// deliver_order path where the seller IS ticked and the tool steers a handover
// speak. This reason wakes the seller's next reactor tick so the model voices
// the handover in character (perception/render.go steers "hand it over with a
// word" — the model speaks, no engine phrase pool).
//
// Stamped only on Accepted && BuyerTookQuote (the fast-path take). A slow-path
// Accepted means the seller ran accept_pay on their own tick and already had
// the floor, so it gets no serve warrant. Co-presence is structural: a
// fast-path take requires buyer + seller share a huddle (fast-path gate 3).
//
// Buyer is the taker (PC or NPC — both run the fast path); surfaces as the
// addressee in the seller's cue. ConsumeNow rides so the cue can say "to eat
// here now" when the buyer is consuming on the spot (the buyer's disposition
// term, ZBBS-WORK-402) versus a plain take-home handover.
//
// Dedup key is uint64(ResolvedEventID), same event as the buyer's
// PayResolvedWarrantReason — but a distinct WarrantKind, so the two stamps off
// the one event don't collide.
type ServeHandoverWarrantReason struct {
	LedgerID LedgerID
	Buyer    ActorID
	ItemKind ItemKind
	Qty      int
	Amount   int
	Deposit  int // the part of Amount paid now, the rest to come later; 0 when it was all paid (LLM-1124)
	// Service says which service was sold; NotAService for goods. The rest of a deposit
	// on the wright's work comes when the work is done (LLM-1428), and a mend or a room
	// for tonight is already the buyer's (LLM-1431).
	Service    ServiceKind
	ConsumeNow bool
	// PaidAhead is set when the take left an open order: the good is still to be
	// made, the work done or the guest checked in, so there was nothing to hand over
	// at the sale (LLM-1183).
	PaidAhead bool
	// Lines are the goods of a bundle quote-take, as on
	// PayResolvedWarrantReason.Lines (LLM-867).
	Lines []QuoteLine
	// ConsumerIDs are the people who got the goods; empty means the buyer (LLM-1520).
	ConsumerIDs     []ActorID
	ResolvedEventID EventID
}

func (ServeHandoverWarrantReason) isWarrantReason()             {}
func (ServeHandoverWarrantReason) Kind() WarrantKind            { return WarrantKindServeHandover }
func (r ServeHandoverWarrantReason) DedupDiscriminator() uint64 { return uint64(r.ResolvedEventID) }

// IdleBackstopWarrantReason captures an engine-injected liveness tick —
// the actor has been quiet for longer than WorldSettings.IdleBackstopThreshold
// (measured against max(lastReactorTickAt, World.LoadedAt)), so the
// idle-backstop sweep (engine/sim/cascade/idle_backstop.go) stamps this
// warrant to give them a chance to act on their own initiative.
//
// Replaces v1's chronicler-attend-to dispatch role: in v1 the chronicler
// LLM decided who to engage; in v2 a cheap periodic sweep stamps idle
// warrants on quiet actors and the actor's own LLM tick decides what (if
// anything) to do.
//
// QuietDuration is the wall-clock duration since the actor's last
// reactor tick at the moment the warrant was stamped, so perception can
// render meaningful context ("you've been quiet for 32 minutes —
// consider what to do next"). Carried as duration not timestamps to
// keep the rendering deterministic across runs.
//
// Not event-sourced: idle backstop has no source event (it fires from
// the absence of activity, not a specific stimulus). WarrantMeta is
// stamped with SourceEventID = 0 and the substrate dedup paths are
// bypassed by design — the cascade slice does cheap pre-filter against
// already-pending actors (open WarrantedSince / TickInFlight) on the
// world goroutine before stamping. DedupDiscriminator returns 0 to
// match the zero-source posture; per-cycle dedup against an open
// IdleBackstop warrant on the same actor still works via the open-
// cycle path because the slice's pre-filter rejects already-warranted
// actors outright.
type IdleBackstopWarrantReason struct {
	QuietDuration time.Duration
}

func (IdleBackstopWarrantReason) isWarrantReason()           {}
func (IdleBackstopWarrantReason) Kind() WarrantKind          { return WarrantKindIdleBackstop }
func (IdleBackstopWarrantReason) DedupDiscriminator() uint64 { return 0 }

// StrandedWarrantReason is the anomalous-position backstop (ZBBS-HOME-450):
// the idle-backstop sweep found the actor standing in the open at no anchor
// — outdoors, off-shift, outside any social window, no walk or route in
// flight, no huddle, not resting — a state no legible activity explains.
// Stranding has no self-healing trigger (the live cases: a restart-killed
// walk, a footprint-parked fossil position), and the plain idle-backstop
// kind is low-info so the noop-skip gate eats it. This kind is HIGH-info by
// classification (not in isLowInfoWarrantKind), so the tick runs and the
// actor perceives standing in the open and re-decides on its own —
// perception-is-legibility, no scripted recovery move.
//
// Zero-sourced like IdleBackstopWarrantReason (fires from a detected state,
// not a stimulus event). Rate-limited by Actor.lastStrandedWarrantAt
// (in-memory; restart-lossy ON PURPOSE — the first post-boot sweep re-fires
// for a still-stranded actor, which doubles as boot recovery).
type StrandedWarrantReason struct{}

func (StrandedWarrantReason) isWarrantReason()           {}
func (StrandedWarrantReason) Kind() WarrantKind          { return WarrantKindStranded }
func (StrandedWarrantReason) DedupDiscriminator() uint64 { return 0 }

// AdminDirectiveWarrantReason carries an operator-authored directive injected
// via the umbilical /nudge route (ZBBS-WORK-329 — the "if you see an NPC stuck,
// prompt it home" capability). It rides the same warrant-reason → perception
// render rail as the autonomous producers (shift-duty, restock): the operator's
// Message surfaces in the forced tick's "## Since your last turn" section, framed
// as an in-world felt impulse rather than an out-of-world meta-instruction (see
// perception.renderImpulseWarrantLine). Kind is WarrantKindImpulse — a distinct,
// in-world-neutral tag so the rendered line reads as a feeling, not the bare
// admin force-tick (WarrantKindAdmin) the message-less nudge still uses.
//
// Message is untrusted operator free text; the renderer sanitizes + caps it.
//
// One-shot: the directive lives only for the single forced tick it is stamped
// on and clears when that warrant cycle completes — it is not a sticky standing
// order. Not event-sourced (the operator's manual invocation is the sole
// trigger), so DedupDiscriminator returns 0, matching the other zero-sourced
// reasons; a second /nudge is a deliberate re-stamp, not an accidental dup.
type AdminDirectiveWarrantReason struct {
	Message string
}

func (AdminDirectiveWarrantReason) isWarrantReason()           {}
func (AdminDirectiveWarrantReason) Kind() WarrantKind          { return WarrantKindImpulse }
func (AdminDirectiveWarrantReason) DedupDiscriminator() uint64 { return 0 }

// UnfinishedIntentWarrantReason re-ticks an actor whose response batch queued
// commit-class tool calls AFTER a terminal one (LLM-414). Terminal-on-success
// ends the tick and the harness drops the rest of the batch — but a dropped
// commit call is the actor's own declared, unfinished intent (the live case:
// speak "I'll send for him" + summon in one batch; the speak ended the tick
// and the summon evaporated for 12.5 minutes). The stamped re-tick arrives on
// normal jitter so the actor finishes what it meant to do within seconds; the
// dropped call's ARGS are deliberately not replayed — the world may have
// moved, so the model re-decides from fresh perception.
//
// Tools carries the dropped commit tool names, comma-joined, for the rendered
// line ("you were about to act — summon"). A single string (not a slice) so
// the reason stays value-only and CloneActor's shallow Warrants copy stays
// correct, matching the other reasons. One-retry-only: the harness never sets
// this on a tick that was itself triggered by an unfinished_intent warrant,
// so a model that habitually over-batches costs one extra tick, not a storm.
//
// Zero-sourced (the trigger is the actor's own turn shape, not a world
// event); DedupDiscriminator 0 like the other condition-driven reasons.
type UnfinishedIntentWarrantReason struct {
	Tools string
}

func (UnfinishedIntentWarrantReason) isWarrantReason()           {}
func (UnfinishedIntentWarrantReason) Kind() WarrantKind          { return WarrantKindUnfinishedIntent }
func (UnfinishedIntentWarrantReason) DedupDiscriminator() uint64 { return 0 }

// SeekWorkWarrantReason wakes a broke, on-shift, idle Worker so it goes and
// earns (LLM-141). Carries no fields — the impulse text is engine-authored and
// fixed (perception.renderWarrantLine). Kind is its OWN WarrantKindSeekWork,
// deliberately NOT WarrantKindImpulse: it renders a felt-impulse line like the
// operator directive, but it must NOT inherit that kind's rester-interrupting
// power (hasOperatorNudgeWarrant) — a "go find work" nudge should wait for a
// clean moment, never cut short a break, a mid-bite source activity, or sleep.
// Not event-sourced, so DedupDiscriminator returns 0; the backstop's own
// WarrantedSince pre-check prevents a second stamp on an open cycle.
type SeekWorkWarrantReason struct{}

func (SeekWorkWarrantReason) isWarrantReason()           {}
func (SeekWorkWarrantReason) Kind() WarrantKind          { return WarrantKindSeekWork }
func (SeekWorkWarrantReason) DedupDiscriminator() uint64 { return 0 }

// VisitorRoundsWarrantReason paces a STATIONARY traveler on his daytime rounds so
// he reconsiders where to take his trade next (LLM-379). The engine no longer picks
// his stops — it renders the situation ("## Your rounds": shops still open + their
// bearings, rounds so far, nightfall pressure) and this beat wakes him to choose with
// move_to. The just-moved case is already covered by the arrival warrant; this only
// fills the gaps when he stands still. Engine-authored felt impulse, no fields, no
// named target — same non-coercive, non-rester-interrupting posture as SeekWork.
// Not event-sourced, so DedupDiscriminator returns 0; the pacing loop's own
// WarrantedSince pre-check prevents a second stamp on an open cycle.
type VisitorRoundsWarrantReason struct{}

func (VisitorRoundsWarrantReason) isWarrantReason()           {}
func (VisitorRoundsWarrantReason) Kind() WarrantKind          { return WarrantKindVisitorRounds }
func (VisitorRoundsWarrantReason) DedupDiscriminator() uint64 { return 0 }

// AtEaseWarrantReason wakes a COMFORTABLE (coin-rich, at/above the seek-work
// ceiling) workless idle Worker so it does the ordinary-villager things — wander,
// visit, consume — instead of freezing in place (LLM-352). It is the "later
// lever" LLM-194 named: 194 stopped a rich worker from hustling but relied on
// eating/drinking to drain its purse back under the ceiling, and that drain is too
// slow — a comfortable idle worker has no driver at all until a need reddens hours
// later, so it went dormant. Stamped by the seek-work backstop IN PLACE OF
// SeekWorkWarrantReason for a comfortable worker (the go-earn nudge would be a lie
// — it doesn't need work). Same no-fields, engine-authored, non-rester-interrupting
// posture as SeekWorkWarrantReason; DedupDiscriminator 0 (not event-sourced).
// Unlike seek-work it is AUDIENCE-GATED (the backstop withholds it under eco, like
// the idle backstop, LLM-313) — cosmetic liveness for a watcher, not economic
// housekeeping.
type AtEaseWarrantReason struct{}

func (AtEaseWarrantReason) isWarrantReason()           {}
func (AtEaseWarrantReason) Kind() WarrantKind          { return WarrantKindAtEase }
func (AtEaseWarrantReason) DedupDiscriminator() uint64 { return 0 }

// EnRouteCheckWarrantReason wakes a workless Worker who holds an en-route job and
// stands still away from the employer's workplace (LLM-1407). Such a worker has no
// shift-duty wake (no workplace of his own), and the seek-work arms skip him while
// he holds a job, so without this nothing periodic woke him before the job lapsed.
// Stamped by the seek-work backstop as its fourth arm, on that sweep's backoff.
//
// It carries no fields and renders no line of its own: it is section-surfaced
// (perception.isSectionSurfacedKind), so the wake reads as a routine check-in and
// the en-route self-state line (renderLaborEnRoute) says where the job stands. Not
// rester-interrupting, like SeekWorkWarrantReason. Not event-sourced, so
// DedupDiscriminator returns 0; the backstop's own WarrantedSince pre-check
// prevents a second stamp on an open cycle.
type EnRouteCheckWarrantReason struct{}

func (EnRouteCheckWarrantReason) isWarrantReason()           {}
func (EnRouteCheckWarrantReason) Kind() WarrantKind          { return WarrantKindEnRouteCheck }
func (EnRouteCheckWarrantReason) DedupDiscriminator() uint64 { return 0 }

// TendNeedWarrantReason wakes a workless, idle Worker whose hunger or thirst has
// climbed into the UPPER part of the felt (sub-red) band AND which it can resolve
// right now — it carries a satisfier, holds coin, or a free public source is
// nearby (the coarse pressingResolvableConsumableNeed gate in
// seek_work_backstop_commands.go). It is stamped by the seek-work backstop IN
// PLACE OF SeekWorkWarrantReason for such a worker (LLM-276): a hungry villager
// with the means to eat should go eat, not hunt for odd jobs. Need names which
// need pressed so perception steers to the right remedy (renderTendNeedLine + the
// need-redirect coda, both of which key off the stamped warrant). Kind is its OWN
// WarrantKindTendNeed — SALIENT like SeekWorkWarrantReason (not in
// isAmbientWarrantKind), paced instead by the seek-work backstop's own exponential
// backoff. Deliberately NOT WarrantKindNeedThreshold: this is the gentle "you've
// grown peckish and can see to it" pull, not the red-tier distress the red-need
// backstop drives. Not event-sourced, so DedupDiscriminator returns 0 (like
// SeekWork); the backstop's own backoff pre-check prevents a second stamp on an
// open cycle.
type TendNeedWarrantReason struct {
	Need NeedKey
}

func (TendNeedWarrantReason) isWarrantReason()           {}
func (TendNeedWarrantReason) Kind() WarrantKind          { return WarrantKindTendNeed }
func (TendNeedWarrantReason) DedupDiscriminator() uint64 { return 0 }

// ReturnToPostWarrantReason wakes a laboring worker who has wandered off the
// employer's post (with green needs, while the employer still holds the post) so
// she heads back and actually helps rather than standing marooned wherever a
// need-break left her until the job's completion sweep clears her (LLM-268).
// Carries no fields — the impulse text is engine-authored and fixed; the
// actionable specifics (which post, whose job) render from the worker's own
// LaboringView self-state, the same predicate that re-grants her move_to, so cue
// and tool can't drift.
//
// Kind is its OWN WarrantKindReturnToPost, deliberately NOT WarrantKindImpulse:
// like SeekWorkWarrantReason it renders a felt-impulse line but must NOT inherit
// the operator-nudge kind's rester-interrupting power — it only lifts the
// laboring tick-shelve (actorCanReactNow), never cuts short a break, a mid-bite
// source activity, or sleep. Not event-sourced, so DedupDiscriminator returns 0;
// the backstop's own WarrantedSince pre-check prevents a second stamp on an open
// cycle.
type ReturnToPostWarrantReason struct{}

func (ReturnToPostWarrantReason) isWarrantReason()           {}
func (ReturnToPostWarrantReason) Kind() WarrantKind          { return WarrantKindReturnToPost }
func (ReturnToPostWarrantReason) DedupDiscriminator() uint64 { return 0 }

// WarrantMeta is one entry in an actor's Warrants list — a signal that
// fired during the actor's warranted window. The evaluator carries the
// full list into ReactorTickDue; the prompt builder (PR 3) renders each
// entry to surface what the actor should address.
//
// Force=true bypasses the per-minute gross gate at emit time (used for
// admin overrides and emergency reasons). Idempotency: multiple stamps in
// the same warrant cycle accumulate the list; the earliest WarrantedSince
// / WarrantDueAt are preserved.
type WarrantMeta struct {
	TriggerActorID ActorID
	Force          bool
	Reason         WarrantReason

	// PR 3a source metadata — makes a warrant causally identifiable so
	// PR 3's perception can resolve the warrant's scene without reverse-
	// scanning, and admin replay can trace cascade lineage. All value-
	// typed (plain IDs with empty sentinels, no pointers) so CloneActor's
	// shallow Warrants copy stays correct.
	//
	// SourceEventID is the exact event that produced this warrant. Carried
	// as lineage metadata for perception/debug only; the dedup key now
	// comes from the Reason itself via Reason.DedupDiscriminator() (PR S4)
	// to support restart-stable dedup for aggregate-keyed reasons like
	// PayOfferWarrantReason. SourceEventID stays populated by PR 3
	// perception callsites for prompt-render and admin-replay lookups; a
	// zero SourceEventID still marks a warrant as not-event-sourced per
	// the zero-lineage invariant below.
	SourceEventID EventID
	// RootEventID is a copy of the source event's causal root. Never a
	// dedup key — distinct SourceEventIDs under the same root are distinct
	// developments and must each stamp.
	RootEventID EventID
	// SourceActorID is the actor whose action produced the source event.
	// Empty = none / bulk (e.g. a force-conclude eviction with no single
	// trigger).
	SourceActorID ActorID
	// HuddleID / SceneID scope the warrant; empty = none. SceneID is load-
	// bearing — it is step 1 of PR 3's scene-resolution order.
	HuddleID HuddleID
	SceneID  SceneID
	// OccurredAt is the source event's wall-clock timestamp. Display /
	// debug metadata only — EventID is the authoritative causal order.
	OccurredAt time.Time

	// staysUpUntil is how long this warrant keeps its actor out of bed while it
	// waits for a turn (upForOperatorNudge). Only NudgeActor sets it.
	staysUpUntil time.Time
}

//
// Zero-lineage invariant (PR 3a): a warrant either carries FULL event
// lineage (SourceEventID != 0, with the rest of the source fields
// populated from that event) or NONE (all source fields left at their
// zero values). A nonzero RootEventID alongside a zero SourceEventID is
// not a valid state — there is no partial "looks sourced" metadata. The
// existing synchronous lifecycle stamp callsites (huddle join/leave/
// conclude, arrival) are stamp-before-emit, so in PR 3a they produce
// fully-zero, "not event-sourced" warrants; they are retrofitted with
// real lineage in PR 3 (see the PR 3 design note).

// WarrantSourceKey identifies the (warrant kind, discriminator) pair a
// warrant came from. It is the single dedup key shared by all three of
// tryStampWarrant's dedup paths — open-cycle, in-flight, and recently-
// consumed. A single source can produce different kinds for the same
// actor, so Kind is part of the key.
//
// Discriminator comes from the Reason itself via Reason.DedupDiscriminator()
// — for event-sourced reasons it's the source event's ID (SpeechID /
// PaidID / AttemptID / QuoteID, all 1:1 with their source event); for
// aggregate-keyed reasons it's the aggregate's ID (LedgerID for
// PayOfferWarrantReason), which survives LoadWorld so restart re-stamp
// dedupes against the normal-flow stamp.
//
// Dedup applies ONLY when Discriminator != 0. A zero Discriminator is the
// "not event-sourced" sentinel; (Kind, 0) as a key would collapse
// unrelated non-event-sourced warrants, so they bypass dedup. As a
// consequence, a zero-Discriminator key is NEVER stored in the in-flight
// or recently-consumed sets either — sourceKeySet filters non-event-
// sourced warrants out at consume time, so the sets only ever hold real
// keys.
type WarrantSourceKey struct {
	Kind          WarrantKind
	Discriminator uint64
}

// sourceKey returns the WarrantSourceKey for this meta. The key is only
// meaningful for dedup when the Reason's discriminator is non-zero —
// callers check that via eventSourced before using it.
func (m WarrantMeta) sourceKey() WarrantSourceKey {
	return WarrantSourceKey{Kind: m.Kind(), Discriminator: m.dedupDiscriminator()}
}

// eventSourced reports whether this meta's Reason carries a non-zero
// dedup discriminator and therefore participates in tryStampWarrant's
// dedup paths. A nil Reason or a Reason whose DedupDiscriminator returns
// 0 bypasses dedup.
func (m WarrantMeta) eventSourced() bool {
	return m.dedupDiscriminator() != 0
}

// dedupDiscriminator returns the Reason's dedup discriminator, or 0 when
// Reason is nil. Nil-Reason warrants are rejected at the tryStampWarrant
// entry guard anyway, but defensive iteration through warrant slices
// (sourceKeySet, the open-cycle dedup scan) reaches this helper too.
func (m WarrantMeta) dedupDiscriminator() uint64 {
	if m.Reason == nil {
		return 0
	}
	return m.Reason.DedupDiscriminator()
}

// Kind returns the WarrantKind of the meta's reason, or WarrantKindUnknown
// if Reason is nil. Convenience for filtering and metrics.
func (m WarrantMeta) Kind() WarrantKind {
	if m.Reason == nil {
		return WarrantKindUnknown
	}
	return m.Reason.Kind()
}

// tryStampWarrant is the single funnel for stamping a warrant on an actor.
// All callsites that observe an event the actor should think about route
// through here.
//
//   - Already-warranted: appends meta to Warrants (capped at
//     Settings.MaxWarrantsPerActor; oldest dropped). Preserves earliest
//     WarrantedSince and WarrantDueAt — merge by accumulation, not
//     replacement — EXCEPT a salient append re-arms a far-out due time
//     (LLM-94 salient re-arm below): it may pull WarrantDueAt earlier (never
//     later) so a fresh stimulus isn't stranded behind a Stage-2 throttle's
//     minutes-out backoff.
//   - Not warranted: stamps WarrantedSince=now, picks a jitter from
//     Settings.ReactorJitterMin..Max, stamps WarrantDueAt=now+jitter,
//     initializes Warrants with [meta].
//
// Source-aware dedup (PR 3a, refined PR S4): an event-sourced warrant
// (Reason.DedupDiscriminator() != 0) is dropped if its WarrantSourceKey
// is already (1) pending in the open warrant cycle, (2) consumed into the
// in-flight tick attempt, or (3) in the recently-consumed set within
// recentlyConsumedTTL. Together these coalesce near-simultaneous multi-
// path triggers and suppress a delayed duplicate of a stimulus a
// completed tick already addressed. Warrants whose Reason returns
// discriminator 0 ("not event-sourced", e.g. BasicWarrantReason from
// lifecycle stamps) bypass dedup — (Kind, 0) would collapse unrelated
// warrants.
//
// Tick-in-flight does NOT block stamping a NEW source — fresh signals must
// accumulate so they're available for the NEXT tick. The TickInFlight gate
// only prevents the evaluator from re-emitting the same actor while their
// LLM call is pending; the in-flight DEDUP path above suppresses only an
// exact-same-source duplicate, never a distinct development.
//
// Unexported by design — warrant stamping is the privilege of mutation
// commands inside Command.Fn. External callers reach it through Commands.
//
// Returns true when the warrant was recorded (a fresh cycle opened, or the
// meta appended to an open cycle), false when the funnel declined it (nil
// args, an agent-less actor kind, an operator-departed visitor, or a source-dedup
// hit). Most callers ignore
// the result — they stamp and move on. The red-need backstop (ZBBS-HOME-363)
// consults it because it advances real per-actor backoff pacing on a stamp,
// and must not pace an actor for a deliberation that the funnel never
// produced.
func tryStampWarrant(w *World, actor *Actor, meta WarrantMeta, now time.Time) bool {
	if actor == nil || meta.Reason == nil {
		return false
	}

	// Only agent-backed NPC kinds are ever warranted: a warrant exists to
	// drive an LLM reactor tick, and PCs / decoratives have no agent to
	// drive (ZBBS-HOME-428). This invariant used to live in each producer's
	// scope check by convention, and the huddle join/leave producers missed
	// it — a PC swept into a huddle got a HuddleJoined / HuddlePeerJoined
	// warrant, the reactor ticked the agent-less human, the tick died before
	// render (failed_before_render / malformed), and the before-render
	// carry-forward re-opened the same warrant in a permanent retry loop
	// (the 2026-06-10 play session's "52 malformed" telemetry). Gating at
	// the single stamping funnel closes every producer path at once;
	// warrants are wiped on load (resetReactorStateOnLoad), so a stale PC
	// cycle can't survive a boot either.
	if actor.Kind != KindNPCStateful && actor.Kind != KindNPCShared {
		return false
	}

	// A visitor the operator sent away (LLM-701) is silenced for the rest of his
	// stay: no producer may open a turn for him, so he cannot keep talking on his
	// way out or call move_to off his exit walk. A natural (stay-ended) departure
	// is not gated.
	if actor.VisitorState != nil && actor.VisitorState.DepartCause == VisitorDepartCauseOperator {
		return false
	}

	// Somebody who is answering the court is not woken to go to work, home or on an
	// errand (LLM-1322).
	if courtSilencesWarrant(w, actor, meta.Kind(), now) {
		return false
	}

	// Source-aware dedup. Only event-sourced warrants participate; reads
	// from nil maps are safe (zero value, ok=false), so no nil-guards.
	if meta.eventSourced() {
		key := meta.sourceKey()
		// 1. Open-cycle: same source already pending this cycle.
		for _, pending := range actor.Warrants {
			if pending.eventSourced() && pending.sourceKey() == key {
				return false
			}
		}
		// 2. In-flight: same source consumed into the attempt mid-LLM-call.
		if _, ok := actor.inFlightSourceKeys[key]; ok {
			return false
		}
		// 3. Recently-consumed: a completed attempt addressed this exact
		//    source within the TTL window. Expired entries are ignored
		//    here and swept on the next insert (rememberConsumedSourceKey).
		if ts, ok := actor.recentlyConsumedSourceKeys[key]; ok &&
			now.Sub(ts) < recentlyConsumedTTL {
			return false
		}
	}

	if actor.WarrantedSince != nil {
		actor.Warrants = appendCappedWarrant(actor.Warrants, meta, w.Settings.MaxWarrantsPerActor)
		// Salient re-arm (LLM-94). A SALIENT signal arriving on an actor whose
		// due time was pushed far out by a deferral gate — notably the Stage-2
		// degeneracy throttle, which parks an ambient-only cycle minutes out —
		// pulls WarrantDueAt back toward now+jitter so the actor is re-examined
		// promptly (a player speaking to a throttled NPC is answered without
		// waiting out the backoff). Only ever moves the due time EARLIER, and the
		// emit-time pacing gates (min-gap, rate, throttle, admission) re-check and
		// re-defer if their condition still holds — so this accelerates a fresh
		// salient signal without bypassing pacing. An ambient append never pulls
		// in (an idle backstop must not undo a throttle). No-op for the common
		// case where the existing due time is already at/inside now+jitter.
		if actor.WarrantDueAt != nil && !isAmbientWarrantKind(meta.Kind()) {
			soon := now.Add(pickWarrantJitter(w.Settings, now))
			// A cycle that waits for its retry after a failed model call keeps its
			// wait: the new signal would use the one retry up too soon. Force does not
			// wait, as at every pacing gate.
			if !meta.Force && soon.Before(actor.turnRetryAt) {
				soon = actor.turnRetryAt
			}
			if actor.WarrantDueAt.After(soon) {
				actor.WarrantDueAt = &soon
			}
		}
		return true
	}
	t := now
	actor.WarrantedSince = &t
	actor.AdmissionWaitSince = time.Time{}
	actor.AdmissionWaitGate = ""
	due := now.Add(pickWarrantJitter(w.Settings, now))
	actor.WarrantDueAt = &due
	actor.Warrants = []WarrantMeta{meta}
	return true
}

// pickWarrantJitter returns a duration in [ReactorJitterMin,
// ReactorJitterMax). Falls back to a small safe default if settings
// haven't been loaded yet (e.g. tests that don't seed the environment).
func pickWarrantJitter(s WorldSettings, _ time.Time) time.Duration {
	min := s.ReactorJitterMin
	max := s.ReactorJitterMax
	if min <= 0 {
		min = defaultReactorJitterMin
	}
	if max <= 0 {
		max = defaultReactorJitterMax
	}
	if max <= min {
		return min
	}
	span := int64(max - min)
	return min + time.Duration(mathrand.Int64N(span))
}

// appendCappedWarrant appends meta to the slice. If len(list) >= cap (cap
// > 0), drops the oldest entry — the freshest signals are the ones most
// likely to be relevant. cap <= 0 means uncapped.
func appendCappedWarrant(list []WarrantMeta, meta WarrantMeta, cap int) []WarrantMeta {
	list = append(list, meta)
	if cap > 0 && len(list) > cap {
		drop := len(list) - cap
		list = append([]WarrantMeta(nil), list[drop:]...)
	}
	return list
}

// clearWarrant resets the warrant state on the actor. Called by the
// evaluator at emit time and by LoadWorld during restart.
func clearWarrant(a *Actor) {
	a.WarrantedSince = nil
	a.WarrantDueAt = nil
	a.Warrants = nil
	a.turnRetryAt = time.Time{}
}

// warrantCycleStale reports whether the actor's open warrant cycle began
// longer ago than MaxWarrantAge. The evaluator uses it to expire the queue
// of a shelved actor (asleep, or on break with no interrupting warrant) that
// is therefore never consuming its warrants — without this a gated actor
// banks signals up to MaxWarrantsPerActor and wakes to a stale transcript
// instead of current state (ZBBS-WORK-361).
//
// Cycle-level (keyed on the always-set WarrantedSince) rather than
// per-warrant: an awake actor consumes its whole cycle within seconds of
// WarrantDueAt, so it never accumulates a mixed-age pile — the shelved actor
// is the only real staleness site, and there every warrant in the cycle is
// equally unaddressable. WarrantedSince is reliable for every warrant kind,
// whereas the per-warrant WarrantMeta.OccurredAt is zero for the lifecycle
// (huddle-churn) stamps that are the bulk of the noise.
//
// Falls back to defaultMaxWarrantAge when the setting is unset / non-positive,
// matching the parse-time posture in repo/pg/environment.go.
func warrantCycleStale(a *Actor, now time.Time, s WorldSettings) bool {
	if a == nil || a.WarrantedSince == nil {
		return false
	}
	maxAge := s.MaxWarrantAge
	if maxAge <= 0 {
		maxAge = defaultMaxWarrantAge
	}
	return now.Sub(*a.WarrantedSince) > maxAge
}

// retainForcedWarrants prunes a stale warrant cycle down to only its Force
// warrants (operator nudges, which must survive shelving) and re-anchors the
// cycle clock to now, so the kept warrants get a fresh MaxWarrantAge window
// instead of being re-pruned on the next scan. The caller has already
// established the cycle is stale; this is the path taken when it ALSO holds at
// least one Force warrant. Keeping the whole cycle just because one warrant is
// forced would re-protect exactly the stale pile TTL eviction exists to drop
// (ZBBS-WORK-361 code_review), so the non-Force warrants are dropped here while
// the operator signal is preserved. Defensive: if no Force warrant actually
// survives the filter, the cycle is cleared (matches the no-force path).
func retainForcedWarrants(a *Actor, now time.Time, s WorldSettings) {
	kept := make([]WarrantMeta, 0, len(a.Warrants))
	for _, wm := range a.Warrants {
		if wm.Force {
			kept = append(kept, wm)
		}
	}
	if len(kept) == 0 {
		clearWarrant(a)
		return
	}
	a.Warrants = kept
	t := now
	a.WarrantedSince = &t
	due := now.Add(pickWarrantJitter(s, now))
	a.WarrantDueAt = &due
}

// resetReactorStateOnLoad wipes ephemeral reactor state on LoadWorld so a
// checkpoint with TickInFlight=true doesn't wedge the actor after restart
// and stale rate-gate history doesn't delay fresh post-restart warrants.
// Warrants are also cleared — interface-typed payloads aren't designed to
// survive serialization, and post-restart cascade origins re-engage actors
// via fresh events anyway.
//
// RecentReactorTicks stays nil after the reset — lastReactorTickAt
// reports ok=false for fresh-loaded actors, which is what the
// MinReactorTickGap pacing floor and per-minute rate gate both expect
// (a fresh actor has no recent-tick history; both gates correctly
// no-op). The cold-start anchor for the idle-backstop sweep lives on
// World.LoadedAt instead, so only that consumer sees the "world woke
// up" timestamp; lastReactorTickAt's semantics ("most recent reactor
// tick — newest entry of RecentReactorTicks") stay pure.
func resetReactorStateOnLoad(a *Actor) {
	clearWarrant(a)
	a.TickInFlight = false
	a.TickAttemptID = ""
	a.RecentReactorTicks = nil
	a.inFlightSourceKeys = nil
	a.inFlightScope = ""
	a.promptScope = ""
	a.recentlyConsumedSourceKeys = nil
	a.awaitingReplyFrom = nil // ZBBS-WORK-370 turn-state — ephemeral
	noteModelAnswered(a)      // the one retry after a failed model call (LLM-1369)
	// Red-need backstop pacing (ZBBS-HOME-363) — ephemeral, like the
	// rate-gate history above. A fresh-loaded actor starts un-paced so a
	// red need re-engages promptly after restart rather than inheriting a
	// stale backoff timer.
	clearRedNeedBackstop(a)
	// Seek-work backstop pacing (LLM-141) — ephemeral, same rationale as the
	// red-need pacing above: a fresh-loaded broke worker re-engages from base.
	clearSeekWorkBackstop(a)
	// Return-to-post backstop pacing (LLM-268) — ephemeral, same rationale: a
	// fresh-loaded off-post laboring worker re-engages from base.
	clearReturnToPostBackstop(a)
	// Hired-repair backstop pacing (LLM-280) — ephemeral, same rationale: a
	// fresh-loaded laboring worker at a worn employer business re-engages from base.
	// This also covers checkpoint resume: reconcileStrandedLaboringOnLoad restores
	// the laboring window WITHOUT re-running startLaborWork (so it never re-stamps
	// the one-shot wake), but the sweep re-stamps a resumed worker within a cadence.
	clearHiredRepairBackstop(a)
	// Staleness-decay ledger (LLM-233) — ephemeral pacing state; a
	// fresh-loaded actor re-learns its decay from base rate.
	clearStaleWake(a)
	// Degeneracy observer streak (LLM-94) — ephemeral, same rationale: a
	// fresh-loaded actor starts unflagged rather than inheriting a stale
	// futility streak from before the restart.
	a.DegenStreak = 0
	a.DegenStreakSince = nil
	a.DegenStage = DegeneracyNone
}

// actorReactorDue is the cheap pre-check the evaluator runs against every
// actor on each scan. Returns true when:
//
//   - the actor has a warrant (both WarrantedSince and WarrantDueAt non-nil),
//   - now is at or past WarrantDueAt,
//   - the actor is not already mid-tick (TickInFlight false).
//
// Requires BOTH WarrantedSince and WarrantDueAt — the evaluator
// dereferences both at emit time, so the precheck defends the invariant.
// An inconsistent state with one set and the other nil is treated as
// not-due (caller can clear and re-stamp via tryStampWarrant).
//
// Per-minute rate gating is applied separately (see checkRateGate) so a
// rate-capped actor can be delayed by pushing WarrantDueAt rather than
// silently skipped each scan.
//
// Unexported by design — eligibility primitives are part of the reactor
// boundary, not a public API.
func actorReactorDue(a *Actor, now time.Time) bool {
	if a == nil || a.WarrantedSince == nil || a.WarrantDueAt == nil {
		return false
	}
	if a.TickInFlight {
		return false
	}
	return !now.Before(*a.WarrantDueAt)
}

// reactorScanOrder lists the actors due for a tick, those the pool has already
// turned away first, longest wait first. Without it a freed slot goes to whoever
// Go's random map order reaches first, and under a steady backlog one actor can
// lose that draw for minutes. The rest keep the map's order.
//
// The place in line is the time since the first refusal, not WarrantedSince: an
// ambient cycle that the pacing gates held back for minutes has not been waiting
// for a slot, and must not jump ahead of someone who has.
//
// The list is fixed when the scan starts. An actor that comes due while the scan
// runs is picked up by the next one.
func reactorScanOrder(w *World, now time.Time) []ActorID {
	var due []ActorID
	for id, actor := range w.Actors {
		if actorReactorDue(actor, now) {
			due = append(due, id)
		}
	}
	sort.SliceStable(due, func(i, j int) bool {
		a, b := w.Actors[due[i]].AdmissionWaitSince, w.Actors[due[j]].AdmissionWaitSince
		if a.IsZero() || b.IsZero() {
			return !a.IsZero() && b.IsZero()
		}
		return a.Before(b)
	})
	return due
}

// actorCanReactNow is the context-aware eligibility check the reactor
// evaluator consults BEFORE consuming warrants. Filters out states
// where firing an LLM tick is wasted cost — sleeping/resting actors,
// concluded huddles, keepers who just engine-spoke. Replaces v1's
// scattered "skip if NPC asleep" checks at individual subscriber callsites
// with one chokepoint that applies to all warrant kinds.
//
// What's checked today:
//   - Nil-actor guard (caller already has the pointer; this is defensive).
//   - Concluded-huddle stale: if CurrentHuddleID points at a huddle that
//     has been concluded, the warrant's conversational context no longer
//     exists. Return stale=true; caller clears the warrant.
//   - Sleeping (StateSleeping enum OR SleepingUntil timestamp): return
//     eligible=false, stale=false — sleep is sacrosanct and is never
//     interrupted (v1 decision). The warrant stays OPEN; the evaluator backs
//     off and resumes it on the next scan after wake.
//   - Resting / on-break (StateResting enum OR BreakUntil timestamp): also
//     eligible=false BY DEFAULT, same back-off posture — EXCEPT a red-tier
//     hunger/thirst need warrant (ZBBS-HOME-329 #3) or an operator nudge — admin
//     force-tick or directive impulse (#4) — makes the break interruptible
//     (eligible=true, matched by KIND, not the broad Force flag). A red-TIREDNESS
//     warrant deliberately does NOT interrupt: a break is what recovers tiredness,
//     so cutting it would cancel the cure (the on-shift exhaustion loop, LLM-62).
//     The interrupting tick's emit path (EvaluateReactors) calls endBreak so the
//     actor actually leaves rest. Without the exception an actor that beds down
//     while already starving never wakes to eat, and the operator /nudge couldn't
//     rescue it.
//     The ZBBS-HOME-284 sleep lifecycle drives both enum and timestamp; the
//     enum can lag an auto-bedded NPC, so both are checked.
//   - Businessowner engine-speech suppression: if the actor engine-spoke
//     a hospitality line within businessownerEngineSpeechSuppressionTTL
//     (5s), their LLM tick on the same triggering event is skipped so
//     the model doesn't follow up with a redundant "welcome friend" of
//     its own. Returns (false, false); the warrant stays OPEN and the
//     evaluator backs off, then picks the warrant up once the suppression
//     window expires.
//
// Note on StateResting: per actor.go's State enum comment, Resting is
// the take_break / dwell-credit-accumulating posture (in-bed/recovering),
// NOT "sitting in tavern, can respond." It is gated like Sleeping for the
// same reason — the actor has withdrawn from the active surface — but
// UNLIKE sleep, a break yields to a pressing need or an operator nudge
// (ZBBS-HOME-329 #3/#4): a vendor should not starve on a coffee break.
//
// What's NOT checked here (deferred):
//   - Off-stage / deceased actors (subsystems haven't ported).
//   - Noop-skip — "actor has nothing to act on" gating belongs in
//     tick-handler preflight where full perception is available; applies
//     across warrant kinds but needs the perception build to make the
//     call.
//
// Returns (eligible, stale). When stale=true, caller clears the warrant
// (it was for a context that no longer exists). When eligible=false but
// stale=false, caller backs off (temporarily unavailable; warrant stays).
func actorCanReactNow(w *World, a *Actor, now time.Time) (eligible bool, stale bool) {
	if a == nil {
		return false, true
	}
	if a.CurrentHuddleID != "" {
		if h, ok := w.Huddles[a.CurrentHuddleID]; ok && h.ConcludedAt != nil {
			return false, true
		}
	}
	// now is the evaluator's scan time, threaded in (not a fresh wall clock) so
	// the break/sleep decision agrees with the rest of the EvaluateReactors pass
	// and with sim-time / delayed-command callers (code_review, ZBBS-HOME-329).
	// Sleep is sacrosanct — never interrupt a sleeper, via either the enum or
	// the authoritative SleepingUntil timestamp (v1 decision, reaffirmed by Jeff
	// 2026-05-29). The sleep/break lifecycle drives these timestamps directly;
	// the State enum is a soft-set companion (executeNPCSleep sets StateSleeping)
	// that can lag, so gate on both.
	if a.State == StateSleeping {
		return false, false
	}
	if a.SleepingUntil != nil && a.SleepingUntil.After(now) {
		return false, false
	}
	// On the road with a cart he watches his team (LLM-1578). It takes a few
	// minutes, and what came up waits until he has arrived.
	if a.MoveIntent != nil && a.MoveIntent.Destination.Kind == MoveDestinationCart &&
		!hasOperatorNudgeWarrant(a.Warrants) && !hasPCSpeechWarrant(a.Warrants) {
		return false, false
	}
	// A timed source activity (eat/drink/harvest in flight, LLM-54) shelves the
	// tick: the actor deliberately engaged the source and is occupied for a few
	// seconds, so a passer-by / huddle / idle warrant should not yank it off
	// mid-bite into a move that abandons the activity (commands_move.go clears it
	// on any move). EXCEPT the same high-value interrupts that cut a break short —
	// a red-tier hunger/thirst need, an operator nudge, or a PC speaking to this
	// actor: those tick it so it can respond, and the standing busy-state
	// perception line (LLM-69) tells it it is mid-activity so it answers WITHOUT
	// walking off. Unlike a break, the interrupting tick does NOT clear the window
	// (no endBreak analogue) — the activity keeps running to completion unless the
	// model itself commits a move. Shelve while the window EXISTS (SourceActivity
	// != nil), not merely until Until: the completion sweep clears it within ~1s,
	// and releasing at Until opened a gap where the actor ticked on a stale need
	// (the live LLM-69 move-after-pick) and a move in that gap discarded a pick
	// that had actually finished. Low-value warrants (NPC chatter, arrivals, idle)
	// still shelve — nothing to respond to mid-activity, so don't burn a tick.
	// EXCEPT a baker (LLM-454): the evening bake is a SHARED, sociable occupation,
	// so NPC speech directed at her ticks her too — rate-limited to one reply per
	// LaborReplyCadence (bakeReplyDue, the source-activity sibling of the laboring
	// npcReplyDue below) — so an entering or co-baking housemate gets one word back
	// instead of a silent wall. The utterance still lands in her transcript while she
	// stays shelved; the speak-only tool surface that keeps the reply from walking
	// her off the bread is applied separately at advertise time (handlers.gateTools).
	if a.SourceActivity != nil &&
		!hasBreakInterruptingNeedWarrant(a.Warrants) &&
		!hasOperatorNudgeWarrant(a.Warrants) &&
		!hasPCSpeechWarrant(a.Warrants) &&
		!hasCourtSummonsWarrant(a.Warrants) && // LLM-1322: only stamped when the work would outlast the wait (courtTurnDue)
		!hasCourtQuestionWarrant(a.Warrants) && // LLM-1328: asked before the court, and the work goes on
		!bakeReplyDue(a, now, w.Settings) {
		return false, false
	}
	// A live labor job (StateLaboring + a LaboringUntil window, LLM-190) shelves
	// the tick the same way a source activity does. The worker took on a 2–8h job
	// and is occupied with it — it should be getting the work done, not drawing a
	// fresh full-context tick every time the huddle it struck the deal in stays
	// noisy. Left un-shelved, a hired worker sits in the conversation re-announcing
	// "I'll finish the job first" for the whole window, one LLM tick per line (the
	// live LLM-190 Blacksmith babble — the cost this targets). The standing "You
	// are working a job … stay with it until it's done" perception line
	// (render.go) is the busy-state cue that lets it answer the high-value
	// interrupts below WITHOUT abandoning the job. EXCEPT the same interrupts that
	// cut a break / source activity short — a red-tier hunger/thirst need (a
	// starving worker may break off to eat; a red-TIREDNESS warrant deliberately
	// does NOT, the same posture as a break, and the shift-end clamp keeps a job
	// from running into the worker's own bedtime), an operator nudge, or a PC
	// speaking to it (a player gets a reply). NPC chatter ticks her on a cadence
	// (LLM-230, see below); arrivals / idle still shelve outright. Gate on the
	// LaboringUntil window ALONE, NOT the StateLaboring enum:
	// the mirror window is the authoritative busy signal here, and a stranded
	// StateLaboring with a nil/elapsed window (a missed settle, or a checkpoint
	// reload before reconcileStrandedLaboringOnLoad runs) must stay tickable so it
	// can recover, not be shelved forever (code_review). AcceptWork sets State +
	// LaboringUntil together and the sweep clears them together, so in the live
	// happy path the window tracks the job exactly; once it elapses the worker
	// ticks again even in the ≤1-cadence gap before the settle formally lands.
	//
	// LLM-230 relaxes this shelve for ONE case: NPC speech directed at her ticks
	// her too, but rate-limited to one conversational reply per LaborReplyCadence
	// (default 3m) so she can answer "can't stop just now, I'm minding the
	// shelves" without regressing to the per-line babble. Within the window she
	// stays shelved; the utterance still lands in the huddle transcript she reads
	// on her next tick — the WORK-407 dwell-cadence pattern (gate the wake, not
	// the underlying signal), no new rail. The speak-only tool surface that keeps
	// that reply from abandoning the job is applied separately at advertise time
	// (handlers.gateTools). The high-value interrupts below are unchanged.
	//
	// A post-less employer's hire holds the worker nowhere (LaborHoldsWorker), so
	// it does not shelve her at all.
	laboring := laborPinsWorker(w, a, now)
	if laboring {
		// hasHiredRepairWarrant (LLM-271): a worker hired at their employer's
		// already-worn business is woken, on-post, to mend it — otherwise a
		// StateLaboring worker is shelved and the surfaced repair tool never gets
		// used. Scoped to the hired warrant kind (not the owner's). Stamped once at
		// startLaborWork AND re-stamped by the self-paced hired-repair backstop
		// (LLM-280, hired_repair_backstop_commands.go) so a worker who declined her
		// first wake gets another repair-capable tick on a cadence — the exponential
		// backoff there keeps lifting the shelve on the warrant's presence from
		// storming into per-tick babble, the same posture as the return-to-post
		// backstop below.
		interrupt := hasBreakInterruptingNeedWarrant(a.Warrants) ||
			hasOperatorNudgeWarrant(a.Warrants) ||
			hasPCSpeechWarrant(a.Warrants) ||
			hasHiredRepairWarrant(a.Warrants) ||
			// LLM-412: the hired hearth wake — a worker hired at an employer
			// whose fire wants wood during a storm draws a tick to stoke it,
			// same one-shot posture as the hired repair wake above.
			hasHiredHearthWarrant(a.Warrants) ||
			// LLM-268: a return-to-post impulse lifts the shelve so an off-post
			// worker actually wakes to walk back. Kept in lockstep with the
			// tool surface — gateTools re-grants move_to for the off-post
			// laboring worker, so she must also be tickable, or she'd hold the
			// tool but never wake (the marooning). The backstop that stamps this
			// warrant is self-paced (exponential backoff), so lifting the shelve
			// on the warrant's presence doesn't uncork a per-tick storm.
			hasReturnToPostWarrant(a.Warrants) ||
			// LLM-460: a buyer's pay offer wakes the worker to answer it. Pay
			// offers expire in 3 minutes, so without this the warrant that exists
			// to wake the responder was stamped and then shelved, and the offer
			// died before its target ever drew a tick — the buyer re-posting into
			// a seller who could not be reached (Moses James → Nathaniel Cole,
			// eight offers over 30 minutes, seven expired unseen, 2026-07-18).
			// The evaluator consumes the cycle at EMIT, so one offer buys at most
			// one wake even if the model then answers badly or not at all; the
			// standing "you are working a job" busy line keeps that answer from
			// walking off the work, exactly as it does for the hired-repair and
			// hearth wakes above.
			hasPayOfferWarrant(a.Warrants) ||
			// LLM-1322: the call to court reaches a hired hand too, and gateTools
			// gives him move_to while it stands. The job runs on and still pays.
			hasCourtWarrant(a.Warrants) ||
			// LLM-1328: he is in the room, and the Magistrate asks him.
			hasCourtQuestionWarrant(a.Warrants)
		npcReplyDue := hasNPCSpeechWarrant(a.Warrants) &&
			laborReplyCadenceElapsed(a, now, w.Settings.laborReplyCadence())
		if !interrupt && !npcReplyDue {
			return false, false
		}
	}
	// A scheduled break (StateResting / BreakUntil) shelves the tick too — EXCEPT
	// a red-tier hunger/thirst need warrant (ZBBS-HOME-329 #3; a red-TIREDNESS
	// warrant does NOT, because a break recovers tiredness — interrupting it
	// cancels the cure, the on-shift exhaustion loop in LLM-62), an operator nudge
	// — a bare admin force-tick or a directive impulse (#4) — or a PC speaking into
	// this actor's huddle (ZBBS-HOME-377): any of these cuts the break short. The PC
	// case warrants every recipient of the player's utterance, not just a parsed
	// vocative addressee — narrowing to the named person is the deferred fix B.
	// It is the conversational counterpart of the need case — a player addressing
	// the room an NPC is in outranks that NPC's nap, so the keeper a customer is
	// talking to actually answers instead of resting through the conversation. Without
	// this, an actor that beds down for a break while already hungry/thirsty (or
	// while a player is trying to talk to it) sits locked in rest: the reactor
	// defers the warrant for the whole break and nothing wakes it, and even an
	// operator /nudge couldn't rescue it (this gate runs before the pacing
	// Force-bypass). The interrupting tick's emit path (EvaluateReactors) calls
	// endBreak so the actor actually leaves rest. We match specific warrant KINDS
	// (need / operator-nudge / PC-speech) rather than the broad Force flag so a
	// future non-operator forced warrant can't silently gain the power to wake
	// resters — and so NPC-to-NPC speech (NPCSpeechWarrantReason) stays gated,
	// keeping village chatter from yanking a rester out. Sleep (above) yields to
	// none of these — only a break is interruptible.
	onBreak := a.State == StateResting || (a.BreakUntil != nil && a.BreakUntil.After(now))
	// A summons to court ends a break too, once (LLM-1322, courtTurnDue), and so does
	// the Magistrate's question to them (LLM-1328).
	if onBreak && !hasBreakInterruptingNeedWarrant(a.Warrants) && !hasOperatorNudgeWarrant(a.Warrants) && !hasPCSpeechWarrant(a.Warrants) && !hasCourtSummonsWarrant(a.Warrants) && !hasCourtQuestionWarrant(a.Warrants) {
		return false, false
	}
	if businessownerEngineSpeechRecent(w, a.ID, now) {
		return false, false
	}
	return true, false
}

// TickAdmissionController decides whether the reactor evaluator may admit
// a tick right now — i.e. whether there is downstream capacity to actually
// run it. The evaluator consults CanAdmit BEFORE consuming an actor's
// warrants (Option A — admit before consume), so a "no" leaves the
// warrants open and nothing is lost.
//
// The substrate owns this interface; the default is alwaysAdmit, so the
// evaluator runs standalone in substrate tests with no handler wired. PR
// 3's worker pool implements it (CanAdmit reports len(jobChan) <
// cap(jobChan)) and MUST return false once the pool is stopping/stopped,
// otherwise an admit-then-send-to-closed-channel race is possible during
// shutdown.
//
// Admission is per TickLane (LLM-723): the pool holds a separate queue for
// player-triggered cycles, so a full village queue never turns away a turn a
// player is standing there waiting on.
type TickAdmissionController interface {
	CanAdmit(lane TickLane) bool
}

// alwaysAdmit is the default TickAdmissionController — it admits every
// tick. With no PR 3 worker pool wired, the evaluator behaves exactly as
// it did before admission control existed.
type alwaysAdmit struct{}

func (alwaysAdmit) CanAdmit(TickLane) bool { return true }

// TickLane is the worker-pool queue a warrant cycle is admitted to (LLM-723).
// With one tick worker the village runs a single LLM turn at a time; before
// lanes, a keeper's greeting for a player who had just walked in waited
// behind every NPC-to-NPC turn already queued (live 2026-10-08: John Ellis
// greeted Jefferey 29 s after he entered the Tavern, ~23 s of it spent
// deferred at admission behind five barter and reply turns). Workers drain
// the player lane first, so a player-triggered turn waits only for the turn
// already running.
type TickLane int

const (
	TickLaneVillage TickLane = iota
	TickLanePlayer
	// TickLaneGuest is for the guests from other villages, who think at home (LLM-1549).
	TickLaneGuest
)

// String is the telemetry label for a lane.
func (l TickLane) String() string {
	switch l {
	case TickLanePlayer:
		return "player"
	case TickLaneGuest:
		return "guest"
	}
	return "village"
}

// WarrantCycleLane picks the lane for a warrant cycle: TickLanePlayer when a
// player character caused any warrant in it (spoke, arrived and joined the
// huddle, offered pay, ...), TickLaneVillage otherwise. Both the trigger and
// the source actor are checked because stamp sites fill them differently. An
// NPC answering another NPC inside a huddle a player is only watching stays
// in the village lane — the player did not cause that turn.
//
// The rule is causal, not spatial: every warrant a PC can trigger comes from
// a direct player action (speech, arrival, leaving, a pay offer or payment, a
// hire settling), so the recipient is nearly always the NPC the player is
// dealing with. The rare remote one (a hire's wage settling after the player
// walked off) costs one early turn, and the worker's maxPlayerRun cap keeps
// the lane from holding village turns back.
//
// The court's question (LLM-1328) goes in the player lane too: a whole room, players
// among it, waits for that one turn.
//
// Must run on the world goroutine (reads w.Actors).
func WarrantCycleLane(w *World, warrants []WarrantMeta) TickLane {
	for _, m := range warrants {
		if m.Kind() == WarrantKindCourtQuestion {
			return TickLanePlayer
		}
		for _, id := range [...]ActorID{m.TriggerActorID, m.SourceActorID} {
			if id == "" {
				continue
			}
			if a, ok := w.Actors[id]; ok && a.Kind == KindPC {
				return TickLanePlayer
			}
		}
	}
	return TickLaneVillage
}

// checkRateGate returns true when the actor is below the per-minute cap.
// The cap is a "gross gate" — settings-driven, no cost calculation. cap
// <= 0 disables the gate. RecentReactorTicks is the per-actor ring of
// recent tick timestamps; entries older than rateWindow don't count.
func checkRateGate(a *Actor, now time.Time, cap int, rateWindow time.Duration) bool {
	if cap <= 0 {
		return true
	}
	if a.RecentReactorTicks == nil {
		return true
	}
	cutoff := now.Add(-rateWindow)
	count := 0
	for _, t := range a.RecentReactorTicks.Snapshot() {
		if t.After(cutoff) {
			count++
		}
	}
	return count < cap
}

// lastReactorTickAt returns the timestamp of the actor's most recent
// reactor-tick emission — the newest entry of RecentReactorTicks. ok is
// false when the actor has never ticked (nil/empty ring); the
// MinReactorTickGap floor does not apply to a first tick.
func lastReactorTickAt(a *Actor) (time.Time, bool) {
	if a.RecentReactorTicks == nil || a.RecentReactorTicks.Len() == 0 {
		return time.Time{}, false
	}
	snap := a.RecentReactorTicks.Snapshot()
	return snap[len(snap)-1], true
}

// laborReplyCadence resolves the laboring-worker NPC-speech reply cadence,
// falling back to defaultLaborReplyCadence when the setting is unset (LLM-230) —
// the same value-or-default shape as the degeneracy tunables.
func (s WorldSettings) laborReplyCadence() time.Duration {
	if s.LaborReplyCadence > 0 {
		return s.LaborReplyCadence
	}
	return defaultLaborReplyCadence
}

// agentRateStarvationReserve / agentRateReserveAgeThreshold /
// agentRateStarvationCeiling resolve the shared-VA fairness tunables (LLM-258),
// each falling back to its default when the WorldSettings field is unset — the
// same value-or-default shape as laborReplyCadence above.
func (s WorldSettings) agentRateStarvationReserve() int {
	if s.AgentRateStarvationReserve > 0 {
		return s.AgentRateStarvationReserve
	}
	return defaultAgentRateStarvationReserve
}

func (s WorldSettings) agentRateReserveAgeThreshold() time.Duration {
	if s.AgentRateReserveAgeThreshold > 0 {
		return s.AgentRateReserveAgeThreshold
	}
	return defaultAgentRateReserveAgeThreshold
}

func (s WorldSettings) agentRateStarvationCeiling() time.Duration {
	if s.AgentRateStarvationCeiling > 0 {
		return s.AgentRateStarvationCeiling
	}
	return defaultAgentRateStarvationCeiling
}

// laborPinsWorker reports whether a is on a live job that holds her at the work
// (LaborHoldsWorker) — the LaboringUntil window, for an employer with a work post.
// The job is picked by WorkerWorkingOffer, the selector perception's
// buildLaboring uses, so the shelve and the tool surface read the same employer.
// A job or employer that cannot be resolved reads as held, so the shelve stays
// as it was for a job the ledger has lost track of.
func laborPinsWorker(w *World, a *Actor, now time.Time) bool {
	if a.LaboringUntil == nil || !a.LaboringUntil.After(now) {
		return false
	}
	o := WorkerWorkingOffer(w.LaborLedger, a.ID)
	if o == nil {
		return true
	}
	employer := w.Actors[o.EmployerID]
	return employer == nil || LaborHoldsWorker(employer.WorkStructureID)
}

// laborReplyCadenceElapsed reports whether enough time has passed since the
// worker's last reactor tick for another NPC-speech reply to be due while she is
// laboring (LLM-230). Keys on lastReactorTickAt — any recent tick, for any
// reason, starts a fresh window, so a worker who just answered a red-need or a
// PC does not also burn a tick on NPC chatter within the cadence. A worker who
// has never ticked has nothing to pace against, so a reply is due.
func laborReplyCadenceElapsed(a *Actor, now time.Time, cadence time.Duration) bool {
	last, ok := lastReactorTickAt(a)
	if !ok {
		return true
	}
	return now.Sub(last) >= cadence
}

// bakeReplyDue reports whether a baker should be ticked to answer a housemate: she
// is mid a bake window (LLM-454), an NPC has spoken to her, and her reply cadence
// has elapsed. The source-activity sibling of the laboring npcReplyDue carve-out
// (LLM-230) — a baker is BusyAtSource-shelved like a laborer, but the evening bake
// is a SHARED, sociable occupation, so a co-baking or entering housemate should get
// one word back rather than a silent wall. Reuses laborReplyCadenceElapsed (keyed on
// lastReactorTickAt — no new state) and the same LaborReplyCadence setting, so a
// baker who just answered a red need or a PC does not also burn a tick on chatter
// within the window. Scoped to SourceActivityBake, so eat/drink/harvest/repair/stoke
// stay closed to NPC chatter exactly as before. The speak-only tool surface that keeps
// the reply from walking her off the bake is applied separately (handlers.gateTools).
func bakeReplyDue(a *Actor, now time.Time, s WorldSettings) bool {
	return a.SourceActivity != nil &&
		a.SourceActivity.Kind == SourceActivityBake &&
		hasNPCSpeechWarrant(a.Warrants) &&
		laborReplyCadenceElapsed(a, now, s.laborReplyCadence())
}

// replyPacedCadence reports the cadence an actor's replies to NPC speech are
// currently PACED by, or 0 when they are not paced at all. Non-zero exactly for
// the two busy states that shelve the tick but still let NPC speech through on a
// timer — a live labor job (npcReplyDue, LLM-230) and an evening bake
// (bakeReplyDue, LLM-454). Both run off LaborReplyCadence, so one value covers
// both.
//
// A sleeper or a rester is deliberately NOT reply-paced. Every consumer below
// reads a non-zero cadence as "this actor owes an answer and will get to it",
// which is true of someone mid-job and false of someone dormant — a sleeper's
// silence promises nothing, and ZBBS-WORK-361's eviction is the right treatment
// for what piles up against it.
//
// Three consumers share this one definition so the wake, the hard gate, and the
// rendered line cannot drift apart (LLM-536):
//
//   - replyCadenceDeferUntil (below) — the evaluator defers a cadence-blocked
//     speech warrant to the moment the cadence opens instead of aging it out.
//   - SpeakTo's re-pitch backstop (speak_commands.go) and the perception
//     turn-line (perception.buildTurnState, via ActorSnapshot.ReplyPacingWindow)
//     — both widen the await-reply liveness window by this cadence, so the
//     obligation to answer outlives the wait the pacing imposes.
//
// Without the third of those the first is pointless: the worker draws her tick
// at the cadence boundary with nothing left marking the question as owed, and
// spends it on an unrelated topic (the live LLM-536 trace — Silence Walker
// ticked 22 minutes after the constable's question and talked about window
// mending).
func replyPacedCadence(w *World, a *Actor, now time.Time) time.Duration {
	cadence, _, _ := replyPacedWindow(w, a, now)
	return cadence
}

// replyPacedWindow is replyPacedCadence's full form: the cadence, plus the end
// of the busy window imposing it, plus whether the actor is paced at all. One
// helper resolves both halves so the cadence and the window it belongs to cannot
// be read off different branches (code_review) — a stale LaboringUntil left set
// alongside a live bake would otherwise pair the bake's cadence with the labor
// job's deadline.
//
// Both busy states are tested on their LIVE window. The labor job uses
// LaboringUntil; the bake uses BusyAtSource, the same Until-based predicate the
// rest of the source-activity code reads. Note this is deliberately NARROWER
// than the tick-shelve in actorCanReactNow, which shelves on SourceActivity
// existing at all so the ~1s gap between Until elapsing and the completion sweep
// clearing the window cannot leak a tick. Pacing is a claim that an answer is
// still coming, so it should expire with the work rather than with the
// bookkeeping: in that ~1s gap the actor falls back to ordinary eviction, and
// once the sweep lands it is eligible and ticks anyway.
func replyPacedWindow(w *World, a *Actor, now time.Time) (time.Duration, time.Time, bool) {
	s := w.Settings
	if a == nil {
		return 0, time.Time{}, false
	}
	if a.State == StateSleeping || (a.SleepingUntil != nil && a.SleepingUntil.After(now)) {
		return 0, time.Time{}, false
	}
	if a.State == StateResting || (a.BreakUntil != nil && a.BreakUntil.After(now)) {
		return 0, time.Time{}, false
	}
	if laborPinsWorker(w, a, now) {
		return s.laborReplyCadence(), *a.LaboringUntil, true
	}
	if a.BusyAtSource(now) && a.SourceActivity.Kind == SourceActivityBake {
		return s.laborReplyCadence(), a.SourceActivity.Until, true
	}
	return 0, time.Time{}, false
}

// replyCadenceDeferUntil reports the moment a reply-paced actor holding an
// unanswered NPC-speech warrant becomes eligible to answer it — the deferral
// target that replaces the stale-eviction for this one case (LLM-536).
//
// The evaluator's eviction (reactor_commands.go) treats every shelved actor
// alike, but they are not alike. An actor shelved INDEFINITELY (asleep, on a
// break with no interrupting warrant) should wake to current state rather than
// to a transcript of everything it slept through — evict. An actor shelved until
// a KNOWN moment it will certainly reach has no staleness to guard against: the
// engine can name the instant it becomes eligible, so dropping the warrant
// before then is a guaranteed loss, not a guard. MaxWarrantAge (90s) is shorter
// than LaborReplyCadence (180s), so before this the loss was not an edge case:
// every utterance directed at a laboring worker inside the first 90s of each
// 180s window was discarded — half of all wall-clock time.
//
// Returns ok=false unless ALL hold, so the deferral can only ever apply to the
// case it was built for:
//
//   - the actor is reply-paced (replyPacedWindow above),
//   - it holds an NPC-speech warrant — a pile of arrivals / idle stamps has no
//     obligation attached and keeps aging out exactly as before,
//   - it holds NO Force warrant. An operator nudge pierces the labor shelve
//     outright (hasOperatorNudgeWarrant, so such an actor is eligible and never
//     reaches here), and a hypothetical non-operator Force warrant must keep the
//     ZBBS-WORK-361 treatment it already has — retainForcedWarrants re-anchors it
//     to fire promptly, and deferring it up to a full cadence instead would make
//     an operator signal slower (code_review),
//   - and the cadence has NOT yet opened. If it has, the shelve is something
//     else and this is not the blocker to defer against.
//
// The target is clamped to the end of the busy window itself when that comes
// first: the shelve lifts there anyway, and holding the cycle past it would add
// latency for no reason. The clamp only applies while that end is still in the
// future, so the returned instant is always after now — a target in the past
// would re-enter the evaluator on the next 250ms scan and spin.
func replyCadenceDeferUntil(w *World, a *Actor, now time.Time) (time.Time, bool) {
	cadence, end, paced := replyPacedWindow(w, a, now)
	if !paced || !hasNPCSpeechWarrant(a.Warrants) || hasForcedWarrant(a.Warrants) {
		return time.Time{}, false
	}
	last, ok := lastReactorTickAt(a)
	if !ok {
		return time.Time{}, false
	}
	opens := last.Add(cadence)
	if !opens.After(now) {
		return time.Time{}, false
	}
	if end.After(now) && end.Before(opens) {
		opens = end
	}
	return opens, true
}

// recordReactorTick appends now to the actor's RecentReactorTicks ring,
// allocating the buffer lazily. Capacity is sized to comfortably exceed
// the per-minute cap so the rate-gate's window-count stays exact.
//
// Resize semantics: if cap is raised at runtime above the existing ring's
// capacity, the ring is rebuilt at the larger size with existing entries
// preserved in order. Without this, a ring allocated under a low cap
// couldn't enforce a later-raised cap (the new threshold could never be
// reached because the ring drops old ticks before count reaches cap).
func recordReactorTick(a *Actor, now time.Time, cap int) {
	capacity := cap * 2
	if capacity < defaultRecentReactorTicksCap {
		capacity = defaultRecentReactorTicksCap
	}
	if a.RecentReactorTicks == nil {
		a.RecentReactorTicks = NewRingBuffer[time.Time](capacity)
	} else if a.RecentReactorTicks.Cap() < capacity {
		old := a.RecentReactorTicks.Snapshot()
		rb := NewRingBuffer[time.Time](capacity)
		for _, t := range old {
			rb.Push(t)
		}
		a.RecentReactorTicks = rb
	}
	a.RecentReactorTicks.Push(now)
}

// AgentRateLimit is one shared-VA slug's per-window tick cap, as paced by the
// reactor (LLM-156). Cap is the number of reactor ticks allowed across all
// actors sharing the slug within Window. Built at startup from memory-api's
// effective per-agent limit (with headroom) and installed via
// SetAgentRateLimits.
type AgentRateLimit struct {
	Cap    int
	Window time.Duration
}

// SetAgentRateLimits installs the per-shared-VA tick caps the reactor paces
// against (LLM-156). Called once at engine startup, before the world loop
// starts, so no concurrent reader races the write. Entries with an empty slug,
// a non-positive cap, or a non-positive window are dropped (an agent without a
// usable cap is simply ungated). Passing an empty map clears all pacing.
func (w *World) SetAgentRateLimits(limits map[string]AgentRateLimit) {
	if len(limits) == 0 {
		w.agentRateLimits = nil
		return
	}
	m := make(map[string]AgentRateLimit, len(limits))
	for slug, rl := range limits {
		if slug == "" || rl.Cap <= 0 || rl.Window <= 0 {
			continue
		}
		m[slug] = rl
	}
	w.agentRateLimits = m
}

// agentRateCapFor returns the active cap for a slug, or ok=false when the slug
// is ungated (no caps installed, empty slug, or no usable entry). The single
// lookup point for "is this agent paced?" — fail-open is the default.
func (w *World) agentRateCapFor(slug string) (AgentRateLimit, bool) {
	if w.agentRateLimits == nil || slug == "" {
		return AgentRateLimit{}, false
	}
	rl, ok := w.agentRateLimits[slug]
	if !ok || rl.Cap <= 0 {
		return AgentRateLimit{}, false
	}
	return rl, true
}

// agentInWindowTickCount counts the slug's ticks that fall inside the cap's
// rolling window and returns the resolved cap alongside. ok=false means the slug
// is ungated (no installed cap) — callers treat that as "always admit". Shared by
// checkAgentRateGate (raw under-cap check) and admitAgentRateFair (the fairness
// allocation), so both read the bucket the same way.
func agentInWindowTickCount(w *World, slug string, now time.Time) (count int, rl AgentRateLimit, ok bool) {
	rl, ok = w.agentRateCapFor(slug)
	if !ok {
		return 0, AgentRateLimit{}, false
	}
	ring := w.agentRecentTicks[slug]
	if ring == nil {
		return 0, rl, true
	}
	cutoff := now.Add(-rl.Window)
	for _, t := range ring.Snapshot() {
		if t.After(cutoff) {
			count++
		}
	}
	return count, rl, true
}

// checkAgentRateGate mirrors checkRateGate but counts ticks aggregated across
// EVERY actor sharing the VA slug (the per-agent ring), so a shared VA paces as
// one bucket — the whole point of LLM-156. Returns true when the agent is below
// its cap, or ungated. An ungated agent (no installed cap) always passes. This is
// the raw under-cap check; the emit loop uses admitAgentRateFair, which layers
// starvation-age fairness on top of the same count.
func checkAgentRateGate(w *World, slug string, now time.Time) bool {
	count, rl, ok := agentInWindowTickCount(w, slug, now)
	if !ok {
		return true
	}
	return count < rl.Cap
}

// servedStarvationAge reports how long the actor has waited since its last served
// reactor tick. served=false means the actor has never ticked this session (its
// RecentReactorTicks ring is nil/empty) — admitAgentRateFair treats that as
// maximally starved for the reserved band (but not for the cap-bursting ceiling).
func servedStarvationAge(a *Actor, now time.Time) (served bool, age time.Duration) {
	last, ok := lastReactorTickAt(a)
	if !ok {
		return false, 0
	}
	return true, now.Sub(last)
}

// admitAgentRateFair decides whether a due actor may consume one of its shared
// VA's paced tick slots. It replaces the raw under-cap check (checkAgentRateGate)
// at the emit loop's per-agent gate with weighted starvation-age fairness
// (LLM-258): a subset of a shared VA's NPCs that warrant constantly (social
// chatter) otherwise consume the whole budget every window, so quiet on-shift
// producers on the same slug never win a slot before their warrant ages out and
// is shed — an NPC only acts when it ticks, so a starved one is functionally
// frozen (salem-vendor's Moses/Joseph sitting at 0 ticks since boot).
//
// The cap itself is unchanged — memory-api still owns the hard limit; only the
// allocation within it changes:
//
//   - Below the general boundary (cap - reserve): admit anyone. Live conversation
//     keeps the bulk of the budget so a short back-and-forth stays dense.
//   - In the reserved band [cap-reserve, cap): admit only an actor starved past
//     agentRateReserveAgeThreshold. Chatter (last tick seconds ago) self-limits to
//     the general slots, so the tail is always reachable by a producer that has
//     waited — and because a due producer now passes the gate here, it is served
//     rather than deferred-then-shed in the first place.
//   - At the cap (count == cap): admit only a *served* actor starved past the
//     hard agentRateStarvationCeiling — the Force-equivalent guarantee that a
//     producer ticks within a bounded window even under sustained chatter. The
//     count == cap guard bounds this to a single-tick overage (cap+1): a bucket
//     already OVER cap defers further ceiling admits, so fairness can't stack
//     overage on overage (a multi-actor scan or a Force burst). The residual
//     mirrors the existing Force bypass — memory-api's server cooldown plus the
//     80% pacing headroom absorb the rare +1. A never-served actor does NOT burst
//     past the cap — it rides the reserved band, so a newly added producer waits
//     for a real slot rather than forcing an overage on a full bucket.
//
// Starvation age keys on the last *served* tick (lastReactorTickAt), which
// persists across the warrantCycleStale shed/re-stamp churn — so even a
// repeatedly-shed producer keeps accruing age and eventually wins.
//
// This judges each due actor independently; cross-contender rotation comes from
// the emit loop iterating w.Actors in Go map order (randomized per scan), so no
// never-served actor is systematically beaten to the reserved slots by a stable
// ordering — over successive scans each gets a fair chance at the reserved band.
func admitAgentRateFair(w *World, actor *Actor, now time.Time) bool {
	count, rl, ok := agentInWindowTickCount(w, actor.LLMAgent, now)
	if !ok {
		return true // ungated slug — no pacing, so no fairness to arbitrate
	}
	reserve := w.Settings.agentRateStarvationReserve()
	if reserve >= rl.Cap {
		reserve = rl.Cap - 1 // always leave at least one general slot for conversation
	}
	if reserve < 0 {
		reserve = 0
	}
	if count < rl.Cap-reserve {
		return true
	}
	served, age := servedStarvationAge(actor, now)
	if count >= rl.Cap {
		// Bound the ceiling overage to exactly +1: only a bucket AT the cap may be
		// pushed to cap+1 by a starved served actor. Once the bucket is already
		// OVER cap — an earlier ceiling admit this scan (recordAgentTick runs at
		// emit within the same pass, so count reflects it) or a Force burst — a
		// further ceiling admit defers, so fairness never amplifies an over-cap
		// bucket past the single-tick residual the comment promises.
		return count == rl.Cap && served && age >= w.Settings.agentRateStarvationCeiling()
	}
	if !served {
		return true // never ticked this session — maximally starved, takes a reserved slot
	}
	return age >= w.Settings.agentRateReserveAgeThreshold()
}

// nextAgentRateAllowedAt mirrors nextRateAllowedAt for the per-agent ring: the
// earliest time the agent's in-window count drops back below the cap. Returns
// now when the slug is ungated or not actually at the cap.
func nextAgentRateAllowedAt(w *World, slug string, now time.Time) time.Time {
	rl, ok := w.agentRateCapFor(slug)
	if !ok {
		return now
	}
	ring := w.agentRecentTicks[slug]
	if ring == nil {
		return now
	}
	ticks := ring.Snapshot()
	cutoff := now.Add(-rl.Window)
	inWindow := ticks[:0]
	for _, t := range ticks {
		if t.After(cutoff) {
			inWindow = append(inWindow, t)
		}
	}
	if len(inWindow) < rl.Cap {
		return now
	}
	idx := len(inWindow) - rl.Cap
	return inWindow[idx].Add(rl.Window).Add(rateBackoffJitter())
}

// recordAgentTick appends now to the agent's ring at emit time, lazily
// allocating the per-slug ring and the map. Capacity is sized to comfortably
// exceed the cap (like recordReactorTick) so the window count stays exact even
// when many actors of one slug tick inside a single window. A no-op for an
// ungated slug — no ring is allocated for an agent that isn't paced.
func recordAgentTick(w *World, slug string, now time.Time) {
	rl, ok := w.agentRateCapFor(slug)
	if !ok {
		return
	}
	capacity := rl.Cap * 2
	if capacity < defaultRecentReactorTicksCap {
		capacity = defaultRecentReactorTicksCap
	}
	if w.agentRecentTicks == nil {
		w.agentRecentTicks = make(map[string]*RingBuffer[time.Time])
	}
	ring := w.agentRecentTicks[slug]
	if ring == nil {
		ring = NewRingBuffer[time.Time](capacity)
		w.agentRecentTicks[slug] = ring
	} else if ring.Cap() < capacity {
		old := ring.Snapshot()
		rb := NewRingBuffer[time.Time](capacity)
		for _, t := range old {
			rb.Push(t)
		}
		ring = rb
		w.agentRecentTicks[slug] = ring
	}
	ring.Push(now)
}

// TickAttemptID is the generation identifier for a reactor tick attempt.
// It disambiguates stale completions: CompleteReactorTick is honored only
// when its AttemptID matches the actor's current TickAttemptID, so a late-
// returning timed-out attempt cannot clear a newer attempt's in-flight
// flag. Minted by newTickAttemptID; ephemeral — wiped on LoadWorld with
// the rest of the reactor state.
type TickAttemptID string

// newTickAttemptID mints an opaque generation identifier for a reactor
// tick attempt. Used to disambiguate stale completions: a completion
// command is only honored when its AttemptID matches the actor's current
// TickAttemptID. Implementation is random-hex (same idiom as huddle/scene
// IDs) — sortability isn't required since the comparison is exact.
func newTickAttemptID() TickAttemptID {
	return TickAttemptID("tk-" + randomHex(12))
}

// Defaults applied when WorldSettings hasn't been initialized (e.g. test
// worlds that bypass repo loading and don't seed an Environment). Real
// production settings come from WorldSettings; these exist so the reactor
// is functional in test scaffolds without forcing every test to seed
// settings.
const (
	defaultReactorJitterMin        = 1 * time.Second
	defaultReactorJitterMax        = 4 * time.Second
	defaultReactorEvaluatorCadence = 250 * time.Millisecond
	defaultMaxWarrantAge           = 90 * time.Second
	defaultMaxWarrantsPerActor     = 16
	defaultRateWindow              = time.Minute
	defaultRecentReactorTicksCap   = 32

	// defaultMinReactorTickGap is the per-actor minimum wall-clock gap
	// between reactor ticks when WorldSettings.MinReactorTickGap is unset.
	// A pacing floor independent of the optional per-minute rate cap.
	defaultMinReactorTickGap = 5 * time.Second

	// defaultLaborReplyCadence is the minimum gap between a laboring worker's
	// conversational replies to NPC speech when WorldSettings.LaborReplyCadence
	// is unset (LLM-230). 3m matches the meal/rest dwell cadences: enough to
	// answer a peer without the pre-190 per-line babble, and — being longer than
	// defaultMaxWarrantAge (90s) — a shelved NPC-speech warrant simply ages out
	// mid-window, so she replies to the next FRESH utterance after the window
	// rather than to a stale one.
	defaultLaborReplyCadence = 3 * time.Minute

	// defaultAdmissionBackoff is how far the evaluator pushes an actor's
	// WarrantDueAt when tick admission control turns it away, when
	// WorldSettings.AdmissionBackoff is unset. ≈ the evaluator cadence, so
	// a deferred warrant is re-examined on roughly the next scan.
	defaultAdmissionBackoff = 250 * time.Millisecond

	// Weighted starvation-age fairness for shared-VA tick allocation (LLM-258).
	// The value-or-default helpers (agentRateStarvationReserve etc.) fall back to
	// these when the matching WorldSettings field is unset.
	//
	// defaultAgentRateStarvationReserve: how many of a shared VA's paced slots are
	// held back from chatter for starved producers. 2 of the ~8 a 10/60s limit
	// paces to (80% headroom) leaves 6 for live conversation.
	defaultAgentRateStarvationReserve = 2

	// defaultAgentRateReserveAgeThreshold: how long an actor must have waited since
	// its last served tick before it may claim one of the reserved slots. 45s —
	// long enough that an active conversation (ticking every few seconds) never
	// reaches into the reserve, short enough that a quiet producer claims it well
	// before the hard ceiling.
	defaultAgentRateReserveAgeThreshold = 45 * time.Second

	// defaultAgentRateStarvationCeiling: the hard anti-starvation ceiling. A served
	// actor starved longer than this is admitted unconditionally (the Force-
	// equivalent), bounding worst-case tick latency for an on-shift producer even
	// when the slug is saturated by chatter.
	defaultAgentRateStarvationCeiling = 2 * time.Minute

	// defaultIdleBackstopThreshold is the wall-clock duration an actor
	// must go without a reactor tick before the idle-backstop sweep
	// stamps a WarrantKindIdleBackstop warrant, when
	// WorldSettings.IdleBackstopThreshold is unset. 30 min — engine-
	// injected liveness for actors no other warrant has engaged.
	//
	// The companion sweep-cadence default lives in the cascade package
	// (engine/sim/cascade/idle_backstop.go) since cascade owns the
	// goroutine driver; sim only knows the per-actor criterion.
	defaultIdleBackstopThreshold = 30 * time.Minute

	// Red-need backstop defaults (ZBBS-HOME-363). Base is the first/floor
	// re-warrant gap for a red-need idle actor; the per-actor backoff
	// doubles it each no-progress sweep, capped at max. Max == the idle-
	// backstop default so a permanently-stuck actor's steady-state
	// re-warrant cost never exceeds the idle-backstop rate. The companion
	// sweep-cadence default lives in cascade/red_need_backstop.go.
	defaultRedNeedBackstopBaseDelay = 90 * time.Second
	defaultRedNeedBackstopMaxDelay  = 30 * time.Minute

	// recentlyConsumedTTL / recentlyConsumedCap bound the per-actor
	// recently-consumed source-key set — tryStampWarrant's third dedup
	// path. A consumed key suppresses a delayed duplicate of the same
	// source event for up to the TTL; the cap is a hard ceiling with
	// expired-first-then-oldest eviction (see rememberConsumedSourceKey).
	recentlyConsumedTTL = 5 * time.Minute
	recentlyConsumedCap = 256
)

// sourceKeySet collects the WarrantSourceKeys of the event-sourced
// warrants in list into a set. Returns nil when none are event-sourced;
// a nil in-flight set is the valid "no source keys consumed" state.
// Called at ReactorTickDue emit to record what the attempt consumed.
func sourceKeySet(list []WarrantMeta) map[WarrantSourceKey]struct{} {
	var set map[WarrantSourceKey]struct{}
	for _, m := range list {
		if !m.eventSourced() {
			continue
		}
		if set == nil {
			set = make(map[WarrantSourceKey]struct{})
		}
		set[m.sourceKey()] = struct{}{}
	}
	return set
}

// rememberConsumedSourceKey records key in the actor's recently-consumed
// set with insertion time now, allocating the map lazily. When the set is
// already at recentlyConsumedCap it first sweeps entries older than
// recentlyConsumedTTL, then — if still at cap — evicts the single oldest
// entry by insertion time, before inserting. Called by CompleteReactorTick
// when a terminal status marks a source key as addressed.
func rememberConsumedSourceKey(a *Actor, key WarrantSourceKey, now time.Time) {
	if a.recentlyConsumedSourceKeys == nil {
		a.recentlyConsumedSourceKeys = make(map[WarrantSourceKey]time.Time)
	}
	m := a.recentlyConsumedSourceKeys
	if len(m) >= recentlyConsumedCap {
		cutoff := now.Add(-recentlyConsumedTTL)
		for k, ts := range m {
			if ts.Before(cutoff) {
				delete(m, k)
			}
		}
		for len(m) >= recentlyConsumedCap {
			var oldestKey WarrantSourceKey
			var oldestTS time.Time
			first := true
			for k, ts := range m {
				if first || ts.Before(oldestTS) {
					oldestKey, oldestTS, first = k, ts, false
				}
			}
			delete(m, oldestKey)
		}
	}
	m[key] = now
}
