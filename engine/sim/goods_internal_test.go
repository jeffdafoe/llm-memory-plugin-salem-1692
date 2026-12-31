package sim

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

// goods_internal_test.go — LLM-1681. The rules of goods.go, held against the code that they were
// taken from.

// oldPack is the pack as it was before LLM-1681, letter by letter: the maps of an Actor and the
// functions that wrote into them. It is the reference and is not to be improved.
type oldPack struct {
	Inventory   map[ItemKind]int
	ToolWear    map[ItemKind]int
	GarmentWear map[ItemKind]int
	WornSpares  map[ItemKind][]int
	BoughtFrom  map[ItemKind]Purchase
}

// oldGood was a good on a shelf, and all that the old pack knew of one.
type oldGood struct {
	Qty         int
	ToolLeft    int
	GarmentLeft int
	Spares      []int
	Bought      Purchase
}

// asOne is the old good as Goods.Row says it: a kind is a tool or a garment and never both.
func (g oldGood) asOne() GoodRow {
	return GoodRow{Qty: g.Qty, Left: g.ToolLeft + g.GarmentLeft, Spares: g.Spares, Bought: g.Bought}
}

func (a *oldPack) removeStock(kind ItemKind) {
	delete(a.Inventory, kind)
	delete(a.ToolWear, kind)
	delete(a.GarmentWear, kind)
	delete(a.WornSpares, kind)
	delete(a.BoughtFrom, kind)
}

func (a *oldPack) takeStock(kind ItemKind, qty int) []int {
	var worn []int
	if spares := a.WornSpares[kind]; len(spares) > 0 {
		stay := max(len(spares)-qty, 0)
		worn = slices.Clone(spares[stay:])
		a.WornSpares[kind] = spares[:stay]
	}
	a.Inventory[kind] -= qty
	if a.Inventory[kind] <= 0 {
		if left := a.ToolWear[kind] + a.GarmentWear[kind]; left > 0 {
			worn = append(worn, left)
		}
		a.removeStock(kind)
	}
	return worn
}

func (a *oldPack) takeNewStock(kind ItemKind, qty int) []int {
	fresh := a.Inventory[kind] - len(a.WornSpares[kind])
	if a.ToolWear[kind]+a.GarmentWear[kind] > 0 {
		fresh--
	}
	fresh = min(max(fresh, 0), qty)
	a.Inventory[kind] -= fresh
	a.takeStock(kind, qty-fresh)
	return nil
}

func (a *oldPack) putStock(kind ItemKind, qty int, worn []int) {
	if a.Inventory == nil {
		a.Inventory = make(map[ItemKind]int)
	}
	a.Inventory[kind] += qty
	delete(a.BoughtFrom, kind)
	if len(worn) > 0 {
		if a.WornSpares == nil {
			a.WornSpares = make(map[ItemKind][]int)
		}
		a.WornSpares[kind] = append(a.WornSpares[kind], worn...)
	}
}

func (a *oldPack) takeUpUnit(kind ItemKind, held, full int) int {
	spares := a.WornSpares[kind]
	if len(spares) == 0 || len(spares) < held {
		return full
	}
	last := len(spares) - 1
	a.WornSpares[kind] = spares[:last]
	return min(spares[last], full)
}

func (a *oldPack) putBought(kind ItemKind, qty int, worn []int, seller string, at time.Time) {
	if at.IsZero() {
		seller = ""
	}
	a.putBack(kind, qty, worn, Purchase{Seller: seller, At: at})
}

func (a *oldPack) putBack(kind ItemKind, qty int, worn []int, bought Purchase) {
	before, known := a.BoughtFrom[kind]
	hadNone := a.Inventory[kind] <= 0
	a.putStock(kind, qty, worn)
	if bought.Seller == "" {
		return
	}
	if !hadNone && (!known || before.Seller != bought.Seller) {
		return
	}
	if !hadNone && !before.At.Equal(bought.At) {
		bought.At = time.Time{}
	}
	if a.BoughtFrom == nil {
		a.BoughtFrom = make(map[ItemKind]Purchase)
	}
	a.BoughtFrom[kind] = bought
}

// useUp is what bake, stoke, consume and the others did, each by itself.
func (a *oldPack) useUp(kind ItemKind, qty int) {
	a.Inventory[kind] -= qty
	if a.Inventory[kind] <= 0 {
		a.removeStock(kind)
	}
}

