package sim

import (
	"cmp"
	"iter"
	"math"
	"slices"
	"time"
)

// goods.go — LLM-1681. What somebody has with him, and the only functions that read or
// change it. The same type is a pack and the shelf of a shop.
//
// It is a list of things. A thing is some units of one kind that nobody can tell apart: 60 nails
// are one thing, and a worn axe is one. Units of a kind differ in this:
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

// Goods is what a pack or a shelf holds. The zero value is empty. No other file may name its
// field (TestGoods_OneDoor).
//
// The list is never changed in place: each function that changes a pack gives it a new list. So
// a copy of the struct is a copy of the pack, and a snapshot costs nothing.
type Goods struct {
	// packThings is ordered by kind, and within a kind by arrival: the oldest first.
	packThings []thing
}

// thing is some units of one kind that nobody can tell apart.
type thing struct {
	kind ItemKind
	qty  int
	// left is the wear left on it, 0 when it is like new. A thing with wear is one unit.
	left  int
	inUse bool
	// garment says that left is worked minutes and not uses of a tool: they have a column each.
	garment bool
	bought  Purchase
}

func (t thing) fresh() bool { return !t.inUse && t.left == 0 }
func (t thing) spare() bool { return !t.inUse && t.left != 0 }

// alike reports whether nothing tells the units of t and o apart, so that they are one thing.
func (t thing) alike(o thing) bool {
	return t.fresh() && o.fresh() && t.kind == o.kind && t.bought.Seller == o.bought.Seller && t.bought.At.Equal(o.bought.At)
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

// --- The list ---

// run is the things of kind, to be read only.
func (g Goods) run(kind ItemKind) []thing {
	from, _ := slices.BinarySearchFunc(g.packThings, kind, func(t thing, kind ItemKind) int { return cmp.Compare(t.kind, kind) })
	to := from
	for to < len(g.packThings) && g.packThings[to].kind == kind {
		to++
	}
	return g.packThings[from:to]
}

// setRun makes a new list in which run stands for the things of kind. Things without a unit are
// left out, and things that are alike become one.
func (g *Goods) setRun(kind ItemKind, run []thing) {
	from, _ := slices.BinarySearchFunc(g.packThings, kind, func(t thing, kind ItemKind) int { return cmp.Compare(t.kind, kind) })
	to := from + len(g.run(kind))
	list := make([]thing, 0, len(g.packThings)-(to-from)+len(run))
	list = append(list, g.packThings[:from]...)
	for _, t := range run {
		if t.qty == 0 {
			continue
		}
		if i := slices.IndexFunc(list[from:], t.alike); i >= 0 {
			list[from+i].qty += t.qty
		} else {
			list = append(list, t)
		}
	}
	g.packThings = append(list, g.packThings[to:]...)
}

// arrive puts things of one kind behind those that are there. The seller is known for all units
// of a kind together, or not at all (bought_from.go).
func (g *Goods) arrive(kind ItemKind, things []thing) {
	run := slices.Concat(g.run(kind), things)
	seller, at := run[0].bought.Seller, run[0].bought.At
	for _, t := range run {
		if t.bought.Seller != seller {
			seller = ""
		}
		if !t.bought.At.Equal(at) {
			at = time.Time{}
		}
	}
	if seller == "" {
		at = time.Time{}
	}
	for i := range run {
		run[i].bought = Purchase{Seller: seller, At: at}
	}
	g.setRun(kind, run)
}

// remove takes n units of kind off the list and returns them: the worn spares first or the fresh
// ones first, and the one in use last. Of the spares the last one goes first, and of the fresh
// ones the oldest. There must be n units.
func (g *Goods) remove(kind ItemKind, n int, sparesFirst bool) []thing {
	stay := slices.Clone(g.run(kind))
	var fresh, spares, inUse []thing
	part := func(i int) thing {
		t := stay[i]
		t.qty = min(t.qty, n)
		stay[i].qty -= t.qty
		n -= t.qty
		return t
	}
	takeSpares := func() {
		for i := len(stay) - 1; i >= 0 && n > 0; i-- {
			if stay[i].spare() {
				spares = append(spares, part(i))
			}
		}
		slices.Reverse(spares) // in the order in which they came
	}
	if sparesFirst {
		takeSpares()
	}
	for i := 0; i < len(stay) && n > 0; i++ {
		if stay[i].fresh() {
			fresh = append(fresh, part(i))
		}
	}
	if !sparesFirst {
		takeSpares()
	}
	for i := 0; i < len(stay) && n > 0; i++ {
		if stay[i].inUse {
			inUse = append(inUse, part(i))
		}
	}
	g.setRun(kind, stay)
	return slices.Concat(fresh, spares, inUse)
}

// --- Reading ---

// Count is how many of kind there are.
func (g Goods) Count(kind ItemKind) int { return units(g.run(kind)) }

func units(things []thing) int {
	n := 0
	for i := range things {
		n += things[i].qty
	}
	return n
}

// Len is how many kinds there are.
func (g Goods) Len() int {
	n := 0
	for range g.Kinds() {
		n++
	}
	return n
}

// Total is how many units there are of all kinds together.
func (g Goods) Total() int { return units(g.packThings) }

// Kinds goes through the kinds with their counts, ordered by name. It is an iterator: write
// `for kind, qty := range g.Kinds()`. The loop sees the pack as it is when the loop begins, also
// when the pack is changed on the way.
func (g Goods) Kinds() iter.Seq2[ItemKind, int] {
	return func(yield func(ItemKind, int) bool) {
		for i := 0; i < len(g.packThings); {
			kind, qty := g.packThings[i].kind, 0
			for ; i < len(g.packThings) && g.packThings[i].kind == kind; i++ {
				qty += g.packThings[i].qty
			}
			if !yield(kind, qty) {
				return
			}
		}
	}
}

// Counts is a copy of the counts, never nil: for what goes over the wire, and for whoever
// reckons on with them.
func (g Goods) Counts() Counts {
	out := make(Counts, len(g.packThings))
	for i := range g.packThings {
		out[g.packThings[i].kind] += g.packThings[i].qty
	}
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
	for _, t := range g.run(kind) {
		switch {
		case t.inUse:
			inUse = t.left
		case t.spare():
			spares = append(spares, t.left)
		}
	}
	return inUse, spares
}

// BoughtOf is who the units of kind were bought of, when that is known of all of them.
func (g Goods) BoughtOf(kind ItemKind) (Purchase, bool) {
	run := g.run(kind)
	if len(run) == 0 || run[0].bought.Seller == "" {
		return Purchase{}, false
	}
	return run[0].bought, true
}

// Row is all that is known of kind.
func (g Goods) Row(kind ItemKind) StoredGood {
	row := StoredGood{Qty: g.Count(kind)}
	row.Bought, _ = g.BoughtOf(kind)
	_, row.Spares = g.Worn(kind)
	for _, t := range g.run(kind) {
		if t.inUse && t.garment {
			row.GarmentLeft = t.left
		} else if t.inUse {
			row.ToolLeft = t.left
		}
	}
	return row
}

// Rows is all of it by kind, to be written as JSON or compared. It is never nil.
func (g Goods) Rows() map[ItemKind]StoredGood {
	rows := make(map[ItemKind]StoredGood, len(g.packThings))
	for kind := range g.Kinds() {
		rows[kind] = g.Row(kind)
	}
	return rows
}

// Clone is a copy that no change of g reaches, and it costs nothing: see Goods.
func (g Goods) Clone() Goods { return g }

// With is g with the counts of more on top, for a question about all that somebody owns. The
// wear and the sellers are those of g. The caller only reads it.
func (g Goods) With(more Goods) Goods {
	for kind, n := range more.Kinds() {
		run := g.run(kind)
		extra := thing{kind: kind, qty: n}
		extra.bought, _ = g.BoughtOf(kind)
		g.setRun(kind, append(slices.Clone(run), extra)) // g is a copy: his pack stays as it is
	}
	return g
}

// --- Coming in ---

// Add puts in n fresh units that nobody sold: made, picked or found.
func (g *Goods) Add(kind ItemKind, n int) { g.Put(Lot{Kind: kind, Qty: n}) }

// Put puts in goods that came from somebody else and that he did not buy himself: a gift, a
// wage, a payment. A worn one arrives as a spare, and the one in use stays in use.
//
// It forgets who the good was bought of.
func (g *Goods) Put(lot Lot) {
	lot.Bought = Purchase{}
	g.PutBack(lot)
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
// is true of every unit he then has. Every arrival goes through here.
func (g *Goods) PutBack(lot Lot) {
	if lot.Qty <= 0 {
		return
	}
	worn := lot.Worn[:min(len(lot.Worn), lot.Qty)]
	things := make([]thing, 0, len(worn)+1)
	things = append(things, thing{kind: lot.Kind, qty: lot.Qty - len(worn), bought: lot.Bought})
	for _, left := range worn {
		things = append(things, thing{kind: lot.Kind, qty: 1, left: left, bought: lot.Bought})
	}
	g.arrive(lot.Kind, things)
}

// --- Going out ---
//
// Each of these gives all or nothing: with fewer units than asked for, or for a number that is
// not above 0, it changes nothing and says false.

// has reports whether n units of kind can go.
func (g Goods) has(kind ItemKind, n int) bool { return n > 0 && g.Count(kind) >= n }

// Take takes out n units, for somebody else or for a journey. Worn spares go first and the one
// in use last.
func (g *Goods) Take(kind ItemKind, n int) (Lot, bool) {
	if !g.has(kind, n) {
		return Lot{}, false
	}
	lot := Lot{Kind: kind, Qty: n}
	lot.Bought, _ = g.BoughtOf(kind)
	for _, t := range g.remove(kind, n, true) {
		if !t.fresh() {
			lot.Worn = append(lot.Worn, t.left)
		}
	}
	return lot, true
}

// TakeNew is Take for goods made to order, which always arrive new. The fresh ones go first.
// If a worn one has to go too, its maker has made it as new: the order counts any unit he
// holds, so to refuse it here would leave him stuck.
func (g *Goods) TakeNew(kind ItemKind, n int) (Lot, bool) {
	if !g.has(kind, n) {
		return Lot{}, false
	}
	lot := Lot{Kind: kind, Qty: n}
	lot.Bought, _ = g.BoughtOf(kind)
	g.remove(kind, n, false)
	return lot, true
}

// Spend uses up n units: eaten, burned, worked into something. The fresh ones go first, and
// the one in use last.
func (g *Goods) Spend(kind ItemKind, n int) bool {
	if !g.has(kind, n) {
		return false
	}
	g.remove(kind, n, false)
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
	inUse, _ := to.Worn(kind)
	things := g.remove(kind, n, false)
	for i := range things {
		if inUse != 0 {
			things[i].inUse = false
		}
	}
	to.arrive(kind, things)
	return true
}

// Set makes it n units: more are fresh and nobody's sale, fewer go as Take takes them. For an
// operator's hand, and for tests.
func (g *Goods) Set(kind ItemKind, n int) {
	switch more := n - g.Count(kind); {
	case n <= 0:
		g.setRun(kind, nil)
	case more > 0:
		g.Add(kind, more)
	case more < 0:
		g.Take(kind, -more)
	}
}

// --- Wear ---

// UseTool wears the tool in use by uses. With none in use the next unit is taken up. A tool
// that has no use left is gone, and the next one is taken up at the next use. durability is
// what a new one has, and must be above 0; more than that left on a tool is cut to it. The
// caller has checked that there are at least uses units. It returns the uses left on the tool in
// use, 0 when none is, and how many were used up.
func (g *Goods) UseTool(kind ItemKind, durability, uses int) (left, spent int) {
	run := slices.Clone(g.run(kind))
	i := slices.IndexFunc(run, func(t thing) bool { return t.inUse })
	if i >= 0 && (run[i].left < 0 || run[i].left > durability) {
		run[i].left = durability
	}
	for range uses {
		if i < 0 {
			if run, i = takeUp(run, durability, false); i < 0 {
				break // the caller let him use more than he has
			}
		}
		if run[i].left--; run[i].left == 0 {
			run[i].qty, i = 0, -1
			spent++
		}
	}
	if i >= 0 {
		left = run[i].left
	}
	g.setRun(kind, run)
	return left, spent
}

// WearGarment wears the garment in use by minutes. With none in use the next unit is taken up.
// One that is worn through is gone, and the next one goes on at once and takes the rest of the
// minutes. With the last one the rest is lost: nobody can wear what he does not have. budget is
// what a new one has. It returns the minutes left on the one in use, 0 when it is like new or
// there is none, and how many were worn through.
func (g *Goods) WearGarment(kind ItemKind, budget, minutes int) (left, spent int) {
	run := slices.Clone(g.run(kind))
	if units(run) <= 0 || budget <= 0 || minutes <= 0 {
		left, _ = g.Worn(kind)
		return left, 0
	}
	i := slices.IndexFunc(run, func(t thing) bool { return t.inUse })
	if i >= 0 && run[i].left < 0 { // it cannot be, and is no wear
		run[i].left, run[i].inUse, run[i].garment, i = 0, false, false, -1
	}
	if i < 0 {
		run, i = takeUp(run, budget, true)
	}
	run[i].left = min(run[i].left, budget) // a live retune down
	for minutes > 0 && i >= 0 {
		if minutes < run[i].left {
			run[i].left -= minutes
			break
		}
		minutes -= run[i].left
		run[i].qty = 0
		spent++
		run, i = takeUp(run, budget, true)
	}
	if i >= 0 {
		if left = run[i].left; left == budget {
			run[i].left, run[i].inUse, run[i].garment, left = 0, false, false, 0 // like new
		}
	}
	g.setRun(kind, run)
	return left, spent
}

// takeUp puts the next unit of a tool or garment in use, and returns the things and the place of
// that one among them, -1 when there is none. full is the wear of a new one. A worn spare is
// taken up only when no fresh unit is left.
func takeUp(run []thing, full int, garment bool) ([]thing, int) {
	for i := range run {
		if run[i].fresh() && run[i].qty > 0 {
			one := run[i]
			one.qty, one.left, one.inUse, one.garment = 1, full, true, garment
			run[i].qty--
			return append(run, one), len(run)
		}
	}
	for i := len(run) - 1; i >= 0; i-- {
		if run[i].spare() && run[i].qty > 0 {
			run[i].left, run[i].inUse, run[i].garment = min(run[i].left, full), true, garment
			return run, i
		}
	}
	return run, -1
}

// Mend makes every garment of kind like new, the one in use and the spares. A tool is not mended.
func (g *Goods) Mend(kind ItemKind) {
	run := slices.Clone(g.run(kind))
	for i := range run {
		run[i].left, run[i].inUse, run[i].garment = 0, false, false
	}
	g.setRun(kind, run)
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
	for kind, v := range values {
		row := g.Row(kind)
		set(&row, v)
		g.Restore(kind, row)
	}
	return g
}

// Restore puts a kind in as it was saved, in place of what is there. The count says how many
// there are: wear for more units than that is left out. A count below 0 and wear below 0 stay,
// so that the check before the next save sees them.
func (g *Goods) Restore(kind ItemKind, row StoredGood) {
	var worn []thing
	one := thing{kind: kind, qty: 1, bought: row.Bought}
	if row.ToolLeft != 0 || row.GarmentLeft != 0 {
		it := one
		it.inUse, it.garment, it.left = true, row.GarmentLeft != 0, row.ToolLeft
		if it.garment {
			it.left = row.GarmentLeft
		}
		worn = append(worn, it)
	}
	for _, left := range row.Spares {
		it := one
		it.left = left
		worn = append(worn, it)
	}
	worn = worn[:min(len(worn), max(row.Qty, 0))]
	g.setRun(kind, append(worn, thing{kind: kind, qty: row.Qty - len(worn), bought: row.Bought}))
}

// clampForSave cuts what the columns cannot hold, in the copy that a checkpoint saves, and
// calls record for each value that it changes. A count below 0 becomes 0, which the writer
// leaves out. A tool with no use left should be gone, so it is a fault: 1 is the nearest legal
// value, and no entry would make the tool new.
func (g *Goods) clampForSave(record func(column string, kind ItemKind, was, is int)) {
	for kind, qty := range g.Kinds() {
		if qty < 0 {
			record("quantity", kind, qty, 0)
			g.setRun(kind, nil)
		} else if qty > math.MaxInt16 {
			record("quantity", kind, qty, math.MaxInt16)
			g.remove(kind, qty-math.MaxInt16, false)
		}
	}
	for kind := range g.Kinds() {
		run := slices.Clone(g.run(kind))
		for i := range run {
			if !run[i].inUse || run[i].garment {
				continue
			}
			if left := clampInt(run[i].left, 1, math.MaxInt32); left != run[i].left {
				record("uses_left", kind, run[i].left, left)
				run[i].left = left
			}
		}
		g.setRun(kind, run)
	}
}
