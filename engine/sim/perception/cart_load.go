package perception

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cart_load.go — LLM-1578. What a buyer can carry off, and what the ox cart brings, as
// each side reads it. The rules are sim's (engine/sim/cart_load.go, sim.Loads), so no
// line here can say other than what the purchase will do.

// LoadLimitView is what a buyer can carry off of one good from the seller beside them.
type LoadLimitView struct {
	Armful int  // the most at once
	Left   int  // what is left of it with what they carry already
	Cart   bool // more than an armful comes by that seller's ox cart
	// ToHouse: it comes to the buyer's house and not to a business (sim.Loads.Place).
	ToHouse bool
	By      sim.Carrier
	// Always: every one of them is brought, and none is carried off (sim.AlwaysBrought).
	Always bool
}

// buildLoadLimit returns nil for a good without a limit, or with no seller here. A buyer in
// their own shop has one only for goods that the seller does not have with him (LLM-1686).
func buildLoadLimit(loads sim.Loads, buyer, seller sim.ActorID, kind sim.ItemKind) *LoadLimitView {
	if seller == "" {
		return nil
	}
	if sim.AlwaysBrought(kind) && loads.Reaches(buyer, seller, kind) {
		return &LoadLimitView{Cart: loads.OnOrder(buyer, kind) == 0, By: sim.CarrierOf(kind), Always: true}
	}
	left, limited := loads.ArmsLeftFor(buyer, seller, kind)
	if !limited {
		return nil
	}
	armful, _ := loads.Armful(kind)
	_, toHouse := loads.Place(buyer, kind)
	return &LoadLimitView{Armful: armful, Left: left, Cart: loads.Reaches(buyer, seller, kind) && loads.OnOrder(buyer, kind) == 0, ToHouse: toHouse, By: sim.CarrierOf(kind)}
}

// place is where the load comes, as the buyer reads it.
func (l *LoadLimitView) place() string {
	if l.ToHouse {
		return "house"
	}
	return "business"
}

// what is brought, as the buyer reads it.
func (l *LoadLimitView) what() string {
	if l.Always {
		return "it"
	}
	return "a load"
}

// byCart reports whether wanted units can be ordered as one load.
func (l *LoadLimitView) byCart(wanted int) bool { return l != nil && l.Cart && wanted > l.Armful }

// most is how many of wanted units the buyer can carry off now.
func (l *LoadLimitView) most(wanted int) int {
	if l == nil {
		return wanted
	}
	return min(wanted, l.Left)
}

// renderCoPresentBuyLoad writes the buy for somebody who wants more than they can carry,
// from a yard with an ox cart. The two ways are apart because their terms are: a number in
// between them can neither be carried nor ordered.
func renderCoPresentBuyLoad(b *strings.Builder, seller, itemLabel string, kind sim.ItemKind, l *LoadLimitView, wanted int) {
	s := sanitizeInline(seller)
	call := fmt.Sprintf("call pay_with_item with seller \"%s\", item \"%s\"", s, sanitizeInline(string(kind)))
	fmt.Fprintf(b, "%s is here with you and sells %s. Buy it now. ", s, sanitizeInline(itemLabel))
	load := fmt.Sprintf("a qty from %d to %d", l.Armful+1, wanted)
	if wanted == l.Armful+1 {
		load = fmt.Sprintf("a qty of %d", wanted)
	}
	fmt.Fprintf(b, "To have %s brought to your %s by the %s: %s, %s, and coins alone (amount), %d of them for the %s. ", l.what(), l.place(), l.By.Name, call, load, sim.CartLoadFee, l.By.Short)
	if l.Always {
		b.WriteString("Nobody carries a keg there, so you need not wait for it. ")
	} else if l.Left > 0 {
		fmt.Fprintf(b, "Or, to carry it off yourself: the same call with a qty up to %d, and coins (amount), goods you carry (pay_items), or both. ", l.Left)
	} else {
		b.WriteString("You carry all you can yourself already. ")
	}
	b.WriteString("Call it with consume_now false, and your handoff line in say. Do not speak first: speaking ends your turn, and the offer would never be made. They will accept or counter your offer.\n")
}

