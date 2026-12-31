package sim

import (
	"iter"
	"maps"
	"math"
	"slices"
	"time"
)

// goods.go — LLM-1681. What somebody has with him, and the only functions that read or
// change it. The same type is a pack and the shelf of a shop.
//
// Units of one kind are counted and not told apart, but for this:
//
//	in use   at most one tool or garment of a kind, with the wear that is left on it
//	spares   worn ones that are not in use, each with its own wear
//	fresh    all the others
//
// Which unit goes is decided here, and depends on why it goes:
//
//	Take      worn spares, then fresh ones, the one in use last: a worn coat that is given
//	          away and given back is the same coat
//	TakeNew   fresh ones first, and what leaves is new: goods made to order
//	MoveTo    fresh ones first, and each keeps its wear: to the shelf and back
//	Spend     fresh ones first, and they are gone: used up
//
// The seller is known for all units of a kind together, or not at all: bought_from.go.
//
// The full table, with what each place in the engine does, is in the codebase note
// shared/notes/codebase/salem-engine-v2/goods.

// Goods is a count for each kind, with what differs between units beside it. The zero value
// is an empty pack. No other file may name its fields (TestGoods_OneDoor): LLM-1682 puts
// something else here. Reading takes a copy of the struct, which is five map headers.
type Goods struct {
	// packCount is how many of each kind. A kind with none has no entry.
	packCount map[ItemKind]int
	// packTool is the uses left on the tool in use (LLM-330), packGarment the worked minutes
	// left on the garment in use (LLM-422). A kind is one or the other, never both. No entry
	// means that none is taken up, or that it is like new.
	packTool    map[ItemKind]int
	packGarment map[ItemKind]int
	// packSpares is the wear left on each worn unit that is not in use (LLM-1192).
	packSpares map[ItemKind][]int
	// packBought is who all units of a kind were bought of (LLM-1462).
	packBought map[ItemKind]Purchase
}

// Lot is some units of one kind on their way: out of one pack and not yet in another, or with
// somebody who is away.
type Lot struct {
	Kind   ItemKind
	Qty    int
	Worn   []int    // the wear left on each worn one among them; the rest is fresh
	Bought Purchase // who they were bought of; zero when not known
}

// StoredGood is all that a pack knows of one kind. It is a row of the database, and one good
// on a shelf.
type StoredGood struct {
	Qty         int      `json:"qty"`
	ToolLeft    int      `json:"tool_left,omitempty"`    // uses left on the tool in use
	GarmentLeft int      `json:"garment_left,omitempty"` // minutes left on the garment in use
	Spares      []int    `json:"spares,omitempty"`       // wear left on each worn one that is not in use
	Bought      Purchase `json:"bought,omitzero"`
}

// --- Reading ---

// Count is how many of kind there are.
func (g Goods) Count(kind ItemKind) int { return g.packCount[kind] }

// Len is how many kinds there are.
func (g Goods) Len() int { return len(g.packCount) }

// Total is how many units there are of all kinds together.
func (g Goods) Total() int {
	n := 0
	for _, qty := range g.packCount {
		n += qty
	}
	return n
}

// Kinds goes through the kinds with their counts, ordered by name. It is an iterator: write
// `for kind, qty := range g.Kinds()`. The pack may be changed on the way, but the counts are
// read as the loop comes to them, and a kind that is gone by then is left out.
func (g Goods) Kinds() iter.Seq2[ItemKind, int] {
	return func(yield func(ItemKind, int) bool) {
		var room [32]ItemKind // more than most people carry, so that no loop needs memory for it
		kinds := room[:0]
		for kind := range g.packCount {
			kinds = append(kinds, kind)
		}
		slices.Sort(kinds)
		for _, kind := range kinds {
			if qty, held := g.packCount[kind]; held && !yield(kind, qty) {
				return
			}
		}
	}
}

// Counts is a copy of the counts, never nil: for what goes over the wire, and for whoever
// reckons on with them.
func (g Goods) Counts() Counts {
	out := make(Counts, len(g.packCount))
	maps.Copy(out, g.packCount)
	return out
}

// Counts is how many of each kind, reckoned by somebody: what a pack would have after two more
// batches. It is not a pack, and nothing in it is anybody's.
type Counts map[ItemKind]int

