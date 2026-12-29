package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const landRoute = "/api/village/umbilical/terrain"

// landStore is the database's half of the land in memory. fail is asked before each write,
// with its name: "" lets it through, "refuse" does not store it, "lost" stores it and loses
// the answer, and "away" is that and a database that cannot be read afterwards. written is
// called after each write that went through. Both are called without the lock, so that
// writes at one time are seen.
type landStore struct {
	reading     func() // called when the last growth is read; may be nil
	mu          sync.Mutex
	land        *sim.Terrain
	growths     []sim.LandGrowth
	writes      []string // their names
	fail        func(what string) string
	written     func(what string)
	unreadable  bool
	checkpoints []sim.Area // the village's land at each checkpoint
	world       *sim.World
}

func (s *landStore) write(what string, do func()) error {
	how := ""
	if s.fail != nil {
		how = s.fail(what)
	}
	s.mu.Lock()
	s.writes = append(s.writes, what)
	if how != "refuse" {
		do()
	}
	s.unreadable = how == "away"
	s.mu.Unlock()
	if how != "" {
		return errors.New("the connection is gone")
	}
	if s.written != nil {
		s.written(what)
	}
	return nil
}

func (s *landStore) Save(_ context.Context, t *sim.Terrain, _ string) error {
	return s.write("save", func() { s.land = t })
}

func (s *landStore) Grow(_ context.Context, before, grown *sim.Terrain, by string) error {
	return s.write("grow", func() {
		s.growths = append(s.growths, sim.LandGrowth{ID: int64(len(s.growths) + 1), At: time.Now().In(time.FixedZone("", -5*3600)), By: by, Before: before})
		s.land = grown
	})
}

