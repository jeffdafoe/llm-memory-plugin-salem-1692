package sim

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// guest_player_internal_test.go — LLM-1552: a guest whom a player leads.

func playerArrival(name, login string, home ActorID, trip int) GuestArrival {
	in := arrival("Salem", name, home, trip)
	in.Login = login
	return in
}

func TestAGuestWhoIsAPlayer(t *testing.T) {
	w := guestTown(t)
	w.LoadedAt = awayNow
	id := awayDo(t, w, GuestArrives(playerArrival("Jeff Cole", "jeff", homeJohn, 1), awayNow)).(ActorID)
	a := w.Actors[id]
	if a.Kind != KindPC || a.LoginUsername != "jeff@salem" || !a.GuestIsPlayer() || a.GuestIsVillager() || !a.Guest.Visit.LeavesOn.IsZero() {
		t.Errorf("he is %+v", a)
	}
	if s := snapshotActor(a, 0, false); !s.GuestIsPlayer() || s.GuestIsVillager() {
		t.Error("the snapshot says something else")
	}
	villager := w.Actors[awayDo(t, w, GuestArrives(arrival("Salem", "John Ellis", homeJosiah, 2), awayNow)).(ActorID)]
	if villager.Kind != KindNPCShared || villager.LoginUsername != "" || villager.GuestIsPlayer() || !villager.GuestIsVillager() {
		t.Errorf("a villager is %+v", villager)
	}
	if ours := w.Actors["hannah"]; ours.GuestIsPlayer() || ours.GuestIsVillager() || (*Actor)(nil).GuestIsPlayer() {
		t.Error("somebody who lives here is no guest")
	}

	if hasStory(a) {
		t.Error("his story is at home")
	}
	w.StartStoryForPC(a, awayNow)
	if len(w.StoryProgress[id]) != 0 {
		t.Error("a story has begun for him")
	}
	paceGuests(w, awayNow.Add(3*time.Hour))
	if a.WarrantedSince != nil || villager.WarrantedSince == nil {
		t.Errorf("woken: the player %v, the villager %v", a.WarrantedSince != nil, villager.WarrantedSince != nil)
	}
	for _, name := range []string{"Jeff Cole", "Another Name"} {
		if _, err := CreatePC("jeff@salem", name, "", awayNow).Fn(w); !errors.Is(err, ErrGuestNotEditable) || a.DisplayName != "Jeff Cole of Salem" {
			t.Errorf("he may change his character here: %v, %s", err, a.DisplayName)
		}
	}
	if _, err := PCForLogin("jeff@salem").Fn(w); !errors.Is(err, ErrPCNotFound) {
		t.Errorf("he may change his look here: %v", err)
	}
}

func TestTheLoginOfAGuest(t *testing.T) {
	for login, ok := range map[string]bool{
		"jeff": true, "jeff_d-2": true, "j": false, "Jeff": false, "jeff@salem": false, "je ff": false, "jeff\n": false, "2jeff": false, strings.Repeat("j", 32): false,
	} {
		_, err := GuestArrives(playerArrival("Jeff Cole", login, homeJohn, 1), awayNow).Fn(guestTown(t))
		if ok != (err == nil) || !ok && !errors.Is(err, ErrBadGuest) {
			t.Errorf("%q: %v", login, err)
		}
	}
	for village, want := range map[string]string{"Salem": "jeff@salem", "St Johns": "jeff@stjohns", "Pr'ide-Ville": "jeff@prideville"} {
		if got := guestLogin("jeff", village); got != want || !IsGuestLogin(got) {
			t.Errorf("%s: %s", village, got)
		}
	}
}

// A player has a new character at home. His old one was here once, and the login is a column
// that takes each value once. While the old one is here, the new one stays out.
func TestALoginBelongsToOneGuest(t *testing.T) {
	w := guestTown(t)
	old := awayDo(t, w, GuestArrives(playerArrival("Jeff Cole", "jeff", homeJohn, 1), awayNow)).(ActorID)
	if _, err := GuestArrives(playerArrival("Jeff Dane", "jeff", homeJosiah, 2), awayNow).Fn(w); !errors.Is(err, ErrLoginTaken) {
		t.Fatalf("two with one login: %v", err)
	}
	awayDo(t, w, GuestLeaves(old, awayNow))
	id := awayDo(t, w, GuestArrives(playerArrival("Jeff Dane", "jeff", homeJosiah, 3), awayNow)).(ActorID)
	if a, was := w.Actors[id], w.AwayActors[old]; a.LoginUsername != "jeff@salem" || was.LoginUsername != "" || was.Kind != KindNPCShared {
		t.Errorf("%q has the login, and the old one %q", a.LoginUsername, was.LoginUsername)
	}
}
