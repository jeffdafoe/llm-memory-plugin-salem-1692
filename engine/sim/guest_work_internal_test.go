package sim

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// guest_work_internal_test.go — LLM-1637: the free day of a guest, when he can be hired, and
// how often he is woken when nothing changes.

func TestGuestFreeDay(t *testing.T) {
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC) }
	mark := func(leaves int) *GuestMark {
		return &GuestMark{Visit: GuestVisit{Since: at(29, 16, 0), LeavesOn: at(leaves, 7, 0)}}
	}
	for name, c := range map[string]struct {
		mark *GuestMark
		now  time.Time
		want bool
	}{
		"the evening he comes":         {mark(31), at(29, 23, 59), false},
		"midnight":                     {mark(31), at(30, 0, 0), true},
		"noon":                         {mark(31), at(30, 12, 0), true},
		"the last minute of it":        {mark(31), at(30, 23, 59), true},
		"the night before he goes":     {mark(31), at(31, 0, 0), false},
		"the morning he goes":          {mark(31), at(31, 7, 0), false},
		"he has stayed too long":       {mark(31), at(32, 9, 0), false},
		"one night, the next morning":  {mark(30), at(30, 6, 0), false},
		"three nights, the second day": {mark(32), at(31, 9, 0), true},
		"somebody who lives here":      {nil, at(30, 12, 0), false},
		"a guest without dates":        {&GuestMark{}, at(30, 12, 0), false},
	} {
		if got := c.mark.FreeDay(c.now, time.UTC); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	// The dates are those of the village: 23:00 there is the next day in UTC.
	boston := time.FixedZone("village", -5*60*60)
	if mark(31).FreeDay(at(30, 4, 0), boston) || !mark(31).FreeDay(at(31, 4, 0), boston) {
		t.Error("the day is not counted in village time")
	}
}

// guestAndKeeper has a guest for so many nights in a talk with John Ellis, who keeps the store
// from 9 to 21, inside it.
func guestAndKeeper(t *testing.T, nights int) (*World, *Actor) {
	t.Helper()
	w, a, now := visitTown(t, nights)
	john := &Actor{ID: "john", Kind: KindNPCShared, DisplayName: "John Ellis", State: StateIdle, Coins: 50, WorkStructureID: "store",
		ScheduleStartMin: lrIntp(lbOpens), ScheduleEndMin: lrIntp(lbCloses)}
	w.Actors["john"] = john
	for _, p := range []*Actor{john, a} {
		setActorInsideStructure(w, p, "store")
		p.CurrentHuddleID = "hud"
	}
	w.Huddles = map[HuddleID]*Huddle{"hud": {ID: "hud", Members: map[ActorID]struct{}{"john": {}, a.ID: {}}}}
	w.Scenes = map[SceneID]*Scene{"sc": {ID: "sc", OriginAt: now, Bound: NewUnboundedBound(), Huddles: map[HuddleID]struct{}{"hud": {}}}}
	w.LaborLedger = map[LaborID]*LaborOffer{}
	RebuildIndicesForTest(w)
	return w, a
}

