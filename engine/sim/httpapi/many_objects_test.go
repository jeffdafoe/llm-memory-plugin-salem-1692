package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// many_objects_test.go: a step of the world that changes hundreds of objects reaches a page
// that is open, through a real hub (LLM-1662).

// openPage is a page that is connected to a running world, with the objects it knows of. It
// reads nothing while the world makes a step, as a slow page would.
type openPage struct {
	t       *testing.T
	w       *sim.World
	hub     *Hub
	conn    *websocket.Conn
	objects map[string]string // state and tags by id
}

func newOpenPage(t *testing.T, w *sim.World) *openPage {
	t.Helper()
	hub := NewHub(TranslateEvent)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go hub.Run(ctx)
	srv := NewServer(w, okAuth{})
	srv.SetEventsHub(hub)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	p := &openPage{t: t, w: w, hub: hub, conn: dialEvents(t, ts)}
	p.conn.SetReadLimit(1 << 20) // INBOUND_BUFFER_BYTES in event_client.gd
	if f := readFrame(t, p.conn); f.Type != "hello" {
		t.Fatalf("the first frame is %q", f.Type)
	}
	waitConnected(t, hub, 1)
	inWorld(t, w, func(w *sim.World) { w.Subscribe(hub) })
	p.objects = p.village()
	return p
}

func look(state string, tags []string) string { return fmt.Sprint(state, " ", tags) }

// village is what stands in the world.
func (p *openPage) village() map[string]string {
	out := map[string]string{}
	inWorld(p.t, p.w, func(w *sim.World) {
		for id, o := range w.VillageObjects {
			out[string(id)] = look(o.CurrentState, o.Tags)
		}
	})
	return out
}

// step makes one step of the world and has the page read what comes of it. The frames must fit
// into the queue of a page when neither the hub nor the page takes one of them in the meantime:
// then no speed of the machine can lose one. Afterwards the page must know what stands there.
func (p *openPage) step(what string, wantFrames int, cmd sim.Command) any {
	p.t.Helper()
	before := p.hub.Stats()
	out, err := p.w.Send(cmd)
	if err != nil {
		p.t.Fatalf("%s: %v", what, err)
	}
	stats := p.hub.Stats()
	sent := int(stats.FramesBroadcast - before.FramesBroadcast)
	if all := sent + int(stats.FramesDropped-before.FramesDropped); all != wantFrames || all > clientSendBuffer {
		p.t.Errorf("%s: %d frames, want %d; %d wait for a page at most (dropped %d, pages closed %d)",
			what, all, wantFrames, clientSendBuffer, stats.FramesDropped, stats.ClientsEvicted)
	}
	for n := range sent {
		data, err := readMessage(p.conn, 5*time.Second)
		if err != nil {
			p.t.Fatalf("%s: the page has read %d of %d frames: %v", what, n, sent, err)
		}
		p.read(data)
	}
	if s := p.hub.Stats(); s.FramesDropped != 0 || s.ClientsEvicted != 0 || s.ClientsConnected != 1 {
		p.t.Errorf("%s: %+v", what, s)
	}
	village := p.village()
	wrong := 0
	for id, is := range village {
		if p.objects[id] != is {
			wrong++
		}
	}
	if wrong > 0 || len(p.objects) != len(village) {
		p.t.Errorf("%s: the page has %d objects and %d of the village's %d are not as they are there", what, len(p.objects), wrong, len(village))
	}
	return out
}

// read does with a frame what event_client.gd does.
func (p *openPage) read(data []byte) {
	p.t.Helper()
	var f struct {
		Type string
		Data struct {
			ID, State string
			IDs       []string
			Objects   []struct {
				ID, State string
				Created   string `json:"current_state"`
				Tags      []string
			}
		}
	}
	if err := json.Unmarshal(data, &f); err != nil {
		p.t.Fatalf("frame %.200s: %v", data, err)
	}
	switch f.Type {
	case "objects_created":
		for _, o := range f.Data.Objects {
			if p.objects[o.ID] != "" {
				p.t.Errorf("%s is created twice", o.ID)
			}
			p.objects[o.ID] = look(o.Created, o.Tags)
		}
	case "objects_changed":
		for _, o := range f.Data.Objects {
			if p.objects[o.ID] == "" { // the page would leave it out
				p.t.Errorf("%s changes before the page knows of it", o.ID)
			}
			p.objects[o.ID] = look(o.State, o.Tags)
		}
	case "objects_deleted":
		for _, id := range f.Data.IDs {
			delete(p.objects, id)
		}
	case "snow_tier_changed":
	default:
		p.t.Errorf("a frame %s", f.Type)
	}
}

