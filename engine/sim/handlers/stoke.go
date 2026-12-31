package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// stoke.go — hearth stoke tool registration + handler (LLM-412). The repair
// tool's shape with firewood for nails: the actor responsible for a
// structure's hearth (its owner, or a worker hired by the owner — tending the
// fire is work, not leaving) feeds the fire, a timed activity that consumes
// firewood and extends the hearth's burn. The tool takes NO arguments — the
// actor's situation fully determines the target. HandleStoke is a pure
// builder; sim.StartStoke runs on the world goroutine and does all
// world-state validation (responsibility, inside the structure, fire actually
// low, firewood count), consumes the wood, and opens the SourceActivity
// window. The fire-extension lands at completion via the activity sweep.

// stokeSchema is the JSON Schema shipped to the LLM provider — an empty
// object; stoke takes no arguments.
var stokeSchema = json.RawMessage(`{
    "type": "object",
    "properties": {},
    "required": [],
    "additionalProperties": false
}`)

// stokeDescription is advertised to the model. gateTools only offers this tool
// when the hearth cue shows (responsible, inside, fire out/low), so the
// description can assume that context.
const stokeDescription = "Feed the hearth fire here with firewood from your pack. This is a short job: " +
	"you tend the fire for a moment (stay put until it's done) and it uses firewood you carry. " +
	"A burning fire warms the room and everyone in it."

// townStokeDescription takes its place for the constable at the town's fire (LLM-1580).
const townStokeDescription = "Feed the hearth fire here with the town's firewood from the pile by the door. This is a short job: " +
	"you tend the fire for a moment (stay put until it's done). A burning fire warms the room and everyone in it."

// DecodeStokeArgs parses the raw tool-call arguments. stoke takes no args.
func DecodeStokeArgs(raw json.RawMessage) (any, error) { return decodeNoArgs("stoke", raw) }

// decodeNoArgs is the decoder of a tool without arguments: it accepts an empty payload or a
// bare "{}" and rejects anything else.
func decodeNoArgs(tool string, raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return struct{}{}, nil
	}
	if trimmed[0] != '{' {
		return nil, modelSafef("%s: arguments must be a JSON object", tool)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var args struct{}
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("%s: malformed arguments: %w", tool, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, modelSafef("%s: trailing data after JSON object", tool)
		}
		return nil, fmt.Errorf("%s: malformed trailing data: %w", tool, err)
	}
	return args, nil
}

// HandleStoke is the CommitFn for the stoke tool. Pure builder — all
// world-state validation runs inside the returned sim.StartStoke Command on
// the world goroutine.
func HandleStoke(in HandlerInput) (sim.Command, error) {
	return sim.StartStoke(in.ActorID), nil
}

// RegisterStoke adds the stoke tool to r as a ClassCommit entry,
// AvailabilityAvailable. terminalOnSuccess is TRUE, matching gather (LLM-175): a
// started stoke opens a timed window, so a second stoke this tick bounces "already
// busy" and a move abandons the window — nothing useful chains after starting it.
// Ending the tick kills the within-tick re-fire storm a weak model fell into (LLM-443:
// a keeper stoked, then hammered stoke to the round budget against the "already busy"
// reject); the fire extension still lands next tick via the source-activity completion
// sweep. A word said over the shoulder rides the narration on the stoke call itself —
// speak is terminal too (LLM-321), so it was never a same-tick follow-on anyway.
//
// Advertising is gated at the prompt layer by gateTools (offered only with
// the hearth cue: responsible for the hearth, inside its structure, fire
// out/low) — but it stays AvailabilityAvailable so a call that arrives is
// still dispatchable; sim.StartStoke is the authoritative gate. Deliberately
// NOT in laborAbandonTools: a hired hand stoking the employer's fire is doing
// the job, not leaving it (the work-vs-leaving principle, LLM-412).
func RegisterStoke(r *Registry) error {
	return r.RegisterCommit(
		"stoke",
		stokeSchema,
		DecodeStokeArgs,
		HandleStoke,
		true, // terminal: a started stoke ends the tick (LLM-443)
		WithDescription(stokeDescription),
	)
}
