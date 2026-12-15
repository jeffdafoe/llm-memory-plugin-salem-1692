package sim

import (
	"fmt"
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
	end := courtNoon.Add(DefaultCourtLinger)
	evaluateFamiliars(w, end.Add(-2*time.Second))
	if w.courtAfter == nil || duty("elizabeth", end.Add(-2*time.Second)) {
		t.Error("over too early")
	}
	clearWarrants(w)
	evaluateFamiliars(w, end)
	if w.courtAfter != nil || warranted(w) != "" || !duty("elizabeth", end) {
		t.Errorf("when it is over: %+v, woken %q", w.courtAfter, warranted(w))
	}
}

func TestAfterCourtSetting(t *testing.T) {
	w, _ := courtRoomWorld(t)
	w.Settings.CourtLinger = 3 * time.Minute
	mustCourt(t, w, EnterCourt(courtNoon.Add(-time.Minute)))
	mustCourt(t, w, LeaveCourt(courtNoon))
	if !w.courtAfter.Until.Equal(courtNoon.Add(3 * time.Minute)) {
		t.Errorf("until %v", w.courtAfter.Until)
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
	evaluateFamiliars(w, courtNoon.Add(DefaultCourtLinger))
	if got := SpeechListeners(w, line("")); len(got) != 2 {
		t.Errorf("after the ten minutes: turns for %v, want both", got)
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
