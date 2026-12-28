package sim

import (
	"context"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"
)

// coin_record.go — LLM-572. What coin has actually passed between two actors,
// available in the scene where a money claim is made.
//
// The trigger: at the James Farm, 2026-07-30 19:00:22 UTC, Constable Gideon Marsh
// paid Moses James five coins to return "your coin — I did not earn it". Moses had
// never paid him five coins. Across the whole of agent_action_log — which is not
// pruned, and runs back to 2026-04-25 — the only money Moses ever handed the
// constable is two single coins of town rate. Five real coins moved on a history
// that never happened.
//
// Neither man could check. A shared-VA NPC sees only the consolidated per-peer
// SUMMARY in "## What you remember of those here" — a judgment, with the facts it
// was distilled from already consumed (consolidation prunes the trail it reads).
// A stateful NPC like Marsh sees less than that: buildRelationships is gated to
// KindNPCShared, so his Relationships are nil and he had no per-peer view at all.
// The record existed, in Postgres, in front of neither of them. The more confident
// account won, which is what happens in a vacuum.
//
// # What this is
//
// A per-ordered-pair tally of coin, both directions, over a one-week window. It is
// deliberately NOT a relationship, a judgment, or a narrative: no summary, no free
// text, no stated purpose. Two numbers per direction — how many payments and how
// much — which is exactly enough to refute "I paid you five coins" and nothing
// more. An NPC may still feel wronged, and should; it just can't invent the money.
//
// LLM-607 added one bit beside those numbers: whether the coin discharged a due
// (CoinPayment.Due). That is not the payer's purpose creeping back in — it is the
// engine's own record of what it did with the coin, and the distinction matters
// because the numbers alone turned out to be refutable in one direction only. They
// stopped Moses James inventing five coins he never paid; they did not stop him
// reading nine coins he really did pay as nine debts owing, and he collected eight
// of them back in refunds. A record that cannot say "this one was never going to
// come back" is a record that reads every levy as an unfilled order.
//
// LLM-612 widened that one bit into CoinPaymentKind, for the symmetric reason. A
// due was the rare case and everything else fell to a default that read as
// repayment; but the overwhelming majority of village coin buys goods, and calling
// a shopkeeper's stock purchases repayment mis-frames the ordinary case to spare
// the exceptional one. Josiah Thorne, a distributor, read that he had "paid back"
// Elizabeth Ellis 168 coins against 4 received — a 42-to-1 over-settlement, when in
// truth he had bought a week of cheese and milk from her farm and sold it on to
// third parties whose coin never appears in a pairwise line at all.
//
// LLM-613 closed the other half of that: not what the record CALLED a payment, but
// which payments reached it at all. Wages settled through the labor mechanism moved
// coin without ever being credited — 94 coin-carrying `labored` rows a week against
// 678 `paid` ones, roughly one coin movement in eight, and every one of them
// employer-to-worker because that is the only direction the path carries coin. So
// the omission did not average out: it understated what every employer had paid and
// what every worker had earned, in that one direction, and the record denied money
// it was built to vouch for. Josiah Thorne read that he had paid Lewis Walker 4
// coins against 20 received when he had in fact paid 12.
//
// # Durability by derivation, not by a table
//
// The live tally is in memory and there is no coin_record table. It is SEEDED AT
// BOOT from agent_action_log, which the engine already writes a durable row to on
// every settlement that moves coin — `paid` for a purchase or a bare pay, `labored`
// for a completed wage — and incremented from the same events that write those rows.
// That is the whole durability story: the record survives restart because the table
// it is derived from does.
//
// Chosen over a new checkpointed aggregate (the contact_ledger.go shape, LLM-547)
// because the requirement here is genuinely weaker. The contact ledger had to be
// its own table — nothing else recorded who had spoken with whom. Coin already has
// a complete, unpruned, append-only durable record; a second copy would be a
// migration, a repo, a checkpoint writer and a reclamation sweep, all to store what
// one boot query can reconstruct. Precedent for the pattern is the price book,
// which seeds its ring from pay_ledger at LoadWorld the same way.
//
// # The one thing that can make this lie, and why it doesn't
//
// The seed resolves each row's recipient — the durable payload stores a display
// NAME (payload.recipient), not an id, for rows written before this ticket. A row
// whose recipient resolves to no actor, or to more than one, is DROPPED, and a
// dropped row means an understated tally. Understating is the dangerous direction,
// because "no coin has passed between you" is a claim.
//
// Measured against production before building it: of 2,609 `paid` rows, 2,580
// resolve to exactly one actor and ZERO are ambiguous. All 29 that resolve to
// nobody are visitors — Daniel Holcomb the factor, Ephraim Pollard the wool-buyer,
// and three others — whose actor rows are deleted at cleanup. That is the complete
// unresolvable set, and it is harmless in both directions:
//
//   - resident pays a visitor: the row drops. The pair is then empty after a
//     restart; perception never reads a traveler pair (perception/coin_dealings.go
//     excludes travelers), so nothing renders from it.
//   - visitor pays a resident: the row exists but names no payer. LLM-573 stopped
//     discarding visitor-authored rows and now BLANKS their actor_id instead (the
//     column FKs to actor(id) and a visitor lives in a separate table), so the row
//     persists for the dream pipeline while carrying no id to key a pair on. The
//     seed's `actor_id IS NOT NULL` filter skips it.
//
// Both cases collapse to the same rule, which the render enforces rather than
// assumes: a pair is only read when both sides are resident actors the engine can
// still resolve. RecordCoinPaid itself covers everyone, so within a single boot a
// visitor's payments do count.
//
// Going forward the payload also carries recipient_actor_id, so seeds after this
// ticket resolve by id and the name lookup is only the historical fallback.

// CoinPaymentKind is what the ENGINE did with the coin. It is the only kind of
// classification this record accepts, and the rule is worth stating plainly because
// the file otherwise refuses purpose outright: a kind may be derived ONLY from a
// settlement path the engine itself took, NEVER from the payer's stated `for`. The
// former cannot be authored by a villager with a grievance; the latter is exactly
// the untrusted text that misled the reader in the trigger case.
//
// The zero value is CoinPaymentUnstated, and that is deliberate. Every path that
// forgets to classify, every historical row, every malformed marker degrades to the
// wording the record used before any of this existed — visibly unqualified rather
// than confidently wrong.
type CoinPaymentKind uint8

