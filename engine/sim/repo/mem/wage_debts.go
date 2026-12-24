package mem

import (
	"context"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// WageDebtsRepo is an in-memory sim.WageDebtsRepo (LLM-1536). SaveSnapshot replaces the
// whole set, as the table does.
type WageDebtsRepo struct {
	debts map[sim.LaborID]*sim.WageDebt
}

func NewWageDebtsRepo() *WageDebtsRepo { return &WageDebtsRepo{} }

func (r *WageDebtsRepo) LoadAll(context.Context) ([]*sim.WageDebt, error) {
	var out []*sim.WageDebt
	for _, d := range sim.SortedWageDebts(r.debts, func(*sim.WageDebt) bool { return true }) {
		out = append(out, d.Clone())
	}
	return out, nil
}

func (r *WageDebtsRepo) SaveSnapshot(_ context.Context, _ sim.Tx, debts map[sim.LaborID]*sim.WageDebt) error {
	r.debts = make(map[sim.LaborID]*sim.WageDebt, len(debts))
	for id, d := range debts {
		r.debts[id] = d.Clone()
	}
	return nil
}
