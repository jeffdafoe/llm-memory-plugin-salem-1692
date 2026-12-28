package httpapi

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_routes.go — the live NPC-route read (LLM-539):
//
//	/umbilical/npc-routes[?actor=] — every active NPCRoute: which stop, dwelling
//	                                 or walking, dwell timer armed or not, stops
//	                                 remaining.
//
// Named npc-routes, not routes, on purpose: UmbilicalManifestDTO already calls its
// HTTP-endpoint descriptors "routes", and POST /umbilical/route is the operator
// lever that force-dispatches one of these. A GET /umbilical/routes sitting one
// character from that, and reading like "list the umbilical's endpoints", would be
// two ways to be wrong at once.
//
// Why it exists. World.ActiveRoutes drives the town crier's tour, the washerwoman's
// laundry run, and the constable's rounds, and before this route it was visible from
// nowhere outside the engine process — not on the published snapshot, not on any
// handler. /agent reports the actor's in-flight MOVE target, which is the current
// walk leg, not the route: it says where he is walking, never which stop he is on or
// whether he is parked in a dwell.
//
// The cost of that was concrete. LLM-537 (a constable who stood in a smithy for 9+
// minutes after both parties said goodbye) had to be diagnosed entirely by inference
// — correlating /actions timestamps against /huddles last-activity stamps, then
// reading npc_route.go for a state that would produce that shape. route.Dwelling and
// the armed DwellTimer were never read directly, so the ticket shipped with its
// mechanism labelled "inferred" rather than observed. Three routes share this
// substrate and the constable rounds are the newest of them; this will not have been
// the last route-pacing bug.
//
// Read LIVE via SendContext, NOT the published snapshot — the same rationale
// /umbilical/huddles documents. NPCRoute is world-goroutine-owned by contract
// (see the field comments on sim.NPCRoute) and is deliberately NOT published:
// route state is transient and never persisted, so a snapshot field would add a
// publish-path clone for data only this route reads. The closure copies plain
// values out; no *NPCRoute or *Actor escapes to the HTTP goroutine.
//
// Gated by requireOperator and registered only when the umbilical is enabled, both
// inherited from the umbilicalRoutes() descriptor table like every other read.

// UmbilicalNPCRouteStopDTO is one stop on a route's itinerary. EnterStructureID
// distinguishes the two stop kinds the substrate resolves between: an ENTER stop
// (the carrier walks inside) versus a loiter/tile stop (he stands at WalkTo).
// Which one a business resolved to is itself diagnostic — a closed or locked
// business turns an enter stop into a loiter stop (routeStopEntersStructure), so a
// carrier standing outside a shop he normally enters is expected, not a bug.
type UmbilicalNPCRouteStopDTO struct {
	ObjectID string `json:"object_id"`
	// WalkToX / WalkToY is the stop's PATHING GOAL — the walkable tile the route
	// walks a carrier to. Same tile space as /agent's move_target_tile_x/y, so the
	// two reads correlate.
	WalkToX int `json:"walk_to_x"`
	WalkToY int `json:"walk_to_y"`
	// LoiterPinX / LoiterPinY is the object's OWN pin — the tile that means "this
	// place" — omitted when the object or its asset is missing. It is NOT the same
	// as WalkTo and the gap between them is diagnostic (LLM-550).
	//
	// buildRouteStops picks WalkTo for being walkable, so it sits off the pin
	// whenever the pin's tile cannot be stood on, while a carrier walking himself
	// there is parked around the PIN. Live at the PW Apothecary those were 2 tiles
	// apart: the constable stood squarely at the stall, every credit test measured
	// from WalkTo, and his round could never finish. Any stop whose two tiles differ
	// by more than LoiterAttributionTiles (1) is one where the route's tile and the
	// place have come apart — read them side by side before theorising.
	LoiterPinX *int `json:"loiter_pin_x,omitempty"`
	LoiterPinY *int `json:"loiter_pin_y,omitempty"`
	// NewState is the object state this stop flips the placement to on arrival
	// (the lamplighter lighting a lamp, the washerwoman hanging laundry). Empty
	// for stops that only visit — the constable changes nothing.
	NewState string `json:"new_state,omitempty"`
	// EnterStructureID is set iff this is an enter stop; empty means loiter.
	EnterStructureID string `json:"enter_structure_id,omitempty"`
	// Current marks the stop the route's cursor is on (StopIdx). Exactly one stop
	// carries it while the route is walking its itinerary; none do once the cursor
	// has run past the end (phase "returning").
	Current bool `json:"current"`
	// Visited reports that the carrier has actually CALLED AT this place on this
	// round, however he came to be there (LLM-548). For a beat route this is the
	// progress state — the cursor only hints at what the cue names next, so reading
	// StopIdx alone tells an operator almost nothing about how far along he is.
	// Always false for a decorative route, which visits its stops in cursor order
	// and never records them.
	Visited bool `json:"visited"`
}

