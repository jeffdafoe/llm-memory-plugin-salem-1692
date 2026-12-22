package handlers

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// offer_lines_test.go — LLM-1316. pay_with_item's lines from the model's JSON to
// the ledger, and the text the buyer gets back.

func TestDecodePayWithItem_Lines(t *testing.T) {
	two := offerLineList{{Item: "flour", Qty: 5}, {Item: "meat", Qty: 2}}
	for _, tc := range []struct {
		name  string
		json  string
		want  offerLineList
		wrong string
	}{
		{"plain", `{"seller":"Bob","lines":[{"item":"flour","qty":5},{"item":"meat","qty":2}],"amount":52,"consume_now":false}`, two, ""},
		{"the array as a string", `{"seller":"Bob","lines":"[{\"item\":\"flour\",\"qty\":5},{\"item\":\"meat\",\"qty\":2}]","amount":52,"consume_now":false}`, two, ""},
		{"quantities as strings, and sell's item_kind", `{"seller":"Bob","lines":[{"item_kind":"flour","qty":"5"},{"item":"meat","qty":2}],"amount":52,"consume_now":false}`, two, ""},
		{"null beside item and qty", `{"seller":"Bob","item":"flour","qty":5,"lines":null,"amount":40,"consume_now":false}`, nil, ""},
		{"empty beside item and qty", `{"seller":"Bob","item":"flour","qty":5,"lines":[],"amount":40,"consume_now":false}`, nil, ""},
		{"empty string beside item and qty", `{"seller":"Bob","item":"flour","qty":5,"lines":"","amount":40,"consume_now":false}`, nil, ""},
		{"neither lines nor item", `{"seller":"Bob","lines":[],"amount":40,"consume_now":false}`, nil, "item is required"},
		{"a line with no item", `{"seller":"Bob","lines":[{"qty":5}],"amount":40,"consume_now":false}`, nil, "lines[0].item is required"},
		{"a line with no qty", `{"seller":"Bob","lines":[{"item":"flour"}],"amount":40,"consume_now":false}`, nil, "lines[0].qty"},
		{"a price on a line", `{"seller":"Bob","lines":[{"item":"flour","qty":5,"amount":40}],"amount":40,"consume_now":false}`, nil, "lines must be an array of goods"},
		{"a list of names", `{"seller":"Bob","lines":["flour","meat"],"amount":40,"consume_now":false}`, nil, "lines must be an array of goods"},
		{"too many", `{"seller":"Bob","lines":[` + strings.TrimSuffix(strings.Repeat(`{"item":"flour","qty":1},`, 9), ",") + `],"amount":40,"consume_now":false}`, nil, "too many lines"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodePayWithItemArgs(json.RawMessage(tc.json))
			if tc.wrong != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wrong) {
					t.Fatalf("err = %v, want %q", err, tc.wrong)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if lines := got.(PayWithItemArgs).Lines; len(lines) != len(tc.want) || (len(lines) > 0 && !reflect.DeepEqual(lines, tc.want)) {
				t.Errorf("lines = %+v, want %+v", lines, tc.want)
			}
		})
	}
}

// placeFromJSON runs one pay_with_item call the way the harness does: decode,
// build, commit, and the text the model gets back.
func placeFromJSON(t *testing.T, w *sim.World, raw string) (sim.PayWithItemResult, string) {
	t.Helper()
	args, err := DecodePayWithItemArgs(json.RawMessage(raw))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	cmd, err := HandlePayWithItem(HandlerInput{ActorID: "alice", AttemptID: "tk-1", HasNewNews: true, Args: args})
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	res, err := cmd.Fn(w)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	return res.(sim.PayWithItemResult), commitResultContent(&ValidatedCall{Name: "pay_with_item", DecodedArgs: args}, res)
}