const (
	// CoinPaymentUnstated is coin whose settlement the engine cannot account for:
	// the bare `pay` command. In the live village this is a
	// wage settled by hand, a gift, a tip, a hand-to-hand debt — about one payment
	// in eight. The engine genuinely does not know which, and the render says
	// nothing about purpose rather than guessing.
	//
	// A WAGE CAN LAND HERE OR IN CoinPaymentForWork depending on which tool closed
	// it, and that residual asymmetry is deliberate rather than overlooked (LLM-613).
	// An NPC who hands over coin with `pay` and calls it wages has told us so only in
	// the untrusted `for` text; an NPC whose labor contract completed has been paid by
	// the engine itself. The same words from a villager mean different things to this
	// record depending on whether the engine can vouch for them, which is the whole
	// principle of CoinPaymentKind and not a gap to close by trusting the text.
	CoinPaymentUnstated CoinPaymentKind = iota

	// CoinPaymentForGoods is coin that bought something, with a delivery against
	// it. Roughly seven in eight of the village's payments. Two settlements reach
	// it, each with its own marker on the durable row:
	//
	//   - a pay-with-item ledger entry settling ACCEPTED (LLM-612), marked by
	//     ledger_id. Unlike the due marker this one is derivable RETROACTIVELY:
	//     handlePayResolvedActionLog has stamped it unconditionally since LLM-105,
	//     so the boot seed classifies history correctly rather than starting from
	//     the ticket that introduced the distinction.
	//
	//   - a lodging auto-charge (LLM-615), marked by lodging_grant. The rebook
	//     debits the night's rate and extends the room grant in ONE command, so the
	//     delivery is not merely promised — it is committed with the debit, which
	//     is a stronger guarantee than the ledger path gives. What it buys is a
	//     room, so its kind is CoinPaymentForService (LLM-1440), and so is that of
	//     a stay bought by hand: the same purchase must not read two ways because
	//     the backstop settled it instead of a negotiation. Forward-only, so rows
	//     older than the ticket read Unstated.
	//
	// The retroactive read is only sound if a goods marker's presence on a `paid`
	// row means goods-for-coin and nothing else, so the writers were audited
	// (code_review). Three write ActionTypePaid: handlePaidActionLog (bare coin, no
	// goods marker; a payment on an unpaid wage has wage_labor_id, LLM-1536), handlePayResolvedActionLog (stamps ledger_id) and
	// lodger_rebook (stamps lodging_grant). All three now call RecordCoinPaid on
	// the same path that writes the row, so the audit covers both halves — which
	// writers stamp what, AND that no writer credits one reader without the other.
	//
	// BOTH MARKERS ARE ENGINE-OWNED, which is what lets a payload key stand as
	// evidence at all (code_review, LLM-615). Neither is reachable from anything a
	// model authors: the payload keys on a model-driven settlement are fixed by the
	// cascade subscriber, and lodging_grant is written by lodger_rebook and nowhere
	// else. Pinned by TestGoodsMarkersAreWrittenOnlyByTheEngine. A marker a
	// villager could set would re-import the untrusted `for` text this file refuses,
	// through a key instead of a sentence.
	//
	// What this does NOT establish is that the two readers agree when a durable
	// write fails — the credit is not atomic with the enqueue, by an accepted and
	// deliberate decision documented on RecordCoinPaid. That exposure always
	// UNDERSTATES the durable side and is unchanged here.
	//
	// A barter or free give reaches the ledger path with Amount 0 and RecordCoinPaid
	// drops it before any kind is stored, so no zero-coin settlement can be counted
	// as a purchase.
	//
	// Every sale of a service comes down these same paths, with the same markers, and is
	// CoinPaymentForService.
	CoinPaymentForGoods

	// CoinPaymentForDue is coin that discharged an obligation rather than buying
	// anything (LLM-607). A due is settled the moment it is handed over and owes
	// no delivery, which is the fact the record could not state before. Since
	// LLM-655 nothing live produces it: the LLM-557 town rate — the one levy a
	// villager paid by hand — is retired, and the estate rate that replaced it is
	// engine-collected into the town chest and never enters this record. The kind
	// survives for the durable `rate_settled` rows already in agent_action_log,
	// which the boot seed still classifies for as long as they sit inside the
	// recall window.
	CoinPaymentForDue

	// CoinPaymentForWork is a wage: an LLM-26 labor contract that settled Completed,
	// so the reward moved from employer to worker (LLM-613). Labor came back for the
	// coin — not goods, but not nothing, which is the distinction the record needs to
	// stop reading a wage as an unfilled order.
	//
	// This is the best-attested of the four kinds. Goods rest on the presence of a
	// ledger_id and a due on a rate_settled marker; a wage has its own event
	// (LaborResolved), its own terminal state, and a labor_id joining the durable row
	// back to the offer. settleCompletedLabor is also all-or-nothing — a shortfall on
	// either the coin or the in-kind leg resolves the whole reward unpaid rather than
	// part-paying — so the Completed terminal is exactly the condition under which
	// coin moved, with no partial wage to model. An items-only reward carries Reward 0
	// and RecordCoinPaid drops it: labor for goods is a real settlement, but it is not
	// a record of coin.
	CoinPaymentForWork

	// CoinPaymentRefund is coin the engine sent back when an order lapsed
	// undelivered (LLM-1015, recordOrderRefund): seller to buyer, the reverse of the
	// payment it undoes. Recorded as coin going back rather than subtracted from that
	// payment, so the record only ever adds and a partial refund stays true. Like
	// goods and work it counts as accounted — the coin came back for a stated reason —
	// so no "nothing came back" tail follows it, and it is not coin a bare-pay refund
	// may hand back a second time (ReceivedUnaccountedTotal). Seeded from the
	// seller-side `refunded` durable row, forward-only.
	CoinPaymentRefund

	// CoinPaymentForService is coin that bought a service: a room, a mend or the
	// wright's work (LLM-1440). CoinPayment.Service says which. It is settled on the
	// same paths as goods and proved by the same markers. What tells the two apart is
	// the item's capability in the catalog, never the payer's words: the `service` key
	// on the durable row, or lodging_grant, which only a room has. A ledger row from
	// before the key reads as goods until it leaves the window.
	//
	// The coin may be ahead of the service (a deposit on the wright's work, a room
	// booked for a later night), so a line about it must not say that it was done.
	CoinPaymentForService
)

