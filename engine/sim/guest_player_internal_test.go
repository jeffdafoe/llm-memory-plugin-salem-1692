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

// A walk to the sign takes a villager home. A player can walk there to read it, and goes only
// when he says so, or when his home has called him.
func TestAPlayerAtTheSignStays(t *testing.T) {
	for what, c := range map[string]struct{ player, called, goes bool }{
		"a villager":                   {false, false, true},
		"a player":                     {true, false, false},
		"a player who was called home": {true, true, true},
	} {
		w := guestTown(t)
		w.Terrain = nil
		RegisterJourneys(w)
		w.VillageObjects["sign"] = &VillageObject{ID: "sign", AssetID: "post", Pos: WorldPos{X: 80, Y: 80}, DisplayName: "Salem road", LeadsTo: []string{testSalemID}}
		w.Assets["post"] = &Asset{ID: "post", Category: "sign"}
		in := arrival("Salem", "Jeff Cole", homeJohn, 1)
		if c.player {
			in.Login = "jeff"
		}
		a := w.Actors[awayDo(t, w, GuestArrives(in, awayNow)).(ActorID)]
		a.Pos = w.VillageObjects["sign"].Pos.Tile()
		w.journeysNow(awayNow)
		if c.called {
			w.journeys.leaving[a.guestKey()] = awayNow.Add(walkHome)
		}
		w.emit(&ActorArrived{ActorID: a.ID, FinalPosition: a.Pos, DestObjectID: "sign", At: awayNow})
		if at, going := w.journeys.leaving[a.guestKey()]; (going && at.Equal(awayNow)) != c.goes {
			t.Errorf("%s: goes %v", what, going)
		}
	}
}

func TestPlainOutfit(t *testing.T) {
	if _, err := ValidateFarmerOutfit(plainOutfit); err != nil {
		t.Error(err)
	}
	if got := OutfitAsKnownHere(plainOutfit); string(got) != string(plainOutfit) {
		t.Errorf("without a good it shows %s", got)
	}
	for _, raw := range []string{"", "x", "[]", "{}", `[{"sheet":"/etc/passwd"}]`, `[{"sheet":"res://assets/characters/layers/shirt.png","ramps":{"c4":25}}]`} {
		if got := OutfitAsKnownHere([]byte(raw)); got != nil {
			t.Errorf("%q is a look: %s", raw, got)
		}
	}
}

func TestVillageAddress(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://beverly.example.com": true, "https://beverly.example.com:8443": true, "https://beverly.example.com/": false,
		"http://beverly.example.com": false, "https://a@beverly.example.com": false, "https://beverly.example.com/#door=x": false, "https://": false, "": false, "beverly.example.com": false, "javascript:alert(1)": false,
	} {
		if got := villageAddress(raw); (got == raw && raw != "") != ok || !ok && got != "" {
			t.Errorf("%q: %q", raw, got)
		}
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
