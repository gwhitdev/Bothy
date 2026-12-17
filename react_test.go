package bothy

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"bothy/h"
)

type Diary struct {
	Owner string `owner:""`
	Title string `max:"40"`
	Pages int    `optional:""`
}
type Entry struct {
	Writer string `owner:""`
	Diary  string `ref:"diaries cascade"`
	Text   string
}

type secretWorld struct {
	*world
	diaries *Table[Diary]
	entries *Table[Entry]
	run     func(c *Ctx) (any, error) // What the action "run" does.
	view    func(c *Ctx) h.Node
}

func owned(t *testing.T) *secretWorld {
	a := newApp(t, t.TempDir())
	w := &secretWorld{world: &world{t: t, app: a}}
	a.Users = func(id string) (User, bool) { return User{ID: id, Name: id}, id == "ann" || id == "bob" }
	a.Tokens = func(s string) (User, bool) { return User{ID: s}, s == "ann" || s == "bob" }
	Action(a, "sign_in", "Sign in.", Public, func(c *Ctx, in byID) (none, error) { c.GoTo("/diaries"); return none{}, c.SignIn(in.ID) }, HumansOnly())
	w.diaries = Manage[Diary](a, "/diaries", "Diaries", "diaries", SignedIn).Table
	w.entries = OpenTable[Entry](a, "entries")
	a.Migrate("view", "create view every_title as select title from diaries")
	OpenTable[note](a, "log")
	a.Migrate("trigger", "create trigger spy after insert on log begin delete from diaries; end")
	Action(a, "run", "Run.", Public, func(c *Ctx, _ none) (any, error) { return w.run(c) })
	a.Page("/view", "View", Public, func(c *Ctx) (h.Node, error) { return w.view(c), nil })
	w.serve()
	return w
}

// as runs code as a user, in a real request.
func (w *secretWorld) as(user string, f func(c *Ctx) (any, error)) (int, string) {
	w.t.Helper()
	w.run = f
	return w.api("run", user, "{}")
}

