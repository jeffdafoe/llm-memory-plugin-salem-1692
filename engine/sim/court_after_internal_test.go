package sim

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

// court_after_internal_test.go — LLM-1327, the minutes after the Magistrate has left.

// courtIsOver is the Meeting House at courtNoon, from which he has just gone. John Ellis
// was a party to the matter he ruled on.
func courtIsOver(t *testing.T, more ...*Actor) *World {
	t.Helper()
	w, _ := courtRoomWorld(t)
	for _, a := range more {
		addCourtActor(w, a, true)
	}
	mustCourt(t, w, EnterCourt(courtNoon.Add(-time.Minute)))
	w.CourtCases = map[CourtCaseID]*CourtCase{"case-1": {ID: "case-1", FiledByID: "nobody", Parties: []CourtParty{{ActorID: "john"}}, Status: CourtCaseStatusPending}}
	w.courtRoom.Cases = []CourtCaseID{"case-1"}
	clearWarrants(w)
	mustCourt(t, w, LeaveCourt(courtNoon))
	return w
}

// news lists, in order, who has been woken with the news that he has left.
func (w *World) courtNews(from time.Time, long time.Duration) (out []string) {
	seen := map[ActorID]bool{}
	for now := from; now.Before(from.Add(long)); now = now.Add(2 * time.Second) {
		evaluateFamiliars(w, now)
		for _, id := range []ActorID{"elizabeth", "gideon", "john", "anne", "tom", "lewis"} {
			a := w.Actors[id]
			if a == nil || seen[id] || !slices.ContainsFunc(a.Warrants, func(m WarrantMeta) bool {
				r, ok := m.Reason.(CourtCallWarrantReason)
				return ok && r.Left
			}) {
				continue
			}
			seen[id] = true
			out = append(out, fmt.Sprintf("%s %v", id, now.Sub(from)))
		}
	}
	return out
}

// His going wakes nobody. Then they get their turns one after the other, those whom the
// matter concerns first.
func TestAfterCourtOneAfterTheOther(t *testing.T) {
	w := courtIsOver(t)
	if got := warranted(w); got != "" {
		t.Fatalf("woken as he goes: %q", got)
	}
	if got := w.courtNews(courtNoon, 2*time.Minute); !slices.Equal(got, []string{"john 0s", "elizabeth 16s", "gideon 32s"}) {
		t.Errorf("the turns: %v", got)
	}
	clearWarrants(w)
	if got := w.courtNews(courtNoon.Add(2*time.Minute), 7*time.Minute); len(got) != 0 {
		t.Errorf("a second turn: %v", got)
	}
}

func TestAfterCourtWhoIsLeftOut(t *testing.T) {
	asleep := courtNoon.Add(8 * time.Hour)
	w := courtIsOver(t,
		&Actor{ID: "tom", DisplayName: "Tom", Kind: KindNPCShared, SleepingUntil: &asleep},
		&Actor{ID: "lewis", DisplayName: "Lewis Walker", Kind: KindNPCShared})
	w.Actors["tom"].State = StateSleeping
	// Elizabeth is told something and has her turn. Lewis walks out.
	noteCourtTurn(w, w.Actors["elizabeth"], nil, courtNoon.Add(time.Second))
	setActorInsideStructure(w, w.Actors["lewis"], "")
	if got := w.courtNews(courtNoon.Add(2*time.Second), 2*time.Minute); !slices.Equal(got, []string{"john 0s", "gideon 16s"}) {
		t.Errorf("the turns: %v", got)
	}
}