// Both ways to a job, at each hour of a visit. He is hired on a free day only, and only for
// work that is done before his last morning (7 o'clock).
func TestGuestForHire(t *testing.T) {
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC) }
	for name, c := range map[string]struct {
		nights, minutes int
		now             time.Time
		start           LaborStart
		change          func(*Actor)
		refused         string // "" when the offer stands
	}{
		"the day he comes":                    {2, 240, at(29, 17, 0), LaborStartNow, nil, "taken on as a worker"},
		"one night, the morning after":        {1, 240, at(30, 9, 0), LaborStartNow, nil, "taken on as a worker"},
		"his free day":                        {2, 480, at(30, 9, 0), LaborStartNow, nil, ""},
		"his free day, shop not open yet":     {2, 480, at(30, 8, 0), LaborStartNextOpening, nil, ""},
		"for the morning on which he goes":    {2, 240, at(30, 12, 0), LaborStartNextOpening, nil, "tomorrow at 7 in the morning"},
		"for the next of two free days":       {3, 240, at(30, 12, 0), LaborStartNextOpening, nil, ""},
		"late, done by the morning":           {2, 420, at(30, 23, 30), LaborStartNow, nil, ""},
		"late, a minute into the morning":     {2, 421, at(30, 23, 30), LaborStartNow, nil, "tomorrow at 7 in the morning"},
		"the morning on which he goes":        {2, 240, at(31, 9, 0), LaborStartNow, nil, "taken on as a worker"},
		"a guest whom a player leads":         {2, 240, at(30, 9, 0), LaborStartNow, func(a *Actor) { a.Kind = KindPC }, "taken on as a worker"},
		"a villager who is not for hire":      {2, 240, at(30, 9, 0), LaborStartNow, func(a *Actor) { a.Guest = nil }, "taken on as a worker"},
		"a villager who is, for tomorrow too": {2, 240, at(30, 12, 0), LaborStartNextOpening, func(a *Actor) { a.Guest, a.Attributes = nil, map[string][]byte{AttrWorker: nil} }, ""},
	} {
		for _, asks := range []string{"the keeper", "the guest"} {
			w, a := guestAndKeeper(t, c.nights)
			if c.change != nil {
				c.change(a)
			}
			john := "John Ellis of Beverly" // as a guest calls him
			if a.Guest == nil {
				john = "John Ellis"
			}
			job := OfferWorkStarting("john", a.DisplayName, 8, nil, c.minutes, c.start, c.now)
			if asks == "the guest" {
				job = SolicitWorkStarting(a.ID, john, 8, nil, c.minutes, c.start, c.now)
			}
			_, err := job.Fn(w)
			switch {
			case c.refused == "" && err != nil:
				t.Errorf("%s, %s asks: %v", name, asks, err)
			case c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)):
				t.Errorf("%s, %s asks: %v, want a refusal with %q", name, asks, err, c.refused)
			case c.refused == "" != (len(w.LaborLedger) == 1):
				t.Errorf("%s, %s asks: %d offers", name, asks, len(w.LaborLedger))
			}
		}
	}
}

// He is not made a worker by it: that would give him a shift, the town's repairs and the call
// to go from shop to shop.
func TestGuestForHire_IsNoWorker(t *testing.T) {
	w, a := guestAndKeeper(t, 2)
	free := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	if !actorForHire(w, a, free) || actorIsWorker(a) || actorOnShift(w, a, 10*60) || seekWorkEligible(w, a, free, 10*60) {
		t.Error("a guest on his free day is a worker of the village")
	}
}

// The pace of a guest who stands still slows down to one turn in half an hour, and is quick
// again as soon as something changes that he could wait for.
func TestGuestPaceSlowsDown(t *testing.T) {
	free := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	goingHome := 0  // turns that say that his last morning has come
	silent := false // his mind at home does not answer
	// run counts the turns of three hours.
	run := func(change func(w *World, a *Actor, now time.Time)) (turns []time.Duration) {
		w, a, _ := visitTown(t, 2)
		w.LoadedAt = free.Add(-time.Hour)
		w.Settings.StaleWakeDecayBase, w.tickAdmission = time.Minute, alwaysAdmit{}
		joanna := &Actor{ID: "joanna", Kind: KindNPCShared, DisplayName: "Joanna Emery", State: StateSleeping, WorkStructureID: "tavern"}
		w.Actors["joanna"] = joanna
		setActorInsideStructure(w, joanna, "tavern")
		w.VillageObjects["tavern"].Tags = append(w.VillageObjects["tavern"].Tags, VisitorTagTavern)
		w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
			if e, ok := evt.(*ReactorTickDue); ok && e.ActorID == a.ID {
				turns = append(turns, e.EmittedAt.Sub(free))
				if slices.ContainsFunc(e.Warrants, func(m WarrantMeta) bool { return m.Reason == GuestPaceWarrantReason{GoingHome: true} }) {
					goingHome++
				}
			}
		}))
		for now := free; now.Before(free.Add(3 * time.Hour)); now = now.Add(15 * time.Second) {
			change(w, a, now)
			awayDo(t, w, TickVisitorCascade(VisitorTickInputs{Now: now}))
			awayDo(t, w, EvaluateReactors(now))
			if silent && a.TickInFlight {
				w.noteGuestMind(a, TickResult{TerminalStatus: TickStatusFailedBeforeRender, LLMErrorClass: "transport"}, now)
			}
			a.TickInFlight = false
		}
		return turns
	}
	still := run(func(*World, *Actor, time.Time) {})
	if len(still) < 6 || len(still) > 10 {
		t.Fatalf("three hours without a change have %d turns: %v", len(still), still)
	}
	if last := still[len(still)-1] - still[len(still)-2]; last < 30*time.Minute || last > 32*time.Minute {
		t.Errorf("the last wait is %v", last)
	}
	busy := run(func(_ *World, a *Actor, now time.Time) { a.Coins = int(now.Sub(free) / time.Minute) })
	if len(busy) < 30 {
		t.Errorf("three hours with a change each minute have %d turns", len(busy))
	}
	opens := 2*time.Hour + 20*time.Minute
	open := run(func(w *World, _ *Actor, now time.Time) {
		if now.Sub(free) >= opens {
			w.Actors["joanna"].State = StateIdle
		}
	})
	if !slices.ContainsFunc(open, func(at time.Duration) bool { return at >= opens && at < opens+2*time.Minute }) {
		t.Errorf("the Tavern opens at %v, and his turns are at %v", opens, open)
	}

	if goingHome != 0 {
		t.Errorf("%d turns on his free day say that he goes home", goingHome)
	}

	// He stands awake before dawn, and his pace is at its slowest when his last morning comes.
	free = time.Date(2026, 12, 31, 4, 40, 0, 0, time.UTC)
	morning := 2*time.Hour + 20*time.Minute
	last := run(func(*World, *Actor, time.Time) {})
	if !slices.ContainsFunc(last, func(at time.Duration) bool {
		return at >= morning && at < morning+DefaultVisitorPaceInterval+time.Minute
	}) || goingHome == 0 {
		t.Errorf("dawn is at %v, and his turns are at %v, %d of them about the way home", morning, last, goingHome)
	}
	free = time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

	// A turn that he did not get to think about does not slow him down, or he would hear of it
	// late when his mind is back.
	silent = true
	tries := run(func(*World, *Actor, time.Time) {})
	if hour := slices.IndexFunc(tries, func(at time.Duration) bool { return at > time.Hour }); hour >= 0 {
		tries = tries[:hour]
	}
	if len(tries) < 10 {
		t.Errorf("an hour of a silent mind has %d tries: %v", len(tries), tries)
	}
}

