package pg

import (
	"reflect"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

func TestCartsRoundTrip(t *testing.T) {
	carts := map[sim.CartID]*sim.Cart{
		"ox-cart": {ID: "ox-cart", Kind: sim.CartKindOx, At: sim.VillageTile{X: -12, Y: 7}.Grid(), Facing: "north", Driver: "amos", Load: sim.CartLoad{"wood": 2, "boards": 1}},
		"horse-1": {ID: "horse-1", Kind: sim.CartKindHorse, Owner: "ned", At: sim.VillageTile{X: 3, Y: 4}.Grid(), Facing: "west", Post: "post-1"},
		"yard": {ID: "yard", Kind: sim.CartKindOx, Owner: "jotham", At: sim.VillageTile{X: -30, Y: -11}.Grid(), Facing: "south", Out: true, Unhitched: true,
			Home: &sim.CartStand{At: sim.VillageTile{X: -30, Y: -11}.Grid(), Facing: "west"}, SetOut: time.Date(2026, 12, 28, 16, 0, 5, 0, time.UTC)},
	}
	carts["ox-cart"].CameOver([]sim.Position{sim.VillageTile{X: -13, Y: 8}.Grid(), sim.VillageTile{X: -12, Y: 8}.Grid()})
	blob, err := encodeCarts(carts)
	if err != nil {
		t.Fatal(err)
	}
	// A saved place does not move when the map grows (sim.VillageTile).
	want := `[{"id":"horse-1","kind":"horse","owner":"ned","x":3,"y":4,"facing":"west","post":"post-1"},` +
		`{"id":"ox-cart","kind":"ox","x":-12,"y":7,"facing":"north","load":{"boards":1,"wood":2},"trail":[[-13,8],[-12,8]]},` +
		`{"id":"yard","kind":"ox","owner":"jotham","x":-30,"y":-11,"facing":"south","home":{"x":-30,"y":-11,"facing":"west"},"set_out":"2026-12-28T16:00:05Z","out":true,"unhitched":true}]`
	if blob != want {
		t.Errorf("saved %v, want %s", blob, want)
	}
	got, err := decodeCarts([]byte(blob.(string)))
	if err != nil {
		t.Fatal(err)
	}
	carts["ox-cart"].Driver = "" // his own walk says who leads it
	if !reflect.DeepEqual(got, carts) {
		t.Errorf("loaded %+v, want %+v", got, carts)
	}
	if blob, err := encodeCarts(nil); blob != nil || err != nil {
		t.Errorf("no cart is saved as %v, %v; want NULL", blob, err)
	}
}

func TestCartsUnreadable(t *testing.T) {
	const good = `{"id":"a","kind":"ox","x":1,"y":1,"facing":"east"}`
	if c, err := decodeCarts([]byte(`{`)); err == nil || c != nil {
		t.Errorf("a broken document was loaded as %+v", c)
	}
	for _, bad := range []string{
		`{"id":"b","kind":"ox","x":1,"y":1,"facing":"up"}`, `{"id":"b","kind":"goat","x":1,"y":1,"facing":"east"}`, `{"kind":"ox","x":1,"y":1,"facing":"east"}`,
		`{"id":"b","kind":"ox","x":1,"y":1,"facing":"east","load":{"wood":9}}`, `{"id":"b","kind":"ox","x":100000,"y":1,"facing":"east"}`, good,
		`{"id":"b","kind":"ox","x":1,"y":1,"facing":"east","home":{"x":1,"y":1,"facing":"up"}}`,
	} {
		if c, err := decodeCarts([]byte("[" + good + "," + bad + "]")); err == nil || len(c) != 1 || c["a"] == nil {
			t.Errorf("%s: loaded %+v, %v; want the good one alone and an error", bad, c, err)
		}
	}
}

// The driver's walk rides his own row, and says which cart he leads.
func TestCartWalkRoundTrip(t *testing.T) {
	at, post := sim.VillageTile{X: 3, Y: -4}.Grid(), sim.VillageObjectID("post-1")
	want := sim.MoveDestination{Kind: sim.MoveDestinationCart, Position: &at, CartID: "horse-1", ObjectID: &post}
	blob, _ := encodeMoveDestination(&sim.MoveIntent{Destination: want}).([]byte)
	got, err := decodeMoveDestination(blob)
	if err != nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("saved as %s, loaded %+v, %v", blob, got, err)
	}
	if got, err := decodeMoveDestination([]byte(`{"kind":"cart","x":1,"y":1}`)); err == nil {
		t.Errorf("a walk with no cart was loaded as %+v", got)
	}
}
