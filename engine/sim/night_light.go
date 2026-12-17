package sim

import "time"

// night_light.go — LLM-1349. Whether a workplace is lit at night follows who is
// in it.
//
// A building's lit windows are an asset state tagged night-active, its plain
// picture one tagged day-active. The day/night switch (world_phase.go) used to
// light every such building at dusk, so the Mill and Lewis's Workshop burned
// all night with nobody there. A workplace's night picture now follows the
// people in it:
//
//	lit = night AND anybody awake is inside
//
// Anybody, not only the keeper: a full Tavern stays lit while John is out
// fetching provisions.
//
// Homes are not covered: they stay with the plain day/night switch.
//
// This is derived state, like the occupied/unoccupied pair in occupancy.go, and
// it is recomputed at the same moments, through refreshStructureOccupancyState:
// somebody enters or leaves, or a villager falls asleep or wakes. Also at a phase
// change (refreshPhaseDerivedStates), at load (settleNightLightsOnLoad), and with
// every player presence sweep (refreshNightLights), which is how a player
// logging off or on, going to bed or waking is seen. One who logs off counts
// until their presence goes stale (PCPresenceStaleAfter) and the next sweep.

// nightLightStates returns the day and night pictures of a building whose light
// follows the people in it. ok is false for everything else, which then keeps
// whatever mechanism it had.
//
// Scope: a business that is not a market stall (a stall has the open/closed
// pair of occupancy.go), or the Meeting House, which carries no business tag
// because its door stays open to all. An asset without both pictures has
// nothing to switch between, and one the lamplighter lights by hand is his.
func nightLightStates(obj *VillageObject, asset *Asset) (day, night string, ok bool) {
	workplace := (obj.HasTag(TagBusiness) && !obj.HasTag(TagMarketStall)) || obj.HasTag(TagMeetingHouse)
	if !workplace {
		return "", "", false
	}
	dayState := asset.StateForTag(TagDayActive)
	nightState := asset.StateForTag(TagNightActive)
	if dayState == nil || nightState == nil || nightState.HasTag(TagLamplighterTarget) {
		return "", "", false
	}
	return dayState.State, nightState.State, true
}

// nightLightTarget returns the picture such a building should show at now. ok is
// false for a building whose light does not follow the people in it.
//
// MUST be called on the world goroutine, or at load before it starts.
func nightLightTarget(w *World, obj *VillageObject, asset *Asset, now time.Time) (target string, ok bool) {
	day, night, ok := nightLightStates(obj, asset)
	if !ok {
		return "", false
	}
	if w.Phase == PhaseNight && anybodyAwakeInside(w, StructureID(obj.ID), now) {
		return night, true
	}
	return day, true
}

// anybodyAwakeInside reports whether somebody awake is inside structureID:
// keeper, guest, hired hand or player. Somebody on a break counts. A player who
// has logged off stays in the world where they stood, and does not count.
func anybodyAwakeInside(w *World, structureID StructureID, now time.Time) bool {
	for id := range w.actorsByStructure[structureID] {
		a := w.Actors[id]
		if a == nil || a.State == StateSleeping {
			continue
		}
		if a.Kind == KindPC && PCPresenceStale(a.LastPCSeenAt, now, PCPresenceStaleAfter(w)) {
			continue
		}
		return true
	}
	return false
}

// applyNightLight recomputes one building's picture at now and shows it if it
// changed. It returns false, having done nothing, for a building whose light
// does not follow the people in it.
//
// MUST be called from inside a Command.Fn.
func applyNightLight(w *World, obj *VillageObject, asset *Asset, now time.Time) bool {
	target, ok := nightLightTarget(w, obj, asset, now)
	if !ok {
		return false
	}
	if obj.CurrentState != target {
		setVillageObjectStateInline(w, obj, target)
	}
	return true
}

// refreshNightLights recomputes every building whose light follows the people in
// it, at now.
//
// MUST be called from inside a Command.Fn.
func refreshNightLights(w *World, now time.Time) {
	for _, obj := range w.VillageObjects {
		if asset, ok := w.Assets[obj.AssetID]; ok {
			applyNightLight(w, obj, asset, now)
		}
	}
}

// settleNightLightsOnLoad puts every such building in the right picture before
// the first snapshot publishes: the checkpoint keeps the last picture, which
// may be out of date. It writes the state directly, with no event: no client is
// connected yet, so no player counts until the first presence sweep.
func (w *World) settleNightLightsOnLoad() {
	now := time.Now().UTC()
	for _, obj := range w.VillageObjects {
		asset, ok := w.Assets[obj.AssetID]
		if !ok {
			continue
		}
		if target, ok := nightLightTarget(w, obj, asset, now); ok {
			obj.CurrentState = target
		}
	}
}
