package bothy

import (
	"encoding/json"
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"bothy/h"
)

// field is one input of an action. It comes from one struct field.
type field struct {
	Name, Label, Help, Kind string
	Optional                bool
	Min, Max                *float64
	Options                 []string
	Pattern                 string
	re                      *regexp.Regexp
	index                   []int
	ref                     string
	typ                     reflect.Type
	Computed                bool
	showTag                 string
	show                    *condition
}

const defaultMax = 1000 // The limit for text that has no max tag.

var (
	tagKey    = regexp.MustCompile(`([A-Za-z_]+):"`)
	knownTags = []string{"name", "label", "help", "optional", "min", "max", "options", "pattern", "kind", "inline",
		"unique", "index", "ref", "was", "private", "json", "owner", "show", "computed"}
	kinds = []string{"text", "long", "email", "url", "date", "secret"}
)

func fieldsOf(action string, t reflect.Type) []*field {
	if t.Kind() != reflect.Struct {
		mistake("bothy: the input of " + action + " must be a struct")
	}
	var out []*field
	for i := range t.NumField() {
		sf := t.Field(i)
		where := "bothy: " + action + "." + sf.Name
		if !sf.IsExported() || sf.Anonymous {
			mistake(where + " must be an exported, named field")
		}
		checkTags(where, sf.Tag)
		if _, ok := sf.Tag.Lookup("owner"); ok { // The table sets it.
			continue
		}
		if _, ok := sf.Tag.Lookup("inline"); ok { // Use the fields of a struct.
			for _, f := range fieldsOf(action, sf.Type) {
				f.index = append([]int{i}, f.index...)
				out = append(out, f)
			}
			continue
		}
		f := &field{Name: sf.Tag.Get("name"), Label: sf.Tag.Get("label"), Help: sf.Tag.Get("help"),
			Kind: sf.Tag.Get("kind"), Pattern: sf.Tag.Get("pattern"), index: []int{i}, typ: sf.Type}
		f.ref, _, _ = strings.Cut(sf.Tag.Get("ref"), " ")
		_, f.Optional = sf.Tag.Lookup("optional")
		_, f.Computed = sf.Tag.Lookup("computed")
		f.showTag = sf.Tag.Get("show")
		if f.Name == "" {
			f.Name = snake(sf.Name)
		}
		if !actionName.MatchString(f.Name) {
			mistake(where + " has a bad name: " + f.Name)
		}
		for _, o := range out {
			if o.Name == f.Name {
				mistake(where + " uses a name two times: " + f.Name)
			}
		}
		if f.Label == "" {
			f.Label = words(f.Name)
		}
		for tag, p := range map[string]**float64{"min": &f.Min, "max": &f.Max} {
			if s, ok := sf.Tag.Lookup(tag); ok {
				n, err := strconv.ParseFloat(s, 64)
				if err != nil {
					mistake(where + " has a bad " + tag)
				}
				*p = &n
			}
		}
		if s := sf.Tag.Get("options"); s != "" {
			f.Options = strings.Split(s, "|")
		}
		switch sf.Type.Kind() {
		case reflect.String:
			if f.Kind == "" {
				f.Kind = "text"
			}
			if !slices.Contains(kinds, f.Kind) {
				mistake(where + " has an unknown kind: " + f.Kind)
			}
			if f.Max == nil {
				n := float64(defaultMax)
				f.Max = &n
			}
			if f.Pattern != "" {
				f.re = regexp.MustCompile(`^(?:` + f.Pattern + `)$`)
			}
		case reflect.Bool, reflect.Int, reflect.Int64, reflect.Float64:
			if f.Kind != "" || f.Options != nil || f.Pattern != "" {
				mistake(where + ": kind, options and pattern are for text only")
			}
			f.Kind = map[reflect.Kind]string{reflect.Bool: "bool", reflect.Float64: "number"}[sf.Type.Kind()]
			if f.Kind == "" {
				f.Kind = "integer"
			}
			if f.Kind == "bool" {
				f.Optional = true
			}
		default:
			mistake(where + " has a type that is not supported: " + sf.Type.String())
		}
		out = append(out, f)
	}
	link(action, out)
	return out
}

func checkTags(where string, tag reflect.StructTag) {
	for _, m := range tagKey.FindAllStringSubmatch(string(tag), -1) {
		if _, real := tag.Lookup(m[1]); real && !slices.Contains(knownTags, m[1]) {
			mistake(where + " has an unknown tag: " + m[1])
		}
	}
}

