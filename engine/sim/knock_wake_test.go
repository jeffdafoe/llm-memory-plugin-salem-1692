package sim_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// knock_wake_test.go — LLM-18. A player knocks at a house that lets rooms while its
// keeper sleeps in it. The keeper really goes to bed (AutoBedAtHomeNPCs), so the sleep
// that the knock interrupts is a real one.

const (
	kwInn    = sim.StructureID("inn")
	kwKeeper = sim.ActorID("keeper")
	kwGuest  = sim.ActorID("guest")
	kwOther  = sim.ActorID("other")
	kwWalker = sim.ActorID("walker")
)

func kwAt(hour, minute int) time.Time { return time.Date(2026, 12, 23, hour, minute, 0, 0, time.UTC) }

// kwHouse builds a house with a keeper who works from start to end (minutes of the day),
// two players and a villager, all outside, and puts the keeper to bed at bedtime.
func kwHouse(t *testing.T, start, end int, bedtime time.Time) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(makeAllGrassTerrain())
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"house": {ID: "house", Category: "structure", DoorOffsetX: intp(0), DoorOffsetY: intp(2),
			FootprintLeft: 1, FootprintRight: 1, FootprintTop: 1, FootprintBottom: 2},
	})
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"inn": {ID: "inn", AssetID: "house", Pos: sim.WorldPos{X: 320, Y: 320}, DisplayName: "Inn",
			Tags: []string{sim.TagBusiness, "lodging"}, EntryPolicy: sim.EntryPolicyOpen},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		kwInn: {ID: kwInn, DisplayName: "Inn", Rooms: []*sim.Room{
			{ID: 1, StructureID: kwInn, Kind: sim.RoomKindStaff, Name: "keeper_quarters"},
			{ID: 2, StructureID: kwInn, Kind: sim.RoomKindCommon, Name: "common"},
			{ID: 3, StructureID: kwInn, Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
		}},
	})
	player := func(id sim.ActorID, x int) *sim.Actor {
		return &sim.Actor{ID: id, DisplayName: string(id), Kind: sim.KindPC, LoginUsername: string(id), Coins: 30,
			Pos: sim.TilePos{X: sim.PadX + x, Y: sim.PadY}, Needs: map[sim.NeedKey]int{"tiredness": 12}}
	}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		kwKeeper: {ID: kwKeeper, DisplayName: "Hannah", Kind: sim.KindNPCStateful, LLMAgent: "hannah",
			Pos: sim.TilePos{X: sim.PadX, Y: sim.PadY}, HomeStructureID: kwInn, WorkStructureID: kwInn,
			ScheduleStartMin: &start, ScheduleEndMin: &end, Needs: map[sim.NeedKey]int{"tiredness": 20}},
		kwGuest: player(kwGuest, 4),
		kwOther: player(kwOther, 6),
		kwWalker: {ID: kwWalker, DisplayName: "Walker", Kind: sim.KindNPCStateful,
			Pos: sim.TilePos{X: sim.PadX + 8, Y: sim.PadY}, Needs: map[sim.NeedKey]int{}},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	mutate(t, w, func(world *sim.World) {
		world.Settings.Location = time.UTC
		world.Settings.DawnTime, world.Settings.DuskTime = "06:00", "19:00"
		world.Settings.LodgingBedtimeHour = 22
		world.Settings.TirednessRecoveryPerMinuteX100 = sim.DefaultTirednessRecoveryPerMinuteX100
		world.ItemKinds["nights_stay"] = &sim.ItemKindDef{Name: "nights_stay", DisplayLabel: "a night's stay",
			Capabilities: []string{"service", "lodging"}}
		k := world.Actors[kwKeeper]
		k.BusinessownerState = &sim.BusinessownerState{}
		sim.SetActorInsideStructure(world, k, kwInn)
	})
	if _, err := w.Send(sim.AutoBedAtHomeNPCs(bedtime)); err != nil {
		t.Fatalf("bed the keeper: %v", err)
	}
	if k := kwLook(t, w); k.State != sim.StateSleeping || k.InsideRoomID != 1 {
		t.Fatalf("harness: at %s the keeper is %q in room %d, want asleep in the staff room", bedtime, k.State, k.InsideRoomID)
	}
	return w, cancel
}

