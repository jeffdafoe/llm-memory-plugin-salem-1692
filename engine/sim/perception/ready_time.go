package perception

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// ready_time.go — when made-to-order goods would be ready (LLM-688).
//
// A buyer asks a maker "when can I collect them?". The only cue that said how long a
// good takes is "## Your trade", and that one is gone while a batch is in the works.
// Live (2026-12-15): asked for a day for 4 shovels with nails on the fire, the smith
// promised "the fourth morning" on a guess.
//
// The engine does the sum and the maker owns the promise. The sum is written where the
// quantity is known: on his standing offer to make goods, on an offer that would leave
// him owing them, and on an order he has still to make. Where it is not known, "##
// Custom at hand" says how long one takes and what work is already ahead of him.
//
// The sum is what he would do from now on: the batch in the works, then his open orders
// in the order they were taken, then these goods, worked in his posted hours. It does
// not know whether he will work late, step out, or make something for the shelf first.
// That is why the lines say "about", and why readyTimeHint leaves the day to him.

// ReadyTime is when a lot of goods still to be made would be ready.
type ReadyTime struct {
	// When completes "would be ready …": "by about 9 in the morning tomorrow". "" when
	// Lacks is set.
	When string
	// SpeedWhen is the same with the optional inputs named in Speeds (bar iron) for
	// every batch of the lot. "" when he holds enough of them, when the recipe has
	// none, or when they would not change the time as written.
	SpeedWhen string
	Speeds    []string
	// Short names the required inputs that run out before the lot is made, by his earlier
	// orders or by the lot itself.
	Short []string
	// Lacks names the required inputs he has too few of for even one batch, with the batch
	// in the works counted in. Then no time is given: it hangs on when he gets them.
	Lacks []string
	// Units is the size of the lot, and Batches how many batches it takes.
	Units   int
	Batches int
}

// lotGood is one good of a lot and how many of it.
type lotGood struct {
	kind  sim.ItemKind
	units int
}

// maxReadyBatches bounds the sum against an absurd quantity; past it there is no line.
const maxReadyBatches = 1000

// maxReadyWork bounds the sum the same way, in seconds of work: a year of it. It also
// keeps the clock's arithmetic far from overflow.
const maxReadyWork = 365 * 24 * 60 * 60

// maxReadyDays is how far ahead the working hours are walked; past it there is no line.
const maxReadyDays = 60

// reckoner sums a maker's work and turns it into a time of day. Pure over the snapshot.
type reckoner struct {
	snap     *sim.Snapshot
	sellerID sim.ActorID
	seller   *sim.ActorSnapshot
	clock    workClock
}

// newReckoner returns nil for an actor who makes nothing, whose hours or clock are
// unknown, or whose business is too worn to produce at all.
func newReckoner(snap *sim.Snapshot, sellerID sim.ActorID) *reckoner {
	if snap == nil || snap.Recipes == nil {
		return nil
	}
	seller := snap.Actors[sellerID]
	if seller == nil || seller.RestockPolicy == nil || len(seller.RestockPolicy.ProduceEntries()) == 0 {
		return nil
	}
	clock, ok := newWorkClock(snap, sellerID, seller)
	if !ok {
		return nil
	}
	return &reckoner{snap: snap, sellerID: sellerID, seller: seller, clock: clock}
}

// makes reports whether the seller can make kind to order: the accept path's own rule.
func (r *reckoner) makes(kind sim.ItemKind) bool {
	return sim.CommissionableKind(r.snap.Recipes, r.snap.ItemKinds, r.seller.RestockPolicy, kind)
}

// forOffer is the ready time of goods he has been asked for and owes nobody yet: they
// come after every open order. nil when his free stock covers them, or when he cannot
// make what is missing.
func (r *reckoner) forOffer(goods []lotGood) *ReadyTime {
	if r == nil {
		return nil
	}
	toMake := false
	for _, g := range goods {
		if sim.UnreservedStock(r.snap.Orders, r.sellerID, g.kind, r.seller.Inventory[g.kind]) >= g.units {
			continue
		}
		if !r.makes(g.kind) {
			return nil
		}
		toMake = true
	}
	if !toMake {
		return nil
	}
	return r.lot(goods, 0)
}

