package sim

import (
	"slices"
	"strings"
	"testing"
)

// twoTestGames puts a second game beside the real ones for the length of a test.
func twoTestGames(t *testing.T) {
	t.Helper()
	old := testGames
	testGames = []string{"night-watch", "tray"} // also when one of them is no longer in test
	t.Cleanup(func() { testGames = old })
}

func TestTestGamesOf(t *testing.T) {
	twoTestGames(t)
	for _, tc := range []struct{ setting, login, want string }{
		{"", "ann", ""},
		{"", "", ""},
		{",", "", ""},
		{"night-watch:ann", "ann", "night-watch"},
		{"night-watch:ben, night-watch : ann ,", "ann", "night-watch"},
		{"night-watch:ann", "ben", ""},
		{"night-watch:ann", "Ann", ""},
		{"night-watch:annabel", "ann", ""},
		{"night-watch:ann ben", "ann", ""},
		{"tray:ann,night-watch:ann", "ann", "night-watch tray"},
		{"night-watch:ben,tray:ann", "ann", "tray"},
		{"night-watch:*", "ann", "night-watch"},
		{"night-watch:*,tray:ben", "ann", "night-watch"},
		{"night-watch:*", "", ""},
		// Rows that only a hand could have written.
		{"ann", "ann", ""},
		{"*", "ann", ""},
		{"night-watch:*,trey:ann", "ann", ""},
		{"night-watch:ann:ben", "ann:ben", ""},
	} {
		if got := strings.Join(TestGamesOf(tc.setting, tc.login), " "); got != tc.want {
			t.Errorf("%q for %q: %q, want %q", tc.setting, tc.login, got, tc.want)
		}
	}
}

func TestMayOpenEachTestGame(t *testing.T) {
	twoTestGames(t)
	for _, tc := range []struct {
		setting string
		want    bool
	}{
		{"", false},
		{"night-watch:ann", true},
		{"night-watch:*", true},
		{"night-watch:ann,night-watch:ben", true},
		{"night-watch:ben", false},
		{"night-watch:ann,tray:ben", false},
		{"night-watch:*,tray:ben", false},
		{"night-watch:*,tray:ann", true},
		{"ann", false},
	} {
		if got := MayOpenEachTestGame(tc.setting, "ann"); got != tc.want {
			t.Errorf("%q: %v, want %v", tc.setting, got, tc.want)
		}
	}
}

// What cannot be read is refused and changes nothing. Nobody is the default, so the last entry
// can be taken away again.
func TestTestGamesSetting(t *testing.T) {
	ws := WorldSettings{}
	for _, tc := range []struct{ raw, want, refused string }{
		{" night-watch:ann, night-watch:* ", "night-watch:ann, night-watch:*", ""},
		{"ann", "night-watch:ann, night-watch:*", "is not a game and a player"},
		{"night-watch:", "night-watch:ann, night-watch:*", "is not a game and a player"},
		{"night-watch:ann:ben", "night-watch:ann, night-watch:*", "is not a game and a player"},
		{"nightwatch:ann", "night-watch:ann, night-watch:*", `no game in test called "nightwatch"`},
		{"", "", ""},
	} {
		_, err := ApplySetting(&ws, TestGamesSettingKey, tc.raw)
		if (err != nil) != (tc.refused != "") || (err != nil && !strings.Contains(err.Error(), tc.refused)) {
			t.Errorf("%q: error %v, want %q", tc.raw, err, tc.refused)
		}
		if got := ReadAllSettings(&ws)[TestGamesSettingKey]; got != tc.want {
			t.Errorf("after %q it reads %q, want %q", tc.raw, got, tc.want)
		}
	}
	for _, asked := range []string{"night-watch", "tray"} {
		if !slices.Contains(testGames, asked) {
			t.Errorf("the client asks for %s", asked)
		}
	}
}
