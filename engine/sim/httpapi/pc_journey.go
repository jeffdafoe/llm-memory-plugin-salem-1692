package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_journey.go — LLM-1552: a player goes to another village and comes home.
//
//	GET  pc/journey/plan?village_id=  what he would take, or why he cannot go
//	POST pc/journey/start {village_id}
//	POST pc/journey/door              the address with a code that lets his browser in there
//	POST pc/journey/return            come home, asked at home
//	POST pc/journey/home              go home, asked in the other village at the sign
//
// Without a coordinator there is no road, and they say so. A refusal has a code
// for the client, and words for the player.

const (
	// doorPatience is how long the other village has to answer that it knows a code.
	doorPatience = 10 * time.Second
	// pcDoorRateMax is how many codes a player can ask for in a minute.
	pcDoorRateMax = 10
)

// journeyRefusals is what each refusal is for the client. Its words are for the player.
var journeyRefusals = []struct {
	err    error
	status int
	code   string
}{
	{sim.ErrPCNotFound, http.StatusNotFound, "no_character"},
	{sim.ErrBeginsAtHome, http.StatusForbidden, "guest"},
	{sim.ErrPlayerAway, http.StatusConflict, "away"},
	{sim.ErrNoRoadSign, http.StatusUnprocessableEntity, "no_road"},
	{sim.ErrNoRoadYet, http.StatusUnprocessableEntity, "no_road"},
	{sim.ErrRoadImpassable, http.StatusUnprocessableEntity, "impassable"},
	{sim.ErrNotAtSign, http.StatusUnprocessableEntity, "not_at_sign"},
	{sim.ErrNoTerms, http.StatusServiceUnavailable, "try_again"},
	{sim.ErrTakesNoPlayers, http.StatusUnprocessableEntity, "no_players"},
	{sim.ErrNoVillageTakes, http.StatusUnprocessableEntity, "name"},
	{sim.ErrEnoughForToday, http.StatusUnprocessableEntity, "enough_today"},
	{sim.ErrNotAway, http.StatusConflict, "not_away"},
	{sim.ErrNotThereYet, http.StatusServiceUnavailable, "on_the_way"},
	{sim.ErrCalledHome, http.StatusConflict, "coming_home"},
	{sim.ErrNoAddress, http.StatusServiceUnavailable, "no_address"},
	{sim.ErrNotAGuest, http.StatusConflict, "not_a_guest"},
}

func writeJourneyError(w http.ResponseWriter, err error) {
	var kept sim.ErrCannotGo
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return
	case errors.As(err, &kept):
		writeCoded(w, http.StatusConflict, map[string]any{"error": "You cannot go now: " + kept.Reason, "code": "kept"})
		return
	}
	for _, r := range journeyRefusals {
		if errors.Is(err, r.err) {
			writeCoded(w, r.status, map[string]any{"error": err.Error(), "code": r.code})
			return
		}
	}
	writeError(w, http.StatusInternalServerError, "the journey failed")
}

// goodsDTO is some of one good.
type goodsDTO struct {
	ItemKind     string `json:"item_kind"`
	DisplayLabel string `json:"display_label"`
	Quantity     int    `json:"quantity"`
}

func goodsToWire(snap *sim.Snapshot, goods []sim.ActorInventoryRow) []goodsDTO {
	out := make([]goodsDTO, 0, len(goods))
	for _, g := range goods {
		label := g.ItemKind
		if def := snap.ItemKinds[sim.ItemKind(g.ItemKind)]; def != nil {
			label = cmp.Or(def.DisplayLabel, label)
		}
		out = append(out, goodsDTO{ItemKind: g.ItemKind, DisplayLabel: label, Quantity: g.Quantity})
	}
	return out
}

// journeyPlanDTO is what he takes and what stays at home, on plan and start.
type journeyPlanDTO struct {
	VillageID string     `json:"village_id"`
	Village   string     `json:"village"`
	Coins     int        `json:"coins"`
	Goods     []goodsDTO `json:"goods"`
	StayCoins int        `json:"stay_coins"`
	Stay      []goodsDTO `json:"stay"`
}

