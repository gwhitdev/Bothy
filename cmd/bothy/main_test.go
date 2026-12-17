package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write the golden files again")

// Each file in testdata is one case:
//
//	$ bothy the sentence
//	< an answer to a question (optional; then the input is a terminal)
//	---
//	the output, with standard output and standard error together
//	exit 0
func TestGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.txt")
	if len(files) == 0 {
		t.Fatal("no golden files")
	}
	for _, name := range files {
		t.Run(strings.TrimSuffix(filepath.Base(name), ".txt"), func(t *testing.T) {
			b, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			head, want, ok := strings.Cut(string(b), "---\n")
			if !ok {
				t.Fatal("no line ---")
			}
			var args []string
			var answers []string
			for _, l := range strings.Split(strings.TrimSuffix(head, "\n"), "\n") {
				switch {
				case strings.HasPrefix(l, "$ bothy"):
					args = split(strings.TrimPrefix(l, "$ bothy"))
				case strings.HasPrefix(l, "<"):
					answers = append(answers, strings.TrimPrefix(strings.TrimPrefix(l, "<"), " "))
				default:
					t.Fatalf("a line that is not a command or an answer: %q", l)
				}
			}
			var out bytes.Buffer
			in := strings.NewReader(strings.Join(answers, "\n") + "\n")
			code := run(args, in, &out, &out, len(answers) > 0)
			got := out.String() + fmt.Sprintf("exit %d\n", code)
			if *update {
				os.WriteFile(name, []byte(head+"---\n"+got), 0o644)
				return
			}
			if got != want {
				t.Errorf("output is different\n--- got\n%s--- want\n%s", got, want)
			}
		})
	}
}

func TestSingular(t *testing.T) {
	for plural, one := range map[string]string{
		"trips": "trip", "entries": "entry", "people": "person", "kit": "kit", "boxes": "box",
		"addresses": "address", "statuses": "status", "old_trips": "old_trip", "geese": "goose",
		"wishes": "wish", "class": "class", "analysis": "analysis", "days": "day",
	} {
		if got := singular(plural); got != one {
			t.Errorf("singular(%q) = %q, want %q", plural, got, one)
		}
	}
}

func TestLex(t *testing.T) {
	_, toks := lex([]string{"with", "name,", "leaves", ",status", "as", "On site,", "a,b"})
	var got []string
	for _, x := range toks {
		got = append(got, x.text)
	}
	want := "with|name|,|leaves|,|status|as|On site|,|a|,|b"
	if strings.Join(got, "|") != want {
		t.Errorf("got %s, want %s", strings.Join(got, "|"), want)
	}
	if line, _ := lex([]string{"create view trips"}); line != "create view trips" {
		t.Errorf("one argument with spaces: %q", line)
	}
}

// Each sentence must read the same when bothy reads its full form again.
func TestFullFormReadsTheSame(t *testing.T) {
	for _, in := range []string{
		`create a new view trips with name unique, leaves as date labelled "Leaves on" and status as Idea or Booked`,
		`make table kit with item at most 80 characters, grams as number from 1 to 5000 owned by each person`,
		`create section geese singular goose with name for role keeper`,
		`create job "old ideas" every 2 weeks`,
		`create page /about called "About us" for everyone`,
		`add field notes as long text optional to trips`,
		`rename field name to title in trips`,
	} {
		a := mustParse(t, split(in))
		b := mustParse(t, split(strings.TrimPrefix(a.Sentence, "bothy ")))
		if meaning(a) != meaning(b) {
			t.Errorf("%s\nreads differently as\n%s", in, a.Sentence)
		}
	}
}

func mustParse(t *testing.T, args []string) *sentence {
	t.Helper()
	line, toks := lex(args)
	s, err := parse(line, toks)
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	return s
}