// For ten minutes nothing calls those who were there away. Who goes out is an ordinary
// villager, also when they come back, and so is everybody when the time is over.
func TestAfterCourtNothingCallsThemAway(t *testing.T) {
	w := courtIsOver(t)
	duty := func(id ActorID, now time.Time) bool {
		clearWarrants(w)
		return tryStampWarrant(w, w.Actors[id], WarrantMeta{TriggerActorID: id, Reason: BasicWarrantReason{K: WarrantKindShiftDuty}}, now)
	}
	at := courtNoon.Add(5 * time.Minute)
	evaluateFamiliars(w, at)
	if st := courtCallFor(w, w.Actors["john"], at); st == nil || !st.Over || !st.Here || !st.Answering() || duty("john", at) {
		t.Errorf("John in the room: %+v", st)
	}
	if st := courtCallFor(w, w.Actors["anne"], at); st != nil || !duty("anne", at) {
		t.Errorf("Anne, who was never there: %+v", st)
	}
	setActorInsideStructure(w, w.Actors["john"], "")
	evaluateFamiliars(w, at.Add(2*time.Second))
	setActorInsideStructure(w, w.Actors["john"], meetingHouseID)
	evaluateFamiliars(w, at.Add(4*time.Second))
	if courtCallFor(w, w.Actors["john"], at.Add(4*time.Second)) != nil || !duty("john", at.Add(4*time.Second)) {
		t.Error("John went out and came back: the court still holds him")
	}
	// Somebody who was let go is an ordinary villager while they are still there, and
	// those who were not are still left alone.
	letGo := at.Add(time.Minute)
	w.courtAfter.Leaving, w.courtAfter.NextAt = true, letGo
	evaluateFamiliars(w, letGo)
	if st := courtCallFor(w, w.Actors["elizabeth"], letGo); st == nil || !st.Over || !st.Free || st.Answering() || !duty("elizabeth", letGo) {
		t.Errorf("Elizabeth, let go: %+v", st)
	}
	if st := courtCallFor(w, w.Actors["gideon"], letGo); st == nil || st.Free || duty("gideon", letGo) {
		t.Errorf("Gideon, not let go yet: %+v", st)
	}
}

// afterCourtTurns runs the village for a while and lists the turns that the time after the court
// gives: "news" that he has left, and "go". Everybody has their turns at once and without a
// word; each may do more at a moment.
func afterCourtTurns(w *World, from time.Time, long time.Duration, each func(now time.Time)) (news, let []string) {
	for now := from; now.Before(from.Add(long)); now = now.Add(2 * time.Second) {
		if each != nil {
			each(now)
		}
		evaluateFamiliars(w, now)
		for _, id := range slices.Sorted(maps.Keys(w.Actors)) {
			for _, m := range w.Actors[id].Warrants {
				r, _ := m.Reason.(CourtCallWarrantReason)
				if r.Left {
					news = append(news, fmt.Sprintf("%s %v", id, now.Sub(from)))
				}
				if r.Free {
					let = append(let, fmt.Sprintf("%s %v", id, now.Sub(from)))
				}
			}
		}
		clearWarrants(w)
	}
	return news, let
}

// courtTalk has somebody say a line every gap, until the time is over.
func courtTalk(t *testing.T, w *World, who ActorID, from time.Time, gap, long time.Duration) func(now time.Time) {
	return func(now time.Time) {
		if since := now.Sub(from); since < long && since%gap == 0 {
			mustCourt(t, w, SpeakTo(who, fmt.Sprintf("Well said, and that is number %d.", since/gap), "", nil, true, now))
		}
	}
}

func afterCourtPlayer(w *World, now time.Time) *Actor {
	seen := now.Add(24 * time.Hour) // the client stays open
	p := addCourtActor(w, &Actor{ID: "player", DisplayName: "Jefferey", Kind: KindPC, LastPCSeenAt: &seen}, true)
	tendCourtRoom(w, now)
	return p
}

