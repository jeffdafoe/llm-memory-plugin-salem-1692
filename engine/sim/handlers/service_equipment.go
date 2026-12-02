package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// service_equipment.go — the wright's equipment-service job tool (LLM-1092).
//
// The wright has sold the service (an open order) and now does the work: a
// timed activity INSIDE the owner's business. Like repair, the tool takes NO
// arguments — the business he stands inside, and his open order on it, fully
// determine the job. HandleServiceEquipment is a pure builder; the returned
// sim.StartEquipmentService Command runs on the world goroutine and does all
// world-state validation (he is the wright, he stands inside a business whose
// owner holds an open equipment order from him, the job is still needed, the
// stone is in hand) and opens the window. The stone is drawn, the equipment
// reset and any balance collected when the window completes (sim/wright_service.go).

// serviceEquipmentToolName is the tool's name, shared by the registration and
// the advertising gate (tool_gating.go).
const serviceEquipmentToolName = "service_equipment"

// serviceEquipmentSchema is the JSON Schema shipped to the LLM provider — an
// empty object; the tool takes no arguments.
var serviceEquipmentSchema = json.RawMessage(`{
    "type": "object",
    "properties": {},
    "required": [],
    "additionalProperties": false
}`)

// serviceEquipmentDescription is advertised to the model. gateTools offers the
// tool only when the rounds cue names a job he can start where he stands, so
// the description can assume that context.
const serviceEquipmentDescription = "Service the equipment of the business you stand inside, for the owner who paid you for it. " +
	"You work at it for a while (stay inside until it's done). " +
	"You need a whetstone in your pack; it is used up when the work is finished, and any coins still owed are paid then."

// DecodeServiceEquipmentArgs parses the raw tool-call arguments. The tool
// takes no args, so this accepts an empty payload or a bare "{}" and rejects
// anything else (any field, trailing data, a non-object) — the repair decoder's
// posture.
func DecodeServiceEquipmentArgs(raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return struct{}{}, nil
	}
	if trimmed[0] != '{' {
		return nil, modelSafef("service_equipment: arguments must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var args struct{}
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("service_equipment: malformed arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, modelSafef("service_equipment: trailing data after JSON object")
		}
		return nil, fmt.Errorf("service_equipment: malformed trailing data: %w", err)
	}
	return args, nil
}

// HandleServiceEquipment is the CommitFn for the tool. Pure builder — all
// world-state validation runs inside the returned Command on the world goroutine.
func HandleServiceEquipment(in HandlerInput) (sim.Command, error) {
	return sim.StartEquipmentService(in.ActorID), nil
}

// RegisterServiceEquipment adds the tool to r as a ClassCommit entry.
//
// terminalOnSuccess is TRUE, matching repair (LLM-443): a started job opens a
// timed window, so a second start this tick bounces "already busy" and a move
// abandons it — nothing useful chains after starting it.
//
// Advertising is gated at the prompt layer by gateTools (offered only with the
// rounds cue's start line), but it stays AvailabilityAvailable in the registry
// so a call that does arrive is still dispatchable; sim.StartEquipmentService
// is the authoritative gate.
func RegisterServiceEquipment(r *Registry) error {
	return r.RegisterCommit(
		serviceEquipmentToolName,
		serviceEquipmentSchema,
		DecodeServiceEquipmentArgs,
		HandleServiceEquipment,
		true, // terminal: a started job ends the tick (the repair posture, LLM-443)
		WithDescription(serviceEquipmentDescription),
	)
}
