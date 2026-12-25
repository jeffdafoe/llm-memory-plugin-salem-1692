package perception

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// What somebody reads of themselves when a player speaks to them on the road with a cart
// (LLM-1578, LLM-1582).
func TestOnTheRoadWithACart(t *testing.T) {
	at := sim.Position{X: 150, Y: 158}
	for kind, want := range map[sim.CartKind]string{
		sim.CartKindOx:    "on the road, leading the oxen with the cart behind them",
		sim.CartKindHorse: "on the road, leading your horse with the cart behind it",
	} {
		snap := &sim.Snapshot{}
		snap.Environment.Carts = map[sim.CartID]*sim.Cart{
			"theirs": {ID: "theirs", Kind: kind, At: at, Driver: "amos"},
			"other":  {ID: "other", Kind: "goat", At: sim.Position{X: 10, Y: 10}, Driver: "ned"},
		}
		move := buildInFlightMove(snap, &sim.ActorSnapshot{Pos: at, MoveDestKind: sim.MoveDestinationCart, MoveDestPos: at})
		if move == nil {
			t.Fatal("they do not know that they are on the way")
		}
		if got := renderInFlightMove(*move); got != want {
			t.Errorf("You are %s; want %s", got, want)
		}
	}
}
