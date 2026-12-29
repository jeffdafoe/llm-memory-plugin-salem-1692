package coordinator

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// maps_test.go — the rows of the walk table of LLM-1612. The villages here only pretend to
// draw. The maps of two real engines are in cmd/engine.

// chunk is one piece of a PNG file.
func chunk(kind string, data []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	out = append(append(out, kind...), data...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[4:]))
}

// rawPNG is a file with this head, and rows of pixels as they are in the file: each begins
// with the number of its filter. extra are more chunks.
func rawPNG(width, height int, colors, interlaced byte, rows []byte, extra ...[]byte) []byte {
	head := binary.BigEndian.AppendUint32(nil, uint32(width))
	head = binary.BigEndian.AppendUint32(head, uint32(height))
	out := append([]byte("\x89PNG\r\n\x1a\n"), chunk("IHDR", append(head, 8, colors, 0, 0, interlaced))...)
	palette := make([]byte, 3*256)
	for i := range palette {
		palette[i] = byte(i / 3)
	}
	out = append(out, chunk("PLTE", palette)...)
	for _, more := range extra {
		out = append(out, more...)
	}
	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	_, _ = z.Write(rows)
	_ = z.Close()
	return append(append(out, chunk("IDAT", packed.Bytes())...), chunk("IEND", nil)...)
}

const withPalette, withoutPalette = 3, 2

// flat is a picture in one color.
func flat(width, height int, ink byte, extra ...[]byte) []byte {
	row := append([]byte{0}, bytes.Repeat([]byte{ink}, width)...)
	return rawPNG(width, height, withPalette, 0, bytes.Repeat(row, height), extra...)
}

// mapSaid is the answer of a village with a land of 6 x 4 tiles, with changes.
func mapSaid(version string, ink byte, change func(*wire.Map)) string {
	m := wire.Map{Version: version, X: -2, Y: -1, W: 6, H: 4, Scale: 2, PNG: flat(12, 8, ink), Names: []wire.MapName{
		{Name: "Tavern", Kind: "building", Area: wire.MapArea{X: -1, Y: 0, W: 2, H: 1}},
		{Name: "Salem road", Kind: "sign", Area: wire.MapArea{X: 2, Y: 1, W: 1, H: 1}, Note: &wire.MapTile{X: 3, Y: 1},
			LeadsTo: []string{salemID, beverlyID, "99999999-9999-4999-8999-999999999999"}},
	}}
	if change != nil {
		change(&m)
	}
	text, _ := wire.Encode(m)
	return `"answer":` + string(text)
}

type mapReply struct {
	Village   string
	Connected bool
	Problem   string
	Map       *struct {
		Version string
		AsOf    time.Time `json:"as_of"`
		DrawnAt time.Time `json:"drawn_at"`
		MapW    int       `json:"map_w"`
		FirstX  int       `json:"first_x"`
		Picture mapPicture
		Names   []mapNameView
	}
}

func (r mapReply) version() string {
	if r.Map == nil {
		return "none"
	}
	return r.Map.Version
}

// painted lets a village answer the question for its map, and counts how often it is asked.
type painted struct {
	mu   sync.Mutex
	say  func(q wire.Question) string
	have []string // with the questions
}

func (s *service) painter(name string) *painted {
	p := &painted{say: func(wire.Question) string { return `"problem":"unknown_question"` }}
	s.paints.Store(name, func(q wire.Question) string {
		p.mu.Lock()
		say := p.say
		p.have = append(p.have, q.Have)
		p.mu.Unlock()
		return say(q) // without the lock: it can wait
	})
	return p
}

func (p *painted) says(answer string) {
	p.saysWith(func(wire.Question) string { return answer })
}

func (p *painted) saysWith(f func(wire.Question) string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.say = f
}

// asked is what came with the questions so far.
func (p *painted) asked() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.have)
}

const lynnMap = "/api/map?village=lynn"

func (p *panel) untilMap(version string) mapReply {
	p.t.Helper()
	var seen mapReply
	p.eventually("the map "+version+" is there", func() bool {
		seen = see[mapReply](p, lynnMap)
		return seen.version() == version
	})
	return seen
}

