package coordinator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"log"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// maps.go — what each village looks like from above (LLM-1612). The village draws the map,
// and the coordinator keeps the last one in its database, so that one can see it also while
// the village is away. It is only for somebody who looks: a village can lie about its map.
//
// The village is asked when it connects, and again when somebody opens a map that is old
// (openMap). Server.keepMaps does the asking and the storing on goroutines of its own, so
// neither a message nor the hub's lock waits for the database.
//
// The picture comes from a server that is not ours, and a browser will show it. So the
// limits are checked before it is decoded, and what is kept is a new file that is written
// here (redraw). Whatever is wrong with a map, the one from before stays.

const mapSchema = `
CREATE TABLE IF NOT EXISTS village_map ( -- the last map of a village
	village  bigint PRIMARY KEY REFERENCES village (id),
	version  text NOT NULL,        -- the village's word for it
	x        integer NOT NULL,     -- the land, in tiles
	y        integer NOT NULL,
	w        integer NOT NULL,
	h        integer NOT NULL,
	scale    integer NOT NULL,     -- pixels for the side of a tile
	names    json NOT NULL,        -- []wire.MapName
	png      bytea NOT NULL,       -- written by redraw
	drawn_at timestamptz NOT NULL, -- when this version came
	as_of    timestamptz NOT NULL  -- when the village last said that it looks like this
);`

const (
	// mapsAtOnce is how many villages are asked at the same time. Only one answer of them
	// all is read at a time (readMap).
	mapsAtOnce = 4
	// maxKeptMap is the most bytes of a file that is written here. The same picture can need
	// more than in the village's file, which may be packed in a better way.
	maxKeptMap = 1 << 20
	// far is larger than any number of a tile.
	far = 1 << 20
)

// mapping is what the hub has for the maps of all villages.
type mapping struct {
	// mapWake has room for one value: "there may be a village to ask".
	mapWake chan struct{}
	// decoding is held while an answer is read, and its picture decoded and written again.
	decoding *sync.Mutex
}

func newMapping() mapping {
	return mapping{mapWake: make(chan struct{}, 1), decoding: &sync.Mutex{}}
}

// mapped is what the hub has of the map of one village. The map itself is in the database.
type mapped struct {
	// mapWanted: it must be asked, because it has connected or the last time failed.
	// mapOpened: somebody waits for it.
	mapWanted, mapOpened bool
	mapAsking            bool // right now
	// mapDone is closed at the end of the asking that goes on now, or else of the next one. It
	// is nil when nobody has needed it.
	mapDone  chan struct{}
	mapTried time.Time // the end of the last one
	// mapProblem is why that one brought nothing, or "".
	mapProblem string
}

func (h *hub) wakeMaps() {
	select {
	case h.mapWake <- struct{}{}:
	default: // it is awake already
	}
}

// wantMap is for a village that has just connected.
func (h *hub) wantMap(v *village) {
	v.mapWanted = true
	v.mapProblem = "" // of the connection before
	h.wakeMaps()
}

// openMap has a village asked for somebody who looks at its map. Who comes while it is asked
// waits for the same answer. It returns nil when it is not asked now: it is not connected, has
// just been asked, or does not know the question.
func (h *hub) openMap(v *village) (done chan struct{}, l *link) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if v.link == nil || v.mapProblem == wire.UnknownQuestion || !v.mapAsking && h.diary.now().Sub(v.mapTried) < h.limits.mapPause {
		return nil, nil
	}
	if v.mapDone == nil {
		v.mapDone = make(chan struct{})
	}
	if !v.mapAsking {
		v.mapOpened = true
		h.wakeMaps()
	}
	return v.mapDone, v.link
}

// nextMap finds a village that must be asked now, or says how long there is none.
func (h *hub) nextMap(now time.Time) (*village, time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	wait := time.Hour
	for _, v := range h.villages {
		if v.link == nil || v.mapAsking || !v.mapWanted && !v.mapOpened {
			continue
		}
		pause := h.limits.mapPause
		if v.mapProblem != "" && !v.mapOpened {
			pause = h.limits.mapRetry
		}
		if early := pause - now.Sub(v.mapTried); early > 0 {
			wait = min(wait, early)
			continue
		}
		v.mapAsking, v.mapWanted, v.mapOpened = true, false, false
		return v, 0
	}
	return nil, wait
}

