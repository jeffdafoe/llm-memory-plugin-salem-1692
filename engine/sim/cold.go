package sim

import (
	"context"
	"log"
	"time"
)

// cold.go — LLM-412. The cold need's driver: a per-minute exposure sweep that
// moves each actor's cold up or down by WHERE they are and WHAT the sky is
// doing. Cold is the registry's first externally-driven need (needs.go): the
// hourly IncrementNeedsTick never touches it, and no item satisfies it — it is
// relieved by a STATE (indoors, by a lit hearth), never by consuming.
//
// The exposure model, per minute:
//
//   - warm (inside with a fire burning)              → recover fast. The fire is
//     a fed hearth's, or a villager's home with a villager in it (home_fire.go)
//   - storm, outdoors                                → accrue at full rate
//   - storm, outdoors, carrying a warm garment       → accrue slowly (a coat
//     or cloak is your roof — LLM-410; a PAID upgrade to keep working outside,
//     never a replacement for the free relief a roof already gives)
//   - storm, indoors with no live fire               → accrue slowly (a roof
//     is real relief — the free path — but not warmth)
//   - clear winter night, outdoors                   → accrue slowly (frost,
//     LLM-1361). ANY roof is full relief, lit fire or not. A sound warm garment
//     stops the frost, a threadbare one halves it.
//   - the same night in a home whose fire is out     → accrue more slowly
//     still, and never to red (LLM-1581, coldHomeRate)
//   - clear sky otherwise, not warm                  → recover slowly (the
//     chill fades once the weather passes; faster by a fire)
//
// A player who is away (PCPresenceStale) does not accrue, but does recover
// (LLM-1364). One who is there also grows weary with it (cold_player.go).
//
// Night presses harder in a storm: storm accrual (only) is scaled by
// ColdNightMultiplierX100 during PhaseNight. Frost comes only at night, so its
// rate is already the final one. A storm and the frost never add up: a storm is
// not a clear sky, so the storm rate stands alone. All rates are ×100 per-minute settings knobs so they can
// be tuned live without floats. Fractional accrual is carried per actor in a
// TRANSIENT ×100 remainder (Actor.ColdCarryX100) — restart-loss of a fraction
// of a unit is harmless, the tiredness-recovery-cursor posture.
//
// The same sweep is the hearth keeper's storm wake: while a storm runs, an
// owner whose hearth is out/low is warranted to stoke it (HearthLowWarrantReason)
// — level-triggered and WarrantedSince-bounded like the need-threshold
// producer. This wake is load-bearing: indoor cold accrual is deliberately too
// slow to redline anyone inside a default 15-minute storm, so without it no
// fire would ever be lit in time to matter.

// ColdNeedKey is the registry key of the cold need (needs.go).
const ColdNeedKey NeedKey = "cold"

// CapabilityWarms tags an item_kind whose bearer is sheltered from the storm's
// cold while OUTDOORS — a coat or cloak (LLM-410). Data-driven on
// item_kind.capabilities, never a hardcoded kind set, so the clothing family
// stays operator-tunable via the item/set route. Holding at least one such
// garment caps outdoor storm accrual at ColdWarmGarmentPerMinuteX100 (see
// coldRatePerMinuteX100). Slice-2 models CARRYING one as relief — wear (a worn
// vs. packed distinction) is LLM-422.
const CapabilityWarms = "warms"

