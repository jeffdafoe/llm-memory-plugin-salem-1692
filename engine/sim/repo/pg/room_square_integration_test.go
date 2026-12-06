package pg

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// room_square_integration_test.go — LLM-1250 against embedded Postgres with the
// migration applied: the square a person holds in a room, its room and the
// chore they are at survive a checkpoint and load; a square of another
// building than the row now names is dropped on load; and a later checkpoint
// with no square clears the columns, so the next load places them afresh.
// Where boot puts them from there is sim's (room_square_restart_test.go,
// room_square_load_test.go).
func TestIntegration_RoomSquare_SurvivesCheckpoint(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)

	const (
		jeffID = "44444444-4444-4444-4444-444444444444"
		tavern = "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
	)
	seat := roomlayout.Square{X: 11, Y: 6}
	jeff := &sim.Actor{
		ID: jeffID, DisplayName: "Jefferey", Kind: sim.KindPC, LoginUsername: "jeff", State: sim.StateIdle,
		Inventory: map[sim.ItemKind]int{}, InsideStructureID: tavern,
		RoomSquare: &seat, RoomSquareRoom: "hall", RoomChore: "sweep",
	}
	w := checkpointableWorld(repo)
	w.Actors = map[sim.ActorID]*sim.Actor{jeffID: jeff}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}

	load := func() *sim.Actor {
		t.Helper()
		actors, err := repo.Actors.LoadAll(ctx)
		if err != nil {
			t.Fatalf("Actors.LoadAll: %v", err)
		}
		return actors[jeffID]
	}
	got := load()
	if got.RoomSquare == nil || *got.RoomSquare != seat || got.RoomSquareRoom != "hall" || got.RoomChore != "sweep" {
		t.Errorf("after checkpoint + load: square %v room %q chore %q, want %v hall sweep", got.RoomSquare, got.RoomSquareRoom, got.RoomChore, seat)
	}

	// Moved to another building by hand while the engine was down: the square
	// was the Tavern's, not theirs there.
	if _, err := f.Pool.Exec(ctx, `UPDATE actor SET inside_structure_id = 'another-building' WHERE id = $1`, jeffID); err != nil {
		t.Fatalf("move the row: %v", err)
	}
	if got := load(); got.RoomSquare != nil || got.RoomSquareRoom != "" || got.RoomChore != "" {
		t.Errorf("square of another building: square %v room %q chore %q, want none", got.RoomSquare, got.RoomSquareRoom, got.RoomChore)
	}

	// Back in the Tavern, holding no square: the update arm clears the columns.
	jeff.RoomSquare, jeff.RoomSquareRoom, jeff.RoomChore = nil, "", ""
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld (no square): %v", err)
	}
	var nullX, nullY bool
	var room, chore, structure string
	if err := f.Pool.QueryRow(ctx, `SELECT room_square_x IS NULL, room_square_y IS NULL, room_square_room, room_chore, room_square_structure_id FROM actor WHERE id = $1`, jeffID).
		Scan(&nullX, &nullY, &room, &chore, &structure); err != nil {
		t.Fatalf("read the row: %v", err)
	}
	if !nullX || !nullY || room != "" || chore != "" || structure != "" {
		t.Errorf("row after a checkpoint with no square: x null %v, y null %v, room %q, chore %q, structure %q; want all cleared", nullX, nullY, room, chore, structure)
	}
	if got := load(); got.RoomSquare != nil {
		t.Errorf("square %v after a checkpoint with none, want nil", got.RoomSquare)
	}
}
