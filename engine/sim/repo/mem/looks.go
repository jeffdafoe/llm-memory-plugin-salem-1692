package mem

import (
	"context"
	"maps"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LooksRepo is an in-memory sim.LooksRepo (LLM-1563): Seed it, load it.
type LooksRepo struct {
	texts map[sim.TextKey]string
	looks map[sim.VillageObjectID]sim.ObjectLook
}

func NewLooksRepo() *LooksRepo {
	return &LooksRepo{}
}

func (r *LooksRepo) Seed(texts map[sim.TextKey]string, looks map[sim.VillageObjectID]sim.ObjectLook) {
	r.texts, r.looks = maps.Clone(texts), maps.Clone(looks)
}

func (r *LooksRepo) LoadTexts(_ context.Context) (map[sim.TextKey]string, error) {
	return maps.Clone(r.texts), nil
}

func (r *LooksRepo) LoadLooks(_ context.Context) (map[sim.VillageObjectID]sim.ObjectLook, error) {
	return maps.Clone(r.looks), nil
}