// A job of his ends on his last morning at the latest, also when it was answered late or
// began late.
func TestGuestJobEndsBeforeHeLeaves(t *testing.T) {
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC) }
	for name, c := range map[string]struct {
		starts  time.Time
		minutes int
		guest   bool
		want    time.Time
	}{
		"done in time":         {at(30, 22, 0), 480, true, at(31, 6, 0)},
		"done to the minute":   {at(30, 23, 0), 480, true, at(31, 7, 0)},
		"it would be too long": {at(30, 23, 30), 480, true, at(31, 7, 0)},
		"a villager":           {at(30, 23, 30), 480, false, at(31, 7, 30)},
	} {
		w, a := guestAndKeeper(t, 2)
		if !c.guest {
			a.Guest = nil
		}
		w.Actors["john"].ScheduleStartMin, w.Actors["john"].ScheduleEndMin = lrIntp(20*60), lrIntp(12*60)
		o := &LaborOffer{ID: 1, WorkerID: a.ID, EmployerID: "john", Reward: 8, DurationMin: c.minutes, State: LaborStatePending}
		startLaborWork(w, o, a, w.Actors["john"], c.starts)
		if !o.WorkingUntil.Equal(c.want) || !a.LaboringUntil.Equal(c.want) {
			t.Errorf("%s: he works until %v and %v, want %v", name, o.WorkingUntil, a.LaboringUntil, c.want)
		}
		if !c.guest {
			continue
		}
		// It is settled at that time, and he is free to go.
		w.LaborLedger[1] = o
		awayDo(t, w, EvaluateLaborLedgerSweep(c.want))
		if a.State != StateIdle || a.Coins != 48 || o.State != LaborStateCompleted {
			t.Errorf("%s: at the end he is %q with %d coins, the job %q", name, a.State, a.Coins, o.State)
		}
	}

	// The shop is open from 20 to 12, so a promised job could begin at 8 on his last morning.
	w, a := guestAndKeeper(t, 2)
	john := w.Actors["john"]
	john.ScheduleStartMin, john.ScheduleEndMin = lrIntp(20*60), lrIntp(12*60)
	if got := bookingLatestStart(w, a, john, at(30, 20, 0)); !got.Equal(at(31, 3, 0)) {
		t.Errorf("a promised job may begin until %v", got)
	}
	a.Guest = nil
	if got := bookingLatestStart(w, a, john, at(30, 20, 0)); !got.Equal(at(31, 8, 0)) {
		t.Errorf("a villager's promised job may begin until %v", got)
	}
}
