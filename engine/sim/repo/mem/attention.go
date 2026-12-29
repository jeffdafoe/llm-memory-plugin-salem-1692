package mem

import (
	"context"
	"maps"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// AttentionRepo is an in-memory sim.AttentionRepo (LLM-1642). The records are never changed
// in place, so it holds them without a copy.
type AttentionRepo struct {
	players map[sim.ActorID]*sim.PlayerAttention
}

func NewAttentionRepo() *AttentionRepo { return &AttentionRepo{} }

func (r *AttentionRepo) LoadAll(context.Context) (map[sim.ActorID]*sim.PlayerAttention, error) {
	return maps.Clone(r.players), nil
}

func (r *AttentionRepo) SaveSnapshot(_ context.Context, _ sim.Tx, players map[sim.ActorID]*sim.PlayerAttention) error {
	r.players = maps.Clone(players)
	return nil
}
