package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
)

// pc_look_test.go — LLM-1563: a player reads a thing, and an operator writes it.

type fakeLookWriter struct {
	err   error
	texts map[sim.TextKey]string
	looks map[sim.VillageObjectID]*sim.ObjectLook
}

func (f *fakeLookWriter) SaveText(_ context.Context, key sim.TextKey, body string) error {
	if f.err == nil {
		f.texts[key] = body
	}
	return f.err
}

func (f *fakeLookWriter) SaveLook(_ context.Context, id sim.VillageObjectID, look *sim.ObjectLook) error {
	if f.err == nil {
		f.looks[id] = look
	}
	return f.err
}

func TestLookRoutes(t *testing.T) {
	w := seededWorld(t)
	seedPC(t, w, "pc-tester", "tester", 10, 10)
	seedOuthouse(t, w, "stone", 11, 10, false)
	seedOuthouse(t, w, "far-stone", 40, 40, false)
	seedOuthouse(t, w, "barrel", 9, 10, false)
	seedOuthouse(t, w, "blank", 10, 11, false)
	writer := &fakeLookWriter{texts: map[sim.TextKey]string{}, looks: map[sim.VillageObjectID]*sim.ObjectLook{}}
	op := NewServer(w, permAuth{operatorPerms})
	op.SetTelemetry(telemetry.New(8))
	op.SetControlEnabled(true)
	const base = "/api/village/umbilical"
	if rec := postReq(t, op.Handler(), base+"/text/set", "tok", `{"group":"yard","index":1,"body":"x"}`); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no writer: %d, want 503", rec.Code)
	}
	op.SetLookWriter(writer)
	h := op.Handler()

	for body, want := range map[string]int{
		`{"group":"Yard","index":1,"body":"x"}`:                                 400,
		`{"group":"yard","index":-1,"body":"x"}`:                                400,
		`{"group":"yard","index":1,"language":"english","body":"x"}`:            400,
		`{"group":"yard","index":1,"body":"` + strings.Repeat("x", 1001) + `"}`: 400,
		`{"group":"yard","index":1,"body":"# A NAME\r\na line under it\n"}`:     200,
		`{"group":"yard","index":1,"language":"fr","body":"# UN NOM"}`:          200,
		`{"group":"yard","index":2,"body":"a second one"}`:                      200,
	} {
		if rec := postReq(t, h, base+"/text/set", "tok", body); rec.Code != want {
			t.Errorf("text/set %.60s: %d %s, want %d", body, rec.Code, rec.Body, want)
		}
	}
	for body, want := range map[string]int{
		`{"picture":"grave-1","group":"yard","index":1}`:                         400,
		`{"object_id":"stone","picture":"../x","group":"yard","index":1}`:        400,
		`{"object_id":"nowhere","picture":"grave-1","group":"yard","index":1}`:   404,
		`{"object_id":"stone","picture":"grave-1","group":"yard","index":1}`:     200,
		`{"object_id":"far-stone","picture":"grave-2","group":"yard","index":2}`: 200,
		`{"object_id":"blank","picture":"grave-3","group":"yard","index":9}`:     200,
	} {
		if rec := postReq(t, h, base+"/object/set-look", "tok", body); rec.Code != want {
			t.Errorf("set-look %s: %d %s, want %d", body, rec.Code, rec.Body, want)
		}
	}
	const words = "# A NAME\na line under it"
	if writer.texts[sim.TextKey{Group: "yard", Index: 1, Language: "en"}] != words || len(writer.texts) != 3 || len(writer.looks) != 3 {
		t.Errorf("saved %v, %v", writer.texts, writer.looks)
	}

	player := NewServer(w, okAuth{})
	for path, want := range map[string]int{"": 400, "?object_id=barrel": 404, "?object_id=nowhere": 404, "?object_id=far-stone": 422, "?object_id=blank": 404, "?object_id=stone": 200} {
		if rec := req(t, player.Handler(), "/api/village/pc/look"+path, "tok"); rec.Code != want {
			t.Errorf("pc/look%s: %d %s, want %d", path, rec.Code, rec.Body, want)
		}
	}
	var got pcLookResponse
	if err := json.Unmarshal(req(t, player.Handler(), "/api/village/pc/look?object_id=stone", "tok").Body.Bytes(), &got); err != nil || got.Text != words || got.Picture != "grave-1" {
		t.Errorf("pc/look: %+v, %v", got, err)
	}

	// The list of objects, which every client gets, says only that there is something.
	rec := req(t, player.Handler(), "/api/village/objects", "tok")
	if strings.Contains(rec.Body.String(), "NAME") || strings.Contains(rec.Body.String(), "grave-1") {
		t.Error("the words or the picture are in the object list")
	}
	var objects []ObjectDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &objects); err != nil {
		t.Fatal(err)
	}
	for _, o := range objects {
		if want := o.ID == "stone" || o.ID == "far-stone"; o.Look != want {
			t.Errorf("object %s: look = %v, want %v", o.ID, o.Look, want)
		}
	}

	var all umbilicalTextsResponse
	if err := json.Unmarshal(req(t, h, base+"/texts?group=yard", "tok").Body.Bytes(), &all); err != nil || len(all.Texts) != 3 || all.Texts[0].Language != "en" || len(all.Looks) != 3 || all.Looks[0].ObjectID != "stone" {
		t.Errorf("texts: %+v, %v", all, err)
	}
	if rec := req(t, NewServer(w, okAuth{}).Handler(), base+"/texts", "tok"); rec.Code == http.StatusOK {
		t.Error("a player can read all the texts")
	}

	// A write that is not saved does not go live.
	writer.err = errors.New("no database")
	if rec := postReq(t, h, base+"/text/set", "tok", `{"group":"yard","index":1,"body":"other"}`); rec.Code != http.StatusInternalServerError {
		t.Errorf("a failed save: %d, want 500", rec.Code)
	}
	if err := json.Unmarshal(req(t, player.Handler(), "/api/village/pc/look?object_id=stone", "tok").Body.Bytes(), &got); err != nil || got.Text != words {
		t.Errorf("after a failed save: %+v, %v", got, err)
	}
	writer.err = nil
	if rec := postReq(t, h, base+"/object/set-look", "tok", `{"object_id":"stone","picture":""}`); rec.Code != http.StatusOK || writer.looks["stone"] != nil {
		t.Errorf("take the look away: %d", rec.Code)
	}
	if rec := req(t, player.Handler(), "/api/village/pc/look?object_id=stone", "tok"); rec.Code != http.StatusNotFound {
		t.Errorf("a look taken away: %d, want 404", rec.Code)
	}
}
