package perception

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// What a man reads of himself when a player speaks to him on the road (LLM-1578).
func TestOnTheRoadWithTheOxen(t *testing.T) {
	a := &sim.ActorSnapshot{MoveDestKind: sim.MoveDestinationOxCart, MoveDestPos: sim.Position{X: 150, Y: 158}}
	move := buildInFlightMove(&sim.Snapshot{}, a)
	if move == nil {
		t.Fatal("he does not know that he is on the way")
	}
	if got, want := renderInFlightMove(*move), "on the road, leading the oxen with the cart behind them"; got != want {
		t.Errorf("You are %s; want %s", got, want)
	}
}
