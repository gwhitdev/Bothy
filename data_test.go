package bothy

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"bothy/h"
)

func newApp(t *testing.T, dir string) *App {
	a := NewWith(Config{Name: "Test", DataDir: dir, LockWait: time.Millisecond})
	a.Log = quiet
	return a
}

func stops(t *testing.T, what, part string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		v := recover()
		s, _ := v.(string)
		if v == nil || !strings.Contains(s, part) {
			t.Errorf("%s: %v", what, v)
		}
	}()
	f()
}

func TestActionIsOneTransaction(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	n := OpenTable[note](a, "n")
	sent := 0
	how := ""
	run := func(h string) error {
		how = h
		return a.Do(func(c *Ctx) error {
			c.After(func() { sent++ })
			n.Add(c, note{Text: "a"})
			c.Exec("insert into n(id, created, text) values('raw', 0, 'b')")
			if len(n.All(c)) != 2 {
				t.Error("the action does not see its own changes")
			}
			switch how {
			case "error":
				return errors.New("no")
			case "sql":
				Query[int](c, "select wrong from n")
			case "panic":
				panic("x")
			}
			return nil
		})
	}
	v := a.broker.at("table:n")
	if run("error") == nil || run("sql") == nil {
		t.Error("no error")
	}
	func() { defer func() { recover() }(); run("panic") }()
	if len(n.All(nil)) != 0 || sent != 0 || a.broker.at("table:n") != v {
		t.Errorf("a failed action left %d rows, %d messages", len(n.All(nil)), sent)
	}
	if err := run("ok"); err != nil || len(n.All(nil)) != 2 || sent != 1 || a.broker.at("table:n") == v {
		t.Error("the good action is not complete", err)
	}
}

func TestSQLMakesAPageLive(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	OpenTable[struct{ Name string }](a, "teams")
	OpenTable[struct {
		Team string `ref:"teams cascade"`
		N    int
	}](a, "points")
	OpenTable[note](a, "other")
	a.Migrate("totals", "create view totals as select t.name, sum(p.n) as n from teams t left join points p on p.team = t.id group by t.id")
	a.Migrate("totals", "this is not SQL, but the script ran before")
	type total struct {
		Name string
		N    int
	}
	var seen []string
	c := &Ctx{Context: a.ctx, app: a, readOnly: true, watched: map[string]uint64{}}
	Query[total](c, "select name, coalesce(n, 0) as n from totals where name <> ?", "x")
	for k := range c.watched {
		seen = append(seen, k)
	}
	c.finish(false)
	slices.Sort(seen)
	if got := strings.Join(seen, " "); got != "table:points table:teams table:totals" {
		t.Error(got)
	}
	a.Do(func(c *Ctx) error {
		c.Exec("insert into teams(id, created, name) values('a', 0, 'A')")
		_, err := c.Exec("insert into points(id, created, team, n) values('p', 0, 'a', 5)")
		return err
	})
	v, o := a.broker.at("table:points"), a.broker.at("table:other")
	a.Do(func(c *Ctx) error { _, err := c.Exec("delete from teams"); return err }) // Also removes points.
	if a.broker.at("table:points") == v {
		t.Error("the cascade gave no signal")
	}
	if a.broker.at("table:other") != o {
		t.Error("a table that did not change gave a signal")
	}
}

func TestReadOnlyHolds(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	n := OpenTable[note](a, "n")
	a.Handler()
	for _, q := range []query{"delete from n returning 1", "insert into n(id, created) values('x', 1) returning 1", "pragma query_only = 0", "commit", "rollback"} {
		c := &Ctx{Context: a.ctx, app: a, readOnly: true, watched: map[string]uint64{}}
		func() {
			defer func() {
				if recover() == nil {
					t.Error("permitted: " + q)
				}
			}()
			Query[int](c, q)
		}()
		c.finish(false)
	}
	if n.Count(nil, "1") != 0 {
		t.Error("a read changed data")
	}
}

func TestPageSeesOneMoment(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	n := OpenTable[note](a, "n")
	c := &Ctx{Context: a.ctx, app: a, readOnly: true, watched: map[string]uint64{}}
	defer c.finish(false)
	OpenTable[note](a, "other").All(c) // The moment of the page starts here.
	n.Add(nil, note{})
	if n.Count(c, "1") != 0 {
		t.Error("the page sees two different moments")
	}
	if c.watched["table:n"] == a.broker.at("table:n") {
		t.Error("the page does not know that it is old")
	}
}

