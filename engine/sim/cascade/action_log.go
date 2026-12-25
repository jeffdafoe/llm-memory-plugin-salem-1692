package cascade

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// action_log.go — append-only in-memory action log substrate driver.
// Wires seventeen event subscribers (Spoke / Paid / PayOfferReceived /
// PayWithItemResolved / PayCountered / ItemConsumed / ItemGathered /
// SourceActivityStarted / OrderDelivered / ActorArrived / ActorLeftStructure /
// TookBreak / StayingOpen / LaborOfferReceived / LaborOfferAccepted /
// LaborResolved) to translate engine
// events into sim.ActionLogEntry rows, and spawns a sweep goroutine that
// periodically compacts the log via sim.CompactActionLog. PayWithItemResolved
// has two subscribers — one for the Accepted terminal (the settled sale) and one
// for the Declined terminal (LLM-283 feed-only negotiation beat). LaborResolved
// also has two — the paid Completed wage and the unpaid finish (LLM-1014).
//
// Subscribers run inline on the world goroutine via emit dispatch;
// the sweep goroutine runs off-world and routes mutations through
// SendContext. Same split as cascade/idle_backstop.go and the rest of
// the cascade slices.
//
// Lifecycle:
//
//   RegisterActionLog(ctx, w)
//   ├─> w.Subscribe(handleSpokeActionLog)
//   ├─> w.Subscribe(handlePaidActionLog)
//   ├─> w.Subscribe(handleOfferedActionLog)
//   ├─> w.Subscribe(handlePayResolvedActionLog)
//   ├─> w.Subscribe(handleDeclinedActionLog)
//   ├─> w.Subscribe(handleCounteredActionLog)
//   ├─> w.Subscribe(handleConsumedActionLog)
//   ├─> w.Subscribe(handleGatheredActionLog)
//   ├─> w.Subscribe(handleProducedActionLog)
//   ├─> w.Subscribe(handleRepairingActionLog)
//   ├─> w.Subscribe(handleOrderDeliveredActionLog)
//   ├─> w.Subscribe(handleActorArrivedActionLog)
//   ├─> w.Subscribe(handleActorLeftStructureActionLog)
//   ├─> w.Subscribe(handleTookBreakActionLog)
//   ├─> w.Subscribe(handleStayedOpenActionLog)
//   ├─> w.Subscribe(handleSolicitedWorkActionLog)
//   ├─> w.Subscribe(handleHiredActionLog)
//   ├─> w.Subscribe(handleLaborResolvedActionLog)
//   ├─> w.Subscribe(handleLaborUnpaidActionLog)
//   ├─> w.Subscribe(handleLaborLapseActionLog)
//   └─> go runActionLogSweep(ctx, w)
//        ├─> immediate first compaction
//        └─> time.Ticker @ ActionLogSweepInterval until ctx.Done
//
// What this slice does NOT do:
//
//   - No HuddleJoined / HuddleConcluded subscriber. v1 logged
//     engine-source enter_huddle rows; v1's chronicler digest didn't
//     consume them, and v2's MVP consumers don't either. Add when a
//     concrete consumer wants it.
//   - Pay-ledger deliberation outcomes DO port (LLM-283): offered /
//     declined / countered rows drive the Village activity feed so a
//     multi-round haggle no longer reads as dead air. They are FEED-ONLY —
//     isFeedOnlyActionType filters them out of the atmosphere digest and
//     narrative consolidation so NPC behavior is unchanged. Gift offers /
//     declines (IsGift) are skipped: a one-way give isn't a purchase haggle
//     and would render with backwards buy-phrasing.
//   - No Summon / SummonFailed — chronicler-dispatch is gone in v2;
//     summon may never port.
//   - No durable sink wire-through. The repo's ActionLogSink stays a
//     noop; the cascade slice is purely in-memory + read-back inside
//     the engine.

// defaultActionLogSweepInterval is the fallback cadence when
// WorldSettings.ActionLogSweepInterval is unset. 1h gives detection
// latency ≤ 1h against the 48h retention default; entries past
// retention are still tens of hours stale, the sweep cadence just
// controls how promptly memory is reclaimed.
const defaultActionLogSweepInterval = 1 * time.Hour

// RegisterActionLog wires the seventeen event subscribers and spawns the
// compaction sweep goroutine. Must run on the world goroutine — call
// before World.Run, or from inside a Command.Fn.
//
// Idempotency: registering twice would double-write every action log
// entry. The substrate doesn't dedup at append time (the slice is
// append-only by contract). Wiring guards live at the registration
// site — Don't register twice.
//
// Panics on nil w (wiring guard, mirrors RegisterAtmosphere /
// RegisterConsolidation / RegisterIdleBackstop).
func RegisterActionLog(ctx context.Context, w *sim.World) {
	if w == nil {
		panic("cascade: RegisterActionLog requires a non-nil world")
	}
	w.Subscribe(sim.SubscriberFunc(handleSpokeActionLog))
	w.Subscribe(sim.SubscriberFunc(handlePaidActionLog))
	w.Subscribe(sim.SubscriberFunc(handleOfferedActionLog))
	w.Subscribe(sim.SubscriberFunc(handlePayResolvedActionLog))
	w.Subscribe(sim.SubscriberFunc(handleDeclinedActionLog))
	w.Subscribe(sim.SubscriberFunc(handleCounteredActionLog))
	w.Subscribe(sim.SubscriberFunc(handleConsumedActionLog))
	w.Subscribe(sim.SubscriberFunc(handleGatheredActionLog))
	w.Subscribe(sim.SubscriberFunc(handleProducedActionLog))
	w.Subscribe(sim.SubscriberFunc(handleRepairingActionLog))
	w.Subscribe(sim.SubscriberFunc(handleOrderDeliveredActionLog))
	w.Subscribe(sim.SubscriberFunc(handleActorArrivedActionLog))
	w.Subscribe(sim.SubscriberFunc(handleActorLeftStructureActionLog))
	w.Subscribe(sim.SubscriberFunc(handleTookBreakActionLog))
	w.Subscribe(sim.SubscriberFunc(handleStayedOpenActionLog))
	w.Subscribe(sim.SubscriberFunc(handleClosedEarlyActionLog))
	w.Subscribe(sim.SubscriberFunc(handleSolicitedWorkActionLog))
	w.Subscribe(sim.SubscriberFunc(handleHiredActionLog))
	w.Subscribe(sim.SubscriberFunc(handleLaborResolvedActionLog))
	w.Subscribe(sim.SubscriberFunc(handleLaborUnpaidActionLog))
	w.Subscribe(sim.SubscriberFunc(handleLaborLapseActionLog))
	w.Subscribe(sim.SubscriberFunc(handleOmenNoticedActionLog))
	w.Subscribe(sim.SubscriberFunc(handleWardPlacedActionLog))
	// Cadence contract, phase one — default now, settings-resolved interval once the
	// goroutine can read it (LLM-395; see RegisterIdleBackstop).
	w.RegisterTicker("action_log", defaultActionLogSweepInterval)
	go runActionLogSweep(ctx, w)
}

// handleSpokeActionLog appends a row when a speak tool call commits.
// One row per speaker — recipients don't get their own rows (the
// action is "spoke", not "heard"; cross-actor narrative pickup
// happens via C2's same-huddle peer filter).
func handleSpokeActionLog(w *sim.World, evt sim.Event) {
	spoke, ok := evt.(*sim.Spoke)
	if !ok {
		return
	}
	entry := sim.ActionLogEntry{
		ActorID:    spoke.SpeakerID,
		OccurredAt: spoke.At,
		ActionType: sim.ActionTypeSpoke,
		Text:       spoke.Text,
		HuddleID:   spoke.HuddleID,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append spoke (speaker %q event %d): %v",
			spoke.SpeakerID, spoke.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): structured row for the agent_action_log
	// audit table that feeds the stateful NPCs' dream memory. payload.text is
	// the verbatim utterance — the distiller renders it as quoted dialogue.
	display, source := actorDisplayAndSource(w, spoke.SpeakerID)
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     spoke.SpeakerID,
		OccurredAt:  spoke.At,
		ActionType:  sim.ActionTypeSpoke,
		Payload:     map[string]any{"text": spoke.Text},
		SpeakerName: display,
		HuddleID:    spoke.HuddleID,
		Source:      source,
	})
}