// Nobody says a word. A minute after the last one has heard that he left they are let go,
// ten seconds apart, in the same order.
func TestAfterCourtNobodySpeaks(t *testing.T) {
	w := courtIsOver(t)
	news, let := afterCourtTurns(w, courtNoon, 12*time.Minute, nil)
	if want := []string{"john 0s", "elizabeth 16s", "gideon 32s"}; !slices.Equal(news, want) {
		t.Errorf("the news: %v", news)
	}
	if want := []string{"john 1m32s", "elizabeth 1m42s", "gideon 1m52s"}; !slices.Equal(let, want) {
		t.Errorf("let go: %v, want %v", let, want)
	}
	if w.courtAfter != nil {
		t.Errorf("after twelve minutes: %+v", w.courtAfter)
	}
}

// The minute counts from the last word. This is the first live court: a talk of a minute
// and a half, then goodbyes, then nothing.
func TestAfterCourtTheTalkEnds(t *testing.T) {
	w := courtIsOver(t)
	_, let := afterCourtTurns(w, courtNoon, 12*time.Minute, courtTalk(t, w, "john", courtNoon, 10*time.Second, 95*time.Second))
	if want := []string{"john 2m30s", "elizabeth 2m40s", "gideon 2m50s"}; !slices.Equal(let, want) {
		t.Errorf("let go: %v, want %v", let, want)
	}
}

// A talk that goes on is not cut off before the ten minutes. Then they are let go all the
// same, one after the other too, and the room stays as it is until the last one is out.
func TestAfterCourtTheTalkGoesOn(t *testing.T) {
	w := courtIsOver(t)
	talk := courtTalk(t, w, "john", courtNoon, 50*time.Second, time.Hour)
	_, let := afterCourtTurns(w, courtNoon, 11*time.Minute, talk)
	if want := []string{"john 10m0s", "elizabeth 10m10s", "gideon 10m20s"}; !slices.Equal(let, want) {
		t.Errorf("let go: %v, want %v", let, want)
	}
	if !courtQuiets(w, meetingHouseID) {
		t.Error("forty seconds after the last one was let go: somebody going out wakes the rest")
	}
	evaluateFamiliars(w, courtNoon.Add(11*time.Minute+20*time.Second))
	if w.courtAfter != nil {
		t.Errorf("a minute after the last one: %+v", w.courtAfter)
	}
}

// Somebody who is about to speak holds the others, however long they think.
func TestAfterCourtWaitsForATurn(t *testing.T) {
	for name, set := range map[string]func(w *World, a *Actor, on bool){
		"a turn is running": func(_ *World, a *Actor, on bool) { a.TickInFlight = on },
		"spoken to, and the turn has not begun": func(_ *World, a *Actor, on bool) {
			if on {
				a.Warrants = []WarrantMeta{{Reason: NPCSpeechWarrantReason{Speaker: "john"}}}
			}
		},
	} {
		w := courtIsOver(t)
		_, let := afterCourtTurns(w, courtNoon, 5*time.Minute, func(now time.Time) {
			since := now.Sub(courtNoon)
			set(w, w.Actors["gideon"], since >= 40*time.Second && since < 3*time.Minute)
		})
		if want := []string{"john 3m0s", "elizabeth 3m10s", "gideon 3m20s"}; !slices.Equal(let, want) {
			t.Errorf("%s: let go: %v, want %v", name, let, want)
		}
	}
}

// Who is alone has nobody to talk to, and does not wait for the minute.
func TestAfterCourtAlone(t *testing.T) {
	w := courtIsOver(t)
	for _, id := range []ActorID{"gideon", "elizabeth"} {
		setActorInsideStructure(w, w.Actors[id], "")
	}
	if news, let := afterCourtTurns(w, courtNoon, 5*time.Minute, nil); !slices.Equal(news, []string{"john 0s"}) || !slices.Equal(let, []string{"john 18s"}) {
		t.Errorf("news %v, let go %v", news, let)
	}
}