// The month and the snow change the look of every tree. The live village has 760 objects; here
// all of them are trees.
func TestManyObjects_SeasonAndSnow(t *testing.T) {
	const trees = 760
	w := seededWorld(t)
	month := func(m time.Month) time.Time { return time.Date(2027, m, 15, 17, 0, 0, 0, time.UTC) }
	flips := map[sim.VillageObjectID]string{}
	inWorld(t, w, func(w *sim.World) {
		w.Settings.SnowTierDusting, w.Settings.SnowTierLight, w.Settings.SnowTierDeep = 1, 20, 60
		maple := &sim.Asset{ID: "maple", Name: "Maple", DefaultState: "default", States: []sim.AssetState{{ID: 2000, State: "default"}}}
		for i, season := range []string{"winter-clean", "winter-leaves", "winter-snowy-top", "winter-snowy"} {
			maple.States = append(maple.States, sim.AssetState{ID: sim.AssetStateID(2001 + i), State: season, Tags: []string{sim.TagSeasonPrefix + season}})
		}
		w.Assets[maple.ID] = maple
		clear(w.VillageObjects)
		for i := range trees {
			id := sim.VillageObjectID(fmt.Sprintf("tree-%d", i))
			w.VillageObjects[id] = &sim.VillageObject{ID: id, AssetID: maple.ID, CurrentState: "default", Tags: []string{"shade"}, Pos: sim.TilePos{X: i % 80, Y: i / 80}.Center()}
		}
		w.Subscribe(sim.SubscriberFunc(func(w *sim.World, evt sim.Event) {
			if e, ok := evt.(*sim.VillageObjectStateChanged); ok && w.VillageObjects[e.ObjectID].CurrentState == e.ToState {
				flips[e.ObjectID] = e.ToState
			}
		}))
	})
	page := newOpenPage(t, w)
	lying := 0
	// 760 objects, 50 in a frame.
	for _, c := range []struct {
		what, state string
		frames      int
		snow        int
		at          time.Time
	}{
		{"July again", "default", 0, 0, month(time.July)},
		{"December", "winter-leaves", 16, 0, month(time.December)},
		{"a dusting", "winter-snowy-top", 16, 5, month(time.January)},
		{"deep snow", "winter-snowy", 16, 80, month(time.January)},
		{"the thaw", "winter-clean", 16, 0, month(time.January)},
		{"April", "default", 16, 0, month(time.April)},
	} {
		if c.snow != lying {
			page.step("the snow for "+c.what, 1, sim.SetSnowCover(c.snow, c.at))
			lying = c.snow
		}
		inWorld(t, w, func(*sim.World) { clear(flips) })
		page.step(c.what, c.frames, sim.RegrowObjects(c.at))
		if at := page.objects["tree-7"]; at != look(c.state, []string{"shade"}) {
			t.Errorf("%s: a tree is %s, want %s", c.what, at, c.state)
		}
		// The engine's own listeners still hear of each object (cascade/noticeboard.go, story.go).
		want := trees
		if c.frames == 0 {
			want = 0
		}
		inWorld(t, w, func(*sim.World) {
			if len(flips) != want {
				t.Errorf("%s: the engine hears of %d objects, want %d", c.what, len(flips), want)
			}
		})
	}
}

// The largest pen is 400 pieces.
func TestManyObjects_Pen(t *testing.T) {
	w := seededWorld(t)
	seedFenceAsset(t, w)
	inWorld(t, w, func(w *sim.World) {
		clear(w.VillageObjects)
		// With pieces for three and four neighbors, as the zigzag fence has them.
		for i, tag := range []string{sim.TagFenceTeeN, sim.TagFenceTeeE, sim.TagFenceTeeS, sim.TagFenceTeeW, sim.TagFenceCross} {
			w.Assets["fence"].States = append(w.Assets["fence"].States, sim.AssetState{ID: sim.AssetStateID(20 + i), State: tag, Tags: []string{tag}})
		}
	})
	page := newOpenPage(t, w)
	fence := func(what string, frames, x1, y1, x2, y2 int) string {
		t.Helper()
		ax, ay := px(x1, y1)
		bx, by := px(x2, y2)
		return page.step(what, frames, sim.PlaceFenceRun("fence", ax, ay, bx, by, "tester")).(sim.PlaceFenceRunResult).RunID
	}
	pen := fence("a pen", 8, 10, -70, 111, 29)
	if len(page.objects) != sim.MaxFenceRunSegments {
		t.Fatalf("the pen has %d pieces", len(page.objects))
	}
	page.step("without it", 8, sim.DeleteFenceRun(pen))
	if len(page.objects) != 0 {
		t.Errorf("%d pieces are left", len(page.objects))
	}

	// The most that one pen can change: fences stand on both sides of it, all along, and each
	// of their 796 pieces that touch it takes another form.
	fence("the fence inside", 8, 11, -69, 110, 28)
	fence("outside, north", 3, 9, -71, 112, -71)
	fence("outside, south", 3, 9, 30, 112, 30)
	fence("outside, west", 3, 9, -70, 9, 29)
	fence("outside, east", 3, 112, -70, 112, 29)
	before := page.village()
	pen = fence("the pen between them", 8+16, 10, -70, 111, 29)
	page.step("without it again", 8+16, sim.DeleteFenceRun(pen))
	for id, is := range before {
		if page.objects[id] != is {
			t.Fatalf("%s was %s and is %s", id, is, page.objects[id])
		}
	}
}

// A pen that shares its pieces with others tells of their tags.
func TestManyObjects_SharedPieces(t *testing.T) {
	w := seededWorld(t)
	seedFenceAsset(t, w)
	inWorld(t, w, func(w *sim.World) { clear(w.VillageObjects) })
	page := newOpenPage(t, w)
	run := func(what string, frames, x1, x2 int) string {
		t.Helper()
		ax, ay := px(x1, 10)
		bx, by := px(x2, 39)
		return page.step(what, frames, sim.PlaceFenceRun("fence", ax, ay, bx, by, "tester")).(sim.PlaceFenceRunResult).RunID
	}
	first := run("the first", 3, 10, 40)     // 118 pieces
	second := run("the second", 2+1, 40, 60) // 68 pieces, and 30 of the first
	shared := 0
	for _, is := range page.objects {
		if strings.Count(is, sim.FenceRunTagPrefix) == 2 {
			shared++
		}
	}
	if shared != 30 {
		t.Errorf("%d pieces are in both pens, want 30", shared)
	}
	page.step("without the first", 2+1, sim.DeleteFenceRun(first))
	page.step("without the second", 2, sim.DeleteFenceRun(second))
	if len(page.objects) != 0 {
		t.Errorf("%d pieces are left", len(page.objects))
	}
}
