package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// journey_goods.go — LLM-1546: what a person has with him on the road between two villages.
//
// The kinds of goods are ids of the village's own list. The one text in it is the name of
// whoever sold him a good. Names mean other people in the other village: our John Ellis is
// "John Ellis" here and "John Ellis of Salem" there (guest.go). On the road each name is the
// full one, and whoever gets it takes his own village off.

// JourneyGoods is AwayGoods on the road.
type JourneyGoods struct {
	Kind     ItemKind  `json:"kind"`
	Qty      int       `json:"qty"`
	Worn     []int     `json:"worn,omitempty"`
	Seller   string    `json:"seller,omitempty"`
	BoughtAt time.Time `json:"bought_at,omitzero"`
}

// maxKindsCarried is how many kinds of goods one person can have on the road.
const maxKindsCarried = 60

// maxWornCarried is of how many of one kind the wear is told. All else in a message has a
// limit already, and one that is too big for the road could never bring him home.
const maxWornCarried = 1000

const tenYears = 10 * 365 * 24 * time.Hour

// carriedBy is all that a person has with him: in the away record of somebody who is on a
// journey or has left, else in his own row. a is not changed.
func carriedBy(a *Actor) (coins int, pack []AwayGoods) {
	if a.isAway(AwayTraveling) || a.isAway(AwayLeft) {
		return a.Away.Coins, a.Away.Pack
	}
	a = CloneActor(a) // packUp takes it out of his pack
	r := packUp(a, a.Coins, cloneInventory(a), time.Time{})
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

func cloneInventory(a *Actor) map[ItemKind]int {
	out := make(map[ItemKind]int, len(a.Inventory))
	for kind, qty := range a.Inventory {
		if qty > 0 {
			out[kind] = qty
		}
	}
	return out
}

// goodsForTheRoad writes a pack for another village. names has the names that were looked up
// already in this command, because each one is a look at everybody.
func (w *World) goodsForTheRoad(pack []AwayGoods, names map[string]string) []JourneyGoods {
	out := make([]JourneyGoods, 0, len(pack))
	for _, g := range pack {
		seller, known := names[g.Bought.Seller]
		if !known {
			seller = w.nameForTheRoad(g.Bought.Seller)
			names[g.Bought.Seller] = seller
		}
		out = append(out, JourneyGoods{Kind: g.Kind, Qty: g.Qty, Worn: g.Worn[:min(len(g.Worn), maxWornCarried)], Seller: seller, BoughtAt: g.Bought.At})
	}
	return out
}

// goodsFromTheRoad reads a pack that another village sent. At most most of each kind are
// taken. over is what was not.
func (w *World) goodsFromTheRoad(goods []JourneyGoods, most int, now time.Time) (pack []AwayGoods, over []ActorInventoryRow) {
	most = min(most, math.MaxInt16) // the column holds no more
	seen := map[ItemKind]bool{}
	no := func(qty int, kind ItemKind) {
		if len(over) <= maxGoodsNotTaken { // the list can be very long
			over = append(over, ActorInventoryRow{ItemKind: string(kind), Quantity: qty})
		}
	}
	for _, g := range goods {
		def := w.ItemKinds[g.Kind]
		if len(pack) >= maxKindsCarried || def == nil || g.Qty <= 0 || seen[g.Kind] || w.staysAtHome(g.Kind) {
			no(g.Qty, g.Kind)
			continue
		}
		seen[g.Kind] = true
		if g.Qty > most {
			no(g.Qty-most, g.Kind)
			if g.Qty = most; most <= 0 {
				continue
			}
		}
		full := max(def.DurabilityUses, def.WearMinutes)
		worn := slices.DeleteFunc(slices.Clone(g.Worn), func(left int) bool { return left <= 0 || left > full })
		taken := AwayGoods{Kind: g.Kind, Qty: g.Qty, Bought: Purchase{Seller: w.nameFromTheRoad(g.Seller)}}
		if worn = worn[:min(len(worn), g.Qty)]; len(worn) > 0 {
			taken.Worn = worn
		}
		// A time from the year 0 can be read here, and not be written again.
		if ago := now.Sub(g.BoughtAt); taken.Bought.Seller != "" && ago >= 0 && ago < tenYears {
			taken.Bought.At = g.BoughtAt.UTC()
		}
		pack = append(pack, taken)
	}
	return pack, over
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
