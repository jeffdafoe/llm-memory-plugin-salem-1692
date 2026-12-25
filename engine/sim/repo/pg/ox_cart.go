package pg

import (
	"encoding/json"
	"fmt"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// oxCartJSON is world_state.ox_cart (LLM-1578). x and y are a sim.VillageTile, like
// every saved place. Who led the cart is not in it: his own row's move_destination
// says that he was on the road with it.
type oxCartJSON struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Facing string `json:"facing"`
	Wood   int    `json:"wood"`
	Boards int    `json:"boards"`
}

// encodeOxCart is the column's value: NULL for no cart.
func encodeOxCart(c *sim.OxCart) (any, error) {
	if c == nil {
		return nil, nil
	}
	at := c.At.Village()
	out, err := json.Marshal(oxCartJSON{X: at.X, Y: at.Y, Facing: c.Facing, Wood: c.Wood, Boards: c.Boards})
	if err != nil {
		return nil, err
	}
	return string(out), nil
}

func decodeOxCart(blob []byte) (*sim.OxCart, error) {
	var in oxCartJSON
	if err := json.Unmarshal(blob, &in); err != nil {
		return nil, err
	}
	c := &sim.OxCart{At: sim.VillageTile{X: in.X, Y: in.Y}.Grid(), Facing: in.Facing, Wood: in.Wood, Boards: in.Boards}
	if !c.Valid() {
		return nil, fmt.Errorf("no such cart: %s", blob)
	}
	return c, nil
}