func (a *oldPack) applyToolWear(kind ItemKind, durability, uses int) (int, int) {
	if a.ToolWear == nil {
		a.ToolWear = make(map[ItemKind]int)
	}
	wear := a.ToolWear[kind]
	if wear < 0 || wear > durability {
		wear = durability
	}
	spent := 0
	for i := 0; i < uses; i++ {
		if wear <= 0 {
			wear = a.takeUpUnit(kind, a.Inventory[kind]-spent, durability)
		}
		wear--
		if wear == 0 {
			spent++
		}
	}
	if spent > 0 {
		a.Inventory[kind] -= spent
		if a.Inventory[kind] <= 0 {
			a.removeStock(kind)
		}
	}
	if wear > 0 {
		a.ToolWear[kind] = wear
	} else {
		delete(a.ToolWear, kind)
	}
	return wear, spent
}

func (a *oldPack) applyGarmentWear(kind ItemKind, budget, minutes int) (int, int) {
	onHand := a.Inventory[kind]
	if onHand <= 0 || budget <= 0 || minutes <= 0 {
		return a.GarmentWear[kind], 0
	}
	if a.GarmentWear == nil {
		a.GarmentWear = make(map[ItemKind]int)
	}
	wear := a.GarmentWear[kind]
	if wear <= 0 {
		wear = a.takeUpUnit(kind, onHand, budget)
	}
	wear = min(wear, budget)
	spent := 0
	for minutes > 0 {
		if minutes < wear {
			wear -= minutes
			break
		}
		minutes -= wear
		spent++
		if spent >= onHand {
			wear = 0
			break
		}
		wear = a.takeUpUnit(kind, onHand-spent, budget)
	}
	if spent > 0 {
		a.Inventory[kind] -= spent
		if a.Inventory[kind] <= 0 {
			a.removeStock(kind)
		}
	}
	if wear > 0 && wear < budget && a.Inventory[kind] > 0 {
		a.GarmentWear[kind] = wear
	} else {
		delete(a.GarmentWear, kind)
	}
	return a.GarmentWear[kind], spent
}

func (a *oldPack) mend(kind ItemKind) {
	delete(a.GarmentWear, kind)
	delete(a.WornSpares, kind)
}

// shelve and unshelve are those of store.go, with the shelf as a map.
func (a *oldPack) shelve(shelf map[ItemKind]oldGood, kind ItemKind, n int) {
	n = min(n, a.Inventory[kind])
	if n <= 0 {
		return
	}
	g := shelf[kind]
	if g.Qty == 0 {
		g.Bought = a.BoughtFrom[kind]
	} else if g.Bought != a.BoughtFrom[kind] {
		g.Bought = Purchase{}
	}
	g.Qty += n
	if n == a.Inventory[kind] {
		g.Spares = append(g.Spares, a.WornSpares[kind]...)
		if g.ToolLeft+g.GarmentLeft == 0 {
			g.ToolLeft, g.GarmentLeft = a.ToolWear[kind], a.GarmentWear[kind]
		} else if left := a.ToolWear[kind] + a.GarmentWear[kind]; left > 0 {
			g.Spares = append(g.Spares, left)
		}
		a.removeStock(kind)
	} else {
		stay := a.Inventory[kind] - n
		if a.ToolWear[kind]+a.GarmentWear[kind] > 0 {
			stay--
		}
		if spares := a.WornSpares[kind]; len(spares) > stay {
			g.Spares = append(g.Spares, spares[stay:]...)
			a.WornSpares[kind] = slices.Clone(spares[:stay])
		}
		a.Inventory[kind] -= n
	}
	shelf[kind] = g
}

