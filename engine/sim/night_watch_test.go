package sim

import "testing"

func TestMayPlayNightWatch(t *testing.T) {
	for _, tc := range []struct {
		players, login string
		want           bool
	}{
		{"", "ann", false},
		{"", "", false},
		{",", "", false},
		{"ann", "ann", true},
		{"ben, ann ,", "ann", true},
		{"ben,ann", "ben", true},
		{"ann", "ben", false},
		{"ann", "Ann", false},
		{"annabel", "ann", false},
		{"ann ben", "ann", false},
	} {
		if got := MayPlayNightWatch(tc.players, tc.login); got != tc.want {
			t.Errorf("%q in %q: %v, want %v", tc.login, tc.players, got, tc.want)
		}
	}
}

// Nobody is the default, so the last name can be taken away again.
func TestNightWatchPlayersMayBeEmpty(t *testing.T) {
	ws := WorldSettings{}
	for _, tc := range []struct{ raw, want string }{{" ann, ben ", "ann, ben"}, {"", ""}} {
		if _, err := ApplySetting(&ws, NightWatchPlayersSettingKey, tc.raw); err != nil {
			t.Fatalf("%q: %v", tc.raw, err)
		}
		if got := ReadAllSettings(&ws)[NightWatchPlayersSettingKey]; got != tc.want {
			t.Errorf("%q reads back as %q, want %q", tc.raw, got, tc.want)
		}
	}
}