// handlePaidActionLog appends a row when a pay tool call commits.
// The `paid` row is the buyer's — pay is buyer-initiated, and that row alone
// carries the coin (the coin-record boot seed reads it). The seller's reactor
// gets a PaidWarrantReason, which lasts one turn. Neither memory reader picks the
// buyer's row up for the seller: the day push carries only an actor's own rows
// plus overheard speech, and the narrative consolidation only its own entries.
// So the seller also gets its own `settled` entry and row (LLM-1019,
// sim.RecordPassiveSettlement), never a second `paid` row.
func handlePaidActionLog(w *sim.World, evt sim.Event) {
	paid, ok := evt.(*sim.Paid)
	if !ok {
		return
	}
	huddleID := sim.HuddleID("")
	if buyer, ok := w.Actors[paid.BuyerID]; ok {
		huddleID = buyer.CurrentHuddleID
	}
	entry := sim.ActionLogEntry{
		ActorID:    paid.BuyerID,
		OccurredAt: paid.At,
		ActionType: sim.ActionTypePaid,
		Text:       paid.ForText,
		HuddleID:   huddleID,
		// ZBBS-WORK-377: recipient (seller) + amount for the PC talk-panel
		// narration ("X pays Y N coins for Z."). Empty name → renderer drops
		// the recipient; the lean ring keeps only ForText otherwise.
		CounterpartyName: actorDisplayNameOrEmpty(w, paid.SellerID),
		Amount:           paid.Amount,
	}
	if paid.Wage != nil {
		entry.PayItems = append([]sim.ItemKindQty(nil), paid.Wage.Goods...)
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append paid (buyer %q event %d): %v",
			paid.BuyerID, paid.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376). Buyer side: recipient is the seller's
	// display name; amount + for-text carry the transaction detail the lean
	// ring drops (ring keeps only ForText).
	display, source := actorDisplayAndSource(w, paid.BuyerID)
	payload := map[string]any{
		"recipient": actorDisplayName(w, paid.SellerID),
		"amount":    paid.Amount,
		// LLM-572: the recipient's id alongside its name. The coin-record boot seed
		// reads these rows back and has to key them by actor; a display name is all
		// that was ever stored, so historical rows resolve by an exact-name lookup
		// that must refuse an ambiguous match. Stamping the id makes every future
		// seed exact.
		"recipient_actor_id": string(paid.SellerID),
	}
	if paid.ForText != "" {
		payload["for"] = paid.ForText
	}
	// LLM-572: credit the in-memory coin tally from the same place, and under the
	// same conditions, as the durable row it is seeded from. Keeping the two writes
	// together is what guarantees the live tally and a post-restart seed agree.
	//
	// A bare pay is Unstated, not a purchase (LLM-612). Coin can leave this path for
	// a wage, a gift, a tip or a hand-to-hand debt as readily as for goods, and the
	// only thing distinguishing them is the payer's own `for` text — the untrusted
	// half this record refuses. Calling them all purchases to tidy up the render
	// would be the exact mistake in the other direction. (Until LLM-655 this path
	// also stamped `rate_settled` and recorded a due when the coin discharged the
	// LLM-557 town rate; that levy is retired, and the estate rate that replaced it
	// is engine-collected and never passes through here. Rows already carrying the
	// marker still read back as dues at boot.)
	//
	// A payment on a recorded wage debt (LLM-1536) is the exception: the engine knows what
	// it was for. wage_labor_id is its marker, for the boot seed and for the court.
	kind := sim.CoinPaymentUnstated
	if paid.Wage != nil {
		kind = sim.CoinPaymentForWork
		payload["wage_labor_id"] = uint64(paid.Wage.LaborID)
		if len(paid.Wage.Goods) > 0 {
			payload["pay_items"] = goodsPayload(paid.Wage.Goods)
		}
	}
	if paid.Amount > 0 { // a wage can be paid in goods alone
		w.RecordCoinPaid(paid.BuyerID, paid.SellerID, paid.Amount, paid.At, kind)
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     paid.BuyerID,
		OccurredAt:  paid.At,
		ActionType:  sim.ActionTypePaid,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    huddleID,
		Source:      source,
	})
	// LLM-1019: the seller's own memory of the coin it took. The payer's `for`
	// text goes in the payload for the audit only; see PaymentSettledNarration for
	// why the memory line leaves it out.
	buyerName := actorDisplayNameOrEmpty(w, paid.BuyerID)
	var extra map[string]any
	if paid.ForText != "" {
		extra = map[string]any{"for": paid.ForText}
	}
	settlement, text := sim.SettlementPayment, sim.PaymentSettledNarration(buyerName, paid.Amount)
	if paid.Wage != nil {
		settlement, text = sim.SettlementWage, sim.LateWageSettledNarration(buyerName, paid.Wage.Payment, paid.Wage.Left)
		extra["labor_id"] = uint64(paid.Wage.LaborID) // a wage payment always has a ForText
	}
	sim.RecordPassiveSettlement(w, sim.PassiveSettlement{
		PartyID:          paid.SellerID,
		CounterpartyID:   paid.BuyerID,
		CounterpartyName: buyerName,
		Kind:             settlement,
		Amount:           paid.Amount,
		Text:             text,
		Extra:            extra,
		At:               paid.At,
	})
}

// handlePayResolvedActionLog appends a Paid row when a pay-with-item ledger
// entry settles ACCEPTED (ZBBS-HOME-434). The Paid event only fires from the
// bare-coin sim.Pay command — since ZBBS-HOME-430 NPC commerce goes
// exclusively through the ledger, so without this bridge no transaction ever
// reached the action log: the Village activity tab and the dream-feeding
// durable log both showed speech and consumption but never the sale between
// them. Same buyer-side single-row shape as handlePaidActionLog; the
// renderer's existing ActionTypePaid case narrates it ("X pays Y N coins for
// Z."). An accepted gift is a `paid` row too, with an empty for-text: nothing was
// bought, and the goods given are in PayItems / pay_items. court_dealings.go reads
// the empty text on a ledger row as the mark of a gift; the ring entry carries
// IsGift. Non-accepted terminals (declined / withdrawn / expired / failed_*)
// append nothing — no money moved.
func handlePayResolvedActionLog(w *sim.World, evt sim.Event) {
	resolved, ok := evt.(*sim.PayWithItemResolved)
	if !ok {
		return
	}
	if resolved.TerminalState != sim.PayTerminalStateAccepted {
		return
	}
	// Total quantity across consumers — the event carries per-consumer qty
	// (group orders), and the narrated beat should state the whole bundle.
	// Empty ConsumerIDs is the buyer-only shape (the common single-buyer
	// purchase snapshots no consumer list) and counts as one consumer.
	consumerCount := len(resolved.ConsumerIDs)
	if consumerCount == 0 {
		consumerCount = 1
	}
	forText := formatGoods(resolved.ItemKind, resolved.QtyPerConsumer, resolved.Lines, consumerCount)
	entry := sim.ActionLogEntry{
		ActorID:          resolved.BuyerID,
		OccurredAt:       resolved.At,
		ActionType:       sim.ActionTypePaid,
		Text:             forText,
		HuddleID:         resolved.HuddleID,
		CounterpartyName: actorDisplayNameOrEmpty(w, resolved.SellerID),
		Amount:           resolved.Charged, // LLM-1015: the coin that moved (a commission deposit, not the price)
		// Snapshot the goods leg into the ring entry rather than aliasing the
		// event's slice — the entry outlives the event by many ticks, so it must
		// own its data (mirrors sim.cloneItemKindQtys at the event/entry boundary).
		PayItems: append([]sim.ItemKindQty(nil), resolved.PayItems...),
		Goods:    boughtGoods(resolved.ItemKind, resolved.QtyPerConsumer, resolved.Lines, consumerCount),
		IsGift:   resolved.IsGift,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append pay-resolved (buyer %q ledger %d event %d): %v",
			resolved.BuyerID, resolved.LedgerID, resolved.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376) — same shape as the bare-pay row so the
	// dream distiller reads both identically.
	display, source := actorDisplayAndSource(w, resolved.BuyerID)
	payload := map[string]any{
		"recipient": actorDisplayName(w, resolved.SellerID),
		"amount":    resolved.Charged, // LLM-1015: the coin that moved; the coin-record seed reads it
		"for":       forText,
		// LLM-572: see handlePaidActionLog — the coin-record seed keys on this.
		"recipient_actor_id": string(resolved.SellerID),
	}
	// LLM-572: credit the coin tally. Amount is 0 on a pure barter, which
	// RecordCoinPaid drops — no coin passed, and this is a record of coin.
	//
	// Never a due (LLM-607): a ledger settlement is always a purchase, of goods or of a
	// service (LLM-1440), and it has something against it, which is the very thing a
	// due does not. A sale of several goods has no ItemKind, and no service can be in one.
	// LLM-612 turns that reasoning into the classification it always implied — this
	// is the one settlement path the engine can call a purchase on its own evidence,
	// without reading a word the payer wrote. The durable half is payload.ledger_id
	// below, which the boot seed reads back for the same conclusion.
	service := sim.ServiceKindOf(w.ItemKinds, resolved.ItemKind)
	w.RecordCoinPaidForSale(resolved.BuyerID, resolved.SellerID, resolved.Charged, resolved.At, service)
	sim.StampService(payload, service)
	// LLM-105: record the FULL settlement terms so the durable audit trail can tell a
	// paid sale from a barter from a zero-value give-away. `amount` alone is ambiguous
	// — a 0-coin barter and a 0-coin free gift both read amount:0; only the goods leg
	// distinguishes them. pay_items is the barter goods the buyer paid WITH (omitted
	// for a pure-coin pay); ledger_id joins the row back to its pay-ledger entry;
	// consume_now marks an eat-here settlement (mints no Order; its durable
	// pay_ledger row is written by the accept-time write-through instead —
	// sim.OrderlessSettlementSink, LLM-246). These are audit-only additions — the
	// narration keys (recipient/amount/for) the renderer + dream distiller read are
	// unchanged, so the bare-pay and pay-with-item rows still narrate identically.
	// ItemKindQty has no json tags, so write the goods in an explicit {item,qty} shape.
	if len(resolved.PayItems) > 0 {
		goods := make([]map[string]any, 0, len(resolved.PayItems))
		for _, pi := range resolved.PayItems {
			goods = append(goods, map[string]any{"item": string(pi.Kind), "qty": pi.Qty})
		}
		payload["pay_items"] = goods
	}
	payload["ledger_id"] = resolved.LedgerID
	payload["consume_now"] = resolved.ConsumeNow
	// LLM-1015: on a partial-payment commission `amount` is the deposit that moved;
	// the agreed price rides beside it for the audit. The balance gets its own
	// `paid` row at deliver_order (order_balance marker).
	if resolved.Charged != resolved.Amount {
		payload["price"] = resolved.Amount
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     resolved.BuyerID,
		OccurredAt:  resolved.At,
		ActionType:  sim.ActionTypePaid,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    resolved.HuddleID,
		Source:      source,
	})
	if resolved.IsGift {
		recordGiftSettlement(w, resolved)
	} else {
		recordSellerSaleSettlement(w, resolved, consumerCount)
	}
}