func (a *oldPack) unshelve(g oldGood, kind ItemKind, n int) oldGood {
	if n <= 0 {
		return g
	}
	inUse := 0
	if g.ToolLeft+g.GarmentLeft > 0 {
		inUse = 1
	}
	var worn []int
	all := n >= g.Qty
	if stay := g.Qty - n - inUse; all {
		worn, g.Spares = g.Spares, nil
	} else if len(g.Spares) > stay {
		worn = slices.Clone(g.Spares[max(stay, 0):])
		g.Spares = slices.Clone(g.Spares[:max(stay, 0)])
	}
	free := a.ToolWear[kind]+a.GarmentWear[kind] == 0
	if all && inUse == 1 && !free {
		worn = append(worn, g.ToolLeft+g.GarmentLeft)
	}
	a.putBack(kind, n, worn, g.Bought)
	if all && inUse == 1 && free {
		if g.ToolLeft > 0 {
			if a.ToolWear == nil {
				a.ToolWear = map[ItemKind]int{}
			}
			a.ToolWear[kind] = g.ToolLeft
		} else {
			if a.GarmentWear == nil {
				a.GarmentWear = map[ItemKind]int{}
			}
			a.GarmentWear[kind] = g.GarmentLeft
		}
	}
	g.Qty -= n
	return g
}

func (a *oldPack) row(kind ItemKind) oldGood {
	return oldGood{Qty: a.Inventory[kind], ToolLeft: a.ToolWear[kind], GarmentLeft: a.GarmentWear[kind], Spares: a.WornSpares[kind], Bought: a.BoughtFrom[kind]}
}

const (
	testToolUses    = 6
	testCoatMinutes = 50
	testNail        = ItemKind("nail")
	testSkillet     = ItemKind("skillet")
	testCoat        = ItemKind("coat")
)

