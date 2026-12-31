package sim

import (
	"cmp"
	"iter"
	"math"
	"slices"
	"time"
)

// goods.go — LLM-1681, LLM-1682. What somebody has with him, and the only functions that
// read or change it. The same type is a pack, the shelf of a shop, and what somebody has with
// him in another village.
//
// It is a list of things. A thing is some units of one kind that nobody can tell apart: 60 nails
// are one thing, and a worn axe is one. Units of a kind differ in this, and in their seller:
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
// Each thing knows who it was bought of. The prompts name a seller when all units of the kind
// are his: bought_from.go.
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
	packThings []Thing
}

// ThingID is the number of a thing. It says which row of the table `thing` it is now, and
// nobody may keep it: a thing has a new number wherever it arrives, and two things that become
// one have the number of the older. 0 is a thing that no save has seen (numberThings).
type ThingID int64

// Thing is some units of one kind that nobody can tell apart.
type Thing struct {
	ID   ThingID
	Kind ItemKind
	Qty  int
	// Left is the wear left on it, in uses of a tool or worked minutes of a garment, and 0 when
	// it is like new. A thing with wear is one unit.
	Left   int
	InUse  bool
	Bought Purchase // who it was bought of, zero when not known
}

func (t Thing) fresh() bool { return !t.InUse && t.Left == 0 }
func (t Thing) spare() bool { return !t.InUse && t.Left != 0 }

// alike reports whether nothing tells the units of t and o apart, so that they are one thing.
func (t Thing) alike(o Thing) bool {
	return t.fresh() && o.fresh() && t.Kind == o.Kind && t.Bought.Seller == o.Bought.Seller && t.Bought.At.Equal(o.Bought.At)
}

// Lot is some units of one kind on their way out of one pack into that of somebody else.
type Lot struct {
	Kind   ItemKind
	Qty    int
	Worn   []int    // the wear left on each worn one among them; the rest is fresh
	Bought Purchase // for PutBack: who all of them were bought of; zero when not known
}

// GoodRow is all that a pack knows of one kind, in one row.
type GoodRow struct {
	Qty    int
	Left   int   // wear left on the one in use
	Spares []int // wear left on each worn one that is not in use
	Bought Purchase
}

// maxOfKind is how many units of one kind a pack or a shelf holds. The column could hold more.
// The limit is that of the table before `thing`, so that the way back to it always works.
const maxOfKind = math.MaxInt16

// --- The list ---

// run is the things of kind, to be read only.
func (g Goods) run(kind ItemKind) []Thing {
	from, _ := slices.BinarySearchFunc(g.packThings, kind, func(t Thing, kind ItemKind) int { return cmp.Compare(t.Kind, kind) })
	to := from
	for to < len(g.packThings) && g.packThings[to].Kind == kind {
		to++
	}
	return g.packThings[from:to]
}

// setRun makes a new list in which run stands for the things of kind. Things without a unit are
// left out, and things that are alike become one.
func (g *Goods) setRun(kind ItemKind, run []Thing) {
	from, _ := slices.BinarySearchFunc(g.packThings, kind, func(t Thing, kind ItemKind) int { return cmp.Compare(t.Kind, kind) })
	to := from + len(g.run(kind))
	list := make([]Thing, 0, len(g.packThings)-(to-from)+len(run))
	list = append(list, g.packThings[:from]...)
	for _, t := range run {
		if t.Qty == 0 {
			continue
		}
		if i := slices.IndexFunc(list[from:], t.alike); i >= 0 {
			list[from+i].Qty += t.Qty
		} else {
			list = append(list, t)
		}
	}
	g.packThings = append(list, g.packThings[to:]...)
}

// maxSellers is how many fresh things of one kind a pack keeps apart by their seller. A shop that
// buys flour of everybody would have a hundred.
const maxSellers = 8

// arrive puts things of one kind behind those that are there. Goods of one seller from two days
// forget the day, also the worn ones among them.
func (g *Goods) arrive(kind ItemKind, things []Thing) {
	run := slices.Concat(g.run(kind), things)
	for i := len(run) - len(things); i < len(run); i++ {
		run[i].ID = 0
	}
	days := map[string]time.Time{}
	for _, t := range run {
		if day, seen := days[t.Bought.Seller]; seen && !day.Equal(t.Bought.At) {
			days[t.Bought.Seller] = time.Time{}
		} else {
			days[t.Bought.Seller] = t.Bought.At
		}
	}
	for i := range run {
		if run[i].Bought.Seller == "" {
			run[i].Bought = Purchase{}
		} else if day := days[run[i].Bought.Seller]; !day.Equal(run[i].Bought.At) {
			run[i].Bought.At = day
		}
	}
	g.setFewSellers(kind, run)
}