// UmbilicalNPCRouteDTO is one active route on the wire.
type UmbilicalNPCRouteDTO struct {
	NPCID   string `json:"npc_id"`
	NPCName string `json:"npc_name,omitempty"`
	// Label is the route behavior: town_crier / washerwoman / lamplighter /
	// constable.
	Label string `json:"label"`
	// Phase is the route lifecycle: "active" (a dispatched route walking its
	// itinerary), "returning" (past the last stop, heading home/to post), or "beat"
	// (a volition carrier's circuit, which dispatches nothing — the engine holds
	// what he owes and he takes himself there; LLM-548). A beat is never "in
	// flight", so shift duty, the idle backstop and arrival encounters all treat
	// its carrier as routeless.
	Phase string `json:"phase"`
	// Gen is the route's install identity token, stamped from World.routeInstallSeq
	// at each StartNPCRoute. It disambiguates two routes of the same actor, which
	// StopIdx cannot — a fresh round starts on the same cursor the last one did — so
	// this is the number to compare across two reads to tell "still the same round"
	// from "he has been re-dispatched since".
	Gen uint64 `json:"gen"`
	// StopIdx is the cursor into Stops. It can equal StopCount once the itinerary
	// is done and the carrier is returning. For a BEAT it is only a hint about what
	// the cue names next, not progress — read UnvisitedCount for that.
	StopIdx   int `json:"stop_idx"`
	StopCount int `json:"stop_count"`
	// ArrivedAtCurrentStop is the ROUTE'S OWN dispatch condition for the cursor's
	// stop (sim.RouteStopArrived): inside the structure for an enter stop, standing
	// EXACTLY on WalkTo for a loiter stop. False when the cursor is past the end.
	//
	// Read it with ReachedCurrentStopOnFoot, not instead of it. This one is strict
	// tile equality, which is right for a walk the route dispatched (it aims the
	// actor at that exact tile) and routinely FALSE for a carrier who walked himself
	// there — his own move_to resolves to a visitor slot AROUND the loiter pin, so
	// he is visibly at the stop and not on its tile.
	ArrivedAtCurrentStop bool `json:"arrived_at_current_stop"`
	// ReachedCurrentStopOnFoot is the LOCATION answer (sim.ActorAtRouteStopPlace):
	// the same test for an enter stop, but for a loiter stop, whether he is at the
	// OBJECT'S OWN loiter pin — "standing at this place" as every other co-location
	// check in the engine means it, and measured from the place rather than from the
	// tile the route chose to path to (LLM-550).
	//
	// The two disagreeing is itself the signal, and has been a real bug shape twice
	// (LLM-530, LLM-531): a carrier who walked himself to the named stop reads
	// reached=true / arrived=false, and any route logic written against the strict
	// form silently fails for exactly the path it was built to serve.
	ReachedCurrentStopOnFoot bool `json:"reached_current_stop_on_foot"`
	// UnvisitedCount is how many stops are still owed a visit — the number the
	// perception cue speaks to the carrier ("six more places lie ahead"). Read it
	// against StopCount to see a beat's real progress; the cursor cannot give you
	// that, because a beat carrier walks his circuit in whatever order he likes and
	// the cursor only tracks what to name next (LLM-548).
	UnvisitedCount int `json:"unvisited_count"`
	// Authoring is the town crier's analogue of Dwelling: an off-world noticeboard
	// author call is in flight for the current stop.
	Authoring bool `json:"authoring"`
	// StaleRetries counts consecutive stale arrivals at the current stop — re-walk
	// attempts since the last clean visit. Climbing values mean the carrier keeps
	// being dispatched to a stop he never registers as reaching; at
	// maxStaleRouteRetries the route abandons.
	StaleRetries int `json:"stale_retries"`
	// HomeDestinationKind + the sibling id/tile are the flattened MoveDestination
	// the carrier walks to after the last stop (the constable's is his POST, not
	// his home). Kind disambiguates which sibling field is the real destination.
	HomeDestinationKind        string `json:"home_destination_kind"`
	HomeDestinationStructureID string `json:"home_destination_structure_id,omitempty"`
	HomeDestinationObjectID    string `json:"home_destination_object_id,omitempty"`
	HomeDestinationX           *int   `json:"home_destination_x,omitempty"`
	HomeDestinationY           *int   `json:"home_destination_y,omitempty"`

	Stops []UmbilicalNPCRouteStopDTO `json:"stops"`
}