// keepMaps asks the villages for their maps until ctx ends.
func (s *Server) keepMaps(ctx context.Context) {
	h := s.hub
	var asking sync.WaitGroup
	defer asking.Wait()
	places := make(chan struct{}, mapsAtOnce)
	for {
		select {
		case places <- struct{}{}:
		case <-ctx.Done():
			return
		}
		v, wait := h.nextMap(h.diary.now())
		if v != nil {
			asking.Go(func() {
				s.fetchMap(ctx, v)
				<-places
			})
			continue
		}
		<-places
		select {
		case <-ctx.Done():
			return
		case <-h.mapWake:
		case <-time.After(wait):
		}
	}
}

// fetchMap asks one village and stores what it says.
func (s *Server) fetchMap(ctx context.Context, v *village) {
	h := s.hub
	h.mu.Lock()
	l, name, row := v.link, v.Name, v.Row // install writes them again at each refresh
	h.mu.Unlock()
	problem := s.askForMap(ctx, v, row, name)
	h.mu.Lock()
	defer h.mu.Unlock()
	v.mapAsking, v.mapTried = false, h.diary.now()
	// If it has another connection now, that one has asked for the map too, and what went
	// wrong with the old one says nothing.
	if v.link == l {
		v.mapProblem = problem
		if problem != "" && problem != wire.UnknownQuestion { // an older engine never knows it
			v.mapWanted = true
		}
	}
	if v.mapDone != nil {
		close(v.mapDone)
		v.mapDone = nil
	}
	h.wakeMaps()
}

// notKept is why there is no new map when the fault is ours.
const notKept = "not_stored"

// askForMap returns why there is no answer that could be stored, or "". It does not hold the
// hub's lock, so row and name come from the caller, who has read them under it.
func (s *Server) askForMap(ctx context.Context, v *village, row int64, name string) string {
	h := s.hub
	store := func(what string, f func(context.Context) error) bool {
		short, cancel := context.WithTimeout(ctx, h.limits.mapStore)
		defer cancel()
		err := f(short)
		if err != nil && ctx.Err() == nil {
			log.Printf("coordinator: %s the map of %s: %v", what, name, err)
		}
		return err == nil
	}
	var have string
	if !store("look for", func(ctx context.Context) (err error) {
		have, err = s.store.mapVersion(ctx, row)
		return err
	}) {
		return notKept
	}
	// These are under the hub's lock: keep can run after ask has returned, when ctx ended.
	var said *keptMap
	var key []byte
	problem := noAnswer
	h.ask(ctx, v, &question{
		name: wire.AskMap, most: wire.MaxFrame, have: have,
		read: func(answer json.RawMessage) (any, bool) {
			m, err := h.readMap(answer, have)
			if err != nil {
				log.Printf("coordinator: the map that %s sent is not taken: %v", name, err)
			}
			return m, err == nil
		},
		keep: func(_ *hub, l *link, answer any, why string) {
			problem = why
			if why == "" {
				said, key = answer.(*keptMap), l.keyHash
			}
		},
	})
	h.mu.Lock()
	m, by, why := said, key, problem
	h.mu.Unlock()
	if why != "" {
		return why
	}
	m.AsOf = h.diary.now().UTC()
	if !store("store", func(ctx context.Context) error { return s.store.storeMap(ctx, row, by, m) }) {
		return notKept
	}
	return ""
}

// keptMap is one row of the table. PNG is nil when the village has said that its map is still
// the same.
type keptMap struct {
	Version           string
	X, Y, W, H, Scale int
	Names             []wire.MapName
	PNG               []byte
	DrawnAt, AsOf     time.Time
}