// Joined SQL must not compile.
func TestInjectionDoesNotCompile(t *testing.T) {
	dir, _ := os.Getwd()
	tmp := filepath.Join(dir, "zz_injection")
	os.Mkdir(tmp, 0o755)
	defer os.RemoveAll(tmp)
	for code, good := range map[string]bool{
		`t.Where(c, "text = ?", name)`:                 true,
		`t.Where(c, "text = '" + name + "'")`:          false,
		`bothy.Query[int](c, "select " + name)`:        false,
		`c.Exec("delete from n where id = " + name)`:   false,
		`bothy.Query[int](c, fmt.Sprintf("%s", name))`: false,
	} {
		os.WriteFile(filepath.Join(tmp, "main.go"), []byte(`package main
import ("bothy"; "fmt")
type T struct{ Text string }
func f(c *bothy.Ctx, t *bothy.Table[T], name string) { fmt.Sprint(); `+code+` }
func main() {}`), 0o644)
		out, err := exec.Command("go", "build", "-o", os.DevNull, "./zz_injection").CombinedOutput()
		if (err == nil) != good || !good && !bytes.Contains(out, []byte("as bothy.query value")) {
			t.Errorf("%s: %s", code, out)
		}
	}
}

func TestMigration(t *testing.T) {
	dir := t.TempDir()
	a := newApp(t, dir)
	type v1 struct {
		Name string
		Gone string
		Size int
	}
	n := OpenTable[v1](a, "things")
	n.Add(nil, v1{"stove", "keep me", 3})
	n.Add(nil, v1{"Stove", "", 3})
	a.Close()

	a = newApp(t, dir)
	type v2 struct {
		Title string `was:"name" index:""`
		Size  int
		Added time.Time
		Tags  []string
		Next  string `ref:"things"`
		Ok    bool
	}
	m := OpenTable[v2](a, "things")
	r := m.All(nil)[0]
	if r.Data.Title != "stove" || r.Data.Size != 3 || !r.Data.Added.IsZero() || r.Data.Tags != nil || r.Data.Ok {
		t.Errorf("%+v", r)
	}
	if _, err := m.Add(nil, v2{Title: "new"}); err != nil { // The column "gone" is still there.
		t.Error(err)
	}
	var kept string
	a.Do(func(c *Ctx) error { kept, _ = One[string](c, "select gone from things where gone <> ''"); return nil })
	if kept != "keep me" {
		t.Error("the app lost the data of a removed field")
	}
	a.Close()

	a = newApp(t, dir)
	stops(t, "type change", "has the type INTEGER", func() { OpenTable[struct{ Size string }](a, "things") })
	a.Close()
	a = newApp(t, dir)
	defer a.Close()
	stops(t, "unique with repeated data", "cannot open table", func() {
		OpenTable[struct {
			Title string `unique:"nocase"`
		}](a, "things")
	})
	stops(t, "ref to a closed table", "Open that table first", func() {
		OpenTable[struct {
			X string `ref:"nothing"`
		}](a, "more")
	})
}

type Project struct {
	Name   string `unique:"nocase" max:"40"`
	Status string `options:"Open|Closed"`
}
type Task struct {
	Title   string `max:"40"`
	Project string `ref:"projects" optional:""`
	Hours   float64
	Secret  string `private:"" optional:""`
}

func managed(t *testing.T) *world {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	a.Users = func(id string) (User, bool) {
		u := User{ID: id}
		if id == "ann" {
			u.Roles = []string{"boss"}
		}
		return u, id == "ann" || id == "bob"
	}
	a.Tokens = func(s string) (User, bool) {
		return User{ID: s, Roles: map[string][]string{"ann": {"boss"}}[s]}, s == "ann" || s == "bob"
	}
	Action(a, "sign_in", "Sign in.", Public, func(c *Ctx, in byID) (none, error) { c.GoTo("/tasks"); return none{}, c.SignIn(in.ID) }, HumansOnly())
	Manage[Project](a, "/projects", "Projects", "projects", Role("boss"))
	Manage[Task](a, "/tasks", "Tasks", "tasks", SignedIn)
	w.serve()
	return w
}

