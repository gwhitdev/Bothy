package bothy

import (
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"bothy/h"
)

func files(m map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for k, v := range m {
		out[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return out
}

func TestTemplates(t *testing.T) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	n := OpenTable[note](a, "n")
	a.Users = func(id string) (User, bool) { return User{ID: id, Name: "Ann <b>"}, id == "ann" || id == "bob" }
	a.Funcs = map[string]any{"loud": strings.ToUpper}
	a.Templates(files(map[string]string{
		"parts/layout.html": `<section><h1>{{block "title" .}}No title{{end}}</h1>{{block "body" .}}{{end}}</section>`,
		"parts/note.html":   `<li data-key="{{.ID}}">{{.Data.Text}}</li>`,
		"home.html": `{{define "title"}}Notes{{end}}{{define "body"}}
			<ul>{{range .}}{{template "parts/note.html" .}}{{else}}<li>Nothing</li>{{end}}</ul>
			{{form "add"}}{{part "count" "count.html" 5}}{{badge "good" "ok"}}{{loud "hi"}}
			<a href="{{query "to"}}">go</a>{{end}}{{template "parts/layout.html" .}}`,
		"other.html": `{{template "parts/layout.html" .}}`,
		"count.html": `<b>{{.}} things</b>`,
		"about.html": `<p>Hello {{.User.Name}}, {{user.ID}}</p>{{form "private"}}`,
		"wrong.html": `<p>start</p>{{.Missing}}`,
		"lost.html":  `{{form "nothing"}}`,
	}), ".")
	Action(a, "sign_in", "Sign in.", Public, func(c *Ctx, in byID) (none, error) { c.GoTo("/about"); return none{}, c.SignIn(in.ID) }, HumansOnly())
	Action(a, "add", "Add.", Public, func(c *Ctx, in addNote) (Row[note], error) { return n.Add(c, note{Text: in.Text}) })
	Action(a, "private", "Private.", SignedIn, func(c *Ctx, in none) (int, error) { return 1, nil })
	a.Page("/", "Home", Public, func(c *Ctx) (h.Node, error) { return c.View("home.html", n.All(c)) })
	a.Page("/other", "Other", Public, func(c *Ctx) (h.Node, error) { return c.View("other.html", nil) })
	a.Page("/wrong", "Wrong", Public, func(c *Ctx) (h.Node, error) { return c.View("wrong.html", struct{ A int }{1}) })
	a.Page("/lost", "Lost", Public, func(c *Ctx) (h.Node, error) { return c.View("lost.html", nil) })
	a.View("/about", "About", Public, "about.html")
	w.serve()

	c, b := w.get(w.web, "/")
	want(t, "empty", c, b, 200, "<h1>Notes</h1>", "<li>Nothing</li>", `action="/do/add"`, "5 things", `class="badge good"`, "HI", `data-part="count"`)
	w.post(w.web, "add", url.Values{"text": {"<script>x"}, "_from": {"/"}})
	c, b = w.get(w.web, "/?to=javascript:alert(1)")
	want(t, "escaped", c, b, 200, "&lt;script&gt;x")
	if strings.Contains(b, `href="javascript`) || strings.Contains(b, "<script>x") {
		t.Error("a value is not escaped: " + b)
	}
	c, b = w.post(w.web, "add", url.Values{"_from": {"/"}, "_form": formValues(t, b, "add")["_form"]})
	want(t, "error in the form of a template", c, b, 422, "This field is necessary", "<h1>Notes</h1>")
	c, b = w.raw("GET", "/", "", "", "Bothy-Part", "count")
	want(t, "part", c, b, 200, "5 things")
	if strings.Contains(b, "<h1>") {
		t.Error("the part has the page")
	}
	c, b = w.get(w.web, "/other")
	want(t, "a page does not get the blocks of another page", c, b, 200, "No title")
	c, b = w.get(w.web, "/wrong")
	want(t, "wrong field", c, b, 500)
	if strings.Contains(b, "<p>start") || strings.Contains(b, "Missing") {
		t.Error("a failed template shows a part of the page")
	}
	c, b = w.get(w.web, "/lost")
	want(t, "unknown form", c, b, 500)
	c, b = w.get(w.web, "/about")
	if c != 200 || strings.Contains(b, "/do/private") {
		t.Error("the policy does not apply in a template")
	}

	// Many requests share the copies of a template. They must not mix users.
	var wg sync.WaitGroup
	for _, id := range []string{"ann", "bob"} {
		user := w.browser(id)
		for range 40 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, b := w.get(user, "/about"); !strings.Contains(b, "Ann &lt;b&gt;, "+id+"<") || !strings.Contains(b, "/do/private") {
					t.Error("wrong user for " + id)
				}
			}()
		}
	}
	wg.Wait()
}

func TestTemplateMistakes(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	for src, msg := range map[string]string{
		`<p onclick="x">`:                             "blocks inline",
		`<p class="a" style="color:red">`:             "blocks inline",
		`<script>alert(1)</script>`:                   "blocks inline",
		`<style>p{}</style>`:                          "blocks inline",
		`{{if}}`:                                      "missing value",
		`{{nothing}}`:                                 "not defined",
		`<script src="/static/a.js"></script>`:        "",
		`<p>Use style = plain, or on x = 1.</p><br>x`: "",
	} {
		if msg == "" {
			a.Templates(files(map[string]string{"v/a.html": src}), "v")
			continue
		}
		stops(t, src, msg, func() { a.Templates(files(map[string]string{"v/a.html": src}), "v") })
	}
	stops(t, "page without a template", "no template", func() { a.View("/x", "X", Public, "b.html") })
}
