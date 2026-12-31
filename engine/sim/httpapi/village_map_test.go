package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/telemetry"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagemap"
)

const (
	adminMap     = "/api/village/map"
	umbilicalMap = "/api/village/umbilical/map"
)

// mapServer has the seeded village with one admin in it, and one login that is both that
// admin and an operator. So the two ways to the map can be compared.
func mapServer(t *testing.T) (*Server, *sim.World, http.Handler) {
	t.Helper()
	w := seededWorld(t)
	seedAdmin(t, w, "the-admin", "op") // permAuth's login is "op"
	srv := NewServer(w, permAuth{operatorPerms})
	srv.SetTelemetry(telemetry.New(8))
	return srv, w, srv.Handler()
}

func readMap(t *testing.T, h http.Handler, path string) VillageMapDTO {
	t.Helper()
	rec := req(t, h, path, "tok")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
	}
	var dto VillageMapDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	return dto
}

func readMapPicture(t *testing.T, h http.Handler, path string) []byte {
	t.Helper()
	rec := req(t, h, path, "tok")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("GET %s = %d %q", path, rec.Code, rec.Header().Get("Content-Type"))
	}
	return rec.Body.Bytes()
}

// The admins and the umbilical get the same list and the same picture, and the list says
// how large the picture is. Nobody walks in the seeded world: its tickers do not run.
func TestVillageMap(t *testing.T) {
	_, _, h := mapServer(t)
	for _, query := range []string{"", "?scale=2", "?x=-5&y=-6&w=20&h=12&scale=9&numbers=1", "?people=1&numbers=true&scale=6"} {
		list, file := readMap(t, h, adminMap+query), readMapPicture(t, h, adminMap+".png"+query)
		img, err := png.Decode(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		if size := img.Bounds(); size.Dx() != list.Picture.Width || size.Dy() != list.Picture.Height {
			t.Errorf("%q: the picture is %v, and the list says %+v", query, size, list.Picture)
		}
		if !bytes.Equal(file, readMapPicture(t, h, umbilicalMap+".png"+query)) {
			t.Errorf("%q: the umbilical has another picture", query)
		}
		if other := readMap(t, h, umbilicalMap+query); other.Version != list.Version || other.Picture != list.Picture || len(other.Names) != len(list.Names) {
			t.Errorf("%q: the umbilical has another list: %+v", query, other)
		}
	}

	whole := readMap(t, h, adminMap)
	if whole.Village != sim.DefaultVillageName {
		t.Errorf("the village is called %q", whole.Village)
	}
	if whole.ContractVersion != ContractVersion || whole.MapW != sim.StartMapW || whole.MapH != sim.StartMapH || whole.TileSize != 32 {
		t.Errorf("header: %+v", whole)
	}
	if want := (villagemap.Rect{X: sim.StartMapX, Y: sim.StartMapY, W: sim.StartMapW, H: sim.StartMapH}); whole.Picture.Part != want || whole.Picture.Scale != villagemap.DefaultScale {
		t.Errorf("without choices: %+v", whole.Picture)
	}
	// The seeded Tavern stands at (5.5, 6.5) world pixels, which is world tile (0,0).
	x, y := 0, 0
	if len(whole.Names) != 1 || whole.Names[0].ID != "obj1" || whole.Names[0].Name != "Tavern" || whole.Names[0].Kind != villagemap.KindBuilding ||
		whole.Names[0].Area != (villagemap.Rect{X: x - 1, Y: y, W: 3, H: 3}) || whole.Names[0].Door == nil || *whole.Names[0].Door != (villagemap.Tile{X: x + 1, Y: y + 2}) {
		t.Errorf("names: %+v", whole.Names)
	}
	if got := req(t, h, adminMap+".png", "tok").Header().Get("X-Map-Version"); got != whole.Version || got == "" {
		t.Errorf("version of the picture %q, of the list %q", got, whole.Version)
	}
}

// The same rights as the routes beside them: an admin of the village here, an operator there.
func TestVillageMapRights(t *testing.T) {
	const admin, player, operator, nobody = "an admin of the village", "a player", "an operator who is not in the village", "nobody"
	handler := func(who string) http.Handler {
		w := seededWorld(t)
		perms := map[string][]string(nil)
		switch who {
		case admin:
			seedAdmin(t, w, "the-admin", "op")
		case operator:
			perms = operatorPerms
		}
		srv := NewServer(w, permAuth{perms})
		srv.SetTelemetry(telemetry.New(8))
		return srv.Handler()
	}
	for who, want := range map[string]struct{ admin, umbilical int }{
		admin:    {http.StatusOK, http.StatusForbidden},
		operator: {http.StatusForbidden, http.StatusOK},
		player:   {http.StatusForbidden, http.StatusForbidden},
		nobody:   {http.StatusUnauthorized, http.StatusUnauthorized},
	} {
		token := "tok"
		if who == nobody {
			token = ""
		}
		h := handler(who)
		for _, end := range []string{"", ".png"} {
			if got := req(t, h, adminMap+end, token).Code; got != want.admin {
				t.Errorf("%s: GET %s = %d, want %d", who, adminMap+end, got, want.admin)
			}
			if got := req(t, h, umbilicalMap+end, token).Code; got != want.umbilical {
				t.Errorf("%s: GET %s = %d, want %d", who, umbilicalMap+end, got, want.umbilical)
			}
		}
	}
}

func TestVillageMapBadChoices(t *testing.T) {
	_, _, h := mapServer(t)
	for _, query := range []string{
		"?scale=0", "?scale=-3", "?scale=big", "?scale=9999", "?scale=",
		"?x=1&y=1&w=5", "?h=3", "?x=1&y=1&w=0&h=0", "?x=0&y=0&w=0&h=0", "?x=1&y=1&w=5&h=-5", "?x=a&y=1&w=5&h=5",
		"?x=9000&y=1&w=5&h=5", "?x=9223372036854775807&y=1&w=5&h=5", "?x=99999999999999999999&y=1&w=5&h=5",
		"?numbers=maybe", "?people=all",
	} {
		for _, path := range []string{umbilicalMap, umbilicalMap + ".png"} {
			if rec := req(t, h, path+query, "tok"); rec.Code != http.StatusBadRequest {
				t.Errorf("GET %s%s = %d %s, want 400", path, query, rec.Code, rec.Body)
			}
		}
	}
}

// Nobody is on the map unless somebody asks, and people do not change its version.
func TestVillageMapPeople(t *testing.T) {
	_, w, h := mapServer(t)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["duck"] = &sim.Actor{ID: "duck", DisplayName: "Duck", Kind: sim.KindDecorative, Pos: sim.TilePos{X: 9, Y: 9}}
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	without, with := readMap(t, h, adminMap), readMap(t, h, adminMap+"?people=1")
	if len(without.People) != 0 || without.Version != with.Version {
		t.Errorf("without people: %+v", without)
	}
	plain := readMapPicture(t, h, adminMap+".png")
	if bytes.Equal(plain, readMapPicture(t, h, adminMap+".png?people=1")) {
		t.Error("no dots on the picture with people")
	}
	if !bytes.Equal(plain, readMapPicture(t, h, adminMap+".png?people=0")) {
		t.Error("people=0 has another picture than none")
	}
	want := []VillageMapPersonDTO{
		{ID: "bram", Name: "Bram", Player: true, X: 1, Y: 1},
		{ID: "hannah", Name: "Hannah", X: 3, Y: 4},
		{ID: "the-admin", Name: "the-admin", Player: true},
	}
	if len(with.People) != len(want) {
		t.Fatalf("people: %+v", with.People)
	}
	for i := range want {
		if with.People[i] != want[i] {
			t.Errorf("person %d: %+v, want %+v", i, with.People[i], want[i])
		}
	}
}

// What an admin builds and paints is on the next picture.
func TestVillageMapShowsChanges(t *testing.T) {
	_, w, h := mapServer(t)
	versions := map[string]bool{}
	var last []byte
	look := func(what string, names int) {
		t.Helper()
		list, file := readMap(t, h, adminMap), readMapPicture(t, h, adminMap+".png")
		if versions[list.Version] || bytes.Equal(file, last) {
			t.Errorf("%s is not on the map", what)
		}
		if len(list.Names) != names {
			t.Errorf("after %s the list has %+v", what, list.Names)
		}
		versions[list.Version], last = true, file
		if again := readMap(t, h, adminMap); again.Version != list.Version {
			t.Errorf("after %s the version changes by itself", what)
		}
	}
	send := func(c sim.Command) {
		t.Helper()
		if _, err := w.Send(c); err != nil {
			t.Fatal(err)
		}
	}
	look("the village", 1)

	send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", AssetID: "asset-x", DisplayName: "Inn", Pos: sim.WorldPos{X: 640, Y: 320}}
		return nil, nil
	}})
	look("a new building", 2)

	send(sim.SetTerrain(&sim.Terrain{Area: sim.StartArea(), Data: land(sim.TerrainCobblestone)}))
	look("painted land", 2)

	send(sim.SetAssetFootprint("asset-x", 2, 2, 2, 2))
	look("a larger footprint", 2)

	send(sim.Command{Fn: func(world *sim.World) (any, error) {
		delete(world.VillageObjects, "obj1")
		return nil, nil
	}})
	look("a building that is gone", 1)
}

