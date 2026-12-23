package villagegen

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// The engine itself walks a generated village: every villager with a job goes
// from home to work by the locomotion code, tile by tile, and arrives.
func TestVillagersWalkToWork(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3, 4} {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			walkToWork(t, seed)
		})
	}
}

func walkToWork(t *testing.T, seed uint64) {
	m := loadVillage(t)
	l := mustGenerate(t, m, seed)
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(l.Terrain)
	handles.Assets.Seed(m.Assets)

	structures := map[sim.StructureID]*sim.Structure{}
	objects := map[sim.VillageObjectID]*sim.VillageObject{}
	for id, pos := range l.Objects {
		o := *m.Objects[id]
		o.Pos, o.EntryPolicy = pos, sim.EntryPolicyOpen
		objects[id] = &o
		if a := m.Assets[o.AssetID]; a.Category == catStructure {
			structures[sim.StructureID(id)] = &sim.Structure{ID: sim.StructureID(id), DisplayName: a.Name}
		}
	}
	for i, pos := range l.NewBridges {
		o := *m.Objects[l.BridgeLike]
		o.ID, o.Pos = sim.VillageObjectID(rune('a'+i)), pos
		objects[o.ID] = &o
	}
	handles.VillageObjects.Seed(objects)
	handles.Structures.Seed(structures)

	actors := map[sim.ActorID]*sim.Actor{}
	for id, a := range m.Actors {
		if a.HomeStructureID == "" || a.WorkStructureID == "" || a.HomeStructureID == a.WorkStructureID {
			continue
		}
		home := sim.VillageObjectID(a.HomeStructureID)
		actors[id] = &sim.Actor{
			ID: id, DisplayName: string(id),
			Pos:             standAt(objects[home], m.Assets[objects[home].AssetID], objects[home].Pos.Tile()),
			HomeStructureID: a.HomeStructureID, WorkStructureID: a.WorkStructureID,
		}
	}
	if len(actors) < 5 {
		t.Fatalf("only %d villagers have a home and a job", len(actors))
	}
	handles.Actors.Seed(actors)
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	now := time.Now().UTC()
	for id, a := range actors {
		if _, err := w.Send(sim.MoveActor(id, sim.NewStructureEnterDestination(a.WorkStructureID), false, now)); err != nil {
			t.Fatalf("seed %d: %s cannot set out for work: %v", seed, id, err)
		}
	}
	away := len(actors)
	for step := 0; step < 1500 && away > 0; step++ {
		now = now.Add(time.Second)
		if _, err := w.Send(sim.EvaluateLocomotion(now)); err != nil {
			t.Fatal(err)
		}
		n, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
			n := 0
			for id, a := range actors {
				if w.Actors[id].InsideStructureID != a.WorkStructureID {
					n++
				}
			}
			return n, nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		away = n.(int)
	}
	if away > 0 {
		t.Errorf("seed %d: %d of %d villagers did not arrive at work", seed, away, len(actors))
	}
}
