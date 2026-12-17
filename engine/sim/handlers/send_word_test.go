package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
)

func TestDecodeSendWordArgs(t *testing.T) {
	got, err := DecodeSendWordArgs(json.RawMessage(`{"order_id": 18215, "say": "Tell her it is done."}`))
	if err != nil || got.(SendWordArgs) != (SendWordArgs{OrderID: 18215, Say: "Tell her it is done."}) {
		t.Fatalf("decoded %+v, %v", got, err)
	}
	for _, bad := range []string{`[]`, `{}`, `{"order_id": 0}`, `{"order_id": 1, "to": "Elizabeth"}`, `{"order_id": 1} {}`,
		`{"order_id": 1, "say": "` + strings.Repeat("a", MaxSendWordSayChars+1) + `"}`} {
		if _, err := DecodeSendWordArgs(json.RawMessage(bad)); err == nil {
			t.Errorf("%.40s decoded, want an error", bad)
		}
	}
}

// The tool is offered exactly when an order allows it.
func TestGateTools_SendWord(t *testing.T) {
	r := NewRegistry()
	if err := RegisterSendWord(r); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		setBy *perception.SetByView
		want  int
	}{
		{"not finished", nil, 0},
		{"finished, nobody to send", &perception.SetByView{}, 0},
		{"she knows", &perception.SetByView{WordGiven: true}, 0},
		{"he can send", &perception.SetByView{Messenger: "Zechariah Fox"}, 1},
	} {
		p := perception.Payload{PendingDeliveriesFromMe: []perception.OrderView{{Item: "shovel", SetBy: tc.setBy}}}
		if got := specNameSet(gateTools(r, p, nil))[sendWordToolName]; got != tc.want {
			t.Errorf("%s: send_word offered %d times, want %d", tc.name, got, tc.want)
		}
	}
}

func TestSendWordReceipt(t *testing.T) {
	vc := &ValidatedCall{Name: sendWordToolName}
	got := commitResultContent(vc, sim.OrderWordSentResult{OrderID: 18215, MessengerName: "Zechariah Fox", BuyerName: "Elizabeth Ellis"})
	want := "[ok] Zechariah Fox is on the way to your shop for it, and will then take word of order #18215 to Elizabeth Ellis. They do not know yet. Go on with your work."
	if got != want {
		t.Errorf("receipt = %q", got)
	}
}
