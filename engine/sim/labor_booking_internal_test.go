package sim

import (
	"context"
	"strings"
	"testing"
	"time"
)

// labor_booking_internal_test.go — LLM-1352, the rows of the ticket's case table that turn
// on the clock and on where the two are. Josiah keeps the store from 9 to 21.

const (
	lbOpens  = 9 * 60
	lbCloses = 21 * 60
)

var lbEvening = time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)

func lbAt(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC)
}

// lbWorld has Josiah and Lewis in the Tavern, and the store with its door.
func lbWorld() *World {
	w := lrWorld()
	w.Settings.Location = time.UTC
	w.Settings.DawnTime, w.Settings.DuskTime = "07:00", "19:00"
	placeInteriorShop(w, "store")
	josiah := lrActor("josiah", "store", "tavern")
	josiah.DisplayName, josiah.Coins = "Josiah Thorne", 50
	josiah.ScheduleStartMin, josiah.ScheduleEndMin = lrIntp(lbOpens), lrIntp(lbCloses)
	lewis := lrActor("lewis", "", "tavern")
	lewis.DisplayName, lewis.Attributes = "Lewis Walker", map[string][]byte{AttrWorker: nil}
	w.Actors["josiah"], w.Actors["lewis"] = josiah, lewis
	return w
}

func lbBooking(id LaborID, startsAt time.Time) *LaborOffer {
	acc := lbEvening
	return &LaborOffer{
		ID: id, WorkerID: "lewis", EmployerID: "josiah", Reward: 10, DurationMin: 240,
		State: LaborStateBooked, AcceptedAt: &acc, StartsAt: startsAt,
	}
}

func TestNextOpening(t *testing.T) {
	boston, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("no timezone data: %v", err)
	}
	cases := []struct {
		name       string
		start, end int
		now        time.Time
		loc        *time.Location
		want       time.Time // zero: never opens anew
	}{
		{"in the evening, still open", lbOpens, lbCloses, lbAt(16, 20, 0), time.UTC, lbAt(17, 9, 0)},
		{"at night", lbOpens, lbCloses, lbAt(16, 23, 30), time.UTC, lbAt(17, 9, 0)},
		{"after midnight", lbOpens, lbCloses, lbAt(17, 1, 0), time.UTC, lbAt(17, 9, 0)},
		{"in the morning, before opening", lbOpens, lbCloses, lbAt(17, 8, 59), time.UTC, lbAt(17, 9, 0)},
		{"at the opening itself", lbOpens, lbCloses, lbAt(17, 9, 0), time.UTC, lbAt(18, 9, 0)},
		{"a tavern open past midnight", 15 * 60, 3 * 60, lbAt(17, 1, 0), time.UTC, lbAt(17, 15, 0)},
		{"never shuts", 0, 24 * 60, lbAt(16, 20, 0), time.UTC, time.Time{}},
		{"no hours", lbOpens, lbOpens, lbAt(16, 20, 0), time.UTC, time.Time{}},
		// 8 March 2026: the clocks go forward at 2. 9 in the morning is 13:00 UTC, not 14:00.
		{"over the night the clocks go forward", lbOpens, lbCloses,
			time.Date(2026, 3, 7, 20, 0, 0, 0, boston), boston, time.Date(2026, 3, 8, 13, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := NextOpening(tc.start, tc.end, tc.now, tc.loc)
			if ok != !tc.want.IsZero() || !got.Equal(tc.want) {
				t.Errorf("got %v, %v; want %v", got, ok, tc.want)
			}
		})
	}
}

func TestLaborStartProse(t *testing.T) {
	for want, now := range map[string]time.Time{
		"tomorrow at 9 in the morning":    lbAt(16, 20, 0),
		"today at 9 in the morning":       lbAt(17, 1, 0),
		"yesterday at 9 in the morning":   lbAt(18, 1, 0),
		"on Thursday at 9 in the morning": lbAt(14, 1, 0),
	} {
		if got := LaborStartProse(lbAt(17, 9, 0), now, time.UTC); got != want {
			t.Errorf("at %v: %q, want %q", now, got, want)
		}
	}
	if got := LaborStartProse(time.Time{}, lbEvening, time.UTC); got != "" {
		t.Errorf("a job for now: %q, want nothing", got)
	}
}

