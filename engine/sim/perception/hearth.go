package perception

import (
	"fmt"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// hearth.go — LLM-412. Two surfaces for the cold need and its superior relief:
//
//   - ColdSelfView: the subject's own felt cold, rendered as a situated line in
//     "## You" (the renderTiredness pattern — a scene, never "cold: 14/24"),
//     always carrying at least one FREE relief path (a roof; staying put by a
//     fire; the clearing sky) — the absorbing-state rule made visible.
//   - HearthView: the at-the-hearth stoke cue ("## Your hearth" / hired
//     framing), the exact shape of the stall-repair cue with firewood for
//     nails. The SAME non-nil view gates the `stoke` tool.

// ColdSelfView is the subject's felt cold plus the exposure context that
// decides which relief the line points at. Nil when cold is below the
// awareness floor (the common case — nothing renders).
type ColdSelfView struct {
	Tier      sim.NeedTier // Mild ("chilled") / Red ("cold") / Peak ("perished with cold")
	Storm     bool         // a storm is overhead
	Snow      bool         // the storm is a winter one: snow falls, not rain
	Frost     bool         // a frost night (sim.FrostAbroad): it bites outdoors, any roof stops it
	Indoors   bool         // inside any structure
	Warm      bool         // inside a structure with a fire burning (sim.FireWarms) — recovering
	ColdHome  bool         // in a home whose fire is out on a frost night (sim.HomeFireOut): it grows, and not to red
	SleptCold bool         // awake after a night in such a home, and still feeling it
	HomeID    sim.StructureID
	HomeName  string // resolved display name; "" drops the home destination clause
	HomeFire  bool   // a fire will warm the subject there, not only a roof

	// RoofLeaksCold: a storm's cold still grows under a roof with no lit fire
	// (sim.StormRateX100 of the indoor rate). False when the settings make that 0.
	RoofLeaksCold bool

	// WorkSlowedPct: the subject is red-cold at their post with a batch on, and the
	// batch goes at this percentage of its pace (LLM-1503). 0 when it does not.
	WorkSlowedPct int

	// HasWarmGarment: the subject is carrying a coat/cloak (CapabilityWarms), so the
	// storm's cold is being held off outdoors (LLM-410), and a sound one stops the
	// frost (LLM-1361). Set only outdoors in a storm or a frost; renders a
	// confirming note instead of the buy nudge.
	HasWarmGarment bool
	// GarmentThreadbare: the subject's best warms garment has worn THREADBARE
	// (LLM-422) — it still turns some wind but not fully, so the line escalates from
	// the confirming note to a replacement nudge (with CoatVendors when a seller has
	// one). Set only alongside HasWarmGarment.
	GarmentThreadbare bool
	// CoatVendors are the OPEN workplaces selling a warm garment — populated outdoors
	// in a storm or a frost when the subject carries NONE (the buy nudge) or when the
	// one they carry is THREADBARE (the replacement nudge). Vendor-gated: with no
	// seller at all nothing renders, so the cue never dangles before the clothing
	// stock exists. The PAID relief, always rendered AFTER the free-relief line, never
	// instead of it — a coat is an upgrade to stay outside, not a substitute for shelter.
	CoatVendors []RestockVendor
	// ShutCoatShops are the sellers when every one of them is shut: named as a fact,
	// with no destination, because a walk to a shut door is only more time in the
	// cold. Empty while CoatVendors has anybody to walk to.
	ShutCoatShops []ShutCoatShop
}

// ShutCoatShop is a warm-garment seller that is not worth the walk now.
type ShutCoatShop struct {
	StructureLabel string
	// Hours is the sim.ShutHoursPhrase that follows "stays shut". "" means the shop is
	// inside its hours but the subject found it shut not long ago.
	Hours string
}

// buildColdSelf classifies the subject's cold for the self-state line, or nil
// when it is below the awareness floor. Pure over the snapshot; PublishedAt is
// the fire clock, mirroring the sim-side actorIsWarm.
func buildColdSelf(snap *sim.Snapshot, actorID sim.ActorID, a *sim.ActorSnapshot) *ColdSelfView {
	if snap == nil || a == nil {
		return nil
	}
	value, ok := a.Needs[sim.ColdNeedKey]
	if !ok {
		return nil
	}
	need, ok := sim.FindNeed(sim.ColdNeedKey)
	if !ok {
		return nil
	}
	tier := need.Tier(value, snap.NeedThresholds.Get(sim.ColdNeedKey))
	if tier == sim.NeedSilent {
		return nil
	}
	month, _ := snap.VillageMonthDay()
	view := &ColdSelfView{
		Tier:    tier,
		Storm:   snap.Environment.Weather == sim.WeatherStorm,
		Snow:    sim.Snowing(snap.Environment.Weather, month),
		Frost:   sim.FrostAbroad(snap.Environment.Weather, snap.Phase, month, snap.ColdFrostPerMinuteX100),
		Indoors: a.InsideStructureID != "",
		Warm:    sim.FireWarms(snap.VillageObjects, a.InsideStructureID, snap.PublishedAt, snap.HomeWood, snap.Household()),

		RoofLeaksCold: sim.StormRateX100(snap.ColdStormIndoorsPerMinuteX100, snap.Phase, snap.ColdNightMultiplierX100) > 0,
	}
	view.ColdHome = view.Frost && view.Indoors && a.Kind != sim.KindPC && snap.ColdHomePerMinuteX100 > 0 && tier < sim.NeedRed &&
		sim.HomeFireOut(snap.VillageObjects, a.InsideStructureID, snap.HomeWood, snap.Household())
	view.SleptCold = a.SleptCold && a.State != sim.StateSleeping
	view.WorkSlowedPct = coldSlowsBatch(snap, actorID, a, tier)
	// The concrete free-relief destination for an actor caught in the open: their
	// own home, rendered as a move_to target (the LLM-274 lesson — a steer with no
	// destination gets narrated, not walked). Only when they have one and aren't
	// already inside it; the prose "any roof" clause covers the homeless.
	exposed := !view.Indoors && (view.Storm || view.Frost)
	if exposed && a.HomeStructureID != "" {
		if name, ok := sim.ResolveStructureLabel(snap, a.HomeStructureID); ok {
			view.HomeID = a.HomeStructureID
			view.HomeName = name
			// The home's own fire burns as soon as the subject is in (sim.HomeFireBurns).
			// A keeper who lives over a hearth finds a fire only while that one is fed, so
			// a low one, which can be out before they are there, is not promised.
			if hearth := sim.StructureHearth(snap.VillageObjects, a.HomeStructureID); hearth != nil {
				view.HomeFire = sim.HearthLit(hearth, snap.PublishedAt) &&
					!sim.HearthNeedsStoking(hearth, snap.PublishedAt, snap.HearthLowMinutes)
			} else {
				// A house without wood has none, and nobody is promised one (LLM-1581).
				view.HomeFire = a.Kind != sim.KindPC && !sim.HomeFireOut(snap.VillageObjects, a.HomeStructureID, snap.HomeWood, snap.Household())
			}
		}
	}
	// LLM-410 warm-garment relief, LLM-422 wear tiering. Only meaningful outdoors in
	// a storm or a frost — that is the case the coat "is your roof"; under a roof one
	// already shelters, and by a fire warmth beats a coat. Grade the subject's best warms
	// garment by wear:
	//   - SOUND: confirm it's holding the chill off.
	//   - THREADBARE: it still helps, but worn thin — surface the vendor-gated
	//     REPLACEMENT nudge alongside the confirming note.
	//   - NONE: surface the vendor-gated BUY nudge.
	// Vendor lists are the PAID option, always after the free-relief line.
	if exposed {
		switch actorSnapWarmGarmentTier(snap, a) {
		case sim.WarmGarmentSound:
			view.HasWarmGarment = true
		case sim.WarmGarmentThreadbare:
			view.HasWarmGarment = true
			view.GarmentThreadbare = true
			view.CoatVendors, view.ShutCoatShops = coatSellersFor(snap, a)
		default: // WarmGarmentNone
			view.CoatVendors, view.ShutCoatShops = coatSellersFor(snap, a)
		}
	}
	return view
}

// coldSlowsBatch returns the percentage of its pace that the subject's own cold
// leaves to the batch they have on, or 0 when no batch is slowed by it. It
// follows the produce tick: the sap counts at the red line (sim.actorRedCold)
// and between 1 and 99, and a batch goes on only at the post
// (sim.produceTickGate) of a business not worn to a stop.
func coldSlowsBatch(snap *sim.Snapshot, actorID sim.ActorID, a *sim.ActorSnapshot, tier sim.NeedTier) int {
	sap := snap.ColdProduceSapPct
	atPost := a.WorkStructureID != "" && a.InsideStructureID == a.WorkStructureID
	if tier < sim.NeedRed || sap <= 0 || sap >= 100 || !atPost || !batchRunning(a) || ownerBusinessProduceBlocked(snap, actorID) {
		return 0
	}
	return sap
}

// coatSellersFor splits the warm-garment sellers into those worth a walk and those
// that are shut. A shop is shut when every keeper is outside its posted hours
// (sim.ShutHoursPhrase, the rule of the "is shut" door line, which also honors
// stay_open and an early close), or when the subject went there not long ago and
// found it shut (businessRememberedShut, the rule of the other walk-to lines).
// The hours decide, not day and night: a shop can be open after dark and still
// shut in the morning. The other walk-to lines go without the hours check because
// a wasted walk costs them little; here it is made in a storm or a frost.
// The shut list is returned only when there is no open shop.
func coatSellersFor(snap *sim.Snapshot, a *sim.ActorSnapshot) ([]RestockVendor, []ShutCoatShop) {
	return openSellers(snap, a, findWarmGarmentVendors(snap))
}

// openSellers is that split for any sellers; those of firewood use it too (home_wood.go).
func openSellers(snap *sim.Snapshot, a *sim.ActorSnapshot, vendors []RestockVendor) ([]RestockVendor, []ShutCoatShop) {
	var open []RestockVendor
	var shut []ShutCoatShop
	for _, vendor := range vendors {
		hours := ""
		if snap.LocalMinuteOfDay != nil {
			hours = sim.ShutHoursPhrase(snapshotKeeperShiftWindows(snap, vendor.StructureID, snap.PublishedAt), *snap.LocalMinuteOfDay)
		}
		if hours != "" || businessRememberedShut(snap, a, vendor.StructureID) {
			shut = append(shut, ShutCoatShop{StructureLabel: vendor.StructureLabel, Hours: hours})
			continue
		}
		open = append(open, vendor)
	}
	if len(open) > 0 {
		return open, nil
	}
	return nil, shut
}

// actorSnapWarmGarmentTier mirrors sim.actorWarmGarmentTier over the snapshot:
// grade the subject's best warms garment (coat/cloak) by wear — sound, threadbare,
// or none (LLM-410 relief, LLM-422 wear). The perception-side read behind the cold
// self-line's warm-garment branch, resolving through the SAME sim.ResolveWarmGarmentTier
// the cold sweep uses so the cue and the mechanic never drift. A kind absent from
// the catalog (or a nil ItemKinds map) simply doesn't match. GarmentThreadbareFractionX100
// rides the snapshot from WorldSettings; a directly-constructed test snapshot that
// omits it treats every warms garment as sound (non-positive fraction rule).
func actorSnapWarmGarmentTier(snap *sim.Snapshot, a *sim.ActorSnapshot) sim.WarmGarmentTier {
	return sim.ResolveWarmGarmentTier(snap.ItemKinds, a.Inventory, a.GarmentWear, a.WornSpares, snap.GarmentThreadbareFractionX100)
}

// renderColdSelf writes the subject's situated cold line — tier phrase plus the
// relief the situation actually offers. Every branch names at least one FREE
// relief path (the cross-scenario invariant: a cold actor is never shown a
// dead end — shelter is always free). No branch is an imperative beyond
// pointing; the scene is the argument.
func renderColdSelf(b *strings.Builder, v *ColdSelfView) {
	if v == nil {
		return
	}
	renderColdLine(b, v)
	// What the cold does to them (LLM-1503), after what helps: a reason to see to
	// the fire first. Half is said as half; any other share only as slower.
	switch {
	case v.WorkSlowedPct == 50:
		b.WriteString("Your hands are stiff with it, and the work goes at half its pace.\n")
	case v.WorkSlowedPct > 0:
		b.WriteString("Your hands are stiff with it, and the work goes slower for it.\n")
	}
}

// renderColdLine is the felt cold and the relief: one line, and in the open the
// garment tail under it.
func renderColdLine(b *strings.Builder, v *ColdSelfView) {
	var lead string
	switch v.Tier {
	case sim.NeedMild:
		lead = "You're chilled"
	case sim.NeedRed:
		lead = "You're cold through to your clothes"
	case sim.NeedPeak:
		lead = "You're perished with cold"
	default:
		return
	}
	if v.SleptCold {
		b.WriteString("You slept cold. ")
	}
	switch {
	case v.Warm:
		fmt.Fprintf(b, "%s, but the fire here is working the chill out of you — stay by it and it will pass.\n", lead)
	case v.Storm && !v.Indoors:
		b.WriteString(lead)
		if v.Snow {
			b.WriteString(" — the snow is settling on you where you stand.")
		} else {
			b.WriteString(" — the rain is soaking you where you stand.")
		}
		b.WriteString(" Any roof will stop the worst of it; get indoors.")
		renderColdHomeClause(b, v)
		b.WriteString("\n")
		renderColdGarment(b, v)
	case v.Storm && v.Indoors:
		falling := "rain"
		if v.Snow {
			falling = "snow"
		}
		// The sweep still raises the cold here, only slowly, so the line must not say
		// the room is easing it. No "light a fire" either: this is a room with no hearth
		// to light (a shop, the Meeting House; a home has its own fire), and a keeper whose hearth is out reads that in "## Your hearth".
		fmt.Fprintf(b, "%s. The roof here keeps the %s off you", lead, falling)
		if v.RoofLeaksCold {
			b.WriteString(", but no fire warms the room and the cold still creeps into you, only slowly with the storm shut out.")
		} else {
			b.WriteString(", and you grow no colder under it.")
		}
		b.WriteString(" You do best under it until the storm has passed and the chill can ease; only a lit fire would warm you through before then.\n")
	case v.ColdHome:
		fmt.Fprintf(b, "%s. No fire burns in the house, and the frost has found its way in. The roof keeps the worst of it out, so it goes no further than a chill, and the day will ease it.\n", lead)
	case v.Frost && v.Indoors:
		// Said apart from the clear sky below: the chill eases because of the roof,
		// and "the sky is clear" would read as a reason to step out again.
		fmt.Fprintf(b, "%s, but the roof here keeps the frost off you and the chill is easing off you on its own; a fire would drive it out faster.\n", lead)
	case v.Frost && v.HasWarmGarment && !v.GarmentThreadbare:
		// A sound coat stops the frost (sim.FrostBiteX100), so the chill eases.
		fmt.Fprintf(b, "%s, but the warm clothes you carry keep the night's frost off you and the chill is easing off you on its own; a fire would drive it out faster.\n", lead)
	case v.Frost:
		b.WriteString(lead)
		b.WriteString(" — the night is freezing hard, and you grow colder the longer you stay out in it. Any roof will stop the frost, fire or no fire; get indoors.")
		renderColdHomeClause(b, v)
		b.WriteString("\n")
		renderFrostGarment(b, v)
	default:
		// Clear sky, no frost, not by a fire: the chill is already fading on its own.
		// "Is clear", not "has cleared": a chill can come from a frost night, with no
		// storm before it.
		fmt.Fprintf(b, "%s, but the sky is clear and the chill is easing off you on its own; a fire would drive it out faster.\n", lead)
	}
}

// renderColdHomeClause names the subject's own home as the free shelter to walk
// to, when buildColdSelf resolved one.
func renderColdHomeClause(b *strings.Builder, v *ColdSelfView) {
	if v.HomeName == "" {
		return
	}
	fmt.Fprintf(b, " Your home, %s (destination: %s), is shelter for free", sanitizeInline(v.HomeName), v.HomeID)
	if v.HomeFire {
		b.WriteString(", and the fire there will warm you through")
	}
	b.WriteString(".")
}

// renderFrostGarment writes the garment tail of the frost line (LLM-1361): what
// a threadbare coat does, what a sound one would, and where one is sold.
func renderFrostGarment(b *strings.Builder, v *ColdSelfView) {
	sold := len(v.CoatVendors) > 0 || len(v.ShutCoatShops) > 0
	if v.GarmentThreadbare {
		b.WriteString("The warm clothes you carry are worn thin: they turn about half of the frost, and the rest finds its way through.")
		if !sold {
			b.WriteString("\n")
			return
		}
		b.WriteString(" ")
	}
	if !sold {
		return
	}
	b.WriteString("A sound cloak would keep the frost off you altogether.")
	renderCoatSellers(b, v)
}

// renderColdGarment writes the LLM-410/LLM-422 warm-garment tail of the storm-
// outdoors cold line: a confirming note for a SOUND coat/cloak; a "it's worn thin,
// replace it" nudge for a THREADBARE one; or the "buy one to keep working outside"
// nudge when the subject carries none. The replacement/buy steers are vendor-gated.
// Always AFTER the free-relief line, never instead of it: a coat is a PAID upgrade
// to stay out, not a substitute for going indoors (the free path is unconditional
// above, so the absorbing-state rule holds). Nothing extra renders when no seller
// has one — no dangling steer before supply exists.
func renderColdGarment(b *strings.Builder, v *ColdSelfView) {
	if v.HasWarmGarment && v.GarmentThreadbare {
		// Worn thin: the coat still helps but the wind is getting through, and it
		// won't last. Point at a fresh one when a seller has it; else just the fact.
		b.WriteString("The warm clothes you carry are worn thin — they turn some of the cold, but the wind finds its way through now, and they won't hold much longer. ")
		b.WriteString("A fresh cloak would keep you working out here.")
		renderCoatSellers(b, v)
		return
	}
	if v.HasWarmGarment {
		b.WriteString("The warm clothes you carry are holding the worst of the cold off you — enough to keep working out here, though a fire indoors would drive the chill out entirely.\n")
		return
	}
	if len(v.CoatVendors) == 0 && len(v.ShutCoatShops) == 0 {
		return
	}
	b.WriteString("A warm cloak would keep the worst of it off and let you keep working out here.")
	renderCoatSellers(b, v)
}

// renderCoatSellers ends a garment tail, in a storm and in a frost alike: the open
// shops as places to walk to, or else each shut one as a fact, with no
// "(destination: …)" for the model to follow to a shut door. Closes the line also
// when nobody sells one.
func renderCoatSellers(b *strings.Builder, v *ColdSelfView) {
	if len(v.CoatVendors) > 0 {
		b.WriteString(" Use move_to to reach a seller, then pay_with_item once you arrive:\n")
		renderWalkToVendors(b, v.CoatVendors)
		return
	}
	for _, shop := range v.ShutCoatShops {
		fmt.Fprintf(b, " %s has one for sale", capitalizeFirst(sim.WithDefiniteArticle(sanitizeInline(shop.StructureLabel))))
		if shop.Hours == "" {
			b.WriteString(closedBusinessAnnotation + ".")
			continue
		}
		fmt.Fprintf(b, ", but the shop stays shut %s.", shop.Hours)
	}
	b.WriteString("\n")
}

// HearthView is the at-the-hearth stoke cue. Non-nil only when the actor is
// responsible for a hearth (owner, or Working a hired job for its owner —
// sim.HearthToStoke), is standing INSIDE its structure, the fire is out or
// low (sim.HearthNeedsStoking), and the fire has work to do — a storm, someone
// cold in the room, or a boosted batch on (see buildHearth). Hired flips the render to the truthful "the
// hearth where you're working" framing, mirroring StallRepairView.Hired.
type HearthView struct {
	Hired         bool
	Town          bool   // the town's fire, and he is its constable; WoodHeld is the town's pile (LLM-1580)
	Out           bool   // the fire is fully out (vs down to embers)
	Storm         bool   // a storm is overhead — the wording presses harder
	OccupantsCold bool   // someone co-present in the structure is feeling the cold — the red escalation
	Name          string // the structure's display name; "" → generic noun
	WoodNeeded    int    // firewood one stoke consumes
	WoodHeld      int    // firewood the actor carries
	HasEnoughWood bool
	WoodVendors   []RestockVendor // owner's buy-firewood destinations; only when short and NOT hired
	Conserve      bool            // the working-capital gate says hold off buying (owner only)
}

// buildHearth returns the at-the-hearth stoke cue, or nil. Pure over the
// snapshot; PublishedAt is the fire clock.
func buildHearth(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *HearthView {
	if snap == nil || actorSnap == nil {
		return nil
	}
	if actorMidSourceActivity(actorSnap) {
		return nil // mid a source-activity window — a fresh stoke bounces "already busy ... before tending the fire"
	}
	hearth, tie := sim.HearthToTend(snap.VillageObjects, snap.LaborLedger, snap.TownHearth, actorID, actorSnap.WorkStructureID, isConstableSnapshot(actorSnap))
	hired, town := tie == sim.HearthHired, tie == sim.HearthTown
	if hearth == nil {
		return nil
	}
	if string(actorSnap.InsideStructureID) != string(hearth.ID) {
		return nil // a fire is tended from inside its room
	}
	now := snap.PublishedAt
	if !sim.HearthNeedsStoking(hearth, now, snap.HearthLowMinutes) {
		return nil // burning well — nothing to say
	}
	// A low fire only costs something while it has work to do. Indoors, cold builds
	// under a storm alone (sim.coldRatePerMinuteX100: a roof keeps the frost off
	// entirely), so outside one the fire matters to a chilled body in the room or to a batch
	// it boosts. Ungated, the cue asked for wood on every clear-sky turn and the
	// Tavern burned some thirty sticks a week for a bread bonus it rarely used.
	storm := snap.Environment.Weather == sim.WeatherStorm
	occupantsCold := structureOccupantsCold(snap, actorID, actorSnap.InsideStructureID)
	// The town's fire is for whoever comes in, so on a winter day it is kept in anyway.
	if !storm && !occupantsCold && !actorFeelsCold(snap, actorSnap) && !hearthBatchOn(snap, hearth) && !(town && townFireWanted(snap, actorSnap, hearth)) {
		return nil
	}
	needed := snap.StokeWoodPerStoke
	if needed <= 0 {
		needed = sim.DefaultStokeWoodPerStoke
	}
	held := actorSnap.Inventory[sim.FirewoodItemKind]
	if town {
		needed, held = 1, snap.Environment.TownWood
	}
	view := &HearthView{
		Hired:         hired,
		Town:          town,
		Out:           !sim.HearthLit(hearth, now),
		Storm:         storm,
		OccupantsCold: occupantsCold,
		Name:          resolveDwellPinLabel(snap, hearth.ID),
		WoodNeeded:    needed,
		WoodHeld:      held,
		HasEnoughWood: held >= needed,
	}
	// Short of wood: resolve the firewood supplier(s) so the cue names a concrete
	// destination (the LLM-274 lesson), owner only — a hired hand can't leave the
	// job to shop, same carve-out as the repair cue's NailVendors.
	if !view.HasEnoughWood && !hired && !town {
		view.WoodVendors, _ = findItemVendors(snap, actorID, actorSnap, sim.FirewoodItemKind)
		view.Conserve = merchantConserve(snap, actorID, actorSnap).Active
	}
	return view
}

// townFireWanted is sim.TownFireWanted for the constable of a snapshot.
func townFireWanted(snap *sim.Snapshot, a *sim.ActorSnapshot, hearth *sim.VillageObject) bool {
	start, end, ok := sim.ShiftWindowBounds(snap, a)
	if !ok || snap.LocalMinuteOfDay == nil {
		return false
	}
	month, _ := snap.VillageMonthDay()
	return sim.TownFireWanted(month, start, end, *snap.LocalMinuteOfDay, sim.HearthRemaining(hearth, snap.PublishedAt))
}

// OffersStoke reports whether the fire can be fed now, which is when the tool is offered.
// Somebody short of wood of his own is told by the tool what is missing; the constable has
// nothing to fetch when the town's pile is bare.
func (v *HearthView) OffersStoke() bool {
	return v != nil && (!v.Town || v.HasEnoughWood)
}

// structureOccupantsCold reports whether any OTHER actor standing inside the
// structure feels the cold (at or above its awareness floor) — the escalation
// that turns "the fire is low" into "and folk in the room feel it." The
// subject's own chill renders on its own self line, so it doesn't count here.
func structureOccupantsCold(snap *sim.Snapshot, subjectID sim.ActorID, structureID sim.StructureID) bool {
	if structureID == "" {
		return false
	}
	need, ok := sim.FindNeed(sim.ColdNeedKey)
	if !ok {
		return false
	}
	threshold := snap.NeedThresholds.Get(sim.ColdNeedKey)
	for id, a := range snap.Actors {
		if id == subjectID || a == nil || a.InsideStructureID != structureID {
			continue
		}
		if need.Tier(a.Needs[sim.ColdNeedKey], threshold) > sim.NeedSilent {
			return true
		}
	}
	return false
}

// actorFeelsCold reports whether the subject's own cold is at or above its
// awareness floor — the self twin of structureOccupantsCold.
func actorFeelsCold(snap *sim.Snapshot, a *sim.ActorSnapshot) bool {
	need, ok := sim.FindNeed(sim.ColdNeedKey)
	if !ok {
		return false
	}
	return need.Tier(a.Needs[sim.ColdNeedKey], snap.NeedThresholds.Get(sim.ColdNeedKey)) > sim.NeedSilent
}

// hearthBatchOn reports whether the hearth's owner has a batch cooking over it
// that the fire boosts. Keyed on the owner, so a hire tending the employer's
// fire sees the same answer the owner does.
func hearthBatchOn(snap *sim.Snapshot, hearth *sim.VillageObject) bool {
	return boostedBatchOn(snap, snap.Actors[hearth.OwnerActorID], sim.StructureID(hearth.ID)) != ""
}

// boostedBatchOn returns the item of a fire-boosted batch the actor is cooking
// at structureID, or "" when none. Cooking means in flight AND the actor at the
// post: a batch only advances there (the LLM-319 pause model), so a paused batch
// gives the fire no work. The boost is read when the batch lands
// (sim.recipeBoostStateMet), so a fire stoked after the batch starts still
// counts. Shared by the stoke gate and the cooking line's "in your pot" wording
// so the two cannot drift.
func boostedBatchOn(snap *sim.Snapshot, a *sim.ActorSnapshot, structureID sim.StructureID) sim.ItemKind {
	if a == nil || a.ProductionItem == "" || a.ProductionRemainingSeconds <= 0 || structureID == "" ||
		a.WorkStructureID != structureID || a.InsideStructureID != structureID {
		return ""
	}
	recipe := snap.Recipes[a.ProductionItem]
	if recipe == nil || !recipeHasHearthBoost(recipe) {
		return ""
	}
	return a.ProductionItem
}

// renderHearth writes the "## Your hearth" section (or the hired framing).
// Content-gated: a nil view writes nothing. The scene escalates by tier —
// a quiet embers line under a calm sky, the wind pressing in under a storm,
// cold occupants as the red beat — and states the way to act (stoke now, or
// buy/gather wood first) without ever becoming a bare imperative.
// HasWalkToSupplier reports whether this cue will render a walk-to firewood
// supplier (LLM-491). The at-post case is the innkeeper or tavern keeper whose own
// hearth has gone cold: the stabilizer says stay at your post, and this section
// hands him a destination to go buy wood at. Mirrors writeHearthWoodSteer's
// progression — a hired hand never gets the buy steer, wood in hand stokes now,
// and conserve holds off buying.
func (v *HearthView) HasWalkToSupplier() bool {
	if v == nil || v.Hired || v.Town || v.HasEnoughWood || v.Conserve {
		return false
	}
	return len(v.WoodVendors) > 0
}

func renderHearth(b *strings.Builder, v *HearthView) {
	if v == nil {
		return
	}
	name := v.Name
	if name == "" {
		name = "room"
	}
	if v.Hired {
		renderHiredHearth(b, v, name)
		return
	}
	if v.Town {
		renderTownHearth(b, v, sim.WithDefiniteArticle(name))
		return
	}
	b.WriteString("## Your hearth\n")
	writeHearthScene(b, v, fmt.Sprintf("your %s", name))
	writeHearthWoodSteer(b, v)
}

// renderHiredHearth is the hired-worker framing: the employer's fire, stated
// truthfully as the place the worker was taken on to help at. The buy steer is
// softened to a bare shortfall — a hired hand doesn't leave the job to shop.
func renderHiredHearth(b *strings.Builder, v *HearthView, name string) {
	b.WriteString("## The hearth where you're working\n")
	writeHearthScene(b, v, fmt.Sprintf("the %s you're working at", name))
	if v.HasEnoughWood {
		fmt.Fprintf(b, "You carry enough firewood (%d) to feed it — use the stoke tool now to build the fire back up (it takes a moment).\n", v.WoodHeld)
	} else {
		fmt.Fprintf(b, "Feeding it takes %d firewood and you have %d — you'd need more first.\n", v.WoodNeeded, v.WoodHeld)
	}
}

// renderTownHearth is the fire in the Meeting House as its constable reads it: whose wood it
// is, where it lies, and that feeding it is his to do. With a bare pile it says that there
// is nothing to do, so that he does not go and buy wood out of his own purse.
func renderTownHearth(b *strings.Builder, v *HearthView, place string) {
	b.WriteString("## The town's fire\n")
	switch {
	case v.Out && v.Storm:
		fmt.Fprintf(b, "The hearth in %s is cold and dark, and the storm outside is pressing its chill into the room. ", place)
	case v.Out:
		fmt.Fprintf(b, "The hearth in %s is cold. ", place)
	case v.Storm:
		fmt.Fprintf(b, "The fire in %s has burned down to embers, and the wind is finding its way under the door. ", place)
	default:
		fmt.Fprintf(b, "The fire in %s has burned down to embers. ", place)
	}
	if v.OccupantsCold {
		b.WriteString("Folk in the room are feeling the cold. ")
	}
	if !v.HasEnoughWood {
		b.WriteString("The town's woodpile by the door is bare, and the hearth must wait until wood is brought. The town sees to that; it is not yours to buy.\n")
		return
	}
	b.WriteString("Folk come in here on the town's business, and the fire is yours to keep in. The town's own firewood is stacked by the door — use the stoke tool now to build the fire up (it takes a moment, and none of your own wood).\n")
}

// writeHearthScene writes the fire-state sentence for the place phrase
// ("your Tavern" / "the Tavern you're working at"). Tiered: out vs embers,
// storm vs calm, plus the cold-occupants escalation.
func writeHearthScene(b *strings.Builder, v *HearthView, place string) {
	switch {
	case v.Out && v.Storm:
		fmt.Fprintf(b, "The hearth at %s sits cold and dark, and the storm outside is pressing its chill into the room. ", place)
	case v.Out:
		fmt.Fprintf(b, "The hearth at %s sits cold — no fire has been kept in it. ", place)
	case v.Storm:
		fmt.Fprintf(b, "The fire at %s has burned down to embers, and the wind is finding its way under the door. ", place)
	default:
		fmt.Fprintf(b, "The fire at %s has burned down to embers. ", place)
	}
	if v.OccupantsCold {
		b.WriteString("Folk in the room are feeling the cold. ")
	}
}

// writeHearthWoodSteer writes the owner's act-now / buy-first tail, the exact
// progression of the repair cue's nail steer: stoke in hand → conserve hold-off
// → named walk-to supplier(s) → destination-less shortfall (never a dead-end
// person-shaped errand — the LLM-216/301 posture).
func writeHearthWoodSteer(b *strings.Builder, v *HearthView) {
	if v.HasEnoughWood {
		fmt.Fprintf(b, "You carry enough firewood (%d) to feed it — use the stoke tool now to build the fire back up (it takes a moment).\n", v.WoodHeld)
		return
	}
	if v.Conserve {
		fmt.Fprintf(b, "Feeding it takes %d firewood and you have %d — but your purse can't take on wood just now. Sell what you can and let your coins recover first.\n", v.WoodNeeded, v.WoodHeld)
		return
	}
	if len(v.WoodVendors) > 0 {
		fmt.Fprintf(b, "Feeding it takes %d firewood and you have %d — buy more, then come back and stoke the fire. Use move_to to reach a supplier, then pay_with_item once you arrive:\n", v.WoodNeeded, v.WoodHeld)
		renderWalkToVendors(b, v.WoodVendors)
		return
	}
	fmt.Fprintf(b, "Feeding it takes %d firewood and you have %d — you'll need to buy or gather more before you can stoke it.\n", v.WoodNeeded, v.WoodHeld)
}