func TestTheMapOfAVillage(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	lynn := p.painter("Lynn")
	lynn.says(mapSaid("v1", 7, func(m *wire.Map) { m.PNG = flat(12, 8, 7, chunk("tEXt", []byte("Comment\x00a secret"))) }))
	p.connect("Salem")

	// Before the first map, and for a village that is not there.
	if seen := see[mapReply](p, lynnMap); seen.Map != nil || seen.Connected || seen.Village != "Lynn" || seen.Problem != "" {
		t.Errorf("before it was ever here: %+v", seen)
	}
	for _, path := range []string{"/api/map?village=Rowley", "/api/map", "/api/map.png?village=Rowley", "/api/map.png?village=Lynn"} {
		if r := p.get(path, keeper); !r.is(http.StatusConflict, "refused") {
			t.Errorf("%s: %d %s", path, r.status, r.text)
		}
	}
	came := c.now()
	conn := p.connect("Lynn")
	conn.untilOpen("Salem")
	seen := p.untilMap("v1")
	m := seen.Map
	if !seen.Connected || m.MapW != 6 || m.FirstX != -2 || !m.AsOf.Equal(came) || !m.DrawnAt.Equal(came) ||
		m.Picture != (mapPicture{Part: wire.MapArea{X: -2, Y: -1, W: 6, H: 4}, Scale: 2, Width: 12, Height: 8}) {
		t.Errorf("the map: %+v", seen)
	}
	roads := func(seen mapReply) string {
		return fmt.Sprintf("%+v", seen.Map.Names[1].LeadsTo)
	}
	// Salem is there, Beverly has no road to Lynn, and nobody knows the third one.
	const open = "[{ID:" + salemID + " Name:Salem Open:true NoRoad:false} {ID:" + beverlyID + " Name: Open:false NoRoad:true} {ID:99999999-9999-4999-8999-999999999999 Name: Open:false NoRoad:true}]"
	if len(m.Names) != 2 || m.Names[0].Name != "Tavern" || m.Names[1].Note == nil || roads(seen) != open {
		t.Errorf("the names: %+v", m.Names)
	}
	picture := func(query string) reply {
		t.Helper()
		return p.get("/api/map.png?village=Lynn"+query, keeper)
	}
	r := picture("&version=v1")
	img, err := png.Decode(strings.NewReader(r.text))
	if err != nil || r.status != http.StatusOK || r.header.Get("Content-Type") != "image/png" || r.header.Get("X-Map-Version") != "v1" ||
		r.header.Get("X-Content-Type-Options") != "nosniff" || img.Bounds() != image.Rect(0, 0, 12, 8) || img.At(3, 3) != (color.RGBA{7, 7, 7, 255}) {
		t.Errorf("the picture: %d %v %v", r.status, r.header, err)
	}
	if strings.Contains(r.text, "secret") {
		t.Error("the file of the village was passed on")
	}

	// Not old yet: nobody is asked. Then many open it at once, and it is still the same.
	c.pass(24 * time.Hour)
	p.untilMap("v1")
	if got := lynn.asked(); len(got) != 1 || got[0] != "" {
		t.Errorf("asked with %q", got)
	}
	all := make(chan struct{})
	lynn.saysWith(func(q wire.Question) string { <-all; return `"answer":{"version":"` + q.Have + `","same":true}` })
	c.pass(time.Second)
	var openers sync.WaitGroup
	for range 10 {
		openers.Go(func() {
			if seen := see[mapReply](p, lynnMap); seen.version() != "v1" || !seen.Map.AsOf.Equal(c.now()) || !seen.Map.DrawnAt.Equal(came) || seen.Problem != "" {
				t.Errorf("the same map: %+v", seen)
			}
		})
	}
	p.eventually("it is asked", func() bool { return len(lynn.asked()) == 2 })
	close(all)
	openers.Wait()
	if got := lynn.asked(); len(got) != 2 || got[1] != "v1" {
		t.Errorf("ten people asked with %q", got)
	}

	// Another map takes the place of the first one, and the old picture is not given out as
	// the new one.
	lynn.says(mapSaid("v2", 9, nil))
	c.pass(25 * time.Hour)
	if seen := see[mapReply](p, lynnMap); seen.version() != "v2" || !seen.Map.DrawnAt.Equal(c.now()) {
		t.Errorf("the next map: %+v", seen)
	}
	if r := picture("&version=v1"); !r.is(http.StatusConflict, "refused") {
		t.Errorf("the old picture: %d", r.status)
	}

	// It goes away. Its last map stays, with its time, and the road is closed.
	last := c.now()
	conn.CloseNow()
	p.eventually("it is gone", func() bool { return !see[mapReply](p, lynnMap).Connected })
	c.pass(100 * time.Hour)
	seen = see[mapReply](p, lynnMap)
	if seen.version() != "v2" || !seen.Map.AsOf.Equal(last) || !strings.Contains(roads(seen), "Name:Salem Open:false NoRoad:false") {
		t.Errorf("while it is away: %+v", seen)
	}
	if r := picture(""); r.status != http.StatusOK || r.header.Get("X-Map-Version") != "v2" {
		t.Errorf("the picture while it is away: %d %s", r.status, r.text)
	}
	if n := len(lynn.asked()); n != 3 {
		t.Errorf("it was asked %d times", n)
	}
	list := see[struct {
		Maps []struct {
			Village, Version string
			Connected        bool
			MapW             int `json:"map_w"`
		}
	}](p, "/api/maps").Maps
	if got := fmt.Sprintf("%+v", list); got != "[{Village:Beverly Version: Connected:false MapW:0} {Village:Lynn Version:v2 Connected:false MapW:6} {Village:Salem Version: Connected:true MapW:0}]" {
		t.Errorf("all maps: %s", got)
	}
}