// TestBookedOfferInTheMorning walks one booking through the sweep at one moment.
func TestBookedOfferInTheMorning(t *testing.T) {
	opening := lbAt(17, 9, 0)
	cases := []struct {
		name  string
		now   time.Time
		setup func(w *World)
		want  LaborLedgerState
		// waiting: the hand stands at the shop and the owner is out.
		waiting bool
	}{
		{name: "the night before", now: lbAt(17, 3, 0), want: LaborStateBooked},
		{name: "a minute before the opening", now: lbAt(17, 8, 59), want: LaborStateBooked},
		{name: "at the opening", now: opening, want: LaborStateEnRoute},
		{name: "after a restart that lasted past the opening", now: lbAt(17, 11, 0), want: LaborStateEnRoute},
		{name: "the hand still sleeps", now: opening, want: LaborStateBooked,
			setup: func(w *World) { w.Actors["lewis"].State = StateSleeping }},
		{name: "the hand is on a break", now: opening, want: LaborStateBooked,
			setup: func(w *World) { until := lbAt(17, 9, 20); w.Actors["lewis"].BreakUntil = &until }},
		{name: "the hand is starving", now: opening, want: LaborStateBooked,
			setup: func(w *World) { w.Actors["lewis"].Needs = map[NeedKey]int{"hunger": NeedMax} }},
		{name: "the hand is on another job", now: opening, want: LaborStateBooked,
			setup: func(w *World) {
				until := lbAt(17, 10, 0)
				w.LaborLedger[2] = &LaborOffer{ID: 2, WorkerID: "lewis", EmployerID: "hannah", State: LaborStateWorking, WorkingUntil: &until}
			}},
		{name: "too late for four hours of work", now: lbAt(17, 17, 1), want: LaborStateFailedUnavailable},
		{name: "four hours fit to the minute", now: lbAt(17, 17, 0), want: LaborStateEnRoute},
		{name: "four hours fit to the minute, both in the shop", now: lbAt(17, 17, 0), want: LaborStateWorking,
			setup: func(w *World) {
				w.Actors["lewis"].InsideStructureID, w.Actors["josiah"].InsideStructureID = "store", "store"
			}},
		{name: "held until too late", now: lbAt(17, 17, 1), want: LaborStateFailedUnavailable,
			setup: func(w *World) { w.Actors["lewis"].State = StateSleeping }},
		{name: "a shop open for three hours only", now: lbAt(17, 9, 30), want: LaborStateEnRoute,
			setup: func(w *World) { w.Actors["josiah"].ScheduleEndMin = lrIntp(12 * 60) }},
		{name: "the same, more than half an hour after the opening", now: lbAt(17, 9, 31), want: LaborStateFailedUnavailable,
			setup: func(w *World) { w.Actors["josiah"].ScheduleEndMin = lrIntp(12 * 60) }},
		{name: "a shop open for a quarter of an hour, and shut again", now: lbAt(17, 9, 20), want: LaborStateFailedUnavailable,
			setup: func(w *World) { w.Actors["josiah"].ScheduleEndMin = lrIntp(9*60 + 15) }},
		{name: "the hand has left the village", now: lbEvening, want: LaborStateFailedUnavailable,
			setup: func(w *World) { delete(w.Actors, "lewis") }},
		{name: "the owner has left the village", now: lbEvening, want: LaborStateFailedUnavailable,
			setup: func(w *World) { delete(w.Actors, "josiah") }},
		{name: "the owner keeps no shop any more", now: lbEvening, want: LaborStateFailedUnavailable,
			setup: func(w *World) { w.Actors["josiah"].WorkStructureID = "" }},
		{name: "both already in the shop", now: opening, want: LaborStateWorking,
			setup: func(w *World) {
				w.Actors["lewis"].InsideStructureID, w.Actors["josiah"].InsideStructureID = "store", "store"
			}},
		{name: "the hand already at the door, the owner out", now: opening, want: LaborStateEnRoute, waiting: true,
			setup: func(w *World) {
				w.Actors["lewis"].InsideStructureID = ""
				w.Actors["lewis"].Pos, _ = effectiveLoiterTile(w, "store")
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := lbWorld()
			o := lbBooking(1, opening)
			w.LaborLedger[1] = o
			if tc.setup != nil {
				tc.setup(w)
			}
			if _, err := EvaluateLaborLedgerSweep(tc.now).Fn(w); err != nil {
				t.Fatal(err)
			}
			if o.State != tc.want || o.EnRouteWaiting != tc.waiting {
				t.Fatalf("state %q waiting %v, want %q %v", o.State, o.EnRouteWaiting, tc.want, tc.waiting)
			}
			if tc.want == LaborStateEnRoute && !o.EnRouteDeadline.Equal(tc.now.Add(LaborEnRouteWaitDefault)) {
				t.Errorf("deadline %v, want half an hour after he sets out (%v)", o.EnRouteDeadline, tc.now)
			}
			if w.Actors["josiah"] != nil && w.Actors["josiah"].Coins != 50 {
				t.Errorf("coins moved: %d", w.Actors["josiah"].Coins)
			}
		})
	}
}

