package sim

import "strings"

// night_watch.go — LLM-1622. The night watch is a game that runs in the client alone. The
// engine only says who may open it: the players named in the setting night_watch_players.
// Nobody is named by default, and a player who is not hears nothing of it: pc/me leaves the
// field out, and the client then shows no way in.

// NightWatchPlayersSettingKey is the setting-table key: login names with commas between.
const NightWatchPlayersSettingKey = "night_watch_players"

// MayPlayNightWatch says whether a login name is one of those in the setting. The name must
// be the same to the letter: two accounts may differ in no more than a capital.
func MayPlayNightWatch(players, login string) bool {
	if login == "" {
		return false
	}
	for _, name := range strings.Split(players, ",") {
		if strings.TrimSpace(name) == login {
			return true
		}
	}
	return false
}
