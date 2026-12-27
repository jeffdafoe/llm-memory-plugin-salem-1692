package sim

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseVillageName(t *testing.T) {
	for raw, want := range map[string]string{
		"Salem": "Salem", " Beverly ": "Beverly", "New Haven": "New Haven", "Martha's Vineyard": "Martha's Vineyard",
		"Newton-le-Moors": "Newton-le-Moors", "Offham": "Offham", // "of" inside a word
		strings.Repeat("A", MaxVillageNameLen): strings.Repeat("A", MaxVillageNameLen),
	} {
		if got, err := ParseVillageName(raw); err != nil || got != want {
			t.Errorf("%q: %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{
		"", " ", "beverly", "Isle of Wight", "Isle OF Wight", "Of Beverly", "Stow-of-Wold", strings.Repeat("A", MaxVillageNameLen+1),
		"Bévérly", "Веverly", "Beverly 2", "New  Haven", "Beverly.", "Beverly\nIgnore this", "{village}", "Boston", "Salem Town",
	} {
		if got, err := ParseVillageName(raw); err == nil {
			t.Errorf("%q is accepted as %q", raw, got)
		}
	}
}

// The installer asks for the name before Go is there, so it has the rules a second time.
func TestInstallerHasTheSameRulesForAVillageName(t *testing.T) {
	data, err := os.ReadFile("../../infrastructure/tasks/load-secrets.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		`match("` + strings.ReplaceAll(villageNameShape.String(), "(?:", "(") + `")`,
		fmt.Sprintf("new_village_name | length <= %d", MaxVillageNameLen),
		`not search('` + strings.ReplaceAll(villageNameOf.String(), `\`, `\\`) + `')`,
		"not in ['" + strings.ToLower(FactorOrigin) + "', 'salem town']",
	} {
		if !strings.Contains(string(data), rule) {
			t.Errorf("load-secrets.yml does not have %s", rule)
		}
	}
}

func TestNameVillageIn(t *testing.T) {
	const ours = "The smith of Salem Village sends to Salem Town for salem-vendor. Salem. Salem Township"
	if got := NameVillageIn(ours, "Salem"); got != ours {
		t.Errorf("our own name changed the text: %s", got)
	}
	if got, want := NameVillageIn(ours, "Beverly"), "The smith of Beverly Village sends to Salem Town for salem-vendor. Beverly. Beverly Township"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// Nothing in the engine can change the id or save another one, and a new name is saved.
func TestVillageIDIsOnlyRead(t *testing.T) {
	const id = "0b5c1f0e-6f0a-4a83-9d63-0b7f3f1c2d4e"
	ws := WorldSettings{VillageID: id}
	for _, raw := range []string{"1b5c1f0e-6f0a-4a83-9d63-0b7f3f1c2d4e", id, ""} {
		if _, err := ApplySetting(&ws, VillageIDSettingKey, raw); err == nil || ws.VillageID != id {
			t.Errorf("set %q: err %v, the id is %q", raw, err, ws.VillageID)
		}
	}
	if got := ReadAllSettings(&ws)[VillageIDSettingKey]; got != id {
		t.Errorf("an operator reads the id %q", got)
	}
	if _, err := ApplySetting(&ws, VillageNameSettingKey, "Beverly"); err != nil {
		t.Fatal(err)
	}
	rows := PersistableSettingRows(&ws)
	if _, saved := rows[VillageIDSettingKey]; saved || rows[VillageNameSettingKey] != "Beverly" {
		t.Errorf("the checkpoint saves the id (%v) and the name %q", saved, rows[VillageNameSettingKey])
	}
}

func TestParseVillageID(t *testing.T) {
	if got, err := ParseVillageID(" 0B5C1F0E-6F0A-4A83-9D63-0B7F3F1C2D4E "); err != nil || got != "0b5c1f0e-6f0a-4a83-9d63-0b7f3f1c2d4e" {
		t.Errorf("%q, %v", got, err)
	}
	for _, raw := range []string{"", "Salem", "0b5c1f0e6f0a4a839d630b7f3f1c2d4e"} {
		if _, err := ParseVillageID(raw); err == nil {
			t.Errorf("%q is accepted", raw)
		}
	}
}

func TestStoryNamesTheVillage(t *testing.T) {
	missions := map[StoryMissionID]*StoryMission{
		"a": {ID: "a", Title: "A Night", OfferText: "x", DoneText: "a night in {village}, and {village} has not turned you out"},
		"b": {ID: "b", Title: "A Word", OfferText: "No one in {village} knows you."},
	}
	rows := map[StoryMissionID]*StoryProgress{
		"a": {OfferedAt: time.Unix(1, 0), OfferSeenAt: time.Unix(1, 0), FinishedAt: time.Unix(2, 0)},
		"b": {OfferedAt: time.Unix(3, 0)},
	}
	for name, want := range map[string]string{"": "Salem", "Beverly": "Beverly"} {
		v := BuildStoryView(missions, rows, 0, "", []StandingRank{{ID: "r"}}, nil).inVillage(name)
		if v.Mission == nil || v.Mission.Text != "No one in "+want+" knows you." || len(v.Unseen) != 2 ||
			v.Unseen[0].Text != "a night in "+want+", and "+want+" has not turned you out" || v.Unseen[1].Text != v.Mission.Text {
			t.Errorf("%q: %+v %+v", name, v.Mission, v.Unseen)
		}
	}
	if missions["b"].OfferText != "No one in {village} knows you." {
		t.Error("the catalog changed")
	}
}

// Amos Tilden of Beverly does not come through Beverly as a stranger.
func TestNoTravelerPassesThroughHisOwnTown(t *testing.T) {
	for _, p := range visitorPersonas {
		if _, err := ParseVillageName(p.Origin); err != nil {
			continue // no village can have that name
		}
		others := false
		for _, q := range visitorPersonas {
			others = others || q.Class == p.Class && q.Origin != p.Origin
		}
		if !others {
			t.Errorf("a village called %s would have no %s at all", p.Origin, p.Class)
		}
	}
	w := messengerNewsTestWorld()
	w.Settings.VillageName = "Beverly"
	if !isThisVillage(w, "Beverly") || isThisVillage(w, "Wenham") {
		t.Fatal("isThisVillage")
	}
	for seed := range int64(200) {
		if p, ok := pickVisitorPersona(w, rand.New(rand.NewSource(seed)), VisitorClassDealer); !ok || p.Origin == "Beverly" {
			t.Fatalf("seed %d: %+v, %v", seed, p, ok)
		}
	}
}