func TestManage(t *testing.T) {
	w := managed(t)
	ann, bob := w.browser("ann"), w.browser("bob")
	c, b := w.api("add_project", "ann", `{"name":"Roof","status":"Open"}`)
	want(t, "add", c, b, 200, `"name":"Roof"`)
	var r struct{ Result struct{ ID string } }
	json.Unmarshal([]byte(b), &r)
	p := r.Result.ID
	c, b = w.api("add_project", "ann", `{"name":"ROOF","status":"Open"}`)
	want(t, "unique", c, b, 422, `"name":"This value is in use."`)
	c, b = w.api("add_task", "bob", `{"title":"Nails","project":"none","hours":1}`)
	want(t, "bad link", c, b, 422, "linked item")
	c, b = w.api("add_task", "bob", `{"title":"Nails","project":"`+p+`","hours":1.5,"secret":"hush"}`)
	want(t, "add task", c, b, 200)
	if strings.Contains(b, "hush") {
		t.Error("a private field is in the JSON")
	}
	json.Unmarshal([]byte(b), &r)
	task := r.Result.ID
	c, b = w.get(ann, "/tasks")
	want(t, "boss sees the link", c, b, 200, ">Roof</a>", ">Roof</option>")
	c, b = w.get(bob, "/tasks")
	want(t, "bob sees tasks", c, b, 200, "Nails")
	if strings.Contains(b, "Roof") {
		t.Error("bob sees the name of a project that the policy hides")
	}
	c, b = w.get(ann, "/tasks/"+task)
	want(t, "edit page", c, b, 200, `value="Nails"`, `value="1.5"`, `<option value="`+p+`" selected>`)
	c, b = w.api("change_task", "bob", `{"id":"`+task+`","title":"Screws","hours":2}`)
	want(t, "change", c, b, 200, `"project":""`)
	c, b = w.api("list_tasks", "bob", `{"search":"SCREW"}`)
	want(t, "list", c, b, 200, `"total":1`, "Screws")
	c, b = w.api("remove_task", "bob", `{"id":"`+task+`"}`)
	want(t, "a program must ask", c, b, 202, "waiting")
	c, b = w.post(bob, "remove_task", url.Values{"id": {task}, "_from": {"/tasks/" + task}})
	want(t, "a person removes", c, b, 200, "Removed “Screws”.", "No tasks yet")
	c, b = w.get(bob, "/tasks")
	if strings.Contains(b, "Removed") {
		t.Error("the message shows again")
	}
	c, b = w.get(bob, "/projects")
	want(t, "policy", c, b, 403)
}

