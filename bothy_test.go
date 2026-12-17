package bothy

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"bothy/h"
)

type note struct {
	Text string
	Tags []string
}
type addNote struct {
	Text string `max:"20"`
	Size int    `optional:"" min:"1" max:"9"`
	Kind string `optional:"" options:"a|b"`
}
type typo struct {
	A string `optoinal:""`
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type byID struct{ ID string }

type world struct {
	t     *testing.T
	app   *App
	notes *Table[note]
	srv   *httptest.Server
	web   *http.Client
}

func build(t *testing.T, dir string) *world {
	a := NewWith(Config{Name: "Test", DataDir: dir, LockWait: time.Millisecond})
	a.Log = quiet
	w := &world{t: t, app: a, notes: OpenTable[note](a, "notes")}
	users := map[string]User{"ann": {Roles: []string{"admin"}}, "bob": {}}
	a.Users = func(id string) (User, bool) { u, ok := users[id]; return u, ok }
	a.Tokens = func(s string) (User, bool) {
		id := strings.TrimPrefix(s, "tok-")
		u, ok := users[id]
		u.ID = id
		return u, ok && s != id
	}
	a.SignInPath = "/in"
	// The pages run after all declarations, so they can use handles that are
	// assigned below.
	var signIn *Act[byID, struct{}]
	var addNoteAct *Act[addNote, Row[note]]
	var removeNote *Act[byID, Row[note]]
	a.Page("/in", "In", Public, func(c *Ctx) (h.Node, error) { return c.Form(signIn), nil })
	a.Page("/", "Home", SignedIn, func(c *Ctx) (h.Node, error) {
		return h.Group(h.Each(w.notes.All(c), func(r Row[note]) h.Node {
			return h.P(r.Data.Text, c.Form(removeNote, Fix("id", r.ID)))
		}), c.Form(addNoteAct)), nil
	})
	a.Page("/admin", "Admin", Role("admin"), func(c *Ctx) (h.Node, error) { return h.P("secret area"), nil })
	a.Page("/writes", "W", Public, func(c *Ctx) (h.Node, error) {
		_, err := w.notes.Add(c, note{Text: "bad"})
		return nil, err
	})
	a.Page("/panic", "P", Public, func(c *Ctx) (h.Node, error) { panic("private detail") })
	signIn = Action(a, "sign_in", "Sign in.", Public, func(c *Ctx, in byID) (struct{}, error) {
		c.GoTo("/")
		return struct{}{}, c.SignIn(in.ID)
	}, HumansOnly())
	addNoteAct = Action(a, "add_note", "Add a note.", SignedIn, func(c *Ctx, in addNote) (Row[note], error) {
		if in.Text == "boom" {
			return Row[note]{}, errors.New("private detail")
		}
		return w.notes.Add(c, note{Text: in.Text})
	})
	removeNote = Action(a, "remove_note", "Remove a note.", SignedIn, func(c *Ctx, in byID) (Row[note], error) { return w.notes.Remove(c, in.ID) },
		AskHuman(func(c *Ctx, in byID) string { r, _ := w.notes.Get(c, in.ID); return "Remove the note: " + r.Data.Text }))
	Action(a, "sneaky", "Says that it reads, but writes.", SignedIn, func(c *Ctx, in struct{}) (Row[note], error) { return w.notes.Add(c, note{}) }, ReadOnly())
	Action(a, "half", "Fails after a change.", SignedIn, func(c *Ctx, in struct{}) (int, error) {
		w.notes.Add(c, note{Text: "half"})
		return 0, Fail(409, "no")
	})
	Action(a, "limited", "Has a limit.", SignedIn, func(c *Ctx, in struct{}) (int, error) { return 1, nil }, Limit(2, time.Hour))
	Action(a, "admin_job", "For the admin.", Role("admin"), func(c *Ctx, in struct{}) (int, error) { return 1, nil })
	w.serve()
	return w
}

func (w *world) serve() {
	w.srv = httptest.NewServer(w.app.Handler())
	w.web = w.browser("")
	w.t.Cleanup(func() { w.app.broker.close(); w.srv.Close(); w.app.Close() })
}

func (w *world) browser(user string) *http.Client {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if user != "" {
		w.post(c, "sign_in", url.Values{"id": {user}})
	}
	return c
}
func read(t *testing.T, r *http.Response, err error) (int, string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}
func (w *world) get(c *http.Client, path string) (int, string) {
	w.t.Helper()
	r, err := c.Get(w.srv.URL + path)
	return read(w.t, r, err)
}
func (w *world) post(c *http.Client, name string, v url.Values) (int, string) {
	w.t.Helper()
	r, err := c.PostForm(w.srv.URL+"/do/"+name, w.signed(c, name, v))
	return read(w.t, r, err)
}

// signed adds the signature of a form that has no Fix values.
func (w *world) signed(c *http.Client, name string, v url.Values) url.Values {
	u, _ := url.Parse(w.srv.URL)
	id := ""
	for _, k := range c.Jar.Cookies(u) {
		if k.Name == "bothy" {
			s, _, _ := strings.Cut(k.Value, ".")
			b, _ := base64.RawURLEncoding.DecodeString(s)
			id = string(b)
		}
	}
	out := url.Values{"_fixed": {""}, "_sig": {w.app.sign("fixed", id+"\x00"+name+"\x00")}}
	for k, x := range v {
		out[k] = x
	}
	return out
}
func (w *world) raw(method, path, token, body string, head ...string) (int, string) {
	w.t.Helper()
	q, _ := http.NewRequest(method, w.srv.URL+path, strings.NewReader(body))
	q.Header.Set("Content-Type", "application/json")
	if token != "" {
		q.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i < len(head); i += 2 {
		if head[i] == "Host" {
			q.Host = head[i+1]
		}
		q.Header.Set(head[i], head[i+1])
	}
	r, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(q)
	return read(w.t, r, err)
}
func (w *world) api(name, token, body string) (int, string) {
	w.t.Helper()
	return w.raw("POST", "/api/"+name, token, body)
}
func want(t *testing.T, what string, code int, body string, wantCode int, parts ...string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("%s: status %d, want %d: %s", what, code, wantCode, body)
	}
	for _, p := range parts {
		if !strings.Contains(body, p) {
			t.Errorf("%s: no %q in %s", what, p, body)
		}
	}
}

func TestPolicies(t *testing.T) {
	w := build(t, t.TempDir())
	ann, bob := w.browser("ann"), w.browser("bob")
	c, b := w.get(w.web, "/")
	want(t, "signed out goes to sign-in", c, b, 200, `action="/do/sign_in"`)
	c, b = w.get(bob, "/admin")
	want(t, "bob at admin", c, b, 403)
	if strings.Contains(b, "secret area") {
		t.Error("leak")
	}
	c, b = w.get(ann, "/admin")
	want(t, "ann at admin", c, b, 200, "secret area")
	c, b = w.api("admin_job", "tok-bob", "{}")
	want(t, "bob api", c, b, 403)
	c, b = w.api("add_note", "", `{"text":"x"}`)
	want(t, "no token", c, b, 401)
	c, b = w.api("add_note", "wrong", `{"text":"x"}`)
	want(t, "bad token", c, b, 401)
	c, b = w.api("sign_in", "tok-bob", `{"id":"ann"}`)
	want(t, "humans only", c, b, 404)
	c, b = w.post(bob, "admin_job", nil)
	want(t, "bob form", c, b, 403)
	if len(w.notes.All(nil)) != 0 {
		t.Error("something wrote data")
	}
}

func TestCookieIsNotAnAPIKeyAndCannotBeChanged(t *testing.T) {
	w := build(t, t.TempDir())
	u, _ := url.Parse(w.srv.URL)
	ck := w.browser("bob").Jar.Cookies(u)[0]
	c, b := w.raw("POST", "/api/add_note", "", `{"text":"x"}`, "Cookie", ck.String())
	want(t, "cookie on api", c, b, 401)
	// "YW5u" is "ann" in base64.
	bad := "bothy=YW5u" + ck.Value[strings.IndexByte(ck.Value, '.'):]
	c, b = w.raw("GET", "/admin", "", "", "Cookie", bad)
	want(t, "changed cookie", c, b, 303)
}

func TestSameRulesForAllCallers(t *testing.T) {
	w := build(t, t.TempDir())
	bob := w.browser("bob")
	for _, x := range []struct{ form, json, msg string }{
		{"", `{}`, "necessary"},
		{"text=+++", `{"text":"   "}`, "necessary"},
		{"text=" + strings.Repeat("x", 21), `{"text":"` + strings.Repeat("x", 21) + `"}`, "20 characters or less"},
		{"text=a&size=10", `{"text":"a","size":10}`, "9 or less"},
		{"text=a&size=1.5", `{"text":"a","size":1.5}`, "whole number"},
		{"text=a&kind=c", `{"text":"a","kind":"c"}`, "one of these"},
		{"text=a%00b", `{"text":"a\u0000b"}`, "not permitted"},
	} {
		v, _ := url.ParseQuery(x.form)
		v.Set("_from", "/")
		c, b := w.post(bob, "add_note", v)
		want(t, "form "+x.form, c, b, 422, x.msg)
		c, b = w.api("add_note", "tok-bob", x.json)
		want(t, "api "+x.json, c, b, 422, x.msg)
	}
	c, b := w.api("add_note", "tok-bob", `{"text":"a","admin":true}`)
	want(t, "unknown field", c, b, 422, "no field")
	c, b = w.api("add_note", "tok-bob", `{"text":5}`)
	want(t, "wrong type", c, b, 422, "Use text")
	if len(w.notes.All(nil)) != 0 {
		t.Error("bad input was kept")
	}
}

func TestFormKeepsTextBesideTheRightField(t *testing.T) {
	w := build(t, t.TempDir())
	bob := w.browser("bob")
	_, page := w.get(bob, "/")
	key := regexp.MustCompile(`name="_form" value="([^"]+)"`).FindStringSubmatch(page)[1]
	c, b := w.post(bob, "add_note", url.Values{"text": {`"><script>x`}, "size": {"99"}, "_from": {"/"}, "_form": {key}})
	want(t, "error page", c, b, 422, `value="&#34;&gt;&lt;script&gt;x"`, `aria-invalid="true"`, "9 or less")
}

func TestHostileRequests(t *testing.T) {
	w := build(t, t.TempDir())
	u, _ := url.Parse(w.srv.URL)
	ck := w.browser("bob").Jar.Cookies(u)[0].String()
	for _, hd := range [][]string{{"Sec-Fetch-Site", "cross-site"}, {"Sec-Fetch-Site", "same-site"}, {"Origin", "https://evil.example"}, {"Origin", "null"}} {
		c, b := w.raw("POST", "/do/add_note", "", "text=x", append(hd, "Cookie", ck, "Content-Type", "application/x-www-form-urlencoded")...)
		want(t, "other site "+hd[1], c, b, 403)
		c, b = w.raw("POST", "/mcp", "tok-bob", `{}`, hd...)
		want(t, "other site mcp", c, b, 403)
	}
	c, b := w.raw("GET", "/in", "", "", "Host", "evil.example")
	want(t, "DNS rebinding", c, b, 421)
	for _, p := range []string{"//evil.example", `/\evil.example`, "https://evil.example", "javascript:alert(1)"} {
		if got := localPath(p); got != "/" {
			t.Errorf("redirect to %q is possible", got)
		}
	}
	c, b = w.api("add_note", "tok-bob", `{"text":"`+strings.Repeat("x", maxBody+1)+`"}`)
	want(t, "large body", c, b, 413)
}

func TestErrorsStayPrivate(t *testing.T) {
	w := build(t, t.TempDir())
	c1, b1 := w.api("add_note", "tok-bob", `{"text":"boom"}`)
	c2, b2 := w.get(w.web, "/panic")
	for _, x := range []struct {
		c int
		b string
	}{{c1, b1}, {c2, b2}} {
		want(t, "error", x.c, x.b, 500, "Reference")
		if strings.Contains(x.b, "private") {
			t.Error("leak: " + x.b)
		}
	}
}

func TestReadsCannotWrite(t *testing.T) {
	w := build(t, t.TempDir())
	c, b := w.get(w.web, "/writes")
	want(t, "page", c, b, 500)
	c, b = w.api("sneaky", "tok-bob", `{}`)
	want(t, "ReadOnly action", c, b, 500)
	c, b = w.api("half", "tok-bob", `{}`)
	want(t, "action that fails", c, b, 409)
	if len(w.notes.All(nil)) != 0 {
		t.Error("a read or a failed action changed data")
	}
}

func TestLimit(t *testing.T) {
	w := build(t, t.TempDir())
	for i, code := range []int{200, 200, 429} {
		c, b := w.api("limited", "tok-bob", `{}`)
		want(t, fmt.Sprint("call ", i), c, b, code)
	}
	c, b := w.api("limited", "tok-ann", `{}`)
	want(t, "other user", c, b, 200)
}

func (w *world) ask(id string) string {
	c, b := w.api("remove_note", "tok-bob", `{"id":"`+id+`"}`)
	want(w.t, "ask", c, b, 202, "waiting")
	var r struct{ Result Pending }
	json.Unmarshal([]byte(b), &r)
	return r.Result.ApprovalID
}

func TestApproval(t *testing.T) {
	w := build(t, t.TempDir())
	ann, bob := w.browser("ann"), w.browser("bob")
	n, _ := w.notes.Add(nil, note{Text: "keep"})
	id := w.ask(n.ID)
	if len(w.notes.All(nil)) != 1 {
		t.Fatal("the action ran with no approval")
	}
	c, b := w.get(bob, "/")
	want(t, "banner", c, b, 200, "1 request waits")
	c, b = w.get(bob, approvalsPath)
	want(t, "page explains the request", c, b, 200, n.ID, "Remove the note: keep")
	form := url.Values{"approval_id": {id}, "_from": {approvalsPath}}
	c, b = w.api("approve_request", "tok-bob", `{"approval_id":"`+id+`"}`)
	want(t, "a program cannot approve", c, b, 404)
	c, b = w.post(ann, "approve_request", form)
	want(t, "another user cannot approve", c, b, 404)
	c, b = w.api("check_approval", "tok-ann", `{"approval_id":"`+id+`"}`)
	want(t, "another user cannot read", c, b, 404)

	var wg sync.WaitGroup // Many clicks at the same time.
	ok := make(chan int, 10)
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := bob.PostForm(w.srv.URL+"/do/approve_request", w.signed(bob, "approve_request", form))
			if err == nil {
				r.Body.Close()
				if r.StatusCode == 200 {
					ok <- 1
				}
			}
		}()
	}
	wg.Wait()
	if len(ok) != 1 {
		t.Errorf("the approval worked %d times", len(ok))
	}
	c, b = w.api("check_approval", "tok-bob", `{"approval_id":"`+id+`"}`)
	want(t, "result", c, b, 200, `"done"`, "keep")
	if len(w.notes.All(nil)) != 0 {
		t.Error("the action did not run")
	}

	n, _ = w.notes.Add(nil, note{Text: "stay"})
	id = w.ask(n.ID)
	w.post(bob, "refuse_request", url.Values{"approval_id": {id}})
	c, b = w.api("check_approval", "tok-bob", `{"approval_id":"`+id+`"}`)
	want(t, "refused", c, b, 200, "refused")
	if len(w.notes.All(nil)) != 1 {
		t.Error("a refused action ran")
	}
}

