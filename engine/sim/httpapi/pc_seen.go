package httpapi

import (
	"net/http"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_seen.go — GET /api/village/pc/seen (LLM-1693): the ground that the caller's character has
// seen in this village. The page reads it once when it opens. While he walks it opens the dark
// by itself, by the rule of sim.InSight with this sight. A read of the published snapshot.

const pcSeenPath = "/api/village/pc/seen"

// pcSeenResponse names the land as GET /api/village/terrain does. It is the land of the record,
// which can be older than the land that the page has: a tile that is not in it is not seen.
type pcSeenResponse struct {
	FirstX int `json:"first_x"`
	FirstY int `json:"first_y"`
	MapW   int `json:"map_w"`
	MapH   int `json:"map_h"`
	Sight  int `json:"sight"`
	// Seen is one bit for each tile, row by row from the north-west, the lowest bit of a byte
	// first. Base64 on the wire.
	Seen []byte `json:"seen"`
}

func (s *Server) handlePCSeen(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	snap := s.world.Published()
	for _, a := range snap.Actors {
		if a.Kind != sim.KindPC || a.LoginUsername != user.Username || a.Seen == nil {
			continue
		}
		land := a.Seen.Area()
		writeJSON(w, pcSeenResponse{FirstX: land.X, FirstY: land.Y, MapW: land.W, MapH: land.H, Sight: snap.PlayerSight, Seen: a.Seen.Bits()})
		return
	}
	writeError(w, http.StatusNotFound, errPCNotFound.Error()) // no character, or he is away
}
