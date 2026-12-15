package perception

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// recovery_options.go — ZBBS-HOME-297. The "## How you can rest" perception
// section: surfaces, to a tired or homeless NPC, free tiredness-bearing
// objects (shade trees) and inns where they could rent a room. Port of v1's
// engine/recovery_options.go, shelter-first scope — free rest + inns only;
// remedy-vendors, the home option, and the own-stock line are additive
// follow-ons that reuse this same bullet plumbing.
//
// The homeless branch (no HomeStructureID) fires every tick — it is the
// bootstrap cue that drives a homeless NPC to an inn to book its first room
// (ZBBS-HOME-296 option B). The free-rest finder is also the §8 shade-tree
// fallback finder HOME-296 reuses. Purely additive perception: the NPC acts
// via the existing move_to + pay_with_item tools.

const recoveryTirednessNeed = sim.NeedKey("tiredness")
const nightsStayItem = sim.NightsStayItem

// RecoveryOptionsView is the content-gated "## How you can rest" section.
// A nil view (or empty Options AND empty OwnStock AND no RestInPlace AND no
// RestAtHome) means render omits the section.
type RecoveryOptionsView struct {
	Options []RecoveryOption

	// OwnStock is the tiredness consume-first line — satisfiers the actor
	// already carries (e.g. coca tea), the tiredness counterpart to the
	// satiation own-stock line. Tiredness-gated (maintenance, not shelter),
	// so empty for a homeless-but-rested actor. ZBBS-HOME-305.
	OwnStock []OwnStockItem

	// RestInPlace is set when the actor is tired AND standing at its own work
	// structure: it can close up and recover via take_break without leaving its
	// post, instead of walking off to a bed and abandoning the (often infinite-
	// supply) stall. Rendered as the lead bullet so the at-post option is the
	// first thing weighed. ZBBS-HOME-362.
	RestInPlace bool

	// RestAtHome is set when the actor is tired AND standing inside its own home
	// (and not already covered by RestInPlace). Like RestInPlace it renders a lead
	// "call take_break" bullet and unlocks the take_break tool (OffersTakeBreak),
	// but for lying down in one's own bed — so a weary NPC already home rests in
	// place instead of being told to move_to the structure it is standing in (the
	// LLM-214 no-op). No shift gate: resting in your own bed is valid regardless of
	// shift, which is the point for a day-active homed vendor with no other daytime
	// rest path.
	RestAtHome bool
}

// OffersTakeBreak reports whether the view surfaces an in-place take_break rest
// affordance — at the actor's own work post (RestInPlace) or inside its own home
// (RestAtHome). handlers/tool_gating.go advertises the take_break tool off this
// same signal so the offered tool and the rendered cue can't drift
// (discussion-109). Nil-safe.
func (v *RecoveryOptionsView) OffersTakeBreak() bool {
	return v != nil && (v.RestInPlace || v.RestAtHome)
}

