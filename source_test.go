package bothy

import (
	"encoding/json"
	"fmt"
	"html/template"
	"runtime"
	"strings"
	"testing"
	"time"

	"bothy/h"
)

// nextLine gives the line after its caller, in the form of callerLine.
func nextLine() string {
	_, file, line, _ := runtime.Caller(1)
	return fmt.Sprintf("%s:%d", shortPath(file), line+1)
}

func TestMistakeNamesTheLine(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	nop := func(*Ctx, struct{}) (int, error) { return 0, nil }

	line := nextLine()
	f := func() { Action(a, "x1", "", Public, nop) }
	stops(t, "action", "bothy: "+line+": action x1 has no description", f)

	line = nextLine()
	f = func() { OpenTable[typo](a, "typo") }
	stops(t, "table", "bothy: "+line+": ", f)

	line = nextLine()
	f = func() { a.Page("/_bothy/x", "X", Public, nil) }
	stops(t, "page", "bothy: "+line+": the path /_bothy/x is reserved", f)
}

func TestMistakeInATemplateNamesThePage(t *testing.T) {
	// A function of a template runs inside text/template and reflect. The line
	// must be the line of the app that runs the template.
	tp := template.Must(template.New("x").Funcs(template.FuncMap{"where": callerLine}).Parse(`{{where}}`))
	var b strings.Builder
	line := nextLine()
	tp.Execute(&b, nil)
	if b.String() != line {
		t.Errorf("got %q, want %q", b.String(), line)
	}
}

func TestAskHumanWithoutUsersNamesTheAction(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	nop := func(*Ctx, struct{}) (int, error) { return 0, nil }
	line := nextLine()
	Action(a, "pay", "Pay.", SignedIn, nop, AskHuman(func(*Ctx, struct{}) string { return "Pay." }))
	stops(t, "ask human", "bothy: "+line+": AskHuman needs App.Users", func() { a.Handler() })
}

func TestDescribeGroupsByFile(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	a.Users = func(id string) (User, bool) { return User{ID: id}, true }
	nop := func(*Ctx, struct{}) (int, error) { return 0, nil }
	tableAt := nextLine()
	OpenTable[note](a, "notes")
	actionAt := nextLine()
	Action(a, "pay", "Pay.", SignedIn, nop, AskHuman(func(*Ctx, struct{}) string { return "Pay." }))
	pageAt := nextLine()
	a.Page("/", "Home", Public, func(c *Ctx) (h.Node, error) { return nil, nil })
	jobAt := nextLine()
	a.Every(time.Hour, "tidy", func(c *Ctx) error { return nil })
	a.Handler()

	b, _ := json.Marshal(a.describe())
	var d struct {
		Pages   []struct{ Path, At string }
		Actions []struct{ Name, At string }
		Files   map[string][]string
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	if d.Pages[0].At != pageAt || d.Actions[0].At != actionAt {
		t.Errorf("wrong lines: %s", b)
	}
	file, _, _ := strings.Cut(pageAt, ":")
	lineOf := func(at string) string { return at[strings.LastIndexByte(at, ':')+1:] }
	want := []string{
		lineOf(tableAt) + ": table notes",
		lineOf(actionAt) + ": action pay: signed-in",
		lineOf(pageAt) + ": page /: public",
		lineOf(jobAt) + ": job tidy: every 1h0m0s",
	}
	if strings.Join(d.Files[file], "\n") != strings.Join(want, "\n") {
		t.Errorf("files[%s] = %q, want %q", file, d.Files[file], want)
	}
	if got := d.Files["(bothy)"]; len(got) == 0 || !strings.Contains(strings.Join(got, " "), "page /_bothy/approvals") {
		t.Errorf("the pages of Bothy are not under (bothy): %q", d.Files)
	}
}
