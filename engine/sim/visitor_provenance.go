package sim

import "math"

// recordVisitorProvenance keeps VisitorState.ReceivedFrom (LLM-875) for one
// goods move of qty units of kind from `from` to `to`. Call it when the goods have
// moved, out of the one pack and into the other: transferUnits does. Where the two
// halves of a move are apart, each half is recorded at its own time, with
// recordVisitorGave and recordVisitorGot: the pay_items leg of commitPayTransfer.
// The consume-now settlements, which split one departure between an eater and the
// buyer's pack, use recordConsumeNowProvenance.
//
// A wage in goods is not recorded. A worker is never a traveler, so a wage adds nothing
// to a trader's pack. What a trader pays out as a wage lowers his rows only when the
// next goods of the kind arrive, by the clamp below.
//
// A resident→visitor move credits the visitor's row for that resident; a
// visitor→resident move debits the same row (floor 0, delete-on-zero), so a
// stack he took and handed back is no longer counted as the resident's. A
// visitor→visitor move credits nothing: the provenance the cue speaks is "off
// your own shelf", which only a resident has.
//
// Goods are fungible, so the rows are also kept at or under what the visitor
// actually holds of the kind (clampVisitorProvenance) — after anything leaves
// his pack, and again just before new stock of the kind lands. Without the
// second clamp, wheat Josiah handed him and he has since parted with (sold to
// Hannah, eaten) would leave Josiah's row standing, and the next wheat to reach
// the pack from anyone would read back to Josiah as "the same five he had off
// you" (code_review).
func recordVisitorProvenance(from, to *Actor, kind ItemKind, qty int) {
	recordVisitorGave(from, to, kind, qty)
	recordVisitorGot(from, to, kind, qty)
}

// recordVisitorGave is the half of recordVisitorProvenance for a visitor who gives.
// Call it when the units have left his pack, and before anything else of the kind
// comes in: the clamp reads what he has left.
func recordVisitorGave(from, to *Actor, kind ItemKind, qty int) {
	if from == nil || to == nil || qty <= 0 || from.ID == to.ID || from.VisitorState == nil {
		return
	}
	if to.VisitorState == nil {
		debitVisitorProvenance(from.VisitorState, to.ID, kind, qty)
	}
	clampVisitorProvenance(from.VisitorState, kind, from.Goods.Count(kind))
}

// recordVisitorGot is the half for a visitor who receives. Call it when the units are
// in his pack: what he held before is the count now less qty, so a call before that
// cuts what he had off others (LLM-1687).
func recordVisitorGot(from, to *Actor, kind ItemKind, qty int) {
	if from == nil || to == nil || qty <= 0 || from.ID == to.ID || to.VisitorState == nil {
		return
	}
	clampVisitorProvenance(to.VisitorState, kind, to.Goods.Count(kind)-qty)
	if from.VisitorState == nil {
		creditVisitorProvenance(to.VisitorState, from.ID, kind, qty)
	}
}

// recordConsumeNowProvenance is recordVisitorProvenance for one consumer's split
// of a consume-now settlement: eat units went into consumer, kept units into
// buyer's pack. Call it once per split, after the seller's inventory reflects
// the split's whole departure and buyer's reflects the kept units.
//
// A visitor seller has both parts debited before his rows are clamped once.
// Two recordVisitorProvenance calls would clamp after the first part against an
// inventory the second part had already left, then debit the second part again
// (code_review, round 2). Eaten units never enter a pack, so on the buying side
// only the kept units can be credited.
func recordConsumeNowProvenance(seller, buyer, consumer *Actor, kind ItemKind, eat, kept int) {
	if seller == nil || buyer == nil {
		return
	}
	if seller.VisitorState == nil {
		recordVisitorProvenance(seller, buyer, kind, kept)
		return
	}
	if eat > 0 && consumer != nil && consumer.VisitorState == nil {
		debitVisitorProvenance(seller.VisitorState, consumer.ID, kind, eat)
	}
	if kept > 0 && buyer.VisitorState == nil {
		debitVisitorProvenance(seller.VisitorState, buyer.ID, kind, kept)
	}
	clampVisitorProvenance(seller.VisitorState, kind, seller.Goods.Count(kind))
	if kept > 0 && buyer.VisitorState != nil {
		clampVisitorProvenance(buyer.VisitorState, kind, buyer.Goods.Count(kind)-kept)
	}
}

func creditVisitorProvenance(vs *VisitorState, resident ActorID, kind ItemKind, qty int) {
	if vs.ReceivedFrom == nil {
		vs.ReceivedFrom = make(map[ActorID]map[ItemKind]int)
	}
	row := vs.ReceivedFrom[resident]
	if row == nil {
		row = make(map[ItemKind]int)
		vs.ReceivedFrom[resident] = row
	}
	// Saturate rather than wrap, the same posture as TradeErrand.Delivered.
	if row[kind] > math.MaxInt-qty {
		row[kind] = math.MaxInt
	} else {
		row[kind] += qty
	}
}

func debitVisitorProvenance(vs *VisitorState, resident ActorID, kind ItemKind, qty int) {
	row := vs.ReceivedFrom[resident]
	if row == nil {
		return
	}
	setVisitorProvenance(vs, resident, row, kind, row[kind]-qty)
}

// clampVisitorProvenance caps every resident's count of kind at held.
func clampVisitorProvenance(vs *VisitorState, kind ItemKind, held int) {
	for resident, row := range vs.ReceivedFrom {
		if n, ok := row[kind]; ok && n > held {
			setVisitorProvenance(vs, resident, row, kind, held)
		}
	}
}

// setVisitorProvenance writes one count, deleting it at or below zero and the
// resident's row when it empties.
func setVisitorProvenance(vs *VisitorState, resident ActorID, row map[ItemKind]int, kind ItemKind, n int) {
	if n > 0 {
		row[kind] = n
		return
	}
	delete(row, kind)
	if len(row) == 0 {
		delete(vs.ReceivedFrom, resident)
	}
}
