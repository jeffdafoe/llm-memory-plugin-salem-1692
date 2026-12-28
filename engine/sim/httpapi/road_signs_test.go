package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

const (
	beverlyID = "00000000-0000-4000-8000-000000000002"
	ipswichID = "00000000-0000-4000-8000-000000000003"
)

// roadServer is the seeded village with a signpost near the west edge, a road that leaves the
// map beside it, and the roads to Beverly (open) and Ipswich. The login is an admin of the
// village, a player and an operator.
func roadServer(t *testing.T) (http.Handler, *sim.World) {
	t.Helper()
	w := seededWorld(t)
	seedAdmin(t, w, "the-admin", "op")
	w.SetVillageRoads([]sim.VillageRoad{
		{VillageID: beverlyID, Name: "Beverly", Open: true, Session: "b"}, {VillageID: ipswichID, Name: "Ipswich"},
	}, true)
	do(t, w, sim.Command{Fn: func(w *sim.World) (any, error) {
		land := w.Terrain.Where()
		w.Assets["post"] = &sim.Asset{ID: "post", Name: "Wood Sign Post", Category: sim.AssetCategorySign}
		w.VillageObjects["sign"] = &sim.VillageObject{ID: "sign", AssetID: "post", Pos: sim.TilePos{X: land.X + 3, Y: 12}.Center()}
		data := slices.Clone(w.Terrain.Data)
		for x := range 20 {
			data[w.Terrain.Index(land.X+x, 10)] = sim.TerrainDirt
		}
		w.Terrain = &sim.Terrain{Area: land, Data: data}
		return nil, nil
	}})
	do(t, w, sim.SettleRoads(time.Now()))
	srv := NewServer(w, permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(8))
	srv.SetControlEnabled(true)
	return srv.Handler(), w
}

func do(t *testing.T, w *sim.World, c sim.Command) {
	t.Helper()
	if _, err := w.SendContext(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

// From the editor and through the umbilical: where the sign leads, what the clients and the
// map have of it, and that all of it changes when the road becomes impassable.
func TestRoadSign(t *testing.T) {
	h, w := roadServer(t)
	get := func(path string, into any) {
		t.Helper()
		rec := req(t, h, path, "tok")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatal(err)
		}
	}
	mapSign := func() (villagemap.Thing, string) {
		t.Helper()
		m := readMap(t, h, adminMap)
		for _, n := range m.Names {
			if n.ID == "sign" {
				return n, m.Version
			}
		}
		t.Fatal("the sign is not on the map")
		return villagemap.Thing{}, ""
	}
	post, before := mapSign()
	if post.Name != "Wood Sign Post" || post.LeadsTo != nil || post.Note != nil {
		t.Errorf("an ordinary signpost: %+v", post)
	}

	var roads RoadsDTO
	get("/api/village/roads", &roads)
	if want := []RoadVillageDTO{{beverlyID, "Beverly", true, true, false}, {ipswichID, "Ipswich", false, false, true}}; !slices.Equal(roads.Villages, want) || len(roads.Signs) > 0 {
		t.Errorf("roads: %+v", roads)
	}

	const editor, umbilical = "/api/village/admin/object/set-leads-to", bridgeBase + "object/set-leads-to"
	for _, path := range []string{editor, umbilical} {
		for body, want := range map[string]int{
			`{"object_id":"sign"}`:                                                  http.StatusBadRequest, // a slip must not empty a sign
			`{"village_ids":[]}`:                                                    http.StatusBadRequest,
			`{"object_id":"sign","village_ids":"x"}`:                                http.StatusBadRequest,
			`{"object_id":"ghost","village_ids":["` + beverlyID + `"]}`:             http.StatusNotFound,
			`{"object_id":"obj1","village_ids":["` + beverlyID + `"]}`:              http.StatusUnprocessableEntity,
			`{"object_id":"sign","village_ids":["` + strings.Repeat("9", 8) + `"]}`: http.StatusUnprocessableEntity,
		} {
			if rec := postReq(t, h, path, "tok", body); rec.Code != want {
				t.Errorf("%s %s = %d %s, want %d", path, body, rec.Code, rec.Body, want)
			}
		}
		rec := postReq(t, h, path, "tok", `{"object_id":"sign","village_ids":["`+beverlyID+`"]}`)
		var got adminObjectLeadsToResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.DisplayName != "Beverly road" || got.Sign == nil || got.Sign.Words != "The Beverly road" {
			t.Fatalf("%s = %d %s", path, rec.Code, rec.Body)
		}
		if rec := postReq(t, h, bridgeBase+"object/set-display-name", "tok", `{"object_id":"sign","display_name":"x"}`); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("another name = %d", rec.Code)
		}
		if rec := postReq(t, h, path, "tok", `{"object_id":"sign","villages":[]}`); rec.Code != http.StatusBadRequest {
			t.Errorf("a wrong field = %d", rec.Code)
		}
		if s, _ := mapSign(); len(s.LeadsTo) != 1 {
			t.Errorf("a wrong field has emptied the sign: %+v", s)
		}
		if path == editor {
			if rec := postReq(t, h, path, "tok", `{"object_id":"sign","village_ids":[]}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sign":null`) {
				t.Errorf("an ordinary post again = %d %s", rec.Code, rec.Body)
			}
		}
	}

	// A second sign to Beverly is refused with the first one, and move takes it over and back.
	do(t, w, sim.Command{Fn: func(w *sim.World) (any, error) {
		w.VillageObjects["second"] = &sim.VillageObject{ID: "second", AssetID: "post", Pos: sim.TilePos{X: 40, Y: 40}.Center()}
		return nil, nil
	}})
	second := `{"object_id":"second","village_ids":["` + beverlyID + `"]`
	var conflict map[string]any
	rec := postReq(t, h, editor, "tok", second+"}")
	if err := json.Unmarshal(rec.Body.Bytes(), &conflict); err != nil || rec.Code != http.StatusConflict || conflict["code"] != "other_sign" || conflict["sign_id"] != "sign" || conflict["village_id"] != beverlyID {
		t.Errorf("a second sign = %d %s", rec.Code, rec.Body)
	}
	if rec := postReq(t, h, umbilical, "tok", second+`,"move":true}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"moved_from":["sign"]`) {
		t.Errorf("moved = %d %s", rec.Code, rec.Body)
	}
	if rec := postReq(t, h, editor, "tok", `{"object_id":"sign","village_ids":["`+beverlyID+`"],"move":true}`); rec.Code != http.StatusOK {
		t.Fatalf("moved back = %d %s", rec.Code, rec.Body)
	}

	land := sim.StartArea()
	sign, open := mapSign()
	beverly := []villagemap.Destination{{ID: beverlyID, Name: "Beverly", Open: true}}
	if sign.Name != "Beverly road" || !slices.Equal(sign.LeadsTo, beverly) || sign.Note == nil || *sign.Note != (villagemap.Tile{X: land.X, Y: 10}) || open == before {
		t.Errorf("on the map: %+v, note %+v", sign, sign.Note)
	}
	get("/api/village/umbilical/roads", &roads)
	if len(roads.Signs) != 1 || roads.Signs[0].ID != "sign" || roads.Signs[0].TileX != land.X+3 || roads.Signs[0].Words != "The Beverly road" {
		t.Errorf("signs: %+v", roads.Signs)
	}

	// The road closes. The map and the sign change with what people know, after 5 minutes.
	w.SetVillageRoads([]sim.VillageRoad{{VillageID: beverlyID, Name: "Beverly"}}, true)
	do(t, w, sim.SettleRoads(time.Now()))
	if _, version := mapSign(); version != open {
		t.Error("the map changes at once")
	}
	do(t, w, sim.SettleRoads(time.Now().Add(sim.RoadNewsDelay)))
	sign, version := mapSign()
	beverly[0].Open = false
	if version == open || version == before || !slices.Equal(sign.LeadsTo, beverly) {
		t.Errorf("on the map: %+v", sign)
	}
	var objects []ObjectDTO
	get("/api/village/objects", &objects)
	i := slices.IndexFunc(objects, func(o ObjectDTO) bool { return o.ID == "sign" })
	if i < 0 {
		t.Fatal("the sign is gone")
	}
	if o := objects[i]; o.Sign == nil || o.Sign.Words != "The Beverly road is impassable" || !slices.Equal(o.Sign.LeadsTo, []sim.SignRoad{{VillageID: beverlyID, Name: "Beverly"}}) || o.EffectiveLoiterOffsetY != 0 {
		t.Errorf("object: %+v %+v", o, o.Sign)
	}
	if o := objects[1-min(i, 1)]; o.Sign != nil {
		t.Errorf("%s has a sign", o.ID)
	}
}

