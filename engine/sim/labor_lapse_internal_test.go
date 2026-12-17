package sim

import (
	"strings"
	"testing"
	"time"
)

// labor_lapse_internal_test.go — LLM-1352: what became of a promised job that never began,
// and what each of the two is told, remembers and has on record. Josiah and Lewis as in
// labor_booking_internal_test.go.

// lapsesOf collects the lapses the world emits.
func lapsesOf(w *World) *[]*LaborResolved {
	var got []*LaborResolved
	w.Subscribe(SubscriberFunc(func(_ *World, evt Event) {
		if res, ok := evt.(*LaborResolved); ok && res.Lapse != nil {
			got = append(got, res)
		}
	}))
	return &got
}

func TestUnkeptBookingSaysWhoWasMissing(t *testing.T) {
	opening := lbAt(17, 9, 0)
	inStore := func(ids ...ActorID) func(w *World) {
		return func(w *World) {
			for _, id := range ids {
				w.Actors[id].InsideStructureID = "store"
			}
		}
	}
	cases := []struct {
		name  string
		setup func(w *World) // before the sweep at `now`
		now   time.Time
		state LaborLedgerState
		want  BookingLapse
		hand  string // the worker's line, without its tail
		owner string // the owner's
	}{
		{name: "the hand did not come", state: LaborStateEnRoute, now: lbAt(17, 9, 30), setup: inStore("josiah"),
			want:  BookingLapse{Outcome: BookingHandAbsent},
			hand:  "You had promised to work for Josiah Thorne at the store, but you did not come",
			owner: "Lewis Walker had promised to work for you at the store, but Lewis Walker did not come"},
		{name: "the hand lay asleep all day", state: LaborStateBooked, now: lbAt(17, 17, 1),
			setup: func(w *World) { w.Actors["lewis"].State = StateSleeping },
			want:  BookingLapse{Outcome: BookingHandAbsent, Why: "asleep"},
			hand:  "You had promised to work for Josiah Thorne at the store, but you did not come, being asleep",
			owner: "Lewis Walker had promised to work for you at the store, but Lewis Walker did not come, being asleep"},
		{name: "the owner did not come", state: LaborStateEnRoute, now: lbAt(17, 9, 30),
			setup: func(w *World) { w.LaborLedger[1].EnRouteWaiting = true },
			want:  BookingLapse{Outcome: BookingOwnerAbsent},
			hand:  "You had promised to work for Josiah Thorne at the store, but Josiah Thorne was not there when it was to begin",
			owner: "Lewis Walker had promised to work for you at the store, but you were not there when it was to begin"},
		{name: "the owner overslept", state: LaborStateEnRoute, now: lbAt(17, 9, 30),
			setup: func(w *World) {
				w.LaborLedger[1].EnRouteWaiting = true
				w.Actors["josiah"].State = StateSleeping
			},
			want:  BookingLapse{Outcome: BookingOwnerAbsent, Why: "asleep"},
			hand:  "You had promised to work for Josiah Thorne at the store, but Josiah Thorne was not there when it was to begin, being asleep",
			owner: "Lewis Walker had promised to work for you at the store, but you were not there when it was to begin, being asleep"},
		{name: "neither came", state: LaborStateEnRoute, now: lbAt(17, 9, 30),
			want:  BookingLapse{Outcome: BookingBothAbsent},
			hand:  "You had promised to work for Josiah Thorne at the store, but neither of the two came",
			owner: "Lewis Walker had promised to work for you at the store, but neither of the two came"},
		{name: "they missed each other", state: LaborStateEnRoute, now: lbAt(17, 9, 30),
			setup: func(w *World) {
				w.LaborLedger[1].EnRouteWaiting = true
				inStore("josiah")(w)
			},
			want:  BookingLapse{Outcome: BookingMissed},
			hand:  "You had promised to work for Josiah Thorne at the store, but the two missed each other there",
			owner: "Lewis Walker had promised to work for you at the store, but the two missed each other there"},
		{name: "the owner cannot pay", state: LaborStateBooked, now: opening,
			setup: func(w *World) {
				inStore("josiah", "lewis")(w)
				w.Actors["josiah"].Coins = 9
			},
			want:  BookingLapse{Outcome: BookingOwnerCannotPay, Payment: "10 coins"},
			hand:  "You had promised to work for Josiah Thorne at the store, but when it was to begin Josiah Thorne could not pay the 10 coins agreed",
			owner: "Lewis Walker had promised to work for you at the store, but when it was to begin you could not pay the 10 coins agreed"},
		{name: "the hand has left the village", state: LaborStateBooked, now: lbEvening,
			setup: func(w *World) { delete(w.Actors, "lewis") },
			want:  BookingLapse{Outcome: BookingPartyGone, By: LaborRoleWorker},
			owner: "The hand you took on had promised to work for you at the store, but the hand you took on left the village before it"},
		{name: "the owner has left the village", state: LaborStateBooked, now: lbEvening,
			setup: func(w *World) { delete(w.Actors, "josiah") },
			want:  BookingLapse{Outcome: BookingPartyGone, By: LaborRoleEmployer},
			hand:  "You had promised to work for your employer at the workplace, but your employer left the village before it"},
		{name: "the owner keeps the shop no more", state: LaborStateBooked, now: lbEvening,
			setup: func(w *World) { w.Actors["josiah"].WorkStructureID = "" },
			want:  BookingLapse{Outcome: BookingNoWorkplace},
			hand:  "You had promised to work for Josiah Thorne at the workplace, but Josiah Thorne kept no workplace there any more",
			owner: "Lewis Walker had promised to work for you at the workplace, but you kept no workplace there any more"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := lbWorld()
			got := lapsesOf(w)
			o := lbBooking(1, opening)
			o.State = tc.state
			if tc.state == LaborStateEnRoute {
				o.EnRouteDeadline = opening.Add(LaborEnRouteWaitDefault)
			}
			w.LaborLedger[1] = o
			if tc.setup != nil {
				tc.setup(w)
			}
			if _, err := EvaluateLaborLedgerSweep(tc.now).Fn(w); err != nil {
				t.Fatal(err)
			}
			if len(*got) != 1 || o.State != LaborStateFailedUnavailable {
				t.Fatalf("%d lapses, state %q; want one, failed_unavailable", len(*got), o.State)
			}
			lapse := *(*got)[0].Lapse
			lapse.Place = ""
			if lapse != tc.want {
				t.Errorf("lapse = %+v, want %+v", lapse, tc.want)
			}
			lines := map[string]string{}
			for _, p := range laborLapseParties(w, (*got)[0]) {
				lines[p.role] = strings.TrimSuffix(p.text, ". The work never began, and nothing is owed for it.")
			}
			if lines[LaborRoleWorker] != tc.hand || lines[LaborRoleEmployer] != tc.owner {
				t.Errorf("lines:\n%q\n%q\nwant\n%q\n%q", lines[LaborRoleWorker], lines[LaborRoleEmployer], tc.hand, tc.owner)
			}
			if a := w.Actors["josiah"]; a != nil && a.Coins != 50 && a.Coins != 9 {
				t.Errorf("coins moved: %d", a.Coins)
			}
		})
	}
}