type journeyVillageRequest struct {
	VillageID string `json:"village_id"`
}

func (s *Server) answerPlan(w http.ResponseWriter, r *http.Request, villageID string, command func(login, villageID string, now time.Time) sim.Command) bool {
	id, err := sim.ParseVillageID(villageID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "village_id must be the id of a village")
		return false
	}
	res, err := s.world.SendContext(r.Context(), command(userFromContext(r.Context()).Username, id, time.Now()))
	if err != nil {
		writeJourneyError(w, err)
		return false
	}
	plan, snap := res.(sim.JourneyPlan), s.world.Published()
	writeJSON(w, journeyPlanDTO{
		VillageID: plan.VillageID, Village: plan.VillageName, Coins: plan.Coins, Goods: goodsToWire(snap, plan.Goods),
		StayCoins: plan.StayCoins, Stay: goodsToWire(snap, plan.Stay),
	})
	return true
}

func (s *Server) handlePCJourneyPlan(w http.ResponseWriter, r *http.Request) {
	s.answerPlan(w, r, r.URL.Query().Get("village_id"), sim.PlanPlayerJourney)
}

func (s *Server) handlePCJourneyStart(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	var req journeyVillageRequest
	if dec.Decode(&req) != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if s.answerPlan(w, r, req.VillageID, sim.StartPlayerJourney) {
		s.hurry() // he waits for the save and for the other village
	}
}

// handlePCJourneyDoor makes a door code, waits until the other village knows its hash, and
// answers with the address. The code is behind the "#", which a browser sends to nobody.
func (s *Server) handlePCJourneyDoor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	code := sim.NewSecret()
	res, err := s.world.SendContext(r.Context(), sim.AskDoor(userFromContext(r.Context()).Username, sim.SecretHash(code), time.Now()))
	if err != nil {
		writeJourneyError(w, err)
		return
	}
	s.hurry()
	door := res.(sim.Doorway)
	late := time.NewTimer(s.doorPatience)
	defer late.Stop()
	select {
	case <-door.Opened:
		writeJSON(w, map[string]any{"address": door.Address + "/#door=" + code, "good_for_seconds": int((sim.DoorTime - s.doorPatience).Seconds())})
	case <-late.C:
		writeCoded(w, http.StatusServiceUnavailable, map[string]any{"error": "The other village does not answer. Try again in a moment.", "code": "no_answer"})
	case <-r.Context().Done():
	}
}

// handlePCJourneyReturn calls him home from his own village.
func (s *Server) handlePCJourneyReturn(w http.ResponseWriter, r *http.Request) {
	res, err := s.world.SendContext(r.Context(), sim.CallPlayerHome(userFromContext(r.Context()).Username, time.Now()))
	if err != nil {
		writeJourneyError(w, err)
		return
	}
	s.hurry()
	person, _ := res.(sim.AwayPerson)
	writeJSON(w, map[string]any{"home": !person.CalledHome})
}

// handlePCJourneyHome lets a guest go home, at the sign for his village. His visit is over
// with this answer, and his cookie too.
func (s *Server) handlePCJourneyHome(w http.ResponseWriter, r *http.Request) {
	res, err := s.world.SendContext(r.Context(), sim.GoHome(userFromContext(r.Context()).Username, time.Now()))
	if err != nil {
		writeJourneyError(w, err)
		return
	}
	s.hurry()
	setGuestCookie(w, "")
	home, _ := res.(*sim.GuestMark)
	writeJSON(w, map[string]any{"village": home.VillageName, "address": s.world.VillageAddress(home.VillageID)})
}