// kwInnAtNight: the keeper works from 6 to 20 and has gone to bed at 22.
func kwInnAtNight(t *testing.T) (*sim.World, context.CancelFunc) {
	return kwHouse(t, 6*60, 20*60, kwAt(22, 0).AddDate(0, 0, -1))
}

// kwTavernByDay: the keeper works from 15 to 3 and has gone to bed at 3:05.
func kwTavernByDay(t *testing.T) (*sim.World, context.CancelFunc) {
	return kwHouse(t, 15*60, 3*60, kwAt(3, 5))
}

func kwLook(t *testing.T, w *sim.World) *sim.Actor {
	t.Helper()
	var out *sim.Actor
	mutate(t, w, func(world *sim.World) { out = sim.CloneActor(world.Actors[kwKeeper]) })
	return out
}

// kwPutAtDoor stands a player at the door, present at now.
func kwPutAtDoor(t *testing.T, w *sim.World, id sim.ActorID, now time.Time) {
	t.Helper()
	mutate(t, w, func(world *sim.World) {
		world.Actors[id].LastPCSeenAt = &now
		pin, ok := sim.ObjectLoiterPin(world.VillageObjects, world.Assets, "inn")
		if !ok {
			t.Fatal("harness: the inn has no loiter pin")
		}
		if _, err := sim.SetActorPosition(id, pin, now).Fn(world); err != nil {
			t.Fatalf("harness: put %s at the door: %v", id, err)
		}
	})
}

// kwKnock stands the player at the door and knocks.
func kwKnock(t *testing.T, w *sim.World, id sim.ActorID, now time.Time) sim.KnockResult {
	t.Helper()
	kwPutAtDoor(t, w, id, now)
	res, err := w.Send(sim.KnockAtDoor(id, kwInn, now))
	if err != nil {
		t.Fatalf("knock: %v", err)
	}
	return res.(sim.KnockResult)
}

// kwSweep is one minute of the sleep ticker.
func kwSweep(t *testing.T, w *sim.World, now time.Time) {
	t.Helper()
	for _, c := range []sim.Command{sim.WakeExpiredNPCSleepers(now), sim.HealOrphanedRestStates(), sim.AutoBedAtHomeNPCs(now)} {
		if _, err := w.Send(c); err != nil {
			t.Fatalf("sleep sweep at %s: %v", now, err)
		}
	}
}

// kwDoorShut reports whether a player who is no member has to knock.
func kwDoorShut(t *testing.T, w *sim.World, id sim.ActorID, now time.Time) bool {
	t.Helper()
	var shut bool
	mutate(t, w, func(world *sim.World) {
		res, err := sim.EnterOrKnock(id, kwInn, true, now).Fn(world)
		if err != nil {
			t.Fatalf("EnterOrKnock: %v", err)
		}
		shut = res.(sim.EnterOrKnockResult).Knocked
		world.Actors[id].MoveIntent = nil
	})
	return shut
}

func kwAsleep(k *sim.Actor) bool { return k.State == sim.StateSleeping && k.SleepingUntil != nil }