// TestGoods_RandomDealsAsBefore does the same random things with three people's packs and a
// shelf, in the old code and through the functions, and compares all that is known of each good
// after each one. Only the seller differs, on purpose: the old pack forgot him for good when goods
// of somebody else came in, and he is named again when those are gone. Now and then the engine saves and starts again, and no deal changes a copy that
// was made before it.
func TestGoods_RandomDealsAsBefore(t *testing.T) {
	people := []string{"Hannah Boggs", "Josiah Thorne", "Ezekiel Crane"}
	kinds := []ItemKind{testNail, testSkillet, testCoat}
	day := func(n int) time.Time { return time.Unix(int64(n)*86400, 0) }
	for seed := range uint64(400) {
		r := rand.New(rand.NewPCG(seed, 1681))
		var was [3]oldPack
		var is [3]Goods
		wasShelf, isShelf := map[ItemKind]oldGood{}, Goods{} // the shelf of the first one
		var last ThingID
		var did []string
		made, gone := map[ItemKind]int{}, map[ItemKind]int{}

		for range 250 {
			who, kind := r.IntN(3), kinds[r.IntN(3)]
			to := (who + 1 + r.IntN(2)) % 3
			old, now := &was[who], &is[who]
			held := old.Inventory[kind]
			n := 1 + r.IntN(4)
			if r.IntN(4) == 0 {
				n = max(held, 1) // the last ones go often enough
			}
			enough := held >= n
			step := ""
			say := func(format string, args ...any) {
				step = fmt.Sprintf("%s: ", people[who]) + fmt.Sprintf(format, args...)
			}
			ok := true // what the function says
			arrives := incoming{to: -1}
			if r.IntN(20) == 0 {
				for i := range is {
					is[i] = savedAndLoaded(is[i], &last)
				}
				isShelf = savedAndLoaded(isShelf, &last)
			}
			copies, looked := append(is[:], isShelf), ""
			had := sellersOf(copies)
			if r.IntN(10) == 0 {
				looked = whatTheyHave(copies)
			}
			switch r.IntN(12) {
			case 0, 1:
				say("makes %d %s", n, kind)
				old.putStock(kind, n, nil)
				now.Add(kind, n)
				made[kind] += n
				arrives = incoming{who, kind, "", n}
				enough = true
			case 2:
				say("gives %d %s to %s", n, kind, people[to])
				var lot Lot
				if lot, ok = now.Take(kind, n); ok {
					is[to].Put(lot)
				}
				arrives = incoming{to, kind, "", n}
				if enough {
					was[to].putStock(kind, n, old.takeStock(kind, n))
				}
			case 3, 4:
				at := day(r.IntN(3)) // day 0 is a real time; the zero time is a purchase for somebody else
				if r.IntN(5) == 0 {
					at = time.Time{}
				}
				say("sells %d %s to %s at %v", n, kind, people[to], at)
				var lot Lot
				if lot, ok = now.Take(kind, n); ok {
					is[to].PutBought(lot, people[who], at)
				}
				if arrives = (incoming{to, kind, people[who], n}); at.IsZero() {
					arrives.seller = ""
				}
				if enough {
					was[to].putBought(kind, n, old.takeStock(kind, n), people[who], at)
				}
			case 5:
				say("hands over %d %s made to order to %s", n, kind, people[to])
				var lot Lot
				if lot, ok = now.TakeNew(kind, n); ok {
					is[to].PutBought(lot, people[who], day(1))
				}
				arrives = incoming{to, kind, people[who], n}
				if enough {
					was[to].putBought(kind, n, old.takeNewStock(kind, n), people[who], day(1))
				}
			case 6:
				// Only what does not wear was ever used up like this: the old code left more worn
				// spares than units behind.
				kind = testNail
				enough = old.Inventory[kind] >= n
				say("uses up %d %s", n, kind)
				ok = now.Spend(kind, n)
				if enough {
					old.useUp(kind, n)
					gone[kind] += n
				}
			case 7:
				uses := min(n, old.Inventory[testSkillet])
				say("fries with %d uses", uses)
				if enough = uses > 0; enough {
					left, spent := old.applyToolWear(testSkillet, testToolUses, uses)
					if l, s := now.UseTool(testSkillet, testToolUses, uses); l != left || s != spent {
						t.Fatalf("seed %d: %s: %d left and %d gone, want %d and %d", seed, step, l, s, left, spent)
					}
					gone[testSkillet] += spent
				}
				ok = enough
			case 8:
				minutes := 1 + r.IntN(2*testCoatMinutes)
				say("wears the coat for %d minutes", minutes)
				left, spent := old.applyGarmentWear(testCoat, testCoatMinutes, minutes)
				if l, s := now.WearGarment(testCoat, testCoatMinutes, minutes); l != left || s != spent {
					t.Fatalf("seed %d: %s: %d left and %d gone, want %d and %d", seed, step, l, s, left, spent)
				}
				gone[testCoat] += spent
				ok, enough = true, true
			case 9:
				say("has the coats mended")
				old.mend(testCoat)
				now.Mend(testCoat)
				ok, enough = true, true
			case 10:
				// He goes on a journey and comes back.
				say("takes %d %s on a journey and brings it back", n, kind)
				var pack Goods
				if ok = now.PackInto(&pack, kind, n); ok {
					now.PutAllBack(pack)
				}
				if enough {
					bought := old.BoughtFrom[kind]
					old.putBack(kind, n, old.takeStock(kind, n), bought)
				}
			case 11:
				// The first one leaves his shop, draws from the shelf, puts some of it back when his
				// journey comes to nothing (travel.go), and is back.
				who, old, now = 0, &was[0], &is[0]
				held = old.Inventory[kind]
				if on := wasShelf[kind].Qty; on > 0 && r.IntN(4) > 0 {
					n = 1 + r.IntN(on)
					say("takes %d %s of %d off the shelf", n, kind, on)
					if wasShelf[kind] = old.unshelve(wasShelf[kind], kind, n); wasShelf[kind].Qty == 0 {
						delete(wasShelf, kind) // as drawStored did
					}
					ok, enough = isShelf.MoveTo(now, kind, n), true
				} else {
					n = max(1, r.IntN(held+1))
					enough = held >= n
					say("puts %d %s on the shelf", n, kind)
					lay, had := wasShelf[kind], old.BoughtFrom[kind]
					old.shelve(wasShelf, kind, n)
					ok = now.MoveTo(&isShelf, kind, n)
					// The one thing that is new: bought of one seller at two times, the shelf forgot
					// him, and a pack kept him without the time. Now both keep him.
					if g := wasShelf[kind]; lay.Qty > 0 && lay.Bought.Seller != "" && lay.Bought.Seller == had.Seller && lay.Bought != had {
						g.Bought = Purchase{Seller: had.Seller}
						wasShelf[kind] = g
					}
				}
			}
			if looked != "" && whatTheyHave(copies) != looked {
				t.Fatalf("seed %d: %s changes a copy: %s, and it was %s", seed, step, whatTheyHave(copies), looked)
			}
			did = append(did, step)
			if wrong := sellersMoved(had, sellersOf(append(is[:], isShelf)), arrives, ok && enough); wrong != "" {
				t.Fatalf("seed %d: %s, after\n%q", seed, wrong, did)
			}
			if len(did) > 12 {
				did = did[1:]
			}
			if ok != enough {
				t.Fatalf("seed %d: it says %v, and there were enough: %v, after\n%q", seed, ok, enough, did)
			}
			for i := range was {
				for _, k := range kinds {
					sameGood(t, seed, did, people[i], k, is[i].Row(k), was[i].row(k).asOne())
				}
			}
			for _, k := range kinds {
				sameGood(t, seed, did, "the shelf", k, isShelf.Row(k), wasShelf[k].asOne())
				all := isShelf.Count(k)
				for i := range is {
					all += is[i].Count(k)
				}
				if all != made[k]-gone[k] {
					t.Fatalf("seed %d: there are %d %s, and %d were made and %d used up, after\n%q", seed, all, k, made[k], gone[k], did)
				}
			}
		}
	}
}

