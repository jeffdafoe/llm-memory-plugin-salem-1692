package pg

import (
	"context"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// Saved places are counted from world (0,0), so that the map can grow on any side
// (LLM-1526).

const (
	savedWalker  = "dddddddd-0000-0000-0000-000000001526"
	savedCaller  = "dddddddd-0000-0000-0000-000000001527"
	savedVisitor = "vstr-00001526"
	savedArea    = "dddddddd-0000-0000-0000-000000001528"
	savedInside  = "dddddddd-0000-0000-0000-000000001529"
)

// tileAt is a tile named by its place in the village, not by its number on the map.
func tileAt(x, y float64) sim.TilePos {
	return sim.WorldPos{X: x * sim.TileSize, Y: y * sim.TileSize}.Tile()
}

func TestIntegration_SavedPlacesRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	w := checkpointableWorld(repo)
	// West and north of world (0,0) too, where the saved numbers are negative.
	at, to, visitorAt := tileAt(-40, 12), tileAt(7, -90), tileAt(100, 30)
	w.Actors = map[sim.ActorID]*sim.Actor{
		savedWalker: {ID: savedWalker, DisplayName: "Walker", Kind: sim.KindNPCShared, State: sim.StateIdle, Pos: at,
			MoveIntent: &sim.MoveIntent{Destination: sim.NewPositionDestination(to)}},
		savedVisitor: {ID: savedVisitor, DisplayName: "Elias Drum", Kind: sim.KindNPCShared, LLMAgent: sim.VisitorAgentName,
			State: sim.StateIdle, Pos: visitorAt,
			VisitorState: &sim.VisitorState{Archetype: "peddler", Origin: "Boston", Disposition: "weary",
				ExpiresAt: time.Now().Add(time.Hour), Phase: sim.VisitorPhasePresent}},
	}
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	// The scenes go through their own repo: a world drops a scene that nobody is in.
	origin, anchor := tileAt(3, 4), tileAt(-2, -5)
	saveScenes(t, f, map[sim.SceneID]*sim.Scene{
		savedArea:   {ID: savedArea, OriginAt: time.Now(), OriginKind: "pc_speak", Bound: sim.NewAreaBound(anchor, 6), OriginPosition: origin},
		savedInside: {ID: savedInside, OriginAt: time.Now(), OriginKind: "pc_speak", Bound: sim.NewStructureBound("somewhere"), OriginPosition: origin},
	})

	for what, q := range map[string]string{
		"the walker":        `SELECT count(*) FROM actor WHERE id = '` + savedWalker + `' AND current_x = -40 AND current_y = 12`,
		"the end of a walk": `SELECT count(*) FROM actor WHERE move_destination @> '{"kind": "position", "x": 7, "y": -90}'`,
		"the visitor":       `SELECT count(*) FROM visitor WHERE position_x = 100 AND position_y = 30`,
		"the open scene":    `SELECT count(*) FROM scene WHERE origin_position_x = 3 AND origin_position_y = 4 AND bound_anchor_x = -2 AND bound_anchor_y = -5`,
		"the scene indoors": `SELECT count(*) FROM scene WHERE origin_position_x = 3 AND origin_position_y = 4 AND bound_anchor_x IS NULL`,
	} {
		if n := count(t, f, q); n != 1 {
			t.Errorf("%s is not saved by its place in the village (%d rows)", what, n)
		}
	}

	actors, err := repo.Actors.LoadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if a := actors[savedWalker]; a.Pos != at || a.ResumeDestination == nil || *a.ResumeDestination.Position != to {
		t.Errorf("the walker is loaded at %v on the way to %+v, want %v and %v", a.Pos, a.ResumeDestination, at, to)
	}
	visitors, err := repo.Visitors.LoadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v := visitors[savedVisitor]; v.Pos != visitorAt {
		t.Errorf("the visitor is loaded at %v, want %v", v.Pos, visitorAt)
	}
	scenes, err := repo.Scenes.LoadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s := scenes[savedArea]; s.OriginPosition != origin || *s.Bound.Anchor != anchor {
		t.Errorf("the open scene is loaded at %v round %v, want %v and %v", s.OriginPosition, *s.Bound.Anchor, origin, anchor)
	}
}