// forOrder is the ready time of an open order he has still to make something for. The
// orders taken before it come first.
func (r *reckoner) forOrder(o *sim.Order) *ReadyTime {
	if r == nil || o == nil || !r.makes(o.Item) {
		return nil
	}
	return r.lot([]lotGood{{kind: o.Item, units: orderTotalQty(o)}}, o.ID)
}

// lot does the sum for goods that come after the open orders before orderID (after all
// of them for 0).
func (r *reckoner) lot(goods []lotGood, orderID sim.OrderID) *ReadyTime {
	plain := r.sum(goods, orderID, false)
	if plain.over {
		return nil
	}
	ready := &ReadyTime{Batches: plain.lotBatches}
	for _, g := range goods {
		ready.Units += g.units
	}
	if len(plain.lacks) > 0 {
		ready.Lacks = plain.lacks
		return ready
	}
	ready.Short = plain.short
	at, ok := r.clock.finish(plain.lotReadyAt)
	if !ok {
		return nil
	}
	ready.When = r.clock.prose(at)
	if len(plain.slow) > 0 {
		fast := r.sum(goods, orderID, true)
		if at, ok := r.clock.finish(fast.lotReadyAt); ok && !fast.over {
			if when := r.clock.prose(at); when != ready.When {
				ready.SpeedWhen, ready.Speeds = when, plain.slow
			}
		}
	}
	return ready
}

// workSum walks the work in the order it would be done. seconds is work at the base
// rate, the unit CycleDurationSeconds counts in.
type workSum struct {
	snap     *sim.Snapshot
	seller   *sim.ActorSnapshot
	stock    map[sim.ItemKind]int   // what he would hold: goods, and the inputs left
	stockAt  map[sim.ItemKind]int64 // the work after which the last unit of a good came in
	toolUses map[sim.ItemKind]int64 // see spendInputs
	holds    map[sim.ItemKind]int   // stock before any order: what he has, and the batch in the works
	seconds  int64
	batches  int
	over     bool // there is no telling: too much work, or a good he cannot make
	// owed counts the units he can make now for open orders, for the "work ahead" line.
	owed map[sim.ItemKind]int
	// blocked is the rest of those orders, which waits on an input.
	blocked []blockedWork

	// The lot itself.
	lotBatches int
	lotReadyAt int64
	slow       []string // speed inputs that some batch of the lot goes without
	short      []string
	lacks      []string
}

// blockedWork is the part of an earlier order that waits on inputs. Other work need not
// wait with it, but work that wants the same inputs gets them only after.
type blockedWork struct {
	seconds int64
	lacks   []string
}

// sum runs the batch in the works, the open orders before orderID (all for 0), then the
// lot. withSpeed gives every batch of the lot its speed inputs, held or not.
func (r *reckoner) sum(goods []lotGood, orderID sim.OrderID, withSpeed bool) *workSum {
	s := r.workAhead(orderID)
	// What the shelf gives is set aside first, so that no batch of the lot uses it up.
	toMake := make([]int, len(goods))
	for i, g := range goods {
		toMake[i] = s.take(g.kind, g.units)
	}
	for i, g := range goods {
		missing := toMake[i]
		if missing == 0 {
			// On the shelf now, or coming off a batch that comes first.
			s.lotReadyAt = max(s.lotReadyAt, s.stockAt[g.kind])
			continue
		}
		if !r.makes(g.kind) {
			s.over = true // an earlier order used up the stock that covered it
			return s
		}
		recipe := r.snap.Recipes[g.kind]
		batches := s.batchesFor(recipe, missing)
		for n := 0; n < batches && !s.over; n++ {
			if short := inputsShort(r.snap, s.stock, recipe); len(short) > 0 {
				// He never had enough for one, whoever it went to: that is Lacks.
				never := inputsShort(r.snap, s.holds, recipe)
				for _, label := range short {
					s.short = appendOnce(s.short, label)
					if n == 0 && slices.Contains(never, label) {
						s.lacks = appendOnce(s.lacks, label)
					}
				}
				s.unblock()
			}
			for _, label := range s.run(recipe, withSpeed) {
				s.slow = appendOnce(s.slow, label)
			}
		}
		if s.over {
			return s
		}
		s.lotBatches += batches
		s.shelve(g.kind, batches*max(recipe.OutputQty, 1)-missing)
		s.lotReadyAt = s.seconds
	}
	return s
}

