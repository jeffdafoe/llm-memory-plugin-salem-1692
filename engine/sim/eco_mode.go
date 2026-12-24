package sim

import "time"

// eco_mode.go — LLM-313. Eco mode: throttle LLM deliberation cadence when no
// player is present.
//
// 2026-07-06 spend was $4.70 with ~5 minutes of player time — effectively every
// deliberation turn played to an empty auditorium. The village keeps its economy
// and survival loops at full fidelity when unwatched; what slows is the SOCIAL
// tableau nobody is watching (NPC-to-NPC chatter re-prompts, greet/farewell
// beats, engine-injected liveness pokes, visitor spawns).
//
// Presence predicate: any KindPC actor whose client is connected (fresh
// LastPCSeenAt — the ghost-ejection signal, pc_presence.go) AND whose player has
// given some input within the idle horizon (fresh LastPCActivityAt,
// pc_idle_audience.go, LLM-466). The socket alone is not evidence of a person:
// on the heartbeat alone an abandoned tab held audience true indefinitely and
// eco mode never engaged. Watching and playing are still the same thing — the
// idle horizon is answered by a click, not by playing — and the umbilical's JSON
// reads deliberately do NOT count as audience. Wake is instant and free: a
// connecting client stamps both presence and activity on register and the next
// reactor scan runs at full cadence.
//
// Mechanism: DELAY, not drop. Warrants mint exactly as today — dedup,
// perception build, and staleness handling unchanged. When no audience is
// present, the reactor's emit path applies a per-cycle pacing floor (the same
// push-WarrantDueAt idiom as MinReactorTickGap) sized by the cycle's eco
// bucket. Commerce runs THROUGH conversation (npc_spoke carries buyer-seller
// negotiation), so suppression would strand buyers mid-purchase and starve
// NPCs; delay only slows the tableau — the sale still completes. A delayed
// warrant whose moment has passed is cleared by the existing staleness paths
// at zero LLM cost.
//
// Buckets (ecoWarrantGap):
//   - Survival / duty / in-flight completion / commerce commitments → no gap,
//     always full speed. This is the DEFAULT for unlisted kinds — a newly
//     added warrant kind is never slowed by accident (same default-is-salient
//     posture as isAmbientWarrantKind).
//   - Economy pacing (restock, production choice, farm upkeep, stall repair,
//     seek work) → EcoEconomyGap.
//   - Social cadence (npc_spoke, huddle join/leave/conclude beats) →
//     EcoSocialGap.
//
// Also gated when unwatched: the plain idle backstop stops stamping (an idle
// NPC costs nothing until poked; the stranded-recovery upgrade still fires —
// world integrity is not audience-dependent) and visitor SPAWNING pauses
// (visitors exist to be seen; despawn/cleanup keep running so existing
// visitors age out normally).

const (
	// DefaultEcoSocialGap is the fallback per-actor pacing floor for a
	// social-bucket warrant cycle while unwatched. 60s ≈ a chatter response
	// every minute instead of every few seconds — conversations still
	// conclude, at a fraction of the token burn. Deliberately BELOW the
	// default warrant stale horizon (defaultMaxWarrantAge, 90s) with margin:
	// a cycle parked by the eco gate must come due before it can age out, or
	// delay-not-drop would silently become drop (code_review R1). SetEcoMode
	// rejects gaps above the live ceiling (maxEcoGap: horizon minus the
	// scan-lateness margin) and the reactor gate clamps to the same ceiling
	// as a second line for values that arrived outside the setter.
	DefaultEcoSocialGap = 60 * time.Second

	// DefaultEcoEconomyGap is the fallback pacing floor for an economy-bucket
	// cycle while unwatched. Mild: restock/production/upkeep decisions land
	// within half a minute of their trigger instead of seconds.
	DefaultEcoEconomyGap = 30 * time.Second
)

// Eco mode PACES an unwatched village; it does not end its scenes. The LLM-334
// conversation arc (a 3-minute audience-gated guillotine on every huddle) lived
// here and is gone — bounding how long a conversation may run is a fact about the
// conversation, not about who is watching, so it belongs to the loop sweep's
// lingering arm (LLM-397, HuddleConversationWindDown) which applies whether or
// not a player is present. What the arc actually bought is also worth recording:
// nothing. Because the LLM-170 carry-over let the clique re-form and resume
// within seconds, the live 2026-07-14 inn conversation was cut ten times in a
// hundred minutes and never stopped — it just did so mid-sentence each time.

