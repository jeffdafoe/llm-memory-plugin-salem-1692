package sim

import (
	"testing"
	"time"
)

// A task may end at the moment a promised job begins, and not a second later (LLM-1522).
func TestTaskMayEndAsAPromisedJobBegins(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	hand := &Actor{ID: "silence", DisplayName: "Silence Walker"}
	w := &World{
		Actors: map[ActorID]*Actor{"silence": hand, "malcolm": {ID: "malcolm", DisplayName: "Malcolm Reid"}},
		LaborLedger: map[LaborID]*LaborOffer{1: {ID: 1, WorkerID: "silence", EmployerID: "malcolm",
			State: LaborStateBooked, StartsAt: now.Add(2 * time.Hour)}},
	}
	if err := refuseTaskPastPromisedJob(w, hand, 2*time.Hour, now); err != nil {
		t.Errorf("err = %v, want the task allowed", err)
	}
	const want = "you have promised to begin work for Malcolm Reid today at noon, and this work takes about 2 hours, so it would run past that. Keep your word to them first."
	if err := refuseTaskPastPromisedJob(w, hand, 2*time.Hour, now.Add(time.Second)); err == nil || err.Error() != want {
		t.Errorf("a second later: err = %v, want %q", err, want)
	}
	const due = "you were to begin work for Malcolm Reid today at noon, and they expect you. Go to that job first."
	if err := refuseTaskPastPromisedJob(w, hand, time.Minute, now.Add(2*time.Hour)); err == nil || err.Error() != due {
		t.Errorf("at the hour: err = %v, want %q", err, due)
	}
}
