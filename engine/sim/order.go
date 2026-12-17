package sim

import (
	"context"
	"log"
	"math"
	"slices"
	"time"
)

// TerminalOrderSink is the synchronous durable-write target for Order
// terminal transitions. Implementations write the post-flip Order to
// the durable store and return any error. This sink IS allowed to block
// the world goroutine — the design intent is write-through-then-prune
// (Slice 6): the world commits the durable state before pruning the
// in-memory entry from World.Orders, so a crash between the two leaves
// the order durable in pg and dropped from memory on the next restart
// via the Ready+Pending-only LoadAll filter.
//
// Failure mode: on a non-nil error, the caller (finalizeOrderTerminal)
// logs and SKIPS the prune. The in-memory Order stays at its terminal
// state; the next checkpoint SaveSnapshot reconciles pg with the
// in-memory shape. Brief divergence window is acceptable since the
// OrderDelivered / OrderExpired event has already fired and any
// narrative subscribers have observed the transition.
//
// Wiring: optional. The default is no sink installed (w.terminalOrderSink
// == nil), which preserves the legacy behavior of letting terminal
// entries accumulate in w.Orders until restart. Tests that don't need
// the prune behavior simply don't install a sink. Production wires the
// pg impl via SetTerminalOrderSink before LoadWorld so the LoadWorld-
// time restartExpirePendingOrders pass also write-through-prunes.
type TerminalOrderSink interface {
	WriteTerminal(ctx context.Context, o *Order) error
}

// OrderlessSettlementSink is the synchronous durable-write target for
// accepted pay-ledger settlements that mint no Order: consume_now
// (eat-here) singles and bundle quote-takes (LLM-101). Order-minting
// settlements reach pay_ledger via the checkpoint upsert +
// TerminalOrderSink; without this sink the order-less ones never
// persisted at all, so the price-book restart seed (LoadRecentPrices)
// dropped every eat-here price on every engine restart (LLM-246).
//
// at is the accept time, passed explicitly: the slow accept path stamps
// entry.ResolvedAt only AFTER commitPayTransfer (the caller) returns,
// so the entry's own timestamp can't be trusted at write time.
//
// Same blocking + failure posture as TerminalOrderSink: one row, one
// statement, allowed to block the world goroutine; on error the caller
// logs and continues — the settlement already committed in memory and
// the durable row is price-history/audit data, not authoritative state.
//
// Wiring: optional, nil by default (harness worlds settle in-memory
// only). Production wires pg's OrdersRepo via SetOrderlessSettlementSink.
type OrderlessSettlementSink interface {
	WriteOrderlessSettlement(ctx context.Context, e *PayLedgerEntry, at time.Time) error
}

// Order is the post-acceptance fulfillment state machine for take-away
// pay-with-item transactions (Phase 3 PR S6). Created in
// `commitPayTransfer`'s !ConsumeNow branch when AcceptPay commits a
// take-home offer; closed when the seller invokes the `deliver_order`
// tool to atomically hand the goods to the buyer/consumers.
//
// Architecture context (ledger-substrate § 2):
//
//   - PayLedger (PR S4) owns offer→accept. Terminates at PayLedgerStateAccepted.
//   - Order (this file) owns post-acceptance fulfillment. Stock stays in
//     seller's inventory between accept and deliver; coins moved at accept.
//   - The split exists so the seller has narrative agency in the moment of
//     handover — "slides the bowl across," "hands over the horseshoe" — and
//     so future craft items with real lead time (hours_per_unit > 0) have
//     a state to sit in while the work happens. v1 parity: see v1's
//     engine/order_fulfillment.go for the original rationale.
//
// ConsumeNow=true offers (eat-on-the-spot) do NOT mint an Order — they
// transfer goods + satisfy needs at accept time. Order is the !ConsumeNow
// path only.

// OrderID is the engine-minted per-run identifier for an Order. uint64
// to match QuoteID/LedgerID/EventID pattern (LLM-readback friendly,
// monotonic, no collision concerns within a single world's lifetime).
type OrderID uint64

// OrderState is the macro-state of an Order. Three values:
//
//   - OrderStateReady — initial state at creation, awaiting deliver_order.
//
//   - OrderStateDelivered — terminal happy path; goods transferred.
//
//   - OrderStateExpired — terminal safety-net; the deadline elapsed at Ready
//     without a successful deliver_order call. Goods stay in the seller's
//     inventory (they never moved), but the buyer's coins ARE refunded
//     (ZBBS-HOME-403 — reversed in flipOrderTerminal); a stuck order should
//     not leave the buyer charged for goods they never received. Still signals
//     a fulfillment miss worth admin attention.
//
//   - OrderStateClosedByCourt — terminal; the magistrates ordered the seller to
//     pay the buyer (LLM-1266), and that payment takes the place of the order.
//     No coin and no goods move when it closes: the court's sum is the whole
//     settlement, so the order must not lapse later and refund a second time.
//
// Pending state (for craft items with lead time) is intentionally deferred
// — every Order today goes straight to Ready at creation. Withdrawn state
// (buyer cancellation of a paid order) is deferred to a future refund
// flow. Add new states as those subsystems land.
type OrderState string

const (
	OrderStateReady     OrderState = "ready"
	OrderStateDelivered OrderState = "delivered"
	OrderStateExpired   OrderState = "expired"
	// OrderStateClosedByCourt — persisted as fulfillment_status 'closed_by_court'.
	OrderStateClosedByCourt OrderState = "closed_by_court"
)

// IsTerminal reports whether the state is a terminal one (Delivered, Expired
// or ClosedByCourt). Callers should use this rather than enumerating terminal
// values directly so adding a future terminal (e.g. Withdrawn) is a
// one-line change.
func (s OrderState) IsTerminal() bool {
	return s == OrderStateDelivered || s == OrderStateExpired || s == OrderStateClosedByCourt
}

