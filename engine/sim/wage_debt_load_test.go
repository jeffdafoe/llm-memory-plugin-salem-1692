package sim_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// LLM-1536: a new job must not get the number of a debt, or it would take the debt's place.
// A debt with somebody who is gone cannot be paid and is dropped, but its number counts too.
func TestWageDebt_ItsNumberIsNotGivenOutAgain(t *testing.T) {
	repo, handles := mem.NewRepository()
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"malcolm": {ID: "malcolm", DisplayName: "Malcolm Reid"},
		"silence": {ID: "silence", DisplayName: "Silence Walker"},
	})
	if err := handles.WageDebts.SaveSnapshot(context.Background(), nil, map[sim.LaborID]*sim.WageDebt{
		145: {LaborID: 145, EmployerID: "malcolm", WorkerID: "silence", Coins: 6, Since: time.Now()},
		150: {LaborID: 150, EmployerID: "malcolm", WorkerID: "gone", Coins: 6, Since: time.Now()},
	}); err != nil {
		t.Fatal(err)
	}
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.WageDebts) != 1 || w.WageDebts[145] == nil {
		t.Errorf("debts %+v, want number 145 alone", w.WageDebts)
	}
	if got := sim.NextLaborSeq(w); got != 151 {
		t.Errorf("the next job gets number %d, want 151", got)
	}
}