// incoming says what a step brings into the pack to: n units of kind bought of seller, "" for goods
// that he did not buy. to is -1 when nothing comes in from outside of the pack and the shelf.
type incoming struct {
	to     int
	kind   ItemKind
	seller string
	n      int
}

// sellersOf is how many units of each kind each pack has of each seller.
func sellersOf(packs []Goods) []map[string]int {
	var all []map[string]int
	for _, g := range packs {
		of := map[string]int{}
		for _, t := range g.Things() {
			of[string(t.Kind)+" of "+t.Bought.Seller] += t.Qty
		}
		all = append(all, of)
	}
	return all
}

// sellersMoved holds that no unit gets another seller on the way: what a step brings has the right
// one, what goes is some of what was there, and between a man's pack and his shelf nothing changes.
func sellersMoved(was, is []map[string]int, in incoming, done bool) string {
	// The first one and the shelf are the last of the four together.
	was[0], is[0] = joined(was[0], was[3]), joined(is[0], is[3])
	for i := range was[:3] {
		want := maps.Clone(was[i])
		if done && i == in.to {
			want[string(in.kind)+" of "+in.seller] += in.n
		}
		for of, n := range is[i] {
			if n > want[of] {
				return fmt.Sprintf("%d has %d %s, and at most %d can be", i, n, of, want[of])
			}
		}
		if done && i == in.to {
			for of, n := range want {
				if is[i][of] != n {
					return fmt.Sprintf("%d has %d %s, want %d", i, is[i][of], of, n)
				}
			}
		}
	}
	return ""
}

func joined(x, y map[string]int) map[string]int {
	all := maps.Clone(x)
	for of, n := range y {
		all[of] += n
	}
	return all
}

// savedAndLoaded is a pack after a restart: its things come in the order of their numbers.
func savedAndLoaded(g Goods, last *ThingID) Goods {
	*last, _ = g.number(*last, map[ThingID]bool{})
	things := g.Things()
	slices.SortStableFunc(things, func(x, y Thing) int { return cmp.Compare(x.ID, y.ID) })
	var loaded Goods
	for _, t := range things {
		loaded.Load(t)
	}
	return loaded
}

func whatTheyHave(packs []Goods) (all string) {
	for _, g := range packs {
		all += fmt.Sprint(g.Rows())
	}
	return all
}

// sameGood compares all that is known of a good, and holds what must be true of it in any case.
func sameGood(t *testing.T, seed uint64, did []string, whose string, kind ItemKind, is, was GoodRow) {
	t.Helper()
	inUse := 0
	if is.Left > 0 {
		inUse = 1
	}
	if is.Qty < 0 || inUse+len(is.Spares) > is.Qty || is.Qty == 0 && is.Bought != (Purchase{}) || slices.Min(append([]int{1}, is.Spares...)) < 1 {
		t.Fatalf("seed %d: %s of %s cannot be %+v, after\n%q", seed, kind, whose, is, did)
	}
	if is.Qty != was.Qty || is.Left != was.Left || !slices.Equal(is.Spares, was.Spares) ||
		was.Bought.Seller != "" && is.Bought != was.Bought {
		t.Fatalf("seed %d: %s of %s is %+v, and was %+v in the old code, after\n%q", seed, kind, whose, is, was, did)
	}
}

