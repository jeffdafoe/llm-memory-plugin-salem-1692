package sim

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// written makes land out of written land.
func written(t *testing.T, x, y int, rows ...string) *Terrain {
	t.Helper()
	land := &Terrain{Area: Area{X: x, Y: y, W: len(rows[0]), H: len(rows)}}
	land.Data = make([]byte, land.Size())
	if _, err := land.draw(land.Area, rows); err != nil {
		t.Fatal(err)
	}
	return land
}

func readBack(land *Terrain) []string {
	_, rows := land.Written(land.Area)
	return rows
}

// What meets the edge goes on: water, thick woods, and roads that are not too wide. Each
// side for itself.
func TestGrow(t *testing.T) {
	land := written(t, 3, -1,
		"2114568",
		"3222229",
		"1222225",
		"1777774",
	)
	was := land.Version()
	for _, c := range []struct {
		side  Side
		count int
		drawn []string
		area  Area
		added Area
		want  []string
	}{
		{SideNorth, 2, nil, Area{X: 3, Y: -3, W: 7, H: 6}, Area{X: 3, Y: -3, W: 7, H: 2},
			[]string{"3114568", "3114568", "2114568", "3222229", "1222225", "1777774"}},
		{SideSouth, 1, nil, Area{X: 3, Y: -1, W: 7, H: 5}, Area{X: 3, Y: 3, W: 7, H: 1},
			[]string{"2114568", "3222229", "1222225", "1777774", "1333334"}},
		{SideWest, 3, nil, Area{X: 0, Y: -1, W: 10, H: 4}, Area{X: 0, Y: -1, W: 3, H: 4},
			[]string{"3332114568", "3333222229", "1111222225", "1111777774"}},
		{SideEast, 2, nil, Area{X: 3, Y: -1, W: 9, H: 4}, Area{X: 10, Y: -1, W: 2, H: 4},
			[]string{"211456888", "322222933", "122222555", "177777444"}},
		// Drawn, with some tiles left to the rule.
		{SideNorth, 2, []string{"8888888", "8.1..88"}, Area{X: 3, Y: -3, W: 7, H: 6}, Area{X: 3, Y: -3, W: 7, H: 2},
			[]string{"8888888", "8114588", "2114568", "3222229", "1222225", "1777774"}},
		{SideEast, 1, []string{"1", ".", "6", "."}, Area{X: 3, Y: -1, W: 8, H: 4}, Area{X: 10, Y: -1, W: 1, H: 4},
			[]string{"21145681", "32222293", "12222256", "17777744"}},
	} {
		grown, added, err := land.Grow(c.side, c.count, c.drawn)
		if err != nil {
			t.Fatalf("%s %d: %v", c.side, c.count, err)
		}
		if grown.Area != c.area || added != c.added || !slices.Equal(readBack(grown), c.want) {
			t.Errorf("%s by %d %v: %+v, added %+v\n%s\nwant %+v, added %+v\n%s", c.side, c.count, c.drawn,
				grown.Area, added, strings.Join(readBack(grown), "\n"), c.area, c.added, strings.Join(c.want, "\n"))
		}
		if err := grown.Validate(); err != nil {
			t.Error(err)
		}
		// Every tile that was there has its number and its ground still.
		for i := range land.Data {
			at := land.Tile(i)
			if tile, ok := grown.At(at.X, at.Y); !ok || tile != land.Data[i] {
				t.Errorf("%s: tile %v was %d and is %d", c.side, at, land.Data[i], tile)
			}
		}
	}
	if land.Version() != was {
		t.Error("the land that was there has changed")
	}
}

