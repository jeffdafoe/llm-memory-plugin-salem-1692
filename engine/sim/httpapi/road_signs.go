package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// road_signs.go — LLM-1545. The signs that lead to other villages: the owner sets where one
// leads, and reads which villages there are.

// RoadSignDTO is what a sign says, on ObjectDTO and in the frame object_sign_changed.
type RoadSignDTO struct {
	Words   string         `json:"words"`
	LeadsTo []sim.SignRoad `json:"leads_to"`
}

func roadSignDTO(o *sim.VillageObject, known map[string]sim.KnownVillage) *RoadSignDTO {
	if !o.IsRoadSign() {
		return nil
	}
	return &RoadSignDTO{Words: sim.RoadSignWords(o, known), LeadsTo: sim.SignRoads(o, known)}
}

type objectSignChangedWireDTO struct {
	ID   string       `json:"id"`
	Sign *RoadSignDTO `json:"sign"` // null: an ordinary signpost again
}

type adminObjectLeadsToRequest struct {
	ObjectID string `json:"object_id"`
	// VillageIDs are the ids of /connections, in the order in which the sign names them. An empty
	// list makes it an ordinary signpost. Left out is an error, so that a slip in the name of
	// the field empties no sign.
	VillageIDs *[]string `json:"village_ids"`
	// Move takes the villages off another sign that leads there. Without it that is 409.
	Move bool `json:"move"`
}

type adminObjectLeadsToResponse struct {
	ID          string       `json:"id"`
	DisplayName string       `json:"display_name"`
	Sign        *RoadSignDTO `json:"sign"`
	// MovedFrom are the signs that led to one of these villages before.
	MovedFrom []string `json:"moved_from,omitempty"`
}

// handleAdminObjectSetLeadsTo sets the villages that a signpost leads to
// (sim.SetRoadSign). 400 for a bad body, 403 not an admin, 404 no such object, 409 with
// the other sign when one leads there already, 422 for something that is no signpost or no
// list of villages, and with the code unknown_village for one that the coordinator does not
// list.
func (s *Server) handleAdminObjectSetLeadsTo(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAdminBodyBytes))
	var req adminObjectLeadsToRequest
	if dec.Decode(&req) != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ObjectID == "" || req.VillageIDs == nil {
		writeError(w, http.StatusBadRequest, "object_id and village_ids are required")
		return
	}
	var known map[string]sim.KnownVillage
	res, err := s.world.SendContext(r.Context(), bridgeAdminCommand(r.Context(), user.Username, func(world *sim.World) (any, error) {
		out, err := sim.SetRoadSign(sim.VillageObjectID(req.ObjectID), *req.VillageIDs, req.Move, time.Now().UTC()).Fn(world)
		known = world.KnownVillages // never changed in place
		return out, err
	}))
	if err != nil {
		var elsewhere *sim.SignElsewhereError
		var unknown *sim.UnknownVillageError
		switch {
		case errors.As(err, &elsewhere):
			writeCoded(w, http.StatusConflict, map[string]any{
				"error": err.Error(), "code": "other_sign", "village_id": elsewhere.VillageID, "sign_id": string(elsewhere.SignID),
				"tile_x": elsewhere.At.X, "tile_y": elsewhere.At.Y,
			})
		case errors.As(err, &unknown):
			writeUnknownVillage(w, unknown)
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		case errors.Is(err, errAdminForbidden):
			writeError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, sim.ErrVillageObjectNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		default:
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		}
		return
	}
	out := res.(sim.SetRoadSignResult)
	dto := adminObjectLeadsToResponse{
		ID: string(out.ID), DisplayName: out.DisplayName,
		Sign: roadSignDTO(&sim.VillageObject{LeadsTo: out.LeadsTo}, known),
	}
	for _, id := range out.MovedFrom {
		dto.MovedFrom = append(dto.MovedFrom, string(id))
	}
	writeJSON(w, dto)
}

// writeCoded is an error with a code, for a client that does more than show the text.
func writeCoded(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// RoadsDTO is the answer of GET /api/village/roads and /umbilical/roads.
type RoadsDTO struct {
	ContractVersion int `json:"contract_version"`
	// Villages are the ones that a road or a sign leads to, by name. All that a sign can lead
	// to are in /connections.
	Villages []RoadVillageDTO `json:"villages"`
	Signs    []RoadSignRowDTO `json:"signs"`
}

// RoadVillageDTO is one other village. Open is what the signs say, OpenNow is if a journey
// could start in this moment: the signs follow a road by five minutes.
type RoadVillageDTO struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Open    bool   `json:"open"`
	OpenNow bool   `json:"open_now"`
	NoRoad  bool   `json:"no_road"` // there is no road yet, or no more
}

type RoadSignRowDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	TileX       int    `json:"tile_x"`
	TileY       int    `json:"tile_y"`
	// CannotClose says to the owner why nothing lies on this road while it is closed. Left out
	// when the road can be closed off.
	CannotClose string `json:"cannot_close,omitempty"`
	RoadSignDTO
}

func (s *Server) handleRoads(w http.ResponseWriter, _ *http.Request) {
	snap := s.world.Published()
	if snap == nil {
		writeError(w, http.StatusServiceUnavailable, "the village is not ready yet")
		return
	}
	out := RoadsDTO{ContractVersion: ContractVersion, Villages: []RoadVillageDTO{}, Signs: []RoadSignRowDTO{}}
	openNow := s.world.RoadsOpenNow()
	for id, v := range snap.KnownVillages {
		out.Villages = append(out.Villages, RoadVillageDTO{ID: id, Name: v.Name, Open: v.Open, OpenNow: openNow[id] && !v.IsOld(snap.Coordinator), NoRoad: v.NoRoad})
	}
	slices.SortFunc(out.Villages, func(a, b RoadVillageDTO) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	for _, o := range sim.RoadSigns(snap.VillageObjects) {
		at := o.Pos.Tile()
		out.Signs = append(out.Signs, RoadSignRowDTO{
			ID: string(o.ID), DisplayName: o.DisplayName, TileX: at.X, TileY: at.Y, CannotClose: snap.RoadCannotClose(o), RoadSignDTO: *roadSignDTO(o, snap.KnownVillages),
		})
	}
	writeJSON(w, out)
}

// writeBeyondTheEdge answers a walk to a tile off the map in words: what a road sign there
// says, or that there are only woods. code tells the client which of the two. It returns
// false, and writes nothing, in a village without a road sign.
func (s *Server) writeBeyondTheEdge(w http.ResponseWriter, x, y int) bool {
	snap := s.world.Published()
	if snap == nil {
		return false
	}
	code, words := snap.BeyondTheEdge(sim.TilePos{X: x, Y: y})
	if code == "" {
		return false
	}
	writeRoadWords(w, code, words)
	return true
}

// writeBehindClosedRoad answers a walk to a tile that lies behind a closed road, or on it, in
// the same way. It returns false, and writes nothing, for any other tile.
func (s *Server) writeBehindClosedRoad(w http.ResponseWriter, x, y int) bool {
	snap := s.world.Published()
	if snap == nil {
		return false
	}
	words := snap.BehindClosedRoad(sim.TilePos{X: x, Y: y})
	if words == "" {
		return false
	}
	writeRoadWords(w, sim.EdgeRoad, words)
	return true
}

func writeRoadWords(w http.ResponseWriter, code, words string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": words, "code": code})
}
