package sim

import (
	"errors"
	"fmt"
	"log"
	"math"
	"time"
)

// wright_service.go — LLM-1092. The wright's two trades as one mechanism:
// equipment service (LLM-648: millstones dressed, blades whetted) and business
// repair (the stall-wear mend, LLM-118, sold as a service instead of done by the
// owner). Both are bought where wright and owner meet and done later, on site,
// as a timed job:
//
//   - The SALE never delivers. Every accepted service offer mints a Ready Order
//     (full prepay, or an LLM-357 deposit with the balance due when the job is
//     done). The sale does not ask whether the wright holds the stone or the
//     nails: a wright with no stone and no coin must be able to take a job, or he
//     can never earn the coin to buy the stone (the live Lewis Walker case).
//   - The JOB is a SourceActivity at the buyer's business. Repair is done at
//     the business — at its loiter pin, or inside a walk-in he may enter (the
//     repair tool, StartRepair).
//     Equipment service is done INSIDE (StartEquipmentService). The stone or
//     nails must be in hand to start and are drawn only when the job lands, so a
//     walk-off or a restart costs time, never materials. The window itself is
//     saved across a restart (the LLM-737 town-repair columns, generalized).
//   - When the job lands: the materials are drawn, the wear or equipment use is
//     reset, whatever balance is owed is taken from the owner's purse up to what
//     he holds (no debt — LLM-995), and the order is Delivered.
//   - A lapsed service order always refunds the owner (seller fault): the owner
//     has nothing to do for the job to happen. An order whose job is no longer
//     needed (the owner mended a degraded business himself) closes with a full
//     refund and no fault.
//
// Design record: the LLM-1092 Jira ticket (decisions, design detail, comments).

// CapabilityBusinessRepair is the item-capability token that marks the wright's
// repair service. Like CapabilityEquipmentService it rides with "service" (no
// inventory backing).
const CapabilityBusinessRepair = "business_repair"

// BusinessRepairKind is the catalog item for the wright's repair service.
const BusinessRepairKind = ItemKind("business_repair")

// SourceActivityService is the wright's equipment-service job: a timed window
// INSIDE the buyer's business. (The repair job reuses SourceActivityRepair, so
// the existing repair look, tooltip and narration carry over.)
const SourceActivityService SourceActivityKind = "service"

// DefaultEquipmentServiceDurationSeconds is how long an equipment-service job
// takes when the setting is unset: an hour (Jeff, 2026-12-01: "lets make
// equipment service lengthy").
const DefaultEquipmentServiceDurationSeconds = 3600

// DefaultWrightServiceOrderHours is how long a service order stays open before
// it lapses and refunds, when the setting is unset. A day covers an order struck
// in the evening, a trip to buy the stone, and the restarts in between.
const DefaultWrightServiceOrderHours = 24

// WrightService describes one of the wright's two services: what the job uses
// and where it is done. Plain values, so perception can use it too.
type WrightService struct {
	// Capability is CapabilityEquipmentService or CapabilityBusinessRepair.
	Capability string
	// Material is what one job draws from the wright: a whetstone or nails. A repair
	// takes boards besides, where the village has a sawmill (WrightMaterials).
	Material ItemKind
	// Inside is true when the job is done inside the business (equipment), false
	// when it is done outside at the loiter pin (repair).
	Inside bool
	// Activity is the SourceActivity kind the job runs as.
	Activity SourceActivityKind
}

// WrightServiceOf reports whether item is one of the wright's services and, if
// so, which. Keyed on the catalog capability (not the item name), so an operator
// who tags another item the same way gets the same behaviour. An item that
// somehow carries both capabilities resolves as equipment service.
func WrightServiceOf(kinds map[ItemKind]*ItemKindDef, item ItemKind) (WrightService, bool) {
	def := kinds[item]
	if def == nil {
		return WrightService{}, false
	}
	if def.HasCapability(CapabilityEquipmentService) {
		return WrightService{Capability: CapabilityEquipmentService, Material: WhetstoneKind, Inside: true, Activity: SourceActivityService}, true
	}
	if def.HasCapability(CapabilityBusinessRepair) {
		return WrightService{Capability: CapabilityBusinessRepair, Material: NailItemKind, Inside: false, Activity: SourceActivityRepair}, true
	}
	return WrightService{}, false
}

// wrightServiceFor is the World-side shorthand.
func wrightServiceFor(w *World, item ItemKind) (WrightService, bool) {
	if w == nil {
		return WrightService{}, false
	}
	return WrightServiceOf(w.ItemKinds, item)
}

