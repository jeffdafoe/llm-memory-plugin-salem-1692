package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// guest_login.go — LLM-1552: the login of a player who visits from another village.
//
// He has no session of llm-memory here, and his password is not for us. His browser comes with
// a door code of his own village (sim/guest_door.go) and gets a cookie of this one. The cookie
// is looked up in the published snapshot at each request, and is never sent to llm-memory. So
// it is good exactly as long as he is a guest here, and nothing has to end it.
//
// All of this is there in every village (SetTravel). Without a coordinator no code and no cookie
// is good, because nobody comes.

// guestCookie holds the session of a guest. The prefix makes the browser refuse one that
// another host has set.
const guestCookie = "__Host-salem_guest"

// guestToken marks a token as a guest's, for guestAuth. No header can bring such a token:
// tokenOf takes it from the cookie only.
const guestToken = "guest:"

// SetTravel lets players come from other villages and go to them. hurry makes the engine say
// at once what the journeys have to say. saveVillage makes a checkpoint, and returns when it is
// there. Call it before Handler, also in a village without a coordinator: it can lose one while
// a player is away, and he must be able to call himself home (LLM-1638).
func (s *Server) SetTravel(hurry func(), saveVillage func(ctx context.Context) error) {
	s.hurry, s.saveVillage = hurry, saveVillage
	s.auth = guestAuth{world: s.world, others: s.auth}
}

// guestAuth knows the sessions of guests, and leaves all others to the usual Authenticator.
type guestAuth struct {
	world  *sim.World
	others Authenticator
}

// Verify says "guest_over" of a guest whose visit has ended, and "held" of one who is not in
// the village now, because his home does not say that he may be. Then it also says who he is.
func (g guestAuth) Verify(token string) VerifyResult {
	secret, isGuest := strings.CutPrefix(token, guestToken)
	if !isGuest {
		return g.others.Verify(token)
	}
	session, ok := g.session(secret)
	if !ok {
		res := VerifyResult{Reason: "guest_over"}
		// He may have gone since the look above. The other way round is not possible.
		if snap := g.world.Published(); snap != nil && sim.IsSecret(secret) {
			if gone, ok := snap.GuestsGone[sim.SecretHash(secret)]; ok {
				res.Gone = &gone
			}
		}
		return res
	}
	user := &AuthUser{Username: session.Login, Realms: []string{authRealm}, SessionKind: "guest"} // no permissions
	if session.Held {
		return VerifyResult{Reason: "held", User: user}
	}
	return VerifyResult{Valid: true, User: user}
}

// writeGuestGone is the answer to a player whose visit is over, and whose page may have missed that:
// where he is now.
func (s *Server) writeGuestGone(w http.ResponseWriter, g sim.GuestGone) {
	setGuestCookie(w, "")
	writeCoded(w, http.StatusUnauthorized, map[string]any{"error": "your visit here is over", "code": "guest_over", "village": g.Village, "address": s.world.VillageAddress(g.VillageID)})
}

func (g guestAuth) session(secret string) (sim.GuestSession, bool) {
	snap := g.world.Published()
	if snap == nil || !sim.IsSecret(secret) {
		return sim.GuestSession{}, false
	}
	session, ok := snap.GuestSessions[sim.SecretHash(secret)]
	return session, ok
}

// tokenOf is the token of a request. The cookie of a guest goes before another login of the
// same browser: he has come to visit. When the visit is over the cookie is deleted.
func (s *Server) tokenOf(r *http.Request) string {
	if s.hurry != nil && r.Header.Get("Authorization") == "" {
		if c, err := r.Cookie(guestCookie); err == nil && fromOwnPage(r) {
			return guestToken + c.Value
		}
	}
	token := sessionToken(r)
	if strings.HasPrefix(token, guestToken) {
		return ""
	}
	return token
}

// setGuestCookie sets the cookie, or deletes it when secret is "". It has no time: it ends
// with the browser, and with the visit in any case.
func setGuestCookie(w http.ResponseWriter, secret string) {
	c := &http.Cookie{Name: guestCookie, Value: secret, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if secret == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

type guestEnterRequest struct {
	Code string `json:"code"`
}

// handleGuestEnter takes a door code. It is the one route here without a login, because the
// code is the login. Every code that is not good gets the same answer.
func (s *Server) handleGuestEnter(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// Another site could else log somebody in here as a guest of its own.
	if !fromOwnPage(r) {
		writeCoded(w, http.StatusForbidden, map[string]any{"error": "only the page of this village can do this", "code": "origin"})
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	var req guestEnterRequest
	if dec.Decode(&req) != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	shut := func() {
		writeCoded(w, http.StatusUnauthorized, map[string]any{"error": sim.ErrDoorShut.Error(), "code": "door_shut"})
	}
	// Every command publishes the world again, so a wrong code must not need one (LLM-1155).
	if code := sim.SecretHash(req.Code); !sim.IsSecret(req.Code) || !s.world.Published().GuestDoors[code] {
		shut()
		return
	}
	secret := sim.NewSecret()
	res, err := s.world.SendContext(r.Context(), sim.EnterByDoor(sim.SecretHash(req.Code), sim.SecretHash(secret), time.Now()))
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return
	case errors.Is(err, sim.ErrDoorShut):
		shut()
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "the door does not open")
		return
	}
	// He may have come in again to throw somebody out, and a crash must not let that one in
	// again. So nobody has entered before it is saved. The code is used up all the same.
	if err := s.saveNow(r); err != nil {
		log.Printf("httpapi: the entry of a guest is not saved: %v", err)
		writeCoded(w, http.StatusServiceUnavailable, map[string]any{"error": "The village cannot save you now. Get a new door code in a moment.", "code": "not_saved"})
		return
	}
	setGuestCookie(w, secret)
	writeJSON(w, map[string]any{"login_username": res})
}

// savePatience is how long an entry or a logout waits for its save.
const savePatience = 30 * time.Second

func (s *Server) saveNow(r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), savePatience)
	defer cancel()
	return s.saveVillage(ctx)
}

