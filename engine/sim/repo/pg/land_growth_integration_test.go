package pg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/httpapi"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
)

// land_growth_integration_test.go — LLM-1611, a village that grows while it runs: the
// starter village out of a real database, changed only over the umbilical.

// operatorAuth lets every token in as an operator without a person in the village, which is
// what an agent is.
type operatorAuth struct{}

func (operatorAuth) Verify(string) httpapi.VerifyResult {
	return httpapi.VerifyResult{Valid: true, User: &httpapi.AuthUser{Username: "an-agent", Realms: []string{"salem"},
		Permissions: map[string][]string{"plugins": {"administer"}}}}
}

// runningVillage is a village with its operator's surface.
type runningVillage struct {
	t     *testing.T
	f     *integrationFixture
	w     *sim.World
	h     http.Handler
	stop  func()
	clock time.Time
}

func runVillage(t *testing.T, f *integrationFixture) *runningVillage {
	t.Helper()
	repo := NewRepository(f.Pool)
	ctx, cancel := context.WithCancel(context.Background())
	w, err := LoadWorld(ctx, repo, false)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	go func() { w.Run(ctx); close(stopped) }()
	srv := httpapi.NewServer(w, operatorAuth{})
	srv.SetTelemetry(telemetry.New(8))
	srv.SetControlEnabled(true)
	land := NewTerrainRepo(f.Pool)
	srv.SetTerrainWriter(land)
	v := &runningVillage{t: t, f: f, w: w, h: srv.Handler(), clock: time.Now().UTC(), stop: func() { cancel(); <-stopped }}
	srv.SetLandGrower(land, v.checkpoint)
	t.Cleanup(v.stop)
	return v
}

func (v *runningVillage) checkpoint(ctx context.Context) error {
	_, err := sim.CheckpointNow(ctx, v.w, func(ctx context.Context, cp *sim.CheckpointSnapshot) error {
		return SaveWorld(ctx, NewRepository(v.f.Pool), cp)
	})
	return err
}

func (v *runningVillage) save() {
	v.t.Helper()
	if err := v.checkpoint(v.t.Context()); err != nil {
		v.t.Fatal(err)
	}
}

// umbilical sends one request, as an agent does, and gives the body of the answer.
func (v *runningVillage) umbilical(method, path string, body any, want int) []byte {
	v.t.Helper()
	text, err := json.Marshal(body)
	if err != nil {
		v.t.Fatal(err)
	}
	r := httptest.NewRequest(method, "/api/village/umbilical/"+path, bytes.NewReader(text))
	r.Header.Set("Authorization", "Bearer agent")
	rec := httptest.NewRecorder()
	v.h.ServeHTTP(rec, r)
	if rec.Code != want {
		v.t.Fatalf("%s %s = %d %.300s, want %d", method, path, rec.Code, rec.Body, want)
	}
	return rec.Body.Bytes()
}

type landAnswer struct {
	Version string
	Land    struct{ X, Y, W, H int }
	Part    struct{ X, Y, W, H int }
	Rows    []string
	Changed int
	Painted int
	Edge    []struct {
		Kind     string
		From, To int
		GoesOn   bool `json:"goes_on"`
	}
}

func (v *runningVillage) land(method, path string, body any) landAnswer {
	v.t.Helper()
	var out landAnswer
	if err := json.Unmarshal(v.umbilical(method, path, body, http.StatusOK), &out); err != nil {
		v.t.Fatal(err)
	}
	return out
}

func (v *runningVillage) in(do func(w *sim.World) error) {
	v.t.Helper()
	if _, err := v.w.Send(sim.Command{Fn: func(w *sim.World) (any, error) { return nil, do(w) }}); err != nil {
		v.t.Fatal(err)
	}
}

func (v *runningVillage) who(name string) sim.ActorID {
	v.t.Helper()
	for id, a := range v.w.Published().Actors {
		if a.DisplayName == name {
			return id
		}
	}
	v.t.Fatalf("the starter village has no %s", name)
	return ""
}