// WrightMaterialPerJob is how many units of the material one job draws. Equipment
// service draws WhetstonesPerService; a repair draws the same nail count an
// owner's own mend takes (stall_nails_per_repair), so the two repair paths cost
// the same nails.
func WrightMaterialPerJob(svc WrightService, nailsPerRepair int) int {
	if svc.Capability == CapabilityBusinessRepair {
		if nailsPerRepair <= 0 {
			return DefaultStallNailsPerRepair
		}
		return nailsPerRepair
	}
	return WhetstonesPerService
}

// WrightMaterials is everything one job draws, the service's own material first: a
// stone, or nails and, where the village has a sawmill, boards (LLM-1528,
// stall_boards_per_repair). The boards are the wright's alone: an owner who mends his
// own business takes only nails (StartRepair), so that nobody is stuck with a worn
// business for want of a board (the LLM-446 rule).
func WrightMaterials(svc WrightService, settings WorldSettings) []ItemKindQty {
	out := []ItemKindQty{{Kind: svc.Material, Qty: WrightMaterialPerJob(svc, settings.StallNailsPerRepair)}}
	if svc.Capability == CapabilityBusinessRepair && settings.StallBoardsPerRepair > 0 {
		out = append(out, ItemKindQty{Kind: BoardItemKind, Qty: settings.StallBoardsPerRepair})
	}
	return out
}

// ShortMaterial is the first of materials that the pack has too few of; ok is false
// when it has them all.
func ShortMaterial(pack map[ItemKind]int, materials []ItemKindQty) (short ItemKindQty, ok bool) {
	for _, m := range materials {
		if pack[m.Kind] < m.Qty {
			return m, true
		}
	}
	return ItemKindQty{}, false
}

// WrightServiceDueBusiness returns the buyer's business when it needs this
// service now, else nil. Equipment: equipment use at or above the due threshold
// (DueOwnedBusiness, the predicate the owner cue already shares). Repair: worn to
// the repair threshold or degraded (StallRepairable, the predicate the owner's
// own repair keys on). This is the one statement of "is there a job", shared by
// the sale gates, the job start and the job landing.
func WrightServiceDueBusiness(objects map[VillageObjectID]*VillageObject, buyerID ActorID, svc WrightService, settings WorldSettings) *VillageObject {
	if svc.Capability == CapabilityEquipmentService {
		return DueOwnedBusiness(objects, buyerID, settings.EquipmentServiceDueThreshold)
	}
	stall := OwnedWearableStall(objects, buyerID)
	if !StallRepairable(stall, settings.StallWearRepairThreshold, settings.StallWearDegradeThreshold) {
		return nil
	}
	return stall
}

// openWrightOrderFor returns the buyer's open (Ready) order for the same
// SERVICE as item — matched on the service capability, not the catalog name, so
// two items tagged for the same work still count as one job — from any seller,
// or nil. One open order per service per owner: a second payment for the same
// job would buy nothing.
func openWrightOrderFor(w *World, buyerID ActorID, item ItemKind) *Order {
	want, ok := wrightServiceFor(w, item)
	if !ok {
		return nil
	}
	var found *Order
	for _, o := range w.Orders {
		if o == nil || o.State != OrderStateReady || o.BuyerID != buyerID {
			continue
		}
		if svc, isService := wrightServiceFor(w, o.Item); !isService || svc.Capability != want.Capability {
			continue
		}
		// Lowest id wins, so the answer does not depend on map order.
		if found == nil || o.ID < found.ID {
			found = o
		}
	}
	return found
}

// isWrightServiceOrder reports whether an order is for one of the wright's
// services.
func isWrightServiceOrder(w *World, o *Order) bool {
	if o == nil {
		return false
	}
	_, ok := wrightServiceFor(w, o.Item)
	return ok
}

// ValidateWrightServiceSale is the one non-mutating statement of what a service
// SALE needs, shared by the intake gates, the quote-take fast path, the accept
// gate and the commit preflight (the ValidateMendingDelivery contract: coins move
// before commitPayTransfer's branches, so every way a sale can fail must be
// checkable first). It deliberately does NOT check the wright's stone or nails —
// the job needs them, the sale does not. The callers check the offer's shape
// (qty 1, the buyer as sole consumer, not a gift, coins only) themselves, as
// they phrase those refusals for their own caller.
func ValidateWrightServiceSale(w *World, seller, buyer *Actor, item ItemKind) error {
	svc, ok := wrightServiceFor(w, item)
	if !ok {
		return fmt.Errorf("item %q is not one of the wright's services", item)
	}
	if !itemHasCapability(w, item, "service") {
		return fmt.Errorf("item %q has the %s capability without service — misconfigured catalog", item, svc.Capability)
	}
	if seller == nil {
		return errors.New("wright service: no seller")
	}
	if !ActorIsWright(w.VillageObjects, StructureID(seller.WorkStructureID), seller.ID) {
		return fmt.Errorf("%s is not the keeper of a wright's workshop", seller.DisplayName)
	}
	if buyer == nil {
		return errors.New("wright service: no buyer")
	}
	if WrightServiceDueBusiness(w.VillageObjects, buyer.ID, svc, w.Settings) == nil {
		if svc.Capability == CapabilityBusinessRepair {
			return fmt.Errorf("%s has no business worn enough to need the wright's repair", buyer.DisplayName)
		}
		return fmt.Errorf("%s has no business equipment due for service", buyer.DisplayName)
	}
	if o := openWrightOrderFor(w, buyer.ID, item); o != nil {
		return fmt.Errorf("%s has already paid for this work and the order is still open", buyer.DisplayName)
	}
	return nil
}

