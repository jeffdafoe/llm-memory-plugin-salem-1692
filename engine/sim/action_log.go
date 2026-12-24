package sim

import (
	"sort"
	"time"
)

// action_log.go — engine-internal append-only audit trail. World-scoped
// in-memory slice of recent agent + engine-source actions, consumed by
// the atmosphere refresh cascade (group-by-actor-by-action since last
// fire) and per-actor narrative consolidation (own + peer rows within
// a recent window). Mirrors v1's agent_action_log pg table at a
// v2-scale-appropriate shape: in-memory only, capped by age and by size,
// happy-path-only.
//
// Storage shape: flat []ActionLogEntry on World. No secondary indices
// — consumers walk the slice with a time-cutoff filter, which at
// Hannah scale (<10 NPCs, low TPS, 48h retention) is microseconds. If
// atmosphere or C2 reads ever measure meaningfully, retrofit
// per-actor / per-huddle indices on the same slice.
//
// Result field deliberately absent — failed/rejected actions don't
// land in the log. v1 logged failures for admin investigation reads
// (which happen against the durable pg projection at cutover, not
// against this in-memory cache). Every entry here is OK by
// construction. Deliberation outcomes (declined / countered pay) are
// their own ActionType values when those handlers port.
//
// No Source field — v2's magistrate role is gone; agent-vs-player-vs-
// engine inferable from ActorID kind via World.Actors lookup.
//
// The actor's name is kept with the entry (ActorName). A traveler and the
// Magistrate are in the world only for a while, so a reader cannot count on
// looking the name up by ActorID later (LLM-1333).
//
// Durability: in-memory only at MVP. The ActionLogSink interface in
// repo.go stays a noop (mem.noopActionLog) — a future cutover will
// wire a pg projection if external admin reads need historical rows.
// Restart-loss is acceptable: atmosphere's last-fire stamp resets on
// restart and consolidation re-snapshots from current state.

// ActionType is the typed enum for entries appended to the action log.
// Open string set — new values land as commit-bearing handlers port.
// Matches the InteractionKind / WarrantKind posture (typed string,
// not free TEXT like v1's column).
type ActionType string