func (s *landStore) LastGrowth(context.Context) (*sim.LandGrowth, error) {
	if s.reading != nil {
		s.reading()
	}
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

func (s *landStore) Settled(context.Context) (*sim.Terrain, error) {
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
// 51, and a brook in the west at row 60.
func landServer(t *testing.T) (*Server, *landStore, func(path, body string, want int) map[string]any, func() umbilicalLandDTO) {
	t.Helper()
	return landServerFor(t, operatorPerms, landRoute)
}

// landServerFor is landServer for somebody with these rights, who uses the routes under base.
func landServerFor(t *testing.T, perms map[string][]string, base string) (*Server, *landStore, func(path, body string, want int) map[string]any, func() umbilicalLandDTO) {
	t.Helper()
	srv, h := controlServer(t, perms)
	land := &sim.Terrain{Area: sim.StartArea(), Data: land(sim.TerrainLightGrass)}
	for n := range 30 {
		land.Data[land.Index(50, land.Y+n)], land.Data[land.Index(51, land.Y+n)] = sim.TerrainDirt, sim.TerrainDirt
		land.Data[land.Index(land.X+n, 60)] = sim.TerrainShallowWater
	}
	if _, err := srv.world.Send(sim.SetTerrain(land)); err != nil {
		t.Fatal(err)
	}
	store := &landStore{land: land, world: srv.world}
	srv.SetTerrainWriter(store)
	srv.SetLandGrower(store, store.checkpoint)
	post := func(path, body string, want int) map[string]any {
		t.Helper()
		rec := postReq(t, h, base+path, "tok", body)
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
		rec := req(t, h, base, "tok")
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
	if before.Land != (areaDTO{X: sim.StartMapX, Y: sim.StartMapY, W: sim.StartMapW, H: sim.StartMapH}) || before.Part != before.Land || len(before.Rows) != sim.StartMapH || before.Legend["1"] == "" {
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
		fmt.Sprint(dry["land"]) != "map[h:224 w:260 x:-100 y:-156]" || fmt.Sprint(dry["added"]) != "map[h:20 w:260 x:-100 y:-156]" {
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
	if now.Version != grown["version"] || now.Version == before.Version || now.Land != (areaDTO{X: -100, Y: -156, W: 260, H: 224}) || store.land.Version() != now.Version {
		t.Errorf("after the growth: %+v, and the answer was %v", now.Land, grown)
	}
	if tileOf(now, 50, -156) != "1" || tileOf(now, 49, -156) != "3" || tileOf(now, 51, -133) != "1" {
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
	writes := len(store.writes)
	if out := post("/paint", paint(10, -137, now.Version, true, "666", ".6."), http.StatusOK); out["changed"] != 4.0 || out["version"] != now.Version {
		t.Errorf("the dry run says %v", out)
	}
	if read().Version != now.Version || store.land.Version() != now.Version || len(store.writes) != writes {
		t.Error("a dry run painted")
	}
	painted := post("/paint", paint(10, -137, now.Version, false, "666", ".6."), http.StatusOK)
	now = read()
	if painted["changed"] != 4.0 || now.Version != painted["version"] || tileOf(now, 10, -137) != "6" || tileOf(now, 11, -136) != "6" || tileOf(now, 10, -136) != "2" || store.land.Version() != now.Version {
		t.Errorf("painted: %v", painted)
	}
	// The same again changes nothing, and nothing is stored.
	store.fail = func(what string) string { t.Errorf("%s of land that is there already", what); return "" }
	if out := post("/paint", paint(10, -137, now.Version, false, "666"), http.StatusOK); out["changed"] != 0.0 || out["version"] != now.Version {
		t.Errorf("painted again: %v", out)
	}
	store.fail = nil
	post("/paint", paint(-101, 0, now.Version, false, "6"), http.StatusBadRequest)
	post("/paint", paint(0, 0, now.Version, false, "x"), http.StatusBadRequest)
	post("/paint", fmt.Sprintf(`{"rows":["6"],"base":%q}`, now.Version), http.StatusBadRequest)

	undo := func(base string, more string) string { return fmt.Sprintf(`{"base":%q%s}`, base, more) }
	if out := post("/undo-grow", undo(now.Version, `,"dry_run":true`), http.StatusOK); out["painted"] != 1.0 || fmt.Sprint(out["land"]) != "map[h:204 w:260 x:-100 y:-136]" {
		t.Errorf("the dry run says %v", out)
	}
	if len(store.checkpoints) != 0 || read().Version != now.Version {
		t.Error("a dry run took the growth back")
	}
	post("/undo-grow", undo(before.Version, ""), http.StatusConflict)
	out := post("/undo-grow", undo(now.Version, ""), http.StatusOK)
	now = read()
	if now.Land != before.Land || now.Version != out["version"] || tileOf(now, 11, -136) != "6" || store.land.Version() != now.Version || len(store.growths) != 0 {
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
	if now := read(); now.Land != (areaDTO{X: -107, Y: -136, W: 267, H: 211}) || tileOf(now, -107, 60) != "5" {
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
	stand(sim.TilePos{X: 9, Y: -139})
	for _, dry := range []bool{true, false} {
		out := post("/undo-grow", fmt.Sprintf(`{"base":%q,"dry_run":%v}`, grown, dry), http.StatusConflict)
		if text := fmt.Sprint(out["error"]); !strings.Contains(text, "(9, -139)") {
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
			srv, store, post, read := landServer(t)
			seedAdmin(t, srv.world, "the-admin", "op")
			small := store.land
			large, _, err := small.Grow(sim.SideNorth, 5, nil)
			if err != nil {
				t.Fatal(err)
			}
			growBody := func(base string) string { return fmt.Sprintf(`{"side":"north","count":5,"base":%q}`, base) }
			paintBody := func(base string) string { return fmt.Sprintf(`{"x":0,"y":0,"rows":["9"],"base":%q}`, base) }
			undoBody := func(base string) string { return fmt.Sprintf(`{"base":%q}`, base) }

			var body func(string) string
			lands, growths := map[string]*sim.Terrain{}, map[string]int{}
			switch c.change {
			case "grow":
				body = growBody
				lands["before"], lands["after"], growths["after"] = small, large, 1
			case "paint":
				body = paintBody
				painted, _, err := small.Paint(0, 0, []string{"9"})
				if err != nil {
					t.Fatal(err)
				}
				lands["before"], lands["after"] = small, painted
			case "undo-grow":
				body = undoBody
				post("/grow", growBody(small.Version()), http.StatusOK)
				lands["before"], lands["after"], growths["before"] = large, small, 1
			}
			store.fail = func(what string) string {
				if what == c.at {
					return c.how
				}
				return ""
			}
			post("/"+c.change, body(lands["before"].Version()), c.status)
			now := read()
			if now.Version != lands[c.village].Version() || now.Land != areaToWire(lands[c.village].Area) {
				t.Errorf("the village has the land %+v, want the one from %s", now.Land, c.village)
			}
			if store.land.Version() != lands[c.database].Version() || len(store.growths) != growths[c.database] {
				t.Errorf("the database has the land %+v and %d growths, want those from %s", store.land.Area, len(store.growths), c.database)
			}

			store.fail, store.unreadable, store.writes = nil, false, nil
			if !c.shut {
				post("/paint", paintBody(now.Version), http.StatusOK)
				post("/grow", growBody(read().Version), http.StatusOK)
				post("/undo-grow", undoBody(read().Version), http.StatusOK)
				if store.land.Version() != read().Version {
					t.Error("the village and the database have different land")
				}
				return
			}
			allShut(t, srv, store, now)
		})
	}
}

// allShut tries every way to change the land, each as it would be right for now.
func allShut(t *testing.T, srv *Server, store *landStore, now umbilicalLandDTO) {
	t.Helper()
	store.writes = nil
	whole := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{sim.TerrainDirt}, now.Land.W*now.Land.H))
	for _, c := range [][3]string{
		{http.MethodPost, landRoute + "/paint", fmt.Sprintf(`{"x":0,"y":0,"rows":["9"],"base":%q}`, now.Version)},
		{http.MethodPost, landRoute + "/grow", fmt.Sprintf(`{"side":"north","count":5,"base":%q}`, now.Version)},
		{http.MethodPost, landRoute + "/undo-grow", fmt.Sprintf(`{"base":%q}`, now.Version)},
		{http.MethodPut, "/api/village/terrain", fmt.Sprintf(`{"width":%d,"height":%d,"data":%q,"base":%q}`, now.Land.W, now.Land.H, whole, now.Version)},
	} {
		if rec := doReq(t, srv, c[0], c[1], c[2]); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s = %d %.200s, want 503", c[1], rec.Code, rec.Body)
		}
	}
	if len(store.writes) != 0 {
		t.Errorf("after it was shut the database got %v", store.writes)
	}
}

// The land is stored, and the village does not answer any more. The database is ahead then.
func TestUmbilicalTerrain_VillageBehind(t *testing.T) {
	for _, change := range []string{`/grow {"side":"west","count":3,"base":%q}`, `/paint {"x":0,"y":0,"rows":["9"],"base":%q}`} {
		path, body, _ := strings.Cut(change, " ")
		t.Run(path, func(t *testing.T) {
			srv, store, post, read := landServer(t)
			seedAdmin(t, srv.world, "the-admin", "op")
			before := read()
			srv.terrainSaveTimeout = 50 * time.Millisecond
			base := store.land.Version()
			hold, held := make(chan struct{}), make(chan struct{})
			defer close(hold)
			store.written = func(string) {
				go func() {
					_, _ = srv.world.Send(sim.Command{Fn: func(*sim.World) (any, error) { close(held); <-hold; return nil, nil }})
				}()
				<-held
			}
			post(path, fmt.Sprintf(body, base), http.StatusInternalServerError)
			if store.land.Version() == base {
				t.Error("it is not stored")
			}
			store.written = nil
			allShut(t, srv, store, before)
		})
	}
}

// toldWhenRead is a request body that says when all of it was read. A handler reads it
// right before it waits for its turn.
type toldWhenRead struct {
	*strings.Reader
	told func()
}

func (b toldWhenRead) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err == io.EOF {
		b.told()
	}
	return n, err
}

// A growth, a painting over the umbilical, an undo and a save in the editor at one time, all
// made for the same land: one is taken, and the others are refused without a write. The one
// that is taken stands still before its write, or after it and before the village has the
// land, while the others have read their requests and get as far as they can.
func TestUmbilicalTerrain_AtOnce(t *testing.T) {
	for _, first := range []string{"grow", "paint", "undo-grow", "save"} {
		for _, stands := range []string{"before the write", "after the write"} {
			t.Run(first+" "+stands, func(t *testing.T) {
				srv, store, post, read := landServer(t)
				seedAdmin(t, srv.world, "the-admin", "op")
				post("/grow", fmt.Sprintf(`{"side":"west","count":9,"base":%q}`, read().Version), http.StatusOK)
				store.writes = nil
				now := read()
				h := srv.Handler()
				whole := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{sim.TerrainRoughGrass}, now.Land.W*now.Land.H))
				requests := map[string][3]string{
					"grow":      {http.MethodPost, landRoute + "/grow", fmt.Sprintf(`{"side":"south","count":9,"base":%q}`, now.Version)},
					"paint":     {http.MethodPost, landRoute + "/paint", fmt.Sprintf(`{"x":0,"y":0,"rows":["9"],"base":%q}`, now.Version)},
					"undo-grow": {http.MethodPost, landRoute + "/undo-grow", fmt.Sprintf(`{"base":%q}`, now.Version)},
					"save": {http.MethodPut, "/api/village/terrain",
						fmt.Sprintf(`{"width":%d,"height":%d,"data":%q,"base":%q}`, now.Land.W, now.Land.H, whole, now.Version)},
				}
				standing, goOn := make(chan struct{}), make(chan struct{})
				var once sync.Once
				stand := func() { once.Do(func() { close(standing); <-goOn }) }
				if stands == "before the write" {
					store.fail = func(string) string { stand(); return "" }
				} else {
					store.written = func(string) { stand() }
				}

				codes := map[string]int{}
				var mu sync.Mutex
				var all, haveRead sync.WaitGroup
				run := func(what string, told func()) {
					all.Go(func() {
						r := httptest.NewRequest(requests[what][0], requests[what][1], toldWhenRead{strings.NewReader(requests[what][2]), sync.OnceFunc(told)})
						r.Header.Set("Authorization", "Bearer tok")
						rec := httptest.NewRecorder()
						h.ServeHTTP(rec, r)
						mu.Lock()
						defer mu.Unlock()
						codes[what] = rec.Code
					})
				}
				run(first, func() {})
				arrives := func(what string, ch <-chan struct{}) {
					select {
					case <-ch:
					case <-time.After(20 * time.Second):
						t.Errorf("%s: nobody gets there", what)
					}
				}
				arrives("the write", standing)
				for what := range requests {
					if what != first {
						haveRead.Add(1)
						run(what, haveRead.Done)
					}
				}
				theyHave := make(chan struct{})
				go func() { haveRead.Wait(); close(theyHave) }()
				arrives("the end of the other requests", theyHave)
				time.Sleep(20 * time.Millisecond) // from the end of the body to the wait for their turn
				mu.Lock()
				if len(codes) != 0 {
					t.Errorf("answered while another change was under way: %v", codes)
				}
				mu.Unlock()
				close(goOn)
				all.Wait()
				for what, code := range codes {
					if want := map[bool]int{true: http.StatusOK, false: http.StatusConflict}[what == first]; code != want {
						t.Errorf("%s: status %d, want %d", what, code, want)
					}
				}
				want := map[string]string{"grow": "[grow]", "paint": "[save]", "save": "[save]", "undo-grow": "[checkpoint take back]"}[first]
				if got := fmt.Sprint(store.writes); got != want {
					t.Errorf("the database got %s, want %s", got, want)
				}
				if after := read(); after.Version != store.land.Version() || after.Version == now.Version {
					t.Error("the village and the database have different land, or the old one")
				}
			})
		}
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

	srv, _, post, read := landServer(t)
	h = srv.Handler()
	var part umbilicalLandDTO
	rec := req(t, h, landRoute+"?x=49&y=-141&w=4&h=7", "tok")
	if err := json.Unmarshal(rec.Body.Bytes(), &part); err != nil || part.Part != (areaDTO{X: 49, Y: -136, W: 4, H: 2}) || strings.Join(part.Rows, " ") != "2112 2112" {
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
	good := fmt.Sprintf(`{"x":0,"y":0,"rows":["3"],"base":%q}`, read().Version)
	post("/paint", good[:1]+strings.Repeat(" ", maxWrittenLandBytes)+good[1:], http.StatusBadRequest)
	post("/paint", good[:1]+strings.Repeat(" ", maxWrittenLandBytes-len(good))+good[1:], http.StatusOK)
}