// A player who has spoken gets two minutes to type the next line, as long as they are
// there. One who only listens changes nothing.
func TestAfterCourtAPlayer(t *testing.T) {
	first := func(w *World, each func(time.Time)) string {
		_, let := afterCourtTurns(w, courtNoon, 10*time.Minute, each)
		return let[0]
	}
	w := courtIsOver(t)
	afterCourtPlayer(w, courtNoon)
	if got := first(w, nil); got != "john 1m32s" {
		t.Errorf("a player who says nothing: %s", got)
	}

	w = courtIsOver(t)
	p := afterCourtPlayer(w, courtNoon)
	mustCourt(t, w, JoinHuddle(p.ID, meetingHouseID, "", courtNoon))
	if got := first(w, courtTalk(t, w, p.ID, courtNoon, time.Minute, 130*time.Second)); got != "john 4m0s" {
		t.Errorf("a player alone speaks, the last time after two minutes: %s", got)
	}

	w = courtIsOver(t)
	p = afterCourtPlayer(w, courtNoon)
	mustCourt(t, w, JoinHuddle(p.ID, meetingHouseID, "", courtNoon))
	talk := courtTalk(t, w, p.ID, courtNoon, time.Minute, 130*time.Second)
	if got := first(w, func(now time.Time) {
		talk(now)
		if now.Equal(courtNoon.Add(122 * time.Second)) {
			p.LastPCSeenAt = nil // the client is closed
		}
	}); got != "john 3m0s" {
		t.Errorf("the player speaks and is gone: %s", got)
	}
}

// A goodbye between villagers does not stop the letting go; a player's line does, and
// those who were not let go yet stay until it is quiet again.
func TestAfterCourtALineWhileTheyGo(t *testing.T) {
	w := courtIsOver(t)
	_, let := afterCourtTurns(w, courtNoon, 5*time.Minute, func(now time.Time) {
		if now.Equal(courtNoon.Add(94 * time.Second)) {
			mustCourt(t, w, SpeakTo("john", "Good day to you all.", "", nil, true, now))
		}
	})
	if want := []string{"john 1m32s", "elizabeth 1m42s", "gideon 1m52s"}; !slices.Equal(let, want) {
		t.Errorf("after a goodbye: %v, want %v", let, want)
	}

	w = courtIsOver(t)
	p := afterCourtPlayer(w, courtNoon)
	mustCourt(t, w, JoinHuddle(p.ID, meetingHouseID, "", courtNoon))
	_, let = afterCourtTurns(w, courtNoon, 8*time.Minute, func(now time.Time) {
		if now.Equal(courtNoon.Add(94 * time.Second)) {
			mustCourt(t, w, SpeakTo(p.ID, "Wait, one thing more.", "", nil, true, now))
		}
	})
	if want := []string{"john 1m32s", "elizabeth 3m34s", "gideon 3m44s"}; !slices.Equal(let, want) {
		t.Errorf("after a player's line: %v, want %v", let, want)
	}
}

// Letting go reaches everybody who was held: one whom no work calls, a hired hand in the
// middle of his job. A traveler was never held, and costs the others no time.
func TestAfterCourtWhoIsLetGo(t *testing.T) {
	w := courtIsOver(t,
		&Actor{ID: "tom", DisplayName: "Tom", Kind: KindNPCShared, VisitorState: &VisitorState{}},
		&Actor{ID: "lewis", DisplayName: "Lewis Walker", Kind: KindNPCShared})
	until := courtNoon.Add(4 * time.Hour)
	w.Actors["lewis"].State, w.Actors["lewis"].LaboringUntil = StateLaboring, &until
	_, let := afterCourtTurns(w, courtNoon, 5*time.Minute, nil)
	if want := []string{"john 2m4s", "elizabeth 2m14s", "gideon 2m24s", "lewis 2m34s"}; !slices.Equal(let, want) {
		t.Errorf("let go: %v, want %v", let, want)
	}
	tryStampWarrant(w, w.Actors["lewis"], WarrantMeta{TriggerActorID: "lewis", Reason: CourtCallWarrantReason{Over: true, Sat: true, Free: true}}, courtNoon)
	if ok, _ := actorCanReactNow(w, w.Actors["lewis"], courtNoon); !ok {
		t.Error("the hired hand cannot have the turn that lets him go")
	}
}