// The knock wakes the keeper, who comes to the door in the common room. The house stays
// shut meanwhile: for a player, for a villager, and for everybody who asks if it is open.
func TestKnockWakesTheKeeper(t *testing.T) {
	for _, storm := range []bool{false, true} {
		w, cancel := kwInnAtNight(t)
		now := kwAt(2, 10)
		if storm {
			mutate(t, w, func(world *sim.World) { world.Environment.Weather = sim.WeatherStorm })
		}
		var told int
		mutate(t, w, func(world *sim.World) {
			world.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
				if _, ok := e.(*sim.KnockUnansweredNarrated); ok {
					told++
				}
			}))
		})
		if out := kwKnock(t, w, kwGuest, now); !out.Answered || len(out.NoteFor) != 0 {
			t.Fatalf("storm %v: knock = %+v, want answered", storm, out)
		}
		k := kwLook(t, w)
		if kwAsleep(k) || k.InsideRoomID != 0 || k.InsideStructureID != kwInn {
			t.Errorf("the keeper is %q in room %d of %q, want up in the common room", k.State, k.InsideRoomID, k.InsideStructureID)
		}
		if h := huddleOf(t, w, kwGuest); h == "" || h != k.CurrentHuddleID {
			t.Errorf("guest in %q, keeper in %q, want one conversation", h, k.CurrentHuddleID)
		}
		if len(k.Warrants) == 0 {
			t.Error("the keeper gets no turn")
		}
		if insideOf(t, w, kwGuest) != "" || told != 0 {
			t.Errorf("the guest is inside %q and was told %d times that nobody answers", insideOf(t, w, kwGuest), told)
		}

		if !kwDoorShut(t, w, kwOther, now) {
			t.Error("another player walks in as if the house were open")
		}
		if _, err := w.Send(sim.MoveActor(kwWalker, sim.NewStructureEnterDestination(kwInn), true, now)); err == nil {
			t.Error("a villager walks in as if the house were open")
		}
		snap := w.Published()
		if sim.LoiterScopeConversableInSnapshot(snap, snap.Assets, kwInn) {
			t.Error("the snapshot shows the house open")
		}
		cancel()
	}
}

// The guest buys the room at that hour, is let in by it, and sleeps there. The keeper
// goes back to bed in the staff room until the time he would have woken anyway.
func TestKnockGuestBuysARoomAndTheKeeperGoesBackToBed(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	until := *kwLook(t, w).SleepingUntil
	now := kwAt(2, 10)
	kwKnock(t, w, kwGuest, now)
	res, err := w.Send(sim.PayWithItem(kwGuest, "Hannah", "nights_stay", 1, 4, false, nil, nil, 0, 0, "", now.Add(time.Minute)))
	if err != nil {
		t.Fatalf("offer for a room across the doorway: %v", err)
	}
	if _, err := w.Send(sim.AcceptPay(kwKeeper, res.(sim.PayWithItemResult).LedgerID, now.Add(2*time.Minute))); err != nil {
		t.Fatalf("accept: %v", err)
	}
	kwSweep(t, w, now.Add(2*time.Minute))
	if kwAsleep(kwLook(t, w)) {
		t.Error("the keeper went to bed with the guest still at the door talking")
	}
	if kwDoorShut(t, w, kwGuest, now.Add(3*time.Minute)) {
		t.Fatal("the guest has a room and must still knock")
	}
	mutate(t, w, func(world *sim.World) { sim.SetActorInsideStructure(world, world.Actors[kwGuest], kwInn) })
	if res, err := w.Send(sim.SleepPC(kwGuest, now.Add(4*time.Minute))); err != nil || !res.(sim.PCSleepResult).Bedded {
		t.Errorf("the guest cannot sleep in the room: %+v %v", res, err)
	}
	kwSweep(t, w, now.Add(4*time.Minute))
	k := kwLook(t, w)
	if !kwAsleep(k) || k.InsideRoomID != 1 || !k.SleepingUntil.Equal(until) {
		t.Errorf("the keeper is %q in room %d until %v, want asleep in the staff room until %v", k.State, k.InsideRoomID, k.SleepingUntil, until)
	}
	if !kwDoorShut(t, w, kwOther, now.Add(5*time.Minute)) {
		t.Error("the house is open with its keeper abed")
	}
}