// CoinPayment is one settled coin transfer between a pair. Amount, time, and what
// the engine did with the coin — no purpose text, no counterparty text.
//
// The omission of the payer's stated `for` is deliberate and is the point. That
// text is model-authored, it is re-read on every co-present turn once it is in the
// scene, and it is the specific thing that misled the reader in the trigger case:
// "Day's rate on the James Farm" is a payment with a stated purpose and no delivery
// against it, which is indistinguishable from an order placed and never filled.
// Carrying it here would re-import the ambiguity into the very cue built to settle
// it, and would put untrusted free text into a section rendered every tick.
//
// Kind is the answer to that same ambiguity from the other side (LLM-607/612).
// Omitting the purpose stopped the cue REPEATING a misleading claim, but it did not
// let the cue REFUTE one: nine single coins with nothing coming back reads as nine
// unfilled orders whether or not the reason is quoted, and Moses James read it
// exactly that way and was refunded eight of the nine. A kind is not the payer's
// account of the payment — it is the settlement path's, i.e. what the engine itself
// did with the coin. See CoinPaymentKind for why that distinction is what lets a
// classification live in a section this file otherwise keeps free of purpose.
type CoinPayment struct {
	At     time.Time
	Amount int
	Kind   CoinPaymentKind
	// Service is which service a CoinPaymentForService bought, "" on any other kind.
	Service ServiceKind
}

// CoinPairRecord is one ORDERED pair's coin history. Paid is what the subject
// handed the peer; Received is what came back. Both are held on the subject's own
// record rather than read off the peer's, so a lookup never has to reach across to
// another actor's map — the same reason the contact ledger keeps both directions.
type CoinPairRecord struct {
	// Paid / Received are oldest-first, capped at MaxCoinPaymentsPerPairDirection
	// and pruned to the recall window on write.
	Paid     []CoinPayment
	Received []CoinPayment

	// DroppedPaid / DroppedReceived count entries lost to the cap (never to the
	// window — an aged-out payment is not "dropped", it is outside the question
	// being asked). Non-zero softens the render from an exact count to "at least",
	// so the cue understates visibly instead of silently. Mirrors
	// Relationship.DroppedFactCount.
	DroppedPaid     int
	DroppedReceived int
}

// MaxCoinPaymentsPerPairDirection caps one direction of one pair. The whole village
// settles on the order of 27 payments a day across every pair; sixty-four in one
// direction between two actors inside a week is far outside anything observed, so
// this is a bound on pathology, not a working limit. When it does bite, the
// Dropped counters keep the render honest.
const MaxCoinPaymentsPerPairDirection = 64

// DefaultCoinRecordWindow is how far back coin is remembered for this cue.
//
// One week, matching how the levy that prompted the ticket accrues: the town rate
// is assessed once per game-day, so a week is the natural unit for "he has paid me
// twice" to mean something. Long enough that a dispute about a few days ago is
// answerable, short enough that the record stays a recollection rather than an
// audit — an NPC should not be reciting a season of accounts at a neighbour.
const DefaultCoinRecordWindow = 7 * 24 * time.Hour

// CoinRecordWindow reads the tunable off settings, falling back to the default when
// unset so a world built without the environment loader (every unit test) behaves
// sensibly. Same shape as ContactBrakeWindow / ContactRecallHorizon.
func (w *World) CoinRecordWindow() time.Duration {
	if w.Settings.CoinRecordWindow > 0 {
		return w.Settings.CoinRecordWindow
	}
	return DefaultCoinRecordWindow
}

// RecordCoinPaid credits one settled coin transfer to both sides' records.
//
// Called from the cascade action-log subscribers, on the same two events and under
// the same conditions that write the durable `paid` rows this ledger is seeded
// from. That co-location settles the question the seed cannot answer for itself —
// WHAT COUNTS as a payment — by making one place decide it for both. Note what it
// does and does not buy (code_review, LLM-612): the two calls agree about which
// events are payments and how each is classified, which is a decision, not a
// transaction. They are not atomic and the paragraphs below are the exposure. A
// future settlement path that logs a `paid` row must call this too, or the tally
// will be right until the next restart and then quietly change.
//
// It is NOT atomic with the durable append, and does not try to be (code_review,
// LLM-572). AppendActionLogDurable is a deliberately non-blocking enqueue onto an
// async writer goroutine, so the world goroutine never waits on Postgres; gating
// this call on a confirmed write would either block that goroutine or need a
// completion callback, which is a large change for a soft recollection cue. The two
// exposures, both accepted:
//
//   - a durable append that is rejected, fails to enqueue, or errors on the writer
//     goroutine leaves the tally holding a payment the next restart will not see, so
//     that pair understates by one. This is the restart-lossy class the GUIDELINES
//     permit — the coin itself moved in the Pay command and is checkpointed, so
//     persistent state stays consistent; what degrades is a recollection.
//
//     The kind marker shares that fate EXACTLY and adds no new exposure (code_review,
//     LLM-607). It is one key of the same payload of the same row as the amount, so
//     a lost append loses the payment and its classification together; the divergence
//     is always a pair that understates, never one that misclassifies. Pinned by
//     cascade.TestHandlePaidActionLog_RejectedAppendLosesThePaymentNotItsMeaning.
//     The one path that yields a payment WITHOUT a marker is a bare-coin row,
//     which is CoinPaymentUnstated by construction rather than by loss — see
//     CoinPaymentRow.RateSettled and .LedgerID.
//
//   - a visitor's payment credits the tally but reaches the durable log with a
//     BLANKED actor id (LLM-573), so the seed cannot key it to a pair. That one is
//     closed rather than accepted: perception excludes travelers on both sides
//     precisely because their durable record cannot be attributed, so no pair that
//     renders is affected.
//
// Zero and negative amounts are dropped — a barter settles for 0 coin and writes a
// `paid` row, but no coin passed and this is a record of coin. Self-pairs and empty
// ids are dropped rather than erroring; this runs after the transfer has already
// committed, so there is nothing useful a caller could do with an error.
//
// CLOCK CONTRACT: `at` is the engine's tick time and the caller owns its validity,
// the same contract RecordContact documents and for the same reasons.
//
// `kind` is the CALLER's classification and must come from what the engine did —
// which settlement path ran — never from the payer's stated purpose, which is the
// untrusted half. See CoinPaymentKind.
func (w *World) RecordCoinPaid(payerID, payeeID ActorID, amount int, at time.Time, kind CoinPaymentKind) {
	w.recordCoinPayment(payerID, payeeID, CoinPayment{At: at, Amount: amount, Kind: kind})
}