// setFewSellers is setRun for whatever can bring in more things that are like new. With more than
// maxSellers of them the oldest seller is forgotten, until there are few enough.
func (g *Goods) setFewSellers(kind ItemKind, run []Thing) {
	g.setRun(kind, run)
	for g.freshThings(kind) > maxSellers {
		run = slices.Clone(g.run(kind))
		run[slices.IndexFunc(run, func(t Thing) bool { return t.fresh() && t.Bought.Seller != "" })].Bought = Purchase{}
		g.setRun(kind, run)
	}
}

func (g Goods) freshThings(kind ItemKind) int {
	n := 0
	for _, t := range g.run(kind) {
		if t.fresh() {
			n++
		}
	}
	return n
}

// remove takes n units of kind off the list and returns them: the worn spares first or the fresh
// ones first, and the one in use last. Of the spares the last one goes first, and of the fresh
// ones the oldest thing: what came later and is like it has become part of it. There must be n
// units.
func (g *Goods) remove(kind ItemKind, n int, sparesFirst bool) []Thing {
	stay := slices.Clone(g.run(kind))
	var fresh, spares, inUse []Thing
	part := func(i int) Thing {
		t := stay[i]
		t.Qty = min(t.Qty, n)
		stay[i].Qty -= t.Qty
		n -= t.Qty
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
		if stay[i].InUse {
			inUse = append(inUse, part(i))
		}
	}
	g.setRun(kind, stay)
	return slices.Concat(fresh, spares, inUse)
}

// --- Reading ---

// Count is how many of kind there are.
func (g Goods) Count(kind ItemKind) int { return units(g.run(kind)) }

func units(things []Thing) int {
	n := 0
	for i := range things {
		n += things[i].Qty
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
			kind, qty := g.packThings[i].Kind, 0
			for ; i < len(g.packThings) && g.packThings[i].Kind == kind; i++ {
				qty += g.packThings[i].Qty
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
		out[g.packThings[i].Kind] += g.packThings[i].Qty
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
		case t.InUse:
			inUse = t.Left
		case t.spare():
			spares = append(spares, t.Left)
		}
	}
	return inUse, spares
}

// BoughtOf is who the units of kind were bought of, when all of them were bought of one person.
// Bought of him on two days, it has no time.
func (g Goods) BoughtOf(kind ItemKind) (Purchase, bool) {
	run := g.run(kind)
	if len(run) == 0 || run[0].Bought.Seller == "" {
		return Purchase{}, false
	}
	of := run[0].Bought
	for _, t := range run[1:] {
		if t.Bought.Seller != of.Seller {
			return Purchase{}, false
		}
		if !t.Bought.At.Equal(of.At) {
			of.At = time.Time{}
		}
	}
	return of, true
}

// Row is all that is known of kind.
func (g Goods) Row(kind ItemKind) GoodRow {
	row := GoodRow{Qty: g.Count(kind)}
	row.Left, row.Spares = g.Worn(kind)
	row.Bought, _ = g.BoughtOf(kind)
	return row
}

// Rows is all of it by kind, to be compared. It is never nil.
func (g Goods) Rows() map[ItemKind]GoodRow {
	rows := make(map[ItemKind]GoodRow, len(g.packThings))
	for kind := range g.Kinds() {
		rows[kind] = g.Row(kind)
	}
	return rows
}

// Clone is a copy that no change of g reaches, and it costs nothing: see Goods.
func (g Goods) Clone() Goods { return g }

