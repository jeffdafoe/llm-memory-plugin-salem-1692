package pg

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_away.go — LLM-1542: the part of the actor table that says who is not in the
// village. actor.presence, away_since and away_coins are columns of his row, so they are
// saved with it or not at all. The goods he took are in the table
// thing (things.go), at the place "journey".
//
// ActorsRepo writes all of it, and gets everybody in one map (CheckpointSnapshot.
// Everybody). LoadAll gives everybody back in one map too, those who are away with
// Actor.Away set, and World.PlaceLoadedActors divides them.

// presenceHere is the value of actor.presence for everybody in the village. The other two
// are the values of sim.AwayStatus.
const presenceHere = "here"

func presenceArg(r *sim.AwayRecord) string {
	if r == nil {
		return presenceHere
	}
	return string(r.Status)
}

func awaySinceArg(r *sim.AwayRecord) any {
	if r == nil {
		return nil // NULL
	}
	return r.Since
}

func awayCoinsArg(r *sim.AwayRecord) int {
	if r == nil {
		return 0
	}
	return r.Coins
}

// awayFromSQL is the reverse. The CHECK actor_presence_since gives everybody who is not
// here a time, so since is nil only for somebody who is here.
func awayFromSQL(presence string, since *time.Time, coins int) *sim.AwayRecord {
	if presence == presenceHere || since == nil {
		return nil
	}
	return &sim.AwayRecord{Status: sim.AwayStatus(presence), Since: *since, Coins: coins}
}
