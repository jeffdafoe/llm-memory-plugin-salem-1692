package perception

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// gift_perception.go — LLM-138. The one-way gift lane of the pay-ledger
// perception surface:
//
//   - recipient: "## Gifts offered to you" — the decision cue carrying the
//     ledger_id the model echoes into accept_gift / decline_gift (the gated
//     tools read the same PendingGiftsForMe view, so cue and tools can't drift).
//   - giver:     "## Gifts you have offered" — standing cue (don't re-offer). It
//     names withdraw_pay, and gateTools offers the tool off the same view
//     (CanWithdrawOffer).
//   - giver:     "## How your gift offers ended"   — resolution cue (taken or not),
//     for a gift whose outcome this prompt's "## Since your last turn" does not tell.
//
// Gift entries are IsGift PayLedgerEntries. They are EXCLUDED from the buy-side
// pay scans (buildPayOffersForMe / buildPendingOffersFromMe /
// buildRecentlyResolvedOffersFromMe) and rendered here instead, so a gift —
// which carries no bought item and no coins — never reads through buy-shaped
// copy. The gift goods live on PayItems and render via the shared
// formatOfferPayment (amount 0 → goods only), the same "3 blueberries" /
// "3 blueberries and 2 nails" shape the pay sections use.

// GiftOfferView is one pending gift offered TO the subject (subject =
// recipient). GiverName is the acquaintance-gated label; Goods are the items
// offered.
type GiftOfferView struct {
	LedgerID  sim.LedgerID
	GiverName string
	Goods     []sim.ItemKindQty
}

// StandingGiftView is one of the subject's OWN pending gifts (subject = giver),
// awaiting the recipient's answer.
type StandingGiftView struct {
	LedgerID      sim.LedgerID
	RecipientName string
	Goods         []sim.ItemKindQty
}

// SettledGiftView is one of the subject's OWN gifts that just resolved
// (subject = giver). State is how it ended.
type SettledGiftView struct {
	LedgerID      sim.LedgerID
	RecipientName string
	Goods         []sim.ItemKindQty
	State         sim.PayTerminalState
}

// giftPeerLabel resolves an actor to the acquaintance-gated descriptor label
// the other ledger views use (mirrors the resolveSeller closures in build.go).
func giftPeerLabel(snap *sim.Snapshot, subjectSnap *sim.ActorSnapshot, id sim.ActorID) string {
	a := snap.Actors[id]
	if a == nil {
		return string(id)
	}
	acquainted := false
	if subjectSnap != nil && a.DisplayName != "" {
		_, acquainted = subjectSnap.Acquaintances[a.DisplayName]
	}
	return descriptorLabel(a.DisplayName, a.Role, acquainted)
}

