package bothy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

var actionName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type action struct {
	name, about              string
	who                      Policy
	fields                   []*field
	in                       reflect.Type
	reactors                 [][]int
	formOnly                 bool
	run                      func(c *Ctx, in any) (any, error)
	humansOnly, machinesOnly bool
	askHuman, reads          bool
	explain                  func(c *Ctx, in any) string
	limit                    int
	at                       string // The line that declared it.
	per                      time.Duration
}

// Option changes an action.
type Option func(*action)

// HumansOnly hides the action from the API and from MCP.
func HumansOnly() Option { return func(a *action) { a.humansOnly = true } }

// FormOnly accepts only a form that the app showed. The API, MCP and
// bothy.do cannot use the action, so nobody can change a value from Fix.
func FormOnly() Option { return func(a *action) { a.humansOnly, a.formOnly = true, true } }

// MachinesOnly hides the action from forms.
func MachinesOnly() Option { return func(a *action) { a.machinesOnly = true } }

// ReadOnly says that the action does not change data. Tables enforce this.
func ReadOnly() Option { return func(a *action) { a.reads = true } }

// AskHuman stops each call from a program until the same user approves it in
// the browser. The app then runs the action with the exact input that the user
// saw. A person who uses the form does not see this step.
//
// The function explain is necessary. It tells the person in plain words what
// will occur, such as: Remove "Stove" from the list. An ID alone is not enough.
func AskHuman[In any](explain func(c *Ctx, in In) string) Option {
	return func(a *action) {
		if explain == nil || reflect.TypeFor[In]() != a.in {
			mistake("bothy: AskHuman on " + a.name + " needs a function that takes the input of the action")
		}
		a.askHuman = true
		a.explain = func(c *Ctx, in any) string { return explain(c, in.(In)) }
	}
}

// Limit permits n calls in a period for each user, or for each address when
// nobody is signed in.
func Limit(n int, per time.Duration) Option { return func(a *action) { a.limit, a.per = n, per } }

// Action declares something that a user can do. The fields of In become the
// form, the JSON schema and the checks. Write about for people and programs:
// it is the description of the MCP tool.
func Action[In, Out any](a *App, name, about string, who Policy, run func(c *Ctx, in In) (Out, error), opts ...Option) *Act[In, Out] {
	if !actionName.MatchString(name) {
		mistake("bothy: an action name must look like add_note: " + name)
	}
	if a.actions[name] != nil {
		mistake("bothy: two actions have the name " + name)
	}
	if strings.TrimSpace(about) == "" {
		mistake("bothy: action " + name + " has no description")
	}
	who.mustBeSet("action " + name)
	t := reflect.TypeFor[In]()
	act := &action{name: name, about: about, who: who, in: t, fields: fieldsOf(name, t),
		run: func(c *Ctx, in any) (any, error) { return run(c, in.(In)) }}
	act.reactors = reactorsOf(name, t)
	if len(act.reactors) == 0 && slices.ContainsFunc(act.fields, func(f *field) bool { return f.Computed }) {
		mistake("bothy: " + name + " has a computed field, but " + t.Name() + " has no method React")
	}
	for _, o := range opts {
		o(act)
	}
	if act.askHuman && (act.humansOnly || who.name == Public.name) {
		mistake("bothy: AskHuman on " + name + " needs a signed-in policy and an action that programs can call")
	}
	if act.humansOnly && act.machinesOnly {
		mistake("bothy: nobody can call " + name)
	}
	act.at = a.line()
	a.declare(act.at, "action "+name+": "+who.name)
	a.actions[name] = act
	a.order = append(a.order, act)
	return &Act[In, Out]{act}
}

// Act is the handle of an action. Give it to Ctx.Form or Ctx.DialogForm to
// show the action as a form. In and Out are the input and the result.
type Act[In, Out any] struct{ x *action }

// Name is the name of the action in the API and in MCP, such as add_trip.
func (a *Act[In, Out]) Name() string { return a.x.name }

func (a *Act[In, Out]) def() *action {
	if a == nil {
		return nil
	}
	return a.x
}

// AnyAction is the handle of an action, whatever its types. Only Act satisfies
// it.
type AnyAction interface{ def() *action }