func snake(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if unicode.IsUpper(r) && i > 0 && (!unicode.IsUpper(rs[i-1]) || i+1 < len(rs) && unicode.IsLower(rs[i+1])) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func words(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

// parse makes the input struct from a form. Every rule is checked here and
// nowhere else, so forms, the API and MCP always agree.
//
// A hidden field gets no value. If strict is true, a value for it is an error,
// because a program must know that the app ignores it.
func parse(fields []*field, t reflect.Type, strict bool, get func(name string) (val any, present bool)) (reflect.Value, error) {
	out := reflect.New(t).Elem()
	bad := map[string]string{}
	for _, f := range fields {
		v, ok := get(f.Name)
		if ok {
			if s, is := v.(string); is && s == "" && f.Kind != "bool" {
				ok = false
			}
		}
		if f.Computed {
			if ok {
				bad[f.Name] = "The app calculates this value. Do not send it."
			}
			continue
		}
		if !ok {
			if !f.Optional {
				bad[f.Name] = "This field is necessary."
			}
			continue
		}
		if msg := f.set(out.FieldByIndex(f.index), v); msg != "" {
			bad[f.Name] = msg
		}
	}
	var hidden []*field
	for _, f := range fields {
		if !f.visible(out) {
			hidden = append(hidden, f)
		}
	}
	for _, f := range hidden {
		delete(bad, f.Name)
		if v, ok := get(f.Name); strict && ok && v != "" && v != false {
			bad[f.Name] = "This field applies only if " + f.show.on.Name + " is " + strings.Join(f.show.values, " or ") + "."
		}
		out.FieldByIndex(f.index).SetZero()
	}
	if len(bad) > 0 {
		return out, &Problem{Status: 422, Message: "Correct the input.", Fields: bad}
	}
	return out, nil
}

// set checks v and puts it in dst. v is a string from a form, or a string,
// bool or json.Number from JSON. It returns a message if v is not correct.
func (f *field) set(dst reflect.Value, v any) string {
	switch f.Kind {
	case "bool":
		switch b := v.(type) {
		case bool:
			dst.SetBool(b)
			return ""
		case formValue:
			dst.SetBool(b == "true")
			if b == "true" || b == "false" || b == "" {
				return ""
			}
		}
		return "Use true or false."
	case "integer", "number":
		var s string
		switch n := v.(type) {
		case json.Number:
			s = n.String()
		case formValue:
			s = strings.TrimSpace(string(n))
		default:
			return "Use a number."
		}
		var num float64
		if f.Kind == "integer" {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil || dst.OverflowInt(n) {
				return "Use a whole number."
			}
			dst.SetInt(n)
			num = float64(n)
		} else {
			n, err := strconv.ParseFloat(s, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return "Use a number."
			}
			dst.SetFloat(n)
			num = n
		}
		if f.Min != nil && num < *f.Min {
			return "Use " + num2s(*f.Min) + " or more."
		}
		if f.Max != nil && num > *f.Max {
			return "Use " + num2s(*f.Max) + " or less."
		}
		return ""
	}
	var s string
	switch x := v.(type) {
	case string:
		s = x
	case formValue:
		s = strings.ReplaceAll(string(x), "\r\n", "\n")
	default:
		return "Use text."
	}
	if !utf8.ValidString(s) {
		return "Use correct text."
	}
	if f.Kind != "secret" {
		s = strings.TrimSpace(s)
		if s == "" && !f.Optional {
			return "This field is necessary."
		}
	}
	for _, r := range s {
		if unicode.IsControl(r) && !(f.Kind == "long" && (r == '\n' || r == '\t')) {
			return "This text has characters that are not permitted."
		}
	}
	n := float64(utf8.RuneCountInString(s))
	if f.Max != nil && n > *f.Max {
		return "Use " + num2s(*f.Max) + " characters or less."
	}
	if s != "" {
		if f.Min != nil && n < *f.Min {
			return "Use " + num2s(*f.Min) + " characters or more."
		}
		if f.Options != nil && !slices.Contains(f.Options, s) {
			return "Use one of these: " + strings.Join(f.Options, ", ") + "."
		}
		if f.re != nil && !f.re.MatchString(s) {
			return "This text does not have the correct format."
		}
		switch f.Kind {
		case "email":
			if a, err := mail.ParseAddress(s); err != nil || a.Address != s {
				return "Use an email address."
			}
		case "url":
			if u, err := url.Parse(s); err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
				return "Use an address that starts with https:// or http://."
			}
		case "date":
			if _, err := time.Parse(time.DateOnly, s); err != nil {
				return "Use a date such as 2026-12-31."
			}
		}
	}
	dst.SetString(s)
	return ""
}

// formValue marks text that came from a form, where all values are text.
type formValue string

func num2s(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func (f *field) schema() map[string]any {
	s := map[string]any{"title": f.Label}
	about := f.Help
	if f.show != nil {
		about = strings.TrimSpace(about + " Use this field only if " + f.show.on.Name + " is " + strings.Join(f.show.values, " or ") + ".")
	}
	if about != "" {
		s["description"] = about
	}
	lo, hi := "minimum", "maximum"
	switch f.Kind {
	case "bool":
		s["type"] = "boolean"
	case "integer", "number":
		s["type"] = f.Kind
	default:
		s["type"], lo, hi = "string", "minLength", "maxLength"
		if f.Min == nil && !f.Optional {
			s[lo] = 1
		}
		if f.Options != nil {
			s["enum"] = f.Options
		}
		if f.Pattern != "" {
			s["pattern"] = "^(?:" + f.Pattern + ")$"
		}
		if x := map[string]string{"email": "email", "url": "uri", "date": "date"}[f.Kind]; x != "" {
			s["format"] = x
		}
	}
	if f.Min != nil {
		s[lo] = *f.Min
	}
	if f.Max != nil {
		s[hi] = *f.Max
	}
	return s
}

func schemaOf(fields []*field) map[string]any {
	props, need := map[string]any{}, []string{}
	for _, f := range fields {
		if f.Computed {
			continue
		}
		props[f.Name] = f.schema()
		if !f.Optional && f.show == nil {
			need = append(need, f.Name)
		}
	}
	return map[string]any{"type": "object", "properties": props, "required": need, "additionalProperties": false}
}

// Choice is one option of a list.
type Choice struct{ Value, Label string }

func (f *field) input(id, val, msg string, choices []Choice, reacts bool) h.Node {
	for _, o := range f.Options {
		choices = append(choices, Choice{o, o})
	}
	args := []any{h.ID(id), h.A("name", f.Name), h.On("required", !f.Optional && f.show == nil)}
	if f.show != nil && !f.Optional { // A hidden field must not stop the form.
		args = append(args, h.A("aria-required", "true"))
	}
	notes := []string{}
	if f.Help != "" {
		notes = append(notes, id+"-help")
	}
	if msg != "" {
		args = append(args, h.A("aria-invalid", "true"))
		notes = append(notes, id+"-error")
	}
	if len(notes) > 0 {
		args = append(args, h.A("aria-describedby", strings.Join(notes, " ")))
	}
	var in h.Node
	text := f.Kind != "bool" && f.Kind != "integer" && f.Kind != "number"
	if text && choices == nil {
		args = append(args, h.A("maxlength", num2s(*f.Max)))
		if f.Min != nil {
			args = append(args, h.A("minlength", num2s(*f.Min)))
		}
	}
	switch {
	case choices != nil:
		if f.Optional || !slices.ContainsFunc(choices, func(o Choice) bool { return o.Value == val }) {
			args = append(args, h.El("option", h.A("value", ""), "Select"))
		}
		for _, o := range choices {
			args = append(args, h.El("option", h.A("value", o.Value), h.On("selected", o.Value == val), o.Label))
		}
		in = h.El("select", args...)
	case f.Kind == "long":
		in = h.El("textarea", append(args, h.A("rows", "4"), val)...)
	case f.Kind == "bool":
		in = h.El("input", append(args, h.A("type", "checkbox"), h.A("value", "true"), h.On("checked", val == "true"))...)
	default:
		typ := map[string]string{"secret": "password", "integer": "number"}[f.Kind]
		if typ == "" {
			typ = f.Kind
		}
		if f.Kind == "secret" {
			val = ""
			args = append(args, h.A("autocomplete", "current-password"))
		}
		if !text {
			step := "1"
			if f.Kind == "number" {
				step = "any"
			}
			args = append(args, h.A("step", step))
			if f.Min != nil {
				args = append(args, h.A("min", num2s(*f.Min)))
			}
			if f.Max != nil {
				args = append(args, h.A("max", num2s(*f.Max)))
			}
		}
		if f.Pattern != "" {
			args = append(args, h.A("pattern", f.Pattern))
		}
		in = h.El("input", append(args, h.A("type", typ), h.A("value", val))...)
	}
	label := h.Label(h.A("for", id), f.Label, h.If(f.Optional && f.Kind != "bool", h.Span(h.Class("optional"), " optional")))
	return h.Div(h.Class("field "+f.Kind), h.A("data-field", f.Name), f.showMark(), h.On("data-react", reacts), label, in,
		h.If(f.Help != "", h.P(h.Class("help"), h.ID(id+"-help"), f.Help)),
		h.If(msg != "", h.P(h.ID(id+"-error"), h.Class("error"), h.A("role", "alert"), msg)))
}

func show(v any) string { return fmt.Sprint(v) }
