package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// village_connections.go — LLM-1626. What an owner needs to connect the village with another
// one: which villages there are, and how each connection stands. POST
// /admin/object/set-leads-to makes one and ends one.

// How the link to the coordinator is, in ConnectionsDTO.
const (
	linkLinked = "linked"
	linkNone   = "none"    // the village has no coordinator, or none that has let it in
	linkDown   = "down"    // there is one, and no connection to it now
	linkNoList = "no_list" // connected, and the coordinator has sent no list: it is an older one
)

// ConnectionsDTO is the answer of GET /api/village/connections and /umbilical/connections.
type ConnectionsDTO struct {
	ContractVersion int    `json:"contract_version"`
	Link            string `json:"link"`
	// Message is a sentence for the owner when something is wrong with the link, or with our
	// own village as the coordinator sees it. "" when all is well.
	Message string `json:"message,omitempty"`
	// Villages is what one can choose from, those that are online first. Null when there is
	// no list, which is not the same as an empty one.
	Villages []ListedVillageDTO `json:"villages"`
	// Connections has a village as soon as one of the two has a sign, or there is a road.
	Connections []ConnectionDTO `json:"connections"`
}

// The names come from other villages. They have the shape of a village name, and a page must
// show them as text all the same.

type ListedVillageDTO struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
	// Address is where the village is played, "" when that is not known.
	Address string `json:"address"`
}

type ConnectionDTO struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	State     string             `json:"state"` // sim.ConnectionConnected and so on
	Online    bool               `json:"online"`
	TheirSign bool               `json:"their_sign"`
	Sign      *ConnectionSignDTO `json:"sign"` // ours, or null
	Address   string             `json:"address"`
	// ListedName is what the village of an old sign is called now. Name is what the sign says.
	ListedName string `json:"listed_name,omitempty"`
}

type ConnectionSignDTO struct {
	ID    string `json:"id"`
	TileX int    `json:"tile_x"`
	TileY int    `json:"tile_y"`
}

type openOldRoadRequest struct {
	VillageID string `json:"village_id"`
	// Address is the one that the owner has seen.
	Address *string `json:"address"`
}

// handleOpenOldRoad is the owner's yes to a village behind an old sign (sim.OpenOldRoad).
func (s *Server) handleOpenOldRoad(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	var req openOldRoadRequest
	if !decodeAdminBody(w, r, &req) {
		return
	}
	if req.VillageID == "" || req.Address == nil {
		writeError(w, http.StatusBadRequest, "village_id and address are required")
		return
	}
	_, err := s.world.SendContext(r.Context(), bridgeAdminCommand(r.Context(), user.Username, func(world *sim.World) (any, error) {
		return sim.OpenOldRoad(req.VillageID, *req.Address, time.Now().UTC()).Fn(world)
	}))
	var unknown *sim.UnknownVillageError
	switch {
	case err == nil:
		s.handleConnections(w, r)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
	case errors.Is(err, errAdminForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.As(err, &unknown):
		writeUnknownVillage(w, unknown)
	case errors.Is(err, sim.ErrVillageChanged):
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "changed"})
	case errors.Is(err, sim.ErrNoRoadSign):
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "no_sign"})
	default:
		writeError(w, http.StatusInternalServerError, "the road cannot be opened again")
	}
}

func (s *Server) handleConnections(w http.ResponseWriter, _ *http.Request) {
	snap := s.world.Published()
	if snap == nil {
		writeError(w, http.StatusServiceUnavailable, "the village is not ready yet")
		return
	}
	out := ConnectionsDTO{ContractVersion: ContractVersion, Link: linkNone, Connections: []ConnectionDTO{}}
	linked := false
	switch m := s.villageLink.Membership(); m.State {
	case villagelink.None:
		out.Message = "This village has no coordinator, so it cannot be connected with other villages."
	default: // it asks, or its coordinator does not let it in
		out.Message = s.coordinatorDTO().Message
	case villagelink.Leaving:
		out.Message = s.coordinatorDTO().Message
		out.Link = linkDown
	case villagelink.Joined:
		status, _ := s.villageLink.Status()
		linked = status.Linked
		switch {
		case !linked:
			out.Link = linkDown
			out.Message = "This village has no connection to the coordinator now, so nobody can say which other villages there are."
			// What the coordinator says itself is written for an owner. Other failures are for an
			// operator, in /umbilical/village-link.
			if f := status.LastFailure; f != nil && f.Refused != "" {
				out.Message += " " + coordinatorSays(f.Message)
			}
		case status.Insane != nil:
			out.Link = linkLinked
			out.Message = "All roads of this village are impassable. " + coordinatorSays(status.Insane.Message)
		default:
			out.Link = linkLinked
		}
	}
	list := s.world.VillageList() // one for both parts of the answer
	if linked {
		if list != nil {
			out.Villages = []ListedVillageDTO{}
			for _, v := range list.Sorted() {
				out.Villages = append(out.Villages, ListedVillageDTO{ID: v.VillageID, Name: v.Name, Online: v.Online, Address: v.Address})
			}
		} else {
			out.Link = linkNoList
			if out.Message == "" {
				out.Message = "The coordinator has not sent the list of the villages."
			}
		}
	}
	for _, c := range s.world.VillageConnections(snap, list, linked) {
		dto := ConnectionDTO{ID: c.VillageID, Name: c.Name, State: c.State, Online: c.Online, TheirSign: c.TheirSign, Address: c.Address, ListedName: c.ListedName}
		if c.Sign != nil {
			at := c.Sign.Pos.Tile()
			dto.Sign = &ConnectionSignDTO{ID: string(c.Sign.ID), TileX: at.X, TileY: at.Y}
		}
		out.Connections = append(out.Connections, dto)
	}
	writeJSON(w, out)
}

// coordinatorSays marks a text of the coordinator as its own. It can be somebody else's, and may
// say anything. The link has cut the text and taken out what cannot be printed (LLM-1638).
func coordinatorSays(text string) string { return "The coordinator says: " + text }

// writeUnknownVillage is the answer to a sign that is to lead to a village that is not there.
func writeUnknownVillage(w http.ResponseWriter, err *sim.UnknownVillageError) {
	writeCoded(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "code": "unknown_village", "village_id": err.VillageID})
}