func TestGrowRefused(t *testing.T) {
	land := written(t, 0, 0, "222", "222")
	for _, c := range []struct {
		name  string
		side  Side
		count int
		drawn []string
	}{
		{"no side", "", 1, nil},
		{"another side", "up", 1, nil},
		{"nothing", SideNorth, 0, nil},
		{"smaller", SideNorth, -1, nil},
		{"too long a side", SideEast, MaxMapSide, nil},
		{"a count past every int", SideEast, 1 << 62, nil},
		{"too few rows", SideNorth, 2, []string{"333"}},
		{"too narrow a row", SideNorth, 1, []string{"33"}},
		{"rows for the other direction", SideWest, 1, []string{"33"}},
		{"a tile 0", SideNorth, 1, []string{"303"}},
		{"a letter", SideNorth, 1, []string{"3x3"}},
		{"a space", SideNorth, 1, []string{"3 3"}},
		{"two bytes for a letter", SideNorth, 1, []string{"3é"}},
	} {
		if grown, _, err := land.Grow(c.side, c.count, c.drawn); !errors.Is(err, ErrInvalidPart) && !errors.Is(err, ErrInvalidTerrain) {
			t.Errorf("%s: %+v, %v", c.name, grown, err)
		}
	}
	wide := &Terrain{Area: Area{W: 512, H: 512}, Data: bytes.Repeat([]byte{TerrainDirt}, 512*512)}
	if _, _, err := wide.Grow(SideSouth, 1, nil); !errors.Is(err, ErrInvalidTerrain) {
		t.Errorf("past the largest size: %v", err)
	}
}

// A road along the edge, or a field at it, does not become a road as wide as it is long.
func TestEdgeRuns(t *testing.T) {
	land := written(t, -5, 10,
		"111111122264114",
		"222222222222222",
	)
	var got []EdgeRun
	for _, run := range land.EdgeRuns(SideNorth) {
		run.tiles = nil
		got = append(got, run)
	}
	want := []EdgeRun{{Kind: "water", From: 5, To: 5}, {Kind: "road", From: 6, To: 9}}
	if !slices.EqualFunc(got, want, func(a, b EdgeRun) bool { return a.Kind == b.Kind && a.From == b.From && a.To == b.To }) {
		t.Errorf("%+v, want %+v", got, want)
	}
	grown, _, err := land.Grow(SideNorth, 1, []string{"33333333333.111"})
	if err != nil {
		t.Fatal(err)
	}
	for i, run := range land.EdgeRuns(SideNorth) {
		if on := run.GoesOn(grown, SideNorth); on != (i == 1) {
			t.Errorf("%s from %d on goes on: %v", run.Kind, run.From, on)
		}
	}
	if len(land.EdgeRuns(SideSouth)) != 0 {
		t.Error("something meets the south edge")
	}
}

func TestPaint(t *testing.T) {
	land := written(t, -2, -1, "2222", "2222", "2222")
	painted, changed, err := land.Paint(-1, 0, []string{"1.2", "555"})
	if err != nil || changed != 4 || !slices.Equal(readBack(painted), []string{"2222", "2122", "2555"}) {
		t.Errorf("%d tiles changed, %v\n%s", changed, err, strings.Join(readBack(painted), "\n"))
	}
	if !slices.Equal(readBack(land), []string{"2222", "2222", "2222"}) {
		t.Error("the land that was there has changed")
	}
	for _, c := range []struct {
		x, y int
		rows []string
	}{
		{-3, 0, []string{"1"}}, {0, -2, []string{"1"}}, {2, 0, []string{"1"}}, {0, 2, []string{"1"}},
		{1, 0, []string{"11"}}, {0, 1, []string{"1", "1"}}, {0, 0, nil}, {0, 0, []string{""}},
		{0, 0, []string{"11", "1"}}, {1 << 62, 0, []string{"11"}}, {-1 << 63, 0, []string{"11"}}, {0, 0, []string{"a"}},
	} {
		if _, _, err := land.Paint(c.x, c.y, c.rows); !errors.Is(err, ErrInvalidPart) {
			t.Errorf("(%d,%d) %q: %v", c.x, c.y, c.rows, err)
		}
	}
	from, rows := land.Written(Area{X: 0, Y: -9, W: 100, H: 9})
	if from != (Area{X: 0, Y: -1, W: 2, H: 1}) || !slices.Equal(rows, []string{"22"}) {
		t.Errorf("a part that goes past the land: %+v %q", from, rows)
	}
	if _, rows := land.Written(Area{X: 50, Y: 0, W: 1, H: 1}); rows != nil {
		t.Errorf("a part off the land: %q", rows)
	}
}

