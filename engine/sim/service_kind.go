package sim

// service_kind.go — LLM-1431. What a sale brings the buyer when the thing sold is not
// goods. A room, a mend and the wright's work never go into a pack, so a line that says
// "it's in your pack now" or "to keep" is false for them. Every such line asks here
// first and picks its words by the answer.

// ServiceKind is what sort of service an item is. The zero value means goods, so a
// line that knows nothing of services keeps its goods wording.
type ServiceKind string

const (
	NotAService ServiceKind = ""
	// ServiceRoom is a night's lodging: the room is the guest's from the sale, or
	// booked for a later night.
	ServiceRoom ServiceKind = "room"
	// ServiceMending is the mending of the buyer's own clothes, done at the sale.
	ServiceMending ServiceKind = "mending"
	// ServiceWrightWork is the wright's work, ordered at the sale and done later at the
	// buyer's business.
	ServiceWrightWork ServiceKind = "wright_work"
	// ServiceOther is any other item with the "service" capability. None is in the
	// catalog now. An operator can add one, and its lines must then claim no more than
	// that it was paid for.
	ServiceOther ServiceKind = "other"
)

// ServiceKindOf reads the kind off the item's capabilities, never its name, so an
// operator who gives another item the same capability gets the same words. The order of
// the tests is the order commitPayTransfer delivers in. An item that is not in the
// catalog (or an empty one, as on a sale of several goods) counts as goods.
func ServiceKindOf(kinds map[ItemKind]*ItemKindDef, item ItemKind) ServiceKind {
	def := kinds[item]
	if def == nil {
		return NotAService
	}
	if def.HasCapability("lodging") {
		return ServiceRoom
	}
	if def.HasCapability(CapabilityMending) {
		return ServiceMending
	}
	if _, isWrightService := WrightServiceOf(kinds, item); isWrightService {
		return ServiceWrightWork
	}
	if def.HasCapability("service") {
		return ServiceOther
	}
	return NotAService
}

// StampService writes which service a sale is on the payload of its durable `paid` or
// `delivered` row (LLM-1440), and nothing for goods. The readers are the coin record's boot
// seed, the Magistrate's record and the day note in llm-memory-api. The key is the engine's
// own, as ledger_id is. (On an order_lapsed row `service` is a different thing, a bool.)
func StampService(payload map[string]any, service ServiceKind) {
	if service != NotAService {
		payload["service"] = string(service)
	}
}

// CoinServices are the services in the order in which the coin record counts them and a
// line names them.
var CoinServices = [...]ServiceKind{ServiceRoom, ServiceMending, ServiceWrightWork, ServiceOther}

// WrightWorkWords says what a finished job of the wright did for owner, in the past and in
// the present tense: "mended Hannah Boggs's business", "mends Hannah Boggs's business".
// owner may be "".
func WrightWorkWords(kinds map[ItemKind]*ItemKindDef, item ItemKind, owner string) (did, does string) {
	whose := "a customer's"
	if owner != "" {
		whose = owner + "'s"
	}
	svc, ok := WrightServiceOf(kinds, item)
	switch {
	case !ok: // the item has left the catalog since
		return "finished " + whose + " order of work", "finishes " + whose + " order of work"
	case svc.Capability == CapabilityEquipmentService:
		return "serviced the equipment at " + whose + " business", "services the equipment at " + whose + " business"
	}
	return "mended " + whose + " business", "mends " + whose + " business"
}

// DeliveredService says which service a `delivered` entry records, with how many units
// (nights, for a room). A sale of a room or a mend closes its order at once, and a
// closed order is logged as a delivery, so the readers of the log need this to not call
// it a parcel. NotAService for goods and for every other entry.
func (e ActionLogEntry) DeliveredService(kinds map[ItemKind]*ItemKindDef) (ServiceKind, int) {
	if e.ActionType != ActionTypeDelivered || len(e.Goods) != 1 {
		return NotAService, 0
	}
	return ServiceKindOf(kinds, e.Goods[0].Kind), e.Goods[0].Qty
}
