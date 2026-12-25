package pg

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

func TestOxCartRoundTrip(t *testing.T) {
	c := &sim.OxCart{At: sim.VillageTile{X: -12, Y: 7}.Grid(), Facing: "north", Driver: "amos", Wood: 2, Boards: 1}
	blob, err := encodeOxCart(c)
	if err != nil {
		t.Fatal(err)
	}
	// The saved place does not move when the map grows (sim.VillageTile).
	if want := `{"x":-12,"y":7,"facing":"north","wood":2,"boards":1}`; blob != want {
		t.Errorf("saved %v, want %s", blob, want)
	}
	got, err := decodeOxCart([]byte(blob.(string)))
	if err != nil {
		t.Fatal(err)
	}
	c.Driver = "" // his own walk says who leads it
	if *got != *c {
		t.Errorf("loaded %+v, want %+v", got, c)
	}
	if blob, err := encodeOxCart(nil); blob != nil || err != nil {
		t.Errorf("no cart is saved as %v, %v; want NULL", blob, err)
	}
	for _, bad := range []string{`{`, `{"x":1,"y":1,"facing":"up"}`, `{"x":1,"y":1,"facing":"east","wood":9}`, `{"x":100000,"y":1,"facing":"east"}`} {
		if c, err := decodeOxCart([]byte(bad)); err == nil || c != nil {
			t.Errorf("%s was loaded as %+v", bad, c)
		}
	}
}

// The driver's walk rides his own row.
func TestOxCartWalkRoundTrip(t *testing.T) {
	at := sim.VillageTile{X: 3, Y: -4}.Grid()
	blob, _ := encodeMoveDestination(&sim.MoveIntent{Destination: sim.MoveDestination{Kind: sim.MoveDestinationOxCart, Position: &at}}).([]byte)
	got, err := decodeMoveDestination(blob)
	if err != nil || got.Kind != sim.MoveDestinationOxCart || *got.Position != at {
		t.Errorf("saved as %s, loaded %+v, %v", blob, got, err)
	}
}
