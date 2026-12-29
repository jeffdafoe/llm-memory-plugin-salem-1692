package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// In the village on the coordinator's own server an admin reads who asks to join, and decides
// (LLM-1638, part 4). Nobody else does.
func TestAnAdminDecidesAboutARequest(t *testing.T) {
	const beverly, lynn = "K7QM-2XRD", "0000-0001"
	since := time.Date(2026, 12, 28, 14, 2, 11, 0, time.UTC)
	decided := make(chan wire.Decide, 10)
	send := func(ctx context.Context, conn *websocket.Conn, v any) {
		data, err := wire.Encode(v)
		if err != nil {
			t.Error(err)
		}
		_ = conn.Write(ctx, websocket.MessageText, data)
	}
	coordinator := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx := t.Context()
		send(ctx, conn, wire.Roads{Type: wire.TypeRoads})
		send(ctx, conn, wire.Requests{Type: wire.TypeRequests, Requests: []wire.Request{
			{Code: beverly, Name: "Beverly", Address: "https://beverly.example.com", Since: since},
			{Code: lynn, Name: "Lynn", Address: "https://lynn.example.com", Since: since, Known: wire.KnownMember},
		}})
		for {
			_, frame, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var d wire.Decide
			if json.Unmarshal(frame, &d) != nil || d.Type != wire.TypeDecide {
				continue
			}
			decided <- d
			answer := wire.Decided{Type: wire.TypeDecided, ID: d.ID, Code: d.Code}
			if d.Code == lynn {
				answer.Problem = "something about Lynn has just changed. Look at the list again"
			}
			send(ctx, conn, answer)
		}
	}))
	defer coordinator.Close()

	link := villagelink.New(villagelink.Config{
		StateDir: t.TempDir(), VillageID: "00000000-0000-4000-8000-000000000001", VillageName: func() string { return "Salem" }, VillageAddress: "https://salem.example.com",
	})
	w := seededWorld(t)
	seedAdmin(t, w, "the-admin", "op")
	srv := NewServer(w, permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(8))
	srv.SetControlEnabled(true)
	srv.SetVillageLink(link)
	h := srv.Handler()
	const editor, umbilical = "/api/village/admin/coordinator/decide", "/api/village/umbilical/coordinator/decide"
	is := func(path, body string, status int, code string) string {
		t.Helper()
		rec := postReq(t, h, path, "tok", body)
		if rec.Code != status || code != "" && !strings.Contains(rec.Body.String(), `"code":"`+code+`"`) {
			t.Errorf("%s %s: %d %s", path, body, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	is(editor, `{"code":"`+beverly+`","approve":true}`, http.StatusConflict, "not_own")

	runLink(t, link)
	if err := link.Join(t.Context(), "ws"+strings.TrimPrefix(coordinator.URL, "http"), villagelink.Key{}); err != nil {
		t.Fatal(err)
	}
	for late := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if list, _ := link.Requests(); list != nil {
			break
		}
		if time.Now().After(late) {
			t.Fatal("no list")
		}
	}
	const wantBeverly = `{"code":"K7QM-2XRD","name":"Beverly","address":"https://beverly.example.com","since":"2026-12-28T14:02:11Z","known":"","warning":""}`
	const wantLynn = `{"code":"0000-0001","name":"Lynn","address":"https://lynn.example.com","since":"2026-12-28T14:02:11Z","known":"member","warning":"Lynn is a member already. If you approve this, the key that it has now ends."}`
	for _, path := range []string{"/api/village/coordinator", "/api/village/umbilical/coordinator"} {
		if body := req(t, h, path, "tok").Body.String(); !strings.Contains(body, `"requests":[`+wantBeverly+`,`+wantLynn+`]`) {
			t.Errorf("%s: %s", path, body)
		}
	}

	// What is no decision goes nowhere.
	is(editor, `{`, http.StatusBadRequest, "")
	is(editor, `{"code":"`+beverly+`"}`, http.StatusUnprocessableEntity, "approve")
	is(editor, `{"code":"`+beverly+`","approve":null}`, http.StatusUnprocessableEntity, "approve")
	is(editor, `{"code":"x","approve":true}`, http.StatusUnprocessableEntity, "code")
	is(editor, `{"code":"`+beverly+`","approve":true,"known":"`+strings.Repeat("ä", 40)+`"}`, http.StatusUnprocessableEntity, "known")
	if len(decided) != 0 {
		t.Fatalf("%+v", <-decided)
	}
	if body := is(editor, `{"code":"`+lynn+`","approve":false}`, http.StatusConflict, "refused"); !strings.Contains(body, "The coordinator says: something about Lynn has just changed.") {
		t.Error(body)
	}
	if body := is(editor, `{"code":"`+beverly+`","approve":true}`, http.StatusOK, ""); !strings.Contains(body, `"requests":[`+wantLynn+`]`) {
		t.Errorf("after the approval: %s", body)
	}
	is(umbilical, `{"code":"`+beverly+`","approve":true,"known":"back"}`, http.StatusOK, "")
	for _, want := range []wire.Decide{{Code: lynn, Known: wire.KnownMember}, {Code: beverly, Approve: true}, {Code: beverly, Approve: true, Known: wire.KnownBack}} {
		if d := <-decided; d.Code != want.Code || d.Approve != want.Approve || d.Known != want.Known || d.By != "op" {
			t.Errorf("%+v, want %+v", d, want)
		}
	}

	// A guest from another village whose row says admin, a player, and somebody without a login.
	if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
		w.Actors["the-admin"].Guest = &sim.GuestMark{VillageName: "Beverly"}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	yes := `{"code":"` + beverly + `","approve":true}`
	is(editor, yes, http.StatusForbidden, "")
	if rec := req(t, h, "/api/village/coordinator", "tok"); rec.Code != http.StatusForbidden {
		t.Errorf("a guest reads who asks: %d", rec.Code)
	}
	if rec := postReq(t, h, editor, "", yes); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a login: %d", rec.Code)
	}
	player := NewServer(seededWorld(t), permAuth{nil})
	player.SetTelemetry(telemetry.New(8))
	player.SetControlEnabled(true)
	player.SetVillageLink(link)
	for _, path := range []string{editor, umbilical} {
		if rec := postReq(t, player.Handler(), path, "tok", yes); rec.Code != http.StatusForbidden {
			t.Errorf("a player, %s: %d", path, rec.Code)
		}
	}
	if len(decided) != 0 {
		t.Errorf("one of them has decided: %+v", <-decided)
	}
}

// The frame has no content.
func TestTranslateEvent_CoordinatorChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.CoordinatorChanged{ActorID: "bram", Login: "alice"})
	if !ok || !frame.Private || frame.Target != "alice" || frame.ForActor != "bram" {
		t.Errorf("%+v", frame)
	}
	if b, _ := json.Marshal(frame); string(b) != `{"type":"coordinator_changed"}` {
		t.Errorf("%s", b)
	}
}
