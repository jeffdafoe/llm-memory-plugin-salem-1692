package httpapi

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

// village_map.go — LLM-1613, the village's map of itself. The same two answers for whoever has
// a map of the village (/api/village/map, requireMap) and for operators and agents
// (/umbilical/map):
//
//	.../map.png — the picture.
//	.../map     — what is where on it: the names with their tiles, and how a pixel of the
//	              picture becomes a tile.
//
// Both take the same choices. Each reads the village for itself, so something can change
// between the two. A list and a picture for the same query belong together when they have
// the same version: `version` in the list, the header X-Map-Version on the picture. People
// are not part of the version. They may have walked on between the two.
//
//	x, y, w, h  a part of the map, in tiles (the tile_x and tile_y of the other
//	            routes). All four, or none for the whole map.
//	scale       pixels for the side of a tile. Left out: 4, or less for a very large map.
//	numbers=1   tile numbers at the edge with a dotted line at each, and a cross at world (0,0).
//	people=1    a dot for each person. Off unless asked for, and not for a player.
//
// Everything is read from the published snapshot, and the drawing is done here, by the
// request. No command goes to the world, so the world does not wait for a map.

const villageMapRoute = "/api/village/map"

// requireMap lets in who has a map of this village now (LLM-1646): one of its admins, who always
// has one, and a player who carries one, also a guest from another village. His pack is looked at
// for each request, so an open map is over when he has sold it. A map of another village opens
// nothing here. The map of a player shows no people, or it would tell him where everybody is.
func (s *Server) requireMap(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		user := userFromContext(r.Context())
		if user == nil {
			writeAuthError(w, "invalid")
			return
		}
		snap := s.world.Published()
		if publishedAdmin(snap, user.Username) {
			next(w, r)
			return
		}
		if !carriesMap(snap, user.Username) {
			writeError(w, http.StatusForbidden, "you have no map of this village")
			return
		}
		if _, people, err := villageMapOptions(r.URL.Query()); err == nil && people { // a bad choice is refused later
			writeError(w, http.StatusForbidden, "your map shows no people")
			return
		}
		next(w, r)
	})
}

// carriesMap reports whether a player who is in the village has a map of it in his pack.
func carriesMap(snap *sim.Snapshot, login string) bool {
	if snap == nil || login == "" {
		return false
	}
	_, pc, ok := findPCSnapshotByLogin(snap, login)
	return ok && sim.CarriesOurMap(pc.Goods, snap.ItemKinds)
}

// VillageMapDTO is the answer of .../map.
type VillageMapDTO struct {
	ContractVersion int `json:"contract_version"`
	// Version changes when the land or something on it does, and not with the choices or
	// when people walk. Who has a picture with this version does not need a new one.
	Version string `json:"version"`
	// Village is what the village is called now, for the title of the map.
	Village string `json:"village"`
	MapW    int    `json:"map_w"`
	MapH    int    `json:"map_h"`
	// The number of the north-west tile, as in TerrainDTO.
	FirstX int `json:"first_x"`
	FirstY int `json:"first_y"`
	// A tile's place in world pixels is tile * tile_size.
	TileSize int                `json:"tile_size"`
	Picture  villagemap.Picture `json:"picture"`
	// Names has the whole map, also when the picture shows a part of it.
	Names  []villagemap.Thing    `json:"names"`
	People []VillageMapPersonDTO `json:"people,omitempty"`
}