// UmbilicalNPCRoutesDTO is the GET /api/village/umbilical/npc-routes response: every
// active route, sorted by actor id for a stable read.
type UmbilicalNPCRoutesDTO struct {
	ContractVersion int                    `json:"contract_version"`
	Now             time.Time              `json:"now"`
	Total           int                    `json:"total"`
	Routes          []UmbilicalNPCRouteDTO `json:"routes"`
}

// handleUmbilicalNPCRoutes serves every active NPC route. Optional `actor` query param
// filters to one carrier; an unknown actor yields an EMPTY list rather than a 404 —
// the /objects + /sell-through optional-filter posture, and the right one here since
// "this actor has no route right now" and "this actor does not exist" are both
// legitimately empty answers to "what is he routing?". Pure read.
func (s *Server) handleUmbilicalNPCRoutes(w http.ResponseWriter, r *http.Request) {
	actorFilter := sim.ActorID(r.URL.Query().Get("actor"))
	res, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		dto := UmbilicalNPCRoutesDTO{
			ContractVersion: ContractVersion,
			Now:             time.Now().UTC(),
			Routes:          make([]UmbilicalNPCRouteDTO, 0, len(world.ActiveRoutes)),
		}
		for id, route := range world.ActiveRoutes {
			if route == nil {
				continue
			}
			if actorFilter != "" && id != actorFilter {
				continue
			}
			dto.Routes = append(dto.Routes, umbilicalNPCRouteDTO(world, id, route))
		}
		dto.Total = len(dto.Routes)
		sort.Slice(dto.Routes, func(i, j int) bool { return dto.Routes[i].NPCID < dto.Routes[j].NPCID })
		return dto, nil
	}})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	dto, ok := res.(UmbilicalNPCRoutesDTO)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected routes result")
		return
	}
	writeJSON(w, dto)
}

// umbilicalNPCRouteDTO copies one live route into a value DTO. MUST run on the world
// goroutine (reads *NPCRoute + *Actor); no pointer escapes.
func umbilicalNPCRouteDTO(world *sim.World, id sim.ActorID, route *sim.NPCRoute) UmbilicalNPCRouteDTO {
	actor := world.Actors[id]
	dto := UmbilicalNPCRouteDTO{
		NPCID:          string(id),
		Label:          route.Label,
		Phase:          string(route.Phase),
		Gen:            route.Gen,
		StopIdx:        route.StopIdx,
		StopCount:      len(route.Stops),
		UnvisitedCount: sim.RouteUnvisitedCount(route),
		Authoring:      route.Authoring,
		StaleRetries:   route.StaleRetries,
		Stops:          make([]UmbilicalNPCRouteStopDTO, 0, len(route.Stops)),
	}
	if actor != nil {
		dto.NPCName = actor.DisplayName
	}
	for i, stop := range route.Stops {
		current := i == route.StopIdx
		dto.Stops = append(dto.Stops, UmbilicalNPCRouteStopDTO{
			ObjectID:         string(stop.ObjectID),
			WalkToX:          stop.WalkTo.X,
			WalkToY:          stop.WalkTo.Y,
			NewState:         stop.NewState,
			EnterStructureID: string(stop.EnterStructureID),
			Current:          current,
			Visited:          sim.RouteStopVisited(route, i),
		})
		if pin, ok := sim.ObjectLoiterPin(world.VillageObjects, world.Assets, stop.ObjectID); ok {
			px, py := pin.X, pin.Y
			last := &dto.Stops[len(dto.Stops)-1]
			last.LoiterPinX, last.LoiterPinY = &px, &py
		}
		if current && actor != nil {
			dto.ArrivedAtCurrentStop = sim.RouteStopArrived(actor, stop)
			dto.ReachedCurrentStopOnFoot = sim.ActorAtRouteStopPlace(world.VillageObjects, world.Assets, actor, stop)
		}
	}
	fillRouteHomeDestination(&dto, route.HomeDestination)
	return dto
}

// fillRouteHomeDestination flattens the route's home MoveDestination tagged union
// onto the DTO, mirroring how the deadlock log and /agent surface a destination:
// Kind names which sibling field carries the real target. The position is a *int
// pair so an unset destination reads absent rather than as tile (0,0), which is a
// real tile in the middle of the village.
func fillRouteHomeDestination(dto *UmbilicalNPCRouteDTO, dest sim.MoveDestination) {
	dto.HomeDestinationKind = string(dest.Kind)
	if dest.StructureID != nil {
		dto.HomeDestinationStructureID = string(*dest.StructureID)
	}
	if dest.ObjectID != nil {
		dto.HomeDestinationObjectID = string(*dest.ObjectID)
	}
	if dest.Position != nil {
		x, y := dest.Position.X, dest.Position.Y
		dto.HomeDestinationX, dto.HomeDestinationY = &x, &y
	}
}