// readMap checks a map that a village sent, as an answer to a question with this have. The
// errors do not repeat a word of it.
func (h *hub) readMap(answer json.RawMessage, have string) (*keptMap, error) {
	// One at a time: a picture takes the memory of its pixels.
	h.decoding.Lock()
	defer h.decoding.Unlock()
	var in struct {
		wire.Map
		Names fewNames `json:"names"` // in the place of Map.Names
	}
	if err := json.Unmarshal(answer, &in); errors.Is(err, errManyNames) {
		return nil, err
	} else if err != nil || !idShape.MatchString(in.Version) {
		return nil, errors.New("it is not the JSON that it should be")
	}
	m := &keptMap{Version: in.Version, X: in.X, Y: in.Y, W: in.W, H: in.H, Scale: in.Scale, Names: in.Names}
	if in.Same {
		if in.Version != have {
			return nil, errors.New("it is said to be the same, and is another one")
		}
		return m, nil
	}
	// All of the size is checked here, before the picture is touched.
	for _, side := range []int{in.W, in.H} {
		if side < 1 || side > wire.MaxMapSide || in.Scale < 1 || in.Scale > wire.MaxMapSide || side*in.Scale > wire.MaxMapSide {
			return nil, fmt.Errorf("%d x %d tiles with a scale of %d are not possible", in.W, in.H, in.Scale)
		}
	}
	if pixels := in.W * in.Scale * in.H * in.Scale; pixels > wire.MaxMapPixels || !near(in.X, in.Y) {
		return nil, fmt.Errorf("a land at (%d, %d) with %d pixels is not possible", in.X, in.Y, pixels)
	}
	if err := checkMapNames(in.Names); err != nil {
		return nil, err
	}
	if m.Names == nil {
		m.Names = []wire.MapName{}
	}
	var err error
	m.PNG, err = redraw(in.PNG, in.W*in.Scale, in.H*in.Scale)
	return m, err
}

// fewNames is a list of names that is read only as far as it may be long. An empty name takes
// three bytes of text and a hundred of memory.
type fewNames []wire.MapName

var errManyNames = errors.New("it has too many names")

func (f *fewNames) UnmarshalJSON(text []byte) error {
	*f = nil
	dec := json.NewDecoder(bytes.NewReader(text))
	begin, err := dec.Token()
	if err != nil || begin == nil { // null
		return err
	}
	if begin != json.Delim('[') {
		return errors.New("the names are no list")
	}
	for dec.More() {
		if len(*f) == wire.MaxMapNames {
			return errManyNames
		}
		var n wire.MapName
		if err := dec.Decode(&n); err != nil {
			return err
		}
		*f = append(*f, n)
	}
	return nil
}

func near(numbers ...int) bool {
	for _, n := range numbers {
		if n < -far || n > far {
			return false
		}
	}
	return true
}

func checkMapNames(names []wire.MapName) error {
	for i, n := range names {
		length := utf8.RuneCountInString(n.Name)
		if length < 1 || length > wire.MaxMapName || !kindShape.MatchString(n.Kind) {
			return fmt.Errorf("name %d has %d characters, or it has no kind", i, length)
		}
		for _, r := range n.Name {
			if wire.NotInMapName(r) {
				return fmt.Errorf("name %d has the character %U", i, r)
			}
		}
		a := n.Area
		if !near(a.X, a.Y, a.W, a.H) || a.W < 1 || a.H < 1 || n.Note != nil && !near(n.Note.X, n.Note.Y) {
			return fmt.Errorf("name %d is at no possible place", i)
		}
		if len(n.LeadsTo) > wire.MaxMapRoads {
			return fmt.Errorf("name %d leads to %d villages", i, len(n.LeadsTo))
		}
		for _, raw := range n.LeadsTo {
			if id, err := villagename.ParseID(raw); err != nil || id != raw {
				return fmt.Errorf("name %d leads to something that is no village id", i)
			}
		}
	}
	return nil
}