// The time is up before everybody has had the news: the turn that lets them go is the
// only one.
func TestAfterCourtAShortTime(t *testing.T) {
	w := courtIsOver(t)
	w.courtAfter.Until, w.courtAfter.Ends = courtNoon.Add(20*time.Second), courtNoon.Add(20*time.Second)
	news, let := afterCourtTurns(w, courtNoon, 3*time.Minute, nil)
	if !slices.Equal(news, []string{"john 0s", "elizabeth 16s"}) || !slices.Equal(let, []string{"john 32s", "elizabeth 42s", "gideon 52s"}) {
		t.Errorf("news %v, let go %v", news, let)
	}
}

// Who walks out before the turn begins does not get it on the road, and a new court takes
// back what the old one still had to give.
func TestAfterCourtWakesAreTakenBack(t *testing.T) {
	to := StructureID("home")
	w := courtIsOver(t)
	evaluateFamiliars(w, courtNoon)
	if warranted(w) != "john" {
		t.Fatalf("woken: %q", warranted(w))
	}
	w.Actors["john"].MoveIntent = &MoveIntent{Destination: MoveDestination{StructureID: &to}}
	evaluateFamiliars(w, courtNoon.Add(2*time.Second))
	if got := warranted(w); got != "" {
		t.Errorf("he is on his way: %q", got)
	}

	w = courtIsOver(t)
	evaluateFamiliars(w, courtNoon)
	w.Actors["john"].State = StateSleeping
	evaluateFamiliars(w, courtNoon.Add(2*time.Second))
	if got := warranted(w); got != "" {
		t.Errorf("he is asleep: %q", got)
	}

	w = courtIsOver(t)
	w.courtAfter = nil // it has just ended, and John's turn to go has not begun
	tryStampWarrant(w, w.Actors["john"], WarrantMeta{TriggerActorID: "john", Reason: CourtCallWarrantReason{Over: true, Sat: true, Free: true}}, courtNoon)
	mustCourt(t, w, EnterCourt(courtNoon.Add(2*time.Second)))
	if got := warranted(w); got != "" {
		t.Errorf("a new court sits: %q", got)
	}
}

func TestAfterCourtSetting(t *testing.T) {
	w, _ := courtRoomWorld(t)
	w.Settings.CourtLinger, w.Settings.CourtQuiet = 3*time.Minute, 20*time.Second
	mustCourt(t, w, EnterCourt(courtNoon.Add(-time.Minute)))
	mustCourt(t, w, LeaveCourt(courtNoon))
	if !w.courtAfter.Until.Equal(courtNoon.Add(3 * time.Minute)) {
		t.Errorf("until %v", w.courtAfter.Until)
	}
	clearWarrants(w)
	if _, let := afterCourtTurns(w, courtNoon, 3*time.Minute, nil); len(let) != 3 || let[0] != "elizabeth 52s" {
		t.Errorf("twenty seconds of quiet: %v", let)
	}
}