func TestMCP(t *testing.T) {
	w := build(t, t.TempDir())
	c, b := w.raw("POST", "/mcp", "tok-bob", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	want(t, "initialize", c, b, 200, `"protocolVersion":"2025-06-18"`)
	c, b = w.raw("POST", "/mcp", "tok-bob", `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	want(t, "notification", c, b, 202)
	c, b = w.raw("POST", "/mcp", "tok-bob", `{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)
	want(t, "list", c, b, 200, `"add_note"`, `"check_approval"`, `"maxLength":20`)
	if strings.Contains(b, "admin_job") || strings.Contains(b, "sign_in") || strings.Contains(b, "approve_request") {
		t.Error("the list shows a tool that bob cannot call: " + b)
	}
	c, b = w.raw("POST", "/mcp", "tok-bob", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"add_note","arguments":{"text":"hi"}}}`)
	want(t, "call", c, b, 200, `"isError":false`)
	c, b = w.raw("POST", "/mcp", "tok-bob", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"add_note","arguments":{}}}`)
	want(t, "bad call", c, b, 200, `"isError":true`, "necessary")
	c, b = w.raw("POST", "/mcp", "tok-bob", `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"admin_job"}}`)
	want(t, "no rights", c, b, 200, `"isError":true`)
	c, b = w.raw("GET", "/mcp", "", "")
	want(t, "no stream", c, b, 405)
}