// TestPayWithItem_LinesEndToEnd: both goods reach the ledger, and the buyer is told
// both are before the seller, with no warning about words the offer carries.
func TestPayWithItem_LinesEndToEnd(t *testing.T) {
	w := buildPayResponseWorld(t)
	w.Actors["bob"].Inventory["ale"] = 3
	w.Actors["bob"].Inventory["bread"] = 3
	placed, text := placeFromJSON(t, w,
		`{"seller":"Bob","lines":[{"item":"bread","qty":2},{"item":"ale","qty":1}],"amount":4,"consume_now":false,"say":"Two loaves and an ale for four."}`)
	want := []sim.QuoteLine{{ItemKind: "bread", Qty: 2}, {ItemKind: "ale", Qty: 1}}
	if e := w.PayLedger[placed.LedgerID]; e == nil || !reflect.DeepEqual(e.Lines, want) {
		t.Fatalf("entry = %+v, want both goods", e)
	}
	if !strings.Contains(text, "Your offer to buy 2 bread and 1 ale is before Bob") {
		t.Errorf("result = %q, want both goods named", text)
	}
	if strings.Contains(text, "you spoke of") {
		t.Errorf("result warns of words the offer carries: %q", text)
	}
	if strings.Contains(text, "0 ") {
		t.Errorf("result names an empty quantity: %q", text)
	}
}

// TestPayWithItem_OneLineReadsAsOneGood: a list of one good is an ordinary offer.
func TestPayWithItem_OneLineReadsAsOneGood(t *testing.T) {
	w := buildPayResponseWorld(t)
	w.Actors["bob"].Inventory["bread"] = 3
	placed, text := placeFromJSON(t, w, `{"seller":"Bob","lines":[{"item":"bread","qty":1},{"item":"bread","qty":1}],"amount":4,"consume_now":false}`)
	if e := w.PayLedger[placed.LedgerID]; e.ItemKind != "bread" || e.Qty != 2 || len(e.Lines) != 0 {
		t.Errorf("entry = %+v, want 2 bread in the one-good fields", e)
	}
	if !strings.Contains(text, "Your offer to buy 2 bread is before Bob") {
		t.Errorf("result = %q", text)
	}
}

// LLM-1429: what the buyer reads of an offer or of a settled lot has the catalog's words,
// with or without a spoken line, and whatever the buyer called the good.
func TestPayWithItem_ResultNamesGoodsInWords(t *testing.T) {
	const lot = `"lines":[{"item":"bread","qty":2},{"item":"ale","qty":1}]`
	for _, tc := range []struct{ name, call, want string }{
		{"one", `"item":"bread","qty":1`, "1 loaf of bread"},
		{"several", `"item":"Bread","qty":2`, "2 loaves of bread"},
		{"called by its words", `"item":"loaves of bread","qty":2`, "2 loaves of bread"},
		{"with a spoken line", `"item":"bread","qty":2,"say":"Two loaves, if you please."`, "2 loaves of bread"},
		{"one good listed twice", `"lines":[{"item":"bread","qty":1},{"item":"bread","qty":1}]`, "2 loaves of bread"},
		{"several goods", lot, "2 loaves of bread and 1 tankard of ale"},
	} {
		w := payWorldWithWords(t)
		_, text := placeFromJSON(t, w, `{"seller":"Bob",`+tc.call+`,"amount":4,"consume_now":false}`)
		if want := "Your offer to buy " + tc.want + " is before Bob"; !strings.Contains(text, want) {
			t.Errorf("%s: result = %q, want %q", tc.name, text, want)
		}
	}

	for _, tc := range []struct {
		lines []sim.QuoteLineInput
		want  string
	}{
		{[]sim.QuoteLineInput{{ItemName: "bread", Qty: 2}}, "2 loaves of bread"},
		{[]sim.QuoteLineInput{{ItemName: "bread", Qty: 2}, {ItemName: "ale", Qty: 1}}, "2 loaves of bread and 1 tankard of ale"},
	} {
		w := payWorldWithWords(t)
		if _, err := sim.EnsureColocatedHuddle("bob", time.Now().UTC()).Fn(w); err != nil {
			t.Fatal(err)
		}
		res, err := sim.SceneQuoteCreate("bob", tc.lines, 4, false, "", nil, time.Now().UTC()).Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		placed, text := placeFromJSON(t, w, fmt.Sprintf(`{"quote_id":%d,"amount":4}`, res.(sim.SceneQuoteCreateResult).QuoteID))
		if want := "you pay Bob 4 coins for " + tc.want + "."; placed.State != sim.PayLedgerStateAccepted || !strings.Contains(text, want) {
			t.Errorf("result = %q (%s), want %q", text, placed.State, want)
		}
	}
}

