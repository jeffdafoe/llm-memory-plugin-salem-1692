package sim

// keeper_light.go — LLM-1349. Who is in decides whether a workplace is lit at
// night.
//
// A building's lit windows are an asset state tagged night-active, its plain
// picture one tagged day-active. The day/night switch (world_phase.go) used to
// light every such building at dusk, so the Mill and Lewis's Workshop burned
// all night with their keepers asleep at home. For a place somebody keeps, the
// night picture now follows the keeper:
//
//	lit = night AND a worker of the place is inside it and awake
//
// Homes are not kept places: they stay with the plain day/night switch.
//
// This is derived state, like the occupied/unoccupied pair in occupancy.go, and
// it is recomputed at the same moments, through refreshStructureOccupancyState:
// somebody enters or leaves, falls asleep or wakes, starts or ends a break. The
// two other moments are a phase change (refreshPhaseDerivedStates) and load
// (settleKeeperLightsOnLoad).

// keeperLightStates returns the day and night pictures of a building whose
// light follows its keeper. ok is false for everything else, which then keeps
// whatever mechanism it had.
//
// Scope: a business that is not a market stall (a stall has the open/closed
// pair of occupancy.go), or the Meeting House, which carries no business tag
// because its door stays open to all. An asset without both pictures has
// nothing to switch between, and one the lamplighter lights by hand is his.
func keeperLightStates(obj *VillageObject, asset *Asset) (day, night string, ok bool) {
	kept := (obj.HasTag(TagBusiness) && !obj.HasTag(TagMarketStall)) || obj.HasTag(TagMeetingHouse)
	if !kept {
		return "", "", false
	}
	dayState := asset.StateForTag(TagDayActive)
	nightState := asset.StateForTag(TagNightActive)
	if dayState == nil || nightState == nil || nightState.HasTag(TagLamplighterTarget) {
		return "", "", false
	}
	return dayState.State, nightState.State, true
}

// keeperLightTarget returns the picture a keeper-lit building should show now.
// ok is false for a building whose light does not follow a keeper.
//
// MUST be called on the world goroutine, or at load before it starts.
func keeperLightTarget(w *World, obj *VillageObject, asset *Asset) (target string, ok bool) {
	day, night, ok := keeperLightStates(obj, asset)
	if !ok {
		return "", false
	}
	if w.Phase == PhaseNight && keeperAwakeInside(w, StructureID(obj.ID)) {
		return night, true
	}
	return day, true
}

// keeperAwakeInside reports whether a worker of structureID is inside it and
// awake. A keeper on a break counts: the place is open, just quiet.
//
// Narrower than keeperPresentAt (the door lock's test) on purpose. That one
// also counts a keeper standing at the loiter pin outside, and nothing runs
// when somebody walks off a pin, so a light lit by it could be left burning.
// Every change to this answer passes a hook that recomputes the light.
func keeperAwakeInside(w *World, structureID StructureID) bool {
	for id := range w.actorsByStructure[structureID] {
		a := w.Actors[id]
		if a != nil && a.WorkStructureID == structureID && a.State != StateSleeping {
			return true
		}
	}
	return false
}

// settleKeeperLightsOnLoad puts every keeper-lit building in the right picture
// before the first snapshot publishes. The checkpoint keeps the last picture,
// which may be from before this rule, or from a keeper a migration has moved.
// It writes the state directly, with no event: no client is connected yet.
func (w *World) settleKeeperLightsOnLoad() {
	for _, obj := range w.VillageObjects {
		asset, ok := w.Assets[obj.AssetID]
		if !ok {
			continue
		}
		if target, ok := keeperLightTarget(w, obj, asset); ok {
			obj.CurrentState = target
		}
	}
}