// recordGiftSettlement writes the `settled` entry and row of the one who took a gift
// (LLM-1419). A gift rides the sale event with the roles inverted: BuyerID is the
// giver, SellerID the one who receives, and the goods are in PayItems.
//
// A player who takes a gift gets the row too, as a player who sells does. It is not
// a second line in the talk panel: renderActionLogEntry has no words for `settled`,
// so the panel shows only the giver's entry.
func recordGiftSettlement(w *sim.World, resolved *sim.PayWithItemResolved) {
	giverName := actorDisplayNameOrEmpty(w, resolved.BuyerID)
	sim.RecordPassiveSettlement(w, sim.PassiveSettlement{
		PartyID:          resolved.SellerID,
		CounterpartyID:   resolved.BuyerID,
		CounterpartyName: giverName,
		Kind:             sim.SettlementGift,
		Text:             sim.GiftSettledNarration(w, giverName, resolved.PayItems),
		// `goods` is what the party of the row received here, and what it let go on a
		// sale row. The `settlement` key tells which.
		Extra: map[string]any{
			"ledger_id": resolved.LedgerID,
			"goods":     goodsPayload(resolved.PayItems),
		},
		At: resolved.At,
	})
}

// goodsPayload is a list of goods for a durable row. ItemKindQty has no json tags,
// so the goods go in the explicit {item,qty} shape.
func goodsPayload(goods []sim.ItemKindQty) []map[string]any {
	out := make([]map[string]any, 0, len(goods))
	for _, g := range goods {
		out = append(out, map[string]any{"item": string(g.Kind), "qty": g.Qty})
	}
	return out
}

// receiversPayload names who got the goods of a sale, for a durable row.
func receiversPayload(w *sim.World, consumerIDs []sim.ActorID) []map[string]any {
	out := make([]map[string]any, 0, len(consumerIDs))
	for _, id := range consumerIDs {
		out = append(out, map[string]any{"id": string(id), "name": actorDisplayName(w, id)})
	}
	return out
}

// recordSellerSaleSettlement writes the seller's own `settled` entry and row for
// an accepted pay-with-item (LLM-1019), on both the slow path (the seller's
// accept_pay) and the fast path (a quote take, which the seller never sees until
// its next turn). The buyer's `paid` row stays the only coin record.
//
// Not for a gift, which has its own line (recordGiftSettlement).
//
// The commission test reads the Order the accept minted. It is safe here because
// the event is emitted after commitPayTransfer, in the same Command, so the Order
// is already in w.Orders and still Ready.
func recordSellerSaleSettlement(w *sim.World, resolved *sim.PayWithItemResolved, consumerCount int) {
	// The whole lot the seller let go, scaled by the consumer count the same way
	// the buyer's for-text is.
	goods := boughtGoods(resolved.ItemKind, resolved.QtyPerConsumer, resolved.Lines, consumerCount)
	buyerName := actorDisplayNameOrEmpty(w, resolved.BuyerID)
	extra := map[string]any{
		"ledger_id":  resolved.LedgerID,
		"goods":      goodsPayload(goods),
		"took_quote": resolved.BuyerTookQuote,
	}
	if len(resolved.PayItems) > 0 {
		extra["pay_items"] = goodsPayload(resolved.PayItems)
	}
	// LLM-1015: amount is the coin that moved; on a partial-payment commission the
	// agreed price rides beside it, as on the buyer's row.
	if resolved.Charged != resolved.Amount {
		extra["price"] = resolved.Amount
	}

	kind := sim.SettlementSale
	text := sim.SaleSettledNarration(w, buyerName, goods, resolved.Charged, resolved.PayItems)
	if load, byCart := sim.CartLoadTakenFor(w, resolved.SellerID, resolved.LedgerID); byCart {
		// LLM-1578: sold, and still in the yard until the ox cart takes it.
		kind = sim.SettlementCommission
		text = sim.CartLoadSettledNarration(w, buyerName, goods, load)
		extra["balance_due"] = 0
		extra["cart_fee"] = load.Fee
	} else if taken, isCommission := sim.CommissionTakenFor(w, resolved.SellerID, resolved.LedgerID); isCommission {
		kind = sim.SettlementCommission
		text = sim.CommissionSettledNarration(w, buyerName, goods, resolved.Charged, resolved.PayItems, taken.BalanceDue)
		extra["balance_due"] = taken.BalanceDue
	} else if job, isWork := sim.WrightJobTakenFor(w, resolved.SellerID, resolved.LedgerID); isWork {
		// LLM-1428: the wright's work is owed too, and "bought for 8 coins" would
		// give a deposit as the price of work already done.
		kind = sim.SettlementCommission
		text = sim.WorkSettledNarration(w, buyerName, goods, resolved.Charged, job.BalanceDue)
		extra["balance_due"] = job.BalanceDue
	}
	// LLM-1520: say who the goods were for when that is not the buyer alone.
	if names := sim.SaleReceiversPhrase(w, resolved.BuyerID, resolved.ConsumerIDs); names != "" {
		text += " It was for " + names + "."
		extra["received_by"] = receiversPayload(w, resolved.ConsumerIDs)
	}
	sim.RecordPassiveSettlement(w, sim.PassiveSettlement{
		PartyID:          resolved.SellerID,
		CounterpartyID:   resolved.BuyerID,
		CounterpartyName: buyerName,
		Kind:             kind,
		Amount:           resolved.Charged,
		Text:             text,
		Extra:            extra,
		At:               resolved.At,
	})
}

// handleOfferedActionLog appends a row when a buyer's slow-path pay_with_item
// mints (or renews via in_response_to) a pending pay-ledger offer — the
// PayOfferReceived event (LLM-283). Buyer-side single row: ActorID is the buyer
// (the offer is theirs), the seller is the counterparty, Amount is the coin offer
// (0 for goods-only barter), Text is the wanted-item summary, and PayItems carries
// the barter give-goods (LLM-431). The buyer + seller share
// the offer's HuddleID by construction (co-presence is required to offer), so the
// same-huddle talk-panel backload reaches the seller. Fast-path / auto-match
// quote-takes never emit PayOfferReceived (they mint already-accepted), so only a
// genuinely-pending offer — the dead-air the feed was missing — logs a row.
//
// Gift offers (give_goods, IsGift) also emit PayOfferReceived but are skipped
// here: a one-way give isn't a purchase/barter haggle, so it doesn't belong in
// the offer feed line.
func handleOfferedActionLog(w *sim.World, evt sim.Event) {
	offer, ok := evt.(*sim.PayOfferReceived)
	if !ok {
		return
	}
	if e := w.PayLedger[offer.LedgerID]; e != nil && e.IsGift {
		return
	}
	// Total quantity across consumers (group orders): the event carries
	// per-consumer qty; the narrated beat states the whole bundle. Empty
	// ConsumerIDs is the buyer-only shape and counts as one consumer.
	consumerCount := len(offer.ConsumerIDs)
	if consumerCount == 0 {
		consumerCount = 1
	}
	qty := offer.QtyPerConsumer * consumerCount
	entry := sim.ActionLogEntry{
		ActorID:          offer.BuyerID,
		OccurredAt:       offer.At,
		ActionType:       sim.ActionTypeOffered,
		Text:             formatGoods(offer.ItemKind, offer.QtyPerConsumer, offer.Lines, consumerCount),
		HuddleID:         offer.HuddleID,
		CounterpartyName: actorDisplayNameOrEmpty(w, offer.SellerID),
		Amount:           offer.Amount,
		// Snapshot the barter give-goods (LLM-431) so the feed renderer can show
		// what the buyer offered to hand over — a goods-only offer (Amount 0)
		// otherwise narrates as "<buyer> offers <seller> for <item>", dropping the
		// give side. Own the slice rather than alias the event's (the entry outlives
		// the event; mirrors the Paid path above).
		PayItems: append([]sim.ItemKindQty(nil), offer.PayItems...),
		Goods:    boughtGoods(offer.ItemKind, offer.QtyPerConsumer, offer.Lines, consumerCount),
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append offered (buyer %q ledger %d event %d): %v",
			offer.BuyerID, offer.LedgerID, offer.EventID(), err)
		return
	}
	// Durable mirror (LLM-283): ledger_id + terms so the whole haggle is
	// reconstructable from agent_action_log alone (the side benefit) — buyer is
	// the speaker, seller the counterparty. The row lands in agent_action_log for
	// tracing/audit, but the sim-conversation distiller DROPS these unmapped kinds
	// from dream narration (memory-api, its unmapped-kind default), so it does NOT
	// feed NPC dream memory — this is durable audit only, not a dream beat.
	display, source := actorDisplayAndSource(w, offer.BuyerID)
	payload := map[string]any{
		"ledger_id": offer.LedgerID,
		"item":      string(offer.ItemKind),
		"qty":       qty,
		"amount":    offer.Amount,
		"seller":    actorDisplayName(w, offer.SellerID),
	}
	addGoodsLines(payload, offer.Lines, consumerCount)
	// LLM-431: record the barter give-goods so the durable audit captures the full
	// offer terms — a goods-only barter reads amount:0, and pay_items is what the
	// buyer offered in trade. Same {item,qty} shape + non-empty gate as the Paid
	// mirror above (ItemKindQty has no json tags, so serialize explicitly).
	if len(offer.PayItems) > 0 {
		goods := make([]map[string]any, 0, len(offer.PayItems))
		for _, pi := range offer.PayItems {
			goods = append(goods, map[string]any{"item": string(pi.Kind), "qty": pi.Qty})
		}
		payload["pay_items"] = goods
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     offer.BuyerID,
		OccurredAt:  offer.At,
		ActionType:  sim.ActionTypeOffered,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    offer.HuddleID,
		Source:      source,
	})
}