// payWorldWithWords is buildPayResponseWorld with Bob's goods in stock and counting nouns
// for them.
func payWorldWithWords(t *testing.T) *sim.World {
	t.Helper()
	w := buildPayResponseWorld(t)
	w.Actors["bob"].Inventory["bread"], w.Actors["bob"].Inventory["ale"] = 3, 3
	kinds := maps.Clone(w.ItemKinds)
	for kind, words := range map[sim.ItemKind][2]string{"bread": {"loaf of bread", "loaves of bread"}, "ale": {"tankard of ale", "tankards of ale"}} {
		def := *kinds[kind]
		def.DisplayLabelSingular, def.DisplayLabelPlural = words[0], words[1]
		kinds[kind] = &def
	}
	w.ItemKinds = kinds
	return w
}

// TestPayOfferKey_Lines: the same goods in another order are the same offer within
// a turn; other goods are another offer.
func TestPayOfferKey_Lines(t *testing.T) {
	key := func(lines ...offerLineArg) string {
		k, ok := payOfferKey(&ValidatedCall{Name: "pay_with_item", DecodedArgs: PayWithItemArgs{Seller: "Bob", Lines: lines}})
		if !ok {
			t.Fatalf("no key for %+v", lines)
		}
		return k
	}
	flour, meat, nail := offerLineArg{Item: "Flour", Qty: 5}, offerLineArg{Item: "meat", Qty: 2}, offerLineArg{Item: "nail", Qty: 1}
	if key(flour, meat) != key(meat, offerLineArg{Item: "flour", Qty: 9}) {
		t.Error("the same goods in another order and quantity have another key")
	}
	if key(flour, meat) == key(flour, nail) {
		t.Error("other goods have the same key")
	}
}

// TestPayOfferWarrants_CarryLines: the seller's and the buyer's wake carry the goods.
func TestPayOfferWarrants_CarryLines(t *testing.T) {
	w := buildPayResponseWorld(t)
	RegisterPayWithItemHandlers(w)
	w.Actors["bob"].Inventory["ale"] = 3
	w.Actors["bob"].Inventory["bread"] = 3
	placed, _ := placeFromJSON(t, w, `{"seller":"Bob","lines":[{"item":"bread","qty":2},{"item":"ale","qty":1}],"amount":4,"consume_now":false}`)
	want := w.PayLedger[placed.LedgerID].Lines
	var offered, countered bool
	for _, m := range w.Actors["bob"].Warrants {
		if r, ok := m.Reason.(sim.PayOfferWarrantReason); ok {
			offered = reflect.DeepEqual(r.Lines, want)
		}
	}
	if _, err := sim.CounterPay("bob", placed.LedgerID, 6, nil, "", w.PayLedger[placed.LedgerID].CreatedAt).Fn(w); err != nil {
		t.Fatal(err)
	}
	for _, m := range w.Actors["alice"].Warrants {
		if r, ok := m.Reason.(sim.PayResolvedWarrantReason); ok {
			countered = reflect.DeepEqual(r.Lines, want)
		}
	}
	if !offered || !countered {
		t.Errorf("seller's offer wake has the goods = %v, buyer's counter wake = %v, want both", offered, countered)
	}
}