// Default WorldSettings knobs for cold exposure (LLM-412), ×100 per minute.
// At these rates: an actor caught outdoors in a storm goes red (16) in ~16
// minutes — one default storm — and peaks in ~24; the same storm reaches ~4
// through a roof (silent — shelter genuinely shelters, an hour-long storm is
// what chills an unheated room); a lit hearth clears a red chill in ~8
// minutes; and a passed storm's chill fades on its own inside the hour. Night
// multiplies accrual half again, so the night half of a storm redlines in ~11.
//
// A warm garment (LLM-410) caps outdoor storm accrual at the under-a-roof rate,
// so a coated worker outdoors chills like an unheated room — ~64 minutes to red,
// i.e. well past any default storm: the coat lets the work go on outside.
const (
	DefaultColdStormOutdoorsPerMinuteX100 = 100
	DefaultColdStormIndoorsPerMinuteX100  = 25
	// DefaultColdWarmGarmentPerMinuteX100 caps outdoor storm accrual for an actor
	// carrying a CapabilityWarms garment. Equal to the indoor (under-a-roof) rate —
	// "the coat is your roof": real outdoor relief, but a lit hearth still beats it
	// and going indoors/home is still free, so cold never loses a free relief path.
	DefaultColdWarmGarmentPerMinuteX100 = 25
	// DefaultColdThreadbareGarmentPerMinuteX100 caps outdoor storm accrual for an
	// actor whose best warms garment has worn THREADBARE (LLM-422). Between the
	// sound-garment rate (25) and the full unprotected outdoor rate (100): a worn
	// coat still turns some of the wind, but not like a fresh one — so replacing
	// it has real cold stakes, and the failing coat gets the bearer red (16) in
	// ~27 minutes outdoors rather than ~64. Min-only and pre-night like the
	// sound-garment cap.
	DefaultColdThreadbareGarmentPerMinuteX100 = 60
	DefaultColdNightMultiplierX100            = 150
	DefaultColdWarmRecoveryPerMinuteX100      = 200
	DefaultColdClearRecoveryPerMinuteX100     = 50
	// DefaultColdFrostPerMinuteX100 is what a clear winter night adds
	// outdoors (LLM-1361): chilled (10) after ~50 minutes, red (16) after ~80, so a
	// walk home costs little and an evening spent outside costs something.
	DefaultColdFrostPerMinuteX100 = 20

	// DefaultColdProduceSapPct scales a red-or-worse-cold producer's
	// production rate (produceRateScalePct) — miserable and productivity-
	// sapping, never lethal. 50 = half speed.
	DefaultColdProduceSapPct = 50
)

// actorIsWarm reports whether the actor stands inside a structure with a fire
// burning, a fed hearth or a home's own (FireWarms) — the superior relief
// posture. The free relief (a roof alone) is the storm-indoors branch of the
// rate, not this.
func actorIsWarm(w *World, a *Actor, now time.Time) bool {
	return FireWarms(w.VillageObjects, a.InsideStructureID, now, homeWoodRules(w, now), w.household())
}

// FrostAbroad reports whether there is frost in the village: a clear sky on a
// winter night, with the frost turned on (settingX100 is
// ColdFrostPerMinuteX100; 0 or less is off). It says nothing about who
// feels it: a roof keeps it off entirely. Any sky but a storm counts as clear,
// the same split coldRatePerMinuteX100 makes. Shared with perception, so the
// prompt and the sweep cannot disagree about a frost night.
func FrostAbroad(weather string, phase Phase, month time.Month, settingX100 int) bool {
	return settingX100 > 0 && weather != WeatherStorm &&
		phase == PhaseNight && SeasonOf(month) == SeasonWinter
}

// FrostBiteX100 is what the frost adds per minute to a body outdoors on a frost
// night, ×100, by the warm garment it carries: a sound one stops the frost (0),
// a threadbare one halves it, rounded up so that a small setting still bites.
// The storm's garment rates are no use here: they are caps that sit above the
// frost rate, so under them a coat would do nothing. Shared with perception.
func FrostBiteX100(settingX100 int, garment WarmGarmentTier) int {
	settingX100 = max(0, settingX100)
	switch garment {
	case WarmGarmentSound:
		return 0
	case WarmGarmentThreadbare:
		return (settingX100 + 1) / 2
	default:
		return settingX100
	}
}

// StormRateX100 is what a storm adds per minute, ×100, from the base rate of where
// the body is: the night multiplier presses it at night (0 or less leaves the base
// as it is). Shared with perception, so the prompt and the sweep agree on whether
// the cold grows under a roof.
func StormRateX100(baseX100 int, phase Phase, nightMultiplierX100 int) int {
	if phase == PhaseNight && nightMultiplierX100 > 0 {
		return baseX100 * nightMultiplierX100 / 100
	}
	return baseX100
}

