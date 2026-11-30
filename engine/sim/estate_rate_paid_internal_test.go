package sim

import (
	"strings"
	"testing"
	"time"
)

// estate_rate_paid_internal_test.go — LLM-1016: the payer's standing record of
// the day's estate-rate collection (Actor.EstateRatePaid), its game-day window,
// and that it adds no second durable row.

// The collection records what was taken, by whom and when, on the payer only.
func TestCollectEstateRate_RecordsThePayersLine(t *testing.T) {
	w := estateRateWorld()

	collectAt(t, w, "mill", estateRateNoon)

	p := w.Actors["joseph"].EstateRatePaid
	if p == nil || p.Coins != 38 || p.CollectedBy != "Constable Gideon Marsh" || !p.At.Equal(estateRateNoon) {
		t.Fatalf("Joseph's EstateRatePaid = %+v, want 38 by Constable Gideon Marsh at %v", p, estateRateNoon)
	}
	for id, a := range w.Actors {
		if id != "joseph" && a.EstateRatePaid != nil {
			t.Errorf("%s holds an EstateRatePaid after a visit to the Mill", id)
		}
	}
}

// One collection writes exactly one durable row for the payer, and the standing
// record adds none: the row stays the single memory copy of the payment. A second
// visit the same day changes nothing at all — no row, no new record.
func TestCollectEstateRate_StandingLineWritesNoSecondRow(t *testing.T) {
	w := estateRateWorld()
	sink := &recordingActionLogSink{}
	w.SetActionLogSink(sink)

	collectAt(t, w, "mill", estateRateNoon)
	payerRows := func() int {
		n := 0
		for _, row := range sink.rows {
			if row.ActorID == "joseph" {
				n++
			}
		}
		return n
	}
	if got := payerRows(); got != 1 {
		t.Fatalf("durable rows for the payer = %d, want 1", got)
	}
	if len(sink.rows) != 2 {
		t.Fatalf("durable rows = %d, want 2 (payer + collector)", len(sink.rows))
	}

	first := *w.Actors["joseph"].EstateRatePaid
	collectAt(t, w, "mill", estateRateNoon.Add(3*time.Hour))
	if got := payerRows(); got != 1 {
		t.Errorf("durable rows for the payer after a second same-day visit = %d, want 1", got)
	}
	if got := w.Actors["joseph"].EstateRatePaid; got == nil || *got != first {
		t.Errorf("EstateRatePaid after a second same-day visit = %+v, want the first collection %+v", got, first)
	}
}

// An assessment that takes nothing clears the record, so yesterday's sum is never
// carried into a day the constable took nothing.
func TestCollectEstateRate_NothingDueClearsTheRecord(t *testing.T) {
	w := estateRateWorld()
	collectAt(t, w, "mill", estateRateNoon)
	if w.Actors["joseph"].EstateRatePaid == nil {
		t.Fatal("no record after the first collection")
	}
	w.Actors["joseph"].Coins = 90 // under the floor by the next day's call
	collectAt(t, w, "mill", estateRateNoon.Add(24*time.Hour))
	if got := w.Actors["joseph"].EstateRatePaid; got != nil {
		t.Errorf("EstateRatePaid after a no-due assessment = %+v, want nil", got)
	}
}

// The line holds for the rest of the game-day the rate was taken in and goes at
// the rotation boundary — the rotation's day, not the calendar's.
func TestEstateRatePaidToday_GameDayWindow(t *testing.T) {
	w := estateRateWorld()
	w.Settings.RotationTime = "06:00"
	collectAt(t, w, "mill", time.Date(2026, 9, 9, 10, 0, 0, 0, time.UTC))
	joseph := w.Actors["joseph"]

	cases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"a minute before the collection", time.Date(2026, 9, 9, 9, 59, 0, 0, time.UTC), false},
		{"at the collection", time.Date(2026, 9, 9, 10, 0, 0, 0, time.UTC), true},
		{"three hours on", time.Date(2026, 9, 9, 13, 0, 0, 0, time.UTC), true},
		{"after midnight, same game-day", time.Date(2026, 9, 10, 5, 59, 0, 0, time.UTC), true},
		{"at the next rotation", time.Date(2026, 9, 10, 6, 0, 0, 0, time.UTC), false},
		{"the day after", time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC), false},
	}
	for _, tc := range cases {
		got := estateRatePaidToday(w, joseph, tc.now)
		if (got != nil) != tc.want {
			t.Errorf("%s: estateRatePaidToday = %+v, want present=%v", tc.name, got, tc.want)
		}
		if got != nil && got == joseph.EstateRatePaid {
			t.Errorf("%s: the projection aliases the live record", tc.name)
		}
	}
	if got := estateRatePaidToday(w, w.Actors["prudence"], estateRateNoon); got != nil {
		t.Errorf("an actor never collected from projects %+v", got)
	}
}

