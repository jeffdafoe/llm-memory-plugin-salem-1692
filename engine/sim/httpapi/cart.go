package httpapi

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cart.go — LLM-1578, LLM-1582. The carts as the client reads them, and the operator's
// routes to put one in the village and send it somewhere:
//
//	POST /umbilical/cart/place   {id, kind, x, y, facing, owner_id, load}   (sim.PlaceCart)
//	POST /umbilical/cart/remove  {id}                                       (sim.RemoveCart)
//	POST /umbilical/cart/load    {id, load}                                 (sim.LoadCart)
//	POST /umbilical/cart/round   {id}                                       (sim.SendCartRound)
//	POST /umbilical/cart/drive   {id, actor_id, object_id | x and y}        (sim.DriveCart)

// cartDTO is a cart on the map. x, y is the north-west tile of the 2x2 block its
// team stands on, in the grid's tiles like an AgentDTO's.
type cartDTO struct {
	ID     string         `json:"id"`
	Kind   string         `json:"kind"`
	X      int            `json:"x"`
	Y      int            `json:"y"`
	Facing string         `json:"facing"`
	Driver string         `json:"driver,omitempty"`
	Load   map[string]int `json:"load,omitempty"`
	// Post is the hitching post that the team is tied to.
	Post string `json:"post,omitempty"`
	// Unhitched: the cart stands without its team, for the night.
	Unhitched bool `json:"unhitched,omitempty"`
	// Trail is the way it came, oldest block first, on the world read only: a client that
	// comes when the cart has just turned draws it as the others see it.
	Trail []tilePointDTO `json:"trail,omitempty"`
}

// cartsOnLoad is the carts as the world read has them, by id.
func cartsOnLoad(carts map[sim.CartID]*sim.Cart) []*cartDTO {
	out := make([]*cartDTO, 0, len(carts))
	for _, id := range slices.Sorted(maps.Keys(carts)) {
		dto := cartToDTO(carts[id])
		for _, p := range carts[id].Trail() {
			dto.Trail = append(dto.Trail, tilePointDTO{X: p.X, Y: p.Y})
		}
		out = append(out, dto)
	}
	return out
}

func cartToDTO(c *sim.Cart) *cartDTO {
	if c == nil {
		return nil
	}
	return &cartDTO{ID: string(c.ID), Kind: string(c.Kind), X: c.At.X, Y: c.At.Y, Facing: c.Facing, Driver: string(c.Driver), Load: c.Load, Post: string(c.Post), Unhitched: c.Unhitched}
}

// cartChangedWireDTO is the cart_changed frame; cart is null when the village does not
// have it any more.
type cartChangedWireDTO struct {
	ID   string   `json:"id"`
	Cart *cartDTO `json:"cart"`
}

type cartPlaceRequest struct {
	ID      string         `json:"id"`
	Kind    string         `json:"kind"`
	X       *int           `json:"x"`
	Y       *int           `json:"y"`
	Facing  string         `json:"facing"`
	OwnerID string         `json:"owner_id"`
	Load    map[string]int `json:"load"`
	// Home makes the spot the one where the cart belongs: a yard's cart, which goes out
	// on a round (sim/cart_round.go).
	Home bool `json:"home"`
}

func (s *Server) handleUmbilicalCartPlace(w http.ResponseWriter, r *http.Request) {
	var req cartPlaceRequest
	if !s.cartRequest(w, r, &req, "cart.place") {
		return
	}
	if req.ID == "" || req.X == nil || req.Y == nil {
		writeError(w, http.StatusBadRequest, "id, x and y are required")
		return
	}
	cart := sim.Cart{
		ID: sim.CartID(req.ID), Kind: sim.CartKind(req.Kind), Owner: sim.ActorID(req.OwnerID),
		At: sim.Position{X: *req.X, Y: *req.Y}, Facing: req.Facing, Load: req.Load,
	}
	if req.Home {
		cart.Home = &sim.CartStand{At: cart.At, Facing: cart.Facing}
	}
	s.sendCart(w, r, req.ID, sim.PlaceCart(cart, time.Now().UTC()))
}

type cartRemoveRequest struct {
	ID string `json:"id"`
}

