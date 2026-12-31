package sim

import (
	"context"
	"slices"
	"testing"
	"time"
)

// seen_ground_internal_test.go — LLM-1693: what a player has seen, over each way to a tile and
// over a change of the land.

func seenTiles(g *SeenGround) (n int) {
	for i := range g.Area().Size() {
		if t := g.Area().Tile(i); g.Has(t.X, t.Y) {
			n++
		}
	}
	return n
}

func TestInSight(t *testing.T) {
	at := TilePos{X: -7, Y: 3}
	for off, want := range map[TileOffset]bool{
		{}: true, {DX: 11}: true, {DX: -11}: true, {DY: 11}: true, {DX: 11, DY: 3}: true,
		{DX: 12}: false, {DY: -12}: false, {DX: 11, DY: 4}: false, {DX: 9, DY: 9}: false, {DX: 8, DY: 8}: true,
	} {
		if got := InSight(at, at.Add(off), 11); got != want {
			t.Errorf("%+v: %v, want %v", off, got, want)
		}
	}
}

func TestSeenGround_LookingRound(t *testing.T) {
	land := Area{X: -30, Y: -20, W: 61, H: 41}
	var none *SeenGround
	first := none.lookedFrom(TilePos{X: 0, Y: 0}, 5, land)
	for y := land.Y - 3; y < land.Y+land.H+3; y++ {
		for x := land.X - 3; x < land.X+land.W+3; x++ {
			if first.Has(x, y) != InSight(TilePos{}, TilePos{X: x, Y: y}, 5) {
				t.Fatalf("(%d, %d): %v", x, y, first.Has(x, y))
			}
		}
	}
	if none.Has(0, 0) {
		t.Error("a player without a record has seen something")
	}
	if first.lookedFrom(TilePos{}, 5, land) != first {
		t.Error("nothing new makes a new record")
	}
	before := slices.Clone(first.Bits())
	second := first.lookedFrom(TilePos{X: 3, Y: 0}, 5, land)
	if !slices.Equal(first.Bits(), before) {
		t.Error("a look changes the record that others have")
	}
	if !second.Has(-5, 0) || !second.Has(8, 0) || first.Has(8, 0) {
		t.Error("a second look must add to the first")
	}
	// At the corner, and from outside the land.
	corner := none.lookedFrom(TilePos{X: land.X, Y: land.Y}, 5, land)
	if !corner.Has(land.X, land.Y) || corner.Has(land.X+land.W-1, land.Y+1) {
		t.Error("the patch at the corner runs over the edge")
	}
	if n := seenTiles(none.lookedFrom(TilePos{X: 500, Y: 500}, 5, land)); n != 0 {
		t.Errorf("%d tiles seen from far outside", n)
	}
}

func TestSeenGround_TheLandChanges(t *testing.T) {
	land := Area{X: -30, Y: -20, W: 61, H: 41}
	at := TilePos{X: -28, Y: -18}
	var none *SeenGround
	was := none.lookedFrom(at, 4, land)
	grown := Area{X: -43, Y: -31, W: 74, H: 52} // north and west, by no multiple of 8
	is := was.lookedFrom(at, 4, grown)
	for i := range grown.Size() {
		if p := grown.Tile(i); is.Has(p.X, p.Y) != InSight(at, p, 4) {
			t.Fatalf("grown: %+v is %v", p, is.Has(p.X, p.Y))
		}
	}
	elsewhere := TilePos{X: 20, Y: 10}
	back := is.lookedFrom(elsewhere, 4, land)
	for i := range land.Size() {
		if p := land.Tile(i); back.Has(p.X, p.Y) != (InSight(at, p, 4) || InSight(elsewhere, p, 4)) {
			t.Fatalf("taken back: %+v is %v", p, back.Has(p.X, p.Y))
		}
	}
}

func TestNewSeenGround_WrongSize(t *testing.T) {
	for _, c := range []struct {
		area  Area
		bytes int
		ok    bool
	}{{Area{W: 3, H: 3}, 2, true}, {Area{W: 4, H: 4}, 2, true}, {Area{W: 3, H: 3}, 1, false}, {Area{W: 3, H: 3}, 3, false}, {Area{}, 0, false}, {Area{W: -1, H: -8}, 1, false}} {
		if _, err := NewSeenGround(c.area, make([]byte, c.bytes)); (err == nil) != c.ok {
			t.Errorf("%+v with %d bytes: %v", c.area, c.bytes, err)
		}
	}
}