const (
	// ActionTypeSpoke — committed speak tool call. ActorID is the
	// speaker; Text is the full utterance (rune-bounded to
	// MaxSpokenActionLogTextLen, not the tighter MaxActionLogTextLen the
	// other types share, so the PC talk-panel backload renders the whole
	// line); HuddleID is the speaker's huddle at emit time.
	ActionTypeSpoke ActionType = "spoke"

	// ActionTypePaid — committed pay tool call. ActorID is the
	// buyer; Text is the ForText (may be empty); HuddleID is the
	// buyer's huddle at append time (the same-huddle gate guarantees
	// the seller shares it).
	ActionTypePaid ActionType = "paid"

	// ActionTypeConsumed — committed consume tool call. ActorID is
	// the actor that ate; Text is the item kind (with qty prefix
	// when qty > 1); HuddleID is the actor's huddle if any.
	ActionTypeConsumed ActionType = "consumed"

	// ActionTypeDelivered — committed deliver_order tool call.
	// ActorID is the seller (the deliver action is theirs); Text is
	// the item kind (with qty prefix when qty > 1); HuddleID is the
	// seller's huddle at append time.
	ActionTypeDelivered ActionType = "delivered"

	// ActionTypeWalked — arrival at a movement destination. ActorID is
	// the mover; Text is the DESTINATION's DisplayName — the structure or
	// village object the mover walked TO (names a visited shop even when the
	// actor stopped at a loiter slot outside it, and an ObjectVisit well/
	// tree/pile). Empty only for a bare outdoor Position arrival with no
	// nameable place. HuddleID is empty (arrival precedes any encounter-
	// cascade huddle join that may follow).
	ActionTypeWalked ActionType = "walked"

	// ActionTypeDeparted — the inverse of ActionTypeWalked: the mover crossed
	// OUT of a structure footprint mid-walk. ActorID is the mover; Text is the
	// LEFT structure's DisplayName; HuddleID is empty (a departure leaves any
	// huddle behind). Emitted by the locomotion exit seam BEFORE the inside-flip
	// (via ActorLeftStructure) so the central scope stamp lands on the structure
	// being left and a co-present PC's talk-panel backload shows the exit. Renders
	// "<name> leaves the <place>." (httpapi.renderActionLogEntry).
	ActionTypeDeparted ActionType = "departed"

	// ActionTypeTookBreak — committed take_break tool call
	// (ZBBS-HOME-284 #4). ActorID is the actor that stepped away; Text
	// is the model-supplied reason; HuddleID is the actor's huddle at
	// append time (usually empty — a break closes the post).
	ActionTypeTookBreak ActionType = "took_break"

	// ActionTypeStayedOpen — committed stay_open tool call (ZBBS-WORK-387).
	// ActorID is the keeper that committed to staying open late; Text is the
	// model-supplied reason; HuddleID is the keeper's huddle at append time.
	ActionTypeStayedOpen ActionType = "stayed_open"

	// ActionTypeClosedEarly — a keeper left for its own night place late in its
	// shift and is closed for the day (LLM-817). ActorID is the keeper; Text is
	// the work structure's name.
	ActionTypeClosedEarly ActionType = "closed_early"

	// ActionTypeSummoned — a summon messenger delivered a summons to the
	// target (ZBBS-HOME-311). ActorID is the TARGET (the summons is the
	// event that happened to them, not an action they took); Text is the
	// engine-authored delivery line; HuddleID is the target's huddle at
	// delivery time. Engine-sourced, not a tool call — the messenger is a
	// non-VA NPC.
	ActionTypeSummoned ActionType = "summoned"

	// ActionTypeLabored — a worker's accepted solicit_work commitment (LLM-26)
	// completed and the reward transferred from the employer to the worker
	// (labor_settle.go settle-at-completion). ActorID is the WORKER — the labor
	// is theirs and worker-side is the salient economic beat (the broke NPC
	// earning); CounterpartyName is the employer who paid; Amount is the reward
	// coins; HuddleID is the offer's captured huddle (the same-huddle peer
	// filter reaches the employer). Engine-sourced — written by the completion
	// sweep, not a tool call. Only the Completed terminal logs a row;
	// declined/expired/failed move no coins and log nothing, mirroring the
	// accepted-only pay row (LLM-162).
	ActionTypeLabored ActionType = "labored"

	// ActionTypeSolicitedWork — a worker's committed solicit_work that minted a
	// live pending LaborOffer (LLM-213). ActorID is the WORKER (the offer is
	// theirs); CounterpartyName is the employer solicited; Amount is the reward
	// asked; HuddleID is the offer's huddle. Event-sourced off LaborOfferReceived,
	// which SolicitWork emits ONLY on the live-pending path — so the LLM-193
	// affordability auto-decline (which mints then finalizes Declined without
	// emitting the event) logs nothing, mirroring ActionTypeLabored logging only
	// the Completed terminal. No coins move at solicit.
	ActionTypeSolicitedWork ActionType = "solicited_work"

	// ActionTypeOfferedWork — an employer's committed offer_work that minted a
	// live pending offer (LLM-564). ActorID is the EMPLOYER (the offer is
	// theirs), the worker is the counterparty, Amount is the wage offered.
	// Before this type existed both mints logged as ActionTypeSolicitedWork
	// attributed to the worker, so an employer-initiated hire read in the log
	// as the worker having asked — which sent the LLM-564 investigation down
	// the wrong path and would have done the same to anyone counting who asks
	// for work. Same single-row posture as solicited_work: the pair share the
	// offer's HuddleID, so one row reaches both for narrative pickup.
	ActionTypeOfferedWork ActionType = "offered_work"

	// ActionTypeHired — an employer's committed accept_work (LLM-213). ActorID is
	// the EMPLOYER (the hire is theirs); CounterpartyName is the worker taken on;
	// Amount is the agreed reward; HuddleID is the offer's huddle. Event-sourced
	// off LaborOfferAccepted, which AcceptWork emits only when every accept gate
	// passes. No coins move here — the reward settles at completion
	// (ActionTypeLabored).
	ActionTypeHired ActionType = "hired"

	// ActionTypeCollected records coin taken in on the town's behalf rather than
	// into the actor's own purse — the constable collecting the estate rate at a
	// keeper's door — and coin drawn from the town chest (his wage). Amount is
	// the coin, CounterpartyName who it came from ("the town" for the wage), Text
	// what it was for. Written only by estate_rate.go.
	ActionTypeCollected ActionType = "collected"

	// ActionTypeGathered — a committed gather (NPC `gather` tool or PC
	// POST /api/village/pc/gather). ActorID is the gatherer; Text is the
	// harvested item kind (with qty prefix when qty > 1, the same
	// formatItemQty shape as consumed/delivered); CounterpartyName is the
	// source object's display name (Well / berry bush / firewood pile), so
	// the talk-panel line can name where it came from; HuddleID is the
	// gatherer's huddle at append time. Event-sourced off ItemGathered,
	// which both actor kinds emit post-validation (LLM-273).
	ActionTypeGathered ActionType = "gathered"

	// ActionTypeProduced — a keeper's batch was finished (LLM-1538, event-sourced off
	// ProductionCycleCompleted), or a household's own bread was baked. ActorID is the maker; Text and Goods are what was made,
	// the bonus in the number. No HuddleID: a sweep of the engine writes it, and it says
	// nothing about a conversation. Durable {item, qty, inputs, boosters, bonus}:
	// inputs = what the start took, the speed boosters too; no `inputs` key = not known
	// (a batch begun before LLM-1538), an empty list = none needed. boosters = what the
	// finish took (salt, sage). bonus = [{cause, qty}], the cause being the booster's
	// item or a RecipeBoostState (hearth_lit). The last two only when there are any.
	// A tool that only wears (a skillet) is in none of them.
	//
	// For the court and the operator. FEED-ONLY (isFeedOnlyActionType): no villager
	// reads it, and the talk panel has no line for it.
	ActionTypeProduced ActionType = "produced"

	// ActionTypeRepairing — a committed `repair` tool call opened the mending
	// window on a worn business (LLM-354). ActorID is the mender: the owner, or
	// the hired hand mending the employer's business (LLM-271). Text is the
	// business's display name — named, not possessive, so the rendered line stays
	// right for a hired hand; HuddleID is the mender's huddle at append time.
	//
	// Event-sourced off SourceActivityStarted with Kind==SourceActivityRepair —
	// the START of the window, not its completion. The start is where StartRepair
	// has already validated responsibility, co-location, wear, and nails, and
	// where the nails are consumed; the ninety-second window that follows is what
	// an onlooker actually sees. The harvest/refresh starts share the event and
	// are deliberately NOT logged — eating and foraging are the actor's own
	// business, and gather already logs its yield at the mint (ActionTypeGathered).
	//
	// NOT feed-only (contrast ActionTypeOffered): a shopkeeper busy with a hammer
	// is ordinary village awareness, so this reaches the atmosphere digest (via an
	// atmosphereDigestVerbs entry) and the mender's own narrative consolidation
	// like any other beat.
	ActionTypeRepairing ActionType = "repairing"

	// ActionTypeOffered — a buyer's slow-path pay_with_item minted (or renewed,
	// via in_response_to) a PENDING pay-ledger offer (LLM-283, event-sourced off
	// PayOfferReceived). ActorID is the BUYER (the offer is theirs);
	// CounterpartyName is the seller; Amount is the coin offer (0 for a
	// goods-only barter offer); Text is the item summary ("3x milk"); HuddleID is
	// the offer's huddle. Fast-path / auto-match quote-takes never sit pending, so
	// they emit no PayOfferReceived and no offered row — this type marks exactly
	// the offers that wait on a seller decision (the dead-air the feed was
	// missing). Gift offers (give_goods, IsGift) are excluded by the subscriber —
	// they're a one-way flow, not a purchase haggle. FEED-ONLY: the live per-tick
	// NPC consumers (atmosphere digest + narrative consolidation) drop it via
	// isFeedOnlyActionType, and the durable mirror — written for barter tracing
	// — is dropped from dream narration by the distiller (memory-api), so no
	// NPC-facing path (live or dream) sees it; only the Village debugging window.
	ActionTypeOffered ActionType = "offered"

	// ActionTypeDeclined — a seller's decline_pay flipped a pending purchase offer
	// to the Declined terminal (LLM-283, event-sourced off PayWithItemResolved
	// with TerminalState=Declined). ActorID is the SELLER (the decline is theirs);
	// CounterpartyName is the buyer whose offer was declined; HuddleID is the
	// offer's huddle. No coins move. Gift declines (decline_gift, IsGift) are
	// excluded by the subscriber. FEED-ONLY (see ActionTypeOffered).
	ActionTypeDeclined ActionType = "declined"

	// ActionTypeCountered — a seller's counter_pay flipped a pending offer to the
	// Countered terminal (LLM-283, event-sourced off PayCountered). ActorID is the
	// SELLER (the counter is theirs); CounterpartyName is the buyer; Amount is the
	// seller's counter price (CounterAmount, always above the buyer's offer — a
	// non-increasing counter is coerced to an accept and emits no PayCountered);
	// HuddleID is the offer's huddle. FEED-ONLY (see ActionTypeOffered).
	ActionTypeCountered ActionType = "countered"

	// ActionTypeBroughtCase — the constable brought a matter before the
	// magistrates (LLM-695, court.go FileCourtCase). ActorID is the filer; Text is
	// the complaint; CounterpartyName lists the parties. Durable
	// {case_id, parties, complaint}. Reaches the filer's dream so the night
	// records the matter as sent to the court.
	ActionTypeBroughtCase ActionType = "brought_case"

	// ActionTypeRuled — the magistrates' ruling reached a party or the filer
	// (LLM-695, court.go ApplyCourtRuling). One row per recipient; ActorID is the
	// recipient; Text is that recipient's pre-rendered line, ending "The matter is
	// closed."; CounterpartyName is the filer. Durable {case_id, result,
	// complaint, brought_by, parties, words, text, …pay fields}. It is how the
	// night's dream records a matter as closed rather than open.
	ActionTypeRuled ActionType = "ruled"

	// ActionTypeOrderLapsed — a Ready order expired undelivered and its coins
	// settled (LLM-993, order_lapsed.go narrateLapsedOrder): the buyer refunded
	// out of the seller's purse, or a partial-payment deposit forfeit to the
	// seller. One row per party; ActorID is that party; Text is their
	// pre-rendered line; CounterpartyName is the other party. Durable {order_id,
	// item, qty, amount, refunded, deposit, forfeited, counterparty,
	// counterparty_actor_id (a present non-visitor only) or counterparty_visitor
	// (a visitor; LLM-1097), text}, so the
	// night's dream records where the coins went and the magistrates' paired
	// read finds the row. A lodging booking writes booking_lapsed instead.
	ActionTypeOrderLapsed ActionType = "order_lapsed"

	// ActionTypeBookingLapsed — a lodging booking was never taken up by its
	// check-in deadline and lapsed (LLM-1013, booking_lapsed.go
	// narrateLapsedBooking): the guest refunded out of the keeper's purse, or a
	// deposit kept. One row per party; ActorID is that party; Text is their
	// pre-rendered line; CounterpartyName the other party. No HuddleID. Durable {order_id,
	// item, nights, amount, refunded, deposit, forfeited, role, inn,
	// counterparty, counterparty_actor_id (a present non-visitor only) or
	// counterparty_visitor (a visitor; LLM-1097), text}.
	ActionTypeBookingLapsed ActionType = "booking_lapsed"

	// ActionTypeRefunded — DURABLE-ONLY: a lapsed order's coins went back from
	// the seller to the buyer (LLM-1015, coin_record_orders.go recordOrderRefund).
	// ActorID is the seller, who paid the refund; payload {recipient,
	// recipient_actor_id, amount, order_id, item}, the `paid` row's shape. Read by
	// the coin-record boot seed as a CoinPaymentRefund. No ring entry: the
	// order_lapsed beat narrates it.
	ActionTypeRefunded ActionType = "refunded"

	// ActionTypeFarmToolsWorn — the daily farm-upkeep assessment wore out the
	// shovels a farm owner held (LLM-1005, farm_upkeep.go recordFarmToolsWorn).
	// ActorID is the owner; Text is her pre-rendered line
	// (FarmToolsWornNarration). Durable {item, qty, text}, so a stateful
	// owner's day note and dream record the shovels as worn out, not missing.
	ActionTypeFarmToolsWorn ActionType = "farm_tools_worn"

	// ActionTypeSettled — the passive party's side of a settlement the engine
	// made outside that party's turn (LLM-1018, settled.go RecordPassiveSettlement):
	// the holder a carter bought from, the employer of a completed job, the keeper
	// a lodger's night was rebooked with; and the seller of an ordinary sale, a
	// bare pay or an accepted pay-with-item (LLM-1019), whose only other trace is
	// the buyer's `paid` row; and the one who takes a gift (LLM-1419). ActorID is
	// the passive party; Text is their pre-rendered line; CounterpartyName the other
	// party. No HuddleID: the
	// settlement belongs to no conversation. Durable {settlement, counterparty,
	// counterparty_actor_id (non-visitor only), amount, text, …join ids}. Never
	// read by the coin-record seed — the active party's row already counts the
	// coin.
	ActionTypeSettled ActionType = "settled"

	// ActionTypeLaborUnpaid — a finished job the employer could not pay at the
	// completion sweep (LLM-1014, cascade handleLaborUnpaidActionLog): the
	// labor terminal FailedUnavailable with WorkPerformed. One row per party;
	// ActorID is that party (the worker who went unpaid, the employer who could
	// not pay); Text is their pre-rendered line (LaborUnpaidWorkerNarration /
	// LaborUnpaidEmployerNarration); CounterpartyName the other party; Amount the
	// agreed wage in coins, which did NOT move. No HuddleID, like `settled`.
	// Durable {labor_id, role, counterparty, counterparty_actor_id (non-visitor
	// only), amount, duration_min, reward_items, text}. Its own type, not a
	// `settled` row: nothing settled, and both parties are told, not only a
	// passive one. Never read by the coin-record seed — no coin moved.
	ActionTypeLaborUnpaid ActionType = "labor_unpaid"

	// ActionTypeLaborLapsed — a job agreed for the next opening that never began: called
	// off, or one of the two did not come (LLM-1352, labor_lapse.go RecordLaborLapse). One
	// row per party, in the shape of labor_unpaid: ActorID is that party, Text their line,
	// CounterpartyName the other, Amount the agreed coins, which did NOT move. No HuddleID.
	// Durable {labor_id, role, counterparty, counterparty_actor_id, amount, duration_min,
	// outcome, by, why, place, payment, text}. Never read by the coin-record seed.
	ActionTypeLaborLapsed ActionType = "labor_lapsed"

	// ActionTypeLeftNote — a player pinned a note to a door nobody answered
	// (LLM-19, door_note.go LeaveDoorNote). DURABLE-ONLY: ActorID is the author;
	// payload {note_id, structure_id, recipient, text}.
	ActionTypeLeftNote ActionType = "left_note"

	// ActionTypeReadNote — a villager read a note left at their door (LLM-19,
	// door_note.go markDoorNotesRead). ActorID is the reader; Text is the note;
	// CounterpartyName is its author. On the self-action trail, and durable
	// {note_id, from, text, left_at} so the night's dream records it.
	ActionTypeReadNote ActionType = "read_note"

	// ActionTypePCSlept, ActionTypePCWoke, ActionTypePCRoomChanged — a player's
	// character went to bed, woke, or changed room inside a building (LLM-847,
	// pc_trace.go). DURABLE-ONLY audit with no huddle id, so no reader of the
	// table picks them up: they exist to answer "what happened to my character
	// overnight" from SQL. Payloads: slept {structure_id, structure, room_id,
	// room, how, tiredness, wake_cap_at}; woke {reason, from_room_id, from_room,
	// to_room_id, to_room, tiredness, presence_stale}; room_changed
	// {structure_id, structure, from_room_id, from_room, to_room_id, to_room,
	// cause}.
	ActionTypePCSlept       ActionType = "pc_slept"
	ActionTypePCWoke        ActionType = "pc_woke"
	ActionTypePCRoomChanged ActionType = "pc_room_changed"

	// ActionTypeNoticedOmen — a villager found an omen (LLM-843, omen.go): the
	// milk turned, the fire would not hold. ActorID is the witness; Text is what
	// they found (OmenLogText); CounterpartyName is whose omen it was when that
	// is someone else (a hearth stoked by a hired hand). Durable payload {kind,
	// text, subject} so the night's dream and the day notes record it.
	ActionTypeNoticedOmen ActionType = "noticed_omen"

	// ActionTypePlacedWard — a villager put a ward up at home (LLM-897,
	// ward_household.go): the horseshoe over the door. ActorID is the villager;
	// Text is what they did (WardLogText). Durable payload {item, text} so the
	// night's dream records it. Players' wards write no row.
	ActionTypePlacedWard ActionType = "placed_ward"
)