// wrightSaleRefusal turns a ValidateWrightServiceSale error into the
// buyer-facing sentence the intake gates return, so the model reads what to do
// rather than an engine string.
func wrightSaleRefusal(w *World, seller, buyer *Actor, item ItemKind) error {
	svc, _ := wrightServiceFor(w, item)
	if !ActorIsWright(w.VillageObjects, StructureID(seller.WorkStructureID), seller.ID) {
		return fmt.Errorf("%s is not the keeper of a wright's workshop — no one here to take on that work.", seller.DisplayName)
	}
	if WrightServiceDueBusiness(w.VillageObjects, buyer.ID, svc, w.Settings) == nil {
		if svc.Capability == CapabilityBusinessRepair {
			return errors.New("your business isn't worn enough to need the wright's repair yet.")
		}
		return errors.New("your equipment isn't due for the wright's service yet.")
	}
	if openWrightOrderFor(w, buyer.ID, item) != nil {
		return errors.New("you have already paid the wright for this work — the wright will come to do it.")
	}
	if err := ValidateWrightServiceSale(w, seller, buyer, item); err != nil {
		return err
	}
	return nil
}

// wrightServiceOrderExpiresAt is how long a service order stays open.
func wrightServiceOrderExpiresAt(w *World, at time.Time) time.Time {
	hours := w.Settings.WrightServiceOrderHours
	if hours <= 0 {
		hours = DefaultWrightServiceOrderHours
	}
	return at.Add(time.Duration(hours) * time.Hour)
}

// WrightJobDuration is how long one job takes: an equipment-service job runs
// equipment_service_duration_seconds; a repair runs the same window an owner's
// own mend does (stall_repair_duration_seconds). It takes the settings, not the
// World, so the rounds cue can ask it too (LLM-1522).
func WrightJobDuration(settings WorldSettings, svc WrightService) time.Duration {
	if svc.Capability == CapabilityEquipmentService {
		secs := settings.EquipmentServiceDurationSeconds
		if secs <= 0 {
			secs = DefaultEquipmentServiceDurationSeconds
		}
		return time.Duration(secs) * time.Second
	}
	secs := settings.StallRepairDurationSeconds
	if secs <= 0 {
		secs = DefaultStallRepairDurationSeconds
	}
	return time.Duration(secs) * time.Second
}

// IsWrightJob reports whether a window is the wright's paid job on an order —
// the window the checkpoint saves across a restart beside the town repair.
func (act *SourceActivity) IsWrightJob() bool {
	return act != nil && act.OrderID != 0
}

// RestoredWrightJob rebuilds the wright's job window from the checkpoint. The
// original Until is kept, so a restart neither adds nor takes away work; a window
// whose Until passed while the engine was down lands on the first completion
// sweep, which re-checks the order and the business as any landing does.
func RestoredWrightJob(kind SourceActivityKind, objectID VillageObjectID, orderID OrderID, startedAt, until time.Time) *SourceActivity {
	return &SourceActivity{
		Kind:      kind,
		ObjectID:  objectID,
		OrderID:   orderID,
		StartedAt: startedAt,
		Until:     until,
	}
}

// wrightJobInFlightOn reports whether some actor is mid-job on this order. The
// order sweep reads it so an order does not lapse — and refund — under a wright
// who is doing the work right now.
func wrightJobInFlightOn(w *World, orderID OrderID) bool {
	for _, a := range w.Actors {
		if a != nil && a.SourceActivity != nil && a.SourceActivity.OrderID == orderID {
			return true
		}
	}
	return false
}

