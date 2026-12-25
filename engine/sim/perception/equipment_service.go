package perception

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// equipment_service.go — LLM-648 perception, both sides of the wright's trade.
//
// OWNER side ("## Your equipment"): a keeper whose owned business has accrued
// EquipmentUse past the due threshold gets a tiered scene line — due, then
// long-past-due at the accrual cap — and, when a wright shares the huddle, the
// act-now imperative naming pay_with_item. Silence below the threshold is the
// common case (the felt-needs posture: the quietest tier is still a line, but
// not-due is not a tier).
//
// WRIGHT side ("## The wright's rounds"): since LLM-1092 every service sale is
// an open order done later on site, so the rounds carry two things. First the
// work he has been paid for — each open order, where it is done and what it
// takes — with the one next step: start the job where he stands (the
// service_equipment or repair tool), buy what a job lacks, or walk to the job.
// Second the call: the due business he could sell to next (equipment due, or
// worn into the window where its repair is his trade), as the speak imperative
// to offer when its owner shares his huddle, or a walk-to with a bearing when
// he has no paid work waiting. The owner's own cue carries the pay_with_item;
// the wright's job is to show up and name his rate — the two cues split the
// deal the way the trader-visit cue splits the factor's. A missing stone no
// longer stops the rounds (LLM-1092): he takes the job first and buys the stone
// with what the job pays.
//
// The RATE is the wright's to name (LLM-984). His cue carries what the stone
// cost him and a cost-anchored ask; the owner's cue names no figure and pays
// what he names. Before LLM-984 the owner's page quoted the catalog retail
// ("his rate is about 10") while the wright's page gave no number at all, so
// the owner set the price and the wright accepted it — live, Lewis sold the
// service at or under the price of the stone it consumed and reached 0 coins.
//
// Slice 1 gates nothing: no penalty rides the counter, so both cues are pure
// steering (the LLM-648 observe-compliance decision).

// EquipmentServiceView is the owner-side cue: the subject's own business is
// due for the wright's service.
type EquipmentServiceView struct {
	Pay PayAvailability // whether the subject can call pay_with_item this turn (LLM-1007, see RestockingView)

	// Business is the owned structure's display name; Gear the per-business
	// diegetic phrase ("the millstones", "the bellows and anvil").
	Business string
	Gear     string
	// Overdue is true at the accrual cap — the counter has stopped counting
	// and the scene should stop being polite.
	Overdue bool
	// WrightName is the co-present wright's display name; "" = no wright in
	// the huddle, so the cue stays a standing fact with no imperative.
	// WrightID is the same actor by id, for the labor cues that step aside
	// for him (LLM-651).
	WrightName string
	WrightID   sim.ActorID
	// ServiceItem is the catalog kind the imperative names (resolved by
	// capability, not hardcoded). The view carries no price on purpose
	// (LLM-984): the rate is the wright's to name, and a catalog figure here
	// had the owner offering it before the wright spoke.
	ServiceItem sim.ItemKind
	// BookedWith is the wright the owner has already paid for the service (an
	// open order, LLM-1092), "" when none; BalanceDue is what is still owed on a
	// deposit order, taken from the owner's purse when the work is done. Booked
	// wins over the pay imperative: the job is in hand and a second payment for
	// it is refused.
	BookedWith string
	BalanceDue int
	// AtWork: the wright they paid is at the job now (LLM-1491).
	AtWork bool
}

// WrightRoundsView is the wright-side cue: the work he has been paid for, the
// one next step on it, and where the trade wants him next.
type WrightRoundsView struct {
	Pay PayAvailability // whether the subject can call pay_with_item this turn (LLM-1007, see RestockingView)

	// Jobs are his open service orders, lowest id first (LLM-1092).
	Jobs []WrightJobView
	// Start is the job he can start right where he stands, with what it takes
	// in hand — the one signal that offers the service_equipment / repair tool
	// (handlers/tool_gating.go), so tool and cue cannot drift. Nil otherwise.
	Start *WrightJobView
	// Short is the buy steer for the first job whose stone or nails he lacks
	// (the LLM-717 resupply, generalized to both materials). Nil when a job
	// starts here, every job has what it takes or waits (WaitsFor), or there
	// are no jobs.
	Short *WrightMaterialBuyView
	// WalkTo is the job to walk to when nothing starts here and nothing is
	// short: the first job he is not standing at. Nil otherwise.
	WalkTo *WrightJobView
	// Call is the due business he could sell to next. Nil when nothing is due,
	// or when he has paid work waiting and that owner is not here (he does the
	// paid work before he walks off to sell more).
	Call *WrightCallView
	// AlsoHere are the other owners in his huddle whose business is due for
	// his work, after Call (LLM-1255). Set only when Call's owner is here too.
	AlsoHere []*WrightCallView
}

// WrightJobView is one open service order as the wright sees it.
type WrightJobView struct {
	OrderID sim.OrderID
	// Repair is true for a business repair (done at the business, from outside
	// or within); false for equipment service (done inside).
	Repair bool
	// OwnerName, Business (the label; also the move_to destination) and Gear
	// (equipment only) name the job.
	OwnerName string
	Business  string
	Gear      string
	// Material is what the job draws when it lands; Need the units, Have what
	// he holds; Noun the count-aware noun for Need ("whetstone", "nails"). A job
	// that takes more than one thing (a repair with boards, LLM-1528) has here the
	// first that he is short of, or its first, and Takes is all of it: "5 nails and
	// 2 boards". So Have >= Need means that he has everything.
	Material sim.ItemKind
	Need     int
	Have     int
	Noun     string
	Takes    string
	// BalanceDue is what the owner still owes on a deposit order, taken from
	// his purse when the job lands.
	BalanceDue int
	// HoursLeft is how long before the order lapses and the owner's money
	// goes back (rounded-up hours; 0 when unknown).
	HoursLeft int
	// Here: he stands where this job is done.
	Here bool
	// Walk is the bearing phrase to the business ("a fair walk east"); "" when
	// he is there or the bearing does not resolve.
	Walk string
	// WaitsFor is the job he has promised that begins before this work would
	// end: the work is neither started nor walked to until that is done
	// (LLM-1522). Nil when it fits.
	WaitsFor *BookedJobView
}

