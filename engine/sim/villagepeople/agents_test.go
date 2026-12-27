package villagepeople

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

const ourAgents = "../../../infrastructure/agents"

func readAgents(t *testing.T, dir string) (set map[string]any, byName map[string]map[string]any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, agentsFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	byName = map[string]map[string]any{}
	for _, a := range set["agents"].([]any) {
		agent := a.(map[string]any)
		byName[agent["name"].(string)] = agent
	}
	delete(set, "agents")
	return set, byName
}

// TestWriteAgents: the new list has the new people in place of ours, with the same
// settings, and everything else as it was.
func TestWriteAgents(t *testing.T) {
	v := mustDraw(t, 5)
	to := filepath.Join(t.TempDir(), "agents")
	for range 2 { // the installer writes over the list of the last run
		if err := v.WriteAgents(ourAgents, to, sim.DefaultVillageName); err != nil {
			t.Fatal(err)
		}
	}
	ourSet, our := readAgents(t, ourAgents)
	set, agents := readAgents(t, to)
	if !reflect.DeepEqual(ourSet, set) || len(our) != len(agents) {
		t.Errorf("%v with %d accounts, ours is %v with %d", set, len(agents), ourSet, len(our))
	}

	files := []string{agentsFile}
	for i, p := range v.People {
		if p.Mind == nil {
			continue
		}
		old, agent := our[places[i].OurAgent], agents[p.Mind.Agent]
		if old == nil || agent == nil {
			t.Fatalf("%s: no account %s in place of %s", p.Name, p.Mind.Agent, places[i].OurAgent)
		}
		file := agent["instructions_file"].(string)
		files = append(files, file)
		if text, err := os.ReadFile(filepath.Join(to, file)); err != nil || string(text) != p.Mind.Instructions {
			t.Errorf("%s: the instructions are %.40q (%v)", p.Name, text, err)
		}
		for _, key := range []string{"name", "personality", "instructions_file"} {
			if agent[key] == old[key] {
				t.Errorf("%s has the %s of %s", p.Name, key, places[i].OurAgent)
			}
			delete(agent, key)
			delete(old, key)
		}
		if !reflect.DeepEqual(agent, old) {
			t.Errorf("%s has other settings than %s:\n%v\n%v", p.Name, places[i].OurAgent, agent, old)
		}
		delete(agents, p.Mind.Agent)
		delete(our, places[i].OurAgent)
	}
	if len(files) != 1+len(writtenTrades) {
		t.Errorf("%d new accounts, want %d", len(files)-1, len(writtenTrades))
	}
	if !reflect.DeepEqual(our, agents) {
		t.Errorf("the other accounts changed:\n%v\n%v", agents, our)
	}
	for _, agent := range agents {
		file, _ := agent["instructions_file"].(string)
		if file == "" {
			continue
		}
		files = append(files, file)
		want, err1 := os.ReadFile(filepath.Join(ourAgents, file))
		got, err2 := os.ReadFile(filepath.Join(to, file))
		if err1 != nil || err2 != nil || !slices.Equal(want, got) {
			t.Errorf("%s is not the same file (%v, %v)", file, err1, err2)
		}
	}
	entries, err := os.ReadDir(to)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(files) {
		t.Errorf("%d files, want %d", len(entries), len(files))
	}
}

// In a village called Beverly no agent hears of Salem but as Salem Town (LLM-1541), and
// nothing but the name is different.
func TestWriteAgentsNamesTheVillage(t *testing.T) {
	salem, beverly := t.TempDir(), t.TempDir()
	for name, to := range map[string]string{sim.DefaultVillageName: salem, "Beverly": beverly} {
		if err := mustDraw(t, 5).WriteAgents(ourAgents, to, name); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(beverly)
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, e := range entries {
		got, err1 := os.ReadFile(filepath.Join(beverly, e.Name()))
		ours, err2 := os.ReadFile(filepath.Join(salem, e.Name()))
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		text := strings.ReplaceAll(string(got), "Salem Town", "")
		if strings.Contains(text, "Salem") {
			t.Errorf("%s names Salem: %s", e.Name(), regexp.MustCompile(`.{0,40}Salem.{0,20}`).FindString(text))
		}
		if strings.ReplaceAll(string(got), "Beverly", "Salem") != string(ours) {
			t.Errorf("%s has more than the name changed", e.Name())
		}
		if strings.Contains(text, "Beverly") {
			named++
		}
	}
	// The seven villagers, the Magistrate, the travelers and the writer of learnings.
	if want := len(writtenTrades) + 3; named != want {
		t.Errorf("%d texts have the name of the village, want %d", named, want)
	}
}

func TestWriteAgentsNeedsOurAccounts(t *testing.T) {
	from := t.TempDir()
	if err := os.WriteFile(filepath.Join(from, agentsFile), []byte(`{"agents": [{"name": "zbbs-john-ellis"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mustDraw(t, 5).WriteAgents(from, t.TempDir(), sim.DefaultVillageName); err == nil {
		t.Error("no error, though six of our villagers have no account in the list")
	}
}

func TestReadGivesWhatWasDrawn(t *testing.T) {
	v := mustDraw(t, 5)
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "people.json")
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Read(file)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(v)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Error("the people changed on the way through the file")
	}
	for _, bad := range []string{"", "{}", "{"} {
		if err := os.WriteFile(file, []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(file); err == nil {
			t.Errorf("%q is read as a village", bad)
		}
	}
}

func TestReadRefusesAVillageWithAPartMissing(t *testing.T) {
	for name, spoil := range map[string]func(*Village){
		"a person is missing":      func(v *Village) { v.People = v.People[:len(v.People)-1] },
		"another person's place":   func(v *Village) { v.People[1].Actor = v.People[2].Actor },
		"an account is missing":    func(v *Village) { v.People[0].Mind = nil },
		"an account too many":      func(v *Village) { v.People[7].Mind = v.People[0].Mind },
		"another person's account": func(v *Village) { v.People[0].Mind.Agent = v.People[1].Mind.Agent },
		"two people, one account": func(v *Village) {
			v.People[0].Name, v.People[0].Mind.Agent = "Abel Hoyt", "zbbs-abel-hoyt"
			v.People[1].Name, v.People[1].Mind.Agent = "Abel-Hoyt", "zbbs-abel-hoyt"
		},
		"no instructions":           func(v *Village) { v.People[0].Mind.Instructions = "" },
		"two people with one name":  func(v *Village) { v.People[8].Name = v.People[9].Name },
		"a constable without title": func(v *Village) { v.People[6].Name = "Abel Hoyt" },
		"no look":                   func(v *Village) { v.People[3].Layers = nil },
		"a building is missing":     func(v *Village) { v.Buildings = v.Buildings[1:] },
		"a building without a name": func(v *Village) { v.Buildings[2].Name = "" },
	} {
		v := mustDraw(t, 5)
		if err := v.check(); err != nil {
			t.Fatal(err)
		}
		if spoil(v); v.check() == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