// Whatever a village sends, the map from before stays.
func TestBadMaps(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	lynn := p.painter("Lynn")
	lynn.says(mapSaid("good", 7, nil))
	conn := p.connect("Lynn")
	p.untilMap("good")
	before := p.get("/api/map.png?village=Lynn", keeper).text

	named := func(change func(*wire.MapName)) string {
		return mapSaid("bad", 9, func(m *wire.Map) { change(&m.Names[0]) })
	}
	pictured := func(file []byte) string {
		return mapSaid("bad", 9, func(m *wire.Map) { m.PNG = file })
	}
	good := flat(12, 8, 9)
	sized := func(w, h, scale int, file []byte) string {
		return mapSaid("bad", 9, func(m *wire.Map) { m.W, m.H, m.Scale, m.PNG = w, h, scale, file })
	}
	var truecolor bytes.Buffer
	_ = png.Encode(&truecolor, image.NewNRGBA(image.Rect(0, 0, 12, 8)))
	for what, tc := range map[string]struct{ answer, problem string }{
		"it cannot":                     {`"problem":"failed"`, "failed"},
		"it is too big for it":          {`"problem":"too_big"`, "too_big"},
		"nothing":                       {`"answer":{}`, nonsense},
		"another shape":                 {`"answer":{"version":"bad","names":7}`, nonsense},
		"a bad version":                 {mapSaid("<b>", 9, nil), nonsense},
		"the same, but another one":     {`"answer":{"version":"bad","same":true}`, nonsense},
		"no picture":                    {pictured(nil), nonsense},
		"a file that is too big":        {pictured(append(slices.Clone(good), make([]byte, wire.MaxMapFile)...)), nonsense},
		"no PNG":                        {pictured([]byte("GIF89a, or <svg onload=alert(1)>")), nonsense},
		"half a PNG":                    {pictured(good[:len(good)-30]), nonsense},
		"a PNG without a palette":       {pictured(truecolor.Bytes()), nonsense},
		"a huge size in the head":       {pictured(rawPNG(1<<30, 1<<30, withPalette, 0, nil)), nonsense},
		"a huge size in both":           {sized(1<<20, 1<<20, 1, rawPNG(1<<20, 1<<20, withPalette, 0, nil)), nonsense},
		"too many pixels":               {sized(4096, 1025, 1, rawPNG(4096, 1025, withPalette, 0, nil)), nonsense},
		"a size that is no int":         {sized(1<<62, 4, 4, good), nonsense},
		"a scale of nothing":            {sized(6, 4, 0, good), nonsense},
		"a land of less than nothing":   {sized(-6, -4, -2, good), nonsense},
		"another size than the picture": {sized(6, 4, 3, good), nonsense},
		"few pixels for its head":       {pictured(rawPNG(12, 8, withPalette, 0, []byte{0, 1})), nonsense},
		"a land far away":               {mapSaid("bad", 9, func(m *wire.Map) { m.X = 1 << 40 }), nonsense},
		"a name with HTML":              {named(func(n *wire.MapName) { n.Name = `<img src=x onerror=alert(1)>` }), nonsense},
		"a name of two lines":           {named(func(n *wire.MapName) { n.Name = "Tavern\nInn" }), nonsense},
		"a name that turns the text":    {named(func(n *wire.MapName) { n.Name = "Tavern\u202e" }), nonsense},
		"no name":                       {named(func(n *wire.MapName) { n.Name = "" }), nonsense},
		"a long name":                   {named(func(n *wire.MapName) { n.Name = strings.Repeat("ä", 101) }), nonsense},
		"a kind with HTML":              {named(func(n *wire.MapName) { n.Kind = "<b>" }), nonsense},
		"a house of no size":            {named(func(n *wire.MapName) { n.Area.W = 0 }), nonsense},
		"a note far away":               {named(func(n *wire.MapName) { n.Note = &wire.MapTile{X: -1 << 40} }), nonsense},
		"a road to no village":          {named(func(n *wire.MapName) { n.LeadsTo = []string{"Salem"} }), nonsense},
		"many roads":                    {named(func(n *wire.MapName) { n.LeadsTo = slices.Repeat([]string{salemID}, 17) }), nonsense},
		"too many names":                {mapSaid("bad", 9, func(m *wire.Map) { m.Names = slices.Repeat(m.Names[:1], wire.MaxMapNames+1) }), nonsense},
	} {
		c.pass(25 * time.Hour)
		lynn.says(tc.answer)
		seen := see[mapReply](p, lynnMap)
		if seen.version() != "good" || seen.Problem != "Lynn gave no good map ("+tc.problem+")" || !seen.Connected {
			t.Errorf("%s: %s, %q", what, seen.version(), seen.Problem)
		}
	}
	if p.get("/api/map.png?village=Lynn", keeper).text != before {
		t.Error("the picture is another one")
	}
	// What is just allowed, and the end of the problem.
	c.pass(25 * time.Hour)
	lynn.says(mapSaid("most", 9, func(m *wire.Map) {
		m.Names[0].Name = strings.Repeat("ä", 100)
		m.Names = slices.Repeat(m.Names, wire.MaxMapNames/2)
		m.W, m.H, m.Scale, m.PNG = 1024, 256, 4, flat(4096, 1024, 9)
	}))
	if seen := see[mapReply](p, lynnMap); seen.version() != "most" || seen.Problem != "" || len(seen.Map.Names) != wire.MaxMapNames {
		t.Errorf("the largest map: %s %q", seen.version(), seen.Problem)
	}
	select { // its connection never ended
	case _, still := <-conn.in:
		if !still {
			t.Error("a bad map cost the village its connection")
		}
	default:
	}
}

