package sim

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// change_notice_kinds.go — LLM-1012. The typed payloads the notice inbox
// carries, one per kind of off-turn change, and the sentence each one reads as.
// The producers (narrateLapsedBooking, narrateLapsedOrder, the unpaid-labor
// subscriber, collectEstateRateAtStop, ExpireRoomAccess, the operator's news
// nudge) build them at the change; perception renders them under "## While you
// slept" and its siblings by calling Line. Each sentence states what happened, in the past tense, and
// tells the NPC nothing to do: the scene is the argument.
//
// Payloads are plain values (NoticeData). A slice is unexported, copied by its
// constructor and never changed after. The JSON tags are the saved form
// (change_notice_store.go): a new name for a field makes the saved rows unreadable.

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
	NoticeKindCartLoadBrought     NoticeKind = "cart_load_brought"     // the ox cart brought a load that was paid for (LLM-1578)
	NoticeKindTownBoughtWood      NoticeKind = "town_bought_wood"      // the town bought firewood off the yard (LLM-1580)
	NoticeKindTownWoodTaken       NoticeKind = "town_wood_taken"       // the constable saw somebody take more of the town's firewood than the share (LLM-1581)
	NoticeKindTownWoodMissing     NoticeKind = "town_wood_missing"     // the constable found firewood of the town's gone (LLM-1581)
	NoticeKindSignGone            NoticeKind = "sign_gone"             // the sign that he was walking to was taken away (LLM-1545)
	NoticeKindJourneyOff          NoticeKind = "journey_off"           // his journey to another village did not come about (LLM-1551)
	NoticeKindJourneyFog          NoticeKind = "journey_fog"           // he was called home from another village, and came in a fog (LLM-1638)
	NoticeKindGoodsKept           NoticeKind = "goods_kept"            // he brought goods home that the village cannot know now (LLM-1683)
	NoticeKindWatchKept           NoticeKind = "watch_kept"            // a player kept watch over the farmer's corn (LLM-1623)
	NoticeKindOperatorNews        NoticeKind = "operator_news"         // an operator told the villager a fact (umbilical /nudge, LLM-1398)
)

// noticeKinds has one empty payload of every kind. It is the one list of the kinds: what
// RecordChangeNotice takes, what perception says and what the start reads back all come
// from it.
var noticeKinds = []NoticeData{
	BookingLapsedChange{},
	LaborUnpaidChange{},
	LaborLapsedChange{},
	EstateRateCollectedChange{},
	LodgingEndedChange{},
	OrderLapsedChange{},
	OrderReadyChange{},
	OrderErrandFailedChange{},
	OrderBroughtChange{},
	CartLoadBroughtChange{},
	TownBoughtWoodChange{},
	TownWoodTakenChange{},
	TownWoodMissingChange{},
	SignGoneChange{},
	JourneyOffChange{},
	JourneyFogChange{},
	GoodsKeptChange{},
	WatchKeptChange{},
	OperatorNewsChange{},
}

// NoticeKinds lists the kinds by name, so that a test outside this package can check
// that it covers all of them.
func NoticeKinds() []NoticeKind {
	out := make([]NoticeKind, 0, len(noticeKinds))
	for _, k := range noticeKinds {
		out = append(out, k.Kind())
	}
	return out
}

// sameInstant compares two times to the microsecond. A time that comes back from a
// timestamptz column has lost its nanoseconds, and a notice's own copy of it has not.
func sameInstant(a, b time.Time) bool {
	return a.Truncate(time.Microsecond).Equal(b.Truncate(time.Microsecond))
}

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
	Role             string `json:"role"` // OrderRoleSeller or OrderRoleBuyer
	Lot              string `json:"lot"`
	CounterpartyName string `json:"counterparty_name"` // the buyer (seller's line) or the seller (buyer's line); "" when gone
	Amount           int    `json:"amount"`
	Refunded         int    `json:"refunded"`
	Deposit          bool   `json:"deposit"`
	Forfeited        bool   `json:"forfeited"`
	// Service marks the wright's work on a business (LLM-1092): Lot is then the
	// business ("the Blacksmith"), and the lines speak of work done, not goods
	// handed over. NotNeeded marks a service order closed because the job went
	// away, not because time ran out.
	Service   bool `json:"service"`
	NotNeeded bool `json:"not_needed"`
	// ByCart marks a load that the ox cart was to bring (LLM-1578).
	ByCart bool `json:"by_cart,omitempty"`
	// Carrier is what was to bring it, empty for the ox cart (LLM-1713).
	Carrier string `json:"carrier,omitempty"`
}

