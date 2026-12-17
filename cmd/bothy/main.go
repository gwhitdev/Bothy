// Command bothy writes the code of a Bothy app from a sentence in plain words:
//
//	bothy create view trips with name, leaves as date
//
// This version reads sentences and shows what they mean. It writes no files.
// See proposals/words.md.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, terminal(os.Stdin)))
}

// run is the program. tty is true if a person can answer questions on in.
func run(args []string, in io.Reader, out, errOut io.Writer, tty bool) int {
	asJSON := false
	var words []string
	for i, a := range args {
		switch a {
		case "--json":
			asJSON = true
		case "--yes":
			// Accepted now, so scripts do not change when bothy writes files.
		case "--help", "-h":
			words = append([]string{"help"}, words...)
		default:
			if strings.HasPrefix(a, "-") && len(a) > 1 && !isNumber(a) {
				return fail(out, errOut, asJSON, strings.Join(args, " "), &sentenceError{pos: len(strings.Join(args[:i], " ")) + min(i, 1), n: len(a),
					msg: fmt.Sprintf("There is no option %s.", a), more: "The options are --json, --yes and --help."})
			}
			words = append(words, a)
		}
	}
	if len(words) == 0 {
		words = []string{"help"}
	}
	line, toks := lex(words)
	s, err := parse(line, toks)
	if err != nil {
		return fail(out, errOut, asJSON, line, err)
	}
	if s.Verb == "help" {
		if asJSON {
			return result(out, grammar())
		}
		text, err := help(s.Topic)
		if err != nil {
			return fail(out, errOut, asJSON, line, err)
		}
		fmt.Fprint(out, text)
		return 0
	}
	if m := s.missing(); len(m) > 0 {
		if !tty {
			return fail(out, errOut, asJSON, line, &sentenceError{pos: len(line) + 1, n: 1,
				msg:  fmt.Sprintf("%s %s needs %s.", strings.ToUpper(article(s.Noun)[:1])+article(s.Noun)[1:], s.Noun, list(m, "and")),
				more: "Use: " + use(s.Verb, s.Noun)})
		}
		if s, err = ask(s, words, bufio.NewReader(in), errOut); err != nil {
			return fail(out, errOut, asJSON, s.Sentence, err)
		}
		fmt.Fprintf(errOut, "\nThe full sentence:\n  %s\n\n", s.Sentence)
	}
	text := meaning(s)
	if asJSON {
		return result(out, s)
	}
	fmt.Fprint(out, text)
	return 0
}

func isNumber(s string) bool {
	for _, r := range s[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ask asks for each missing part of a view, a section or a table, then reads
// the full sentence again. Thus the answers get the same checks as words.
func ask(s *sentence, words []string, in *bufio.Reader, errOut io.Writer) (*sentence, error) {
	question := func(q string) (string, error) {
		fmt.Fprint(errOut, q)
		a, err := in.ReadString('\n')
		if err != nil && (err != io.EOF || a == "") {
			fmt.Fprintln(errOut)
			return "", errors.New("There is no answer.")
		}
		return strings.TrimSpace(a), nil
	}
	if s.Name == "" {
		a, err := question(fmt.Sprintf("Name of the %s, plural (such as trips): ", s.Noun))
		if err != nil {
			return s, err
		}
		// The name goes after the noun, before the clauses.
		i := 0
		for i < len(words) && !strings.EqualFold(words[i], s.Noun) {
			i++
		}
		words = append(words[:i+1:i+1], append(split(a), words[i+1:]...)...)
	}
	if len(s.Fields) == 0 || (s.Owned && len(s.Fields) == 1) {
		a, err := question("Fields, with commas (such as name, leaves as date): ")
		if err != nil {
			return s, err
		}
		words = append(words, append([]string{"with"}, split(a)...)...)
	}
	if s.Noun != "table" && s.who == "" && !s.Owned {
		a, err := question("Who can use it? signed-in people, admins, role editor, everyone, or owned by each person [signed-in people]: ")
		if err != nil {
			return s, err
		}
		switch {
		case a == "":
		case strings.HasPrefix(strings.ToLower(a), "owned"), strings.HasPrefix(strings.ToLower(a), "for "):
			words = append(words, split(a)...)
		default:
			words = append(words, append([]string{"for"}, split(a)...)...)
		}
	}
	line, toks := lex(words)
	t, err := parse(line, toks)
	if err != nil {
		return &sentence{Sentence: line}, err
	}
	if m := t.missing(); len(m) > 0 {
		return t, &sentenceError{pos: len(line) + 1, n: 1, msg: "The answer is empty. " + strings.ToUpper(m[0][:1]) + m[0][1:] + " is necessary."}
	}
	return t, nil
}

func result(out io.Writer, v any) int {
	e := json.NewEncoder(out)
	e.SetIndent("", "  ")
	e.SetEscapeHTML(false)
	e.Encode(map[string]any{"result": v})
	return 0
}

// fail shows the error with a caret under the wrong word.
func fail(out, errOut io.Writer, asJSON bool, line string, err error) int {
	var se *sentenceError
	if !errors.As(err, &se) {
		se = &sentenceError{msg: err.Error()}
	}
	if !strings.HasPrefix(line, "bothy ") {
		line = "bothy " + line
		se.pos += len("bothy ")
	}
	if asJSON {
		e := json.NewEncoder(out)
		e.SetIndent("", "  ")
		e.SetEscapeHTML(false)
		e.Encode(map[string]any{"error": map[string]any{
			"message": se.msg, "more": se.more, "sentence": line, "position": se.pos, "length": se.n}})
		return 2
	}
	fmt.Fprintln(errOut, line)
	if se.n > 0 {
		fmt.Fprintln(errOut, strings.Repeat(" ", min(se.pos, len(line)+1))+strings.Repeat("^", se.n))
	}
	fmt.Fprintln(errOut, se.msg)
	if se.more != "" {
		fmt.Fprintln(errOut, se.more)
	}
	return 2
}