// One waking in one sleep: the second knock goes unanswered, and the note that it offers
// can be left. After the keeper's day a knock wakes him again.
func TestKnockWakesOnceInOneSleep(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	now := kwAt(2, 10)
	kwKnock(t, w, kwGuest, now)
	mutate(t, w, func(world *sim.World) { sim.LeaveHuddle(kwGuest, now).Fn(world) })
	kwSweep(t, w, now.Add(time.Minute))
	if !kwAsleep(kwLook(t, w)) {
		t.Fatal("the guest left, and the keeper did not go back to bed")
	}
	for i, id := range []sim.ActorID{kwGuest, kwOther} {
		at := now.Add(time.Duration(10+i) * time.Minute)
		out := kwKnock(t, w, id, at)
		if out.Answered || len(out.NoteFor) != 1 || out.NoteFor[0].ID != kwKeeper {
			t.Errorf("%s knocks later in that sleep: %+v, want unanswered with a note for the keeper", id, out)
		}
		if !kwAsleep(kwLook(t, w)) {
			t.Errorf("%s woke the keeper a second time", id)
		}
	}
	mutate(t, w, func(world *sim.World) {
		world.Actors[kwOther].Inventory = map[sim.ItemKind]int{sim.NoteQuillKind: 1, sim.NoteParchmentKind: 1}
	})
	if _, err := w.Send(sim.LeaveDoorNote(kwOther, kwInn, kwKeeper, "I came for a room.", now.Add(12*time.Minute))); err != nil {
		t.Errorf("nobody answered, and the note is refused: %v", err)
	}

	kwSweep(t, w, kwAt(6, 0))
	if k := kwLook(t, w); kwAsleep(k) || k.KnockWake != nil {
		t.Fatalf("at 6 the keeper is %q with mark %v, want up for the day", k.State, k.KnockWake)
	}
	kwSweep(t, w, kwAt(22, 0))
	if out := kwKnock(t, w, kwGuest, kwAt(23, 0)); !out.Answered {
		t.Error("the next night's knock wakes nobody")
	}
}

// Before the knock a note is refused, because a knock would be answered.
func TestNoNoteAtADoorThatAKnockWouldOpen(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	now := kwAt(2, 10)
	kwPutAtDoor(t, w, kwGuest, now)
	mutate(t, w, func(world *sim.World) {
		world.Actors[kwGuest].Inventory = map[sim.ItemKind]int{sim.NoteQuillKind: 1, sim.NoteParchmentKind: 1}
	})
	if _, err := w.Send(sim.LeaveDoorNote(kwGuest, kwInn, kwKeeper, "I came for a room.", now)); !errors.Is(err, sim.ErrDoorNoteRefused) {
		t.Errorf("note before the knock: %v, want ErrDoorNoteRefused", err)
	}
	if out := kwKnock(t, w, kwGuest, now); !out.Answered {
		t.Error("the note was refused because somebody is in, and the knock is unanswered")
	}
}

// Two players: the second joins the conversation at the door, and does not make the
// keeper's time longer. At the limit he goes to bed even in the middle of the talk.
func TestTwoPlayersAtTheDoorShareOneWaking(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	now := kwAt(2, 10)
	kwKnock(t, w, kwGuest, now)
	if out := kwKnock(t, w, kwOther, now.Add(4*time.Minute)); !out.Answered {
		t.Fatal("the keeper is up at the door and does not hear the second knock")
	}
	if huddleOf(t, w, kwOther) != huddleOf(t, w, kwGuest) {
		t.Error("two conversations at one door")
	}
	for m := 4; m < 20; m++ {
		at := now.Add(time.Duration(m) * time.Minute)
		mutate(t, w, func(world *sim.World) { world.Huddles[world.Actors[kwOther].CurrentHuddleID].LastActivityAt = at })
		kwSweep(t, w, at)
		if kwAsleep(kwLook(t, w)) {
			t.Fatalf("the keeper left a lively talk after %d minutes", m)
		}
	}
	kwSweep(t, w, now.Add(20*time.Minute))
	if !kwAsleep(kwLook(t, w)) {
		t.Error("the keeper is still up after 20 minutes")
	}
	if huddleOf(t, w, kwGuest) != "" && huddleOf(t, w, kwGuest) == kwLook(t, w).CurrentHuddleID {
		t.Error("the players still talk to a sleeper")
	}
	if out := kwKnock(t, w, kwOther, now.Add(21*time.Minute)); out.Answered {
		t.Error("the second player woke him again")
	}
}

