package perception

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// traveler_dayplan.go — the salem-visitor traveler's day-plan cues (LLM-373).
// The engine walks the traveler its circuit and, of an evening, to the tavern
// (engine/sim/visitor.go dispatchVisitorCircuit); these render surfaces give the
// shared salem-visitor VA the SITUATION at each stage so it trades and books with
// purpose rather than idling. Two turn-fresh sections here:
//
//   - "## On your rounds"     — the daytime business circuit: frame the visit as a
//                               peddler's round so the VA greets + trades + passes
//                               news instead of standing mute.
//   - "## A bed for the night" — the evening booking: a homeless traveler at the inn
//                               is told to buy a night's lodging with pay_with_item,
//                               the same buyer-initiated flow a PC uses.
//
// The evening-leisure "the tavern's open of an evening" cue is ALSO extended to the
// traveler (buildVisitorEveningLeisure below, dispatched from buildEveningLeisure) —
// the social-hours pull that draws it to the tavern with the rest of the village.

// TravelerRoundsView is the errand-anchored "## Your rounds" surface (LLM-455, generalizing
// LLM-379). For a MERCHANT it frames the one real trade he came to do at his errand
// counterparty (the must-hit stop) and casts every other open shop as a talk-only social
// call — show his face, pass his news — so commerce stays confined to his errand (enforced
// structurally by the talk-only tool gate + TradeErrandSteer; this is the legible framing).
// For a PASSER-THROUGH it frames the same social circuit with no trade at all. The engine
// renders the situation; the model navigates with move_to. Content-gated: a nil view (off
// his daytime rounds) writes nothing.
type TravelerRoundsView struct {
	// Errand is the merchant's one bound trade (LLM-455); nil for a passer-through, who
	// carries no commerce and makes a pure social circuit.
	Errand *RoundsErrand
	// Visited is the display names of the keeper-businesses he has already called at this
	// stay — rendered back so a stateless shared VA "remembers" and does not repeat a shop.
	Visited []string
	// OpenShops is the keeper-businesses still tending (snapshotKeeperPresent, the twin of
	// the arrival-recording gate so the list can't outrun what a visit records), unvisited,
	// not the inn, not his errand counterparty (rendered as the must-hit stop), not the one
	// he stands in — each a talk-only social call with a bearing. Nearest first. NEVER a
	// single "go here" imperative: the list, and he picks with move_to.
	OpenShops []RoundsShop
	// MinutesToDusk drives the escalating nightfall pressure; only meaningful when HasClock.
	// HasClock is false on an unusable dawn/dusk clock (suppress the line).
	MinutesToDusk int
	HasClock      bool
}

// RoundsErrand is the merchant's bound trade as the rounds cue needs it (LLM-455) — his one
// piece of real business, the anchor of his day.
type RoundsErrand struct {
	// Buy — true when he buys GoodKind from the counterparty (injecting coin); false for a
	// seller (the factor), who lays out his imported bale and the keeper buys it.
	Buy bool
	// Peddler — true for a shortage peddler (LLM-656): a seller of ONE good to ONE keeper
	// who initiates the sale himself (the keeper's own cues have been silent on it).
	Peddler bool
	// GoodKind is the EXACT catalog kind for the pay_with_item item argument ("cheese");
	// GoodLabel is its display noun for the prose ("fresh cheese" -> here just the singular).
	GoodKind  string
	GoodLabel string
	// PackGoodNoun is the errand good as he now CARRIES it — the count-aware noun over
	// the quantity in his pack ("nails" for nine, "nail" for one), with PackGoodPlural
	// carrying the verb agreement for the settled lead (LLM-574). Set only on a settled
	// buy errand; every other branch speaks of the good in the abstract and uses
	// GoodLabel. Nine nails announced as "the nail is bought" understates the pack
	// against the inventory line two sections above it.
	PackGoodNoun   string
	PackGoodPlural bool
	// KeeperName is the counterparty keeper's display name — the pay_with_item seller arg
	// when co-present; "" when the keeper is not in the huddle.
	KeeperName string
	// ShopLabel is the counterparty structure's display name for the prose.
	ShopLabel string
	// AtShop is true when he stands co-present with the counterparty keeper — the trade-now
	// moment (the only place his commerce tools are cued).
	AtShop bool
	// Direction / Steps / HasBearing point him at the counterparty when he is not there yet.
	Direction  string
	Steps      int
	HasBearing bool
	// Settled — the errand trade is done (or proven impossible for the day); the cue turns to
	// winding him down to the tavern instead of pressing his rounds.
	Settled bool
	// NoneLeft — a seller holds none of the good he brought. Settled does not say so: a
	// quarter of the shipment may still be in his pack.
	NoneLeft bool
	// Carter (sim/carter.go): a route of legs rather than one errand. BuyLeg marks
	// the mechanical buy leg, where the engine settles the bargain as he stands
	// with the holder and he needs only to be there. HolderName is whose shelves
	// the goods are — the holder he buys from on a buy leg, the holder they came
	// off on a sell leg. LotQty and AskPrice size the lot and his ask for it;
	// on a buy leg AskPrice is what he pays for the lot. LotUnit is the leg's
	// unit rate, the figure the buy-leg cue names beside the lot price.
	Carter     bool
	BuyLeg     bool
	HolderName string
	LotQty     int
	LotUnit    int
	AskPrice   int

	// The cider mill's trader (sim/cider_trader.go) buys ONE of the good from one keeper:
	// One marks him, AskPrice is what it goes for. ThenGood is what he offers the same
	// keeper afterwards, "" for nothing.
	One      bool
	ThenGood string

	// Means is what he has to buy goods with (LLM-1598, markMeans).
	Means payMeans
}

// RoundsShop is one still-open shop on the traveler's rounds: its name and a bearing
// from where he stands.
type RoundsShop struct {
	Name      string
	Direction string // "north" … "" when he is on top of it
	Steps     int    // Chebyshev tiles, for a rough near/far sense
}