// WrightJobLive reports the business an open service order's job is for, when
// that job can still be done: the order is Ready and not past its deadline, and
// the buyer's business still needs this service. Nil otherwise. The one
// statement of "is this a job", shared by the job start (wrightJobHere), the
// entry grant (wrightOrderHereFor) and the wright's rounds cue, so the cue never
// offers a start the command refuses. A stale order is left to the sweep
// (lapse, refund) or the landing (not-needed close).
func WrightJobLive(objects map[VillageObjectID]*VillageObject, o *Order, svc WrightService, settings WorldSettings, now time.Time) *VillageObject {
	if o == nil || o.State != OrderStateReady {
		return nil
	}
	if !o.ExpiresAt.IsZero() && !now.Before(o.ExpiresAt) {
		return nil
	}
	return WrightServiceDueBusiness(objects, o.BuyerID, svc, settings)
}

// wrightOrderHereFor finds the open order of this service, sold by the wright,
// whose buyer's business is obj. Nil when there is none.
func wrightOrderHereFor(w *World, sellerID ActorID, svc WrightService, obj *VillageObject, now time.Time) *Order {
	if obj == nil {
		return nil
	}
	var found *Order
	for _, o := range w.Orders {
		if o == nil || o.State != OrderStateReady || o.SellerID != sellerID {
			continue
		}
		s, ok := wrightServiceFor(w, o.Item)
		if !ok || s.Capability != svc.Capability {
			continue
		}
		if WrightJobLive(w.VillageObjects, o, s, w.Settings, now) != obj {
			continue
		}
		if found == nil || o.ID < found.ID {
			found = o
		}
	}
	return found
}

// atBusinessForRepair reports whether the actor stands at the business for the
// repair job: at its loiter pin outside, or inside it. The same AtBusiness rule
// the owner's own mend uses (Jeff, 2026-12-02). Outside is the usual case — the
// market stalls are owner-only, so the wright cannot go in — but a move_to to a
// walk-in he may enter (the Tavern, the Inn) takes him inside, and outside-only
// would strand the job there with no tool to step back out to the pin.
func atBusinessForRepair(w *World, actor *Actor, obj *VillageObject) bool {
	if actor == nil || obj == nil {
		return false
	}
	pin, ok := effectiveObjectLoiterTile(w, obj.ID)
	return AtBusiness(actor.Pos, actor.InsideStructureID, obj.ID, pin, ok)
}

// atBusinessInside reports whether the actor stands inside the business. A
// structure-backed business shares its id with its village object; every live
// business is structure-backed. A business with no structure has no inside, so
// the pin stands in for it there.
func atBusinessInside(w *World, actor *Actor, obj *VillageObject) bool {
	if actor == nil || obj == nil {
		return false
	}
	if _, hasStructure := w.Structures[StructureID(obj.ID)]; !hasStructure {
		pin, ok := effectiveObjectLoiterTile(w, obj.ID)
		return ok && actor.Pos.Chebyshev(pin) <= LoiterAttributionTiles
	}
	return actor.InsideStructureID == StructureID(obj.ID)
}

// wrightJobHere resolves the job the wright can start where he stands: the
// business he is at (inside for equipment; inside or at the pin for repair) and
// his open order on it. Returns nil when he is not a wright or there is no such order here.
func wrightJobHere(w *World, actor *Actor, svc WrightService, now time.Time) (*Order, *VillageObject) {
	if actor == nil || !ActorIsWright(w.VillageObjects, StructureID(actor.WorkStructureID), actor.ID) {
		return nil, nil
	}
	var best *Order
	var bestObj *VillageObject
	for _, o := range w.Orders {
		if o == nil || o.State != OrderStateReady || o.SellerID != actor.ID {
			continue
		}
		s, ok := wrightServiceFor(w, o.Item)
		if !ok || s.Capability != svc.Capability {
			continue
		}
		// Only a job that can still be done: a stale lower-id order must not
		// take the call from a live one at the same place.
		obj := WrightJobLive(w.VillageObjects, o, s, w.Settings, now)
		if obj == nil {
			continue
		}
		here := false
		if svc.Inside {
			here = atBusinessInside(w, actor, obj)
		} else {
			here = atBusinessForRepair(w, actor, obj)
		}
		if !here {
			continue
		}
		if best == nil || o.ID < best.ID {
			best, bestObj = o, obj
		}
	}
	return best, bestObj
}

