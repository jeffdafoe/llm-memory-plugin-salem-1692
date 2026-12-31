package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pc_seen_test.go — LLM-1693.

func TestPCSeen(t *testing.T) {
	w := seededWorld(t)
	if rec := getAs(t, NewServer(w, permAuth{operatorPerms}).Handler(), pcSeenPath, "tok"); rec.Code != http.StatusNotFound {
		t.Errorf("without a character: %d, want 404", rec.Code)
	}
	seedPC(t, w, "pc-op", "op", 10, 12)
	seedPC(t, w, "pc-other", "other", 90, 12)
	h := NewServer(w, permAuth{operatorPerms}).Handler()
	if rec := getAs(t, h, pcSeenPath, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a login: %d, want 401", rec.Code)
	}
	rec := getAs(t, h, pcSeenPath, "tok")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got pcSeenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	g, err := sim.NewSeenGround(sim.Area{X: got.FirstX, Y: got.FirstY, W: got.MapW, H: got.MapH}, got.Seen)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Has(10, 12) || g.Has(90, 12) || got.Sight != sim.DefaultPlayerSight {
		t.Errorf("his own tile %v, the other player's %v, sight %d", g.Has(10, 12), g.Has(90, 12), got.Sight)
	}
}

// A guest from another village has a record of his own here, under his login of here. The bits
// come to him as they are: they are no text with names.
func TestPCSeen_Guest(t *testing.T) {
	w := guestWorld(t)
	cookie := withSession(t, w)
	inWorld(t, w, func(w *sim.World) { w.Actors[jeffHere].Pos = sim.TilePos{X: 40, Y: 9} })
	srv := NewServer(w, &refuses{t: t})
	srv.SetTravel(func() {}, func(context.Context) error { return nil })
	h := srv.Handler()
	rec := guestRequest(h, "GET", pcSeenPath, "", nil, cookie)
	var got pcSeenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body, err)
	}
	if want := w.Published().Actors[jeffHere].Seen; !want.Has(40, 9) || !bytes.Equal(got.Seen, want.Bits()) {
		t.Error("he reads another record than his own")
	}
	if rec := guestRequest(h, "GET", pcSeenPath, "", nil, guestCookie+"=x"); rec.Code != http.StatusUnauthorized {
		t.Errorf("when the visit is over: %d, want 401", rec.Code)
	}
}
