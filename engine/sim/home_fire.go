package sim

import (
	"iter"
	"time"
)

// home_fire.go — LLM-1366. The fire in a villager's home. The client draws it in
// the room, and its smoke from the chimney, while a villager is in (LLM-1277,
// villager_home in client/scripts/world.gd). This is the same rule on the engine
// side, so that the fire on the screen also warms.
//
// It keeps no state: nobody lights it and it burns no wood. A structure tagged as
// a hearth (hearth.go) is not under this rule, also when it is somebody's home:
// the Tavern and the Inn are the keepers' homes, and a fire there is fed with
// firewood or it is out.

// HouseholdMember is what the home-fire rule needs to know of one actor. The live
// world and a perception snapshot hold different actor types, so each hands its
// actors over in this shape and both run the same rule.
type HouseholdMember struct {
	Villager bool        // anybody but a player, the people who are only scenery included
	Home     StructureID // "" for none
	Inside   StructureID // "" outdoors
}

// HomeFireBurns reports whether structureID is a villager's home with a villager
// in it now, any villager and not only one who lives there. A player neither
// makes a home of a place (their tent stays a bare roof) nor keeps its fire.
func HomeFireBurns(objects map[VillageObjectID]*VillageObject, structureID StructureID, folk iter.Seq[HouseholdMember]) bool {
	if structureID == "" || IsHearth(objects[VillageObjectID(structureID)]) {
		return false
	}
	home, villagerIn := false, false
	for m := range folk {
		if !m.Villager {
			continue
		}
		home = home || m.Home == structureID
		villagerIn = villagerIn || m.Inside == structureID
		if home && villagerIn {
			return true
		}
	}
	return false
}

// FireWarms reports whether a fire warms whoever stands inside structureID: a fed
// hearth still burning at now, or a home's fire. The one test of "warm", asked by
// the cold sweep (actorIsWarm) and by the cold line in the prompt.
func FireWarms(objects map[VillageObjectID]*VillageObject, structureID StructureID, now time.Time, folk iter.Seq[HouseholdMember]) bool {
	return HearthLit(StructureHearth(objects, structureID), now) || HomeFireBurns(objects, structureID, folk)
}

// household walks the live actors for HomeFireBurns. (iter.Seq is Go's push
// iterator: the caller's loop body runs as yield, and false stops the walk.)
func (w *World) household() iter.Seq[HouseholdMember] {
	return func(yield func(HouseholdMember) bool) {
		for _, a := range w.Actors {
			if a != nil && !yield(HouseholdMember{Villager: a.Kind != KindPC, Home: a.HomeStructureID, Inside: a.InsideStructureID}) {
				return
			}
		}
	}
}

// Household is household over a snapshot, for perception.
func (s *Snapshot) Household() iter.Seq[HouseholdMember] {
	return func(yield func(HouseholdMember) bool) {
		for _, a := range s.Actors {
			if a != nil && !yield(HouseholdMember{Villager: a.Kind != KindPC, Home: a.HomeStructureID, Inside: a.InsideStructureID}) {
				return
			}
		}
	}
}
