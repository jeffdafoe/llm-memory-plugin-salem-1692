package httpapi

import (
	"net/http"
	"testing"
)

// The control world has no tavern with a keeper in it, so a call is refused; the
// party itself is pinned in sim.
func TestUmbilicalTavernGather(t *testing.T) {
	_, h := controlServer(t, operatorPerms)
	_, gated := controlServer(t, nil)
	const gather = "/api/village/umbilical/tavern/gather"
	for _, tc := range []struct {
		name       string
		h          http.Handler
		path, body string
		want       int
	}{
		{"no tavern", h, gather, `{}`, http.StatusConflict},
		{"too many guests", h, gather, `{"guests":40}`, http.StatusBadRequest},
		{"no time at all", h, gather, `{"minutes":0}`, http.StatusBadRequest},
		{"more minutes than a Duration holds", h, gather, `{"minutes":153722868}`, http.StatusBadRequest},
		{"nothing to end", h, gather + "/end", `{}`, http.StatusConflict},
		{"not an operator", gated, gather, `{}`, http.StatusForbidden},
		{"not an operator, end", gated, gather + "/end", `{}`, http.StatusForbidden},
	} {
		if rec := postReq(t, tc.h, tc.path, "tok", tc.body); rec.Code != tc.want {
			t.Errorf("%s = %d, want %d; body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}