// startWrightJob opens the job window on an order the wright stands at. The
// checks run in the order a model can act on: the order is still good, the job is
// still needed, the materials are in hand. Nothing is drawn here.
func startWrightJob(w *World, actor *Actor, o *Order, obj *VillageObject, svc WrightService, now time.Time) (any, error) {
	// LLM-1498: hired since the tick that offered him the tool began. The rounds cue
	// steps aside for the same hires (LLM-651), and the order keeps.
	if workerHasLiveJob(w, actor.ID) {
		return nil, ModelFacingError{Msg: "you have taken a hired job — see it through first, then do this work. The order stays open."}
	}
	if !o.ExpiresAt.IsZero() && !now.Before(o.ExpiresAt) {
		finalizeOrderTerminal(w, o, OrderStateExpired, now)
		return nil, ModelFacingError{Msg: "that order has run out of time and is closed, so there is no job here now."}
	}
	// LLM-1522: nor does he start work that would run past a job he has promised. Below the
	// expiry, because the refusal says that the order stays open.
	takes := WrightJobDuration(w.Settings, svc)
	if err := refuseTaskPastPromisedJob(w, actor, takes, now); err != nil {
		return nil, ModelFacingError{Msg: err.Error() + " The order stays open."}
	}
	name := sourceActivityObjectName(w, obj)
	if WrightServiceDueBusiness(w.VillageObjects, o.BuyerID, svc, w.Settings) != obj {
		closeWrightOrderNotNeeded(w, o, now)
		return nil, ModelFacingError{Msg: fmt.Sprintf(
			"%s no longer needs the work — the order is closed.", WithDefiniteArticle(name))}
	}
	if short, ok := ShortMaterial(actor.Inventory, WrightMaterials(svc, w.Settings)); ok {
		return nil, ModelFacingError{Msg: fmt.Sprintf(
			"the work takes %s and you have %d — get them first, then come back.",
			countGood(w.ItemKinds, short.Kind, short.Qty), actor.Inventory[short.Kind])}
	}
	actor.SourceActivity = &SourceActivity{
		Kind:      svc.Activity,
		ObjectID:  obj.ID,
		OrderID:   o.ID,
		StartedAt: now,
		Until:     now.Add(takes),
	}
	w.emit(&SourceActivityStarted{
		ActorID:    actor.ID,
		ObjectID:   obj.ID,
		Kind:       svc.Activity,
		Until:      actor.SourceActivity.Until,
		At:         now,
		SourceName: sourceActivityWireLabel(w, obj.ID),
	})
	if svc.Activity == SourceActivityRepair {
		emitRepairNarration(w, actor, name, now)
	}
	return SourceActivityStartResult{
		Started:    true,
		Kind:       svc.Activity,
		ObjectID:   obj.ID,
		SourceName: name,
		Until:      actor.SourceActivity.Until,
	}, nil
}

// StartEquipmentService returns a Command that starts the wright's
// equipment-service job: he must stand INSIDE a business whose owner holds an
// open equipment-service order from him, and hold the whetstone. The stone is
// drawn when the job lands, not now.
func StartEquipmentService(actorID ActorID) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			actor, ok := w.Actors[actorID]
			if !ok || actor == nil {
				return nil, fmt.Errorf("StartEquipmentService: actor %q not in world", actorID)
			}
			if actor.MoveIntent != nil {
				return nil, ModelFacingError{Msg: "you are walking — go inside the business before you start on its equipment."}
			}
			now := time.Now().UTC()
			// Land a finished-but-not-yet-swept window first, so a stale one does
			// not read as "still busy" (the StartRepair posture).
			completeIfDue(w, actorID, actor, now)
			if actor.SourceActivity != nil {
				return nil, ModelFacingError{Msg: "you are already busy — finish what you're doing first."}
			}
			svc := WrightService{Capability: CapabilityEquipmentService, Material: WhetstoneKind, Inside: true, Activity: SourceActivityService}
			if !ActorIsWright(w.VillageObjects, StructureID(actor.WorkStructureID), actor.ID) {
				return nil, ModelFacingError{Msg: "only the wright services a business's equipment."}
			}
			o, obj := wrightJobHere(w, actor, svc, now)
			if o == nil {
				return nil, ModelFacingError{Msg: "there is no equipment job of yours here — go inside the business whose owner paid you for it."}
			}
			return startWrightJob(w, actor, o, obj, svc, now)
		},
	}
}