// RecordCoinPaidForSale is RecordCoinPaid for a sale that may be of a service: service is
// ServiceKindOf the item sold, and NotAService records it as goods.
func (w *World) RecordCoinPaidForSale(payerID, payeeID ActorID, amount int, at time.Time, service ServiceKind) {
	kind := CoinPaymentForGoods
	if service != NotAService {
		kind = CoinPaymentForService
	}
	w.recordCoinPayment(payerID, payeeID, CoinPayment{At: at, Amount: amount, Kind: kind, Service: service})
}

func (w *World) recordCoinPayment(payerID, payeeID ActorID, payment CoinPayment) {
	if w == nil || payment.Amount <= 0 || payerID == "" || payeeID == "" || payerID == payeeID {
		return
	}
	w.coinPairRecord(payerID, payeeID).appendPaid(payment, w.CoinRecordWindow())
	w.coinPairRecord(payeeID, payerID).appendReceived(payment, w.CoinRecordWindow())
}

// coinPairRecord returns the record for an ordered pair, creating it if absent.
func (w *World) coinPairRecord(subjectID, peerID ActorID) *CoinPairRecord {
	if w.CoinRecord == nil {
		w.CoinRecord = make(map[ActorID]map[ActorID]*CoinPairRecord)
	}
	byPeer, ok := w.CoinRecord[subjectID]
	if !ok {
		byPeer = make(map[ActorID]*CoinPairRecord)
		w.CoinRecord[subjectID] = byPeer
	}
	rec, ok := byPeer[peerID]
	if !ok {
		rec = &CoinPairRecord{}
		byPeer[peerID] = rec
	}
	return rec
}

func (r *CoinPairRecord) appendPaid(p CoinPayment, window time.Duration) {
	r.Paid, r.DroppedPaid = appendCoinPayment(r.Paid, r.DroppedPaid, p, window)
}

func (r *CoinPairRecord) appendReceived(p CoinPayment, window time.Duration) {
	r.Received, r.DroppedReceived = appendCoinPayment(r.Received, r.DroppedReceived, p, window)
}

// appendCoinPayment adds one payment to a direction, restoring chronological order,
// pruning to the window and enforcing the cap. Returns the new slice and dropped
// count.
//
// Sorts before pruning for the reason RecordContact does: both prune steps select
// by POSITION, so on an unsorted trail the window scan stops early and the cap
// discards the newest entries instead of the oldest. The seed feeds rows in
// occurred_at order and the live path is in order, so the sort is a walk of an
// already-sorted slice in every real case.
//
// The window is measured from the NEWEST entry rather than from the incoming one:
// for a late-arriving older payment the incoming `at` is not "now", and using it
// would push the cutoff backwards and revive entries the record had already
// outlived.
func appendCoinPayment(trail []CoinPayment, dropped int, p CoinPayment, window time.Duration) ([]CoinPayment, int) {
	trail = append(trail, p)
	if len(trail) > 1 && trail[len(trail)-1].At.Before(trail[len(trail)-2].At) {
		sort.SliceStable(trail, func(i, j int) bool { return trail[i].At.Before(trail[j].At) })
	}
	cutoff := trail[len(trail)-1].At.Add(-window)
	first := 0
	for first < len(trail) && trail[first].At.Before(cutoff) {
		first++
	}
	if first > 0 {
		// Aged out of the window, not lost to the cap — the question only ever
		// asks about the window, so these are not counted as dropped.
		trail = append(trail[:0], trail[first:]...)
	}
	if len(trail) > MaxCoinPaymentsPerPairDirection {
		excess := len(trail) - MaxCoinPaymentsPerPairDirection
		dropped += excess
		trail = append(trail[:0], trail[excess:]...)
	}
	return trail, dropped
}

// CoinDealings is the engine-computed answer the scene is rendered from: what
// passed between one ordered pair inside the window. Derived world-side so render
// only selects phrasing — the felt-needs division of labour.
//
// AtLeast marks a direction whose count understates because the cap evicted
// entries. It is never set by the window.
//
// DueCount / DueTotal are the subset of a direction that discharged a due rather
// than buying anything (LLM-607) — the difference between coin owed to the town and
// coin handed over for goods that never came. GoodsCount / GoodsTotal are the subset
// that bought something and had a delivery against it (LLM-612). WorkCount /
// WorkTotal are the subset that paid for labor performed (LLM-613). RefundCount /
// RefundTotal are the subset an order lapse sent back (LLM-1015). Services are the
// subsets that bought a service, one for each of CoinServices (LLM-1440). The
// subsets are disjoint by construction; what is in none of them is
// CoinPaymentUnstated.
type CoinDealings struct {
	PaidCount       int
	PaidTotal       int
	PaidAtLeast     bool
	PaidAllSingle   bool
	PaidDueCount    int
	PaidDueTotal    int
	PaidGoodsCount  int
	PaidGoodsTotal  int
	PaidWorkCount   int
	PaidWorkTotal   int
	PaidRefundCount int
	PaidRefundTotal int
	PaidServices    CoinServiceTallies

	ReceivedCount       int
	ReceivedTotal       int
	ReceivedAtLeast     bool
	ReceivedAllSingle   bool
	ReceivedDueCount    int
	ReceivedDueTotal    int
	ReceivedGoodsCount  int
	ReceivedGoodsTotal  int
	ReceivedWorkCount   int
	ReceivedWorkTotal   int
	ReceivedRefundCount int
	ReceivedRefundTotal int
	ReceivedServices    CoinServiceTallies
}