// everywhere gives the tile of a building, which must be the same in the database, in the
// engine, in the umbilical's list of objects, in the list beside the map, and in the picture.
func (v *runningVillage) everywhere(name string) sim.TilePos {
	v.t.Helper()
	var id string
	var saved sim.TilePos
	if err := v.f.Pool.QueryRow(v.t.Context(), `SELECT o.id::text, floor(o.x / 32)::int, floor(o.y / 32)::int FROM village_object o
		JOIN structure s ON s.id = o.id::text WHERE o.display_name = $1`, name).Scan(&id, &saved.X, &saved.Y); err != nil {
		v.t.Fatal(err)
	}
	if live := v.w.Published().VillageObjects[sim.VillageObjectID(id)].Pos.Tile(); live != saved {
		v.t.Errorf("%s: %v in the engine, %v in the database", name, live, saved)
	}
	var objects struct {
		Objects []struct {
			ID       string
			Position struct {
				TileX int `json:"tile_x"`
				TileY int `json:"tile_y"`
			}
		}
	}
	if err := json.Unmarshal(v.umbilical(http.MethodGet, "objects?name="+name, nil, http.StatusOK), &objects); err != nil {
		v.t.Fatal(err)
	}
	listed := false
	for _, o := range objects.Objects {
		if o.ID == id {
			listed = true
			if at := (sim.TilePos{X: o.Position.TileX, Y: o.Position.TileY}); at != saved {
				v.t.Errorf("%s: %v in the list of objects, %v in the database", name, at, saved)
			}
		}
	}
	if !listed {
		v.t.Errorf("%s is not in the list of objects", name)
	}
	// The map: the tile lies on the building's ground, and the picture has a building there.
	part := fmt.Sprintf("x=%d&y=%d&w=1&h=1", saved.X, saved.Y)
	var list httpapi.VillageMapDTO
	if err := json.Unmarshal(v.umbilical(http.MethodGet, "map?"+part, nil, http.StatusOK), &list); err != nil {
		v.t.Fatal(err)
	}
	on := false
	for _, thing := range list.Names {
		a := thing.Area
		on = on || thing.ID == id && saved.X >= a.X && saved.X < a.X+a.W && saved.Y >= a.Y && saved.Y < a.Y+a.H
	}
	if !on {
		v.t.Errorf("%s: the map has it elsewhere than on %v", name, saved)
	}
	picture := func(query string) color.Color {
		img, err := png.Decode(bytes.NewReader(v.umbilical(http.MethodGet, "map.png?scale=1&"+query, nil, http.StatusOK)))
		if err != nil {
			v.t.Fatal(err)
		}
		return img.At(0, 0)
	}
	if one, whole := picture(part), picture(fmt.Sprintf("x=%d&y=%d&w=3&h=3", saved.X, saved.Y)); one != whole || one != buildingColor {
		v.t.Errorf("%s: the picture has the color %v and %v on tile %v, want a building", name, one, whole, saved)
	}
	return saved
}

// buildingColor is that of a building on the map (villagemap/draw.go).
var buildingColor = color.RGBA{R: 0x9C, G: 0x43, B: 0x30, A: 255}

// walk sends a villager to a tile and lets him get there.
func (v *runningVillage) walk(id sim.ActorID, to sim.TilePos) {
	v.t.Helper()
	v.in(func(w *sim.World) error {
		_, err := sim.MoveActor(id, sim.NewPositionDestination(to), true, v.clock).Fn(w)
		return err
	})
	for range 1500 {
		v.clock = v.clock.Add(sim.LocomotionTickInterval)
		v.in(func(w *sim.World) error { _, err := sim.EvaluateLocomotion(v.clock).Fn(w); return err })
		if v.w.Published().Actors[id].Pos == to {
			return
		}
	}
	v.t.Fatalf("%s is at %v and not at %v", id, v.w.Published().Actors[id].Pos, to)
}