// How often a village is asked: it connects again and again, it fails, and the database fails.
func TestWhenTheMapIsAskedFor(t *testing.T) {
	t.Parallel()
	p, c := watched(t)
	lynn := p.painter("Lynn")
	lynn.says(mapSaid("v1", 7, nil))
	conn := p.connect("Lynn")
	p.untilMap("v1")
	again := func() {
		t.Helper()
		conn.CloseNow()
		p.eventually("it is gone", func() bool { return !see[mapReply](p, lynnMap).Connected })
		conn = p.connect("Lynn")
	}
	quiet := func(what string, n int) {
		t.Helper()
		p.hub.wakeMaps()
		time.Sleep(50 * time.Millisecond) // only finds a fault, and never makes one
		if got := len(lynn.asked()); got != n {
			t.Errorf("%s: it was asked %d times, want %d", what, got, n)
		}
	}
	lynn.says(mapSaid("v2", 8, nil))
	again()
	again()
	quiet("it comes and goes", 1)
	c.pass(10 * time.Second)
	p.hub.wakeMaps()
	p.untilMap("v2")
	quiet("after a while", 2)

	// Nobody opens it, so after a failure it is asked again only much later.
	lynn.says(`"problem":"failed"`)
	c.pass(10 * time.Second)
	again()
	p.eventually("the failure", func() bool { return see[mapReply](p, lynnMap).Problem != "" })
	lynn.says(mapSaid("v3", 9, nil))
	c.pass(9 * time.Minute)
	quiet("after a failure", 3)

	// The database does not take the map.
	pgtest.Exec(t, p.store.pool.Config().ConnString(), `ALTER TABLE village_map RENAME COLUMN png TO gone`)
	c.pass(time.Minute)
	p.hub.wakeMaps()
	p.eventually("it is not stored", func() bool { return strings.Contains(see[mapReply](p, lynnMap).Problem, notKept) })
	pgtest.Exec(t, p.store.pool.Config().ConnString(), `ALTER TABLE village_map RENAME COLUMN gone TO png`)
	c.pass(10 * time.Minute)
	p.hub.wakeMaps()
	p.eventually("the repair", func() bool {
		seen := see[mapReply](p, lynnMap)
		return seen.version() == "v3" && seen.Problem == ""
	})

	// An older engine is asked once for each connection.
	lynn.says(`"problem":"unknown_question"`)
	again()
	n := len(lynn.asked())
	c.pass(10 * time.Second)
	p.hub.wakeMaps()
	p.eventually("the question", func() bool { return len(lynn.asked()) == n+1 })
	p.eventually("the answer", func() bool { return see[mapReply](p, lynnMap).Problem != "" })
	c.pass(time.Hour)
	quiet("an older engine", n+1)
	c.pass(25 * time.Hour)
	see[mapReply](p, lynnMap)
	quiet("an older engine whose map is opened", n+1)
	if seen := see[mapReply](p, lynnMap); seen.version() != "v3" {
		t.Errorf("the map of before the older engine: %s", seen.version())
	}
}