// CoinServiceTally is how many payments of one direction bought one service, and how much
// they came to.
type CoinServiceTally struct {
	Count int
	Total int
}

// CoinServiceTallies holds one tally for each of CoinServices, in that order.
type CoinServiceTallies [len(CoinServices)]CoinServiceTally

// add counts one payment. A service this build does not know counts as ServiceOther, the
// last one.
func (s *CoinServiceTallies) add(service ServiceKind, amount int) {
	at := len(CoinServices) - 1
	for i, known := range CoinServices {
		if known == service {
			at = i
		}
	}
	s[at].Count++
	s[at].Total += amount
}

// Sum is every service together.
func (s CoinServiceTallies) Sum() CoinServiceTally {
	var all CoinServiceTally
	for _, one := range s {
		all.Count += one.Count
		all.Total += one.Total
	}
	return all
}

// Accounted reports how many of a direction's payments the engine can say bought
// something — goods delivered, a service or labor performed. It is the test for whether the
// "nothing came back the other way" tail is safe to write, which is why it exists as
// a named idea rather than an addition at the call site: a due is deliberately NOT
// counted, because coin that discharged a levy genuinely had nothing come back and
// the due clause says so in its own words.
func (d CoinDealings) PaidAccounted() int {
	return d.PaidGoodsCount + d.PaidWorkCount + d.PaidRefundCount + d.PaidServices.Sum().Count
}

// ReceivedAccounted is PaidAccounted for the other direction.
func (d CoinDealings) ReceivedAccounted() int {
	return d.ReceivedGoodsCount + d.ReceivedWorkCount + d.ReceivedRefundCount + d.ReceivedServices.Sum().Count
}

// ReceivedUnaccountedTotal is the coin the peer handed the subject that the
// engine cannot say bought anything — the Unstated portion: a tip, a gift, a
// debt paid across a table, a deposit paid by hand. It is the only coin a
// refund can hand back: goods, services, work done and a due settled all have
// their return, and an order that failed is refunded by the engine itself —
// which is why that refund (LLM-1015) is excluded here too. The subsets
// are disjoint and each lies inside the direction's total,
// so the difference is never negative.
func (d CoinDealings) ReceivedUnaccountedTotal() int {
	return d.ReceivedTotal - d.ReceivedGoodsTotal - d.ReceivedWorkTotal - d.ReceivedDueTotal - d.ReceivedRefundTotal - d.ReceivedServices.Sum().Total
}

// Any reports whether any coin passed either way inside the window.
func (d CoinDealings) Any() bool { return d.PaidCount > 0 || d.ReceivedCount > 0 }

// CoinDealingsFor derives the pair's dealings off a published snapshot as of `now`
// — the form perception uses.
//
// Reads without mutating: perception builds off a published snapshot and must never
// write back through it, so the window is applied here rather than by pruning. A
// record whose payments have all aged out reads as empty until the next write (or
// the daily sweep) prunes it.
func (s *Snapshot) CoinDealingsFor(subjectID, peerID ActorID, now time.Time) CoinDealings {
	if s == nil {
		return CoinDealings{}
	}
	return coinDealingsFrom(s.CoinRecord, s.CoinRecordWindow, subjectID, peerID, now)
}

// CoinDealingsFor is the Snapshot read against the live record, for a Command
// that has to answer the same question on the world goroutine before it commits
// — the bare-pay refund guard (LLM-659) is the caller. Same window, same tally;
// the two must never disagree about what passed between a pair.
func (w *World) CoinDealingsFor(subjectID, peerID ActorID, now time.Time) CoinDealings {
	if w == nil {
		return CoinDealings{}
	}
	return coinDealingsFrom(w.CoinRecord, w.Settings.CoinRecordWindow, subjectID, peerID, now)
}

// coinDealingsFrom tallies one ordered pair out of a record as of `now`. A
// non-positive window means the default.
func coinDealingsFrom(record map[ActorID]map[ActorID]*CoinPairRecord, window time.Duration, subjectID, peerID ActorID, now time.Time) CoinDealings {
	if record == nil {
		return CoinDealings{}
	}
	byPeer, ok := record[subjectID]
	if !ok {
		return CoinDealings{}
	}
	rec := byPeer[peerID]
	if rec == nil {
		return CoinDealings{}
	}
	if window <= 0 {
		window = DefaultCoinRecordWindow
	}
	cutoff := now.Add(-window)
	var d CoinDealings
	paid := tallyCoinPayments(rec.Paid, cutoff)
	received := tallyCoinPayments(rec.Received, cutoff)
	d.PaidCount, d.PaidTotal, d.PaidAllSingle = paid.count, paid.total, paid.allSingle
	d.PaidDueCount, d.PaidDueTotal = paid.dueCount, paid.dueTotal
	d.PaidGoodsCount, d.PaidGoodsTotal = paid.goodsCount, paid.goodsTotal
	d.PaidWorkCount, d.PaidWorkTotal = paid.workCount, paid.workTotal
	d.PaidRefundCount, d.PaidRefundTotal = paid.refundCount, paid.refundTotal
	d.PaidServices = paid.services
	d.ReceivedCount, d.ReceivedTotal, d.ReceivedAllSingle = received.count, received.total, received.allSingle
	d.ReceivedDueCount, d.ReceivedDueTotal = received.dueCount, received.dueTotal
	d.ReceivedGoodsCount, d.ReceivedGoodsTotal = received.goodsCount, received.goodsTotal
	d.ReceivedWorkCount, d.ReceivedWorkTotal = received.workCount, received.workTotal
	d.ReceivedRefundCount, d.ReceivedRefundTotal = received.refundCount, received.refundTotal
	d.ReceivedServices = received.services
	d.PaidAtLeast = rec.DroppedPaid > 0
	d.ReceivedAtLeast = rec.DroppedReceived > 0
	return d
}

