package sim

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// court_reads.go — the world reads behind the magistrate's tools (LLM-695).
// Each is a Command so it reads live state on the world goroutine; none writes.
// The durable record (agent_action_log) is read off the world goroutine by the
// court runner (engine/sim/court) through the action-log repo.

// CourtRosterEntry is one villager as the court knows them.
type CourtRosterEntry struct {
	ID     ActorID
	Name   string
	Role   string
	Work   string
	Home   string
	Player bool
}

// CourtSessionInfo is what a session opens with.
type CourtSessionInfo struct {
	Case     *CourtCase
	Roster   []CourtRosterEntry
	Location *time.Location
	Sitting  string
	// ItemKinds is the item catalog, for the names of the goods in the record. It is the
	// one map of the world and not a copy: a change of the catalog puts in a new map
	// (World.ItemKinds), so the session can read this one from its own goroutine.
	ItemKinds map[ItemKind]*ItemKindDef
}

// CourtSessionContext returns the case and the village roster for a session.
func CourtSessionContext(caseID CourtCaseID) Command {
	return Command{Fn: func(w *World) (any, error) {
		c := w.CourtCases[caseID]
		if c == nil {
			return nil, fmt.Errorf("court: unknown case %q", caseID)
		}
		info := CourtSessionInfo{
			Case:      c.Clone(),
			Location:  worldLocation(w),
			Sitting:   CourtSittingPhrase(w.Settings.CourtSittingTime),
			ItemKinds: w.ItemKinds,
		}
		for _, a := range w.Actors {
			if a == nil || !courtCanHear(a) {
				continue
			}
			e := CourtRosterEntry{ID: a.ID, Name: a.DisplayName, Role: a.Role, Player: a.Kind == KindPC}
			if s := w.Structures[a.WorkStructureID]; s != nil {
				e.Work = s.DisplayName
			}
			if s := w.Structures[a.HomeStructureID]; s != nil {
				e.Home = s.DisplayName
			}
			info.Roster = append(info.Roster, e)
		}
		sort.Slice(info.Roster, func(i, j int) bool { return info.Roster[i].Name < info.Roster[j].Name })
		return info, nil
	}}
}

// CourtVillager resolves a name the magistrate gave to a villager.
type CourtVillager struct {
	ID   ActorID
	Name string
}

// CourtResolveVillager resolves a villager by name (the filing rules: exact,
// then a unique name ending with the given words).
func CourtResolveVillager(name string) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, err := courtResidentByName(w, name)
		if err != nil {
			return nil, err
		}
		return CourtVillager{ID: a.ID, Name: a.DisplayName}, nil
	}}
}

// CourtFindVillager is CourtResolveVillager for a name that can also be a traveler's
// (LLM-1505): when no villager has it, the answer is an empty CourtVillager and no error.
func CourtFindVillager(name string) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, err := findCourtResident(w, name)
		if err != nil {
			return nil, err
		}
		if a == nil {
			return CourtVillager{}, nil
		}
		return CourtVillager{ID: a.ID, Name: a.DisplayName}, nil
	}}
}

// CourtTravelersNamed picks from names, the travelers in the record, those that the asked
// name fits. A traveler is written as "<name> the <trade>", and the court asks for the
// man: "Asa Larkin". The passes are those of a villager's name: the whole name, with or
// without the trade, and only when nobody has it, a name that ends with the given words
// ("Larkin").
//
// One man can have several names here, because his trade is the errand of each visit. men
// is how many different men the names are of. Two is only possible in the last pass, and
// the caller must not choose between them.
func CourtTravelersNamed(names []string, asked string) (found []string, men int) {
	needle := strings.ToLower(strings.TrimSpace(asked))
	if needle == "" {
		return nil, 0
	}
	passes := []func(full, man string) bool{
		func(full, _ string) bool { return full == needle },
		func(_, man string) bool { return man == needle },
		func(_, man string) bool { return strings.HasSuffix(man, " "+needle) },
	}
	for _, fits := range passes {
		different := map[string]bool{}
		for _, name := range names {
			man := strings.ToLower(personaNameFromDisplayName(name))
			if fits(strings.ToLower(name), man) {
				found = append(found, name)
				different[man] = true
			}
		}
		if len(found) > 0 {
			return found, len(different)
		}
	}
	return nil, 0
}

