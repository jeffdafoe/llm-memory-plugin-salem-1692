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
// price engine keeps its own record: every accepted sale of one good (coin,
// barter or both), and every order the village could not fill, for the last
// pricing_window_days (or pricing_stale_days, if longer).
//
// What is NOT in it: a sale of several goods under one payment (a bundle,
// LLM-101/LLM-1316). Its pay_ledger row has no good on it (item_kind NULL), so
// the boot seed cannot see it, and the live path skips it too — the two must
// agree, or every restart would drop demand the live path had counted and the
// prices would jump at each deploy (the LLM-285 rule the price book follows).
//
// Durability. None, like the price book: pay_ledger is the source of truth and
// the record is rebuilt from it at boot (FinalizeLoad → seedMarketLog). The one
// thing the seed cannot rebuild is a refused-for-lack-of-stock offer, which is
// never written to Postgres; those are counted only while the engine runs.

// MarketEvent is one entry in the market record: a sale of one good, or an
// order for it that went unfilled.
type MarketEvent struct {
	// LedgerID ties a sale to its pay_ledger row, so an order that later
	// expires turns its own sale into unmet demand (markOrderUnmet).
	LedgerID LedgerID
	Item     ItemKind
	// SellerID is empty on an unmet event that has no seller (a standing
	// shortage is not recorded here — see pricing_recompute.go).
	SellerID ActorID
	BuyerID  ActorID
	// Units is the true unit count, Qty × consumers (ObservationUnits' rule).
	Units int
	At    time.Time
	// Unmet marks demand that did not become a sale: an order that expired
	// unfilled, or an offer refused because the seller had too little stock.
	Unmet bool
}

// marketRetention is how far back the record must reach: the demand window, or
// the not-selling span if that is longer, so "no sale in N days" can be read
// off the record without a second source. A day of slack keeps an event at the
// window's edge from falling off between two recomputes.
func marketRetention(s PricingSettings) time.Duration {
	days := max(s.WindowDays, s.StaleDays, 1)
	return time.Duration(days+1) * 24 * time.Hour
}

// SeedMarketLog loads the boot seed (OrdersRepo.LoadMarketHistory). MUST be
// called before World.Run — a direct write, no Command, like SeedPriceBook.
// Records are sorted by time here so the caller need not promise an order.
func (w *World) SeedMarketLog(records []MarketEvent) {
	if len(records) == 0 {
		return
	}
	w.marketLog = append(w.marketLog, records...)
	sort.SliceStable(w.marketLog, func(i, j int) bool { return w.marketLog[i].At.Before(w.marketLog[j].At) })
}

// RecordMarketSale appends one accepted sale. Called on the world goroutine by
// the PayWithItemResolved subscriber (cascade/market_log.go). A bundle (empty
// ItemKind) and a zero-unit sale record nothing; see the file header.
func (w *World) RecordMarketSale(ledger LedgerID, seller, buyer ActorID, item ItemKind, qtyPerConsumer, consumers int, at time.Time) {
	if item == "" {
		return
	}
	units := ObservationUnits(PriceObservation{Qty: qtyPerConsumer, Consumers: consumers})
	if units <= 0 {
		return
	}
	w.marketLog = append(w.marketLog, MarketEvent{
		LedgerID: ledger, Item: item, SellerID: seller, BuyerID: buyer,
		Units: int(min(units, int64(1<<31-1))), At: at,
	})
}

// RecordMarketUnmet appends one offer refused for lack of stock.
func (w *World) RecordMarketUnmet(ledger LedgerID, seller, buyer ActorID, item ItemKind, qtyPerConsumer, consumers int, at time.Time) {
	if item == "" {
		return
	}
	units := ObservationUnits(PriceObservation{Qty: qtyPerConsumer, Consumers: consumers})
	if units <= 0 {
		return
	}
	w.marketLog = append(w.marketLog, MarketEvent{
		LedgerID: ledger, Item: item, SellerID: seller, BuyerID: buyer,
		Units: int(min(units, int64(1<<31-1))), At: at, Unmet: true,
	})
}

// MarkMarketOrderUnmet turns the sale behind an expired order into unmet
// demand: the buyer was refunded and never got the good (order.go,
// OrderStateExpired). The boot seed reads an expired row the same way, so the
// two paths agree. A sale that has already aged out of the record is simply not
// found; nothing is added in its place, because the window no longer covers it.
func (w *World) MarkMarketOrderUnmet(ledger LedgerID, item ItemKind) {
	if ledger == 0 {
		return
	}
	// Newest first: an expiring order is recent, so the scan stops early.
	for i := len(w.marketLog) - 1; i >= 0; i-- {
		e := &w.marketLog[i]
		if e.LedgerID == ledger && e.Item == item && !e.Unmet {
			e.Unmet = true
			return
		}
	}
}

// pruneMarketLog drops events older than the retention span. The record is in
// time order (appends are live, the seed is sorted), so the cut is one prefix.
func (w *World) pruneMarketLog(now time.Time) {
	cutoff := now.Add(-marketRetention(w.Settings.Pricing))
	i := sort.Search(len(w.marketLog), func(i int) bool { return !w.marketLog[i].At.Before(cutoff) })
	if i == 0 {
		return
	}
	// Copy the tail into a fresh slice so the dropped prefix's backing array
	// can be freed; re-slicing alone would keep it alive.
	w.marketLog = append([]MarketEvent(nil), w.marketLog[i:]...)
}