// landWrightJob lands a finished wright job. Called from
// applyCompletedSourceActivity with the window already cleared. Reports whether
// the job landed (and so whether SourceActivityCompleted went out).
//
// Each refusal leaves the world as the job found it, except "no longer needed",
// which closes the order with a refund:
//   - the order is gone or no longer Ready (it lapsed, or was closed) → nothing;
//   - the business no longer needs the work → close with a full refund;
//   - the wright no longer holds the materials → nothing; the order stays open.
func landWrightJob(w *World, actor *Actor, act *SourceActivity, now time.Time) bool {
	o := w.Orders[act.OrderID]
	if o == nil || o.State != OrderStateReady || o.SellerID != actor.ID {
		log.Printf("sim/wright: %q finished a job on order %d, which is no longer open — nothing lands", actor.ID, act.OrderID)
		return false
	}
	svc, ok := wrightServiceFor(w, o.Item)
	if !ok {
		return false
	}
	obj := w.VillageObjects[act.ObjectID]
	if obj == nil || WrightServiceDueBusiness(w.VillageObjects, o.BuyerID, svc, w.Settings) != obj {
		closeWrightOrderNotNeeded(w, o, now)
		return false
	}
	materials := WrightMaterials(svc, w.Settings)
	if short, ok := ShortMaterial(actor.Inventory, materials); ok {
		log.Printf("sim/wright: %q finished the job on order %d without the %d %s it takes — nothing lands, the order stays open",
			actor.ID, o.ID, short.Qty, short.Kind)
		return false
	}
	// Draw the materials now that the work is done (delete-on-zero inventory).
	for _, m := range materials {
		actor.Inventory[m.Kind] -= m.Qty
		if actor.Inventory[m.Kind] <= 0 {
			actor.removeStock(m.Kind)
		}
	}
	if svc.Capability == CapabilityEquipmentService {
		obj.EquipmentUse = 0
	} else {
		setBusinessWear(w, obj, 0, now)
	}

	// The balance on a deposit order: taken from the owner wherever he is, up to
	// what he holds. No debt (LLM-995): a shortfall is the wright's loss.
	buyer := w.Actors[o.BuyerID]
	due := orderBalanceDue(o)
	paid := 0
	if due > 0 && buyer != nil {
		paid = due
		if spendable := buyer.SpendableCoins(CoinForGoods); spendable < paid {
			paid = spendable
		}
		if paid < 0 {
			paid = 0
		}
		if actor.Coins > math.MaxInt-paid {
			paid = 0
		}
		if paid > 0 {
			buyer.Coins -= paid
			actor.Coins += paid
			drawVisitorSpend(buyer, paid, CoinForGoods)
			// The balance leg wears the wright's own workshop the way any sale's coin
			// does (the deliver_order balance leg, LLM-411).
			accrueStallWear(w, actor, saleWear{
				Lines:     []QuoteLine{{ItemKind: o.Item, Qty: o.Qty}},
				Consumers: 1,
				Amount:    o.Amount,
				Charge:    paid,
			}, now)
			recordOrderBalancePaid(w, o, buyer, actor, paid, now)
		}
	}

	buyerName := string(o.BuyerID)
	if buyer != nil {
		buyerName = buyer.DisplayName
	}
	name := sourceActivityObjectName(w, obj)
	sellerFact, buyerFact := wrightJobDoneFacts(svc, actor.DisplayName, buyerName, name, due, paid)
	if _, err := RecordInteraction(o.SellerID, o.BuyerID, InteractionDelivered, sellerFact, now).Fn(w); err != nil {
		log.Printf("sim/wright: RecordInteraction seller→buyer order %d: %v", o.ID, err)
	}
	if buyer != nil {
		if _, err := RecordInteraction(o.BuyerID, o.SellerID, InteractionReceived, buyerFact, now).Fn(w); err != nil {
			log.Printf("sim/wright: RecordInteraction buyer→seller order %d: %v", o.ID, err)
		}
	}
	// The closed order, the reset, the balance and the material draw are saved
	// together at the next checkpoint. A crash before it loses all of them, and the
	// saved job window then lands the job again on reload.
	finalizeOrderTerminal(w, o, OrderStateDelivered, now)
	w.emit(&SourceActivityCompleted{
		ActorID:       actor.ID,
		ObjectID:      act.ObjectID,
		Kind:          act.Kind,
		SourceName:    name,
		WrightJobText: wrightJobDoneNarration(svc, buyerName, name, due, paid),
		At:            now,
	})
	return true
}

// wrightJobDoneNarration is the wright's own completion beat — the line his
// next turn opens with. "You finish mending your stall" (the owner's repair
// beat) would be wrong twice: it is not his stall, and the beat says nothing
// of the money. Second person, like every completion narration.
func wrightJobDoneNarration(svc WrightService, ownerName, businessName string, due, paid int) string {
	place := WithDefiniteArticle(businessName)
	var line string
	if svc.Capability == CapabilityEquipmentService {
		line = fmt.Sprintf("You finish servicing the equipment at %s for %s; it is in good order again.", place, ownerName)
	} else {
		line = fmt.Sprintf("You finish mending %s for %s; it is sound again.", place, ownerName)
	}
	switch {
	case due <= 0:
	case paid >= due:
		line += fmt.Sprintf(" The %s still owed came to you from %s's purse.", coinsPhrase(due), ownerName)
	case paid > 0:
		line += fmt.Sprintf(" Of the %s still owed, %s had only %d to give.", coinsPhrase(due), ownerName, paid)
	default:
		line += fmt.Sprintf(" %s had none of the %s still owed.", ownerName, coinsPhrase(due))
	}
	return line
}