// TestGoods_OneDoor holds that no file but goods.go names a field of Goods, in the engine or in
// its tests. Other packages cannot, because the fields are not exported.
func TestGoods_OneDoor(t *testing.T) {
	fields := map[string]bool{}
	for f := range reflect.TypeFor[Goods]().Fields() {
		fields[f.Name] = true
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 100 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	inGoods, fset := 0, token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			// Goods{a, b} names no field and fills them all the same.
			if lit, ok := n.(*ast.CompositeLit); ok && len(lit.Elts) > 0 && path != "goods.go" {
				if id, ok := lit.Type.(*ast.Ident); ok && id.Name == "Goods" {
					t.Errorf("%s: a Goods filled by hand. Use GoodsOf", fset.Position(lit.Pos()))
				}
			}
			if id, ok := n.(*ast.Ident); ok && fields[id.Name] {
				if path == "goods.go" {
					inGoods++
				} else {
					t.Errorf("%s: %s is a field of Goods. Use a function of goods.go", fset.Position(id.Pos()), id.Name)
				}
			}
			return true
		})
	}
	if len(fields) == 0 || inGoods < len(fields) {
		t.Errorf("%d fields, named %d times in goods.go: the test does not see them", len(fields), inGoods)
	}
}

// aWornPack has five coats, one in use and two worn spares, and four nails bought of Hannah.
func aWornPack() Goods {
	return GoodsOf(map[ItemKind]int{testCoat: 5, testNail: 4}).WithWear(map[ItemKind]int{testCoat: 40}).
		WithSpares(map[ItemKind][]int{testCoat: {10, 20}}).WithBought(map[ItemKind]Purchase{testNail: {Seller: "Hannah Boggs"}})
}

// Which units go, for each way out.
func TestGoods_WhichUnitsGo(t *testing.T) {
	take := func(g *Goods, n int) []int { lot, _ := g.Take(testCoat, n); return lot.Worn }
	takeNew := func(g *Goods, n int) []int { lot, _ := g.TakeNew(testCoat, n); return lot.Worn }
	spend := func(g *Goods, n int) []int { g.Spend(testCoat, n); return nil }
	move := func(g *Goods, n int) []int {
		var shelf Goods
		g.MoveTo(&shelf, testCoat, n)
		row := shelf.Row(testCoat)
		if row.Left > 0 {
			row.Spares = append(row.Spares, row.Left)
		}
		return row.Spares
	}
	for _, c := range []struct {
		name string
		out  func(*Goods, int) []int
		n    int
		goes []int // worn ones among those that go
		stay GoodRow
	}{
		{"take one", take, 1, []int{20}, GoodRow{Qty: 4, Left: 40, Spares: []int{10}}},
		{"take three", take, 3, []int{10, 20}, GoodRow{Qty: 2, Left: 40}},
		{"take four", take, 4, []int{10, 20}, GoodRow{Qty: 1, Left: 40}},
		{"take all", take, 5, []int{10, 20, 40}, GoodRow{}},
		{"made to order, two", takeNew, 2, nil, GoodRow{Qty: 3, Left: 40, Spares: []int{10, 20}}},
		{"made to order, three", takeNew, 3, nil, GoodRow{Qty: 2, Left: 40, Spares: []int{10}}},
		{"used up, two", spend, 2, nil, GoodRow{Qty: 3, Left: 40, Spares: []int{10, 20}}},
		{"used up, four", spend, 4, nil, GoodRow{Qty: 1, Left: 40}},
		{"used up, all", spend, 5, nil, GoodRow{}},
		{"to the shelf, two", move, 2, nil, GoodRow{Qty: 3, Left: 40, Spares: []int{10, 20}}},
		{"to the shelf, three", move, 3, []int{20}, GoodRow{Qty: 2, Left: 40, Spares: []int{10}}},
		{"to the shelf, all", move, 5, []int{10, 20, 40}, GoodRow{}},
	} {
		g := aWornPack()
		if got := c.out(&g, c.n); !slices.Equal(got, c.goes) {
			t.Errorf("%s: %v go, want %v", c.name, got, c.goes)
		}
		sameGood(t, 0, nil, c.name, testCoat, g.Row(testCoat), c.stay)
	}
}

