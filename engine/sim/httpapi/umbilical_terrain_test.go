package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const landRoute = "/api/village/umbilical/terrain"

// landStore is the database's half of the land in memory. fail is asked before each write,
// with its name: "" lets it through, "refuse" does not store it, "lost" stores it and loses
// the answer, and "away" is that and a database that cannot be read afterwards.
type landStore struct {
	mu          sync.Mutex
	land        *sim.Terrain
	growths     []sim.LandGrowth
	fail        func(what string) string
	unreadable  bool
	checkpoints []sim.Area // the village's land at each checkpoint
	world       *sim.World
}

func (s *landStore) write(what string, do func()) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	how := ""
	if s.fail != nil {
		how = s.fail(what)
	}
	if how != "refuse" {
		do()
	}
	s.unreadable = how == "away"
	if how != "" {
		return errors.New("the connection is gone")
	}
	return nil
}

func (s *landStore) Save(_ context.Context, t *sim.Terrain, _ string) error {
	return s.write("save", func() { s.land = t })
}

func (s *landStore) Grow(_ context.Context, before, grown *sim.Terrain, by string) error {
	return s.write("grow", func() {
		s.growths = append(s.growths, sim.LandGrowth{ID: int64(len(s.growths) + 1), At: time.Now().UTC(), By: by, Before: before})
		s.land = grown
	})
}

func (s *landStore) LastGrowth(context.Context) (*sim.LandGrowth, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.growths) == 0 {
		return nil, nil
	}
	g := s.growths[len(s.growths)-1]
	return &g, nil
}

func (s *landStore) TakeBack(_ context.Context, id int64, small *sim.Terrain, _ string) error {
	return s.write("take back", func() {
		if id != s.growths[len(s.growths)-1].ID {
			panic("not the last growth")
		}
		s.growths = s.growths[:len(s.growths)-1]
		s.land = small
	})
}

func (s *landStore) Load(context.Context) (*sim.Terrain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unreadable {
		return nil, errors.New("no database")
	}
	return s.land, nil
}

func (s *landStore) checkpoint(context.Context) error {
	return s.write("checkpoint", func() { s.checkpoints = append(s.checkpoints, s.world.Published().Terrain.Area) })
}

// landServer is a village with some grass, a road that leaves in the north at columns 50 and
// 51, and a brook in the west at row 80.
func landServer(t *testing.T) (*Server, *landStore, func(path, body string, want int) map[string]any, func() umbilicalLandDTO) {
	t.Helper()
	srv, h := controlServer(t, operatorPerms)
	land := &sim.Terrain{Area: sim.StartArea(), Data: land(sim.TerrainLightGrass)}
	for y := range 30 {
		land.Data[land.Index(50, y)], land.Data[land.Index(51, y)] = sim.TerrainDirt, sim.TerrainDirt
		land.Data[land.Index(y, 80)] = sim.TerrainShallowWater
	}
	if _, err := srv.world.Send(sim.SetTerrain(land)); err != nil {
		t.Fatal(err)
	}
	store := &landStore{land: land, world: srv.world}
	srv.SetTerrainWriter(store)
	srv.SetLandGrower(store, store.checkpoint)
	post := func(path, body string, want int) map[string]any {
		t.Helper()
		rec := postReq(t, h, landRoute+path, "tok", body)
		if rec.Code != want {
			t.Errorf("POST %s %.150s = %d %.300s, want %d", path, body, rec.Code, rec.Body, want)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Errorf("POST %s: %v in %q", path, err, rec.Body)
		}
		return out
	}
	read := func() umbilicalLandDTO {
		t.Helper()
		rec := req(t, h, landRoute, "tok")
		var out umbilicalLandDTO
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("GET terrain = %d %.200s", rec.Code, rec.Body)
		}
		return out
	}
	return srv, store, post, read
}

