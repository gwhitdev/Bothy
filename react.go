package bothy

import (
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strings"

	"bothy/h"
)

// This file has the parts of a form that react: show, computed and React.

// Reactor calculates the computed fields of an input struct. Bothy calls it
// while the user types, and again before the action runs.
type Reactor interface{ React() }

// DataReactor is a Reactor that can also read data and set the options of a
// list. It cannot change data.
type DataReactor interface {
	React(c *Ctx, f *Fields)
}

// Fields changes the form that shows now.
type Fields struct {
	act   *action
	lists map[string][]Choice
}

// Options sets the options of a field. A value that is not in the list is an
// error when the user saves.
func (f *Fields) Options(field string, list []Choice) {
	x := f.act.field(field)
	if x == nil || x.Computed || x.Kind == "bool" || x.Kind == "integer" || x.Kind == "number" {
		mistake("bothy: Options needs a text field of " + f.act.name + ", not " + field)
	}
	if list == nil {
		list = []Choice{}
	}
	f.lists[field] = list
}

// reactorsOf finds the structs that have React: the input, and each struct in
// it with the tag inline. A React that Bothy cannot call stops the start.
func reactorsOf(where string, t reflect.Type) [][]int {
	var out [][]int
	ptr := reflect.PointerTo(t)
	if _, ok := ptr.MethodByName("React"); ok {
		if _, onValue := t.MethodByName("React"); onValue {
			mistake("bothy: " + where + ": React needs a pointer, such as func (x *" + t.Name() + ") React()")
		}
		if !ptr.Implements(reflect.TypeFor[Reactor]()) && !ptr.Implements(reflect.TypeFor[DataReactor]()) {
			mistake("bothy: " + where + ": React must be React() or React(c *bothy.Ctx, f *bothy.Fields)")
		}
		out = append(out, []int{})
	}
	for i := range t.NumField() {
		if _, ok := t.Field(i).Tag.Lookup("inline"); ok {
			for _, p := range reactorsOf(where, t.Field(i).Type) {
				out = append(out, append([]int{i}, p...))
			}
		}
	}
	return out
}

// react runs each React of the input.
func (x *action) react(c *Ctx, in reflect.Value) *Fields {
	f := &Fields{act: x, lists: map[string][]Choice{}}
	for _, path := range x.reactors {
		switch r := in.FieldByIndex(path).Addr().Interface().(type) {
		case Reactor:
			r.React()
		case DataReactor:
			r.React(c, f)
		}
	}
	return f
}

// finishInput runs React on a correct input and checks the lists that it made.
func (x *action) finishInput(c *Ctx, in reflect.Value) error {
	f := x.react(c, in)
	for _, name := range sortedKeys(f.lists) {
		fl := x.field(name)
		v := in.FieldByIndex(fl.index).String()
		if v != "" && !slices.ContainsFunc(f.lists[name], func(o Choice) bool { return o.Value == v }) {
			return FieldError(name, "Select one of the options.")
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// condition is the meaning of a tag such as show:"fuel=Gas|Coal".
type condition struct {
	on     *field
	values []string
}

// link connects each show tag with its field. It panics if a tag is wrong.
func link(action string, fields []*field) {
	for _, f := range fields {
		if f.showTag == "" {
			continue
		}
		where := "bothy: " + action + "." + f.Name
		name, values, ok := strings.Cut(f.showTag, "=")
		i := slices.IndexFunc(fields, func(o *field) bool { return o.Name == name })
		if !ok || i < 0 {
			mistake(where + `: show must name a field and its value, such as show:"fuel=Gas"`)
		}
		f.show = &condition{on: fields[i], values: strings.Split(values, "|")}
		for _, v := range f.show.values {
			if on := f.show.on; on.Kind == "bool" && v != "true" && v != "false" || on.Kind != "bool" && !slices.Contains(on.Options, v) || on.Computed {
				mistake(where + ": show compares only a checkbox, or a field with options that has the value " + v)
			}
		}
	}
	for _, f := range fields {
		n := 0
		for s := f.show; s != nil; s = s.on.show {
			if n++; n > len(fields) {
				mistake("bothy: " + action + "." + f.Name + ": the show tags make a loop")
			}
		}
	}
}

// visible is true if the form shows the field for these values.
func (f *field) visible(in reflect.Value) bool {
	for s := f.show; s != nil; s = s.on.show {
		if !slices.Contains(s.values, show(in.FieldByIndex(s.on.index).Interface())) {
			return false
		}
	}
	return true
}

// showRules is CSS that hides a field until its condition is true. Thus it
// works at once, and also without JavaScript.
func (x *action) showRules() string {
	var b strings.Builder
	q := func(s string) string {
		var out strings.Builder
		for _, r := range s {
			if r < ' ' || r == '"' || r == '\\' || r == '<' || r > '~' {
				fmt.Fprintf(&out, "\\%x ", r)
			} else {
				out.WriteRune(r)
			}
		}
		return `"` + out.String() + `"`
	}
	for _, f := range x.fields {
		for s := f.show; s != nil; s = s.on.show {
			var is []string
			for _, v := range s.values {
				name := "[name=" + q(s.on.Name) + "]"
				switch {
				case s.on.Kind != "bool":
					is = append(is, name+" option:checked[value="+q(v)+"]", name+"[type=hidden][value="+q(v)+"]")
				case v == "true":
					is = append(is, name+"[type=checkbox]:checked", name+`[type=hidden][value="true"]`)
				default:
					is = append(is, name+"[type=checkbox]:not(:checked)", name+`[type=hidden]:not([value="true"])`)
				}
			}
			fmt.Fprintf(&b, "form[action=%s]:not(:has(%s)) [data-field=%s]{display:none}\n", q("/do/"+x.name), strings.Join(is, ","), q(f.Name))
		}
	}
	return b.String()
}

// output shows a computed field. A screen reader reads it when it changes.
func (f *field) output(id string, in reflect.Value) h.Node {
	return h.Div(h.Class("field computed"), h.A("data-field", f.Name), h.On("data-react", true), f.showMark(),
		h.Label(h.A("for", id), f.Label), h.El("output", h.ID(id), show(in.FieldByIndex(f.index).Interface())),
		h.If(f.Help != "", h.P(h.Class("help"), f.Help)))
}

func (f *field) showMark() h.Attr { return h.On("data-show", f.show != nil) }

// signFixed protects the values from Fix. The signature is for one user, one
// action and the exact values.
func (c *Ctx) signFixed(action string, fixed url.Values) string {
	return c.app.sign("fixed", c.User.ID+"\x00"+action+"\x00"+fixed.Encode())
}

func (c *Ctx) checkFixed(action string, v url.Values) error {
	fixed := url.Values{}
	for _, n := range strings.Split(v.Get("_fixed"), ",") {
		if n != "" {
			fixed[n] = v[n]
		}
	}
	if !c.app.signedOK("fixed", c.User.ID+"\x00"+action+"\x00"+fixed.Encode(), v.Get("_sig")) {
		return Fail(409, "This form was old, so nothing changed. Look at it, then send it again.")
	}
	return nil
}
