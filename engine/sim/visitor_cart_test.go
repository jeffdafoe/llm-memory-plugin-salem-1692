package sim_test

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// visitor_cart_test.go — LLM-1582: the cider mill's trader comes with a horse and a cart,
// ties it up at the post by the mill, and goes home with it.

const traderPost = sim.VillageObjectID("post")

// postByTheMill puts a hitching post a few tiles from the mill's door.
func postByTheMill(w *sim.World) {
	w.Assets["hitching-post"] = &sim.Asset{ID: "hitching-post", Name: sim.HitchingPostAsset, Category: "prop", IsObstacle: true}
	house := w.Assets["tavern-asset"]
	house.FootprintRight, house.FootprintBottom = 1, 2 // its door lies on its own ground, or nobody gets in
	at := w.VillageObjects["cider_mill"].Pos.Tile()
	at.X, at.Y = at.X+4, at.Y+8
	w.VillageObjects[traderPost] = &sim.VillageObject{ID: traderPost, AssetID: "hitching-post", Pos: at.Center()}
}

// theCart is the one cart in the village. It runs on the world's goroutine, where a test
// must not be ended: without a cart it says so and gives an empty one.
func theCart(t *testing.T, w *sim.World) *sim.Cart {
	t.Helper()
	if len(w.Environment.Carts) != 1 {
		t.Errorf("%d carts in the village, want his alone", len(w.Environment.Carts))
	}
	for _, c := range w.Environment.Carts {
		return c
	}
	return &sim.Cart{}
}

func TestTheTraderComesAndGoesWithHisCart(t *testing.T) {
	now := visitorSpawnDaytime
	w, tick, in := ciderTraderWorld(t, postByTheMill)
	var gone []sim.CartID
	w.Subscribe(sim.SubscriberFunc(func(_ *sim.World, e sim.Event) {
		if e, ok := e.(*sim.CartChanged); ok && e.Cart == nil {
			gone = append(gone, e.ID)
		}
	}))
	step := func(most int, until func(*sim.World) bool) {
		t.Helper()
		done := false
		for i := 0; i < most && !done; i++ {
			now = now.Add(sim.LocomotionTickInterval)
			tickLoco(t, w, now)
			in(func(w *sim.World) { done = until(w) })
		}
		if !done {
			in(func(w *sim.World) {
				for id, c := range w.Environment.Carts {
					t.Errorf("%s: %+v, he at %v with the walk %+v", id, *c, w.Actors[c.Owner].Pos, w.Actors[c.Owner].MoveIntent)
				}
			})
			t.Fatal("it never came to that")
		}
	}
	if tm := tick(now); tm.SpawnedTrader != 1 {
		t.Fatalf("spawned %+v", tm)
	}
	var id sim.ActorID
	in(func(w *sim.World) {
		a, c := theTrader(t, w), theCart(t, w)
		id = a.ID
		if c.Kind != sim.CartKindHorse || c.Owner != a.ID || c.Driver != a.ID || c.Load["basket"] != 2 || c.Load["keg"] != 0 {
			t.Errorf("he comes with %+v, want a horse cart of his own with two baskets", c)
		}
		if a := sim.StartArea(); c.At.X != a.X && c.At.Y != a.Y && c.At.X != a.X+a.W-2 && c.At.Y != a.Y+a.H-2 {
			t.Errorf("he comes in at %v, not at the map's edge", c.At)
		}
	})
	step(1200, func(w *sim.World) bool { return theCart(t, w).Driver == "" })
	in(func(w *sim.World) {
		if c := theCart(t, w); c.Post != traderPost {
			t.Errorf("tied to %q", c.Post)
		}
		if mi := w.Actors[id].MoveIntent; mi == nil || mi.Destination.StructureID == nil || *mi.Destination.StructureID != "cider_mill" {
			t.Errorf("he does not go in to Reuben: %+v", mi)
		}
	})
	step(60, func(w *sim.World) bool { return w.Actors[id].MoveIntent == nil })

	// Reuben sells him a keg and takes his apples: the cart shows it.
	in(func(w *sim.World) {
		w.Actors[id].Inventory[sim.CiderKeg] = 1
		w.Actors[id].Inventory["apples"] = 0
	})
	now = now.Add(time.Minute)
	tick(now)
	in(func(w *sim.World) {
		if c := theCart(t, w); c.Load["keg"] != 1 || c.Load["basket"] != 0 {
			t.Errorf("on the cart: %v, want the keg", c.Load)
		}
		// Nobody else takes it.
		w.Actors["prudence"].Pos, w.Actors["prudence"].InsideStructureID = theCart(t, w).At, ""
		if _, err := sim.DriveCart("prudence", theCart(t, w).ID, sim.Position{X: 20, Y: -16}, now).Fn(w); err == nil {
			t.Error("Prudence drives off with his cart")
		}
		now = w.Actors[id].VisitorState.ExpiresAt.Add(time.Second)
	})

	// Daybreak: from the mill back to the cart, and out by a road with it.
	tick(now)
	step(1500, func(w *sim.World) bool { return w.Actors[id] == nil })
	if len(gone) != 1 {
		t.Errorf("the cart left %d times", len(gone))
	}
	in(func(w *sim.World) {
		if len(w.Environment.Carts) != 0 {
			t.Errorf("left behind: %+v", w.Environment.Carts)
		}
	})
}

