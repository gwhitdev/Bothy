package bothy

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"bothy/h"
	"bothy/ui"
)

// Ctx is one request. Use it only in the function that receives it.
type Ctx struct {
	context.Context
	// User is the caller. User.ID is "" when nobody is signed in.
	User User
	// Machine is true when a program calls with a token, not a person.
	Machine bool

	app       *App
	w         http.ResponseWriter
	r         *http.Request
	readOnly  bool
	watched   map[string]uint64
	form      *formState
	goTo      string
	tx        *txn
	allOwners int
	after     []func()
	title     string
	page      bool
	result    h.Node
	toast     string
	wantPart  string
	forms     map[string]int // How many times each form is on the page.
	part      h.Node
	inPart    bool
}

// Param returns a part of the path, such as id in "/notes/{id}".
func (c *Ctx) Param(name string) string { return c.r.PathValue(name) }

// Query returns a value from the part of the address after "?".
func (c *Ctx) Query(name string) string { return c.r.URL.Query().Get(name) }

// GoTo sends a person to another page of this app after the action.
func (c *Ctx) GoTo(path string) { c.goTo = localPath(path) }

// localPath returns "/" if the path can lead to a different site.
func localPath(p string) string {
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n\t") {
		return "/"
	}
	return p
}

// Problem is an error that the caller is allowed to read. All other errors go
// to the log, and the caller gets only a reference number.
type Problem struct {
	Status  int               `json:"status"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (p *Problem) Error() string { return p.Message }

// Fail makes a Problem, such as Fail(404, "This note does not exist.").
func Fail(status int, message string) error { return &Problem{Status: status, Message: message} }

// FieldError makes a Problem that shows beside one field of the form.
func FieldError(field, message string) error {
	return &Problem{Status: 422, Message: "Correct the input.", Fields: map[string]string{field: message}}
}

type formState struct {
	key    string
	status int
	values url.Values
	prob   *Problem
	shown  bool
	typing bool // The user types. Show no errors, and save nothing.
}

func (f *formState) summary() string {
	if len(f.prob.Fields) == 0 {
		return f.prob.Message
	}
	var parts []string
	for k, v := range f.prob.Fields {
		parts = append(parts, k+": "+v)
	}
	sort.Strings(parts)
	return strings.Join(parts, " ")
}

type formKey struct{}

// FormOption changes one form on a page.
type FormOption func(*formView)
type formView struct {
	fixed, fill map[string]string
	button      string
	class       string
	choices     map[string][]Choice
	reacts      map[string]bool // Lists that React made.
	say         string
	dialog      bool
}

// Fix sets a field and hides it. Bothy signs the value, so a user cannot change
// it in the form. A program can still call the action with a different value,
// unless the action has FormOnly.
func Fix(field, value string) FormOption { return func(f *formView) { f.fixed[field] = value } }

// Fill sets the first value of a field. The user can change it.
func Fill(field, value string) FormOption { return func(f *formView) { f.fill[field] = value } }

// Button sets the text of the button.
func Button(text string) FormOption { return func(f *formView) { f.button = text } }

// Choices makes a field a list. Use it when the options come from data.
func Choices(field string, list []Choice) FormOption {
	return func(f *formView) { f.choices[field] = list }
}

// Say puts a sentence above the button, such as a question before a removal.
func Say(text string) FormOption { return func(f *formView) { f.say = text } }

// FormClass sets the CSS class of the form. The base style has "inline",
// "second" and "danger".
func FormClass(class string) FormOption { return func(f *formView) { f.class = class } }

func (c *Ctx) formView(name string, opts []FormOption) *formView {
	act := c.app.actions[name]
	v := &formView{fixed: map[string]string{}, fill: map[string]string{}, choices: map[string][]Choice{}, reacts: map[string]bool{}, button: act.title()}
	for _, o := range opts {
		o(v)
	}
	for _, m := range []map[string]string{v.fixed, v.fill} {
		for f := range m {
			if x := act.field(f); x == nil || x.Computed {
				mistake("bothy: action " + name + " has no field " + f + " that a form can set")
			}
		}
	}
	return v
}

// formKey is the same for the same action with the same fixed values.
func (c *Ctx) formKey(name string, opts []FormOption) string {
	keys := []string{name}
	v := c.formView(name, opts)
	for f, val := range v.fixed {
		keys = append(keys, f+"="+val)
	}
	if v.dialog { // A page can show the same form in a dialog and in the text.
		keys = append(keys, "\x01dialog")
	}
	sort.Strings(keys[1:])
	return c.app.sign("form", strings.Join(keys, "\x00"))[:12]
}

// Form shows an action as a form. It shows nothing if the user is not allowed
// to do the action.
func (c *Ctx) Form(action AnyAction, opts ...FormOption) h.Node {
	return c.formOf(c.actionOf(action), opts)
}

// DialogForm shows a button. The button opens a dialog with the form. If the
// input is not correct, the dialog stays open.
func (c *Ctx) DialogForm(label string, action AnyAction, opts ...FormOption) h.Node {
	return c.dialogOf(label, c.actionOf(action), opts)
}

// actionOf gives the name of an action from its handle.
func (c *Ctx) actionOf(handle AnyAction) string {
	var x *action
	if handle != nil {
		x = handle.def()
	}
	if x == nil {
		mistake("bothy: the handle of the action for this form is nil. Assign the result of bothy.Action before a page uses it")
	}
	if c.app.actions[x.name] != x {
		mistake("bothy: the action " + x.name + " is from a different App")
	}
	return x.name
}

// formOf is Form with the name of the action. Templates and Bothy use it.
func (c *Ctx) formOf(name string, opts []FormOption) h.Node {
	act := c.app.actions[name]
	if act == nil {
		mistake("bothy: no form for action " + name + ", because there is no such action")
	}
	if act.machinesOnly {
		mistake("bothy: no form for action " + name + ", because it has MachinesOnly")
	}
	if !act.who.allows(c) {
		return nil
	}
	v := c.formView(name, opts)
	key := c.formKey(name, opts)
	if c.forms == nil {
		c.forms = map[string]int{}
	}
	id := "f" + key // Each element ID must be different.
	if c.forms[key]++; c.forms[key] > 1 {
		id += strconv.Itoa(c.forms[key])
	}
	var st *formState
	if c.form != nil && c.form.key == key {
		st = c.form
		st.shown = true
	}
	var parts []h.Node
	if v.say != "" {
		parts = append(parts, h.P(v.say))
	}
	if st != nil {
		msg := ""
		for f, m := range st.prob.Fields {
			if act.field(f) == nil {
				msg += words(f) + ": " + m + " "
			}
		}
		if len(st.prob.Fields) == 0 {
			msg = st.prob.Message
		}
		if msg != "" {
			parts = append(parts, h.P(h.Class("error"), h.A("role", "alert"), msg))
		}
	}
	// Calculate with the values that the form shows.
	var now reflect.Value
	if len(act.reactors) > 0 {
		now, _ = parse(act.fields, act.in, false, func(n string) (any, bool) {
			val, ok := v.fixed[n]
			if !ok && st != nil {
				val = st.values.Get(n)
			} else if !ok {
				val = v.fill[n]
			}
			return formValue(val), val != "" && !act.field(n).Computed
		})
		for n, list := range act.react(c, now).lists {
			v.choices[n], v.reacts[n] = list, true
		}
	}
	fixed := url.Values{}
	for n, val := range v.fixed {
		fixed.Set(n, val)
	}
	for _, f := range act.fields {
		if f.Computed {
			parts = append(parts, f.output(id+"-"+f.Name, now))
			continue
		}
		if val, ok := v.fixed[f.Name]; ok {
			parts = append(parts, h.El("input", h.A("type", "hidden"), h.A("name", f.Name), h.A("value", val)))
			if st != nil && st.prob.Fields[f.Name] != "" {
				parts = append(parts, h.P(h.Class("error"), h.A("role", "alert"), st.prob.Fields[f.Name]))
			}
			continue
		}
		val, msg := v.fill[f.Name], ""
		if st != nil {
			val, msg = st.values.Get(f.Name), st.prob.Fields[f.Name]
		}
		parts = append(parts, f.input(id+"-"+f.Name, val, msg, c.choicesFor(f, v), v.reacts[f.Name]))
	}
	form := h.El("form", h.A("method", "post"), h.A("action", "/do/"+name), h.A("data-bothy", ""), h.Key(key),
		classOf(v.class), h.On("data-reacts", len(act.reactors) > 0),
		h.El("input", h.A("type", "hidden"), h.A("name", "_from"), h.A("value", c.r.URL.RequestURI())),
		h.El("input", h.A("type", "hidden"), h.A("name", "_form"), h.A("value", key)),
		h.El("input", h.A("type", "hidden"), h.A("name", "_fixed"), h.A("value", strings.Join(sortedKeys(fixed), ","))),
		h.El("input", h.A("type", "hidden"), h.A("name", "_sig"), h.A("value", c.signFixed(name, fixed))),
		parts, h.El("button", h.A("type", "submit"), v.button))
	if st != nil && st.typing {
		c.part = form
	}
	return form
}

// dialogOf is DialogForm with the name of the action.
func (c *Ctx) dialogOf(label, name string, opts []FormOption) h.Node {
	opts = append(slices.Clone(opts), func(f *formView) { f.dialog = true })
	f := c.formOf(name, opts)
	if f == nil {
		return nil
	}
	key := c.app.sign("dialog", c.formKey(name, opts))[:12]
	wrong := c.form != nil && !c.form.typing && c.form.key == c.formKey(name, opts)
	v := c.formView(name, opts)
	class := "open"
	if v.class == "danger" || v.class == "second" {
		class = v.class
	}
	return h.Group(ui.OpenButton("d"+key, label, h.Class(class)), ui.Dialog("d"+key, label, h.On("open", wrong), f))
}

// choicesFor returns the options of a list, or nil for a normal field.
func (c *Ctx) choicesFor(f *field, v *formView) []Choice {
	if l, ok := v.choices[f.Name]; ok {
		return append([]Choice{}, l...)
	}
	if r := c.app.refs[f.ref]; f.ref != "" && r != nil && r.who.allows(c) {
		return r.choices(c)
	}
	return nil
}

// Path returns the path of the page.
func (c *Ctx) Path() string { return c.r.URL.Path }

// Title changes the title of the page in the browser tab.
func (c *Ctx) Title(title string) { c.title = title }

// Toast shows a short message on the next page. A screen reader reads it.
func (c *Ctx) Toast(message string) { c.toast = message }

// Show answers an action with a page in place of a return to the form. Use it
// for a value that the user sees one time.
func (c *Ctx) Show(title string, body h.Node) { c.title, c.result = title, body }

// Later loads a slow part after the page. The page shows first, with an empty
// shape in this position. Give each part on a page its own name.
func (c *Ctx) Later(name string, view func() h.Node) h.Node {
	if n, done := c.partOnly(name, view); done {
		return n
	}
	if c.form != nil { // The form that the user sent can be in this part.
		return c.drawPart(name, view)
	}
	if c.Query("_now") == "1" {
		return h.Div(h.Key("part-"+name), view())
	}
	q := c.r.URL.Query()
	q.Set("_now", "1")
	return h.Div(h.A("data-part", name), h.On("data-empty", true), h.Key("part-"+name), h.A("aria-busy", "true"),
		ui.Skeleton(3), h.Link(h.Class("late"), h.On("data-full", true), h.Href(c.Path()+"?"+q.Encode()), "Show this part"))
}

// Part is an area of a page that updates alone. If only the data of this area
// changes, the browser gets only this area. Give each part its own name.
func (c *Ctx) Part(name string, view func() h.Node) h.Node {
	if n, done := c.partOnly(name, view); done {
		return n
	}
	return c.drawPart(name, view)
}

// partOnly answers a request for one part. The other parts do not run.
func (c *Ctx) partOnly(name string, view func() h.Node) (h.Node, bool) {
	if !actionName.MatchString(name) {
		mistake("bothy: a part name must look like monthly_totals: " + name)
	}
	if c.inPart {
		mistake("bothy: the part " + name + " is inside a different part")
	}
	if c.wantPart == name {
		c.part = c.drawPart(name, view)
	}
	return nil, c.wantPart != ""
}

// drawPart records the tables of the part, apart from those of the page.
func (c *Ctx) drawPart(name string, view func() h.Node) h.Node {
	page := c.watched
	c.watched, c.inPart = map[string]uint64{}, true
	defer func() { c.watched, c.inPart = page, false }()
	body := view()
	return h.Div(h.A("data-part", name), h.Key("part-"+name), h.A("data-live", c.app.liveToken(c)), body)
}

func (c *Ctx) toasts() h.Node {
	msg := ""
	if ck, err := c.r.Cookie("bothy_toast"); err == nil && c.r.Header.Get("Bothy-Refresh") == "" {
		s, sig, _ := strings.Cut(ck.Value, ".")
		if b, err := base64.RawURLEncoding.DecodeString(s); err == nil && c.app.signedOK("toast", s, sig) {
			msg = string(b)
			http.SetCookie(c.w, &http.Cookie{Name: "bothy_toast", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: !isLocal(c.r.Host)})
		}
	}
	return h.Div(h.ID("toasts"), h.A("role", "status"), h.If(msg != "", h.P(h.Class("toast"), msg)))
}

func classOf(s string) h.Attr {
	if s == "" {
		return h.On("data-plain", true)
	}
	return h.Class(s)
}