// tileOf is a tile of written land, by its number.
func tileOf(l umbilicalLandDTO, x, y int) string {
	return l.Rows[y-l.Part.Y][x-l.Part.X : x-l.Part.X+1]
}

// The whole way: look, try, grow, paint, change one's mind.
func TestUmbilicalTerrain(t *testing.T) {
	_, store, post, read := landServer(t)
	before := read()
	if before.Land != (areaDTO{W: sim.StartMapW, H: sim.StartMapH}) || before.Part != before.Land || len(before.Rows) != sim.StartMapH || before.Legend["1"] == "" {
		t.Errorf("the land is %+v, the part %+v, %d rows", before.Land, before.Part, len(before.Rows))
	}
	same := func(what string) {
		t.Helper()
		if now := read(); now.Version != before.Version || now.Land != before.Land || store.land.Version() != before.Version {
			t.Errorf("%s changed the land", what)
		}
	}

	grow := func(base string, dry bool) string {
		return fmt.Sprintf(`{"side":"north","count":20,"base":%q,"dry_run":%v}`, base, dry)
	}
	dry := post("/grow", grow(before.Version, true), http.StatusOK)
	same("a dry run")
	if fmt.Sprint(dry["edge"]) != "[map[from:50 goes_on:true kind:road to:51]]" || dry["version"] != before.Version || dry["dry_run"] != true ||
		fmt.Sprint(dry["land"]) != "map[h:224 w:260 x:0 y:-20]" || fmt.Sprint(dry["added"]) != "map[h:20 w:260 x:0 y:-20]" {
		t.Errorf("the dry run says %v", dry)
	}
	post("/grow", grow("older", false), http.StatusConflict)
	post("/grow", `{"side":"north","count":20}`, http.StatusBadRequest)
	post("/grow", fmt.Sprintf(`{"side":"up","count":20,"base":%q}`, before.Version), http.StatusBadRequest)
	post("/grow", fmt.Sprintf(`{"side":"north","count":1000,"base":%q}`, before.Version), http.StatusBadRequest)
	post("/undo-grow", fmt.Sprintf(`{"base":%q}`, before.Version), http.StatusConflict)
	same("a refused growth")

	grown := post("/grow", grow(before.Version, false), http.StatusOK)
	now := read()
	if now.Version != grown["version"] || now.Version == before.Version || now.Land != (areaDTO{Y: -20, W: 260, H: 224}) || store.land.Version() != now.Version {
		t.Errorf("after the growth: %+v, and the answer was %v", now.Land, grown)
	}
	if tileOf(now, 50, -20) != "1" || tileOf(now, 49, -20) != "3" || tileOf(now, 51, 3) != "1" {
		t.Error("the road does not go on to the new edge")
	}
	// Written for the land before the growth.
	conflict := post("/paint", fmt.Sprintf(`{"x":0,"y":0,"rows":["8"],"base":%q}`, before.Version), http.StatusConflict)
	if conflict["version"] != now.Version {
		t.Errorf("the refusal names %v", conflict["version"])
	}

	paint := func(x, y int, base string, dry bool, rows ...string) string {
		list, _ := json.Marshal(rows)
		return fmt.Sprintf(`{"x":%d,"y":%d,"rows":%s,"base":%q,"dry_run":%v}`, x, y, list, base, dry)
	}
	if out := post("/paint", paint(10, -1, now.Version, true, "666", ".6."), http.StatusOK); out["changed"] != 4.0 || out["version"] != now.Version {
		t.Errorf("the dry run says %v", out)
	}
	painted := post("/paint", paint(10, -1, now.Version, false, "666", ".6."), http.StatusOK)
	now = read()
	if now.Version != painted["version"] || tileOf(now, 10, -1) != "6" || tileOf(now, 11, 0) != "6" || tileOf(now, 10, 0) != "2" || store.land.Version() != now.Version {
		t.Errorf("painted: %v", painted)
	}
	// The same again changes nothing, and nothing is stored.
	store.fail = func(what string) string { t.Errorf("%s of land that is there already", what); return "" }
	if out := post("/paint", paint(10, -1, now.Version, false, "666"), http.StatusOK); out["changed"] != 0.0 || out["version"] != now.Version {
		t.Errorf("painted again: %v", out)
	}
	store.fail = nil
	post("/paint", paint(-1, 0, now.Version, false, "6"), http.StatusBadRequest)
	post("/paint", paint(0, 0, now.Version, false, "x"), http.StatusBadRequest)
	post("/paint", fmt.Sprintf(`{"rows":["6"],"base":%q}`, now.Version), http.StatusBadRequest)

	undo := func(base string, more string) string { return fmt.Sprintf(`{"base":%q%s}`, base, more) }
	if out := post("/undo-grow", undo(now.Version, `,"dry_run":true`), http.StatusOK); out["painted"] != 1.0 || fmt.Sprint(out["land"]) != "map[h:204 w:260 x:0 y:0]" {
		t.Errorf("the dry run says %v", out)
	}
	if len(store.checkpoints) != 0 || read().Version != now.Version {
		t.Error("a dry run took the growth back")
	}
	post("/undo-grow", undo(before.Version, ""), http.StatusConflict)
	out := post("/undo-grow", undo(now.Version, ""), http.StatusOK)
	now = read()
	if now.Land != before.Land || now.Version != out["version"] || tileOf(now, 11, 0) != "6" || store.land.Version() != now.Version || len(store.growths) != 0 {
		t.Errorf("after undo-grow: %+v; %v", now.Land, out)
	}
	if len(store.checkpoints) != 1 || store.checkpoints[0] != sim.StartArea() {
		t.Errorf("the village was saved with the land %+v, want once with the smaller one", store.checkpoints)
	}

	// And with the ground from before.
	grown = post("/grow", grow(now.Version, false), http.StatusOK)
	was := now.Version
	painted = post("/paint", paint(0, 0, grown["version"].(string), false, "4444"), http.StatusOK)
	post("/undo-grow", undo(painted["version"].(string), `,"ground":true`), http.StatusOK)
	if now = read(); now.Version != was {
		t.Error("the ground from before the growth is not back")
	}
}

