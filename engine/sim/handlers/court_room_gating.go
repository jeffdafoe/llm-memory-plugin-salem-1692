package handlers

// court_room_gating.go — LLM-1323. While the Magistrate sits as the court, the
// people in the room are not offered the tools of trade, hiring and lodging, nor
// the messenger (gateTools, on perception's Payload.AtCourt). They can speak, pass
// and leave.

// courtRoomOffTools are the tools withheld at court. TestEveryToolIsKeptOrWithheldAtCourt
// (cmd/engine) names the ones that are kept, so a new tool needs a decision.
var courtRoomOffTools = map[string]struct{}{
	// Buying and selling; a night's lodging is bought and handed over with these too.
	"pay_with_item": {},
	"offer_trade":   {},
	"sell":          {},
	"accept_pay":    {},
	"decline_pay":   {},
	"counter_pay":   {},
	"withdraw_pay":  {},
	"deliver_order": {},
	// Gifts.
	"give":         {},
	"accept_gift":  {},
	"decline_gift": {},
	// Work for pay.
	"solicit_work": {},
	"offer_work":   {},
	"accept_work":  {},
	"decline_work": {},
	// Sending a messenger for somebody takes the sender out to the summoning place.
	"summon": {},
}

// WithheldAtCourt reports whether a tool is off while the court sits.
func WithheldAtCourt(tool string) bool {
	_, off := courtRoomOffTools[tool]
	return off
}