// CourtOpenOrdersBetween describes the orders still open between two villagers
// right now, both ways (LLM-1266). The durable record holds each payment and
// each handover but not which order a handover was for, nor that an open order
// gives its coin back on its own when it runs out — so without this the court
// can count an order twice, or order a payment the order's lapse then pays
// again. Each line gives the order's number, what was paid, what is still owed,
// when the order runs out and what happens then, and whether a pay ruling can
// end it (courtCanEndOrder, the same test ApplyCourtRuling applies to the
// orders named in ends_orders). A room booking is left out: no ruling ends one.
// The wages still unpaid between the two follow (LLM-1536).
func CourtOpenOrdersBetween(a, b ActorID) Command {
	return Command{Fn: func(w *World) (any, error) {
		loc := worldLocation(w)
		var open []*Order
		for _, o := range w.Orders {
			if o == nil || o.State != OrderStateReady || itemHasCapability(w, o.Item, "lodging") {
				continue
			}
			if (o.SellerID == a && o.BuyerID == b) || (o.SellerID == b && o.BuyerID == a) {
				open = append(open, o)
			}
		}
		sort.Slice(open, func(i, j int) bool {
			if !open[i].CreatedAt.Equal(open[j].CreatedAt) {
				return open[i].CreatedAt.Before(open[j].CreatedAt)
			}
			return open[i].ID < open[j].ID
		})
		name := func(id ActorID) string {
			if x := w.Actors[id]; x != nil {
				return x.DisplayName
			}
			return string(id)
		}
		wages := courtUnpaidWagesText(w, a, b, loc)
		if len(open) == 0 {
			return fmt.Sprintf("No order is open between %s and %s now.", name(a), name(b)) + wages, nil
		}
		var lines []string
		for _, o := range open {
			lines = append(lines, "- "+courtOpenOrderLine(w, o, name(o.BuyerID), name(o.SellerID), loc))
		}
		return fmt.Sprintf("Orders still open between %s and %s now:\n%s", name(a), name(b), strings.Join(lines, "\n")) + wages, nil
	}}
}

func courtOpenOrderLine(w *World, o *Order, buyer, seller string, loc *time.Location) string {
	var b strings.Builder
	goods := inputCountPhrase(w, o.Item, o.Qty*max(len(o.ConsumerIDs), 1))
	paid := orderAmountPaidAtAccept(o)
	fmt.Fprintf(&b, "Order %d. On %s, %s ordered %s from %s and paid %s", o.ID, o.CreatedAt.In(loc).Format("Jan 2, 3:04 PM"), buyer, goods, seller, coinCount(paid))
	if due := orderBalanceDue(o); due > 0 {
		fmt.Fprintf(&b, " of the %s agreed; the other %s are due when they are handed over", coinCount(o.Amount), coinCount(due))
	}
	b.WriteString(". Not yet handed over.")
	if o.CartFee > 0 {
		// LLM-1578: the order holds the coins, not the seller.
		fmt.Fprintf(&b, " The ox cart is to bring it, and %s has the coins only then; if it has not come by %s, all of them go back to %s on their own.",
			seller, o.ExpiresAt.In(loc).Format("Jan 2, 3:04 PM"), buyer)
	} else if !o.ExpiresAt.IsZero() {
		at := o.ExpiresAt.In(loc).Format("Jan 2, 3:04 PM")
		if orderBalanceDue(o) > 0 && !isWrightServiceOrder(w, o) {
			fmt.Fprintf(&b, " If it is not handed over by %s, the order ends: the %s go back to %s, unless the goods were ready and %s did not come for them, and then %s keeps them.",
				at, coinCount(paid), buyer, buyer, seller)
		} else {
			fmt.Fprintf(&b, " If it is not handed over by %s, the order ends and the %s go back to %s on their own, as far as %s's purse holds them.",
				at, coinCount(paid), buyer, seller)
		}
	}
	if courtCanEndOrder(w, o, o.SellerID, o.BuyerID) {
		fmt.Fprintf(&b, " A ruling that %s pay %s can end this order: name order %d in ends_orders, and then nothing more is owed on it and no coin goes back on it, so the sum must cover the %s paid on it.", seller, buyer, o.ID, coinCount(paid))
	} else {
		b.WriteString(" The work on it is under way right now, so no ruling can end it.")
	}
	return b.String()
}