// AudienceActive reports whether any player character has BOTH a live client
// and a human behind it — the world-level "someone is watching" predicate.
//
// Two stamps, because the two halves answer different questions (LLM-466). A
// fresh LastPCSeenAt means a socket is alive, which is what ghost-ejection
// wants but is not evidence of a person: the server re-stamps it every 15s for
// as long as a browser tab exists, so on this predicate alone a tab left open
// overnight held audience true forever and eco mode never engaged once. A fresh
// LastPCActivityAt means a human did something within the idle horizon —
// including simply opening the client, or answering the candle prompt, so
// watching without playing still counts. Idle past the horizon and the sweep
// asks (pc_idle_audience.go); one click buys another hour.
//
// MUST run on the world goroutine (reads actors).
func AudienceActive(w *World, now time.Time) bool {
	if w == nil {
		return false
	}
	staleAfter := PCPresenceStaleAfter(w)
	idleAfter := PCAudienceIdleAfter(w)
	for _, a := range w.Actors {
		if a == nil || a.Kind != KindPC {
			continue
		}
		if PCPresenceStale(a.LastPCSeenAt, now, staleAfter) {
			continue
		}
		if !PCActivityStale(a.LastPCActivityAt, now, idleAfter) {
			return true
		}
	}
	return false
}

// ecoModeEngaged reports whether the eco throttles apply right now: the master
// switch is on AND nobody is watching. Callers still consult the per-bucket
// gaps (a zero gap disables that bucket's throttle individually).
func ecoModeEngaged(w *World, now time.Time) bool {
	if w == nil || !w.Settings.EcoEnabled {
		return false
	}
	return !AudienceActive(w, now)
}

// effectiveEcoSocialGap returns the configured social-bucket pacing floor,
// falling back to DefaultEcoSocialGap when unset. An explicit negative value
// never occurs (SetEcoMode validates >= 0); zero means "this bucket's throttle
// is off" and is returned as-is.
func effectiveEcoSocialGap(s WorldSettings) time.Duration {
	if s.EcoSocialGap < 0 {
		return DefaultEcoSocialGap
	}
	return s.EcoSocialGap
}

// effectiveEcoEconomyGap is effectiveEcoSocialGap's economy-bucket twin.
func effectiveEcoEconomyGap(s WorldSettings) time.Duration {
	if s.EcoEconomyGap < 0 {
		return DefaultEcoEconomyGap
	}
	return s.EcoEconomyGap
}

// effectiveMaxWarrantAge is the live warrant stale horizon — the same
// fallback warrantCycleStale applies. The eco gaps must stay strictly below
// it: a cycle parked by the eco gate anchors on the actor's last tick, and
// WarrantedSince always postdates that tick (a tick consumes the prior
// cycle), so age-at-due < gap — a gap below the horizon guarantees a parked
// cycle comes due before the shelved/fairness stale paths can evict it,
// keeping delay-not-drop true. SetEcoMode rejects violating knobs at the
// door; ecoCycleGapClamped is the defensive second line for values that
// arrived outside the setter (a direct DB edit, or MaxWarrantAge lowered
// after the gaps were set).
func effectiveMaxWarrantAge(s WorldSettings) time.Duration {
	if s.MaxWarrantAge > 0 {
		return s.MaxWarrantAge
	}
	return defaultMaxWarrantAge
}

// ecoStaleMargin is the safety margin the eco ceiling keeps under the warrant
// stale horizon: the worst-case lateness between a parked cycle coming due and
// the scan that would emit it — the configured warrant jitter and evaluator
// cadence, floored at one second (code_review R2: a fixed 1s margin was not a
// guarantee under a >1s jitter or scan cadence).
func ecoStaleMargin(s WorldSettings) time.Duration {
	margin := time.Second
	if s.ReactorJitterMax > margin {
		margin = s.ReactorJitterMax
	}
	if s.ReactorEvaluatorCadence > margin {
		margin = s.ReactorEvaluatorCadence
	}
	return margin
}

// maxEcoGap is the ceiling an eco gap may reach: the live warrant stale
// horizon minus the scan-lateness margin, so "comes due" strictly precedes
// "ages out" even on a late scan. Can be <= 0 under a pathologically small
// MaxWarrantAge — callers treat that as "no room to throttle at all".
func maxEcoGap(s WorldSettings) time.Duration {
	return effectiveMaxWarrantAge(s) - ecoStaleMargin(s)
}

// ecoCycleGapClamped is ecoCycleGap bounded to maxEcoGap (see above). A
// non-positive ceiling disables the throttle outright — with a stale horizon
// that tight there is no parking window in which a delayed cycle would still
// be alive.
func ecoCycleGapClamped(warrants []WarrantMeta, s WorldSettings) time.Duration {
	gap := ecoCycleGap(warrants, s)
	if gap <= 0 {
		return gap
	}
	ceiling := maxEcoGap(s)
	if ceiling <= 0 {
		return 0
	}
	if gap > ceiling {
		return ceiling
	}
	return gap
}

