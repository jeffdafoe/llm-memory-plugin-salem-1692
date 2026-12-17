package sim

import (
	"fmt"
	"time"
)

// change_notice_kinds.go — LLM-1012. The typed payloads the notice inbox
// carries, one per kind of off-turn change, and the sentence each one reads as.
// The producers (narrateLapsedBooking, narrateLapsedOrder, the unpaid-labor
// subscriber, collectEstateRateAtStop, ExpireRoomAccess) build them at the change;
// perception renders them under "## While you slept" and its siblings by
// calling Line. Each sentence states what happened, in the past tense, and
// tells the NPC nothing to do: the scene is the argument.
//
// Payloads are plain values (NoticeData). A slice is unexported, copied by its
// constructor and never changed after. RecordChangeNotice accepts exactly these
// kinds (deliverableNotice); perception.noticeLineText says exactly these kinds.

// The notice kinds.
const (
	NoticeKindBookingLapsed       NoticeKind = "booking_lapsed"        // a lodging booking lapsed untaken (LLM-1013)
	NoticeKindLaborUnpaid         NoticeKind = "labor_unpaid"          // a finished job went unpaid (LLM-1014)
	NoticeKindLaborLapsed         NoticeKind = "labor_lapsed"          // a promised job never began (LLM-1352)
	NoticeKindEstateRateCollected NoticeKind = "estate_rate_collected" // the constable took the estate rate (LLM-1016)
	NoticeKindLodgingEnded        NoticeKind = "lodging_ended"         // a lodger's room ended at checkout (LLM-1017)
	NoticeKindOrderLapsed         NoticeKind = "order_lapsed"          // a Ready goods order lapsed undelivered (LLM-993)
	NoticeKindOrderReady          NoticeKind = "order_ready"           // a messenger told the buyer the order is made (LLM-1362)
	NoticeKindOrderErrandFailed   NoticeKind = "order_errand_failed"   // the maker's messenger came back with nothing done (LLM-1362)
	NoticeKindOrderBrought        NoticeKind = "order_brought"         // a messenger handed a paid order over (LLM-1362)
)

// The two sides of a lapsed goods order, on OrderLapsedChange.Role.
const (
	OrderRoleSeller = "seller"
	OrderRoleBuyer  = "buyer"
)

// OrderLapsedChange is one party's side of a Ready goods order that lapsed
// undelivered (LLM-993): the refund out of the seller's purse, all of it or what
// the purse held, or a kept deposit. Lot names the goods with their count ("5
// shovels"); the amounts and flags are the settlement's, as narrateLapsedOrder
// computed them.
type OrderLapsedChange struct {
	Role             string // OrderRoleSeller or OrderRoleBuyer
	Lot              string
	CounterpartyName string // the buyer (seller's line) or the seller (buyer's line); "" when gone
	Amount           int
	Refunded         int
	Deposit          bool
	Forfeited        bool
	// Service marks the wright's work on a business (LLM-1092): Lot is then the
	// business ("the Blacksmith"), and the lines speak of work done, not goods
	// handed over. NotNeeded marks a service order closed because the job went
	// away, not because time ran out.
	Service   bool
	NotNeeded bool
}

func (OrderLapsedChange) isNoticeData()    {}
func (OrderLapsedChange) Kind() NoticeKind { return NoticeKindOrderLapsed }

// Line is the party's sentence, the same one its order_lapsed row carries.
func (c OrderLapsedChange) Line() string {
	if c.Service {
		return WrightOrderLapsedNarration(c.Role, c.CounterpartyName, c.Lot, c.Amount, c.Refunded, c.Deposit, c.NotNeeded)
	}
	if c.Role == OrderRoleSeller {
		return OrderLapsedSellerNarration(c.CounterpartyName, c.Lot, c.Amount, c.Refunded, c.Deposit, c.Forfeited)
	}
	return OrderLapsedBuyerNarration(c.CounterpartyName, c.Lot, c.Amount, c.Refunded, c.Deposit, c.Forfeited)
}

// BookingLapsedChange is one party's side of a lodging booking that lapsed
// untaken (LLM-1013). Role is BookingRoleGuest or BookingRoleKeeper; the
// amounts and flags are the settlement's, as narrateLapsedBooking computed them.
type BookingLapsedChange struct {
	Role             string
	InnName          string // the keeper's inn, for the guest's line
	CounterpartyName string // the keeper (guest's line) or the guest (keeper's line)
	Nights           int
	Amount           int
	Refunded         int
	Deposit          bool
	Forfeited        bool
}

func (BookingLapsedChange) isNoticeData()    {}
func (BookingLapsedChange) Kind() NoticeKind { return NoticeKindBookingLapsed }