// Order is the per-transaction post-acceptance fulfillment record. Lives
// in World.Orders keyed by OrderID. Cloned via CloneOrder at the snapshot
// + mem-repo boundary; persisted at checkpoint time via OrdersRepo.
//
// Self-contained: all fields needed for perception render + deliver_order
// validation are on the struct, so the world goroutine doesn't need to
// chase the PayLedger entry on every read. LedgerID is retained as a
// back-reference for admin trace and event-log lineage but isn't required
// for any hot read path.
//
// Multi-consumer group orders are ONE Order with len(ConsumerIDs) > 1.
// At deliver time, `transferItem` fires per consumer atomically (all or
// none). Buyer is normalized into ConsumerIDs[0] when no explicit
// consumers were given at pay time (implicit "buyer is the consumer").
type Order struct {
	ID          OrderID
	State       OrderState
	BuyerID     ActorID
	SellerID    ActorID
	Item        ItemKind
	Qty         int // per-consumer count; total goods = Qty * len(ConsumerIDs)
	Amount      int // coin total (full agreed price); a partial-payment commission pays Deposit now and the balance at deliver_order — LLM-357
	ConsumerIDs []ActorID

	// Deposit is the coin actually charged to the buyer at accept. LLM-357
	// partial-payment commissions: the buyer pays Deposit up front and the
	// balance (Amount - Deposit) settles as a coin↔goods swap at deliver_order.
	// Zero is the "full prepay" sentinel — every non-commission order and a
	// full-prepay commission leaves it zero (the whole Amount was charged at
	// accept). Read it through orderAmountPaidAtAccept / orderBalanceDue rather
	// than directly. Persisted so a deposit obligation survives restart.
	Deposit int

	// PayItems are the goods the buyer paid WITH, carried over from the accepted
	// PayLedger entry (LLM-493). Empty for an ordinary coin purchase.
	//
	// The Order does not USE this — it exists so the value reaches pay_ledger's
	// pay_items column, which is what lets the boot-time price seed apply the same
	// barter guard as the live subscriber. Without it the two ingestion paths
	// disagree and a restart re-imports mixed coin+goods settlements the live path
	// declined (LLM-285's invariant). The orderless-settlement writer takes a
	// *PayLedgerEntry directly and needs no equivalent.
	//
	// Amount above is the COIN total only; a mixed settlement's real price is
	// Amount plus these goods, which is exactly why such a settlement cannot teach
	// a coin rate.
	PayItems []ItemKindQty

	// LedgerID back-references the originating PayLedger entry. Used by
	// InteractionDelivered fact text + admin replay; not part of any
	// validation path.
	LedgerID LedgerID

	CreatedAt   time.Time  // = pay-accept time
	DeliveredAt *time.Time // set on transition to Delivered

	// ReadyBy is the date the order becomes deliverable — for lodging, the
	// buyer's check-in date (advance booking; ZBBS-HOME-403). Materialized as
	// midnight UTC of a calendar date (the DATE round-trip convention; see
	// repo/pg/orders.go). Defaults to the creation date for an ordinary /
	// same-day order, so a non-lodging take-home order's ReadyBy == today and
	// the perception split treats it as ready-now. Drives the lodging room
	// grant window (ComputeLodgerUntil) and the lodging ExpiresAt below.
	ReadyBy time.Time

	// ExpiresAt is the deadline past which the sweep flips Ready→Expired (and
	// refunds — ZBBS-HOME-403). For an ordinary take-home order it is
	// CreatedAt + WorldSettings.OrderTTL; for a lodging order it is the
	// check-in deadline derived from ReadyBy (the morning after the booked
	// night), so a future booking survives until it is actually due rather
	// than expiring on the 10-minute takeaway TTL.
	ExpiresAt time.Time

	// GoodsReadyAt is when the seller came to hold all the goods for this order
	// (LLM-1362; markFinishedOrders). nil while it is not made, and again if the
	// goods are used up before the handover. Saved, so a restart does not take the
	// order for newly finished and move ExpiresAt a second time.
	GoodsReadyAt *time.Time

	// AgreedExpiresAt is the deadline the order was placed with, kept when finishing
	// it moved ExpiresAt (LLM-1362). Until word reaches the buyer, their line goes by
	// this one: a deadline that moved by itself would tell them the goods are made.
	AgreedExpiresAt *time.Time

	// WordGivenAt is when a messenger told the buyer that the order is ready
	// (LLM-1362). The buyer's order line changes on this, never on GoodsReadyAt:
	// they know only what they were told. Saved, because the line stays until they
	// collect.
	WordGivenAt *time.Time

	// ErrandOut, ErrandFailed and ErrandFailedAt mirror the order's messenger
	// errand for perception (order_errand.go). In memory only, like the errand: a
	// restart drops it, and the seller can send again.
	ErrandOut      bool
	ErrandFailed   OrderErrandFailure
	ErrandFailedAt time.Time

	// notNeeded marks a wright's service order closed because its job went away
	// (LLM-1092: the owner mended a degraded business himself), not because time
	// ran out. Set only inside the same command that flips the order Expired, so it
	// is never persisted: it only picks the words the lapse notice uses.
	notNeeded bool

	// byMessenger marks an order a messenger handed over for the seller (LLM-1362).
	// Set only inside the command that flips the order Delivered, like notNeeded: it
	// only rides the OrderDelivered event.
	byMessenger bool
}