// wrightJobDoneFacts are the two relationship facts a landed job leaves: what was
// done, and what the balance came to.
func wrightJobDoneFacts(svc WrightService, wrightName, ownerName, businessName string, due, paid int) (sellerFact, buyerFact string) {
	place := WithDefiniteArticle(businessName)
	if svc.Capability == CapabilityEquipmentService {
		sellerFact = fmt.Sprintf("I serviced the equipment at %s for %s.", place, ownerName)
		buyerFact = fmt.Sprintf("%s serviced the equipment at %s for me.", wrightName, place)
	} else {
		sellerFact = fmt.Sprintf("I mended %s for %s.", place, ownerName)
		buyerFact = fmt.Sprintf("%s mended %s for me.", wrightName, place)
	}
	switch {
	case due <= 0:
	case paid >= due:
		sellerFact += fmt.Sprintf(" They paid the %d coins still owed.", due)
		buyerFact += fmt.Sprintf(" I paid the %d coins still owed.", due)
	case paid > 0:
		sellerFact += fmt.Sprintf(" They had only %d of the %d coins still owed.", paid, due)
		buyerFact += fmt.Sprintf(" I had only %d of the %d coins still owed.", paid, due)
	default:
		sellerFact += fmt.Sprintf(" They had none of the %d coins still owed.", due)
		buyerFact += fmt.Sprintf(" I had none of the %d coins still owed.", due)
	}
	return sellerFact, buyerFact
}

// closeWrightOrderNotNeeded closes a service order whose job has gone away (the
// owner mended a degraded business himself, or the work was otherwise done) with
// a full refund and no fault. It rides the expiry path, which already refunds
// what the wright still holds and tells both parties; NotNeeded picks the words.
func closeWrightOrderNotNeeded(w *World, o *Order, at time.Time) {
	if o == nil || o.State != OrderStateReady {
		return
	}
	o.notNeeded = true
	finalizeOrderTerminal(w, o, OrderStateExpired, at)
}