// Line is the party's sentence, the same one its booking_lapsed row carries.
func (c BookingLapsedChange) Line() string {
	if c.Role == BookingRoleKeeper {
		return BookingLapsedKeeperNarration(c.CounterpartyName, c.Nights, c.Amount, c.Refunded, c.Deposit, c.Forfeited)
	}
	return BookingLapsedGuestNarration(c.InnName, c.CounterpartyName, c.Nights, c.Amount, c.Refunded, c.Deposit, c.Forfeited)
}

// LaborUnpaidChange is one party's side of a finished job the employer could
// not pay at the completion sweep (LLM-1014). Role is "worker" or "employer",
// as LaborUnpaidNotices names it; LaborID is the job, so the producer can tell
// it already told this party about this job. Build it with
// NewLaborUnpaidChange: the reward items are unexported and copied there, so
// neither the producer's slice nor a snapshot reader can change a recorded
// notice.
type LaborUnpaidChange struct {
	LaborID          LaborID
	Role             string
	CounterpartyName string // "" when the employer is gone (the worker's fallback name)
	Reward           int
	rewardItems      []ItemKindQty
}

// NewLaborUnpaidChange builds the payload with its own copy of the reward items.
func NewLaborUnpaidChange(laborID LaborID, role, counterpartyName string, reward int, rewardItems []ItemKindQty) LaborUnpaidChange {
	return LaborUnpaidChange{
		LaborID:          laborID,
		Role:             role,
		CounterpartyName: counterpartyName,
		Reward:           reward,
		rewardItems:      append([]ItemKindQty(nil), rewardItems...),
	}
}

func (LaborUnpaidChange) isNoticeData()    {}
func (LaborUnpaidChange) Kind() NoticeKind { return NoticeKindLaborUnpaid }

// Line is the party's sentence, the same one its labor_unpaid row carries.
func (c LaborUnpaidChange) Line() string {
	if c.Role == "employer" {
		return LaborUnpaidEmployerNarration(c.CounterpartyName, c.Reward, c.rewardItems)
	}
	return LaborUnpaidWorkerNarration(c.CounterpartyName, c.Reward, c.rewardItems)
}

// LaborLapsedChange is one party's side of a promised job that never began (LLM-1352,
// labor_lapse.go). Text is the line their labor_lapsed row carries.
type LaborLapsedChange struct {
	LaborID LaborID
	Text    string
}

func (LaborLapsedChange) isNoticeData()    {}
func (LaborLapsedChange) Kind() NoticeKind { return NoticeKindLaborLapsed }
func (c LaborLapsedChange) Line() string   { return c.Text }

// EstateRateCollectedChange is the payer's side of an estate-rate collection
// (LLM-1016). At is the collection instant, the identity the "## You" purse
// line (Actor.EstateRatePaid) shares, so perception can tell the notice and the
// standing line describe the same collection.
type EstateRateCollectedChange struct {
	Coins       int
	CollectedBy string
	At          time.Time
}

func (EstateRateCollectedChange) isNoticeData()    {}
func (EstateRateCollectedChange) Kind() NoticeKind { return NoticeKindEstateRateCollected }

// Line is the collection as news. Unlike EstateRatePaidLine it does not say
// "today": the notice may be read after the day has turned.
func (c EstateRateCollectedChange) Line() string {
	by := c.CollectedBy
	if by == "" {
		by = "The constable"
	}
	return fmt.Sprintf("%s came by on the rounds and collected the rate on your estate: %s from your purse, into the town chest. It was the town's due — no goods were bought, and nothing is owed back.",
		by, coinsPhrase(c.Coins))
}

// Matches reports whether p, the payer's standing record, is this collection.
func (c EstateRateCollectedChange) Matches(p *EstateRatePaid) bool {
	return p != nil && p.Coins == c.Coins && p.At.Equal(c.At)
}

// LodgingEndedChange is an NPC lodger's room grant ending at checkout
// (LLM-1017). RoomID and ExpiresAt identify the grant, so perception can tell
// the notice and the "## Your lodging" stay-ended line describe the same one.
type LodgingEndedChange struct {
	InnName   string
	RoomID    RoomID
	ExpiresAt time.Time
}

func (LodgingEndedChange) isNoticeData()    {}
func (LodgingEndedChange) Kind() NoticeKind { return NoticeKindLodgingEnded }

// Line is the stay ending as news. Unlike the standing line it does not say
// "today", and it carries no rebooking pull: the standing line keeps that.
func (c LodgingEndedChange) Line() string {
	inn := c.InnName
	if inn == "" {
		inn = "the inn"
	}
	return fmt.Sprintf("Your stay at %s ended at checkout, and the room there is no longer yours.", inn)
}