// workAhead is what he has to do before a new lot: the batch in the works, and the goods
// still to make for the open orders taken before orderID (for every one when it is 0).
func (r *reckoner) workAhead(orderID sim.OrderID) *workSum {
	s := &workSum{
		snap:     r.snap,
		seller:   r.seller,
		stock:    make(map[sim.ItemKind]int, len(r.seller.Inventory)),
		stockAt:  map[sim.ItemKind]int64{},
		toolUses: map[sim.ItemKind]int64{},
		owed:     map[sim.ItemKind]int{},
	}
	for kind, n := range r.seller.Inventory {
		s.stock[kind] = n
	}
	var open []*sim.Order
	for id, o := range r.snap.Orders {
		if o == nil || o.State != sim.OrderStateReady || o.SellerID != r.sellerID || id == orderID || orderTotalQty(o) <= 0 {
			continue
		}
		if o.GoodsReadyAt != nil {
			// Finished: its goods are set by, whatever its place in the queue.
			s.take(o.Item, orderTotalQty(o))
			continue
		}
		if orderID == 0 || id < orderID {
			open = append(open, o)
		}
	}
	// A batch whose work is done lands on the next produce sweep: goods, and no work.
	if item := r.seller.ProductionItem; item != "" {
		s.work(max(r.seller.ProductionRemainingSeconds, 0))
		s.shelve(item, max(r.seller.ProductionBatchQty, 1))
	}
	s.holds = maps.Clone(s.stock)
	sort.Slice(open, func(i, j int) bool { return open[i].ID < open[j].ID })
	for _, o := range open {
		missing := s.take(o.Item, orderTotalQty(o))
		if missing == 0 || !r.makes(o.Item) {
			continue
		}
		recipe := r.snap.Recipes[o.Item]
		batches, made := s.batchesFor(recipe, missing), 0
		for i := 0; i < batches && !s.over; i++ {
			if lacks := inputsShort(r.snap, s.stock, recipe); len(lacks) > 0 {
				s.blocked = append(s.blocked, blockedWork{seconds: int64(batches-i) * sim.CycleDurationSeconds(recipe), lacks: lacks})
				break
			}
			s.run(recipe, false)
			made += max(recipe.OutputQty, 1)
		}
		if made > 0 {
			s.owed[o.Item] += min(made, missing)
		}
		if made > missing {
			s.shelve(o.Item, made-missing)
		}
	}
	return s
}

// take hands out up to units of a good and returns how many are missing.
func (s *workSum) take(kind sim.ItemKind, units int) int {
	have := min(max(s.stock[kind], 0), units)
	s.put(kind, -have)
	return units - have
}

// shelve puts units of a good into the stores, at the work done so far.
func (s *workSum) shelve(kind sim.ItemKind, units int) {
	s.put(kind, units)
	s.stockAt[kind] = s.seconds
}

// put changes the stock of a good. A tool brings or takes its uses with it.
func (s *workSum) put(kind sim.ItemKind, units int) {
	s.stock[kind] += units
	if uses, counted := s.toolUses[kind]; counted {
		s.toolUses[kind] = max(uses+int64(units)*int64(sim.DurableToolUses(s.snap.ItemKinds, kind)), 0)
	}
}

