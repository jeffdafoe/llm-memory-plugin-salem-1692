package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"net/http"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

const (
	adminMap     = "/api/village/map"
	umbilicalMap = "/api/village/umbilical/map"
)

// mapServer has the seeded village with one admin in it, and one login that is both that
// admin and an operator. So the two ways to the map can be compared.
func mapServer(t *testing.T) (*Server, *sim.World, http.Handler) {
	t.Helper()
	w := seededWorld(t)
	seedAdmin(t, w, "the-admin", "op") // permAuth's login is "op"
	srv := NewServer(w, permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(8))
	return srv, w, srv.Handler()
}

func readMap(t *testing.T, h http.Handler, path string) VillageMapDTO {
	t.Helper()
	rec := req(t, h, path, "tok")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
	}
	var dto VillageMapDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	return dto
}

func readMapPicture(t *testing.T, h http.Handler, path string) []byte {
	t.Helper()
	rec := req(t, h, path, "tok")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("GET %s = %d %q", path, rec.Code, rec.Header().Get("Content-Type"))
	}
	return rec.Body.Bytes()
}

// The admins and the umbilical get the same list and the same picture, and the list says
// how large the picture is. Nobody walks in the seeded world: its tickers do not run.
func TestVillageMap(t *testing.T) {
	_, _, h := mapServer(t)
	for _, query := range []string{"", "?scale=2", "?x=95&y=130&w=20&h=12&scale=9&numbers=1", "?people=1&numbers=true&scale=6"} {
		list, file := readMap(t, h, adminMap+query), readMapPicture(t, h, adminMap+".png"+query)
		img, err := png.Decode(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		if size := img.Bounds(); size.Dx() != list.Picture.Width || size.Dy() != list.Picture.Height {
			t.Errorf("%q: the picture is %v, and the list says %+v", query, size, list.Picture)
		}
		if !bytes.Equal(file, readMapPicture(t, h, umbilicalMap+".png"+query)) {
			t.Errorf("%q: the umbilical has another picture", query)
		}
		if other := readMap(t, h, umbilicalMap+query); other.Version != list.Version || other.Picture != list.Picture || len(other.Names) != len(list.Names) {
			t.Errorf("%q: the umbilical has another list: %+v", query, other)
		}
	}

	whole := readMap(t, h, adminMap)
	if whole.ContractVersion != ContractVersion || whole.MapW != sim.MapW || whole.MapH != sim.MapH || whole.PadX != sim.PadX || whole.PadY != sim.PadY || whole.TileSize != 32 {
		t.Errorf("header: %+v", whole)
	}
	if want := (villagemap.Rect{W: sim.MapW, H: sim.MapH}); whole.Picture.Part != want || whole.Picture.Scale != villagemap.DefaultScale {
		t.Errorf("without choices: %+v", whole.Picture)
	}
	// The seeded Tavern stands at (5.5, 6.5) world pixels, which is world tile (0,0).
	x, y := sim.PadX, sim.PadY
	if len(whole.Names) != 1 || whole.Names[0].ID != "obj1" || whole.Names[0].Name != "Tavern" || whole.Names[0].Kind != villagemap.KindBuilding ||
		whole.Names[0].Area != (villagemap.Rect{X: x - 1, Y: y, W: 3, H: 3}) || whole.Names[0].Door == nil || *whole.Names[0].Door != (villagemap.Tile{X: x + 1, Y: y + 2}) {
		t.Errorf("names: %+v", whole.Names)
	}
	if got := req(t, h, adminMap+".png", "tok").Header().Get("X-Map-Version"); got != whole.Version || got == "" {
		t.Errorf("version of the picture %q, of the list %q", got, whole.Version)
	}
}

// The same rights as the routes beside them: an admin of the village here, an operator there.
func TestVillageMapRights(t *testing.T) {
	const admin, player, operator, nobody = "an admin of the village", "a player", "an operator who is not in the village", "nobody"
	handler := func(who string) http.Handler {
		w := seededWorld(t)
		perms := map[string][]string(nil)
		switch who {
		case admin:
			seedAdmin(t, w, "the-admin", "op")
		case operator:
			perms = operatorPerms
		}
		srv := NewServer(w, permAuth{perms})
		srv.SetTelemetry(telemetry.New(8))
		return srv.Handler()
	}
	for who, want := range map[string]struct{ admin, umbilical int }{
		admin:    {http.StatusOK, http.StatusForbidden},
		operator: {http.StatusForbidden, http.StatusOK},
		player:   {http.StatusForbidden, http.StatusForbidden},
		nobody:   {http.StatusUnauthorized, http.StatusUnauthorized},
	} {
		token := "tok"
		if who == nobody {
			token = ""
		}
		h := handler(who)
		for _, end := range []string{"", ".png"} {
			if got := req(t, h, adminMap+end, token).Code; got != want.admin {
				t.Errorf("%s: GET %s = %d, want %d", who, adminMap+end, got, want.admin)
			}
			if got := req(t, h, umbilicalMap+end, token).Code; got != want.umbilical {
				t.Errorf("%s: GET %s = %d, want %d", who, umbilicalMap+end, got, want.umbilical)
			}
		}
	}
}

func TestVillageMapBadChoices(t *testing.T) {
	_, _, h := mapServer(t)
	for _, query := range []string{
		"?scale=0", "?scale=-3", "?scale=big", "?scale=9999", "?scale=",
		"?x=1&y=1&w=5", "?h=3", "?x=1&y=1&w=0&h=0", "?x=0&y=0&w=0&h=0", "?x=1&y=1&w=5&h=-5", "?x=a&y=1&w=5&h=5",
		"?x=9000&y=1&w=5&h=5", "?x=9223372036854775807&y=1&w=5&h=5", "?x=99999999999999999999&y=1&w=5&h=5",
		"?numbers=maybe", "?people=all",
	} {
		for _, path := range []string{umbilicalMap, umbilicalMap + ".png"} {
			if rec := req(t, h, path+query, "tok"); rec.Code != http.StatusBadRequest {
				t.Errorf("GET %s%s = %d %s, want 400", path, query, rec.Code, rec.Body)
			}
		}
	}
}

// Nobody is on the map unless somebody asks, and people do not change its version.
func TestVillageMapPeople(t *testing.T) {
	_, w, h := mapServer(t)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["duck"] = &sim.Actor{ID: "duck", DisplayName: "Duck", Kind: sim.KindDecorative, Pos: sim.TilePos{X: 9, Y: 9}}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	without, with := readMap(t, h, adminMap), readMap(t, h, adminMap+"?people=1")
	if len(without.People) != 0 || without.Version != with.Version {
		t.Errorf("without people: %+v", without)
	}
	plain := readMapPicture(t, h, adminMap+".png")
	if bytes.Equal(plain, readMapPicture(t, h, adminMap+".png?people=1")) {
		t.Error("no dots on the picture with people")
	}
	if !bytes.Equal(plain, readMapPicture(t, h, adminMap+".png?people=0")) {
		t.Error("people=0 has another picture than none")
	}
	want := []VillageMapPersonDTO{
		{ID: "bram", Name: "Bram", Player: true, X: 1, Y: 1},
		{ID: "hannah", Name: "Hannah", X: 3, Y: 4},
		{ID: "the-admin", Name: "the-admin", Player: true},
	}
	if len(with.People) != len(want) {
		t.Fatalf("people: %+v", with.People)
	}
	for i := range want {
		if with.People[i] != want[i] {
			t.Errorf("person %d: %+v, want %+v", i, with.People[i], want[i])
		}
	}
}

// What an admin builds and paints is on the next picture.
func TestVillageMapShowsChanges(t *testing.T) {
	_, w, h := mapServer(t)
	versions := map[string]bool{}
	var last []byte
	look := func(what string, names int) {
		t.Helper()
		list, file := readMap(t, h, adminMap), readMapPicture(t, h, adminMap+".png")
		if versions[list.Version] || bytes.Equal(file, last) {
			t.Errorf("%s is not on the map", what)
		}
		if len(list.Names) != names {
			t.Errorf("after %s the list has %+v", what, list.Names)
		}
		versions[list.Version], last = true, file
		if again := readMap(t, h, adminMap); again.Version != list.Version {
			t.Errorf("after %s the version changes by itself", what)
		}
	}
	send := func(c sim.Command) {
		t.Helper()
		if _, err := w.Send(c); err != nil {
			t.Fatal(err)
		}
	}
	look("the village", 1)

	send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", AssetID: "asset-x", DisplayName: "Inn", Pos: sim.WorldPos{X: 640, Y: 320}}
		return nil, nil
	}})
	look("a new building", 2)

	send(sim.SetTerrain(&sim.Terrain{Data: land(sim.TerrainCobblestone)}))
	look("painted land", 2)

	send(sim.SetAssetFootprint("asset-x", 2, 2, 2, 2))
	look("a larger footprint", 2)

	send(sim.Command{Fn: func(world *sim.World) (any, error) {
		delete(world.VillageObjects, "obj1")
		return nil, nil
	}})
	look("a building that is gone", 1)
}