// savedPlaces is every saved row with a place in it, whole but for the number of the save
// and the square of a room that somebody is on indoors, which a restart clears.
func (v *runningVillage) savedPlaces() map[string]string {
	v.t.Helper()
	v.save()
	out := map[string]string{}
	for _, table := range []string{"actor", "village_object", "structure", "scene", "visitor", "world_state"} {
		rows, err := v.f.Pool.Query(v.t.Context(), `SELECT (to_jsonb(t) - '{snapshot_gen,save_number,room_square_structure_id,room_square_x,room_square_y}'::text[])::text FROM `+table+` t ORDER BY 1`)
		if err != nil {
			v.t.Fatal(err)
		}
		var all strings.Builder
		n := 0
		for rows.Next() {
			var row string
			if err := rows.Scan(&row); err != nil {
				v.t.Fatal(err)
			}
			all.WriteString(row + "\n")
			n++
		}
		if err := rows.Err(); err != nil {
			v.t.Fatal(err)
		}
		if n == 0 && table != "scene" && table != "visitor" {
			v.t.Errorf("no row in %s: this shows nothing", table)
		}
		out[table] = all.String()
	}
	return out
}

func samePlaces(t *testing.T, what string, before, after map[string]string) {
	t.Helper()
	for table, was := range before {
		if after[table] == was {
			continue
		}
		a, b := strings.Split(was, "\n"), strings.Split(after[table], "\n")
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				from := 0 // where the two rows are no longer the same
				for from < min(len(a[i]), len(b[i])) && a[i][from] == b[i][from] {
					from++
				}
				from = max(0, from-40)
				t.Errorf("%s changed %s, in %.60s:\n%.200s\n%.200s", what, table, a[i], a[i][from:], b[i][min(from, len(b[i])):])
				break
			}
		}
		if len(a) != len(b) {
			t.Errorf("%s: %s has %d rows, and had %d", what, table, len(b)-1, len(a)-1)
		}
	}
}

