package sim

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// The fiddle plays at night while the fiddler and one more person are up in the
// Tavern's common room, and everything else is silence.
func TestMusicNow(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	for _, tc := range []struct {
		name   string
		change func(w *World, lewis, guest *Actor)
		want   bool
	}{
		{"a guest listens", func(*World, *Actor, *Actor) {}, true},
		{"a player listens", func(_ *World, _, guest *Actor) { guest.Kind = KindPC }, true},
		{"by day", func(w *World, _, _ *Actor) { w.Phase = PhaseDay }, false},
		{"nobody else there", func(w *World, _, guest *Actor) {
			delete(w.actorsByStructure["tavern"], guest.ID)
			guest.InsideStructureID = ""
		}, false},
		{"the guest is upstairs", func(_ *World, _, guest *Actor) { guest.InsideRoomID = 3 }, false},
		{"the guest sleeps", func(_ *World, _, guest *Actor) { guest.SleepingUntil = &later }, false},
		{"the fiddler sleeps", func(_ *World, lewis, _ *Actor) { lewis.SleepingUntil = &later }, false},
		{"the fiddler is upstairs", func(_ *World, lewis, _ *Actor) { lewis.InsideRoomID = 3 }, false},
		{"the fiddler eats", func(_ *World, lewis, _ *Actor) {
			lewis.DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
		}, false},
		{"not a fiddler", func(_ *World, lewis, _ *Actor) { lewis.Attributes = nil }, false},
		{"not a tavern", func(w *World, _, _ *Actor) { w.VillageObjects["tavern"].Tags = nil }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lewis := &Actor{ID: "lewis", Kind: KindNPCStateful, Attributes: map[string][]byte{AttrFiddler: nil}}
			guest := &Actor{ID: "guest", Kind: KindNPCStateful}
			w := keeperTavernWorld(false, lewis, guest)
			w.Phase = PhaseNight
			w.VillageObjects = map[VillageObjectID]*VillageObject{"tavern": {ID: "tavern", Tags: []string{VisitorTagTavern}}}
			placeInside(w, "tavern", lewis.ID, guest.ID)
			tc.change(w, lewis, guest)
			want := Music{}
			if tc.want {
				want = Music{ActorID: lewis.ID, StructureID: "tavern"}
			}
			if got := musicNow(w, now); got != want {
				t.Errorf("musicNow = %+v, want %+v", got, want)
			}
		})
	}
}

// The clients hear of a change once, and of the silence after it.
func TestReconcileMusicTellsClientsOnChangeOnly(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	lewis := &Actor{ID: "lewis", Kind: KindNPCStateful, Attributes: map[string][]byte{AttrFiddler: nil}}
	guest := &Actor{ID: "guest", Kind: KindNPCStateful}
	w := keeperTavernWorld(false, lewis, guest)
	w.Phase = PhaseNight
	w.VillageObjects = map[VillageObjectID]*VillageObject{"tavern": {ID: "tavern", Tags: []string{VisitorTagTavern}}}
	placeInside(w, "tavern", lewis.ID, guest.ID)
	var heard []StructureID
	w.Subscribe(SubscriberFunc(func(_ *World, e Event) {
		if m, ok := e.(*MusicChanged); ok {
			heard = append(heard, m.Music.StructureID)
		}
	}))
	reconcileMusic(w, now)
	reconcileMusic(w, now)
	w.Phase = PhaseDay
	reconcileMusic(w, now)
	if len(heard) != 2 || heard[0] != "tavern" || heard[1] != "" {
		t.Errorf("heard %q, want the tavern and then silence", heard)
	}
}

