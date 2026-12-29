package sim_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1634: a fence with art of its own for the joins of three and four, with snow, and
// without a break.

const zigzagAssetID sim.AssetID = "zigzag"

// zigzagTestAsset has the states of migration LLM-1634: two for each piece and each join, one
// of them for the odd tiles, and each of them once more with snow.
func zigzagTestAsset() *sim.Asset {
	a := &sim.Asset{
		ID: zigzagAssetID, Name: "Zigzag Rail Fence", Category: "fence", DefaultState: "h",
		AnchorX: 0.5, AnchorY: 0.875, IsObstacle: true,
	}
	tags := []string{
		sim.TagFencePost, sim.TagFenceVBottom, sim.TagFenceEndLeft, sim.TagFenceCornerBL,
		sim.TagFenceVTop, sim.TagFenceV, sim.TagFenceCornerTL, sim.TagFenceTeeE,
		sim.TagFenceEndRight, sim.TagFenceCornerBR, sim.TagFenceH, sim.TagFenceTeeN,
		sim.TagFenceCornerTR, sim.TagFenceTeeW, sim.TagFenceTeeS, sim.TagFenceCross,
	}
	for _, snow := range []bool{false, true} {
		for _, odd := range []string{"", sim.TagFenceOddSuffix} {
			for _, tag := range tags {
				tag += odd
				s := sim.AssetState{ID: sim.AssetStateID(300 + len(a.States)), State: strings.TrimPrefix(tag, "fence-"), Tags: []string{tag}}
				if snow {
					s.State, s.Tags = "winter-snowy-"+s.State, append(s.Tags, "season-winter-snowy")
				}
				a.States = append(a.States, s)
			}
		}
	}
	return a
}

// layFence lays a run from tile a to tile b and fails the test if it is refused.
func layFence(t *testing.T, w *sim.World, asset sim.AssetID, a, b sim.TilePos) {
	t.Helper()
	ax, ay := tilePx(a)
	bx, by := tilePx(b)
	if _, err := w.Send(sim.PlaceFenceRun(asset, ax, ay, bx, by, "tester")); err != nil {
		t.Fatalf("fence %v to %v: %v", a, b, err)
	}
}

func TestFenceJoinsInTheVillage(t *testing.T) {
	tp := func(x, y int) sim.TilePos { return sim.TilePos{X: x, Y: y} }
	for _, tc := range []struct {
		asset       sim.AssetID
		cross, teeN string
	}{
		{zigzagAssetID, "cross", "tee-n"},
		{fenceTestAssetID, "h", "h"},
	} {
		w := buildFenceWorld(t)
		layFence(t, w, tc.asset, tp(10, 12), tp(14, 12))
		layFence(t, w, tc.asset, tp(12, 10), tp(12, 14))
		mid := []sim.TilePos{tp(12, 12)}
		read := func() string { s, _ := zigzagStates(t, w, tc.asset, mid); return s[0] }
		if got := read(); got != tc.cross {
			t.Errorf("%s: a cross shows %q, want %q", tc.asset, got, tc.cross)
		}
		// Without its southern arm it is a join of three.
		mustSend(t, w, func(world *sim.World) {
			for id, o := range world.VillageObjects {
				if o.Pos.Tile() == tp(12, 13) {
					if _, err := sim.DeleteVillageObject(id).Fn(world); err != nil {
						t.Error(err)
					}
				}
			}
		})
		if got := read(); got != tc.teeN {
			t.Errorf("%s: without its southern arm it shows %q, want %q", tc.asset, got, tc.teeN)
		}
	}
}

// zigzagStates gives the states on tiles, and how many segments of asset show snow in all.
func zigzagStates(t *testing.T, w *sim.World, asset sim.AssetID, tiles []sim.TilePos) (states []string, snowy int) {
	t.Helper()
	mustSend(t, w, func(world *sim.World) {
		states = make([]string, len(tiles))
		for _, o := range world.VillageObjects {
			if o.AssetID != asset {
				continue
			}
			if strings.HasPrefix(o.CurrentState, "winter-snowy-") {
				snowy++
			}
			if i := slices.Index(tiles, o.Pos.Tile()); i >= 0 {
				states[i] = o.CurrentState
			}
		}
	})
	return states, snowy
}

