package sim_test

import (
	"errors"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// storeWorld is the gather world with hannah at a store: the berry patch without a regrow
// period, holding stock of 480. Her forage line has the given cap, and she carries some already.
func storeWorld(t *testing.T, stock, lineCap, carried int) (*sim.World, func()) {
	t.Helper()
	w, cancel := buildGatherTestWorld(t)
	setActorKindNPC(t, w, "hannah")
	registerSourceActivityHandlers(t, w)
	setObjectOwner(t, w, "sell_bush", "hannah")
	mustSend(t, w, func(world *sim.World) {
		most := 480
		world.VillageObjects["sell_bush"].DisplayName = "Corn Crib"
		row := world.VillageObjects["sell_bush"].Refreshes[0]
		row.Attribute, row.AvailableQuantity, row.MaxQuantity, row.RefreshPeriodHours = "", &stock, &most, nil
		h := world.Actors["hannah"]
		h.Inventory = map[sim.ItemKind]int{}
		if carried > 0 {
			h.Inventory["berries"] = carried
		}
		h.RestockPolicy = nil
		if lineCap >= 0 {
			h.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: "berries", Source: sim.RestockSourceForage, Max: lineCap}}}
		}
	})
	placeAt(t, w, "hannah", "sell_bush")
	return w, cancel
}

// LLM-1654: from a store a villager takes what he has room for, and the rest stays in it.
func TestAStoreGivesWhatHeHasRoomFor(t *testing.T) {
	for name, c := range map[string]struct {
		stock, lineCap, carried, take int
		line                          string
	}{
		"empty hands":           {400, 10, 0, 10, "You take 10 berries from the Corn Crib."},
		"some already":          {400, 10, 3, 7, "You take 7 berries from the Corn Crib."},
		"less than he can take": {4, 10, 0, 4, "You take 4 berries from the Corn Crib, and nothing is left in it."},
		"a line without a cap":  {400, 0, 0, sim.MaxGatherPerTrip, "You take 50 berries from the Corn Crib."},
		"no line at all":        {400, -1, 0, sim.MaxGatherPerTrip, "You take 50 berries from the Corn Crib."},
	} {
		t.Run(name, func(t *testing.T) {
			w, cancel := storeWorld(t, c.stock, c.lineCap, c.carried)
			defer cancel()
			if _, err := w.Send(sim.StartHarvest("hannah", 0)); err != nil {
				t.Fatalf("StartHarvest: %v", err)
			}
			forceComplete(t, w)
			if got := inventoryOf(t, w, "hannah", "berries"); got != c.carried+c.take {
				t.Errorf("she carries %d, want %d", got, c.carried+c.take)
			}
			if got := availOf(t, w, "sell_bush"); got != c.stock-c.take {
				t.Errorf("the store has %d, want %d", got, c.stock-c.take)
			}
			if r, _ := completionWarrant(t, w, "hannah"); r.NarrationText != c.line {
				t.Errorf("she reads %q, want %q", r.NarrationText, c.line)
			}
		})
	}
}

// LLM-1658: nor more than she can carry, whatever her line has room for.
func TestAStoreGivesNoMoreThanSheCanCarry(t *testing.T) {
	w, cancel := storeWorld(t, 400, 200, 0)
	defer cancel()
	mustSend(t, w, func(world *sim.World) { world.ItemKinds["berries"].CarryMax = 20 })
	if _, err := w.Send(sim.StartHarvest("hannah", 0)); err != nil {
		t.Fatalf("StartHarvest: %v", err)
	}
	forceComplete(t, w)
	if got, left := inventoryOf(t, w, "hannah", "berries"), availOf(t, w, "sell_bush"); got != 20 || left != 380 {
		t.Errorf("she carries %d and the store has %d, want 20 and 380", got, left)
	}
	if _, err := w.Send(sim.StartHarvest("hannah", 0)); !errors.Is(err, sim.ErrNoRoomForMore) {
		t.Errorf("a second time, with 20 on her: %v, want ErrNoRoomForMore", err)
	}
}

// With no room he is refused, and nothing leaves the store.
func TestAStoreRefusesWhoHasNoRoom(t *testing.T) {
	for _, carried := range []int{10, 380} {
		w, cancel := storeWorld(t, 400, 10, carried)
		defer cancel()
		if _, err := w.Send(sim.StartHarvest("hannah", 0)); !errors.Is(err, sim.ErrNoRoomForMore) {
			t.Errorf("with %d she gets %v, want ErrNoRoomForMore", carried, err)
		}
		if got := availOf(t, w, "sell_bush"); got != 400 {
			t.Errorf("the store has %d, want 400", got)
		}
	}
}

// The withered bush omen strips a bush bare. A store would lose a year's corn, so the omen
// passes it by and stays armed for a bush.
func TestOmen_AStoreDoesNotWither(t *testing.T) {
	w, cancel := storeWorld(t, 400, 10, 0)
	defer cancel()
	armOmen(t, w, sim.OmenWitheredBush, "hannah")
	if _, err := w.Send(sim.StartHarvest("hannah", 0)); err != nil {
		t.Fatalf("StartHarvest: %v", err)
	}
	forceComplete(t, w)
	if got, left := inventoryOf(t, w, "hannah", "berries"), availOf(t, w, "sell_bush"); got != 10 || left != 390 {
		t.Errorf("she has %d and the store %d, want 10 and 390", got, left)
	}
	if record, _ := omenState(t, w, "hannah"); len(record.Armed) != 1 {
		t.Errorf("armed omens = %d, want 1", len(record.Armed))
	}
}

// A source that grows back is still picked clean, whatever her cap says (LLM-87).
func TestABushIsStillPickedClean(t *testing.T) {
	w, cancel := storeWorld(t, 20, 10, 5)
	defer cancel()
	mustSend(t, w, func(world *sim.World) {
		hours := 168
		world.VillageObjects["sell_bush"].Refreshes[0].RefreshPeriodHours = &hours
	})
	if _, err := w.Send(sim.StartHarvest("hannah", 0)); err != nil {
		t.Fatalf("StartHarvest: %v", err)
	}
	forceComplete(t, w)
	if got, left := inventoryOf(t, w, "hannah", "berries"), availOf(t, w, "sell_bush"); got != 25 || left != 0 {
		t.Errorf("she has %d and the bush %d, want 25 and 0", got, left)
	}
}

// The store runs low while he is at it: he gets what is left, and with nothing left no line
// says that he took something.
func TestAStoreThatRunsOutWhileHeTakes(t *testing.T) {
	for left, line := range map[int]string{4: "You take 4 berries from the Corn Crib, and nothing is left in it.", 0: ""} {
		w, cancel := storeWorld(t, 400, 10, 0)
		defer cancel()
		if _, err := w.Send(sim.StartHarvest("hannah", 0)); err != nil {
			t.Fatalf("StartHarvest: %v", err)
		}
		mustSend(t, w, func(world *sim.World) { *world.VillageObjects["sell_bush"].Refreshes[0].AvailableQuantity = left })
		forceComplete(t, w)
		if got, rest := inventoryOf(t, w, "hannah", "berries"), availOf(t, w, "sell_bush"); got != left || rest != 0 {
			t.Errorf("with %d left she has %d and the store %d", left, got, rest)
		}
		if r, _ := completionWarrant(t, w, "hannah"); r.NarrationText != line {
			t.Errorf("with %d left she reads %q, want %q", left, r.NarrationText, line)
		}
	}
}
