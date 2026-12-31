package sim_test

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// one_mender_test.go — LLM-1128. One person mends a worn business at a time. A
// second start is refused before any nails are taken, whoever the two are: the
// owner, a hired hand, or the wright on a paid repair.

// hireHandAtStall puts Lewis on Ezekiel's worn stall as a working hired hand with
// nails for a mend, and Ezekiel beside him.
func hireHandAtStall(t *testing.T, w *sim.World) {
	t.Helper()
	placeAt(t, w, "ezekiel", "stall")
	mustSend(t, w, func(world *sim.World) {
		world.Actors["lewis"] = &sim.Actor{
			ID: "lewis", DisplayName: "Lewis Walker", Kind: sim.KindNPCShared,
			Pos:   world.Actors["ezekiel"].Pos,
			Goods: sim.GoodsOf(map[sim.ItemKind]int{sim.NailItemKind: 5}),
		}
		if world.LaborLedger == nil {
			world.LaborLedger = map[sim.LaborID]*sim.LaborOffer{}
		}
		world.LaborLedger[1] = &sim.LaborOffer{ID: 1, WorkerID: "lewis", EmployerID: "ezekiel", State: sim.LaborStateWorking}
	})
}

func TestStartRepair_OneMenderAtATime_OwnerAndHiredHand(t *testing.T) {
	cases := []struct {
		name          string
		first, second sim.ActorID
		fragment      string
		secondNails   int
	}{
		{"owner mending, hand refused", "ezekiel", "lewis", "Ezekiel Crane is already mending it", 5},
		{"hand mending, owner refused", "lewis", "ezekiel", "Lewis Walker is already mending it", 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, cancel := buildStallTestWorld(t)
			defer cancel()
			hireHandAtStall(t, w)
			if _, err := w.Send(sim.StartRepair(tc.first)); err != nil {
				t.Fatalf("first StartRepair: %v", err)
			}
			_, err := w.Send(sim.StartRepair(tc.second))
			wantModelFacing(t, err, tc.fragment)
			if got := inventoryOf(t, w, tc.second, sim.NailItemKind); got != tc.secondNails {
				t.Errorf("%s's nails = %d, want %d (a refused repair takes none)", tc.second, got, tc.secondNails)
			}

			// The first mender walks off: the business is free to mend again.
			mustSend(t, w, func(world *sim.World) { world.Actors[tc.first].SourceActivity = nil })
			if _, err := w.Send(sim.StartRepair(tc.second)); err != nil {
				t.Errorf("StartRepair after the first mender left: %v", err)
			}
		})
	}
}

// The wright is on the paid repair when a sale takes the wear past the degrade
// line, where the owner may mend his own business again.
func TestStartRepair_OneMenderAtATime_OwnerDuringPaidRepair(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	giveLewis(t, w, sim.NailItemKind, 5)
	standOutside(t, w)
	if _, err := w.Send(sim.StartRepair("lewis")); err != nil {
		t.Fatalf("the wright's StartRepair: %v", err)
	}
	mustSend(t, w, func(world *sim.World) {
		world.VillageObjects["stall"].Wear = 300
		world.Actors["ezekiel"].Goods.Set(sim.NailItemKind, 5)
		world.Actors["ezekiel"].Pos = sim.WorldPos{X: 100, Y: 100}.Tile()
	})
	_, err := w.Send(sim.StartRepair("ezekiel"))
	wantModelFacing(t, err, "Lewis Walker is already mending it")
	if got := inventoryOf(t, w, "ezekiel", sim.NailItemKind); got != 5 {
		t.Errorf("ezekiel's nails = %d, want 5 (a refused repair takes none)", got)
	}
	if n := forceComplete(t, w); n != 1 {
		t.Fatalf("completed = %d, want 1 (the wright's job)", n)
	}
	if got := objectOf(t, w, "stall").Wear; got != 0 {
		t.Errorf("wear = %d after the wright's job, want 0", got)
	}
}

// The other way round: the owner is mending his degraded business, and the wright
// arrives for the paid repair.
func TestStartRepair_OneMenderAtATime_WrightDuringOwnersRepair(t *testing.T) {
	w, done := buildWrightWorld(t)
	defer done()
	bookWrightJob(t, w, sim.BusinessRepairKind, 16, 0)
	giveLewis(t, w, sim.NailItemKind, 5)
	standOutside(t, w)
	mustSend(t, w, func(world *sim.World) {
		world.VillageObjects["stall"].Wear = 300
		world.Actors["ezekiel"].Goods.Set(sim.NailItemKind, 5)
		world.Actors["ezekiel"].Pos = sim.WorldPos{X: 100, Y: 100}.Tile()
	})
	if _, err := w.Send(sim.StartRepair("ezekiel")); err != nil {
		t.Fatalf("the owner's StartRepair: %v", err)
	}
	_, err := w.Send(sim.StartRepair("lewis"))
	wantModelFacing(t, err, "Ezekiel Crane is already mending it")
}

// The town's repair of a damaged business is separate work: it never blocks the
// owner's own mend of the wear.
func TestStartRepair_TownRepairDoesNotBlockTheOwnersMend(t *testing.T) {
	w, cancel := buildStallTestWorld(t)
	defer cancel()
	hireHandAtStall(t, w)
	mustSend(t, w, func(world *sim.World) {
		world.Actors["lewis"].SourceActivity = &sim.SourceActivity{
			Kind: sim.SourceActivityRepair, ObjectID: "stall", PublicWorks: true, Until: time.Now().UTC().Add(time.Hour),
		}
	})
	if _, err := w.Send(sim.StartRepair("ezekiel")); err != nil {
		t.Errorf("owner's StartRepair during the town's repair: %v", err)
	}
	mustSend(t, w, func(world *sim.World) {
		if act := world.Actors["lewis"].SourceActivity; act == nil || !act.PublicWorks {
			t.Errorf("the town's repair ended before the owner's mend started: %+v", act)
		}
	})
}