// ecoWarrantGap classifies a warrant kind into its eco pacing bucket and
// returns the gap that bucket carries under the given settings. The default
// is 0 (full speed): survival (need_threshold, tend_need, dwell lifecycle,
// consumed, source_activity_done, arrived, stranded), duty (shift_duty,
// return_to_post, enroute_check), operator (admin/impulse), player-driven (pc_spoke — it
// cannot fire without a player anyway), and every commerce-commitment kind
// where a counterparty is blocked waiting (pay_offer, paid, pay_resolved,
// scene_quote_targeted, labor_offer, serve_handover, stall_repair_hired) all
// fall through to it, as does any future kind nobody classified — a new kind
// is never slowed by accident.
func ecoWarrantGap(k WarrantKind, s WorldSettings) time.Duration {
	if isSocialCadenceWarrantKind(k) {
		return effectiveEcoSocialGap(s)
	}
	if isEconomyPacingWarrantKind(k) {
		return effectiveEcoEconomyGap(s)
	}
	return 0
}

// isEconomyPacingWarrantKind reports whether k is periodic economic housekeeping with
// no counterparty blocked on the answer.
func isEconomyPacingWarrantKind(k WarrantKind) bool {
	switch k {
	case WarrantKindRestock,
		WarrantKindProductionChoice,
		WarrantKindFarmUpkeep,
		WarrantKindStallRepair,
		WarrantKindSeekWork:
		return true
	default:
		return false
	}
}

// isUnhurriedWarrantKind reports whether a turn for k can wait a moment: the two eco
// buckets, whatever their gaps are set to. A villager who has only such reasons hears a
// line out before they answer it (speech_pace.go).
func isUnhurriedWarrantKind(k WarrantKind) bool {
	return isSocialCadenceWarrantKind(k) || isEconomyPacingWarrantKind(k)
}

// isSocialCadenceWarrantKind reports whether k belongs to the social-cadence
// bucket: the self-sustaining NPC-to-NPC chatter engine (npc_spoke), the huddle
// membership beats that fund greet/farewell rounds, and the idle backstop (it
// stops STAMPING while unwatched — EvaluateIdleBackstop — but a pre-eco cycle
// may still hold one, so it paces like social liveness). Two consumers: the eco
// pacing gate above, and the loop sweep's post-conclude warrant clearing
// (LLM-333) — a cycle made ONLY of these kinds is decorative conversation beats
// whose moment has passed once its huddle is concluded as a livelock. Every
// commerce, survival, duty, and player-driven kind is deliberately NOT here.
func isSocialCadenceWarrantKind(k WarrantKind) bool {
	switch k {
	case WarrantKindNPCSpoke,
		WarrantKindHuddleJoined,
		WarrantKindHuddlePeerJoined,
		WarrantKindHuddleLeft,
		WarrantKindHuddlePeerLeft,
		WarrantKindHuddlePeerRetired,
		WarrantKindHuddleConcluded,
		WarrantKindIdleBackstop:
		return true
	default:
		return false
	}
}

// isCommerceCommitmentWarrantKind reports whether k signals a counterparty
// blocked on this actor's answer — the always-full-speed commerce kinds from
// ecoWarrantGap's default bucket. The eco-conclude sweep (LLM-334) treats a
// huddle whose member holds one as commerce-carrying and restarts its arc
// instead of concluding it: nothing may strand a sale mid-flight. Deliberately
// narrower than "not social" — a red need or a duty beat does not hold a
// conversation open, only a live deal does.
func isCommerceCommitmentWarrantKind(k WarrantKind) bool {
	switch k {
	case WarrantKindPayOffer,
		WarrantKindPaid,
		WarrantKindPayResolved,
		WarrantKindSceneQuoteTargeted,
		WarrantKindLaborOffer,
		WarrantKindServeHandover,
		WarrantKindStallRepairHired:
		return true
	default:
		return false
	}
}

// ecoCycleGap returns the pacing floor for an actor's open warrant cycle: the
// MINIMUM gap across its pending warrants. Any full-speed warrant in the pile
// (a red need, a pending pay offer) makes the whole cycle full speed — the
// actor is due for a reason that must not wait, and the tick consumes the
// whole batch anyway. An empty cycle returns 0 (defensive; the evaluator
// never emits one).
func ecoCycleGap(warrants []WarrantMeta, s WorldSettings) time.Duration {
	if len(warrants) == 0 {
		return 0
	}
	min := time.Duration(-1)
	for _, m := range warrants {
		g := ecoWarrantGap(m.Kind(), s)
		if g == 0 {
			return 0
		}
		if min < 0 || g < min {
			min = g
		}
	}
	if min < 0 {
		return 0
	}
	return min
}
