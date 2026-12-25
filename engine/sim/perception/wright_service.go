package perception

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// wright_service.go — LLM-1092 perception for the wright's two sold services,
// equipment service and business repair, both bought where wright and owner
// meet and done later on site as a timed job (sim/wright_service.go holds the
// mechanism). This file has the helpers both sides share and the owner-side
// business-repair cue; the wright-side rounds live in equipment_service.go.
//
// The tool–cue lockstep (GUIDELINES "Scenes, not stats"): while the village has
// a wright and a business is worn between the repair and degrade thresholds,
// StartRepair refuses its owner and any hired hand, so the owner's "## Your
// business" repair cue (and its repair tool) is replaced by the cue below,
// which sends the work to the wright instead.

// wrightSettings is the WorldSettings subset the sim's due predicates and job lengths read,
// built from the snapshot's copies of those settings, so perception asks
// exactly the question the sale and job gates ask.
func wrightSettings(snap *sim.Snapshot) sim.WorldSettings {
	return sim.WorldSettings{
		EquipmentServiceDueThreshold: snap.EquipmentServiceDueThreshold,
		StallWearRepairThreshold:     snap.StallWearRepairThreshold,
		StallWearDegradeThreshold:    snap.StallWearDegradeThreshold,
		StallNailsPerRepair:          snap.StallNailsPerRepair,
		StallBoardsPerRepair:         snap.StallBoardsPerRepair,

		EquipmentServiceDurationSeconds: snap.EquipmentServiceDurationSeconds,
		StallRepairDurationSeconds:      snap.StallRepairDurationSeconds,
	}
}

// snapVillageWrightID is the village's wright on the snapshot ("" when none) —
// the same resolver the engine's repair block reads (sim.VillageWrightID).
func snapVillageWrightID(snap *sim.Snapshot) sim.ActorID {
	return sim.VillageWrightID(snap.VillageObjects, func(id sim.ActorID) (sim.StructureID, bool) {
		a := snap.Actors[id]
		if a == nil {
			return "", false
		}
		return a.WorkStructureID, true
	})
}

// repairIsWrightsWork reports whether this worn business's repair is the
// wright's paid work right now (sim.RepairReservedForWright on the snapshot):
// the village has a wright, the business is worn into the window between the
// repair and degrade thresholds, and it is not a wright's own workshop.
func repairIsWrightsWork(snap *sim.Snapshot, stall *sim.VillageObject) bool {
	if snap == nil || stall == nil {
		return false
	}
	return sim.RepairReservedForWright(stall, snap.StallWearRepairThreshold, snap.StallWearDegradeThreshold, snapVillageWrightID(snap) != "")
}

// serviceItemKind resolves the catalog kind carrying a wright capability — the
// exact name a pay_with_item imperative must use — and its retail price.
// Catalog-driven (no hardcoded name); deterministic by lowest name if an
// operator ever tags two kinds the same way.
func serviceItemKind(snap *sim.Snapshot, capability string) (sim.ItemKind, int) {
	var kind sim.ItemKind
	price := 0
	for name, def := range snap.ItemKinds {
		if def == nil || !def.HasCapability(capability) {
			continue
		}
		// An item that carries both capabilities resolves as equipment service
		// (sim.WrightServiceOf), so it is never the repair item.
		if capability == sim.CapabilityBusinessRepair && def.HasCapability(sim.CapabilityEquipmentService) {
			continue
		}
		if kind != "" && name >= kind {
			continue
		}
		kind = name
		price = 0
		if r := snap.Recipes[name]; r != nil {
			price = r.RetailPrice
		}
	}
	return kind, price
}