// With is g with the counts of more on top, for a question about all that somebody owns. The
// wear and the sellers are those of g: one seller of all that is in g is that of the rest too.
// The caller only reads it.
func (g Goods) With(more Goods) Goods {
	for kind, n := range more.Kinds() {
		run := g.run(kind)
		extra := Thing{Kind: kind, Qty: n}
		extra.Bought, _ = g.BoughtOf(kind)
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
// They have no seller.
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

// PutBack is Put for goods that come with a record of who they were bought of: a purchase, or a
// pack from the road.
func (g *Goods) PutBack(lot Lot) {
	if lot.Qty <= 0 {
		return
	}
	worn := lot.Worn[:min(len(lot.Worn), lot.Qty)]
	things := make([]Thing, 0, len(worn)+1)
	things = append(things, Thing{Kind: lot.Kind, Qty: lot.Qty - len(worn), Bought: lot.Bought})
	for _, left := range worn {
		things = append(things, Thing{Kind: lot.Kind, Qty: 1, Left: left, Bought: lot.Bought})
	}
	g.arrive(lot.Kind, things)
}

// --- Going out ---
//
// Each of these gives all or nothing: with fewer units than asked for, or for a number that is
// not above 0, it changes nothing and says false.

// has reports whether n units of kind can go.
func (g Goods) has(kind ItemKind, n int) bool { return n > 0 && g.Count(kind) >= n }

// Take takes out n units, for somebody else: what he knows of their seller stays behind. Worn
// spares go first and the one in use last.
func (g *Goods) Take(kind ItemKind, n int) (Lot, bool) {
	if !g.has(kind, n) {
		return Lot{}, false
	}
	lot := Lot{Kind: kind, Qty: n}
	for _, t := range g.remove(kind, n, true) {
		if !t.fresh() {
			lot.Worn = append(lot.Worn, t.Left)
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
	g.remove(kind, n, false)
	return Lot{Kind: kind, Qty: n}, true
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
			things[i].InUse = false
		}
	}
	to.arrive(kind, things)
	return true
}

// PackInto moves n units into the pack that he takes to another village. They go as with Take,
// each with its wear and its seller, and none is in use there.
func (g *Goods) PackInto(pack *Goods, kind ItemKind, n int) bool {
	if !g.has(kind, n) {
		return false
	}
	things := g.remove(kind, n, true)
	for i := range things {
		things[i].InUse = false
	}
	pack.arrive(kind, things)
	return true
}

// PutAllBack is the way back of PackInto, for the whole pack: his own goods that were with him on a journey. A worn
// one arrives as a spare, and none is in use.
func (g *Goods) PutAllBack(pack Goods) {
	for kind := range pack.Kinds() {
		things := slices.Clone(pack.run(kind))
		for i := range things {
			things[i].InUse = false
		}
		g.arrive(kind, things)
	}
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
	i := slices.IndexFunc(run, func(t Thing) bool { return t.InUse })
	if i >= 0 && (run[i].Left < 0 || run[i].Left > durability) {
		run[i].Left = durability
	}
	for range uses {
		if i < 0 {
			if run, i = takeUp(run, durability); i < 0 {
				break // the caller let him use more than he has
			}
		}
		if run[i].Left--; run[i].Left == 0 {
			run[i].Qty, i = 0, -1
			spent++
		}
	}
	if i >= 0 {
		left = run[i].Left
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
	i := slices.IndexFunc(run, func(t Thing) bool { return t.InUse })
	if i >= 0 && run[i].Left < 0 { // it cannot be, and is no wear
		run[i].Left, run[i].InUse, i = 0, false, -1
	}
	if i < 0 {
		run, i = takeUp(run, budget)
	}
	run[i].Left = min(run[i].Left, budget) // a live retune down
	for minutes > 0 && i >= 0 {
		if minutes < run[i].Left {
			run[i].Left -= minutes
			break
		}
		minutes -= run[i].Left
		run[i].Qty = 0
		spent++
		if minutes == 0 && slices.ContainsFunc(run, func(t Thing) bool { return t.fresh() && t.Qty > 0 }) {
			i = -1 // the next one is not worn yet, and keeps its place
			break
		}
		run, i = takeUp(run, budget)
	}
	if i >= 0 {
		if left = run[i].Left; left == budget {
			run[i].Left, run[i].InUse, left = 0, false, 0 // like new
		}
	}
	g.setFewSellers(kind, run)
	return left, spent
}

// takeUp puts the next unit of a tool or garment in use, and returns the things and the place of
// that one among them, -1 when there is none. full is the wear of a new one. A worn spare is
// taken up only when no fresh unit is left.
func takeUp(run []Thing, full int) ([]Thing, int) {
	for i := range run {
		if run[i].fresh() && run[i].Qty > 0 {
			one := run[i]
			one.ID, one.Qty, one.Left, one.InUse = 0, 1, full, true
			run[i].Qty--
			return append(run, one), len(run)
		}
	}
	for i := len(run) - 1; i >= 0; i-- {
		if run[i].spare() && run[i].Qty > 0 {
			run[i].Left, run[i].InUse = min(run[i].Left, full), true
			return run, i
		}
	}
	return run, -1
}

// Mend makes every garment of kind like new, the one in use and the spares.
func (g *Goods) Mend(kind ItemKind) {
	run := slices.Clone(g.run(kind))
	for i := range run {
		run[i].Left, run[i].InUse = 0, false
	}
	g.setFewSellers(kind, run)
}

// --- Loading, saving, and packs made by hand ---

// GoodsOf is a pack with these counts, all of them fresh and bought of nobody.
func GoodsOf(counts map[ItemKind]int) Goods {
	var g Goods
	for kind, n := range counts {
		if n != 0 {
			g.setKind(kind, GoodRow{Qty: n})
		}
	}
	return g
}

// WithWear is a copy of g with this wear left on the tools and garments in use. It and the two
// below make a pack by hand, after GoodsOf. An entry takes the place of the one for the same kind.
func (g Goods) WithWear(left map[ItemKind]int) Goods {
	return withRows(g, left, func(row *GoodRow, n int) { row.Left = n })
}

// WithSpares is a copy of g with this wear left on each worn spare.
func (g Goods) WithSpares(worn map[ItemKind][]int) Goods {
	return withRows(g, worn, func(row *GoodRow, left []int) { row.Spares = left })
}

// WithBought is a copy of g with these sellers.
func (g Goods) WithBought(from map[ItemKind]Purchase) Goods {
	return withRows(g, from, func(row *GoodRow, p Purchase) { row.Bought = p })
}

func withRows[V any](g Goods, values map[ItemKind]V, set func(*GoodRow, V)) Goods {
	for kind, v := range values {
		row := g.Row(kind)
		set(&row, v)
		g.setKind(kind, row)
	}
	return g
}

// setKind puts a kind in as row says, in place of what is there. The count says how many there
// are: wear for more units than that is left out. A count below 0 and wear below 0 stay, so that
// the check before the next save sees them.
func (g *Goods) setKind(kind ItemKind, row GoodRow) {
	var worn []Thing
	if row.Left != 0 {
		worn = append(worn, Thing{Kind: kind, Qty: 1, Left: row.Left, InUse: true, Bought: row.Bought})
	}
	for _, left := range row.Spares {
		worn = append(worn, Thing{Kind: kind, Qty: 1, Left: left, Bought: row.Bought})
	}
	worn = worn[:min(len(worn), max(row.Qty, 0))]
	g.setRun(kind, append(worn, Thing{Kind: kind, Qty: row.Qty - len(worn), Bought: row.Bought}))
}

// PackOf is a pack that these lots have come into, one after the other.
func PackOf(lots ...Lot) Goods {
	var g Goods
	for _, lot := range lots {
		g.PutBack(lot)
	}
	return g
}

// Things is the list, by kind and arrival, for whoever saves it.
func (g Goods) Things() []Thing { return slices.Clone(g.packThings) }

// Load adds a thing as it was saved, behind the others of its kind.
func (g *Goods) Load(t Thing) { g.setRun(t.Kind, append(slices.Clone(g.run(t.Kind)), t)) }

// number gives a number to each thing without one, after last and in the order of the list, and
// returns the last number that is given out now. So the numbers of a kind go up in the order in
// which its things came, and the next start finds that order again. given has all numbers of
// this save: a thing with one that is in it already gets a new one too, and so do those of its
// kind that came after it. again says how many had the number of another thing.
func (g *Goods) number(last ThingID, given map[ThingID]bool) (now ThingID, again int) {
	list, own := g.packThings, false
	for i := range list {
		id := list[i].ID
		behindNew := i > 0 && list[i-1].Kind == list[i].Kind && list[i-1].ID > id
		if id == 0 || given[id] || behindNew {
			if !own {
				list, own = slices.Clone(list), true
			}
			if id != 0 && given[id] {
				again++
			}
			last++
			list[i].ID = last
		}
		given[list[i].ID] = true
	}
	g.packThings = list
	return last, again
}

// clampForSave cuts what cannot be saved, in the copy that a checkpoint saves, and calls record
// for each value that it changes. A count below 0 becomes 0. A pack holds at most maxOfKind of a
// kind. A thing with no wear left should be gone, so it is a fault: 1 is the nearest legal value,
// and none would make it like new.
func (g *Goods) clampForSave(record func(column string, kind ItemKind, was, is int)) {
	for kind, qty := range g.Kinds() {
		if qty < 0 {
			record("qty", kind, qty, 0)
			g.setRun(kind, nil)
		} else if qty > maxOfKind {
			record("qty", kind, qty, maxOfKind)
			g.remove(kind, qty-maxOfKind, false)
		}
	}
	for kind := range g.Kinds() {
		run := slices.Clone(g.run(kind))
		for i := range run {
			if run[i].fresh() {
				continue
			}
			if left := clampInt(run[i].Left, 1, math.MaxInt32); left != run[i].Left {
				record("wear_left", kind, run[i].Left, left)
				run[i].Left = left
			}
		}
		g.setRun(kind, run)
	}
}
