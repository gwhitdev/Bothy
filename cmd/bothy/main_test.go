package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write the golden files again")

var duration = regexp.MustCompile(`\(\d+\.\d+s\)`)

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
			t.Parallel() // Each case has its own copy of an app.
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
			fixture := ""
			for _, l := range strings.Split(strings.TrimSuffix(head, "\n"), "\n") {
				switch {
				case strings.HasPrefix(l, "@ "):
					fixture = strings.TrimPrefix(l, "@ ")
				case strings.HasPrefix(l, "$ bothy"):
					args = split(strings.TrimPrefix(l, "$ bothy"))
				case strings.HasPrefix(l, "<"):
					answers = append(answers, strings.TrimPrefix(strings.TrimPrefix(l, "<"), " "))
				default:
					t.Fatalf("a line that is not a command or an answer: %q", l)
				}
			}
			var app string
			if fixture != "" {
				if testing.Short() {
					t.Skip("runs go vet and describe")
				}
				app = copyApp(t, fixture)
				for i, a := range args {
					args[i] = strings.Replace(a, "APP", app, 1)
				}
			}
			var out bytes.Buffer
			in := strings.NewReader(strings.Join(answers, "\n") + "\n")
			code := run(args, in, &out, &out, len(answers) > 0)
			got := out.String() + fmt.Sprintf("exit %d\n", code)
			if app != "" {
				got = strings.ReplaceAll(got+changedFiles(t, fixture, app), app, "APP")
			}
			got = duration.ReplaceAllString(got, "(TIME)") // go test shows the time of a test.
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

// copyApp copies a fixture into the module, so the app can import bothy.
func copyApp(t *testing.T, fixture string) string {
	t.Helper()
	dir, err := os.MkdirTemp("testdata", "tmp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	src := filepath.Join("testdata", "apps", fixture)
	err = filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dir, rel), 0o755)
		}
		b, err := os.ReadFile(path)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, rel), b, 0o644)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// changedFiles shows each file that is different from the fixture after the
// command, so the golden file shows exactly what bothy wrote.
func changedFiles(t *testing.T, fixture, app string) string {
	var b strings.Builder
	src := filepath.Join("testdata", "apps", fixture)
	filepath.WalkDir(app, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(app, path)
		now, _ := os.ReadFile(path)
		was, err := os.ReadFile(filepath.Join(src, rel))
		if err != nil || !bytes.Equal(was, now) {
			fmt.Fprintf(&b, "=== %s\n%s", rel, now)
		}
		return nil
	})
	if b.Len() == 0 {
		return "=== no file changed\n"
	}
	return b.String()
}

func TestFileChangedAfterThePlan(t *testing.T) {
	if testing.Short() {
		t.Skip("uses a copy of an app")
	}
	app := copyApp(t, "basic")
	s := mustParse(t, split("add field notes to trips"))
	p, err := makePlan(s, app)
	if err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(app, "main.go")
	b, _ := os.ReadFile(main)
	os.WriteFile(main, append(b, []byte("// A change by a person.\n")...), 0o644)
	if code := p.write(); code != 9 {
		t.Fatalf("code %d, want 9", code)
	}
	if now, _ := os.ReadFile(main); !bytes.HasSuffix(now, []byte("// A change by a person.\n")) {
		t.Error("bothy wrote over the change of the person")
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
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		if string(ja) != string(jb) {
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
