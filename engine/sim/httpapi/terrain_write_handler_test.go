package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

type stubTerrainWriter struct {
	mu      sync.Mutex
	failErr error
	saved   [][]byte
	by      string
}

func (s *stubTerrainWriter) Save(_ context.Context, t *sim.Terrain, username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failErr != nil {
		return s.failErr
	}
	s.saved = append(s.saved, t.Data)
	s.by = username
	return nil
}

// land is a whole map of one kind of tile.
func land(tile byte) []byte { return bytes.Repeat([]byte{tile}, sim.StartMapW*sim.StartMapH) }

func terrainBody(data []byte, base string) string {
	return fmt.Sprintf(`{"width":%d,"height":%d,"data":%q,"base":%q}`,
		sim.StartMapW, sim.StartMapH, base64.StdEncoding.EncodeToString(data), base)
}

func loadTerrain(t *testing.T, srv *Server) TerrainDTO {
	t.Helper()
	var dto TerrainDTO
	if err := json.Unmarshal(get(t, srv, "/api/village/terrain").Body.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	return dto
}

func terrainServer(t *testing.T) (*Server, *sim.World, *stubTerrainWriter) {
	t.Helper()
	w := seededWorld(t)
	seedAdmin(t, w, "admin-tester", "tester")
	srv, writer := NewServer(w, okAuth{}), &stubTerrainWriter{}
	srv.SetTerrainWriter(writer)
	return srv, w, writer
}

func TestHandleTerrainSave(t *testing.T) {
	srv, w, writer := terrainServer(t)
	base := loadTerrain(t, srv).Version
	painted := land(sim.TerrainDarkGrass)

	rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", terrainBody(painted, base))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if len(writer.saved) != 1 || !bytes.Equal(writer.saved[0], painted) || writer.by != "tester" {
		t.Errorf("stored %d times by %q", len(writer.saved), writer.by)
	}
	after := loadTerrain(t, srv)
	var answer terrainSaveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if answer.Version == base || answer.Version != after.Version {
		t.Errorf("version: %q before, %q in the answer, %q after", base, answer.Version, after.Version)
	}
	if after.Data != base64.StdEncoding.EncodeToString(painted) {
		t.Error("the running village does not have the painted land")
	}
	live, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) { return world.Terrain.Data[0], nil }})
	if err != nil || live != sim.TerrainDarkGrass {
		t.Errorf("the world's own land has tile %v (%v)", live, err)
	}

	// Painting goes on from the version in the answer.
	if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", terrainBody(land(sim.TerrainDirt), answer.Version)); rec.Code != http.StatusOK {
		t.Errorf("the next save: status = %d; body=%s", rec.Code, rec.Body.String())
	}
}

// A save on an older version of the land is refused, and so is one that names none, as
// every client before this sent it: it may be months old.
func TestHandleTerrainSave_Refused(t *testing.T) {
	srv, _, writer := terrainServer(t)
	before := loadTerrain(t, srv)
	good := base64.StdEncoding.EncodeToString(land(sim.TerrainDirt))
	bad := land(sim.TerrainDirt)
	bad[7] = 0
	for _, c := range []struct {
		what, body string
		want       int
	}{
		{"another version", terrainBody(land(sim.TerrainDirt), "older"), http.StatusConflict},
		{"an empty version", terrainBody(land(sim.TerrainDirt), ""), http.StatusConflict},
		{"no version", fmt.Sprintf(`{"width":%d,"height":%d,"data":%q}`, sim.StartMapW, sim.StartMapH, good), http.StatusBadRequest},
		{"another size", fmt.Sprintf(`{"width":%d,"height":%d,"data":%q,"base":%q}`, sim.StartMapH, sim.StartMapW, good, before.Version), http.StatusBadRequest},
		{"too few tiles", terrainBody(land(sim.TerrainDirt)[1:], before.Version), http.StatusBadRequest},
		{"an unknown tile", terrainBody(bad, before.Version), http.StatusBadRequest},
		{"no base64", fmt.Sprintf(`{"width":%d,"height":%d,"data":"!","base":%q}`, sim.StartMapW, sim.StartMapH, before.Version), http.StatusBadRequest},
	} {
		if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", c.body); rec.Code != c.want {
			t.Errorf("%s: status = %d, want %d; body=%s", c.what, rec.Code, c.want, rec.Body.String())
		}
	}
	if len(writer.saved) != 0 || loadTerrain(t, srv) != before {
		t.Error("a refused save changed the land")
	}
	var conflict terrainConflict
	rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", terrainBody(land(sim.TerrainDirt), "older"))
	if err := json.Unmarshal(rec.Body.Bytes(), &conflict); err != nil || conflict.Version != before.Version || conflict.Error == "" {
		t.Errorf("conflict = %+v (%v), want the version that is there", conflict, err)
	}
}