// redraw decodes a picture that must have this size, and writes a new file with the same
// pixels. So nothing else that was in the file goes any further.
func redraw(file []byte, width, height int) ([]byte, error) {
	if len(file) > wire.MaxMapFile {
		return nil, fmt.Errorf("the picture has %d bytes", len(file))
	}
	// Only the head of the file. The decoder makes room for what the head says, so a small
	// file could ask for a lot of memory. With a palette a pixel is one byte.
	head, err := png.DecodeConfig(bytes.NewReader(file))
	if err != nil {
		return nil, fmt.Errorf("the picture is no PNG: %q", err)
	}
	if _, ok := head.ColorModel.(color.Palette); !ok || head.Width != width || head.Height != height {
		return nil, fmt.Errorf("the picture is %d x %d, and with a palette: %v; it should be %d x %d with one", head.Width, head.Height, ok, width, height)
	}
	img, err := png.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, fmt.Errorf("the picture is broken: %q", err)
	}
	out := &smallFile{}
	if err := png.Encode(out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// smallFile is a buffer that takes maxKeptMap bytes at most.
type smallFile struct{ bytes.Buffer }

func (f *smallFile) Write(p []byte) (int, error) {
	if f.Len()+len(p) > maxKeptMap {
		return 0, errors.New("the new picture is too large")
	}
	return f.Buffer.Write(p)
}

// mapVersion is the version of the map that the database has, or "".
func (s *Store) mapVersion(ctx context.Context, village int64) (version string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT version FROM village_map WHERE village = $1`, village).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return version, err
}

// storeMap stores a map, or only its time when it is the same one. The key must still be the
// one that the village came with.
//
// FOR SHARE makes it wait for a revocation that is on its way, and then find no key. In the
// other order the revocation waits, and then deletes the map. No stamp is written, for the
// reason that wishes.go gives.
func (s *Store) storeMap(ctx context.Context, village int64, keyHash []byte, m *keptMap) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var row int64
		err := tx.QueryRow(ctx, `SELECT id FROM village WHERE id = $1 AND key_hash = $2 FOR SHARE`, village, keyHash).Scan(&row)
		if errors.Is(err, pgx.ErrNoRows) {
			return errKeyGone
		}
		if err != nil {
			return err
		}
		if m.PNG == nil {
			_, err = tx.Exec(ctx, `UPDATE village_map SET as_of = $2 WHERE village = $1 AND version = $3`, village, m.AsOf, m.Version)
			return err
		}
		names, err := json.Marshal(m.Names)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO village_map (village, version, x, y, w, h, scale, names, png, drawn_at, as_of)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
			ON CONFLICT (village) DO UPDATE SET (version, x, y, w, h, scale, names, png, drawn_at, as_of) =
				(EXCLUDED.version, EXCLUDED.x, EXCLUDED.y, EXCLUDED.w, EXCLUDED.h, EXCLUDED.scale, EXCLUDED.names, EXCLUDED.png, EXCLUDED.drawn_at, EXCLUDED.as_of)`,
			village, m.Version, m.X, m.Y, m.W, m.H, m.Scale, string(names), m.PNG, m.AsOf)
		return err
	})
}

// maps reads all maps without their pictures and names. The key is VillageRow.Row.
func (s *Store) maps(ctx context.Context) (map[int64]*keptMap, error) {
	rows, err := s.pool.Query(ctx, `SELECT village, version, x, y, w, h, scale, drawn_at, as_of FROM village_map`)
	if err != nil {
		return nil, err
	}
	all := map[int64]*keptMap{}
	var village int64
	var m keptMap
	_, err = pgx.ForEachRow(rows, []any{&village, &m.Version, &m.X, &m.Y, &m.W, &m.H, &m.Scale, &m.DrawnAt, &m.AsOf}, func() error {
		row := m
		all[village] = &row
		return nil
	})
	return all, err
}

// mapOf reads the map of one village without the picture. It returns nil when there is none.
func (s *Store) mapOf(ctx context.Context, village int64) (*keptMap, error) {
	m := &keptMap{}
	err := s.pool.QueryRow(ctx, `SELECT version, x, y, w, h, scale, names, drawn_at, as_of FROM village_map WHERE village = $1`, village).
		Scan(&m.Version, &m.X, &m.Y, &m.W, &m.H, &m.Scale, &m.Names, &m.DrawnAt, &m.AsOf)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return m, err
}

// mapPicture reads the picture of one village, or nil when there is none.
func (s *Store) mapPicture(ctx context.Context, village int64) (version string, file []byte, err error) {
	err = s.pool.QueryRow(ctx, `SELECT version, png FROM village_map WHERE village = $1`, village).Scan(&version, &file)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	return version, file, err
}