func (x *action) title() string { return words(x.name) }
func (x *action) field(name string) *field {
	for _, f := range x.fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func (x *action) allowed(c *Ctx) error {
	if x.who.allows(c) {
		return nil
	}
	if c.User.ID == "" {
		return Fail(401, "Sign in first.")
	}
	return Fail(403, "You are not allowed to do this.")
}

// do is the one path for all callers: policy, limit, input, approval, run.
func (a *App) do(c *Ctx, x *action, input func() (reflect.Value, error)) (any, error) {
	if err := x.allowed(c); err != nil {
		return nil, err
	}
	if x.limit > 0 {
		who := "ip:" + a.clientIP(c.r)
		if c.User.ID != "" {
			who = "user:" + c.User.ID
		}
		if !a.limits.allow(x.name+"|"+who, x.limit, x.per) {
			return nil, Fail(429, "Too many tries. Wait, then try again.")
		}
	}
	in, err := func() (in reflect.Value, err error) {
		defer try(&err)
		if in, err = input(); err == nil {
			err = x.finishInput(c, in)
		}
		return in, err
	}()
	if err != nil {
		return nil, err
	}
	if x.askHuman && c.Machine {
		return a.ask(c, x, in)
	}
	return a.call(c, x, in.Interface())
}

func (a *App) call(c *Ctx, x *action, in any) (any, error) {
	start := time.Now()
	out, err := a.inTransaction(c, x, in)
	a.Log.Info("action", "name", x.name, "user", c.User.ID, "machine", c.Machine, "ok", err == nil, "ms", time.Since(start).Milliseconds())
	return out, err
}

// inTransaction runs the action. It keeps all changes, or none.
func (a *App) inTransaction(c *Ctx, x *action, in any) (out any, err error) {
	old := *c
	c.tx, c.after, c.readOnly, c.page = nil, nil, x.reads, false
	if !x.reads { // If the client leaves, the action still runs to its end.
		c.Context = context.WithoutCancel(c.Context)
	}
	done := false
	defer func() {
		if !done {
			c.finish(false)
		}
		c.tx, c.after, c.readOnly, c.page, c.Context = old.tx, old.after, old.readOnly, old.page, old.Context
	}()
	out, err = func() (out any, err error) {
		defer try(&err)
		return x.run(c, in)
	}()
	if err != nil {
		return nil, err
	}
	done = true
	if err = c.finish(true); err != nil {
		return nil, err
	}
	for _, f := range c.after {
		f()
	}
	return out, nil
}

func (x *action) fromForm(v url.Values) (reflect.Value, error) {
	for k := range v {
		if !strings.HasPrefix(k, "_") && x.field(k) == nil {
			return reflect.Value{}, Fail(400, "There is no field with the name "+k+".")
		}
	}
	return parse(x.fields, x.in, false, func(n string) (any, bool) {
		if !v.Has(n) || v.Get(n) == "" {
			return nil, false
		}
		return formValue(v.Get(n)), true
	})
}

func (x *action) fromJSON(b []byte) (reflect.Value, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		b = []byte("{}")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil || m == nil {
		return reflect.Value{}, Fail(400, "Send one JSON object.")
	}
	if _, err := d.Token(); err != io.EOF {
		return reflect.Value{}, Fail(400, "Send one JSON object.")
	}
	for k := range m {
		if x.field(k) == nil {
			return reflect.Value{}, &Problem{Status: 422, Message: "Correct the input.", Fields: map[string]string{k: "There is no field with this name."}}
		}
	}
	return parse(x.fields, x.in, true, func(n string) (any, bool) { v, ok := m[n]; return v, ok && v != nil })
}

// serveForm runs an action for a person. If the input is not correct, it shows
// the same page again with the message beside the field.
//
// If the browser asks for JSON, it sends JSON. The bothy.do function in
// JavaScript uses this. The check for the same site protects both.
func (a *App) serveForm(w http.ResponseWriter, r *http.Request) {
	c := a.newCtx(w, r)
	defer c.finish(false)
	if r.Header.Get("Accept") == "application/json" {
		a.serveScript(c)
		return
	}
	x := a.actions[r.PathValue("name")]
	if x == nil || x.machinesOnly {
		a.errorPage(c, Fail(404, "This action does not exist."))
		return
	}
	if err := r.ParseForm(); err != nil {
		a.errorPage(c, Fail(400, "The form is not correct or is too large."))
		return
	}
	from := localPath(r.PostForm.Get("_from"))
	if r.Header.Get("Bothy-React") != "" { // The user types. Nothing is saved.
		if err := x.allowed(c); err != nil {
			a.errorPage(c, err)
			return
		}
		c.finish(false)
		a.showForm(w, r, from, &formState{key: r.PostForm.Get("_form"), status: 200, values: r.PostForm, prob: &Problem{}, typing: true})
		return
	}
	_, err := a.do(c, x, func() (reflect.Value, error) {
		if err := c.checkFixed(x.name, r.PostForm); err != nil {
			return reflect.Value{}, err
		}
		return x.fromForm(r.PostForm)
	})
	if err == nil {
		if c.result != nil {
			c.page = true
			a.write(c, 200, c.title, c.result)
			return
		}
		if c.toast != "" {
			s := base64.RawURLEncoding.EncodeToString([]byte(c.toast))
			http.SetCookie(w, &http.Cookie{Name: "bothy_toast", Value: s + "." + a.sign("toast", s), Path: "/", MaxAge: 10,
				HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: !isLocal(r.Host)})
		}
		if c.goTo == "" {
			c.goTo = from
		}
		http.Redirect(w, r, c.goTo, http.StatusSeeOther)
		return
	}
	c.finish(false)
	p := a.problem(r, err)
	if p.Status == 401 && a.SignInPath != "" && c.User.ID == "" && x.who.name != Public.name {
		http.Redirect(w, r, a.SignInPath, http.StatusSeeOther)
		return
	}
	a.showForm(w, r, from, &formState{key: r.PostForm.Get("_form"), status: p.Status, values: r.PostForm, prob: p})
}

// showForm shows the page of a form again, with the values that the user sent.
func (a *App) showForm(w http.ResponseWriter, r *http.Request, from string, st *formState) {
	r2 := r.Clone(context.WithValue(r.Context(), formKey{}, st))
	r2.Method, r2.Body, r2.PostForm, r2.Form = "GET", http.NoBody, nil, nil
	r2.URL, _ = url.Parse(from)
	a.mux.ServeHTTP(w, r2)
}

func (a *App) serveScript(c *Ctx) {
	x := a.actions[c.r.PathValue("name")]
	out, err := func() (any, error) {
		if x == nil || x.machinesOnly || x.formOnly {
			return nil, Fail(404, "This action does not exist.")
		}
		b, err := readJSON(c.r)
		if err != nil {
			return nil, err
		}
		return a.do(c, x, func() (reflect.Value, error) { return x.fromJSON(b) })
	}()
	if err != nil {
		p := a.problem(c.r, err)
		sendJSON(c.w, p.Status, map[string]any{"error": p})
		return
	}
	sendJSON(c.w, 200, map[string]any{"result": out})
}

func sendJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		status, b = 500, []byte(`{"error":{"status":500,"message":"The result cannot be JSON."}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(b)
}

func readJSON(r *http.Request) ([]byte, error) {
	if t, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(strings.ToLower(t)) != "application/json" {
		return nil, Fail(415, "Use Content-Type: application/json.")
	}
	b, err := io.ReadAll(r.Body)
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		return nil, Fail(413, "The request is too large.")
	}
	if err != nil {
		return nil, Fail(400, "The app cannot read the request.")
	}
	return b, nil
}

func (a *App) serveAPI(w http.ResponseWriter, r *http.Request) {
	asks := false
	out, err := func() (any, error) {
		c, err := a.machineCtx(w, r)
		if err != nil {
			return nil, err
		}
		defer c.finish(false)
		x := a.actions[r.PathValue("name")]
		asks = x != nil && x.askHuman
		if x == nil || x.humansOnly {
			return nil, Fail(404, "This action does not exist.")
		}
		b, err := readJSON(r)
		if err != nil {
			return nil, err
		}
		return a.do(c, x, func() (reflect.Value, error) { return x.fromJSON(b) })
	}()
	if err != nil {
		p := a.problem(r, err)
		sendJSON(w, p.Status, map[string]any{"error": p})
		return
	}
	status := 200
	if asks {
		status = 202
	}
	sendJSON(w, status, map[string]any{"result": out})
}

// visible returns the actions that this program can call.
func (a *App) visible(c *Ctx) []*action {
	var out []*action
	for _, x := range a.order {
		if !x.humansOnly && x.who.allows(c) {
			out = append(out, x)
		}
	}
	return out
}

func (a *App) serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	c, err := a.machineCtx(w, r)
	if err != nil {
		sendJSON(w, 401, map[string]any{"error": err})
		return
	}
	defer c.finish(false)
	paths := map[string]any{}
	for _, x := range a.visible(c) {
		resp := map[string]any{"200": map[string]any{"description": "The result."}, "422": map[string]any{"description": "The input is not correct."}}
		if x.askHuman {
			resp["202"] = map[string]any{"description": "A person must approve this call. Use check_approval."}
		}
		paths["/api/"+x.name] = map[string]any{"post": map[string]any{"operationId": x.name, "summary": x.title(), "description": x.about,
			"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": schemaOf(x.fields)}}},
			"responses":   resp}}
	}
	sendJSON(w, 200, map[string]any{"openapi": "3.1.0", "info": map[string]any{"title": a.cfg.Name, "version": "1"}, "paths": paths,
		"components": map[string]any{"securitySchemes": map[string]any{"token": map[string]any{"type": "http", "scheme": "bearer"}}},
		"security":   []any{map[string]any{"token": []any{}}, map[string]any{}}})
}

func (a *App) describe() any {
	type act struct {
		Name     string `json:"name"`
		About    string `json:"about"`
		Who      string `json:"who"`
		Callers  string `json:"callers"`
		AskHuman bool   `json:"ask_human"`
		ReadOnly bool   `json:"read_only"`
		Input    any    `json:"input"`
		At       string `json:"at,omitempty"`
	}
	acts := []act{}
	for _, x := range a.order {
		callers := "all"
		if x.formOnly {
			callers = "form"
		} else if x.humansOnly {
			callers = "humans"
		} else if x.machinesOnly {
			callers = "machines"
		}
		acts = append(acts, act{x.name, x.about, x.who.name, callers, x.askHuman, x.reads, schemaOf(x.fields), x.at})
	}
	return map[string]any{"app": a.cfg.Name, "pages": a.pages, "actions": acts, "files": a.byFile(), "not_checked": append([]string{}, a.unchecked...)}
}
