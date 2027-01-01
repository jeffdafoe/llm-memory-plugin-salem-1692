package pg

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cartJSON is one cart in world_state.carts (LLM-1578, LLM-1582), a list. x and y are a
// tile, like every saved place. Who led the cart is not in it: his own row's
// move_destination says that he was on the road with it.
type cartJSON struct {
	ID     string         `json:"id"`
	Kind   string         `json:"kind"`
	Owner  string         `json:"owner,omitempty"`
	X      int            `json:"x"`
	Y      int            `json:"y"`
	Facing string         `json:"facing"`
	Load   map[string]int `json:"load,omitempty"`
	Post   string         `json:"post,omitempty"`
	// Trail is the last blocks it came over, [x, y] each: how the cart stands behind its
	// team follows from it.
	Trail [][2]int `json:"trail,omitempty"`
	// Home is where a yard's cart belongs, SetOut when it last went out on its round, Out
	// that it is not back from it.
	Home   *cartStandJSON `json:"home,omitempty"`
	SetOut *time.Time     `json:"set_out,omitempty"`
	Out    bool           `json:"out,omitempty"`
	// Aboard is the orders that a packhorse has taken on its round (LLM-1713).
	Aboard    []sim.OrderID `json:"aboard,omitempty"`
	Unhitched bool          `json:"unhitched,omitempty"`
	// TownWood is the bundles of the town's that lie on it (LLM-1580).
	TownWood int `json:"town_wood,omitempty"`
	// ShareWood and HouseWood are the town's too: for its pile for the houses in want, and for
	// a house, by its id (LLM-1581).
	ShareWood int                     `json:"share_wood,omitempty"`
	HouseWood map[sim.StructureID]int `json:"house_wood,omitempty"`
}

type cartStandJSON struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Facing string `json:"facing"`
}

// encodeCarts is the column's value: NULL for no cart.
func encodeCarts(carts map[sim.CartID]*sim.Cart) (any, error) {
	if len(carts) == 0 {
		return nil, nil
	}
	var list []cartJSON
	for _, id := range slices.Sorted(maps.Keys(carts)) {
		c := carts[id]
		at := c.At
		out := cartJSON{ID: string(c.ID), Kind: string(c.Kind), Owner: string(c.Owner), X: at.X, Y: at.Y, Facing: c.Facing, Load: c.Load, Post: string(c.Post), Out: c.Out, Aboard: c.Aboard, Unhitched: c.Unhitched, TownWood: c.TownWood, ShareWood: c.ShareWood, HouseWood: c.HouseWood}
		if c.Home != nil {
			at := c.Home.At
			out.Home = &cartStandJSON{X: at.X, Y: at.Y, Facing: c.Home.Facing}
		}
		if !c.SetOut.IsZero() {
			out.SetOut = &c.SetOut
		}
		for _, p := range c.Trail() {
			at := p
			out.Trail = append(out.Trail, [2]int{at.X, at.Y})
		}
		list = append(list, out)
	}
	out, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	return string(out), nil
}

// decodeCarts reads the column. A cart that the engine cannot have is left out and
// named in the error; the others are returned all the same.
func decodeCarts(blob []byte) (map[sim.CartID]*sim.Cart, error) {
	var list []cartJSON
	if err := json.Unmarshal(blob, &list); err != nil {
		return nil, err
	}
	carts := map[sim.CartID]*sim.Cart{}
	var bad error
	for _, in := range list {
		c := &sim.Cart{ID: sim.CartID(in.ID), Kind: sim.CartKind(in.Kind), Owner: sim.ActorID(in.Owner), At: sim.TilePos{X: in.X, Y: in.Y},
			Facing: in.Facing, Load: in.Load, Post: sim.VillageObjectID(in.Post), Out: in.Out, Aboard: in.Aboard, Unhitched: in.Unhitched, TownWood: in.TownWood, ShareWood: in.ShareWood, HouseWood: in.HouseWood}
		if in.Home != nil {
			c.Home = &sim.CartStand{At: sim.TilePos{X: in.Home.X, Y: in.Home.Y}, Facing: in.Home.Facing}
		}
		if in.SetOut != nil {
			c.SetOut = *in.SetOut
		}
		if !c.Valid() || carts[c.ID] != nil {
			bad = fmt.Errorf("no such cart: %+v", in)
			continue
		}
		var trail []sim.Position
		for _, p := range in.Trail {
			trail = append(trail, sim.TilePos{X: p[0], Y: p[1]})
		}
		c.CameOver(trail)
		carts[c.ID] = c
	}
	return carts, bad
}