// Whoever opens a map does not wait for ever: not for a village that is silent, and not for
// one that goes away meanwhile.
func TestAMapThatDoesNotCome(t *testing.T) {
	t.Parallel()
	p, _ := watched(t) // in which a village has half a minute for an answer
	p.hub.limits.mapOpen = 50 * time.Millisecond
	lynn := p.connect("Lynn")
	if seen := see[mapReply](p, lynnMap); seen.Map != nil || !seen.Connected {
		t.Errorf("a silent village: %+v", seen)
	}
	p.hub.limits.mapOpen = patience
	began := time.Now()
	done := make(chan mapReply)
	go func() { done <- see[mapReply](p, lynnMap) }()
	time.Sleep(20 * time.Millisecond) // it waits by now, or finds nobody there
	lynn.CloseNow()
	if seen := <-done; seen.Map != nil || time.Since(began) > patience/2 {
		t.Errorf("after %v: %+v", time.Since(began), seen)
	}
}

// A village that is revoked has no map any more, and no answer that is on its way brings it
// back. A new key changes nothing.
func TestTheMapOfARevokedVillage(t *testing.T) {
	t.Parallel()
	p, _ := watched(t)
	lynn := p.painter("Lynn")
	lynn.says(mapSaid("v1", 7, nil))
	p.connect("Lynn")
	p.untilMap("v1")
	p.hub.mu.Lock()
	row := p.hub.villageCalled("Lynn").VillageRow
	p.hub.mu.Unlock()

	// The map comes in the middle of the revocation.
	stored := make(chan error, 1)
	p.store.afterStampFile = func() {
		go func() {
			stored <- p.store.storeMap(t.Context(), row.Row, row.KeyHash, &keptMap{Version: "late", W: 1, H: 1, Scale: 1, PNG: []byte("x"), AsOf: time.Now()})
		}()
		p.waitingForTheStamp(1)
	}
	if r := p.post("/api/villages/revoke", keeper, "name", "Lynn"); r.status != http.StatusOK {
		t.Fatal(r.text)
	}
	if err := <-stored; !errors.Is(err, errKeyGone) {
		t.Errorf("a map during the revocation: %v", err)
	}
	p.store.afterStampFile = nil
	if seen := see[mapReply](p, lynnMap); seen.Map != nil {
		t.Errorf("after the revocation: %s", seen.version())
	}

	r := p.post("/api/villages/rekey", keeper, "name", "Lynn")
	p.keys["Lynn"], _ = r.body["coordinator_key"].(string)
	p.hub.mu.Lock()
	p.hub.villageCalled("Lynn").mapTried = time.Time{}
	p.hub.mu.Unlock()
	p.connect("Lynn")
	p.untilMap("v1")
	if r := p.post("/api/villages/rekey", keeper, "name", "Lynn"); r.status != http.StatusOK {
		t.Fatal(r.text)
	}
	if seen := see[mapReply](p, lynnMap); seen.version() != "v1" {
		t.Errorf("after a new key: %s", seen.version())
	}
}