// WrightMaterialBuyView is the buy steer for the stone or nails a job lacks —
// the LLM-717 NoStone arm, generalized. It resolves suppliers by the same
// seller rule the nail and shovel buy cues and "## Restocking" run
// (findItemVendors / coPresentSellerForItem), so it can never name a shop
// Restocking would not.
type WrightMaterialBuyView struct {
	Material sim.ItemKind
	// Plural is the plural noun for the material ("whetstones", "nails").
	Plural string
	// Qty is what the job still lacks.
	Qty int
	// Vendors are the walk-to suppliers; VendorsBlocked: suppliers exist but
	// none is a destination this tick (shut, standoff, sold-to, no means).
	Vendors        []RestockVendor
	VendorsBlocked bool
	// The co-present fields mirror StallRepairBuyView.
	CoPresentSeller string
	PendingOffer    bool
	SellerStock     int
	Block           copresentBuyBlock
	// TraderHasMaterial: a selling trader co-present at his shop carries the
	// material; "## A trader's come to deal" holds the pay_with_item. Set in
	// Build once ErrandVisit exists.
	TraderHasMaterial bool
	// LeftoverSeller names that trader when his errand is settled and the cue is
	// gone (LLM-1485): this line then carries the pay_with_item, for up to
	// SellerStock units.
	LeftoverSeller string
	// RestockingBuysHere: "## Restocking" renders the co-present buy from the
	// same CoPresentSeller, so this line names the need without its own
	// pay_with_item. Set in Build after Restocking settles.
	RestockingBuysHere bool
}

// WrightCallView is the due business the wright could sell to next: one
// business, and each of his services it is due for.
type WrightCallView struct {
	OwnerName string
	Business  string
	// CoPresent: the owner shares the huddle — offer now (speak) instead of
	// walking.
	CoPresent bool
	// Walk is the bearing phrase ("a fair walk east"); "" when co-present or
	// coincident.
	Walk string
	// Equipment / Repair are the services this business is due for; nil when
	// not due for that one. At least one is set.
	Equipment *WrightCallService
	Repair    *WrightCallService
}

// WrightCallService is one service a called-on business is due for, with the
// cost-anchored ask for it (LLM-984; all three figures 0 when the ask stays
// silent — see wrightServiceAsk).
type WrightCallService struct {
	// Gear is the equipment's diegetic phrase (equipment only).
	Gear string
	// Overdue: equipment at the accrual cap.
	Overdue bool
	// WrightAsk is the figure the cue tells him to name, and how it was built
	// (wrightServiceAsk). Embedded, so s.Ask and the other fields read directly
	// off the service view.
	WrightAsk
	// MaterialWord names the material in the ask ("stone", "nails").
	MaterialWord string
}

// WrightAsk is the cost-anchored ask for one job of a service (wrightServiceAsk).
// Ask is 0 when the catalog gives no figure, and the cue then carries no ask.
type WrightAsk struct {
	// MaterialCost is what the stone or nails for one job cost: what he lately
	// paid for them in coin, or their catalog retail when he has no coin
	// purchase in the window (MaterialAtCatalog).
	MaterialCost int
	// RecentRate is what this work has lately brought him (0 with no coin sale
	// in the window).
	RecentRate int
	// Ask is the rate the cue tells him to name.
	Ask int
	// MaterialAtCatalog: MaterialCost is the catalog retail, not a price he
	// paid — the stone may be a gift or a barter. The cue must not say "cost you".
	MaterialAtCatalog bool
	// HoldsRate: his recent rate already covers the cost-based ask, so the ask
	// is that rate, to be named again — with no "or more" (LLM-1107).
	HoldsRate bool
}

// StartsEquipment reports whether the cue offers the service_equipment tool:
// he stands inside a business with an equipment job of his and the stone in
// hand. The tool gate reads this.
func (v *WrightRoundsView) StartsEquipment() bool {
	return v != nil && v.Start != nil && !v.Start.Repair
}

// StartsRepair reports whether the cue offers the repair tool for a paid
// repair job. The tool gate reads this.
func (v *WrightRoundsView) StartsRepair() bool {
	return v != nil && v.Start != nil && v.Start.Repair
}

// HasWalkToSupplier reports whether the rounds cue will render a walk-to
// supplier for a job's material (LLM-491 at-post reconciliation). Mirrors
// renderWrightMaterialBuy: a co-present seller or trader returns before the
// vendor list.
func (v *WrightRoundsView) HasWalkToSupplier() bool {
	if v == nil || v.Start != nil || v.Short == nil || v.Short.CoPresentSeller != "" || v.Short.TraderHasMaterial {
		return false
	}
	return len(v.Short.Vendors) > 0
}

// HasWalkToWork reports whether the rounds cue sends him out to a customer's
// business — a paid job to do, or a call to make — so the at-post steer must
// not tell him to stay (LLM-1092). Mirrors renderWrightRounds' branch order.
func (v *WrightRoundsView) HasWalkToWork() bool {
	if v == nil || v.Start != nil || v.Short != nil {
		return false
	}
	if v.WalkTo != nil {
		return true
	}
	return v.Call != nil && !v.Call.CoPresent
}

// equipmentGearPhrase maps a business's tags to its diegetic gear — a bare
// noun phrase (no article; the templates supply "the"/"The"). Checked in
// specificity order — the Tavern carries lodging AND tavern, the farms carry
// wholesaler AND farm — so the more telling tag wins. The default keeps the
// cue rendering for an untagged-but-wearable business rather than going
// silent on a phrase lookup.
func equipmentGearPhrase(obj *sim.VillageObject) string {
	switch {
	case obj == nil:
		return "tools of the trade"
	case obj.HasTag("smithy"):
		return "bellows and anvil"
	case obj.HasTag("farm"):
		return "blades and barrow"
	case obj.HasTag(sim.VisitorTagTavern):
		return "coppers and taps"
	case obj.HasTag("lodging"):
		return "coppers and hearth-irons"
	case obj.HasTag("shop"), obj.HasTag(sim.TagMarketStall):
		return "scales and fittings"
	// The Bloomery (LLM-1261) is wholesaler-tagged like the Mill, so its own
	// case must come first or the wright would be sent to service its
	// "millstones".
	case obj.HasTag("bloomery"):
		return "bellows and furnace"
	case obj.HasTag(sim.TagCiderMill):
		return "press and grinder"
	case obj.HasTag(sim.TagSawmill):
		return "wheel and saw"
	case obj.HasTag(sim.TagWholesaler):
		return "millstones"
	default:
		return "tools of the trade"
	}
}

