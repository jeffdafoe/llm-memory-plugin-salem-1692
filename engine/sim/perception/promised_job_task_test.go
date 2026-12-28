package perception

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// promised_job_task_test.go — LLM-1522: the page's side of the rule that no timed work runs
// past the start of a promised job. The two sides together: sim/promised_job_task_test.go.

func TestWorkThatEndsAsAPromisedJobBeginsIsOffered(t *testing.T) {
	for spare, want := range map[time.Duration]bool{0: true, -time.Second: false} {
		if got := Build(handInDamagedShopPromised(2*time.Hour+spare), pwAnne, nil).PublicWorks.OffersRepair(); got != want {
			t.Errorf("town repair with %v to spare: offered %v, want %v", spare, got, want)
		}
		snap := wrightPromisedAtTheInn(time.Hour + spare)
		if got := Build(snap, "lewis", nil).WrightRounds.StartsEquipment(); got != want {
			t.Errorf("equipment work with %v to spare: offered %v, want %v", spare, got, want)
		}
	}
}

// With half an hour to spare the hour of equipment work waits, so its missing stone sends him
// nowhere: he walks to the mend that fits and that he has the nails for.
func TestWaitingJobDoesNotHoldUpOneThatFits(t *testing.T) {
	snap := wrightPromisedAtTheInn(30 * time.Minute)
	lewis := snap.Actors["lewis"]
	lewis.Pos, lewis.InsideStructureID, lewis.Coins = sim.TilePos{X: -40, Y: -76}, "workshop", 20
	delete(lewis.Inventory, sim.WhetstoneKind)
	// Ezekiel makes whetstones and has some to sell, so the shortage alone would send him there.
	ezekiel := snap.Actors["ezekiel"]
	ezekiel.Inventory[sim.WhetstoneKind] = 5
	ezekiel.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: sim.WhetstoneKind, Source: sim.RestockSourceProduce, Max: 5},
	}}

	v := Build(snap, "lewis", nil).WrightRounds
	if v == nil || v.Short != nil || v.WalkTo == nil || !v.WalkTo.Repair {
		t.Errorf("rounds = %+v, want the walk to the mend and no errand for the stone", v)
	}
	// Control: with nothing promised, the stone comes first.
	snap.LaborLedger = nil
	if v := Build(snap, "lewis", nil).WrightRounds; v == nil || !v.HasWalkToSupplier() {
		t.Errorf("control: rounds = %+v, want the errand for the stone", v)
	}
}