// buildTravelerRounds returns the rounds surface when the subject is a traveler on his
// daytime rounds (arriving / making_rounds / a legacy 'present' row); nil in the evening
// (the seek-a-bed cue owns it) or off-visitor. For a merchant it anchors on his bound errand
// (LLM-455); for a passer-through it frames a pure social circuit. Pure over the snapshot.
func buildTravelerRounds(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, members []HuddleMember) *TravelerRoundsView {
	if snap == nil || actorSnap == nil || actorSnap.VisitorState == nil {
		return nil
	}
	switch actorSnap.VisitorState.Phase {
	case sim.VisitorPhaseArriving, sim.VisitorPhaseMakingRounds, sim.VisitorPhasePresent:
		// on his daytime rounds
	default:
		return nil
	}
	vs := actorSnap.VisitorState
	view := &TravelerRoundsView{}

	// Merchant errand (LLM-455): the one trade + its counterparty. Excludes the counterparty
	// from the talk-only OpenShops list (it is rendered as the must-hit stop instead).
	var counterparty sim.StructureID
	if vs.Trade != nil {
		counterparty = vs.Trade.Counterparty
		e := &RoundsErrand{
			Buy:      vs.Trade.Direction == sim.TradeDirectionBuy,
			Peddler:  vs.Trade.Peddler,
			GoodKind: string(vs.Trade.Good),
			Settled:  vs.Trade.Settled,
		}
		coins := actorSnap.SpendableCoins(sim.CoinForGoods)
		e.GoodLabel = e.GoodKind
		if def := snap.ItemKinds[vs.Trade.Good]; def != nil {
			e.GoodLabel = def.Singular()
			if e.Peddler || vs.Trade.Carter {
				// The bare good ("meat"), not the count noun: the peddler's lines
				// speak of the good in bulk — "the meat their work has gone
				// without", "most of the meat you brought" (LLM-656).
				e.GoodLabel = bulkGoodLabel(def, e.GoodKind)
			}
		}
		// A carter's current leg (sim/carter.go): whom he deals with and for how
		// much, and whose shelves the goods are off.
		if leg := vs.Trade.CarterLeg(); vs.Trade.Carter && leg != nil {
			e.Carter = true
			e.BuyLeg = leg.Buy
			e.LotQty = leg.Qty
			e.LotUnit = leg.Unit
			e.AskPrice = leg.Price()
			// The leg settles for as many as his purse covers (settleCarterBuyLeg).
			if most := coins / max(leg.Unit, 1); leg.Buy && most > 0 && most < leg.Qty {
				e.LotQty, e.AskPrice = most, most*leg.Unit
			}
			e.HolderName = carterLegHolderName(snap, vs.Trade, leg)
		} else if vs.Trade.Carter {
			e.Carter = true
		}
		if e.Buy && vs.Trade.Keeper != "" {
			e.One = true
			if vp, ok := liveVillagePrice(snap, vs.Trade.Good); ok {
				e.AskPrice = vp.Unit
			}
			if then := vs.Trade.Then; then != nil {
				e.ThenGood = bulkGoodLabel(snap.ItemKinds[then.Good], string(then.Good))
			}
		}
		if st := snap.Structures[counterparty]; st != nil && st.DisplayName != "" {
			e.ShopLabel = st.DisplayName
		} else {
			e.ShopLabel = string(counterparty)
		}
		for _, m := range members {
			ks := snap.Actors[m.ID]
			if ks == nil || ks.WorkStructureID != counterparty {
				continue
			}
			// A peddler's shipment is for one keeper by id (LLM-656): at a shop two
			// keepers share, the other one is not the man he came to deal with — and
			// the id is the whole test, since the sweep already decided he keeps the
			// place (the wright owns his workshop without a businessowner attribute,
			// LLM-657). A factor's errand names no keeper, so his is the shop's
			// businessowner.
			if vs.Trade.Keeper != "" {
				if m.ID != vs.Trade.Keeper {
					continue
				}
			} else if ks.BusinessownerState == nil {
				continue
			}
			e.AtShop = true
			e.KeeperName = m.DisplayName
			break
		}
		if !e.AtShop {
			if vobj := snap.VillageObjects[sim.VillageObjectID(counterparty)]; vobj != nil {
				tile := vobj.Pos.Tile()
				e.Direction = cardinalDirection(float64(actorSnap.Pos.X), float64(actorSnap.Pos.Y), float64(tile.X), float64(tile.Y))
				e.Steps = actorSnap.Pos.Chebyshev(tile)
				e.HasBearing = e.Direction != ""
			}
		}
		if e.Buy && e.Settled {
			if qty := actorSnap.Goods.Count(vs.Trade.Good); qty > 0 {
				if def := snap.ItemKinds[vs.Trade.Good]; def != nil {
					e.PackGoodNoun = def.CountNoun(qty)
				}
				e.PackGoodPlural = qty > 1
			}
		}
		e.NoneLeft = !e.Buy && actorSnap.Goods.Count(vs.Trade.Good) == 0
		view.Errand = e
	}

	// The shop he stands in (a talk-only call excluded from OpenShops below).
	var atShopID sim.StructureID
	if sid := actorSnap.InsideStructureID; sid != "" {
		for _, m := range members {
			ks := snap.Actors[m.ID]
			if ks != nil && ks.BusinessownerState != nil && ks.WorkStructureID == sid {
				atShopID = sid
				break
			}
		}
	}

	// Rounds so far.
	visitedSet := make(map[sim.StructureID]bool, len(vs.VisitedBusinesses))
	for _, sid := range vs.VisitedBusinesses {
		visitedSet[sid] = true
		if st := snap.Structures[sid]; st != nil {
			view.Visited = append(view.Visited, st.DisplayName)
		}
	}

	// Open shops as talk-only social calls: a business with its keeper tending now (the
	// twin of the recording gate), unvisited, not the inn, not his errand counterparty,
	// not where he stands.
	for id, vobj := range snap.VillageObjects {
		stID := sim.StructureID(id)
		if vobj == nil || stID == atShopID || stID == counterparty || visitedSet[stID] {
			continue
		}
		st, ok := snap.Structures[stID]
		if !ok || st == nil {
			continue
		}
		// TagBusiness first: snapshotKeeperPresent only asks whether someone whose
		// workplace this is stands here awake, which the constable at his Meeting House
		// post satisfies — and a traveler sent to pass the news at a meeting house
		// apologized for the intrusion himself (LLM-554).
		if !structureSnapIsBusiness(snap, stID) {
			continue
		}
		if structureSnapIsLodging(snap, stID) || !snapshotKeeperPresent(snap, stID) {
			continue
		}
		tile := vobj.Pos.Tile()
		view.OpenShops = append(view.OpenShops, RoundsShop{
			Name:      st.DisplayName,
			Direction: cardinalDirection(float64(actorSnap.Pos.X), float64(actorSnap.Pos.Y), float64(tile.X), float64(tile.Y)),
			Steps:     actorSnap.Pos.Chebyshev(tile),
		})
	}
	sort.Slice(view.OpenShops, func(i, j int) bool {
		if view.OpenShops[i].Steps != view.OpenShops[j].Steps {
			return view.OpenShops[i].Steps < view.OpenShops[j].Steps
		}
		return view.OpenShops[i].Name < view.OpenShops[j].Name
	})

	if snap.LocalMinuteOfDay != nil && snap.DawnDuskMinuteOK {
		view.HasClock = true
		view.MinutesToDusk = snap.DuskMinute - *snap.LocalMinuteOfDay
	}
	return view
}

// travelerPackBoundHome reports whether the subject's carried goods are a settled
// BUY-errand traveler's own provisions — the gate on the inventory-line coda that
// says so (LLM-574, moved here from the LLM-544 rounds line).
//
// A buyer spawns with an EMPTY pack (seedBuyerPack, unlike the factor's
// seedFactorPack), so everything in it was come by HERE — bought on his errand, or
// given him over a threshold. That is what makes "your own, not stock to sell" a
// statement of fact rather than a hopeful one, and it is why the claim is scoped to a
// buy errand: a factor's pack IS trade stock, and telling him otherwise would undercut
// the two-way deal his own cue is pressing.
//
// Requires at least one non-service good: a lodger whose whole pack is the nights_stay
// he booked carries nothing bound anywhere, and a coda over a bare room grant would be
// a claim about nothing.
func travelerPackBoundHome(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot) bool {
	if snap == nil || actorSnap == nil || actorSnap.VisitorState == nil {
		return false
	}
	trade := actorSnap.VisitorState.Trade
	if trade == nil || trade.Direction != sim.TradeDirectionBuy || !trade.Settled {
		return false
	}
	for kind, qty := range actorSnap.Goods.Kinds() {
		if qty <= 0 {
			continue
		}
		if def := snap.ItemKinds[kind]; def != nil && def.HasCapability("service") {
			continue
		}
		return true
	}
	return false
}

// renderTravelerRounds writes the "## Your rounds" surface — a scene (his one piece of
// business, the shops he may look in on, the failing light), not a stat pile. Content-gated.
// Commerce is confined to the errand counterparty (the talk-only tool gate enforces it); the
// prose makes that legible without ever naming a single "go here next" move (LLM-379/455).
func renderTravelerRounds(b *strings.Builder, v *TravelerRoundsView) {
	if v == nil {
		return
	}
	b.WriteString("## Your rounds\n")
	if v.Errand != nil {
		// Bed pressure starts when the light is going (LLM-508) — same boundary as
		// roundsNightfallLine's see-about-a-bed tier, so the settled lead and the
		// nightfall line can never argue about whether it's bedtime. On an unusable
		// clock the lead stays social: a bedtime claim needs a clock to stand on.
		renderRoundsErrand(b, v.Errand, v.HasClock && v.MinutesToDusk <= roundsBedPressureMins)
	} else {
		b.WriteString("You're only passing through this town. Look in on whom you please to show your face and share what news you carry from the road — you've no trade to press here.\n")
	}
	if len(v.Visited) > 0 {
		fmt.Fprintf(b, "So far you've called at %s.\n", joinNames(v.Visited))
	}
	// The other open shops are talk-only social calls (news, a friendly word) — never a
	// place to trade. The errand-settled / passer-through cases still list them; the
	// at-counterparty case does too, so he knows where to go once his business is done.
	if len(v.OpenShops) > 0 {
		b.WriteString("Others keeping shop this hour, to look in on and pass the news (no trading there): ")
		for i, s := range v.OpenShops {
			if i > 0 {
				b.WriteString("; ")
			}
			fmt.Fprintf(b, "%s, %s", sanitizeInline(s.Name), roundsDistPhrase(s.Steps, s.Direction))
		}
		b.WriteString(".\n")
	}
	if v.HasClock {
		// Trading only while an errand is open: a settled merchant has been told his
		// business is done, and a passer-through has none — for both, the daylight line
		// speaks to the social circuit instead (LLM-507).
		trading := v.Errand != nil && !v.Errand.Settled
		b.WriteString(roundsNightfallLine(v.MinutesToDusk, trading))
	}
	b.WriteString("\n")
}