// equipmentOverdue reports whether a due business has hit the accrual cap.
// Mirrors AccrueEquipmentUse's cap arithmetic; threshold is already known > 0
// at both call sites (due-ness gated first).
func equipmentOverdue(use, threshold int) bool {
	return use >= threshold*2
}

// buildEquipmentService returns the owner-side cue when the subject's owned
// business is due for the wright's service, else nil. Resident keepers only —
// a visitor owns nothing here.
func buildEquipmentService(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, members []HuddleMember) *EquipmentServiceView {
	if snap == nil || actorSnap == nil || actorSnap.VisitorState != nil {
		return nil
	}
	threshold := snap.EquipmentServiceDueThreshold
	stall := sim.DueOwnedBusiness(snap.VillageObjects, actorID, threshold)
	if stall == nil {
		return nil
	}
	kind, _ := serviceItemKind(snap, sim.CapabilityEquipmentService)
	if kind == "" {
		return nil // no service item in the catalog — nothing purchasable to cue
	}
	label, ok := sim.ResolveStructureLabel(snap, sim.StructureID(stall.ID))
	if !ok || label == "" {
		label = stall.DisplayName
	}
	v := &EquipmentServiceView{
		Business:    label,
		Gear:        equipmentGearPhrase(stall),
		Overdue:     equipmentOverdue(stall.EquipmentUse, threshold),
		ServiceItem: kind,
	}
	// Already paid for (LLM-1092): the job is in hand, so no imperative.
	if orders := openServiceOrdersFor(snap, actorID, sim.CapabilityEquipmentService); len(orders) > 0 {
		v.BookedWith, v.BalanceDue = bookedWith(snap, orders[0])
		v.AtWork = wrightAtWork(snap, orders[0])
		return v
	}
	// A wright already on an odd job for this owner is not here to be paid for
	// the service — the cue stays the standing fact (LLM-651).
	v.WrightName, v.WrightID = coPresentWright(snap, actorID, members)
	return v
}

// liveLaborBetween reports whether worker holds a live labor offer with
// employer — pending and unexpired, en route, or working. While one stands
// the two already have a deal on the table, and both service cues yield until
// it resolves: the owner's pay arm and the wright's rounds step back, so the
// owner's page never carries "don't pay again by hand" beside "have him see to
// it", nor the wright's "you are working a job for them" beside "offer your
// service". A due business keeps until the contract settles (LLM-651,
// code_review).
func liveLaborBetween(snap *sim.Snapshot, worker, employer sim.ActorID) bool {
	for _, o := range snap.LaborLedger {
		if o == nil || o.WorkerID != worker || o.EmployerID != employer {
			continue
		}
		switch o.State {
		case sim.LaborStateEnRoute, sim.LaborStateWorking:
			return true
		case sim.LaborStatePending:
			if laborOfferLivePending(o, snap.PublishedAt) {
				return true
			}
		}
	}
	return false
}

// wrightOfferingServiceHere reports whether the subject is a wright standing
// with the owner of a business due for his service — the rounds cue is on its
// co-present arm. The solicit affordance reads this to step aside (LLM-651).
func wrightOfferingServiceHere(v *WrightRoundsView) bool {
	return v != nil && v.Call != nil && v.Call.CoPresent
}

// withoutActor returns ids with every occurrence of drop removed; nil when
// nothing is left, so the slice keeps reading as "no one" (LLM-651).
func withoutActor(ids []sim.ActorID, drop sim.ActorID) []sim.ActorID {
	var out []sim.ActorID
	for _, id := range ids {
		if id != drop {
			out = append(out, id)
		}
	}
	return out
}

// renderEquipmentService writes the owner-side "## Your equipment" cue.
// Content-gated.
func renderEquipmentService(b *strings.Builder, v *EquipmentServiceView) {
	if v == nil {
		return
	}
	business := sanitizeInline(v.Business)
	gear := sanitizeInline(v.Gear)
	b.WriteString("## Your equipment\n")
	if v.Overdue {
		fmt.Fprintf(b, "The %s at %s are long past due — dull, dragging, working against you every batch.", gear, business)
	} else {
		fmt.Fprintf(b, "The %s at %s have seen a season's hard use and want the wright's attention.", gear, business)
	}
	if v.BookedWith != "" {
		wright := sanitizeInline(v.BookedWith)
		if v.AtWork {
			fmt.Fprintf(b, " It is in hand: you have paid %s, who is at the work now — there is nothing for you to do on it.", wright)
		} else {
			fmt.Fprintf(b, " It is in hand: you have paid %s, who will come and do the work inside — you need not be there.", wright)
		}
		if v.BalanceDue > 0 {
			fmt.Fprintf(b, " The %s still owed will be taken from your purse when the work is done — as much of it as you have then.", coinsPhrase(v.BalanceDue))
		}
		b.WriteString("\n\n")
		return
	}
	if v.WrightName != "" && v.Pay != PayAvailable {
		// LLM-1007 / code_review: no pay call on a turn the tool is withheld;
		// the rate talk stays so the deal can still be struck next turn.
		name := sanitizeInline(v.WrightName)
		fmt.Fprintf(b, " %s is here now with his stones. The rate is his to name; if you have not heard it, ask him (speak).\n\n", name)
		return
	}
	if v.WrightName != "" {
		name := sanitizeInline(v.WrightName)
		// No figure (LLM-984): the wright names his own rate, and the owner
		// pays what he names. The speak step covers the tick where the owner's
		// page renders before the wright has spoken; "wait for his answer"
		// keeps the pay from reading as a second action in the same turn, when
		// there is no rate yet to pay (code_review).
		fmt.Fprintf(b, " %s is here now with his stones — have him see to it. The rate is his to name. If you have not heard his rate, ask him (speak) and wait for his answer. Once he has named it, pay that rate: pay_with_item (seller \"%s\", item \"%s\", qty 1, consume_now false, the rate he named as the coins in amount).\n\n", name, name, v.ServiceItem)
		return
	}
	b.WriteString(" It will keep until the wright calls.\n\n")
}

