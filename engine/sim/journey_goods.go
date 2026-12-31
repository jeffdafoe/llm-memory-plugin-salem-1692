package sim

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// journey_goods.go — LLM-1546: what a person has with him on the road between two villages.
//
// The kinds of goods are ids of the village's own list. A good that belongs to a village has its
// names and what it is with it (journey_village_goods.go). The other text is the name of whoever
// sold him a good. Names mean other people in the other village: our John Ellis is
// "John Ellis" here and "John Ellis of Salem" there (guest.go). On the road each name is the
// full one, and whoever gets it takes his own village off.

// JourneyGoods is one kind of good on the road. It is one row for each kind, also when a pack has
// several things of it, so that a village with an older engine understands it.
type JourneyGoods struct {
	// Kind is the good's key, the same in every village. For one that belongs to a village it is
	// a short name that no village has in its catalog (roadKey), because an engine from before
	// LLM-1683 reads this field only: it does not take the good, and never takes it for its own.
	Kind ItemKind `json:"kind"`
	// Of says whose good it is and what it is. nil for a shared one.
	Of       *VillageGood `json:"of,omitempty"`
	Qty      int          `json:"qty"`
	Worn     []int        `json:"worn,omitempty"`
	Seller   string       `json:"seller,omitempty"`
	BoughtAt time.Time    `json:"bought_at,omitzero"`
}

// maxKindsCarried is how many kinds of goods one person can have on the road.
const maxKindsCarried = 60

// maxWornCarried is of how many of one kind the wear is told. All else in a message has a
// limit already, and one that is too big for the road could never bring him home.
const maxWornCarried = 1000

const tenYears = 10 * 365 * 24 * time.Hour

// carriedBy is all that a person has with him: in the away record of somebody who is on a
// journey or has left, else in his own row. a is not changed.
func carriedBy(a *Actor) (coins int, pack Goods) {
	if a.isAway(AwayTraveling) || a.isAway(AwayLeft) {
		return a.Away.Coins, a.Away.Pack
	}
	a = CloneActor(a) // packUp takes it out of his pack
	r := packUp(a, a.Coins, a.Goods.Counts(), time.Time{})
	return r.Coins, r.Pack
}

// maxGoodsNotTaken is how many kinds of goods that are not taken a player reads. One more is
// remembered, so that he can be told that there were more.
const maxGoodsNotTaken = 100

// goodsInWords is for the log. The kinds may be any text, and there may be many.
func goodsInWords(goods []ActorInventoryRow) (words []string) {
	for _, g := range goods[:min(len(goods), 10)] {
		words = append(words, fmt.Sprintf("%d of %.40q", g.Quantity, g.ItemKind))
	}
	return words
}

// staysAtHome reports whether a good never goes to another village: a tent, which would leave
// a camp there, and the pendant that the duck follows (LLM-1552).
func (w *World) staysAtHome(kind ItemKind) bool {
	def := w.ItemKinds[kind]
	return kind == DuckPendantKind || def != nil && slices.Contains(def.Capabilities, CapabilityShelter)
}

// goodsForTheRoad writes a pack for another village. names has the names that were looked up
// already in this command, because each one is a look at everybody.
func (w *World) goodsForTheRoad(pack Goods, names map[string]string) []JourneyGoods {
	out := make([]JourneyGoods, 0, pack.Len())
	for kind := range pack.Kinds() {
		g := pack.Row(kind)
		seller, known := names[g.Bought.Seller]
		if !known {
			seller = w.nameForTheRoad(g.Bought.Seller)
			names[g.Bought.Seller] = seller
		}
		line := JourneyGoods{Kind: kind, Qty: g.Qty, Worn: g.Spares[:min(len(g.Spares), maxWornCarried)], Seller: seller, BoughtAt: g.Bought.At}
		if line.Of = w.villageGood(w.ItemKinds[kind]); line.Of != nil {
			line.Kind = roadKey(line.Of.Village, line.Of.Key)
		}
		out = append(out, line)
	}
	return out
}

