package sim

import (
	"fmt"
	"log"
	"time"
)

// settled.go — LLM-1018. A settlement the engine makes outside a turn writes its
// rows for the ACTIVE party (the carter who bought, the worker who was paid, the
// lodger who was charged). Both memory readers take only an actor's own entries:
// the day push (repo/pg loadDayEventsSQL) and the narrative consolidation
// (snapshotEventsForActor). So the PASSIVE party — the holder, the employer, the
// keeper — kept no memory of the deal past a one-turn warrant. RecordPassiveSettlement
// gives that party its own ring entry and durable row, ActionTypeSettled.
//
// Best effort, the same exposure as the active party's row: the durable append is
// asynchronous and a crash before the insert loses it. The row is a memory
// projection, not the record of the coin — the active party's row and its
// RecordCoinPaid call stay the only coin record, so nothing here touches it.
//
// LLM-1019 uses the same row for the seller of an ordinary sale. A bare pay and
// an accepted pay-with-item write the buyer's `paid` row only, and the seller's
// accept (or a quote take, where the seller does nothing at all) writes no row of
// its own. So the seller is the passive party of the settlement for memory
// purposes, even when the accept was its own tool call. The seller must not get a
// `paid` row: the coin-record boot seed reads every `paid` row's actor_id as the
// payer, so it would count the sale twice.
//
// LLM-1419 uses it for the villager who takes a gift. The giver's `paid` row says
// that the goods went away; without this row the receiver's day note held only the
// talk about them.

// SettlementKind names which engine settlement a `settled` row records.
type SettlementKind string

const (
	SettlementCarterBuy  SettlementKind = "carter_buy" // a carter's buy leg took the holder's goods
	SettlementWage       SettlementKind = "wage"       // a labor contract completed and paid the worker, or an employer paid on an unpaid wage (LLM-1536)
	SettlementRent       SettlementKind = "rent"       // the rebook sweep charged a lodger the night's rate
	SettlementPayment    SettlementKind = "payment"    // a bare pay put coin in the seller's hand (LLM-1019)
	SettlementSale       SettlementKind = "sale"       // an accepted pay-with-item handed goods over (LLM-1019)
	SettlementCommission SettlementKind = "commission" // an accepted pay-with-item took coin for goods or work still owed (LLM-1019, LLM-1428)
	SettlementGift       SettlementKind = "gift"       // the party accepted a gift of goods (LLM-1419)
)

// PassiveSettlement is one passive party's side of a settlement.
type PassiveSettlement struct {
	PartyID          ActorID
	CounterpartyID   ActorID // a visitor id is dropped from the payload: durable rows name a traveler, never key him
	CounterpartyName string
	Kind             SettlementKind
	Amount           int    // coins that moved; 0 for a goods-only settlement
	Text             string // the party's pre-rendered line, second person
	Extra            map[string]any
	At               time.Time
}