// The village grows on each side in turn. One villager is on a walk, one is asleep and one
// is away. Nobody and nothing gets another place, not in the database either, and after a
// restart the village is the same.
func TestIntegration_LandGrowsOnEachSide(t *testing.T) {
	v := runVillage(t, livingVillage(t))
	walker, sleeper, traveler := v.who("Josiah Thorne"), v.who("Hannah Boggs"), v.who("John Ellis")
	goal := sim.TilePos{X: 0, Y: 23} // on the south road, some way from his house
	until := v.clock.Add(9 * time.Hour).Truncate(time.Second)
	v.in(func(w *sim.World) error {
		w.Actors[sleeper].SleepingUntil, w.Actors[sleeper].State = &until, sim.StateSleeping
		if _, err := sim.SendAway(traveler, 0, nil, v.clock).Fn(w); err != nil {
			return err
		}
		_, err := sim.MoveActor(walker, sim.NewPositionDestination(goal), true, v.clock).Fn(w)
		return err
	})

	before, tavern := v.savedPlaces(), v.everywhere("Tavern")
	if tavern != (sim.TilePos{X: 49, Y: 20}) {
		t.Errorf("the Tavern of the starter village stands on %v", tavern)
	}
	first := v.land(http.MethodGet, "terrain", nil)
	version := first.Version
	want := sim.StartArea()
	for i, side := range []string{"north", "west", "south", "east"} {
		count := 7 + i
		out := v.land(http.MethodPost, "terrain/grow", map[string]any{"side": side, "count": count, "base": version})
		switch side {
		case "north":
			want.Y, want.H = want.Y-count, want.H+count
		case "west":
			want.X, want.W = want.X-count, want.W+count
		case "south":
			want.H += count
		case "east":
			want.W += count
		}
		if got := (sim.Area{X: out.Land.X, Y: out.Land.Y, W: out.Land.W, H: out.Land.H}); got != want {
			t.Fatalf("%s: the land is %+v, want %+v", side, got, want)
		}
		if len(out.Edge) == 0 {
			t.Errorf("%s: no road and no water at the edge", side)
		}
		for _, run := range out.Edge {
			if !run.GoesOn {
				t.Errorf("%s: the %s at %d does not go on", side, run.Kind, run.From)
			}
		}
		version = out.Version
		samePlaces(t, "the growth to the "+side, before, v.savedPlaces())
		if now := v.everywhere("Tavern"); now != tavern {
			t.Errorf("after the growth to the %s the Tavern has the numbers %v, and had %v", side, now, tavern)
		}
	}
	// The old land is whole in the new one.
	if old := v.land(http.MethodGet, "terrain?x=-100&y=-136&w=260&h=204", nil); strings.Join(old.Rows, "\n") != strings.Join(first.Rows, "\n") {
		t.Error("the old land has changed")
	}

	// The one who was walking gets where he wanted to go.
	there := false
	for range 200 {
		v.clock = v.clock.Add(sim.LocomotionTickInterval)
		v.in(func(w *sim.World) error { _, err := sim.EvaluateLocomotion(v.clock).Fn(w); return err })
		if there = v.w.Published().Actors[walker].Pos == goal; there {
			break
		}
	}
	if !there {
		t.Errorf("he is at %v and wanted to go to %v", v.w.Published().Actors[walker].Pos, goal)
	}

	before = v.savedPlaces()
	live := v.w.Published()
	v.stop()
	v = runVillage(t, v.f)
	again := v.w.Published()
	if again.Terrain.Area != want || again.Terrain.Version() != version {
		t.Errorf("after a restart the land is %+v", again.Terrain.Area)
	}
	for id, a := range live.Actors {
		if b := again.Actors[id]; b == nil || b.Pos != a.Pos {
			t.Errorf("after a restart %s is not at %v: %+v", a.DisplayName, a.Pos, b)
		}
	}
	for id, o := range live.VillageObjects {
		if b := again.VillageObjects[id]; b == nil || b.Pos != o.Pos {
			t.Errorf("after a restart object %s is not at %v", id, o.Pos)
		}
	}
	v.in(func(w *sim.World) error {
		if w.AwayActors[traveler] == nil {
			t.Error("after a restart the traveler is not away")
		}
		if a := w.Actors[sleeper]; a.SleepingUntil == nil || !a.SleepingUntil.Equal(until) {
			t.Errorf("after a restart the sleeper sleeps until %v", a.SleepingUntil)
		}
		return nil
	})
	samePlaces(t, "a restart", before, v.savedPlaces())
}