// A player who clicks beyond the edge reads why he cannot go there.
func TestWalkBeyondTheEdge(t *testing.T) {
	h, _ := roadServer(t)
	land := sim.StartArea()
	asks := func(x, y int, want string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"destination": map[string]any{"kind": "position", "position": map[string]int{"x": x, "y": y}}})
		rec := postReq(t, h, "/api/village/pc/move", "tok", string(body))
		if rec.Code != http.StatusUnprocessableEntity || strings.TrimSpace(rec.Body.String()) != want {
			t.Errorf("(%d,%d) = %d %s, want %s", x, y, rec.Code, rec.Body, want)
		}
	}
	asks(land.X-3, 11, `{"error":"position is outside the map"}`)
	if rec := postReq(t, h, bridgeBase+"object/set-leads-to", "tok", `{"object_id":"sign","village_ids":["`+ipswichID+`"]}`); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	asks(land.X-3, 11, `{"code":"road","error":"The Ipswich road. There is no way through to Ipswich."}`)
	asks(5, land.Y-2, `{"code":"woods","error":"There are only woods that way."}`)
}

func TestRoadSignFrame(t *testing.T) {
	for want, e := range map[string]*sim.RoadSignChanged{
		`{"id":"s","sign":{"words":"The Beverly road","leads_to":[{"id":"b","name":"Beverly","open":true}]}}`: {
			ObjectID: "s", Words: "The Beverly road", LeadsTo: []sim.SignRoad{{VillageID: "b", Name: "Beverly", Open: true}}},
		`{"id":"s","sign":null}`: {ObjectID: "s", LeadsTo: []sim.SignRoad{}},
	} {
		frame, ok := TranslateEvent(e)
		data, err := json.Marshal(frame.Data)
		if !ok || err != nil || frame.Type != "object_sign_changed" || string(data) != want {
			t.Errorf("%v %s %s, want %s", ok, frame.Type, data, want)
		}
	}
}