// openServiceOrdersFor returns the buyer's open (Ready) service orders of this
// capability, lowest id first. The sale gate allows one per service per buyer,
// so this is normally zero or one.
func openServiceOrdersFor(snap *sim.Snapshot, buyerID sim.ActorID, capability string) []*sim.Order {
	var out []*sim.Order
	for _, o := range snap.Orders {
		if o == nil || o.State != sim.OrderStateReady || o.BuyerID != buyerID {
			continue
		}
		svc, ok := sim.WrightServiceOf(snap.ItemKinds, o.Item)
		if !ok || svc.Capability != capability {
			continue
		}
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// isWrightServiceOrderSnap reports whether an order is for one of the wright's
// services — the orders his job list carries instead of "## Orders to deliver".
func isWrightServiceOrderSnap(snap *sim.Snapshot, o *sim.Order) bool {
	if snap == nil || o == nil {
		return false
	}
	_, ok := sim.WrightServiceOf(snap.ItemKinds, o.Item)
	return ok
}

// coPresentWright returns the wright sharing the subject's huddle, if any, and
// not already on an odd-job contract with the subject (LLM-651: a wright on a
// job for this owner is not here to be paid for a service), nor at a timed job
// (LLM-1491: he may not answer, so the owner is not told to ask him his rate).
func coPresentWright(snap *sim.Snapshot, actorID sim.ActorID, members []HuddleMember) (string, sim.ActorID) {
	for _, m := range members {
		ms := snap.Actors[m.ID]
		if ms == nil || m.ID == actorID || m.SourceActivityNoAnswer {
			continue
		}
		if !sim.ActorIsWright(snap.VillageObjects, ms.WorkStructureID, m.ID) {
			continue
		}
		if liveLaborBetween(snap, m.ID, actorID) {
			continue
		}
		return m.DisplayName, m.ID
	}
	return "", ""
}

// bookedWith resolves the wright's name and the balance still owed on an open
// order, for the owner-side "it is in hand" line.
func bookedWith(snap *sim.Snapshot, o *sim.Order) (string, int) {
	name := string(o.SellerID)
	if a := snap.Actors[o.SellerID]; a != nil && a.DisplayName != "" {
		name = a.DisplayName
	}
	return name, sim.OrderBalanceDue(o)
}

// wrightAtWork reports whether the wright is at this order's job now: a live
// window of the service's own kind at the buyer's business.
func wrightAtWork(snap *sim.Snapshot, o *sim.Order) bool {
	svc, ok := sim.WrightServiceOf(snap.ItemKinds, o.Item)
	wright := snap.Actors[o.SellerID]
	business := sim.OwnedWearableStall(snap.VillageObjects, o.BuyerID)
	if !ok || wright == nil || business == nil {
		return false
	}
	return wright.SourceActivityKind == svc.Activity && wright.SourceActivityObjectID == business.ID
}

// BusinessRepairServiceView is the owner-side cue for a worn business whose
// repair is the wright's paid work (LLM-1092 decision 2). It replaces the
// owner's own "## Your business" repair cue in that window, and like the
// equipment cue it renders wherever the owner is: the deal is struck where the
// owner and the wright meet, not at the business.
type BusinessRepairServiceView struct {
	Pay PayAvailability // whether the subject can call pay_with_item this turn (LLM-1007, see RestockingView)

	// Business is the worn business's display name.
	Business string
	// WrightName / WrightID: the co-present wright, "" when none — the cue then
	// stays a standing fact with no imperative. WrightID also drops him from the
	// hire list, as the equipment cue does (LLM-651).
	WrightName string
	WrightID   sim.ActorID
	// ServiceItem is the catalog kind the pay imperative names.
	ServiceItem sim.ItemKind
	// BookedWith is the wright the owner has already paid for the repair (an
	// open order), "" when none. Booked wins over the pay imperative: a second
	// payment for the same job is refused, and the owner has nothing to do.
	BookedWith string
	// BalanceDue is what is still owed on a deposit order, taken from the
	// owner's purse when the work is done.
	BalanceDue int
	// AtWork: the wright they paid is at the job now (LLM-1491).
	AtWork bool
}

// buildBusinessRepairService returns the owner-side repair cue when the
// subject owns a business whose repair is the wright's work right now, else
// nil. Resident keepers only — a visitor owns nothing here.
func buildBusinessRepairService(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, members []HuddleMember) *BusinessRepairServiceView {
	if snap == nil || actorSnap == nil || actorSnap.VisitorState != nil {
		return nil
	}
	stall := sim.OwnedWearableStall(snap.VillageObjects, actorID)
	if !repairIsWrightsWork(snap, stall) {
		return nil
	}
	kind, _ := serviceItemKind(snap, sim.CapabilityBusinessRepair)
	if kind == "" {
		// No repair item in the catalog: the owner could not buy the service,
		// and the engine still refuses his own repair. Nothing purchasable to
		// cue; the bystander line and the degrade way out still stand.
		return nil
	}
	v := &BusinessRepairServiceView{
		Business:    resolveDwellPinLabel(snap, stall.ID),
		ServiceItem: kind,
	}
	if orders := openServiceOrdersFor(snap, actorID, sim.CapabilityBusinessRepair); len(orders) > 0 {
		v.BookedWith, v.BalanceDue = bookedWith(snap, orders[0])
		v.AtWork = wrightAtWork(snap, orders[0])
		return v
	}
	v.WrightName, v.WrightID = coPresentWright(snap, actorID, members)
	return v
}

// renderBusinessRepairService writes the owner-side "## Repairs to your
// business" cue. Its own header, not "## Your business": that one is the
// owner's at-the-business repair cue (and the repair tool rides it), while this
// renders wherever the owner is and offers no tool. buildStallRepair stands
// down in this window, so the two never render together.
func renderBusinessRepairService(b *strings.Builder, v *BusinessRepairServiceView) {
	if v == nil {
		return
	}
	name := sanitizeInline(v.Business)
	if name == "" {
		name = "place of business"
	}
	b.WriteString("## Repairs to your business\n")
	fmt.Fprintf(b, "Your %s is showing hard use and needs mending — that is the wright's trade here, not yours.", name)
	if v.BookedWith != "" {
		wright := sanitizeInline(v.BookedWith)
		if v.AtWork {
			fmt.Fprintf(b, " It is in hand: you have paid %s, who is mending it now — there is nothing for you to do on it.", wright)
		} else {
			fmt.Fprintf(b, " It is in hand: you have paid %s, who will come and mend it — you need not be there.", wright)
		}
		if v.BalanceDue > 0 {
			fmt.Fprintf(b, " The %s still owed will be taken from your purse when the work is done — as much of it as you have then.", coinsPhrase(v.BalanceDue))
		}
		b.WriteString("\n\n")
		return
	}
	if v.WrightName != "" && v.Pay != PayAvailable {
		// LLM-1007 / code_review: no pay call on a turn the tool is withheld.
		wright := sanitizeInline(v.WrightName)
		fmt.Fprintf(b, " %s is here now. The rate is his to name; if you have not heard it, ask him (speak).\n\n", wright)
		return
	}
	if v.WrightName != "" {
		wright := sanitizeInline(v.WrightName)
		// The same shape as the equipment cue's imperative (LLM-984): no figure,
		// the rate is the wright's to name, and the owner waits for it.
		fmt.Fprintf(b, " %s is here now — have him see to it. The rate is his to name. If you have not heard his rate, ask him (speak) and wait for his answer. Once he has named it, pay that rate: pay_with_item (seller \"%s\", item \"%s\", qty 1, consume_now false, the rate he named as the coins in amount).\n\n", wright, wright, v.ServiceItem)
		return
	}
	b.WriteString(" It will keep until the wright calls.\n\n")
}

// serviceOrderWork is the short "what the job is" phrase an order line names:
// "mend the Blacksmith" / "service the bellows and anvil at the Blacksmith".
// The business is the buyer's own wearable business; "" when it cannot be
// resolved (the order line then falls back to the item).
func serviceOrderWork(snap *sim.Snapshot, o *sim.Order) string {
	svc, ok := sim.WrightServiceOf(snap.ItemKinds, o.Item)
	if !ok {
		return ""
	}
	obj := sim.OwnedWearableStall(snap.VillageObjects, o.BuyerID)
	if obj == nil {
		return ""
	}
	name := sanitizeInline(resolveDwellPinLabel(snap, obj.ID))
	if svc.Capability == sim.CapabilityBusinessRepair {
		return "mend " + sim.WithDefiniteArticle(name)
	}
	return fmt.Sprintf("service the %s at %s", equipmentGearPhrase(obj), sim.WithDefiniteArticle(name))
}

// serviceHoursLeft is how many whole hours (rounded up) a service order has
// before it lapses and refunds the owner; 0 when there is no deadline or no
// render clock, or it has passed. The service window is a day, so the minute
// count the goods-order expiry clause prints ("1380 minutes") would be noise.
func serviceHoursLeft(deadline, now time.Time) int {
	if deadline.IsZero() || now.IsZero() {
		return 0
	}
	d := deadline.Sub(now)
	if d <= 0 {
		return 0
	}
	return int((d + time.Hour - 1) / time.Hour)
}

// hoursPhrase renders an hour count as prose: "an hour", "3 hours".
func hoursPhrase(h int) string {
	if h == 1 {
		return "an hour"
	}
	return fmt.Sprintf("%d hours", h)
}

// materialPlural is the plural noun for a job's material ("whetstones",
// "nails"): the catalog's plural label, else the kind with an "s" — every
// material the wright draws is a countable good.
func materialPlural(snap *sim.Snapshot, kind sim.ItemKind) string {
	if def := snap.ItemKinds[kind]; def != nil {
		if n := def.CountNoun(2); n != "" {
			return n
		}
	}
	return string(kind) + "s"
}