// closeWrightOrdersNoLongerNeeded closes every open service order of this
// capability for the owner's business once the work no longer needs doing — the
// owner's own repair landed. Called from the repair completion so the owner's
// money does not sit for a day on a job that is gone.
func closeWrightOrdersNoLongerNeeded(w *World, ownerID ActorID, capability string, at time.Time) {
	var ids []OrderID
	for id, o := range w.Orders {
		if o == nil || o.State != OrderStateReady || o.BuyerID != ownerID {
			continue
		}
		svc, ok := wrightServiceFor(w, o.Item)
		if !ok || svc.Capability != capability {
			continue
		}
		if WrightServiceDueBusiness(w.VillageObjects, ownerID, svc, w.Settings) != nil {
			continue
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		closeWrightOrderNotNeeded(w, w.Orders[id], at)
	}
}

// VillageWrightID returns the village's wright — the owner of a wright-tagged
// workshop who works there (ActorIsWright) — or "" when there is none. The lowest
// id wins if an operator ever sets up two, so the answer is stable.
func VillageWrightID(objects map[VillageObjectID]*VillageObject, workStructureOf func(ActorID) (StructureID, bool)) ActorID {
	var best ActorID
	for _, obj := range objects {
		if !IsWrightStructure(obj) || obj.OwnerActorID == "" {
			continue
		}
		work, ok := workStructureOf(obj.OwnerActorID)
		if !ok || work != StructureID(obj.ID) {
			continue
		}
		if best == "" || obj.OwnerActorID < best {
			best = obj.OwnerActorID
		}
	}
	return best
}

// villageWrightID is the World-side shorthand.
func villageWrightID(w *World) ActorID {
	return VillageWrightID(w.VillageObjects, func(id ActorID) (StructureID, bool) {
		a := w.Actors[id]
		if a == nil {
			return "", false
		}
		return StructureID(a.WorkStructureID), true
	})
}

// RepairReservedForWright reports whether a worn business's repair is the
// wright's paid work and not its owner's (LLM-1092 decision 2): the village has a
// wright, the wear is in the window between the repair and degrade thresholds,
// and the business is not a wright's own workshop (the wright mends his own
// himself). At or past degrade the owner may mend it himself again (the LLM-446
// way out); with no wright the owner mends as he always has.
func RepairReservedForWright(stall *VillageObject, repairThreshold, degradeThreshold int, villageHasWright bool) bool {
	if !villageHasWright || stall == nil || IsWrightStructure(stall) {
		return false
	}
	return StallNeedsRepair(stall, repairThreshold) && !StallDegraded(stall, degradeThreshold)
}

// repairReservedForWright is the World-side shorthand.
func repairReservedForWright(w *World, stall *VillageObject) bool {
	return RepairReservedForWright(stall, w.Settings.StallWearRepairThreshold, w.Settings.StallWearDegradeThreshold, villageWrightID(w) != "")
}

// wrightJobOrderAt reports whether the actor is the seller on an open
// equipment-service order for the business at structureID. It makes him a member
// of that business while the order is open (LLM-1092, the LLM-229 hired-hand
// rule), so he can go inside a market stall or a locked walk-in to do the work.
// A repair order gives no entry: repair is done outside.
func wrightJobOrderAt(w *World, actorID ActorID, structureID StructureID, now time.Time) bool {
	if actorID == "" || structureID == "" {
		return false
	}
	obj := w.VillageObjects[VillageObjectID(structureID)]
	if obj == nil {
		return false
	}
	// Only while he is still the wright (code_review): a former keeper's old
	// order does not keep a door open he can no longer work behind.
	actor := w.Actors[actorID]
	if actor == nil || !ActorIsWright(w.VillageObjects, StructureID(actor.WorkStructureID), actorID) {
		return false
	}
	svc := WrightService{Capability: CapabilityEquipmentService}
	return wrightOrderHereFor(w, actorID, svc, obj, now) != nil
}

// WrightJobTaken describes the job an accept just booked, from the wright's
// side (LLM-1092): the CommissionTaken twin for a service order. accept_pay's
// result reads it so the wright is told the work is booked and where it is
// done, not "the sale is settled" — which would read as the job being done.
// Plain values only, so it can leave the world goroutine.
type WrightJobTaken struct {
	OrderID   OrderID
	BuyerName string
	// Work is the job, verb first: "mend the Blacksmith", "service the
	// equipment inside the Blacksmith".
	Work string
	// Charged is the coin taken at accept (the deposit, or the whole price);
	// BalanceDue what comes from the owner when the job lands.
	Charged    int
	BalanceDue int
	// Need / Noun / Have: what the job draws, and what he holds now. A job that takes
	// more than one thing (LLM-1528) names here the first that he is short of, or its
	// first, and Takes is all of it: "5 nails and 2 boards".
	Need  int
	Noun  string
	Have  int
	Takes string
}

// WrightJobTakenFor reports whether ledgerID's accept booked a wright job for
// sellerID, and if so what. It reads the Order the accept minted (Order.ID ==
// LedgerID), so it must run in the same Command as the accept, after it.
//
// MUST run inside a Command.Fn (reads w.Orders / w.Actors / w.VillageObjects).
func WrightJobTakenFor(w *World, sellerID ActorID, ledgerID LedgerID) (WrightJobTaken, bool) {
	o := w.Orders[OrderID(ledgerID)]
	if o == nil || o.State != OrderStateReady || o.SellerID != sellerID {
		return WrightJobTaken{}, false
	}
	svc, ok := wrightServiceFor(w, o.Item)
	if !ok {
		return WrightJobTaken{}, false
	}
	seller := w.Actors[sellerID]
	if seller == nil {
		return WrightJobTaken{}, false
	}
	buyer := string(o.BuyerID)
	if b := w.Actors[o.BuyerID]; b != nil && b.DisplayName != "" {
		buyer = b.DisplayName
	}
	place := "their business"
	if obj := OwnedWearableStall(w.VillageObjects, o.BuyerID); obj != nil {
		place = WithDefiniteArticle(sourceActivityObjectName(w, obj))
	}
	work := "mend " + place
	if svc.Capability == CapabilityEquipmentService {
		work = "service the equipment inside " + place
	}
	materials := WrightMaterials(svc, w.Settings)
	first, short := ShortMaterial(seller.Inventory, materials)
	if !short {
		first = materials[0]
	}
	takes := ""
	if len(materials) > 1 {
		takes = joinWithAnd(countedGoods(w.ItemKinds, materials))
	}
	return WrightJobTaken{
		OrderID:    o.ID,
		BuyerName:  buyer,
		Work:       work,
		Charged:    orderAmountPaidAtAccept(o),
		BalanceDue: orderBalanceDue(o),
		Need:       first.Qty,
		Noun:       goodNoun(w.ItemKinds, first.Kind, first.Qty),
		Have:       seller.Inventory[first.Kind],
		Takes:      takes,
	}, true
}