// Count is how many of kind there are.
func (c Counts) Count(kind ItemKind) int { return c[kind] }

// Stock is what can say how many of a kind there are: a pack, or Counts.
type Stock interface{ Count(kind ItemKind) int }

// Worn is the wear left on the unit of kind in use, 0 when there is none or it is like new,
// and on each worn spare.
func (g Goods) Worn(kind ItemKind) (inUse int, spares []int) {
	return g.inUse(kind), slices.Clone(g.packSpares[kind])
}

func (g Goods) inUse(kind ItemKind) int { return g.packTool[kind] + g.packGarment[kind] }

// BoughtOf is who the units of kind were bought of, when that is known of all of them.
func (g Goods) BoughtOf(kind ItemKind) (Purchase, bool) {
	p, known := g.packBought[kind]
	return p, known
}

// Row is all that is known of kind.
func (g Goods) Row(kind ItemKind) StoredGood {
	return StoredGood{Qty: g.packCount[kind], ToolLeft: g.packTool[kind], GarmentLeft: g.packGarment[kind],
		Spares: slices.Clone(g.packSpares[kind]), Bought: g.packBought[kind]}
}

// Rows is all of it by kind, to be written as JSON or compared. It is never nil.
func (g Goods) Rows() map[ItemKind]StoredGood {
	rows := make(map[ItemKind]StoredGood, len(g.packCount))
	for kind := range g.packCount {
		rows[kind] = g.Row(kind)
	}
	return rows
}

// Clone is a copy that shares nothing with g.
func (g Goods) Clone() Goods {
	return Goods{packCount: maps.Clone(g.packCount), packTool: maps.Clone(g.packTool), packGarment: maps.Clone(g.packGarment),
		packSpares: cloneWornSpares(g.packSpares), packBought: maps.Clone(g.packBought)}
}

// With is g with the counts of more on top, for a question about all that somebody owns. The
// wear and the sellers are those of g. The caller only reads it: with nothing in more it is g.
func (g Goods) With(more Goods) Goods {
	if more.Len() == 0 {
		return g
	}
	all := g.Clone()
	if all.packCount == nil {
		all.packCount = make(map[ItemKind]int, len(more.packCount))
	}
	for kind, n := range more.packCount {
		all.packCount[kind] += n
	}
	return all
}

// --- Coming in ---

// Add puts in n fresh units that nobody sold: made, picked or found.
func (g *Goods) Add(kind ItemKind, n int) { g.Put(Lot{Kind: kind, Qty: n}) }

// Put puts in goods that came from somebody else and that he did not buy himself: a gift, a
// wage, a payment. A worn one arrives as a spare, and the one in use stays in use.
//
// Every arrival goes through here, and it forgets who the good was bought of, because units
// are not told apart. PutBought and PutBack set that again.
func (g *Goods) Put(lot Lot) {
	if lot.Qty <= 0 {
		return
	}
	if g.packCount == nil {
		g.packCount = make(map[ItemKind]int)
	}
	g.packCount[lot.Kind] += lot.Qty
	delete(g.packBought, lot.Kind)
	if worn := lot.Worn[:min(len(lot.Worn), lot.Qty)]; len(worn) > 0 {
		if g.packSpares == nil {
			g.packSpares = make(map[ItemKind][]int)
		}
		g.packSpares[lot.Kind] = append(g.packSpares[lot.Kind], worn...)
	}
}

// PutBought is Put for goods that he bought himself of seller at the time at. With no seller
// or a zero time it is Put.
func (g *Goods) PutBought(lot Lot, seller string, at time.Time) {
	if at.IsZero() {
		seller = ""
	}
	lot.Bought = Purchase{Seller: seller, At: at}
	g.PutBack(lot)
}

// PutBack is Put for goods that come with a record of who they were bought of: a purchase, or
// his own goods that come back to him from a journey or the shelf. The record holds only if it
// is true of every unit he then has.
func (g *Goods) PutBack(lot Lot) {
	// Read before Put, which forgets the entry.
	before, known := g.packBought[lot.Kind]
	hadNone := g.packCount[lot.Kind] <= 0
	g.Put(lot)
	bought := lot.Bought
	if lot.Qty <= 0 || bought.Seller == "" {
		return
	}
	if !hadNone && (!known || before.Seller != bought.Seller) {
		return // some of what he holds came from elsewhere
	}
	if !hadNone && !before.At.Equal(bought.At) {
		bought.At = time.Time{}
	}
	if g.packBought == nil {
		g.packBought = make(map[ItemKind]Purchase)
	}
	g.packBought[lot.Kind] = bought
}