// VillageMapPersonDTO is one dot of a picture with people.
type VillageMapPersonDTO struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Player bool   `json:"player"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
}

// villageMap is what one request asks for.
type villageMap struct {
	village *villagemap.Village
	name    string // of the village
	options villagemap.Options
	picture villagemap.Picture
	people  []VillageMapPersonDTO
}

// readVillageMap reads the choices and the village. When something is wrong it has
// written the answer, and ok is false.
func (s *Server) readVillageMap(w http.ResponseWriter, r *http.Request) (m villageMap, ok bool) {
	// The same address shows another village after the next change.
	w.Header().Set("Cache-Control", "no-store")
	var withPeople bool
	var err error
	if m.options, withPeople, err = villageMapOptions(r.URL.Query()); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return m, false
	}
	snap := s.world.Published()
	if snap == nil {
		writeError(w, http.StatusServiceUnavailable, "the village is not ready yet")
		return m, false
	}
	m.name = sim.VillageNameOr(snap.VillageName)
	m.village, err = villagemap.FromVillage(snap.Terrain, snap.Assets, snap.VillageObjects, snap.Structures, snap.KnownVillages)
	if errors.Is(err, villagemap.ErrNoLand) {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return m, false
	}
	if err != nil {
		log.Printf("httpapi: village map: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to draw the map")
		return m, false
	}
	if withPeople {
		m.people = villageMapPeople(snap)
		for _, p := range m.people {
			m.options.People = append(m.options.People, villagemap.Person{At: villagemap.Tile{X: p.X, Y: p.Y}, Player: p.Player})
		}
	}
	if m.picture, err = m.village.Plan(m.options); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return m, false
	}
	return m, true
}

func (s *Server) handleVillageMap(w http.ResponseWriter, r *http.Request) {
	m, ok := s.readVillageMap(w, r)
	if !ok {
		return
	}
	land := m.village.Land()
	writeJSON(w, VillageMapDTO{
		ContractVersion: ContractVersion,
		Version:         m.village.Version(),
		Village:         m.name,
		MapW:            land.W,
		MapH:            land.H,
		FirstX:          land.X,
		FirstY:          land.Y,
		TileSize:        int(sim.TileSize),
		Picture:         m.picture,
		Names:           m.village.Names(),
		People:          m.people,
	})
}

func (s *Server) handleVillageMapPicture(w http.ResponseWriter, r *http.Request) {
	m, ok := s.readVillageMap(w, r)
	if !ok {
		return
	}
	file, err := s.villageMaps.PNG(r.Context(), m.village, m.options)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return // nobody waits for the answer
	}
	if err != nil {
		log.Printf("httpapi: village map: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to draw the map")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(file)))
	w.Header().Set("X-Map-Version", m.village.Version())
	if _, err := w.Write(file); err != nil {
		log.Printf("httpapi: write village map: %v", err)
	}
}

// villageMapOptions reads the choices from the query.
func villageMapOptions(q url.Values) (o villagemap.Options, people bool, err error) {
	number := func(name string) int {
		n, bad := strconv.Atoi(q.Get(name))
		if bad != nil && err == nil {
			err = errors.New(name + " must be a whole number")
		}
		return n
	}
	yes := func(name string) bool {
		if !q.Has(name) {
			return false
		}
		b, bad := strconv.ParseBool(q.Get(name))
		if bad != nil && err == nil {
			err = errors.New(name + " must be 1 or 0")
		}
		return b
	}
	if q.Has("x") || q.Has("y") || q.Has("w") || q.Has("h") {
		if !q.Has("x") || !q.Has("y") || !q.Has("w") || !q.Has("h") {
			return o, false, errors.New("a part of the map needs x, y, w and h")
		}
		o.Part = villagemap.Rect{X: number("x"), Y: number("y"), W: number("w"), H: number("h")}
		// Not left to the drawing: there a part of nothing at all is the whole map.
		if err == nil && (o.Part.W <= 0 || o.Part.H <= 0) {
			err = errors.New("w and h must be above 0")
		}
	}
	if q.Has("scale") {
		if o.Scale = number("scale"); err == nil && o.Scale < 1 {
			err = errors.New("scale must be 1 or more")
		}
	}
	o.Numbers, people = yes("numbers"), yes("people")
	return o, people, err
}

// villageMapPeople lists the players and villagers, by id. Animals and other figures
// that nobody plays are not people.
func villageMapPeople(snap *sim.Snapshot) []VillageMapPersonDTO {
	out := make([]VillageMapPersonDTO, 0, len(snap.Actors))
	for id, a := range snap.Actors {
		if a == nil || a.Kind == sim.KindDecorative {
			continue
		}
		out = append(out, VillageMapPersonDTO{
			ID: string(id), Name: a.DisplayName, Player: a.Kind == sim.KindPC, X: a.Pos.X, Y: a.Pos.Y,
		})
	}
	slices.SortFunc(out, func(a, b VillageMapPersonDTO) int { return cmp.Compare(a.ID, b.ID) })
	return out
}