// isFeedOnlyActionType reports whether t is a type that no villager may read. Two
// groups: the pay-ledger negotiation beats (offered / declined / countered, LLM-283)
// and a finished batch (produced, LLM-1538). They show in the operator's views (the
// Village tab, /umbilical/actions) but are filtered OUT of every LIVE, in-memory
// NPC-facing consumer of the ring: the atmosphere activity digest
// (buildVillageContextActivityDigest) and the per-actor narrative consolidation
// (snapshotEventsForActor / actorHasEventSince). The self-action trail of the prompt
// has a list of the types it shows (perception.selfActionTrailTypes) and these are not
// in it.
//
// The OTHER NPC-facing path, the durable agent_action_log rows that feed the day note
// and the dream, is gated separately in memory-api (NarrateEvent in its
// go/server/internal/sim leaves these kinds out), because this guard only sees the
// in-process ring. To show one of them to villagers is a separate, deliberate
// decision. Single source of truth, so a new type of this sort can't silently leak
// into one of the live consumers.
func isFeedOnlyActionType(t ActionType) bool {
	switch t {
	case ActionTypeOffered, ActionTypeDeclined, ActionTypeCountered, ActionTypeProduced:
		return true
	default:
		return false
	}
}

// ActionLogEntry is one row in the in-memory action log. Carries the
// minimum the in-engine consumers (atmosphere digest + C2
// consolidation) need; see the package doc for what's dropped vs v1's
// pg schema and why.
//
// CounterpartyName + Amount are NOT consumed by the in-engine readers
// (atmosphere counts by ActionType; C2 reads only Text). They exist
// solely for the PC talk-panel renderer (ZBBS-WORK-377,
// httpapi.renderActionLogEntry), which narrates paid/delivered beats to
// the human player and needs the recipient + coin amount — neither of
// which is recoverable from the snapshot at render time (the snapshot
// holds the acting actor, not the counterparty, and the amount is a
// transaction fact that lives nowhere else). Both are scalar, so the
// snapshot clone (CloneActionLogEntry) stays a plain value copy and the
// ring stays cheap. Text is left structurally unchanged so the C2
// consolidation prompt the NPCs' memory is built from is unaffected.
type ActionLogEntry struct {
	// Seq is the append sequence — strictly increasing, world-scoped,
	// assigned by AppendActionLogEntry (ZBBS-WORK-399). It exists because
	// OccurredAt is only approximately monotonic and can collide within a
	// world-goroutine batch: cursor-style readers (the Village activity
	// feed) page by Seq, which is collision-free and total-ordered by
	// construction. Slice order == Seq order (tail-append only; compaction
	// preserves order). Resets each boot with the rest of the log.
	Seq     uint64
	ActorID ActorID
	// ActorName is what the actor was called at that moment, stamped by
	// AppendActionLogEntry. A reader that shows the entry uses this name, also when
	// the actor has another one now: a line must not change when he is renamed or
	// leaves. Empty when the actor was not in the world, or had no name.
	ActorName  string
	OccurredAt time.Time
	ActionType ActionType
	Text       string   // freeform, rune-bounded at write time
	HuddleID   HuddleID // "" for outdoor / pre-huddle / non-huddle actions

	// StructureID / RoomID are the actor's conversational scope AT ACTION
	// TIME, stamped centrally by AppendActionLogEntry (ZBBS-HOME-437):
	// structure = the inside-or-loiter-pin scope (conversationalScopeStructure),
	// room = the private/staff subspace or 0 for public (audienceRoomScope).
	// They exist so the talk-panel backload can show a huddle-less PC what was
	// recently said in the room it is standing in — the huddle key alone
	// cannot, because huddles conclude and their ids stop resolving. Zero
	// values for actors out of any scope (open ground).
	StructureID StructureID
	RoomID      RoomID

	// DestStructureID is the structure an ActionTypeWalked entry walked TO —
	// the destination the mover aimed at, not the scope it ended up standing in
	// (ArrivalDestinationStructure). Empty for every other ActionType and for an
	// arrival with no structure destination (an ObjectVisit at a well, a bare
	// outdoor Position).
	//
	// It exists because StructureID above CANNOT answer "which business did this
	// trip go to" for the case that matters most: conversationalScopeStructure
	// blanks the outdoor loiter scope of a SHUT structure (loiterScopeConversable,
	// LLM-359), so a walk to a keeperless shop stamps StructureID "" — exactly the
	// trip the shut-business trail needs to name. Keying off the destination also
	// makes the trail independent of loiter-pin geometry: LLM-463 broke when a
	// per-instance loiter_offset moved the Tavern's pin out of its footprint, so
	// arrivals stopped reading as "inside" and the scope stamp started coming back
	// empty, with no code change and no test to catch it.
	//
	// Deliberately NOT falling back to StructureID when this is empty: that field
	// means "what scope was the actor in", not "where was this trip going", and
	// consulting it is the bug. No rollout gap follows from that — the action log is
	// in-memory and rebuilt from scratch each boot (see Seq above), so no row
	// predating this field ever reaches a reader.
	DestStructureID StructureID

	// CounterpartyName is the other party in a two-sided action: the
	// seller for ActionTypePaid, the buyer for ActionTypeDelivered, the
	// employer for ActionTypeLabored. Empty when the counterparty has no
	// display name (the renderer falls back to a counterparty-less phrasing
	// rather than show a raw id). Unset for all other ActionTypes.
	CounterpartyName string
	// Amount is the coins of a payment, an offer, a counter or a job (whole coins).
	// Zero means "no coins to show": the renderer omits it, and the deal may be in
	// goods (PayItems).
	Amount int

	// PayItems are the goods that go with Amount, or stand in its place: what the
	// payer handed over (ActionTypePaid, LLM-374), what a buyer offers or a seller asks
	// for (ActionTypeOffered, ActionTypeCountered), and the pay in goods for a job
	// (ActionTypeSolicitedWork, ActionTypeOfferedWork, ActionTypeHired,
	// ActionTypeLabored; LLM-1439). Empty for a deal in coins. A renderer names both,
	// or a deal in coins and goods reads as coins alone.
	PayItems []ItemKindQty

	// Goods is what the entry is about, when that is goods: what a payment or an offer
	// was for, what was delivered, eaten or gathered. Text says the same as the engine
	// stores it ("5x flour"), and the durable `paid` row's `for` is parsed in that form
	// (BoughtInWords), so Text keeps it. A reader who shows the entry to a villager or a
	// player uses ForWords (LLM-1425, LLM-1429). What the payer gave is in PayItems.
	Goods []ItemKindQty

	// IsGift marks an ActionTypePaid entry that is an accepted gift of goods
	// (LLM-1412). PayItems holds what was given and Text is empty, because nothing
	// was bought; a reader must say "gave", not "paid".
	IsGift bool

	// ByCourtOrder marks an ActionTypePaid entry that a court ruling ordered. Its Text
	// says who gave the order ("by order of the Magistrate"), not what was bought, so a
	// reader must not put "for" before it, as it does for goods (LLM-1334).
	ByCourtOrder bool

	// PanelLine is the whole line the talk panel shows for this entry, for the few
	// whose Text is written for another reader and reads wrong there (LLM-1333).
	// Only the court sets it: on the payment that a ruling orders ("X pays Y 12 coins, by
	// order of the Magistrate."), on the first of its `ruled` entries, as the one line for
	// the village, and on a case that is brought. Text stays what memory and prompts read.
	PanelLine string
}

