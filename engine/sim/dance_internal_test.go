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

// A player on the floor gets a partner, and a couple's places are filled together
// or not at all.
func TestAPlayerGetsAPartner(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		kind ActorKind
		want int
	}{{KindPC, 1}, {KindNPCStateful, 0}} {
		w, all := danceRoom(t, 3)
		floor := roomlayout.For(string(squareTavern)).Places(roomlayout.UseDance)
		first := all[3]
		first.Kind = tc.kind
		first.RoomSquare = &floor[0]
		if tc.kind != KindPC {
			first.DwellCredits = map[DwellCreditKey]*DwellCredit{{Source: DwellSourceItem}: {}}
		}
		reconcileMusic(w, now)
		reconcileDance(w, now)
		partner := danceFloorHeld(w, squareTavern, floor[1])
		if got := partner != nil; got != (tc.want == 1) {
			t.Errorf("kind %v on the first place: a villager on the second = %v", tc.kind, got)
		}
	}
}

// With only enough villagers for one, the player gets their partner, not an empty
// pair a couple.
func TestAPlayersPartnerComesFirst(t *testing.T) {
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	w, all := danceRoom(t, 3)
	floor := roomlayout.For(string(squareTavern)).Places(roomlayout.UseDance)
	player := all[3]
	player.Kind = KindPC
	player.RoomSquare = &floor[2]
	reconcileMusic(w, now)
	reconcileDance(w, now)
	if a := danceFloorHeld(w, squareTavern, floor[3]); a == nil {
		t.Error("the player's partner did not come out")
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