// handleDeclinedActionLog appends a row when a seller's decline_pay flips a
// pending purchase offer to the Declined terminal — a PayWithItemResolved with
// TerminalState=Declined (LLM-283). It rides the same event as
// handlePayResolvedActionLog (which owns the Accepted terminal); the two split by
// TerminalState so each keeps a single, readable body. Seller-side single row:
// ActorID is the seller (the decline is theirs), the buyer is the counterparty.
// No coins move. Other terminals (withdrawn / expired / failed_*) log nothing.
//
// Gift declines (decline_gift, IsGift) also reach this terminal but are skipped —
// a declined give isn't a purchase haggle (see handleOfferedActionLog).
func handleDeclinedActionLog(w *sim.World, evt sim.Event) {
	resolved, ok := evt.(*sim.PayWithItemResolved)
	if !ok {
		return
	}
	if resolved.TerminalState != sim.PayTerminalStateDeclined {
		return
	}
	if e := w.PayLedger[resolved.LedgerID]; e != nil && e.IsGift {
		return
	}
	consumerCount := len(resolved.ConsumerIDs)
	if consumerCount == 0 {
		consumerCount = 1
	}
	qty := resolved.QtyPerConsumer * consumerCount
	entry := sim.ActionLogEntry{
		ActorID:          resolved.SellerID,
		OccurredAt:       resolved.At,
		ActionType:       sim.ActionTypeDeclined,
		Text:             formatGoods(resolved.ItemKind, resolved.QtyPerConsumer, resolved.Lines, consumerCount),
		HuddleID:         resolved.HuddleID,
		CounterpartyName: actorDisplayNameOrEmpty(w, resolved.BuyerID),
		Amount:           resolved.Amount,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append declined (seller %q ledger %d event %d): %v",
			resolved.SellerID, resolved.LedgerID, resolved.EventID(), err)
		return
	}
	display, source := actorDisplayAndSource(w, resolved.SellerID)
	payload := map[string]any{
		"ledger_id": resolved.LedgerID,
		"item":      string(resolved.ItemKind),
		"qty":       qty,
		"amount":    resolved.Amount,
		"buyer":     actorDisplayName(w, resolved.BuyerID),
	}
	addGoodsLines(payload, resolved.Lines, consumerCount)
	// LLM-1439: the goods that were offered. Always there, [] for an offer in coins: the
	// key tells the Magistrate that amount and pay_items are the whole offer. The rows
	// from before it lack the goods and do not show that.
	payload["pay_items"] = goodsPayload(resolved.PayItems)
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     resolved.SellerID,
		OccurredAt:  resolved.At,
		ActionType:  sim.ActionTypeDeclined,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    resolved.HuddleID,
		Source:      source,
	})
}

// handleCounteredActionLog appends a row when a seller's counter_pay flips a
// pending offer to the Countered terminal — the PayCountered event (LLM-283).
// Seller-side single row: ActorID is the seller (the counter is theirs), the
// buyer is the counterparty, Amount is the seller's counter price (CounterAmount;
// a non-increasing counter is coerced to an accept upstream and emits no
// PayCountered, so a countered row always carries a genuine new price). ledger_id
// is the PARENT entry — the buyer's response is a fresh chained entry with its
// own id. Gift entries aren't counterable in practice, but skip IsGift for
// symmetry with the offered / declined handlers.
func handleCounteredActionLog(w *sim.World, evt sim.Event) {
	countered, ok := evt.(*sim.PayCountered)
	if !ok {
		return
	}
	if e := w.PayLedger[countered.ParentID]; e != nil && e.IsGift {
		return
	}
	consumerCount := len(countered.ConsumerIDs)
	if consumerCount == 0 {
		consumerCount = 1
	}
	qty := countered.QtyPerConsumer * consumerCount
	entry := sim.ActionLogEntry{
		ActorID:          countered.SellerID,
		OccurredAt:       countered.At,
		ActionType:       sim.ActionTypeCountered,
		Text:             formatGoods(countered.ItemKind, countered.QtyPerConsumer, countered.Lines, consumerCount),
		HuddleID:         countered.HuddleID,
		CounterpartyName: actorDisplayNameOrEmpty(w, countered.BuyerID),
		Amount:           countered.CounterAmount,
		PayItems:         append([]sim.ItemKindQty(nil), countered.CounterPayItems...),
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append countered (seller %q ledger %d event %d): %v",
			countered.SellerID, countered.ParentID, countered.EventID(), err)
		return
	}
	// Durable mirror (LLM-283): original_amount alongside the counter amount so
	// the durable trail shows the price MOVE, not just the new number.
	display, source := actorDisplayAndSource(w, countered.SellerID)
	payload := map[string]any{
		"ledger_id":       countered.ParentID,
		"item":            string(countered.ItemKind),
		"qty":             qty,
		"amount":          countered.CounterAmount,
		"original_amount": countered.OriginalAmount,
		"buyer":           actorDisplayName(w, countered.BuyerID),
	}
	addGoodsLines(payload, countered.Lines, consumerCount)
	// LLM-1432: the goods the seller asks for, in the shape and under the key of the
	// buyer's offer above. Without them a counter for goods alone reads as 0 coins to the
	// Magistrate. Left out for a counter in coins, as there.
	if len(countered.CounterPayItems) > 0 {
		payload["pay_items"] = goodsPayload(countered.CounterPayItems)
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     countered.SellerID,
		OccurredAt:  countered.At,
		ActionType:  sim.ActionTypeCountered,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    countered.HuddleID,
		Source:      source,
	})
}

// handleConsumedActionLog appends a row when a consume tool call
// commits. Text is the item kind (with qty prefix when qty > 1) —
// matches the digest-side rendering shape ("ate 1x ale").
func handleConsumedActionLog(w *sim.World, evt sim.Event) {
	consumed, ok := evt.(*sim.ItemConsumed)
	if !ok {
		return
	}
	huddleID := sim.HuddleID("")
	if actor, ok := w.Actors[consumed.ActorID]; ok {
		huddleID = actor.CurrentHuddleID
	}
	entry := sim.ActionLogEntry{
		ActorID:    consumed.ActorID,
		OccurredAt: consumed.At,
		ActionType: sim.ActionTypeConsumed,
		Text:       formatItemQty(consumed.Kind, consumed.Qty),
		Goods:      []sim.ItemKindQty{{Kind: consumed.Kind, Qty: consumed.Qty}},
		HuddleID:   huddleID,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append consumed (actor %q event %d): %v",
			consumed.ActorID, consumed.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): item + qty as structured fields.
	// "kept" (ZBBS-WORK-391) records needs-clamp surplus the actor pocketed,
	// only when non-zero — keeps the common row shape unchanged.
	payload := map[string]any{"item": string(consumed.Kind), "qty": consumed.Qty}
	if consumed.Kept > 0 {
		payload["kept"] = consumed.Kept
	}
	display, source := actorDisplayAndSource(w, consumed.ActorID)
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     consumed.ActorID,
		OccurredAt:  consumed.At,
		ActionType:  sim.ActionTypeConsumed,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    huddleID,
		Source:      source,
	})
}

// handleGatheredActionLog appends a row when a gather commits — an NPC via
// the `gather` tool or a PC via POST /api/village/pc/gather, both of which
// emit ItemGathered post-validation. Mirrors handleConsumedActionLog: Text is
// the harvested item kind (with qty prefix when qty > 1). Text carries the item
// alone; the source object's display name rides in CounterpartyName so the
// talk-panel line can read "…from the Well" without overloading the parseable
// Text field the digest/consolidation readers consume.
func handleGatheredActionLog(w *sim.World, evt sim.Event) {
	gathered, ok := evt.(*sim.ItemGathered)
	if !ok {
		return
	}
	huddleID := sim.HuddleID("")
	if actor, ok := w.Actors[gathered.ActorID]; ok {
		huddleID = actor.CurrentHuddleID
	}
	sourceName := objectDisplayName(w, gathered.ObjectID)
	if animal := w.Actors[gathered.AnimalID]; gathered.AnimalID != "" && animal != nil {
		sourceName = animal.DisplayName
	}
	entry := sim.ActionLogEntry{
		ActorID:          gathered.ActorID,
		OccurredAt:       gathered.At,
		ActionType:       sim.ActionTypeGathered,
		Text:             formatItemQty(gathered.Item, gathered.Qty),
		Goods:            []sim.ItemKindQty{{Kind: gathered.Item, Qty: gathered.Qty}},
		HuddleID:         huddleID,
		CounterpartyName: sourceName,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append gathered (actor %q event %d): %v",
			gathered.ActorID, gathered.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): item + qty as structured fields, plus the
	// source object's display name when it resolves — "gathered 20 water from the
	// Well" beats "gathered 20 water" in the dream distiller. `source` is omitted
	// (not blank) when the object vanished, keeping the common row shape clean.
	display, src := actorDisplayAndSource(w, gathered.ActorID)
	payload := map[string]any{"item": string(gathered.Item), "qty": gathered.Qty}
	if sourceName != "" {
		payload["source"] = sourceName
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     gathered.ActorID,
		OccurredAt:  gathered.At,
		ActionType:  sim.ActionTypeGathered,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    huddleID,
		Source:      src,
	})
}

