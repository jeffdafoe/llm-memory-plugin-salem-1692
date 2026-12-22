package httpapi

import (
	"net/http"
	"time"
)

// pc_limits.go — per-player rate limits on the pc/* routes (LLM-1149). Every
// route that runs a command on the world goroutine is limited, because each
// command republishes the world. The reads off the published snapshot (pc/me,
// pc/quotes, pc/stall) are not: nginx limits those per address. Villagers act
// inside the engine and operators use the umbilical, so neither passes here.

const (
	pcRateWindow = time.Minute
	// pcActionRateMax is five actions a second for a whole minute. A player who
	// clicks to walk sends one or two requests per click.
	pcActionRateMax = 300
	// pcSpeechRateMax is one line every two seconds for a whole minute.
	pcSpeechRateMax = 30
	// pcConnectRateMax bounds how often a player opens a live connection
	// (LLM-1451, handleEvents): each one runs a world command too. A tab that
	// loses its connection tries again after 3 seconds, so one tab on a very bad
	// network opens at most 20 a minute.
	pcConnectRateMax = 60
)

// playerAction wraps a pc/* handler that runs a world command: requireAuth plus
// the action limit.
func (s *Server) playerAction(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(limitPlayer(s.pcActionLimiter, next))
}

// playerSpeech is playerAction with the stricter speech limit.
func (s *Server) playerSpeech(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(limitPlayer(s.pcSpeechLimiter, next))
}

func limitPlayer(limiter *clientLogRateLimiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := userFromContext(r.Context())
		if user == nil {
			writeAuthError(w, "invalid")
			return
		}
		if !limiter.allow(user.Username) {
			writeError(w, http.StatusTooManyRequests, "too many actions, wait a moment")
			return
		}
		next(w, r)
	}
}
