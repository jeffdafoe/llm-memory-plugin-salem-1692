package sim_test

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestTavernDoorGeometry boots a world with the Tavern as migrations LLM-1224
// and LLM-1225 leave it (footprint L3 R4 T7 B1, an obstacle, the door at (1, 1),
// placed at (1520, 656), visitors waiting at (-1, 2)) and checks the ways in
// and out the engine derives from it: the door tile is the way in, the only
// other walkable footprint tile is none, the corridor south of the door is open,
// a walk from the square reaches the door through that corridor, and the
// visitors' ring round the pin takes neither the door nor the corridor.
func TestTavernDoorGeometry(t *testing.T) {
	aw := newAnchorWorld()
	aw.handles.Assets.Seed(map[sim.AssetID]*sim.Asset{
		"tavern-art": {ID: "tavern-art", Category: "structure", IsObstacle: true,
			FootprintLeft: 3, FootprintRight: 4, FootprintTop: 7, FootprintBottom: 1,
			DoorOffsetX: intp(1), DoorOffsetY: intp(1)},
	})
	aw.handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		"tavern": {ID: "tavern", AssetID: "tavern-art", Pos: sim.WorldPos{X: 1520, Y: 656},
			LoiterOffsetX: intp(-1), LoiterOffsetY: intp(2)},
	})
	aw.handles.Structures.Seed(map[sim.StructureID]*sim.Structure{"tavern": {ID: "tavern", DisplayName: "Tavern"}})
	w, cancel := aw.load(t)
	defer cancel()

	anchor := sim.Position{X: sim.PadX + 47, Y: sim.PadY + 20} // 1520/32, 656/32
	door := sim.Position{X: anchor.X + 1, Y: anchor.Y + 1}
	corridor := sim.Position{X: door.X, Y: door.Y + 1}
	pin := sim.Position{X: anchor.X - 1, Y: anchor.Y + 2}
	square := sim.Position{X: anchor.X - 6, Y: anchor.Y + 5}

	type result struct {
		entry      sim.Position
		entryOK    bool
		walkable   []sim.Position
		corridorOK bool
		path       []sim.GridPoint
	}
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		var r result
		r.entry, r.entryOK = sim.StructureEntryTile(world, "tavern")
		grid, gerr := sim.BuildWalkGrid(world)
		if gerr != nil {
			return nil, gerr
		}
		for x := anchor.X - 3; x <= anchor.X+4; x++ {
			for y := anchor.Y - 7; y <= anchor.Y+1; y++ {
				if grid.CanWalk(x, y) {
					r.walkable = append(r.walkable, sim.Position{X: x, Y: y})
				}
			}
		}
		r.corridorOK = grid.CanWalk(corridor.X, corridor.Y)
		r.path = sim.FindPath(grid, sim.GridPoint{X: square.X, Y: square.Y}, sim.GridPoint{X: door.X, Y: door.Y})
		return r, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	r := res.(result)
	if !r.entryOK || r.entry != door {
		t.Errorf("entry tile = %+v (ok %v), want the door %+v", r.entry, r.entryOK, door)
	}
	if len(r.walkable) != 1 || r.walkable[0] != door {
		t.Errorf("walkable footprint tiles = %+v, want only the door %+v", r.walkable, door)
	}
	if !r.corridorOK {
		t.Errorf("the corridor %+v south of the door is not walkable", corridor)
	}
	if n := len(r.path); n < 2 {
		t.Fatalf("no walk from the square %+v to the door", square)
	} else if prev := r.path[n-2]; (sim.Position{X: prev.X, Y: prev.Y}) != corridor {
		t.Errorf("the walk reaches the door from %+v, want from the corridor %+v (in from the south)", prev, corridor)
	}
	for _, off := range sim.VisitorSlotOffsets {
		slot := sim.Position{X: pin.X + off.X, Y: pin.Y + off.Y}
		if slot == door || slot == corridor {
			t.Errorf("a visitors' slot %+v round the pin %+v takes the door or its corridor", slot, pin)
		}
	}
}
