package sim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pay_with_item_bundle_line_gates_test.go — LLM-1312. A bundle quote is taken
// whole, and quoteTakeTerms hands the PayWithItem gates only its FIRST line. The
// three gates that depend on the good itself (own produce LLM-291, wholesale
// LLM-223/477, the merchant visitor's errand LLM-455) must also hold for every
// other line, or a second good in the basket rides past them.
//
// Worlds come from pay_with_item_wholesale_gate_test.go (tagWholesaleWorld,
// makeMillTransformer) and pay_with_item_factor_gate_test.go (tagFactorWorld);
// seedQuote and readBundleActorState from the other bundle tests.

// takeGatedBundle seeds an active bundle quote from seller in scene sc1 and has the
// buyer take it whole by quote_id, leaving item and qty for the quote to fill.
func takeGatedBundle(t *testing.T, w *sim.World, at time.Time, id sim.QuoteID, buyer sim.ActorID, sellerID sim.ActorID, sellerName string, amount int, lines ...sim.QuoteLine) error {
	t.Helper()
	seedQuote(t, w, sim.SceneQuote{
		ID: id, SceneID: "sc1", SellerID: sellerID, Lines: lines,
		Amount: amount, State: sim.SceneQuoteStateActive, ExpiresAt: at.Add(10 * time.Minute),
	})
	_, err := w.Send(sim.PayWithItem(buyer, sellerName, "", 0, amount, false, nil, nil, id, 0, "", at))
	return err
}

func TestPayWithItem_BundleLineGates(t *testing.T) {
	// The mill may buy bread (its recipe input) from the farm, but not water.
	// Bread comes first, so before LLM-1312 only bread was checked.
	t.Run("transformer_bundle_with_a_non_input_second_line_rejected", func(t *testing.T) {
		w, stop, at := tagWholesaleWorld(t)
		defer stop()
		makeMillTransformer(t, w)
		mustSend(t, w, func(world *sim.World) { world.Actors["moses"].Inventory["water"] = 10 })
		err := takeGatedBundle(t, w, at, 9, "hannah", "moses", "Moses James", 6,
			sim.QuoteLine{ItemKind: "bread", Qty: 1}, sim.QuoteLine{ItemKind: "water", Qty: 3})
		if err == nil || !strings.Contains(err.Error(), "wholesale goods are sold only to") || !strings.Contains(err.Error(), "buy your water") {
			t.Fatalf("err = %v, want the wholesale steer naming water", err)
		}
		// A refused take moves nothing.
		buyer := readBundleActorState(t, w, "hannah")
		if buyer.coins != 30 || buyer.inv["bread"] != 0 || buyer.inv["water"] != 0 {
			t.Errorf("a refused bundle moved goods or coins: %+v", buyer)
		}
	})

	// The distributor may buy every wholesale good, so the same bundle passes.
	t.Run("distributor_takes_the_same_bundle", func(t *testing.T) {
		w, stop, at := tagWholesaleWorld(t)
		defer stop()
		mustSend(t, w, func(world *sim.World) { world.Actors["moses"].Inventory["water"] = 10 })
		if err := takeGatedBundle(t, w, at, 9, "josiah", "moses", "Moses James", 6,
			sim.QuoteLine{ItemKind: "bread", Qty: 1}, sim.QuoteLine{ItemKind: "water", Qty: 3}); err != nil {
			t.Fatalf("the distributor taking a wholesale bundle: %v", err)
		}
		buyer := readBundleActorState(t, w, "josiah")
		if buyer.inv["bread"] != 1 || buyer.inv["water"] != 3 {
			t.Errorf("distributor inventory = %v, want bread:1 water:3", buyer.inv)
		}
	})

	// A transformer whose recipe needs both goods takes the bundle: the line
	// check uses the same allowance as the single-good gate.
	t.Run("transformer_bundle_of_its_own_inputs_allowed", func(t *testing.T) {
		w, stop, at := tagWholesaleWorld(t)
		defer stop()
		makeMillTransformer(t, w)
		mustSend(t, w, func(world *sim.World) {
			world.Actors["moses"].Inventory["water"] = 10
			world.Recipes["ale"].Inputs = append(world.Recipes["ale"].Inputs, sim.RecipeInput{Item: "water", Qty: 1})
		})
		if err := takeGatedBundle(t, w, at, 9, "hannah", "moses", "Moses James", 6,
			sim.QuoteLine{ItemKind: "bread", Qty: 1}, sim.QuoteLine{ItemKind: "water", Qty: 3}); err != nil {
			t.Fatalf("a transformer taking a bundle of its own inputs: %v", err)
		}
	})

	// The farm grows bread. A bundle sold TO the farm with bread as its second
	// line is the farm buying its own crop back.
	t.Run("own_produce_as_second_line_rejected", func(t *testing.T) {
		w, stop, at := tagWholesaleWorld(t)
		defer stop()
		mustSend(t, w, func(world *sim.World) {
			world.Actors["moses"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
				{Item: "bread", Source: sim.RestockSourceProduce, Max: 40},
			}}
			world.Actors["hannah"].Inventory["water"] = 5
			world.Actors["hannah"].Inventory["bread"] = 5
		})
		err := takeGatedBundle(t, w, at, 10, "moses", "hannah", "Hannah Boggs", 6,
			sim.QuoteLine{ItemKind: "water", Qty: 1}, sim.QuoteLine{ItemKind: "bread", Qty: 2})
		if err == nil || !strings.Contains(err.Error(), "you produce bread to sell") {
			t.Fatalf("err = %v, want the own-produce steer naming bread", err)
		}
	})

	// A factor may buy a meal from anyone but trade goods only from his keeper.
	// A bundle [bread, wheat] from the innkeeper carries a trade good second.
	t.Run("visitor_bundle_with_a_trade_good_second_line_rejected", func(t *testing.T) {
		w, stop, at := tagFactorWorld(t)
		defer stop()
		err := takeGatedBundle(t, w, at, 11, "elias", "hannah", "Hannah Boggs", 6,
			sim.QuoteLine{ItemKind: "bread", Qty: 1}, sim.QuoteLine{ItemKind: "wheat", Qty: 2})
		if err == nil || !strings.Contains(err.Error(), "deal only with") {
			t.Fatalf("err = %v, want the errand steer", err)
		}
	})

	t.Run("visitor_bundle_of_provisions_allowed", func(t *testing.T) {
		w, stop, at := tagFactorWorld(t)
		defer stop()
		mustSend(t, w, func(world *sim.World) { world.Actors["hannah"].Inventory["ale"] = 5 })
		if err := takeGatedBundle(t, w, at, 11, "elias", "hannah", "Hannah Boggs", 6,
			sim.QuoteLine{ItemKind: "bread", Qty: 1}, sim.QuoteLine{ItemKind: "ale", Qty: 1}); err != nil {
			t.Fatalf("a factor buying a bundle of food and drink for himself: %v", err)
		}
	})
}