// handleProducedActionLog records a finished batch and what went into it (LLM-1538), in
// the shape of handleGatheredActionLog. See sim.ActionTypeProduced for the payload. The
// bread that a household bakes for itself (LLM-454) is such a batch too, though it comes
// from another event: goods made, and flour gone for them.
//
// The durable row has no huddle and the source "engine", because a sweep of the
// engine writes it, not the maker's turn. saysWhereSQL (repo/pg/action_log.go) has the type in its
// list, so the row does not change which speech counts as overheard in the maker's day note.
func handleProducedActionLog(w *sim.World, evt sim.Event) {
	// A type switch: `e` has the type of the case that matched.
	switch e := evt.(type) {
	case *sim.ProductionCycleCompleted:
		recordProduced(w, *e)
	case *sim.SourceActivityCompleted:
		// No loaves: a hand lent to somebody else's batch, or bread that an omen spoiled.
		if e.Kind == sim.SourceActivityBake && e.Qty > 0 {
			recordProduced(w, sim.ProductionCycleCompleted{
				ActorID: e.ActorID,
				Item:    e.Item,
				Qty:     e.Qty,
				Inputs:  []sim.ItemKindQty{{Kind: sim.BakeFlourItem, Qty: e.Flour}},
				At:      e.At,
			})
		}
	}
}

func recordProduced(w *sim.World, done sim.ProductionCycleCompleted) {
	entry := sim.ActionLogEntry{
		ActorID:    done.ActorID,
		OccurredAt: done.At,
		ActionType: sim.ActionTypeProduced,
		Text:       formatItemQty(done.Item, done.Qty),
		Goods:      []sim.ItemKindQty{{Kind: done.Item, Qty: done.Qty}},
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append produced (actor %q, %s): %v", done.ActorID, done.Item, err)
		return
	}
	payload := map[string]any{"item": string(done.Item), "qty": done.Qty}
	// nil is "not known", and then the row has no `inputs`: a reader must be able to
	// tell it from an empty list, a batch that needed none.
	if done.Inputs != nil {
		payload["inputs"] = goodsPayload(done.Inputs)
	}
	if len(done.Boosters) > 0 {
		payload["boosters"] = goodsPayload(done.Boosters)
	}
	if len(done.Bonuses) > 0 {
		bonus := make([]map[string]any, 0, len(done.Bonuses))
		for _, b := range done.Bonuses {
			cause := string(b.Item)
			if cause == "" {
				cause = string(b.State)
			}
			bonus = append(bonus, map[string]any{"cause": cause, "qty": b.Qty})
		}
		payload["bonus"] = bonus
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     done.ActorID,
		OccurredAt:  done.At,
		ActionType:  sim.ActionTypeProduced,
		Payload:     payload,
		SpeakerName: actorDisplayName(w, done.ActorID),
		Source:      "engine",
	})
}

// handleOmenNoticedActionLog appends the witness's row when an omen happens
// (LLM-843): what they found, and whose omen it was when that is someone else.
// The durable mirror carries the kind and the plain text for the dream
// distiller, which narrates it as something the villager found.
func handleOmenNoticedActionLog(w *sim.World, evt sim.Event) {
	omen, ok := evt.(*sim.OmenNoticed)
	if !ok {
		return
	}
	text := sim.OmenLogText(omen.Kind)
	subjectName := ""
	if omen.SubjectID != omen.WitnessID {
		if subject := w.Actors[omen.SubjectID]; subject != nil {
			subjectName = subject.DisplayName
		}
	}
	entry := sim.ActionLogEntry{
		ActorID:          omen.WitnessID,
		OccurredAt:       omen.At,
		ActionType:       sim.ActionTypeNoticedOmen,
		Text:             text,
		HuddleID:         omen.HuddleID,
		CounterpartyName: subjectName,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append noticed_omen (actor %q event %d): %v",
			omen.WitnessID, omen.EventID(), err)
		return
	}
	display, src := actorDisplayAndSource(w, omen.WitnessID)
	payload := map[string]any{"kind": string(omen.Kind), "text": text}
	if subjectName != "" {
		payload["subject"] = subjectName
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     omen.WitnessID,
		OccurredAt:  omen.At,
		ActionType:  sim.ActionTypeNoticedOmen,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    omen.HuddleID,
		Source:      src,
	})
}

// handleWardPlacedActionLog appends a villager's row when they put a ward up at
// home (LLM-897). A player's ward (placed from Your Pack at a tent) writes none:
// the story beat is that path's record.
func handleWardPlacedActionLog(w *sim.World, evt sim.Event) {
	placed, ok := evt.(*sim.WardPlaced)
	if !ok {
		return
	}
	actor := w.Actors[placed.ActorID]
	if actor == nil || actor.Kind == sim.KindPC {
		return
	}
	text := sim.WardLogText(placed.Item)
	if text == "" {
		return
	}
	entry := sim.ActionLogEntry{
		ActorID:    placed.ActorID,
		OccurredAt: placed.At,
		ActionType: sim.ActionTypePlacedWard,
		Text:       text,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append placed_ward (actor %q event %d): %v",
			placed.ActorID, placed.EventID(), err)
		return
	}
	display, src := actorDisplayAndSource(w, placed.ActorID)
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     placed.ActorID,
		OccurredAt:  placed.At,
		ActionType:  sim.ActionTypePlacedWard,
		Payload:     map[string]any{"item": string(placed.Item), "text": text},
		SpeakerName: display,
		Source:      src,
	})
}

// objectDisplayName resolves a village object to its display name, mirroring the
// resolution gather_commands.go does at emit time and sourceActivityObjectName
// does engine-side (EffectiveDisplayName over the asset catalog name). Returns ""
// for an object that no longer resolves in the world — callers attach the name
// conditionally rather than rendering an empty clause. Shared by the gathered row
// (the harvest source) and the repairing row (the business being mended).
func objectDisplayName(w *sim.World, objID sim.VillageObjectID) string {
	obj, ok := w.VillageObjects[objID]
	if !ok || obj == nil {
		return ""
	}
	catalogName := ""
	if a := w.Assets[obj.AssetID]; a != nil {
		catalogName = a.Name
	}
	return obj.EffectiveDisplayName(catalogName)
}

// handleRepairingActionLog appends a row when a `repair` tool call opens the
// mending window (LLM-354). Filtered to SourceActivityRepair: the harvest and
// refresh kinds share SourceActivityStarted but have no observer-facing beat —
// gather logs its yield at the mint instead, and eating is the actor's own affair.
//
// Logged at the START, which is a committed act even though the window may never
// finish: StartRepair validates responsibility, co-location, wear, and nails and
// consumes the nails before emitting. A mender who walks off has still spent them
// (no refund, wear unreset), so the row is never retracted and there is no
// cancellation beat to pair with it.
func handleRepairingActionLog(w *sim.World, evt sim.Event) {
	started, ok := evt.(*sim.SourceActivityStarted)
	if !ok || started.Kind != sim.SourceActivityRepair {
		return
	}
	huddleID := sim.HuddleID("")
	if actor, ok := w.Actors[started.ActorID]; ok {
		huddleID = actor.CurrentHuddleID
	}
	businessName := objectDisplayName(w, started.ObjectID)
	entry := sim.ActionLogEntry{
		ActorID:    started.ActorID,
		OccurredAt: started.At,
		ActionType: sim.ActionTypeRepairing,
		Text:       businessName,
		HuddleID:   huddleID,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append repairing (actor %q event %d): %v",
			started.ActorID, started.EventID(), err)
		return
	}
	// Durable mirror: the business name as a structured field, omitted (not blank)
	// when the object no longer resolves, keeping the common row shape clean.
	display, src := actorDisplayAndSource(w, started.ActorID)
	payload := map[string]any{}
	if businessName != "" {
		payload["business"] = businessName
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     started.ActorID,
		OccurredAt:  started.At,
		ActionType:  sim.ActionTypeRepairing,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    huddleID,
		Source:      src,
	})
}

// handleOrderDeliveredActionLog appends a row when a deliver_order
// tool call commits. ActorID = SellerID — the deliver action is
// theirs (they invoke the tool). Text is the item summary.
func handleOrderDeliveredActionLog(w *sim.World, evt sim.Event) {
	delivered, ok := evt.(*sim.OrderDelivered)
	if !ok {
		return
	}
	huddleID := sim.HuddleID("")
	if seller, ok := w.Actors[delivered.SellerID]; ok {
		huddleID = seller.CurrentHuddleID
	}
	// The one who was handed the goods: the buyer, or the people the buyer paid for
	// (LLM-1520). The durable row keeps the buyer as `recipient`, because the readers
	// of that key pair the delivery with the buyer's payment.
	handedTo := actorDisplayNameOrEmpty(w, delivered.BuyerID)
	receivers := sim.SaleReceiversPhrase(w, delivered.BuyerID, delivered.ConsumerIDs)
	if receivers != "" {
		handedTo = receivers
	}
	entry := sim.ActionLogEntry{
		ActorID:    delivered.SellerID,
		OccurredAt: delivered.At,
		ActionType: sim.ActionTypeDelivered,
		Text:       formatItemQty(delivered.Item, delivered.Qty),
		Goods:      []sim.ItemKindQty{{Kind: delivered.Item, Qty: delivered.Qty}},
		HuddleID:   huddleID,
		// ZBBS-WORK-377: recipient (buyer) for the PC talk-panel narration
		// ("X delivers <item> to Y."). Amount intentionally omitted — the buyer
		// already paid at order time, so a price on delivery reads oddly.
		CounterpartyName: handedTo,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append delivered (seller %q event %d): %v",
			delivered.SellerID, delivered.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376). Seller side: recipient is the buyer's
	// display name; item + qty + amount carry the fulfillment detail.
	display, source := actorDisplayAndSource(w, delivered.SellerID)
	payload := map[string]any{
		"recipient": actorDisplayName(w, delivered.BuyerID),
		// LLM-1102: the buyer's id alongside the name. The magistrates' paired
		// read (repo/pg loadDealingsBetweenSQL) lets this id decide over the
		// name, so a delivery to a traveler who shares a resident's name is not
		// read as a delivery to that resident. A traveler's "vstr-" id never
		// equals a resident's, so it needs no separate visitor marker.
		"recipient_actor_id": string(delivered.BuyerID),
		"item":               string(delivered.Item),
		"qty":                delivered.Qty,
		"amount":             delivered.Amount,
	}
	if receivers != "" {
		payload["received_by"] = receiversPayload(w, delivered.ConsumerIDs)
	}
	sim.StampService(payload, sim.ServiceKindOf(w.ItemKinds, delivered.Item))
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     delivered.SellerID,
		OccurredAt:  delivered.At,
		ActionType:  sim.ActionTypeDelivered,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    huddleID,
		Source:      source,
	})
}

