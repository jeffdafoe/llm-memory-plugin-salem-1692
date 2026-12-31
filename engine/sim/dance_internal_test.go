package sim

import (
	"fmt"
	mathrand "math/rand"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// danceRoom is the Tavern at night with Lewis playing and `guests` more in it.
func danceRoom(t *testing.T, guests int) (*World, []*Actor) {
	t.Helper()
	lewis := outdoors("lewis", KindNPCStateful)
	lewis.Attributes = map[string][]byte{AttrFiddler: nil}
	all := []*Actor{lewis}
	for i := range guests {
		all = append(all, outdoors(ActorID(fmt.Sprint("guest", i)), KindNPCStateful))
	}
	w, _ := squareWorld(all...)
	w.Phase = PhaseNight
	w.VillageObjects = map[VillageObjectID]*VillageObject{VillageObjectID(squareTavern): {ID: VillageObjectID(squareTavern), Tags: []string{VisitorTagTavern}}}
	for _, a := range all {
		setActorInsideStructure(w, a, squareTavern)
	}
	return w, all
}

func dancers(w *World) map[ActorID]bool {
	out := map[ActorID]bool{}
	for id, a := range w.Actors {
		if onDanceFloor(w, a) {
			out[id] = true
		}
	}
	return out
}

// Couples dance while the fiddle plays, another set takes the floor when their time is up, and it clears when the
// music stops.
func TestDancersTakeTurns(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	w, _ := danceRoom(t, 10)
	reconcileDance(w, now)
	if n := len(dancers(w)); n != 0 {
		t.Fatalf("%d dancing before the music", n)
	}
	reconcileMusic(w, now)
	reconcileDance(w, now)
	first := dancers(w)
	if len(first) != 4 || first["lewis"] {
		t.Fatalf("dancing: %v, want two couples and not the fiddler", first)
	}
	reconcileDance(w, now.Add(danceLength/2))
	for id := range dancers(w) {
		if !first[id] {
			t.Errorf("%s joined in the middle of a turn", id)
		}
	}
	reconcileDance(w, now.Add(danceLength))
	for id := range dancers(w) {
		if first[id] {
			t.Errorf("%s danced again with six guests waiting", id)
		}
	}
	if n := len(dancers(w)); n != 4 {
		t.Errorf("%d on the floor for the second turn, want 4", n)
	}
	w.Phase = PhaseDay
	reconcileMusic(w, now)
	reconcileDance(w, now)
	if n := len(dancers(w)); n != 0 {
		t.Errorf("%d still on the floor after the music stopped", n)
	}
}

// A villager at their meal is not brought out, and one guest alone does not dance.
func TestWhoIsAskedToDance(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	w, all := danceRoom(t, 3)
	all[1].DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
	reconcileMusic(w, now)
	reconcileDance(w, now)
	if d := dancers(w); len(d) != 2 || d[all[1].ID] {
		t.Errorf("dancing: %v, want the two who are not eating", d)
	}
	w, _ = danceRoom(t, 1)
	reconcileMusic(w, now)
	reconcileDance(w, now)
	if d := dancers(w); len(d) != 0 {
		t.Errorf("dancing alone: %v", d)
	}
}

// danceWithPlayer is danceRoom with a player on `at` and the music on.
func danceWithPlayer(t *testing.T, guests int, at roomlayout.Square, now time.Time) (*World, *Actor) {
	t.Helper()
	w, _ := danceRoom(t, guests)
	player := outdoors("player", KindPC)
	w.Actors[player.ID] = player
	setActorInsideStructure(w, player, squareTavern)
	player.RoomSquare = &at
	reconcileMusic(w, now)
	return w, player
}

// couple checks that the player and their partner stand side by side, each marked for
// their own side, and returns the partner.
func couple(t *testing.T, w *World, player *Actor) *Actor {
	t.Helper()
	partner := w.Actors[dancingWith(w, player.ID)]
	if partner == nil {
		t.Fatal("the player has no partner")
	}
	west, east := player, partner
	if player.RoomChore == danceEast {
		west, east = partner, player
	}
	if west.RoomChore != danceWest || east.RoomChore != danceEast || east.RoomSquare.X-west.RoomSquare.X != 1 || east.RoomSquare.Y != west.RoomSquare.Y {
		t.Fatalf("not a couple: %v %q and %v %q", west.RoomSquare, west.RoomChore, east.RoomSquare, east.RoomChore)
	}
	if !dancing(w, player) || !dancing(w, partner) {
		t.Error("the couple does not dance")
	}
	return partner
}

// A yes brings a villager to the player, who stays where they stand, and after its
// time the dance ends by itself.
func TestAPlayerDancesWhereTheyStand(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	at := roomlayout.Square{X: 6, Y: 7}
	w, player := danceWithPlayer(t, 1, at, now)
	if _, err := DanceWithPlayer(player.ID, now).Fn(w); err != nil {
		t.Fatal(err)
	}
	partner := couple(t, w, player)
	if *player.RoomSquare != at {
		t.Errorf("the player was moved to %v", *player.RoomSquare)
	}
	if AskToDance(w, player.ID, now) {
		t.Error("asked again while they dance")
	}
	// What else moves people about leaves the two alone.
	for i := range 20 {
		at := now.Add(time.Duration(i) * time.Second)
		reconcileDance(w, at)
		_, _ = WorkInRooms(at, mathrand.New(mathrand.NewSource(1))).Fn(w)
		_, _ = DriftInRooms(at.Add(time.Hour), mathrand.New(mathrand.NewSource(1))).Fn(w)
	}
	couple(t, w, player)
	reconcileDance(w, now.Add(danceLength))
	if dancing(w, player) || dancing(w, partner) || len(w.playerDances) != 0 {
		t.Error("the dance goes on after its time")
	}
	if *player.RoomSquare != at {
		t.Error("the end of the dance moved the player")
	}
}

// Either of the two can end it, and so does the end of the music.
func TestWhatEndsAPlayersDance(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	meal := map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
	for name, end := range map[string]func(w *World, player, partner *Actor){
		"the player walks off": func(w *World, player, _ *Actor) {
			if _, err := MovePCInRoom(player.ID, roomlayout.Square{X: 10, Y: 5}).Fn(w); err != nil {
				t.Fatal(err)
			}
		},
		"the player eats":                 func(_ *World, player, _ *Actor) { player.DwellCredits = meal },
		"the partner sits to a meal":      func(w *World, _, partner *Actor) { partner.DwellCredits = meal; walkToSeat(w, partner) },
		"the partner takes up a task":     func(_ *World, _, partner *Actor) { partner.SourceActivity = &SourceActivity{} },
		"the partner eats where they are": func(_ *World, _, partner *Actor) { partner.DwellCredits = meal },
		"the partner sets off":            func(_ *World, _, partner *Actor) { partner.MoveIntent = &MoveIntent{} },
		"the partner leaves":              func(w *World, _, partner *Actor) { setActorInsideStructure(w, partner, "") },
		"the music stops":                 func(w *World, _, _ *Actor) { w.Phase = PhaseDay; reconcileMusic(w, now) },
	} {
		w, player := danceWithPlayer(t, 1, roomlayout.Square{X: 6, Y: 7}, now)
		if _, err := DanceWithPlayer(player.ID, now).Fn(w); err != nil {
			t.Fatal(name, err)
		}
		partner := couple(t, w, player)
		end(w, player, partner)
		busy, at, intent := !roomFree(partner, squareTavern), copyRoomSquare(partner.RoomSquare), partner.MoveIntent
		reconcileDance(w, now.Add(time.Second))
		if busy && (!sameRoomSquare(partner.RoomSquare, at) || partner.MoveIntent != intent) {
			t.Errorf("%s: the end of the dance moved the partner from %v to %v", name, at, partner.RoomSquare)
		}
		if isDanceChore(player.RoomChore) || isDanceChore(partner.RoomChore) || len(w.playerDances) != 0 {
			t.Errorf("%s: still dancing: %q, %q", name, player.RoomChore, partner.RoomChore)
		}
	}
}

// Where and when a player is asked.
func TestWhenAPlayerIsAskedToDance(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	layout := roomlayout.For(string(squareTavern))
	open := roomlayout.Square{X: 6, Y: 7}
	for _, tc := range []struct {
		name   string
		guests int
		at     roomlayout.Square
		change func(w *World, player *Actor)
		want   bool
	}{
		{"on open floor", 2, open, nil, true},
		{"on a dance place", 2, layout.Places(roomlayout.UseDance)[0], nil, true},
		{"on a seat", 2, roomlayout.Square{X: 11, Y: 6}, nil, false},
		{"at the bar", 2, roomlayout.Square{X: 14, Y: 5}, nil, false},
		{"at the door", 2, layout.Door.Square, nil, false},
		{"at the stairs", 2, roomlayout.Square{X: 10, Y: 4}, nil, false},
		{"a villager is free and nobody dances", 1, open, nil, false},
		{"only the fiddler is there", 0, open, nil, false},
		{"eating", 2, open, func(_ *World, player *Actor) {
			player.DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
		}, false},
		{"no music", 2, open, func(w *World, _ *Actor) { w.music = Music{} }, false},
	} {
		// The player comes when the villagers have the floor.
		w, player := danceWithPlayer(t, tc.guests, open, now)
		reconcileDance(w, now)
		for id := range dancers(w) {
			if *w.Actors[id].RoomSquare == tc.at {
				walkInRoom(w, w.Actors[id], roomlayout.Square{X: 9, Y: 7})
			}
		}
		at := tc.at
		player.RoomSquare = &at
		if tc.change != nil {
			tc.change(w, player)
		}
		if got := AskToDance(w, player.ID, now); got != tc.want {
			t.Errorf("%s: asked = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// With every free villager on the dance floor, one of them comes, and the one left
// alone goes back among the guests.
func TestAPartnerComesFromTheDanceFloor(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	w, player := danceWithPlayer(t, 2, roomlayout.Square{X: 6, Y: 7}, now)
	reconcileDance(w, now)
	if n := len(dancers(w)); n != 2 {
		t.Fatalf("%d on the dance floor, want a couple", n)
	}
	if _, err := DanceWithPlayer(player.ID, now).Fn(w); err != nil {
		t.Fatal(err)
	}
	couple(t, w, player)
	for id := range dancers(w) {
		if dancing(w, w.Actors[id]) {
			t.Errorf("%s dances alone", id)
		}
	}
	// The next set on the floor leaves the player's partner alone.
	reconcileDance(w, now.Add(danceLength-time.Second))
	couple(t, w, player)
}

// The player walks out of a dance and says yes again before the next pass: the first
// partner is not left dancing.
func TestAnotherYesRightAfterADance(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	w, player := danceWithPlayer(t, 4, roomlayout.Square{X: 6, Y: 7}, now)
	for i := range 10 {
		if _, err := DanceWithPlayer(player.ID, now).Fn(w); err != nil {
			t.Fatal(err)
		}
		couple(t, w, player)
		marked := 0
		for _, a := range w.Actors {
			if isDanceChore(a.RoomChore) {
				marked++
			}
		}
		if marked != 2 || len(w.playerDances) != 1 {
			t.Fatalf("yes %d: %d dance in %d dances, want one couple", i+1, marked, len(w.playerDances))
		}
		if _, err := MovePCInRoom(player.ID, roomlayout.Square{X: 10, Y: 5}).Fn(w); err != nil {
			t.Fatal(err)
		}
	}
}

// A villager who stands beside the player already stays there, and neither walks.
func TestAPartnerBesideThePlayerStays(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	at, beside := roomlayout.Square{X: 0, Y: 7}, roomlayout.Square{X: 1, Y: 7}
	w, player := danceWithPlayer(t, 1, at, now)
	partner := w.Actors["guest0"]
	partner.RoomSquare = &beside
	if _, err := DanceWithPlayer(player.ID, now).Fn(w); err != nil {
		t.Fatal(err)
	}
	couple(t, w, player)
	if *player.RoomSquare != at || *partner.RoomSquare != beside {
		t.Errorf("they went to %v and %v", *player.RoomSquare, *partner.RoomSquare)
	}
}

// Boxed in, the two go to the nearest floor with room for both.
func TestADanceNeedsRoomForTwo(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	w, player := danceWithPlayer(t, 1, roomlayout.Square{X: 10, Y: 5}, now)
	if _, err := DanceWithPlayer(player.ID, now).Fn(w); err != nil {
		t.Fatal(err)
	}
	couple(t, w, player)
}

// A dance does not outlive a restart: they stand where they were.
func TestARestartEndsTheDance(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	at := roomlayout.Square{X: 6, Y: 7}
	w, player := danceWithPlayer(t, 1, at, now)
	if _, err := DanceWithPlayer(player.ID, now).Fn(w); err != nil {
		t.Fatal(err)
	}
	w.placeRoomSquaresOnLoad()
	if player.RoomChore != "" || player.RoomSquare == nil || *player.RoomSquare != at {
		t.Errorf("after a restart: %q on %v, want nothing on %v", player.RoomChore, player.RoomSquare, at)
	}
}

// When the music stops, a dancer who is at their meal leaves the floor once it is
// done.
func TestDancersLeaveTheFloorWhenTheyCan(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	w, _ := danceRoom(t, 10)
	reconcileMusic(w, now)
	reconcileDance(w, now)
	var eater *Actor
	for id := range dancers(w) {
		eater = w.Actors[id]
	}
	eater.DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
	w.Phase = PhaseDay
	reconcileMusic(w, now)
	reconcileDance(w, now)
	if d := dancers(w); len(d) != 1 || !d[eater.ID] {
		t.Fatalf("on the floor after the music stopped: %v, want the one at their meal", d)
	}
	eater.DwellCredits = nil
	reconcileDance(w, now)
	if d := dancers(w); len(d) != 0 {
		t.Errorf("done eating, still on the floor: %v", d)
	}
}

// Idle guests drift about the room, never onto the dance floor.
func TestNobodyDriftsOntoTheDanceFloor(t *testing.T) {
	guest := outdoors("guest", KindNPCStateful)
	w, _ := squareWorld(guest)
	setActorInsideStructure(w, guest, squareTavern)
	layout := roomlayout.For(string(squareTavern))
	beside := roomlayout.Square{X: 0, Y: 5}
	rng := mathrand.New(mathrand.NewSource(1))
	for range 200 {
		guest.RoomSquare = &beside
		if to, ok := roomDriftSquare(w, guest, layout, rng); ok && layout.SetAside(to) {
			t.Fatalf("a guest drifted onto %v", to)
		}
	}
}

// Each couple's two places are side by side.
func TestDanceFloorIsForCouples(t *testing.T) {
	floor := roomlayout.For(string(squareTavern)).Places(roomlayout.UseDance)
	if len(floor) != 4 {
		t.Fatalf("%d dance places, want 4", len(floor))
	}
	for i := 0; i < len(floor); i += 2 {
		if floor[i+1].X-floor[i].X != 1 || floor[i+1].Y != floor[i].Y {
			t.Errorf("%v and %v are not side by side", floor[i], floor[i+1])
		}
	}
}