// A guest who says nothing is left standing after five minutes.
func TestKeeperDoesNotWaitForASilentGuest(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	now := kwAt(2, 10)
	kwKnock(t, w, kwGuest, now)
	kwSweep(t, w, now.Add(4*time.Minute))
	if kwAsleep(kwLook(t, w)) {
		t.Fatal("the keeper did not wait at all")
	}
	kwSweep(t, w, now.Add(5*time.Minute))
	if !kwAsleep(kwLook(t, w)) {
		t.Error("the keeper still waits after five silent minutes")
	}
}

// A keeper who sleeps by day gets the same rule, and gets back to bed although the hours
// in which the engine puts people to bed are over. He may also go by himself (turn_in).
func TestKnockByDayAtTheTavern(t *testing.T) {
	for _, own := range []bool{false, true} {
		w, cancel := kwTavernByDay(t)
		until := *kwLook(t, w).SleepingUntil
		now := kwAt(10, 0)
		if out := kwKnock(t, w, kwGuest, now); !out.Answered {
			t.Fatal("the knock by day is unanswered")
		}
		at := now.Add(time.Minute)
		if own {
			if _, err := w.Send(sim.TurnIn(kwKeeper, "", false, at)); err != nil {
				t.Errorf("turn_in by day after a knock: %v", err)
			}
		} else {
			mutate(t, w, func(world *sim.World) { sim.LeaveHuddle(kwGuest, at).Fn(world) })
			kwSweep(t, w, at)
		}
		if k := kwLook(t, w); !kwAsleep(k) || !k.SleepingUntil.Equal(until) {
			t.Errorf("own %v: the keeper is %q until %v, want asleep until %v", own, k.State, k.SleepingUntil, until)
		}
		kwSweep(t, w, kwAt(14, 59))
		if !kwAsleep(kwLook(t, w)) {
			t.Error("the keeper opens before his hours")
		}
		kwSweep(t, w, kwAt(15, 0))
		if kwAsleep(kwLook(t, w)) || kwDoorShut(t, w, kwOther, kwAt(15, 0)) {
			t.Error("the house does not open at 3")
		}
		cancel()
	}
}

// Knocked up just before he would rise: he stays up, and the house opens on time.
func TestKnockJustBeforeTheDayBegins(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	kwKnock(t, w, kwGuest, kwAt(5, 55))
	if !kwDoorShut(t, w, kwOther, kwAt(5, 56)) {
		t.Error("the house opens before its hour")
	}
	kwSweep(t, w, kwAt(6, 0))
	if k := kwLook(t, w); kwAsleep(k) || k.KnockWake != nil || kwDoorShut(t, w, kwOther, kwAt(6, 0)) {
		t.Errorf("at 6 the keeper is %q with mark %v, want up in an open house", k.State, k.KnockWake)
	}

	// The day has begun, and the wake sweep has not looked yet.
	w2, cancel2 := kwInnAtNight(t)
	defer cancel2()
	if out := kwKnock(t, w2, kwGuest, kwAt(6, 0)); !out.Answered || kwLook(t, w2).KnockWake != nil {
		t.Errorf("knock at the opening hour: %+v, mark %v, want him up for the day", out, kwLook(t, w2).KnockWake)
	}
}

// In a house with no staff room the keeper sleeps on the common floor. A knock wakes them
// there too, and they go back to it.
func TestKnockWakesAKeeperOnTheCommonFloor(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	now := kwAt(2, 10)
	var until time.Time
	mutate(t, w, func(world *sim.World) {
		inn := world.Structures[kwInn]
		inn.Rooms = inn.Rooms[1:] // the staff room is the first
		k := world.Actors[kwKeeper]
		k.InsideRoomID = 0
		until = *k.SleepingUntil
	})
	if out := kwKnock(t, w, kwGuest, now); !out.Answered || kwAsleep(kwLook(t, w)) {
		t.Fatalf("knock = %+v, want the keeper up", out)
	}
	mutate(t, w, func(world *sim.World) { sim.LeaveHuddle(kwGuest, now).Fn(world) })
	kwSweep(t, w, now.Add(time.Minute))
	if k := kwLook(t, w); !kwAsleep(k) || k.InsideRoomID != 0 || !k.SleepingUntil.Equal(until) {
		t.Errorf("the keeper is %q in room %d until %v, want asleep on the common floor until %v", k.State, k.InsideRoomID, k.SleepingUntil, until)
	}
}

