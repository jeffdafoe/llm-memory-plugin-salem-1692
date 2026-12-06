package sim_test

import (
	"context"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// room_square_load_test.go — LLM-1250. A player sitting on a seat in the
// Tavern is still on it after a boot, through the real load path
// (sim.LoadWorld → FinalizeLoad), so nothing between the load and the room
// placement drops the saved square. Fresh, a player gets the door.
func TestLoadWorldKeepsPlayerOnSavedSeat(t *testing.T) {
	const tavern sim.StructureID = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
	seat := roomlayout.Square{X: 11, Y: 6}
	repo, handles := mem.NewRepository()
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"jefferey": {
			ID:                "jefferey",
			Kind:              sim.KindPC,
			DisplayName:       "Jefferey",
			LoginUsername:     "jeff",
			InsideStructureID: tavern,
			Needs:             map[sim.NeedKey]int{"tiredness": 20},
			RoomSquare:        &seat,
		},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		tavern: {ID: tavern, DisplayName: "Tavern"},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	got := w.Actors["jefferey"].RoomSquare
	if got == nil || *got != seat {
		t.Errorf("player at %v after the load, want the seat %v", got, seat)
	}
}