func TestTakenBack(t *testing.T) {
	before := written(t, 0, 0, "2888", "2222")
	grown, _, err := before.Grow(SideEast, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	now, _, err := grown.Paint(2, 0, []string{"3311"}) // two tiles of the old edge, two new ones
	if err != nil {
		t.Fatal(err)
	}
	g := LandGrowth{ID: 1, Before: before}
	for _, ground := range []bool{false, true} {
		small, painted, err := g.TakenBack(now, ground)
		want := []string{"2833", "2222"}
		if ground {
			want = []string{"2888", "2222"}
		}
		if err != nil || small.Area != before.Area || painted != 2 || !slices.Equal(readBack(small), want) {
			t.Errorf("ground %v: %+v, %d painted, %v\n%s", ground, small.Area, painted, err, strings.Join(readBack(small), "\n"))
		}
	}
	if !slices.Equal(readBack(before), []string{"2888", "2222"}) {
		t.Error("what the database gave has changed")
	}
	if _, _, err := g.TakenBack(before, false); !errors.Is(err, ErrInvalidPart) {
		t.Errorf("taken back twice: %v", err)
	}
	if _, _, err := (LandGrowth{Before: grown}).TakenBack(before, false); !errors.Is(err, ErrInvalidPart) {
		t.Errorf("larger than the land: %v", err)
	}
}

// A growth is taken back only while nobody and nothing is on it. The land that would go is
// the row of the picture above cartTile(0,0) and everything beyond.
func TestTakeBackGrowth(t *testing.T) {
	at := cartTile
	keep := Area{X: cartTestAt.X, Y: cartTestAt.Y, W: 60, H: 60}
	walker := func(pos GridPoint, to GridPoint, way ...GridPoint) *Actor {
		return &Actor{ID: "ann", DisplayName: "Ann", Pos: pos, MoveIntent: &MoveIntent{Destination: NewPositionDestination(to), Path: way}}
	}
	for _, c := range []struct {
		name string
		put  func(w *World)
		want string // a piece of the refusal; "" when it can be taken back
	}{
		{"nothing there", func(w *World) {}, ""},
		{"a tree on it", func(w *World) { putCartObject(w, "tree", at(4, -1)) }, "object tree"},
		{"a tree at the edge", func(w *World) { putCartObject(w, "tree", at(4, 0)) }, ""},
		{"a wall that reaches over", func(w *World) {
			w.Assets["wall"].FootprintTop = 2
			putCartObject(w, "wall", at(4, 1))
		}, "object wall"},
		{"a door that opens on it", func(w *World) {
			up, none := -1, 0
			w.Assets["wall"].DoorOffsetX, w.Assets["wall"].DoorOffsetY = &none, &up
			putCartObject(w, "wall", at(4, 0))
		}, "object wall"},
		{"somebody on it", func(w *World) { w.Actors["ann"] = &Actor{ID: "ann", DisplayName: "Ann", Pos: at(3, -5)} }, "Ann at"},
		{"somebody at the edge", func(w *World) { w.Actors["ann"] = &Actor{ID: "ann", DisplayName: "Ann", Pos: at(3, 0)} }, ""},
		{"somebody goes there", func(w *World) { w.Actors["ann"] = walker(at(3, 0), at(3, -4)) }, "Ann, who is on the way"},
		{"somebody crosses it", func(w *World) {
			w.Actors["ann"] = walker(at(3, 0), at(5, 0), at(3, 0), at(3, -1), at(4, -1), at(5, -1), at(5, 0))
		}, "Ann, who is on the way"},
		{"somebody has left it", func(w *World) {
			w.Actors["ann"] = walker(at(3, 0), at(3, 2), at(3, -2), at(3, -1), at(3, 0), at(3, 1), at(3, 2))
		}, ""},
		{"a cart on it", func(w *World) {
			w.Environment.Carts = map[CartID]*Cart{"ox": {ID: "ox", Kind: CartKindOx, At: at(9, -4), Facing: "east"}}
		}, "cart ox"},
		{"a cart whose home it is", func(w *World) {
			w.Environment.Carts = map[CartID]*Cart{"ox": {ID: "ox", Kind: CartKindOx, At: at(20, 20), Facing: "east", Home: &CartStand{At: at(9, -4), Facing: "east"}}}
		}, "cart ox"},
		{"a cart elsewhere", func(w *World) {
			w.Environment.Carts = map[CartID]*Cart{"ox": {ID: "ox", Kind: CartKindOx, At: at(20, 20), Facing: "east"}}
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := cartVillage(t, strings.Repeat(strings.Repeat(".", 40)+"\n", 40))
			c.put(w)
			large, small := w.Terrain, onLand(w.Terrain, keep, 0)
			_, dry := CheckTakeBack(keep).Fn(w)
			if w.Terrain != large {
				t.Fatal("the check changed the land")
			}
			_, err := TakeBackGrowth(small, large.Version()).Fn(w)
			if (dry == nil) != (err == nil) {
				t.Errorf("the dry run says %v, and then it is %v", dry, err)
			}
			if c.want == "" {
				if err != nil || w.Terrain != small {
					t.Errorf("not taken back: %v", err)
				}
				return
			}
			var inUse ErrLandInUse
			if !errors.As(err, &inUse) || !strings.Contains(err.Error(), c.want) || w.Terrain != large {
				t.Errorf("err = %v, want one that names %q", err, c.want)
			}
		})
	}
	w := cartVillage(t, "....")
	if _, err := TakeBackGrowth(onLand(w.Terrain, keep, 0), "another").Fn(w); !errors.Is(err, ErrLandChanged) {
		t.Errorf("on land that somebody has painted since: %v", err)
	}
}

// The refusal stays readable when a whole wood is in the way.
func TestLandInUseIsShort(t *testing.T) {
	err := ErrLandInUse{What: slices.Repeat([]InTheWay{{Kind: "person", Name: "Ann"}}, 50)}
	if text := err.Error(); len(text) > 200 || !strings.HasSuffix(text, ", and 42 more") {
		t.Error(text)
	}
}

// Of two checkpoints at one time the second begins with the village as it is after the
// first one's write, so it never writes an older one over a newer one. And who waits for his
// turn gives up when his time is over.
func TestCheckpointsTakeTurns(t *testing.T) {
	w := NewWorld(Repository{})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second) // everything here ends with it
	defer cancel()
	go w.Run(ctx)
	var writing atomic.Int32
	started, goOn := make(chan int, 3), make(chan struct{})
	save := func(_ context.Context, cp *CheckpointSnapshot) error {
		if writing.Add(1) != 1 {
			t.Error("two checkpoints write at one time")
		}
		defer writing.Add(-1)
		started <- len(cp.VillageObjects)
		select {
		case <-goOn:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	next := func(want int) {
		t.Helper()
		select {
		case n := <-started:
			if n != want {
				t.Errorf("it has %d things, want %d", n, want)
			}
		case <-ctx.Done():
			t.Fatal("it does not begin")
		}
	}
	done := make(chan error, 2)
	run := func() { _, err := CheckpointNow(ctx, w, save); done <- err }
	go run()
	next(0)

	short, stop := context.WithTimeout(ctx, 20*time.Millisecond)
	defer stop()
	if _, err := CheckpointNow(short, w, save); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("one that waits too long: %v", err)
	}

	go run()
	time.Sleep(20 * time.Millisecond) // it gets as far as it can
	// A thing that comes while the first one writes is in the second one.
	if _, err := w.SendContext(ctx, Command{Fn: func(w *World) (any, error) {
		w.VillageObjects["new"] = &VillageObject{ID: "new", PlacedBy: "a", AssetID: "a"}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	close(goOn)
	next(1)
	for range 2 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}