// --- Going out ---
//
// Each of these gives all or nothing: with fewer units than asked for, or for a number that is
// not above 0, it changes nothing and says false.

// has reports whether n units of kind can go.
func (g Goods) has(kind ItemKind, n int) bool { return n > 0 && g.packCount[kind] >= n }

// Take takes out n units, for somebody else or for a journey. Worn spares go first and the one
// in use last.
func (g *Goods) Take(kind ItemKind, n int) (Lot, bool) {
	if !g.has(kind, n) {
		return Lot{}, false
	}
	lot := Lot{Kind: kind, Qty: n, Bought: g.packBought[kind]}
	if spares := g.packSpares[kind]; len(spares) > 0 {
		stay := max(len(spares)-n, 0)
		lot.Worn = slices.Clone(spares[stay:])
		g.keepSpares(kind, stay)
	}
	if n == g.packCount[kind] {
		if left := g.inUse(kind); left > 0 {
			lot.Worn = append(lot.Worn, left)
		}
	}
	g.lower(kind, n)
	return lot, true
}

// TakeNew is Take for goods made to order, which always arrive new. The fresh ones go first.
// If a worn one has to go too, its maker has made it as new: the order counts any unit he
// holds, so to refuse it here would leave him stuck.
func (g *Goods) TakeNew(kind ItemKind, n int) (Lot, bool) {
	if !g.has(kind, n) {
		return Lot{}, false
	}
	lot := Lot{Kind: kind, Qty: n, Bought: g.packBought[kind]}
	if fresh := min(g.fresh(kind), n); fresh < n {
		g.lower(kind, fresh)
		g.Take(kind, n-fresh)
	} else {
		g.lower(kind, n)
	}
	return lot, true
}

// Spend uses up n units: eaten, burned, worked into something. The fresh ones go first, and
// the one in use last.
func (g *Goods) Spend(kind ItemKind, n int) bool {
	if !g.has(kind, n) {
		return false
	}
	g.cutSpares(kind, n)
	g.lower(kind, n)
	return true
}

// MoveTo moves n units between a pack and a shelf of the same person. Fresh ones go first, and
// each keeps its wear and its seller. The one in use goes only with the last, and is then the
// one in use there, or a spare when there is one already.
func (g *Goods) MoveTo(to *Goods, kind ItemKind, n int) bool {
	if !g.has(kind, n) {
		return false
	}
	if g == to {
		return true
	}
	tool, garment := g.packTool[kind], g.packGarment[kind]
	lot := Lot{Kind: kind, Qty: n, Bought: g.packBought[kind], Worn: g.cutSpares(kind, n)}
	inUseGoes := n == g.packCount[kind] && tool+garment > 0
	free := to.inUse(kind) == 0
	if inUseGoes && !free {
		lot.Worn = append(lot.Worn, tool+garment)
	}
	g.lower(kind, n)
	to.PutBack(lot)
	if inUseGoes && free {
		to.packTool = setWear(to.packTool, kind, tool)
		to.packGarment = setWear(to.packGarment, kind, garment)
	}
	return true
}

// Set makes it n units: more are fresh and nobody's sale, fewer go as Take takes them. For an
// operator's hand, and for tests.
func (g *Goods) Set(kind ItemKind, n int) {
	switch more := n - g.packCount[kind]; {
	case n <= 0:
		g.forget(kind)
	case more > 0:
		g.Add(kind, more)
	case more < 0:
		g.Take(kind, -more)
	}
}

// fresh is how many units are neither in use with wear on them nor worn spares.
func (g Goods) fresh(kind ItemKind) int {
	n := g.packCount[kind] - len(g.packSpares[kind])
	if g.inUse(kind) > 0 {
		n--
	}
	return max(n, 0)
}