// pcAwayDTO is on pc/me of a player who is in another village: exists is false then, and this
// says why.
type pcAwayDTO struct {
	VillageID string `json:"village_id"`
	Village   string `json:"village"`
	// State is "on_the_way" (the other village has not said yet that he is there), "there" or
	// "coming_home" (he has been called).
	State string    `json:"state"`
	Since time.Time `json:"since"`
	// RoadOpen: a door code can be had, and he can be called. When the road is impassable for
	// 15 minutes, pc/journey/return brings him home at once.
	RoadOpen bool `json:"road_open"`
}

// journeyEndDTO is on pc/me for an hour after a journey: how it ended.
type journeyEndDTO struct {
	At      time.Time `json:"at"`
	Village string    `json:"village"`
	How     string    `json:"how"` // sim.EndBack, EndRefused, EndSilent
	Reason  string    `json:"reason,omitempty"`
	Fog     bool      `json:"fog,omitempty"` // he was called, and a fog has brought him
	Message string    `json:"message"`
	// What he had and could not bring home.
	LostCoins int        `json:"lost_coins,omitempty"`
	Lost      []goodsDTO `json:"lost,omitempty"`
	MoreLost  bool       `json:"more_lost,omitempty"` // and goods that this village has no name for
	Kept      int        `json:"kept,omitempty"`      // how many kinds wait for him
}

// refusedInWords is why another village did not let him in, by sim.Refused....
var refusedInWords = map[string]string{
	sim.RefusedFull:     "It has as many guests as it can take.",
	sim.RefusedToday:    "Too many guests have come there today.",
	sim.RefusedTooMuch:  "You had more with you than it lets in.",
	sim.RefusedName:     "Somebody of your name is there already.",
	sim.RefusedLogin:    "A guest with your login is there already.",
	sim.RefusedNoPlace:  "There is no way into the village.",
	sim.RefusedNoPerson: "It did not understand who you are.",
	sim.RefusedLeaving:  "Its roads are being closed, and it takes in nobody any more.",
}

// journeyOf puts on pc/me where a player is who is not here, and how his last journey ended.
func (s *Server) journeyOf(resp *pcMeResponse, snap *sim.Snapshot, login string, pcID sim.ActorID) {
	for _, p := range snap.Away {
		if p.Login != login || p.Status != sim.AwayTraveling || p.Trip == nil {
			continue
		}
		pcID = p.ID
		resp.ActorID, resp.CharacterName = string(p.ID), p.DisplayName
		resp.Away = &pcAwayDTO{VillageID: p.Trip.VillageID, Village: p.Trip.VillageName, State: "on_the_way", Since: p.Since.UTC(),
			RoadOpen: s.world.RoadsOpenNow()[p.Trip.VillageID]}
		switch {
		case p.CalledHome:
			resp.Away.State = "coming_home"
		case p.There:
			resp.Away.State = "there"
		}
	}
	end, ok := snap.JourneyEnds[pcID]
	if !ok || pcID == "" {
		return
	}
	dto := &journeyEndDTO{At: end.At, Village: end.VillageName, How: end.How, Reason: end.Reason, Fog: end.Fog, LostCoins: end.LostCoins, Lost: goodsToWire(snap, end.Lost), MoreLost: end.MoreLost, Kept: end.Kept}
	switch end.How {
	case sim.EndRefused:
		dto.Message = end.VillageName + " did not let you in. " + refusedInWords[end.Reason]
	case sim.EndSilent:
		dto.Message = "There was no word from " + end.VillageName + ", and you are home with what it last told of you."
	default:
		dto.Message = "You are home from " + end.VillageName + "."
	}
	if end.Fog {
		dto.Message = "The fog lifts, and you stand at the road at home. " + dto.Message
	}
	if end.LostCoins > 0 || len(end.Lost) > 0 || end.MoreLost {
		dto.Message += " Not all that you had with you could come home."
	}
	if end.Kept > 0 {
		dto.Message += " Nobody here has a name yet for some of what you brought. It is put away for you, and you have it as soon as they do."
	}
	resp.JourneyEnd = dto
}