// work adds seconds of work, and gives up on an amount no maker would live to finish.
func (s *workSum) work(seconds int64) {
	if seconds > maxReadyWork || s.seconds > maxReadyWork-seconds {
		s.over = true
		return
	}
	s.seconds += seconds
}

// batchesFor is how many batches units of a good take.
func (s *workSum) batchesFor(recipe *sim.ItemRecipe, units int) int {
	batchQty := max(recipe.OutputQty, 1)
	batches := units / batchQty
	if units%batchQty != 0 {
		batches++
	}
	if batches > maxReadyBatches-s.batches {
		s.over = true
		return 0
	}
	s.batches += batches
	return batches
}

// run works one batch and spends its inputs. It returns the speed inputs the batch goes
// without; withSpeed has him get those he does not hold.
func (s *workSum) run(recipe *sim.ItemRecipe, withSpeed bool) (slow []string) {
	spendInputs(s.snap, s.seller, s.stock, s.toolUses, recipe)
	seconds := sim.CycleDurationSeconds(recipe)
	for _, sp := range recipe.SpeedInputs {
		if sp.Qty <= 0 || sp.RatePct <= 100 {
			continue
		}
		if s.stock[sp.Item] >= sp.Qty {
			s.stock[sp.Item] -= sp.Qty
		} else if !withSpeed {
			slow = append(slow, itemDisplayLabel(s.snap, sp.Item))
			continue
		}
		seconds = sim.SpeededCycleSeconds(seconds, sp.RatePct)
	}
	s.work(seconds)
	return slow
}

// unblock adds the work of earlier orders that waits on nothing but inputs the lot is
// short of too: when more of those comes, they are served first. All of that work counts,
// and what it makes beyond its order does not, so the time errs late.
func (s *workSum) unblock() {
	s.blocked = slices.DeleteFunc(s.blocked, func(b blockedWork) bool {
		for _, label := range b.lacks {
			if !slices.Contains(s.short, label) {
				return false
			}
		}
		s.work(b.seconds)
		return true
	})
}

func appendOnce(list []string, label string) []string {
	if slices.Contains(list, label) {
		return list
	}
	return append(list, label)
}

// workClock turns an amount of work into the time it is done. Offsets are seconds from
// now; minutes of the day are the village's.
type workClock struct {
	nowMinute  int
	start, end int   // the posted hours; end before start runs past midnight
	stayOpen   int64 // he stays open until this offset today; 0 when he does not
	shutUntil  int64 // he closed early: the end of that day's hours; 0 when he did not
	boostPct   int
	hands      []int64 // when each hired hand now at work is done
	wearPct    int     // a worn business's rate, 100 for a sound one
	snap       *sim.Snapshot
}

func newWorkClock(snap *sim.Snapshot, sellerID sim.ActorID, seller *sim.ActorSnapshot) (workClock, bool) {
	start, end, ok := sim.ShiftWindowBounds(snap, seller)
	if !ok || start == end || snap.LocalMinuteOfDay == nil || ownerBusinessProduceBlocked(snap, sellerID) {
		return workClock{}, false
	}
	c := workClock{nowMinute: *snap.LocalMinuteOfDay, start: start, end: end, boostPct: max(snap.LaborProduceBoostPct, 0), wearPct: 100, snap: snap}
	if t := seller.OpenUntil; t != nil {
		c.stayOpen = max(int64(t.Sub(snap.PublishedAt).Seconds()), 0)
	}
	if t := seller.ClosedUntil; t != nil {
		c.shutUntil = max(int64(t.Sub(snap.PublishedAt).Seconds()), 0)
	}
	for _, o := range snap.LaborLedger {
		if o != nil && o.EmployerID == sellerID && o.State == sim.LaborStateWorking && o.WorkingUntil != nil {
			if until := int64(o.WorkingUntil.Sub(snap.PublishedAt).Seconds()); until > 0 {
				c.hands = append(c.hands, until)
			}
		}
	}
	// The rates produceRateScalePct applies, less the cold sap: a shiver is gone in an
	// hour, so it says nothing about tomorrow.
	if ownerBusinessDegraded(snap, sellerID) && snap.StallDegradedProducePct < 100 {
		c.wearPct = snap.StallDegradedProducePct
	}
	return c, true
}

