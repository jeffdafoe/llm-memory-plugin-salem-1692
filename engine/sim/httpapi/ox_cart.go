package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// ox_cart.go — LLM-1578. The ox cart as the client reads it, and the operator's
// routes to put it in the village and send it somewhere:
//
//	POST /umbilical/ox-cart/place   {x, y, facing}                  (sim.PlaceOxCart)
//	POST /umbilical/ox-cart/remove  {}                              (sim.RemoveOxCart)
//	POST /umbilical/ox-cart/load    {wood, boards}                  (sim.LoadOxCart)
//	POST /umbilical/ox-cart/drive   {actor_id, object_id | x and y} (sim.DriveOxCart)

// oxCartDTO is the cart on the map. x, y is the north-west tile of the 2x2 block its
// team stands on, in the grid's tiles like an AgentDTO's.
type oxCartDTO struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Facing string `json:"facing"`
	Driver string `json:"driver,omitempty"`
	Wood   int    `json:"wood"`
	Boards int    `json:"boards"`
	// Trail is the way it came, oldest block first, on the world read only: a client that
	// comes when the cart has just turned draws it as the others see it.
	Trail []tilePointDTO `json:"trail,omitempty"`
}

// oxCartOnLoad is the cart as the world read has it.
func oxCartOnLoad(c *sim.OxCart) *oxCartDTO {
	dto := oxCartToDTO(c)
	if dto != nil {
		for _, p := range c.Trail() {
			dto.Trail = append(dto.Trail, tilePointDTO{X: p.X, Y: p.Y})
		}
	}
	return dto
}

func oxCartToDTO(c *sim.OxCart) *oxCartDTO {
	if c == nil {
		return nil
	}
	return &oxCartDTO{X: c.At.X, Y: c.At.Y, Facing: c.Facing, Driver: string(c.Driver), Wood: c.Wood, Boards: c.Boards}
}

// oxCartChangedWireDTO is the ox_cart_changed frame; ox_cart is null when the village
// has no cart any more.
type oxCartChangedWireDTO struct {
	OxCart *oxCartDTO `json:"ox_cart"`
}

type oxCartPlaceRequest struct {
	X      *int   `json:"x"`
	Y      *int   `json:"y"`
	Facing string `json:"facing"`
}

func (s *Server) handleUmbilicalOxCartPlace(w http.ResponseWriter, r *http.Request) {
	var req oxCartPlaceRequest
	if !s.oxCartRequest(w, r, &req, "ox-cart.place") {
		return
	}
	if req.X == nil || req.Y == nil {
		writeError(w, http.StatusBadRequest, "x and y are required")
		return
	}
	s.sendOxCart(w, r, sim.PlaceOxCart(sim.Position{X: *req.X, Y: *req.Y}, req.Facing, time.Now().UTC()))
}

func (s *Server) handleUmbilicalOxCartRemove(w http.ResponseWriter, r *http.Request) {
	var req struct{}
	if !s.oxCartRequest(w, r, &req, "ox-cart.remove") {
		return
	}
	s.sendOxCart(w, r, sim.RemoveOxCart(time.Now().UTC()))
}

type oxCartLoadRequest struct {
	Wood   int `json:"wood"`
	Boards int `json:"boards"`
}

func (s *Server) handleUmbilicalOxCartLoad(w http.ResponseWriter, r *http.Request) {
	var req oxCartLoadRequest
	if !s.oxCartRequest(w, r, &req, "ox-cart.load") {
		return
	}
	s.sendOxCart(w, r, sim.LoadOxCart(req.Wood, req.Boards, time.Now().UTC()))
}

type oxCartDriveRequest struct {
	ActorID  string `json:"actor_id"`
	ObjectID string `json:"object_id"`
	X        *int   `json:"x"`
	Y        *int   `json:"y"`
}

// oxCartDriveResponse says how far it goes and where it will stand. touches is how
// many blocked tiles the way goes over: more than 0 when there is no clear one.
type oxCartDriveResponse struct {
	Tiles   int `json:"tiles"`
	StopX   int `json:"stop_x"`
	StopY   int `json:"stop_y"`
	Touches int `json:"touches"`
}

func (s *Server) handleUmbilicalOxCartDrive(w http.ResponseWriter, r *http.Request) {
	var req oxCartDriveRequest
	if !s.oxCartRequest(w, r, &req, "ox-cart.drive") {
		return
	}
	atTile := req.X != nil && req.Y != nil
	if req.ActorID == "" || (req.ObjectID == "") == !atTile {
		writeError(w, http.StatusBadRequest, "give actor_id, and object_id or else x and y")
		return
	}
	now := time.Now().UTC()
	if atTile {
		s.sendOxCart(w, r, sim.DriveOxCart(sim.ActorID(req.ActorID), sim.Position{X: *req.X, Y: *req.Y}, now))
		return
	}
	s.sendOxCart(w, r, sim.DriveOxCartToObject(sim.ActorID(req.ActorID), sim.VillageObjectID(req.ObjectID), now))
}

// oxCartRequest does what every one of these routes begins with: the operator, the
// body and the audit line. False: the answer is written.
func (s *Server) oxCartRequest(w http.ResponseWriter, r *http.Request, req any, action string) bool {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return false
	}
	if !decodeUmbilicalBody(w, r, req) {
		return false
	}
	auditUmbilical(user.Username, action, fmt.Sprintf("%+v", req))
	return true
}

func (s *Server) sendOxCart(w http.ResponseWriter, r *http.Request, cmd sim.Command) {
	res, err := s.world.SendContext(r.Context(), cmd)
	switch {
	case err == nil:
	case errors.Is(err, sim.ErrActorNotFound), errors.Is(err, sim.ErrVillageObjectNotFound):
		writeError(w, http.StatusNotFound, err.Error())
		return
	case errors.Is(err, sim.ErrOxCartFacing), errors.Is(err, sim.ErrOxCartLoad):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, sim.ErrNoOxCart), errors.Is(err, sim.ErrOxCartOut), errors.Is(err, sim.ErrOxCartNoWay), errors.Is(err, sim.ErrOxCartNoRoom),
		errors.Is(err, sim.ErrOxCartTooFar), errors.Is(err, sim.ErrCannotDriveNow):
		writeError(w, http.StatusConflict, err.Error())
		return
	default:
		if r.Context().Err() == nil {
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	switch out := res.(type) {
	case sim.OxCartTrip:
		writeJSON(w, oxCartDriveResponse{Tiles: out.Tiles, StopX: out.Stop.X, StopY: out.Stop.Y, Touches: out.Touches})
	case *sim.OxCart:
		writeJSON(w, oxCartChangedWireDTO{OxCart: oxCartToDTO(out)})
	default:
		writeJSON(w, oxCartChangedWireDTO{})
	}
}