// The published snapshot carries the record hours after the collection and drops
// it on the next game-day — the read the payer's purse line renders from.
func TestPublishedActorSnapshot_CarriesTheDaysEstateRate(t *testing.T) {
	w := estateRateWorld()
	collectAt(t, w, "mill", estateRateNoon)
	joseph := w.Actors["joseph"]

	later := estateRateNoon.Add(4 * time.Hour)
	sa := w.publishedActorSnapshot(joseph, later, nil, nil)
	if p := sa.EstateRatePaidToday; p == nil || p.Coins != 38 || p.CollectedBy != "Constable Gideon Marsh" {
		t.Errorf("snapshot four hours on: EstateRatePaidToday = %+v, want 38 by Constable Gideon Marsh", p)
	}
	tomorrow := estateRateNoon.Add(24 * time.Hour)
	if p := w.publishedActorSnapshot(joseph, tomorrow, nil, nil).EstateRatePaidToday; p != nil {
		t.Errorf("snapshot the next day: EstateRatePaidToday = %+v, want nil", p)
	}
}

// CloneActor deep-copies the record, so a checkpoint copy never shares it with
// the live actor.
func TestCloneActor_CopiesEstateRatePaid(t *testing.T) {
	a := &Actor{ID: "joseph", EstateRatePaid: &EstateRatePaid{Coins: 38, CollectedBy: "Constable Gideon Marsh", At: estateRateNoon}}
	cp := CloneActor(a)
	if cp.EstateRatePaid == nil || *cp.EstateRatePaid != *a.EstateRatePaid {
		t.Fatalf("clone EstateRatePaid = %+v, want %+v", cp.EstateRatePaid, a.EstateRatePaid)
	}
	if cp.EstateRatePaid == a.EstateRatePaid {
		t.Error("clone shares the live record's pointer")
	}
}

// The standing line names the collector, the sum and the chest, closes on the
// nothing-owed point, and gives no instruction.
func TestEstateRatePaidLine(t *testing.T) {
	got := EstateRatePaidLine(EstateRatePaid{Coins: 38, CollectedBy: "Constable Gideon Marsh"})
	for _, want := range []string{"Constable Gideon Marsh", "collected the rate on your estate", "38 coins from your purse", "into the town chest", "nothing is owed back"} {
		if !strings.Contains(got, want) {
			t.Errorf("line %q lacks %q", got, want)
		}
	}
	if one := EstateRatePaidLine(EstateRatePaid{Coins: 1, CollectedBy: "Constable Gideon Marsh"}); !strings.Contains(one, "1 coin from your purse") {
		t.Errorf("one-coin line = %q", one)
	}
}

// TestCollectEstateRate_RecordsNotice (LLM-1012): the collection also leaves the
// payer a change notice for her next turn, matching the standing record (same
// coins, same instant), and adds no row; nobody else gets one.
func TestCollectEstateRate_RecordsNotice(t *testing.T) {
	w := estateRateWorld()
	sink := &recordingActionLogSink{}
	w.SetActionLogSink(sink)

	collectAt(t, w, "mill", estateRateNoon)

	joseph := w.Actors["joseph"]
	if len(joseph.Notices) != 1 {
		t.Fatalf("payer notices = %+v, want one", joseph.Notices)
	}
	c, ok := joseph.Notices[0].Data.(EstateRateCollectedChange)
	if !ok || !c.Matches(joseph.EstateRatePaid) || c.CollectedBy != "Constable Gideon Marsh" {
		t.Errorf("notice = %+v, want the collection matching %+v", joseph.Notices[0].Data, joseph.EstateRatePaid)
	}
	if !strings.Contains(c.Line(), "38 coins from your purse, into the town chest") {
		t.Errorf("notice line = %q", c.Line())
	}
	for id, a := range w.Actors {
		if id != "joseph" && len(a.Notices) != 0 {
			t.Errorf("%s got a notice from a collection at the Mill", id)
		}
	}
	if len(sink.rows) != 2 {
		t.Errorf("durable rows = %d, want 2 (payer + collector); the notice must add none", len(sink.rows))
	}
}