// CloneOrder deep-copies an Order. ConsumerIDs slice is copied (Order
// retains exclusive ownership of its slice); DeliveredAt *time.Time is
// re-pointed so callers can mutate the original without affecting the
// clone. Used at every Snapshot republish and OrdersRepo Seed/SaveSnapshot
// boundary.
func CloneOrder(o *Order) *Order {
	if o == nil {
		return nil
	}
	cp := *o
	if o.ConsumerIDs != nil {
		cp.ConsumerIDs = make([]ActorID, len(o.ConsumerIDs))
		copy(cp.ConsumerIDs, o.ConsumerIDs)
	}
	if o.DeliveredAt != nil {
		t := *o.DeliveredAt
		cp.DeliveredAt = &t
	}
	cp.GoodsReadyAt = copyTimePtr(o.GoodsReadyAt)
	cp.AgreedExpiresAt = copyTimePtr(o.AgreedExpiresAt)
	cp.WordGivenAt = copyTimePtr(o.WordGivenAt)
	return &cp
}

// OrderTTLDefault is the default time-to-live for an Order at Ready
// before the sweep flips it to Expired. Long enough that normal
// seller-tick activity delivers many times over; short enough that
// "stuck order >10min" surfaces as a meaningful admin signal.
// Overridable via WorldSettings.OrderTTL.
const OrderTTLDefault = 10 * time.Minute

// OrderSweepCadenceDefault is the default cadence at which the order
// aging sweep evaluates open orders for expiry. Matches the scene-quote
// + pay-ledger sweep cadences (60s) so an admin tuning any of them sees
// one mental model. Overridable via WorldSettings.OrderSweepCadence.
const OrderSweepCadenceDefault = 60 * time.Second

// effectiveOrderTTL resolves the per-world setting against the package
// default. A zero or negative value in Settings falls back to the
// package default — same pattern as effectivePayLedgerTTL.
func effectiveOrderTTL(s WorldSettings) time.Duration {
	if s.OrderTTL > 0 {
		return s.OrderTTL
	}
	return OrderTTLDefault
}

// effectiveOrderSweepCadence resolves the per-world setting against
// the package default. Same shape as effectivePayLedgerSweepCadence.
func effectiveOrderSweepCadence(s WorldSettings) time.Duration {
	if s.OrderSweepCadence > 0 {
		return s.OrderSweepCadence
	}
	return OrderSweepCadenceDefault
}