// goodsFromTheRoad reads a pack that another village sent. At most most of each kind are
// taken. over is what was not. strange are the goods of a village for which there is no entry in
// the catalog: they are cut like the others, and none of them is in over.
func (w *World) goodsFromTheRoad(goods []JourneyGoods, most int, now time.Time) (pack Goods, strange []JourneyGoods, over []ActorInventoryRow) {
	most = min(most, maxOfKind)
	seen := map[ItemKind]bool{}
	no := func(qty int, kind ItemKind) {
		if len(over) <= maxGoodsNotTaken { // the list can be very long
			over = append(over, ActorInventoryRow{ItemKind: string(kind), Quantity: qty})
		}
	}
	for _, g := range goods {
		kind, known := w.goodFromTheRoad(g)
		if !known { // seen needs one name for each good. The two sorts of names cannot be the same
			if village, key, ok := g.Of.identity(); ok {
				kind = roadKey(village, key)
			} else {
				kind = ""
			}
		}
		if pack.Len()+len(strange) >= maxKindsCarried || kind == "" || g.Qty <= 0 || seen[kind] || w.staysAtHome(kind) {
			no(g.Qty, cmp.Or(kind, g.Kind))
			continue
		}
		seen[kind] = true
		if g.Qty > most {
			no(g.Qty-most, kind)
			if g.Qty = most; most <= 0 {
				continue
			}
		}
		if !known {
			g.Kind, g.Worn = kind, nil
			strange = append(strange, g)
			continue
		}
		pack.PutBack(w.lotFromTheRoad(kind, g, now))
	}
	return pack, strange, over
}

// lotFromTheRoad is a line of a pack from the road as goods of this village. kind is what the good
// is called here.
func (w *World) lotFromTheRoad(kind ItemKind, g JourneyGoods, now time.Time) Lot {
	def := w.ItemKinds[kind]
	full := max(def.DurabilityUses, def.WearMinutes)
	worn := slices.DeleteFunc(slices.Clone(g.Worn), func(left int) bool { return left <= 0 || left > full })
	taken := Lot{Kind: kind, Qty: g.Qty, Bought: Purchase{Seller: w.nameFromTheRoad(g.Seller)}}
	if worn = worn[:min(len(worn), g.Qty)]; len(worn) > 0 {
		taken.Worn = worn
	}
	// A time from the year 0 can be read here, and not be written again.
	if ago := now.Sub(g.BoughtAt); taken.Bought.Seller != "" && ago >= 0 && ago < tenYears {
		taken.Bought.At = g.BoughtAt.UTC()
	}
	return taken
}

// nameForTheRoad is the full name of somebody, as every village can read it. Guests have
// theirs already, and the invented travelers have none.
func (w *World) nameForTheRoad(name string) string {
	if name != "" && !hasWordOf(name) && livesHereByName(w, name) {
		return guestName(name, VillageNameOr(w.Settings.VillageName))
	}
	return name
}

// nameFromTheRoad is the name here for a full name that another village sent, or "" when it
// is not one that it can know: it goes into prompts.
func (w *World) nameFromTheRoad(name string) string {
	bare, ours := strings.CutSuffix(name, ofVillage+VillageNameOr(w.Settings.VillageName))
	who, of, full := strings.Cut(bare, ofVillage)
	switch {
	case !playerNameSpelled(who) || utf8.RuneCountInString(who) > MaxGuestNameLen || hasWordOf(who):
		return ""
	case ours && !full:
		return bare
	case ours:
		return ""
	case full:
		if _, err := ParseVillageName(of); err != nil {
			return ""
		}
		return name
	case livesHereByName(w, name):
		return "" // our own John Ellis would have his village in the name
	}
	return name
}

// needsFromTheRoad are the needs that this village knows, each within its range.
func needsFromTheRoad(a *Actor, needs map[NeedKey]int) {
	fillMissingNeeds(a)
	for _, n := range Needs {
		if v, ok := needs[n.Key]; ok {
			a.Needs[n.Key] = min(max(v, 0), NeedMax)
		}
	}
}