// renderRoundsErrand writes the merchant's one-trade anchor: the wind-down when his business
// is settled, the trade-here instruction when he stands with his counterparty (the only place
// his commerce tools are cued), or the make-for-it steer with a bearing when he is not there
// yet (LLM-455). bedTime tiers the settled wind-down (LLM-508): a merchant who settles early
// in the day gets the rest of the day for social calls, and the supper-and-bed pitch only
// once the light is going — before that, an all-afternoon bed lead had him announcing
// goodnight for hours in the middle of the day.
func renderRoundsErrand(b *strings.Builder, e *RoundsErrand, bedTime bool) {
	keeper := sanitizeInline(e.KeeperName)
	shop := sanitizeInline(e.ShopLabel)
	good := sanitizeInline(e.GoodLabel)
	holder := sanitizeInline(e.HolderName)
	switch {
	// The carter (sim/carter.go) walks a route: a buy leg settles itself as he
	// stands with the holder, so the cue only has to get him there and keep him
	// from haggling; a sell leg is the peddler's offer, with the provenance and
	// his ask spelled out so the keeper hears where the goods came from.
	case e.Carter && e.Settled && bedTime:
		b.WriteString("Your dealing in this village is done — what you bought and could not sell goes down the road with you. The tavern's the place now, for your supper and a bed before the road.\n")
	case e.Carter && e.Settled:
		b.WriteString("Your dealing in this village is done — what you bought and could not sell goes down the road with you. The rest of the day is yours to look in on the other shops and pass the news.\n")
	case e.Carter && e.BuyLeg && e.AtShop:
		fmt.Fprintf(b, "You're with %s at %s, come for the %s they've no trade for — %s. The bargain is struck as you stand here, at that rate and no other: the coin is counted out of your purse and the goods into your pack, no haggling wanted. Pass the time of day and be on your way once the bargain is done.\n",
			holder, shop, good, carterBuyTerms(e.LotQty, e.LotUnit, e.AskPrice))
	case e.Carter && e.BuyLeg:
		fmt.Fprintf(b, "You've come for the %s %s keeps at %s and has no trade for, %s — make for it; you buy %s, the coin counted out of your purse. %s\n",
			good, holder, shop, roundsDistPhrase(e.Steps, e.Direction), carterBuyTerms(e.LotQty, e.LotUnit, e.AskPrice), otherShopsAside(shop))
	case e.Carter && e.AtShop:
		fmt.Fprintf(b, "You're with %s at %s — the keeper you've brought the %s to, off %s's shelves, which their work has gone without. Offer it: call sell with item \"%s\", qty %d, about %d coin for the lot in amount, consume_now false, target_buyer \"%s\", and your words in say. They may take it as offered, pay you in coin or in goods from their shelves, or name a lower figure.\n",
			keeper, shop, good, holder, sanitizeInline(e.GoodKind), e.LotQty, e.AskPrice, keeper)
	case e.Carter:
		fmt.Fprintf(b, "You carry %s off %s's shelves for the keeper of %s, %s — that is your business here, so make for it. %s\n",
			good, holder, shop, roundsDistPhrase(e.Steps, e.Direction), otherShopsAside(shop))
	case e.Settled && e.Buy && bedTime:
		fmt.Fprintf(b, "You have what you came for — %s and stowed in your pack. Your business in this village is done; the tavern's the place now, for your supper and a bed before the road.\n", boughtClause(e, good))
	case e.Settled && e.Buy:
		fmt.Fprintf(b, "You have what you came for — %s and stowed in your pack. Your business in this village is done; the rest of the day is yours to look in on the other shops and pass the news.\n", boughtClause(e, good))
	// The seller's settled lead names the SHIPMENT, not his pack, and hedges it with "most"
	// (LLM-553). The errand is the headline import he came to land; the cloth and charms beside
	// it are a secondary bale that routinely goes home with him. The original wording, "Your
	// goods are sold", rendered directly beneath the "You are carrying:" line and contradicted
	// it — a scene arguing with itself in adjacent lines, which a weak model resolves by picking
	// one at random. "Most" is also literally true at the settle boundary, where up to a quarter
	// of the shipment may still be undelivered by design (sellErrandRemainderDivisor).
	//
	// With none left it says so. An empty pack has no "You are carrying" line, so "most of the
	// salt" was all that a sold-out peddler read about salt, and he offered four measures of it
	// to a man in the tavern (LLM-1690).
	case e.Settled && e.NoneLeft && bedTime:
		fmt.Fprintf(b, "You have none left to sell of the %s you brought, and your business here is done; the tavern's the place now, for your supper and a bed before the road.\n", good)
	case e.Settled && e.NoneLeft:
		fmt.Fprintf(b, "You have none left to sell of the %s you brought, and your business here is done; the rest of the day is yours to look in on the other shops and pass the news.\n", good)
	case e.Settled && bedTime:
		fmt.Fprintf(b, "The village has most of the %s you brought, and your business here is done; the tavern's the place now, for your supper and a bed before the road.\n", good)
	case e.Settled:
		fmt.Fprintf(b, "The village has most of the %s you brought, and your business here is done; the rest of the day is yours to look in on the other shops and pass the news.\n", good)
	case e.Buy && e.AtShop && e.Means == payWithNothing:
		fmt.Fprintf(b, "You're with %s at %s — the one keeper you came to deal with. You came to buy %s, but you have nothing left to pay with. Pass the time of day, and look to your road.\n",
			keeper, shop, good)
	// The cider mill's trader: one keg, at the price kegs go for, then his apples.
	case e.One && e.AtShop:
		price := ""
		if e.AskPrice > 0 {
			price = fmt.Sprintf(" Hereabouts it goes for about %s.", coinsPhrase(e.AskPrice))
		}
		fmt.Fprintf(b, "You're with %s at %s — the one keeper you came to deal with. Buy one %s to carry home.%s Call pay_with_item with seller \"%s\", item \"%s\", qty 1, consume_now false, %s, and your words in say.%s\n",
			keeper, shop, good, price, keeper, sanitizeInline(e.GoodKind), e.Means.arg(), thenGoodAside(e.ThenGood, "them"))
	case e.One:
		fmt.Fprintf(b, "You came to buy one %s at %s, %s — that is your business here, so make for it.%s %s\n",
			good, shop, roundsDistPhrase(e.Steps, e.Direction), thenGoodAside(e.ThenGood, "the same keeper"), otherShopsAside(shop))
	case e.AtShop && e.Buy:
		fmt.Fprintf(b, "You're with %s at %s — the one keeper you came to deal with. Buy the %s you're after: call pay_with_item with seller \"%s\", item \"%s\", the quantity you want, consume_now false, %s, and your words in say.\n",
			keeper, shop, good, keeper, sanitizeInline(e.GoodKind), e.Means.arg())
	// A shortage peddler (LLM-656) sells one thing to one keeper. Unlike the
	// factor's two-way deal, he INITIATES: the keeper's own cues have been silent
	// on this good for days, so the offer must come from the pack, not the counter.
	case e.AtShop && e.Peddler:
		fmt.Fprintf(b, "You're with %s at %s — the one keeper you came to deal with. You've brought the %s their work has gone without. Offer it: call sell with item \"%s\", the quantity you carry in qty, your price for the lot in amount, consume_now false, target_buyer \"%s\", and your words in say. They may take it as offered, or pay you in coin or in goods from their shelves.\n",
			keeper, shop, good, sanitizeInline(e.GoodKind), keeper)
	case e.AtShop && e.Means == payWithNothing:
		fmt.Fprintf(b, "You're with %s at %s — the one keeper you came to deal with. You have nothing left to sell, and nothing to buy their surplus with. Pass the time of day, and look to your road.\n",
			keeper, shop)
	case e.AtShop:
		fmt.Fprintf(b, "You're with %s at %s — the one keeper you came to deal with. Lay out the cloth, iron, and salt you carry from the city and let them buy what the village needs; a warm coat or a bar of iron is worth most just now. Buy their surplus in turn to carry off: call pay_with_item with seller \"%s\", the item, the quantity, consume_now false, %s, and your words in say.\n",
			keeper, shop, keeper, e.Means.arg())
	case e.Buy:
		fmt.Fprintf(b, "You came to buy %s at %s, %s — that is your business here, so make for it. %s\n",
			good, shop, roundsDistPhrase(e.Steps, e.Direction), otherShopsAside(shop))
	case e.Peddler:
		fmt.Fprintf(b, "You came to bring %s to the keeper of %s, %s — that is your business here, so make for it. %s\n",
			good, shop, roundsDistPhrase(e.Steps, e.Direction), otherShopsAside(shop))
	default:
		fmt.Fprintf(b, "You came to deal with the keeper of %s, %s — that is your business here, so make for it. %s\n",
			shop, roundsDistPhrase(e.Steps, e.Direction), otherShopsAside(shop))
	}
}

