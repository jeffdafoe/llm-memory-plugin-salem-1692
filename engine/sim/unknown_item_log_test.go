package sim_test

import (
	"bytes"
	"log"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// unknown_item_log_test.go — LLM-1043. Each unknown item name an NPC reaches
// for writes one log line (actor, tool, name): every unknown name in a list,
// not just the first one the reject stops at, and the entrance tool named
// correctly when offer_trade or the PC route lowers onto PayWithItem.

// captureStdLog routes the standard logger to a buffer for the test. The
// world goroutine logs through the same global logger, so lines from a
// w.Send land here once Send returns.
func captureStdLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(prevOut)
		log.SetFlags(prevFlags)
	})
	return &buf
}

// liveCatalogKeys reads the LIVE catalog's keys on the world goroutine,
// sorted. Live, not the published snapshot: a failed command may not
// republish, so a mint inside one would not show in w.Published().
func liveCatalogKeys(t *testing.T, w *sim.World) string {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		keys := make([]string, 0, len(world.ItemKinds))
		for k := range world.ItemKinds {
			keys = append(keys, string(k))
		}
		sort.Strings(keys)
		return strings.Join(keys, ","), nil
	}})
	if err != nil {
		t.Fatalf("liveCatalogKeys: %v", err)
	}
	return res.(string)
}

// assertCatalogUnchanged fails if the live catalog's keys differ from before —
// LLM-1043: a rejected name never adds a kind, under any normalized key.
func assertCatalogUnchanged(t *testing.T, w *sim.World, before string) {
	t.Helper()
	if after := liveCatalogKeys(t, w); after != before {
		t.Errorf("catalog keys changed:\n  before %s\n  after  %s", before, after)
	}
}

func unknownNameLines(buf *bytes.Buffer) []string {
	var out []string
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.HasPrefix(line, "sim/items: unknown item name ") {
			out = append(out, line)
		}
	}
	return out
}

// TestUnknownItemLog_PayItemsListLogsEveryName — two unknown goods in one
// pay_items list: the offer rejects on the first, and both names are logged.
// The coin token in the list is steered before lookup and is not logged.
func TestUnknownItemLog_PayItemsListLogsEveryName(t *testing.T) {
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"bread": 10}},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"stew": 5}},
	})
	defer stop()
	buf := captureStdLog(t)

	_, err := w.Send(sim.PayWithItem("alice", "Bob", "stew", 1, 0, false, nil,
		[]sim.PayItemInput{{Item: "bread", Qty: 1}, {Item: "fizzbuzz", Qty: 1}, {Item: "moonbeam", Qty: 2}},
		0, 0, "", time.Now().UTC()))
	if err == nil || !strings.Contains(err.Error(), `unknown item kind "fizzbuzz"`) {
		t.Fatalf("want the reject on the first unknown good, got %v", err)
	}
	got := unknownNameLines(buf)
	want := []string{
		`sim/items: unknown item name actor=alice tool=pay_with_item name="fizzbuzz"`,
		`sim/items: unknown item name actor=alice tool=pay_with_item name="moonbeam"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("log lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestUnknownItemLog_QuoteLinesLogEveryName — the same for a sell quote's
// lines, attributed to the seller and the sell tool.
func TestUnknownItemLog_QuoteLinesLogEveryName(t *testing.T) {
	w, stop := buildQuoteTestWorld(t, "h1", "sc1", []quoteTestActor{
		{id: "aldous", displayName: "Aldous", kind: sim.KindNPCStateful, huddleID: "h1", inventory: map[sim.ItemKind]int{"ale": 3}},
		{id: "bea", displayName: "Bea", kind: sim.KindNPCStateful, huddleID: "h1"},
	})
	defer stop()
	buf := captureStdLog(t)

	_, err := w.Send(sim.SceneQuoteCreate("aldous", []sim.QuoteLineInput{
		{ItemName: "moonshine", Qty: 1}, {ItemName: "ale", Qty: 1}, {ItemName: "stardust", Qty: 1},
	}, 4, false, "", nil, time.Now().UTC()))
	if err == nil {
		t.Fatal("want a reject")
	}
	got := unknownNameLines(buf)
	want := []string{
		`sim/items: unknown item name actor=aldous tool=sell name="moonshine"`,
		`sim/items: unknown item name actor=aldous tool=sell name="stardust"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("log lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestUnknownItemLog_BuyPathNamesEntranceTool — the buy item's log line names
// the entrance from PayWithItemOpts.Tool, and pay_with_item when none is given.
func TestUnknownItemLog_BuyPathNamesEntranceTool(t *testing.T) {
	w, stop := buildPayWithItemWorld(t, "h1", "sc1", []pwiActor{
		{id: "alice", displayName: "Alice", kind: sim.KindNPCShared, huddleID: "h1", coins: 10},
		{id: "bob", displayName: "Bob", kind: sim.KindNPCShared, huddleID: "h1", inventory: map[sim.ItemKind]int{"stew": 5}},
	})
	defer stop()
	buf := captureStdLog(t)
	at := time.Now().UTC()

	if _, err := w.Send(sim.PayWithItem("alice", "Bob", "moonbeam", 1, 2, false, nil, nil, 0, 0, "", at,
		sim.PayWithItemOpts{Tool: "offer_trade"})); err == nil {
		t.Fatal("want a reject for the unknown buy item")
	}
	if _, err := w.Send(sim.PayWithItem("alice", "Bob", "stardust", 1, 2, false, nil, nil, 0, 0, "", at)); err == nil {
		t.Fatal("want a reject for the unknown buy item")
	}
	got := unknownNameLines(buf)
	want := []string{
		`sim/items: unknown item name actor=alice tool=offer_trade name="moonbeam"`,
		`sim/items: unknown item name actor=alice tool=pay_with_item name="stardust"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("log lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
