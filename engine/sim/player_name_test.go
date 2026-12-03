package sim_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// newNamedVillage is the create-pc world with people, an animal, a traveler and
// the sprites a player must not take (LLM-1150).
func newNamedVillage(t *testing.T) *sim.World {
	t.Helper()
	w := newCreatePCWorld(t, true)
	if _, err := w.Send(sim.Command{Fn: func(wd *sim.World) (any, error) {
		wd.Sprites["duck"] = &sim.Sprite{ID: "duck", Name: "Duck", Behaviors: []string{sim.BehaviorWaterfowl}}
		wd.Sprites["villager-look"] = &sim.Sprite{ID: "villager-look", Name: "Chef"}
		wd.Actors["josiah"] = &sim.Actor{ID: "josiah", DisplayName: "Josiah Thorne", Kind: sim.KindNPCStateful, LLMAgent: "zbbs-josiah", SpriteID: "villager-look"}
		wd.Actors["marsh"] = &sim.Actor{ID: "marsh", DisplayName: "Constable Gideon Marsh", Kind: sim.KindNPCStateful, LLMAgent: "zbbs-marsh"}
		wd.Actors["sarah"] = &sim.Actor{ID: "sarah", DisplayName: "Sarah Warren", Kind: sim.KindDecorative}
		wd.Actors["duck"] = &sim.Actor{ID: "duck", DisplayName: "Duck", Kind: sim.KindDecorative, SpriteID: "duck"}
		wd.Actors["vstr-0000beef"] = &sim.Actor{ID: "vstr-0000beef", DisplayName: "Enoch Bell the tinker", Kind: sim.KindNPCShared, VisitorState: &sim.VisitorState{}}
		wd.RecurringVisitors["rv"] = &sim.RecurringVisitor{ID: "rv", Name: "Old Returner"}
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed named village: %v", err)
	}
	return w
}

func TestCreatePC_NameThatLooksLikeAnother(t *testing.T) {
	w := newNamedVillage(t)
	createPC(t, w, "wendy-login", "Wendy", "")

	cases := []struct {
		name string
		want error
	}{
		{"josiah thorne", sim.ErrDisplayNameTaken},         // villager, other letter case
		{"Josiah  Thorne", sim.ErrDisplayNameTaken},        // a second space
		{"J0s1ah Thorne", sim.ErrDisplayNameTaken},         // digits for letters
		{"JoslaH Thorne", sim.ErrDisplayNameTaken},         // l for i
		{"Jósiah Thorñe", sim.ErrDisplayNameTaken},         // accents
		{"Josiah Thome", sim.ErrDisplayNameTaken},          // m for rn
		{"Gideon Marsh", sim.ErrDisplayNameTaken},          // villager, without his title
		{"sarah warren", sim.ErrDisplayNameTaken},          // a villager who never speaks
		{"vvendy", sim.ErrDisplayNameTaken},                // another player
		{"inn", sim.ErrDisplayNameTaken},                   // building "The Inn"
		{"Enoch Bell", sim.ErrDisplayNameTaken},            // a traveler who is here
		{"enoch bell the tinker", sim.ErrDisplayNameTaken}, // the same, with his trade
		{"Caleb Wendell", sim.ErrDisplayNameTaken},         // a traveler who is not
		{"old returner", sim.ErrDisplayNameTaken},          // a known returner
		{"J\u043esiah Thorne", sim.ErrInvalidDisplayName},  // a Cyrillic o
		{"Josiah\u200b Thorne", sim.ErrInvalidDisplayName}, // an invisible character
		{"Josiah\u00a0Thorne", sim.ErrInvalidDisplayName},  // a no-break space
		{"\uff2aosiah Thorne", sim.ErrInvalidDisplayName},  // a full-width J
		{"Josiah T\u0336horne", sim.ErrInvalidDisplayName}, // a struck-through letter
		{"1692", sim.ErrInvalidDisplayName},                // no letter at all
		{"Thé Inn", sim.ErrDisplayNameTaken},
		{"The-Inn", sim.ErrDisplayNameTaken},
		{"TheInn", sim.ErrDisplayNameTaken},
		{"Caleb Wendell the Factor", sim.ErrDisplayNameTaken}, // not here, with a trade
		{"Duck", nil},                 // an animal's name is free
		{"Josiah", nil},               // a first name is not the villager
		{"Zoë O’Hara-Smith Jr.", nil}, //                          ordinary names
		{"Bob 2", nil},
		{"Theodore", nil},
		{"TheCaleb Wendell the Factor", sim.ErrDisplayNameTaken},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := w.Send(sim.CreatePC("new-login", tc.name, "", time.Now().UTC()))
			if !errors.Is(err, tc.want) {
				t.Errorf("CreatePC(%q) err = %v, want %v", tc.name, err, tc.want)
			}
		})
	}
}