// TestBookedOfferEndsWhenNobodyComes: sent out, met by no one, and void half an hour later.
func TestBookedOfferEndsWhenNobodyComes(t *testing.T) {
	w := lbWorld()
	w.LaborLedger[1] = lbBooking(1, lbAt(17, 9, 0))
	for _, step := range []struct {
		at   time.Time
		want LaborLedgerState
	}{
		{lbAt(17, 9, 0), LaborStateEnRoute},
		{lbAt(17, 9, 29), LaborStateEnRoute},
		{lbAt(17, 9, 30), LaborStateFailedUnavailable},
	} {
		if _, err := EvaluateLaborLedgerSweep(step.at).Fn(w); err != nil {
			t.Fatal(err)
		}
		if got := w.LaborLedger[1].State; got != step.want {
			t.Fatalf("at %v: %q, want %q", step.at, got, step.want)
		}
	}
	if workerBooking(w, "lewis") != nil || workerHasLiveJob(w, "lewis") {
		t.Error("the hand is still bound by a job that ended")
	}
}

// TestBookingIsNoLiveJob: the evening and the night are his own.
func TestBookingIsNoLiveJob(t *testing.T) {
	w := lbWorld()
	w.LaborLedger[1] = lbBooking(1, lbAt(17, 9, 0))
	if workerHasLiveJob(w, "lewis") || workerHiredAt(w, "lewis", "store") || workerEnRouteOffer(w, "lewis") != nil {
		t.Error("a booked job must not hold the worker, nor let him into the shop, before its time")
	}
	if activeLaborBetween(w, "josiah", "lewis", lbEvening) == nil {
		t.Error("the wage of a booked job can still be paid twice by hand")
	}
}

// TestResolveLaborStart: which of the two starts a pair can keep, and what the caller is
// told when it is the other one.
func TestResolveLaborStart(t *testing.T) {
	tomorrow := lbAt(17, 9, 0)
	book := func(at time.Time) func(w *World) {
		return func(w *World) { w.LaborLedger[1] = lbBooking(1, at); w.LaborLedger[1].EmployerID = "hannah" }
	}
	cases := []struct {
		name    string
		start   LaborStart
		at      time.Time
		minutes int
		setup   func(w *World)
		want    time.Time
		refused string // part of the refusal; "" for none
	}{
		{name: "now, shop open", start: LaborStartNow, at: lbEvening},
		{name: "now, shop shut and the owner away", start: LaborStartNow, at: lbAt(16, 21, 30), refused: "workplace is shut"},
		{name: "now, shop shut and the owner in it", start: LaborStartNow, at: lbAt(16, 21, 30),
			setup: func(w *World) { w.Actors["josiah"].InsideStructureID = "store" }},
		{name: "now, the owner stays open late", start: LaborStartNow, at: lbAt(16, 21, 30),
			setup: func(w *World) { until := lbAt(16, 23, 0); w.Actors["josiah"].OpenUntil = &until }},
		{name: "now, closed early for the day", start: LaborStartNow, at: lbEvening, refused: "workplace is shut",
			setup: func(w *World) { until := lbAt(16, 21, 0); w.Actors["josiah"].ClosedUntil = &until }},
		{name: "later, shop open", start: LaborStartNextOpening, at: lbEvening, want: tomorrow},
		{name: "later, shop shut and the owner away", start: LaborStartNextOpening, at: lbAt(16, 23, 0), want: tomorrow},
		{name: "later, before this morning's opening", start: LaborStartNextOpening, at: lbAt(17, 8, 0), want: tomorrow},
		{name: "later, the owner has no shop", start: LaborStartNextOpening, at: lbEvening, refused: "no workplace",
			setup: func(w *World) { w.Actors["josiah"].WorkStructureID = "" }},
		{name: "later, the hand has promised already", start: LaborStartNextOpening, at: lbEvening, refused: "already promised",
			setup: book(tomorrow)},
		{name: "now, done before the booked job", start: LaborStartNow, at: lbAt(16, 12, 0), minutes: 480, setup: book(tomorrow)},
		{name: "now, into the booked job", start: LaborStartNow, at: lbAt(17, 10, 0), minutes: 300, refused: "run into it",
			setup: book(lbAt(17, 15, 29))},
		{name: "now, done in time also after the longest wait", start: LaborStartNow, at: lbAt(17, 10, 0), minutes: 300,
			setup: book(lbAt(17, 15, 30))},
		{name: "now, both in the shop, no wait to count", start: LaborStartNow, at: lbAt(17, 10, 0), minutes: 300,
			setup: func(w *World) {
				book(lbAt(17, 15, 0))(w)
				w.Actors["lewis"].InsideStructureID, w.Actors["josiah"].InsideStructureID = "store", "store"
			}},
		{name: "no word of when", start: "", at: lbEvening, refused: "starts must be"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := lbWorld()
			if tc.setup != nil {
				tc.setup(w)
			}
			minutes := tc.minutes
			if minutes == 0 {
				minutes = MinLaborDurationMinutes
			}
			for _, byWorker := range []bool{true, false} {
				got, err := resolveLaborStart(w, "offer_work", w.Actors["lewis"], w.Actors["josiah"], byWorker, tc.start, minutes, tc.at)
				if tc.refused == "" {
					if err != nil || !got.Equal(tc.want) {
						t.Errorf("byWorker=%v: %v, %v; want %v", byWorker, got, err, tc.want)
					}
				} else if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Errorf("byWorker=%v: error %v, want one with %q", byWorker, err, tc.refused)
				}
			}
		})
	}
}

