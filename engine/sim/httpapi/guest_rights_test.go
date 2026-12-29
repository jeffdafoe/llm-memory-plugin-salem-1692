package httpapi

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1552: "jeff@salem" is a player of another village. No session of llm-memory can be his.
func TestTokenVerifier_NoSessionForAGuest(t *testing.T) {
	name := "jeff@salem"
	ts := fakeVerifyBackend(t, func() map[string]any {
		resp := verifyResp(true, []string{"salem"}, "web")
		resp["agent"] = name
		return resp
	}, new(int32))
	defer ts.Close()
	if res := NewTokenVerifier(ts.URL, 0).Verify("a"); res.Valid || res.User != nil || res.Reason != "invalid" {
		t.Errorf("a session of %q: %+v", name, res)
	}
	name = "jeff"
	if res := NewTokenVerifier(ts.URL, 0).Verify("b"); !res.Valid {
		t.Errorf("a session of %q: %+v", name, res)
	}
}

// A guest has no admin right here, also when his row says so.
func TestAGuestIsNoAdmin(t *testing.T) {
	for _, guest := range []*sim.GuestMark{nil, {VillageName: "Salem"}} {
		w := &sim.World{Actors: map[sim.ActorID]*sim.Actor{"a": {ID: "a", Kind: sim.KindPC, LoginUsername: "x", IsAdmin: true, Guest: guest}}}
		snap := &sim.Snapshot{Actors: map[sim.ActorID]*sim.ActorSnapshot{"a": {Kind: sim.KindPC, LoginUsername: "x", IsAdmin: true, Guest: guest}}}
		if _, ok := findAdminByLogin(w, "x"); ok != (guest == nil) {
			t.Errorf("in the world, guest %v: %v", guest != nil, ok)
		}
		if ok := publishedAdmin(snap, "x"); ok != (guest == nil) {
			t.Errorf("in the snapshot, guest %v: %v", guest != nil, ok)
		}
	}
}
