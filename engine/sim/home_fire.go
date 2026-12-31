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
// Nobody lights it. While home_wood_enabled is on it burns the wood of the house
// (LLM-1581, home_wood.go), and without wood it is out; the client hears of that by
// HomeFireChanged. A structure tagged as a hearth (hearth.go) is not under this rule,
// also when it is somebody's home: the Tavern and the Inn are the keepers' homes, and a
// fire there is fed with firewood or it is out.

// HouseholdMember is what the home-fire rule needs to know of one actor. The live
// world and a perception snapshot hold different actor types, so each hands its
// actors over in this shape and both run the same rule.
type HouseholdMember struct {
	Villager bool        // anybody but a player, the people who are only scenery included
	Home     StructureID // "" for none
	Inside   StructureID // "" outdoors

	// The rest is for the wood of a house (home_wood.go).
	Thinks    bool // has turns of their own: a villager who is not only scenery. The others never sleep.
	Asleep    bool
	WorksOut  bool // has a workplace that is not the home
	Coins     int
	SellsWood bool // deals in firewood: makes it, gathers it or sells on
}

// House is what one look over the village says of a building as somebody's home.
type House struct {
	Home      bool // some villager's home, and no hearth
	Occupied  bool // a villager is in it, any villager and not only one who lives there
	Asleep    bool // of the villagers in it, those who can sleep all do, and there is one
	Thinks    bool // somebody who lives there has turns of their own
	EmptyDays bool // everybody who lives there has a workplace elsewhere, so nobody is in by day
	Coins     int  // in all the purses of those who live there
	SellsWood bool // somebody who lives there deals in firewood
}

// HouseOf looks over the village for one building. A player neither makes a home of a
// place (their tent stays a bare roof) nor keeps its fire.
func HouseOf(objects map[VillageObjectID]*VillageObject, structureID StructureID, folk iter.Seq[HouseholdMember]) House {
	var h House
	if structureID == "" || IsHearth(objects[VillageObjectID(structureID)]) {
		return h
	}
	sleepers, awake := 0, 0
	for m := range folk {
		if !m.Villager {
			continue
		}
		if m.Home == structureID {
			h.EmptyDays = m.WorksOut && (h.EmptyDays || !h.Home)
			h.Home = true
			h.Thinks = h.Thinks || m.Thinks
			h.SellsWood = h.SellsWood || m.SellsWood
			h.Coins += m.Coins
		}
		if m.Inside == structureID {
			h.Occupied = true
			switch {
			case m.Asleep:
				sleepers++
			case m.Thinks:
				awake++
			}
		}
	}
	h.Asleep = sleepers > 0 && awake == 0
	return h
}

// HomeFireBurns reports whether structureID is a villager's home with a villager in it
// now, and a fire that has what it needs (HomeWoodRules.fireOut).
func HomeFireBurns(objects map[VillageObjectID]*VillageObject, structureID StructureID, rules HomeWoodRules, folk iter.Seq[HouseholdMember]) bool {
	h := HouseOf(objects, structureID, folk)
	return h.Home && h.Occupied && !rules.fireOut(objects[VillageObjectID(structureID)], h)
}

// HomeFireOut reports whether structureID is a villager's home whose fire is out for want
// of wood, or to save it. Who is in there has a bare roof, and on a frost night the cold
// comes in (coldRatePerMinuteX100). Shared with perception.
func HomeFireOut(objects map[VillageObjectID]*VillageObject, structureID StructureID, rules HomeWoodRules, folk iter.Seq[HouseholdMember]) bool {
	if rules.Percent <= 0 {
		return false // no fire asks for wood now, so none is out
	}
	h := HouseOf(objects, structureID, folk)
	return h.Home && rules.fireOut(objects[VillageObjectID(structureID)], h)
}

// FireWarms reports whether a fire warms whoever stands inside structureID: a fed
// hearth still burning at now, or a home's fire. The one test of "warm", asked by
// the cold sweep (actorIsWarm) and by the cold line in the prompt.
func FireWarms(objects map[VillageObjectID]*VillageObject, structureID StructureID, now time.Time, rules HomeWoodRules, folk iter.Seq[HouseholdMember]) bool {
	return HearthLit(StructureHearth(objects, structureID), now) || HomeFireBurns(objects, structureID, rules, folk)
}

// household walks the live actors for HouseOf. (iter.Seq is Go's push
// iterator: the caller's loop body runs as yield, and false stops the walk.)
func (w *World) household() iter.Seq[HouseholdMember] {
	return func(yield func(HouseholdMember) bool) {
		now := time.Now().UTC()
		for _, a := range w.Actors {
			if a == nil {
				continue
			}
			thinks := isAgentNPC(a)
			if !yield(HouseholdMember{
				Villager: a.Kind != KindPC, Home: a.HomeStructureID, Inside: a.InsideStructureID,
				Thinks: thinks, Asleep: thinks && actorAsleepAt(a, now), Coins: a.Coins,
				WorksOut:  a.WorkStructureID != "" && a.WorkStructureID != a.HomeStructureID,
				SellsWood: DealsInFirewood(w.VillageObjects, a.RestockPolicy, a.WorkStructureID),
			}) {
				return
			}
		}
	}
}

// Household is household over a snapshot, for perception.
func (s *Snapshot) Household() iter.Seq[HouseholdMember] {
	return func(yield func(HouseholdMember) bool) {
		for _, a := range s.Actors {
			if a == nil {
				continue
			}
			thinks := a.Kind == KindNPCStateful || a.Kind == KindNPCShared
			if !yield(HouseholdMember{
				Villager: a.Kind != KindPC, Home: a.HomeStructureID, Inside: a.InsideStructureID,
				Thinks: thinks, Asleep: thinks && a.State == StateSleeping, Coins: a.Coins,
				WorksOut:  a.WorkStructureID != "" && a.WorkStructureID != a.HomeStructureID,
				SellsWood: DealsInFirewood(s.VillageObjects, a.RestockPolicy, a.WorkStructureID),
			}) {
				return
			}
		}
	}
}

// DealsInFirewood reports whether somebody makes firewood, gathers it to sell, or sells it
// on as the village's distributor. Buying it for one's own fire or furnace is no dealing.
func DealsInFirewood(objects map[VillageObjectID]*VillageObject, policy *RestockPolicy, worksAt StructureID) bool {
	return policy.ProducesOrForages(FirewoodItemKind) || policy.Manages(FirewoodItemKind) && ActorIsDistributor(objects, worksAt)
}