func TestOwnedRows(t *testing.T) {
	w := owned(t)
	var ann, bob Row[Diary]
	w.as("ann", func(c *Ctx) (r any, err error) {
		ann, err = w.diaries.Add(c, Diary{Title: "secret of ann"})
		return ann, err
	})
	// Bob tries to write as Ann.
	w.as("bob", func(c *Ctx) (r any, err error) {
		bob, err = w.diaries.Add(c, Diary{Owner: "ann", Title: "bob"})
		return bob, err
	})
	if ann.Data.Owner != "ann" || bob.Data.Owner != "bob" {
		t.Fatalf("wrong owners: %+v %+v", ann, bob)
	}
	for name, f := range map[string]func(c *Ctx) (any, error){
		"all":       func(c *Ctx) (any, error) { return w.diaries.All(c), nil },
		"where":     func(c *Ctx) (any, error) { return w.diaries.Where(c, "1 or owner = 'ann' order by title limit 9"), nil },
		"where ann": func(c *Ctx) (any, error) { return w.diaries.Where(c, "owner = ?", "ann"), nil },
		"first":     func(c *Ctx) (any, error) { r, _ := w.diaries.First(c, "title like '%ann%'"); return r, nil },
		"get":       func(c *Ctx) (any, error) { r, _ := w.diaries.Get(c, ann.ID); return r, nil },
		"change": func(c *Ctx) (any, error) {
			return w.diaries.Change(c, ann.ID, func(d *Diary) error { d.Title = "x"; return nil })
		},
		"remove": func(c *Ctx) (any, error) { return w.diaries.Remove(c, ann.ID) },
		"sql":    func(c *Ctx) (any, error) { return Query[string](c, "select title from diaries"), nil },
		"sql join": func(c *Ctx) (any, error) {
			return Query[string](c, "select d.title from entries e join diaries d on d.id = e.diary"), nil
		},
		"sql view":    func(c *Ctx) (any, error) { return Query[string](c, "select title from every_title"), nil },
		"sql count":   func(c *Ctx) (any, error) { return Query[int](c, "select count(*) from diaries"), nil },
		"sql write":   func(c *Ctx) (any, error) { return c.Exec("update diaries set title = 'x'") },
		"sql delete":  func(c *Ctx) (any, error) { return c.Exec("delete from diaries") },
		"sql trigger": func(c *Ctx) (any, error) { return c.Exec("insert into log(id, created, text) values ('a', 0, '')") },
		"sub-select":  func(c *Ctx) (any, error) { return w.entries.Where(c, "diary in (select id from diaries)"), nil },
		"one of other": func(c *Ctx) (any, error) {
			s, _ := One[string](c, "select title from diaries where owner = ?", "ann")
			return s, nil
		},
	} {
		code, body := w.as("bob", f)
		if strings.Contains(body, "secret of ann") || strings.HasPrefix(name, "sql") && code != 500 {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	if d, _ := w.diaries.Get(nil, ann.ID); d.Data.Title != "secret of ann" {
		t.Fatal("bob changed a row of ann")
	}
	count := func(user string, f func(c *Ctx) int) (n int) {
		code, body := w.as(user, func(c *Ctx) (any, error) { n = f(c); return n, nil })
		if code != 200 {
			t.Errorf("%d %s", code, body)
		}
		return n
	}
	if n := count("bob", func(c *Ctx) int { return w.diaries.Count(c, "1") }); n != 1 {
		t.Error("bob counts", n)
	}
	if n := count("", func(c *Ctx) int { return len(w.diaries.All(c)) }); n != 0 {
		t.Error("nobody sees", n)
	}
	if n := count("bob", func(c *Ctx) int {
		return len(Query[string](c, "select title from diaries where owner = :me and title <> ?", "x"))
	}); n != 1 {
		t.Error("SQL with :me gives", n)
	}
	if n := count("bob", func(c *Ctx) (n int) {
		c.AllOwners(func() { n = len(w.diaries.All(c)) })
		return n*10 + len(w.diaries.All(c))
	}); n != 21 {
		t.Error("AllOwners gives", n)
	}
	// A row cannot go to a different user.
	w.as("bob", func(c *Ctx) (any, error) {
		return w.diaries.Change(c, bob.ID, func(d *Diary) error { d.Owner = "ann"; return nil })
	})
	if d, _ := w.diaries.Get(nil, bob.ID); d.Data.Owner != "bob" {
		t.Error("the owner changed to", d.Data.Owner)
	}
	// An entry cannot link to the diary of a different user.
	code, body := w.as("bob", func(c *Ctx) (any, error) { return w.entries.Add(c, Entry{Diary: ann.ID, Text: "x"}) })
	want(t, "link to another user's row", code, body, 422, `"diary"`)
	code, body = w.as("bob", func(c *Ctx) (any, error) { return w.entries.Add(c, Entry{Diary: bob.ID, Text: "x"}) })
	want(t, "link to an own row", code, body, 200)
	code, body = w.as("", func(c *Ctx) (any, error) { return w.diaries.Add(c, Diary{Title: "x"}) })
	want(t, "add without a user", code, body, 401)
	if _, err := w.diaries.Add(nil, Diary{Title: "x"}); err == nil {
		t.Error("a row without an owner")
	}
	if err := w.app.Do(func(c *Ctx) error {
		if len(w.diaries.All(c)) != 2 || len(Query[string](c, "select title from diaries")) != 2 {
			t.Error("a job must see all rows")
		}
		return nil
	}); err != nil {
		t.Error(err)
	}
}

func TestOwnedSection(t *testing.T) {
	w := owned(t)
	w.api("add_diary", "ann", `{"title":"secret of ann"}`)
	ann := w.diaries.All(nil)[0].ID
	bob := w.browser("bob")
	for _, p := range []string{"/diaries", "/diaries?q=secret", "/diaries?sort=title"} {
		if c, b := w.get(bob, p); c != 200 || strings.Contains(b, "secret of ann") {
			t.Errorf("%s: %d", p, c)
		}
	}
	c, b := w.get(bob, "/diaries/"+ann)
	want(t, "page of another user", c, b, 404)
	c, b = w.api("add_diary", "bob", `{"title":"x","owner":"ann"}`)
	want(t, "owner in the input", c, b, 422, "no field")
	c, b = w.api("list_diaries", "bob", `{"search":"secret"}`)
	want(t, "list", c, b, 200, `"total":0`)
	c, b = w.api("change_diary", "bob", `{"id":"`+ann+`","title":"x"}`)
	want(t, "change", c, b, 404)
	c, b = w.post(bob, "remove_diary", url.Values{"id": {ann}, "_from": {"/diaries"}})
	want(t, "remove", c, b, 404)
	c, b = w.api("change_diary", "ann", `{"id":"`+ann+`","title":"new"}`)
	want(t, "own change", c, b, 200, `"owner":"ann"`)
}

type Stove struct {
	ID     string `optional:""`
	Fuel   string `options:"None|Gas|Wood"`
	Size   string `options:"100 g|230 g" show:"fuel=Gas"`
	Spare  bool   `show:"size=230 g"`
	Axe    bool
	Blade  int    `show:"axe=true" min:"1"`
	Weight int    `min:"1"`
	Count  int    `min:"1"`
	Shop   string `optional:""`
	Total  int    `computed:""`
}

func (s *Stove) React(c *Ctx, f *Fields) {
	s.Total = s.Weight * s.Count
	list := []Choice{}
	if s.Fuel != "" {
		list = append(list, Choice{s.Fuel + " shop", s.Fuel + " shop"})
	}
	f.Options("shop", list)
}

func reactive(t *testing.T) (*world, *Stove) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	got := &Stove{}
	a.Users = func(id string) (User, bool) { return User{ID: id}, id == "ann" || id == "bob" }
	Action(a, "sign_in", "Sign in.", Public, func(c *Ctx, in byID) (none, error) { return none{}, c.SignIn(in.ID) }, HumansOnly())
	run := func(c *Ctx, in Stove) (Stove, error) { *got = in; return in, nil }
	add := Action(a, "add", "Add.", Public, run)
	other := Action(a, "other", "Other.", Public, run)
	strict := Action(a, "strict", "Only a form.", Public, run, FormOnly())
	a.Page("/", "Home", Public, func(c *Ctx) (h.Node, error) {
		return h.Group(c.Form(add, Fix("id", "mine"), Fill("weight", "7"), Fill("count", "2")), c.Form(other), c.Form(strict, Fix("id", "mine"))), nil
	})
	w.serve()
	return w, got
}

// formValues reads the hidden fields of a form on the page.
func formValues(t *testing.T, page, action string) url.Values {
	t.Helper()
	i := strings.Index(page, `action="/do/`+action+`"`)
	if i < 0 {
		t.Fatal("no form " + action)
	}
	v := url.Values{}
	for _, m := range regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`).FindAllStringSubmatch(strings.SplitN(page[i:], "</form>", 2)[0], -1) {
		v.Add(m[1], m[2])
	}
	return v
}

func TestFixedValuesAreSigned(t *testing.T) {
	w, got := reactive(t)
	ann, bob := w.browser("ann"), w.browser("bob")
	_, page := w.get(ann, "/")
	_, other := w.get(bob, "/")
	fill := func(v url.Values) url.Values {
		for k, x := range map[string]string{"fuel": "None", "weight": "2", "count": "3"} {
			v.Set(k, x)
		}
		return v
	}
	send := func(name string, v url.Values) (int, string) {
		*got = Stove{}
		r, err := ann.PostForm(w.srv.URL+"/do/"+name, v)
		return read(t, r, err)
	}
	c, b := send("add", fill(formValues(t, page, "add")))
	want(t, "correct form", c, b, 200)
	if got.ID != "mine" || got.Total != 6 {
		t.Errorf("%+v", got)
	}
	for name, change := range map[string]func(v url.Values){
		"different value":   func(v url.Values) { v.Set("id", "yours") },
		"two values":        func(v url.Values) { v.Add("id", "yours") },
		"first value":       func(v url.Values) { v["id"] = []string{"yours", "mine"} },
		"not in the list":   func(v url.Values) { v.Set("_fixed", ""); v.Set("id", "yours") },
		"no list":           func(v url.Values) { v.Del("_fixed"); v.Set("id", "yours") },
		"no signature":      func(v url.Values) { v.Del("_sig") },
		"of another user":   func(v url.Values) { v.Set("_sig", formValues(t, other, "add").Get("_sig")) },
		"of another action": func(v url.Values) { v.Set("_sig", formValues(t, page, "strict").Get("_sig")) },
		"of a form without it": func(v url.Values) {
			x := formValues(t, page, "other")
			v.Set("_sig", x.Get("_sig"))
			v.Set("_fixed", "")
		},
	} {
		v := fill(formValues(t, page, "add"))
		change(v)
		c, b := send("add", v)
		if c != 409 || got.ID != "" {
			t.Errorf("%s: %d, the action got %q", name, c, got.ID)
		}
		if !strings.Contains(b, "send it again") {
			t.Errorf("%s: no message", name)
		}
	}
	c, b = w.raw("POST", "/do/strict", "", `{"fuel":"None","weight":1,"count":1,"id":"yours"}`, "Accept", "application/json")
	want(t, "FormOnly from a script", c, b, 404)
	c, b = w.api("strict", "", `{"fuel":"None","weight":1,"count":1}`)
	want(t, "FormOnly from the API", c, b, 404)
	c, b = send("strict", fill(formValues(t, page, "strict")))
	want(t, "FormOnly from its form", c, b, 200)
}

func TestShowAndComputed(t *testing.T) {
	w, got := reactive(t)
	c, b := w.api("add", "", `{"fuel":"Gas","size":"230 g","spare":true,"axe":true,"blade":3,"weight":4,"count":5}`)
	want(t, "all fields", c, b, 200, `"Total":20`)
	for body, msg := range map[string]string{
		`{"fuel":"Gas","weight":1,"count":1}`:                                `"size":"This field is necessary`,
		`{"fuel":"Wood","size":"100 g","weight":1,"count":1}`:                "only if fuel is Gas",
		`{"fuel":"Wood","weight":1,"count":1,"total":99}`:                    "app calculates this value",
		`{"fuel":"Wood","weight":1,"count":1,"shop":"Gas shop"}`:             "Select one of the options",
		`{"fuel":"Wood","weight":1,"count":1,"axe":false,"blade":2}`:         "only if axe is true",
		`{"fuel":"Gas","size":"100 g","spare":true,"weight":1,"count":1}`:    "only if size is 230 g",
		`{"fuel":"Wood","weight":1,"count":1,"axe":true}`:                    `"blade":"This field is necessary`,
		`{"fuel":"Wood","weight":1,"count":1,"shop":"Wood shop","blade":""}`: "",
	} {
		c, b := w.api("add", "", body)
		if code := map[bool]int{true: 200, false: 422}[msg == ""]; c != code || !strings.Contains(b, msg) {
			t.Errorf("%s: %d %s", body, c, b)
		}
	}
	// A form sends old text in a field that is hidden now. The app clears it.
	*got = Stove{}
	c, b = w.post(w.web, "add", url.Values{"fuel": {"Wood"}, "size": {"230 g"}, "spare": {"true"}, "blade": {"bad"}, "weight": {"2"}, "count": {"2"}, "_from": {"/"}})
	want(t, "hidden fields", c, b, 200)
	if got.Fuel != "Wood" || got.Size != "" || got.Spare || got.Blade != 0 || got.Total != 4 {
		t.Errorf("%+v", got)
	}
	c, b = w.post(w.web, "add", url.Values{"fuel": {"Wood"}, "weight": {"2"}, "count": {"2"}, "total": {"1"}, "_from": {"/"}})
	want(t, "computed value in a form", c, b, 422)

	_, b = w.raw("GET", "/openapi.json", "", "")
	var doc struct {
		Paths map[string]struct {
			Post struct {
				RequestBody struct {
					Content map[string]struct{ Schema struct{ Required []string } }
				}
			}
		}
	}
	json.Unmarshal([]byte(b), &doc)
	if need := strings.Join(doc.Paths["/api/add"].Post.RequestBody.Content["application/json"].Schema.Required, " "); need != "fuel weight count" {
		t.Error("the schema needs", need)
	}
	if strings.Contains(b, "total") || !strings.Contains(b, "Use this field only if fuel is Gas.") {
		t.Error("the schema is wrong: " + b)
	}
	_, b = w.get(w.web, "/_bothy/forms.css")
	for _, part := range []string{`option:checked[value="Gas"]`, `[data-field="spare"]{display:none}`, `[name="axe"][type=checkbox]:checked`} {
		if !strings.Contains(b, part) {
			t.Errorf("no %s in %s", part, b)
		}
	}
}