func TestLiveMissesNothing(t *testing.T) {
	w := build(t, t.TempDir())
	bob := w.browser("bob")
	_, b := w.get(bob, "/")
	live := "/_bothy/live?l=" + url.QueryEscape(regexp.MustCompile(`data-live="([^"]+)"`).FindStringSubmatch(b)[1])
	w.notes.Add(nil, note{Text: "between page and stream"})
	r, err := bob.Get(w.srv.URL + live)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	buf := make([]byte, 100)
	n, _ := r.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "change") {
		t.Errorf("no signal: %q", buf[:n])
	}
	w.notes.Add(nil, note{Text: "later"})
	n, _ = r.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "change") {
		t.Errorf("no second signal: %q", buf[:n])
	}
	c, b := w.get(w.browser("ann"), live)
	want(t, "another user's stream", c, b, 403)
}

func TestTableSurvives(t *testing.T) {
	dir := t.TempDir()
	open := func() (*App, *Table[note]) {
		a := NewWith(Config{DataDir: dir, LockWait: time.Millisecond})
		return a, OpenTable[note](a, "n")
	}
	a, n := open()
	x, _ := n.Add(nil, note{"one", []string{"t"}})
	y, _ := n.Add(nil, note{"two", nil})
	n.Change(nil, x.ID, func(v *note) error { v.Text = "ONE"; return nil })
	n.Remove(nil, y.ID)
	if _, err := n.Change(nil, x.ID, func(v *note) error { v.Text = "lost"; return errors.New("no") }); err == nil {
		t.Error("no error")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("two apps opened one data folder")
			}
		}()
		open()
	}()
	copy := filepath.Join(dir, "copy.db")
	if err := a.Backup(copy); err != nil {
		t.Error(err)
	}
	if a.Backup(copy) == nil {
		t.Error("a backup replaced a file")
	}
	a.Close()
	os.Rename(copy, filepath.Join(dir, "app.db"))
	a, n = open()
	defer a.Close()
	all := n.All(nil)
	if len(all) != 1 || all[0].Data.Text != "ONE" || all[0].Data.Tags[0] != "t" || !all[0].Created.Equal(x.Created) {
		t.Errorf("wrong data: %+v", all)
	}
}