// buildWrightRounds returns the wright-side cue for a subject who works the
// trade, else nil: his paid jobs and the next step on them, and the call.
func buildWrightRounds(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, members []HuddleMember) *WrightRoundsView {
	if snap == nil || actorSnap == nil || actorSnap.VisitorState != nil {
		return nil
	}
	if !sim.ActorIsWright(snap.VillageObjects, actorSnap.WorkStructureID, actorID) {
		return nil
	}
	// Mid a job (or any timed window): the standing "stay where you are" line
	// holds him; a rounds steer beside it would be a second movement voice.
	if actorMidSourceActivity(actorSnap) {
		return nil
	}
	v := &WrightRoundsView{Jobs: buildWrightJobs(snap, actorID, actorSnap)}
	for i := range v.Jobs {
		j := &v.Jobs[i]
		if j.Here && j.Have >= j.Need && j.WaitsFor == nil {
			v.Start = j
			break
		}
	}
	if v.Start == nil {
		for i := range v.Jobs {
			j := &v.Jobs[i]
			// A job that waits needs nothing yet, and must not send him shopping past
			// one that fits (LLM-1522).
			if j.Have < j.Need && j.WaitsFor == nil {
				v.Short = buildWrightMaterialBuy(snap, actorID, actorSnap, j.Material, j.Need-j.Have)
				break
			}
		}
	}
	if v.Start == nil {
		// The first job he has everything for and is not standing at.
		var stocked *WrightJobView
		for i := range v.Jobs {
			if !v.Jobs[i].Here && v.Jobs[i].Have >= v.Jobs[i].Need && v.Jobs[i].WaitsFor == nil {
				stocked = &v.Jobs[i]
				break
			}
		}
		switch {
		case v.Short == nil:
			// Nothing short: walk to the first job he is not at and has time for.
			for i := range v.Jobs {
				if !v.Jobs[i].Here && v.Jobs[i].WaitsFor == nil {
					v.WalkTo = &v.Jobs[i]
					break
				}
			}
		case stocked != nil && !v.Short.buyable():
			// A shortage nobody here or on the walk-to list can fill must not
			// hold up a job elsewhere he has everything for (code_review).
			v.Short = nil
			v.WalkTo = stocked
		}
	}
	v.Call, v.AlsoHere = buildWrightCall(snap, actorID, actorSnap, members)
	// With paid work waiting he does it before he walks off to sell more; a
	// call stays only when its owner is here to be offered the work.
	if v.Call != nil && !v.Call.CoPresent && len(v.Jobs) > 0 {
		v.Call = nil
	}
	if len(v.Jobs) == 0 && v.Call == nil {
		return nil
	}
	return v
}