// renderCoPresentLoadToOrder is renderCoPresentBuyLoad for a yard that has none to spare and
// makes more to order. Both ways are coins alone then, as every order is.
func renderCoPresentLoadToOrder(b *strings.Builder, seller, itemLabel string, kind sim.ItemKind, l *LoadLimitView, wanted int) {
	s := sanitizeInline(seller)
	load := fmt.Sprintf("a qty from %d to %d", l.Armful+1, wanted)
	if wanted == l.Armful+1 {
		load = fmt.Sprintf("a qty of %d", wanted)
	}
	fmt.Fprintf(b, "%s is here with you and has no %s to spare just now, but makes more to order. ", s, sanitizeInline(itemLabel))
	fmt.Fprintf(b, "To have %s brought to your %s by the %s once it is made: call pay_with_item with seller \"%s\", item \"%s\", %s, and coins alone (amount), %d of them for the %s. ",
		l.what(), l.place(), l.By.Name, s, sanitizeInline(string(kind)), load, sim.CartLoadFee, l.By.Short)
	if l.Left > 0 {
		fmt.Fprintf(b, "Or order less, without the cart: the same call with a qty up to %d, and coins alone; they hand it over once it is made. ", l.Left)
	}
	b.WriteString("Call it with consume_now false, and your handoff line in say. Do not speak first: speaking ends your turn, and the offer would never be made. They will accept or counter your offer.\n")
}

// renderArmsFull writes the line for a buyer who carries all of the good that he can.
func renderArmsFull(b *strings.Builder, seller, itemLabel string) {
	fmt.Fprintf(b, "%s is here with you, but you carry all the %s you can already — put it down at your own place, use it or sell it before you get more.\n", sanitizeInline(seller), sanitizeInline(itemLabel))
}

// withLoad adds to a lot's line how it would get to the buyer: by the ox cart, or not at
// all just now.
func (a quoteTakeAbility) withLoad(id sim.QuoteID, disposition, take string) (string, string) {
	switch a.loads[id] {
	case sim.LoadCarried:
		return disposition, take
	case sim.LoadByCart:
		if a.loadsToHouse[id] {
			return disposition + ", which the " + a.carrier(id).Name + " brings to your house", take
		}
		return disposition + ", which the " + a.carrier(id).Name + " brings to your business", take
	default:
		return disposition, " But that is more than you can carry just now — let it pass."
	}
}

// carrier is what would bring this lot; only a lot of one good is brought (sim.Loads.JudgeLot).
func (a quoteTakeAbility) carrier(id sim.QuoteID) sim.Carrier {
	if by, ok := a.carriers[id]; ok {
		return by
	}
	return sim.CarrierOf("")
}

// goesOut is when a carrier sets out, for who waits for it.
func goesOut(by sim.Carrier) string {
	if by.Kind == sim.CartKindPack {
		return "by daylight"
	}
	return "at 4 in the afternoon"
}

// loadPlaceLabel names the place where a load is brought for this buyer (sim.Loads.Place).
func loadPlaceLabel(snap *sim.Snapshot, buyer sim.ActorID, kind sim.ItemKind) string {
	place, toHouse := sim.LoadsOfSnapshot(snap).BoundFor(&sim.Order{BuyerID: buyer, Item: kind})
	if label, ok := sim.ResolveStructureLabel(snap, place); ok && label != "" {
		return sim.WithDefiniteArticle(sanitizeInline(label))
	}
	if toHouse {
		return "the house"
	}
	return unnamedWorkplace
}

// buildQuoteLoads judges the standing lots of the people the subject is talking with.
func buildQuoteLoads(snap *sim.Snapshot, subject sim.ActorID, subjectSnap *sim.ActorSnapshot) map[sim.QuoteID]sim.LoadVerdict {
	if snap == nil || subjectSnap == nil || subjectSnap.CurrentHuddleID == "" {
		return nil
	}
	loads := sim.LoadsOfSnapshot(snap)
	var out map[sim.QuoteID]sim.LoadVerdict
	for id, q := range snap.Quotes {
		if q == nil || q.State != sim.SceneQuoteStateActive || q.SellerID == subject || q.TargetBuyer != "" && q.TargetBuyer != subject {
			continue
		}
		verdict := loads.JudgeLot(subject, q)
		if verdict == sim.LoadCarried {
			continue
		}
		if out == nil {
			out = map[sim.QuoteID]sim.LoadVerdict{}
		}
		out[id] = verdict
	}
	return out
}

