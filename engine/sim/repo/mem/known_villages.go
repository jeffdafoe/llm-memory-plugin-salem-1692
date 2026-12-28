package mem

import (
	"context"
	"maps"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// KnownVillagesRepo is an in-memory sim.KnownVillagesRepo (LLM-1545). SaveSnapshot replaces
// the whole set, as the table does.
type KnownVillagesRepo struct {
	villages map[string]sim.KnownVillage
}

func NewKnownVillagesRepo() *KnownVillagesRepo { return &KnownVillagesRepo{} }

func (r *KnownVillagesRepo) LoadAll(context.Context) (map[string]sim.KnownVillage, error) {
	return maps.Clone(r.villages), nil
}

func (r *KnownVillagesRepo) SaveSnapshot(_ context.Context, _ sim.Tx, villages map[string]sim.KnownVillage) error {
	r.villages = maps.Clone(villages)
	return nil
}