// A player in an animal's sprite (older versions allowed it) is still a player.
func TestCreatePC_NameOfPlayerInAnimalSprite(t *testing.T) {
	w := newNamedVillage(t)
	pc := createPC(t, w, "wendy-login", "Wendy", "")
	if _, err := w.Send(sim.Command{Fn: func(wd *sim.World) (any, error) {
		wd.Actors[pc.ActorID].SpriteID = "duck"
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Send(sim.CreatePC("new-login", "wendy", "", time.Now().UTC())); !errors.Is(err, sim.ErrDisplayNameTaken) {
		t.Errorf("err = %v, want ErrDisplayNameTaken", err)
	}
}

// The rule does not depend on which of two players came first.
func TestCreatePC_ArticleInEitherOrder(t *testing.T) {
	for _, names := range [][2]string{{"Wendy", "TheWendy"}, {"TheWendy", "Wendy"}} {
		w := newNamedVillage(t)
		createPC(t, w, "first-login", names[0], "")
		if _, err := w.Send(sim.CreatePC("second-login", names[1], "", time.Now().UTC())); !errors.Is(err, sim.ErrDisplayNameTaken) {
			t.Errorf("%s after %s: err = %v, want ErrDisplayNameTaken", names[1], names[0], err)
		}
	}
}

// A rename follows the same rule, and a refused one leaves the player alone.
func TestCreatePC_RenameThatLooksLikeAnother(t *testing.T) {
	w := newNamedVillage(t)
	pc := createPC(t, w, "wendy-login", "Wendy", "")
	if _, err := w.Send(sim.CreatePC("wendy-login", "josiah thorne", "", time.Now().UTC())); !errors.Is(err, sim.ErrDisplayNameTaken) {
		t.Errorf("rename err = %v, want ErrDisplayNameTaken", err)
	}
	if got := w.Published().Actors[pc.ActorID].DisplayName; got != "Wendy" {
		t.Errorf("name after a refused rename = %q, want Wendy", got)
	}
	// Her own name in another form is hers to take.
	createPC(t, w, "wendy-login", "WENDY", "")
	if got := w.Published().Actors[pc.ActorID].DisplayName; got != "WENDY" {
		t.Errorf("name = %q, want WENDY", got)
	}
}

// A player who already has a name the rule now refuses keeps the character.
func TestCreatePC_ExistingPlayerKeepsOldName(t *testing.T) {
	for _, name := range []string{"josiah thorne", "Иван"} {
		w := newNamedVillage(t)
		pc := createPC(t, w, "old-login", "Placeholder", "sprite-1")
		if _, err := w.Send(sim.Command{Fn: func(wd *sim.World) (any, error) {
			wd.Actors[pc.ActorID].DisplayName = name
			return nil, nil
		}}); err != nil {
			t.Fatal(err)
		}
		again := createPC(t, w, "old-login", name, "sprite-1")
		if again.Created || again.ActorID != pc.ActorID {
			t.Errorf("%q: re-create = %+v, want the existing player", name, again)
		}
	}
}

func TestCreatePC_SpritesOpenToPlayers(t *testing.T) {
	w := newNamedVillage(t)
	other := createPC(t, w, "other-login", "Wendy", "")
	mine := createPC(t, w, "my-login", "Alice", "")
	outfit, own := sim.OutfitSpriteID(other.ActorID), sim.OutfitSpriteID(mine.ActorID)
	if _, err := w.Send(sim.Command{Fn: func(wd *sim.World) (any, error) {
		wd.Sprites[outfit] = &sim.Sprite{ID: outfit, Name: "Wendy", Rig: sim.SalemRig}
		wd.Sprites[own] = &sim.Sprite{ID: own, Name: "Alice", Rig: sim.SalemRig}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	for _, sprite := range []string{string(outfit), "duck", "villager-look"} {
		if _, err := w.Send(sim.CreatePC("new-login", "Carol", sprite, time.Now().UTC())); !errors.Is(err, sim.ErrSpriteNotForPlayers) {
			t.Errorf("new player in %s: err = %v, want ErrSpriteNotForPlayers", sprite, err)
		}
		if _, err := w.Send(sim.CreatePC("my-login", "Alice", sprite, time.Now().UTC())); !errors.Is(err, sim.ErrSpriteNotForPlayers) {
			t.Errorf("existing player in %s: err = %v, want ErrSpriteNotForPlayers", sprite, err)
		}
	}
	createPC(t, w, "my-login", "Alice", string(own))
	createPC(t, w, "new-login", "Carol", "sprite-1")
}