// The map asks nothing of the world: it is there while the world is busy with something.
func TestVillageMapDoesNotNeedTheWorld(t *testing.T) {
	_, w, h := mapServer(t)
	busy, free, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_, _ = w.Send(sim.Command{Fn: func(*sim.World) (any, error) {
			close(busy)
			<-free // the world does nothing else until the test says so
			return nil, nil
		}})
	}()
	<-busy
	defer func() { close(free); <-done }()
	// The time limit is only for the day when a request does wait for the world: then this
	// test fails and lets the world go on. A request that does not wait never comes near it.
	limit := time.After(20 * time.Second)
	for _, path := range []string{adminMap, adminMap + ".png", umbilicalMap, umbilicalMap + ".png"} {
		answer := make(chan *httptest.ResponseRecorder, 1)
		go func() { answer <- req(t, h, path+"?people=1", "tok") }()
		select {
		case rec := <-answer:
			if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
				t.Errorf("GET %s = %d with %d bytes", path, rec.Code, rec.Body.Len())
			}
		case <-limit:
			t.Fatalf("GET %s waits for the world", path)
		}
	}
}

// The umbilical puts its alarms into the answers. A picture must stay as it is.
func TestVillageMapPictureWithAlarm(t *testing.T) {
	srv, _, h := mapServer(t)
	quiet := readMapPicture(t, h, umbilicalMap+".png")
	srv.checkpointHealth = &sim.CheckpointHealth{}
	for range checkpointFailureStreakThreshold {
		srv.checkpointHealth.RecordFailure(time.Now(), errAlarmTest)
	}
	rec := req(t, h, umbilicalMap+".png", "tok")
	if rec.Header().Get(alarmHeader) == "" {
		t.Error("no alarm on the answer")
	}
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), quiet) {
		t.Errorf("the picture changed: %d %q, %d bytes, want %d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len(), len(quiet))
	}
}