// Two growths, taken back one after the other, and one on the other side.
func TestUmbilicalTerrain_TwoGrowths(t *testing.T) {
	_, store, post, read := landServer(t)
	versions := []string{read().Version}
	for _, side := range []string{"west", "south"} {
		out := post("/grow", fmt.Sprintf(`{"side":%q,"count":7,"base":%q}`, side, versions[len(versions)-1]), http.StatusOK)
		versions = append(versions, out["version"].(string))
	}
	if now := read(); now.Land != (areaDTO{X: -7, W: 267, H: 211}) || tileOf(now, -7, 80) != "5" {
		t.Errorf("after both: %+v", now.Land)
	}
	for i := len(versions) - 1; i > 0; i-- {
		if out := post("/undo-grow", fmt.Sprintf(`{"base":%q}`, versions[i]), http.StatusOK); out["version"] != versions[i-1] {
			t.Errorf("growth %d taken back: %v", i, out)
		}
	}
	if len(store.growths) != 0 {
		t.Errorf("%d growths are left", len(store.growths))
	}
}

// Somebody stands on the new land.
func TestUmbilicalTerrain_UndoRefused(t *testing.T) {
	srv, store, post, _ := landServer(t)
	grown := post("/grow", fmt.Sprintf(`{"side":"north","count":5,"base":%q}`, store.land.Version()), http.StatusOK)["version"].(string)
	stand := func(at sim.TilePos) {
		if _, err := srv.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) { w.Actors["hannah"].Pos = at; return nil, nil }}); err != nil {
			t.Fatal(err)
		}
	}
	stand(sim.TilePos{X: 9, Y: -3})
	for _, dry := range []bool{true, false} {
		out := post("/undo-grow", fmt.Sprintf(`{"base":%q,"dry_run":%v}`, grown, dry), http.StatusConflict)
		if text := fmt.Sprint(out["error"]); !strings.Contains(text, "(9, -3)") {
			t.Errorf("the refusal says %q", text)
		}
	}
	if len(store.checkpoints) != 0 || store.land.Version() != grown {
		t.Error("a refused undo-grow changed something")
	}
	stand(sim.TilePos{X: 9, Y: 3})
	post("/undo-grow", fmt.Sprintf(`{"base":%q}`, grown), http.StatusOK)
}