// carterBuyTerms words a carter buy leg's bargain for both sides' cues: the
// lot, the unit rate and the price of the full lot — "up to 25 of it, at a coin
// apiece, 25 coins for the full lot". The figures are the leg's own (CarterLeg.Qty,
// .Unit and .Price), the ones settleCarterBuyLeg works from, so the carter cannot
// agree aloud to a rate the engine will not pay, and the holder's scene names the
// same rate the settle pays her (LLM-1049: the carter said "Six it is" and paid
// 4). The settle fixes the RATE, not the total: it buys only what the holder can
// still spare and his purse covers, so the lot is "up to" and its price is for
// the full lot. This is the bargain itself, the deal term the scene turns on, not
// a stat table. An unpriced leg never reaches a cue (projectCarterLeg skips it),
// so unit is always at least 1 here.
func carterBuyTerms(qty, unit, price int) string {
	apiece := "a coin apiece"
	if unit != 1 {
		apiece = fmt.Sprintf("%d coins apiece", unit)
	}
	return fmt.Sprintf("up to %d of it, at %s, %s for the full lot", qty, apiece, coinsPhrase(price))
}

// carterLegHolderName names whose shelves a carter leg's goods are off: on a
// buy leg the holder he buys from; on a sell leg the holder of the buy leg
// that sourced the good (the last done buy of it), falling back to the plain
// phrase when none is on the route. Display names, for the prose and the
// keeper's ear.
func carterLegHolderName(snap *sim.Snapshot, tr *sim.TradeErrand, leg *sim.CarterLeg) string {
	source := leg.Keeper
	if !leg.Buy {
		source = ""
		for _, l := range tr.Legs {
			if l.Buy && l.Done && l.Good == leg.Good {
				source = l.Keeper
			}
		}
	}
	if a := snap.Actors[source]; a != nil && a.DisplayName != "" {
		return a.DisplayName
	}
	return "another keeper"
}

// boughtClause renders the settled buyer's purchase as he now holds it — "the nails
// are bought" over a pack of nine, "the nail is bought" over one (LLM-574). Falls back
// to the abstract singular label when the good is no longer in his pack at all (given
// away, eaten, or an unlabeled kind), which is the pre-LLM-574 wording.
func boughtClause(e *RoundsErrand, good string) string {
	if e.PackGoodNoun == "" {
		return "the " + good + " is bought"
	}
	if e.PackGoodPlural {
		return "the " + sanitizeInline(e.PackGoodNoun) + " are bought"
	}
	return "the " + sanitizeInline(e.PackGoodNoun) + " is bought"
}

// thenGoodAside says whom the rest of the trader's load is for and that it comes second;
// "" when he brought nothing.
func thenGoodAside(good, whom string) string {
	if good == "" {
		return ""
	}
	return " The " + sanitizeInline(good) + " in your pack are for " + whom + " as well, once that is bought."
}

// otherShopsAside is the one-line reminder that the other shops are for news, not trade —
// the legible half of the talk-only confinement (LLM-455).
func otherShopsAside(shop string) string {
	return "The other shops you may look in on to show your face and pass what news you carry, but your trading is done with " + shop + " alone."
}

// roundsDistPhrase renders a shop's bearing as a diegetic phrase — "just to the west",
// "a short way to the north", "off to the east" — or "right here" when the traveler
// stands on it.
func roundsDistPhrase(steps int, dir string) string {
	if dir == "" {
		return "right here"
	}
	switch {
	case steps <= 8:
		return "just to the " + dir
	case steps <= 20:
		return "a short way to the " + dir
	default:
		return "off to the " + dir
	}
}

// roundsBedPressureMins is the minutes-to-dusk boundary where the rounds surface starts
// pressing toward a bed: roundsNightfallLine's see-about-a-bed tier and the settled
// wind-down's supper-and-bed lead (LLM-508) both key on it, so the two lines in the same
// section can never contradict each other about whether it's bedtime.
const roundsBedPressureMins = 60

// roundsNightfallLine is the escalating pressure toward seeking a bed, keyed on minutes
// to dusk. Its wording lets the model decide when to break off trading. trading is false
// for a settled merchant or a passer-through — the plenty-of-daylight tier then points at
// the social circuit rather than contradicting the "your business is done" / "no trade to
// press" lead in the same section (LLM-507); the lower tiers are trade-neutral already.
func roundsNightfallLine(minsToDusk int, trading bool) string {
	switch {
	case minsToDusk <= 0:
		return "The light has all but gone — best see about a bed for the night before long.\n"
	case minsToDusk <= roundsBedPressureMins:
		return "The light is going fast now; you'll want to see about a bed before it's dark.\n"
	case minsToDusk <= 180:
		return "The afternoon is wearing on and the light is starting to lengthen.\n"
	case trading:
		return "There's plenty of daylight left for your trade.\n"
	default:
		return "There's still plenty of light left for you to visit the other businesses in the village.\n"
	}
}

// TravelerSeekBedView is the content-gated "## A bed for the night" section: the
// evening booking cue for a homeless traveler co-present with an innkeeper. It names
// the innkeeper (for the pay_with_item seller arg, which resolves by display name)
// and the inn. nil skips the section.
type TravelerSeekBedView struct {
	// KeeperName is the innkeeper's display name — used verbatim as the
	// pay_with_item seller argument (findHuddlePeerByDisplayName resolves it) and in
	// the prose, mirroring how the co-present buy cue names its seller.
	KeeperName string
	// InnLabel is the inn's display name for the prose ("Hannah's Inn").
	InnLabel string
	// Means is what he has to pay for a room with (LLM-1598, markMeans).
	Means payMeans
}

