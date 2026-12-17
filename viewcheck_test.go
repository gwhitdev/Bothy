package bothy

import (
	"encoding/json"
	"strings"
	"testing"

	"bothy/h"
)

type checkInput struct {
	ID  string `max:"9"`
	Sum string `computed:""`
}

func (x *checkInput) React() {}

// checkApp has an action, a page with a parameter and one template. The
// caller closes it.
func checkApp(t *testing.T, src string) *App {
	a := newApp(t, t.TempDir())
	nop := func(*Ctx, checkInput) (int, error) { return 0, nil }
	Action(a, "add", "Add.", Public, nop)
	Action(a, "sync", "Sync.", Public, nop, MachinesOnly())
	PageFor(a, "/t/{id}", "T", Public, func(c *Ctx, p RowRef) (h.Node, error) { return nil, nil })
	a.Templates(files(map[string]string{
		"v/a.html":       src,
		"v/b.html":       `<p>b</p>`,
		"v/parts/p.html": `<p>part</p>`,
	}), "v")
	a.View("/", "A", Public, "a.html")
	return a
}

func TestTemplateNamesAtTheStart(t *testing.T) {
	for src, msg := range map[string]string{
		`{{form "nothing"}}`:                            `v/a.html:1:2: form nothing: there is no such action`,
		`<p>{{dialog "Go" "sync"}}</p>`:                 `v/a.html:1:5: dialog sync: no form, because the action has MachinesOnly`,
		"\n{{form \"add\" (fix \"idd\" 1)}}":            `v/a.html:2:14: action add has no field idd that a form can set`,
		`{{form "add" (fill "sum" 1)}}`:                 `v/a.html:1:14: action add has no field sum that a form can set`,
		`{{if true}}{{template "parts/x.html"}}{{end}}`: `v/a.html:1:22: there is no template parts/x.html`,
		`{{part "Bad name" "b.html" .}}`:                `v/a.html:1:2: a part name must look like monthly_totals: Bad name`,
		`{{later "slow" "none.html" .}}`:                `v/a.html:1:2: there is no template none.html`,
		`<a href="{{href "/nope"}}">x</a>`:              `v/a.html:1:11: href /nope: there is no page with this path`,
		`<a href="{{href "/t/{id}"}}">x</a>`:            `v/a.html:1:11: href /t/{id} needs 1 values, not 0`,
		`{{range .}}{{badge "pink" "x"}}{{end}}`:        `v/a.html:1:13: badge does not know the tone pink`,
	} {
		a := checkApp(t, src)
		defer a.Close()
		stops(t, src, "bothy: "+msg, func() { a.Handler() })
	}
}

func TestTemplateChecksPass(t *testing.T) {
	a := checkApp(t, `{{form "add" (fix "id" 1) (button "Go")}}{{dialog "Add" "add"}}
		{{template "parts/p.html"}}{{part "box" "b.html" .}}{{badge "good" "ok"}}
		<a href="{{href "/t/{id}" "a b"}}">x</a>
		{{if false}}{{form .Name}}{{part "box2" .File .}}{{end}}`)
	w := &world{t: t, app: a}
	a.Page("/x", "X", Public, func(c *Ctx) (h.Node, error) { return nil, nil })
	w.serve()
	c, b := w.get(w.web, "/")
	want(t, "a template that passes the checks", c, b, 200, `href="/t/a%20b"`, "<p>part</p>", `action="/do/add"`)

	b2, _ := json.Marshal(a.describe())
	var d struct {
		NotChecked []string `json:"not_checked"`
	}
	json.Unmarshal(b2, &d)
	got := strings.Join(d.NotChecked, "\n")
	if !strings.Contains(got, "v/a.html:4:16: form with an action that is not a constant") || !strings.Contains(got, "part with a file that is not a constant") {
		t.Errorf("not_checked: %q", d.NotChecked)
	}
}

func TestHref(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	PageFor(a, "/t/{id}", "T", Public, func(c *Ctx, p RowRef) (h.Node, error) { return nil, nil })
	PageFor(a, "/f/{path...}", "F", Public, func(c *Ctx, p struct {
		Path string `max:"99"`
	}) (h.Node, error) {
		return nil, nil
	})
	for _, c := range []struct {
		pattern string
		values  []any
		want    string
		fails   bool
	}{
		{"/t/{id}", []any{"a b/c"}, "/t/a%20b%2Fc", false},
		{"/t/{id}", []any{7}, "/t/7", false},
		{"/f/{path...}", []any{"a b/c.txt"}, "/f/a%20b/c.txt", false},
		{"/t/{id}", []any{""}, "", true},
		{"/t/{id}", nil, "", true},
		{"/nope", nil, "", true},
	} {
		got, err := a.href(c.pattern, c.values)
		if (err != nil) != c.fails || !c.fails && got != c.want {
			t.Errorf("href %s %v: %q, %v", c.pattern, c.values, got, err)
		}
	}
}

// With BOTHY_DEV=1, the app reads the files again for each page, and checks
// them again.
func TestDevModeChecksTemplates(t *testing.T) {
	t.Setenv("BOTHY_DEV", "1")
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	Action(a, "add", "Add.", Public, func(*Ctx, checkInput) (int, error) { return 0, nil })
	fs := files(map[string]string{"v/a.html": `{{form "add"}}`})
	a.Templates(fs, "v")
	a.View("/", "A", Public, "a.html")
	w.serve()
	c, b := w.get(w.web, "/")
	want(t, "before the change", c, b, 200, `action="/do/add"`)
	fs["v/a.html"].Data = []byte(`{{form "ad"}}`)
	c, b = w.get(w.web, "/")
	want(t, "after a mistake", c, b, 500)
}