// ForWords is Goods in the words of the catalog: "5 sacks of flour and 1 cut of meat".
// It is Text when the entry has no goods (a payment for "a night's lodging", the place
// somebody walked to, a player's own words). kinds is the item catalog, of the world or
// of a snapshot.
func (e ActionLogEntry) ForWords(kinds map[ItemKind]*ItemKindDef) string {
	if goods := countedGoods(kinds, e.Goods); len(goods) > 0 {
		return joinWithAnd(goods)
	}
	return e.Text
}

// MaxActionLogTextLen bounds the Text field at write time for every
// action type EXCEPT ActionTypeSpoke. Same value as MaxSalientFactTextLen
// — both feed the LLM and share a per-token-budget concern.
const MaxActionLogTextLen = MaxSalientFactTextLen

// MaxSpokenActionLogTextLen is the wider bound for ActionTypeSpoke rows.
// A spoken line is player-facing: the PC talk-panel backload renders it
// verbatim (httpapi.renderActionLogEntry), so clipping it to the 220-rune
// MaxActionLogTextLen budget cut long utterances off mid-word in the panel
// history (the live npc_spoke frame already carries the full text, so only
// the history backload showed the clip). Set to the utterance's own
// upstream validation bound, so the ring stores exactly what the speak
// handler accepted. The one LLM-facing reader of this text — the C2
// narrative/soul consolidation (cascade.buildSoulDaySnapshot) — is
// count-capped (NarrativeEventsLimit) and typical utterances fall well
// under 220, so the wider bound only lengthens genuinely long lines, which
// are the ones truncation was losing in both the panel and the NPC's own
// memory. Mirrors handlers.MaxSpeakTextChars — a separate sim-package
// constant to avoid a sim→handlers import cycle.
const MaxSpokenActionLogTextLen = 1000