// coldRatePerMinuteX100 returns the actor's current cold delta in ×100 units
// per minute — positive accruing, negative recovering, zero holding. The one
// place the exposure model lives: the sweep applies it, and
// actorActionableRedNeed reads its sign so a red-cold warrant is only stamped
// while cold is actively climbing (an actor already in relief posture is
// recovering on this same schedule — waking them would churn).
func coldRatePerMinuteX100(w *World, a *Actor, now time.Time) int {
	if actorIsWarm(w, a, now) {
		// max(0, …): a recovery rate is returned NEGATED, so a negative setting would
		// flip recovery into accrual (cold rising by a fire). LLM-439 clamps this at
		// load for the pg boot path; this runtime floor is the defense-in-depth twin
		// for any WorldSettings built another way (mem loader, test, a future
		// live-settings path). The accrual/garment branches keep their own g >= 0 guards.
		return -max(0, w.Settings.ColdWarmRecoveryPerMinuteX100)
	}
	if w.Environment.Weather == WeatherStorm {
		rate := w.Settings.ColdStormOutdoorsPerMinuteX100
		if a.InsideStructureID != "" {
			rate = w.Settings.ColdStormIndoorsPerMinuteX100
		}
		// A warm garment (LLM-410) caps storm accrual at the garment rate — "the
		// coat is your roof." OUTDOORS ONLY: indoors a roof already shelters, and the
		// coat is the roof's outdoor substitute (so a non-default indoor rate is never
		// lowered by a coat). A THREADBARE garment (worn into its last fraction,
		// LLM-422) caps at a WORSE rate — it still turns some wind, but the cloth is
		// thin — so replacing a failing coat has real cold stakes. Min-only (g < rate),
		// so a garment never raises accrual and is moot when the environmental rate is
		// already lower. g >= 0 ignores a misconfigured negative — a garment can't turn
		// a storm into active recovery; g == 0 makes a coat full outdoor relief (the
		// outdoors==0 off-switch posture). Both are PRE-night bases like the indoor roof
		// rate: the night multiplier below scales them exactly as it scales a roof, so a
		// coat stays equivalent to (a threadbare coat, worse than) a roof rather than
		// beating one. The free relief (a roof, a hearth, going home) is untouched — a
		// PAID upgrade to keep working outside.
		if a.InsideStructureID == "" {
			switch actorWarmGarmentTier(w, a) {
			case WarmGarmentSound:
				if g := w.Settings.ColdWarmGarmentPerMinuteX100; g >= 0 && g < rate {
					rate = g
				}
			case WarmGarmentThreadbare:
				if g := w.Settings.ColdThreadbareGarmentPerMinuteX100; g >= 0 && g < rate {
					rate = g
				}
			}
		}
		return StormRateX100(rate, w.Phase, w.Settings.ColdNightMultiplierX100)
	}
	if a.InsideStructureID == "" {
		setting := w.Settings.ColdFrostPerMinuteX100
		month, _ := VillageMonthDay(w, now)
		if FrostAbroad(w.Environment.Weather, w.Phase, month, setting) {
			// A body the frost cannot bite falls through to the recovery below rather
			// than holding at 0: a red villager who held would never be woken (a red
			// cold wakes only while it climbs) and would stay red until dawn.
			if bite := FrostBiteX100(setting, actorWarmGarmentTier(w, a)); bite > 0 {
				return bite
			}
		}
	}
	if rate, held := coldHomeRate(w, a, now); held {
		return rate
	}
	// max(0, …): the clear-sky recovery twin of the warm-branch floor above — a
	// negative setting must not flip clear-sky recovery into accrual (LLM-439).
	return -max(0, w.Settings.ColdClearRecoveryPerMinuteX100)
}