// The map asks nothing of the world: it is there while the world is busy with something.
func TestVillageMapDoesNotNeedTheWorld(t *testing.T) {
	_, w, h := mapServer(t)
	busy, free, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_, _ = w.Send(sim.Command{Fn: func(*sim.World) (any, error) {
			close(busy)
			<-free // the world does nothing else until the test says so
			return nil, nil
		}})
	}()
	<-busy
	defer func() { close(free); <-done }()
	// A request that waits for the world gives up at this time and has no map. One that
	// does not wait never comes near it.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	patient := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { h.ServeHTTP(rw, r.WithContext(ctx)) })
	for _, path := range []string{adminMap, umbilicalMap} {
		readMap(t, patient, path+"?people=1")
		if file := readMapPicture(t, patient, path+".png?people=1"); len(file) == 0 {
			t.Errorf("%s: no picture", path)
		}
	}
}

// The umbilical puts its alarms into the answers. A picture must stay as it is.
func TestVillageMapPictureWithAlarm(t *testing.T) {
	srv, _, h := mapServer(t)
	quiet := readMapPicture(t, h, umbilicalMap+".png")
	srv.checkpointHealth = &sim.CheckpointHealth{}
	for range checkpointFailureStreakThreshold {
		srv.checkpointHealth.RecordFailure(time.Now(), errAlarmTest)
	}
	rec := req(t, h, umbilicalMap+".png", "tok")
	if rec.Header().Get(alarmHeader) == "" {
		t.Error("no alarm on the answer")
	}
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), quiet) {
		t.Errorf("the picture changed: %d %q, %d bytes, want %d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len(), len(quiet))
	}
}

// A village without land answers, and says why there is no map.
func TestVillageMapWithoutLand(t *testing.T) {
	_, w, h := mapServer(t)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Terrain = nil
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{adminMap, adminMap + ".png"} {
		if rec := req(t, h, path, "tok"); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET %s = %d %s, want 503", path, rec.Code, rec.Body)
		}
	}
}
