package villagegen

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// The engine itself walks a generated village. Every villager with a home and a job
// sets out from where the layout put him, goes to work (or home, if he is at work) by
// the locomotion code, tile by tile, and arrives. The engine also finds a way to
// every building, every grave, the gates of the yards and everything to eat, drink or
// pick.
func TestVillagersWalk(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3, 4} {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			walkVillage(t, seed)
		})
	}
}

func walkVillage(t *testing.T, seed uint64) {
	m := villageWithYards(t)
	if seed%2 == 0 {
		m = withSolidProps(m)
	}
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
		if a := m.Assets[o.AssetID]; a.Category == catStructure || id == lotsGate || id == graveGate {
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

	actors, goal := map[sim.ActorID]*sim.Actor{}, map[sim.ActorID]sim.StructureID{}
	for id, a := range m.Actors {
		if a.HomeStructureID == "" || a.WorkStructureID == "" || a.HomeStructureID == a.WorkStructureID {
			continue
		}
		actors[id] = &sim.Actor{
			ID: id, DisplayName: string(id), Pos: l.Actors[id], InsideStructureID: a.InsideStructureID,
			HomeStructureID: a.HomeStructureID, WorkStructureID: a.WorkStructureID,
		}
		goal[id] = a.WorkStructureID
		if a.InsideStructureID == a.WorkStructureID {
			goal[id] = a.HomeStructureID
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
	walker := slices.Sorted(maps.Keys(actors))[0]
	for id, o := range objects {
		dest := sim.NewObjectVisitDestination(id)
		if _, ok := structures[sim.StructureID(id)]; ok {
			dest = sim.NewStructureVisitDestination(sim.StructureID(id))
		} else if len(o.Refreshes) == 0 && o.LoiterOffsetX == nil {
			continue
		}
		if _, err := w.Send(sim.MoveActor(walker, dest, false, now)); err != nil {
			t.Errorf("seed %d: no way to %s: %v", seed, m.Assets[o.AssetID].Name, err)
		}
	}
	for id := range actors {
		if _, err := w.Send(sim.MoveActor(id, sim.NewStructureEnterDestination(goal[id]), false, now)); err != nil {
			t.Fatalf("seed %d: %s cannot set out: %v", seed, id, err)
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
			for id := range actors {
				if w.Actors[id].InsideStructureID != goal[id] {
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
		t.Errorf("seed %d: %d of %d villagers did not arrive", seed, away, len(actors))
	}
}