// A line said after he has left asks one person to answer, not the whole room; coming and
// going wakes nobody. When the time is over, the room is as any other.
func TestAfterCourtTheRoomDoesNotAllTalk(t *testing.T) {
	w := courtIsOver(t)
	hud := w.Actors["john"].CurrentHuddleID
	if hud == "" {
		t.Fatal("the conversation has ended")
	}
	line := func(to ActorID) *Spoke {
		return &Spoke{SpeakerID: "john", HuddleID: hud, RecipientIDs: []ActorID{"elizabeth", "gideon"}, AddressedID: to, At: courtNoon}
	}
	if got := SpeechListeners(w, line("")); len(got) != 1 {
		t.Errorf("a line to nobody: turns for %v, want one", got)
	}
	if got := SpeechListeners(w, line("gideon")); !slices.Equal(got, []ActorID{"gideon"}) {
		t.Errorf("a line to Gideon: turns for %v", got)
	}
	clearWarrants(w)
	mustCourt(t, w, LeaveHuddle("gideon", courtNoon.Add(time.Second)))
	if w.Actors["john"].WarrantedSince != nil || w.Actors["elizabeth"].WarrantedSince != nil {
		t.Error("somebody going out wakes the rest")
	}
	mustCourt(t, w, JoinHuddle("anne", meetingHouseID, "", courtNoon.Add(2*time.Second)))
	if w.Actors["john"].WarrantedSince != nil || w.Actors["elizabeth"].WarrantedSince != nil {
		t.Error("somebody coming in wakes the rest")
	}
	mustCourt(t, w, LeaveHuddle("anne", courtNoon.Add(3*time.Second)))
	for now := courtNoon; w.courtAfter != nil && now.Before(courtNoon.Add(time.Hour)); now = now.Add(2 * time.Second) {
		evaluateFamiliars(w, now)
	}
	if got := SpeechListeners(w, line("")); len(got) != 2 {
		t.Errorf("when it is over: turns for %v, want both", got)
	}
}

// The court's end tells those who are still on the road at once. Those in the room hear
// of it here only, also when the call ends with it.
func TestAfterCourtTheCallEndsWithIt(t *testing.T) {
	w, _ := courtDayWorld(t)
	to := meetingHouseID
	mustCourt(t, w, CallToCourt(CourtCallRequest{Matter: "x", Summoned: []ActorID{"john"}, SitsAt: courtClock(12, 0), Until: courtClock(12, 45)}, courtClock(11, 40)))
	view := mustCourt(t, w, OpenCourt(courtClock(12, 45), courtClock(12, 0))).(CourtRoomView)
	w.Actors["anne"].MoveIntent = &MoveIntent{Destination: MoveDestination{StructureID: &to}}
	clearWarrants(w)
	mustCourt(t, w, RiseCourt(CourtEnd{RoomSince: view.Since, CalledAt: courtClock(11, 40)}, courtClock(12, 30)))
	if got := warranted(w); got != "anne" || w.courtCall != nil || w.courtAfter == nil {
		t.Errorf("woken as it ends: %q, call %v", got, w.courtCall != nil)
	}
	// A new call, or a new court, ends the time after the last one.
	mustCourt(t, w, CallToCourt(CourtCallRequest{Matter: "x", SitsAt: courtClock(13, 0), Until: courtClock(13, 45)}, courtClock(12, 31)))
	if w.courtAfter != nil {
		t.Error("the time after the old court goes on beside a new call")
	}
	mustCourt(t, w, EnterCourt(courtClock(12, 32)))
	mustCourt(t, w, LeaveCourt(courtClock(12, 33)))
	mustCourt(t, w, EnterCourt(courtClock(12, 34)))
	if w.courtAfter != nil {
		t.Error("the time after the old court goes on beside a new one")
	}
}

// The call stands as long as he is in the room, also past its own time.
func TestCourtCallOutlastsALateRuling(t *testing.T) {
	w, _ := courtDayWorld(t)
	closes := courtClock(12, 45)
	mustCourt(t, w, CallToCourt(CourtCallRequest{Matter: "x", SitsAt: courtClock(12, 0), Until: closes}, courtClock(11, 40)))
	mustCourt(t, w, OpenCourt(closes, courtClock(12, 0)))
	mustCourt(t, w, SayInCourt(longRuling[:900], "", closes.Add(-time.Second)))
	late := closes.Add(30 * time.Second)
	evaluateFamiliars(w, late)
	if w.courtCall == nil || !answersCourt(w, w.Actors["john"], late) {
		t.Error("the call has ended while he is in the room: John is called to work")
	}
}
