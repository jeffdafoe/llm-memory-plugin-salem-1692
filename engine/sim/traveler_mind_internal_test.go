package sim

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// LLM-1549: who may think, how often, and what the host does with a guest whose mind is
// silent. The letters are the rows of the walk table on the ticket.

const mindTrip = "99999999-0000-4000-8000-000000000009"

// travelerTown is Salem, from which Josiah is away in Beverly, on a lease that was given now.
func travelerTown(t *testing.T) (*World, *Actor) {
	t.Helper()
	w := guestTown(t)
	w.Settings.VillageName, w.Settings.VillageID = "Salem", testSalemID
	w.Settings.TravelerTurnsPerDay = 3
	a := w.Actors["josiah"]
	delete(w.Actors, a.ID)
	a.Away = &AwayRecord{Status: AwayTraveling, Trip: &Trip{ID: mindTrip, VillageID: testBeverlyID, VillageName: "Beverly"}}
	w.AwayActors[a.ID] = a
	w.journeysNow(awayNow).answered[mindTrip] = awayNow
	w.republish()
	return w, a
}

func TestTravelerThinks_WhoMayAsk(t *testing.T) {
	for name, c := range map[string]struct {
		village, trip string
		change        func(*World, *Actor)
		later         time.Duration
		want          error
	}{
		"the village that has him":     {want: nil},
		"another village (M16)":        {village: testIpswichID, want: MindNotHere},
		"another trip (M16)":           {trip: testIpswichID, want: MindNotHere},
		"no lease yet (M3)":            {change: func(w *World, _ *Actor) { delete(w.journeys.answered, mindTrip) }, want: MindNotHere},
		"just before the lease ends":   {later: LeaseTime - time.Second, want: nil},
		"the lease is over":            {later: LeaseTime, want: MindNotHere},
		"called home (M9)":             {change: func(w *World, _ *Actor) { w.journeys.recalled[mindTrip] = true }}, // the fog takes 5 minutes, and he can say farewell
		"he is home (M8)":              {change: func(w *World, a *Actor) { delete(w.AwayActors, a.ID); a.Away = nil; w.Actors[a.ID] = a }, want: MindNotHere},
		"a player (M25)":               {change: func(_ *World, a *Actor) { a.Kind, a.LLMAgent, a.LoginUsername = KindPC, "", "jeff" }, want: MindNotHere},
		"a player with an agent (M25)": {change: func(_ *World, a *Actor) { a.Kind = KindPC }, want: MindNotHere},
		"somebody without an agent":    {change: func(_ *World, a *Actor) { a.LLMAgent = "" }, want: MindNotHere},
		"the owner gives no turns":     {change: func(w *World, _ *Actor) { w.Settings.TravelerTurnsPerDay = 0 }, want: MindNoTurns},
	} {
		t.Run(name, func(t *testing.T) {
			w, a := travelerTown(t)
			if c.change != nil {
				c.change(w, a)
			}
			village, trip := testBeverlyID, mindTrip
			if c.village != "" {
				village = c.village
			}
			if c.trip != "" {
				trip = c.trip
			}
			res, err := TravelerThinks(village, trip, "turn", false, awayNow.Add(c.later)).Fn(w)
			if !errors.Is(err, c.want) {
				t.Fatalf("%v, want %v", err, c.want)
			}
			if err != nil {
				return
			}
			who := res.(TravelerMind)
			if who.ID != "josiah" || who.Self.DisplayName != "Josiah Thorne" || who.Village != "Beverly" || who.Snap.Actors["josiah"] != who.Self {
				t.Errorf("%+v", who)
			}
			if w.Published().Actors["josiah"] != nil {
				t.Error("he is in the published snapshot, and he is away")
			}
		})
	}
}