// RecordPassiveSettlement appends the passive party's ring entry and durable
// `settled` row. Skipped for a party that is gone or is a visitor: a visitor's
// durable row has its actor id blanked (World.AppendActionLogDurable), so the
// row would belong to no one's day. MUST run on the world goroutine, after the
// coin and goods moved.
//
// No HuddleID on either write. The party may be in an unrelated conversation
// when a sweep settles, and a huddle id would put the line in that
// conversation's transcript and talk panel. loadDayEventsSQL skips `settled`
// (by type, with the other presence-less engine types) when it works out
// co-presence, so the row does not cut off the speech the party overhears.
func RecordPassiveSettlement(w *World, s PassiveSettlement) {
	if s.PartyID == "" || s.Text == "" || isVisitorParty(w, s.PartyID) {
		return
	}
	party := w.Actors[s.PartyID]
	if party == nil {
		return
	}
	if _, err := AppendActionLogEntry(ActionLogEntry{
		ActorID:          party.ID,
		OccurredAt:       s.At,
		ActionType:       ActionTypeSettled,
		Text:             s.Text,
		CounterpartyName: s.CounterpartyName,
		Amount:           s.Amount,
	}).Fn(w); err != nil {
		log.Printf("sim/settled: append %s for %s: %v", s.Kind, party.DisplayName, err)
	}
	// Extras first, so the fields this helper owns always win over a caller's
	// key of the same name.
	payload := map[string]any{}
	for k, v := range s.Extra {
		payload[k] = v
	}
	payload["settlement"] = string(s.Kind)
	payload["counterparty"] = s.CounterpartyName
	payload["amount"] = s.Amount
	payload["text"] = s.Text
	delete(payload, "counterparty_actor_id")
	if s.CounterpartyID != "" && !isVisitorParty(w, s.CounterpartyID) {
		payload["counterparty_actor_id"] = string(s.CounterpartyID)
	}
	w.AppendActionLogDurable(DurableActionLogRow{
		ActorID:     party.ID,
		OccurredAt:  s.At,
		ActionType:  ActionTypeSettled,
		Payload:     payload,
		SpeakerName: party.DisplayName,
		Source:      "engine",
	})
}

// isVisitorParty is World.AppendActionLogDurable's visitor test: a live actor
// with VisitorState, or an id in the visitor mint shape once the actor is gone.
func isVisitorParty(w *World, id ActorID) bool {
	if a := w.Actors[id]; a != nil && a.VisitorState != nil {
		return true
	}
	return IsVisitorActorID(id)
}

// CarterSettledNarration is the holder's line for a carter buy leg.
func CarterSettledNarration(carterName, lot string, price int) string {
	if carterName == "" {
		carterName = "The carter"
	}
	return fmt.Sprintf("%s bought %s from you for %s, to carry off in the cart.", carterName, lot, formatPayment(nil, price, nil))
}

// WageSettledNarration is the employer's line for a completed job. Pronoun-free,
// like LaborSettledEmployerNarration: the engine does not know the worker's.
func WageSettledNarration(w *World, workerName string, reward int, rewardItems []ItemKindQty) string {
	if workerName == "" {
		workerName = "your hired worker"
	}
	return fmt.Sprintf("You paid %s %s for the work done for you, as agreed.", workerName, formatPayment(w.ItemKinds, reward, rewardItems))
}

// RentSettledNarration is the keeper's line for a rebooked night.
func RentSettledNarration(lodgerName string, nightly int) string {
	if lodgerName == "" {
		lodgerName = "Your lodger"
	}
	return fmt.Sprintf("%s paid you %s for another night's lodging.", lodgerName, formatPayment(nil, nightly, nil))
}

// PaymentSettledNarration is the recipient's line for a bare pay. A bare pay is
// not called a sale (LLM-612): it can be a wage, a gift, a tip or a debt as easily
// as goods, and only the payer's own words say which.
//
// Those words stay out of the line on purpose. Only a player can make a bare pay,
// so the `for` text is player-written, and this line reaches the recipient's
// memory in the engine's own voice (the day-note narrator passes payload.text
// through). Player text there would read as fact, not as something the payer
// said. The caller keeps the words in the payload's `for` key for the audit.
func PaymentSettledNarration(payerName string, amount int) string {
	if payerName == "" {
		payerName = "Someone"
	}
	return fmt.Sprintf("%s paid you %s.", payerName, formatPayment(nil, amount, nil))
}

// SaleSettledNarration is the seller's line for an accepted pay-with-item that
// handed the goods over (from stock, a walk-in room, a mending, a booked night).
// goods is the whole lot, already scaled by the consumer count; charged and
// payItems are what the buyer gave for it.
func SaleSettledNarration(w *World, buyerName string, goods []ItemKindQty, charged int, payItems []ItemKindQty) string {
	if buyerName == "" {
		buyerName = "A customer"
	}
	lot := saleLotPhrase(w, goods)
	if charged <= 0 && len(payItems) == 0 {
		return fmt.Sprintf("%s took %s from you, at no charge.", buyerName, lot)
	}
	return fmt.Sprintf("%s bought %s from you for %s.", buyerName, lot, formatPayment(w.ItemKinds, charged, payItems))
}