func TestPlayerSight(t *testing.T) {
	for set, want := range map[int]int{0: DefaultPlayerSight, -3: DefaultPlayerSight, 1: 1, 20: 20, 5000: MaxPlayerSight} {
		if got := (&WorldSettings{PlayerSightTiles: set}).PlayerSight(); got != want {
			t.Errorf("%d: %d, want %d", set, got, want)
		}
	}
}

// Every command ends with a look, whatever brought the player to his tile.
func TestPlayersLookRound(t *testing.T) {
	w := NewWorld(Repository{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w.Actors["pc"] = &Actor{ID: "pc", Kind: KindPC, Pos: TilePos{X: 5, Y: 5}}
	w.Actors["npc"] = &Actor{ID: "npc", Kind: KindNPCShared, Pos: TilePos{X: 5, Y: 5}}
	w.AwayActors["gone"] = &Actor{ID: "gone", Kind: KindPC, Pos: TilePos{X: 5, Y: 5}, Away: &AwayRecord{Status: AwayTraveling}}
	go w.Run(ctx)
	do := func(f func()) *Snapshot {
		t.Helper()
		sendCtx, done := context.WithTimeout(ctx, 5*time.Second)
		defer done()
		if _, err := w.SendContext(sendCtx, Command{Fn: func(*World) (any, error) { f(); return nil, nil }}); err != nil {
			t.Fatal(err)
		}
		return w.Published()
	}
	snap := do(func() {})
	first := snap.Actors["pc"].Seen
	if !first.Has(5, 5) || first.Has(60, 5) || snap.PlayerSight != DefaultPlayerSight {
		t.Fatalf("after the first command: %v %v, sight %d", first.Has(5, 5), first.Has(60, 5), snap.PlayerSight)
	}
	if snap.Actors["npc"].Seen != nil || w.AwayActors["gone"].Seen != nil {
		t.Error("only a player in the village looks round")
	}
	if do(func() {}).Actors["pc"].Seen != first {
		t.Error("who stands still has a new record")
	}
	moved := do(func() { w.Actors["pc"].Pos = TilePos{X: 60, Y: 5} }).Actors["pc"].Seen
	if !moved.Has(5, 5) || !moved.Has(60, 5) || first.Has(60, 5) {
		t.Error("the new tile is not seen, or the old snapshot has changed")
	}
	passed := do(func() {
		w.Actors["pc"].Pos = TilePos{X: 100, Y: 40}
		w.Actors["pc"].Pos = TilePos{X: 60, Y: 5}
	}).Actors["pc"].Seen
	if passed != moved {
		t.Error("only the tile where the command leaves him counts")
	}
	wider := do(func() { w.Settings.PlayerSightTiles = 20 }).Actors["pc"].Seen
	if !wider.Has(79, 5) || moved.Has(79, 5) {
		t.Error("a wider sight must show at once")
	}
	land := StartArea()
	land.Y, land.H = land.Y-10, land.H+10
	grown := do(func() { w.Terrain = &Terrain{Area: land, Data: make([]byte, land.Size())} }).Actors["pc"].Seen
	if grown.Area() != land || !grown.Has(5, 5) || !grown.Has(79, 5) {
		t.Errorf("on the grown land: %+v", grown.Area())
	}
	// Somebody goes away, and the new land is taken back and made again meanwhile.
	north := TilePos{X: 5, Y: land.Y + 1}
	do(func() { w.Actors["pc"].Pos = north })
	do(func() {
		a := w.Actors["pc"]
		delete(w.Actors, "pc")
		a.Away = &AwayRecord{Status: AwayTraveling}
		w.AwayActors["pc"] = a
	})
	if !w.AwayActors["pc"].Seen.Has(north.X, north.Y) {
		t.Fatal("he has not seen the north")
	}
	do(func() { w.Terrain = nil }) // the land of the start
	do(func() { w.Terrain = &Terrain{Area: land, Data: make([]byte, land.Size())} })
	if g := w.AwayActors["pc"].Seen; g.Area() != land || g.Has(north.X, north.Y) || !g.Has(5, 5) {
		t.Errorf("away: %+v, the new north %v, the old place %v", g.Area(), g.Has(north.X, north.Y), g.Has(5, 5))
	}
	// He comes back to the tile that he left from.
	back := do(func() {
		a := w.AwayActors["pc"]
		delete(w.AwayActors, "pc")
		a.Away = nil
		w.Actors["pc"] = a
	}).Actors["pc"].Seen
	if !back.Has(north.X, north.Y) || back.Has(north.X+40, north.Y) {
		t.Errorf("back again: his tile %v, far off %v", back.Has(north.X, north.Y), back.Has(north.X+40, north.Y))
	}
}
