package sim

import (
	"slices"
	"testing"
)

func TestOnToldWay(t *testing.T) {
	told := []GridPoint{{X: 1}, {X: 2}, {X: 3}, {X: 4}, {X: 5}, {X: 6}, {X: 7}, {X: 8}}
	a := &Actor{Pos: Position{X: 2}, MoveIntent: &MoveIntent{Path: told}}
	other := append([]GridPoint(nil), told[1:]...)
	other[5].Y = 1 // far down the way, to the same end
	for name, tc := range map[string]struct {
		way  []GridPoint
		want bool
	}{
		"the rest of it":              {told[1:], true},
		"another way further on":      {other, false},
		"a shorter one":               {told[1:4], false},
		"a wait, not told yet":        {told[1:2], false},
		"from a tile that is not his": {told[2:], false},
	} {
		if got := onToldWay(a, tc.way); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	a.MoveIntent.Path = told[1:2]
	if !onToldWay(a, told[1:2]) {
		t.Error("a wait told already counts as told")
	}
}

// Whoever gets no nearer for the watchdog's whole window goes straight on, whatever way
// round there is: two ways round, each of which leads to the other, would hold them.
func TestChooseWay_StraightOnWhenNoWayRoundLedAnywhere(t *testing.T) {
	w := &World{Terrain: &Terrain{Area: StartArea(), Data: make([]byte, StartMapW*StartMapH)}, Actors: map[ActorID]*Actor{}}
	for i := range w.Terrain.Data {
		w.Terrain.Data[i] = TerrainDirt
	}
	grid, err := buildWalkGrid(w)
	if err != nil {
		t.Fatal(err)
	}
	from, to := GridPoint{X: 100, Y: 100}, GridPoint{X: 110, Y: 100}
	straight := FindPath(grid, from, to)
	walker := &Actor{ID: "walker", Pos: from, MoveIntent: &MoveIntent{Path: straight}}
	w.Actors["walker"] = walker
	w.Actors["stands"] = &Actor{ID: "stands", Pos: straight[2]}
	if way := chooseWay(w, walker, grid, straight); slices.Contains(way, straight[2]) {
		t.Fatalf("not round the one who stands there: %v", way)
	}
	walker.MoveIntent.NoProgressTicks = LivelockNoProgressThreshold
	if way := chooseWay(w, walker, grid, straight); !slices.Equal(way, straight) {
		t.Errorf("after so long still not straight on: %v", way)
	}
}