// handleActorArrivedActionLog appends a row when an actor completes a
// movement at a destination. Text is the DESTINATION's DisplayName — the
// place the mover walked TO (ZBBS-WORK-359): the destination structure
// (StructureEnter/StructureVisit/knock — names the shop even when the actor
// stopped at a loiter slot OUTSIDE it, so InsideStructureID is empty) or, for
// an ObjectVisit, the destination village object (well/tree/gather pile).
// Falls back to FinalStructureID for a bare Position arrival that still landed
// inside a footprint. Empty only for an outdoor Position arrival with no
// nameable place. HuddleID is empty — arrival precedes any encounter-cascade
// huddle join that may follow.
func handleActorArrivedActionLog(w *sim.World, evt sim.Event) {
	arrived, ok := evt.(*sim.ActorArrived)
	if !ok {
		return
	}
	// Destination DisplayName, resolved by the shared helper so this backload
	// entry and the live arrival narration (ZBBS-WORK-422) name the same place.
	text := sim.ArrivalDestinationName(w, arrived)
	entry := sim.ActionLogEntry{
		ActorID:    arrived.ActorID,
		OccurredAt: arrived.At,
		ActionType: sim.ActionTypeWalked,
		Text:       text,
		HuddleID:   sim.HuddleID(""),
		// The destination this trip was aimed at, which the central scope stamp
		// below cannot recover for a walk to a SHUT business (LLM-463): perception's
		// self-trail keys its "found it shut" outcome off this field.
		DestStructureID: sim.ArrivalDestinationStructure(arrived),
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append walked (actor %q event %d): %v",
			arrived.ActorID, arrived.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): destination name (the resolved structure /
	// object display name) as a structured field. Omitted for a bare outdoor
	// arrival with no nameable place. HuddleID empty — arrival precedes any
	// encounter-cascade huddle join.
	display, source := actorDisplayAndSource(w, arrived.ActorID)
	payload := map[string]any{}
	if text != "" {
		payload["destination"] = text
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     arrived.ActorID,
		OccurredAt:  arrived.At,
		ActionType:  sim.ActionTypeWalked,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    sim.HuddleID(""),
		Source:      source,
	})
}

// handleActorLeftStructureActionLog appends a row when an actor walks OUT of a
// structure (sim.ActorLeftStructure, emitted by the locomotion exit seam BEFORE
// the inside-flip). Text is the LEFT structure's DisplayName — the inverse of
// handleActorArrivedActionLog's destination. The row renders as
// "<name> leaves the <place>." in the talk-panel backload + admin Village tab.
// Because the event fires pre-flip, AppendActionLogEntry's central scope stamp
// still resolves to the structure being left, so a co-present PC sees the exit.
//
// No durable mirror (unlike arrival's ZBBS-WORK-376 row): the in-memory row is
// the talk-panel + narrative-consolidation source this feature needs; the durable
// agent_action_log feeds the cross-system dream/distillation pipeline, where a
// presence-departure beat doesn't warrant a new action_type. HuddleID empty — a
// departure leaves any huddle behind.
func handleActorLeftStructureActionLog(w *sim.World, evt sim.Event) {
	left, ok := evt.(*sim.ActorLeftStructure)
	if !ok {
		return
	}
	name := ""
	if s, ok := w.Structures[left.StructureID]; ok {
		name = s.DisplayName
	}
	if name == "" {
		return // nameless / vanished structure — nothing to render
	}
	entry := sim.ActionLogEntry{
		ActorID:    left.ActorID,
		OccurredAt: left.At,
		ActionType: sim.ActionTypeDeparted,
		Text:       name,
		HuddleID:   sim.HuddleID(""),
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append departed (actor %q event %d): %v",
			left.ActorID, left.EventID(), err)
	}
}

// handleTookBreakActionLog appends a row when a take_break tool call
// commits (ZBBS-HOME-284 #4). ActorID is the actor that stepped away;
// Text is the model-supplied reason; HuddleID is the actor's huddle at
// append time (a break closes the post, so usually empty).
func handleTookBreakActionLog(w *sim.World, evt sim.Event) {
	broke, ok := evt.(*sim.TookBreak)
	if !ok {
		return
	}
	huddleID := sim.HuddleID("")
	if actor, ok := w.Actors[broke.ActorID]; ok {
		huddleID = actor.CurrentHuddleID
	}
	entry := sim.ActionLogEntry{
		ActorID:    broke.ActorID,
		OccurredAt: broke.At,
		ActionType: sim.ActionTypeTookBreak,
		Text:       broke.Reason,
		HuddleID:   huddleID,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append took_break (actor %q event %d): %v",
			broke.ActorID, broke.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): the model-supplied reason as a structured
	// field (omitted when empty).
	display, source := actorDisplayAndSource(w, broke.ActorID)
	payload := map[string]any{}
	if broke.Reason != "" {
		payload["reason"] = broke.Reason
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     broke.ActorID,
		OccurredAt:  broke.At,
		ActionType:  sim.ActionTypeTookBreak,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    huddleID,
		Source:      source,
	})
}

// handleStayedOpenActionLog appends a row when a stay_open tool call commits
// (ZBBS-WORK-387). ActorID is the keeper that committed to staying open late;
// Text is the model-supplied reason; HuddleID is the keeper's huddle at append
// time (usually a customer huddle — staying open keeps the post manned).
func handleStayedOpenActionLog(w *sim.World, evt sim.Event) {
	stayed, ok := evt.(*sim.StayingOpen)
	if !ok {
		return
	}
	huddleID := sim.HuddleID("")
	if actor, ok := w.Actors[stayed.ActorID]; ok {
		huddleID = actor.CurrentHuddleID
	}
	entry := sim.ActionLogEntry{
		ActorID:    stayed.ActorID,
		OccurredAt: stayed.At,
		ActionType: sim.ActionTypeStayedOpen,
		Text:       stayed.Reason,
		HuddleID:   huddleID,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append stayed_open (actor %q event %d): %v",
			stayed.ActorID, stayed.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): the model-supplied reason as a structured
	// field (omitted when empty).
	display, source := actorDisplayAndSource(w, stayed.ActorID)
	payload := map[string]any{}
	if stayed.Reason != "" {
		payload["reason"] = stayed.Reason
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     stayed.ActorID,
		OccurredAt:  stayed.At,
		ActionType:  sim.ActionTypeStayedOpen,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    huddleID,
		Source:      source,
	})
}

// handleClosedEarlyActionLog appends a row when a keeper closes early (LLM-817):
// its move_to home late in its shift stamped ClosedUntil. Text is the post it
// closed. The durable payload carries the end of the shift it closed.
func handleClosedEarlyActionLog(w *sim.World, evt sim.Event) {
	closed, ok := evt.(*sim.ClosedEarly)
	if !ok {
		return
	}
	place := string(closed.WorkStructureID)
	if st, ok := w.Structures[closed.WorkStructureID]; ok && st.DisplayName != "" {
		place = st.DisplayName
	}
	entry := sim.ActionLogEntry{
		ActorID:    closed.ActorID,
		OccurredAt: closed.At,
		ActionType: sim.ActionTypeClosedEarly,
		Text:       place,
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append closed_early (actor %q event %d): %v",
			closed.ActorID, closed.EventID(), err)
		return
	}
	display, source := actorDisplayAndSource(w, closed.ActorID)
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:    closed.ActorID,
		OccurredAt: closed.At,
		ActionType: sim.ActionTypeClosedEarly,
		Payload: map[string]any{
			"structure":    place,
			"closed_until": closed.ClosedUntil.UTC().Format(time.RFC3339),
		},
		SpeakerName: display,
		Source:      source,
	})
}