// With too few units, or for no number at all, nothing changes and nothing goes.
func TestGoods_AllOrNothing(t *testing.T) {
	var shelf Goods
	for name, out := range map[string]func(g *Goods, n int) bool{
		"Take":    func(g *Goods, n int) bool { _, ok := g.Take(testCoat, n); return ok },
		"TakeNew": func(g *Goods, n int) bool { _, ok := g.TakeNew(testCoat, n); return ok },
		"Spend":   func(g *Goods, n int) bool { return g.Spend(testCoat, n) },
		"MoveTo":  func(g *Goods, n int) bool { return g.MoveTo(&shelf, testCoat, n) },
	} {
		for _, n := range []int{6, 0, -1} {
			g := aWornPack()
			if out(&g, n) || fmt.Sprint(g.Rows()) != fmt.Sprint(aWornPack().Rows()) || shelf.Len() != 0 {
				t.Errorf("%s of %d of 5: he has %v, the shelf %v", name, n, g.Rows(), shelf.Rows())
			}
			var none Goods
			if out(&none, n) || none.Len() != 0 {
				t.Errorf("%s of %d of an empty pack: he has %v", name, n, none.Rows())
			}
		}
	}
}

// No change of a pack reaches a copy of it.
func TestGoods_CloneSharesNothing(t *testing.T) {
	g := aWornPack()
	cp := g.Clone()
	g.Take(testCoat, 1)
	g.Put(Lot{Kind: testCoat, Qty: 1, Worn: []int{33}})
	g.Spend(testNail, 4)
	g.WearGarment(testCoat, testCoatMinutes, 5)
	if got, want := fmt.Sprint(cp.Rows()), fmt.Sprint(aWornPack().Rows()); got != want {
		t.Errorf("the copy changed with the pack:\n%s\nwant\n%s", got, want)
	}
}

// Goods on their way belong to nobody: what the old pack or the new one does next does not
// change them, and a change of the lot changes neither.
func TestGoods_ALotSharesNothing(t *testing.T) {
	from, to := aWornPack(), Goods{}
	lot, _ := from.Take(testCoat, 1)
	from.Put(Lot{Kind: testCoat, Qty: 1, Worn: []int{33}}) // writes where the lot's one was
	if !slices.Equal(lot.Worn, []int{20}) {
		t.Errorf("the lot has %v, want the coat with 20 left", lot.Worn)
	}
	to.PutBack(lot)
	lot.Worn[0] = 1
	_, read := to.Worn(testCoat)
	read[0] = 2
	to.Row(testCoat).Spares[0] = 3
	if _, worn := to.Worn(testCoat); !slices.Equal(worn, []int{20}) {
		t.Errorf("he has %v, want the coat with 20 left", worn)
	}
}

// The kinds come in one order. A loop may use up what it finds, and sees the pack as it was when
// the loop began.
func TestGoods_Kinds(t *testing.T) {
	g := GoodsOf(map[ItemKind]int{"wheat": 1, "ale": 2, "bread": 3, "none": 0})
	var got []ItemKind
	for kind, n := range g.Kinds() {
		got = append(got, kind)
		g.Spend(kind, n)
		g.Spend("bread", 3)
	}
	if want := []ItemKind{"ale", "bread", "wheat"}; !slices.Equal(got, want) || g.Len() != 0 {
		t.Errorf("the loop saw %v, want %v; left are %v", got, want, g.Counts())
	}
}

// What lies on the shelf counts in a question about all that he owns, and changes nothing.
func TestGoods_With(t *testing.T) {
	g := aWornPack()
	all := g.With(GoodsOf(map[ItemKind]int{testCoat: 2, "ale": 3}))
	all.Take(testCoat, 7)
	if fmt.Sprint(g.Rows()) != fmt.Sprint(aWornPack().Rows()) {
		t.Errorf("his pack changed with the view: %v", g.Rows())
	}
	all = g.With(GoodsOf(map[ItemKind]int{testCoat: 2, "ale": 3}))
	if want := map[ItemKind]int{testCoat: 7, testNail: 4, "ale": 3}; !maps.Equal(all.Counts(), want) || g.Count(testCoat) != 5 {
		t.Errorf("he owns %v, want %v; his pack has %d coats", all.Counts(), want, g.Count(testCoat))
	}
}

// Wear below zero comes from nowhere in the engine. It counts as none, and costs nobody his coat.
func TestGoods_WearBelowZeroIsNone(t *testing.T) {
	g := GoodsOf(map[ItemKind]int{testCoat: 1}).WithWear(map[ItemKind]int{testCoat: -5})
	if left, spent := g.WearGarment(testCoat, 10, 1); left != 9 || spent != 0 || g.Count(testCoat) != 1 {
		t.Errorf("%d left, %d gone, he has %d", left, spent, g.Count(testCoat))
	}
}