func TestReactWhileTyping(t *testing.T) {
	w, got := reactive(t)
	_, page := w.get(w.web, "/")
	want(t, "first calculation", 200, page, 200, ">14</output>")
	v := formValues(t, page, "add")
	v.Set("fuel", "Gas")
	v.Set("weight", "6")
	v.Set("count", "7")
	r, _ := http.NewRequest("POST", w.srv.URL+"/do/add", strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Bothy-React", "1")
	res, err := w.web.Do(r)
	c, b := read(t, res, err)
	want(t, "typing", c, b, 200, ">42</output>", `<option value="Gas shop">`)
	if strings.Contains(b, "<main") || strings.Contains(b, "error") || strings.Contains(b, `action="/do/other"`) {
		t.Error("the answer has more than the form: " + b)
	}
	if got.Fuel != "" {
		t.Error("the action ran while the user typed")
	}
}

type badValue struct {
	A int `computed:""`
}

func (b badValue) React() {}

type badSign struct{ A int }

func (b *badSign) React(int) {}

type writer struct {
	A int `computed:""`
}

var writerTable *Table[note]
var writerError error

func (b *writer) React(c *Ctx, f *Fields) { _, writerError = writerTable.Add(c, note{Text: "x"}) }

func TestReactMistakes(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	stops(t, "value receiver", "needs a pointer", func() { Action(a, "a1", "x", Public, func(*Ctx, badValue) (int, error) { return 0, nil }) })
	stops(t, "wrong arguments", "React must be", func() { Action(a, "a2", "x", Public, func(*Ctx, badSign) (int, error) { return 0, nil }) })
	stops(t, "no React", "has no method React", func() {
		Action(a, "a3", "x", Public, func(*Ctx, struct {
			A int `computed:""`
		}) (int, error) {
			return 0, nil
		})
	})
	stops(t, "show of nothing", "show must name", func() {
		Action(a, "a4", "x", Public, func(*Ctx, struct {
			A int `show:"b=1"`
		}) (int, error) {
			return 0, nil
		})
	})
	stops(t, "show of a wrong value", "compares only", func() {
		Action(a, "a5", "x", Public, func(*Ctx, struct {
			B string `options:"x|y"`
			A int    `show:"b=z"`
		}) (int, error) {
			return 0, nil
		})
	})
	stops(t, "loop", "make a loop", func() {
		Action(a, "a6", "x", Public, func(*Ctx, struct {
			B bool `show:"a=true"`
			A bool `show:"b=true"`
		}) (int, error) {
			return 0, nil
		})
	})

	w := &world{t: t, app: newApp(t, t.TempDir())}
	writerTable = OpenTable[note](w.app, "n")
	Action(w.app, "go", "x", Public, func(*Ctx, writer) (int, error) { return 0, nil })
	w.serve()
	w.api("go", "", "{}")
	if writerError == nil || writerTable.Count(nil, "1") != 0 {
		t.Error("React changed data")
	}
}

func TestPartsUpdateAlone(t *testing.T) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	one, two := OpenTable[note](a, "one"), OpenTable[note](a, "two")
	a.Page("/", "Home", Public, func(c *Ctx) (h.Node, error) {
		return h.Group(h.P("top ", one.Count(c, "1")), c.Part("second", func() h.Node { return h.P("part ", two.Count(c, "1")) })), nil
	})
	w.serve()
	_, b := w.get(w.web, "/")
	want(t, "first", 200, b, 200, "top 0", "part 0")
	tokens := regexp.MustCompile(`data-live="([^"]+)"`).FindAllStringSubmatch(b, -1)
	if len(tokens) != 2 || strings.Contains(tokens[0][1], "two") || strings.Contains(tokens[1][1], "one") {
		t.Fatal("the tables are not apart", tokens)
	}
	r, err := w.web.Get(w.srv.URL + "/_bothy/live?" + url.Values{"l": {tokens[0][1], tokens[1][1]}}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	next := func() string {
		buf := make([]byte, 200)
		n, _ := r.Body.Read(buf)
		return string(buf[:n])
	}
	next() // The stream is open.
	two.Add(nil, note{})
	if got := next(); !strings.Contains(got, "data: 1\n") {
		t.Errorf("change of the part: %q", got)
	}
	one.Add(nil, note{})
	if got := next(); !strings.Contains(got, "data: 0\n") {
		t.Errorf("change of the page: %q", got)
	}
	c, b := w.raw("GET", "/", "", "", "Bothy-Part", "second")
	want(t, "only the part", c, b, 200, "part 1")
	if strings.Contains(b, "top") {
		t.Error("the answer has the page")
	}
}
