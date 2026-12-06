package sim

import "time"

// tick_scope.go — LLM-1230. The conversation scope gate that lets the tick pool
// run more than one villager turn at once.
//
// Turns in one conversation must stay one at a time: two members deliberating
// at once from the same snapshot both answer the same line, and neither sees the
// other's reply. Turns in different conversations, or with no conversation, are
// independent and may run side by side. EvaluateReactors holds a turn back while
// another actor's turn is in flight (TickInFlight) in the same scope. A turn is
// in flight from emit, when it is queued, until CompleteReactorTick, so the gate
// covers a queued turn as well as a running one.
//
// An in-flight turn holds two scopes: the one it was queued in (inFlightScope,
// recorded at emit) and the one its actor stands in now. The first keeps the
// conversation reserved if the actor leaves it mid-turn — a walk already under
// way can carry it out while the turn still answers that conversation. The
// second covers an actor whose walk carries it INTO a conversation before its
// prompt is built.
//
// Not covered: two turns already running when the engine itself puts both
// actors into one conversation (an outdoor arrival encounter huddling two
// walkers, both mid-turn). Both prompts were built before the conversation
// existed. The window is one turn's latency and needs both actors in flight at
// the moment of the meeting.
//
// A flag that never clears would hold a whole conversation, not one actor. The
// worker reports every turn it runs through CompleteReactorTick, failures and
// model timeouts included (RunTick always returns a result), and the subscriber
// panics rather than drop a job. The only turns that end without a completion
// are those still queued or running when the pool stops, and the pool stops
// only at engine shutdown; LoadWorld clears every flag on the next start.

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

// tickScopeBusy reports whether another actor holds a turn in flight in a's
// conversation, by either of the scopes described above. The in-flight check
// comes first, so scope keys (conversationalScopeStructure resolves a loiter
// pin) are computed only for the few actors with a turn in flight. MUST run on
// the world goroutine.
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
		if other.inFlightScope == key || tickScopeKey(w, other) == key {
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
