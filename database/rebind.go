package database

import (
	"errors"
	"fmt"
	"strings"
)

// rebind converts ? placeholders outside single-quoted strings to $n
// placeholders starting after start. It returns the rewritten SQL and the
// original args. It does not support dollar-quoted strings.
func rebind(query string, args []any, start int) (string, []any, error) {
	var out strings.Builder
	out.Grow(len(query) + 8)

	argIdx := 0
	n := start
	inQuote := false

	for i := 0; i < len(query); i++ {
		c := query[i]
		if c == '\'' {
			out.WriteByte(c)
			if inQuote && i+1 < len(query) && query[i+1] == '\'' {
				out.WriteByte(query[i+1])
				i++
				continue
			}
			inQuote = !inQuote
			continue
		}
		if c == '?' && !inQuote {
			if argIdx >= len(args) {
				return "", nil, fmt.Errorf("raw SQL: placeholder %d has no argument", argIdx+1)
			}
			n++
			_, _ = fmt.Fprintf(&out, "$%d", n)
			argIdx++
			continue
		}
		out.WriteByte(c)
	}

	if inQuote {
		return "", nil, errors.New("raw SQL: unterminated string literal")
	}
	if argIdx != len(args) {
		return "", nil, fmt.Errorf("raw SQL: %d argument(s) for %d placeholder(s)", len(args), argIdx)
	}
	return out.String(), args, nil
}
