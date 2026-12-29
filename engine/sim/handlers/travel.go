package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// travel.go — the tool travel (LLM-1551). When he may go, and what becomes of it, is in
// sim/travel.go.

const travelToolName = "travel"

// TravelArgs is the arguments. Village is the name as he reads it.
type TravelArgs struct {
	Village string     `json:"village"`
	Nights  LenientInt `json:"nights"`
	Say     string     `json:"say"`
}

const maxTravelVillageChars = 128

var travelSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "village": {
            "type": "string",
            "minLength": 1,
            "maxLength": 128,
            "description": "The village to go to, by the name that you read."
        },
        "nights": {
            "type": "integer",
            "minimum": 1,
            "maximum": 3,
            "description": "How many nights you stay there. You come home on the morning after the last one."
        },
        "say": {
            "type": "string",
            "maxLength": 1000,
            "description": "Optional. What you say to whoever is with you before you go, for example where you are going and when you will be back."
        }
    },
    "required": ["village", "nights"],
    "additionalProperties": false
}`)

const travelDescription = "Set out for another village and stay there for one to three nights. You walk to the signpost of its road, and the journey begins there. You take your clothes, some coins and something to eat; the rest of what is yours stays at home. While you are away you cannot do anything here. Put any parting words in say; do not speak separately. This ends your turn."

// DecodeTravelArgs parses the arguments. What is wrong with them the model reads.
func DecodeTravelArgs(raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, modelSafef("travel: arguments must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var args TravelArgs
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("travel: malformed arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, modelSafef("travel: trailing data after JSON object")
	}
	args.Village = strings.TrimSpace(args.Village)
	if args.Village == "" {
		return nil, modelSafef("travel: village is required")
	}
	if utf8.RuneCountInString(args.Village) > maxTravelVillageChars {
		return nil, modelSafef("travel: village is longer than %d characters", maxTravelVillageChars)
	}
	if args.Nights < 1 || args.Nights > sim.MaxGuestNights {
		return nil, modelSafef("travel: nights must be 1 to %d (got %d)", sim.MaxGuestNights, args.Nights)
	}
	if n := utf8.RuneCountInString(args.Say); n > MaxSpeakTextChars {
		return nil, modelSafef("travel: say exceeds %d-character cap (got %d characters)", MaxSpeakTextChars, n)
	}
	return args, nil
}

// HandleTravel builds the command, which checks everything on the world goroutine.
func HandleTravel(in HandlerInput) (sim.Command, error) {
	args, ok := in.Args.(TravelArgs)
	if !ok {
		return sim.Command{}, fmt.Errorf("travel: handler received unexpected args type %T", in.Args)
	}
	say := strings.TrimSpace(args.Say)
	if i := indexInvalidControlChar(say); i >= 0 {
		return sim.Command{}, modelSafef("travel: say contains a disallowed control character at byte offset %d", i)
	}
	if err := checkUtteranceText("travel", "say", say); err != nil {
		return sim.Command{}, err
	}
	return sim.ChooseTravel(in.ActorID, args.Village, int(args.Nights), say, in.HasNewNews, time.Now().UTC()), nil
}

func travelReceipt(say string, r sim.TravelChosen) string {
	nights := "one night"
	if r.Nights > 1 {
		nights = fmt.Sprintf("%d nights", r.Nights)
	}
	way := "You take your pack and set out for the signpost of the " + r.Road
	if r.AtSign {
		way = "You stand at the signpost with your pack"
	}
	return fmt.Sprintf("[ok] %s%s. From there you go to %s, for %s.", sayEcho(say, r.Announced, r.SayRefused), way, r.Village, nights)
}