// Where a cart cannot come he comes on foot, and nothing else is different.
func TestTheTraderOnFoot(t *testing.T) {
	for name, change := range map[string]func(*sim.World){
		"no post": func(*sim.World) {},
		"no room at the post": func(w *sim.World) {
			postByTheMill(w)
			post := w.VillageObjects[traderPost].Pos.Tile()
			w.Assets["rock"] = &sim.Asset{ID: "rock", Category: "nature", IsObstacle: true}
			for x := -2; x <= 2; x++ {
				if x != 0 {
					id := sim.VillageObjectID(string(rune('m' + x)))
					w.VillageObjects[id] = &sim.VillageObject{ID: id, AssetID: "rock", Pos: sim.Position{X: post.X + x, Y: post.Y}.Center()}
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, tick, in := ciderTraderWorld(t, change)
			if tm := tick(visitorSpawnDaytime); tm.SpawnedTrader != 1 {
				t.Fatalf("he did not come: %+v", tm)
			}
			in(func(w *sim.World) {
				a := theTrader(t, w)
				if len(w.Environment.Carts) != 0 || a.MoveIntent == nil || a.MoveIntent.Destination.Kind == sim.MoveDestinationCart {
					t.Errorf("carts %v, his walk %+v", w.Environment.Carts, a.MoveIntent)
				}
			})
		})
	}
}

// The engine starts again while he is on the road: his walks are not saved, so at the
// next tick he takes the cart where it stands and goes on. One without its traveler goes.
func TestTheTradersCartAfterARestart(t *testing.T) {
	now := visitorSpawnDaytime
	w, tick, in := ciderTraderWorld(t, postByTheMill)
	tick(now)
	for range 20 {
		tickLoco(t, w, now)
	}
	var id sim.ActorID
	in(func(w *sim.World) {
		a := theTrader(t, w)
		id = a.ID
		a.MoveIntent = nil // as a restart leaves him
	})
	tickLoco(t, w, now)
	in(func(w *sim.World) {
		if c := theCart(t, w); c.Driver != "" {
			t.Fatalf("somebody leads it: %+v", c)
		}
	})
	tick(now.Add(time.Minute))
	in(func(w *sim.World) {
		if c := theCart(t, w); c.Driver != id {
			t.Errorf("he did not take it again: %+v", c)
		}
		w.Actors[id].MoveIntent = nil
	})
	tickLoco(t, w, now)
	in(func(w *sim.World) { delete(w.Actors, id) })
	tick(now.Add(2 * time.Minute))
	in(func(w *sim.World) {
		for _, c := range w.Environment.Carts {
			if c.Owner == id {
				t.Errorf("he is gone and his cart is still there: %+v", c)
			}
		}
	})
}

// An operator sends him off, or his time is over while he is still on the road: his cart
// is not left behind.
func TestTheTradersCartGoesWhenHeIsTakenAway(t *testing.T) {
	now := visitorSpawnDaytime
	w, tick, in := ciderTraderWorld(t, postByTheMill)
	tick(now)
	tickLoco(t, w, now)
	var over time.Time
	in(func(w *sim.World) { over = theTrader(t, w).VisitorState.ExpiresAt })
	for i := range 4 { // nobody moves: the cart is stuck on the road
		if _, err := w.Send(sim.TickVisitorCascade(sim.VisitorTickInputs{Now: over.Add(time.Duration(i*10) * time.Minute), Rand: rand.New(rand.NewSource(1))})); err != nil {
			t.Fatal(err)
		}
	}
	in(func(w *sim.World) {
		for _, a := range w.Actors {
			if a.VisitorState != nil && a.VisitorState.ExpiresAt.Equal(over) {
				t.Errorf("he is still here: %+v", a.VisitorState)
			}
		}
		for _, c := range w.Environment.Carts {
			if w.Actors[c.Owner] == nil {
				t.Errorf("his cart was left behind: %+v", c)
			}
		}
	})
}

// shutIn puts crates round the cart, which people walk through and no cart does.
func shutIn(w *sim.World, at sim.Position) {
	w.Assets["crate"] = &sim.Asset{ID: "crate", Category: "prop"}
	for dx := -7; dx <= 7; dx++ {
		for dy := -7; dy <= 7; dy++ {
			if at.Chebyshev(sim.Position{X: at.X + dx, Y: at.Y + dy}) == 7 {
				id := sim.VillageObjectID(fmt.Sprintf("crate %d,%d", dx, dy))
				w.VillageObjects[id] = &sim.VillageObject{ID: id, AssetID: "crate", Pos: sim.Position{X: at.X + dx, Y: at.Y + dy}.Center()}
			}
		}
	}
}

// The road is shut when he is already on it: he leaves the cart there and walks on to the
// mill. It is still shut at daybreak: he goes home on foot, and the cart is gone.
func TestTheTraderWhoseCartIsShutIn(t *testing.T) {
	now := visitorSpawnDaytime
	w, tick, in := ciderTraderWorld(t, postByTheMill)
	tick(now)
	walk := func(n int) {
		t.Helper()
		for range n {
			now = now.Add(sim.LocomotionTickInterval)
			tickLoco(t, w, now)
		}
	}
	walk(40)
	var id sim.ActorID
	in(func(w *sim.World) {
		c := theCart(t, w)
		id = c.Owner
		shutIn(w, c.At)
	})
	walk(30)
	in(func(w *sim.World) {
		if c := theCart(t, w); c.Driver != "" {
			t.Errorf("he still leads it: %+v", c)
		}
	})
	now = now.Add(time.Minute)
	tick(now)
	in(func(w *sim.World) {
		mi := w.Actors[id].MoveIntent
		if mi == nil || mi.Destination.StructureID == nil || *mi.Destination.StructureID != "cider_mill" {
			t.Errorf("he does not walk on to the mill: %+v", mi)
		}
	})
	walk(400)
	in(func(w *sim.World) {
		if a := w.Actors[id]; a.InsideStructureID != "cider_mill" {
			t.Errorf("he is at %v, not in the mill", a.Pos)
		}
		theCart(t, w) // still where he left it
		now = w.Actors[id].VisitorState.ExpiresAt.Add(time.Second)
	})
	tick(now)
	walk(300) // back to the cart, which does not come away
	tick(now) // more than two minutes later
	in(func(w *sim.World) {
		if a := w.Actors[id]; a.MoveIntent == nil || len(w.Environment.Carts) != 0 {
			t.Errorf("he is not on his way home on foot: walk %+v, carts %v", a.MoveIntent, w.Environment.Carts)
		}
	})
	now = now.Add(time.Hour)
	tick(now)
	in(func(w *sim.World) {
		if w.Actors[id] != nil {
			t.Error("he never went home")
		}
	})
}

// The village grows while a traveler leads his cart out, on the side that he goes to. The
// road's end there is no longer at the edge, so from it he goes on to where it is now.
func TestTheTraderLeavesWhileTheVillageGrows(t *testing.T) {
	now := visitorSpawnDaytime
	w, tick, in := ciderTraderWorld(t, postByTheMill)
	tick(now)
	var id sim.ActorID
	in(func(w *sim.World) { id = theTrader(t, w).ID })
	walk := func(most int, until func(*sim.World) bool) (there bool) {
		for i := 0; i < most && !there; i++ {
			now = now.Add(sim.LocomotionTickInterval)
			tickLoco(t, w, now)
			in(func(w *sim.World) { there = until(w) })
		}
		return there
	}
	if !walk(1200, func(w *sim.World) bool { return theCart(t, w).Driver == "" }) {
		t.Fatal("he does not get to the post")
	}
	walk(60, func(w *sim.World) bool { return w.Actors[id].MoveIntent == nil })
	in(func(w *sim.World) { now = w.Actors[id].VisitorState.ExpiresAt.Add(time.Second) })
	tick(now)
	if !walk(600, func(w *sim.World) bool { return theCart(t, w).Driver == id }) {
		t.Fatal("he does not take his cart")
	}
	walk(5, func(*sim.World) bool { return false })

	const more = 12
	var side sim.Side
	var out func(at sim.Position) int // how far past the old edge a place is; 0 is on it
	in(func(w *sim.World) {
		mi := w.Actors[id].MoveIntent
		if mi == nil || mi.Destination.Position == nil || w.Actors[id].VisitorState.Phase != sim.VisitorPhaseDeparting {
			t.Errorf("he is not on his way out: %+v", mi)
			return
		}
		old, to := w.Terrain.Area, *mi.Destination.Position
		rows, wide := more, old.W
		switch {
		case to.Y == old.Y:
			side, out = sim.SideNorth, func(at sim.Position) int { return old.Y - at.Y }
		case to.Y == old.Y+old.H-2:
			side, out = sim.SideSouth, func(at sim.Position) int { return at.Y - to.Y }
		case to.X == old.X:
			side, out = sim.SideWest, func(at sim.Position) int { return old.X - at.X }
		case to.X == old.X+old.W-2:
			side, out = sim.SideEast, func(at sim.Position) int { return at.X - to.X }
		default:
			t.Errorf("he goes to %v, which is not at the edge", to)
			return
		}
		if side == sim.SideWest || side == sim.SideEast {
			rows, wide = old.H, more
		}
		grown, _, err := w.Terrain.Grow(side, more, slices.Repeat([]string{strings.Repeat("1", wide)}, rows))
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := sim.SetTerrain(grown).Fn(w); err != nil {
			t.Error(err)
		}
	})
	if out == nil {
		t.FailNow()
	}
	last := 0
	for range 40 {
		if walk(100, func(w *sim.World) bool {
			if w.Actors[id] == nil {
				return true
			}
			last = out(theCart(t, w).At)
			return false
		}) {
			break
		}
		tick(now)
	}
	// This test looks after each step, and he is gone in the step that gets him to the edge.
	if last < more-1 || last > more {
		t.Errorf("his cart was last seen %d tiles past the old edge in the %s, want %d", last, side, more)
	}
	in(func(w *sim.World) {
		if w.Actors[id] != nil || len(w.Environment.Carts) != 0 {
			t.Errorf("he is still here, and the carts are %v", w.Environment.Carts)
		}
	})
}