// rateAt is the percent of the base rate he works at from offset at, and the offset at
// which it next changes (a hired hand's job ends), or until when it does not.
func (c workClock) rateAt(at, until int64) (pct, next int64) {
	pct, next = 100, until
	for _, done := range c.hands {
		if done > at {
			pct += int64(c.boostPct)
			next = min(next, done)
		}
	}
	return max(pct*int64(c.wearPct)/100, 1), next
}

// finish is the offset at which work seconds of work are done, counting only the hours
// he is open. ok is false past maxReadyDays.
func (c workClock) finish(work int64) (int64, bool) {
	need := work * 100 // in seconds at one percent of the base rate
	if need <= 0 {
		return 0, true
	}
	length := int64((c.end-c.start+24*60)%(24*60)) * 60
	from := c.shutUntil
	// spend works through one open spell and reports when the work is done in it.
	spend := func(opens, shuts int64) (int64, bool) {
		from = max(from, opens)
		for from < shuts {
			pct, next := c.rateAt(from, shuts)
			if done := (next - from) * pct; done < need {
				need -= done
				from = next
				continue
			}
			return from + (need+pct-1)/pct, true
		}
		return 0, false
	}
	if at, ok := spend(0, c.stayOpen); ok {
		return at, true
	}
	// Yesterday's hours first: a night shift may still be running.
	for day := int64(-1); day <= maxReadyDays; day++ {
		opens := day*24*60*60 + int64(c.start-c.nowMinute)*60
		if at, ok := spend(opens, opens+length); ok {
			return at, true
		}
	}
	return 0, false
}

// prose names the moment at an offset the way a villager promises it, rounded up so that
// the goods are there by then: "by about 3:15 in the afternoon today", "by about 9 in the
// morning tomorrow".
func (c workClock) prose(at int64) string {
	const dayLen = 24 * 60 * 60
	// Seconds from this day's midnight. Work that ends at midnight ends that day.
	t := int64(c.nowMinute)*60 + at
	day := max(t-1, 0) / dayLen
	step := int64(15 * 60)
	if day > 0 {
		step = 30 * 60
	}
	t = (t + step - 1) / step * step
	clock := "by about " + sim.ClockHourProse(int(t%dayLen/60))
	switch {
	case day == 0:
		return clock + " today"
	case day == 1:
		return clock + " tomorrow"
	case day == 2:
		return clock + " the day after tomorrow"
	case day < 7 && !c.snap.LocalDateUTC.IsZero():
		return fmt.Sprintf("%s on %s, %d days from now", clock, c.snap.LocalDateUTC.AddDate(0, 0, int(day)).Weekday(), day)
	default:
		return fmt.Sprintf("in about %d days", day)
	}
}

// clause closes the line of an offer or an order: "; by your working hours the last of them
// would be ready by about 8 in the morning the day after tomorrow, or by about 9 in the
// morning tomorrow with bar iron for every one". "" for nil.
func (r *ReadyTime) clause() string {
	if r == nil {
		return ""
	}
	them, last, every := "them", "the last of them", " for every one"
	if r.Units == 1 {
		them, last = "it", "it"
	}
	if len(r.Lacks) > 0 {
		return fmt.Sprintf("; you've no %s to make %s with yet", missingInputsPhrase(r.Lacks), them)
	}
	if r.Batches <= 1 {
		every = ""
	}
	s := fmt.Sprintf("; by your working hours %s would be ready %s", last, r.When)
	if r.SpeedWhen != "" {
		s += fmt.Sprintf(", or %s with %s%s", r.SpeedWhen, joinGoods(r.Speeds), every)
	}
	if len(r.Short) > 0 {
		s += fmt.Sprintf(", once you have more %s than you hold now", joinGoods(r.Short))
	}
	return s
}