// handleUmbilicalCartRound sends a yard's cart out on its round (sim.SendCartRound).
func (s *Server) handleUmbilicalCartRound(w http.ResponseWriter, r *http.Request) {
	var req cartRemoveRequest
	if !s.cartRequest(w, r, &req, "cart.round") {
		return
	}
	s.sendCart(w, r, req.ID, sim.SendCartRound(sim.CartID(req.ID), time.Now().UTC()))
}

func (s *Server) handleUmbilicalCartRemove(w http.ResponseWriter, r *http.Request) {
	var req cartRemoveRequest
	if !s.cartRequest(w, r, &req, "cart.remove") {
		return
	}
	s.sendCart(w, r, req.ID, sim.RemoveCart(sim.CartID(req.ID), time.Now().UTC()))
}

type cartLoadRequest struct {
	ID   string         `json:"id"`
	Load map[string]int `json:"load"`
}

func (s *Server) handleUmbilicalCartLoad(w http.ResponseWriter, r *http.Request) {
	var req cartLoadRequest
	if !s.cartRequest(w, r, &req, "cart.load") {
		return
	}
	s.sendCart(w, r, req.ID, sim.LoadCart(sim.CartID(req.ID), req.Load, time.Now().UTC()))
}

type cartDriveRequest struct {
	ID       string `json:"id"`
	ActorID  string `json:"actor_id"`
	ObjectID string `json:"object_id"`
	X        *int   `json:"x"`
	Y        *int   `json:"y"`
}

// cartDriveResponse says how far it goes and where it will stand. touches is how
// many blocked tiles the way goes over: more than 0 when there is no clear one.
type cartDriveResponse struct {
	Tiles   int `json:"tiles"`
	StopX   int `json:"stop_x"`
	StopY   int `json:"stop_y"`
	Touches int `json:"touches"`
}

func (s *Server) handleUmbilicalCartDrive(w http.ResponseWriter, r *http.Request) {
	var req cartDriveRequest
	if !s.cartRequest(w, r, &req, "cart.drive") {
		return
	}
	atTile := req.X != nil && req.Y != nil
	if req.ID == "" || req.ActorID == "" || (req.ObjectID == "") == !atTile {
		writeError(w, http.StatusBadRequest, "give id and actor_id, and object_id or else x and y")
		return
	}
	now, id := time.Now().UTC(), sim.CartID(req.ID)
	if atTile {
		s.sendCart(w, r, req.ID, sim.DriveCart(sim.ActorID(req.ActorID), id, sim.Position{X: *req.X, Y: *req.Y}, now))
		return
	}
	s.sendCart(w, r, req.ID, sim.DriveCartToObject(sim.ActorID(req.ActorID), id, sim.VillageObjectID(req.ObjectID), now))
}

// cartRequest does what every one of these routes begins with: the operator, the
// body and the audit line. False: the answer is written.
func (s *Server) cartRequest(w http.ResponseWriter, r *http.Request, req any, action string) bool {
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

func (s *Server) sendCart(w http.ResponseWriter, r *http.Request, id string, cmd sim.Command) {
	res, err := s.world.SendContext(r.Context(), cmd)
	switch {
	case err == nil:
	case errors.Is(err, sim.ErrActorNotFound), errors.Is(err, sim.ErrVillageObjectNotFound):
		writeError(w, http.StatusNotFound, err.Error())
		return
	case errors.Is(err, sim.ErrCartFacing), errors.Is(err, sim.ErrCartLoad), errors.Is(err, sim.ErrCartKind):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, sim.ErrNoCart), errors.Is(err, sim.ErrCartOut), errors.Is(err, sim.ErrCartNoWay), errors.Is(err, sim.ErrCartNoRoom),
		errors.Is(err, sim.ErrCartNoYard), errors.Is(err, sim.ErrCartNoLoads),
		errors.Is(err, sim.ErrCartTooFar), errors.Is(err, sim.ErrCartNotTheirs), errors.Is(err, sim.ErrCannotDriveNow):
		writeError(w, http.StatusConflict, err.Error())
		return
	default:
		if r.Context().Err() == nil {
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	switch out := res.(type) {
	case sim.CartTrip:
		writeJSON(w, cartDriveResponse{Tiles: out.Tiles, StopX: out.Stop.X, StopY: out.Stop.Y, Touches: out.Touches})
	case *sim.Cart:
		writeJSON(w, cartChangedWireDTO{ID: id, Cart: cartToDTO(out)})
	default:
		writeJSON(w, cartChangedWireDTO{ID: id})
	}
}
