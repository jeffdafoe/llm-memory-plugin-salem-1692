package sim

import "testing"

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
