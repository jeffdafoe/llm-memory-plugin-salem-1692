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

// send_messenger.go — the send_messenger tool (LLM-1362). A maker sends the messenger to
// the absent buyer of a finished order: with the goods when it is paid in full, else with
// word that it is ready. Offered only with the line in "## Orders to deliver" that names
// it (perception.OrderView.CanSendMessenger).

// SendMessengerArgs is the decoded shape of the tool's arguments. Say is what the maker
// tells the messenger in his shop; the messenger's own words to the buyer are fixed.
type SendMessengerArgs struct {
	OrderID LenientID `json:"order_id"`
	Say     string    `json:"say"`
}

// MaxSendMessengerSayChars caps say. One spoken line to the messenger, as a summons's
// reason is.
const MaxSendMessengerSayChars = 220

// The bounds are restated as literals because schema bytes are static.
var sendMessengerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "order_id": {
            "type": "integer",
            "minimum": 1,
            "maximum": 18446744073709551615,
            "description": "The number of the finished order, from your 'Orders to deliver' section."
        },
        "say": {
            "type": "string",
            "maxLength": 220,
            "description": "Optional. What you say to the messenger when they come to your shop, in your own words."
        }
    },
    "required": ["order_id"],
    "additionalProperties": false
}`)

const sendMessengerDescription = "Send the messenger to a buyer who is not here, about an order of theirs that is finished. " +
	"If it is paid in full, the messenger takes the goods to the buyer and hands them over. " +
	"If money is still due, the messenger only brings word that it is ready, and the buyer comes to pay and collect. " +
	"The messenger comes to your shop for it, so you stay at your work. It costs nothing. This does not end your turn."

// DecodeSendMessengerArgs parses the raw arguments, with the checks JSON Schema states
// repeated for a provider that does not enforce them.
func DecodeSendMessengerArgs(raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, modelSafef("send_messenger: arguments must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var args SendMessengerArgs
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("send_messenger: malformed arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, modelSafef("send_messenger: trailing data after JSON object")
		}
		return nil, fmt.Errorf("send_messenger: malformed trailing data: %w", err)
	}
	if args.OrderID < 1 {
		return nil, modelSafef("send_messenger: order_id must be at least 1 (got %d)", args.OrderID)
	}
	if n := utf8.RuneCountInString(args.Say); n > MaxSendMessengerSayChars {
		return nil, modelSafef("send_messenger: say exceeds %d-character cap (got %d characters)", MaxSendMessengerSayChars, n)
	}
	return args, nil
}

// HandleSendMessenger is the CommitFn: a pure builder. The world checks are in
// sim.SendOrderMessenger.
func HandleSendMessenger(in HandlerInput) (sim.Command, error) {
	args, ok := in.Args.(SendMessengerArgs)
	if !ok {
		return sim.Command{}, fmt.Errorf("send_messenger: handler received unexpected args type %T", in.Args)
	}
	say := strings.TrimSpace(args.Say)
	if i := indexInvalidControlChar(say); i >= 0 {
		return sim.Command{}, modelSafef("send_messenger: say contains a disallowed control character at byte offset %d", i)
	}
	return sim.SendOrderMessenger(in.ActorID, sim.OrderID(args.OrderID), say, time.Now().UTC()), nil
}

// sendMessengerReceipt is the maker's tool result. It says what is still to come, so he
// does not read the buyer as told already.
func sendMessengerReceipt(r sim.OrderMessengerSentResult) string {
	if r.Carried {
		return fmt.Sprintf("[ok] %s is on the way to your shop for it, and will then take the goods of order #%d to %s. Keep them by until they are handed over. Go on with your work.",
			r.MessengerName, uint64(r.OrderID), r.BuyerName)
	}
	return fmt.Sprintf("[ok] %s is on the way to your shop for it, and will then take word of order #%d to %s. They do not know yet. Go on with your work.",
		r.MessengerName, uint64(r.OrderID), r.BuyerName)
}

// RegisterSendMessenger adds the send_messenger tool to r. It does not end the turn: the maker
// has usually just finished a batch, and may start the next one in the same turn.
func RegisterSendMessenger(r *Registry) error {
	return r.RegisterCommit(
		sendMessengerToolName,
		sendMessengerSchema,
		DecodeSendMessengerArgs,
		HandleSendMessenger,
		false,
		WithDescription(sendMessengerDescription),
	)
}
