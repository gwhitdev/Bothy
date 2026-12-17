package main

import (
	"strings"
	"unicode"
)

// token is one word of a sentence. pos is its position in the line that
// errors show, so a caret can point at it.
type token struct {
	text   string
	pos    int
	quoted bool // The shell gave it with a space in it, such as "old ideas".
}

// lex makes tokens from the arguments of the shell. A comma at the end of a
// word is a token of its own, so "name, leaves" and "name ,leaves" are equal.
func lex(args []string) (line string, toks []token) {
	if len(args) == 1 && strings.ContainsAny(args[0], " \t") {
		args = split(args[0]) // bothy "create view trips"
	}
	var b strings.Builder
	for i, a := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		if strings.ContainsAny(a, " \t") || a == "" {
			body, comma := strings.CutSuffix(a, ",")
			toks = append(toks, token{body, b.Len(), true})
			b.WriteString(quote(body))
			if comma {
				toks = append(toks, token{",", b.Len(), false})
				b.WriteByte(',')
			}
			continue
		}
		for _, part := range splitCommas(a) {
			toks = append(toks, token{part, b.Len(), false})
			b.WriteString(part)
		}
	}
	return b.String(), toks
}

func splitCommas(s string) []string {
	var out []string
	for s != "" {
		i := strings.IndexByte(s, ',')
		switch {
		case i < 0:
			return append(out, s)
		case i > 0:
			out = append(out, s[:i])
		}
		out = append(out, ",")
		s = s[i+1:]
	}
	return out
}

func quote(s string) string {
	if strings.ContainsRune(s, '"') {
		return "'" + s + "'"
	}
	return `"` + s + `"`
}

// split divides a line into words as a shell does, with quotes. It reads the
// answers to questions, and the tests use it.
func split(s string) []string {
	var out []string
	var b strings.Builder
	in, open := rune(0), false
	for _, r := range s {
		switch {
		case in != 0 && r == in:
			in = 0
		case in != 0:
			b.WriteRune(r)
		case r == '"' || r == '\'':
			in, open = r, true
		case unicode.IsSpace(r):
			if b.Len() > 0 || open {
				out = append(out, b.String())
				b.Reset()
				open = false
			}
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() > 0 || open {
		out = append(out, b.String())
	}
	return out
}