// buildTravelerSeekBed returns the seek-a-bed view when the subject is a homeless
// traveler or a guest from another village (no home, no active room grant), it is the civil evening, and the keeper
// of a lodging structure is co-present in its huddle — the moment a booking is both
// wanted and actionable (pay_with_item needs a co-present seller). nil otherwise.
// Pure over the snapshot.
func buildTravelerSeekBed(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, members []HuddleMember) *TravelerSeekBedView {
	if snap == nil || actorSnap == nil || !actorSnap.FromElsewhere() {
		return nil
	}
	if !actorSnapIsLodgingSeeker(actorSnap, snap.PublishedAt) {
		return nil // has a home or already holds a room — not seeking a bed
	}
	if !visitorCivilEvening(snap, actorSnap) {
		return nil // still daytime — the rounds cue owns the day
	}
	for _, m := range members {
		ks := snap.Actors[m.ID]
		if ks == nil || ks.BusinessownerState == nil || ks.WorkStructureID == "" {
			continue
		}
		if !structureSnapIsLodging(snap, ks.WorkStructureID) {
			continue
		}
		inn := "the inn"
		if st := snap.Structures[ks.WorkStructureID]; st != nil {
			inn = sim.InnLabel(st)
		}
		return &TravelerSeekBedView{KeeperName: m.DisplayName, InnLabel: inn}
	}
	return nil
}

// renderTravelerSeekBed writes the "## A bed for the night" booking cue: it names the
// innkeeper and inn and spells out the pay_with_item call for a nights_stay, with the
// barter-first payment (a ware from the pack) named ahead of coins (LLM-353). The
// keeper's side is already cued to accept (renderPayOffers). Content-gated.
func renderTravelerSeekBed(b *strings.Builder, v *TravelerSeekBedView) {
	if v == nil {
		return
	}
	keeper := sanitizeInline(v.KeeperName)
	inn := sanitizeInline(v.InnLabel)
	b.WriteString("## A bed for the night\n")
	ware, payment := "a ware, or a few coins", "a ware you carry in pay_items, coins in amount, or both"
	switch v.Means {
	case payWithGoods:
		ware, payment = "a ware", "a ware you carry in pay_items"
	case payWithNothing:
		fmt.Fprintf(b, "The light is going and the day's trade is behind you. You have no bed of your own in this town. %s lets rooms here at %s, but you have neither coin nor ware left to pay for one.\n\n", keeper, inn)
		return
	}
	fmt.Fprintf(b, "The light is going and the day's trade is behind you. You have no bed of your own in this town, but %s lets rooms here at %s. Offer them something from your pack for a night's lodging — %s. Call pay_with_item with seller \"%s\", item \"nights_stay\", qty 1, consume_now false, and your payment: %s, with your words in say. They will take your offer or name their price.\n\n",
		keeper, inn, ware, keeper, payment)
}

// buildVisitorEveningLeisure is the arm of the evening-leisure cue for a transient
// traveler (LLM-373) and a guest from another village (LLM-1547), dispatched from
// buildEveningLeisure. A homeless traveler has no
// night-place of its own, so the resident sim.SubjectNightPlace / sim.InEveningLeisure gates
// exclude it — but of an evening it should be drawn to the tavern like anyone, for
// company and to seek its bed. This returns the same EveningLeisureView the resident
// path does, with the tavern as the venue and NO home destination (HomeID ""), so
// renderEveningLeisure takes its no-home branch. Scoped to a traveler still seeking a
// bed — once booked it is a lodger and the standard lodger cues take over. Pure over
// the snapshot.
func buildVisitorEveningLeisure(snap *sim.Snapshot, a *sim.ActorSnapshot) *EveningLeisureView {
	if !visitorCivilEvening(snap, a) {
		return nil
	}
	if !actorSnapIsLodgingSeeker(a, snap.PublishedAt) {
		return nil // booked a room already — the lodger evening path covers it
	}
	venueID, venueLabel, ok := nearestTaggedVenue(snap, a, sim.VisitorTagTavern)
	if !ok {
		return nil // no tavern placed — nothing to steer to
	}
	// Settled tier is gated on being inside the SELECTED venue, not just any leisure
	// venue — with two taverns, sim.InsideLeisureVenue would mislabel the traveler as
	// settled at the nearest one while standing in the other (the LLM-345 precision).
	if a.InsideStructureID == venueID {
		if sim.LeavingLeisureVenue(a) {
			return nil // already walking out — don't argue at its back
		}
		return &EveningLeisureView{SettledIn: true, VenueLabel: venueLabel}
	}
	if a.MoveDestKind == sim.MoveDestinationStructureEnter && a.MoveDestStructureID == venueID {
		return nil // already walking in — the invitation was acted on
	}
	if a.Guest != nil && structureSnapIsLodging(snap, a.InsideStructureID) {
		return nil // at the inn already, and "## A bed for the night" speaks of the beds there
	}
	return &EveningLeisureView{VenueID: venueID, VenueLabel: venueLabel, Guest: a.Guest != nil}
}

// visitorCivilEvening reports whether now is in the village's civil evening
// [dusk, lodger bedtime) — the window in which a traveler is drawn to the tavern and
// seeks its bed. Requires a usable dawn/dusk clock; false otherwise (the cues degrade
// to silence rather than firing on a bad clock). Mirrors the lodger night-window
// posture in lodging.go.
func visitorCivilEvening(snap *sim.Snapshot, a *sim.ActorSnapshot) bool {
	if snap == nil || a == nil || snap.LocalMinuteOfDay == nil || !snap.DawnDuskMinuteOK {
		return false
	}
	return minuteInWindow(snap.DuskMinute, snap.LodgingBedtimeMinute, *snap.LocalMinuteOfDay)
}

// structureSnapIsLodging reports whether a structure is the village inn (its backing
// VillageObject carries the "lodging" tag) over the published snapshot — the
// snapshot-side twin of sim.structureIsLodging.
func structureSnapIsLodging(snap *sim.Snapshot, sid sim.StructureID) bool {
	if snap == nil {
		return false
	}
	vobj := snap.VillageObjects[sim.VillageObjectID(sid)]
	return vobj != nil && vobj.HasTag("lodging")
}

// structureSnapIsBusiness reports whether a structure is a place of business (its
// backing VillageObject carries sim.TagBusiness) over the published snapshot — the
// snapshot-side twin of sim.structureIsBusiness, and the same predicate move_to's
// destination hint and the seek-work directory resolve a business by.
func structureSnapIsBusiness(snap *sim.Snapshot, sid sim.StructureID) bool {
	if snap == nil {
		return false
	}
	vobj := snap.VillageObjects[sim.VillageObjectID(sid)]
	return vobj != nil && vobj.HasTag(sim.TagBusiness)
}

// ErrandVisitView is the keeper-facing "## A trader's come to deal" cue (LLM-455, generalizing
// the LLM-410 factor-visit cue): when a merchant visitor whose errand counterparty is THIS
// keeper's shop is co-present, tell the keeper who he is and what the deal is. For a SELLER (a
// factor) the keeper is the one who must act — buy the imported bale with pay_with_item; for a
// BUYER the keeper simply sells as usual (his ordinary seller cues carry the tools), so this is
// a light "a buyer's come for your <good>" heads-up. nil unless the subject is the merchant's
// counterparty keeper with him co-present.
type ErrandVisitView struct {
	// Means is what the keeper has to buy from the trader's pack with (LLM-1598, markMeans).
	Means payMeans
	// TraderName is the visitor's display name — the pay_with_item seller arg when the keeper
	// buys a seller's bale, and named in the prose.
	TraderName string
	// Origin colors the prose ("out of Boston"); "" drops the clause.
	Origin string
	// Sell is true when the visitor is a seller (a factor bringing imports to sell the keeper);
	// false when he is a buyer coming to buy GoodLabel.
	Sell bool
	// Peddler is true for a shortage peddler (LLM-656): a seller who has brought
	// ONE good the keeper's own work has been short of. GoodLabel / GoodKind name
	// it and ForLabel names what the keeper makes with it, so the cue reads as the
	// answer to a lack the keeper's other cues have been silent on.
	Peddler  bool
	GoodKind string
	ForLabel string
	// GoodLabel is the display noun of the good a BUYER wants, or the good a PEDDLER
	// brings (unused for a factor).
	GoodLabel string
	// Carter (sim/carter.go): a carter on a SELL leg to this keeper — Peddler-shaped,
	// with SourceLabel naming whose shelves the goods came off. CarterBuying is the
	// carter on a BUY leg from this keeper: the engine settles it, so the cue only
	// says what is happening; LotQty is the lot, and on a buy leg LotUnit and
	// LotPrice are what he pays for it (the figures settleCarterBuyLeg uses).
	Carter       bool
	CarterBuying bool
	SourceLabel  string
	LotQty       int
	LotUnit      int
	LotPrice     int
	// SoldOut is true for a factor who holds nothing he brought: the cue then
	// speaks only of the surplus he still buys (LLM-1485). Pack stays empty, so
	// goods he had off a villager are not laid out as city goods.
	SoldOut bool
	// Pack lists a SELLER's actual pack goods (his live inventory), each with the
	// keeper's own worth reference where one resolves (LLM-647). Sorted by noun for
	// deterministic render. Empty for a buyer errand or a sold-out factor.
	Pack []PackGood
	// PackKinds is the item kinds Pack lists — what the keeper can buy off him
	// here. The wright's rounds read it (LLM-717): a peddler is outside the
	// shared resident-seller finder, but he is the buy when one stands here.
	PackKinds map[sim.ItemKind]bool
}

