package villagepeople

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// agentsFile is the list of accounts in infrastructure/agents, which create-agents.sh
// hands to llm-memory-api.
const agentsFile = "agents.json"

// WriteAgents copies the set of accounts in the directory from to the directory to,
// with the accounts of v's people in place of those of our own villagers. An account
// keeps the settings of the one that it replaces: model, limits and the like.
//
// name is the name of the village (sim.ParseVillageName). The texts are written for a
// village called Salem, and get the name here (LLM-1541).
func (v *Village) WriteAgents(from, to, name string) error {
	raw, err := os.ReadFile(filepath.Join(from, agentsFile))
	if err != nil {
		return err
	}
	// Kept as it is written, but for the accounts that are replaced. This package does
	// not know what else an account may have.
	var set map[string]json.RawMessage
	if err := json.Unmarshal(raw, &set); err != nil {
		return fmt.Errorf("%s: %w", agentsFile, err)
	}
	var agents []map[string]json.RawMessage
	if err := json.Unmarshal(set["agents"], &agents); err != nil {
		return fmt.Errorf("%s: agents: %w", agentsFile, err)
	}

	minds := map[string]*Mind{} // by the account they replace
	for _, p := range v.People {
		if p.Mind == nil {
			continue
		}
		for _, pl := range places {
			if pl.Actor == p.Actor {
				minds[pl.OurAgent] = p.Mind
			}
		}
	}
	files := map[string][]byte{}
	for _, a := range agents {
		text := func(key string) string {
			var s string
			_ = json.Unmarshal(a[key], &s) // absent is ""
			return s
		}
		file := text("instructions_file")
		if mind := minds[text("name")]; mind != nil {
			delete(minds, text("name"))
			file = mind.Agent + ".md"
			files[file] = []byte(mind.Instructions)
			for key, value := range map[string]string{"name": mind.Agent, "personality": mind.Character + ".", "instructions_file": file} {
				if a[key], err = json.Marshal(value); err != nil {
					return err
				}
			}
			continue
		}
		if file == "" {
			continue
		}
		if files[file], err = os.ReadFile(filepath.Join(from, file)); err != nil {
			return err
		}
	}
	if len(minds) > 0 {
		return fmt.Errorf("%s has no account for %d of our own villagers", agentsFile, len(minds))
	}
	if set["agents"], err = json.Marshal(agents); err != nil {
		return err
	}
	list, err := json.Marshal(set)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, list, "", "    "); err != nil {
		return err
	}
	out.WriteByte('\n')
	files[agentsFile] = out.Bytes()

	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	for file, data := range files {
		// The accounts called salem-... keep their names: those are in small letters.
		data = []byte(sim.NameVillageIn(string(data), name))
		if err := os.WriteFile(filepath.Join(to, file), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