// buildWrightJobs lists the wright's open service orders that are still jobs,
// lowest id first.
func buildWrightJobs(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) []WrightJobView {
	var ids []sim.OrderID
	for id, o := range snap.Orders {
		if o == nil || o.State != sim.OrderStateReady || o.SellerID != actorID {
			continue
		}
		if !isWrightServiceOrderSnap(snap, o) {
			continue
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var jobs []WrightJobView
	for _, id := range ids {
		o := snap.Orders[id]
		svc, _ := sim.WrightServiceOf(snap.ItemKinds, o.Item)
		// Only a job that can still be done (sim.WrightJobLive — the same
		// predicate the job start reads): a Ready order past its deadline, or
		// one whose business no longer needs the work, is the sweep's or the
		// landing's to close, never a job to start.
		obj := sim.WrightJobLive(snap.VillageObjects, o, svc, wrightSettings(snap), snap.PublishedAt)
		if obj == nil {
			continue
		}
		// Nor a repair someone else is doing right now (LLM-1128): StartRepair
		// refuses a second person, and the order closes when their mend lands.
		if svc.Capability == sim.CapabilityBusinessRepair {
			if mender, _ := sim.SnapshotStallMender(snap, obj.ID, actorID); mender != "" {
				continue
			}
		}
		owner := string(o.BuyerID)
		if a := snap.Actors[o.BuyerID]; a != nil && a.DisplayName != "" {
			owner = a.DisplayName
		}
		label, ok := sim.ResolveStructureLabel(snap, sim.StructureID(obj.ID))
		if !ok || label == "" {
			label = obj.DisplayName
		}
		materials := sim.WrightMaterials(svc, wrightSettings(snap))
		first, short := sim.ShortMaterial(actorSnap.Inventory, materials)
		if !short {
			first = materials[0]
		}
		takes := ""
		if len(materials) > 1 {
			parts := make([]string, 0, len(materials))
			for _, m := range materials {
				parts = append(parts, fmt.Sprintf("%d %s", m.Qty, orderCountNoun(snap, m.Kind, m.Qty)))
			}
			takes = joinAnd(parts)
		}
		j := WrightJobView{
			OrderID:    o.ID,
			Repair:     svc.Capability == sim.CapabilityBusinessRepair,
			OwnerName:  owner,
			Business:   label,
			Material:   first.Kind,
			Need:       first.Qty,
			Have:       actorSnap.Inventory[first.Kind],
			Noun:       orderCountNoun(snap, first.Kind, first.Qty),
			Takes:      takes,
			BalanceDue: sim.OrderBalanceDue(o),
			HoursLeft:  serviceHoursLeft(o.ExpiresAt, snap.PublishedAt),
		}
		if j.Repair {
			// Inside or at the pin, the job's own rule (sim.atBusinessForRepair).
			// But where his own worn workshop is also underfoot, StartRepair
			// mends his own first, so the paid job is not startable here
			// (code_review: the cue names the job the command will start).
			j.Here = sim.AtBusiness(actorSnap.Pos, actorSnap.InsideStructureID, obj.ID, objectLoiterPin(obj), true) &&
				!atOwnRepairableStall(snap, actorID, actorSnap)
		} else {
			j.Gear = equipmentGearPhrase(obj)
			j.Here = actorSnap.InsideStructureID == sim.StructureID(obj.ID)
		}
		if !j.Here {
			j.Walk = walkPhrase(actorSnap.Pos, obj.Pos.Tile())
		}
		// startWrightJob refuses on the same test.
		ends := snap.PublishedAt.Add(sim.WrightJobDuration(wrightSettings(snap), svc))
		if hire := sim.HireDueBefore(snap.LaborLedger, actorID, ends); hire != nil {
			waits := bookedView(snap, hire, actorID, hire.EmployerID)
			j.WaitsFor = &waits
		}
		jobs = append(jobs, j)
	}
	return jobs
}

// atOwnRepairableStall reports whether the subject stands at his own wearable
// business and it needs mending — the case where StartRepair takes his own
// stall before any paid job (sim/source_activity.go).
func atOwnRepairableStall(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) bool {
	own := sim.OwnedWearableStall(snap.VillageObjects, actorID)
	if own == nil || !sim.AtBusiness(actorSnap.Pos, actorSnap.InsideStructureID, own.ID, objectLoiterPin(own), true) {
		return false
	}
	return sim.StallRepairable(own, snap.StallWearRepairThreshold, snap.StallWearDegradeThreshold)
}

// walkPhrase is the bearing phrase from a tile to a target ("a fair walk
// east"); "" when the two coincide.
func walkPhrase(from sim.TilePos, to sim.TilePos) string {
	dist := math.Max(
		math.Abs(float64(to.X-from.X)),
		math.Abs(float64(to.Y-from.Y)),
	)
	dir := cardinalDirection(float64(from.X), float64(from.Y), float64(to.X), float64(to.Y))
	if dir == "" {
		return ""
	}
	return qualitativeDistance(dist) + " " + dir
}

// buildWrightCall picks the due business the wright could sell to next: a
// business due for equipment service, or worn into the window where its repair
// is his trade, whose owner has no open order of his for that service and no
// odd-job contract with him (LLM-651). Never his own workshop. An owner in his
// huddle wins (the offer is in reach now); else the business furthest past its
// line, measured as a share of its threshold so the two scales compare (tie:
// lowest object id).
//
// alsoHere (LLM-1255) is every OTHER due business whose owner is in his huddle,
// in the same order. One call left the second owner off his page, so when she
// asked his rate he had no line for her work, and sold her his job nails.
func buildWrightCall(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, members []HuddleMember) (call *WrightCallView, alsoHere []*WrightCallView) {
	settings := wrightSettings(snap)
	inHuddle := make(map[sim.ActorID]bool, len(members))
	for _, m := range members {
		inHuddle[m.ID] = true
	}
	type candidate struct {
		obj       *sim.VillageObject
		equipment bool
		repair    bool
		score     int
	}
	var candidates []*candidate
	// ranksBefore orders two candidates: owner here first, then furthest past
	// the line, then lowest object id.
	ranksBefore := func(c, d *candidate) bool {
		cp, dp := inHuddle[c.obj.OwnerActorID], inHuddle[d.obj.OwnerActorID]
		if cp != dp {
			return cp
		}
		if c.score != d.score {
			return c.score > d.score
		}
		return c.obj.ID < d.obj.ID
	}
	for _, obj := range snap.VillageObjects {
		if obj == nil || obj.OwnerActorID == "" || obj.OwnerActorID == actorID {
			continue
		}
		// The same wearable-business predicate the accrual seam, the owner cue,
		// and the job gates run (code_review): a non-business owned object with
		// a stray persisted counter must never become a call.
		if !sim.IsWearableStall(obj) {
			continue
		}
		// The owner's OWNED wearable business must be this object — the sale
		// gate resolves the buyer's business that way, so a call on any other
		// object would sell a job the gate refuses.
		if sim.OwnedWearableStall(snap.VillageObjects, obj.OwnerActorID) != obj {
			continue
		}
		// An owner the wright already has an odd job with is off his rounds
		// until that contract settles (LLM-651).
		if liveLaborBetween(snap, actorID, obj.OwnerActorID) {
			continue
		}
		c := &candidate{obj: obj}
		equipSvc := sim.WrightService{Capability: sim.CapabilityEquipmentService}
		if sim.WrightServiceDueBusiness(snap.VillageObjects, obj.OwnerActorID, equipSvc, settings) == obj &&
			len(openServiceOrdersFor(snap, obj.OwnerActorID, sim.CapabilityEquipmentService)) == 0 {
			if kind, _ := serviceItemKind(snap, sim.CapabilityEquipmentService); kind != "" {
				c.equipment = true
				if t := snap.EquipmentServiceDueThreshold; t > 0 {
					c.score = obj.EquipmentUse * 1000 / t
				}
			}
		}
		if repairIsWrightsWork(snap, obj) &&
			len(openServiceOrdersFor(snap, obj.OwnerActorID, sim.CapabilityBusinessRepair)) == 0 {
			if kind, _ := serviceItemKind(snap, sim.CapabilityBusinessRepair); kind != "" {
				c.repair = true
				if t := snap.StallWearRepairThreshold; t > 0 {
					if s := obj.Wear * 1000 / t; s > c.score {
						c.score = s
					}
				}
			}
		}
		if !c.equipment && !c.repair {
			continue
		}
		candidates = append(candidates, c)
	}
	sort.Slice(candidates, func(i, j int) bool { return ranksBefore(candidates[i], candidates[j]) })
	toView := func(c *candidate) *WrightCallView {
		owner := snap.Actors[c.obj.OwnerActorID]
		if owner == nil {
			return nil
		}
		label, ok := sim.ResolveStructureLabel(snap, sim.StructureID(c.obj.ID))
		if !ok || label == "" {
			label = c.obj.DisplayName
		}
		v := &WrightCallView{
			OwnerName: owner.DisplayName,
			Business:  label,
			CoPresent: inHuddle[c.obj.OwnerActorID],
		}
		if c.equipment {
			s := &WrightCallService{
				Gear:         equipmentGearPhrase(c.obj),
				Overdue:      equipmentOverdue(c.obj.EquipmentUse, snap.EquipmentServiceDueThreshold),
				MaterialWord: "stone",
			}
			s.WrightAsk = wrightServiceAsk(snap, actorID, sim.CapabilityEquipmentService)
			v.Equipment = s
		}
		if c.repair {
			s := &WrightCallService{MaterialWord: "nails"}
			if snap.StallBoardsPerRepair > 0 {
				s.MaterialWord = "nails and boards"
			}
			s.WrightAsk = wrightServiceAsk(snap, actorID, sim.CapabilityBusinessRepair)
			v.Repair = s
		}
		if !v.CoPresent {
			v.Walk = walkPhrase(actorSnap.Pos, c.obj.Pos.Tile())
		}
		return v
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	call = toView(candidates[0])
	if call == nil || !call.CoPresent {
		return call, nil
	}
	for _, c := range candidates[1:] {
		if !inHuddle[c.obj.OwnerActorID] {
			break // sorted: the owners here come first
		}
		if v := toView(c); v != nil {
			alsoHere = append(alsoHere, v)
		}
	}
	return call, alsoHere
}

// wrightServiceAsk is the cost-anchored ask for one job of a service (LLM-984,
// generalized to both services in LLM-1092): what the stone or nails for it
// lately cost the wright, what the work has lately brought him, and the rate he
// should name.
//
// The ask is material cost PLUS THE CATALOG'S OWN MARGIN — service retail less
// the material's retail times the units one job draws (equipment 10 − 4 = 6;
// repair 16 − 5 × 2 = 6, as seeded; with 2 boards at 3 besides, 22 − 10 − 6 = 6) — never below service retail. It is not the
// reseller's cost-plus-a-quarter (TradeValueItem.AskUnit): a reseller sells the
// good it bought, the wright sells his labour, and a quarter of a stone does
// not pay for a call. Keeping the designed margin means a rise in the
// material's price passes through to the owners, who are the coin pools the
// service exists to tap (LLM-648). The margin is read from the catalog, so an
// umbilical recipe/set reprice of either good moves it with no code change.
//
// The service recipe has no inputs (the material is drawn when the job lands,
// not by a batch), so the makings ask (MakingsAskUnit) never sees this cost;
// and the stone is a reserved makings line with no price (LLM-720), so the
// resale ask never sees it either. This is the one place the wright's margin
// is stated.
//
// A wright has no standing price: he names a fresh rate to each owner, and this
// ask is the only figure the engine puts on his page for it. So it is silent
// (the zero WrightAsk) only when the catalog gives no figure at all: no service
// retail, no material recipe, or no positive margin. Two cases that once went
// silent carry a figure instead (LLM-1107):
//   - no coin purchase of the material in the window (a barter leg files no
//     price observation, so it is neither a cost nor a dilution): the material
//     is priced at its catalog retail (MaterialAtCatalog);
//   - his realized rate already covers the ask: the ask holds at that rate
//     (HoldsRate), to be named again with no "or more" — over a realized
//     rate, "or more" would lift the price with every sale. The reseller's
//     LLM-475/627 rule (a winning line carries no nudge) does not fit here.
func wrightServiceAsk(snap *sim.Snapshot, actorID sim.ActorID, capability string) WrightAsk {
	kind, retail := serviceItemKind(snap, capability)
	svc, ok := sim.WrightServiceOf(snap.ItemKinds, kind)
	if kind == "" || !ok || retail <= 0 {
		return WrightAsk{}
	}
	var a WrightAsk
	margin := retail
	for _, m := range sim.WrightMaterials(svc, wrightSettings(snap)) {
		material := snap.Recipes[m.Kind]
		if material == nil || material.RetailPrice <= 0 {
			return WrightAsk{}
		}
		margin -= material.RetailPrice * m.Qty
		if paid := buyerGoingPrice(snap, actorID, m.Kind, restockSalesWindow); paid.known() {
			// Nearest coin per unit, the rounding the wares cue displays, so the
			// figure he is shown and the sum built on it agree (7 + 6 = 13 on his
			// own page).
			a.MaterialCost += paid.nearest() * m.Qty
		} else {
			// No coin purchase in the window: the stone came as a gift or in
			// barter, or his last buy is old. Price it at the catalog — what it
			// would fetch — rather than fall silent (LLM-1107: silent, the model
			// took its figure from an unrelated memory and sold below the stone).
			a.MaterialCost += material.RetailPrice * m.Qty
			a.MaterialAtCatalog = true
		}
	}
	if margin <= 0 {
		return WrightAsk{}
	}
	a.Ask = a.MaterialCost + margin
	if a.Ask < retail {
		a.Ask = retail
	}
	if sold := sellerGoingPrice(snap, actorID, kind, restockSalesWindow); sold.known() {
		a.RecentRate = sold.nearest()
		// His realized rate covers the ask. A reseller's winning line can go
		// silent because his price stands on the shelf; a wright names a fresh
		// rate to each owner, so the cue holds the price he gets instead. The
		// cover test rounds down, as AskUnit's does; the held figure is the
		// rounded rate the sentence shows, which is never below the ask. The test
		// must read the SAME rate it then tells him to name (LLM-1360): on the
		// window's totals, one job at a very high price would cover the ask and
		// he would be told to repeat a usual rate that is below his cost.
		if sold.floor() >= a.Ask {
			a.Ask = a.RecentRate
			a.HoldsRate = true
		}
	}
	return a
}

// wrightAskClause is the render half of wrightServiceAsk: one sentence carrying
// the cost, the recent rate when there is one, and the ask last — the directive
// with a number is the final word against the trailing-rate self-anchor
// (LLM-627). work names the job when the call carries two ("for the mending");
// "" when there is one. "" when the service carries no ask.
//
// A catalog-priced material reads "would cost about N to buy", never "cost
// you": he may have been given it. A held rate ends "again", not "or more".
// "would cost" also sidesteps verb agreement between "stone" and "nails".
func wrightAskClause(s *WrightCallService, work string) string {
	if s == nil || s.Ask <= 0 {
		return ""
	}
	var b strings.Builder
	if s.MaterialAtCatalog {
		fmt.Fprintf(&b, "The %s for the work would cost about %s to buy", s.MaterialWord, coinsPhrase(s.MaterialCost))
	} else {
		fmt.Fprintf(&b, "The %s for the work cost you about %s", s.MaterialWord, coinsPhrase(s.MaterialCost))
	}
	if s.RecentRate > 0 {
		fmt.Fprintf(&b, ", and of late the work has brought you about %s", coinsPhrase(s.RecentRate))
	}
	tail := "or more"
	if s.HoldsRate {
		tail = "again"
	}
	if work != "" {
		fmt.Fprintf(&b, " — ask %s %s %s.", coinsPhrase(s.Ask), tail, work)
	} else {
		fmt.Fprintf(&b, " — ask %s %s.", coinsPhrase(s.Ask), tail)
	}
	return b.String()
}

// buildWrightMaterialBuy is the buy steer for a job's stone or nails (LLM-717,
// generalized). A bare "Buy one" with no supplier was a want with no outlet:
// live, Lewis filled it with ~19 recall calls a day asking who sells
// whetstones, every one in a turn where Restocking named no seller. Same
// resolution as buildStallRepairBuy.
func buildWrightMaterialBuy(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot, material sim.ItemKind, short int) *WrightMaterialBuyView {
	coName, coID := coPresentSellerForItem(snap, actorID, actorSnap, material)
	vendors, blocked := findItemVendors(snap, actorID, actorSnap, material)
	v := &WrightMaterialBuyView{
		Material:        material,
		Plural:          materialPlural(snap, material),
		Qty:             short,
		Vendors:         vendors,
		VendorsBlocked:  len(blocked) > 0,
		CoPresentSeller: coName,
		PendingOffer:    coID != "" && hasPendingOfferTo(snap, actorID, coID, material),
	}
	if coID != "" && !v.PendingOffer {
		v.SellerStock, v.Block = classifyCoPresentBuy(snap, actorID, actorSnap, coID, material)
	}
	return v
}

// buyable reports whether the buy steer has somewhere to buy: a seller in his
// huddle or a walk-to supplier. A trader co-present is set later in Build and
// counts only through those (a trader at the shop is also in his huddle).
func (v *WrightMaterialBuyView) buyable() bool {
	if v == nil {
		return false
	}
	if len(v.Vendors) > 0 {
		return true
	}
	// A co-present seller counts when the render would hand him the buy
	// (coPresentBuyActionable) or an offer to him is already under way; a
	// seller with no stock, no coin to pay him, or dead-ended terms does not.
	return v.CoPresentSeller != "" && (v.PendingOffer || coPresentBuyActionable(v.CoPresentSeller, v.PendingOffer, v.Block))
}

// renderWrightMaterialBuy writes the short-of-material line. With no
// destination to give it says so and names nobody: a named smith or "the
// maker" with no move_to target reads as an errand (LLM-301), and a dangling
// want gets filled with invented ones (LLM-298).
func renderWrightMaterialBuy(b *strings.Builder, v *WrightMaterialBuyView, pay PayAvailability) {
	plural := sanitizeInline(v.Plural)
	fmt.Fprintf(b, "You're short of %s for the work you've taken on — you need %d more before it can start. ", plural, v.Qty)
	switch {
	case v.CoPresentSeller != "":
		switch {
		case v.PendingOffer:
			renderCoPresentBuyPending(b, v.CoPresentSeller, string(v.Material))
		case v.Block.holdsOff():
			renderCoPresentBuySoften(b, v.CoPresentSeller, plural, v.Block)
		case v.RestockingBuysHere && v.Block == copresentBuyToOrder:
			fmt.Fprintf(b, "%s is here with you and makes them to order — order them before you go to the work.\n", sanitizeInline(v.CoPresentSeller))
		case v.RestockingBuysHere:
			fmt.Fprintf(b, "%s is here with you and sells them — get them before you go to the work.\n", sanitizeInline(v.CoPresentSeller))
		case v.Block == copresentBuyToOrder:
			renderCoPresentBuyToOrder(b, v.CoPresentSeller, plural, v.Material, pay)
		case v.SellerStock > 0 && v.SellerStock < v.Qty:
			renderCoPresentBuyCapped(b, v.CoPresentSeller, plural, v.Material, v.SellerStock, pay)
		default:
			// LLM-1007: tell him to buy only on a turn he can; otherwise state the need.
			if pay == PayAvailable {
				b.WriteString("Buy them before you go to the work. ")
			} else {
				b.WriteString("You need them before you go to the work. ")
			}
			renderCoPresentBuy(b, v.CoPresentSeller, plural, v.Material, v.Qty, pay)
		}
	case v.LeftoverSeller != "":
		renderCoPresentBuy(b, v.LeftoverSeller, plural, v.Material, min(v.Qty, v.SellerStock), pay)
	case v.TraderHasMaterial:
		fmt.Fprintf(b, "The trader here has %s — buy them from him before you go to the work.\n", plural)
	case len(v.Vendors) > 0:
		b.WriteString("Buy them first. Use move_to to reach a supplier, then pay_with_item once you arrive:\n")
		renderWalkToVendors(b, v.Vendors)
	case v.VendorsBlocked:
		b.WriteString("You have no way to buy them just now — the work waits until you can.\n")
	default:
		fmt.Fprintf(b, "Nobody in the village has %s to sell just now — the work waits until some come in.\n", plural)
	}
}

// renderWrightRounds writes the wright-side "## The wright's rounds" cue.
// Content-gated.
func renderWrightRounds(b *strings.Builder, v *WrightRoundsView) {
	if v == nil {
		return
	}
	// "## The wright's rounds", not "## Your trade" — that header belongs to
	// the production-choice cue and the golden invariants police it.
	b.WriteString("## The wright's rounds\n")
	if len(v.Jobs) > 0 {
		b.WriteString("Work you've been paid for:\n")
		for _, j := range v.Jobs {
			renderWrightJobLine(b, j)
		}
	}
	switch {
	case v.Start != nil:
		renderWrightJobStart(b, v.Start)
	case v.Short != nil:
		renderWrightMaterialBuy(b, v.Short, v.Pay)
	case v.WalkTo != nil:
		business := sanitizeInline(v.WalkTo.Business)
		if v.WalkTo.Walk != "" {
			// Sentence start: "The Blacksmith is …", but the move_to argument
			// stays the exact label.
			place := capitalizeFirst(sim.WithDefiniteArticle(business))
			fmt.Fprintf(b, "You have what the work takes. %s is %s — head there (move_to \"%s\") and do the work.\n", place, v.WalkTo.Walk, business)
		} else {
			fmt.Fprintf(b, "You have what the work takes. Head to %s (move_to \"%s\") and do the work.\n", business, business)
		}
	}
	if v.Call != nil {
		renderWrightCall(b, v.Call, v.AlsoHere)
	}
	b.WriteString("\n")
}

// renderWrightJobLine writes one "- #N: ..." line for a paid job: what, for
// whom, where it is done, what it takes against what he holds, any balance
// still to come, and whether it waits for a job he has promised.
func renderWrightJobLine(b *strings.Builder, j WrightJobView) {
	owner := sanitizeInline(j.OwnerName)
	place := sim.WithDefiniteArticle(sanitizeInline(j.Business))
	if j.Repair {
		fmt.Fprintf(b, "- #%d: mend %s for %s (work at it from outside, or from within if you can go in)", uint64(j.OrderID), place, owner)
	} else {
		fmt.Fprintf(b, "- #%d: service the %s inside %s for %s (you may go in while the job is open)", uint64(j.OrderID), sanitizeInline(j.Gear), place, owner)
	}
	noun := sanitizeInline(j.Noun)
	if j.Takes != "" {
		fmt.Fprintf(b, " — it takes %s, and you have ", sanitizeInline(j.Takes))
		if j.Have >= j.Need {
			b.WriteString("them")
		} else {
			fmt.Fprintf(b, "%d of the %d %s", j.Have, j.Need, noun)
		}
	} else if j.Have >= j.Need {
		them := "them"
		if j.Need == 1 {
			them = "it"
		}
		fmt.Fprintf(b, " — it takes %d %s, and you have %s", j.Need, noun, them)
	} else {
		fmt.Fprintf(b, " — it takes %d %s, and you have %d", j.Need, noun, j.Have)
	}
	if j.BalanceDue > 0 {
		fmt.Fprintf(b, "; up to %s still to come from %s when it's done, as much as they have then", coinsPhrase(j.BalanceDue), owner)
	}
	if j.HoursLeft > 0 {
		fmt.Fprintf(b, "; if it isn't done within %s, the order lapses and you must give back what you were paid, as much as you still have", hoursPhrase(j.HoursLeft))
	}
	// "This work", not "the work at the Blacksmith": he may hold two orders at one
	// business, one that waits and one that fits.
	if j.WaitsFor != nil {
		elsewhere := sim.WithDefiniteArticle(sanitizeInline(j.WaitsFor.Place))
		if j.WaitsFor.Due {
			fmt.Fprintf(b, ". You are expected at %s now, so this work waits until that job is done.", elsewhere)
		} else {
			fmt.Fprintf(b, ". This work would run past the hour you are expected at %s, so it waits until that job is done.", elsewhere)
		}
	}
	b.WriteString("\n")
}

// renderWrightJobStart writes the start imperative for the job he stands at
// with what it takes in hand — the line the service_equipment / repair tool
// rides with.
func renderWrightJobStart(b *strings.Builder, j *WrightJobView) {
	place := sim.WithDefiniteArticle(sanitizeInline(j.Business))
	if j.Repair {
		what := "nails"
		if j.Takes != "" {
			what = "nails and boards"
		}
		fmt.Fprintf(b, "You're at %s with the %s in hand — start mending it now (repair). It takes a while; stay with it until it's done, and the %s are used only when the work is finished.\n", place, what, what)
		return
	}
	fmt.Fprintf(b, "You're inside %s with the stone in hand — start on the %s now (service_equipment). It is a long job; stay with it until it's done, and the stone is used only when the work is finished.\n", place, sanitizeInline(j.Gear))
}

// renderWrightCall writes the call: the offer imperative when the owner is
// here, else the walk steer. The ask rides every arm (LLM-984): before the
// offer imperative when he is with the owner, after the walk steer when he is
// not, so he arrives with his rate in mind. alsoHere (LLM-1255) are the other
// owners in his huddle with work due; each gets its own line and ask before the
// one offer imperative, so whichever owner asks, his page names her work.
func renderWrightCall(b *strings.Builder, c *WrightCallView, alsoHere []*WrightCallView) {
	owner := sanitizeInline(c.OwnerName)
	business := sanitizeInline(c.Business)
	what, ask := wrightCallDue(c)
	if c.CoPresent {
		fmt.Fprintf(b, "You're with %s now, and %s. ", owner, what)
		if ask != "" {
			b.WriteString(ask + " ")
		}
		for _, o := range alsoHere {
			oWhat, oAsk := wrightCallDue(o)
			fmt.Fprintf(b, "%s is here too, and %s. ", sanitizeInline(o.OwnerName), oWhat)
			if oAsk != "" {
				b.WriteString(oAsk + " ")
			}
		}
		b.WriteString("Offer your work — tell them your rate (speak). They pay now, all of it or part down with the rest when the work is done, and you come and do it after.\n")
		return
	}
	// Capitalize the sentence-start article the due phrase begins with.
	what = capitalizeFirst(what)
	if c.Walk != "" {
		fmt.Fprintf(b, "%s — %s. Head there (move_to \"%s\") and offer %s your work.", what, c.Walk, business, owner)
	} else {
		fmt.Fprintf(b, "%s. Head there (move_to \"%s\") and offer %s your work.", what, business, owner)
	}
	if ask != "" {
		b.WriteString(" " + ask)
	}
	b.WriteString("\n")
}

// wrightCallDue is one call's due phrase ("the Inn itself is worn and wants
// mending") and its ask sentence ("" when the ask is silent).
func wrightCallDue(c *WrightCallView) (what, ask string) {
	place := sim.WithDefiniteArticle(sanitizeInline(c.Business))
	var due []string
	if s := c.Equipment; s != nil {
		urgency := "due for your attention"
		if s.Overdue {
			urgency = "long past due — they'll be feeling it in every batch"
		}
		due = append(due, fmt.Sprintf("the %s at %s are %s", sanitizeInline(s.Gear), place, urgency))
	}
	if c.Repair != nil {
		due = append(due, fmt.Sprintf("%s itself is worn and wants mending", place))
	}
	what = strings.Join(due, ", and ")
	// With both services due, each ask names its own work.
	both := c.Equipment != nil && c.Repair != nil
	var asks []string
	if both {
		if a := wrightAskClause(c.Equipment, "for the equipment"); a != "" {
			asks = append(asks, a)
		}
		if a := wrightAskClause(c.Repair, "for the mending"); a != "" {
			asks = append(asks, a)
		}
	} else if a := wrightAskClause(c.Equipment, ""); a != "" {
		asks = append(asks, a)
	} else if a := wrightAskClause(c.Repair, ""); a != "" {
		asks = append(asks, a)
	}
	ask = strings.Join(asks, " ")
	return what, ask
}