// coinTally is one direction's totals inside the window. A struct rather than a
// widening return list — five positional results is where a caller starts
// transposing two of them silently.
type coinTally struct {
	count int
	total int
	// allSingle reports whether every counted payment was a single coin — the
	// difference between "a coin each time" and "seven coins in all", which is the
	// phrasing a person would actually use about a recurring due.
	allSingle bool
	// dueCount / dueTotal are the subset that discharged an obligation;
	// goodsCount / goodsTotal the subset that bought something; workCount /
	// workTotal the subset that paid for labor. Disjoint — a payment carries one
	// kind.
	dueCount   int
	dueTotal   int
	goodsCount int
	goodsTotal int
	workCount  int
	workTotal  int
	// refundCount / refundTotal: coin returned when an order lapsed (LLM-1015).
	refundCount int
	refundTotal int
	services    CoinServiceTallies
}

// tallyCoinPayments sums the entries at or after cutoff.
func tallyCoinPayments(trail []CoinPayment, cutoff time.Time) coinTally {
	t := coinTally{allSingle: true}
	for _, p := range trail {
		if p.At.Before(cutoff) {
			continue
		}
		t.count++
		t.total += p.Amount
		if p.Amount != 1 {
			t.allSingle = false
		}
		switch p.Kind {
		case CoinPaymentForDue:
			t.dueCount++
			t.dueTotal += p.Amount
		case CoinPaymentForGoods:
			t.goodsCount++
			t.goodsTotal += p.Amount
		case CoinPaymentForWork:
			t.workCount++
			t.workTotal += p.Amount
		case CoinPaymentRefund:
			t.refundCount++
			t.refundTotal += p.Amount
		case CoinPaymentForService:
			t.services.add(p.Service, p.Amount)
		}
	}
	if t.count == 0 {
		t.allSingle = false
	}
	return t
}

// CloneCoinRecord deep-copies the ledger for the published snapshot. Every slice is
// copied — a reader running off the world goroutine must not walk a backing array a
// later append can mutate. Same contract as CloneContactLedger.
func CloneCoinRecord(src map[ActorID]map[ActorID]*CoinPairRecord) map[ActorID]map[ActorID]*CoinPairRecord {
	if src == nil {
		return nil
	}
	out := make(map[ActorID]map[ActorID]*CoinPairRecord, len(src))
	for subjectID, byPeer := range src {
		cloned := make(map[ActorID]*CoinPairRecord, len(byPeer))
		for peerID, rec := range byPeer {
			if rec == nil {
				continue
			}
			cp := &CoinPairRecord{
				Paid:            append([]CoinPayment(nil), rec.Paid...),
				Received:        append([]CoinPayment(nil), rec.Received...),
				DroppedPaid:     rec.DroppedPaid,
				DroppedReceived: rec.DroppedReceived,
			}
			cloned[peerID] = cp
		}
		out[subjectID] = cloned
	}
	return out
}

// sweepCoinRecord drops pairs with nothing left inside the window.
//
// The map is otherwise unbounded over a long uptime, and not because of residents:
// a visitor whose name is outside the persona table gets a FRESH actor id every
// visit (a persona keeps one fixed id, LLM-1114) and this ledger covers visitors
// on purpose, so the set of pairs that have ever traded grows even though the set
// of live actors does not. The contact ledger solves the same problem with
// a horizon-predicate DELETE inside its checkpoint; this one has no table to sweep,
// so it sweeps itself.
//
// Called once per game-day from checkAndRotate, beside assessFarmUpkeep — the same
// durable rotation boundary, and far more often than the bound needs.
func sweepCoinRecord(w *World, now time.Time) {
	if w == nil || w.CoinRecord == nil {
		return
	}
	cutoff := now.Add(-w.CoinRecordWindow())
	for subjectID, byPeer := range w.CoinRecord {
		for peerID, rec := range byPeer {
			if rec == nil || !rec.aliveAt(cutoff) {
				delete(byPeer, peerID)
			}
		}
		if len(byPeer) == 0 {
			delete(w.CoinRecord, subjectID)
		}
	}
}

// SweepCoinRecord wraps the reclamation pass as a Command so the rotation driver
// can run it on the world goroutine. Mirrors ApplyFarmUpkeep.
func SweepCoinRecord(now time.Time) Command {
	return Command{Fn: func(w *World) (any, error) {
		sweepCoinRecord(w, now)
		return nil, nil
	}}
}

// aliveAt reports whether either direction still holds a payment inside the window.
// Both trails are chronological, so the last entry is the newest.
func (r *CoinPairRecord) aliveAt(cutoff time.Time) bool {
	if n := len(r.Paid); n > 0 && !r.Paid[n-1].At.Before(cutoff) {
		return true
	}
	n := len(r.Received)
	return n > 0 && !r.Received[n-1].At.Before(cutoff)
}

// CoinPaymentSource names which durable action-log row a seeded payment came from.
//
// It exists because THE TWO ROW SHAPES ARE DIRECTION-INVERTED, which is the one
// thing a reader of this seed has to hold onto. A `paid` row is written from the
// payer's side: actor_id is the buyer and the payload names the recipient. A
// `labored` row is written from the WORKER's side (the beat worth narrating is the
// broke NPC earning, LLM-83), so actor_id is the payee and the payload names the
// employer who paid. Same pair, opposite columns.
//
// Kept separate from CoinPaymentKind even though the two are one-to-one today. Kind
// is what the coin DID and direction is where the row PUT the pair; folding them
// would mean a future kind on the `paid` path silently flips a direction.
type CoinPaymentSource uint8

