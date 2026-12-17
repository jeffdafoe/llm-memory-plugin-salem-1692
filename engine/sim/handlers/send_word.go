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

// send_word.go — the send_word tool (LLM-1362). A maker sends the messenger to tell
// an absent buyer that their finished order is ready. Offered only with the line in
// "## Orders to deliver" that names it (perception.OrderView.CanSendWord).

// SendWordArgs is the decoded shape of the tool's arguments. Say is what the maker
// tells the messenger in his shop; the messenger's own words to the buyer are fixed.
type SendWordArgs struct {
	OrderID LenientID `json:"order_id"`
	Say     string    `json:"say"`
}

// MaxSendWordSayChars caps say. One spoken line to the messenger, as a summons's
// reason is.
const MaxSendWordSayChars = 220

// The bounds are restated as literals because schema bytes are static.
var sendWordSchema = json.RawMessage(`{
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

const sendWordDescription = "Send the messenger to tell a buyer who is not here that the order they placed is finished and waits at your shop. " +
	"The messenger comes to your shop for it, so you stay at your work. It costs nothing. " +
	"The goods stay with you until the buyer comes for them. Sending word does not end your turn."

// DecodeSendWordArgs parses the raw arguments, with the checks JSON Schema states
// repeated for a provider that does not enforce them.
func DecodeSendWordArgs(raw json.RawMessage) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, modelSafef("send_word: arguments must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var args SendWordArgs
	if err := dec.Decode(&args); err != nil {
		return nil, fmt.Errorf("send_word: malformed arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, modelSafef("send_word: trailing data after JSON object")
		}
		return nil, fmt.Errorf("send_word: malformed trailing data: %w", err)
	}
	if args.OrderID < 1 {
		return nil, modelSafef("send_word: order_id must be at least 1 (got %d)", args.OrderID)
	}
	if n := utf8.RuneCountInString(args.Say); n > MaxSendWordSayChars {
		return nil, modelSafef("send_word: say exceeds %d-character cap (got %d characters)", MaxSendWordSayChars, n)
	}
	return args, nil
}

// HandleSendWord is the CommitFn: a pure builder. The world checks are in
// sim.SendOrderWord.
func HandleSendWord(in HandlerInput) (sim.Command, error) {
	args, ok := in.Args.(SendWordArgs)
	if !ok {
		return sim.Command{}, fmt.Errorf("send_word: handler received unexpected args type %T", in.Args)
	}
	say := strings.TrimSpace(args.Say)
	if i := indexInvalidControlChar(say); i >= 0 {
		return sim.Command{}, modelSafef("send_word: say contains a disallowed control character at byte offset %d", i)
	}
	return sim.SendOrderWord(in.ActorID, sim.OrderID(args.OrderID), say, time.Now().UTC()), nil
}

// sendWordReceipt is the maker's tool result. It says what is still to come, so he
// does not read the buyer as told already.
func sendWordReceipt(r sim.OrderWordSentResult) string {
	return fmt.Sprintf("[ok] %s is on the way to your shop for it, and will then take word of order #%d to %s. They do not know yet. Go on with your work.",
		r.MessengerName, uint64(r.OrderID), r.BuyerName)
}

// RegisterSendWord adds the send_word tool to r. It does not end the turn: the maker
// has usually just finished a batch, and may start the next one in the same turn.
func RegisterSendWord(r *Registry) error {
	return r.RegisterCommit(
		sendWordToolName,
		sendWordSchema,
		DecodeSendWordArgs,
		HandleSendWord,
		false,
		WithDescription(sendWordDescription),
	)
}