// handleSolicitedWorkActionLog appends a row when a solicit_work tool call
// mints a live pending offer (LLM-213). The event fires ONLY on SolicitWork's
// live-pending path — the LLM-193 affordability auto-decline resolves the offer
// Declined WITHOUT emitting LaborOfferReceived, so a broke-employer solicit logs
// nothing here (the deliberate non-beat). Worker-side single row: ActorID is the
// worker (the offer is theirs), the employer is the counterparty, Amount is the
// reward asked. Worker + employer share the offer's HuddleID by construction
// (co-presence is required to solicit), so the same-huddle peer filter reaches
// the employer for narrative pickup — one row suffices, the handlePaidActionLog
// posture. No coins move at solicit.
func handleSolicitedWorkActionLog(w *sim.World, evt sim.Event) {
	received, ok := evt.(*sim.LaborOfferReceived)
	if !ok {
		return
	}
	// LLM-564: the row belongs to whoever MINTED the offer. Before this branch
	// both mints logged as solicited_work attributed to the worker, so an
	// employer's offer_work read in the log as the worker having asked — a wrong
	// answer that looks right in any "who is asking for work" query. The event's
	// InitiatedBy (LLM-346, the same field Responder() reads) says whose act it
	// was; attribute the row to them, with the other party as counterparty.
	actionType := sim.ActionTypeSolicitedWork
	actorID := received.WorkerID
	counterpartyID := received.EmployerID
	counterpartyKey := "employer"
	// Both non-empty checks are load-bearing (code_review): a legacy or
	// malformed event with InitiatedBy AND EmployerID both empty would satisfy
	// a bare equality ("" == "") and mis-attribute to the employer side.
	if received.InitiatedBy != "" && received.EmployerID != "" && received.InitiatedBy == received.EmployerID {
		actionType = sim.ActionTypeOfferedWork
		actorID = received.EmployerID
		counterpartyID = received.WorkerID
		counterpartyKey = "worker"
	}
	entry := sim.ActionLogEntry{
		ActorID:          actorID,
		OccurredAt:       received.At,
		ActionType:       actionType,
		HuddleID:         received.HuddleID,
		CounterpartyName: actorDisplayNameOrEmpty(w, counterpartyID),
		Amount:           received.Reward,
		PayItems:         append([]sim.ItemKindQty(nil), received.RewardItems...),
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append %s (actor %q labor %d event %d): %v",
			actionType, actorID, received.LaborID, received.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): the minting party offered the other a
	// DurationMin job for the reward. counterparty + amount + duration_min give
	// the dream distiller the full arrangement; labor_id joins the row to its
	// offer.
	display, source := actorDisplayAndSource(w, actorID)
	payload := map[string]any{
		counterpartyKey: actorDisplayName(w, counterpartyID),
		"amount":        received.Reward,
		"duration_min":  received.DurationMin,
		"labor_id":      uint64(received.LaborID),
	}
	addLaborStart(w, payload, received.StartsAt, received.At)
	// LLM-225: the in-kind reward leg, omitted for a coins-only ask so the
	// pre-existing row shape is unchanged.
	if goods := laborRewardItemsPayload(received.RewardItems); goods != nil {
		payload["reward_items"] = goods
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     actorID,
		OccurredAt:  received.At,
		ActionType:  actionType,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    received.HuddleID,
		Source:      source,
	})
}

// addLaborStart puts the start of a job agreed for the next opening on a durable row, in
// the words the villagers read ("tomorrow at 9 in the morning"), so that the night's dream
// does not take it for work already begun (LLM-1352). A job for now keeps its row shape.
func addLaborStart(w *sim.World, payload map[string]any, startsAt, at time.Time) {
	if when := sim.LaborStartProse(startsAt, at, w.Settings.Location); when != "" {
		payload["starts"] = when
	}
}

// laborRewardItemsPayload renders a labor reward's in-kind leg (LLM-225) in
// the explicit {item,qty} shape the durable payloads use for goods
// (ItemKindQty has no json tags — the same convention as the paid row's
// pay_items). Returns nil for a coins-only reward so callers can attach it
// conditionally and coins-only rows keep their exact pre-LLM-225 shape.
func laborRewardItemsPayload(items []sim.ItemKindQty) []map[string]any {
	if len(items) == 0 {
		return nil
	}
	goods := make([]map[string]any, 0, len(items))
	for _, ri := range items {
		goods = append(goods, map[string]any{"item": string(ri.Kind), "qty": ri.Qty})
	}
	return goods
}

// handleHiredActionLog appends a row when an accept_work tool call flips a
// pending offer to Working (LLM-213). The event fires only when every AcceptWork
// gate passes (TTL / co-presence / worker-free / funds), so a gate-failed accept
// — which reaches a terminal via finalizeLaborTerminal and never emits — logs
// nothing. Employer-side single row: ActorID is the employer (the hire is
// theirs), the worker is the counterparty, Amount is the agreed reward. The pair
// shares the offer's HuddleID (co-presence is required to accept), so the
// same-huddle peer filter reaches the worker. No coins move at accept — the
// reward settles at completion (handleLaborResolvedActionLog).
func handleHiredActionLog(w *sim.World, evt sim.Event) {
	accepted, ok := evt.(*sim.LaborOfferAccepted)
	if !ok {
		return
	}
	entry := sim.ActionLogEntry{
		ActorID:          accepted.EmployerID,
		OccurredAt:       accepted.At,
		ActionType:       sim.ActionTypeHired,
		HuddleID:         accepted.HuddleID,
		CounterpartyName: actorDisplayNameOrEmpty(w, accepted.WorkerID),
		Amount:           accepted.Reward,
		PayItems:         append([]sim.ItemKindQty(nil), accepted.RewardItems...),
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append hired (employer %q labor %d event %d): %v",
			accepted.EmployerID, accepted.LaborID, accepted.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): the employer took the worker on for a
	// DurationMin job at the reward. worker + amount + duration_min give the
	// dream distiller the full arrangement; labor_id joins the row to its offer.
	display, source := actorDisplayAndSource(w, accepted.EmployerID)
	payload := map[string]any{
		"worker":       actorDisplayName(w, accepted.WorkerID),
		"amount":       accepted.Reward,
		"duration_min": accepted.DurationMin,
		"labor_id":     uint64(accepted.LaborID),
	}
	addLaborStart(w, payload, accepted.StartsAt, accepted.At)
	// LLM-225: the in-kind reward leg, omitted for a coins-only hire.
	if goods := laborRewardItemsPayload(accepted.RewardItems); goods != nil {
		payload["reward_items"] = goods
	}
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     accepted.EmployerID,
		OccurredAt:  accepted.At,
		ActionType:  sim.ActionTypeHired,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    accepted.HuddleID,
		Source:      source,
	})
}

// handleLaborResolvedActionLog appends a row when an LLM-26 labor contract
// settles Completed — the worker's accepted solicit_work job finished and the
// reward transferred from the employer to the worker (labor_settle.go's
// settleCompletedLabor). This is the LLM-162 audit fix: before it, a completed
// contract moved coins (employer −reward / worker +reward) with no durable
// trace, the one economic event in the engine that left the activity feed and
// the dream-feeding agent_action_log blank.
//
// Worker-side single row: ActorID is the worker (the labor is theirs, and the
// broke-NPC-earning beat is the salient one — LLM-83's commerce loop), the
// employer is the counterparty, Amount is the reward. The day push carries only
// an actor's own rows plus overheard speech, so the employer gets its own
// `settled` entry and row (LLM-1018, sim.RecordPassiveSettlement).
//
// Non-Completed terminals (declined / expired / failed_unavailable) move no
// coins and append nothing here, mirroring handlePayResolvedActionLog's
// accepted-only rule. The unpaid finish (failed_unavailable with the work done)
// gets its own labor_unpaid rows from handleLaborUnpaidActionLog (LLM-1014).
func handleLaborResolvedActionLog(w *sim.World, evt sim.Event) {
	resolved, ok := evt.(*sim.LaborResolved)
	if !ok {
		return
	}
	if resolved.TerminalState != sim.LaborTerminalStateCompleted {
		return
	}
	entry := sim.ActionLogEntry{
		ActorID:          resolved.WorkerID,
		OccurredAt:       resolved.At,
		ActionType:       sim.ActionTypeLabored,
		HuddleID:         resolved.HuddleID,
		CounterpartyName: actorDisplayNameOrEmpty(w, resolved.EmployerID),
		Amount:           resolved.Reward,
		PayItems:         append([]sim.ItemKindQty(nil), resolved.RewardItems...),
	}
	if _, err := sim.AppendActionLogEntry(entry).Fn(w); err != nil {
		log.Printf("cascade/action_log: append labored (worker %q labor %d event %d): %v",
			resolved.WorkerID, resolved.LaborID, resolved.EventID(), err)
		return
	}
	// Durable mirror (ZBBS-WORK-376): the worker earned the reward from the
	// employer over a DurationMin job. employer + amount + duration_min give the
	// dream distiller the full economic fact a bare coin delta lacks (the
	// LLM-162 gap); labor_id joins the row back to its in-run offer.
	display, source := actorDisplayAndSource(w, resolved.WorkerID)
	payload := map[string]any{
		"employer":     actorDisplayName(w, resolved.EmployerID),
		"amount":       resolved.Reward,
		"duration_min": resolved.DurationMin,
		"labor_id":     uint64(resolved.LaborID),
		// LLM-613: the employer's id alongside the name, so the coin-record boot
		// seed can key this row to a pair exactly. Mirrors recipient_actor_id on
		// the `paid` rows — and note the row shapes are inverted, since a `labored`
		// row's actor_id is the worker who was PAID. Historical rows carry the name
		// only and resolve through the seed's uniqueness rule.
		"employer_actor_id": string(resolved.EmployerID),
	}
	// LLM-225: the in-kind reward leg that settled alongside (or instead of)
	// the coins — the durable audit trail for "did the promised porridge
	// actually change hands". Omitted for a coins-only reward.
	if goods := laborRewardItemsPayload(resolved.RewardItems); goods != nil {
		payload["reward_items"] = goods
	}
	// LLM-613: credit the coin tally from the same place, and under the same
	// condition, as the durable row it is seeded from — the co-location rule
	// RecordCoinPaid documents. Before this, a wage moved coin and the record of
	// coin never heard about it: 94 coin-carrying rows a week, all of them
	// employer-to-worker, so the pair line understated the employer's payments and
	// the worker's earnings in that one direction and never averaged out.
	//
	// Completed is exactly the terminal that pays. settleCompletedLabor re-checks
	// both legs and is all-or-nothing — a shortfall on either resolves the whole
	// reward unpaid as FailedUnavailable — so there is no partly-paid wage to
	// model here, and the guard above already returned for every other terminal.
	//
	// An in-kind-only reward has Reward 0, which RecordCoinPaid drops. That is the
	// right answer rather than a gap: goods for labor is a real settlement, but
	// this is a record of coin.
	w.RecordCoinPaid(resolved.EmployerID, resolved.WorkerID, resolved.Reward, resolved.At, sim.CoinPaymentForWork)
	w.AppendActionLogDurable(sim.DurableActionLogRow{
		ActorID:     resolved.WorkerID,
		OccurredAt:  resolved.At,
		ActionType:  sim.ActionTypeLabored,
		Payload:     payload,
		SpeakerName: display,
		HuddleID:    resolved.HuddleID,
		Source:      source,
	})
	// LLM-1018: the employer's own memory of the wage. The settle warrant lasts
	// one turn, and the day push reads only the employer's own rows.
	extra := map[string]any{
		"labor_id":     uint64(resolved.LaborID),
		"duration_min": resolved.DurationMin,
	}
	if goods := laborRewardItemsPayload(resolved.RewardItems); goods != nil {
		extra["reward_items"] = goods
	}
	workerName := actorDisplayNameOrEmpty(w, resolved.WorkerID)
	sim.RecordPassiveSettlement(w, sim.PassiveSettlement{
		PartyID:          resolved.EmployerID,
		CounterpartyID:   resolved.WorkerID,
		CounterpartyName: workerName,
		Kind:             sim.SettlementWage,
		Amount:           resolved.Reward,
		Text:             sim.WageSettledNarration(w, workerName, resolved.Reward, resolved.RewardItems),
		Extra:            extra,
		At:               resolved.At,
	})
}

