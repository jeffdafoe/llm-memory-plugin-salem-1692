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
// An in-flight turn holds up to three scopes: the one it was queued in
// (inFlightScope, recorded at emit), the one its prompt was built in
// (promptScope, claimed by ClaimTickScope), and the one its actor stands in
// now. The first two keep the conversation reserved if the actor leaves it
// mid-turn — a walk already under way can carry it out while the turn still
// answers that conversation. The third holds back new turns in a conversation
// the actor has walked into.
//
// The evaluator's gate runs when a turn is queued, and a queued turn can wait
// a while for a worker. A villager queued outdoors whose walk carries it into
// the Tavern would then build a Tavern prompt while another Tavern turn is
// still running. So the harness claims the scope again when it builds the
// prompt (ClaimTickScope, on the world goroutine): if another turn has already
// claimed that conversation for its prompt, this turn goes back for a retry
// (StaleStageScopeBusy) with its warrants reopened, and the evaluator's gate
// holds the retry until that turn completes. The claim checks only other prompt
// claims, so two queued turns never wait on each other there. The same command
// builds the snapshot the prompt is rendered from, so the scope claimed is the
// scope the prompt shows — a walk cannot slip in between the two.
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
		if h, ok := w.Huddles[a.CurrentHuddleID]; ok && h.StructureID != "" && h.RoomID == 0 {
			return "structure:" + string(h.StructureID)
		}
		return "huddle:" + string(a.CurrentHuddleID)
	}
	if storeRoomOf(w, a) != 0 {
		return "" // no part in the building's conversation, and alone in there
	}
	if sid := conversationalScopeStructure(w, a); sid != "" {
		return "structure:" + string(sid)
	}
	return ""
}

// tickScopeBusy reports whether another actor holds a turn in flight in a's
// conversation, by any of the scopes described above. The in-flight check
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
		if other.inFlightScope == key || other.promptScope == key || tickScopeKey(w, other) == key {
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

// TickScopeClaim is ClaimTickScope's reply.
type TickScopeClaim struct {
	// Busy: another turn has claimed this actor's conversation for its prompt
	// and has not completed. Build no prompt; retry later.
	Busy bool

	// Snapshot is the world as the claim saw it, built in the same command —
	// the snapshot the harness renders the prompt from. It reflects every turn
	// that completed before the claim. Nil when Busy.
	Snapshot *Snapshot
}

// ClaimTickScope is the prompt-build half of the scope gate (LLM-1230). The
// harness sends it when a worker takes the turn off the queue. It claims the
// conversation the actor stands in NOW for this attempt, unless another
// in-flight turn has already claimed the same one, and returns the snapshot to
// build the prompt from. A missing actor or a superseded attempt claims nothing
// and is not Busy; the snapshot shows it, and the harness's preflight stale
// check reports it.
//
// The snapshot is built here rather than read from the next publish: any
// command between the two could move the actor into a conversation the claim
// never checked. The claim changes nothing a snapshot shows, so this one equals
// what the command loop publishes right after it. The quote-coverage pass runs
// first, as before every publish (LLM-409).
func ClaimTickScope(actorID ActorID, attemptID TickAttemptID) Command {
	return Command{Fn: func(w *World) (any, error) {
		a := w.Actors[actorID]
		if a != nil && a.TickInFlight && a.TickAttemptID == attemptID {
			key := tickScopeKey(w, a)
			if key != "" {
				for id, other := range w.Actors {
					if id != actorID && other != nil && other.TickInFlight && other.promptScope == key {
						return TickScopeClaim{Busy: true}, nil
					}
				}
			}
			a.promptScope = key
			// The snapshot below shows the court's question to this turn (LLM-1328).
			noteCourtQuestionShown(w, a)
		}
		w.reconcileQuoteCoverage(time.Now())
		snap := w.buildPublishedSnapshot()
		// Stamp it as the publish after this command will be: the command loop
		// increments TickCounter after Fn, before it republishes.
		snap.AtTick = w.TickCounter + 1
		return TickScopeClaim{Snapshot: snap}, nil
	}}
}
