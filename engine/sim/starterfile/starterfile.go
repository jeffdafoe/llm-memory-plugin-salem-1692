// Package starterfile reads migrations/starter.sql for tests.
package starterfile

import (
	"strings"
	"testing"
)

// Rows reads the rows of one table out of starter.sql, as the exporter writes them
// (repo/pg/starter_export.go). The packages that use it have no database, and the
// village they are tested on must be the one that is installed. A NULL is not in the
// row's map.
func Rows(t testing.TB, file, table string) []map[string]string {
	t.Helper()
	insert := "\nINSERT INTO public." + table + " ("
	if n := strings.Count(file, insert); n != 1 {
		t.Fatalf("starter.sql fills %s %d times, want once", table, n)
	}
	_, rest, _ := strings.Cut(file, insert)
	names, rest, _ := strings.Cut(rest, ")")
	columns := strings.Split(names, ", ")
	_, rest, _ = strings.Cut(rest, "VALUES\n")

	// take removes what the rest must begin with.
	take := func(want string) {
		if !strings.HasPrefix(rest, want) {
			t.Fatalf("starter.sql, %s: want %q at %.60q", table, want, rest)
		}
		rest = rest[len(want):]
	}
	// quoted takes a string with its quotes. A quote in it is written twice.
	quoted := func() string {
		take("'")
		var b strings.Builder
		for {
			part, after, ok := strings.Cut(rest, "'")
			if !ok {
				t.Fatalf("starter.sql, %s: a string does not end", table)
			}
			b.WriteString(part)
			rest = after
			if !strings.HasPrefix(rest, "'") {
				return b.String()
			}
			b.WriteByte('\'')
			rest = rest[1:]
		}
	}
	var rows []map[string]string
	for {
		row := map[string]string{}
		take("(")
		for i, c := range columns {
			if i > 0 {
				take(", ")
			}
			switch {
			case strings.HasPrefix(rest, "NULL"):
				take("NULL")
			case strings.HasPrefix(rest, "decode("): // the land, one string to a line
				take("decode(")
				for strings.HasPrefix(rest, "\n") {
					take("\n")
					row[c] += quoted()
				}
				take(", 'hex')")
			default:
				row[c] = quoted()
			}
		}
		take(")")
		rows = append(rows, row)
		if strings.HasPrefix(rest, ";") {
			return rows
		}
		take(",\n")
	}
}