// TestJobForNowStillEndsInSilence: only a promised job is told of.
func TestJobForNowStillEndsInSilence(t *testing.T) {
	w := lbWorld()
	got := lapsesOf(w)
	w.LaborLedger[1] = lrEnRouteOffer(1, "lewis", "josiah", lbEvening)
	if _, err := EvaluateLaborLedgerSweep(lbEvening.Add(time.Hour)).Fn(w); err != nil {
		t.Fatal(err)
	}
	if w.LaborLedger[1].State != LaborStateFailedUnavailable || len(*got) != 0 {
		t.Errorf("state %q, %d lapses; want void and none", w.LaborLedger[1].State, len(*got))
	}
}

// TestCallOffWork: to the other's face, and only before the work has been set out for.
func TestCallOffWork(t *testing.T) {
	together := func(w *World) {
		w.Actors["lewis"].CurrentHuddleID, w.Actors["josiah"].CurrentHuddleID = "h1", "h1"
	}
	cases := []struct {
		name    string
		caller  ActorID
		setup   func(w *World)
		refused string
	}{
		{name: "the hand, with the owner", caller: "lewis", setup: together},
		{name: "the owner, with the hand", caller: "josiah", setup: together},
		{name: "alone", caller: "lewis", refused: "not in your conversation"},
		{name: "in another conversation", caller: "lewis", refused: "not in your conversation",
			setup: func(w *World) { together(w); w.Actors["josiah"].CurrentHuddleID = "h2" }},
		{name: "somebody else", caller: "hannah", refused: "no promised work",
			setup: func(w *World) { together(w); w.Actors["hannah"] = lrActor("hannah", "inn", "tavern") }},
		{name: "already on the way", caller: "lewis", refused: "nothing to call off",
			setup: func(w *World) { together(w); w.LaborLedger[1].State = LaborStateEnRoute }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := lbWorld()
			got := lapsesOf(w)
			w.LaborLedger[1] = lbBooking(1, lbAt(17, 9, 0))
			if tc.setup != nil {
				tc.setup(w)
			}
			before := w.LaborLedger[1].State
			_, err := CallOffWork(tc.caller, 1, lbEvening).Fn(w)
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) || w.LaborLedger[1].State != before {
					t.Errorf("error %v, state %q; want %q and no change", err, w.LaborLedger[1].State, tc.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			role := LaborRoleWorker
			if tc.caller == "josiah" {
				role = LaborRoleEmployer
			}
			if w.LaborLedger[1].State != LaborStateCalledOff || len(*got) != 1 || (*got)[0].Lapse.Outcome != BookingCalledOff || (*got)[0].Lapse.By != role {
				t.Fatalf("state %q, lapses %+v", w.LaborLedger[1].State, *got)
			}
			if workerBooking(w, "lewis") != nil {
				t.Error("the hand is still bound")
			}
		})
	}
}

