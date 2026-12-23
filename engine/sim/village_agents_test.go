package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestVillageAgentsFile checks infrastructure/agents, the accounts that a new
// install creates on its llm-memory-api (infrastructure/create-agents.sh). The
// engine calls its shared agents by the names in this package, and a name that is
// not in the file is an agent that a new village does not have.
func TestVillageAgentsFile(t *testing.T) {
	dir := filepath.Join("..", "..", "infrastructure", "agents")
	data, err := os.ReadFile(filepath.Join(dir, "agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Realm   string
		Service struct{ Name string }
		Agents  []struct {
			Name             string
			Provider         string
			Expertise        []string
			DreamMode        string `json:"dream_mode"`
			InstructionsFile string `json:"instructions_file"`
			UsedByService    bool   `json:"used_by_service"`
		}
	}
	if err := json.Unmarshal(data, &set); err != nil {
		t.Fatal(err)
	}
	// llm-memory-api gives the engine's routes to this name only.
	if set.Realm != "salem" || set.Service.Name != "salem-engine" {
		t.Errorf("realm %q, service %q", set.Realm, set.Service.Name)
	}

	// The engine calls these. salem-news is a constant of the cascade package,
	// which imports this one.
	wanted := []string{VendorAgentName, GenericAgentName, VisitorAgentName, CourtMagistrateModel, "salem-news",
		// The villagers with a memory of their own (actor.llm_memory_agent).
		"zbbs-ezekiel-crane", "zbbs-gideon-marsh", "zbbs-hannah-boggs", "zbbs-john-ellis",
		"zbbs-josiah-thorne", "zbbs-malcolm-reid", "zbbs-prudence-ward"}
	// The server finds the agents that write the memories by these tags.
	tags := []string{"dream-sim", "dream-sim-soul", "dream-sim-people", "dream-sim-learnings"}
	files := []string{"agents.json"}
	for _, a := range set.Agents {
		if a.Provider != "openrouter" {
			t.Errorf("%s uses %s: a new owner has one key, for OpenRouter", a.Name, a.Provider)
		}
		if a.InstructionsFile != "" {
			files = append(files, a.InstructionsFile)
		}
		villager := strings.HasPrefix(a.Name, "zbbs-")
		if villager && (a.DreamMode != "sim" || a.InstructionsFile == "") {
			t.Errorf("%s needs dream_mode sim and instructions", a.Name)
		}
		if a.Name == VendorAgentName && a.DreamMode != "sim-shared" {
			t.Errorf("%s needs dream_mode sim-shared", a.Name)
		}
		writer := false
		for _, tag := range a.Expertise {
			if i := slices.Index(tags, tag); i >= 0 {
				tags = slices.Delete(tags, i, i+1)
				writer = true
			}
		}
		if a.UsedByService == writer {
			t.Errorf("%s: used_by_service is %v", a.Name, a.UsedByService)
		}
		if i := slices.Index(wanted, a.Name); i >= 0 {
			wanted = slices.Delete(wanted, i, i+1)
		}
	}
	if len(wanted) > 0 {
		t.Errorf("the engine calls %v, which the file does not have", wanted)
	}
	if len(tags) > 0 {
		t.Errorf("no agent has the expertise %v", tags)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !slices.Contains(files, e.Name()) {
			t.Errorf("%s is not used", e.Name())
		}
	}
}
