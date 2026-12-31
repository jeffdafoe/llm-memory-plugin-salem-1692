package coordinator

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// umbilical_maps.go — the routes for the last map of each village (LLM-1612).

func (u *umbilical) mapRoutes() []route {
	return []route{
		{"GET", "/api/maps", "Each village, and the size and the times of its last map if there is one. It asks no village.", u.maps},
		{"GET", "/api/map", "The last map of a village, also when it is not connected: as_of (when the village last said that it looks like this), drawn_at (when this version came), the land in tiles, the picture (its size in pixels, and scale: pixels for the side of a tile), and names with their tiles. From a pixel of the picture to a tile: first_x + pixel / scale, rounded down. A sign with leads_to has note, the tile for the words \"to Beverly\"; open and no_road are how that road is now. map is null when there is none, and problem says why the last try brought none. If the map is more than a day old the village is asked first, so it can take 8 seconds. Query: village.", u.villageMap},
		{"GET", "/api/map.png", "The picture of that map, as a PNG without words. Query: village, version (optional, of the answer of /api/map: 409 if the map is another one now).", u.mapPicture},
	}
}

type mapSummary struct {
	Village   string `json:"village"`
	ID        string `json:"id"` // "" until its first connection
	Connected bool   `json:"connected"`
	// The rest is left out when there is no map.
	*mapHead
}

// mapHead has the names of the village's own route /api/village/map (httpapi.VillageMapDTO),
// so that one piece of code can show both.
type mapHead struct {
	Version string     `json:"version"`
	AsOf    time.Time  `json:"as_of"`
	DrawnAt time.Time  `json:"drawn_at"`
	MapW    int        `json:"map_w"`
	MapH    int        `json:"map_h"`
	FirstX  int        `json:"first_x"`
	FirstY  int        `json:"first_y"`
	Picture mapPicture `json:"picture"`
}

type mapPicture struct {
	Part   wire.MapArea `json:"part"` // always the whole land
	Scale  int          `json:"scale"`
	Left   int          `json:"left"` // always 0, as top
	Top    int          `json:"top"`
	Width  int          `json:"width"`
	Height int          `json:"height"`
}

func (m *keptMap) head() *mapHead {
	return &mapHead{
		Version: m.Version, AsOf: m.AsOf.UTC(), DrawnAt: m.DrawnAt.UTC(), MapW: m.W, MapH: m.H, FirstX: m.X, FirstY: m.Y,
		Picture: mapPicture{Part: wire.MapArea{X: m.X, Y: m.Y, W: m.W, H: m.H}, Scale: m.Scale, Width: m.W * m.Scale, Height: m.H * m.Scale},
	}
}

type mapView struct {
	*mapHead
	Names []mapNameView `json:"names"`
}

type mapNameView struct {
	Name    string        `json:"name"`
	Kind    string        `json:"kind"`
	Area    wire.MapArea  `json:"area"`
	LeadsTo []mapRoad     `json:"leads_to,omitempty"`
	Note    *wire.MapTile `json:"note,omitempty"`
}

// mapRoad is a village to which a sign leads. The map can be old, and its village can lie, so
// all but the id is what the coordinator knows itself, and as it is now.
type mapRoad struct {
	ID     string `json:"id"`
	Name   string `json:"name"` // "" if no such village was ever here
	Open   bool   `json:"open"`
	NoRoad bool   `json:"no_road,omitempty"` // there is none, or none yet
}

// villageCalled needs the hub's lock.
func (h *hub) villageCalled(name string) *village {
	for _, v := range h.villages {
		if villagename.Key(v.Name) == villagename.Key(name) {
			return v
		}
	}
	return nil
}

// villageOf finds the village of the query. When there is none it has written the answer.
func (u *umbilical) villageOf(w http.ResponseWriter, r *http.Request) (v *village, row int64) {
	name := r.URL.Query().Get("village")
	u.hub.mu.Lock()
	if v = u.hub.villageCalled(name); v != nil {
		row = v.Row // here, because the lock is open when it is needed
	}
	u.hub.mu.Unlock()
	if v == nil {
		refusedRequest(w, "there is no village with this name")
	}
	return v, row
}

