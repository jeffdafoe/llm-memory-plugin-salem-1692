package sim

import (
	"sort"
	"time"
)

// market_log.go — LLM-1379. The village-wide record of sales and unmet demand
// that the price engine (pricing_recompute.go) reads.
//
// Why not the price book. The price book (price_book.go) keeps the last 20
// sales per (seller, good). That is plenty for "you paid 5 last time", but a
// busy line such as Malcolm's iron sells 40 times a week, so 20 sales cover
// two or three days and a 7-day demand count would come out short. It also
// leaves out barter, which moves goods just as surely as coin does. So the
// price engine keeps its own record.
//
// What counts, and when — the moment the good reaches the buyer, not the
// moment the price is agreed:
//
//   - an eat-here (consume_now) sale, at acceptance: the good changes hands
//     then;
//   - a take-home order, at DELIVERY (OrderDelivered). An order the seller has
//     not yet handed over is neither a sale nor unmet demand;
//   - an order that expires undelivered, as UNMET demand at expiry
//     (OrderExpired): the buyer is refunded and never gets the good;
//   - an offer refused for lack of stock, as unmet demand at the refusal.
//
// What is NOT in it: a sale of several goods under one payment (a bundle,
// LLM-101/LLM-1316). Its pay_ledger row has no good on it (item_kind NULL), so
// the boot seed cannot see it, and the live path skips it too — the two must
// agree, or every restart would drop demand the live path had counted and the
// prices would jump at each deploy (the LLM-285 rule the price book follows).
// Gifts are not sales either.
//
// Retention is a FIXED span, the longest window the settings allow
// (PricingMaxWindowDays), whatever pricing_window_days is set to: raising the
// window then reads history that is already held, instead of undercounting
// until a restart backfills it. Pruning runs at every recompute, in every mode.
//
// Durability. None, like the price book: pay_ledger is the source of truth and
// the record is rebuilt from it at boot (FinalizeLoad → SeedMarketLog). The one
// thing the seed cannot rebuild is a refused-for-lack-of-stock offer, which is
// never written to Postgres; those are counted only while the engine runs.

// MarketEvent is one entry in the market record: a good reaching a buyer, or a
// buyer who wanted it and did not get it.
type MarketEvent struct {
	LedgerID LedgerID
	Item     ItemKind
	SellerID ActorID
	BuyerID  ActorID
	// Units is the true unit count, Qty × consumers (ObservationUnits' rule).
	Units int
	At    time.Time
	// Unmet marks demand that did not become a sale: an order that expired
	// undelivered, or an offer refused because the seller had too little stock.
	Unmet bool
	// Consumed marks an eat-here (consume_now) sale: the good was eaten on the
	// spot, so it cannot be a resale whatever lines the payer keeps — a keeper
	// who stocks stew for resale and buys his friends a bowl each still bought
	// it to eat.
	Consumed bool
}

// MarketRetention is how far back the record reaches, and how far back the
// boot seed reads: the longest window or not-selling span the settings allow,
// plus a day of slack so an event at the edge does not fall off between two
// recomputes.
const MarketRetention = time.Duration(PricingMaxWindowDays+1) * 24 * time.Hour

// marketEventUnits is ObservationUnits clamped into int.
func marketEventUnits(qtyPerConsumer, consumers int) int {
	units := ObservationUnits(PriceObservation{Qty: qtyPerConsumer, Consumers: consumers})
	return int(min(units, int64(1<<31-1)))
}

// SeedMarketLog loads the boot seed (OrdersRepo.LoadMarketHistory) and marks
// the record complete back to since. MUST be called before World.Run — a
// direct write, no Command, like SeedPriceBook. Records are sorted by time here
// so the caller need not promise an order.
func (w *World) SeedMarketLog(records []MarketEvent, since time.Time) {
	w.marketLog = append(w.marketLog, records...)
	sort.SliceStable(w.marketLog, func(i, j int) bool { return w.marketLog[i].At.Before(w.marketLog[j].At) })
	w.marketHistorySince = since
}

// MarkMarketLogIncomplete records that the boot seed failed: the record holds
// only what happens from now on. The price engine holds every price until the
// record spans the window again (see recomputeMarketPrices) — an empty record
// means history is UNKNOWN, not that nothing sold, and reading it as "nothing
// sold" would mark every stocked good down.
func (w *World) MarkMarketLogIncomplete(now time.Time) {
	w.marketHistorySince = now
}

// RecordMarketSale records one good reaching its buyer; consumed is true for
// an eat-here sale. Called on the world goroutine by the subscriber in
// cascade/market_log.go. A bundle (empty item) and a zero-unit sale record
// nothing; see the file header.
func (w *World) RecordMarketSale(ledger LedgerID, seller, buyer ActorID, item ItemKind, qtyPerConsumer, consumers int, consumed bool, at time.Time) {
	w.recordMarketEvent(MarketEvent{LedgerID: ledger, Item: item, SellerID: seller, BuyerID: buyer, At: at, Consumed: consumed}, qtyPerConsumer, consumers)
}

// RecordMarketUnmet records one order that went unfilled, dated at (for an
// expired order, its deadline).
func (w *World) RecordMarketUnmet(ledger LedgerID, seller, buyer ActorID, item ItemKind, qtyPerConsumer, consumers int, at time.Time) {
	w.recordMarketEvent(MarketEvent{LedgerID: ledger, Item: item, SellerID: seller, BuyerID: buyer, At: at, Unmet: true}, qtyPerConsumer, consumers)
}

// recordMarketEvent inserts e at its place in time order. Most events are
// "now" and land at the end; an expiry dated by its deadline can be earlier
// than events already recorded, and pruneMarketLog's prefix cut needs the
// record sorted.
func (w *World) recordMarketEvent(e MarketEvent, qtyPerConsumer, consumers int) {
	if e.Item == "" {
		return
	}
	e.Units = marketEventUnits(qtyPerConsumer, consumers)
	if e.Units <= 0 {
		return
	}
	// The first index whose event is later than e: inserting there keeps
	// equal times in arrival order.
	i := sort.Search(len(w.marketLog), func(i int) bool { return w.marketLog[i].At.After(e.At) })
	w.marketLog = append(w.marketLog, MarketEvent{})
	copy(w.marketLog[i+1:], w.marketLog[i:])
	w.marketLog[i] = e
}

// pruneMarketLog drops events older than MarketRetention. Live events arrive
// in time order and the seed is sorted, so the cut is one prefix.
func (w *World) pruneMarketLog(now time.Time) {
	cutoff := now.Add(-MarketRetention)
	i := sort.Search(len(w.marketLog), func(i int) bool { return !w.marketLog[i].At.Before(cutoff) })
	if i == 0 {
		return
	}
	// Copy the tail into a fresh slice so the dropped prefix's backing array
	// can be freed; re-slicing alone would keep it alive.
	w.marketLog = append([]MarketEvent(nil), w.marketLog[i:]...)
}

// MarketLogEvents returns a copy of the record, oldest first. For tests and
// diagnostics; MUST run on the world goroutine.
func (w *World) MarketLogEvents() []MarketEvent {
	return append([]MarketEvent(nil), w.marketLog...)
}
