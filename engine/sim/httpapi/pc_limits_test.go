package httpapi

import (
	"net/http"
	"testing"
)

// tokenAuth resolves a token to the username of the same name.
type tokenAuth struct{}

func (tokenAuth) Verify(token string) VerifyResult {
	return VerifyResult{Valid: true, User: &AuthUser{Username: token, Realms: []string{"salem"}}}
}

// Past the limit a player gets 429, on that bucket only and for that player
// only, and the reads stay open. An empty body is a 400 that still counts, so
// the test needs no valid actions.
func TestPlayerLimits(t *testing.T) {
	const speak, move = "/api/village/pc/speak", "/api/village/pc/move"
	h := NewServer(seededWorld(t), tokenAuth{}).Handler()
	status := func(player, path string) int {
		return postBody(t, h, path, player, "", nil).Code
	}

	for i := 0; i < pcSpeechRateMax; i++ {
		if got := status("ann", speak); got != http.StatusBadRequest {
			t.Fatalf("speech %d = %d, want 400", i, got)
		}
	}
	if got := status("ann", speak); got != http.StatusTooManyRequests {
		t.Errorf("speech past the limit = %d, want 429", got)
	}

	for i := 0; i < pcActionRateMax; i++ {
		if got := status("ann", move); got != http.StatusBadRequest {
			t.Fatalf("action %d = %d, want 400", i, got)
		}
	}
	for _, path := range []string{
		move,
		"/api/village/pc/gather",
		"/api/village/pc/pay",
		"/api/village/pc/item/use",
	} {
		if got := status("ann", path); got != http.StatusTooManyRequests {
			t.Errorf("%s past the action limit = %d, want 429", path, got)
		}
	}

	if got := status("ann", "/api/village/pc/me"); got != http.StatusOK {
		t.Errorf("pc/me past the limits = %d, want 200", got)
	}
	if got := status("ben", speak); got != http.StatusBadRequest {
		t.Errorf("another player's speech = %d, want 400", got)
	}
	if got := status("ben", move); got != http.StatusBadRequest {
		t.Errorf("another player's action = %d, want 400", got)
	}
}