// buildQuoteCarriers names what brings each lot that is brought.
func buildQuoteCarriers(snap *sim.Snapshot, verdicts map[sim.QuoteID]sim.LoadVerdict) map[sim.QuoteID]sim.Carrier {
	var out map[sim.QuoteID]sim.Carrier
	for id, verdict := range verdicts {
		if q := snap.Quotes[id]; verdict == sim.LoadByCart && len(q.Lines) == 1 {
			if out == nil {
				out = map[sim.QuoteID]sim.Carrier{}
			}
			out[id] = sim.CarrierOf(q.Lines[0].ItemKind)
		}
	}
	return out
}

// buildLoadsToHouse picks from the lots that the ox cart would bring those that it would bring to
// the subject's house. Such a lot is of one good (sim.Loads.JudgeLot).
func buildLoadsToHouse(snap *sim.Snapshot, subject sim.ActorID, verdicts map[sim.QuoteID]sim.LoadVerdict) map[sim.QuoteID]bool {
	var out map[sim.QuoteID]bool
	for id, verdict := range verdicts {
		if q := snap.Quotes[id]; verdict == sim.LoadByCart && len(q.Lines) == 1 {
			if _, toHouse := sim.LoadsOfSnapshot(snap).Place(subject, q.Lines[0].ItemKind); toHouse {
				if out == nil {
					out = map[sim.QuoteID]bool{}
				}
				out[id] = true
			}
		}
	}
	return out
}

// CartLoadsView is what the one who sells from the yard knows of the ox cart: what it is
// for, said while there is somebody to sell to, and the loads that wait for it.
type CartLoadsView struct {
	Explain []string // the goods with a limit that the ox cart brings, each as "5 firewood"
	Kegs    bool     // they sell kegs, which their packhorse brings (LLM-1713)
	Houses  bool     // houses have their firewood brought too (LLM-1581)
	Loads   []CartLoadView
}

// CartLoadView is one paid load that waits for the cart.
type CartLoadView struct {
	Goods string // "12 firewood"
	Buyer string
	To    string // the buyer's business or house, "the Inn"
	Short int    // how many of them are still to be made
	By    sim.Carrier
}

// buildCartLoads returns nil for everybody but the seller of a yard with an ox cart, or of
// loads that wait for one.
func buildCartLoads(snap *sim.Snapshot, subject sim.ActorID, subjectSnap *sim.ActorSnapshot, inCompany bool) *CartLoadsView {
	if snap == nil || subjectSnap == nil {
		return nil
	}
	loads := sim.LoadsOfSnapshot(snap)
	v := &CartLoadsView{Houses: snap.HomeWood.On}
	// A load that is paid for is listed also when he has no cart any more: it is still
	// owed, and its goods are set aside.
	if inCompany && subjectSnap.RestockPolicy != nil {
		for _, e := range subjectSnap.RestockPolicy.ProduceEntries() {
			if armful, limited := loads.Armful(e.Item); limited && loads.HasCarrier(subject, e.Item) {
				if sim.AlwaysBrought(e.Item) {
					v.Kegs = true
					continue
				}
				v.Explain = append(v.Explain, fmt.Sprintf("%d %s", armful, orderCountNoun(snap, e.Item, armful)))
			}
		}
	}
	var orders []*sim.Order
	for _, o := range snap.Orders {
		if o != nil && o.State == sim.OrderStateReady && o.CartFee > 0 && o.SellerID == subject {
			orders = append(orders, o)
		}
	}
	sort.Slice(orders, func(i, j int) bool { return orders[i].ID < orders[j].ID })
	for _, o := range orders {
		buyer := string(o.BuyerID)
		if a := snap.Actors[o.BuyerID]; a != nil && a.DisplayName != "" {
			buyer = a.DisplayName
		}
		v.Loads = append(v.Loads, CartLoadView{
			By:    sim.CarrierOf(o.Item),
			Goods: fmt.Sprintf("%d %s", o.Qty, orderCountNoun(snap, o.Item, o.Qty)), Buyer: buyer, To: loadPlaceLabel(snap, o.BuyerID, o.Item),
			Short: max(o.Qty-sim.StockFreeForOrder(snap.Orders, o, subjectSnap.Goods.Count(o.Item)), 0),
		})
	}
	if len(v.Explain) == 0 && !v.Kegs && len(v.Loads) == 0 {
		return nil
	}
	return v
}

