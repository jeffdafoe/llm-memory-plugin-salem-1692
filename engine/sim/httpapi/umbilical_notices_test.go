package httpapi

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_notices_test.go — LLM-1012: /umbilical/state counts the notice
// inboxes the way delivery sees them.
func TestNoticesFromSnapshot_CountsWhatDeliverySees(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	old := now.Add(-sim.NoticeRetention - time.Minute)
	ended := sim.LodgingEndedChange{InnName: "the Tavern"}
	snap := &sim.Snapshot{
		PublishedAt:    now,
		NoticesDropped: 5,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			// Two live notices and one expired one: 2 pending, waiting.
			"a": {Notices: []sim.ChangeNotice{
				{ID: 1, OccurredAt: now.Add(-time.Hour), Data: ended},
				{ID: 2, OccurredAt: now.Add(-time.Minute), Data: ended},
				{ID: 3, OccurredAt: old, Data: ended},
			}},
			// Only a live overflow marker: nothing pending, but waiting.
			"b": {NoticeOverflow: sim.NoticeOverflow{ID: 9, Dropped: 2, At: now.Add(-time.Hour)}},
			// Only expired entries: not waiting.
			"c": {
				Notices:        []sim.ChangeNotice{{ID: 4, OccurredAt: old, Data: ended}},
				NoticeOverflow: sim.NoticeOverflow{ID: 10, Dropped: 1, At: old},
			},
			"d": {},
		},
	}
	got := noticesFromSnapshot(snap)
	want := UmbilicalNoticesDTO{Pending: 2, ActorsWaiting: 2, DroppedThisRun: 5}
	if got != want {
		t.Errorf("noticesFromSnapshot = %+v, want %+v", got, want)
	}
}