// Snow changes the look and never the piece: by the sweep on what stands, and at once on
// what is laid in it. A fence without season art is not touched.
func TestFenceShowsSnow(t *testing.T) {
	tp := func(x, y int) sim.TilePos { return sim.TilePos{X: x, Y: y} }
	w := buildFenceWorld(t)
	layFence(t, w, zigzagAssetID, tp(10, 10), tp(13, 12))
	layFence(t, w, fenceTestAssetID, tp(30, 10), tp(33, 12))
	tiles := []sim.TilePos{tp(10, 10), tp(11, 10), tp(13, 10), tp(10, 11), tp(10, 12), tp(13, 12)}
	bare := []string{"corner-tl", "h-odd", "corner-tr-odd", "v-odd", "corner-bl", "corner-br-odd"}
	var snow []string
	for _, s := range bare {
		snow = append(snow, "winter-snowy-"+s)
	}
	ranch, _ := zigzagStates(t, w, fenceTestAssetID, []sim.TilePos{tp(30, 10), tp(31, 10), tp(30, 11)})
	sweep := func(cover int) {
		mustSend(t, w, func(world *sim.World) {
			world.Settings.SnowTierDusting, world.Settings.SnowTierLight, world.Settings.SnowTierDeep = 1, 20, 60
			world.Environment.SnowCoverX100 = cover * 100
			sim.RegenObjectRefresh(world, time.Now().UTC())
		})
	}
	check := func(when string, want []string, wantSnowy int) {
		t.Helper()
		if got, snowy := zigzagStates(t, w, zigzagAssetID, tiles); !slices.Equal(got, want) || snowy != wantSnowy {
			t.Errorf("%s: %v with %d snowy, want %v with %d", when, got, snowy, want, wantSnowy)
		}
	}
	check("laid without snow", bare, 0)
	for _, cover := range []int{5, 45, 80} {
		sweep(cover)
		check("under snow", snow, 10)
	}
	// Down from the pen's corner: the new ones and the corner, now a join, have snow at once.
	layFence(t, w, zigzagAssetID, tp(13, 12), tp(13, 14))
	check("laid in the snow", append(slices.Clone(snow[:5]), "winter-snowy-tee-w-odd"), 12)
	sweep(0)
	check("melted", append(slices.Clone(bare[:5]), "tee-w-odd"), 0)
	if got, _ := zigzagStates(t, w, fenceTestAssetID, []sim.TilePos{tp(30, 10), tp(31, 10), tp(30, 11)}); !slices.Equal(got, ranch) {
		t.Errorf("the ranch fence changed from %v to %v", ranch, got)
	}
}

// An animal in a pen of the second fence stays in, with the ranch fence's gate in it too,
// which people walk through.
func TestGrazerPennedByTheZigzagFence(t *testing.T) {
	inside := sim.TilePos{X: 12, Y: 12}
	w := buildGrazerWorld(t, inside)
	buildPenOf(t, w, zigzagAssetID, 10, 10, 15, 14, 12)
	mustSend(t, w, func(world *sim.World) {
		if got := len(sim.GrazerRegion(world, world.Actors[cowID])); got != 11 { // 4 x 3, less the cow's own tile
			t.Errorf("the cow reaches %d tiles, want 11", got)
		}
		grid, err := sim.BuildWalkGrid(world)
		if err != nil {
			t.Error(err)
			return
		}
		if sim.FindPath(grid, sim.GridPoint{X: 30, Y: 30}, inside) == nil {
			t.Error("nobody can walk in by the gate")
		}
		if grid.CanWalk(10, 12) {
			t.Error("people walk through the fence")
		}
	})
}

// A fence without a broken state is never chosen for damage, not by the timer and not by an
// operator, in every piece and with snow too.
func TestFenceWithoutABreakNeverBreaks(t *testing.T) {
	w, cancel, _ := buildMinorWorksWorld(t)
	defer cancel()
	zigzag := zigzagTestAsset()
	mustSend(t, w, func(world *sim.World) {
		for id, o := range world.VillageObjects { // nothing else may be chosen
			if o.AssetID == fenceAssetID || o.AssetID == "crate-asset" {
				delete(world.VillageObjects, id)
			}
		}
		world.Assets[zigzagAssetID] = zigzag
		// Each state between two straight pieces, as a break of the ranch fence needs it.
		for i, s := range zigzag.States {
			for dx, state := range []string{"h", s.State, "h"} {
				id := sim.VillageObjectID(s.State + "-" + string(rune('a'+dx)))
				world.VillageObjects[id] = &sim.VillageObject{ID: id, AssetID: zigzagAssetID, CurrentState: state,
					Pos: sim.TilePos{X: 30 + i/16*4 + dx, Y: 5 + i%16}.Center()}
			}
		}
	})
	now := time.Now().UTC()
	for _, v := range []float64{0, 0.25, 0.5, 0.75, 0.99} {
		if got := rollMinor(t, w, now, 0, v, v); got != nil {
			t.Fatalf("the timer broke %s", got.ID)
		}
	}
	if _, err := w.Send(sim.ForceMinorWork("", "", &seqRoller{vals: []float64{0, 0}})); !errors.Is(err, sim.ErrNoMinorWorkSite) {
		t.Errorf("an operator breaks any: err = %v, want ErrNoMinorWorkSite", err)
	}
	for _, s := range zigzag.States {
		id := sim.VillageObjectID(s.State + "-b")
		if _, err := w.Send(sim.ForceMinorWork(id, "", &seqRoller{vals: []float64{0, 0}})); !errors.Is(err, sim.ErrNotMinorWorkCandidate) {
			t.Errorf("an operator breaks %s: err = %v, want ErrNotMinorWorkCandidate", id, err)
		}
		if _, err := w.Send(sim.SetObjectDamage(id, "damage")); !errors.Is(err, sim.ErrNotDamageable) {
			t.Errorf("damage on %s: err = %v, want ErrNotDamageable", id, err)
		}
	}
}
