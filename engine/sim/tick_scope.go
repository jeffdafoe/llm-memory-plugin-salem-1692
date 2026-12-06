package sim

import "time"

// tick_scope.go — LLM-1230. The conversation scope gate that lets the tick pool
// run more than one villager turn at once.
//
// Turns in one conversation must stay one at a time: two members deliberating
// at once from the same snapshot both answer the same line, and neither sees the
// other's reply. Turns in different conversations, or with no conversation, are
// independent and may run side by side. EvaluateReactors holds a turn back when
// another actor with the same scope key has TickInFlight set. TickInFlight is
// set at emit, when the turn is queued, so the gate covers a queued turn as well
// as a running one.

// tickScopeKey names the conversation a turn by a belongs to, or "" when it
// belongs to none. Two actors with the same non-empty key must not be in flight
// together.
//
// A building holds at most one active conversation (findActiveHuddleAt), and an
// actor inside it, or at an open stall's loiter pin, joins that conversation the
// moment it speaks (EnsureColocatedHuddle). So a building's conversation and an
// unhuddled actor standing in its scope get the same key: otherwise two quiet
// villagers in one shop could both greet a newcomer at once. This serializes no
// more than the one conversation already does. Outdoors, a huddle is its own
// key, and an actor in no huddle and no building has no scope.
//
// Reads live world state; MUST run on the world goroutine.
func tickScopeKey(w *World, a *Actor) string {
	if a.CurrentHuddleID != "" {
		if h, ok := w.Huddles[a.CurrentHuddleID]; ok && h.StructureID != "" {
			return "structure:" + string(h.StructureID)
		}
		return "huddle:" + string(a.CurrentHuddleID)
	}
	if sid := conversationalScopeStructure(w, a); sid != "" {
		return "structure:" + string(sid)
	}
	return ""
}

// tickScopeBusy reports whether another actor in a's conversation has a turn
// queued or running. The in-flight check comes first, so the scope keys
// (conversationalScopeStructure resolves a loiter pin) are computed only when
// some other turn is in flight — a handful of actors at most. MUST run on the
// world goroutine.
func tickScopeBusy(w *World, a *Actor) bool {
	key := ""
	keyed := false
	for id, other := range w.Actors {
		if id == a.ID || other == nil || !other.TickInFlight {
			continue
		}
		if !keyed {
			key = tickScopeKey(w, a)
			keyed = true
			if key == "" {
				return false
			}
		}
		if tickScopeKey(w, other) == key {
			return true
		}
	}
	return false
}

// deferForTickCapacity turns away a due actor whose turn cannot be queued yet —
// the pool's lane is full (gate "admission") or its conversation already has a
// turn in flight (gate "scope"). The warrant cycle stays OPEN and is pushed out
// by AdmissionBackoff, so no signal is lost. The first refusal sets the actor's
// place in line (AdmissionWaitSince, read by reactorScanOrder). A `deferred`
// telemetry record is written when the wait starts or the gate changes, not on
// every scan: at four scans a second the repeats pushed everything else out of
// the telemetry ring.
func deferForTickCapacity(w *World, actor *Actor, now time.Time, gate string, lane TickLane) {
	backoff := w.Settings.AdmissionBackoff
	if backoff <= 0 {
		backoff = defaultAdmissionBackoff
	}
	next := now.Add(backoff)
	actor.WarrantDueAt = &next
	if actor.AdmissionWaitSince.IsZero() {
		actor.AdmissionWaitSince = now
	}
	if actor.AdmissionWaitGate == gate {
		return
	}
	actor.AdmissionWaitGate = gate
	if w.repo.TickTelemetry != nil {
		w.repo.TickTelemetry.WriteTickTelemetry(TickTelemetryRecord{
			At:      now,
			ActorID: actor.ID,
			Kind:    "deferred",
			Detail:  map[string]string{"gate": gate, "lane": lane.String()},
		})
	}
}