func TestGrid(t *testing.T) {
	w := managed(t)
	ann := w.browser("ann")
	for _, n := range []string{"b 100%", "A under_score", "c <b>", "d", "e"} {
		c, b := w.api("add_project", "ann", `{"name":"`+n+`","status":"Open"}`)
		want(t, "add", c, b, 200)
	}
	names := func(path string) string {
		_, b := w.get(ann, path)
		b = b[strings.Index(b, "<main"):]
		var out []string
		for _, m := range regexp.MustCompile(`<a href="/projects/[^"]+">([^<]*)</a>`).FindAllStringSubmatch(b, -1) {
			out = append(out, m[1][:1])
		}
		return strings.Join(out, "")
	}
	for path, want := range map[string]string{
		"/projects": "bAcde", "/projects?sort=name": "Abcde", "/projects?sort=-name": "edcbA", "/projects?q=%25": "b", "/projects?q=_": "A",
		"/projects?sort=id;drop": "bAcde", "/projects?page=99": "bAcde", "/projects?page=-1": "bAcde", "/projects?q='": "",
	} {
		if got := names(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	_, b := w.get(ann, "/projects?q=%3Cscript%3E")
	if strings.Contains(b, "<script>") {
		t.Error("the search text is not escaped")
	}
}

func TestLaterAndScript(t *testing.T) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	n := OpenTable[note](a, "n")
	slow := 0
	a.Page("/", "Home", Public, func(c *Ctx) (h.Node, error) {
		return h.Group(h.H1("Top"), c.Later("slow_part", func() h.Node { slow++; return h.P(n.Count(c, "1"), " notes") })), nil
	})
	Action(a, "add", "Add.", Public, func(c *Ctx, in addNote) (Row[note], error) { return n.Add(c, note{Text: in.Text}) })
	w.serve()
	c, b := w.get(w.web, "/")
	want(t, "first", c, b, 200, "data-empty")
	if slow != 0 {
		t.Error("the slow part ran too early")
	}
	c, b = w.raw("GET", "/", "", "", "Bothy-Part", "slow_part")
	want(t, "part", c, b, 200, "0 notes", "table%3An~")
	if strings.Contains(b, "Top") {
		t.Error("the part has the full page")
	}
	c, b = w.raw("GET", "/", "", "", "Bothy-Part", "nothing")
	want(t, "wrong part", c, b, 404)
	c, b = w.get(w.web, "/?_now=1")
	want(t, "no JavaScript", c, b, 200, "0 notes")
	c, b = w.raw("POST", "/do/add", "", `{"text":"x"}`, "Accept", "application/json")
	want(t, "script", c, b, 200, `"result"`, `"text":"x"`)
	c, b = w.raw("POST", "/do/add", "", `{}`, "Accept", "application/json")
	want(t, "script error", c, b, 422, `"fields":{"text"`)
	c, b = w.raw("POST", "/do/add", "", `{"text":"x"}`, "Accept", "application/json", "Sec-Fetch-Site", "cross-site")
	want(t, "script from another site", c, b, 403)
}

func TestAccounts(t *testing.T) {
	a := newApp(t, t.TempDir())
	w := &world{t: t, app: a}
	x := AddAccounts(a)
	a.Page("/", "Home", SignedIn, func(c *Ctx) (h.Node, error) { return h.P("inside"), nil })
	Action(a, "ping", "Ping.", SignedIn, func(c *Ctx, _ none) (string, error) { return c.User.Name, nil })
	isla, _ := x.People.Add(nil, Account{Name: "Isla", Password: HashPassword("old password 1"), Session: "s"})
	w.serve()
	enter := func(password string) *http.Client {
		c := w.browser("")
		w.post(c, "sign_in", url.Values{"name": {"isla"}, "password": {password}, "_from": {"/sign-in"}})
		return c
	}
	in := func(c *http.Client) bool { _, b := w.get(c, "/"); return strings.Contains(b, "inside") }
	one, two, bad := enter("old password 1"), enter("old password 1"), enter("wrong")
	if !in(one) || !in(two) || in(bad) {
		t.Fatal("sign-in is wrong")
	}
	c, b := w.get(one, "/people")
	want(t, "not an admin", c, b, 403)
	c, b = w.post(one, "make_token", url.Values{"name": {"robot"}})
	want(t, "token", c, b, 200, "bothy_")
	tok := regexp.MustCompile(`bothy_[A-Z0-9]+`).FindString(b)
	c, b = w.api("ping", tok, "{}")
	want(t, "token works", c, b, 200, "Isla")
	c, b = w.get(one, "/account")
	want(t, "account page", c, b, 200, "robot", "Used just now")
	if strings.Contains(b, tok) || strings.Contains(b, HashToken(tok)) {
		t.Error("the page shows the token")
	}
	c, b = w.post(one, "change_password", url.Values{"now": {"old password 1"}, "new": {"new password 2"}, "_from": {"/"}})
	want(t, "change", c, b, 200)
	if !in(one) || in(two) {
		t.Error("the other session did not end, or this one did")
	}
	if in(enter("old password 1")) || !in(enter("new password 2")) {
		t.Error("the password did not change")
	}
	x.People.Remove(nil, isla.ID)
	c, b = w.api("ping", tok, "{}")
	want(t, "token of a removed person", c, b, 401)
	if in(one) {
		t.Error("a removed person has access")
	}
}

func TestJobs(t *testing.T) {
	a := newApp(t, t.TempDir())
	n := OpenTable[note](a, "n")
	i := 0
	a.Every(time.Millisecond, "tick", func(c *Ctx) error {
		i++
		n.Add(c, note{})
		if i == 1 {
			panic("a job that fails must not stop the next run")
		}
		return nil
	})
	go a.jobs[0]()
	for range 200 {
		if n.Count(nil, "1") > 1 {
			a.Close()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("the job did not run")
}