// The answer to a save was lost, and the client sends the same land again with the
// version from before it.
func TestHandleTerrainSave_Again(t *testing.T) {
	srv, _, writer := terrainServer(t)
	body := terrainBody(land(sim.TerrainDirt), loadTerrain(t, srv).Version)
	for range 2 {
		if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", body); rec.Code != http.StatusOK {
			t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
		}
	}
	if len(writer.saved) != 1 {
		t.Errorf("stored %d times, want once", len(writer.saved))
	}
}

func TestHandleTerrainSave_NotForPlayers(t *testing.T) {
	srv, writer := NewServer(seededWorld(t), okAuth{}), &stubTerrainWriter{}
	srv.SetTerrainWriter(writer)
	before := loadTerrain(t, srv)
	if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", terrainBody(land(sim.TerrainDirt), before.Version)); rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
	if len(writer.saved) != 0 || loadTerrain(t, srv) != before {
		t.Error("a player changed the land")
	}
}

func TestHandleTerrainSave_WriterUnwired(t *testing.T) {
	srv, _, _ := terrainServer(t)
	srv.SetTerrainWriter(nil)
	if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", terrainBody(land(sim.TerrainDirt), "")); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rec.Code)
	}
}

// What the database did not take does not show in the village either.
func TestHandleTerrainSave_DurableFailure(t *testing.T) {
	srv, _, writer := terrainServer(t)
	writer.failErr = errors.New("no database")
	before := loadTerrain(t, srv)
	if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", terrainBody(land(sim.TerrainDirt), before.Version)); rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if loadTerrain(t, srv) != before {
		t.Error("the land changed")
	}
}

// A stored save that the village did not take: the next one would pass the check against
// the old land and undo it.
func TestHandleTerrainSave_VillageBehind(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	repo, _ := mem.NewRepository()
	w, err := sim.LoadWorld(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	go func() { w.Run(ctx); close(stopped) }()
	seedAdmin(t, w, "admin-tester", "tester")
	srv := NewServer(w, okAuth{})
	writer := &stubTerrainWriter{}
	// The village stops between the two steps of the save.
	srv.SetTerrainWriter(terrainWriterFunc(func(c context.Context, land *sim.Terrain, by string) error {
		stop()
		<-stopped
		return writer.Save(c, land, by)
	}))
	srv.terrainSaveTimeout = 50 * time.Millisecond
	body := terrainBody(land(sim.TerrainDirt), loadTerrain(t, srv).Version)
	if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", body); rec.Code != http.StatusInternalServerError {
		t.Errorf("first save: status = %d, want 500; body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, srv, http.MethodPut, "/api/village/terrain", body); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("second save: status = %d, want 503; body=%s", rec.Code, rec.Body.String())
	}
	if len(writer.saved) != 1 {
		t.Errorf("stored %d times, want once", len(writer.saved))
	}
}

type terrainWriterFunc func(context.Context, *sim.Terrain, string) error

func (f terrainWriterFunc) Save(ctx context.Context, t *sim.Terrain, by string) error {
	return f(ctx, t, by)
}

// Of many saves on one version, one is taken, and the database has what the village
// has. Readers do not get in the way.
func TestHandleTerrainSave_AtOnce(t *testing.T) {
	srv, _, writer := terrainServer(t)
	base := loadTerrain(t, srv).Version
	var wg sync.WaitGroup
	codes := make([]int, 6)
	for i := range codes {
		wg.Go(func() {
			codes[i] = doReq(t, srv, http.MethodPut, "/api/village/terrain", terrainBody(land(byte(i+1)), base)).Code
		})
		wg.Go(func() { get(t, srv, "/api/village/terrain") })
	}
	wg.Wait()
	taken := 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			taken++
		case http.StatusConflict:
		default:
			t.Errorf("status = %d", code)
		}
	}
	if taken != 1 || len(writer.saved) != 1 {
		t.Fatalf("%d saves taken, %d stored, want 1", taken, len(writer.saved))
	}
	if loadTerrain(t, srv).Data != base64.StdEncoding.EncodeToString(writer.saved[0]) {
		t.Error("the village and the database have different land")
	}
}

func TestTranslateEvent_TerrainChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.TerrainChanged{Version: "v"})
	if !ok || frame.Type != "terrain_updated" {
		t.Fatalf("frame = %+v, %v", frame, ok)
	}
	raw, err := json.Marshal(frame.Data)
	if err != nil || string(raw) != `{"version":"v"}` {
		t.Errorf("data = %s (%v)", raw, err)
	}
}
