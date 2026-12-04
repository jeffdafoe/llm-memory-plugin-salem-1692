// Package linelog keeps one engine log entry looking like one entry.
//
// The engine logs through the standard log package to stderr, and journald
// stores each line of that as its own record. Many log calls print text that
// came from outside the engine: a request value, a player's words, a model's
// answer, an error that repeats one of them. A line break in such text would
// start a new line that reads like a real entry. Log calls quote request
// values (%q), and this writer is the backstop for every other one.
package linelog

import (
	"bytes"
	"fmt"
	"io"
	"unicode"
	"unicode/utf8"
)

// continuation starts every line after the first one of an entry. No real
// entry starts this way (the log package puts a timestamp there), so a panic's
// stack trace stays readable and nothing in it can pass as another entry.
const continuation = "    | "

type writer struct {
	out io.Writer
}

// NewWriter wraps out for log.SetOutput. The log package calls Write once per
// entry, and one call at a time, which is what makes "one Write is one entry"
// true here.
func NewWriter(out io.Writer) io.Writer {
	return &writer{out: out}
}

func (w *writer) Write(p []byte) (int, error) {
	if _, err := w.out.Write(clean(p)); err != nil {
		return 0, err
	}
	// The caller is told its own byte count, not the longer cleaned one: any
	// other number means a short write to an io.Writer's caller.
	return len(p), nil
}

// clean marks the continuation lines of one entry and escapes the other
// control characters (a carriage return or a terminal escape can hide text
// too). Tabs stay: stack traces are indented with them.
func clean(entry []byte) []byte {
	body := bytes.TrimSuffix(entry, []byte("\n"))
	if !needsCleaning(body) {
		return entry
	}
	var b bytes.Buffer
	for len(body) > 0 {
		r, size := utf8.DecodeRune(body)
		switch {
		case r == '\n':
			b.WriteString("\n" + continuation)
		case r == utf8.RuneError && size == 1: // a byte that is not UTF-8
			fmt.Fprintf(&b, "\\x%02x", body[0])
		case hidden(r):
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.Write(body[:size])
		}
		body = body[size:]
	}
	b.WriteByte('\n')
	return b.Bytes()
}

func needsCleaning(body []byte) bool {
	return !utf8.Valid(body) || bytes.ContainsFunc(body, func(r rune) bool { return r == '\n' || hidden(r) })
}

// hidden reports a character that a log viewer may act on instead of showing:
// controls, the two Unicode line breaks, and the invisible format characters
// (zero-width and text-direction marks).
func hidden(r rune) bool {
	if r == '\t' || r == '\n' {
		return false
	}
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}
