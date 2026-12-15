package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// The Magistrate by hand: bring him in, have him speak, send him away (LLM-1323).
func TestUmbilicalCourtRoom(t *testing.T) {
	const room = "/api/village/umbilical/court/room"
	const meeting = "019d9dd0-27db-728f-843a-5c9276b340d1"
	srv, h := controlServer(t, operatorPerms)
	_, gated := controlServer(t, nil)

	if rec := postReq(t, h, room+"/enter", "tok", `{}`); rec.Code != http.StatusConflict {
		t.Fatalf("enter with no Meeting House = %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
	two := 2
	if _, err := srv.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		w.Assets["mh"] = &sim.Asset{ID: "mh", DoorOffsetX: &two, DoorOffsetY: &two}
		w.VillageObjects[meeting] = &sim.VillageObject{ID: meeting, AssetID: "mh", Pos: sim.WorldPos{X: 320, Y: 320}}
		w.Structures[meeting] = &sim.Structure{ID: meeting, DisplayName: "Meeting House"}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		h          http.Handler
		path, body string
		want       int
	}{
		{"say before he is there", h, "/say", `{"text":"Silence."}`, http.StatusConflict},
		{"leave before he is there", h, "/leave", `{}`, http.StatusConflict},
		{"not an operator", gated, "/enter", `{}`, http.StatusForbidden},
		{"enter", h, "/enter", `{}`, http.StatusOK},
		{"enter again", h, "/enter", `{}`, http.StatusConflict},
		{"say", h, "/say", `{"text":"The court is open."}`, http.StatusOK},
		{"say nothing", h, "/say", `{}`, http.StatusUnprocessableEntity},
		{"say to nobody there", h, "/say", `{"text":"Come forward.","to":"Hannah"}`, http.StatusUnprocessableEntity},
	} {
		if rec := postReq(t, tc.h, room+tc.path, "tok", tc.body); rec.Code != tc.want {
			t.Fatalf("%s = %d, want %d; body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
	rec := req(t, h, room, "tok")
	var got courtRoomDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !got.Sitting || got.Since == nil || got.People == nil || len(got.People) != 0 {
		t.Errorf("the room = %s (%v), want a court that sits with nobody there", rec.Body.String(), err)
	}
	// The client's roster draws him from this load, as it does everyone.
	agents := agentsFromSnapshot(srv.world.Published(), srv.world.Sprites)
	found := false
	for _, a := range agents {
		if a.ID == string(sim.MagistrateActorID) {
			found = a.DisplayName == "Magistrate" && a.Kind == "decorative" && a.InsideStructureID == meeting && a.RoomSquare != nil
		}
	}
	if !found {
		t.Error("he is not in the client's load, standing in the Meeting House")
	}
	// And a client already connected is told of him in one frame, his place included.
	frame, ok := TranslateEvent(&sim.NPCCreated{ActorID: sim.MagistrateActorID, InsideStructureID: meeting, RoomSquare: &roomlayout.Square{X: 3, Y: 4}})
	wire, err := json.Marshal(frame)
	if !ok || err != nil || !strings.Contains(string(wire), `"room_square":[3,4]`) || !strings.Contains(string(wire), `"inside_structure_id":"`+meeting+`"`) {
		t.Errorf("the npc_created frame = %s (%v)", wire, err)
	}
	if rec := postReq(t, h, room+"/leave", "tok", `{}`); rec.Code != http.StatusOK {
		t.Errorf("leave = %d; body=%s", rec.Code, rec.Body.String())
	}
}