// DefaultActionLogRetention is the fallback for
// WorldSettings.ActionLogRetention when unset. 48h covers atmosphere's
// 4h refresh interval with comfortable headroom and consolidation's
// expected 24h window cleanly. Tunable via settings for dev / staging
// to drop closer to the sweep cadence.
const DefaultActionLogRetention = 48 * time.Hour

// MaxActionLogEntries is the action log's size limit, beside its age limit.
// The village writes about 70 entries an hour, so 48 hours is about 3,300.
const MaxActionLogEntries = 10_000

// actionLogTrimTarget is the size a full log is cut to. The gap below the limit
// means a trim runs once per thousand appends, not on every one.
const actionLogTrimTarget = MaxActionLogEntries - 1_000

// trimActionLog cuts a full log to at most keep entries, in a new slice. Each
// actor keeps its newest entries up to an equal share, so an actor who fills the
// log loses its own old entries and the quieter actors' history stays.
func trimActionLog(log []ActionLogEntry, keep int) []ActionLogEntry {
	excess := make(map[ActorID]int)
	for _, e := range log {
		excess[e.ActorID]++
	}
	// The largest share whose total fits: the first n where n+1 does not.
	share := sort.Search(keep, func(n int) bool {
		total := 0
		for _, count := range excess {
			total += min(count, n+1)
		}
		return total > keep
	})
	for id := range excess {
		excess[id] -= share
	}
	kept := make([]ActionLogEntry, 0, keep)
	for _, e := range log {
		if excess[e.ActorID] > 0 {
			excess[e.ActorID]--
			continue
		}
		kept = append(kept, e)
	}
	return kept
}

// CloneActionLogEntry is a value-copy. The struct has no nested
// pointers or maps today, so a plain dereference suffices. Kept as a
// named helper so the republish path uses the same idiom as the other
// clone helpers — if a field grows that requires deep-copy (a slice
// or map payload), this is the single chokepoint to update.
func CloneActionLogEntry(e ActionLogEntry) ActionLogEntry {
	return e
}

// publishedActionLog returns the log for a Snapshot without copying it, because
// republish runs after every command. Sharing is safe: the world only appends
// past the length a snapshot sees, and compaction and trimming build a new
// slice. An entry must never be changed in place. The third index caps the
// slice, so a reader that appends to it gets its own copy. Returns nil for an
// empty log so the snapshot's field matches an unset slice exactly.
func publishedActionLog(log []ActionLogEntry) []ActionLogEntry {
	if len(log) == 0 {
		return nil
	}
	return log[:len(log):len(log)]
}
