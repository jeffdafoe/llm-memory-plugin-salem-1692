package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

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
		{"call on nobody there", h, "/ask", `{"text":"What did you see?","to":"Hannah"}`, http.StatusUnprocessableEntity},
		{"ask nothing", h, "/ask", `{}`, http.StatusUnprocessableEntity},
		{"ask for fewer than no turns", h, "/ask", `{"text":"Anybody?","turns":-1}`, http.StatusBadRequest},
		{"ask, not an operator", gated, "/ask", `{"text":"Anybody?"}`, http.StatusForbidden},
		{"ask the room", h, "/ask", `{"text":"Does anybody know more?"}`, http.StatusOK},
	} {
		if rec := postReq(t, tc.h, room+tc.path, "tok", tc.body); rec.Code != tc.want {
			t.Fatalf("%s = %d, want %d; body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
	courtTestimonyByHand(t, srv, h, room)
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

// courtTestimonyByHand calls on a villager by hand and reads what comes of it (LLM-1328).
func courtTestimonyByHand(t *testing.T, srv *Server, h http.Handler, room string) {
	t.Helper()
	read := func(query string) courtTestimonyDTO {
		t.Helper()
		rec := req(t, h, room+"/testimony"+query, "tok")
		var got courtTestimonyDTO
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("testimony%s = %d %s (%v)", query, rec.Code, rec.Body.String(), err)
		}
		return got
	}
	// Nobody was there for the first question, so it is over.
	if got := read(""); got.Standing != nil || got.Reply == nil || got.Reply.End != "done" || len(got.Reply.Answers) != 0 || len(got.Lines) != 2 || got.Lines[1].Text != "Does anybody know more?" {
		t.Errorf("after a question to an empty room: %+v", got)
	}
	if _, err := srv.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		john := &sim.Actor{ID: "john", DisplayName: "John Ellis", Kind: sim.KindNPCStateful, State: sim.StateIdle}
		w.Actors["john"] = john
		_, err := sim.JoinHuddle("john", w.Actors[sim.MagistrateActorID].InsideStructureID, "", time.Now()).Fn(w)
		return nil, err
	}}); err != nil {
		t.Fatal(err)
	}
	if rec := postReq(t, h, room+"/ask", "tok", `{"text":"What did you see?","to":"john"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":2,"to":{"id":"john","name":"John Ellis"}`) {
		t.Fatalf("call on John = %d %s", rec.Code, rec.Body.String())
	}
	if rec := postReq(t, h, room+"/ask", "tok", `{"text":"And then?","to":"john"}`); rec.Code != http.StatusConflict {
		t.Errorf("a second question = %d, want 409", rec.Code)
	}
	// He has the turn only when the question has been read (LLM-1533).
	if got := read("?since=2"); got.Standing == nil || got.Standing.Turn != nil || len(got.Standing.Waiting) != 1 {
		t.Errorf("while the question is read: %+v", got.Standing)
	}
	if _, err := srv.world.Send(sim.EvaluateFamiliarTick(time.Now().Add(sim.CourtReadingTime("What did you see?")))); err != nil {
		t.Fatal(err)
	}
	got := read("?since=2")
	if got.Standing == nil || got.Reply == nil || got.Standing.ID != 2 || got.Reply.ID != 1 || got.Standing.Turn == nil || got.Standing.Turn.Name != "John Ellis" || got.Standing.Waiting == nil || got.Standing.Answers == nil || len(got.Lines) != 1 || got.Last != 3 {
		t.Errorf("while he thinks: %+v", got)
	}
	if rec := req(t, h, room+"/testimony?since=x", "tok"); rec.Code != http.StatusBadRequest {
		t.Errorf("since=x = %d, want 400", rec.Code)
	}
	// So that the room is empty again for what follows.
	if _, err := srv.world.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		_, err := sim.LeaveHuddle("john", time.Now()).Fn(w)
		delete(w.Actors, "john")
		return nil, err
	}}); err != nil {
		t.Fatal(err)
	}
	if got := read(""); got.Reply == nil || len(got.Reply.Answers) != 1 || got.Reply.Answers[0].Outcome != "left" || got.Reply.To == nil || got.Reply.NotAsked == nil {
		t.Errorf("after he has gone: %+v", got.Reply)
	}
}