// The worst that fits into a frame takes a small part of the 192 MB that the service has.
// Not parallel, because it measures.
func TestTheMemoryForAMap(t *testing.T) {
	const w, h = 4096, 1024
	reader := newHub(defaultLimits)
	// Rows that are packed well only by the difference to the row above them: 4 MB of noise in
	// a file of some KB. Written again without that trick it is too large.
	noise := make([]byte, 0, h*(w+1))
	for y := range h {
		noise = append(noise, 2)
		for x := range w {
			if y == 0 {
				noise = append(noise, byte(x*x*31+x*17>>3))
			} else {
				noise = append(noise, byte(y*y*13+y*7>>2))
			}
		}
	}
	interlaced := make([]byte, 0, h*w+10*h)
	for _, pass := range [][2]int{{w / 8, h / 8}, {w / 8, h / 8}, {w / 4, h / 8}, {w / 4, h / 4}, {w / 2, h / 4}, {w / 2, h / 2}, {w, h / 2}} {
		interlaced = append(interlaced, make([]byte, (pass[0]+1)*pass[1])...)
	}
	names := `{"version":"v","w":1,"h":1,"scale":1,"names":[` + strings.TrimSuffix(strings.Repeat("{},", 170_000), ",") + `]}`
	for what, tc := range map[string]struct {
		answer string
		ok     bool
	}{
		"noise":        {asMap(t, rawPNG(w, h, withPalette, 0, noise)), false},
		"interlaced":   {asMap(t, rawPNG(w, h, withPalette, 1, interlaced)), true},
		"flat":         {asMap(t, flat(w, h, 3)), true},
		"170000 names": {names, false},
		"170000 roads": {`{"version":"v","w":1,"h":1,"scale":1,"names":[{"name":"x","kind":"sign","area":{"w":1,"h":1},"leads_to":[` + strings.TrimSuffix(strings.Repeat(`"",`, 170_000), ",") + `]}]}`, false},
	} {
		if len(tc.answer) > wire.MaxFrame {
			t.Fatalf("%s has %d bytes", what, len(tc.answer))
		}
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, err := reader.readMap(json.RawMessage(tc.answer), "")
		runtime.ReadMemStats(&after)
		all := (after.TotalAlloc - before.TotalAlloc) >> 20
		t.Logf("%s: %d KiB in the frame, %d MiB in all, %v", what, len(tc.answer)>>10, all, err)
		if (err == nil) != tc.ok || all > 20 {
			t.Errorf("%s: %v, and %d MiB", what, err, all)
		}
	}
}

func asMap(t *testing.T, file []byte) string {
	t.Helper()
	if len(file) > wire.MaxMapFile {
		t.Fatalf("a file of %d bytes", len(file))
	}
	return `{"version":"v","w":1024,"h":256,"scale":4,"png":"` + base64.StdEncoding.EncodeToString(file) + `"}`
}