// TestLapseIsToldRememberedAndRecorded: the three places one lapse reaches, for both, and
// that the one who called it off is not told what he knows.
func TestLapseIsToldRememberedAndRecorded(t *testing.T) {
	for _, calledOff := range []bool{false, true} {
		w, sink := courtRoomWorld(t)
		actor := func(id ActorID, name string) *Actor {
			return addCourtActor(w, &Actor{ID: id, DisplayName: name, Kind: KindNPCShared, Coins: 50}, false)
		}
		lewis, josiah := actor("lewis", "Lewis Walker"), actor("josiah", "Josiah Thorne")
		w.Subscribe(SubscriberFunc(func(w *World, evt Event) {
			if res, ok := evt.(*LaborResolved); ok {
				RecordLaborLapseNotices(w, res)
				RecordLaborLapseNotices(w, res) // a doubled subscriber tells nobody twice
				RecordLaborLapse(w, res)
			}
		}))
		start := len(sink.rows)
		offer := lbBooking(1, lbAt(17, 9, 0))
		w.LaborLedger[1] = offer
		lapse := BookingLapse{Outcome: BookingHandAbsent, Why: "asleep", Place: "the General Store"}
		if calledOff {
			lapse = BookingLapse{Outcome: BookingCalledOff, By: LaborRoleWorker, Place: "the General Store"}
		}
		lapseBooking(w, offer, lapse, courtNoon)

		wantLewis := 1
		if calledOff {
			wantLewis = 0
		}
		if len(lewis.Notices) != wantLewis || len(josiah.Notices) != 1 {
			t.Errorf("calledOff=%v: notices lewis %d josiah %d, want %d and 1", calledOff, len(lewis.Notices), len(josiah.Notices), wantLewis)
		}
		fact := func(a *Actor, about ActorID) string {
			if r := a.Relationships[about]; r != nil && len(r.SalientFacts) > 0 {
				return r.SalientFacts[len(r.SalientFacts)-1].Text
			}
			return ""
		}
		if got := fact(josiah, "lewis"); !strings.HasPrefix(got, "Lewis Walker had promised to work for me at the General Store, ") {
			t.Errorf("calledOff=%v: Josiah remembers %q", calledOff, got)
		}
		if got := fact(lewis, "josiah"); !strings.HasPrefix(got, "I had promised to work for Josiah Thorne at the General Store, ") {
			t.Errorf("calledOff=%v: Lewis remembers %q", calledOff, got)
		}
		rows := sink.rows[start:]
		if len(rows) != 2 {
			t.Fatalf("calledOff=%v: %d rows, want one for each", calledOff, len(rows))
		}
		for _, r := range rows {
			if r.ActionType != ActionTypeLaborLapsed || r.HuddleID != "" || r.Payload["counterparty_actor_id"] == nil ||
				r.Payload["outcome"] != string(lapse.Outcome) || r.Payload["text"] == "" {
				t.Errorf("calledOff=%v: row %+v", calledOff, r)
			}
		}
	}
}
