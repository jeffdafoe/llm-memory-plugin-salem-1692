package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// The operator sees the state of the link and never its key, neither here nor in the
// settings. While there is a link, the name of the village stays as it is (LLM-1543).
func TestUmbilicalVillageLink(t *testing.T) {
	const path = "/api/village/umbilical/village-link"
	const rename = `{"key": "village_name", "value": "Beverly"}`
	srv, h := controlServer(t, operatorPerms)
	read := func() (out UmbilicalVillageLinkDTO, body string) {
		t.Helper()
		rec := req(t, h, path, "tok")
		if rec.Code != http.StatusOK {
			t.Fatalf("%d: %s", rec.Code, rec.Body)
		}
		body = rec.Body.String()
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out, body
	}
	if out, _ := read(); out.Configured || out.Link != nil {
		t.Errorf("without a link: %+v", out)
	}
	if rec := postReq(t, h, "/api/village/umbilical/settings/set", "tok", rename); rec.Code != http.StatusOK {
		t.Errorf("a new name without a link: %d", rec.Code)
	}

	// The same with a link and no coordinator, which is the usual village.
	srv.SetVillageLink(villagelink.New(villagelink.Config{}))
	if out, _ := read(); out.Configured || out.Link != nil {
		t.Errorf("without a coordinator: %+v", out)
	}
	if rec := postReq(t, h, "/api/village/umbilical/settings/set", "tok", rename); rec.Code != http.StatusOK {
		t.Errorf("a new name without a coordinator: %d", rec.Code)
	}

	const key = keyOfTheVillage
	srv.SetVillageLink(joinedLink(t, "wss://a.example.com/link"))
	out, body := read()
	if !out.Configured || out.Link == nil || out.Link.Linked || out.Link.Address != "wss://a.example.com/link" || out.Link.Roads == nil {
		t.Errorf("%s", body)
	}
	settings := req(t, h, "/api/village/umbilical/settings", "tok").Body.String()
	if strings.Contains(body+settings, key) {
		t.Error("an operator can read the key")
	}
	if rec := postReq(t, h, "/api/village/umbilical/settings/set", "tok", rename); rec.Code != http.StatusConflict {
		t.Errorf("a new name with a link: %d", rec.Code)
	}
	if rec := postReq(t, h, "/api/village/umbilical/settings/set", "tok", `{"key": "eco_enabled", "value": "false"}`); rec.Code != http.StatusOK {
		t.Errorf("another setting with a link: %d", rec.Code)
	}
}