func TestTravelerThinks_HowOften(t *testing.T) { // M10, M17
	w, a := travelerTown(t)
	now := awayNow
	ask := func(turn string, results bool) error {
		_, err := TravelerThinks(testBeverlyID, mindTrip, turn, results, now).Fn(w)
		return err
	}
	for i := range maxCallsPerTurn {
		if err := ask("one", false); err != nil {
			t.Fatalf("call %d of a turn: %v", i+1, err)
		}
	}
	if err := ask("one", false); !errors.Is(err, MindNoTurns) {
		t.Errorf("one call too many in a turn: %v", err)
	}
	for _, turn := range []string{"two", "three"} {
		if err := ask(turn, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := ask("four", false); !errors.Is(err, MindNoTurns) {
		t.Errorf("a turn too many: %v", err)
	}
	if err := ask("four", true); err != nil {
		t.Errorf("what his tools said costs nothing: %v", err)
	}
	if err := ask("three", false); err != nil {
		t.Errorf("the last turn goes on: %v", err)
	}

	// The next trip of the same day goes on with the count, and the next day begins it again.
	a.Away.Trip.ID = testIpswichID
	w.journeys.answered[testIpswichID] = now
	if _, err := TravelerThinks(testBeverlyID, testIpswichID, "three", false, now).Fn(w); !errors.Is(err, MindNoTurns) {
		t.Errorf("another trip on the same day: %v", err)
	}
	tomorrow := *w.Published()
	tomorrow.LocalDateUTC = tomorrow.LocalDateUTC.AddDate(0, 0, 1)
	w.published.Store(&tomorrow)
	if _, err := TravelerThinks(testBeverlyID, testIpswichID, "five", false, now).Fn(w); err != nil {
		t.Errorf("on the next day: %v", err)
	}
}

// The others who share his agent at home have to wait as if he were here, and he for them.
func TestTravelerThinks_SharesThePaceOfHisAgent(t *testing.T) {
	w, _ := travelerTown(t)
	w.SetAgentRateLimits(map[string]AgentRateLimit{VendorAgentName: {Cap: 1, Window: time.Minute}})
	ask := func(turn string, at time.Time) error {
		_, err := TravelerThinks(testBeverlyID, mindTrip, turn, false, at).Fn(w)
		return err
	}
	if err := ask("one", awayNow); err != nil {
		t.Fatal(err)
	}
	if checkAgentRateGate(w, VendorAgentName, awayNow) {
		t.Error("his turn does not count for the others")
	}
	if err := ask("two", awayNow); !errors.Is(err, MindLater) {
		t.Errorf("%v", err)
	}
	if err := ask("one", awayNow); err != nil {
		t.Errorf("a turn that has begun goes on: %v", err)
	}
	if err := ask("two", awayNow.Add(2*time.Minute)); err != nil {
		t.Error(err)
	}
	if used := w.journeys.turns["josiah"].used; used != 2 {
		t.Errorf("%d turns are used, and one of three was refused", used)
	}
}

func TestSilentMind(t *testing.T) {
	failed := TickResult{TerminalStatus: TickStatusFailedBeforeRender, LLMErrorClass: "transport"}
	town := func(t *testing.T) (*World, *Actor, time.Time) {
		w, a, now := visitTown(t, 2)
		w.journeysNow(now)
		return w, a, now
	}
	calledHome := func(w *World, a *Actor) bool { _, ok := w.journeys.leaving[a.guestKey()]; return ok }

	t.Run("he is asked again at a slower pace, and goes home after an hour", func(t *testing.T) {
		w, a, now := town(t)
		began := now
		for i, want := range []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 5 * time.Minute, 5 * time.Minute} {
			w.noteGuestMind(a, failed, now)
			if got := w.guestMindWait(a, now).Sub(now); got != want {
				t.Errorf("after failure %d he waits %s, want %s", i+1, got, want)
			}
			now = now.Add(want)
			if !w.guestMindWait(a, now).IsZero() {
				t.Errorf("after failure %d he waits for ever", i+1)
			}
		}
		for ; now.Sub(began) < silentMind; now = now.Add(5 * time.Minute) {
			w.noteGuestMind(a, failed, now)
			if calledHome(w, a) {
				t.Fatalf("he goes home after %s", now.Sub(began))
			}
		}
		w.noteGuestMind(a, failed, now)
		if fog := w.journeys.fogs[a.ID]; !calledHome(w, a) || !fog.Closes.Equal(now.Add(fogTime)) {
			t.Errorf("after %s the fog has not come for him: %+v", now.Sub(began), fog)
		}
	})
	t.Run("one answer, and it begins again", func(t *testing.T) {
		w, a, now := town(t)
		for i := range 24 { // two hours
			if i == 11 {
				w.noteGuestMind(a, TickResult{ModelAnswered: true, TerminalStatus: TickStatusSuccess}, now)
				if !w.guestMindWait(a, now).IsZero() {
					t.Error("he waits, and his mind has answered")
				}
			} else {
				w.noteGuestMind(a, failed, now)
			}
			if i < 23 && calledHome(w, a) {
				t.Fatalf("he goes home at try %d", i)
			}
			now = now.Add(5 * time.Minute)
		}
	})
	t.Run("a night in between does not count (M24)", func(t *testing.T) {
		w, a, now := town(t)
		w.noteGuestMind(a, failed, now)
		w.noteGuestMind(a, failed, now.Add(10*time.Hour))
		if calledHome(w, a) {
			t.Error("he goes home for two failures")
		}
	})
	t.Run("no failure of his mind", func(t *testing.T) {
		w, a, now := town(t)
		w.noteGuestMind(a, TickResult{TerminalStatus: TickStatusSkipped}, now)
		w.noteGuestMind(a, TickResult{TerminalStatus: TickStatusStale}, now)
		w.noteGuestMind(a, TickResult{TerminalStatus: TickStatusShutdown, LLMErrorClass: "context_cancelled"}, now)
		resident := &Actor{ID: "x", Kind: KindNPCShared}
		w.noteGuestMind(resident, failed, now)
		player := &Actor{ID: "y", Kind: KindPC, Guest: a.Guest}
		w.noteGuestMind(player, failed, now)
		if len(w.journeys.silent) != 0 {
			t.Errorf("%+v", w.journeys.silent)
		}
	})
}

// The evaluator does not wake him while his mind is silent, not even with a forced warrant,
// and his turns have a lane of their own.
func TestSilentMind_TheEvaluator(t *testing.T) {
	w, a, now := visitTown(t, 1)
	w.journeysNow(now)
	w.tickAdmission = alwaysAdmit{}
	var lanes []TickLane
	w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
		if due, ok := evt.(*ReactorTickDue); ok && due.ActorID == a.ID {
			lanes = append(lanes, due.Lane)
		}
	}))
	w.noteGuestMind(a, TickResult{TerminalStatus: TickStatusFailedBeforeRender, LLMErrorClass: "transport"}, now)
	if !tryStampWarrant(w, a, WarrantMeta{TriggerActorID: a.ID, Reason: GuestPaceWarrantReason{}, Force: true}, now) {
		t.Fatal("no warrant")
	}
	awayDo(t, w, EvaluateReactors(now.Add(20*time.Second)))
	if len(lanes) != 0 || a.WarrantDueAt == nil || !a.WarrantDueAt.Equal(now.Add(firstMindWait)) {
		t.Errorf("woken %d times, due at %v", len(lanes), a.WarrantDueAt)
	}
	awayDo(t, w, EvaluateReactors(now.Add(firstMindWait+time.Second)))
	if len(lanes) != 1 || lanes[0] != TickLaneGuest || !strings.Contains(lanes[0].String(), "guest") {
		t.Errorf("%v", lanes)
	}
}
