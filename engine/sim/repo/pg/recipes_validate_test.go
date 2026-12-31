package pg

import (
	"context"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// An item named twice in one list is refused before anything is written
// (LLM-1688). LoadAll runs the same validators on each row. The repo has no
// pool here: a recipe that passed the validators would panic on the write.
func TestUpsertRecipe_ItemListedTwice(t *testing.T) {
	cases := []struct {
		name   string
		recipe sim.ItemRecipe
		want   string
	}{
		{"inputs", sim.ItemRecipe{Inputs: []sim.RecipeInput{{Item: "milk", Qty: 2}, {Item: "milk", Qty: 2}}},
			`pg recipes UpsertRecipe: recipe "cheese" input[1] "milk" listed more than once`},
		{"boost_inputs", sim.ItemRecipe{BoostInputs: []sim.BoostInput{{Item: "milk", Qty: 1, BonusQty: 1}, {Item: "milk", Qty: 1, BonusQty: 1}}},
			`pg recipes UpsertRecipe: recipe "cheese" boost_input[1] "milk" listed more than once`},
		{"speed_inputs", sim.ItemRecipe{SpeedInputs: []sim.SpeedInput{{Item: "milk", Qty: 1, RatePct: 200}, {Item: "milk", Qty: 1, RatePct: 200}}},
			`pg recipes UpsertRecipe: recipe "cheese" speed_input[1] "milk" listed more than once`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.recipe
			r.OutputItem, r.OutputQty, r.RateQty, r.RatePerHours = "cheese", 1, 1, 1
			err := NewRecipesRepo(nil).UpsertRecipe(context.Background(), r)
			if err == nil || err.Error() != tc.want {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}