func (u *umbilical) maps(w http.ResponseWriter, r *http.Request, s *Store) {
	ctx, cancel := context.WithTimeout(r.Context(), readWait)
	defer cancel()
	kept, err := s.maps(ctx)
	if err != nil {
		log.Printf("coordinator: read the maps: %v", err)
		noDatabase.send(w)
		return
	}
	list := []mapSummary{}
	u.hub.mu.Lock()
	for _, v := range u.hub.villages {
		view := mapSummary{Village: v.Name, ID: v.VillageID, Connected: v.link != nil}
		if m := kept[v.Row]; m != nil {
			view.mapHead = m.head()
		}
		list = append(list, view)
	}
	u.hub.mu.Unlock()
	slices.SortFunc(list, func(a, b mapSummary) int { return strings.Compare(a.Village, b.Village) })
	answer(w, http.StatusOK, map[string]any{"maps": list})
}

func (u *umbilical) villageMap(w http.ResponseWriter, r *http.Request, s *Store) {
	v, row := u.villageOf(w, r)
	if v == nil {
		return
	}
	h := u.hub
	read := func() (*keptMap, bool) {
		ctx, cancel := context.WithTimeout(r.Context(), readWait)
		defer cancel()
		m, err := s.mapOf(ctx, row)
		if err != nil {
			log.Printf("coordinator: read the map of a village: %v", err)
			noDatabase.send(w)
		}
		return m, err == nil
	}
	m, ok := read()
	if !ok {
		return
	}
	if m == nil || h.diary.now().Sub(m.AsOf) > h.limits.mapOld {
		if done, l := h.openMap(v); done != nil {
			select {
			case <-done:
			case <-l.done:
			case <-time.After(h.limits.mapOpen): // the old one is better than none
			case <-r.Context().Done():
				return
			}
		}
		// Also when it was not asked now: somebody else may have had it asked since the first read.
		if m, ok = read(); !ok {
			return
		}
	}
	h.mu.Lock()
	roads := h.mapRoads(v)
	result := map[string]any{"village": v.Name, "id": v.VillageID, "connected": v.link != nil}
	if v.mapProblem != "" {
		result["problem"] = v.Name + " gave no good map (" + v.mapProblem + ")"
	}
	h.mu.Unlock()
	var view *mapView // null in the answer
	if m != nil {
		view = &mapView{mapHead: m.head(), Names: mapNames(roads, m.Names)}
	}
	result["map"] = view
	answer(w, http.StatusOK, result)
}

// mapRoads is how the road from a village to each other one is, by the id of that one. It
// needs the hub's lock.
func (h *hub) mapRoads(v *village) map[string]mapRoad {
	roads := map[string]mapRoad{}
	for _, other := range h.villages {
		if other.VillageID != "" {
			roads[other.VillageID] = mapRoad{ID: other.VillageID, Name: other.Name, NoRoad: true}
		}
	}
	for _, r := range h.roads {
		if r.a != v && r.b != v {
			continue
		}
		if other := r.other(v); other.VillageID != "" {
			roads[other.VillageID] = mapRoad{ID: other.VillageID, Name: other.Name, Open: r.session != ""}
		}
	}
	return roads
}

// mapNames puts in how the roads are.
func mapNames(roads map[string]mapRoad, names []wire.MapName) []mapNameView {
	list := []mapNameView{}
	for _, n := range names {
		view := mapNameView{Name: n.Name, Kind: n.Kind, Area: n.Area, Note: n.Note}
		for _, id := range n.LeadsTo {
			road, known := roads[id]
			if !known {
				road = mapRoad{ID: id, NoRoad: true}
			}
			view.LeadsTo = append(view.LeadsTo, road)
		}
		list = append(list, view)
	}
	return list
}

// mapPicture compares the version, so that the names and the picture of a page belong
// together. It is the village's own word: one that lies can send two pictures with one version.
func (u *umbilical) mapPicture(w http.ResponseWriter, r *http.Request, s *Store) {
	v, row := u.villageOf(w, r)
	if v == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readWait)
	defer cancel()
	version, file, err := s.mapPicture(ctx, row)
	switch want := r.URL.Query().Get("version"); {
	case err != nil:
		log.Printf("coordinator: read the picture of a village: %v", err)
		noDatabase.send(w)
		return
	case file == nil:
		refusedRequest(w, "there is no map of this village yet")
		return
	case want != "" && want != version:
		refusedRequest(w, "the village has another map now")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(file)))
	w.Header().Set("X-Map-Version", version)
	_, _ = w.Write(file)
}