// Whom a knock does not wake.
func TestKnockThatWakesNobody(t *testing.T) {
	now := kwAt(2, 10)
	for _, tc := range []struct {
		name  string
		setup func(world *sim.World)
	}{
		{"a private home", func(world *sim.World) {
			world.VillageObjects["inn"].Tags = nil
			world.VillageObjects["inn"].EntryPolicy = sim.EntryPolicyOwner
		}},
		{"a business without rooms to let (the mill)", func(world *sim.World) {
			world.Structures[kwInn].Rooms = world.Structures[kwInn].Rooms[:2]
		}},
		{"a keeper who sleeps elsewhere", func(world *sim.World) {
			sim.SetActorInsideStructure(world, world.Actors[kwKeeper], "")
		}},
		{"somebody who only lives there", func(world *sim.World) {
			world.Actors[kwKeeper].WorkStructureID = ""
			world.Actors[kwKeeper].BusinessownerState = nil
		}},
	} {
		w, cancel := kwInnAtNight(t)
		mutate(t, w, tc.setup)
		if out := kwKnock(t, w, kwGuest, now); out.Answered {
			t.Errorf("%s: the knock is answered", tc.name)
		}
		if !kwAsleep(kwLook(t, w)) {
			t.Errorf("%s: the knock woke the sleeper", tc.name)
		}
		cancel()
	}

	// A villager's knock.
	w, cancel := kwInnAtNight(t)
	defer cancel()
	kwPutAtDoor(t, w, kwWalker, now)
	if _, err := w.Send(sim.EnsureKnockServiceHuddle(kwWalker, kwInn, now)); err != nil {
		t.Fatal(err)
	}
	if !kwAsleep(kwLook(t, w)) {
		t.Error("a villager's knock woke the keeper")
	}
}

// Somebody else awake inside: a lodger does not answer for the house, so the keeper is
// woken. A second keeper who is up has the house open, and nobody knocks.
func TestKnockWithSomebodyElseAwakeInside(t *testing.T) {
	now := kwAt(2, 10)
	w, cancel := kwInnAtNight(t)
	defer cancel()
	mutate(t, w, func(world *sim.World) {
		exp := now.Add(9 * time.Hour)
		a := world.Actors[kwWalker]
		a.RoomAccess = map[sim.RoomAccessKey]*sim.RoomAccess{{RoomID: 3, Source: sim.AccessSourceLedger}: {
			RoomID: 3, Source: sim.AccessSourceLedger, ExpiresAt: &exp, Active: true}}
		sim.SetActorInsideStructure(world, a, kwInn)
	})
	if out := kwKnock(t, w, kwGuest, now); !out.Answered || kwAsleep(kwLook(t, w)) {
		t.Errorf("a lodger awake inside: %+v, want the keeper woken", out)
	}

	w2, cancel2 := kwInnAtNight(t)
	defer cancel2()
	mutate(t, w2, func(world *sim.World) {
		a := world.Actors[kwWalker]
		a.WorkStructureID, a.BusinessownerState = kwInn, &sim.BusinessownerState{}
		sim.SetActorInsideStructure(world, a, kwInn)
	})
	if kwDoorShut(t, w2, kwGuest, now) || !kwAsleep(kwLook(t, w2)) {
		t.Error("a second keeper is up, and the house is shut")
	}
}

