package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
	"unicode/utf8"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// pay_wage.go — LLM-1536: an employer pays all or part of a wage that he could not pay when
// the job ended. The rules are sim.PayWage's.

// PayWageArgs is the decoded shape of the pay_wage tool's arguments.
type PayWageArgs struct {
	LaborID LenientID   `json:"labor_id"`
	Amount  int         `json:"amount"`
	Goods   payItemList `json:"goods"`
	Say     string      `json:"say"`
}

var payWageSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "labor_id": {
            "type": "integer",
            "minimum": 1,
            "description": "The numeric labor ID of the finished work. Your perception of the unpaid wage gives it."
        },
        "amount": {
            "type": "integer",
            "minimum": 0,
            "description": "How many coins you hand over now: all that you owe, or fewer if you have fewer. 0 or left out when the wage is owed in goods alone."
        },
        "goods": {
            "type": "array",
            "maxItems": 8,
            "items": {
                "type": "object",
                "properties": {
                    "item": {"type": "string", "minLength": 1, "maxLength": 64, "description": "A good that is part of the wage you owe."},
                    "qty": {"type": "integer", "minimum": 1, "description": "How many of it you hand over now."}
                },
                "required": ["item", "qty"],
                "additionalProperties": false
            },
            "description": "Only when the wage is owed in goods: the ones you hand over now."
        },
        "say": {
            "type": "string",
            "maxLength": 1000,
            "description": "What you say aloud as you pay, in your own voice (e.g. 'Here are five of the six I owe you, and the last when I have it.'). Spoken to the worker."
        }
    },
    "required": ["labor_id"],
    "additionalProperties": false
}`)

const payWageDescription = "Pay a wage you still owe for finished work: all of it, or part of it now and the rest later. " +
	"The coins go from your purse into the worker's hand, while the two of you are in conversation. " +
	"Set `labor_id`, `amount`, and your words in `say`. " +
	"This is the only way to pay it: telling them that you pay, with the speak tool or in the words of another trade, moves no coin."

// DecodePayWageArgs parses the raw pay_wage arguments. What is owed and held is checked in
// sim.PayWage.
func DecodePayWageArgs(raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, modelSafef("pay_wage: arguments must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var args PayWageArgs
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("pay_wage: malformed arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, modelSafef("pay_wage: trailing data after JSON object")
	}
	if args.LaborID < 1 {
		return nil, modelSafef("pay_wage: labor_id must be at least 1 (got %d)", args.LaborID)
	}
	if args.Amount < 0 {
		return nil, modelSafef("pay_wage: amount must be 0 or more (got %d)", args.Amount)
	}
	if err := validatePayItemsDecode("pay_wage", "goods", args.Goods); err != nil {
		return nil, err
	}
	if n := utf8.RuneCountInString(args.Say); n > MaxSpeakTextChars {
		return nil, modelSafef("pay_wage: say exceeds %d-character cap (got %d characters)", MaxSpeakTextChars, n)
	}
	return args, nil
}

// HandlePayWage is the CommitFn for the pay_wage tool.
func HandlePayWage(in HandlerInput) (sim.Command, error) {
	args, ok := in.Args.(PayWageArgs)
	if !ok {
		return sim.Command{}, fmt.Errorf("pay_wage: handler received unexpected args type %T", in.Args)
	}
	goods, err := buildPayItemInputs("pay_wage", "goods", args.Goods)
	if err != nil {
		return sim.Command{}, err
	}
	say, err := normalizeSayLine("pay_wage", args.Say)
	if err != nil {
		return sim.Command{}, err
	}
	return sim.PayWage(in.ActorID, sim.LaborID(args.LaborID), args.Amount, goods, say, in.HasNewNews, time.Now().UTC()), nil
}