// GiftSettledNarration is the receiver's line for an accepted gift. It names no
// price, because there was none. It also leaves out the giver's own note ("for your
// trouble"): that is something the giver said, and this line is in the engine's
// voice (see PaymentSettledNarration).
func GiftSettledNarration(w *World, giverName string, goods []ItemKindQty) string {
	if giverName == "" {
		giverName = "Someone"
	}
	return fmt.Sprintf("%s gave you %s as a gift.", giverName, saleLotPhrase(w, goods))
}

// CommissionSettledNarration is the seller's line for an accept that took coin
// for goods the seller does not yet hand over (a commission, LLM-338). It must not
// read as a handover: "settled" read that way is the confusion LLM-1026 fixed in
// the accept tool result, and a day note that said "bought" would bring it back
// the next day. balanceDue is the coin still to collect at deliver_order; 0 for a
// full prepay.
//
// The line states only what was true at the accept ("ordered", "paid in
// advance", "due on delivery"), never a present obligation such as "you still
// owe": the seller reads it later, by which time the order may be delivered or
// lapsed. The live order state carries the current obligation.
func CommissionSettledNarration(w *World, buyerName string, goods []ItemKindQty, charged int, payItems []ItemKindQty, balanceDue int) string {
	if buyerName == "" {
		buyerName = "A customer"
	}
	lot := saleLotPhrase(w, goods)
	if balanceDue > 0 {
		return fmt.Sprintf("%s ordered %s from you and paid %s down, with %s more due on delivery.",
			buyerName, lot, formatPayment(w.ItemKinds, charged, payItems), formatPayment(nil, balanceDue, nil))
	}
	return fmt.Sprintf("%s ordered %s from you and paid %s in advance.",
		buyerName, lot, formatPayment(w.ItemKinds, charged, payItems))
}

// CartLoadSettledNarration is the seller's line for a load that goes by the ox cart
// (LLM-1578). Like CommissionSettledNarration it states only what was agreed.
func CartLoadSettledNarration(w *World, buyerName string, goods []ItemKindQty, load CartLoadTaken) string {
	if buyerName == "" {
		buyerName = "A customer"
	}
	return fmt.Sprintf("%s ordered %s from you by the %s and paid %s in advance.",
		buyerName, saleLotPhrase(w, goods), CarrierOf(load.Item).Name, formatPayment(nil, load.Charged, nil))
}

// WorkSettledNarration is the wright's line for an accept that took coin for work he
// does later (LLM-1428). Like CommissionSettledNarration it states only what was
// agreed at the accept. The rest of a deposit is not a debt: it is taken from the
// owner's purse when the job lands, only as far as the purse then goes, so the line
// says so in the words the wright read when he took the job.
func WorkSettledNarration(w *World, buyerName string, work []ItemKindQty, charged, balanceDue int) string {
	if balanceDue <= 0 {
		return CommissionSettledNarration(w, buyerName, work, charged, nil, 0)
	}
	if buyerName == "" {
		buyerName = "A customer"
	}
	return fmt.Sprintf("%s ordered %s from you and paid %s down, with up to %s more to come from them when the work is done, as much as they have then.",
		buyerName, saleLotPhrase(w, work), formatPayment(nil, charged, nil), formatPayment(nil, balanceDue, nil))
}

// saleLotPhrase renders the goods of a sale as counted catalog phrases, "3 loaves
// of bread and 2 cheeses", the way the carter line names its lot.
func saleLotPhrase(w *World, goods []ItemKindQty) string {
	parts := countedGoods(w.ItemKinds, goods)
	if len(parts) == 0 {
		return "goods"
	}
	return joinWithAnd(parts)
}
