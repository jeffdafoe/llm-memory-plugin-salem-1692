package sim

import (
	"fmt"
	"slices"
	"strings"
)

// test_games.go — LLM-1699. Some games run in the client alone and are still in test. The
// engine only says who may open which: the setting test_games is a list of entries with
// commas between, each a game and a login name, or a game and * for every player:
//
//	puzzle:ann, puzzle:ben, another:*
//
// A game without an entry is closed to everybody, so one that was forgotten is never shown too
// early. A player hears only of the games that are open to them: pc/me names those and no
// others, and the client then shows no way into the rest.

// TestGamesSettingKey is the setting-table key.
const TestGamesSettingKey = "test_games"

// GamesInTest are the games in test, none at the moment. A new one gets its name here; the client
// asks for it by the same name. When a game is for everybody, its name goes, and a migration takes
// its entries out of the setting (as LLM-1623d did): the engine refuses a setting that names a
// game it does not know. Tests put names of their own here.
var GamesInTest []string

// testGameEntry is one entry of the setting.
type testGameEntry struct{ game, player string }

// opensTo says whether the entry lets this login name in. The name must be the same to the
// letter: two accounts may differ in no more than a capital.
func (e testGameEntry) opensTo(login string) bool {
	return login != "" && (e.player == "*" || e.player == login)
}

// parseTestGames reads the setting. It fails on an entry that would open nothing: one that is
// not game:player, or whose game does not exist.
func parseTestGames(setting string) ([]testGameEntry, error) {
	var out []testGameEntry
	for _, text := range strings.Split(setting, ",") {
		if text = strings.TrimSpace(text); text == "" {
			continue
		}
		game, player, _ := strings.Cut(text, ":")
		e := testGameEntry{strings.TrimSpace(game), strings.TrimSpace(player)}
		if e.game == "" || e.player == "" || strings.Contains(e.player, ":") {
			return nil, fmt.Errorf("%q is not a game and a player, like puzzle:ann", text)
		}
		if !slices.Contains(GamesInTest, e.game) {
			return nil, fmt.Errorf("there is no game in test called %q", e.game)
		}
		out = append(out, e)
	}
	return out, nil
}

// TestGamesOf gives the games in test that a login name may open, nil when there is none. A
// setting that cannot be read (a row changed by hand) opens nothing.
func TestGamesOf(setting, login string) []string {
	entries, err := parseTestGames(setting)
	if err != nil {
		return nil
	}
	var out []string
	for _, game := range GamesInTest {
		if slices.ContainsFunc(entries, func(e testGameEntry) bool { return e.game == game && e.opensTo(login) }) {
			out = append(out, game)
		}
	}
	return out
}

// MayOpenEachTestGame says whether a login name may open every game that the setting names, and
// that it names one. Only then may that player read the setting itself.
func MayOpenEachTestGame(setting, login string) bool {
	entries, err := parseTestGames(setting)
	if err != nil || len(entries) == 0 {
		return false
	}
	open := TestGamesOf(setting, login)
	return !slices.ContainsFunc(entries, func(e testGameEntry) bool { return !slices.Contains(open, e.game) })
}

// testGamesSetting refuses a value that cannot be read, so that a slip shows at once and not as
// a game that somebody cannot find.
func testGamesSetting() SettingSpec {
	spec := optionalStringSetting(TestGamesSettingKey, SettingEffectImmediate, func(s *WorldSettings) *string { return &s.TestGames })
	keep := spec.set
	spec.set = func(ws *WorldSettings, raw string) error {
		if _, err := parseTestGames(raw); err != nil {
			return err
		}
		return keep(ws, raw)
	}
	return spec
}
