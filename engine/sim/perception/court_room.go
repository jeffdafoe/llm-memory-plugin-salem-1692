package perception

import (
	"slices"
	"strings"
)

// court_room.go — LLM-1323. What a villager in the Meeting House reads while the
// Magistrate sits there as the court, and which cues are silent for them
// meanwhile. (court.go is the paper side: the constable's docket and the rulings.)
//
// TOOL-CUE LOCKSTEP: Payload.AtCourt takes the trade, hiring and lodging tools
// away (handlers/court_room_gating.go), so quietForCourt takes away every cue that
// names one of them. TestNoTradeToolIsNamedAtCourt holds that over all scenarios.

// courtSittingText is the section. He has no name, only his office, and villagers
// tend to make a name up, so the text says so in as many words.
const courtSittingText = "## The court is sitting\n" +
	"The Magistrate has come to hold court in this room. He stands at the front, and what he says is meant for everyone here. " +
	"Nobody here knows him by any name: he is the Magistrate, and you call him that and nothing else. " +
	"Nobody buys, sells or hires in this room while the court sits. "

// What they may do, before he has ruled and after (LLM-1327). After it, a thing the court
// should hear would only open the matter again. On the open floor (LLM-1329) he hears other
// things, and each one waits for their turn: without that they would all speak up at once.
const (
	courtListenText = "You may listen in silence, speak when you are spoken to or have something the court should hear, or go out if you choose.\n\n"
	courtRuledText  = "He has given his ruling on the matter, and it stands. You may stay until he closes the court, speak when you are spoken to, or go out if you choose.\n\n"
	courtFloorText  = "He has given his ruling on the matter, and it stands. Now the floor is open: he hears people one after the other, if they have something of their own to bring him, and most have nothing. Each gets their turn. You may stay until he closes the court, speak when you are spoken to, or go out if you choose.\n\n"
)

func renderCourtSitting(b *strings.Builder, p Payload) {
	if !p.AtCourt {
		return
	}
	b.WriteString(courtSittingText)
	switch {
	case p.CourtFloor:
		b.WriteString(courtFloorText)
	case p.CourtRuled:
		b.WriteString(courtRuledText)
	default:
		b.WriteString(courtListenText)
	}
}

// quietForCourt silences, for a villager at court, the cues that would have them
// trade, hire or look for work there, and the errands that would walk them out for
// goods (the set a summons silences). What they own, owe and remember stays: it may
// be what they are asked about. Build calls it twice, because some of these views
// are read by later steps and some are built after those; twice does no harm.
func quietForCourt(p *Payload) {
	if !p.AtCourt {
		return
	}
	// Decisions on an offer, and offers to make.
	p.PayOffersForMe = nil
	p.CountersAwaitingMyResponse = nil
	p.PendingOffersFromMe = nil
	p.StandingQuotesToMe = nil
	p.StandingQuotesFromMe = nil
	p.UncoverableOffersFromMe = nil
	p.OfferableCustomers = nil
	p.TradeValue = nil
	if p.CartLoads != nil {
		p.CartLoads.Explain = nil // nobody sells at court; a load that is paid for still waits
	}
	p.Satiation = withoutPeerOffers(p.Satiation)
	p.GiftsForMe = nil
	p.GiftsFromMe = nil
	p.AtOwnBusinessOperating = false
	p.KeeperAwayFromPost = false
	for i := range p.PendingDeliveriesFromMe {
		p.PendingDeliveriesFromMe[i].HeldForCourt = true
	}
	// Work for pay, asked for or offered.
	p.LaborOffersForMe = nil
	p.LaborOffersWaiting = nil
	p.CanSolicitWork = false
	p.SolicitableEmployers = nil
	p.HireableWorkers = nil
	p.SeekWorkPlaces = nil
	p.EquipmentService = nil
	p.BusinessRepairService = nil
	p.WrightRounds = nil
	p.EstateRateCollector = nil
	p.HouseLots = nil
	// A room for the night, and a traveler's dealings.
	p.KeeperLodging = nil
	p.LodgingOffer = nil
	if p.KeeperHeldLodgers != nil {
		p.KeeperHeldLodgers.HeldForCourt = true
	}
	if p.Lodging != nil {
		p.Lodging.NightlyRate = 0 // without it, no line to offer goods for the next night
	}
	p.TravelerRounds = nil
	p.TravelerSeekBed = nil
	p.ErrandVisit = nil
	// Errands for goods.
	p.Restocking = nil
	p.StallRepairBuy = nil
	p.FarmUpkeep = p.FarmUpkeep.LossOnly()
	holdCollectWalks(p)
	p.Forage = nil
	p.WorkClothes = nil
	p.WardWant = nil
	p.HomeWood = nil
	// A wage is paid after the court: it may be the matter itself (LLM-1536).
	for i := range p.WageDebts {
		p.WageDebts[i].AtCourt = true
	}
}

// withoutPeerOffers leaves out food and drink to buy from somebody in the room. The
// subject's own food and the places to walk to stay; a need left with neither goes.
func withoutPeerOffers(v *SatiationView) *SatiationView {
	if v == nil {
		return nil
	}
	for i := range v.Needs {
		v.Needs[i].CoPresentPeers = nil
	}
	v.Needs = slices.DeleteFunc(v.Needs, func(n SatiationNeedView) bool {
		return len(n.OwnStock) == 0 && len(n.FreeSources) == 0 && len(n.Vendors) == 0
	})
	if len(v.Needs) == 0 {
		return nil
	}
	return v
}
