package sim

import (
	"math/rand"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// room_chore_test.go — LLM-1208. While a player is in the room, its keeper and
// the hands hired there work at the plan's chores.

type choreRoom struct {
	w                       *World
	events                  *[]Event
	keeper, hand, guest, pc *Actor
	plan                    *roomlayout.Layout
	now                     time.Time
	rng                     *rand.Rand
}

func newChoreRoom(t *testing.T) *choreRoom {
	t.Helper()
	r := &choreRoom{
		keeper: outdoors("hannah", KindNPCStateful), hand: outdoors("patience", KindNPCShared),
		guest: outdoors("silas", KindNPCShared), pc: outdoors("jeff", KindPC),
		plan: roomlayout.For(string(squareInn)), rng: rand.New(rand.NewSource(1)),
		now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
	}
	start, end := 0, 24*60-1
	r.keeper.WorkStructureID, r.keeper.ScheduleStartMin, r.keeper.ScheduleEndMin = squareInn, &start, &end
	r.w, r.events = squareWorld(r.keeper, r.hand, r.guest, r.pc)
	until := r.now.Add(time.Hour)
	r.w.LaborLedger = map[LaborID]*LaborOffer{1: {ID: 1, WorkerID: r.hand.ID, EmployerID: r.keeper.ID,
		State: LaborStateWorking, WorkingUntil: &until}}
	for _, a := range []*Actor{r.keeper, r.hand, r.guest, r.pc} {
		setActorInsideStructure(r.w, a, squareInn)
	}
	r.seen()
	return r
}

func (r *choreRoom) seen() {
	at := r.now
	r.pc.LastPCSeenAt = &at
}

func (r *choreRoom) sweep(t *testing.T) int {
	t.Helper()
	res, err := WorkInRooms(r.now, r.rng).Fn(r.w)
	if err != nil {
		t.Fatal(err)
	}
	return res.(RoomChoreResult).Started
}

// over runs an hour of sweeps and collects the chores `a` was seen at.
func (r *choreRoom) over(t *testing.T, a *Actor) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	for range 720 {
		r.sweep(t)
		seen[a.RoomChore] = true
		r.now = r.now.Add(RoomChoreSweepInterval)
		r.seen()
	}
	return seen
}

func TestRoomWorkersWorkWhileAPlayerIsThere(t *testing.T) {
	r := newChoreRoom(t)
	r.w.LaborLedger[1].WorkingUntil = timePtrLabor(r.now.Add(5 * time.Hour))
	hand := r.over(t, r.hand)
	for _, id := range []string{"table", "sweep_desk", "sweep_floor"} {
		if !hand[id] {
			t.Errorf("the hand was never at %q: %v", id, hand)
		}
	}
	if hand["pot"] || hand["desk"] {
		t.Errorf("the hand worked at %v: no batch is on, and the desk is the keeper's", hand)
	}
	keeper := r.over(t, r.keeper)
	if !keeper["desk"] || !keeper[""] || keeper["pot"] {
		t.Errorf("the keeper was at %v, want the desk and, now and then, nothing", keeper)
	}
	if r.guest.RoomChore != "" {
		t.Errorf("a guest is at work: %q", r.guest.RoomChore)
	}
	r.keeper.ProductionActivity = &ProductionActivity{Item: "porridge", RemainingSeconds: 600}
	if keeper = r.over(t, r.keeper); !keeper["pot"] {
		t.Errorf("a batch is on and the keeper never stirred it: %v", keeper)
	}
}

func TestRoomWorkStopsWithoutAPlayer(t *testing.T) {
	r := newChoreRoom(t)
	r.keeper.ProductionActivity = &ProductionActivity{Item: "porridge", RemainingSeconds: 600}
	for r.keeper.RoomChore != "pot" {
		r.sweep(t)
		r.now = r.now.Add(RoomChoreSweepInterval)
		r.seen()
	}
	// Gone from the village, though their character still stands there.
	r.now = r.now.Add(time.Hour)
	*r.events = nil
	if r.sweep(t) != 0 || r.keeper.RoomChore != "" || r.hand.RoomChore != "" {
		t.Errorf("still working for nobody: keeper %q, hand %q", r.keeper.RoomChore, r.hand.RoomChore)
	}
	if !onSquare(r.keeper, r.plan.Keeper.Square) {
		t.Errorf("the keeper stands on %v, want their place", r.keeper.RoomSquare)
	}
	if e := lastWalk(*r.events, r.hand.ID); e == nil || e.Chore != "" {
		t.Errorf("no frame says the hand stopped: %+v", e)
	}
	*r.events = nil
	r.sweep(t)
	if walkCount(*r.events) != 0 {
		t.Error("an idle room keeps sending frames")
	}
}

func TestRoomWorkWaitsOnTalkAndOtherBusiness(t *testing.T) {
	r := newChoreRoom(t)
	r.w.Huddles = map[HuddleID]*Huddle{"h": {ID: "h", RecentUtterances: []Utterance{{SpeakerID: r.pc.ID, At: r.now}}}}
	r.hand.CurrentHuddleID = "h"
	r.sweep(t)
	if r.hand.RoomChore != "" {
		t.Errorf("walked off to %q while the player talks to them", r.hand.RoomChore)
	}
	r.now = r.now.Add(roomChoreTalk)
	r.seen()
	r.sweep(t)
	if r.hand.RoomChore == "" {
		t.Error("never went back to work after the talk")
	}
	// Eating: the work waits.
	r.hand.DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
	r.sweep(t)
	if r.hand.RoomChore != "" {
		t.Errorf("eats and is at %q", r.hand.RoomChore)
	}
	r.hand.DwellCredits = nil
	// Playing the fiddle: the stage is theirs.
	r.w.music = Music{ActorID: r.hand.ID, StructureID: squareInn}
	r.sweep(t)
	if r.hand.RoomChore != "" {
		t.Errorf("plays the fiddle and is at %q", r.hand.RoomChore)
	}
	r.w.music = Music{}
	r.sweep(t)
	// The hire over, they are a guest again.
	r.w.LaborLedger[1].State = LaborStateCompleted
	r.sweep(t)
	if r.hand.RoomChore != "" {
		t.Errorf("no longer hired and at %q", r.hand.RoomChore)
	}
}