// An agent makes a whole expansion with the umbilical alone: 40 rows in the north with a
// road, a pond and a wood round them, the old edge opened, and a sign that somebody walks to.
//
//	go test ./sim/repo/pg -run AgentMakesAnExpansion -artifacts -outputdir DIR
//
// keeps the pictures of the village before and after.
func TestIntegration_AgentMakesAnExpansion(t *testing.T) {
	const more = 40
	v := runVillage(t, livingVillage(t))
	picture := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(t.ArtifactDir(), name), v.umbilical(http.MethodGet, "map.png?numbers=1&scale=5", nil, http.StatusOK), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	picture("before.png")

	// Look, and try.
	land := v.land(http.MethodGet, "terrain", nil)
	try := v.land(http.MethodPost, "terrain/grow", map[string]any{"side": "north", "count": more, "base": land.Version, "dry_run": true})
	if now := v.land(http.MethodGet, "terrain", nil); now.Version != land.Version || now.Land != land.Land {
		t.Error("a dry run changed the land")
	}
	road, river := 0, [2]int{}
	for _, run := range try.Edge {
		switch run.Kind {
		case "road":
			road = run.From
		case "water":
			river = [2]int{run.From, run.To}
		}
	}
	if road == 0 || river[1] == 0 {
		t.Fatalf("at the north edge there is %+v, and this test needs a road and a river", try.Edge)
	}

	// Draw the new land. The old road and the river go on ("."). A road turns off to the
	// east and ends at a pond, and thick woods stand round it all.
	turn := land.Land.Y - 18 // the row of the new road
	// How deep the woods are at a place along the edge.
	woods := func(along int) int {
		a := float64(along)
		return int(9 + 3*math.Sin(a/9) + 2*math.Sin(a/3.7+1))
	}
	end := river[0] - 30
	rows := make([]string, more)
	for r := range rows {
		y := r - more + land.Land.Y
		row := make([]byte, land.Land.W)
		for c := range row {
			x := c + land.Land.X
			dx, dy := x-end-8, y-turn
			switch {
			case x >= road && x < road+2, x >= river[0] && x <= river[1]:
				row[c] = '.'
			case y >= turn && y < turn+2 && x > road && x < end:
				row[c] = '1'
			case dx*dx+3*dy*dy < 20:
				row[c] = '6'
			case dx*dx+3*dy*dy < 50:
				row[c] = '5'
			case r < woods(x) || c < woods(y) || c >= land.Land.W-woods(y+50):
				row[c] = '8'
			case math.Sin(float64(x)/5)+math.Sin(float64(y)/4)+math.Sin(float64(x+2*y)/3) > 1:
				row[c] = '2'
			default:
				row[c] = '3'
			}
		}
		rows[r] = string(row)
	}
	grown := v.land(http.MethodPost, "terrain/grow", map[string]any{"side": "north", "count": more, "base": land.Version, "rows": rows})
	for _, run := range grown.Edge {
		if !run.GoesOn {
			t.Errorf("the %s at column %d is cut off", run.Kind, run.From)
		}
	}

	// The old edge stands in the middle now. Its woods become a meadow.
	const deep = 20
	edge := v.land(http.MethodGet, fmt.Sprintf("terrain?x=%d&y=%d&w=%d&h=%d", land.Land.X, land.Land.Y, land.Land.W, deep), nil)
	for r, row := range edge.Rows {
		y := r + land.Land.Y
		meadow := []byte(row)
		for x, tile := range meadow {
			meadow[x] = '.'
			if tile == '8' && x >= woods(y) && x < land.Land.W-woods(y+50) {
				meadow[x] = '3'
			}
		}
		edge.Rows[r] = string(meadow)
	}
	painted := v.land(http.MethodPost, "terrain/paint", map[string]any{"x": edge.Part.X, "y": edge.Part.Y, "rows": edge.Rows, "base": grown.Version})
	if painted.Changed < 500 {
		t.Errorf("%d tiles of the old edge were painted", painted.Changed)
	}

	// A sign at the end of the new road.
	var asset string
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT id FROM asset WHERE name = 'Wood Sign Post'`).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	place := sim.TilePos{X: end - 1, Y: turn - 1}
	var sign struct{ ID string }
	if err := json.Unmarshal(v.umbilical(http.MethodPost, "object/create", map[string]any{"asset_id": asset, "x": place.Center().X, "y": place.Center().Y}, http.StatusOK), &sign); err != nil {
		t.Fatal(err)
	}
	v.umbilical(http.MethodPost, "object/set-display-name", map[string]any{"object_id": sign.ID, "display_name": "North Meadow"}, http.StatusOK)
	picture("after.png")

	// Somebody walks there from the village, and out by the old road to the new edge.
	walker := v.who("Josiah Thorne")
	v.walk(walker, sim.TilePos{X: place.X, Y: turn})
	v.walk(walker, sim.TilePos{X: road, Y: land.Land.Y - more})
	v.walk(walker, sim.TilePos{X: place.X, Y: turn})

	// While he is there the growth cannot be taken back.
	refusal := string(v.umbilical(http.MethodPost, "terrain/undo-grow", map[string]any{"base": painted.Version}, http.StatusConflict))
	if !strings.Contains(refusal, "Josiah Thorne") || !strings.Contains(refusal, "North Meadow") {
		t.Errorf("the refusal says %s", refusal)
	}

	// All of it is there after a restart.
	v.save()
	v.stop()
	v = runVillage(t, v.f)
	now := v.w.Published()
	if now.Terrain.Version() != painted.Version || now.Terrain.Area != (sim.Area{X: sim.StartMapX, Y: sim.StartMapY - more, W: sim.StartMapW, H: sim.StartMapH + more}) {
		t.Errorf("after a restart the land is %+v", now.Terrain.Area)
	}
	if o := now.VillageObjects[sim.VillageObjectID(sign.ID)]; o == nil || o.Pos.Tile() != place || o.DisplayName != "North Meadow" {
		t.Errorf("after a restart the sign is %+v", o)
	}
	if at := now.Actors[walker].Pos; at != (sim.TilePos{X: place.X, Y: turn}) {
		t.Errorf("after a restart he is at %v", at)
	}
	var saved sim.TilePos
	if err := v.f.Pool.QueryRow(t.Context(), `SELECT current_x, current_y FROM actor WHERE id = $1`, string(walker)).Scan(&saved.X, &saved.Y); err != nil || saved != (sim.TilePos{X: place.X, Y: turn}) {
		t.Errorf("he is saved at %v (%v)", saved, err)
	}

	// He goes home, the sign goes, and the growth is taken back, with the old edge.
	v.walk(walker, sim.TilePos{X: 0, Y: 23})
	v.umbilical(http.MethodPost, "object/delete", map[string]any{"object_id": sign.ID}, http.StatusOK)
	back := v.land(http.MethodPost, "terrain/undo-grow", map[string]any{"base": painted.Version, "ground": true})
	if back.Version != land.Version || back.Painted != painted.Changed {
		t.Errorf("taken back: %+v", back)
	}
	stored, err := NewTerrainRepo(v.f.Pool).Load(t.Context())
	if err != nil || stored.Version() != land.Version {
		t.Errorf("the database has other land (%v)", err)
	}
	if n := count(t, v.f, `SELECT count(*) FROM actor WHERE current_y < $1`, sim.StartMapY); n != 0 {
		t.Errorf("%d people are saved on the land that is gone", n)
	}
	v.umbilical(http.MethodPost, "terrain/undo-grow", map[string]any{"base": back.Version}, http.StatusConflict)
}

// ownerAuth lets every token in as somebody without any right at the memory API.
type ownerAuth struct{}

func (ownerAuth) Verify(string) httpapi.VerifyResult {
	return httpapi.VerifyResult{Valid: true, User: &httpapi.AuthUser{Username: "the-owner", Realms: []string{"salem"}}}
}

// LLM-1618: the owner of a village has no agent. He grows it in the editor, paints a road on
// the new land with the brush, and takes the growth back. These are the requests that the
// editor sends (client/scripts/land_size.gd, terrain_saver.gd).
func TestIntegration_OwnerGrowsInTheEditor(t *testing.T) {
	v := runVillage(t, livingVillage(t))
	srv := httpapi.NewServer(v.w, ownerAuth{})
	land := NewTerrainRepo(v.f.Pool)
	srv.SetTerrainWriter(land)
	srv.SetLandGrower(land, v.checkpoint)
	h := srv.Handler()
	send := func(method, path string, body map[string]any, want int) landAnswer {
		t.Helper()
		text, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, "/api/village/"+path, bytes.NewReader(text))
		r.Header.Set("Authorization", "Bearer owner")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("%s %s = %d %.300s, want %d", method, path, rec.Code, rec.Body, want)
		}
		var out landAnswer
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	before := v.savedPlaces()
	small := v.w.Published().Terrain
	grow := map[string]any{"side": "west", "count": 25, "base": small.Version(), "dry_run": true}
	send(http.MethodPost, "admin/terrain/grow", grow, http.StatusForbidden) // he is nobody here yet

	// The starter village has no player, so a villager lends him his body. Nobody has both an
	// agent and a login.
	owner, agent := v.who("Josiah Thorne"), ""
	admin := func(is bool) {
		v.in(func(w *sim.World) error {
			a := w.Actors[owner]
			a.LoginUsername, a.IsAdmin = "", is
			if is {
				a.LoginUsername = "the-owner"
			}
			a.LLMAgent, agent = agent, a.LLMAgent
			return nil
		})
	}
	admin(true)
	send(http.MethodPost, "admin/terrain/grow", grow, http.StatusOK)
	if v.w.Published().Terrain.Version() != small.Version() {
		t.Error("the look at the result changed the land")
	}
	grow["dry_run"] = false
	grown := send(http.MethodPost, "admin/terrain/grow", grow, http.StatusOK)
	now := v.w.Published().Terrain
	if now.Version() != grown.Version || now.Area != (sim.Area{X: small.X - 25, Y: small.Y, W: small.W + 25, H: small.H}) {
		t.Fatalf("the land is %+v", now.Area)
	}

	painted := bytes.Clone(now.Data)
	for x := small.X - 20; x < small.X-5; x++ {
		painted[now.Index(x, 40)] = sim.TerrainDirt
	}
	saved := send(http.MethodPut, "terrain", map[string]any{"width": now.W, "height": now.H, "data": painted, "base": grown.Version}, http.StatusOK)
	stored, err := land.Load(t.Context())
	if err != nil || stored.Version() != saved.Version {
		t.Errorf("the database has other land than the one with the road (%v)", err)
	}
	if at, _ := stored.At(small.X-10, 40); at != sim.TerrainDirt {
		t.Error("the road on the new land is not stored")
	}

	send(http.MethodPost, "admin/terrain/undo-grow", map[string]any{"base": saved.Version, "dry_run": true}, http.StatusOK)
	back := send(http.MethodPost, "admin/terrain/undo-grow", map[string]any{"base": saved.Version}, http.StatusOK)
	if stored, err = land.Load(t.Context()); err != nil || back.Version != small.Version() || stored.Version() != small.Version() {
		t.Errorf("after the growth was taken back the land is not the one of before (%v)", err)
	}
	admin(false)
	samePlaces(t, "a growth in the editor", before, v.savedPlaces())
}

// The database keeps the last growths and forgets older ones, and stores a growth whole or
// not at all.
func TestIntegration_LandGrowthRows(t *testing.T) {
	f := newFixture(t)
	repo := NewTerrainRepo(f.Pool)
	if g, err := repo.LastGrowth(t.Context()); g != nil || err != nil {
		t.Fatalf("a new village has the growth %+v, %v", g, err)
	}
	land := &sim.Terrain{Area: sim.Area{X: 4, Y: 9, W: 6, H: 5}, Data: bytes.Repeat([]byte{sim.TerrainDirt}, 30)}
	if err := repo.Save(t.Context(), land, "a"); err != nil {
		t.Fatal(err)
	}
	lands := []*sim.Terrain{land}
	for range growthsKept + 2 {
		grown, _, err := land.Grow(sim.SideWest, 3, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Grow(t.Context(), land, grown, "an-agent"); err != nil {
			t.Fatal(err)
		}
		land = grown
		lands = append(lands, land)
	}
	for i := len(lands) - 2; i >= 2; i-- {
		g, err := repo.LastGrowth(t.Context())
		if err != nil || g == nil || g.Before.Area != lands[i].Area || g.Before.Version() != lands[i].Version() || g.By != "an-agent" || time.Since(g.At) > time.Hour {
			t.Fatalf("growth %d is %+v, %v", i, g, err)
		}
		if err := repo.TakeBack(t.Context(), g.ID, g.Before, "an-agent"); err != nil {
			t.Fatal(err)
		}
		if err := repo.TakeBack(t.Context(), g.ID, land, "an-agent"); err == nil {
			t.Error("the same growth was taken back twice")
		}
		if now, err := repo.Load(t.Context()); err != nil || now.Version() != lands[i].Version() {
			t.Errorf("after growth %d was taken back: %+v, %v", i, now, err)
		}
	}
	if g, err := repo.LastGrowth(t.Context()); g != nil || err != nil {
		t.Errorf("more than %d growths are kept: %+v, %v", growthsKept, g, err)
	}

	// The second statement of a growth fails: the database takes no land without bytes. What
	// the first one did is gone too.
	small, large := lands[2], lands[3]
	noBytes := &sim.Terrain{Area: large.Area}
	is := func(what string, land *sim.Terrain, growth *sim.Terrain) {
		t.Helper()
		if now, err := repo.Load(t.Context()); err != nil || now.Version() != land.Version() {
			t.Errorf("%s: the land is %+v, %v", what, now, err)
		}
		g, err := repo.LastGrowth(t.Context())
		if err != nil || (g == nil) != (growth == nil) || g != nil && g.Before.Version() != growth.Version() {
			t.Errorf("%s: the last growth is %+v, %v", what, g, err)
		}
	}
	is("at first", small, nil)
	if err := repo.Grow(t.Context(), small, noBytes, "a"); err == nil || !strings.Contains(err.Error(), "null value") {
		t.Errorf("a growth without bytes: %v", err)
	}
	is("after half of a growth", small, nil)
	if err := repo.Grow(t.Context(), small, large, "a"); err != nil {
		t.Fatal(err)
	}
	g, err := repo.LastGrowth(t.Context())
	if err != nil || g == nil {
		t.Fatalf("%+v, %v", g, err)
	}
	if err := repo.TakeBack(t.Context(), g.ID, noBytes, "a"); err == nil || !strings.Contains(err.Error(), "null value") {
		t.Errorf("an undo without bytes: %v", err)
	}
	is("after half of an undo", large, small)
	if err := repo.TakeBack(t.Context(), g.ID, g.Before, "a"); err != nil {
		t.Errorf("the second try: %v", err)
	}
	is("after the undo", small, nil)
}

// A write whose commit is still on its way. The land from before it is no answer then: it
// would be taken for a write that did not go through.
func TestIntegration_LandSettled(t *testing.T) {
	f := newFixture(t)
	repo := NewTerrainRepo(f.Pool)
	if land, err := repo.Settled(t.Context()); err == nil {
		t.Errorf("a village without land has %+v", land)
	}
	old := &sim.Terrain{Area: sim.Area{W: 3, H: 2}, Data: bytes.Repeat([]byte{sim.TerrainDirt}, 6)}
	if err := repo.Save(t.Context(), old, "a"); err != nil {
		t.Fatal(err)
	}
	next, _, err := old.Grow(sim.SideNorth, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, commit := range []bool{false, true} {
		tx, err := f.Pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if err := saveTerrain(t.Context(), tx, next, "a"); err != nil {
			t.Fatal(err)
		}
		short, stop := context.WithTimeout(t.Context(), 200*time.Millisecond)
		if land, err := repo.Settled(short); err == nil {
			t.Errorf("while it is on its way: %+v", land.Area)
		}
		stop()
		answer := make(chan *sim.Terrain, 1)
		go func() {
			land, err := repo.Settled(t.Context())
			if err != nil {
				t.Error(err)
			}
			answer <- land
		}()
		want := old
		if commit {
			want, err = next, tx.Commit(t.Context())
		} else {
			err = tx.Rollback(t.Context())
		}
		if err != nil {
			t.Fatal(err)
		}
		if land := <-answer; land == nil || land.Version() != want.Version() {
			t.Errorf("commit %v: %+v, want %+v", commit, land, want)
		}
	}
}