// Offers reports whether the trader's listed pack holds kind.
func (v *ErrandVisitView) Offers(kind sim.ItemKind) bool {
	return v != nil && v.PackKinds[kind]
}

// PackGood is one good in a selling visitor's pack as the counterparty keeper
// prices it (LLM-647): the count-aware noun, the quantity carried, what one unit
// is worth to THIS keeper, and which rung of the realized-first ladder said so
// (his own recent sales, else his purchases, else the catalog seed). Render
// words each figure by its Source — a purchase-derived figure is what he has
// been paying, never presented as what the good fetches (a past overpayment must
// not read back as a retail realization). Source worthNone means the good
// doesn't price for him: the listing still names it, but no figure is attached —
// silence, never a guessed number.
//
// FromKeeper is how many of the Qty came off THIS keeper's own shelf earlier in
// the visit (LLM-875, VisitorState.ReceivedFrom), capped at Qty. 0 for goods he
// brought with him.
type PackGood struct {
	Noun       string
	Qty        int
	Worth      int
	Source     worthSource
	FromKeeper int
}

// errandIsWith reports whether visitor is a merchant whose errand is with this
// keeper: at the keeper's own work structure and, when the errand names a keeper
// (a peddler's or a carter's, LLM-656), with that keeper by id and not the
// shop-mate. A factor's errand names nobody, so his is the shop's businessowner,
// never a hired hand at it.
func errandIsWith(visitor *sim.ActorSnapshot, keeperID sim.ActorID, keeper *sim.ActorSnapshot) bool {
	if visitor == nil || visitor.VisitorState == nil || visitor.VisitorState.Trade == nil {
		return false
	}
	if keeper == nil || keeper.VisitorState != nil || keeper.WorkStructureID == "" {
		return false // the counterparty is a resident at his own post, never a visitor
	}
	t := visitor.VisitorState.Trade
	if t.Counterparty != keeper.WorkStructureID {
		return false
	}
	if t.Keeper != "" {
		return t.Keeper == keeperID
	}
	return keeper.BusinessownerState != nil
}

// holdsGoodsHeBrought reports whether a visiting seller still carries anything he
// came with. His pack alone does not say so: the factor's deal goes both ways, and
// a man who sold his whole bale may hold the wheat he took in payment and the
// bread he bought for the road. ReceivedFrom counts what villagers handed him
// (LLM-875), so what is left over is his own. A service (a booked room) is not
// a good he could sell.
func holdsGoodsHeBrought(snap *sim.Snapshot, seller *sim.ActorSnapshot) bool {
	if snap == nil || seller == nil {
		return false
	}
	for kind, qty := range seller.Goods.Kinds() {
		if def := snap.ItemKinds[kind]; def != nil && def.HasCapability("service") {
			continue
		}
		if seller.VisitorState != nil {
			for _, row := range seller.VisitorState.ReceivedFrom {
				qty -= row[kind]
			}
		}
		if qty > 0 {
			return true
		}
	}
	return false
}

// traderWithLeftover names the merchant standing here whose settled errand with
// this keeper left some of its good, kind, in his pack, and how much (LLM-1485).
// The trader's-come cue stops at the settle, which can leave a quarter of the
// shipment unsold, so a wright who runs short of it again would otherwise read
// that nobody in the village has any. "" when no one does.
func traderWithLeftover(snap *sim.Snapshot, keeperID sim.ActorID, keeper *sim.ActorSnapshot, members []HuddleMember, kind sim.ItemKind) (string, int) {
	if snap == nil {
		return "", 0
	}
	for _, m := range members {
		vs := snap.Actors[m.ID]
		if !errandIsWith(vs, keeperID, keeper) {
			continue
		}
		t := vs.VisitorState.Trade
		// Not a carter: his settle means the route is over, and the errand
		// fields still name the last leg.
		if !t.Settled || t.Carter || t.Direction != sim.TradeDirectionSell || t.Good != kind {
			continue
		}
		if held := vs.Goods.Count(kind); held > 0 {
			return m.DisplayName, held
		}
	}
	return "", 0
}

// buildErrandVisit returns the keeper-facing cue when the subject is a resident keeper and a
// merchant visitor whose errand Counterparty is the subject's OWN work structure is co-present
// (LLM-455). nil for anyone else, or when no such visitor is present. Pure over the snapshot.
//
// For a SELLER the view also carries the pack listing with the keeper's own worth
// per good (LLM-647): the keeper is about to compose a pay_with_item payment
// against the visitor's asks, and with no reference in the scene an above-market
// ask has nothing arguing against it — live, Josiah overpaid visiting merchants
// by ~617 coins in two weeks while every resident leg priced fine, because his
// asks are anchored (LLM-646) and his payments were not.
//
// The cue ends with the deal (LLM-1485). A peddler's, and a carter's on a sell
// leg, renders only while bringsGoodsTo holds, the same rule that clears the
// contact brake: without it a keeper who had bought the whole pack was told to
// buy from him for the rest of his stay. A factor deals both ways, so a factor
// with nothing left to sell keeps the half that is still true: he buys surplus,
// for as long as he has coin of his own to spend. While he has stock the purse
// does not matter, because he also pays for surplus in goods.
func buildErrandVisit(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, members []HuddleMember) *ErrandVisitView {
	if snap == nil || actorSnap == nil {
		return nil
	}
	// A sold-out factor is shown only when nobody here has goods for her.
	var soldOutFactor *ErrandVisitView
	for _, m := range members {
		vs := snap.Actors[m.ID]
		if !errandIsWith(vs, actorID, actorSnap) {
			continue
		}
		t := vs.VisitorState.Trade
		if t.Direction == sim.TradeDirectionSell && t.Keeper != "" && !t.CarterBuying() && !bringsGoodsTo(vs, actorID) {
			continue // sold to her already, or the errand is done
		}
		view := &ErrandVisitView{
			TraderName: m.DisplayName,
			Origin:     vs.VisitorState.Origin,
			Sell:       t.Direction == sim.TradeDirectionSell,
			Peddler:    t.Peddler,
		}
		// A carter (sim/carter.go) deals leg by leg. With his route done there is
		// no deal here; on a buy leg the engine settles it and the keeper only
		// hears what is happening; on a sell leg the cue is the peddler's, with
		// the goods' provenance, and the pack listing is the lot alone — the rest
		// of his pack is for other keepers.
		if t.Carter {
			leg := t.CarterLeg()
			if leg == nil {
				continue
			}
			view.GoodKind = string(t.Good)
			view.GoodLabel = bulkGoodLabel(snap.ItemKinds[t.Good], view.GoodKind)
			view.LotQty = leg.Qty
			if leg.Buy {
				view.CarterBuying = true
				view.LotUnit = leg.Unit
				view.LotPrice = leg.Price()
				return view
			}
			view.Carter = true
			view.SourceLabel = carterLegHolderName(snap, t, leg)
			view.ForLabel = keeperProductsUsing(snap, actorSnap, t.Good)
			lot := &sim.ActorSnapshot{Goods: sim.GoodsOf(map[sim.ItemKind]int{t.Good: vs.Goods.Count(t.Good)}), VisitorState: vs.VisitorState}
			view.Pack = buildPackGoods(snap, actorID, lot)
			view.PackKinds = packKinds(lot)
			return view
		}
		if !view.Sell || view.Peddler {
			view.GoodKind = string(t.Good)
			view.GoodLabel = string(t.Good)
			if def := snap.ItemKinds[t.Good]; def != nil {
				view.GoodLabel = def.Singular()
				if view.Peddler {
					view.GoodLabel = bulkGoodLabel(def, view.GoodKind) // "meat", the pack line carries the count
				}
			}
		}
		if !view.Sell {
			return view
		}
		if view.Peddler {
			view.ForLabel = keeperProductsUsing(snap, actorSnap, t.Good)
			// No recipe of his takes it — a service consumable, the wright's
			// whetstone (LLM-657) — so the cue speaks of the goods themselves in
			// the plural: "whetstones", not "whetstone".
			if def := snap.ItemKinds[t.Good]; view.ForLabel == "" && def != nil && def.DisplayLabelPlural != "" {
				view.GoodLabel = def.DisplayLabelPlural
			}
		}
		if !view.Peddler && !holdsGoodsHeBrought(snap, vs) {
			if vs.SpendableCoins(sim.CoinForGoods) <= 0 {
				continue // nothing to sell and no coin to buy with: no deal left
			}
			view.SoldOut = true
			if soldOutFactor == nil {
				soldOutFactor = view
			}
			continue
		}
		view.Pack = buildPackGoods(snap, actorID, vs)
		view.PackKinds = packKinds(vs)
		return view
	}
	return soldOutFactor
}

