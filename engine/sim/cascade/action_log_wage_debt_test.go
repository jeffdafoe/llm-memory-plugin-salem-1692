package cascade

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestPayWage_Records — LLM-1536: Bob owes Hannah 4 coins and 2 porridge from a job that he
// could not pay. He pays part of it. His `paid` row names the job and both parts, Hannah's
// own row says what she is still owed, and the coins count as a wage, not as coins that she
// could be asked to give back.
func TestPayWage_Records(t *testing.T) {
	w, stop := buildActionLogCascadeWorld(t)
	defer stop()
	rec := &recordingActionLogSink{}
	invokeOnWorld(t, w, func(world *sim.World) {
		world.SetActionLogSink(rec)
		world.Subscribe(sim.SubscriberFunc(handlePaidActionLog))
	})
	sweepLaborOffer(t, w, 3, nil)
	invokeOnWorld(t, w, func(world *sim.World) {
		if world.ItemKinds["porridge"] == nil {
			world.ItemKinds = map[sim.ItemKind]*sim.ItemKindDef{"porridge": {Name: "porridge"}}
		}
		world.Actors["hannah"].CurrentHuddleID = world.Actors["bob"].CurrentHuddleID
		if world.Actors["bob"].CurrentHuddleID == "" {
			world.Actors["bob"].CurrentHuddleID, world.Actors["hannah"].CurrentHuddleID = "h1", "h1"
		}
	})

	pay := func(coins int, goods ...sim.PayItemInput) {
		t.Helper()
		if _, err := w.Send(sim.PayWage("bob", 7, coins, goods, "", false, time.Now().UTC())); err != nil {
			t.Fatalf("PayWage(%d, %v): %v", coins, goods, err)
		}
	}
	pay(3)
	pay(0, sim.PayItemInput{Item: "porridge", Qty: 2})

	paid := durableRowsOfType(rec.snapshot(), sim.ActionTypePaid)
	settled := durableRowsOfType(rec.snapshot(), sim.ActionTypeSettled)
	if len(paid) != 2 || len(settled) != 2 {
		t.Fatalf("%d paid and %d settled rows, want 2 and 2", len(paid), len(settled))
	}
	first, second := paid[0].Payload, paid[1].Payload
	if paid[0].ActorID != "bob" || first["wage_labor_id"] != uint64(7) || first["amount"] != 3 || first["recipient_actor_id"] != "hannah" ||
		first["for"] != "wages owed for work, with 2 porridge and 1 coin still to pay" || first["pay_items"] != nil {
		t.Errorf("the coins: %+v", paid[0])
	}
	if goods, _ := second["pay_items"].([]map[string]any); second["amount"] != 0 || len(goods) != 1 || goods[0]["item"] != "porridge" || goods[0]["qty"] != 2 {
		t.Errorf("the goods: %+v", second)
	}
	if s := settled[0]; s.ActorID != "hannah" || s.Payload["settlement"] != "wage" || s.Payload["labor_id"] != uint64(7) ||
		s.Payload["text"] != "Bob paid you 3 coins of the wage owed for your work. You are still owed 2 porridge and 1 coin." {
		t.Errorf("Hannah's row: %+v", s)
	}
	ring := ringEntriesOfType(readActionLog(t, w), sim.ActionTypePaid)
	if len(ring) != 2 || ring[0].Amount != 3 || len(ring[1].PayItems) != 1 {
		t.Errorf("ring entries: %+v", ring)
	}
	invokeOnWorld(t, w, func(world *sim.World) {
		d := world.CoinDealingsFor("hannah", "bob", time.Now().UTC())
		if d.ReceivedTotal != 3 || d.ReceivedUnaccountedTotal() != 0 {
			t.Errorf("Hannah received %d, of it %d unaccounted; want 3 and 0", d.ReceivedTotal, d.ReceivedUnaccountedTotal())
		}
	})
}