// Flour of nine people: the oldest seller is forgotten, and nobody's count changes. A worn one
// keeps its seller, because it is a thing of its own anyway.
func TestGoods_AtMostEightSellers(t *testing.T) {
	var g Goods
	g.PutBought(Lot{Kind: "axe", Qty: 1, Worn: []int{3}}, "Ezekiel Crane", time.Unix(1, 0))
	for i := range 12 {
		g.PutBought(Lot{Kind: "flour", Qty: 2}, fmt.Sprintf("Farmer %d", i), time.Unix(int64(i)*86400, 0))
		g.PutBought(Lot{Kind: "axe", Qty: 1}, fmt.Sprintf("Smith %d", i), time.Unix(1, 0))
	}
	sellers := map[string]int{}
	for _, t := range g.Things() {
		sellers[string(t.Kind)+" "+t.Bought.Seller] += t.Qty
	}
	if g.Count("flour") != 24 || sellers["flour "] != 10 || sellers["flour Farmer 4"] != 0 || sellers["flour Farmer 5"] != 2 || len(g.run("flour")) != maxSellers {
		t.Errorf("flour: %v", g.run("flour"))
	}
	if g.Count("axe") != 13 || sellers["axe Ezekiel Crane"] != 1 || len(g.run("axe")) != maxSellers+1 {
		t.Errorf("axes: %v", g.run("axe"))
	}
}

// He takes goods of two sellers to another village and brings them back. Each keeps his own.
func TestGoods_AJourneyKeepsTheSellers(t *testing.T) {
	var g, pack Goods
	g.PutBought(Lot{Kind: "salt", Qty: 2}, "Prudence Ward", time.Unix(1, 0))
	g.PutBought(Lot{Kind: "salt", Qty: 3}, "Josiah Thorne", time.Unix(2, 0))
	if !g.PackInto(&pack, "salt", 4) || g.PackInto(&pack, "salt", 2) || pack.Count("salt") != 4 {
		t.Fatalf("he takes %v", pack.Rows())
	}
	if of, _ := g.BoughtOf("salt"); of.Seller != "Josiah Thorne" {
		t.Errorf("what stays is of %q", of.Seller)
	}
	g.PutAllBack(pack)
	g.Spend("salt", 3) // the three of Josiah Thorne: the one that stayed is the oldest now
	if of, known := g.BoughtOf("salt"); !known || of.Seller != "Prudence Ward" {
		t.Errorf("the last two are of %q, %v", of.Seller, g.run("salt"))
	}
}

// Worn coats that are mended are like new, and count for the limit too.
func TestGoods_MendedCoatsKeepTheLimit(t *testing.T) {
	var g Goods
	for i := range 11 {
		lot := Lot{Kind: testCoat, Qty: 1}
		if i%2 == 0 {
			lot.Worn = []int{7}
		}
		g.PutBought(lot, fmt.Sprintf("Tailor %d", i), time.Unix(1, 0))
	}
	g.Mend(testCoat)
	if run := g.run(testCoat); g.Count(testCoat) != 11 || len(run) != maxSellers || run[len(run)-1].Bought.Seller != "Tailor 10" {
		t.Errorf("%d coats: %v", g.Count(testCoat), run)
	}
}

// A coat that is worn through in the last minute does not move the next one behind the others.
func TestGoods_TheNextCoatKeepsItsPlace(t *testing.T) {
	var g Goods
	g.PutBought(Lot{Kind: testCoat, Qty: 2}, "Prudence Ward", time.Unix(1, 0))
	g.PutBought(Lot{Kind: testCoat, Qty: 1}, "Josiah Thorne", time.Unix(1, 0))
	if left, spent := g.WearGarment(testCoat, testCoatMinutes, testCoatMinutes); left != 0 || spent != 1 {
		t.Fatalf("%d left and %d gone", left, spent)
	}
	g.Spend(testCoat, 1)
	if of, _ := g.BoughtOf(testCoat); of.Seller != "Josiah Thorne" {
		t.Errorf("the last coat is of %q, want of Josiah Thorne: %v", of.Seller, g.run(testCoat))
	}
}
