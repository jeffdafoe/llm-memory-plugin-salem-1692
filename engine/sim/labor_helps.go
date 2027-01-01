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

// IsMaker reports whether a hand of a's has goods of a's own to help with: he can make
// some, or has a batch in the works, also of a good that is off his list by now.
func (s *Snapshot) IsMaker(a *ActorSnapshot) bool {
	return a != nil && (a.ProductionItem != "" || MakesGoods(a.RestockPolicy, s.Recipes))
}

// isMaker is IsMaker for the live world.
func (w *World) isMaker(a *Actor) bool {
	return a != nil && (a.ProductionActivity != nil || MakesGoods(a.RestockPolicy, w.Recipes))
}

// HandHelpsMaker reports whether a hand hired by employerID helps makerID with his goods:
// the maker hired him himself, or somebody who works at the maker's workplace and is no
// maker did.
func (s *Snapshot) HandHelpsMaker(employerID, makerID ActorID) bool {
	if employerID == makerID {
		return true
	}
	employer, maker := s.Actors[employerID], s.Actors[makerID]
	return employer != nil && maker != nil && maker.WorkStructureID != "" &&
		employer.WorkStructureID == maker.WorkStructureID && !s.IsMaker(employer)
}

// handHelpsMakerAt is HandHelpsMaker for the live world, with the maker's workplace given.
func (w *World) handHelpsMakerAt(employerID, makerID ActorID, place StructureID) bool {
	if employerID == makerID {
		return true
	}
	employer := w.Actors[employerID]
	return employer != nil && place != "" && employer.WorkStructureID == place && !w.isMaker(employer)
}