// What the village and the database have after each kind of failure. They have the same
// land, or no more changes are taken until the next start.
func TestUmbilicalTerrain_Failures(t *testing.T) {
	for _, c := range []struct {
		change, at, how string
		status          int
		village         string // the land in the running village afterwards
		database        string
		shut            bool // no more changes before the next start
	}{
		{"grow", "grow", "refuse", 500, "before", "before", false},
		{"grow", "grow", "lost", 200, "after", "after", false},
		{"grow", "grow", "away", 500, "before", "after", true},
		{"paint", "save", "refuse", 500, "before", "before", false},
		{"paint", "save", "lost", 200, "after", "after", false},
		{"paint", "save", "away", 500, "before", "after", true},
		{"undo-grow", "checkpoint", "refuse", 500, "before", "before", false},
		{"undo-grow", "take back", "refuse", 500, "before", "before", false},
		{"undo-grow", "take back", "lost", 200, "after", "after", false},
		// The smaller land: nobody can get to where the database perhaps has no land.
		{"undo-grow", "take back", "away", 500, "after", "after", true},
	} {
		t.Run(c.change+"/"+c.at+"/"+c.how, func(t *testing.T) {
			_, store, post, read := landServer(t)
			body := func(base string) string { return fmt.Sprintf(`{"side":"north","count":5,"base":%q}`, base) }
			if c.change != "grow" {
				post("/grow", body(store.land.Version()), http.StatusOK)
			}
			before := read()
			switch c.change {
			case "paint":
				body = func(base string) string { return fmt.Sprintf(`{"x":0,"y":0,"rows":["9"],"base":%q}`, base) }
			case "undo-grow":
				body = func(base string) string { return fmt.Sprintf(`{"base":%q}`, base) }
			}
			store.fail = func(what string) string {
				if what == c.at {
					return c.how
				}
				return ""
			}
			post("/"+c.change, body(before.Version), c.status)
			is := func(version string) string {
				if version == before.Version {
					return "before"
				}
				return "after"
			}
			now := read()
			if is(now.Version) != c.village || is(store.land.Version()) != c.database {
				t.Errorf("the village has the land from %s and the database that from %s, want %s and %s", is(now.Version), is(store.land.Version()), c.village, c.database)
			}
			// The next change goes through, or none does.
			store.fail, store.unreadable = nil, false
			want := http.StatusOK
			if c.shut {
				want = http.StatusServiceUnavailable
			}
			post("/paint", fmt.Sprintf(`{"x":3,"y":3,"rows":["7"],"base":%q}`, now.Version), want)
			if !c.shut && store.land.Version() != read().Version {
				t.Error("the village and the database have different land")
			}
		})
	}
}