func TestTableManyWriters(t *testing.T) {
	w := build(t, t.TempDir())
	r, _ := w.notes.Add(nil, note{})
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.notes.Change(nil, r.ID, func(n *note) error { n.Text += "x"; return nil })
			w.notes.All(nil)
		}()
	}
	wg.Wait()
	if r, _ = w.notes.Get(nil, r.ID); len(r.Data.Text) != 100 {
		t.Errorf("lost changes: %d", len(r.Data.Text))
	}
}

func TestMistakesStopTheStart(t *testing.T) {
	a := NewWith(Config{DataDir: t.TempDir()})
	defer a.Close()
	nop := func(*Ctx, struct{}) (int, error) { return 0, nil }
	for name, f := range map[string]func(){
		"no policy":     func() { Action(a, "x1", "x", Policy{}, nop) },
		"no text":       func() { Action(a, "x2", "", Public, nop) },
		"tag typo":      func() { Action(a, "x3", "x", Public, func(*Ctx, typo) (int, error) { return 0, nil }) },
		"bad type":      func() { Action(a, "x4", "x", Public, func(*Ctx, struct{ A []int }) (int, error) { return 0, nil }) },
		"public ask":    func() { Action(a, "x5", "x", Public, nop, AskHuman(func(*Ctx, struct{}) string { return "" })) },
		"wrong explain": func() { Action(a, "x6", "x", SignedIn, nop, AskHuman(func(*Ctx, byID) string { return "" })) },
		"page policy":   func() { a.Page("/z", "z", Policy{}, nil) },
		"inline script": func() { h.A("onclick", "x") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

func TestPassword(t *testing.T) {
	hash := HashPassword("right")
	if !CheckPassword(hash, "right") || CheckPassword(hash, "wrong") || CheckPassword("", "right") || CheckPassword("", "") {
		t.Error("the password check is wrong")
	}
}

func TestUnsafeURL(t *testing.T) {
	for _, u := range []string{"javascript:alert(1)", " java\tscript:x", "data:text/html,x", "JAVASCRIPT:x"} {
		var b bytes.Buffer
		h.Link(h.Href(u), "x").Render(&b)
		if !strings.Contains(b.String(), "#blocked") {
			t.Errorf("%q is in %s", u, b.String())
		}
	}
}

func TestOpenURL(t *testing.T) {
	for _, c := range []struct {
		cfg  Config
		want string
	}{
		{Config{Addr: "127.0.0.1:8080"}, "http://127.0.0.1:8080"},
		{Config{Addr: ":8080"}, "http://localhost:8080"},
		{Config{Addr: "0.0.0.0:3000"}, "http://localhost:3000"},
		{Config{Addr: "[::]:8080"}, "http://localhost:8080"},
		{Config{Addr: ":8080", Hosts: []string{"trips.example.com"}}, "http://trips.example.com:8080"},
		{Config{Addr: ":8080", Hosts: []string{"trips.example.com"}, TrustProxy: true}, "https://trips.example.com"},
	} {
		if got := (&App{cfg: c.cfg}).openURL(); got != c.want {
			t.Errorf("%+v: got %s, want %s", c.cfg, got, c.want)
		}
	}
}
