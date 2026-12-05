package cascade

import (
	"context"
	"log"
	"math/rand"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// room_chore.go — LLM-1208. The goroutine driver for the work players see done
// in a room: every sim.RoomChoreSweepInterval it runs sim.WorkInRooms, which
// owns who works, where and for how long. Mechanical, no LLM turn.

// RegisterRoomChores spawns the sweep goroutine. It returns when ctx is
// cancelled. Call once at world startup.
func RegisterRoomChores(ctx context.Context, w *sim.World) {
	if w == nil {
		panic("cascade: RegisterRoomChores requires a non-nil world")
	}
	w.RegisterTicker("room_chores", sim.RoomChoreSweepInterval)
	go runRoomChores(ctx, w)
}

func runRoomChores(ctx context.Context, w *sim.World) {
	ticker := time.NewTicker(sim.RoomChoreSweepInterval)
	defer ticker.Stop()
	// One command at a time draws from it: SendContext waits for each.
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.BeatTicker("room_chores")
			if _, err := w.SendContext(ctx, sim.WorkInRooms(time.Now().UTC(), rng)); err != nil && ctx.Err() == nil {
				log.Printf("cascade/room_chores: %v", err)
			}
		}
	}
}