// giftLedgerIDs collects the matching ledger ids, sorted ascending for
// deterministic render order.
func giftLedgerIDs(snap *sim.Snapshot, match func(*sim.PayLedgerEntry) bool) []sim.LedgerID {
	if snap == nil || len(snap.PayLedger) == 0 {
		return nil
	}
	var ids []sim.LedgerID
	for id, e := range snap.PayLedger {
		if e == nil || !match(e) {
			continue
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// WithEndedGifts names gifts that the subject has learned, within this turn, are no
// longer on offer: they took one or turned it down, or a call on it was refused because
// it had ended (LLM-1417). The prompt drawn again within the turn still reads the ledger
// as it was when the turn began, so without this it tells them to call the same tool
// again. A nil set is a no-op, so the Build that opens the turn is unaffected.
func WithEndedGifts(ids map[sim.LedgerID]struct{}) BuildOption {
	return func(o *buildOptions) {
		o.endedGifts = ids
	}
}

// buildGiftsForMe scans snap.PayLedger for pending gifts offered TO the subject
// (IsGift, Pending, SellerID == subject) — the gift counterpart to
// buildPayOffersForMe. snap.PayLedger is deep-cloned at publish, so aliasing
// PayItems into the read-only per-tick view is safe. Returns nil for none. ended: see
// WithEndedGifts.
func buildGiftsForMe(snap *sim.Snapshot, subject sim.ActorID, subjectSnap *sim.ActorSnapshot, ended map[sim.LedgerID]struct{}) []GiftOfferView {
	ids := giftLedgerIDs(snap, func(e *sim.PayLedgerEntry) bool {
		_, gone := ended[e.ID]
		return !gone && e.IsGift && e.State == sim.PayLedgerStatePending && e.SellerID == subject
	})
	if len(ids) == 0 {
		return nil
	}
	out := make([]GiftOfferView, 0, len(ids))
	for _, id := range ids {
		e := snap.PayLedger[id]
		out = append(out, GiftOfferView{
			LedgerID:  e.ID,
			GiverName: giftPeerLabel(snap, subjectSnap, e.BuyerID),
			Goods:     e.PayItems,
		})
	}
	return out
}

// buildGiftsFromMe scans snap.PayLedger for the subject's OWN pending gifts
// (IsGift, Pending, BuyerID == subject) — the giver-side standing view, the
// gift counterpart to buildPendingOffersFromMe. ended: see WithEndedGifts.
func buildGiftsFromMe(snap *sim.Snapshot, subject sim.ActorID, subjectSnap *sim.ActorSnapshot, ended map[sim.LedgerID]struct{}) []StandingGiftView {
	ids := giftLedgerIDs(snap, func(e *sim.PayLedgerEntry) bool {
		_, gone := ended[e.ID]
		return !gone && e.IsGift && e.State == sim.PayLedgerStatePending && e.BuyerID == subject
	})
	if len(ids) == 0 {
		return nil
	}
	out := make([]StandingGiftView, 0, len(ids))
	for _, id := range ids {
		e := snap.PayLedger[id]
		out = append(out, StandingGiftView{
			LedgerID:      e.ID,
			RecipientName: giftPeerLabel(snap, subjectSnap, e.SellerID),
			Goods:         e.PayItems,
		})
	}
	return out
}

// buildSettledGiftsFromMe scans snap.PayLedger for the subject's OWN gifts that
// just resolved (IsGift, terminal, BuyerID == subject, within
// recentlyResolvedOfferWindow of snap.PublishedAt) — the giver-side resolution
// view, the gift counterpart to buildRecentlyResolvedOffersFromMe.
func buildSettledGiftsFromMe(snap *sim.Snapshot, subject sim.ActorID, subjectSnap *sim.ActorSnapshot) []SettledGiftView {
	if snap == nil {
		return nil
	}
	ids := giftLedgerIDs(snap, func(e *sim.PayLedgerEntry) bool {
		// GivenAtOnce: the result of the give call told it already (LLM-1418).
		if !e.IsGift || e.GivenAtOnce || e.BuyerID != subject {
			return false
		}
		if e.State == sim.PayLedgerStatePending {
			return false
		}
		if e.ResolvedAt.IsZero() || snap.PublishedAt.Sub(e.ResolvedAt) > recentlyResolvedOfferWindow {
			return false
		}
		return true
	})
	if len(ids) == 0 {
		return nil
	}
	out := make([]SettledGiftView, 0, len(ids))
	for _, id := range ids {
		e := snap.PayLedger[id]
		out = append(out, SettledGiftView{
			LedgerID:      e.ID,
			RecipientName: giftPeerLabel(snap, subjectSnap, e.SellerID),
			Goods:         e.PayItems,
			State:         sim.PayTerminalState(e.State), // the same words, less "pending"
		})
	}
	return out
}

// PendingGiftsForMe returns the pending gifts offered to the subject — the
// shared predicate for the "## Gifts offered to you" section (renderGiftsForMe)
// and the handlers tool-gate (gateTools advertises accept_gift / decline_gift
// off the same view), so the cue and the advertised tools cannot drift.
func PendingGiftsForMe(p Payload) []GiftOfferView {
	return p.GiftsForMe
}

// CanWithdrawOffer reports whether the subject has an offer of their own still
// waiting for an answer, to buy or to give. Both standing sections ("## Offers you
// have standing" and "## Gifts you have offered") name withdraw_pay, and gateTools
// offers the tool off this predicate, so a giver is not told of a tool they do not
// have (LLM-1417).
func CanWithdrawOffer(p Payload) bool {
	return len(p.PendingOffersFromMe) > 0 || len(p.GiftsFromMe) > 0
}

// renderGiftsForMe renders the recipient's "## Gifts offered to you" decision
// section — one line per pending gift carrying the ledger_id the model echoes
// into accept_gift / decline_gift. Uncapped, like renderPayOffers. Goods reuse
// formatOfferPayment (amount 0 → goods only); the giver name is acquaintance-
// gated at build time and sanitized inline here.
func renderGiftsForMe(b *strings.Builder, gifts []GiftOfferView, nouns itemNouns) {
	if len(gifts) == 0 {
		return
	}
	b.WriteString("## Gifts offered to you\n")
	for i, g := range gifts {
		giver := sanitizeInline(g.GiverName)
		if giver == "" {
			giver = "someone"
		}
		fmt.Fprintf(b, "%d. %s offers to give you %s, free (offer id %d).\n",
			i+1, giver, formatOfferPayment(0, g.Goods, nouns), g.LedgerID)
	}
	// Action first, then an explicit speak — the same pattern renderPayOffers
	// uses: the gift response itself passes in silence, so a co-present gift
	// should still surface as a spoken beat (a speech bubble spawns only from
	// the speak tool).
	b.WriteString("To take a gift, call accept_gift with the offer id as ledger_id; to turn it down, call decline_gift. Then also use speak for a brief word, because the gift response itself passes in silence.\n")
}

// renderGiftsFromMe renders the giver's "## Gifts you have offered" standing
// section — the subject's own gifts awaiting the recipient's answer. Its job is
// suppression (don't re-offer the same gift): the gift mirror of
// renderPendingOffersFromMe.
func renderGiftsFromMe(b *strings.Builder, gifts []StandingGiftView, nouns itemNouns) {
	if len(gifts) == 0 {
		return
	}
	b.WriteString("## Gifts you have offered\n")
	for i, g := range gifts {
		recipient := sanitizeInline(g.RecipientName)
		if recipient == "" {
			recipient = "someone"
		}
		fmt.Fprintf(b, "%d. You have offered %s to %s as a gift — they have yet to answer (offer id %d).\n",
			i+1, formatOfferPayment(0, g.Goods, nouns), recipient, g.LedgerID)
	}
	b.WriteString("Bide for their answer; do not offer the same gift again while this one stands. Should you think better of it, withdraw_pay recalls it.\n")
}

// renderSettledGiftsFromMe renders the giver's "## How your gift offers ended"
// resolution section — the subject's gifts that just settled. The gift counterpart
// to renderRecentlyResolvedOffersFromMe.
func renderSettledGiftsFromMe(b *strings.Builder, gifts []SettledGiftView, nouns itemNouns) {
	if len(gifts) == 0 {
		return
	}
	b.WriteString("## How your gift offers ended\n")
	for i, g := range gifts {
		fmt.Fprintf(b, "%d. %s\n", i+1, giftOutcome(sanitizeInline(g.RecipientName), g.Goods, g.State, nouns))
	}
}

// giftOutcome tells the giver how one gift ended, in one sentence for both places
// that say it: the "since your last turn" line and the section above. Plain modern
// English for the weak stateful models. It names no price and leaves nothing to
// wait for: a taken gift is handed over, and any other end moved nothing. It does
// not say where the goods are now: by the time the giver reads this, the one who
// took them may have used them, and so may the giver (a standing gift does not hold
// them back).
//
// Which ends a gift can reach (LLM-1412): taken, turned down, not taken in
// time, withdrawn by the giver (no warrant, so the section alone tells it), and two
// failures at the moment of taking — the giver no longer has the goods to spare, or
// the two are no longer in one conversation. It cannot fail on coins or on the
// recipient's stock (it asks for neither), be countered (CounterPay refuses it) or
// be set aside for a lot (setAsideOffersCoveredByLot skips it); the default line is
// true of those too.
func giftOutcome(recipient string, goods []sim.ItemKindQty, state sim.PayTerminalState, nouns itemNouns) string {
	if recipient == "" {
		recipient = "someone"
	}
	gift := formatOfferPayment(0, goods, nouns)
	switch state {
	case sim.PayTerminalStateAccepted:
		return fmt.Sprintf("%s took your gift of %s — it is already handed over.", capitalizeFirst(recipient), gift)
	case sim.PayTerminalStateDeclined:
		return fmt.Sprintf("%s turned down your gift of %s — nothing changed hands.", capitalizeFirst(recipient), gift)
	case sim.PayTerminalStateExpired:
		return fmt.Sprintf("You offered %s a gift of %s, but it was not taken in time — nothing changed hands.", recipient, gift)
	case sim.PayTerminalStateWithdrawnByBuyer:
		return fmt.Sprintf("You withdrew your offer to give %s %s — nothing changed hands.", recipient, gift)
	case sim.PayTerminalStateFailedInsufficientGoods:
		return fmt.Sprintf("%s would have taken your gift of %s, but you no longer had all of it to spare — nothing changed hands.", capitalizeFirst(recipient), gift)
	case sim.PayTerminalStateFailedUnavailable:
		return fmt.Sprintf("%s would have taken your gift of %s, but the two of you were no longer in that conversation — nothing changed hands.", capitalizeFirst(recipient), gift)
	default:
		return fmt.Sprintf("Your gift of %s to %s came to nothing — nothing changed hands.", gift, recipient)
	}
}

// giftsNotYetTold leaves out the settled gifts whose outcome this prompt's "since
// your last turn" lines tell already. warrants is the batch those lines were made
// from and heldBack the part of it that did not fit.
func giftsNotYetTold(gifts []SettledGiftView, warrants, heldBack []sim.WarrantMeta) []SettledGiftView {
	told := map[sim.LedgerID]bool{}
	mark := func(batch []sim.WarrantMeta, shown bool) {
		for _, w := range batch {
			if r, ok := w.Reason.(sim.PayResolvedWarrantReason); ok && r.IsGift {
				told[r.LedgerID] = shown
			}
		}
	}
	mark(warrants, true)
	mark(heldBack, false)
	var out []SettledGiftView
	for _, g := range gifts {
		if !told[g.LedgerID] {
			out = append(out, g)
		}
	}
	return out
}
