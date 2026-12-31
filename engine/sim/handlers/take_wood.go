package handlers

import (
	"encoding/json"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// take_wood.go — LLM-1581. Taking a load of firewood home from the town's pile. It has no
// arguments: where they stand and where they live say it all. gateTools offers it with
// "## The town's woodpile" and nowhere else; sim.TakeTownWood checks everything again.

const takeWoodToolName = "take_wood"

const takeWoodDescription = "Carry a load of firewood home from the town's woodpile here. It goes on the pile of your own house, " +
	"not in your pack. It says above whether your house has a right to it."

// HandleTakeWood is the CommitFn for take_wood.
func HandleTakeWood(in HandlerInput) (sim.Command, error) {
	return sim.TakeTownWood(in.ActorID), nil
}

// decodeTakeWoodArgs takes an empty object, as stoke does.
func decodeTakeWoodArgs(raw json.RawMessage) (any, error) { return decodeNoArgs(takeWoodToolName, raw) }

// RegisterTakeWood adds take_wood as a ClassCommit entry. Terminal, so that nobody takes one
// load after another in the same turn.
func RegisterTakeWood(r *Registry) error {
	return r.RegisterCommit(takeWoodToolName, stokeSchema, decodeTakeWoodArgs, HandleTakeWood, true, WithDescription(takeWoodDescription))
}
