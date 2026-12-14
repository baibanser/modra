package database

import (
	"errors"
	"fmt"
	"strings"
)

// rebind converts ? placeholders outside SQL comments and quoted strings to $n
// placeholders starting after start. It skips line comments (--), nested block
// comments (/* */), single-quoted strings (including E'...' escapes), and
// dollar-quoted strings ($tag$...$tag$). It returns the rewritten SQL and the
// original args.
func rebind(query string, args []any, start int) (string, []any, error) {
	var out strings.Builder
	out.Grow(len(query) + 8)

	argIdx := 0
	n := start
	for i := 0; i < len(query); {
		c := query[i]
		switch {
		case c == '\'':
			escapes := isEscapeStringPrefix(query, i)
			end, ok := scanSingleQuoted(query, i, escapes)
			if !ok {
				return "", nil, errors.New("raw SQL: unterminated string literal")
			}
			out.WriteString(query[i:end])
			i = end
		case c == '-' && i+1 < len(query) && query[i+1] == '-':
			end := i + 2
			for end < len(query) && query[end] != '\n' {
				end++
			}
			out.WriteString(query[i:end])
			i = end
		case c == '/' && i+1 < len(query) && query[i+1] == '*':
			end, ok := scanBlockComment(query, i)
			if !ok {
				return "", nil, errors.New("raw SQL: unterminated block comment")
			}
			out.WriteString(query[i:end])
			i = end
		case c == '$':
			if delim, ok := dollarQuoteDelimiter(query, i); ok {
				closeIdx := strings.Index(query[i+len(delim):], delim)
				if closeIdx < 0 {
					return "", nil, errors.New("raw SQL: unterminated dollar-quoted string")
				}
				end := i + len(delim) + closeIdx + len(delim)
				out.WriteString(query[i:end])
				i = end
				continue
			}
			out.WriteByte(c)
			i++
		case c == '?':
			if argIdx >= len(args) {
				return "", nil, fmt.Errorf("raw SQL: placeholder %d has no argument", argIdx+1)
			}
			n++
			_, _ = fmt.Fprintf(&out, "$%d", n)
			argIdx++
			i++
		default:
			out.WriteByte(c)
			i++
		}
	}

	if argIdx != len(args) {
		return "", nil, fmt.Errorf("raw SQL: %d argument(s) for %d placeholder(s)", len(args), argIdx)
	}
	return out.String(), args, nil
}

func isEscapeStringPrefix(query string, quote int) bool {
	if quote == 0 {
		return false
	}
	prev := query[quote-1]
	if prev != 'e' && prev != 'E' {
		return false
	}
	return quote == 1 || !isIdentByte(query[quote-2])
}

func isIdentByte(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func scanSingleQuoted(query string, start int, escapes bool) (int, bool) {
	i := start + 1
	for i < len(query) {
		c := query[i]
		if escapes && c == '\\' {
			if i+1 >= len(query) {
				return 0, false
			}
			i += 2
			continue
		}
		if c == '\'' {
			if i+1 < len(query) && query[i+1] == '\'' {
				i += 2
				continue
			}
			return i + 1, true
		}
		i++
	}
	return 0, false
}

func scanBlockComment(query string, start int) (int, bool) {
	depth := 0
	i := start
	for i < len(query) {
		if i+1 < len(query) && query[i] == '/' && query[i+1] == '*' {
			depth++
			i += 2
			continue
		}
		if i+1 < len(query) && query[i] == '*' && query[i+1] == '/' {
			depth--
			i += 2
			if depth == 0 {
				return i, true
			}
			continue
		}
		i++
	}
	return 0, false
}

func dollarQuoteDelimiter(query string, start int) (string, bool) {
	j := start + 1
	if j < len(query) && isTagStart(query[j]) {
		j++
		for j < len(query) && isTagByte(query[j]) {
			j++
		}
	}
	if j < len(query) && query[j] == '$' {
		return query[start : j+1], true
	}
	return "", false
}

func isTagStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isTagByte(c byte) bool {
	return isTagStart(c) || (c >= '0' && c <= '9')
}