const (
	// CoinPaymentSourcePaid is a `paid` row — actor_id paid the counterparty.
	CoinPaymentSourcePaid CoinPaymentSource = iota

	// CoinPaymentSourceLabored is a `labored` row — the counterparty (the employer)
	// paid actor_id (the worker).
	CoinPaymentSourceLabored

	// CoinPaymentSourceRefunded is a `refunded` row (LLM-1015) — actor_id (the
	// seller) sent the counterparty (the buyer) a lapsed order's coins back. Same
	// direction as a `paid` row; the source is the classification.
	CoinPaymentSourceRefunded
)

// CoinPaymentRow is one durable action-log row as the seed reads it, before the
// counterparty is resolved to an actor. The repo layer returns this shape; the
// resolution is Go's, not SQL's.
type CoinPaymentRow struct {
	// Source says which durable row this is, and therefore which way the coin went
	// — see CoinPaymentSource. Read it before assuming ActorID paid anything.
	Source CoinPaymentSource
	// ActorID is the durable row's actor_id column: the payer on a `paid` row, the
	// payee on a `labored` one.
	ActorID ActorID
	At      time.Time
	// Amount is the raw payload text, parsed here rather than cast in SQL. The
	// column is jsonb and a single malformed value would otherwise fail the cast
	// and take the whole boot query with it.
	Amount string
	// CounterpartyActorID / CounterpartyName are the pair's other side, carried in
	// the payload under whichever key the row shape uses — recipient_actor_id /
	// recipient on a `paid` row, employer_actor_id / employer on a `labored` one.
	//
	// The id is forward-only in BOTH shapes, stamped since LLM-572 for a recipient
	// and since LLM-613 for an employer; historical rows of either shape resolve by
	// name instead, under the uniqueness rule resolveCoinCounterparty applies.
	CounterpartyActorID string
	CounterpartyName    string
	// RateSettled is the raw payload text for how much of the payment discharged
	// town-rate arrears (LLM-607), parsed here for the reason Amount is. Empty on
	// every purchase and on every row written before that ticket; both read back as
	// an ordinary payment, which is the safe direction — a due mistaken for a
	// purchase is the state the village was already in, while a purchase mistaken
	// for a due would tell an NPC nothing was owed him when something was.
	RateSettled string
	// LedgerID is the raw payload text joining the row to its pay-ledger entry.
	// Its PRESENCE is the goods classification (LLM-612): the key is written
	// unconditionally by handlePayResolvedActionLog and by nothing else, so a row
	// carrying it settled a pay-with-item entry — goods for coin, with a delivery
	// against it.
	//
	// Unlike RateSettled this is NOT forward-only. handlePayResolvedActionLog has
	// stamped it since LLM-105, long before the classification existed, so the seed
	// reads a correct purchase history off rows written years before the ticket.
	// The value itself is never parsed; only whether it is there.
	LedgerID string
	// LodgingGrant is the raw payload text naming the room grant a lodging
	// auto-charge extended (LLM-615). Its PRESENCE is the second goods
	// classification: the key is written only by lodger_rebook, which debits the
	// night's rate and extends the grant in one command, so a row carrying it
	// bought a night's occupancy and the delivery is already made.
	//
	// Forward-only, the shape RateSettled has: rows written before that ticket
	// carry no marker and read back Unstated. That understates a purchase rather
	// than inventing one, and it matches what the live tally holds for them —
	// nothing, since the same ticket added the call that credits it.
	//
	// The value is never parsed; only whether it is there.
	LodgingGrant string
	// CarterLeg is the raw payload text naming the residue a carter's mechanical
	// buy took (sim/carter.go settleCarterBuyLeg). Its PRESENCE is the third goods
	// classification: the key is written only by that settle, which moves the
	// goods and the coin in one step, so a row carrying it bought goods that are
	// already delivered. Forward-only like LodgingGrant; never parsed.
	CarterLeg string
	// OrderBalance is the raw payload text naming the order whose commission
	// balance a `paid` row settled at deliver_order (LLM-1015,
	// recordOrderBalancePaid). Its PRESENCE is the fourth goods classification: the
	// goods are handed over in the same command. Forward-only; never parsed.
	OrderBalance string
	// WageLaborID is the raw payload text naming the job whose unpaid wage a `paid` row paid
	// on (PayWage, LLM-1536). Its PRESENCE makes the coin a wage, like a `labored` row's.
	// Forward-only; never parsed.
	WageLaborID string
	// Service is the ServiceKind of what a sale sold, "" for goods and for a row from
	// before LLM-1440. It never makes a sale of a row by itself: it only says what a row
	// with one of the markers above bought.
	Service string
}

// service says which service the sale on a `paid` row sold. A lodging_grant row is always
// a room, so those from before the `service` key are known too.
func (row CoinPaymentRow) service() ServiceKind {
	if strings.TrimSpace(row.LodgingGrant) != "" {
		return ServiceRoom
	}
	return ServiceKind(strings.TrimSpace(row.Service))
}

// coinPaymentKindFromRow classifies a seeded row the way the live subscribers do,
// from the settlement path the payload attests to and never from its `for` text.
//
// A `labored` row needs no marker to read: the row TYPE is the classification, since
// the writer appends one only on the Completed terminal and coin moves on no other
// (LLM-613). That makes the wage the one kind the seed cannot get wrong, and it is
// fully retroactive — every `labored` row ever written is a completed wage.
//
// For a `paid` row the due check runs first. The `rate_settled` marker is historical
// since LLM-655 (the retired town rate was its only writer, from the bare-coin Pay
// command, which mints no ledger entry), so no two markers co-occur on any row ever
// written — but if a future path ever wrote a due alongside a goods marker, the due
// is the load-bearing one: it is what stops a levy reading as an order placed and
// never filled, which is the defect LLM-607 was built for. A malformed rate_settled
// reads as "not a due" rather than failing the row, and a row with no marker at all
// degrades to Unstated — the wording the record used before any classification
// existed.
//
// The two goods markers name different settlements of the same shape, so they share
// an arm rather than a kind: a pay-with-item entry that settled ACCEPTED, and a
// lodging grant the engine extended as it took the coin. Both are a sale; what was
// sold, goods or a service, is row.service (LLM-1440).
func coinPaymentKindFromRow(row CoinPaymentRow) CoinPaymentKind {
	if row.Source == CoinPaymentSourceLabored {
		return CoinPaymentForWork
	}
	if row.Source == CoinPaymentSourceRefunded {
		return CoinPaymentRefund
	}
	if strings.TrimSpace(row.WageLaborID) != "" {
		return CoinPaymentForWork
	}
	if settled, err := strconv.Atoi(strings.TrimSpace(row.RateSettled)); err == nil && settled > 0 {
		return CoinPaymentForDue
	}
	if strings.TrimSpace(row.LedgerID) != "" || strings.TrimSpace(row.LodgingGrant) != "" || strings.TrimSpace(row.CarterLeg) != "" || strings.TrimSpace(row.OrderBalance) != "" {
		if row.service() != NotAService {
			return CoinPaymentForService
		}
		return CoinPaymentForGoods
	}
	return CoinPaymentUnstated
}

