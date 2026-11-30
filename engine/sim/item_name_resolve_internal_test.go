package sim

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"testing"
)

// Internal tests for item_name_resolve.go (LLM-1043): the normalized-key
// lookup, the no-mint guarantee, and the unknown-name log line.

func TestNormalizeItemNameKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"a pinch of Dried Chamomile", "dried_chamomile"},
		{"Dried Chamomile", "dried_chamomile"},
		{"  Lavender sprigs ", "lavender_sprigs"},
		{"a bowl of stew", "stew"},
		{"the Moonbeam", "moonbeam"},
		{"some   spaced   thing", "spaced_thing"},
		{"chamomile", "chamomile"},
		{"!?!", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := normalizeItemNameKey(c.in); got != c.want {
			t.Errorf("normalizeItemNameKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// captureLog sends the standard logger to a buffer for the test's duration.
func captureLog(t *testing.T) *bytes.Buffer {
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

// TestResolveToolItemKind_NormalizedKeyFindsRealKind: the lookup pass resolves
// names the label passes miss — a quantity phrase in front, a multi-word key
// written with spaces — to the REAL kind, and writes no log line.
func TestResolveToolItemKind_NormalizedKeyFindsRealKind(t *testing.T) {
	w := &World{ItemKinds: map[ItemKind]*ItemKindDef{
		"stew":            {Name: "stew", DisplayLabel: "Stew"},
		"dried_chamomile": {Name: "dried_chamomile", DisplayLabel: "Chamomile"},
	}}
	buf := captureLog(t)
	cases := map[string]ItemKind{
		"a bowl of stew":             "stew",
		"dried chamomile":            "dried_chamomile",
		"a pinch of Dried Chamomile": "dried_chamomile",
	}
	for in, want := range cases {
		got, ok := resolveToolItemKind(w, "hannah", "consume", in)
		if !ok || got != want {
			t.Errorf("resolveToolItemKind(%q) = (%q, %v), want (%q, true)", in, got, ok, want)
		}
	}
	if buf.Len() != 0 {
		t.Errorf("a resolved name must not log; got %q", buf.String())
	}
}

// TestResolveToolItemKind_UnknownNeverMints: an unknown name, a coin token and
// an all-punctuation name all fail, the catalog keeps exactly its one kind, and
// each failure writes exactly one log line naming actor, tool and that name.
func TestResolveToolItemKind_UnknownNeverMints(t *testing.T) {
	kinds := map[ItemKind]*ItemKindDef{"stew": {Name: "stew", DisplayLabel: "Stew"}}
	w := &World{ItemKinds: kinds}
	buf := captureLog(t)
	names := []string{"moonbeam", "room", "coins", "a coin", "!?!"}
	for _, in := range names {
		if got, ok := resolveToolItemKind(w, "hannah", "sell", in); ok {
			t.Errorf("resolveToolItemKind(%q) resolved to %q, want a miss", in, got)
		}
	}
	if _, ok := w.ItemKinds["stew"]; len(w.ItemKinds) != 1 || !ok {
		t.Errorf("catalog = %v, want only stew (no mint)", w.ItemKinds)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != len(names) {
		t.Fatalf("got %d log lines, want %d: %q", len(lines), len(names), buf.String())
	}
	for i, in := range names {
		want := fmt.Sprintf("sim/items: unknown item name actor=hannah tool=sell name=%q", in)
		if lines[i] != want {
			t.Errorf("log line %d = %q, want %q", i, lines[i], want)
		}
	}
}