// TestPromisedHandIsNotSentToSeekWork: in the hours before his booked job he is left alone.
func TestPromisedHandIsNotSentToSeekWork(t *testing.T) {
	w := lbWorld()
	lewis := w.Actors["lewis"]
	at := func(now time.Time) bool {
		return worklessIdleWorkerOnShift(w, lewis, now, now.Hour()*60+now.Minute())
	}
	if !at(lbAt(17, 8, 0)) {
		t.Fatal("fixture: Lewis should be looking for work in the morning")
	}
	w.LaborLedger[1] = lbBooking(1, lbAt(17, 9, 0))
	if at(lbAt(17, 8, 0)) {
		t.Error("an hour before his promised job he is sent to look for another")
	}
	if !at(lbAt(16, 12, 0)) {
		t.Error("the day before he should still look for work")
	}
}

// TestRehydrateKeepsABooking: beside a running job it is kept, two of them are not.
func TestRehydrateKeepsABooking(t *testing.T) {
	until := lbAt(16, 21, 0)
	running := &LaborOffer{ID: 3, WorkerID: "lewis", EmployerID: "josiah", DurationMin: 240, State: LaborStateWorking, WorkingUntil: &until}
	cases := []struct {
		name   string
		loaded []*LaborOffer
		kept   []LaborID
	}{
		{"alone", []*LaborOffer{lbBooking(1, lbAt(17, 9, 0))}, []LaborID{1}},
		{"beside a running job", []*LaborOffer{lbBooking(1, lbAt(17, 9, 0)), running}, []LaborID{1, 3}},
		{"two bookings", []*LaborOffer{lbBooking(1, lbAt(17, 9, 0)), lbBooking(2, lbAt(17, 9, 0))}, nil},
		{"without a start", []*LaborOffer{lbBooking(1, time.Time{})}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := lbWorld()
			w.Actors["lewis"].State = StateLaboring
			rows := map[LaborID]*LaborOffer{}
			for _, o := range tc.loaded {
				rows[o.ID] = CloneLaborOffer(o)
			}
			w.repo.LaborContracts = lbContracts(rows)
			if err := w.rehydrateLaborContractsOnLoad(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(w.LaborLedger) != len(tc.kept) {
				t.Errorf("kept %d, want %v", len(w.LaborLedger), tc.kept)
			}
			for _, id := range tc.kept {
				if w.LaborLedger[id] == nil {
					t.Errorf("contract %d was dropped", id)
				}
			}
		})
	}
}

// lbContracts is a contract store that only loads.
type lbContracts map[LaborID]*LaborOffer

func (c lbContracts) LoadAll(context.Context) (map[LaborID]*LaborOffer, error) { return c, nil }
func (c lbContracts) SaveSnapshot(context.Context, Tx, map[LaborID]*LaborOffer) error {
	return nil
}