// coldHomeRate is what a frost night does to a villager in a home whose fire is out
// (LLM-1581), and false where that rule does not hold. The cold rises slowly and stops one
// short of red, where it neither wakes nor slows anybody; somebody who comes in colder than
// that eases down to it. Any other roof keeps the frost out as ever.
func coldHomeRate(w *World, a *Actor, now time.Time) (rate int, holds bool) {
	setting := w.Settings.ColdHomePerMinuteX100
	month, _ := VillageMonthDay(w, now)
	if setting <= 0 || a.Kind == KindPC || a.InsideStructureID == "" ||
		!FrostAbroad(w.Environment.Weather, w.Phase, month, w.Settings.ColdFrostPerMinuteX100) ||
		!HomeFireOut(w.VillageObjects, a.InsideStructureID, homeWoodRules(w, now), w.household()) {
		return 0, false
	}
	switch most := coldHomeMost(w); {
	case a.Needs[ColdNeedKey] < most:
		return setting, true
	case a.Needs[ColdNeedKey] == most:
		return 0, true
	}
	return 0, false // colder than that: it eases as under any roof
}

// coldHomeMost is the most that the cold of a home without fire comes to: one short of red.
func coldHomeMost(w *World) int { return w.Settings.NeedThresholds.Get(ColdNeedKey) - 1 }

// coldEligible mirrors the needs-tick eligibility filter: agent-backed or
// login-backed actors feel the weather; decoratives are scenery. Same question
// as ActorIsDriven, so it delegates rather than keeping a second copy of the
// test that could drift from it.
func coldEligible(a *Actor) bool {
	return ActorIsDriven(a)
}

// AdjustCold returns a Command that applies elapsedMinutes of cold exposure
// across all eligible actors and, while a storm runs, wakes hearth owners
// whose fire is out or low. Driven once a minute by RunColdTicker; the
// elapsed count is capped there so a stalled ticker resuming can't apply a
// backlog shock (the LLM-393 no-catch-up posture — the sweep just resumes).
func AdjustCold(elapsedMinutes int) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if elapsedMinutes <= 0 {
				return 0, nil
			}
			now := time.Now().UTC()
			storm := w.Environment.Weather == WeatherStorm
			touched := 0
			// Sent after the loop, as an event's subscribers run inside emit.
			told := make(map[*Actor]string)
			for _, a := range w.Actors {
				if !coldEligible(a) {
					continue
				}
				rate := coldRatePerMinuteX100(w, a, now)
				_, homeCold := coldHomeRate(w, a, now)
				// LLM-1364: a player with no live client does not get colder, by the
				// same presence test as the hourly needs (LLM-450). Only the rise is
				// held: a chill may still fade while they are away. With a rate of 0
				// the sweep leaves both the cold and the stored fraction as they are,
				// so on return the cold goes on from where it stopped.
				away := a.Kind == KindPC && PCPresenceStale(a.LastPCSeenAt, now, PCPresenceStaleAfter(w))
				if rate > 0 && away {
					rate = 0
				}
				if rate != 0 {
					if a.Needs == nil {
						a.Needs = make(map[NeedKey]int)
					}
					current := a.Needs[ColdNeedKey]
					// Nothing to recover and nothing accruing → skip the carry
					// math (the common clear-sky case: everyone at 0 stays 0).
					if rate > 0 || current > 0 {
						// Signed carry, applied in whole units. Go's integer
						// division truncates TOWARD ZERO, so the remainder always
						// keeps the carry's sign and |carry| stays < 100 after
						// every apply — a rate flipping sign mid-remainder just
						// works the leftover fraction off in the new direction,
						// never minting a spurious unit at the flip. Pinned by
						// TestAdjustCold_CarrySignFlip (code_review).
						a.ColdCarryX100 += rate * elapsedMinutes
						if units := a.ColdCarryX100 / 100; units != 0 {
							a.ColdCarryX100 -= units * 100
							next := ClampNeed(current + units)
							// The cold of a home without fire stops short of red, whatever its
							// setting and however long the step; what is over is dropped.
							if most := coldHomeMost(w); homeCold && rate > 0 && next > most {
								next, a.ColdCarryX100 = max(current, most), 0
							}
							a.Needs[ColdNeedKey] = next
						}
						touched++
					} else {
						a.ColdCarryX100 = 0
					}
				}

				// Asked again: the step may have brought them down to where that cold holds.
				if _, home := coldHomeRate(w, a, now); home && actorAsleepAt(a, now) && coldTier(w, a) != NeedSilent {
					a.SleptCold = true
				} else if coldTier(w, a) == NeedSilent {
					a.SleptCold = false
				}

				// LLM-1503: the cold wears a player out, and they are told.
				asleep := a.SleepingUntil != nil && a.SleepingUntil.After(now)
				if a.Kind == KindPC {
					forgetColdTold(a)
					if !away && !asleep {
						if text := coldTellsOnPlayer(w, a, rate, elapsedMinutes); text != "" {
							told[a] = text
						}
					}
				}

				// Storm wake for the fire-keeper (owner path; the hired twin is
				// stamped at startLaborWork). Level-triggered while the storm
				// runs and the fire wants wood; the WarrantedSince/TickInFlight
				// gate bounds re-stamps exactly like the need-threshold
				// producer. Agent NPCs only — PCs don't reactor-tick, visitors
				// run their own lifecycle.
				if storm &&
					(a.Kind == KindNPCStateful || a.Kind == KindNPCShared) &&
					a.VisitorState == nil && a.WarrantedSince == nil && !a.TickInFlight {
					if hearth := OwnedHearth(w.VillageObjects, a.ID); hearth != nil &&
						HearthNeedsStoking(hearth, now, w.Settings.HearthLowMinutes) {
						tryStampWarrant(w, a, WarrantMeta{
							TriggerActorID: a.ID,
							Reason:         HearthLowWarrantReason{HearthID: hearth.ID},
						}, now)
					}
				}
				wakeForTownFire(w, a, storm, now) // LLM-1580
			}
			for a, text := range told {
				tellPlayerCold(w, a, text, now)
			}
			return touched, nil
		},
	}
}