func renderCartLoads(b *strings.Builder, v *CartLoadsView) {
	if v == nil {
		return
	}
	for _, by := range []sim.Carrier{sim.CarrierOf(""), sim.CarrierOf(sim.CiderKeg)} {
		pack := by.Kind == sim.CartKindPack
		mine := slices.DeleteFunc(slices.Clone(v.Loads), func(l CartLoadView) bool { return l.By != by })
		if len(mine) == 0 && (pack && !v.Kegs || !pack && len(v.Explain) == 0) {
			continue
		}
		fmt.Fprintf(b, "## The %s\n", by.Name)
		if pack && v.Kegs {
			fmt.Fprintf(b, "A business that buys a keg does not carry it off: your packhorse takes it there by daylight. %s of the price are for the packhorse, so ask that much more.\n", coinsPhrase(sim.CartLoadFee))
		}
		if !pack && len(v.Explain) > 0 {
			who := "A business that wants more has it"
			if v.Houses {
				who = "A business that wants more, or a house that lays in firewood for the winter, has it"
			}
			fmt.Fprintf(b, "Nobody carries off more than %s at a time. %s brought by your ox cart, which goes out at 4 in the afternoon: %s of the price are for the cart, so ask that much more.\n",
				strings.Join(v.Explain, " or "), who, coinsPhrase(sim.CartLoadFee))
		}
		for _, l := range mine {
			fmt.Fprintf(b, "- %s for %s, paid for: the %s takes it to %s, and then you have your coins for it", sanitizeInline(l.Goods), sanitizeInline(l.Buyer), by.Short, l.To)
			if l.Short > 0 {
				fmt.Fprintf(b, " — you have %d of it still to make", l.Short)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
}

// renderCartRound writes the round for the man who drives it. The engine sends him, so
// there is nothing for him to do about it; what he can do is talk to whoever is there.
func renderCartRound(b *strings.Builder, v *sim.CartRoundView) {
	if v == nil {
		return
	}
	name, load, home, beasts := "ox cart", "wood", "the cart", "the oxen"
	if v.Pack {
		name, load, home, beasts = "packhorse", "cider", "the horse", "the horse"
	}
	fmt.Fprintf(b, "## Your round with the %s\n", name)
	after := fmt.Sprintf("Then you bring %s home.", home)
	if len(v.Next) > 0 {
		places := make([]string, len(v.Next))
		for i, p := range v.Next {
			places[i] = sanitizeInline(p)
		}
		if v.ToCart {
			fmt.Fprintf(b, "It is time for the %s to go out, and you %s it. The %s on it is for %s. You are on your way to %s now.\n\n", name, map[bool]string{false: "drive", true: "lead"}[v.Pack], load, joinPhrases(places), home)
			return
		}
		after = fmt.Sprintf("The rest is for %s, and then you bring %s home.", joinPhrases(places), home)
	}
	switch {
	case v.ToCart:
		fmt.Fprintf(b, "You are on your way to the %s.\n\n", name)
		return
	case v.Brought != "":
		fmt.Fprintf(b, "You have just set down %s. %s ", sanitizeInline(v.Brought), after)
	default:
		fmt.Fprintf(b, "You are out with the %s, bringing %s that is paid for. %s ", name, load, after)
	}
	fmt.Fprintf(b, "You go on in a moment, and you do not leave %s meanwhile. If somebody is here, you have time for a word with them.\n\n", beasts)
}