// A village without land answers, and says why there is no map.
func TestVillageMapWithoutLand(t *testing.T) {
	_, w, h := mapServer(t)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Terrain = nil
		return nil, nil
	}}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{adminMap, adminMap + ".png"} {
		if rec := req(t, h, path, "tok"); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET %s = %d %s, want 503", path, rec.Code, rec.Body)
		}
	}
}

// An admin always has a map of the village in the pack (LLM-1615), under the village's own
// name, also in the pack that an item action answers with. A player and a guest have none.
func TestVillageMapInThePack(t *testing.T) {
	catalog := map[sim.ItemKind]*sim.ItemKindDef{"bread": {Name: "bread", DisplayLabel: "Bread"}}
	st := sim.PackState{Goods: sim.GoodsOf(map[sim.ItemKind]int{"bread": 2})}
	maps := func(mapOf string) (rows []pcInventoryEntry) {
		for _, e := range pcPackEntries(st, mapOf, nil, catalog, nil, nil, "pc", time.Now()) {
			if e.ItemKind == adminsMapKind {
				rows = append(rows, e)
			}
		}
		return rows
	}
	for _, c := range []struct {
		who          string
		admin, guest bool
		village      string
		want         string
	}{
		{"an admin", true, false, "Beverly", "Map of Beverly"},
		{"an admin of a village that never got a name", true, false, "", "Map of Salem"},
		{"a player", false, false, "Beverly", ""},
		{"an admin of another village, who is a guest here", true, true, "Beverly", ""},
	} {
		rows := maps(adminsMapOf(c.admin, c.guest, c.village))
		if c.want == "" {
			if len(rows) != 0 {
				t.Errorf("%s has a map: %+v", c.who, rows)
			}
			continue
		}
		if len(rows) != 1 {
			t.Fatalf("%s: %d maps in the pack", c.who, len(rows))
		}
		m := rows[0]
		if m.DisplayLabel != c.want || !m.Uncounted || m.Quantity != 0 || m.Tradeable != 0 || m.Description == "" || len(m.Actions) != 1 || m.Actions[0] != sim.ItemActionOpen {
			t.Errorf("%s: %+v", c.who, m)
		}
	}
}