// packKinds is the set of kinds buildPackGoods lists for seller: every held
// kind with qty > 0.
func packKinds(seller *sim.ActorSnapshot) map[sim.ItemKind]bool {
	if seller == nil {
		return nil
	}
	var out map[sim.ItemKind]bool
	for kind, qty := range seller.Goods.Kinds() {
		if qty <= 0 {
			continue
		}
		if out == nil {
			out = map[sim.ItemKind]bool{}
		}
		out[kind] = true
	}
	return out
}

// keeperProductsUsing names the goods the keeper makes that take `input` — "stew",
// or "stew and porridge" — read off his produce entries' recipes (LLM-656). The
// peddler's cue uses it to say what the good is FOR, since the keeper's own
// trade cue has been dropping that good for days and the link is what makes the
// purchase legible. "" when no recipe of his takes it (render then falls back
// to a generic clause). Sorted by label so the render is deterministic.
func keeperProductsUsing(snap *sim.Snapshot, keeper *sim.ActorSnapshot, input sim.ItemKind) string {
	if snap == nil || keeper == nil || keeper.RestockPolicy == nil {
		return ""
	}
	var labels []string
	for _, e := range keeper.RestockPolicy.ProduceEntries() {
		recipe := snap.Recipes[e.Item]
		if recipe == nil {
			continue
		}
		for _, in := range recipe.Inputs {
			if in.Item != input || in.Qty <= 0 {
				continue
			}
			labels = append(labels, bulkGoodLabel(snap.ItemKinds[e.Item], string(e.Item)))
			break
		}
	}
	if len(labels) == 0 {
		return ""
	}
	sort.Strings(labels)
	return strings.Join(labels, " and ")
}

// bulkGoodLabel names a good in bulk — "meat", "stew" — the lowercased catalog
// label, falling back to the kind key. The count nouns ("cut of meat", "bowl of
// stew") are for counted things; the peddler's cues speak of the good itself.
func bulkGoodLabel(def *sim.ItemKindDef, kind string) string {
	if def != nil && def.DisplayLabel != "" {
		return strings.ToLower(def.DisplayLabel)
	}
	return kind
}

// buildPackGoods lists a selling visitor's live inventory as the keeper prices it
// (LLM-647). Worth per unit is offerItemUnitWorth — the same realized-first
// resolution the LLM-598 offer verdict uses, priced for the KEEPER (his own sales
// first, so an import he retails is anchored at what it fetches from his counter,
// which is the honest ceiling on what buying more of it is worth to him). A good
// that resolves no price keeps Worth 0 and renders without a figure. Sorted by
// noun (then kind) so the render is deterministic. FromKeeper reads the keeper's
// own row of the seller's ReceivedFrom (LLM-875).
func buildPackGoods(snap *sim.Snapshot, keeperID sim.ActorID, seller *sim.ActorSnapshot) []PackGood {
	if seller == nil || seller.Goods.Len() == 0 {
		return nil
	}
	var fromKeeper map[sim.ItemKind]int
	if seller.VisitorState != nil {
		fromKeeper = seller.VisitorState.ReceivedFrom[keeperID]
	}
	type entry struct {
		kind sim.ItemKind
		g    PackGood
	}
	entries := make([]entry, 0, seller.Goods.Len())
	for kind, qty := range seller.Goods.Kinds() {
		if qty <= 0 {
			continue
		}
		noun := string(kind)
		if def := snap.ItemKinds[kind]; def != nil {
			noun = def.CountNoun(qty)
		}
		worth, source := offerItemUnitWorthSource(snap, keeperID, kind)
		from := fromKeeper[kind]
		if from > qty {
			from = qty
		}
		if from < 0 {
			from = 0
		}
		entries = append(entries, entry{kind: kind, g: PackGood{
			Noun:       noun,
			Qty:        qty,
			Worth:      worth,
			Source:     source,
			FromKeeper: from,
		}})
	}
	if len(entries) == 0 {
		return nil
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].g.Noun != entries[j].g.Noun {
			return entries[i].g.Noun < entries[j].g.Noun
		}
		return entries[i].kind < entries[j].kind
	})
	out := make([]PackGood, len(entries))
	for i, e := range entries {
		out[i] = e.g
	}
	return out
}