// CourtPurse describes what a villager holds right now.
func CourtPurse(name string) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, err := courtResidentByName(w, name)
		if err != nil {
			return nil, err
		}
		var goods []string
		owned := Owned(w, a)
		kinds := make([]ItemKind, 0, len(owned))
		for k, q := range owned {
			if q > 0 {
				kinds = append(kinds, k)
			}
		}
		sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
		for _, k := range kinds {
			goods = append(goods, inputCountPhrase(w, k, owned[k]))
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s holds %s right now", a.DisplayName, coinCount(a.Coins))
		if len(goods) == 0 {
			b.WriteString(" and no goods.")
		} else {
			b.WriteString(", and these goods: " + strings.Join(goods, ", ") + ".")
		}
		b.WriteString(" This is what is held now; it says nothing of what was held before.")
		return b.String(), nil
	}}
}

// CourtGoodsLookup says whether a thing exists in the village's goods at all,
// and who holds any now. The village's goods are a fixed catalog; a thing named
// in talk that is not in it has never been made, bought, held or taken by
// anyone.
func CourtGoodsLookup(name string) Command {
	return Command{Fn: func(w *World) (any, error) {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, ModelFacingError{Msg: "name the thing to look up."}
		}
		kind, ok := resolveItemKind(w, name)
		def := w.ItemKinds[kind]
		if !ok || def == nil {
			return fmt.Sprintf("There is no such thing as %q among the village's goods. No one in the village has ever made, bought, sold, held or carried one — it does not exist here.", name), nil
		}
		label := def.DisplayLabel
		if label == "" {
			label = string(kind)
		}
		type holder struct {
			name string
			qty  int
		}
		var holders []holder
		for _, a := range w.Actors {
			if a == nil || !courtCanHear(a) {
				continue
			}
			if q := OwnedQty(w, a, kind); q > 0 {
				holders = append(holders, holder{a.DisplayName, q})
			}
		}
		sort.Slice(holders, func(i, j int) bool { return holders[i].name < holders[j].name })
		var b strings.Builder
		fmt.Fprintf(&b, "%q is among the village's goods.", label)
		if len(holders) == 0 {
			b.WriteString(" No villager holds any right now.")
		} else {
			parts := make([]string, 0, len(holders))
			for _, h := range holders {
				parts = append(parts, fmt.Sprintf("%s (%s)", h.name, inputCountPhrase(w, kind, h.qty)))
			}
			b.WriteString(" Held right now by: " + strings.Join(parts, ", ") + ".")
		}
		return b.String(), nil
	}}
}

// CourtEarlierRulings returns the court's rulings on matters a villager was
// party to or brought, oldest first.
func CourtEarlierRulings(name string) Command {
	return Command{Fn: func(w *World) (any, error) {
		a, err := courtResidentByName(w, name)
		if err != nil {
			return nil, err
		}
		var out []*CourtCase
		for _, c := range w.CourtCases {
			if c != nil && c.Status == CourtCaseStatusRuled && c.Involves(a.ID) {
				out = append(out, c.Clone())
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].RuledAt.Before(out[j].RuledAt) })
		return out, nil
	}}
}