// makingPhrase is how long one of a made-to-order good takes, for the maker's list of
// goods: "about 4 hours of work each, or about 2 hours with bar iron". "" when unknown.
func makingPhrase(snap *sim.Snapshot, seller *sim.ActorSnapshot, kind sim.ItemKind) string {
	recipe := snap.Recipes[kind]
	slow := sim.CycleDurationSeconds(recipe)
	if slow <= 0 {
		return ""
	}
	fast, held := slow, true
	var speeds []string
	for _, sp := range recipe.SpeedInputs {
		if sp.Qty <= 0 || sp.RatePct <= 100 {
			continue
		}
		fast = sim.SpeededCycleSeconds(fast, sp.RatePct)
		speeds = append(speeds, itemDisplayLabel(snap, sp.Item))
		held = held && seller.Inventory[sp.Item] >= sp.Qty
	}
	lot := " each"
	if recipe.OutputQty > 1 {
		lot = fmt.Sprintf(" for %d", recipe.OutputQty)
	}
	switch {
	case len(speeds) == 0:
		return fmt.Sprintf("about %s of work%s", sim.HumanizeWorkDuration(slow), lot)
	case held:
		return fmt.Sprintf("about %s of work%s while your %s lasts, about %s without", sim.HumanizeWorkDuration(fast), lot, joinGoods(speeds), sim.HumanizeWorkDuration(slow))
	default:
		return fmt.Sprintf("about %s of work%s, or about %s with %s", sim.HumanizeWorkDuration(slow), lot, sim.HumanizeWorkDuration(fast), joinGoods(speeds))
	}
}

// aheadPhrase is the work he has before any new order, for "## Custom at hand": "about 8
// hours and a quarter of it: the batch of nails in the works, and the 2 shovels you still
// owe on orders". "" when there is none.
func (r *reckoner) aheadPhrase() string {
	if r == nil {
		return ""
	}
	s := r.workAhead(0)
	if s.over || s.seconds <= 0 {
		return ""
	}
	var parts []string
	if item := r.seller.ProductionItem; item != "" && r.seller.ProductionRemainingSeconds > 0 {
		parts = append(parts, "the batch of "+sanitizeInline(shortageGoodLabel(r.snap.ItemKinds[item], string(item)))+" in the works")
	}
	kinds := make([]sim.ItemKind, 0, len(s.owed))
	for kind := range s.owed {
		kinds = append(kinds, kind)
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
	owed := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		noun := sanitizeInline(orderCountNoun(r.snap, kind, s.owed[kind]))
		if n := s.owed[kind]; n > 1 {
			noun = fmt.Sprintf("%d %s", n, noun)
		}
		owed = append(owed, noun)
	}
	if len(owed) > 0 {
		parts = append(parts, "the "+joinPhrases(owed)+" you still owe on orders")
	}
	return fmt.Sprintf("about %s of it: %s", sim.HumanizeWorkDuration(s.seconds), strings.Join(parts, ", and "))
}

// readyTimeHint follows the sections that give a ready time. Without it the model is
// expected to repeat the reckoned time every time, and the maker's character goes out of
// the answer.
const readyTimeHint = "The ready times above count the work already ahead of you and the hours you keep. The day you promise is yours to name: sooner if you mean to work late, later if you would be sure of it.\n\n"

// showsReadyTime reports whether any section of the prompt gives a ready time.
func showsReadyTime(p *Payload) bool {
	for _, sf := range p.PayOfferShortfalls {
		if sf.Ready != nil && sf.Ready.When != "" {
			return true
		}
	}
	for _, q := range p.StandingQuotesFromMe {
		if q.Ready != nil && q.Ready.When != "" {
			return true
		}
	}
	for _, o := range p.PendingDeliveriesFromMe {
		if o.Ready != nil && o.Ready.When != "" {
			return true
		}
	}
	return false
}