func (OrderLapsedChange) isNoticeData()    {}
func (OrderLapsedChange) Kind() NoticeKind { return NoticeKindOrderLapsed }

// Line is the party's sentence, the same one its order_lapsed row carries.
func (c OrderLapsedChange) Line() string {
	if c.Service {
		return WrightOrderLapsedNarration(c.Role, c.CounterpartyName, c.Lot, c.Amount, c.Refunded, c.Deposit, c.NotNeeded)
	}
	if c.ByCart {
		return CartLoadLapsedNarration(c.Role, c.CounterpartyName, c.Lot, c.Carrier, c.Amount)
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
	Role             string `json:"role"`
	InnName          string `json:"inn_name"`          // the keeper's inn, for the guest's line
	CounterpartyName string `json:"counterparty_name"` // the keeper (guest's line) or the guest (keeper's line)
	Nights           int    `json:"nights"`
	Amount           int    `json:"amount"`
	Refunded         int    `json:"refunded"`
	Deposit          bool   `json:"deposit"`
	Forfeited        bool   `json:"forfeited"`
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
//
// LaborID is not saved, so it is 0 after a restart. The engine gives out the numbers of
// closed jobs again after a restart, and the notice of an old job must not pass for the
// notice of a new one.
type LaborUnpaidChange struct {
	LaborID          LaborID
	Role             string
	CounterpartyName string // "" when the employer is gone (the worker's fallback name)
	Reward           int
	rewardItems      []ItemKindQty
	// payment is the wage in words, "1 jug of milk and 12 coins". Line has no item
	// catalog to make them from, so inWords does it: when the notice is made, and when
	// a start reads it back. It is not saved, as the reward and its items are.
	payment string
}

// NewLaborUnpaidChange builds the payload with its own copy of the reward items. kinds
// is the item catalog.
func NewLaborUnpaidChange(kinds map[ItemKind]*ItemKindDef, laborID LaborID, role, counterpartyName string, reward int, rewardItems []ItemKindQty) LaborUnpaidChange {
	return LaborUnpaidChange{
		LaborID:          laborID,
		Role:             role,
		CounterpartyName: counterpartyName,
		Reward:           reward,
		rewardItems:      append([]ItemKindQty(nil), rewardItems...),
	}.inWords(kinds)
}

// inWords returns the notice with its wage in the words of the item catalog.
func (c LaborUnpaidChange) inWords(kinds map[ItemKind]*ItemKindDef) LaborUnpaidChange {
	c.payment = formatPayment(kinds, c.Reward, c.rewardItems)
	return c
}

// storedLaborUnpaid is the saved form. encoding/json does not see the unexported items.
type storedLaborUnpaid struct {
	Role             string            `json:"role"`
	CounterpartyName string            `json:"counterparty_name"`
	Reward           int               `json:"reward"`
	RewardItems      []storedGoodsLine `json:"reward_items,omitempty"`
}

type storedGoodsLine struct {
	Kind ItemKind `json:"kind"`
	Qty  int      `json:"qty"`
}

// MarshalJSON and UnmarshalJSON are the hooks that encoding/json looks for.
func (c LaborUnpaidChange) MarshalJSON() ([]byte, error) {
	s := storedLaborUnpaid{Role: c.Role, CounterpartyName: c.CounterpartyName, Reward: c.Reward}
	for _, it := range c.rewardItems {
		s.RewardItems = append(s.RewardItems, storedGoodsLine(it))
	}
	return json.Marshal(s)
}

func (c *LaborUnpaidChange) UnmarshalJSON(raw []byte) error {
	var s storedLaborUnpaid
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	*c = LaborUnpaidChange{Role: s.Role, CounterpartyName: s.CounterpartyName, Reward: s.Reward}
	for _, it := range s.RewardItems {
		if it.Kind == "" || it.Qty <= 0 {
			return fmt.Errorf("reward item %q with quantity %d", it.Kind, it.Qty)
		}
		c.rewardItems = append(c.rewardItems, ItemKindQty(it))
	}
	return nil
}

func (LaborUnpaidChange) isNoticeData()    {}
func (LaborUnpaidChange) Kind() NoticeKind { return NoticeKindLaborUnpaid }

// Line is the party's sentence, the same one its labor_unpaid row carries.
func (c LaborUnpaidChange) Line() string {
	payment := c.payment
	if payment == "" { // read back, and not yet put in words (rehydrateNoticesOnLoad)
		payment = formatPayment(nil, c.Reward, c.rewardItems)
	}
	if c.Role == "employer" {
		return LaborUnpaidEmployerNarration(c.CounterpartyName, payment)
	}
	return LaborUnpaidWorkerNarration(c.CounterpartyName, payment)
}

// LaborLapsedChange is one party's side of a promised job that never began (LLM-1352,
// labor_lapse.go). Text is the line their labor_lapsed row carries. LaborID is not saved,
// as in LaborUnpaidChange.
type LaborLapsedChange struct {
	LaborID LaborID `json:"-"`
	Text    string  `json:"text"`
}

func (LaborLapsedChange) isNoticeData()    {}
func (LaborLapsedChange) Kind() NoticeKind { return NoticeKindLaborLapsed }
func (c LaborLapsedChange) Line() string   { return c.Text }

// OperatorNewsMaxBytes caps the operator's news, in bytes. It is the cap the
// prompt puts on the operator's urge (perception.DefaultRenderConfig's
// MaxBytesPerWarrant), so both forms of the umbilical /nudge carry the same
// amount of text; a perception test keeps the two equal.
const OperatorNewsMaxBytes = 600

// OperatorNewsChange is a fact an operator told the villager through the
// umbilical /nudge news form (LLM-1398): "Word has come from the selectmen: …".
// Text is the operator's sentence as the villager reads it. The operator writes
// it as news, in the past tense, so the line is the text itself with no frame.
// Build it with NewOperatorNewsChange, which cleans and caps the text.
type OperatorNewsChange struct {
	Text string `json:"text"`
}

// operatorNewsBlockMarks are the characters that make a line open a Markdown
// block when they start it: a heading, a quote, a code fence.
const operatorNewsBlockMarks = "#>`~"

// NewOperatorNewsChange cleans the operator's text the way the prompt cleans the
// urge form (SanitizeText: control characters become spaces, so the text cannot
// forge a prompt section) and caps it at OperatorNewsMaxBytes with the elision
// marker. The saved row then holds the line exactly as the prompt shows it. Text
// that is blank after cleaning gives a payload RecordChangeNotice refuses.
//
// The urge renders after a fixed prefix ("You feel a strong, insistent pull:"),
// but the news line is the text alone at the start of its own line, so it also
// loses any heading, quote or fence marks it starts with: "## You" there would
// read as a new prompt section.
//
// The marks come off before the cap. Cut first, a long run of marks would leave
// only the elision marker, which is not blank, and that would pass as news.
func NewOperatorNewsChange(text string) OperatorNewsChange {
	clean, _ := SanitizeText(text, 0)
	clean = strings.TrimLeft(clean, operatorNewsBlockMarks+" ")
	if clean == "" {
		return OperatorNewsChange{}
	}
	clean, _ = CapBytes(clean, OperatorNewsMaxBytes)
	return OperatorNewsChange{Text: clean}
}

func (OperatorNewsChange) isNoticeData()    {}
func (OperatorNewsChange) Kind() NoticeKind { return NoticeKindOperatorNews }
func (c OperatorNewsChange) Line() string   { return c.Text }

// EstateRateCollectedChange is the payer's side of an estate-rate collection
// (LLM-1016). At is the collection instant, the identity the "## You" purse
// line (Actor.EstateRatePaid) shares, so perception can tell the notice and the
// standing line describe the same collection.
type EstateRateCollectedChange struct {
	Coins       int       `json:"coins"`
	CollectedBy string    `json:"collected_by"`
	At          time.Time `json:"at"`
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
	return p != nil && p.Coins == c.Coins && sameInstant(p.At, c.At)
}

// LodgingEndedChange is an NPC lodger's room grant ending at checkout
// (LLM-1017). RoomID and ExpiresAt identify the grant, so perception can tell
// the notice and the "## Your lodging" stay-ended line describe the same one.
type LodgingEndedChange struct {
	InnName   string    `json:"inn_name"`
	RoomID    RoomID    `json:"room_id"`
	ExpiresAt time.Time `json:"expires_at"`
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

// Matches reports whether the grant of this room with this expiry is the one that ended.
func (c LodgingEndedChange) Matches(room RoomID, expiresAt time.Time) bool {
	return c.RoomID == room && sameInstant(c.ExpiresAt, expiresAt)
}
