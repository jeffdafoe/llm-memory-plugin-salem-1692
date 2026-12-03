package linelog

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"
)

func TestWriter_OneEntryStaysOneEntry(t *testing.T) {
	const fake = `2026/12/03 12:00:00 umbilical AUDIT: operator="jeff" action="grant"`
	cases := []struct{ name, text, want string }{
		{"plain", "sim: all well", "sim: all well\n"},
		{"line break", "said hello\n" + fake, "said hello\n    | " + fake + "\n"},
		{"windows line break", "a\r\n" + fake, "a\\u000d\n    | " + fake + "\n"},
		{"terminal escape", "a\x1b[2Kb", "a\\u001b[2Kb\n"},
		{"unicode line break", "a\u2028b\u0085c", "a\\u2028b\\u0085c\n"},
		{"text direction", "a\u202eb", "a\\u202eb\n"},
		{"not UTF-8", "a\x9b2Kb", "a\\x9b2Kb\n"},
		{"stack trace", "panic\ngoroutine 1:\n\tmain.go:10", "panic\n    | goroutine 1:\n    | \tmain.go:10\n"},
		{"other letters stay", "Élise – café", "Élise – café\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			log.New(NewWriter(&buf), "", 0).Printf("%s", tc.text)
			if buf.String() != tc.want {
				t.Errorf("logged %q, want %q", buf.String(), tc.want)
			}
		})
	}
}

// failingWriter stands in for a closed stderr.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestWriter_ByteCountAndError(t *testing.T) {
	entry := []byte("a\nb\n")
	n, err := NewWriter(&strings.Builder{}).Write(entry)
	if n != len(entry) || err != nil {
		t.Errorf("Write = %d, %v; want %d, nil", n, err, len(entry))
	}
	if _, err := NewWriter(failingWriter{}).Write(entry); err == nil {
		t.Error("Write hid the error of the wrapped writer")
	}
}