// The same rule says who has the map in the pack and who gets it from the route.
func TestVillageMapOnMe(t *testing.T) {
	_, w, h := mapServer(t)
	rows := func() (n int) {
		rec := postReq(t, h, "/api/village/pc/me", "tok", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("pc/me = %d %s", rec.Code, rec.Body)
		}
		var me struct {
			Inventory []pcInventoryEntry `json:"inventory"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
			t.Fatal(err)
		}
		for _, e := range me.Inventory {
			if e.ItemKind == adminsMapKind {
				n++
			}
		}
		return n
	}
	if got := rows(); got != 1 {
		t.Errorf("the admin has %d maps in the pack", got)
	}
	for _, now := range []struct {
		who    string
		change func(*sim.Actor)
	}{
		{"an admin of his own village, who is a guest here", func(a *sim.Actor) { a.Guest = &sim.GuestMark{} }},
		{"no longer an admin", func(a *sim.Actor) { a.Guest, a.IsAdmin = nil, false }},
	} {
		if _, err := w.Send(sim.Command{Fn: func(w *sim.World) (any, error) {
			now.change(w.Actors["the-admin"])
			return nil, nil
		}}); err != nil {
			t.Fatal(err)
		}
		if got := rows(); got != 0 {
			t.Errorf("%s: %d maps in the pack", now.who, got)
		}
		for _, end := range []string{"", ".png"} {
			if code := req(t, h, adminMap+end, "tok").Code; code != http.StatusForbidden {
				t.Errorf("%s: GET %s = %d", now.who, adminMap+end, code)
			}
		}
	}
}

var (
	ourMapGood     = sim.ItemKindDef{Name: sim.VillageMapKind, DisplayLabel: "Map", DisplayLabelSingular: "map", DisplayLabelPlural: "maps", Category: "gear", Capabilities: []string{"portable", sim.CapabilityMap}, OfVillage: true, Description: "On one sheet."}
	mapOfSalemGood = sim.ItemKindDef{Name: "map~salem", Capabilities: []string{"portable", sim.CapabilityMap},
		Origin: &sim.GoodOrigin{Village: "11111111-1111-4111-8111-111111111111", Key: sim.VillageMapKind, VillageName: "Salem", Label: "Map", One: "map", Many: "maps"}}.NamedAfterVillage()
)

// LLM-1646: who may open which map. In Beverly: a player who lives there, a guest from Salem and an
// admin, with no map, with Beverly's own, with one of Salem, and after it is sold.
func TestWhoMayOpenAMap(t *testing.T) {
	const villager, guest, admin = "npc", "jeff@salem", "the-admin"
	w := guestWorld(t)
	seedAdmin(t, w, "admin", admin)
	inWorld(t, w, func(w *sim.World) {
		if _, err := sim.SetItemKind(ourMapGood).Fn(w); err != nil {
			t.Fatal(err)
		}
		salems := mapOfSalemGood
		if _, err := sim.SetItemKind(salems).Fn(w); err != nil {
			t.Fatal(err)
		}
	})
	srv := NewServer(w, tokenAuth{})
	carries := func(login string, goods map[sim.ItemKind]int) {
		t.Helper()
		inWorld(t, w, func(w *sim.World) {
			for _, a := range w.Actors {
				if a.LoginUsername == login {
					a.Goods = sim.GoodsOf(goods)
				}
			}
		})
	}
	own, salems := map[sim.ItemKind]int{sim.VillageMapKind: 1}, map[sim.ItemKind]int{"map~salem": 1}
	for _, c := range []struct {
		who   string
		goods map[sim.ItemKind]int
		want  int
		rows  string // the maps in his pack, with what he can do with them
	}{
		{villager, nil, http.StatusForbidden, ""},
		{villager, own, http.StatusOK, "map 1 Map of Beverly [open]"},
		{villager, salems, http.StatusForbidden, "map~salem 1 Map of Salem []"},
		{villager, map[sim.ItemKind]int{sim.VillageMapKind: 2, "map~salem": 1}, http.StatusOK, "map 2 Map of Beverly [open], map~salem 1 Map of Salem []"},
		{villager, nil, http.StatusForbidden, ""}, // he has sold it
		{guest, nil, http.StatusForbidden, ""},
		{guest, own, http.StatusOK, "map 1 Map of Beverly [open]"},
		{guest, salems, http.StatusForbidden, "map~salem 1 Map of Salem []"}, // that of his own village
		{guest, nil, http.StatusForbidden, ""},
		{admin, nil, http.StatusOK, "village_map 0 Map of Beverly [open]"},
		{admin, own, http.StatusOK, "map 1 Map of Beverly [open]"},
		{admin, salems, http.StatusOK, "map~salem 1 Map of Salem [], village_map 0 Map of Beverly [open]"},
		{admin, nil, http.StatusOK, "village_map 0 Map of Beverly [open]"},
	} {
		carries(c.who, c.goods)
		code, list := asPlayer(t, srv, http.MethodGet, villageMapRoute, c.who, "")
		png, picture := asPlayer(t, srv, http.MethodGet, villageMapRoute+".png?scale=2", c.who, "")
		if code != c.want || png != c.want {
			t.Errorf("%s with %v: the list is %d and the picture %d, want %d", c.who, c.goods, code, png, c.want)
		}
		if c.want == http.StatusOK && (!strings.Contains(list, `"village":"Beverly"`) || !strings.HasPrefix(picture, "\x89PNG")) {
			t.Errorf("%s with %v reads %.200s and %.20q", c.who, c.goods, list, picture)
		}
		// Where everybody is, is for the admin only.
		people := c.want
		if c.who != admin {
			people = http.StatusForbidden
		}
		for _, end := range []string{"?people=1", ".png?people=true"} {
			if code, _ := asPlayer(t, srv, http.MethodGet, villageMapRoute+end, c.who, ""); code != people {
				t.Errorf("%s with %v: %s is %d, want %d", c.who, c.goods, end, code, people)
			}
		}

		_, body := asPlayer(t, srv, http.MethodPost, "/api/village/pc/me", c.who, "")
		var me pcMeResponse
		if err := json.Unmarshal([]byte(body), &me); err != nil {
			t.Fatal(err, body)
		}
		var rows []string
		for _, e := range me.Inventory {
			rows = append(rows, fmt.Sprintf("%s %d %s %v", e.ItemKind, e.Quantity, e.DisplayLabel, e.Actions))
			if e.ItemKind == "map~salem" && e.Description != "The whole of Salem on one sheet. You can open it when you are there." || e.Description == "" {
				t.Errorf("%s: the card says %q", c.who, e.Description)
			}
		}
		if got := strings.Join(rows, ", "); got != c.rows {
			t.Errorf("%s with %v has in the pack: %s\nwant: %s", c.who, c.goods, got, c.rows)
		}
	}
	if code, _ := asPlayer(t, srv, http.MethodGet, villageMapRoute+"?scale=0", villager, ""); code != http.StatusForbidden {
		t.Errorf("a bad choice without a map: %d", code)
	}
	carries(villager, own)
	if code, _ := asPlayer(t, srv, http.MethodGet, villageMapRoute+"?people=maybe", villager, ""); code != http.StatusBadRequest {
		t.Errorf("a bad choice with a map: %d", code)
	}
}
