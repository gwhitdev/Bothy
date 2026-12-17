package bothy

import (
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"bothy/h"
)

// Route is the handle of a page without parameters. Give it to App.Menu, or
// use Href and Link to make a link to the page.
type Route struct {
	app   *App
	path  string
	title string
	who   Policy
}

// Path is the path of the page, such as "/trips".
func (r *Route) Path() string { return r.must().path }

// Href is the address of the page.
func (r *Route) Href() string { return r.must().path }

// Link is a link to the page. It shows nothing if the user cannot open the
// page, the same as Ctx.Form.
func (r *Route) Link(c *Ctx, content ...any) h.Node {
	if !r.must().who.allows(c) {
		return nil
	}
	return h.Link(append([]any{h.Href(r.path)}, content...)...)
}

func (r *Route) must() *Route {
	if r == nil {
		mistake("bothy: the handle of this page is nil. Assign the result of app.Page before you use it")
	}
	return r
}

// RouteFor is the handle of a page with parameters. P is the struct of the
// parameters.
type RouteFor[P any] struct {
	route  Route
	fields []*field
	inPath map[string]bool
	names  []string // The names in the path, in order.
}

// Path is the pattern of the page, such as "/trips/{id}".
func (r *RouteFor[P]) Path() string { return r.must().route.path }

// Href is the address of the page for the values in p. Each value is escaped.
// A field that is not in the path goes after "?", if it is not empty.
func (r *RouteFor[P]) Href(p P) string {
	r.must()
	v := reflect.ValueOf(p)
	path := r.route.path
	query := url.Values{}
	for _, f := range r.fields {
		s := paramText(v.FieldByIndex(f.index))
		if !r.inPath[f.Name] {
			if s != "" {
				query.Set(f.Name, s)
			}
			continue
		}
		if s == "" {
			mistake("bothy: the address of " + r.route.path + " needs a value for " + f.Name)
		}
		path = paramPattern.ReplaceAllStringFunc(path, func(m string) string {
			name, rest := paramName(m)
			if name != f.Name {
				return m
			}
			if rest { // {name...} can have more than one segment.
				parts := strings.Split(s, "/")
				for i := range parts {
					parts[i] = url.PathEscape(parts[i])
				}
				return strings.Join(parts, "/")
			}
			return url.PathEscape(s)
		})
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return path
}

// Link is a link to the page for the values in p. It shows nothing if the user
// cannot open the page.
func (r *RouteFor[P]) Link(c *Ctx, p P, content ...any) h.Node {
	if !r.must().route.who.allows(c) {
		return nil
	}
	return h.Link(append([]any{h.Href(r.Href(p))}, content...)...)
}

func (r *RouteFor[P]) must() *RouteFor[P] {
	if r == nil {
		mistake("bothy: the handle of this page is nil. Assign the result of bothy.PageFor before you use it")
	}
	return r
}

// PageFor adds a page with parameters. Each name in braces in the path must be
// a field of P, such as {id} for the field ID. The other fields of P come from
// the part after "?", and they are optional. The fields have the same tags and
// checks as the input of an action. If a value in the path is not correct, the
// user gets a 404. If a value after "?" is not correct, the user gets a 400.
func PageFor[P any](a *App, path, title string, who Policy, view func(c *Ctx, p P) (h.Node, error)) *RouteFor[P] {
	a.checkPage(path, who)
	t := reflect.TypeFor[P]()
	fields := fieldsOf("page "+path, t)
	r := &RouteFor[P]{fields: fields, inPath: map[string]bool{}}
	for _, m := range paramPattern.FindAllString(path, -1) {
		name, _ := paramName(m)
		if name == "$" {
			continue
		}
		if !slices.ContainsFunc(fields, func(f *field) bool { return f.Name == name }) {
			mistake("bothy: page " + path + " has {" + name + "}, but " + t.Name() + " has no field " + name)
		}
		r.inPath[name] = true
		r.names = append(r.names, name)
	}
	for _, f := range fields {
		if f.Computed || f.showTag != "" {
			mistake("bothy: page " + path + ": " + t.Name() + "." + f.Name + " cannot be computed or have show, because it is a parameter")
		}
		if !r.inPath[f.Name] {
			f.Optional = true
		}
	}
	r.route = *a.page(path, title, who, func(c *Ctx) (h.Node, error) {
		p, err := r.read(c)
		if err != nil {
			return nil, err
		}
		return view(c, p)
	})
	return r
}

// read makes P from the path and the query of the request.
func (r *RouteFor[P]) read(c *Ctx) (P, error) {
	var p P
	q := c.r.URL.Query()
	v, err := parse(r.fields, reflect.TypeFor[P](), false, func(name string) (any, bool) {
		// An address is text, as a form is.
		if r.inPath[name] {
			return formValue(c.r.PathValue(name)), true
		}
		if q.Get(name) == "" {
			return nil, false
		}
		return formValue(q.Get(name)), true
	})
	if err == nil {
		return v.Interface().(P), nil
	}
	prob, _ := err.(*Problem)
	if prob == nil {
		return p, err
	}
	var names []string
	for name := range prob.Fields {
		if r.inPath[name] {
			return p, Fail(404, "This page does not exist.")
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return p, Fail(400, "The value of "+names[0]+" in the address is not correct. "+prob.Fields[names[0]])
}

var paramPattern = regexp.MustCompile(`\{[^}]*\}`)

// paramName reads "{id}" or "{path...}".
func paramName(m string) (name string, rest bool) {
	name = strings.TrimSuffix(strings.TrimPrefix(m, "{"), "}")
	if strings.HasSuffix(name, "...") {
		return strings.TrimSuffix(name, "..."), true
	}
	return name, false
}

// paramText is the text of one value in an address. A zero value is "".
func paramText(v reflect.Value) string {
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Bool:
		if v.Bool() {
			return "true"
		}
	case reflect.Int, reflect.Int64:
		if v.Int() != 0 {
			return strconv.FormatInt(v.Int(), 10)
		}
	case reflect.Float64:
		if v.Float() != 0 {
			return num2s(v.Float())
		}
	}
	return ""
}

// Menu sets the pages to link in the header, in order. A user sees only the
// pages that the policies permit. A page with parameters cannot be in the menu.
func (a *App) Menu(pages ...*Route) {
	for _, r := range pages {
		if r == nil {
			mistake("bothy: the menu has a nil page. Give it the result of app.Page")
		}
		if r.app != a {
			mistake("bothy: the page " + r.path + " in the menu is from a different App")
		}
	}
	a.menu = pages
}

// checkPage stops the app if a page has no policy or a reserved path.
func (a *App) checkPage(path string, who Policy) {
	who.mustBeSet("page " + path)
	if strings.HasPrefix(path, "/_bothy") || strings.HasPrefix(path, "/do/") || strings.HasPrefix(path, "/api/") {
		mistake("bothy: the path " + path + " is reserved")
	}
}