// handleLaborUnpaidActionLog writes the labor_unpaid ring entry and durable row
// for each party of an unpaid finish (LLM-1014): the job ran its window, but at
// the completion sweep the employer could not pay. The worker gets no `labored`
// row (no wage moved), so before this neither side's day note or consolidation
// held the job at all. sim.RecordLaborUnpaid decides who is told and writes the
// rows; it is a no-op for every other terminal.
func handleLaborUnpaidActionLog(w *sim.World, evt sim.Event) {
	resolved, ok := evt.(*sim.LaborResolved)
	if !ok || !resolved.UnpaidFinish() {
		return
	}
	sim.RecordLaborUnpaid(w, resolved)
}

// handleLaborLapseActionLog writes the labor_lapsed ring entry and durable row for each
// party of a promised job that never began (LLM-1352). sim.RecordLaborLapse is a no-op for
// every other terminal.
func handleLaborLapseActionLog(w *sim.World, evt sim.Event) {
	if resolved, ok := evt.(*sim.LaborResolved); ok {
		sim.RecordLaborLapse(w, resolved)
	}
}

// formatItemQty renders an item kind for the action log's Text field.
// Plain kind name when qty == 1, "Nx kind" otherwise. Matches the
// "1x ale" / "3x bread" shape consolidation can read back without
// further parsing.
func formatItemQty(kind sim.ItemKind, qty int) string {
	if qty <= 1 {
		return string(kind)
	}
	return fmt.Sprintf("%dx %s", qty, kind)
}

// actorDisplayAndSource resolves the acting actor's display name and the
// agent_action_log `source` value for a DurableActionLogRow: "player" for a PC
// (LoginUsername set), "agent" otherwise. An unknown actor (or one with no
// display name) falls back to the actor-id string — speaker_name is NOT NULL
// and labels the distilled transcript line, so a stable id beats a blank.
func actorDisplayAndSource(w *sim.World, id sim.ActorID) (display, source string) {
	source = "agent"
	display = string(id)
	if a, ok := w.Actors[id]; ok {
		if a.DisplayName != "" {
			display = a.DisplayName
		}
		if a.LoginUsername != "" {
			source = "player"
		}
	}
	return display, source
}

// actorDisplayName resolves just an actor's display name (for a counterparty —
// a pay recipient / delivery buyer), falling back to the id string.
func actorDisplayName(w *sim.World, id sim.ActorID) string {
	if a, ok := w.Actors[id]; ok && a.DisplayName != "" {
		return a.DisplayName
	}
	return string(id)
}

// actorDisplayNameOrEmpty resolves a counterparty's display name for the lean
// ring's CounterpartyName (ZBBS-WORK-377), returning "" when there's no display
// name. Unlike actorDisplayName (durable sink, speaker_name NOT NULL → id
// fallback), the PC talk-panel renderer is human-facing: a raw actor id reads
// worse than dropping the recipient, so the empty triggers the renderer's
// counterparty-less phrasing.
func actorDisplayNameOrEmpty(w *sim.World, id sim.ActorID) string {
	if a, ok := w.Actors[id]; ok {
		return a.DisplayName
	}
	return ""
}

// runActionLogSweep is the goroutine body. Immediate first compaction
// on entry (clears stale entries inherited from any prior session
// warmup), then ticks at ActionLogSweepInterval.
func runActionLogSweep(ctx context.Context, w *sim.World) {
	interval, retention := readActionLogSettings(ctx, w)
	if ctx.Err() != nil {
		return
	}
	// Cadence contract, phase two (LLM-395) — see runIdleBackstopSweep.
	w.RegisterTicker("action_log", interval)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	runOneActionLogSweep(ctx, w, retention)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.BeatTicker("action_log")
			runOneActionLogSweep(ctx, w, retention)
		}
	}
}

// runOneActionLogSweep executes one CompactActionLog pass on the
// world goroutine. cutoff = now - retention.
func runOneActionLogSweep(ctx context.Context, w *sim.World, retention time.Duration) {
	if ctx.Err() != nil {
		return
	}
	cutoff := time.Now().UTC().Add(-retention)
	res, err := w.SendContext(ctx, sim.CompactActionLog(cutoff))
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("cascade/action_log: compact: %v", err)
		}
		return
	}
	dropped, ok := res.(int)
	if !ok {
		log.Printf("cascade/action_log: compact returned %T, want int", res)
		return
	}
	if dropped > 0 {
		log.Printf("cascade/action_log: compaction dropped=%d cutoff=%s",
			dropped, cutoff.Format(time.RFC3339))
	}
}

// readActionLogSettings reads
// WorldSettings.ActionLogSweepInterval and ActionLogRetention via a
// context-aware Command — the settings live on world-goroutine-owned
// state. Falls back to defaults when unset or when the read fails.
// Matches the readSweepInterval pattern in cascade/idle_backstop.go.
//
// Must be SendContext, not Send: this runs before the goroutine
// reaches its ctx.Done()-aware select loop. If the world isn't
// running (registration ordering off, shutdown racing startup), a
// plain Send blocks forever and the goroutine is unkillable.
func readActionLogSettings(ctx context.Context, w *sim.World) (interval, retention time.Duration) {
	res, err := w.SendContext(ctx, sim.Command{Fn: func(world *sim.World) (any, error) {
		iv := world.Settings.ActionLogSweepInterval
		if iv <= 0 {
			iv = defaultActionLogSweepInterval
		}
		rt := world.Settings.ActionLogRetention
		if rt <= 0 {
			rt = sim.DefaultActionLogRetention
		}
		return [2]time.Duration{iv, rt}, nil
	}})
	if err != nil {
		return defaultActionLogSweepInterval, sim.DefaultActionLogRetention
	}
	out, ok := res.([2]time.Duration)
	if !ok {
		return defaultActionLogSweepInterval, sim.DefaultActionLogRetention
	}
	return out[0], out[1]
}

// formatGoods is formatItemQty for a trade's goods: the one good, or every good
// of a bundle quote-take (LLM-101) or an offer for several goods (LLM-1316), each
// at its total across the consumers ("2x blueberries, 2x raspberries").
func formatGoods(kind sim.ItemKind, qtyPerConsumer int, lines []sim.QuoteLine, consumers int) string {
	if len(lines) == 0 {
		return formatItemQty(kind, qtyPerConsumer*consumers)
	}
	parts := make([]string, len(lines))
	for i, ln := range lines {
		parts[i] = formatItemQty(ln.ItemKind, ln.Qty*consumers)
	}
	return strings.Join(parts, ", ")
}

// boughtGoods is formatGoods as data: each good of the trade at its total across the
// consumers. Nil for a gift, which buys nothing.
func boughtGoods(kind sim.ItemKind, qtyPerConsumer int, lines []sim.QuoteLine, consumers int) []sim.ItemKindQty {
	if len(lines) == 0 {
		if kind == "" {
			return nil
		}
		return []sim.ItemKindQty{{Kind: kind, Qty: qtyPerConsumer * consumers}}
	}
	goods := make([]sim.ItemKindQty, len(lines))
	for i, ln := range lines {
		goods[i] = sim.ItemKindQty{Kind: ln.ItemKind, Qty: ln.Qty * consumers}
	}
	return goods
}

// addGoodsLines writes the goods of an offer for several goods into a durable
// payload, whose item and qty are then empty. Nothing is added for one good.
func addGoodsLines(payload map[string]any, lines []sim.QuoteLine, consumers int) {
	if len(lines) == 0 {
		return
	}
	goods := make([]map[string]any, 0, len(lines))
	for _, ln := range lines {
		goods = append(goods, map[string]any{"item": string(ln.ItemKind), "qty": ln.Qty * consumers})
	}
	payload["lines"] = goods
}