// A growth, a painting over the umbilical and a save in the editor at one time, all made for
// the same land: one is taken, and the others are refused. The one that is taken stands
// still between its check and its end, so that the others have all the time to get in.
func TestUmbilicalTerrain_AtOnce(t *testing.T) {
	for _, first := range []string{"grow", "paint", "save"} {
		t.Run(first, func(t *testing.T) {
			srv, store, _, read := landServer(t)
			seedAdmin(t, srv.world, "the-admin", "op")
			base := read().Version
			h := srv.Handler()
			send := map[string]func() int{
				"grow": func() int {
					return postReq(t, h, landRoute+"/grow", "tok", fmt.Sprintf(`{"side":"west","count":9,"base":%q}`, base)).Code
				},
				"paint": func() int {
					return postReq(t, h, landRoute+"/paint", "tok", fmt.Sprintf(`{"x":0,"y":0,"rows":["9"],"base":%q}`, base)).Code
				},
				"save": func() int {
					return doReq(t, srv, http.MethodPut, "/api/village/terrain", terrainBody(land(sim.TerrainRoughGrass), base)).Code
				},
			}
			writing, goOn := make(chan struct{}), make(chan struct{})
			var once sync.Once
			store.fail = func(string) string {
				once.Do(func() { close(writing); <-goOn })
				return ""
			}
			codes := map[string]int{}
			var mu sync.Mutex
			var all sync.WaitGroup
			run := func(what string) {
				all.Go(func() {
					code := send[what]()
					mu.Lock()
					defer mu.Unlock()
					codes[what] = code
				})
			}
			run(first)
			<-writing
			for what := range send {
				if what != first {
					run(what)
				}
			}
			time.Sleep(20 * time.Millisecond) // the others get as far as they can
			close(goOn)
			all.Wait()
			for what, code := range codes {
				if want := map[bool]int{true: http.StatusOK, false: http.StatusConflict}[what == first]; code != want {
					t.Errorf("%s: status %d, want %d", what, code, want)
				}
			}
			if now := read(); now.Version != store.land.Version() || now.Version == base {
				t.Error("the village and the database have different land, or the old one")
			}
		})
	}
}

func TestUmbilicalTerrain_WhoAndWhat(t *testing.T) {
	_, h := controlServer(t, map[string][]string{})
	for _, path := range []string{"/paint", "/grow", "/undo-grow"} {
		if rec := postReq(t, h, landRoute+path, "tok", `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s by somebody who is no operator: %d", path, rec.Code)
		}
	}
	if rec := req(t, h, landRoute, "tok"); rec.Code != http.StatusForbidden {
		t.Errorf("read by somebody who is no operator: %d", rec.Code)
	}
	_, h = controlServer(t, operatorPerms) // without a database
	for _, path := range []string{"/paint", "/grow", "/undo-grow"} {
		if rec := postReq(t, h, landRoute+path, "tok", `{}`); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s without a database: %d", path, rec.Code)
		}
	}

	srv, _, post, _ := landServer(t)
	h = srv.Handler()
	var part umbilicalLandDTO
	rec := req(t, h, landRoute+"?x=49&y=-5&w=4&h=7", "tok")
	if err := json.Unmarshal(rec.Body.Bytes(), &part); err != nil || part.Part != (areaDTO{X: 49, Y: 0, W: 4, H: 2}) || strings.Join(part.Rows, " ") != "2112 2112" {
		t.Errorf("a part = %d %.300s", rec.Code, rec.Body)
	}
	for _, bad := range []string{"?x=1", "?x=1&y=1&w=0&h=1", "?x=a&y=1&w=1&h=1", "?x=900&y=1&w=1&h=1", "?x=9223372036854775807&y=1&w=9223372036854775807&h=1"} {
		if rec := req(t, h, landRoute+bad, "tok"); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %.200s", bad, rec.Code, rec.Body)
		}
	}
	// The largest land fits into a request, and a body far past it does not.
	rows, _ := json.Marshal(strings.Split(strings.TrimSuffix(strings.Repeat(strings.Repeat("3", 512)+"\n", 512), "\n"), "\n"))
	if len(rows)+200 > maxWrittenLandBytes {
		t.Errorf("the largest land needs %d bytes, and %d are taken", len(rows), maxWrittenLandBytes)
	}
	post("/paint", fmt.Sprintf(`{"x":0,"y":0,"rows":[%q],"base":"x"}`, strings.Repeat("3", maxWrittenLandBytes)), http.StatusBadRequest)
}