// ColdTickerInterval is how often RunColdTicker wakes. One minute matches the
// tiredness-recovery cadence — fine-grained enough for storm-length dynamics,
// trivially cheap over the actor set.
const ColdTickerInterval = time.Minute

// RunColdTicker owns the cold-sweep goroutine. Wakes every ColdTickerInterval
// and applies exactly one minute of exposure — no catch-up across a stall
// (the sweep resumes rather than shock-applying a backlog, the same posture
// as the needs ticker's LLM-393 gap rule). The snow cover (snow.go) moves on
// the same minute: it is the other per-minute weather exposure. So do the wood of
// the homes (home_wood.go) and the meter of their fires (home_fire_meter.go), which changes
// nothing.
func RunColdTicker(ctx context.Context, w *World) {
	t := time.NewTicker(ColdTickerInterval)
	defer t.Stop()
	// A look at the homes' fires before the first minute is over: what the clients are told of
	// a change is measured against it (tellHomeFire).
	if _, err := w.SendContext(ctx, TendHomeWood(0)); err != nil && ctx.Err() == nil {
		log.Printf("sim/cold: first look at the home fires failed: %v", err)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.beatTicker("cold")
			if _, err := w.SendContext(ctx, AdjustCold(1)); err != nil && ctx.Err() == nil {
				log.Printf("sim/cold: exposure tick failed: %v", err)
			}
			if _, err := w.SendContext(ctx, AdjustSnow(1)); err != nil && ctx.Err() == nil {
				log.Printf("sim/cold: snow tick failed: %v", err)
			}
			if _, err := w.SendContext(ctx, TendHomeWood(1)); err != nil && ctx.Err() == nil {
				log.Printf("sim/cold: home wood tick failed: %v", err)
			}
			if _, err := w.SendContext(ctx, MeterHomeFires(1)); err != nil && ctx.Err() == nil {
				log.Printf("sim/cold: home fire tick failed: %v", err)
			}
		}
	}
}
