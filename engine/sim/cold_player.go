package sim

import (
	"log"
	"time"
)

// cold_player.go — LLM-1503. What the cold does to a player, on top of the
// sweep that moves it (AdjustCold): it wears them out, and the game tells them.
//
// A villager reads the cold in their prompt and works slower for it. A player
// has no gauge for it (Jeff, 2026-12-24): they get a popup, and the weariness
// they already watch climbs faster. Players only, as more weariness in the
// villagers would move their sleep and the economy.

// Default WorldSettings knobs, ×100 weariness per minute, on top of the one an
// hour that being awake costs. 5 is three an hour while chilled, 10 is six an
// hour while red-cold: a storm by day costs about one, two hours out on a frost
// night about eight. 0 turns the tier's share off.
const (
	DefaultColdWearyChilledPerMinuteX100 = 5
	DefaultColdWearyRedPerMinuteX100     = 10
)

// coldToldResetMargin is how far below the chilled line the cold must fall
// before the player can be told again, so a cold that hovers at the line does
// not repeat the popup. The same idea as NeedsHysteresisMargin.
const coldToldResetMargin = 2

// clientTriggerNotice is the client-trigger kind for a line the player reads as
// a popup. Its detail is {"text": …}.
const clientTriggerNotice = "notice"

// coldTier is the tier of the actor's cold, with the same lines as the prompt.
func coldTier(w *World, a *Actor) NeedTier {
	need, ok := FindNeed(ColdNeedKey)
	if !ok {
		return NeedSilent
	}
	return need.Tier(a.Needs[ColdNeedKey], w.Settings.NeedThresholds.Get(ColdNeedKey))
}

// forgetColdTold lets a player be told anew once they have been warm. It runs for
// every player, also one who warms up asleep or away.
func forgetColdTold(a *Actor) {
	if a.Needs[ColdNeedKey] <= needSilentFloor-coldToldResetMargin {
		a.ColdToldTier = NeedSilent
	}
}

// coldTellsOnPlayer applies elapsedMinutes of being cold to a player who is
// there and awake, and returns the line to tell them, or "" for none. rate is
// the sweep's, after which it runs: a player is told only while the cold grows,
// as one who is already warming up needs no advice.
func coldTellsOnPlayer(w *World, a *Actor, rate, elapsedMinutes int) string {
	tier := coldTier(w, a)
	if tier == NeedSilent {
		return ""
	}

	perMinute := w.Settings.ColdWearyChilledPerMinuteX100
	if tier >= NeedRed {
		perMinute = w.Settings.ColdWearyRedPerMinuteX100
	}
	// The remainder is kept when the cold passes, so that short chills add up. At
	// either cap the whole need is filled (the smallest rate, 1, takes NeedMax*100
	// minutes), so more would change nothing, and the sum cannot overflow whatever
	// the live setting says.
	const fills = NeedMax * 100
	a.ColdWearyCarryX100 += min(max(0, perMinute), fills) * min(elapsedMinutes, fills)
	if units := a.ColdWearyCarryX100 / 100; units > 0 {
		a.ColdWearyCarryX100 -= units * 100
		a.Needs["tiredness"] = ClampNeed(a.Needs["tiredness"] + units)
	}

	// Told once as they become chilled and once as they become very cold.
	told := min(tier, NeedRed)
	if rate <= 0 || told <= a.ColdToldTier {
		return ""
	}
	a.ColdToldTier = told
	return coldNoticeText(told, a.InsideStructureID != "")
}

// coldNoticeText is the popup. Each names what helps where they stand: under a
// roof the cold grows only in a storm, and there only a fire is better.
func coldNoticeText(tier NeedTier, indoors bool) string {
	switch {
	case tier >= NeedRed && indoors:
		return "You are chilled to the bone, and it is wearing you out. You need a lit fire."
	case tier >= NeedRed:
		return "You are chilled to the bone, and it is wearing you out. Get under a roof, or better, by a lit fire."
	case indoors:
		return "The cold is creeping in. You need a lit fire."
	default:
		return "You are getting cold. Any roof will help, and a lit fire is better."
	}
}

// tellPlayerCold sends the popup to the player's client. A player with no live
// socket misses it, which is harmless.
func tellPlayerCold(w *World, a *Actor, text string, now time.Time) {
	if err := w.emitClientTrigger(a, clientTriggerNotice, map[string]any{"text": text}, now); err != nil {
		log.Printf("sim/cold: could not tell %s they are cold: %v", a.ID, err)
	}
}