// RecoveryOption is one rest-affordance bullet.
type RecoveryOption struct {
	Kind      string // "rest" (free object) | "inn" | "remedy" (vendor consumable) | "home" (own bed)
	Label     string // "the old oak" | "Hannah's Inn" | the vendor's workplace | the actor's home
	ItemLabel string // remedy only: the consumable's display label ("coca tea"); "" otherwise
	Magnitude int    // tiredness eased (positive); 0/unused for inns
	CostText  string // "free" | "~28 coins" | "about 2 coins each" (multi-unit, LLM-620) | "ask the keeper"
	Distance  string // qualitative ("a short walk"); "" when unknown (inns, remedies)
	Direction string // cardinal ("northeast"); "" when unknown (inns, remedies)

	// Shut marks an inn the actor has a decaying experiential memory (LLM-126,
	// businessRememberedShut on the 4h closed-business TTL) of finding shut — no
	// keeper tending the desk, including an abed keeper now the capture gates on
	// availability. Render appends the same recalled-shut caveat the buy cues use
	// so the actor deprioritizes a booking it can't make. Set only for the "inn"
	// kind. Replaces the old omniscient ClosedNow live-asleep read.
	Shut bool

	// AfterShiftOnly marks the "home" bed option for an actor who is currently
	// ON shift: the engine only beds a homed NPC at home when it is OFF shift
	// (npcSleepHere → !isActorOnShift), so walking home mid-shift does NOT put it
	// to bed. Rendering "sleep in your own bed" unqualified to an on-shift actor
	// was a false now-action — it sent an exhausted keeper home, the bed-down
	// silently refused, and it walked back (the home↔post oscillation, LLM-62).
	// When set, render marks the option as available once the shift ends rather
	// than dropping it (mark-don't-hide: the bed is still the real fix, just not
	// yet). Set only for the "home" kind. LLM-62.
	AfterShiftOnly bool

	// StructureID is the move_to target for the structure-backed kinds (inn,
	// home, remedy vendor's workplace). It is what the model passes to
	// move_to(structure_id) to actually walk here — the tool rejects a bare
	// name, so without this the rest cue is unactionable. Empty for the
	// free-object "rest" kind, which carries its handle in ObjectID instead.
	StructureID sim.StructureID

	// ObjectID is the move_to handle for the free-object "rest" kind (a shade
	// tree / resting spot — a bare placement with no structure record). move_to
	// accepts it on the same structure_id field: move_to(structure_id=<objID>)
	// falls through to an object visit when the id resolves to a refresh-source
	// VillageObject (ZBBS-HOME-359, move_to.go), and that arrival finalizes +
	// recovers tiredness (ZBBS-HOME-325 + object-refresh-arrival). Rendered as
	// "(structure_id: …)" exactly like the satiation free-source cue
	// (SatiationFreeSource.ObjectID) so a distant rest spot is reachable by id —
	// the by-NAME path is radius-limited and 404s a tree the actor can't
	// currently see. Empty for the structure-backed kinds, which use StructureID.
	ObjectID sim.VillageObjectID

	// sortKey is the actor→option tile distance used to order bullets
	// (nearest first). Unexported — never rendered. Inns have no reliable
	// distance (grid vs pixel space) so they sort last via a large key.
	sortKey float64

	// sourceKey is the originating object/structure ID — a stable final
	// tie-breaker so equal-distance, equal-label options order
	// deterministically (snap.VillageObjects / snap.Structures are maps).
	// Unexported — never rendered.
	sourceKey string
}

// innSortKey parks inns after all distance-bearing rest spots, since their
// distance isn't computed in the shelter-first MVP.
const innSortKey = math.MaxFloat64

