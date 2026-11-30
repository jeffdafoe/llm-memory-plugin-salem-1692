package sim

import (
	"fmt"
	"math"
	"strings"
)

// lodging_item_steer.go — LLM-1044. A buyer who wants a bed makes a
// pay_with_item offer for item "room" (or "bed", "lodging", ...) because that is
// the word it has. The catalog has no such kind — a room is sold as the lodging
// kind (nights_stay) — so the buy path rejects the name. When the named seller
// lets rooms, the rejection gives the real call instead of the plain
// unknown-item error, in the LLM-561 shape: concrete values, one call the model
// can copy.

// NightsStayItem is the catalog's lodging kind: a night's room at an inn,
// carrying the "service" and "lodging" capabilities. The buyer-facing cues
// name it, so the steer names it too.
const NightsStayItem ItemKind = "nights_stay"

// isLodgingItemWord reports whether an item argument is a lodging word: a
// closed list of whole phrases, compared after trim + lower + leading-article
// strip, with underscores and hyphens read as spaces ("night_stay"). Whole
// phrases, the isLaborToken (LLM-167) posture, so an item that only CONTAINS a
// room word ("breakfast in bed", "mushroom") never matches. Free-text pay `for`
// phrases use the word-level isLodgingToken instead (LLM-177); an item slot
// holds a name, not a sentence.
func isLodgingItemWord(name string) bool {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	switch stripLeadingArticle(strings.Join(strings.Fields(s), " ")) {
	case "room", "rooms", "bed", "beds", "bedroom", "bedrooms", "private room",
		"lodging", "lodgings", "night's lodging", "nights lodging", "night lodging",
		"room for the night", "bed for the night", "lodging for the night",
		"night", "nights", "night's stay", "nights stay", "night stay",
		"overnight stay", "stay the night":
		return true
	}
	return false
}

// sellerLetsRooms reports whether a seller keeps a place with a private
// bedroom — the same test PayWithItem's lodging intake applies to a
// nights_stay offer (WORK-343), so a steered call never bounces on that gate.
func sellerLetsRooms(w *World, seller *Actor) bool {
	if seller == nil || seller.WorkStructureID == "" {
		return false
	}
	structure, ok := w.Structures[seller.WorkStructureID]
	if !ok || structure == nil {
		return false
	}
	for _, r := range structure.Rooms {
		if r != nil && r.Kind == RoomKindPrivate {
			return true
		}
	}
	return false
}

// lodgingItemSteer builds the buy-path rejection for a lodging word offered to
// a seller who lets rooms. ok=false leaves the caller's plain unknown-item
// error in place: the word is not a lodging word, the seller lets no rooms (a
// "room" asked of a cooper is just an unknown good), or nights_stay is missing
// from the catalog or no longer carries the "lodging" capability.
//
// The steered item is NightsStayItem by name, not "any lodging-capability
// kind": the rest-options cue names nights_stay, so the steer must name the
// same item (code_review).
//
// The retry is one complete call with the buyer's own values: qty is the
// number of nights the buyer asked for (the keeper's grant runs Order.Qty
// nights), and amount is that many nights at the village's nightly rate
// (LodgingNightlyRate of the weekly setting, the figure keepers advertise).
// With the rate switched off (0), or a total too large for an int, there is no
// village price to name: the retry carries the buyer's own amount when it
// offered one, else it asks for a coin amount.
func lodgingItemSteer(w *World, seller *Actor, itemName string, qty, amount int) (string, bool) {
	if !isLodgingItemWord(itemName) || !sellerLetsRooms(w, seller) {
		return "", false
	}
	if def := w.ItemKinds[NightsStayItem]; def == nil || !def.HasCapability("lodging") {
		return "", false
	}
	// qty 0 means "left out"; a room is at least one night.
	if qty < 1 {
		qty = 1
	}
	name := seller.DisplayName
	if name == "" {
		name = string(seller.ID)
	}
	nights := "1 night"
	if qty != 1 {
		nights = fmt.Sprintf("%d nights", qty)
	}
	nightly := LodgingNightlyRate(w.Settings.LodgingDefaultWeeklyRate)
	if nightly > 0 && qty <= math.MaxInt/nightly {
		total := nightly * qty
		return fmt.Sprintf(
			"there is no item %q — a room is booked as %s. %s lets rooms at %s a night. For %s, call pay_with_item with seller %q, item %q, qty %d, consume_now false, and amount %d.",
			itemName, NightsStayItem, name, coinsPhrase(nightly), nights, name, string(NightsStayItem), qty, total,
		), true
	}
	if amount > 0 {
		return fmt.Sprintf(
			"there is no item %q — a room is booked as %s. For %s from %s, call pay_with_item with seller %q, item %q, qty %d, consume_now false, and amount %d.",
			itemName, NightsStayItem, nights, name, name, string(NightsStayItem), qty, amount,
		), true
	}
	return fmt.Sprintf(
		"there is no item %q — a room is booked as %s. For %s from %s, call pay_with_item with seller %q, item %q, qty %d, consume_now false, and amount set to the coins you offer for the stay.",
		itemName, NightsStayItem, nights, name, name, string(NightsStayItem), qty,
	), true
}