// rehydrateCoinRecordOnLoad rebuilds World.CoinRecord at boot from the durable
// action log (FinalizeLoad).
//
// A partially-wired repo (catalog-only loads, tests that hand-build a
// sim.Repository without this tier) leaves CoinRecords nil — treated as "no
// history" rather than panicking, matching the loader's nil-repo tolerance
// elsewhere.
func (w *World) rehydrateCoinRecordOnLoad(ctx context.Context) error {
	if w.repo.CoinRecords == nil {
		if w.CoinRecord == nil {
			w.CoinRecord = make(map[ActorID]map[ActorID]*CoinPairRecord)
		}
		return nil
	}
	now := time.Now()
	rows, err := w.repo.CoinRecords.LoadPaymentsSince(ctx, now.Add(-w.CoinRecordWindow()))
	if err != nil {
		return err
	}
	w.CoinRecord = make(map[ActorID]map[ActorID]*CoinPairRecord)
	people := w.everybody() // what passed with somebody who is away is still remembered
	byName := actorIDsByDisplayName(people)
	var unresolved, ambiguous, malformed int
	for _, row := range rows {
		amount, convErr := strconv.Atoi(strings.TrimSpace(row.Amount))
		if convErr != nil || amount <= 0 {
			malformed++
			continue
		}
		counterpartyID, ok := resolveCoinCounterparty(row, people, byName)
		if !ok {
			// Overwhelmingly a visitor whose actor row was deleted at cleanup —
			// see the file header. Counted, not logged per row.
			if row.CounterpartyName != "" && len(byName[strings.TrimSpace(row.CounterpartyName)]) > 1 {
				ambiguous++
			} else {
				unresolved++
			}
			continue
		}
		// Which side of the row paid depends on the row shape, not on the payload —
		// a `labored` row is written from the worker's side, so its actor_id is the
		// one that RECEIVED. See CoinPaymentSource.
		payerID, payeeID := row.ActorID, counterpartyID
		if row.Source == CoinPaymentSourceLabored {
			payerID, payeeID = counterpartyID, row.ActorID
		}
		// A row whose markers are absent or malformed still belongs in the tally —
		// the payment is true, only its classification is lost, and that degrades to
		// exactly the pre-classification behaviour.
		payment := CoinPayment{At: row.At, Amount: amount, Kind: coinPaymentKindFromRow(row)}
		if payment.Kind == CoinPaymentForService {
			payment.Service = row.service()
		}
		w.recordCoinPayment(payerID, payeeID, payment)
	}
	if pairs := countCoinPairs(w.CoinRecord); pairs > 0 || unresolved > 0 || ambiguous > 0 {
		log.Printf("sim: seeded coin record for %d pair(s) from %d durable payment row(s) (%d counterpart(ies) unresolved, %d ambiguous, %d malformed)",
			pairs, len(rows), unresolved, ambiguous, malformed)
	}
	return nil
}

// resolveCoinCounterparty maps a durable row's payload-carried side onto a live
// actor — the recipient of a `paid` row, the employer of a `labored` one. Prefers
// the stamped id, then falls back to an exact display-name match, which must be
// UNIQUE — a name shared by two actors identifies neither, and mis-attributing money
// is worse than omitting it.
//
// The uniqueness rule is not theoretical: the village currently holds eight actors
// all displaying as "Duck". Nothing pays a duck, so it costs no row today, but any
// future payload keyed by name inherits the same hazard.
//
// The fallback runs for a STALE stamped id too, not only for an absent one. A
// stamped id naming an actor that no longer exists carries no information, and
// refusing there would drop a row whose display name still identifies exactly one
// live actor — producing "no coin has passed between you" about money the durable
// record plainly holds, which is the failure this whole mechanism exists to prevent
// (code_review, LLM-572). Falling through costs nothing: the name path applies the
// same uniqueness rule, so an ambiguous name is still refused.
func resolveCoinCounterparty(row CoinPaymentRow, actors map[ActorID]*Actor, byName map[string][]ActorID) (ActorID, bool) {
	if id := ActorID(strings.TrimSpace(row.CounterpartyActorID)); id != "" {
		if _, ok := actors[id]; ok {
			return id, true
		}
	}
	ids := byName[strings.TrimSpace(row.CounterpartyName)]
	if len(ids) != 1 {
		return "", false
	}
	return ids[0], true
}

// actorIDsByDisplayName indexes live actors by display name for the seed's
// historical fallback. Returns every id per name so the caller can refuse an
// ambiguous match rather than pick one.
func actorIDsByDisplayName(actors map[ActorID]*Actor) map[string][]ActorID {
	out := make(map[string][]ActorID, len(actors))
	for id, a := range actors {
		if a == nil {
			continue
		}
		name := strings.TrimSpace(a.DisplayName)
		if name == "" {
			continue
		}
		out[name] = append(out[name], id)
	}
	return out
}

// countCoinPairs totals the ordered pairs held, for the seed's log line.
func countCoinPairs(rec map[ActorID]map[ActorID]*CoinPairRecord) int {
	n := 0
	for _, byPeer := range rec {
		n += len(byPeer)
	}
	return n
}