// buildRecoveryOptions builds the rest-options view for actorSnap, or nil
// when the firing gate doesn't pass or no options exist. Pure over the
// snapshot (no live-world reads). ZBBS-HOME-297.
func buildRecoveryOptions(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *RecoveryOptionsView {
	if snap == nil || actorSnap == nil {
		return nil
	}

	// Firing gate: tired (tiredness at/over the red threshold) OR homeless (no
	// home structure AND no rented room). The homeless arm fires every tick
	// regardless of tiredness — that's the lodging bootstrap cue. The tired arm
	// reads the configured red threshold off the snapshot (NeedThresholds.Get
	// falls back to the default when unset) so this satisfier-cue fires on the
	// same boundary as the need-threshold producer's warrant — if an admin tunes
	// tiredness_red_threshold, the warrant and the rest options stay in sync
	// rather than leaving a gap where the NPC is told "you're tired" with no
	// options.
	// LLM-67: an actor already on a take_break (StateResting) is recovering
	// tiredness — surfacing the whole tiredness-recovery menu (rest spots,
	// RestInPlace's "call take_break", remedies, the home bed) is the same
	// redundant re-stimulus as the "Address now: tiredness" cue, and re-invites
	// take_break (or worse, invites walking off and abandoning the break).
	// Excluding resting from `tired` quiets the tired arm; a homed actor on
	// break then falls through to nil (not tired, not homeless). The homeless
	// arm still fires — its room-booking bootstrap is long-term shelter,
	// orthogonal to the current break (gatherFreeRestSpots is separately gated
	// on !resting below so it doesn't re-list "rest here" to a resting actor).
	resting := actorSnap.State == sim.StateResting
	tired := actorSnap.Needs[recoveryTirednessNeed] >= snap.NeedThresholds.Get(recoveryTirednessNeed) && !resting
	// "Homeless" for the bootstrap means no place to sleep — which a renter
	// holding an active lodging grant is NOT. Keying purely on HomeStructureID
	// (ownership) left a renter permanently "homeless", so the every-tick "go
	// book a room" cue kept firing at an NPC who already has a room (the "## Your
	// lodging" renewal cue covers that case). Exclude active grant-holders so the
	// bootstrap only nudges the genuinely unlodged. ZBBS-WORK-415.
	homeless := actorSnap.HomeStructureID == "" && !hasActiveLodgingGrant(snap, actorSnap)
	if !tired && !homeless {
		return nil
	}

	// A tired keeper standing at its own work structure AND currently on shift can
	// recover in place via take_break rather than walking off to a bed — which, for
	// a stall, leaves the post (and its supply) unmanned. The on-shift clause is the
	// LLM-100 fix: take_break is "step away from the shift you're working", so an
	// off-shift wanderer who has merely walked back into its own (now-closed) shop
	// has no shift to step away from and must not get the cue. Uses the same
	// OnShiftAtMinute helper as the LLM-62 home-bed sibling: an unscheduled actor is
	// always off-shift (so never offered take_break), and a nil clock suppresses the
	// cue (can't confirm on shift → don't advertise stepping away). Gated on tired
	// so it doesn't appear to a homeless-but-rested actor scoping shelter. take_break
	// is advertised off this SAME signal in handlers/tool_gating.go (OffersTakeBreak),
	// so the cue and the offered tool can't drift. ZBBS-HOME-362 / LLM-100.
	restInPlace := tired && actorSnap.WorkStructureID != "" &&
		actorSnap.InsideStructureID == actorSnap.WorkStructureID &&
		snap.LocalMinuteOfDay != nil &&
		sim.OnShiftAtMinute(actorSnap.ScheduleStartMin, actorSnap.ScheduleEndMin, *snap.LocalMinuteOfDay)

	// LLM-214: a tired NPC standing INSIDE ITS OWN HOME can rest in its own bed
	// right there — no travel. Without this it was handed the home structure's id as
	// a move_to target ("sleep in your own bed (structure_id …)") for the structure
	// it was already in, a no-op move the model looped on (Lewis / Anne Walker). This
	// is the home-side sibling of RestInPlace: it both leads the section with an
	// in-place "call take_break" cue AND unlocks the take_break tool (OffersTakeBreak
	// → tool_gating). NO shift gate — unlike the at-post case, take_break at home is
	// "lie down in your own bed", valid whether or not the day-active-worker rule
	// counts the actor on shift (the very gap that stranded exhausted salem-vendors
	// at home with no daytime rest). Suppressed when RestInPlace already fires (a
	// home==work keeper on shift keeps the at-post framing).
	insideOwnHome := actorSnap.HomeStructureID != "" &&
		actorSnap.InsideStructureID == actorSnap.HomeStructureID
	restAtHome := tired && insideOwnHome && !restInPlace

	var opts []RecoveryOption
	// Free tiredness-recovery spots are a "rest here" affordance — redundant for
	// an actor already on a break (LLM-67). The homeless arm still reaches this,
	// so gate the finder on !resting rather than relying on the `tired` exclusion
	// above. Inns stay: for a homeless rester that's the room-booking shelter
	// bootstrap, not a rest-now cue.
	if !resting {
		opts = append(opts, gatherFreeRestSpots(snap, actorSnap)...)
	}
	opts = append(opts, gatherInnRestSpots(snap, actorID, actorSnap)...)
	// Consumable remedies, the own-bed option, and the own-stock line are all
	// tiredness-gated, NOT homeless-gated: a not-yet-tired homeless actor
	// surveying where to shelter doesn't need stimulant-brew prompts or a
	// "drink your tea" nudge. Mirrors v1's "brews and own-stock stay tiredness-
	// gated since they're maintenance, not shelter." (A homed actor only reaches
	// here when tired anyway — the homeless arm is the only every-tick path.)
	var ownStock []OwnStockItem
	if tired {
		opts = append(opts, gatherConsumableRemedies(snap, actorID)...)
		// Skip the "sleep in your own bed (structure_id …)" MOVE option whenever the
		// actor is ALREADY inside its home — advertising the current structure as a
		// move target is the LLM-214 no-op. Key on insideOwnHome, NOT restAtHome: a
		// home==work keeper on shift inside the shared structure has restAtHome=false
		// (RestInPlace wins), but it is still standing in its home and its in-place
		// lead bullet ("close up and rest where you are") already covers resting — so
		// the bed move option is redundant there too. (code_review)
		if !insideOwnHome {
			if home := gatherHomeRestSpot(snap, actorSnap); home != nil {
				opts = append(opts, *home)
			}
		}
		ownStock = gatherOwnStock(snap, actorSnap, recoveryTirednessNeed)
	}

	if len(opts) == 0 && len(ownStock) == 0 && !restInPlace && !restAtHome {
		return nil
	}

	// Nearest first; ties (and the no-distance inns/remedies/home) broken by label
	// for deterministic output. An inn the actor remembers finding shut is annotated
	// (closedBusinessAnnotation), not demoted — the omniscient live-asleep sink was
	// retired with ClosedNow (LLM-126).
	sort.SliceStable(opts, func(i, j int) bool {
		if opts[i].sortKey != opts[j].sortKey {
			return opts[i].sortKey < opts[j].sortKey
		}
		if opts[i].Label != opts[j].Label {
			return opts[i].Label < opts[j].Label
		}
		return opts[i].sourceKey < opts[j].sourceKey
	})
	return &RecoveryOptionsView{Options: opts, OwnStock: ownStock, RestInPlace: restInPlace, RestAtHome: restAtHome}
}

// hasActiveLodgingGrant reports whether actorSnap holds an active ledger lodging
// grant (a rented room) at the snapshot instant. A renter has somewhere to sleep,
// so the homeless rest-bootstrap shouldn't fire for them. Mirrors buildLodgingView's
// gate (sim.IsActiveLedgerGrant). ZBBS-WORK-415.
func hasActiveLodgingGrant(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot) bool {
	now := snap.PublishedAt
	for _, ra := range actorSnap.RoomAccess {
		if sim.IsActiveLedgerGrant(ra, now) {
			return true
		}
	}
	return false
}

// gatherHomeRestSpot returns the actor's own home as a "sleep in your own bed"
// rest option, or nil when the actor has no home or it doesn't resolve to a
// structure in the snapshot. The option is always surfaced (the shift-duty
// producer separately issues the "head home, your shift ended" warrant; this is
// the affordance-menu entry), but it is MARKED AfterShiftOnly while the actor is
// on shift — the engine only beds a homed NPC at home when off shift
// (npcSleepHere → !isActorOnShift), so an unqualified "sleep in your own bed"
// mid-shift was a false now-action that drove the home↔post oscillation (LLM-62).
// No distance (a Structure's position is grid space, not the actor's tile space),
// so it parks after the distance-bearing free rest spots like inns and remedies.
func gatherHomeRestSpot(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot) *RecoveryOption {
	if snap == nil || actorSnap == nil || actorSnap.HomeStructureID == "" {
		return nil
	}
	st := snap.Structures[actorSnap.HomeStructureID]
	if st == nil {
		return nil
	}
	label := "your home"
	if st.DisplayName != "" {
		label = st.DisplayName
	}
	// On shift → the bed-down would be refused (npcSleepHere requires off-shift),
	// so mark the option as available once the shift ends rather than offering it
	// as a now-action. A nil clock leaves it unmarked (treated off-shift, the
	// permissive default); an unscheduled actor is always off-shift per
	// OnShiftAtMinute, so it keeps the plain "sleep in your own bed". LLM-62.
	afterShiftOnly := false
	if snap.LocalMinuteOfDay != nil {
		afterShiftOnly = sim.OnShiftAtMinute(actorSnap.ScheduleStartMin, actorSnap.ScheduleEndMin, *snap.LocalMinuteOfDay)
	}
	return &RecoveryOption{
		Kind:           "home",
		Label:          label,
		CostText:       "free",
		StructureID:    actorSnap.HomeStructureID,
		AfterShiftOnly: afterShiftOnly,
		sortKey:        innSortKey,
		sourceKey:      string(actorSnap.HomeStructureID),
	}
}

// gatherFreeRestSpots returns a "rest" option for each village object that
// eases tiredness on arrival (e.g. a shade tree's negative-tiredness
// refresh), skipping objects whose finite supply is exhausted. Distance and
// direction are computed in INTERNAL-GRID TILE space: actorSnap.Pos is a
// TilePos (padded tile indices), while a VillageObject's Pos is a WorldPos
// (world pixels), so the object is converted to the same tile space via
// obj.Pos.Tile() (the same conversion pathfinding and structure anchors use)
// before measuring. This also drives the nearest-object selection.
func gatherFreeRestSpots(snap *sim.Snapshot, actorSnap *sim.ActorSnapshot) []RecoveryOption {
	ax := float64(actorSnap.Pos.X)
	ay := float64(actorSnap.Pos.Y)
	var out []RecoveryOption
	for _, obj := range snap.VillageObjects {
		if !obj.Attributable() {
			continue // arrival-rest resolves only a named spot (LLM-682)
		}
		mag := tirednessRefreshMagnitude(obj)
		if mag <= 0 {
			continue
		}
		// Actor coords are padded internal-grid tiles; object coords are world
		// pixels. Convert the object to the same tile space before measuring —
		// subtracting pixels from tiles is off by ~TileSize (the HOME-297 unit
		// bug ZBBS-WORK flagged 2026-05-23). obj.Pos.Tile() applies the same Pad
		// offset the actor tile already carries, so the two are directly comparable.
		objTile := obj.Pos.Tile()
		tx := float64(objTile.X)
		ty := float64(objTile.Y)
		dx := tx - ax
		dy := ty - ay
		distTiles := math.Sqrt(dx*dx + dy*dy)
		out = append(out, RecoveryOption{
			Kind:      "rest",
			ObjectID:  obj.ID,
			Label:     objectLabel(obj),
			Magnitude: mag,
			CostText:  "free",
			Distance:  qualitativeDistance(distTiles),
			Direction: cardinalDirection(ax, ay, tx, ty),
			sortKey:   distTiles,
			sourceKey: string(obj.ID),
		})
	}
	return out
}

// tirednessRefreshMagnitude returns the positive tiredness eased by arriving
// at obj — the negated arrival decrement plus any dwell delta — or 0 if the
// object doesn't ease tiredness or its finite supply is exhausted. Thin wrapper
// over the shared objectRefreshMagnitude (satiation.go), which the satiation
// free-source scan also uses (ZBBS-HOME-359).
func tirednessRefreshMagnitude(obj *sim.VillageObject) int {
	return objectRefreshMagnitude(obj, recoveryTirednessNeed)
}

func objectLabel(obj *sim.VillageObject) string {
	if obj.DisplayName != "" {
		return obj.DisplayName
	}
	return "a resting spot"
}

// gatherInnRestSpots returns an "inn" option for each structure that has a
// private bedroom — the same lodging gate DeliverOrder uses. Cost is the
// actor's last-paid nights_stay price with the inn's keeper, else "ask the
// keeper". Distance/direction are omitted: Structure.Position is grid space
// (vs. the pixel space of actors/objects) and inn distance is pure flavor —
// the grid->pixel conversion is an additive follow-on (see HOME-297 design).
func gatherInnRestSpots(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) []RecoveryOption {
	var out []RecoveryOption
	for id, s := range snap.Structures {
		if s == nil || !hasPrivateRoom(s) {
			continue
		}
		keeperID := keeperOf(snap, id)
		if keeperID == "" {
			// No keeper to pay or ask — the "rent a room" cue would be
			// unactionable (the booking is a pay_with_item targeting the
			// keeper). Don't advertise a roomless-of-keeper inn. (code_review)
			continue
		}
		out = append(out, RecoveryOption{
			Kind:        "inn",
			Label:       innLabel(s),
			CostText:    innCostText(snap, actorID, keeperID),
			Shut:        businessRememberedShut(snap, actorSnap, id),
			StructureID: id,
			sortKey:     innSortKey,
			sourceKey:   string(id),
		})
	}
	return out
}

// gatherConsumableRemedies returns a "remedy" option per (vendor, item) for
// NPCs selling a tiredness-easing consumable. Thin adapter over the shared
// findVendorConsumables finder (see consumable_vendors.go) into the
// RecoveryOption shape — the satiation section reuses the same finder for
// hunger/thirst seller cues. Remedies carry no distance (Structure.Position is
// grid space) so they park after the distance-bearing free rest spots.
func gatherConsumableRemedies(snap *sim.Snapshot, actorID sim.ActorID) []RecoveryOption {
	var out []RecoveryOption
	for _, vc := range findVendorConsumables(snap, actorID, recoveryTirednessNeed, "ask the seller") {
		if vc.StructureID == "" {
			// No resolvable workplace → no structure_id for move_to, so the cue
			// is unactionable and would only tempt a name-based move_to the tool
			// rejects. findVendorConsumables already excludes vendors whose
			// workplace doesn't resolve, so this is a defensive guard, not a
			// live path.
			continue
		}
		out = append(out, RecoveryOption{
			Kind:        "remedy",
			Label:       vc.StructureLabel,
			ItemLabel:   vc.ItemLabel,
			Magnitude:   vc.Magnitude,
			CostText:    vc.CostText,
			StructureID: vc.StructureID,
			sortKey:     innSortKey,
			sourceKey:   string(vc.VendorID) + ":" + string(vc.ItemKind),
		})
	}
	return out
}

func hasPrivateRoom(s *sim.Structure) bool {
	for _, r := range s.Rooms {
		if r != nil && r.Kind == sim.RoomKindPrivate {
			return true
		}
	}
	return false
}

func innLabel(s *sim.Structure) string {
	if s.DisplayName != "" {
		return s.DisplayName
	}
	return "the inn"
}

// keeperOf returns the actor working at structureID (its keeper), or "" when
// none is present. When multiple actors work there, the lexicographically
// smallest ID is chosen so the resolved keeper — and thus the price-book cost
// text — is deterministic across runs (snap.Actors is a map). (code_review)
func keeperOf(snap *sim.Snapshot, structureID sim.StructureID) sim.ActorID {
	var ids []string
	for id, a := range snap.Actors {
		if a != nil && a.WorkStructureID == structureID {
			ids = append(ids, string(id))
		}
	}
	if len(ids) == 0 {
		return ""
	}
	sort.Strings(ids)
	return sim.ActorID(ids[0])
}

// innCostText renders the actor's last-paid nights_stay price with this
// keeper, else "ask the keeper".
func innCostText(snap *sim.Snapshot, actorID, keeperID sim.ActorID) string {
	return buyerLastPaidText(snap, actorID, keeperID, nightsStayItem, "ask the keeper")
}

// buyerLastPaidText renders what the buyer last paid this seller for this item, as
// PER-UNIT prose, from the snapshot's PriceBook, else fallback. Replicates
// World.LookupBuyerLastPaid against the snapshot (perception runs off the world
// goroutine, so it must read Snapshot.PriceBook, not the live accessor). Price
// knowledge is per-buyer: a buyer who has never bought this item from this seller
// gets the fallback — patronage earns the number, the same convention v1 used for
// both inns and remedy vendors.
//
// PER-UNIT since LLM-620: this emitted PriceObservation.Amount bare, which is one
// past transaction's TOTAL with no quantity attached, and in the restock cue that
// total lands beneath a per-unit sentence and was read as the unit price. A
// single-unit purchase is unaffected — total and unit coincide.
//
// Units are Qty × Consumers via sim.ObservationUnits, NOT Qty: Qty is per-consumer,
// so dividing by Qty alone trebles the apparent price on a 3-recipient order.
// costEachPhrase owns the conversion (see its doc for why the division happens
// engine-side, and why it never rounds a fraction away).
func buyerLastPaidText(snap *sim.Snapshot, buyerID, sellerID sim.ActorID, item sim.ItemKind, fallback string) string {
	if sellerID == "" || snap.PriceBook == nil {
		return fallback
	}
	buf, ok := snap.PriceBook[sim.PriceBookKey{SellerID: sellerID, Item: item}]
	if !ok || buf == nil || buf.Len() == 0 {
		return fallback
	}
	entries := buf.Snapshot() // oldest-first; scan from the end for newest-first
	for i := len(entries) - 1; i >= 0; i-- {
		obs := entries[i]
		if obs.BuyerID != buyerID {
			continue
		}
		// A non-positive amount is not a price. BOTH ingestion paths already reject
		// one — the live cascade on resolved.Amount <= 0 (cascade/price_book.go) and
		// the boot seed on `offered_amount > 0` (loadRecentPricesSQL) — but a fixture,
		// a migration or a hand-seeded row reaches the book without passing either, so
		// the render guards rather than trusting that (code_review). SKIP it and keep
		// scanning: one bad row must not hide an older genuine price the buyer
		// remembers, which returning here would do. Divide-by-zero is covered too,
		// since units <= 1 takes the bare-total branch below.
		if obs.Amount <= 0 {
			continue
		}
		units := sim.ObservationUnits(obs)
		// One unit (or a malformed row with no usable count) keeps the bare total:
		// there is nothing to divide, and a single unit is the only reading a
		// quantity-less total supports on its own.
		if units <= 1 {
			return fmt.Sprintf("~%d coins", obs.Amount)
		}
		if phrase := costEachPhrase(obs.Amount, int(units)); phrase != "" {
			return phrase
		}
		return fmt.Sprintf("~%d coins", obs.Amount)
	}
	return fallback
}

// buyerLastPaidCoins is the numeric sibling of buyerLastPaidText: the buyer's
// most-recent accepted price for (seller, item) from the snapshot PriceBook, or
// 0 when there is no prior purchase on record. The LLM-176 need-redirect uses it
// to skip a vendor whose REMEMBERED price the actor can't meet; an unknown price
// (0) is never a skip — patronage earns the number, so a never-visited vendor
// stays a valid redirect the actor walks to and learns the price of.
func buyerLastPaidCoins(snap *sim.Snapshot, buyerID, sellerID sim.ActorID, item sim.ItemKind) int {
	// Delegates to the shared sim lookup (LLM-260) so this cost hint and the
	// restock warrant's affordability gate (restock_tick.go actorHasBuyPath, over
	// the live World.PriceBook) read the same definition of "what the buyer last
	// paid" and can't drift.
	return sim.LastPaidCoins(snap.PriceBook, buyerID, sellerID, item)
}

// buyerLastPaidUnitCoins is what ONE unit cost the buyer at their most recent
// purchase of item from this seller, rounded up, or 0 when none is on record. The
// satiation cue asks "can these coins buy one?", and buyerLastPaidCoins cannot
// answer that: it is the whole payment, so two porridges bought for 10 would hide
// porridge from a buyer holding 5 (LLM-1317). Skips a non-positive amount for the
// same reason buyerLastPaidText does, so the number and the text read one sale.
func buyerLastPaidUnitCoins(snap *sim.Snapshot, buyerID, sellerID sim.ActorID, item sim.ItemKind) int {
	if sellerID == "" || snap.PriceBook == nil {
		return 0
	}
	buf, ok := snap.PriceBook[sim.PriceBookKey{SellerID: sellerID, Item: item}]
	if !ok || buf == nil {
		return 0
	}
	entries := buf.Snapshot() // oldest-first; scan from the end for newest-first
	for i := len(entries) - 1; i >= 0; i-- {
		obs := entries[i]
		if obs.BuyerID != buyerID || obs.Amount <= 0 {
			continue
		}
		units := sim.ObservationUnits(obs)
		if units <= 1 {
			return obs.Amount
		}
		return int((int64(obs.Amount) + units - 1) / units)
	}
	return 0
}

// qualitativeDistance maps a tile distance to a benefit-first walk phrase. The
// bands are calibrated to the live village's scale — the town spans ~50 tiles
// (blacksmith→inn) and the outlying farms sit ~90 tiles out — so an in-town
// errand doesn't read as "a long walk": under 5 tiles is right nearby, under 25
// a short walk, under 60 a fair walk, and only beyond that a long walk. The old
// 3/8/20 bands were calibrated for a far smaller map and flagged a 20-tile
// central well (nearer than the tavern an NPC was cycling to) as a long walk.
// ZBBS-WORK-430.
func qualitativeDistance(tiles float64) string {
	switch {
	case tiles < 5:
		return "right nearby"
	case tiles < 25:
		return "a short walk"
	case tiles < 60:
		return "a fair walk"
	default:
		return "a long walk"
	}
}

// cardinalDirection returns an 8-point compass bearing from (fromX,fromY) to
// (toX,toY) in a single consistent coordinate space — callers pass tile coords
// (+x east, +y south, the same axis orientation as world pixels). The bearing
// is scale-free, so only the from/to consistency matters. Empty when coincident.
func cardinalDirection(fromX, fromY, toX, toY float64) string {
	dx := toX - fromX
	dy := toY - fromY
	if dx == 0 && dy == 0 {
		return ""
	}
	// Screen/world pixels use +y = south; negating dy converts to math-angle
	// space where +90 degrees is north. So a target with larger Y correctly
	// reads as "south" and smaller Y as "north" in the table below.
	angle := math.Atan2(-dy, dx) * 180 / math.Pi
	if angle < 0 {
		angle += 360
	}
	dirs := []string{"east", "northeast", "north", "northwest", "west", "southwest", "south", "southeast"}
	return dirs[int((angle+22.5)/45)%8]
}

// renderRecoveryOptions writes the "## How you can rest" section. Content-
// gated: nil/empty view writes nothing. Benefit-first bullets.
func renderRecoveryOptions(b *strings.Builder, v *RecoveryOptionsView) {
	if v == nil || (len(v.Options) == 0 && len(v.OwnStock) == 0 && !v.RestInPlace && !v.RestAtHome) {
		return
	}
	b.WriteString("## How you can rest\n")
	// In-place rest leads: resting where you already stand — your post, or your own
	// bed at home — is the option to weigh before walking off anywhere. RestInPlace
	// and RestAtHome are mutually exclusive (RestAtHome is gated on !RestInPlace).
	// ZBBS-HOME-362 (post) / LLM-214 (home).
	if v.RestInPlace {
		b.WriteString("- Close up and rest where you are — call take_break to recover without leaving your post.\n")
	} else if v.RestAtHome {
		b.WriteString("- You're home — call take_break to lie down and rest in your own bed, no need to travel.\n")
	}
	// Name the verb. The place bullets carry a structure_id but never said HOW to
	// act on it, so a tired model reached for a bare rest()/sleep() that isn't a
	// registered tool (LLM-178). move_to is the rest action for every listed place
	// (the free-object "rest" kind takes its ObjectID on the same structure_id
	// arg). Scope the line to places reachable NOW: an on-shift home bed is shown
	// but deferred ("once your shift ends — stay at your post until then", LLM-62),
	// and a blanket "go there with move_to" would contradict that per-bullet
	// stay-put directive. So suppress the line when every option is deferred.
	hasMoveToNow := false
	for _, o := range v.Options {
		if !o.AfterShiftOnly {
			hasMoveToNow = true
			break
		}
	}
	if hasMoveToNow {
		b.WriteString("For a place you can go to now, call move_to with the destination listed for it.\n")
	}
	for _, o := range v.Options {
		b.WriteString("- ")
		b.WriteString(sanitizeInline(o.Label))
		switch o.Kind {
		case "inn":
			// State the benefit, not just the price. Without a benefit clause the
			// inn read as cost-with-nothing next to the free shade-tree catnap's
			// stated "small revival", so a weak model always picked the tree and
			// under-rested (a catnap eases ≤4 tiredness; a room is a full recovery).
			// The clause completes the tradeoff without steering the choice. LLM-305.
			//
			// The item name stays exact: a room is booked as nights_stay, and a
			// buyer who saw only "a room" offered for item "room", which no
			// keeper can fill (LLM-1044). The cost text that follows still says
			// "ask the keeper" when the buyer has no last-paid price.
			fmt.Fprintf(b, " — rent a room (item %s) for a full night's proper rest", nightsStayItem)
		case "home":
			if o.AfterShiftOnly {
				// On shift the bed-down is refused until off-shift, so name when it
				// is actually available rather than offer it as a now-action (LLM-62).
				b.WriteString(" — sleep in your own bed once your shift ends")
			} else {
				b.WriteString(" — sleep in your own bed")
			}
		case "remedy":
			fmt.Fprintf(b, " — buy %s", sanitizeInline(o.ItemLabel))
			if o.Magnitude > 0 {
				fmt.Fprintf(b, " (%s)", itemFeltAmount(o.Magnitude, "tiredness"))
			}
		default:
			if o.Magnitude > 0 {
				fmt.Fprintf(b, " — %s", itemFeltAmount(o.Magnitude, "tiredness"))
			}
		}
		if o.CostText != "" {
			fmt.Fprintf(b, ", %s", o.CostText)
		}
		if o.Distance != "" {
			fmt.Fprintf(b, ", %s", o.Distance)
			if o.Direction != "" {
				fmt.Fprintf(b, " %s", o.Direction)
			}
		}
		// The id is what makes the cue actionable: move_to(structure_id) walks the
		// actor here, and the tool rejects a bare name. Keyed on Kind so each kind
		// renders the right handle — the structure-backed kinds emit StructureID;
		// the free-object "rest" kind emits ObjectID, which move_to accepts on the
		// SAME structure_id field (it falls through to an object visit for a
		// refresh-source object — ZBBS-HOME-359). The "rest" handle is load-bearing:
		// without it the model falls back to the bare name, and the by-name path is
		// radius-limited so a distant rest spot 404s. Mirrors the satiation
		// free-source cue. Non-empty guards are defensive — the gatherers populate
		// the handle for every option of these kinds.
		switch o.Kind {
		case "inn", "home", "remedy":
			if o.StructureID != "" {
				fmt.Fprintf(b, " (destination: %s)", o.StructureID)
			}
		case "rest":
			if o.ObjectID != "" {
				fmt.Fprintf(b, " (destination: %s)", o.ObjectID)
			}
		}
		// On-shift home bed: the structure_id keeps the bed a real move_to target
		// (mark-don't-hide), but a weak model can still walk off mid-shift on the id
		// alone despite the "once your shift ends" qualifier. Close the bullet with
		// an explicit stay-put directive — the last thing read on the line. LLM-62.
		if o.Kind == "home" && o.AfterShiftOnly {
			b.WriteString(" — stay at your post until then")
		}
		// An inn the actor remembers finding shut (keeper not tending it, incl. abed
		// now the capture gates on availability — LLM-126). Decaying experiential
		// memory, replaces the old omniscient live-asleep marker: the actor only
		// knows the desk was shut if it actually went there.
		if o.Shut {
			b.WriteString(closedBusinessAnnotation)
		}
		b.WriteString("\n")
	}
	if len(v.OwnStock) > 0 {
		fmt.Fprintf(b, "You have %s on hand — consume to recover.\n", renderOwnStockLine(v.OwnStock, "tiredness", 0))
	}
	b.WriteString("\n")
}