// A lodger of the house does not knock: they walk in, and the keeper sleeps on.
func TestLodgerWalksInPastASleepingKeeper(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	now := kwAt(2, 10)
	mutate(t, w, func(world *sim.World) {
		exp := now.Add(9 * time.Hour)
		world.Actors[kwGuest].RoomAccess = map[sim.RoomAccessKey]*sim.RoomAccess{{RoomID: 3, Source: sim.AccessSourceLedger}: {
			RoomID: 3, Source: sim.AccessSourceLedger, ExpiresAt: &exp, Active: true}}
	})
	if kwDoorShut(t, w, kwGuest, now) {
		t.Error("a lodger must knock at their own inn")
	}
	kwPutAtDoor(t, w, kwGuest, now)
	if _, err := w.Send(sim.KnockAtDoor(kwGuest, kwInn, now)); !errors.Is(err, sim.ErrKnockRefused) {
		t.Errorf("a lodger's knock: %v, want ErrKnockRefused", err)
	}
	if !kwAsleep(kwLook(t, w)) {
		t.Error("a lodger's knock woke the keeper")
	}
}

// A hand who waits at the door for the owner does not begin work because of a knock.
func TestKnockStartsNoHiredWork(t *testing.T) {
	w, cancel := kwInnAtNight(t)
	defer cancel()
	now := kwAt(2, 10)
	kwPutAtDoor(t, w, kwWalker, now)
	mutate(t, w, func(world *sim.World) {
		sim.RegisterLaborArrivalSubscriber(world)
		world.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: {ID: 1, WorkerID: kwWalker, EmployerID: kwKeeper,
			State: sim.LaborStateEnRoute, EnRouteWaiting: true, DurationMin: 120, EnRouteDeadline: now.Add(time.Hour)}}
	})
	kwKnock(t, w, kwGuest, now)
	kwSweep(t, w, now.Add(time.Minute))
	mutate(t, w, func(world *sim.World) {
		if o := world.LaborLedger[1]; o.State != sim.LaborStateEnRoute || world.Actors[kwWalker].MoveIntent != nil {
			t.Errorf("the job is %q and the hand walks %v, want him waiting still", o.State, world.Actors[kwWalker].MoveIntent != nil)
		}
	})
}

// The longest waking costs the keeper three points of tiredness: one for the hour that
// strikes while he is up, one for the 20 minutes without sleep, and the part of a point
// that a sleep had gathered when it broke. After an ordinary day and night one of them is
// left, far below what a villager feels (13). He opens on time on both mornings.
func TestBrokenSleepLeavesTheKeeperRested(t *testing.T) {
	nights := func(knock bool) (tired [2]int) {
		w, cancel := kwInnAtNight(t)
		defer cancel()
		for at := kwAt(22, 0).AddDate(0, 0, -1); !at.After(kwAt(30, 0)); at = at.Add(time.Minute) {
			if knock && at.Equal(kwAt(2, 10)) {
				kwKnock(t, w, kwGuest, at)
				if k := kwLook(t, w); kwAsleep(k) || k.UpForKnock() == nil {
					t.Fatal("harness: the knock did not wake the keeper")
				}
			}
			if knock && at.After(kwAt(2, 10)) && at.Before(kwAt(2, 30)) {
				mutate(t, w, func(world *sim.World) { world.Huddles[world.Actors[kwKeeper].CurrentHuddleID].LastActivityAt = at })
			}
			kwSweep(t, w, at)
			if at.Minute() == 15 {
				// The hourly tick (IncrementNeedsTick reads the real clock): whoever is up
				// grows a point more tired.
				mutate(t, w, func(world *sim.World) {
					if k := world.Actors[kwKeeper]; k.SleepingUntil == nil {
						k.Needs["tiredness"]++
					}
				})
			}
			if _, err := w.Send(sim.RecoverTiredness(at)); err != nil {
				t.Fatal(err)
			}
			for i, morning := range []time.Time{kwAt(6, 0), kwAt(30, 0)} {
				if !at.Equal(morning) {
					continue
				}
				k := kwLook(t, w)
				if kwAsleep(k) {
					t.Errorf("knock %v: asleep at %s, when the house opens", knock, at)
				}
				tired[i] = k.Needs["tiredness"]
			}
		}
		return tired
	}
	quiet, broken := nights(false), nights(true)
	if broken[0]-quiet[0] > 3 || broken[1]-quiet[1] > 1 {
		t.Errorf("tiredness at 6 on the two mornings: %v without a knock, %v with one in the first night", quiet, broken)
	}
}