// orderDateUTC returns midnight UTC of the calendar date that `at` falls on in
// loc. ReadyBy is a DATE conceptually (ready_by column), round-tripped from pg
// as midnight UTC; building it this way keeps the in-memory ReadyBy
// byte-identical to the value reloaded after a restart and sidesteps the
// session-TZ ::date truncation drift the v1 perception code worked around.
// ZBBS-HOME-403.
func orderDateUTC(at time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	local := at.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// orderExpiresAt resolves an Order's ExpiresAt at creation. A lodging order's
// expiry is the check-in deadline — the morning after the booked night
// (ComputeLodgerUntil(readyBy, 1, checkOutHour)) — so a future booking survives
// until it is actually due rather than lapsing on the short takeaway TTL, and a
// same-day booking still gets the overnight window before it expires (and
// refunds, ZBBS-HOME-403). Every other order keeps the flat OrderTTL from
// creation; physical take-home is delivered in the same tick anyway, so its TTL
// is only a defensive backstop.
func orderExpiresAt(w *World, item ItemKind, readyBy, at time.Time) time.Time {
	if itemHasCapability(w, item, "lodging") {
		return ComputeLodgerUntil(readyBy, 1, w.Settings.LodgingCheckOutHour, w.Settings.Location)
	}
	return at.Add(effectiveOrderTTL(w.Settings))
}

const (
	// CommissionOrderSlack scales a made-to-order commission's base forge time
	// (CycleDurationSeconds — WORK seconds accrued only at the post) into a
	// wall-clock Ready window, since the keeper also serves guests, sleeps, and
	// walks between batches. Generous by design: refund-on-expiry (ZBBS-HOME-403)
	// makes an under-estimate non-catastrophic — the buyer is made whole — so we
	// err long rather than expire a commission the keeper was still working on.
	CommissionOrderSlack = 4
	// CommissionOrderGrace pads the window on top of the scaled forge time so
	// even a quick recipe leaves room to forge and rendezvous before the sweep.
	CommissionOrderGrace = time.Hour
	// CommissionOrderWindowFloor is the minimum a commission stays Ready
	// regardless of how fast the recipe is.
	CommissionOrderWindowFloor = 2 * time.Hour
	// CommissionOrderWindowMax caps the derived window so a malformed recipe (an
	// absurd rate) can't overflow the duration arithmetic in
	// commissionOrderExpiresAt. A week is far beyond any real forge; the
	// refund-on-expiry safety net makes an over-long clamp harmless.
	CommissionOrderWindowMax = 7 * 24 * time.Hour
)

// commissionOrderExpiresAt sizes the Ready window for a made-to-order commission
// (LLM-338) from the recipe's forge lead time, floored and padded (see the
// Commission* constants). Unlike a normal take-home Order — delivered in the
// same tick, so its 10-minute OrderTTL never matters — a commission sits Ready
// while the keeper forges the good, so it needs a window that outlasts the
// batch. A missing / rate-less recipe (shouldn't reach here — isCommissionOrder
// gates on makeableRecipe) yields a zero lead time and falls to the floor.
//
// units is how many of the good the keeper must still forge before this order
// can be handed over (commissionUnitsToForge): the lead time is one cycle per
// batch those units need, so a five-shovel commission gets five shovels' worth
// of forge time, not one (LLM-992). units below 1 counts as 1.
func commissionOrderExpiresAt(w *World, item ItemKind, units int, at time.Time) time.Time {
	recipe := w.Recipes[item]
	seconds := CycleDurationSeconds(recipe)
	if seconds <= 0 {
		// No / rate-less recipe (shouldn't reach here — isCommissionOrder gates on
		// makeableRecipe). Fall to the floor rather than compute from zero.
		return at.Add(CommissionOrderWindowFloor)
	}
	perBatch := recipeBatchQty(recipe)
	batches := int64(1)
	if units > perBatch {
		// Ceiling division without units+perBatch-1, which overflows when a
		// corrupt reservation saturated units to MaxInt.
		batches = int64(units / perBatch)
		if units%perBatch != 0 {
			batches++
		}
	}
	// Guard the arithmetic: cap the lead before scaling so a malformed recipe
	// (an absurd rate) or an absurd unit count can't overflow int64 in
	// time.Duration(seconds*batches)*Second*Slack.
	maxLeadSeconds := int64(CommissionOrderWindowMax / time.Second / CommissionOrderSlack)
	if seconds > maxLeadSeconds/batches {
		return at.Add(CommissionOrderWindowMax)
	}
	window := time.Duration(seconds*batches)*time.Second*CommissionOrderSlack + CommissionOrderGrace
	if window < CommissionOrderWindowFloor {
		window = CommissionOrderWindowFloor
	}
	// The guard above budgets the forge time and slack but not the grace, so a
	// lead right at the cap would otherwise overshoot it by the grace.
	if window > CommissionOrderWindowMax {
		window = CommissionOrderWindowMax
	}
	return at.Add(window)
}

// commissionUnitsToForge is how many of item the seller must still make before
// the newest commission for it can be delivered: every unit his Ready orders
// for that good have reserved (the new commission included, so call it after
// the order is minted) less what he already holds. Earlier orders take the
// stock first, so a commission booked behind others waits for their units too.
// Never below 1: a commission is minted only for a shortfall.
//
// MUST run on the world goroutine (reads w.Orders).
func commissionUnitsToForge(w *World, seller *Actor, item ItemKind) int {
	reserved := outstandingReadyOrderQty(w, seller.ID, item)
	if reserved == math.MaxInt {
		// Saturated (corrupt or absurd reservations): subtracting stock from the
		// clamped total could undercount, so take the longest window instead.
		return math.MaxInt
	}
	units := reserved - seller.Inventory[item]
	if units < 1 {
		return 1
	}
	return units
}

// finalizeOrderTerminal flips an Order to a terminal state, stamps the
// terminal timestamps, emits the matching event, and (when a sink is
// installed) write-through-prunes the entry from World.Orders. Shared
// by the happy-path DeliverOrder commit and the safety-net order sweep.
//
// MUST be called from inside a Command.Fn (world goroutine). The
// caller is responsible for any pre-flip validation (e.g. DeliverOrder
// re-validates the 7-gate matrix before calling); finalizeOrderTerminal
// trusts that the transition is legal.
//
// terminal must be a real terminal state (OrderStateDelivered or
// OrderStateExpired). For Delivered, DeliveredAt is stamped (the
// caller has already done the per-consumer transferItem calls).
// For Expired, no goods move (they never left the seller) but the
// buyer's coins are refunded (ZBBS-HOME-403, in flipOrderTerminal).
//
// Slice 6 write-through-then-prune (active only when a non-nil
// TerminalOrderSink is wired): after the existing event emit, the
// post-flip Order is written to the durable store via the sink. On
// success, the entry is deleted from w.Orders. On error, the entry
// stays in w.Orders at its terminal state; the next checkpoint
// SaveSnapshot reconciles pg with the in-memory shape. Without a
// sink installed (typical for unit tests, and for the period before
// main.go wires the pg sink), this function preserves the legacy
// no-prune behavior so existing tests still pass.
func finalizeOrderTerminal(w *World, o *Order, terminal OrderState, at time.Time) {
	if o == nil || !terminal.IsTerminal() {
		return
	}
	if !flipOrderTerminal(w, o, terminal, at) {
		// Already terminal (or invalid) — nothing flipped, so nothing to
		// persist or prune. Guards against a double sink-write / double prune.
		return
	}

	// ZBBS-HOME-403: an Expired transition refunds the buyer's coins in
	// flipOrderTerminal (in-memory only). Persisting the terminal eagerly via
	// the sink while the refunded coins land only at the next actor checkpoint
	// would let a crash between the two strand the buyer — the order durably
	// 'expired' (so restart's Ready/Pending-only LoadAll won't reload and
	// re-expire it), the coins not yet returned. So skip the write-through for
	// Expired and let the next checkpoint persist the terminal status and the
	// refunded balances atomically (orders + actors SaveSnapshot share one
	// checkpoint Tx). The retained terminal entry is the same "bloat, not data
	// loss" the no-sink path already tolerates: SaveSnapshot upserts it as
	// 'expired' and LoadAll's filter drops it on the next restart.
	if terminal == OrderStateExpired {
		return
	}
	// LLM-1266: a court close is the same case. The court's payment moved the
	// purses in memory and the case is saved at the next checkpoint, so the
	// closed order is saved with them. A crash before that checkpoint reloads
	// the order Ready and the case pending, and the ruling's recovery closes the
	// order again.
	if terminal == OrderStateClosedByCourt {
		return
	}

	// A checked-in room is the same case (LLM-1119): the guest's room grant lands
	// at the next actor checkpoint, so the two are saved together and a crash in
	// between brings the booking back with the room still to hand over.
	if itemHasCapability(w, o.Item, "lodging") {
		return
	}

	// Slice 6: write-through + prune. Skip entirely when no sink is
	// installed (legacy no-prune behavior; tests, pre-cutover builds).
	sink := w.terminalOrderSink
	if sink == nil {
		return
	}
	if err := sink.WriteTerminal(w.LifecycleContext(), o); err != nil {
		// Log and leave the entry in w.Orders at its terminal state.
		// Brief memory-vs-pg divergence resolves at next checkpoint;
		// the OrderDelivered/OrderExpired event has already fired so
		// narrative subscribers aren't re-notified on the next run.
		log.Printf("sim/order: terminal write-through for order %d (%s) failed: %v",
			o.ID, terminal, err)
		return
	}
	delete(w.Orders, o.ID)
}

// flipOrderTerminal flips an Order to a terminal state, stamps the
// terminal timestamps, and emits the matching OrderDelivered/OrderExpired
// event — WITHOUT the durable sink write-through or the in-memory prune
// that finalizeOrderTerminal performs.
//
// Use this when the durable pay_ledger row is NOT yet persisted at flip
// time — specifically the same-tick mint-then-deliver path (ZBBS-HOME-398
// immediate handover): the order is born at accept and delivered in the
// same command, so no checkpoint has INSERTed its row yet and the eager
// WriteTerminal UPDATE would no-op (0 rows) and log an error on every
// purchase. Leaving the terminal Order in w.Orders lets the next checkpoint
// SaveSnapshot persist it as 'delivered' (BuildCheckpointSnapshot copies the
// whole map; the LoadAll restart filter is Ready+Pending-only, so the
// delivered row never reloads as a ghost). The retained terminal entry is
// the same "bloat, not data loss" the no-sink path already tolerates and
// resets on restart.
//
// finalizeOrderTerminal wraps this with the sink write-through + prune for
// the deferred-delivery path, where a prior checkpoint has already INSERTed
// the Ready row so the UPDATE lands.
//
// Returns true when it flipped a live (non-terminal) Order, false when the
// Order was nil, the target wasn't terminal, or the Order was ALREADY terminal.
// The already-terminal guard is the idempotency backstop (ZBBS-HOME-403): a
// second call with OrderStateExpired must not refund twice or re-emit. Every
// caller filters to Ready first, but the shared chokepoint guards itself.
//
// MUST be called from inside a Command.Fn (world goroutine).
func flipOrderTerminal(w *World, o *Order, terminal OrderState, at time.Time) bool {
	if o == nil || !terminal.IsTerminal() {
		return false
	}
	if o.State.IsTerminal() {
		return false
	}
	o.State = terminal
	switch terminal {
	case OrderStateDelivered:
		t := at
		o.DeliveredAt = &t
		w.emit(&OrderDelivered{
			OrderID:     o.ID,
			BuyerID:     o.BuyerID,
			SellerID:    o.SellerID,
			Item:        o.Item,
			Qty:         o.Qty,
			Amount:      o.Amount,
			ConsumerIDs: append([]ActorID(nil), o.ConsumerIDs...),
			LedgerID:    o.LedgerID,
			ByMessenger: o.byMessenger,
			At:          at,
		})
	case OrderStateExpired:
		// Settle the coin leg before the event fires so any OrderExpired
		// subscriber observes the reversed/kept balances. Seller-fault refunds
		// what the buyer paid; buyer-fault on a partial-payment commission
		// forfeits the deposit to the seller and lets the reserved goods return
		// to sellable stock (the order leaves Ready). The caller
		// (finalizeOrderTerminal) skips the eager durable write-through for
		// Expired so this settlement + the terminal status persist together at
		// the next checkpoint. LLM-357 / ZBBS-HOME-403.
		settled := settleExpiredOrder(w, o)
		// LLM-1015: the refunded coins go back on the coin record too, so the
		// pair's record agrees with the lapse line below.
		recordOrderRefund(w, o, settled.Refunded, at)
		// LLM-357: a partial-payment commission leaves a durable memory beat on
		// both sides when it expires — the forfeit (buyer never came) or refund
		// (seller never made it) outcome, the reputation seed. Full-prepay expiry
		// writes no relationship fact.
		if o.Deposit > 0 && o.Deposit < o.Amount {
			recordExpiredDepositFacts(w, o, settled, at)
		}
		// LLM-993: every expiry, deposit or full prepay, tells both parties on
		// their next turn and leaves a durable row per party — order_lapsed, or
		// booking_lapsed for a lodging booking (LLM-1013) — the settlement moved
		// coins with neither turn in flight.
		narrateLapsedOrder(w, o, settled, at)
		w.emit(&OrderExpired{
			OrderID:     o.ID,
			BuyerID:     o.BuyerID,
			SellerID:    o.SellerID,
			Item:        o.Item,
			Qty:         o.Qty,
			ConsumerIDs: append([]ActorID(nil), o.ConsumerIDs...),
			LedgerID:    o.LedgerID,
			Forfeited:   settled.Forfeited,
			At:          at,
		})
	case OrderStateClosedByCourt:
		// LLM-1266: nothing to settle. The court's payment is the settlement,
		// and the ruling has already told both parties.
	}
	return true
}

// orderAmountPaidAtAccept returns the coins the buyer was actually charged when
// the order was accepted. For a partial-payment commission (LLM-357) that is the
// Deposit; the zero-Deposit sentinel (and a Deposit >= Amount) means a full
// prepay, so the whole Amount was taken. Never exceeds Amount.
func orderAmountPaidAtAccept(o *Order) int {
	if o == nil {
		return 0
	}
	if o.Deposit > 0 && o.Deposit < o.Amount {
		return o.Deposit
	}
	return o.Amount
}

// orderBalanceDue returns the coins still owed on an order — the balance a
// partial-payment commission (LLM-357) collects from the buyer at deliver_order.
// Zero for a full-prepay order (the Deposit sentinel is zero, or Deposit >=
// Amount).
func orderBalanceDue(o *Order) int {
	if o == nil || o.Deposit <= 0 || o.Deposit >= o.Amount {
		return 0
	}
	return o.Amount - o.Deposit
}

// OrderBalanceDue exports orderBalanceDue for the perception layer, which
// renders the open partial-payment order as a scene ("five down, ten to come")
// on both the seller's and the buyer's side. LLM-357.
func OrderBalanceDue(o *Order) int { return orderBalanceDue(o) }

// sellerHoldsOrderGoods reports whether the seller currently holds enough stock
// to fulfil the order right now — the same gate-5 signal DeliverOrder uses. At
// expiry (LLM-357) it distinguishes buyer-fault (the order was DELIVERABLE — the
// seller had the goods on hand — and the buyer never collected) from seller-fault
// (the seller could not have delivered). It is deliberately a current-stock
// check, NOT "these specific units were forged for this order": the reservation
// model pools forged goods into general inventory with no per-order earmark, and
// "the seller could have handed it over and the buyer didn't come" is the fair
// test however the stock was acquired. Mirrors DeliverOrder's gate-5 stock check
// (StockFreeForOrder vs Qty*consumers). A service/lodging item carries no inventory
// and is treated as always-held (never reached by a commission, which is
// non-service by construction). MUST run on the world goroutine.
func sellerHoldsOrderGoods(w *World, o *Order) bool {
	if w == nil || o == nil {
		return false
	}
	seller := w.Actors[o.SellerID]
	if seller == nil {
		return false
	}
	if itemHasCapability(w, o.Item, "service") {
		return true
	}
	consumers := len(o.ConsumerIDs)
	if consumers <= 0 || o.Qty <= 0 || o.Qty > math.MaxInt/consumers {
		return false
	}
	return StockFreeForOrder(w.Orders, o, seller.Inventory[o.Item]) >= o.Qty*consumers
}

// settleExpiredOrder settles an order that expired at Ready and reports whether
// the deposit was FORFEITED to the seller (true) rather than REFUNDED to the
// buyer (false). LLM-357 splits expiry by fault:
//
//   - Seller-fault — the seller never forged the good (gate-5 stock short, still
//     owed). Make the buyer whole: refund what they paid at accept
//     (orderAmountPaidAtAccept — the deposit on a partial order, the full price
//     on a full-prepay one). The ZBBS-HOME-403 behavior, generalized to the
//     amount actually charged.
//   - Buyer-fault — ONLY on a partial-payment commission (a balance is still
//     due) whose seller HAS forged the good (holds the stock) but the buyer
//     never returned to collect / pay the balance. The seller keeps the deposit
//     (no refund) and the forged goods return to sellable stock automatically:
//     the order leaves Ready, so outstandingReadyOrderQty stops reserving the
//     units — no explicit goods move.
//
// A full-prepay order (no balance due) always refunds, whatever the seller
// holds — a fully-paid buyer who missed the pickup window is not punished; only
// a small at-risk deposit is forfeitable. No goods ever move here. MUST run on
// the world goroutine.
func settleExpiredOrder(w *World, o *Order) expirySettlement {
	if o == nil {
		return expirySettlement{RefundBlocked: true}
	}
	// LLM-1092: a wright's service order is never the buyer's fault. The owner has
	// nothing to do for the job to happen (the wright works on site, at the pin or
	// inside under his order's membership), so only the wright can fail it — and
	// sellerHoldsOrderGoods treats any service as always "held", which would hand
	// him every lapsed deposit.
	if orderBalanceDue(o) > 0 && !isWrightServiceOrder(w, o) && sellerHoldsOrderGoods(w, o) {
		log.Printf("sim/order: expired order %d forfeited — buyer %q never collected the forged %s; seller %q keeps the %d-coin deposit, goods return to stock",
			o.ID, o.BuyerID, o.Item, o.SellerID, orderAmountPaidAtAccept(o))
		return expirySettlement{Forfeited: true}
	}
	refunded, blocked := refundOrderPayment(w, o, orderAmountPaidAtAccept(o))
	return expirySettlement{Refunded: refunded, RefundBlocked: blocked}
}

// expirySettlement is what settleExpiredOrder did, for the narration and the
// deposit facts that follow it. On a refund, Refunded is the coins the buyer
// actually got back (less than paid when the seller had spent it, LLM-995).
// RefundBlocked means the refund could not be paid at all for a reason other
// than the seller's purse (the buyer has left the world, or the credit would
// overflow), so no coin moved and there is nothing true to tell either party.
type expirySettlement struct {
	Forfeited     bool
	Refunded      int
	RefundBlocked bool
}

// refundOrderPayment returns up to `amount` coins to the buyer for an order
// that expired undelivered — the deferred-path counterpart to ZBBS-HOME-398's
// immediate handover. It reverses the coin leg the accept committed (buyer +=
// refund, seller -= refund); goods never moved on a deferred order, so only
// coins need reversing. `amount` is the coins actually charged at accept
// (orderAmountPaidAtAccept) — the deposit for a partial-payment commission, the
// full price otherwise. Returns the coins the buyer actually got back, and
// blocked = true when nothing could move for a reason other than the seller's
// purse (see the edges below).
//
// A wallet never goes below zero (LLM-995, Jeff 2026-11-23). A seller who has
// already spent the payment hands back what his purse holds, down to 0, and
// the buyer gets exactly that — the short refund is the buyer's loss, and the
// lapse narration (order_lapsed.go) says so to both. The seller is debited
// exactly what the buyer is credited, so the coin supply is conserved.
//
// Every deferred order is coin-only (a barter leg can't reach here — the intake
// rejects a goods-paid lodging booking or commission), so coins are the only
// leg to reverse.
//
// The edges, all logged:
//   - The buyer has left the world (a visitor who despawned): no one to
//     refund, nothing moves (blocked).
//   - The seller-limited refund would overflow the buyer's coins: nothing
//     moves (blocked).
//   - The seller has left the world: the buyer gets the full amount with no
//     debit — a touch of inflation, which beats a buyer losing the whole
//     payment to an actor who is gone.
//   - The seller's purse is already below zero (state from before LLM-995):
//     nothing goes back and his purse is left as it is, not made worse.
//
// No-op (returns 0, blocked) when amount <= 0. MUST run on the world goroutine.
func refundOrderPayment(w *World, o *Order, amount int) (refunded int, blocked bool) {
	if o == nil || amount <= 0 {
		return 0, true
	}
	buyer := w.Actors[o.BuyerID]
	seller := w.Actors[o.SellerID]
	if buyer == nil {
		log.Printf("sim/order: expired order %d buyer %q is gone — no one to refund", o.ID, o.BuyerID)
		return 0, true
	}
	refund := amount
	if seller != nil {
		refund = min(amount, max(seller.Coins, 0))
	}
	if refund < amount && seller != nil {
		log.Printf("sim/order: expired order %d — seller %q holds only %d of the %d coins owed back to buyer %q; refunding %d",
			o.ID, o.SellerID, seller.Coins, amount, o.BuyerID, refund)
	}
	if refund == 0 {
		return 0, false
	}
	if buyer.Coins > math.MaxInt-refund {
		log.Printf("sim/order: refund of expired order %d would overflow buyer %q (have %d, +%d) — buyer not credited",
			o.ID, o.BuyerID, buyer.Coins, refund)
		return 0, true
	}
	buyer.Coins += refund
	// LLM-644: a deposit drawn from a visitor's trip budget comes back to it
	// with the refund — the buy it funded never happened. Only the coins that
	// actually came back restore the budget.
	refundVisitorSpend(buyer, refund)
	if seller == nil {
		log.Printf("sim/order: expired order %d seller %q is gone — buyer credited %d, debit skipped (slight inflation)", o.ID, o.SellerID, refund)
		return refund, false
	}
	// refund <= seller.Coins here, so the debit cannot take the purse below 0.
	seller.Coins -= refund
	log.Printf("sim/order: refunded %d coins to buyer %q for expired order %d", refund, o.BuyerID, o.ID)
	return refund, false
}

// outstandingReadyOrderQty returns the total quantity of `item` that
// the given seller has committed to deliver across all Ready Orders.
// Per-Order obligation = Qty * len(ConsumerIDs) (the same formula
// DeliverOrder uses for its stock check).
//
// Called from accept_pay's gate-9 stock check and PayWithItem's
// fast-path predicate-6 to enforce reservation accounting: post-S6,
// goods stay in the seller's inventory between accept and deliver,
// so the visible inventory doesn't reflect reservations. Without
// subtracting outstanding obligations, two pending offers against
// the same 1-stew inventory could both accept and only one could
// deliver — paid-without-fulfillable-goods (code_review PR S6 R1
// finding).
//
// MUST be called from inside a Command.Fn (world goroutine) —
// iterates w.Orders without coordination.
func outstandingReadyOrderQty(w *World, sellerID ActorID, item ItemKind) int {
	if w == nil {
		return 0
	}
	return ReadyOrderQtyReserved(w.Orders, sellerID, item)
}

// ReadyOrderQtyReserved is outstandingReadyOrderQty over an orders map, so the
// perception layer can apply the accept path's own reservation sum to a
// snapshot's orders (LLM-1026: the offer line must call a stock shortfall
// exactly where accept_pay's stock gate does). Pure over the map.
func ReadyOrderQtyReserved(orders map[OrderID]*Order, sellerID ActorID, item ItemKind) int {
	return ReadyOrderQtyReservedExcept(orders, sellerID, item, 0)
}

// UnreservedStock is how much of item the seller holds beyond what his Ready
// orders have reserved, floored at 0 — the count the production carry cap is
// measured against (LLM-1252). Units held for a buyer are owed goods waiting
// for their handover, not shelf stock, so they take no room under the cap.
// Counting them was a deadlock: deliver_order hands over a whole order at
// once, so a commission larger than the cap could never be filled (the keeper
// could never hold enough), and stacked orders that reached the cap stopped
// production until a buyer happened by. A saturated reservation sum (corrupt
// orders, see ReadyOrderQtyReservedExcept) reads as everything reserved.
// Pure over the map, so the engine and perception share it.
func UnreservedStock(orders map[OrderID]*Order, sellerID ActorID, item ItemKind, onHand int) int {
	free := onHand - ReadyOrderQtyReserved(orders, sellerID, item)
	if free < 0 {
		return 0
	}
	return free
}

// ReadyOrderQtyReservedExcept is ReadyOrderQtyReserved leaving one order out
// (0 leaves none out; no Order has ID 0). It answers "what do the OTHER orders
// owe", so a reader asking how much stock is free for one order excludes that
// order before summing — subtracting its qty afterwards would be wrong once a
// large order saturates the total (LLM-1026, code_review).
func ReadyOrderQtyReservedExcept(orders map[OrderID]*Order, sellerID ActorID, item ItemKind, except OrderID) int {
	if len(orders) == 0 {
		return 0
	}
	total := 0
	for id, o := range orders {
		if o == nil || o.State != OrderStateReady || (except != 0 && id == except) {
			continue
		}
		if o.SellerID != sellerID || o.Item != item {
			continue
		}
		// Defensive — both fields should be sane on a valid Order,
		// but if a future repo path loads a malformed row we'd
		// rather skip than panic.
		if o.Qty <= 0 || len(o.ConsumerIDs) <= 0 {
			continue
		}
		n := len(o.ConsumerIDs)
		// Per-Order multiplication overflow. Saturate to MaxInt so
		// the accept stock gate fails closed (treats "infinitely
		// reserved" as the safest reading of corrupt data) rather
		// than wrapping negative and re-opening the over-selling
		// path R1 patched. PR S6 R2 code_review fix.
		if o.Qty > math.MaxInt/n {
			return math.MaxInt
		}
		needed := o.Qty * n
		// Running-total overflow. Same saturation posture.
		if total > math.MaxInt-needed {
			return math.MaxInt
		}
		total += needed
	}
	return total
}

// ReadyOrderQtyBySeller is ReadyOrderQtyReserved for every kind the seller owes
// on a Ready order, keyed by kind. nil when it owes nothing. Pure over the map.
func ReadyOrderQtyBySeller(orders map[OrderID]*Order, sellerID ActorID) map[ItemKind]int {
	var owed map[ItemKind]int
	for _, o := range orders {
		if o == nil || o.State != OrderStateReady || o.SellerID != sellerID {
			continue
		}
		if _, done := owed[o.Item]; done {
			continue
		}
		if owed == nil {
			owed = make(map[ItemKind]int)
		}
		owed[o.Item] = ReadyOrderQtyReserved(orders, sellerID, o.Item)
	}
	return owed
}

// sellerCoverableStock returns how many units of item the seller can actually
// deliver right now (coverable = on-hand inventory minus the units already
// earmarked for a Ready order awaiting handover) plus that reserved count. This
// is the single coverage predicate used everywhere a standing sell offer's
// honesty is checked — quote creation, the pay_with_item accept fast path, and
// the pre-publish coverage reconcile (LLM-409) — so all three agree on what "can
// he cover this" means and a lot can never be posted, accepted, or left standing
// above what the seller can hand over.
//
// reserved is returned directly (not derived as Inventory-coverable) so error
// copy prints the true reserved count even when outstandingReadyOrderQty
// saturates to MaxInt on corrupt order data — deriving it from a saturated
// coverable would integer-overflow the diagnostic (code_review, LLM-409).
//
// NOTE: "service"-capability items (lodging, etc.) carry no inventory — the
// grant is a capacity, not stock — so coverage is meaningless for them and every
// caller skips this check for a service kind. This returns their raw (zero)
// coverable, which callers must not gate on.
//
// coverable can go negative when reserved saturates to MaxInt; that fails closed
// (the lot reads as uncoverable), which is the safe reading. MUST be called from
// inside a Command.Fn / the world goroutine — reads w.Orders and the actor
// inventory without coordination.
func sellerCoverableStock(w *World, seller *Actor, item ItemKind) (coverable, reserved int) {
	if seller == nil {
		return 0, 0
	}
	reserved = outstandingReadyOrderQty(w, seller.ID, item)
	return seller.Inventory[item] - reserved, reserved
}

// undeliveredLodgingOrderFor returns the Ready (accepted but not yet delivered)
// lodging order that stands in the way of this seller selling this buyer a room
// for `nights` nights from firstNight, or nil. A booked room is granted only at
// the keeper's deliver_order; until then the buyer holds no grant, so nothing
// else in the world stops a second sale of the same night (LLM-89, LLM-1119). The
// gate-10 stock reservation that catches this for goods is skipped for service
// items like nights_stay. The buyer counts when they are the order's BuyerID or
// appear in ConsumerIDs. The lowest order id wins when several qualify.
//
// MUST be called from inside a Command.Fn (world goroutine) — iterates
// w.Orders without coordination.
func undeliveredLodgingOrderFor(w *World, sellerID, buyerID ActorID, firstNight time.Time, nights int, at time.Time) *Order {
	if w == nil {
		return nil
	}
	today := orderDateUTC(at, w.Settings.Location)
	var found *Order
	for _, o := range w.Orders {
		if o == nil || !itemHasCapability(w, o.Item, "lodging") || (found != nil && o.ID > found.ID) {
			continue
		}
		if RoomOrderInTheWay(o, sellerID, buyerID, firstNight, nights, today) {
			found = o
		}
	}
	return found
}

// RoomOrderInTheWay reports whether the lodging order o, sold by sellerID to
// buyerID and not yet handed over, rules out another sale of `nights` nights from
// firstNight:
//
//   - the booking is due (its date is today or past): the keeper can hand that
//     room over now, so there is nothing to sell;
//   - or the two stays share a night.
//
// A booking for later nights does not rule out a room for tonight. All dates are
// midnight UTC of a village calendar date (orderDateUTC). The caller checks that
// o is a lodging order. Exported for perception, whose cues must agree with the
// gate.
func RoomOrderInTheWay(o *Order, sellerID, buyerID ActorID, firstNight time.Time, nights int, today time.Time) bool {
	if o == nil || o.State != OrderStateReady || o.SellerID != sellerID {
		return false
	}
	if o.BuyerID != buyerID && !slices.Contains(o.ConsumerIDs, buyerID) {
		return false
	}
	if !o.ReadyBy.After(today) {
		return true
	}
	booked := o.ReadyBy.AddDate(0, 0, clampInt(o.Qty, 1, MaxLodgingNights))
	wanted := firstNight.AddDate(0, 0, clampInt(nights, 1, MaxLodgingNights))
	return o.ReadyBy.Before(wanted) && firstNight.Before(booked)
}

// restartExpirePendingOrders walks World.Orders at LoadWorld time and
// flips any Ready Order whose ExpiresAt has already elapsed to Expired
// in-band. Mirrors restartExpirePendingEntries for the pay-ledger side
// (pay_ledger.go).
//
// The original OrderCreated event is gone — restart re-engagement does
// NOT re-emit it. The Order survives load with its state-flip stamp;
// any future subscriber that wants restart-aware reconciliation will
// drive that off the LoadWorld pass + Snapshot, not off a synthetic
// event.
//
// MUST be called from inside Run-equivalent (LoadWorld) or a Command.Fn.
// Currently called from World.FinalizeLoad, which runs AFTER both the OrdersRepo
// and the ActorsRepo have loaded (see repo/pg/load_world.go) — so the
// ZBBS-HOME-403 refund this triggers can find the buyer/seller actors and make
// a booking that lapsed during downtime whole. (The refund is best-effort: if
// an actor genuinely didn't survive the restart, refundExpiredOrder logs and
// the order still terminalizes — see its doc.)
func restartExpirePendingOrders(w *World, now time.Time) {
	for _, o := range w.Orders {
		if o == nil || o.State != OrderStateReady {
			continue
		}
		if o.ExpiresAt.IsZero() {
			continue
		}
		if now.Before(o.ExpiresAt) {
			continue
		}
		// Restart-flip path. We DO emit OrderExpired here (subscribers
		// haven't registered yet at LoadWorld time so the emit is
		// effectively a no-op on the event bus, but the state mutation
		// + DeliveredAt stays consistent with mid-run sweep semantics).
		finalizeOrderTerminal(w, o, OrderStateExpired, now)
	}
}