// cutSpares takes out as many worn spares as have to go when n units go and the fresh ones go
// first, and returns their wear. The count is not changed yet.
func (g *Goods) cutSpares(kind ItemKind, n int) []int {
	spares := g.packSpares[kind]
	stay := g.packCount[kind] - n
	if g.inUse(kind) > 0 {
		stay--
	}
	if stay = max(stay, 0); len(spares) <= stay {
		return nil
	}
	worn := slices.Clone(spares[stay:])
	g.keepSpares(kind, stay)
	return worn
}

// keepSpares leaves the first n worn spares. The list is cut in place, so a later arrival
// writes over what is behind it: whoever keeps that part has a copy.
func (g *Goods) keepSpares(kind ItemKind, n int) {
	if n == 0 {
		delete(g.packSpares, kind)
		return
	}
	g.packSpares[kind] = g.packSpares[kind][:n]
}

// lower takes n off the count, and with the last unit all that was known of the kind, so that
// the next one starts fresh (LLM-1190).
func (g *Goods) lower(kind ItemKind, n int) {
	if n == 0 {
		return
	}
	if g.packCount[kind] -= n; g.packCount[kind] <= 0 {
		g.forget(kind)
	}
}

func (g *Goods) forget(kind ItemKind) {
	delete(g.packCount, kind)
	delete(g.packTool, kind)
	delete(g.packGarment, kind)
	delete(g.packSpares, kind)
	delete(g.packBought, kind)
}

// --- Wear ---

// UseTool wears the tool in use by uses. With none in use the next unit is taken up. A tool
// that has no use left is gone, and the next one is taken up at the next use. durability is
// what a new one has, and must be above 0; more than that left on a tool is cut to it. The
// caller has checked that there are at least uses units. It returns the uses left on the tool in
// use, 0 when none is, and how many were used up.
func (g *Goods) UseTool(kind ItemKind, durability, uses int) (left, spent int) {
	left = g.packTool[kind]
	if left < 0 || left > durability {
		left = durability
	}
	for range uses {
		if left <= 0 {
			left = g.takeUp(kind, g.packCount[kind]-spent, durability)
		}
		if left--; left == 0 {
			spent++
		}
	}
	g.lower(kind, spent)
	g.packTool = setWear(g.packTool, kind, left)
	return left, spent
}

// WearGarment wears the garment in use by minutes. With none in use the next unit is taken up.
// One that is worn through is gone, and the next one goes on at once and takes the rest of the
// minutes. With the last one the rest is lost: nobody can wear what he does not have. budget is
// what a new one has. It returns the minutes left on the one in use, 0 when it is like new or
// there is none, and how many were worn through.
func (g *Goods) WearGarment(kind ItemKind, budget, minutes int) (left, spent int) {
	held := g.packCount[kind]
	if held <= 0 || budget <= 0 || minutes <= 0 {
		return g.packGarment[kind], 0
	}
	left = g.packGarment[kind]
	if left <= 0 {
		left = g.takeUp(kind, held, budget)
	}
	left = min(left, budget) // a live retune down
	for minutes > 0 {
		if minutes < left {
			left -= minutes
			break
		}
		minutes -= left
		spent++
		if spent >= held {
			left = 0
			break
		}
		left = g.takeUp(kind, held-spent, budget)
	}
	g.lower(kind, spent)
	if left == budget {
		left = 0 // like new: no entry
	}
	g.packGarment = setWear(g.packGarment, kind, left)
	return left, spent
}

// takeUp puts the next unit of a tool or garment in use and returns the wear left on it. held
// is how many units there are and full the wear of a new one. A worn spare is taken up only
// when no fresh unit is left.
func (g *Goods) takeUp(kind ItemKind, held, full int) int {
	spares := g.packSpares[kind]
	if len(spares) == 0 || len(spares) < held {
		return full
	}
	last := len(spares) - 1
	left := min(spares[last], full)
	g.keepSpares(kind, last)
	return left
}

// Mend makes every garment of kind like new, the one in use and the spares.
func (g *Goods) Mend(kind ItemKind) {
	delete(g.packGarment, kind)
	delete(g.packSpares, kind)
}

// setWear writes the wear left on the unit in use, and makes the map when it is needed. 0 takes
// the entry out.
func setWear(wear map[ItemKind]int, kind ItemKind, left int) map[ItemKind]int {
	if left <= 0 {
		delete(wear, kind)
		return wear
	}
	if wear == nil {
		wear = make(map[ItemKind]int)
	}
	wear[kind] = left
	return wear
}