// LLM-1213: whoever plays stands on the Tavern's stage, leaves it for a meal,
// and goes back among the guests when the music stops. Nobody drifts onto it.
func TestTheFiddlerTakesTheStage(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	lewis := outdoors("lewis", KindNPCStateful)
	lewis.Attributes = map[string][]byte{AttrFiddler: nil}
	guest := outdoors("guest", KindNPCStateful)
	w, events := squareWorld(lewis, guest)
	w.Phase = PhaseNight
	w.VillageObjects = map[VillageObjectID]*VillageObject{VillageObjectID(squareTavern): {ID: VillageObjectID(squareTavern), Tags: []string{VisitorTagTavern}}}
	stage := roomlayout.For(string(squareTavern)).StationFor(roomlayout.UseFiddle).Square
	setActorInsideStructure(w, lewis, squareTavern)
	if onSquare(lewis, stage) {
		t.Fatal("not playing yet, and already on the stage")
	}
	setActorInsideStructure(w, guest, squareTavern)

	*events = nil
	reconcileMusic(w, now)
	if walk := lastWalk(*events, lewis.ID); !onSquare(lewis, stage) || walk == nil || len(walk.Path) < 2 {
		t.Fatalf("playing: on %v, walk %+v, want a walk to the stage %v", lewis.RoomSquare, walk, stage)
	}
	*events = nil
	reconcileMusic(w, now)
	if walkCount(*events) != 0 {
		t.Error("already on the stage, and walked again")
	}

	// A meal takes them to a seat, and they stay there until it is done.
	seat := roomlayout.Square{X: 11, Y: 6}
	lewis.DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
	walkInRoom(w, lewis, seat)
	reconcileMusic(w, now)
	if !onSquare(lewis, seat) {
		t.Errorf("eating: on %v, want left at the seat %v", lewis.RoomSquare, seat)
	}
	lewis.DwellCredits = nil
	reconcileMusic(w, now)
	if !onSquare(lewis, stage) {
		t.Errorf("done eating: on %v, want back on the stage", lewis.RoomSquare)
	}

	// The music stops in the middle of a meal on the stage (every seat was
	// held): they finish it there.
	lewis.DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
	w.Phase = PhaseDay
	reconcileMusic(w, now)
	if !onSquare(lewis, stage) {
		t.Errorf("the music stopped mid-meal: on %v, want left on the stage", lewis.RoomSquare)
	}
	lewis.DwellCredits = nil

	// Every other place is held: they wait on the stage for one.
	var crowd []*Actor
	for {
		taken := takenRoomSquares(w, squareTavern, "", "")
		sq, ok := roomlayout.For(string(squareTavern)).Place(roomlayout.RoleGuest, "crowd", taken)
		if !ok {
			break
		}
		a := outdoors(ActorID(fmt.Sprint("crowd", len(crowd))), KindNPCStateful)
		w.Actors[a.ID] = a
		w.outdoorActors[a.ID] = struct{}{}
		setActorInsideStructure(w, a, squareTavern)
		a.RoomSquare = &sq
		crowd = append(crowd, a)
	}
	reconcileMusic(w, now)
	if !onSquare(lewis, stage) {
		t.Errorf("a full room: on %v, want left on the stage", lewis.RoomSquare)
	}
	free := *crowd[0].RoomSquare
	setActorInsideStructure(w, crowd[0], "")
	reconcileMusic(w, now)
	if !onSquare(lewis, free) {
		t.Errorf("a place came free: on %v, want %v", lewis.RoomSquare, free)
	}
}

// Idle guests drift about the room, never onto the stage.
func TestNobodyDriftsOntoTheStage(t *testing.T) {
	guest := outdoors("guest", KindNPCStateful)
	w, _ := squareWorld(guest)
	setActorInsideStructure(w, guest, squareTavern)
	layout := roomlayout.For(string(squareTavern))
	stage := layout.StationFor(roomlayout.UseFiddle).Square
	beside := roomlayout.Square{X: stage.X, Y: stage.Y + 1}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 200; i++ {
		guest.RoomSquare = &beside
		if to, ok := roomDriftSquare(w, guest, layout, rng); ok && to == stage {
			t.Fatal("a guest drifted onto the stage")
		}
	}
}