// renderErrandVisit writes the "## A trader's come to deal" cue for the counterparty keeper
// (LLM-455). For a seller it frames the imported bale and names pay_with_item for the leg the
// keeper drives (buying it); for a buyer it is a light heads-up that his ordinary sale is what's
// wanted. Content-gated.
func renderErrandVisit(b *strings.Builder, v *ErrandVisitView) {
	if v == nil {
		return
	}
	name := sanitizeInline(v.TraderName)
	origin := ""
	if v.Origin != "" {
		origin = " out of " + sanitizeInline(v.Origin)
	}
	b.WriteString("## A trader's come to deal\n")
	if v.CarterBuying {
		fmt.Fprintf(b, "%s, a carter%s, has come for the %s you've no trade for — %s. He counts out the coin himself and takes it off your hands; that lot needs nothing from you but the time of day.\n\n",
			name, origin, sanitizeInline(v.GoodLabel), carterBuyTerms(v.LotQty, v.LotUnit, v.LotPrice))
		return
	}
	if v.Carter {
		good := sanitizeInline(v.GoodLabel)
		if v.ForLabel != "" {
			fmt.Fprintf(b, "%s, a carter%s, has come to you with %s off %s's shelves — the makings of your %s, which the village has gone without.", name, origin, good, sanitizeInline(v.SourceLabel), sanitizeInline(v.ForLabel))
		} else {
			fmt.Fprintf(b, "%s, a carter%s, has come to you with %s off %s's shelves, which your shelves are short of.", name, origin, good, sanitizeInline(v.SourceLabel))
		}
		renderPackGoods(b, v.Pack)
		fmt.Fprintf(b, " Buy what you need with pay_with_item (seller \"%s\", item \"%s\", the quantity, consume_now false, coins in amount or goods you carry in pay_items, your words in say).\n\n", name, sanitizeInline(v.GoodKind))
		return
	}
	if v.Peddler {
		// LLM-656: the peddler is the answer to a lack the keeper's own cues have
		// been silent on, so the cue says what the good is for and hands the keeper
		// the buy in one breath. Goods in payment are named because the short keeper
		// is typically the coin-poor one.
		good := sanitizeInline(v.GoodLabel)
		if v.ForLabel != "" {
			fmt.Fprintf(b, "%s, a peddler%s, has come to you with %s — the makings of your %s, which the village has gone without.", name, origin, good, sanitizeInline(v.ForLabel))
		} else {
			fmt.Fprintf(b, "%s, a peddler%s, has come to you with %s, which your work has gone without.", name, origin, good)
		}
		renderPackGoods(b, v.Pack)
		fmt.Fprintf(b, " Buy what you need with pay_with_item (seller \"%s\", item \"%s\", the quantity, consume_now false, coins in amount or goods you carry in pay_items, your words in say).\n\n", name, sanitizeInline(v.GoodKind))
		return
	}
	if v.SoldOut {
		fmt.Fprintf(b, "%s, a factor%s, is here to deal with you. The city goods he brought are all sold, but he'll still buy the surplus stacking up in your store to carry off. Sell him what you can spare as you would any customer, and name your price if he asks.\n\n", name, origin)
		return
	}
	if v.Sell {
		fmt.Fprintf(b, "%s, a factor%s, is here to deal with you. He's brought city goods to sell, and he'll buy the surplus stacking up in your store to carry off.", name, origin)
		renderPackGoods(b, v.Pack)
		if v.Means == payWithNothing {
			b.WriteString(" You have nothing to buy from his pack with, but let him buy your surplus.\n\n")
			return
		}
		fmt.Fprintf(b, " Buy what the village needs from his pack with pay_with_item (seller \"%s\", the item, the quantity, consume_now false, %s, your words in say), and let him buy your surplus in turn.\n\n", name, v.Means.arg())
		return
	}
	good := sanitizeInline(v.GoodLabel)
	fmt.Fprintf(b, "%s, a trader%s, has come to buy your %s to carry off and sell elsewhere. Sell him what you can spare as you would any customer, and name your price if he asks.\n\n", name, origin, good)
}

// renderPackGoods writes the pack listing with the keeper's worth references
// (LLM-647): what the visitor actually carries, and — for each good that prices —
// a figure worded by its provenance, so the keeper weighs the visitor's asks
// against his own numbers instead of taking them on faith. Provenance matters
// (code_review): a sale-derived figure IS what the good fetches from his counter;
// a purchase-derived figure is only what he has been paying — for an import that
// may be a past overpayment, so it renders as exactly that claim and no more; a
// catalog figure is the going rate. Goods that don't price are named without a
// figure. A good that came off the keeper's own shelf earlier in the visit says
// so first, inside the same parenthesis (LLM-875, packProvenanceNote): the
// buy-back temptation sits on this line, so this is where the history goes.
// When at least one good priced, closes with the weigh-it counsel; an
// all-unpriced pack gets the bare listing and no counsel — no figures to weigh
// against. Writes nothing for an empty pack (buildErrandVisit does not show a
// seller's cue for one). Nouns come from the catalog via the view; sanitized here.
func renderPackGoods(b *strings.Builder, pack []PackGood) {
	if len(pack) == 0 {
		return
	}
	b.WriteString(" In his pack: ")
	priced := false
	for i, g := range pack {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%d %s", g.Qty, sanitizeInline(g.Noun))
		var notes []string
		if from := packProvenanceNote(g); from != "" {
			notes = append(notes, from)
		}
		if g.Worth > 0 {
			switch g.Source {
			case worthFromSales:
				priced = true
				notes = append(notes, fmt.Sprintf("fetches about %d each from your counter", g.Worth))
			case worthFromPurchases:
				priced = true
				notes = append(notes, fmt.Sprintf("you've been paying about %d each", g.Worth))
			case worthFromCatalog:
				priced = true
				notes = append(notes, fmt.Sprintf("the customary price is about %d", g.Worth))
			}
		}
		if len(notes) > 0 {
			fmt.Fprintf(b, " (%s)", strings.Join(notes, "; "))
		}
	}
	b.WriteString(".")
	if priced {
		// "what you know of their prices", not "what they are worth" — a
		// purchase-derived figure may be a past overpayment and a catalog seed is
		// custom, not observation; neither supports an intrinsic-worth claim
		// (code_review, round 2).
		b.WriteString(" Weigh his asking prices against what you know of their prices — counter a dear ask or let it go rather than overpay; a bale bought above what it sells on for is coin lost.")
	}
}

// packProvenanceNote says how much of a pack good came off the keeper's own
// shelf earlier in the visit (LLM-875) — "the same five he had off you
// earlier", or "two of them he had off you earlier" when the trader holds more
// than came from him. "" for goods the trader brought with him. "had off you",
// not "bought" or "took in payment": a coin sale, a barter leg and a gift all
// land here, and the clause has to be true of each. "earlier", not "this
// afternoon": the cue can still render at dusk.
func packProvenanceNote(g PackGood) string {
	if g.FromKeeper <= 0 {
		return ""
	}
	if g.FromKeeper >= g.Qty {
		return fmt.Sprintf("the same %s he had off you earlier", packCountWord(g.Qty))
	}
	return fmt.Sprintf("%s of them he had off you earlier", packCountWord(g.FromKeeper))
}

// packCountWord is countWord with "one" for a single unit.
func packCountWord(n int) string {
	if n == 1 {
		return "one"
	}
	return countWord(n)
}

// structureSnapIsTavernOrInn reports whether a structure is a tavern or an inn (a "tavern" or
// "lodging" tagged VillageObject) over the snapshot — the visitor's self-provisioning venues (a
// meal, a bed, journeycake), where his commerce tools stay reachable (LLM-455).
func structureSnapIsTavernOrInn(snap *sim.Snapshot, sid sim.StructureID) bool {
	if snap == nil {
		return false
	}
	vobj := snap.VillageObjects[sim.VillageObjectID(sid)]
	return vobj != nil && (vobj.HasTag(sim.VisitorTagTavern) || vobj.HasTag("lodging"))
}

// visitorCommerceStripped reports whether a visitor's commerce tools should be withheld this
// tick (LLM-455) — the talk-only-rounds gate. A visitor's trade is confined to sanctioned
// places: his errand counterparty (his one real trade) and any tavern/inn (self-provisioning —
// a meal, a bed, journeycake). Anywhere else is talk-only, so the pay / offer / quote tools are
// stripped unless he is co-present with a sanctioned keeper. False for a non-visitor (the gate is
// visitor-only). Pure over the snapshot.
func visitorCommerceStripped(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot, members []HuddleMember) bool {
	if snap == nil || actorSnap == nil || actorSnap.VisitorState == nil {
		return false
	}
	var counterparty sim.StructureID
	var keeperID sim.ActorID
	if t := actorSnap.VisitorState.Trade; t != nil && !t.CarterBuying() {
		// A carter's buy leg is settled by the engine (sim/carter.go), so at the
		// holder's he has no trade of his own to make — talk-only there, like
		// anywhere off his errand.
		counterparty, keeperID = t.Counterparty, t.Keeper
	}
	for _, m := range members {
		ks := snap.Actors[m.ID]
		if ks == nil || ks.WorkStructureID == "" {
			continue
		}
		// The errand keeper is the one the errand names when it names one (a
		// peddler's, LLM-656/657 — he may keep his post as its owner without a
		// businessowner attribute), else the shop's businessowner.
		isKeeper := ks.BusinessownerState != nil
		if keeperID != "" {
			isKeeper = m.ID == keeperID
		}
		if counterparty != "" && ks.WorkStructureID == counterparty && isKeeper {
			return false // at his errand keeper — his one real trade is allowed
		}
		if ks.BusinessownerState != nil && structureSnapIsTavernOrInn(snap, ks.WorkStructureID) {
			return false // at a tavern/inn keeper — self-provisioning allowed
		}
	}
	return true
}
