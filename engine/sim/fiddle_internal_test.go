package sim

import (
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
			lewis := &Actor{ID: "lewis", Kind: KindNPCStateful, Attributes: map[string][]byte{AttrFiddler: nil}, RoomSquare: &roomlayout.Square{}}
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
	lewis := &Actor{ID: "lewis", Kind: KindNPCStateful, Attributes: map[string][]byte{AttrFiddler: nil}, RoomSquare: &roomlayout.Square{}}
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