// handleGuestLogout ends the session of a guest, also of one who is held. He stays in the
// village, and can come back with a new code.
func (s *Server) handleGuestLogout(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(guestCookie)
	if err != nil || !fromOwnPage(r) {
		writeAuthError(w, "missing")
		return
	}
	if sim.IsSecret(c.Value) {
		hash := sim.SecretHash(c.Value)
		if _, good := s.world.Published().GuestSessions[hash]; good {
			// Saved before it is answered, as an entry is.
			who, err := s.world.SendContext(r.Context(), sim.EndGuestSession(hash))
			if err == nil {
				if err = s.saveNow(r); err != nil {
					_, _ = s.world.SendContext(context.WithoutCancel(r.Context()), sim.UndoEndGuestSession(who.(sim.ActorID), hash))
				}
			}
			if err != nil {
				log.Printf("httpapi: the logout of a guest is not saved: %v", err)
				writeError(w, http.StatusServiceUnavailable, "try again in a moment")
				return
			}
		}
	}
	setGuestCookie(w, "")
	writeJSON(w, map[string]any{"ok": true})
}

// pcGuestDTO is on pc/me of a guest: from where he is, and why he cannot play now.
type pcGuestDTO struct {
	VillageID string `json:"village_id"`
	Village   string `json:"village"`
	// Address is where he plays at home. "" when it is not known now.
	Address  string `json:"address,omitempty"`
	RoadOpen bool   `json:"road_open"`
	// Held: he is not in the village now, because his home has not said lately that he may be.
	// No other route answers him then. It goes on by itself.
	Held      bool       `json:"held,omitempty"`
	HeldSince *time.Time `json:"held_since,omitempty"`
	Message   string     `json:"message,omitempty"`
	// Called: he is called home, and a fog comes for him (sim/guest_fog.go).
	Called *guestFogDTO `json:"called,omitempty"`
}

// guestFogDTO is from when to when the fog gets thicker. It can take longer to lift, when there is no
// word from his village.
type guestFogDTO struct {
	BeganAt  time.Time `json:"began_at"`
	ClosesAt time.Time `json:"closes_at"`
}

func fogDTO(f sim.GuestFog) guestFogDTO { return guestFogDTO{BeganAt: f.Began, ClosesAt: f.Closes} }

// guestCalledWireDTO is the frame guest_called, and guestHomeWireDTO the frame guest_home.
type guestCalledWireDTO struct {
	guestFogDTO
	guestHomeWireDTO
}

type guestHomeWireDTO struct {
	Village string `json:"village"` // where he lives
	Address string `json:"address"` // where that is played, or "" when it is not known
}

func (s *Server) guestDTO(g *sim.GuestMark) *pcGuestDTO {
	return &pcGuestDTO{VillageID: g.VillageID, Village: g.VillageName, Address: s.world.VillageAddress(g.VillageID), RoadOpen: s.world.RoadsOpenNow()[g.VillageID]}
}

// orHeld lets pc/me answer a guest who is held, with who he is and why he cannot play.
func (s *Server) orHeld(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth, _ := s.auth.(guestAuth)
		secret, isGuest := strings.CutPrefix(s.tokenOf(r), guestToken)
		if !isGuest {
			next(w, r)
			return
		}
		session, ok := auth.session(secret)
		if player := r.Header.Get(playerHeader); !ok || !session.Held || player != "" && player != session.Login {
			next(w, r)
			return
		}
		guest := s.guestDTO(session.Guest)
		since := session.Since.UTC()
		guest.Held, guest.HeldSince = true, &since
		guest.Message = "There is thick fog around you, and you can see nothing. Wait until it lifts."
		writeJSON(w, pcMeResponse{LoginUsername: session.Login, HuddleMembers: []pcHuddleMember{}, Inventory: []pcInventoryEntry{}, Needs: map[string]int{}, Guest: guest})
	}
}
