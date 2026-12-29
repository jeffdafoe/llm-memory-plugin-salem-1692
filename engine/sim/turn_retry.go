package sim

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

// turn_retry.go — what happens to the warrants of a turn whose first model call
// failed (LLM-1369). No answer came back, so the villager did nothing, and for some
// warrants nobody would ask again: a spoken line, an operator's nudge.
//
// Those come back once, after a short wait. The limit is on the villager and not on
// the warrant: after one retry he gets no other until a call of his has worked. So
// however many warrants come in while the model is down, an outage costs at most one
// extra call for each villager. A forced warrant passes every pacing gate, and without
// the limit it would start a failing turn every few seconds (ZBBS-HOME-428 was a loop
// of that kind).
//
// What does not come back is lost on purpose, and the log and the telemetry say so.

// turnRetryDelay is the wait before the retry. A restart of llm-memory-api is the
// failure that it has to outlast.
const turnRetryDelay = 30 * time.Second

// askedAgain reports whether the producer of this warrant stamps it again by itself
// while its cause stands, so that losing one loses nothing. A kind that is not listed
// counts as lost, which is the safe side for a new one.
func askedAgain(m WarrantMeta) bool {
	switch m.Kind() {
	case WarrantKindNeedThreshold, WarrantKindShiftDuty, WarrantKindRestock,
		WarrantKindIdleBackstop, WarrantKindStranded, WarrantKindConstableRounds,
		WarrantKindProductionChoice, WarrantKindStallRepairHired, WarrantKindReturnToPost,
		WarrantKindSeekWork, WarrantKindTendNeed, WarrantKindAtEase, WarrantKindEnRouteCheck,
		WarrantKindVisitorRounds, WarrantKindGuestPace, WarrantKindHearthLow,
		// The inbox keeps the notice until a turn has answered (requestNoticeTurn).
		WarrantKindChangeNotice,
		// The court counts the lost turn and gives it again itself (tendCourtTurn).
		WarrantKindCourtQuestion:
		return true
	case WarrantKindCourtCall:
		// A repeated summons comes every few minutes (courtTurnDue). The first call
		// does not come back in time when the court sits soon.
		r, ok := m.Reason.(CourtCallWarrantReason)
		return ok && r.Again
	}
	return false
}

// settleFailedFirstCall decides about the batch of a turn whose first model call
// failed: it comes back for one retry, or it is lost. It returns the two lists for
// telemetry. The in-flight markers must be cleared already.
func settleFailedFirstCall(w *World, a *Actor, result TickResult, now time.Time) (retried, lost []WarrantMeta) {
	for _, m := range result.FailedBatch {
		if !askedAgain(m) {
			lost = append(lost, m)
		}
	}
	if !result.FailureMayPass || a.turnRetryUsed {
		// A change notice is not asked for here either: with the model down, each
		// failed turn would ask for the next one. The notice stays in the inbox, and
		// the next turn that he gets shows it.
		logFailedTurn(a, result.LLMErrorClass, "lost", lost)
		return nil, lost
	}

	// The court may have risen during the call, or called everybody anew.
	lost = slices.DeleteFunc(lost, func(m WarrantMeta) bool { return !reopensCourtWake(w, a, m) })
	// A forced wake that came in during the call does not wait, and what comes back
	// goes along with it.
	forcedSince := hasForcedWarrant(a.Warrants)
	reopenWarrants(w, a, lost, now)
	requestNoticeTurn(w, a, now)
	if a.WarrantDueAt == nil || (len(lost) == 0 && !HasPendingNotices(a)) {
		return nil, nil // the producers ask for the whole batch again: no retry
	}
	a.turnRetryAt = now.Add(turnRetryDelay)
	if !forcedSince && a.WarrantDueAt.Before(a.turnRetryAt) {
		due := a.turnRetryAt
		a.WarrantDueAt = &due
	}
	logFailedTurn(a, result.LLMErrorClass, fmt.Sprintf("again in %s", a.WarrantDueAt.Sub(now).Round(time.Second)), lost)
	return lost, nil
}

// chargeTurnRetry counts the retry when its turn starts. One that was dropped while it
// waited (clearWarrant) cost no call, and is not counted.
func chargeTurnRetry(a *Actor) {
	if !a.turnRetryAt.IsZero() {
		a.turnRetryUsed = true
	}
}

// noteModelAnswered gives the retry back: a call of this villager's has worked.
func noteModelAnswered(a *Actor) {
	a.turnRetryUsed = false
	a.turnRetryAt = time.Time{}
}

// logFailedTurn writes one line that names the warrants by kind and by who caused
// them. The words of a spoken line stay out of the log.
func logFailedTurn(a *Actor, errClass, what string, batch []WarrantMeta) {
	if len(batch) == 0 {
		return
	}
	parts := make([]string, 0, len(batch))
	for _, m := range batch {
		part := string(m.Kind())
		if m.TriggerActorID != "" && m.TriggerActorID != a.ID {
			part += " from " + string(m.TriggerActorID)
		}
		parts = append(parts, part)
	}
	log.Printf("sim/turn_retry: %s: the first model call failed (%s), %s: %s", a.ID, errClass, what, strings.Join(parts, ", "))
}
