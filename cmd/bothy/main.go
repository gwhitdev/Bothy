// Command bothy writes the code of a Bothy app from a sentence in plain words:
//
//	bothy create view trips with name, leaves as date
//
// It shows a plan first. It writes the files when the person says yes, or
// with --yes, then runs go vet and describe, and puts each file back if one
// fails. See proposals/words.md.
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
	asJSON, yes, dir := false, false, "."
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--json":
			asJSON = true
		case "--yes":
			yes = true
		case "--in":
			if i+1 == len(args) {
				return fail(out, errOut, asJSON, strings.Join(args, " "), &sentenceError{pos: len(strings.Join(args, " ")) + 1, n: 1,
					msg: "Write the folder of the app after --in.", more: "Such as: --in examples/trips"})
			}
			i++
			dir = args[i]
		case "--help", "-h":
			words = append([]string{"help"}, words...)
		default:
			if strings.HasPrefix(a, "-") && len(a) > 1 && !isNumber(a) {
				return fail(out, errOut, asJSON, strings.Join(args, " "), &sentenceError{pos: len(strings.Join(args[:i], " ")) + min(i, 1), n: len(a),
					msg: fmt.Sprintf("There is no option %s.", a), more: "The options are --in folder, --json, --yes and --help."})
			}
			words = append(words, a)
		}
	}
	if len(words) == 0 {
		words = []string{"help"}
	}
	reader := bufio.NewReader(in)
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
		if s, err = ask(s, words, reader, errOut); err != nil {
			return fail(out, errOut, asJSON, s.Sentence, err)
		}
		fmt.Fprintf(errOut, "\nThe full sentence:\n  %s\n\n", s.Sentence)
	}
	switch s.Verb {
	case "show":
		if err := showApp(dir, asJSON, out); err != nil {
			return fail(out, errOut, asJSON, s.Sentence, asSentenceError(err))
		}
		return 0
	case "check":
		r, code, err := checkApp(dir)
		if err != nil {
			return fail(out, errOut, asJSON, s.Sentence, asSentenceError(err))
		}
		if asJSON {
			result(out, r)
		} else {
			fmt.Fprint(out, r.text())
		}
		return code
	}
	return change(s, dir, asJSON, yes, tty, reader, out, errOut)
}

// asSentenceError shows a planError as a message without a caret.
func asSentenceError(err error) error {
	var pe *planError
	if errors.As(err, &pe) {
		return &sentenceError{msg: pe.msg, more: pe.more}
	}
	return err
}

// change shows the plan of a sentence that writes code, and writes it if the
// person says yes.
func change(s *sentence, dir string, asJSON, yes, tty bool, in *bufio.Reader, out, errOut io.Writer) int {
	p, err := makePlan(s, dir)
	var pe *planError
	if errors.As(err, &pe) {
		return fail(out, errOut, asJSON, s.Sentence, &sentenceError{msg: pe.msg, more: pe.more})
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	answer := func(code int) int {
		if asJSON {
			result(out, map[string]any{"sentence": s, "plan": p})
		}
		return code
	}
	if !asJSON {
		fmt.Fprintf(out, "%s\n\n%s\n", s.Sentence, p.text())
	}
	switch {
	case yes:
	case tty && !asJSON:
		fmt.Fprint(errOut, "Write these files? [y/N] ")
		a, _ := in.ReadString('\n')
		if a = strings.ToLower(strings.TrimSpace(a)); a != "y" && a != "yes" {
			fmt.Fprintln(out, "Nothing is written.")
			return 0
		}
	default:
		if !asJSON {
			fmt.Fprintln(out, "Nothing is written. Add --yes to write these files.")
		}
		return answer(0)
	}
	code := p.write()
	if asJSON {
		return answer(code)
	}
	switch code {
	case 9:
		fmt.Fprintln(errOut, "A file changed after bothy read it, so bothy wrote nothing. Use the sentence again.")
	case 1:
		fmt.Fprint(out, p.checksText())
		fmt.Fprintln(errOut, "A check failed. Each file is back as it was.")
	default:
		done := map[string][]string{}
		for _, f := range p.Files {
			done[f.Change] = append(done[f.Change], f.Path)
		}
		for _, k := range []struct{ change, word string }{{"new", "Wrote"}, {"change", "Changed"}, {"remove", "Removed"}} {
			if len(done[k.change]) > 0 {
				fmt.Fprintf(out, "%s %s.\n", k.word, list(done[k.change], "and"))
			}
		}
		fmt.Fprint(out, p.checksText())
	}
	return code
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