func saveScenes(t *testing.T, f *integrationFixture, scenes map[sim.SceneID]*sim.Scene) {
	t.Helper()
	tx, err := NewRepository(f.Pool).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	if err := NewScenesRepo(f.Pool).SaveSnapshot(t.Context(), tx, scenes); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// The migration changes the numbers of a village that was saved before it, once, and
// nobody's place.
func TestIntegration_SavedPlacesMigration(t *testing.T) {
	f := starterAsCommitted(t)
	up, down := readMigrationsFile(t, "LLM-1526-saved-places_up.sql"), readMigrationsFile(t, "LLM-1526-saved-places_down.sql")
	execAll(t, f,
		`UPDATE actor SET move_destination = '{"kind": "position", "x": 143, "y": 100}' WHERE id = (SELECT min(id::text)::uuid FROM actor)`,
		`UPDATE actor SET move_destination = '{"kind": "structure_enter", "structure_id": "s"}' WHERE id = (SELECT max(id::text)::uuid FROM actor)`,
		`INSERT INTO visitor (actor_id, display_name, archetype, origin, disposition, position_x, position_y, expires_at, phase, snapshot_gen, payload)
		 VALUES ('`+savedVisitor+`', 'Elias Drum', 'peddler', 'Boston', 'weary', 66, 119, now(), 'arriving', 1, '')`,
		`INSERT INTO scene (id, origin_at, origin_kind, bound_kind, bound_anchor_x, bound_anchor_y, bound_radius, origin_position_x, origin_position_y)
		 VALUES ('`+savedArea+`', now(), 'pc_speak', 'area', 58, 110, 3, 61, 113)`,
		`INSERT INTO scene (id, origin_at, origin_kind, bound_kind, bound_structure_id, origin_position_x, origin_position_y)
		 VALUES ('`+savedInside+`', now(), 'pc_speak', 'structure', 'somewhere', 61, 113)`)

	const places = `SELECT md5((SELECT string_agg(concat_ws(',', id, current_x, current_y, move_destination), ';' ORDER BY id) FROM actor)
		|| (SELECT string_agg(concat_ws(',', actor_id, position_x, position_y), ';' ORDER BY actor_id) FROM visitor)
		|| (SELECT string_agg(concat_ws(',', id, origin_position_x, origin_position_y, bound_anchor_x, bound_anchor_y), ';' ORDER BY id) FROM scene))`
	digest := func() (d string) {
		t.Helper()
		if err := f.Pool.QueryRow(t.Context(), places).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	before := digest()
	execAll(t, f, `CREATE TABLE was AS SELECT id, current_x, current_y FROM actor`, up)
	after := digest()
	if after == before {
		t.Fatal("nothing changed")
	}
	for _, c := range []struct {
		what, query string
		want        int
	}{
		{"actors", `SELECT count(*) FROM actor a JOIN was w USING (id) WHERE a.current_x = w.current_x - 60 AND a.current_y = w.current_y - 112`, count(t, f, `SELECT count(*) FROM was`)},
		{"a walk to a spot", `SELECT count(*) FROM actor WHERE move_destination = '{"kind": "position", "x": 83, "y": -12}'`, 1},
		{"a walk to a building", `SELECT count(*) FROM actor WHERE move_destination = '{"kind": "structure_enter", "structure_id": "s"}'`, 1},
		{"the visitor", `SELECT count(*) FROM visitor WHERE position_x = 6 AND position_y = 7`, 1},
		{"the open scene", `SELECT count(*) FROM scene WHERE origin_position_x = 1 AND origin_position_y = 1 AND bound_anchor_x = -2 AND bound_anchor_y = -2`, 1},
		{"the scene indoors", `SELECT count(*) FROM scene WHERE origin_position_x = 1 AND bound_anchor_x IS NULL`, 1},
	} {
		if got := count(t, f, c.query); got != c.want {
			t.Errorf("%s: %d, want %d", c.what, got, c.want)
		}
	}
	// Whoever is indoors has the tile of the building's door, measured from where the
	// building stands, which the migration does not touch.
	if n := count(t, f, `SELECT count(*) FROM actor t JOIN village_object h ON h.id::text = t.inside_structure_id JOIN asset a ON a.id = h.asset_id
		WHERE t.current_x <> floor(h.x / 32) + COALESCE(a.door_offset_x, 0) OR t.current_y <> floor(h.y / 32) + COALESCE(a.door_offset_y, 0)`); n != 0 {
		t.Errorf("%d villagers are not at the door of the building they are in", n)
	}

	execAll(t, f, up)
	if digest() != after {
		t.Error("a second run shifted the village again")
	}
	execAll(t, f, down)
	if digest() != before {
		t.Error("the down does not give the old numbers back")
	}
	execAll(t, f, down)
	if digest() != before {
		t.Error("a second down shifted the village again")
	}
	execAll(t, f, up)
	if digest() != after {
		t.Error("the up after a down gives other numbers")
	}
}
