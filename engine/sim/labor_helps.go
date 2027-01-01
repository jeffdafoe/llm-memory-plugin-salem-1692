package sim

// labor_helps.go — whose goods a hired hand helps to make (LLM-1709).
//
// A hand helps the one who hired him. But two people can share a workplace, and one of
// them may make nothing: at the sawmill Jotham Garrick saws, and his son Enos only fells
// the logs. A hand whom Enos takes on stands at the same saw, so he helps Jotham. A hand
// of somebody who makes goods himself helps nobody else, whoever works beside them.

// MakesGoods reports whether a restock policy has a good that its holder can make: a
// produce entry with a working recipe.
func MakesGoods(policy *RestockPolicy, recipes map[ItemKind]*ItemRecipe) bool {
	if policy == nil {
		return false
	}
	for _, e := range policy.ProduceEntries() {
		if r := recipes[e.Item]; r != nil && r.RateQty > 0 && r.RatePerHours > 0 {
			return true
		}
	}
	return false
}

// HandsGoToMakerAt reports whether the hands of an employer with this workplace and
// policy help whoever makes the goods at place: he works there and makes nothing himself.
func HandsGoToMakerAt(place, employerPost StructureID, employerPolicy *RestockPolicy, recipes map[ItemKind]*ItemRecipe) bool {
	return place != "" && employerPost == place && !MakesGoods(employerPolicy, recipes)
}

// HandHelpsMaker is the snapshot's answer to whether a hand hired by employerID helps
// makerID with his goods. laboringHelperCount asks the same of the live world.
func HandHelpsMaker(snap *Snapshot, employerID, makerID ActorID) bool {
	if employerID == makerID {
		return true
	}
	employer, maker := snap.Actors[employerID], snap.Actors[makerID]
	return employer != nil && maker != nil &&
		HandsGoToMakerAt(maker.WorkStructureID, employer.WorkStructureID, employer.RestockPolicy, snap.Recipes)
}