// cloneWornSpares copies the lists too: Take and Put write into them.
func cloneWornSpares(src map[ItemKind][]int) map[ItemKind][]int {
	if src == nil {
		return nil
	}
	cp := make(map[ItemKind][]int, len(src))
	for kind, spares := range src {
		cp[kind] = slices.Clone(spares)
	}
	return cp
}

// --- Loading, saving, and packs made by hand ---

// GoodsOf is a pack with these counts, all of them fresh and bought of nobody.
func GoodsOf(counts map[ItemKind]int) Goods {
	var g Goods
	for kind, n := range counts {
		if n != 0 {
			g.Restore(kind, StoredGood{Qty: n})
		}
	}
	return g
}

// WithToolWear is a copy of g with these uses left on the tools in use. It and the three below
// make a pack by hand, after GoodsOf. An entry takes the place of the one for the same kind.
func (g Goods) WithToolWear(left map[ItemKind]int) Goods {
	return withRows(g, left, func(row *StoredGood, n int) { row.ToolLeft = n })
}

// WithGarmentWear is a copy of g with these minutes left on the garments in use.
func (g Goods) WithGarmentWear(left map[ItemKind]int) Goods {
	return withRows(g, left, func(row *StoredGood, n int) { row.GarmentLeft = n })
}

// WithSpares is a copy of g with this wear left on each worn spare.
func (g Goods) WithSpares(worn map[ItemKind][]int) Goods {
	return withRows(g, worn, func(row *StoredGood, left []int) { row.Spares = left })
}

// WithBought is a copy of g with these sellers.
func (g Goods) WithBought(from map[ItemKind]Purchase) Goods {
	return withRows(g, from, func(row *StoredGood, p Purchase) { row.Bought = p })
}

func withRows[V any](g Goods, values map[ItemKind]V, set func(*StoredGood, V)) Goods {
	g = g.Clone()
	for kind, v := range values {
		row := g.Row(kind)
		set(&row, v)
		g.Restore(kind, row)
	}
	return g
}

// Restore puts a kind in as it was saved, in place of what is there. It checks nothing, so that
// a wrong row is seen by the check before the next save and not hidden here.
func (g *Goods) Restore(kind ItemKind, row StoredGood) {
	g.forget(kind)
	if row.Qty == 0 && row.ToolLeft == 0 && row.GarmentLeft == 0 && len(row.Spares) == 0 && row.Bought == (Purchase{}) {
		return
	}
	if g.packCount == nil {
		g.packCount = make(map[ItemKind]int)
	}
	g.packCount[kind] = row.Qty
	if row.ToolLeft != 0 {
		if g.packTool == nil {
			g.packTool = make(map[ItemKind]int)
		}
		g.packTool[kind] = row.ToolLeft
	}
	if row.GarmentLeft != 0 {
		if g.packGarment == nil {
			g.packGarment = make(map[ItemKind]int)
		}
		g.packGarment[kind] = row.GarmentLeft
	}
	if len(row.Spares) > 0 {
		if g.packSpares == nil {
			g.packSpares = make(map[ItemKind][]int)
		}
		g.packSpares[kind] = slices.Clone(row.Spares)
	}
	if row.Bought != (Purchase{}) {
		if g.packBought == nil {
			g.packBought = make(map[ItemKind]Purchase)
		}
		g.packBought[kind] = row.Bought
	}
}

// clampForSave cuts what the columns cannot hold, in the copy that a checkpoint saves, and
// calls record for each value that it changes. A count below 0 becomes 0, which the writer
// leaves out. A tool with no use left should be gone, so it is a fault: 1 is the nearest legal
// value, and no entry would make the tool new.
func (g *Goods) clampForSave(record func(column string, kind ItemKind, was, is int)) {
	for kind, qty := range g.Kinds() {
		if c := clampInt(qty, 0, math.MaxInt16); c != qty {
			record("quantity", kind, qty, c)
			g.packCount[kind] = c
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(g.packTool)) {
		if left := g.packTool[kind]; left < 1 || left > math.MaxInt32 {
			c := clampInt(left, 1, math.MaxInt32)
			record("uses_left", kind, left, c)
			g.packTool[kind] = c
		}
	}
}
